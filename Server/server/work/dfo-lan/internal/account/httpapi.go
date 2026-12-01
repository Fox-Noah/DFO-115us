package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"dfolan/internal/accountname"
)

// 账号 HTTP 接口：登录器用它注册账号、领取登录票据。
//
//	POST /api/account/register  {"username","password"} → 201 {"account_id","username"}
//	POST /api/account/login     {"username","password"} → 200 {"ticket","username","expires_seconds"}
//	POST /api/account/password  {"username","password"} → 200 {"account_id","username"}（给既有开发账号设口令）
//	GET  /api/healthz                                   → 200 {"status":"ok"}
//
// 由服务端进程在账号认证剖面下直接对外（见 cmd/wireprobe/bootstrap.go），部署时不需要
// 第二个 exe。日志不写口令、也不写票据全文（ADR-004 与「非功能要求」条目）。

// maxRequestBody 是请求体上限：账号与口令加起来远小于这个数，超出的一律拒绝，
// 避免无界读取。
const maxRequestBody = 4 << 10

// authRequestTimeout 是单次注册/登录从读体到写答的总上限（ADR：账号 API 使用有限超时）。
const authRequestTimeout = 15 * time.Second

type registerRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// passwordRequest 是改口令的请求体。old_password 是必填的凭据：账号已经有口令时
// 只有它对了才让改（Service.SetPassword）。摘要为空的首次设置要留空。
type passwordRequest struct {
	Username    string `json:"username"`
	OldPassword string `json:"old_password"`
	Password    string `json:"password"`
}

type loginResponse struct {
	Ticket         string `json:"ticket"`
	Username       string `json:"username"`
	ExpiresSeconds int64  `json:"expires_seconds"`
}

// HTTPConfig 是账号接口的部署策略。
type HTTPConfig struct {
	// Listen 是账号接口的监听地址（host:port）。登录器按这个地址取票。
	Listen string
	// MaxConcurrentAuth 是同时进行的注册/登录请求上限：Argon2id 按设计吃内存，
	// 不限并发时少量请求就能把服务端内存耗尽（ADR-004 的非功能要求）。
	MaxConcurrentAuth int
	// TLSCertFile / TLSKeyFile 是 ADR-004 要求的 TLS 信任材料，由服主分发。
	// 两者同时给出才启用 HTTPS；只给一个视为配置残缺，直接报错，不静默降级成明文。
	// 两者都留空才是明文 HTTP（当前局域网部署口径），启动时会打印一条缺口提示。
	TLSCertFile string
	TLSKeyFile  string
}

// DefaultHTTPConfig 返回随代码版本发布的账号接口策略值。
//
// 监听地址与并发上限在参考实现里来自独立服务的命令行，合并进服务端后随代码发布
// （与 internal/channelrefresh.DefaultConfig 同一处理方式）；7301 沿用参考树里
// 登录器已经写死的地址，改它要同时改登录器。TLS 材料默认不启用，见 HTTPConfig 注释。
func DefaultHTTPConfig() HTTPConfig {
	return HTTPConfig{Listen: "0.0.0.0:7301", MaxConcurrentAuth: 4}
}

// validate 检查部署参数的完整性：这里没有"缺了就取个默认值"的分支。
func (c HTTPConfig) validate() error {
	if c.Listen == "" {
		return errors.New("账号接口需要监听地址")
	}
	if c.MaxConcurrentAuth <= 0 {
		return errors.New("账号接口并发上限必须为正数")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return errors.New("账号接口的 TLS 证书与私钥必须同时给出（ADR-004）")
	}
	return nil
}

// HTTPHandler 返回账号接口的处理链。
func (s *Service) HTTPHandler(cfg HTTPConfig) (http.Handler, error) {
	if s == nil {
		return nil, errors.New("账号接口需要账号服务")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	api := &httpAPI{accounts: s, authSlots: make(chan struct{}, cfg.MaxConcurrentAuth)}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/account/register", api.register)
	mux.HandleFunc("/api/account/login", api.login)
	mux.HandleFunc("/api/account/password", api.setPassword)
	mux.HandleFunc("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux, nil
}

// StartHTTP 监听 cfg.Listen 并在后台服务账号接口。监听失败直接返回错误，让启动器
// 当场失败，而不是留下一个"认证已开启但取不到票"的剖面。
//
// 返回的 server 交给调用方在进程退出时 Shutdown（生命周期跟着服务端，见
// cmd/wireprobe/bootstrap.go 的 runtimeCleanup）；这里不接启动期的 ctx，因为准备阶段
// 的上下文一返回就结束，会把接口一起关掉。
func (s *Service) StartHTTP(cfg HTTPConfig) (*http.Server, error) {
	handler, err := s.HTTPHandler(cfg)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("账号接口监听 %s 失败: %w", cfg.Listen, err)
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8192,
	}
	go func() {
		var e error
		if cfg.TLSCertFile != "" {
			e = server.ServeTLS(ln, cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			log.Printf("account: 账号接口按明文 HTTP 提供（addr=%s）；ADR-004 的 TLS 材料未配置", cfg.Listen)
			e = server.Serve(ln)
		}
		if e != nil && !errors.Is(e, http.ErrServerClosed) {
			log.Printf("account: 账号接口退出：%v", e)
		}
	}()
	return server, nil
}

type httpAPI struct {
	accounts  *Service
	authSlots chan struct{}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, reason string) {
	writeJSON(w, status, map[string]string{"error": reason})
}

// decodeBody 只接受一个 POST 的 JSON 对象，并在读之前就把请求体限制在 maxRequestBody 内。
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Method != http.MethodPost {
		return fmt.Errorf("只接受 POST")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// 多带一个对象的请求体（例如把口令塞在第二个 JSON 后面）必须整体失败。
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("请求体只能有一个 JSON 对象")
	}
	return nil
}

// withAuthSlot 限制同时进行的口令哈希数量，并把整次请求框在有限超时里。
func (a *httpAPI) withAuthSlot(w http.ResponseWriter, r *http.Request, fn func(context.Context)) {
	select {
	case a.authSlots <- struct{}{}:
		defer func() { <-a.authSlots }()
	default:
		writeError(w, http.StatusServiceUnavailable, "认证繁忙，请稍后重试")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), authRequestTimeout)
	defer cancel()
	fn(ctx)
}

func (a *httpAPI) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	a.withAuthSlot(w, r, func(ctx context.Context) {
		id, err := a.accounts.Register(ctx, req.Username, req.Password)
		switch {
		case errors.Is(err, ErrNameTaken):
			writeError(w, http.StatusConflict, "账号名已被占用")
		case errors.Is(err, ErrInvalidUsername):
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("账号名需为 1-%d 位 ASCII 字母、数字、下划线或连字符", accountname.MaxLength))
		case errors.Is(err, ErrInvalidPassword):
			writeError(w, http.StatusBadRequest, fmt.Sprintf("密码需为 %d-%d 位且不含空白字符", MinPasswordLength, MaxPasswordLength))
		case err != nil:
			log.Printf("注册失败 username=%s error=%v", req.Username, err)
			writeError(w, http.StatusServiceUnavailable, "账号服务暂不可用")
		default:
			log.Printf("注册成功 username=%s account_id=%d", req.Username, id)
			writeJSON(w, http.StatusCreated, map[string]any{"account_id": id, "username": req.Username})
		}
	})
}

func (a *httpAPI) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	a.withAuthSlot(w, r, func(ctx context.Context) {
		ticket, err := a.accounts.Login(ctx, req.Username, req.Password)
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			log.Printf("登录失败 username=%s", req.Username)
			writeError(w, http.StatusUnauthorized, "账号或密码不正确")
		case err != nil:
			log.Printf("登录错误 username=%s error=%v", req.Username, err)
			writeError(w, http.StatusServiceUnavailable, "账号服务暂不可用")
		default:
			if ticket.Replaced != "" {
				log.Printf("登录成功 username=%s（旧票据已失效）", ticket.Username)
			} else {
				log.Printf("登录成功 username=%s", ticket.Username)
			}
			writeJSON(w, http.StatusOK, loginResponse{
				Ticket:         ticket.Value,
				Username:       ticket.Username,
				ExpiresSeconds: int64(ticket.Expires / time.Second),
			})
		}
	})
}

// setPassword 给既有账号设口令并升级为正式账号，是存档兼容入口：认证开启前自动建立
// 的开发账号（角色存档都挂在上面）靠它变成可登录账号，不用换账号名。
func (a *httpAPI) setPassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不合法")
		return
	}
	a.withAuthSlot(w, r, func(ctx context.Context) {
		id, err := a.accounts.SetPassword(ctx, req.Username, req.OldPassword, req.Password)
		switch {
		case errors.Is(err, ErrUnknownAccount):
			writeError(w, http.StatusNotFound, "账号不存在")
		case errors.Is(err, ErrInvalidUsername):
			writeError(w, http.StatusBadRequest, "账号名不合法")
		case errors.Is(err, ErrInvalidPassword):
			writeError(w, http.StatusBadRequest, fmt.Sprintf("密码需为 %d-%d 位且不含空白字符", MinPasswordLength, MaxPasswordLength))
		case errors.Is(err, ErrInvalidCredentials):
			// 旧口令不对（或这个账号本来没口令却报了旧口令）。不区分"账号不存在"，
			// 免让这条接口变成账号枚举器。
			writeError(w, http.StatusUnauthorized, "旧口令不正确")
		case err != nil:
			log.Printf("改密失败 username=%s error=%v", req.Username, err)
			writeError(w, http.StatusServiceUnavailable, "账号服务暂不可用")
		default:
			log.Printf("口令已设置 username=%s account_id=%d", req.Username, id)
			writeJSON(w, http.StatusOK, map[string]any{"account_id": id, "username": req.Username})
		}
	})
}
