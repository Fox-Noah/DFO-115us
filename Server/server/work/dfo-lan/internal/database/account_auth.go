package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// account_auth.go 是账号认证（口令摘要 + 登录票据）在 SQLite 上的存储层。
//
// 平行参考树把票据放在 Redis（PostgreSQL 管存档、Redis 管票据）。本仓库只有 SQLite
// 一个引擎（根 AGENTS.md §0.6），所以票据和存档同在 `dfolan.sqlite3` 里：结构是
// 0043 新增的 account_tickets 表，accounts 的 password_hash / development_only 两列
// 自 0001 就在表里，本次没有改动任何既有列。
//
// 这里的查询都是手写 SQL（`sqliteQueries.queryRow/exec`），因为 sqlc 生成链已随
// PostgreSQL 一起停用；写法照 sqlite_adapter_manual.go 的先例。

// ErrAccountNotFound 表示用户名/账号 ID 在 accounts 表里不存在。
var ErrAccountNotFound = errors.New("账号不存在")

// ErrAccountExists 表示用户名已被占用。
//
// 重名判定交给数据库唯一约束：并发注册只有一次成功，另一次拿到这个错误，
// 不靠"先查再插"的竞态检查。
var ErrAccountExists = errors.New("账号名已被占用")

// AccountRecord 是账号认证需要的最小账号行。
//
// PasswordHash 为空、DevelopmentOnly 为真，是 DevelopmentAccount 在登录时自动创建的
// 开发账号：它没有口令，账号服务对它的判据是「只有空口令能取票」（internal/account 的
// Login）。要不要验口令只看 PasswordHash 是否为空，DevelopmentOnly 只标记这一行的来源。
type AccountRecord struct {
	ID              int64
	Username        string
	PasswordHash    string
	DevelopmentOnly bool
}

// TicketUse 是一次登录票据核销的结果。
type TicketUse struct {
	AccountID int64
	// Reused 为真表示这是同一来源对该票据的第二次及以后的核销。客户端一局只有
	// 一张票据（登录端口、所选频道端口、游戏内切频道的重连都复用它），所以只有
	// 首次核销登记来源，后续连接都走复用分支。
	Reused bool
}

// CreateAccount 写入一个带口令摘要的正式账号（development_only=0）。
func (q *sqliteQueries) createAccount(ctx context.Context, username, passwordHash string) (int64, error) {
	var id int64
	err := q.queryRow(ctx,
		"INSERT INTO accounts(username,password_hash,development_only) VALUES(?,?,0)"+
			" ON CONFLICT(username) DO NOTHING RETURNING id", username, passwordHash).Scan(&id)
	if isNoRows(err) {
		return 0, ErrAccountExists
	}
	return id, storageError(err)
}

func (q *sqliteQueries) scanAccount(ctx context.Context, statement string, arg any) (AccountRecord, error) {
	var a AccountRecord
	var hash *string
	err := q.queryRow(ctx, statement, arg).Scan(&a.ID, &a.Username, &hash, &a.DevelopmentOnly)
	if isNoRows(err) {
		return a, ErrAccountNotFound
	}
	if err != nil {
		return a, storageError(err)
	}
	if hash != nil {
		a.PasswordHash = *hash
	}
	return a, nil
}

// accountByUsername / accountByID 读账号行；不存在时返回 ErrAccountNotFound。
//
// 两条语句只差筛选列，共用 scanAccount。
func (q *sqliteQueries) accountByUsername(ctx context.Context, username string) (AccountRecord, error) {
	return q.scanAccount(ctx,
		"SELECT id,username,password_hash,development_only FROM accounts WHERE username=?", username)
}

func (q *sqliteQueries) accountByID(ctx context.Context, id int64) (AccountRecord, error) {
	return q.scanAccount(ctx,
		"SELECT id,username,password_hash,development_only FROM accounts WHERE id=?", id)
}

// setAccountPassword 为既有账号设置（或重置）口令摘要，并把它升级为正式账号。
//
// 这是存档兼容路径：认证开启前所有账号都是 DevelopmentAccount 自动建立的
// development_only 账号（没有口令），而角色存档挂在这些账号下；直接让它们不可登录
// 等于丢掉既有角色。账号名不存在时返回 ErrAccountNotFound。
func (q *sqliteQueries) setAccountPassword(ctx context.Context, username, passwordHash string) (int64, error) {
	var id int64
	err := q.queryRow(ctx,
		"UPDATE accounts SET password_hash=?,development_only=0 WHERE username=? RETURNING id",
		passwordHash, username).Scan(&id)
	if isNoRows(err) {
		return 0, ErrAccountNotFound
	}
	return id, storageError(err)
}

// saveAccountTicket 为账号签发一张新票据，并让该账号此前的票据立即失效。
// 返回被顶掉的旧票据（此前没有票据时为空串）。
//
// ttl<=0 表示永不过期（expires_at 留 NULL）：客户端一局只有启动参数里那一张票，
// 过期会让切频道/重连在没有重新取票的情况下失败，所以当前部署不设过期。
//
// account_tickets.account_id 上有唯一索引，"该账号当前唯一有效的票据"就是表结构本身：
// 参考树在 Redis 里要额外维护一个 auth:account:<id> 键来回答同一个问题。
func (q *sqliteQueries) saveAccountTicket(ctx context.Context, account int64, ticket string, ttl time.Duration) (string, error) {
	var previous sql.NullString
	err := q.queryRow(ctx, "SELECT ticket FROM account_tickets WHERE account_id=?", account).Scan(&previous)
	if err != nil && !isNoRows(err) {
		return "", storageError(err)
	}
	if _, e := q.exec(ctx, "DELETE FROM account_tickets WHERE account_id=?", account); e != nil {
		return "", storageError(e)
	}
	var expiresArg any
	if ttl > 0 {
		expiresArg = time.Now().Add(ttl).UnixMicro()
	}
	if _, e := q.exec(ctx,
		"INSERT INTO account_tickets(ticket,account_id,expires_at) VALUES(?,?,?)", ticket, account, expiresArg); e != nil {
		return "", storageError(e)
	}
	return previous.String, nil
}

// consumeAccountTicket 核销登录票据。
//
//   - 票据不存在（未签发、已过期、已被同账号的新登录顶掉）：found=false
//   - 首次核销：登记来源地址后放行（Reused=false）
//   - 已有核销记录且来源地址相同：放行（Reused=true）
//   - 票据有效但已被别的来源核销过：found=false，避免一张票被复制到多台机器
//
// 票据在有效期内可反复核销（游戏内切频道会让客户端用同一张票重新建立连接），所以这里
// **不删除**票据行；只有 saveAccountTicket 顶号才让旧票失效。返回的 err 只表示存储
// 故障：调用方必须按"认证暂不可用"处理，不得当成放行。
func (q *sqliteQueries) consumeAccountTicket(ctx context.Context, ticket, sourceAddress string) (TicketUse, bool, error) {
	var use TicketUse
	var (
		accountID int64
		usedFrom  sql.NullString
		expires   sql.NullInt64
	)
	err := q.queryRow(ctx,
		"SELECT account_id,used_from,expires_at FROM account_tickets WHERE ticket=?", ticket).
		Scan(&accountID, &usedFrom, &expires)
	if isNoRows(err) {
		return use, false, nil
	}
	if err != nil {
		return use, false, storageError(err)
	}
	if expires.Valid && expires.Int64 <= time.Now().UnixMicro() {
		// 已过期：就地清掉，按"没有这张票"处理。
		if _, e := q.exec(ctx, "DELETE FROM account_tickets WHERE ticket=?", ticket); e != nil {
			return use, false, storageError(e)
		}
		return use, false, nil
	}
	if !usedFrom.Valid || usedFrom.String == "" {
		if _, e := q.exec(ctx, "UPDATE account_tickets SET used_from=? WHERE ticket=?", sourceAddress, ticket); e != nil {
			return use, false, storageError(e)
		}
		return TicketUse{AccountID: accountID}, true, nil
	}
	if usedFrom.String != sourceAddress {
		return use, false, nil
	}
	return TicketUse{AccountID: accountID, Reused: true}, true, nil
}

// handle 取出生效中的 SQLite 查询句柄。存储层只有这一个引擎，取不到就是配置问题。
func (s *Store) handle() (*sqliteQueries, error) {
	eng, ok := s.engine.(*sqliteEngine)
	if !ok || eng.q == nil {
		return nil, errors.New("账号认证需要启用 SQLite 存档")
	}
	return eng.q, nil
}

// writeTx 在一次写事务里跑 fn。票据的"删旧插新"与"读来源再登记来源"都必须原子，
// 事务句柄上的 sqliteTx.queries() 返回的是 querySet 接口，所以这里断回具体类型。
func (s *Store) writeTx(ctx context.Context, fn func(*sqliteQueries) error) error {
	return inTx(ctx, s.engine, func(tx txHandle) error {
		st, ok := tx.(*sqliteTx)
		if !ok {
			return errors.New("账号认证需要启用 SQLite 存档")
		}
		return fn(st.q)
	})
}

// CreateAccount 见 (*sqliteQueries).createAccount。
func (s *Store) CreateAccount(ctx context.Context, username, passwordHash string) (int64, error) {
	if username == "" || passwordHash == "" {
		return 0, errors.New("账号名与口令摘要都不可为空")
	}
	q, err := s.handle()
	if err != nil {
		return 0, err
	}
	return q.createAccount(ctx, username, passwordHash)
}

// AccountByUsername 按用户名读账号行；不存在时返回 ErrAccountNotFound。
func (s *Store) AccountByUsername(ctx context.Context, username string) (AccountRecord, error) {
	q, err := s.handle()
	if err != nil {
		return AccountRecord{}, err
	}
	return q.accountByUsername(ctx, username)
}

// AccountByID 按账号 ID 读账号行；不存在时返回 ErrAccountNotFound。
func (s *Store) AccountByID(ctx context.Context, id int64) (AccountRecord, error) {
	q, err := s.handle()
	if err != nil {
		return AccountRecord{}, err
	}
	return q.accountByID(ctx, id)
}

// SetAccountPassword 见 (*sqliteQueries).setAccountPassword。
func (s *Store) SetAccountPassword(ctx context.Context, username, passwordHash string) (int64, error) {
	if username == "" || passwordHash == "" {
		return 0, errors.New("账号名与口令摘要都不可为空")
	}
	q, err := s.handle()
	if err != nil {
		return 0, err
	}
	return q.setAccountPassword(ctx, username, passwordHash)
}

// SaveAccountTicket 为账号签发新票据并让旧票据失效，返回被顶掉的旧票据。
func (s *Store) SaveAccountTicket(ctx context.Context, account int64, ticket string, ttl time.Duration) (string, error) {
	if account <= 0 || ticket == "" || ttl < 0 {
		return "", errors.New("票据签发参数无效")
	}
	var previous string
	err := s.writeTx(ctx, func(q *sqliteQueries) error {
		var e error
		previous, e = q.saveAccountTicket(ctx, account, ticket, ttl)
		return e
	})
	return previous, err
}

// ConsumeAccountTicket 核销登录票据，语义见 (*sqliteQueries).consumeAccountTicket。
func (s *Store) ConsumeAccountTicket(ctx context.Context, ticket, sourceAddress string) (TicketUse, bool, error) {
	if ticket == "" || sourceAddress == "" {
		return TicketUse{}, false, errors.New("票据核销参数无效")
	}
	var use TicketUse
	var found bool
	err := s.writeTx(ctx, func(q *sqliteQueries) error {
		var e error
		use, found, e = q.consumeAccountTicket(ctx, ticket, sourceAddress)
		return e
	})
	if err != nil {
		return TicketUse{}, false, err
	}
	return use, found, nil
}
