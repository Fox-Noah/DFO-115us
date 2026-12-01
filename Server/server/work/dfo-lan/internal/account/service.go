// Package account 实现账号注册、口令认证与登录票据签发（ADR-004）。
//
// 契约来自 docs/architecture.md 的 ADR-004：登录器账号密码只交给自建账号服务，
// 摘要用 Argon2id 加随机盐持久化到 SQLite；客户端命令行不携带口令，只携带账号服务
// 签发的票据，游戏接入端凭票据反查账号。
//
// 本包不猜任何参数：Argon2id 成本参数与票据有效期都由调用方显式给出，缺任何一项
// 都直接报错，不使用内置默认值。
//
// 账号名规则只有真源一份：internal/accountname（1..32 个 ASCII 字母、数字、_ 与 -）。
// 同一个字符串要穿过三条边界——写进 accounts 表、拼成客户端连接 payload 的第 4 段、
// 图形登录器预校验业主输入——再写一套长度/字符集校验就是 §0.2 禁止的重复规则。
package account

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"dfolan/internal/accountname"
	"dfolan/internal/database"

	"golang.org/x/crypto/argon2"
)

// 账号名规则见 internal/accountname；这里只定义口令的长度边界与票据长度。
const (
	MinPasswordLength = 3
	MaxPasswordLength = 64
)

// TicketBytes 是票据的随机字节数：16 字节即 32 个十六进制字符，与客户端启动参数
// 第 5 段（`3?ip?port?账号?<32 字符票据>?...`）的长度一致，也与 account_tickets
// 表上 CHECK(length(ticket)=32) 一致。
const TicketBytes = 16

// 对外错误。登录失败统一为 ErrInvalidCredentials，不区分"账号不存在"与
// "口令错误"，避免账号枚举。
var (
	ErrInvalidCredentials = errors.New("账号或密码不正确")
	ErrInvalidUsername    = errors.New("账号名不合法")
	ErrInvalidPassword    = errors.New("密码不合法")
	ErrNameTaken          = errors.New("账号名已被占用")
	ErrUnknownAccount     = errors.New("账号不存在")
)

// Config 是账号服务的显式配置。
type Config struct {
	Time    uint32 // Argon2id 迭代次数
	Memory  uint32 // Argon2id 内存开销（KiB）
	Threads uint8  // Argon2id 并行度
	KeyLen  uint32 // 摘要长度

	// TicketTTL 是登录票据有效期；0 表示永不过期（部署策略，见 DefaultConfig）。
	TicketTTL time.Duration
}

// DefaultConfig 返回随代码版本发布的账号策略值（Argon2id 成本参数与票据有效期）。
//
// 这些是部署策略而不是源数据：口令摘要的 PHC 串自带成本参数，既有账号的校验不受这里
// 影响，只有新注册/改密会用当前值。
//
// TicketTTL = 0（永不过期）沿用参考实现的部署口径：客户端整局只有启动参数里那一张票，
// 登录端口、所选频道端口与游戏内切频道的重连都复用它，票据过期会让切频道/重连在没有
// 重新取票的情况下失败。票据失效只剩两条路径——同账号重新登录顶掉旧票，或账号被删除。
func DefaultConfig() Config {
	return Config{
		Time:      3,
		Memory:    64 * 1024,
		Threads:   2,
		KeyLen:    32,
		TicketTTL: 0,
	}
}

// Service 把口令摘要与票据签发接到存储层上。
type Service struct {
	store *database.Store
	cfg   Config

	// newTicket 生成一张票据；测试可注入确定性实现。
	newTicket func() (string, error)
}

// NewService 校验配置并返回服务。任何一项缺失都返回错误：本服务不提供默认成本参数。
func NewService(store *database.Store, cfg Config) (*Service, error) {
	if store == nil {
		return nil, errors.New("账号服务需要存储")
	}
	if cfg.Time == 0 || cfg.Memory == 0 || cfg.Threads == 0 || cfg.KeyLen == 0 {
		return nil, errors.New("Argon2id 成本参数必须显式给出")
	}
	if cfg.TicketTTL < 0 {
		return nil, errors.New("登录票据有效期不能为负数（0 表示永不过期）")
	}
	if cfg.KeyLen < 16 {
		return nil, errors.New("口令摘要长度不小于 16 字节")
	}
	s := &Service{store: store, cfg: cfg}
	s.newTicket = func() (string, error) {
		buf := make([]byte, TicketBytes)
		if _, e := rand.Read(buf); e != nil {
			return "", e
		}
		return hex.EncodeToString(buf), nil
	}
	return s, nil
}

// Ticket 是一次成功登录的结果。
type Ticket struct {
	Value    string
	Username string
	// Expires 是票据有效期；0 表示永不过期（当前部署即如此）。
	Expires time.Duration
	// Replaced 是被本次登录顶掉的旧票据（没有时为空串）。调用方据此断开旧连接。
	Replaced string
}

// ValidUsername 报告账号名是否满足 internal/accountname 的单一条规则。
func ValidUsername(name string) bool { return accountname.Valid(name) }

// ValidPassword 报告口令是否满足长度要求且不含空白字符。
func ValidPassword(password string) bool {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return false
	}
	return !strings.ContainsAny(password, " \t\r\n")
}

// Register 创建正式账号（development_only=0）。
func (s *Service) Register(ctx context.Context, username, password string) (int64, error) {
	if !ValidUsername(username) {
		return 0, ErrInvalidUsername
	}
	if !ValidPassword(password) {
		return 0, ErrInvalidPassword
	}
	encoded, e := s.hash(password)
	if e != nil {
		return 0, e
	}
	id, e := s.store.CreateAccount(ctx, username, encoded)
	if errors.Is(e, database.ErrAccountExists) {
		return 0, ErrNameTaken
	}
	return id, e
}

// Login 校验口令并签发票据；同账号此前签发的票据立即失效。
// 还没有口令摘要的账号只接受空口令（见下面的判据）。
func (s *Service) Login(ctx context.Context, username, password string) (Ticket, error) {
	var out Ticket
	record, e := s.store.AccountByUsername(ctx, username)
	if errors.Is(e, database.ErrAccountNotFound) {
		return out, ErrInvalidCredentials
	}
	if e != nil {
		return out, e
	}
	// 摘要为空 = 这个账号本来没有口令（认证开启前由登录包自动建立的那批 development_only
	// 账号，角色存档都挂在它们上面）：空口令放行，报了口令反而拒 —— 账号没有口令却报出
	// 一段口令说明调用方认错人了，与 SetPassword 对 old_password 用的同一条判据。
	// 摘要非空时按串里记录的 Argon2id 参数重算比对，空口令必然对不上。
	if record.PasswordHash == "" {
		if password != "" {
			return out, ErrInvalidCredentials
		}
	} else {
		ok, e := s.verify(record.PasswordHash, password)
		if e != nil {
			return out, e
		}
		if !ok {
			return out, ErrInvalidCredentials
		}
	}
	ticket, e := s.newTicket()
	if e != nil {
		return out, e
	}
	replaced, e := s.store.SaveAccountTicket(ctx, record.ID, ticket, s.cfg.TicketTTL)
	if e != nil {
		return out, e
	}
	out = Ticket{Value: ticket, Username: record.Username, Expires: s.cfg.TicketTTL, Replaced: replaced}
	return out, nil
}

// SetPassword 为既有账号改口令；还没有口令的账号（认证开启前由登录包自动建立的开发账号，
// 摘要为空）走的是"首次设置"。
//
// 为什么必须验旧口令：这条接口和取票接口一起对局域网开放，不验旧口令就等于任何能连到端口
// 的人都能给任意账号设一个新口令、再据此取票登录别人的角色。所以摘要非空时只接受**正确的
// 旧口令**，一律回 ErrInvalidCredentials（与登录失败同一答案，不区分"账号错/口令错"）。
//
// 摘要为空时允许首次设置，且此时 oldPassword 必须留空：账号本来没有口令，却报出一段旧口令
// 说明调用方认错人了，放行等于把"猜空口令"变成一条通路。
//
// 存档兼容：两条路径都不换账号名，UPDATE 只动 password_hash / development_only，
// 角色与存档仍挂在同一行 accounts 上。账号不存在时返回 ErrUnknownAccount。
func (s *Service) SetPassword(ctx context.Context, username, oldPassword, password string) (int64, error) {
	if !ValidUsername(username) {
		return 0, ErrInvalidUsername
	}
	if !ValidPassword(password) {
		return 0, ErrInvalidPassword
	}
	record, e := s.store.AccountByUsername(ctx, username)
	if errors.Is(e, database.ErrAccountNotFound) {
		return 0, ErrUnknownAccount
	}
	if e != nil {
		return 0, e
	}
	if record.PasswordHash != "" {
		ok, e := s.verify(record.PasswordHash, oldPassword)
		if e != nil {
			return 0, e
		}
		if !ok {
			return 0, ErrInvalidCredentials
		}
	} else if oldPassword != "" {
		return 0, ErrInvalidCredentials
	}
	encoded, e := s.hash(password)
	if e != nil {
		return 0, e
	}
	id, e := s.store.SetAccountPassword(ctx, username, encoded)
	if errors.Is(e, database.ErrAccountNotFound) {
		return 0, ErrUnknownAccount
	}
	return id, e
}

// ConsumeTicket 核销登录票据并返回它所属的账号行。
//
// 票据在签发 TTL 内有效，可反复核销：客户端一局只有启动参数里那一张票，登录端口、
// 所选频道端口与游戏内切换频道时的重新连接都会携带它。同一来源之外的机器拿同一张票
// 仍被拒绝；同账号重新登录会顶掉旧票。found=false 表示票据不存在、已过期、已被顶掉，
// 或已被别的来源用掉。
//
// 它不做任何口令运算，因此游戏接入端可以直接调用。
func ConsumeTicket(ctx context.Context, store *database.Store, ticket, sourceAddress string) (database.AccountRecord, database.TicketUse, bool, error) {
	var record database.AccountRecord
	if store == nil {
		return record, database.TicketUse{}, false, errors.New("账号查询需要存储")
	}
	use, found, e := store.ConsumeAccountTicket(ctx, ticket, sourceAddress)
	if e != nil || !found {
		return record, use, false, e
	}
	record, e = store.AccountByID(ctx, use.AccountID)
	if errors.Is(e, database.ErrAccountNotFound) {
		return record, use, false, nil
	}
	if e != nil {
		return record, use, false, e
	}
	return record, use, true, nil
}

// hash 把口令编码成 PHC 串：$argon2id$v=19$m=..,t=..,p=..$<salt>$<digest>。
func (s *Service) hash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return "", e
	}
	digest := argon2.IDKey([]byte(password), salt, s.cfg.Time, s.cfg.Memory, s.cfg.Threads, s.cfg.KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, s.cfg.Memory, s.cfg.Time, s.cfg.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest)), nil
}

// verify 按 PHC 串里记录的参数重算摘要并做常量时间比较。
func (s *Service) verify(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("口令摘要格式非法")
	}
	var version int
	if _, e := fmt.Sscanf(parts[2], "v=%d", &version); e != nil || version != argon2.Version {
		return false, errors.New("口令摘要版本不受支持")
	}
	var memory, timeCost uint32
	var threads uint8
	if _, e := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); e != nil {
		return false, errors.New("口令摘要参数非法")
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	if e != nil {
		return false, errors.New("口令摘要盐值非法")
	}
	want, e := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil {
		return false, errors.New("口令摘要内容非法")
	}
	if memory == 0 || timeCost == 0 || threads == 0 || len(salt) == 0 || len(want) == 0 {
		return false, errors.New("口令摘要参数非法")
	}
	got := argon2.IDKey([]byte(password), salt, timeCost, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
