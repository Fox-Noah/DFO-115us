package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dfolan/internal/database"
)

// 测试用的 Argon2id 成本参数：只要合法且便宜，判据与生产一致（摘要串自带参数，
// 校验按串里的值重算）。
func testConfig() Config {
	return Config{Time: 1, Memory: 64, Threads: 1, KeyLen: 32, TicketTTL: 0}
}

func newTestService(t *testing.T) (*Service, *database.Store) {
	t.Helper()
	ctx := context.Background()
	store, err := database.Open(ctx, database.Config{
		Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "accounts.sqlite3"),
	})
	if err != nil {
		t.Fatalf("创建测试库失败：%v", err)
	}
	t.Cleanup(store.Close)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("建表失败：%v", err)
	}
	service, err := NewService(store, testConfig())
	if err != nil {
		t.Fatalf("创建账号服务失败：%v", err)
	}
	return service, store
}

// 服务不接受任何隐式成本参数：缺一项就报错，不用内置默认值补。
func TestNewServiceRequiresExplicitCostParameters(t *testing.T) {
	_, store := newTestService(t)
	for name, cfg := range map[string]Config{
		"缺迭代次数":  {Memory: 64, Threads: 1, KeyLen: 32},
		"缺内存开销":  {Time: 1, Threads: 1, KeyLen: 32},
		"缺并行度":   {Time: 1, Memory: 64, KeyLen: 32},
		"缺摘要长度":  {Time: 1, Memory: 64, Threads: 1},
		"摘要过短":   {Time: 1, Memory: 64, Threads: 1, KeyLen: 8},
		"负有效期":   {Time: 1, Memory: 64, Threads: 1, KeyLen: 32, TicketTTL: -time.Second},
		"没有存储":   {},
	} {
		if name == "没有存储" {
			if _, err := NewService(nil, testConfig()); err == nil {
				t.Fatal("没有存储必须报错")
			}
			continue
		}
		if _, err := NewService(store, cfg); err == nil {
			t.Errorf("%s：NewService 竟然成功了", name)
		}
	}
}

// 注册 → 登录 → 票据；口令摘要写成 PHC 串，登录失败不区分账号不存在与口令错误。
func TestRegisterAndLoginIssueTicket(t *testing.T) {
	ctx := context.Background()
	service, store := newTestService(t)

	id, err := service.Register(ctx, "duke", "swordmaster2026")
	if err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	record, err := store.AccountByUsername(ctx, "duke")
	if err != nil {
		t.Fatalf("注册后读不回账号：%v", err)
	}
	if record.ID != id || record.DevelopmentOnly {
		t.Fatalf("注册的必须是正式账号：%+v", record)
	}
	if !strings.HasPrefix(record.PasswordHash, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("口令摘要不是带参数的 PHC 串：%q", record.PasswordHash)
	}
	if strings.Contains(record.PasswordHash, "swordmaster2026") {
		t.Fatal("摘要里出现了口令明文")
	}

	ticket, err := service.Login(ctx, "duke", "swordmaster2026")
	if err != nil {
		t.Fatalf("登录失败：%v", err)
	}
	if len(ticket.Value) != TicketBytes*2 || ticket.Username != "duke" || ticket.Replaced != "" || ticket.Expires != 0 {
		t.Fatalf("票据结果不对：%+v", ticket)
	}
	if strings.ToLower(ticket.Value) != ticket.Value {
		t.Fatalf("票据必须是小写十六进制，才能和登录包里那 32 个字符逐字节相等：%q", ticket.Value)
	}

	// 同一账号再登录：旧票立即失效，这正是顶号路径。
	again, err := service.Login(ctx, "duke", "swordmaster2026")
	if err != nil {
		t.Fatalf("第二次登录失败：%v", err)
	}
	if again.Replaced != ticket.Value {
		t.Fatalf("第二次登录没报告被顶掉的旧票：%+v", again)
	}
	if _, _, found, err := ConsumeTicket(ctx, store, ticket.Value, "127.0.0.1"); err != nil || found {
		t.Fatalf("被顶掉的旧票必须核销不掉：found=%v err=%v", found, err)
	}
}

// 登录失败的四条路都是同一个错误，避免把"账号存在"这件事泄露出去。
func TestLoginRefusesWithoutLeakingAccountExistence(t *testing.T) {
	ctx := context.Background()
	service, store := newTestService(t)
	if _, err := service.Register(ctx, "duke", "swordmaster2026"); err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	// 认证开启前自动建立的开发账号没有口令摘要，是业主 2026-11-01 定下的空口令登录入口。
	devID, err := store.DevelopmentAccount(ctx, "probe")
	if err != nil {
		t.Fatalf("建开发账号失败：%v", err)
	}

	for name, args := range map[string][2]string{
		"账号不存在":      {"nobody", "swordmaster2026"},
		"不存在的账号空口令":   {"nobody", ""},
		"口令错误":        {"duke", "swordmaster2025"},
		"有口令却空口令":     {"duke", ""},
		"无口令账号报了口令":   {"probe", "swordmaster2026"},
	} {
		if _, err := service.Login(ctx, args[0], args[1]); err != ErrInvalidCredentials {
			t.Errorf("%s：Login = %v，want ErrInvalidCredentials", name, err)
		}
	}
	// 摘要为空的账号只有空口令能过，票签在它自己的账号行上 —— 存档归属不变。
	devTicket, err := service.Login(ctx, "probe", "")
	if err != nil {
		t.Fatalf("无口令账号空口令登录应放行：%v", err)
	}
	if devTicket.Username != "probe" || len(devTicket.Value) != TicketBytes*2 {
		t.Fatalf("无口令账号的票据结果不对：%+v", devTicket)
	}
	bound, _, found, err := ConsumeTicket(ctx, store, devTicket.Value, "127.0.0.1")
	if err != nil || !found || bound.ID != devID {
		t.Fatalf("空口令签发的票必须核销到同一个账号行：bound=%d want=%d found=%v err=%v", bound.ID, devID, found, err)
	}
	// 开发账号靠设口令升级，不换账号名、不动它已有的存档归属。摘要为空时是首次设置，
	// 旧口令必须留空。
	id, err := service.SetPassword(ctx, "probe", "", "swordmaster2026")
	if err != nil {
		t.Fatalf("给开发账号设口令失败：%v", err)
	}
	if id != devID {
		t.Fatalf("升级换了账号 ID：%d != %d", id, devID)
	}
	if _, err := service.Login(ctx, "probe", "swordmaster2026"); err != nil {
		t.Fatalf("升级后应能登录：%v", err)
	}
	if _, err := service.SetPassword(ctx, "nobody", "", "swordmaster2026"); err != ErrUnknownAccount {
		t.Fatalf("账号不存在应返回 ErrUnknownAccount，拿到 %v", err)
	}
	// 已经有口令的账号改口令必须带正确旧口令：这条接口和取票接口一起对局域网开放，
	// 不验旧口令等于任何人都能接管别人的账号。
	if _, err := service.SetPassword(ctx, "probe", "", "swordmaster2027"); err != ErrInvalidCredentials {
		t.Fatalf("缺旧口令应返回 ErrInvalidCredentials，拿到 %v", err)
	}
	if _, err := service.SetPassword(ctx, "probe", "swordmaster9999", "swordmaster2027"); err != ErrInvalidCredentials {
		t.Fatalf("旧口令错应返回 ErrInvalidCredentials，拿到 %v", err)
	}
	if _, err := service.SetPassword(ctx, "probe", "swordmaster2026", "swordmaster2027"); err != nil {
		t.Fatalf("带正确旧口令应能改口令：%v", err)
	}
	if _, err := service.Login(ctx, "probe", "swordmaster2026"); err != ErrInvalidCredentials {
		t.Fatalf("改过之后旧口令应已失效，拿到 %v", err)
	}
	if _, err := service.Login(ctx, "probe", "swordmaster2027"); err != nil {
		t.Fatalf("新口令应能登录：%v", err)
	}
	// 没口令的账号却报了旧口令：说明调用方认错人了，不按"跳过校验"处理。
	if _, err := store.DevelopmentAccount(ctx, "solo"); err != nil {
		t.Fatalf("建开发账号失败：%v", err)
	}
	if _, err := service.SetPassword(ctx, "solo", "随便一段", "swordmaster2027"); err != ErrInvalidCredentials {
		t.Fatalf("无口令账号报了旧口令应返回 ErrInvalidCredentials，拿到 %v", err)
	}
	if _, err := service.SetPassword(ctx, "solo", "", "swordmaster2027"); err != nil {
		t.Fatalf("无口令账号首次设置应放行：%v", err)
	}
	// 已有口令的账号带错旧口令同样拒（这条接口不能变成"知道账号名就能改"）。
	if _, err := service.SetPassword(ctx, "duke", "不对的旧口令", "swordmaster2027"); err != ErrInvalidCredentials {
		t.Fatalf("注册账号旧口令错应返回 ErrInvalidCredentials，拿到 %v", err)
	}
	// 新口令不合规则时也不许绕过旧口令校验（先验旧口令的次序在规则之后，
	// 这里确认两条判据都在）。
	if _, err := service.SetPassword(ctx, "probe", "swordmaster2027", "ab"); err != ErrInvalidPassword {
		t.Fatalf("新口令过短应返回 ErrInvalidPassword，拿到 %v", err)
	}
}

// 账号名规则只有 internal/accountname 一份；口令长度与空白另有判据。
func TestRegisterInputRules(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t)
	for _, name := range []string{"", "玩家", "probe?2", "a b", strings.Repeat("x", 33)} {
		if _, err := service.Register(ctx, name, "swordmaster2026"); err != ErrInvalidUsername {
			t.Errorf("账号名 %q：Register = %v，want ErrInvalidUsername", name, err)
		}
	}
	for _, password := range []string{"", "ab", strings.Repeat("x", 65), "has space 8"} {
		if _, err := service.Register(ctx, "duke", password); err != ErrInvalidPassword {
			t.Errorf("口令 %q：Register = %v，want ErrInvalidPassword", password, err)
		}
	}
	if _, err := service.Register(ctx, "duke", "swordmaster2026"); err != nil {
		t.Fatalf("首次注册失败：%v", err)
	}
	if _, err := service.Register(ctx, "duke", "swordmaster2027"); err != ErrNameTaken {
		t.Fatalf("重名注册应返回 ErrNameTaken，拿到 %v", err)
	}
}

// 票据可反复核销（切频道会重连），但只对首次登记的那台机器开放。
func TestConsumeTicketBindsSource(t *testing.T) {
	ctx := context.Background()
	service, store := newTestService(t)
	if _, err := service.Register(ctx, "duke", "swordmaster2026"); err != nil {
		t.Fatalf("注册失败：%v", err)
	}
	issued, err := service.Login(ctx, "duke", "swordmaster2026")
	if err != nil {
		t.Fatalf("登录失败：%v", err)
	}

	record, use, found, err := ConsumeTicket(ctx, store, issued.Value, "192.168.1.20")
	if err != nil || !found || use.Reused {
		t.Fatalf("首次核销应放行：found=%v err=%v", found, err)
	}
	if record.Username != "duke" || use.AccountID != record.ID {
		t.Fatalf("核销结果指向了别的账号：%+v %+v", record, use)
	}
	if _, use, found, err = ConsumeTicket(ctx, store, issued.Value, "192.168.1.20"); err != nil || !found || !use.Reused {
		t.Fatalf("同机重连（切频道）必须复用放行：found=%v err=%v", found, err)
	}
	if _, _, found, err = ConsumeTicket(ctx, store, issued.Value, "192.168.1.21"); err != nil || found {
		t.Fatalf("别的机器拿同一张票必须拒绝：found=%v err=%v", found, err)
	}
	// 存储不可用要报错，不能当成"这张票无效"放行，也不能当成服务正常。
	if _, _, _, err = ConsumeTicket(ctx, nil, issued.Value, "192.168.1.20"); err == nil {
		t.Fatal("没有存储时 ConsumeTicket 必须报错")
	}
}

func post(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s 失败：%v", url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	dec := json.NewDecoder(resp.Body)
	if e := dec.Decode(&out); e != nil && resp.StatusCode == http.StatusOK {
		t.Fatalf("解不开应答：%v", e)
	}
	return resp.StatusCode, out
}

// 账号接口：注册、取票、给既有账号设口令、健康检查；请求体只接受一个已知字段的 JSON 对象。
func TestHTTPAccountAPI(t *testing.T) {
	ctx := context.Background()
	service, store := newTestService(t)
	cfg := DefaultHTTPConfig()
	cfg.Listen = "127.0.0.1:0" // 这里只测处理链，监听地址由 httptest 自己给
	handler, err := service.HTTPHandler(cfg)
	if err != nil {
		t.Fatalf("接口装配失败：%v", err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	if status, body := post(t, server.URL+"/api/healthz", "{}"); status != http.StatusOK {
		t.Fatalf("healthz = %d %v", status, body)
	}
	status, body := post(t, server.URL+"/api/account/register", `{"username":"duke","password":"swordmaster2026"}`)
	if status != http.StatusCreated || body["username"] != "duke" {
		t.Fatalf("注册应答 = %d %v", status, body)
	}
	if _, ok := body["account_id"]; !ok {
		t.Fatalf("注册应答没有 account_id：%v", body)
	}
	status, body = post(t, server.URL+"/api/account/register", `{"username":"duke","password":"swordmaster2027"}`)
	if status != http.StatusConflict {
		t.Fatalf("重名注册 = %d %v，want 409", status, body)
	}
	status, body = post(t, server.URL+"/api/account/login", `{"username":"duke","password":"swordmaster2026"}`)
	ticket, _ := body["ticket"].(string)
	if status != http.StatusOK || len(ticket) != TicketBytes*2 || body["expires_seconds"] != float64(0) {
		t.Fatalf("登录应答 = %d %v", status, body)
	}
	if _, _, found, err := ConsumeTicket(ctx, store, ticket, "127.0.0.1"); err != nil || !found {
		t.Fatalf("接口签发的票据在接入端核销不掉：found=%v err=%v", found, err)
	}

	status, body = post(t, server.URL+"/api/account/login", `{"username":"duke","password":"wrongpassword"}`)
	if status != http.StatusUnauthorized {
		t.Fatalf("错口令登录 = %d %v，want 401", status, body)
	}
	// 认证开启前自动建立的开发账号，用同一个接口设口令就能变成可登录账号。
	if _, err := store.DevelopmentAccount(ctx, "probe"); err != nil {
		t.Fatalf("建开发账号失败：%v", err)
	}
	// 还没设口令的账号，空口令请求体就能取到票（登录器口令栏空回车是合法输入）。
	status, body = post(t, server.URL+"/api/account/login", `{"username":"probe","password":""}`)
	ticket, _ = body["ticket"].(string)
	if status != http.StatusOK || len(ticket) != TicketBytes*2 {
		t.Fatalf("无口令账号空口令登录 = %d %v，want 200 与 32 位票据", status, body)
	}
	if _, _, found, err := ConsumeTicket(ctx, store, ticket, "127.0.0.1"); err != nil || !found {
		t.Fatalf("空口令签发的票据在接入端核销不掉：found=%v err=%v", found, err)
	}
	status, _ = post(t, server.URL+"/api/account/password", `{"username":"probe","password":"swordmaster2026"}`)
	if status != http.StatusOK {
		t.Fatalf("无口令账号首次设置应答 = %d", status)
	}
	if _, err := service.Login(ctx, "probe", "swordmaster2026"); err != nil {
		t.Fatalf("设完口令应能登录：%v", err)
	}
	if status, _ = post(t, server.URL+"/api/account/login", `{"username":"probe","password":""}`); status != http.StatusUnauthorized {
		t.Fatalf("设过口令之后空口令登录 = %d，want 401", status)
	}
	// 已经有口令之后，改口令必须带正确旧口令：缺字段和带错值都只给 401，
	// 不能让人知道这个账号存在与否。
	for name, body := range map[string]string{
		"缺旧口令": `{"username":"probe","password":"swordmaster2027"}`,
		"旧口令错": `{"username":"probe","old_password":"swordmaster9999","password":"swordmaster2027"}`,
	} {
		if status, _ = post(t, server.URL+"/api/account/password", body); status != http.StatusUnauthorized {
			t.Fatalf("%s：改口令 = %d，want 401", name, status)
		}
	}
	if status, _ = post(t, server.URL+"/api/account/password",
		`{"username":"probe","old_password":"swordmaster2026","password":"swordmaster2027"}`); status != http.StatusOK {
		t.Fatalf("带正确旧口令改口令 = %d，want 200", status)
	}
	status, _ = post(t, server.URL+"/api/account/password", `{"username":"nobody","password":"swordmaster2026"}`)
	if status != http.StatusNotFound {
		t.Fatalf("不存在的账号设口令 = %d，want 404", status)
	}
	status, _ = post(t, server.URL+"/api/account/login", `{"username":"duke","password":"swordmaster2026","old_password":"x"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("登录请求体多带 old_password 必须 400，拿到 %d", status)
	}

	status, _ = post(t, server.URL+"/api/account/login", `{"username":"duke","password":"swordmaster2026","admin":true}`)
	if status != http.StatusBadRequest {
		t.Fatalf("多带未知字段必须 400，拿到 %d", status)
	}
	status, _ = post(t, server.URL+"/api/account/login", `{"username":"duke","password":"swordmaster2026"} {"username":"duke","password":"swordmaster2026"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("请求体里塞第二个 JSON 必须 400，拿到 %d", status)
	}
	resp, err := http.Post(server.URL+"/api/account/login", "application/json",
		strings.NewReader(`{"username":"duke","password":"`+strings.Repeat("x", maxRequestBody)+`"}`))
	if err != nil {
		t.Fatalf("超长请求体发送失败：%v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("超过 maxRequestBody 的请求体必须 400，拿到 %d", resp.StatusCode)
	}
	// GET 不是这个接口的写法。
	getResp, err := http.Get(server.URL + "/api/account/login")
	if err != nil {
		t.Fatalf("GET 失败：%v", err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET 登录 = %d，want 400", getResp.StatusCode)
	}
}

// 部署参数缺了就报错，不静默取默认值；TLS 材料必须成对（ADR-004）。
func TestHTTPConfigValidation(t *testing.T) {
	service, _ := newTestService(t)
	base := DefaultHTTPConfig()
	for name, mutate := range map[string]func(*HTTPConfig){
		"没有监听地址":  func(c *HTTPConfig) { c.Listen = "" },
		"并发上限非正":  func(c *HTTPConfig) { c.MaxConcurrentAuth = 0 },
		"只给证书":     func(c *HTTPConfig) { c.TLSCertFile = "server.crt" },
		"只给私钥":     func(c *HTTPConfig) { c.TLSKeyFile = "server.key" },
	} {
		cfg := base
		mutate(&cfg)
		if _, err := service.HTTPHandler(cfg); err == nil {
			t.Errorf("%s：HTTPHandler 竟然装配成功了", name)
		}
	}
	if _, err := service.HTTPHandler(base); err != nil {
		t.Fatalf("默认配置装配失败：%v", err)
	}
	// StartHTTP 监听失败要当场报错，而不是留下一个取不到票的认证剖面。
	cfg := base
	cfg.Listen = "256.256.256.256:1"
	if _, err := service.StartHTTP(cfg); err == nil {
		t.Fatal("监听地址非法时 StartHTTP 必须报错")
	}
}

// 摘要串里记录的参数才是校验依据：换一组成本参数也要能验通过去注册的口令。
func TestVerifyUsesParametersStoredInPHCString(t *testing.T) {
	service, _ := newTestService(t)
	encoded, err := service.hash("swordmaster2026")
	if err != nil {
		t.Fatalf("摘要失败：%v", err)
	}
	// 另一个"服务"用不同的成本参数，仍按串里的 m/t/p 重算。
	other, err := NewService(mustStore(t), Config{Time: 2, Memory: 128, Threads: 1, KeyLen: 32})
	if err != nil {
		t.Fatalf("创建第二个服务失败：%v", err)
	}
	ok, err := other.verify(encoded, "swordmaster2026")
	if err != nil || !ok {
		t.Fatalf("按串内参数校验失败：ok=%v err=%v", ok, err)
	}
	if ok, _ = other.verify(encoded, "swordmaster2027"); ok {
		t.Fatal("错口令不该通过")
	}
	for _, bad := range []string{"", "not$argon2", "$argon2id$v=19$m=0,t=1,p=1$c2FsdA$ZGln",
		"$argon2id$v=99$m=64,t=1,p=1$c2FsdA$ZGln", "$argon2id$v=19$m=64,t=1,p=1$!!$ZGln"} {
		if _, err := other.verify(bad, "swordmaster2026"); err == nil {
			t.Errorf("摘要 %q 被判为合法", bad)
		}
	}
}

func mustStore(t *testing.T) *database.Store {
	t.Helper()
	store, err := database.Open(context.Background(), database.Config{
		Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "second.sqlite3"),
	})
	if err != nil {
		t.Fatalf("创建测试库失败：%v", err)
	}
	t.Cleanup(store.Close)
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("建表失败：%v", err)
	}
	return store
}

// 写路径的原子性：一次签发同时删旧插新，异常输入不能把表写花。
func TestSaveAccountTicketKeepsOneRowPerAccount(t *testing.T) {
	ctx := context.Background()
	store := mustStore(t)
	id, err := store.DevelopmentAccount(ctx, "duke")
	if err != nil {
		t.Fatalf("建账号失败：%v", err)
	}
	var previous string
	for i := 0; i < 5; i++ {
		ticket := strings.Repeat(string(rune('a'+i)), TicketBytes*2)
		previous, err = store.SaveAccountTicket(ctx, id, ticket, time.Hour)
		if err != nil {
			t.Fatalf("第 %d 次签发失败：%v", i, err)
		}
	}
	// 第 5 次签发（e）顶掉的是第 4 次那张（d）。
	if want := strings.Repeat("d", TicketBytes*2); previous != want {
		t.Fatalf("最后一次签发的旧票应是 %q，拿到 %q", want, previous)
	}
	// 只有最后一张票还能核销，其余都被顶掉了。
	if _, found, err := store.ConsumeAccountTicket(ctx, strings.Repeat("a", TicketBytes*2), "127.0.0.1"); err != nil || found {
		t.Fatalf("最早的票据必须失效：found=%v err=%v", found, err)
	}
	if _, found, err := store.ConsumeAccountTicket(ctx, strings.Repeat("e", TicketBytes*2), "127.0.0.1"); err != nil || !found {
		t.Fatalf("最后一张票据必须可用：found=%v err=%v", found, err)
	}
}
