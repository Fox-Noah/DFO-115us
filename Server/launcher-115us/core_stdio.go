package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// core_stdio exposes the existing 115US launcher operations to the copied
// PurpleMagic Flutter frontend. The UI and this helper communicate only over
// inherited standard streams; account credentials are never put in arguments.
type coreRequest struct {
	ID     int            `json:"id"`
	Method string         `json:"method"`
	Args   map[string]any `json:"args"`
}

type launcherPreferences struct {
	ClientDirectory         string         `json:"clientDirectory"`
	Account                 string         `json:"account"`
	RememberAccount         bool           `json:"rememberAccount"`
	RememberPassword        bool           `json:"rememberPassword"`
	ReducedEffects          bool           `json:"reducedEffects"`
	Diagnostics             map[string]any `json:"diagnostics"`
	AntiCheatConsentVersion int            `json:"antiCheatConsentVersion"`
}

type coreServer struct {
	p    paths
	cfg  config
	lg   *logger
	app  *app
	role lanRole

	mu          sync.Mutex
	writeMu     sync.Mutex
	prefs       launcherPreferences
	initialized bool
	canLogin    bool
	// serviceReady 独立反映游戏服务端是否在线，不受 canLogin（登录表单 / 客户端已启动）影响。
	// GM 工作台只认这个标志：手动拉起的服务也要识别，服务没起就不许拉 GM 后台。
	serviceReady bool
	// serviceProbeAt / serviceOnlineCache 给外部启动场景用的节流探测，避免每 400ms 跑一次 netstat。
	serviceProbeAt     time.Time
	serviceOnlineCache bool
	phase              string
	message            string
	progress           int // 服务启动真实进度百分比（来自 app.progTarget 里程碑），0 表示未在启动
	clientActive       bool
	clientPID          uint32
	clientSession      string
	clientStarted      time.Time
	sessionLedgers     []map[string]any
	incidentID         string
	observations       []map[string]any
	stop               chan struct{}
	gm                 gmHost
}

func runCoreStdio() {
	exeDir := executableDir()
	lg := newLogger(filepath.Join(exeDir, logName), exeDir)
	p, cfg, _ := resolvePaths(exeDir, lg)
	c := &coreServer{p: p, cfg: cfg, lg: lg, phase: "checking", message: "正在连接登录器核心…", stop: make(chan struct{})}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || len(line) > 16*1024 {
			continue
		}
		var req coreRequest
		if err := json.Unmarshal(line, &req); err != nil {
			c.respond(coreRequest{}, false, "请求格式无效。", nil)
			continue
		}
		go c.dispatch(req)
	}
	if err := scanner.Err(); err != nil {
		lg.line("core stdio input ended with error: %v", err)
	}
	close(c.stop)
	c.shutdownOnExit()
}

func (c *coreServer) dispatch(req coreRequest) {
	args := req.Args
	if args == nil {
		args = map[string]any{}
	}
	var result map[string]any
	var err error
	switch req.Method {
	case "initialize":
		err = c.initialize()
	case "health":
		// PurpleMagic reports a healthy update transaction after relaunch. 115US
		// has no automatic client transaction, so this is an idempotent no-op.
	case "modSettings", "setModSwitch", "resetModSettings":
		result, err = c.modSettings(req.Method, args)
	case "preferences":
		err = c.savePreferences(args)
	case "savedPassword":
		result = map[string]any{"savedPassword": c.savedPassword(argString(args, "account"))}
	case "openGMTool", "gmStart":
		result, err = c.gmStart()
	case "gmStatus":
		result, err = c.gmStatus()
	case "gmStop":
		result, err = c.gmStop()
	case "gm":
		result, err = c.gmProxy(args)
	case "register":
		err = c.accountAction(true, args)
	case "login":
		err = c.accountAction(false, args)
	case "startService":
		result, err = c.startService(false)
	case "restartService":
		result, err = c.startService(true)
	case "stopService":
		err = c.stopService()
	case "changePassword":
		result, err = c.changePassword(args)
	case "bindingCode":
		err = errors.New("115US账号未启用 QQ 绑定")
	case "check", "autoUpdate":
		err = c.checkEnvironment()
		if req.Method == "autoUpdate" {
			result = map[string]any{"restart": false}
		}
	case "update", "updateLauncher":
		err = errors.New("此 115US 客户端未配置 PurpleMagic 发布源，不能下载客户端或登录器更新")
	case "pause":
		// There is no downloadable client transaction to pause in this package.
	case "resetGameConfiguration":
		result, err = c.resetGameConfiguration(args)
	case "diagnosticExport", "diagnosticExportBundle":
		result, err = c.exportDiagnostics(req.Method, args)
	case "diagnosticSetIncident":
		result = c.setIncident(args)
	case "diagnosticAssociateCharacter", "diagnosticMarkEntry", "diagnosticReportObservation", "diagnosticElevate":
		result, err = c.recordDiagnostic(req.Method, args)
	default:
		err = fmt.Errorf("未知登录器操作：%s", req.Method)
	}
	if err != nil {
		if !strings.HasPrefix(req.Method, "gm") && req.Method != "openGMTool" && req.Method != "modSettings" && req.Method != "setModSwitch" && req.Method != "resetModSettings" {
			c.setStatus("error", err.Error(), false)
		}
		c.respond(req, false, err.Error(), nil)
		return
	}
	c.respond(req, true, "", result)
}

func (c *coreServer) initialize() error {
	c.mu.Lock()
	if c.initialized {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	role, err := detectLANRole()
	if err != nil {
		c.setStatus("error", "本机地址需为 192.168.1.2 或 192.168.1.3", false)
		return err
	}
	prefs := loadLauncherPreferences(c.p)
	login := loadLANLoginPreferences()
	if prefs.Account == "" {
		prefs.Account = login.Account
	}
	prefs.RememberAccount = login.RememberAccount
	prefs.RememberPassword = login.RememberPassword
	if prefs.ClientDirectory == "" {
		prefs.ClientDirectory = c.p.clientDir
	}
	c.mu.Lock()
	c.role = role
	c.prefs = prefs
	c.app = newApp(c.p, c.cfg, c.lg, options{})
	c.app.openLANLogin(lanHostIP, gatewayPort)
	c.initialized = true
	c.phase = "checking"
	c.message = "正在连接服务…"
	c.mu.Unlock()
	if role == lanRoleHost {
		if !isElevated() {
			c.setStatus("error", "主机需要管理员权限才能配置服务，请从 DNF_Start.exe 启动。", false)
		} else {
			// 不自动开服：等玩家点击「开始游戏」时再启动服务并登录。
			c.setStatus("ready", "就绪，点击开始游戏即可进入", false)
		}
	} else {
		c.setStatus("ready", "就绪，点击开始游戏连接主机", false)
	}
	go c.monitorReadiness()
	return nil
}

func (c *coreServer) monitorReadiness() {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
		}
		c.mu.Lock()
		role, a := c.role, c.app
		c.mu.Unlock()

		ready := false
		message := ""
		phase := "ready"
		progress := 0

		if role == lanRoleHost && a != nil {
			a.mu.Lock()
			flagged := a.lanLogin != nil && a.lanLogin.ready
			starting := a.busy == opStart
			stage, detail := a.stage, a.detail
			pct := a.progTarget
			a.mu.Unlock()

			if starting {
				// 点击「开始游戏」后正在启动服务：下发真实阶段与百分比。
				phase = "checking"
				message = stage
				if message == "" {
					message = "正在启动服务…"
				}
				if detail != "" {
					message += " · " + detail
				}
				progress = pct
			} else if flagged {
				// 启动器自己拉的服：开服链的完成标志零延迟生效。
				ready = true
				message = "连接已就绪"
			} else {
				// 外部手动拉起的服务不能只看登录表单标志：节流探测真实网关，
				// 2 秒一次，避免每 400ms 跑一遍 netstat。
				c.mu.Lock()
				due := time.Since(c.serviceProbeAt) >= 2*time.Second
				if due {
					c.serviceProbeAt = time.Now()
				}
				cached := c.serviceOnlineCache
				c.mu.Unlock()
				hostReady := cached
				if due {
					hostReady = serverReady(c.p, c.cfg)
					c.mu.Lock()
					c.serviceOnlineCache = hostReady
					c.mu.Unlock()
				}
				if hostReady {
					ready = true
					message = "连接已就绪"
				} else {
					// 服务未启动、也未在启动：等玩家点击开始游戏，不误报「正在启动」。
					phase = "ready"
					message = "就绪，点击开始游戏即可进入"
				}
			}
		} else if role == lanRoleGuest {
			// 客机不占进度百分比，只探测主机账号服务是否就绪。
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(lanHostIP, "7301"), 700*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				ready = true
			}
			if ready {
				message = "连接已就绪"
			} else {
				// 未就绪也保持 ready 阶段，让按钮可点击以触发「连接并等待主机」。
				phase = "ready"
				message = "等待主机启动服务，点击开始游戏"
			}
		}

		c.mu.Lock()
		active := c.clientActive
		// serviceReady 是 GM 工作台的唯一前置判据，和 canLogin 分开存。
		c.serviceReady = ready
		c.mu.Unlock()
		if ready && active {
			message = "游戏已启动"
		}

		c.setStatusWithProgress(phase, message, ready, progress)
	}
}

// waitForHostService 让客机在点击「开始游戏」后等待主机服务上线。
// 返回 true 表示主机已就绪；超时或启动器关闭返回 false。
func (c *coreServer) waitForHostService() bool {
	deadline := time.Now().Add(5 * time.Minute)
	probe := func() bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(lanHostIP, "7301"), 700*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		return false
	}
	if probe() {
		return true
	}
	c.setStatusWithProgress("checking", "等待主机启动服务…", false, 0)
	for time.Now().Before(deadline) {
		select {
		case <-c.stop:
			return false
		case <-time.After(900 * time.Millisecond):
		}
		if probe() {
			return true
		}
	}
	return false
}

func (c *coreServer) checkLocalState() {
	c.mu.Lock()
	ready := c.canLogin
	c.mu.Unlock()
	if ready {
		c.setStatus("ready", "115US连接已就绪", true)
	} else {
		c.setStatus("checking", "正在等待服务就绪…", false)
	}
}

func (c *coreServer) checkEnvironment() error {
	problems, warnings := verify(c.p, c.cfg)
	if len(problems) > 0 {
		message := strings.Join(problems, "\n")
		c.setStatus("error", message, false)
		return errors.New(message)
	}
	c.mu.Lock()
	ready := c.canLogin
	c.mu.Unlock()
	if ready {
		message := "115US连接已就绪"
		if len(warnings) > 0 {
			message += " · " + strings.Join(warnings, "；")
		}
		c.setStatus("ready", message, true)
	} else {
		c.setStatus("checking", "本机文件检查通过，正在等待服务就绪…", false)
	}
	return nil
}

func (c *coreServer) savePreferences(args map[string]any) error {
	c.mu.Lock()
	previous := c.prefs
	c.mu.Unlock()
	prefs := previous
	if value := argString(args, "clientDirectory"); value != "" {
		candidate := absFrom(c.p.exeDir, value)
		if !regularFile(filepath.Join(candidate, clientExe)) {
			return fmt.Errorf("所选目录中未找到 %s", clientExe)
		}
		prefs.ClientDirectory = candidate
		c.mu.Lock()
		c.p.clientDir = candidate
		if c.app != nil {
			c.app.p.clientDir = candidate
		}
		c.mu.Unlock()
	}
	prefs.Account = argString(args, "account")
	prefs.RememberAccount = argBool(args, "rememberAccount", true)
	prefs.RememberPassword = argBool(args, "rememberPassword", false)
	prefs.ReducedEffects = argBool(args, "reducedEffects", false)
	prefs.AntiCheatConsentVersion = argInt(args, "antiCheatConsentVersion")
	if diag, ok := args["diagnostics"].(map[string]any); ok {
		prefs.Diagnostics = diag
	}
	if prefs.Diagnostics == nil {
		prefs.Diagnostics = map[string]any{}
	}
	old := loadLANLoginPreferences()
	password := ""
	if prefs.RememberPassword && old.Account == prefs.Account {
		password = old.Password
	}
	if err := saveLANLoginPreferences(prefs.Account, password, prefs.RememberAccount, prefs.RememberPassword); err != nil {
		return err
	}
	if err := saveLauncherPreferences(c.p, prefs); err != nil {
		return err
	}
	c.mu.Lock()
	c.prefs = prefs
	c.mu.Unlock()
	c.publishState()
	return nil
}

func (c *coreServer) accountAction(register bool, args map[string]any) error {
	account := strings.TrimSpace(argString(args, "account"))
	password := argString(args, "password")
	if account == "" || password == "" {
		return errors.New("请输入账号和密码")
	}
	c.mu.Lock()
	ready, role := c.canLogin, c.role
	c.mu.Unlock()
	if !ready && role == lanRoleHost && c.app != nil {
		// 玩家点击「开始游戏」时才启动服务：同步跑完整开服链，
		// 期间 app.busy==opStart，monitorReadiness 会上报真实阶段与百分比。
		c.lg.line("start service requested from primary button")
		c.app.opStartLANHost()
		c.app.mu.Lock()
		ready = c.app.lanLogin != nil && c.app.lanLogin.ready
		c.app.mu.Unlock()
		if ready {
			c.mu.Lock()
			c.canLogin = true
			c.serviceReady = true
			c.serviceOnlineCache = true
			c.serviceProbeAt = time.Now()
			c.mu.Unlock()
			c.publishState()
		}
	}
	if !ready && role == lanRoleGuest {
		// 客机不能自己开服：点击后等待主机服务就绪，再继续登录。
		if !c.waitForHostService() {
			return errors.New("等待主机服务超时，请确认主机已点击开始游戏")
		}
		ready = true
	}
	if !ready {
		if role == lanRoleHost {
			return errors.New("服务启动失败，请查看日志后重试")
		}
		return errors.New("主机服务尚未就绪，请稍候重试")
	}
	c.setStatus("logging-in", map[bool]string{true: "正在创建账号…", false: "正在连接服务…"}[register], false)
	if register {
		if _, err := callLANAccountRegister(lanHostIP, account, password); err != nil {
			return err
		}
		c.mu.Lock()
		prefs := c.prefs
		c.mu.Unlock()
		if err := saveLANLoginPreferences(account, "", prefs.RememberAccount, false); err != nil {
			c.lg.line("LAN login preferences could not be saved: %v", err)
		}
		c.setStatus("ready", "注册成功，请登录。", true)
		return nil
	}
	if len(clientProcesses(c.p.clientDir)) > 0 {
		return errors.New("当前已有游戏客户端运行，请先关闭游戏再登录。")
	}
	response, err := callLANAccountLogin(lanHostIP, account, password)
	if err != nil {
		return err
	}
	c.mu.Lock()
	prefs := c.prefs
	c.mu.Unlock()
	if err := saveLANLoginPreferences(response.Username, password, prefs.RememberAccount, prefs.RememberPassword); err != nil {
		c.lg.line("LAN login preferences could not be saved: %v", err)
	}
	port := gatewayPort
	if role == lanRoleHost && c.app != nil {
		c.app.mu.Lock()
		if c.app.lanGatewayPort > 0 {
			port = c.app.lanGatewayPort
		}
		c.app.mu.Unlock()
	}
	pid, err := launchLANClient(c.p, lanHostIP, port, response.Username, response.Ticket)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.clientActive = true
	c.clientPID = pid
	c.clientSession = fmt.Sprintf("client-%d-%d", time.Now().Unix(), pid)
	c.clientStarted = time.Now().UTC()
	sessionID := c.clientSession
	started := c.clientStarted.Format(time.RFC3339Nano)
	c.sessionLedgers = append(c.sessionLedgers, map[string]any{
		"id": sessionID, "clientSessionId": sessionID, "sessionId": sessionID,
		"launchInstanceId": sessionID, "pid": pid, "startedUtc": started,
		"running": true, "sceneEpoch": 0,
	})
	if len(c.sessionLedgers) > 5 {
		c.sessionLedgers = append([]map[string]any(nil), c.sessionLedgers[len(c.sessionLedgers)-5:]...)
	}
	c.mu.Unlock()
	c.setStatus("ready", "游戏已启动", false)
	c.publishState()
	go c.observeClient(sessionID, pid)
	return nil
}

// startService 只跑「开始游戏」里的开服链，不登录、不启动游戏客户端。
// GM 工作台的「启动服务 / 重启服务」走这里；进度由 monitorReadiness 上报。
func (c *coreServer) startService(restart bool) (map[string]any, error) {
	c.mu.Lock()
	role := c.role
	c.mu.Unlock()
	if role != lanRoleHost {
		return nil, errors.New("只有主机可以启动服务。")
	}
	if c.app == nil {
		return nil, errors.New("启动器核心未就绪。")
	}
	if restart {
		if err := c.stopService(); err != nil {
			return nil, err
		}
	}
	// 只认真实网关。canLogin / lanLogin.ready 都可能只是登录表单残留，
	// 拿它们当服务判据会让「启动服务」直接跳过开服链，GM 随后以维护模式起来。
	if !serverReady(c.p, c.cfg) {
		c.lg.line("start service requested from GM workbench restart=%v", restart)
		c.app.opStartLANHost()
	}
	ready := serverReady(c.p, c.cfg)
	if !ready {
		c.mu.Lock()
		c.serviceReady = false
		c.mu.Unlock()
		return nil, errors.New("服务启动失败，请查看启动器日志后重试。")
	}
	c.mu.Lock()
	c.canLogin = true
	c.serviceReady = true
	c.serviceOnlineCache = true
	c.serviceProbeAt = time.Now()
	c.mu.Unlock()
	c.publishState()
	return map[string]any{"ready": true, "restarted": restart}, nil
}

func (c *coreServer) stopService() error {
	c.mu.Lock()
	role := c.role
	c.mu.Unlock()
	if role != lanRoleHost || c.app == nil {
		return errors.New("只有主机可以停止服务。")
	}
	if len(clientProcesses(c.app.p.clientDir)) > 0 {
		return errors.New("请先关闭游戏客户端，再停止服务。")
	}
	c.setStatusWithProgress("checking", "正在停止服务…", false, 0)
	if err := shutdown(c.app.p, c.app.cfg, c.app.lg, c.app.pr()); err != nil {
		return fmt.Errorf("停止服务失败：%w", err)
	}
	c.mu.Lock()
	c.canLogin = false
	c.serviceReady = false
	c.serviceOnlineCache = false
	c.serviceProbeAt = time.Now()
	c.mu.Unlock()
	c.setStatusWithProgress("idle", "游戏服务已停止", false, 0)
	return nil
}

func (c *coreServer) observeClient(session string, pid uint32) {
	pids := []uint32{pid}
	_ = waitForClientExit(c.p, c.lg, pids)
	c.mu.Lock()
	if c.clientSession == session {
		c.clientActive = false
		c.clientPID = 0
		c.clientSession = ""
		c.clientStarted = time.Time{}
	}
	for _, ledger := range c.sessionLedgers {
		if ledger["clientSessionId"] == session {
			ledger["running"] = false
			ledger["endedUtc"] = time.Now().UTC().Format(time.RFC3339Nano)
		}
	}
	c.mu.Unlock()
	c.checkLocalState()
	c.publishState()
}

func (c *coreServer) changePassword(args map[string]any) (map[string]any, error) {
	account := strings.TrimSpace(argString(args, "account"))
	oldPassword := argString(args, "password")
	newPassword := argString(args, "newPassword")
	if account == "" || oldPassword == "" || newPassword == "" {
		return nil, errors.New("请输入账号、当前密码和新密码")
	}
	payload := struct {
		Username    string `json:"username"`
		OldPassword string `json:"old_password"`
		Password    string `json:"password"`
	}{account, oldPassword, newPassword}
	var out map[string]any
	if err := postLANAccountAPI(lanHostIP, "password", payload, 200, &out); err != nil {
		return nil, err
	}
	c.mu.Lock()
	prefs := c.prefs
	c.mu.Unlock()
	if prefs.RememberPassword {
		if err := saveLANLoginPreferences(account, newPassword, prefs.RememberAccount, true); err != nil {
			return nil, err
		}
	}
	return map[string]any{"ok": true, "username": account}, nil
}

func (c *coreServer) savedPassword(account string) string {
	prefs := loadLANLoginPreferences()
	if !prefs.RememberPassword || !strings.EqualFold(strings.TrimSpace(prefs.Account), strings.TrimSpace(account)) {
		return ""
	}
	return prefs.Password
}

func (c *coreServer) resetGameConfiguration(args map[string]any) (map[string]any, error) {
	if argBool(args, "confirmed", false) != true {
		return nil, errors.New("请先确认重置本机游戏配置")
	}
	if len(clientProcesses(c.p.clientDir)) != 0 {
		return nil, errors.New("请先退出所有游戏客户端")
	}
	path := filepath.Join(os.Getenv("USERPROFILE"), "AppData", "LocalLow", "DNF", "DNF.cfg")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.Errno(3)) {
		return map[string]any{"reset": false, "backupPath": ""}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("游戏配置不是普通文件，已拒绝修改")
	}
	backup := path + ".DNF115US-reset-" + time.Now().UTC().Format("20060102150405") + "-" + randomShortID() + ".bak"
	if err := os.Rename(path, backup); err != nil {
		return nil, fmt.Errorf("备份游戏配置失败：%w", err)
	}
	return map[string]any{"reset": true, "backupPath": backup}, nil
}

func (c *coreServer) exportDiagnostics(method string, args map[string]any) (map[string]any, error) {
	path := argString(args, "path")
	if path == "" {
		return nil, errors.New("未选择导出位置")
	}
	if method == "diagnosticExport" {
		if err := writeLocalDiagnosticLog(path, c.p); err != nil {
			return nil, err
		}
	} else if err := writeLocalDiagnosticBundle(path, c.p); err != nil {
		return nil, err
	}
	return map[string]any{"diagnosticExport": map[string]any{"path": path}}, nil
}

func (c *coreServer) setIncident(args map[string]any) map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	if argBool(args, "generateNew", false) || c.incidentID == "" {
		c.incidentID = "115US-" + randomShortID()
	} else if value := argString(args, "incidentId"); value != "" {
		c.incidentID = value
	}
	return map[string]any{"diagnosticIncidentId": c.incidentID}
}

func (c *coreServer) recordDiagnostic(method string, args map[string]any) (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if method == "diagnosticElevate" {
		return map[string]any{}, nil
	}
	entry := map[string]any{"method": method, "recordedUtc": time.Now().UTC().Format(time.RFC3339Nano)}
	for key, value := range args {
		entry[key] = value
	}
	c.observations = append(c.observations, entry)
	if len(c.observations) > 100 {
		c.observations = append([]map[string]any(nil), c.observations[len(c.observations)-100:]...)
	}
	if method == "diagnosticAssociateCharacter" {
		return map[string]any{}, nil
	}
	if method == "diagnosticMarkEntry" {
		return map[string]any{"diagnosticEntryId": "entry-" + randomShortID()}, nil
	}
	return map[string]any{"diagnosticObservation": map[string]any{"recorded": true}}, nil
}

func (c *coreServer) state() map[string]any {
	c.mu.Lock()
	prefs := c.prefs
	phase, message, ready, active := c.phase, c.message, c.canLogin, c.clientActive
	serviceReady := c.serviceReady
	progress := c.progress
	role := c.role
	ledgers := make([]map[string]any, 0, len(c.sessionLedgers))
	for _, ledger := range c.sessionLedgers {
		copy := make(map[string]any, len(ledger))
		for key, value := range ledger {
			copy[key] = value
		}
		ledgers = append(ledgers, copy)
	}
	incident := c.incidentID
	observations := append([]map[string]any(nil), c.observations...)
	c.mu.Unlock()
	if prefs.ClientDirectory == "" {
		prefs.ClientDirectory = c.p.clientDir
	}
	login := loadLANLoginPreferences()
	if prefs.Account == "" {
		prefs.Account = login.Account
	}
	prefs.RememberAccount = login.RememberAccount
	prefs.RememberPassword = login.RememberPassword
	clips := make([]any, 0, len(ledgers))
	instances := make([]any, 0, 1)
	for _, ledger := range ledgers {
		clips = append(clips, map[string]any{
			"id": ledger["id"], "sessionId": ledger["clientSessionId"],
			"startedUtc": ledger["startedUtc"], "bytes": 0,
		})
		if ledger["running"] == true {
			instances = append(instances, map[string]any{"id": ledger["id"], "crashStatus": "recording"})
		}
	}
	diagnosticMessage := "已关闭"
	if argBool(prefs.Diagnostics, "enabled", false) {
		diagnosticMessage = "正在记录本机游戏会话；诊断材料只保存在本机。"
	}
	diagnostics := map[string]any{
		"enabled":            argBool(prefs.Diagnostics, "enabled", false),
		"message":            diagnosticMessage,
		"clips":              clips,
		"instances":          instances,
		"sessionLedgers":     ledgers,
		"recentObservations": observations,
		"activeIncidentId":   incident,
	}
	clientVersion := "115US"
	gmPhase, gmMessage := c.gmPhaseNow()
	return map[string]any{
		"phase": phase, "message": message, "progress": float64(progress), "downloaded": 0, "total": 0,
		"canLogin": ready && !active, "hasUpdate": false, "hasLauncherUpdate": false,
		"source": "115US", "version": releaseTag, "launcherVersion": releaseTag,
		"clientVersion": clientVersion, "antiCheatEnabled": false, "qqBindingEnabled": false,
		"requireQQBinding": false, "connected": true, "news": []any{},
		"gmAvailable": role == lanRoleHost && regularFile(c.gmBackendPath()),
		// serviceReady 独立反映服务端在线（含外部手动拉起的服务），
		// 不随「游戏客户端已启动」把 canLogin 清零而翻转。
		"serviceReady": serviceReady,
		"gmPhase":      gmPhase,
		"gmMessage":    gmMessage,
		"gmReady":      gmPhase == "ready",
		"diagnostics":  diagnostics,
		"preferences": map[string]any{
			"clientDirectory": prefs.ClientDirectory, "account": prefs.Account,
			"rememberAccount": prefs.RememberAccount, "rememberPassword": prefs.RememberPassword,
			"reducedEffects":          prefs.ReducedEffects,
			"antiCheatConsentVersion": prefs.AntiCheatConsentVersion,
			"diagnostics":             prefs.Diagnostics,
		},
	}
}

func (c *coreServer) setStatus(phase, message string, ready bool) {
	c.setStatusWithProgress(phase, message, ready, -1)
}

// setStatusWithProgress 更新状态；progress < 0 表示不改变进度值。
func (c *coreServer) setStatusWithProgress(phase, message string, ready bool, progress int) {
	c.mu.Lock()
	changed := c.phase != phase || c.message != message || c.canLogin != ready ||
		(progress >= 0 && c.progress != progress)
	c.phase, c.message, c.canLogin = phase, message, ready
	if progress >= 0 {
		c.progress = progress
	}
	c.mu.Unlock()
	if changed {
		c.publishState()
	}
}

func (c *coreServer) publishState() {
	c.writeLine(map[string]any{"state": c.state()})
}

func (c *coreServer) respond(req coreRequest, ok bool, message string, result map[string]any) {
	reply := map[string]any{"id": req.ID, "ok": ok, "state": c.state()}
	if message != "" {
		reply["error"] = message
	}
	if result != nil {
		for key, value := range result {
			reply[key] = value
		}
	}
	c.writeLine(reply)
}

func (c *coreServer) writeLine(value any) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	c.writeMu.Lock()
	_, _ = os.Stdout.Write(append(data, '\n'))
	c.writeMu.Unlock()
}

func (c *coreServer) shutdownOnExit() {
	_, _ = c.gmStop()
	// 再按镜像路径兜底一次：启动途中拉起但没登记成功的后台也必须随启动器退出。
	c.stopStaleGMBackends()
	c.mu.Lock()
	initialized, role, active := c.initialized, c.role, c.clientActive
	c.mu.Unlock()
	if !initialized || role != lanRoleHost {
		return
	}
	if active || len(clientProcesses(c.p.clientDir)) > 0 {
		c.lg.line("core stdio closed while client is running; waiting before host shutdown")
		// 最多等 30 秒让游戏自然退出，避免关闭启动器被卡住；到点后照样关服务。
		waitUntil := time.Now().Add(30 * time.Second)
		for len(clientProcesses(c.p.clientDir)) > 0 && time.Now().Before(waitUntil) {
			time.Sleep(2 * time.Second)
		}
	}
	if serverSessionPresent(c.p, c.cfg) {
		c.lg.line("core stdio closed; stopping local LAN environment")
		if err := shutdown(c.p, c.cfg, c.lg, coreProgress{lg: c.lg}); err != nil {
			c.lg.line("core shutdown failed: %v", err)
		}
	}
}

func (c *coreServer) preferencePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(c.p.exeDir, "DNF_Start.preferences.json")
	}
	return filepath.Join(dir, "DNF_Start", "preferences.json")
}

func loadLauncherPreferences(p paths) launcherPreferences {
	defaults := launcherPreferences{ClientDirectory: p.clientDir, RememberAccount: true, Diagnostics: map[string]any{"enabled": false, "consentVersion": 0, "problemType": "auto"}}
	dir, err := os.UserConfigDir()
	if err != nil {
		return defaults
	}
	data, err := os.ReadFile(filepath.Join(dir, "DNF_Start", "preferences.json"))
	if err != nil {
		return defaults
	}
	var saved launcherPreferences
	if json.Unmarshal(data, &saved) != nil {
		return defaults
	}
	if saved.ClientDirectory == "" {
		saved.ClientDirectory = defaults.ClientDirectory
	}
	if saved.Diagnostics == nil {
		saved.Diagnostics = defaults.Diagnostics
	}
	return saved
}

func saveLauncherPreferences(p paths, prefs launcherPreferences) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "DNF_Start")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".preferences-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, "preferences.json"))
}

func writeLocalDiagnosticLog(path string, p paths) error {
	var b strings.Builder
	fmt.Fprintf(&b, "DNF_Start local diagnostics\r\nGenerated UTC: %s\r\nClient: %s\r\nServer: %s\r\n\r\n", time.Now().UTC().Format(time.RFC3339), p.clientDir, p.serverDir)
	for _, source := range []string{filepath.Join(p.exeDir, logName), recentSessionLogPath(p)} {
		if source == "" {
			continue
		}
		data, err := os.ReadFile(source)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "===== %s =====\r\n", filepath.Base(source))
		b.Write(data)
		b.WriteString("\r\n\r\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func writeLocalDiagnosticBundle(path string, p paths) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, source := range []string{filepath.Join(p.exeDir, logName), recentSessionLogPath(p)} {
		if source == "" {
			continue
		}
		data, readErr := os.ReadFile(source)
		if readErr != nil {
			continue
		}
		entry, createErr := zw.Create(filepath.Base(source))
		if createErr != nil {
			zw.Close()
			f.Close()
			return createErr
		}
		if _, err = entry.Write(data); err != nil {
			zw.Close()
			f.Close()
			return err
		}
	}
	if err = zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func recentSessionLogPath(p paths) string {
	root := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime")
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var newest string
	var newestTime time.Time
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name(), "gateway.err")
		info, err := os.Stat(path)
		if err == nil && info.ModTime().After(newestTime) {
			newest, newestTime = path, info.ModTime()
		}
	}
	return newest
}

func randomShortID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", b[:])
}

type coreProgress struct{ lg *logger }

func (p coreProgress) Stage(s string) {
	if p.lg != nil {
		p.lg.line("core shutdown: %s", s)
	}
}
func (p coreProgress) Set(int)   {}
func (p coreProgress) Creep(int) {}
func (p coreProgress) Log(f string, a ...any) {
	if p.lg != nil {
		p.lg.line(f, a...)
	}
}
func (p coreProgress) Detail(string) {}

func argString(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return value
}

func argBool(args map[string]any, key string, fallback bool) bool {
	if value, ok := args[key].(bool); ok {
		return value
	}
	return fallback
}

func argInt(args map[string]any, key string) int {
	switch value := args[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}
