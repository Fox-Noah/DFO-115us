package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	lanAccountAPIPort = 7301
	lanAccountTimeout = 20 * time.Second
	lanEditAccountID  = 4101
	lanEditPasswordID = 4102
	lanEditConfirmID  = 4103
)

type lanLoginForm struct {
	host              string
	gamePort          int
	account           string
	password          string
	confirmation      string
	registering       bool
	rememberAccount   bool
	rememberPassword  bool
	showPassword      bool
	submitting        bool
	ready             bool
	launched          bool
	status            string
	statusError       bool
	prefilledAccount  string
	prefilledPassword bool
}

type lanLoginControls struct {
	account, password, confirm uintptr
	brush                      uintptr
	lastAccount                string
	lastPassword               string
	lastConfirm                string
	visible                    bool
	showPassword               bool
}

type lanAccountRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type lanAccountLoginResponse struct {
	Ticket   string `json:"ticket"`
	Username string `json:"username"`
}

type lanLoginPreferences struct {
	Account          string `json:"account,omitempty"`
	RememberAccount  bool   `json:"rememberAccount"`
	RememberPassword bool   `json:"rememberPassword"`
	Password         string `json:"protectedPassword,omitempty"`
}

type lanPreferenceDocument struct {
	Account          string `json:"account"`
	RememberAccount  *bool  `json:"rememberAccount"`
	RememberPassword bool   `json:"rememberPassword"`
	Password         string `json:"protectedPassword"`
}

type dpapiBlob struct {
	size uint32
	data *byte
}

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
	procIsDialogMessageW   = user32.NewProc("IsDialogMessageW")
	loginPasswordEntropy   = []byte("DNF_Start.LANLogin.v1")
)

func (a *app) openLANLogin(host string, gamePort int) {
	if host == "" {
		host = lanHostIP
	}
	if gamePort <= 0 {
		gamePort = gatewayPort
	}
	prefs := loadLANLoginPreferences()
	form := &lanLoginForm{
		host:             host,
		gamePort:         gamePort,
		status:           "正在识别服务连接…",
		account:          prefs.Account,
		password:         prefs.Password,
		rememberAccount:  prefs.RememberAccount,
		rememberPassword: prefs.RememberPassword,
	}
	if prefs.Password != "" {
		form.prefilledAccount = prefs.Account
		form.prefilledPassword = true
	}
	a.mu.Lock()
	a.lanLogin = form
	a.overlay = nil
	a.mods = nil
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) hasLANLogin() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lanLogin != nil
}

func (a *app) setLANLoginReadiness(ready bool, status string, failed bool) {
	a.mu.Lock()
	if form := a.lanLogin; form != nil {
		form.ready = ready
		form.status = status
		form.statusError = failed
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) setLANLoginPort(port int) {
	if port <= 0 {
		return
	}
	a.mu.Lock()
	if form := a.lanLogin; form != nil {
		form.host = lanHostIP
		form.gamePort = port
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) switchLANLoginMode(registering bool) {
	a.mu.Lock()
	if form := a.lanLogin; form != nil && !form.submitting && !form.launched {
		form.registering = registering
		form.confirmation = ""
		form.status = ""
		form.statusError = false
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) toggleLANRememberAccount() {
	a.mu.Lock()
	if form := a.lanLogin; form != nil && !form.submitting && !form.launched {
		form.rememberAccount = !form.rememberAccount
		if !form.rememberAccount {
			form.rememberPassword = false
			if form.prefilledPassword {
				form.password = ""
				form.prefilledPassword = false
				a.loginControls.lastPassword = ""
			}
		}
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) toggleLANRememberPassword() {
	a.mu.Lock()
	if form := a.lanLogin; form != nil && !form.submitting && !form.launched {
		form.rememberPassword = !form.rememberPassword
		if form.rememberPassword {
			form.rememberAccount = true
		}
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) toggleLANPasswordVisibility() {
	a.mu.Lock()
	if form := a.lanLogin; form != nil && !form.submitting && !form.launched {
		form.showPassword = !form.showPassword
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) onLANEditChanged(id uintptr, hwnd uintptr) {
	if hwnd == 0 || a.settingLANLoginFields {
		return
	}
	value := readLANEditText(hwnd)
	a.mu.Lock()
	form := a.lanLogin
	if form == nil || form.submitting || form.launched {
		a.mu.Unlock()
		return
	}
	switch id {
	case lanEditAccountID:
		form.account = value
		a.loginControls.lastAccount = value
		if form.prefilledPassword && strings.TrimSpace(value) != form.prefilledAccount {
			form.password = ""
			form.rememberPassword = false
			form.prefilledPassword = false
			a.loginControls.lastPassword = ""
		}
	case lanEditPasswordID:
		form.password = value
		form.prefilledPassword = false
		a.loginControls.lastPassword = value
	case lanEditConfirmID:
		form.confirmation = value
		a.loginControls.lastConfirm = value
	}
	a.mu.Unlock()
	a.repaint()
}

func (a *app) submitLANLogin() {
	a.mu.Lock()
	form := a.lanLogin
	if form == nil || form.submitting || form.launched || a.busy != opNone || a.overlay != nil || a.closePending {
		a.mu.Unlock()
		return
	}
	if !form.ready {
		form.status = "服务尚未就绪"
		form.statusError = true
		a.mu.Unlock()
		a.invalidateView()
		return
	}
	request := *form
	if request.registering && request.password != request.confirmation {
		form.status = "两次输入的密码不一致"
		form.statusError = true
		a.mu.Unlock()
		a.invalidateView()
		return
	}
	a.mu.Unlock()

	setClient := !request.registering
	if !a.beginOp(opLANJoin, srvStopped, false, cliLaunching, setClient) {
		return
	}
	a.mu.Lock()
	if form = a.lanLogin; form != nil {
		form.submitting = true
		form.statusError = false
		if request.registering {
			form.status = "正在创建账号…"
		} else {
			form.status = "正在连接服务…"
		}
	}
	a.mu.Unlock()
	a.invalidateView()
	go a.runLANLogin(request)
}

func (a *app) runLANLogin(form lanLoginForm) {
	defer a.endOp(opLANJoin)
	if form.registering {
		if _, err := callLANAccountRegister(form.host, strings.TrimSpace(form.account), form.password); err != nil {
			a.finishLANLogin(err.Error(), true)
			return
		}
		if err := saveLANLoginPreferences(strings.TrimSpace(form.account), "", form.rememberAccount, false); err != nil {
			a.lg.line("LAN login preferences could not be saved: %v", err)
		}
		a.mu.Lock()
		if current := a.lanLogin; current != nil {
			current.registering = false
			current.password = ""
			current.confirmation = ""
			current.prefilledPassword = false
			current.rememberPassword = false
			current.status = "注册成功，请登录"
			current.statusError = false
		}
		a.mu.Unlock()
		a.invalidateView()
		return
	}

	if len(clientProcesses(a.p.clientDir)) > 0 {
		a.finishLANLogin("当前已有游戏客户端运行，请先关闭游戏再登录。", true)
		return
	}
	response, err := callLANAccountLogin(form.host, strings.TrimSpace(form.account), form.password)
	if err != nil {
		a.finishLANLogin(err.Error(), true)
		return
	}
	if err := saveLANLoginPreferences(response.Username, form.password, form.rememberAccount, form.rememberPassword); err != nil {
		a.lg.line("LAN login preferences could not be saved: %v", err)
	}
	pid, err := launchLANClient(a.p, form.host, form.gamePort, response.Username, response.Ticket)
	if err != nil {
		a.finishLANLogin(err.Error(), true)
		return
	}
	pids := []uint32{pid}
	a.mu.Lock()
	if current := a.lanLogin; current != nil {
		current.submitting = false
		current.launched = true
		current.status = "游戏已启动"
		current.statusError = false
	}
	a.cli = cliRunning
	a.cliPids = append([]uint32(nil), pids...)
	a.note = "游戏已启动"
	a.noteErr = false
	a.noteTill = time.Now().Add(6 * time.Second)
	a.noteGone = false
	a.mu.Unlock()
	a.lg.line("LAN login succeeded; client pid=%d", pid)
	a.invalidateView()
	go a.observeClientExit(pids)
}

func (a *app) finishLANLogin(message string, failed bool) {
	a.mu.Lock()
	if form := a.lanLogin; form != nil {
		form.submitting = false
		form.status = message
		form.statusError = failed
	}
	a.mu.Unlock()
	a.invalidateView()
}

func callLANAccountRegister(host, username, password string) (map[string]any, error) {
	var result map[string]any
	err := postLANAccountAPI(host, "register", lanAccountRequest{Username: username, Password: password}, http.StatusCreated, &result)
	return result, err
}

func callLANAccountLogin(host, username, password string) (lanAccountLoginResponse, error) {
	var response lanAccountLoginResponse
	if err := postLANAccountAPI(host, "login", lanAccountRequest{Username: username, Password: password}, http.StatusOK, &response); err != nil {
		return response, err
	}
	if response.Username == "" || len(response.Ticket) != 32 {
		return response, errors.New("账号服务返回的登录票据不完整")
	}
	if _, err := hex.DecodeString(response.Ticket); err != nil {
		return response, errors.New("账号服务返回了无效的登录票据")
	}
	if strings.ContainsAny(response.Username, "?\r\n\t ") {
		return response, errors.New("账号服务返回了无效的账号名")
	}
	return response, nil
}

func postLANAccountAPI(host, operation string, payload any, wantedStatus int, dst any) error {
	address := "http://" + net.JoinHostPort(host, strconv.Itoa(lanAccountAPIPort)) + "/api/account/" + operation
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), lanAccountTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(string(body)))
	if err != nil {
		return errors.New("无法创建账号请求")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: lanAccountTimeout}).Do(req)
	if err != nil {
		return fmt.Errorf("无法连接主机 %s 的账号服务，请确认主机已启动。", host)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return errors.New("读取账号服务响应失败")
	}
	if resp.StatusCode != wantedStatus {
		var apiError struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(responseBody, &apiError) == nil && apiError.Error != "" {
			return errors.New(apiError.Error)
		}
		return fmt.Errorf("账号服务返回 HTTP %d", resp.StatusCode)
	}
	if dst != nil && len(responseBody) > 0 {
		if err := json.Unmarshal(responseBody, dst); err != nil {
			return errors.New("账号服务返回的数据无法识别")
		}
	}
	return nil
}

func launchLANClient(p paths, host string, port int, username, ticket string) (uint32, error) {
	exe := filepath.Join(p.clientDir, clientExe)
	if !regularFile(exe) {
		return 0, fmt.Errorf("客户端目录缺少 %s", clientExe)
	}
	if len(clientProcesses(p.clientDir)) > 0 {
		return 0, errors.New("当前已有游戏客户端运行，请先关闭游戏再登录。")
	}
	if ip := net.ParseIP(host); ip == nil || ip.To4() == nil || port <= 0 || port > 65535 {
		return 0, errors.New("游戏连接地址无效")
	}
	if len(ticket) != 32 || strings.ContainsAny(username, "?\r\n\t ") {
		return 0, errors.New("账号服务返回的游戏登录参数无效")
	}
	if _, err := hex.DecodeString(ticket); err != nil {
		return 0, errors.New("账号服务返回的登录票据无效")
	}
	payload := fmt.Sprintf("3?%s?%d?%s?%s?0?0?30?0?0?0", host, port, username, ticket)
	cmd := exec.Command(exe, payload)
	cmd.Dir = p.clientDir
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("启动游戏客户端失败：%w", err)
	}
	pid := uint32(cmd.Process.Pid)
	if err := cmd.Process.Release(); err != nil {
		return 0, fmt.Errorf("客户端已启动，但无法释放启动句柄：%w", err)
	}
	return pid, nil
}

func loadLANLoginPreferences() lanLoginPreferences {
	prefs := lanLoginPreferences{RememberAccount: true}
	path, err := lanLoginPreferencesPath()
	if err != nil {
		return prefs
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return prefs
	}
	var saved lanPreferenceDocument
	if json.Unmarshal(data, &saved) != nil {
		return prefs
	}
	if saved.RememberAccount != nil {
		prefs.RememberAccount = *saved.RememberAccount
	}
	if prefs.RememberAccount {
		prefs.Account = saved.Account
	}
	prefs.RememberPassword = prefs.RememberAccount && saved.RememberPassword && saved.Password != ""
	if prefs.RememberPassword {
		prefs.Password, _ = unprotectLANPassword(saved.Password)
		if prefs.Password == "" {
			prefs.RememberPassword = false
		}
	}
	return prefs
}

func saveLANLoginPreferences(account, password string, rememberAccount, rememberPassword bool) error {
	if rememberPassword {
		rememberAccount = true
	}
	prefs := lanLoginPreferences{RememberAccount: rememberAccount, RememberPassword: rememberPassword}
	if rememberAccount {
		prefs.Account = account
	}
	if rememberPassword && password != "" {
		protected, err := protectLANPassword(password)
		if err != nil {
			return fmt.Errorf("加密保存记住的密码失败：%w", err)
		}
		prefs.Password = protected
	}
	path, err := lanLoginPreferencesPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lan-login-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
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
	return os.Rename(tmpPath, path)
}

func lanLoginPreferencesPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "DNF_Start", "lan-login.json"), nil
}

func protectLANPassword(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	return dpapiPassword(password, true)
}

func unprotectLANPassword(value string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) == 0 {
		return "", errors.New("本机保存的密码数据无效")
	}
	return dpapiPassword(string(data), false)
}

func dpapiPassword(value string, protect bool) (string, error) {
	inputBytes := []byte(value)
	if len(inputBytes) == 0 {
		return "", nil
	}
	entropy := loginPasswordEntropy
	in := dpapiBlob{size: uint32(len(inputBytes)), data: &inputBytes[0]}
	ent := dpapiBlob{size: uint32(len(entropy)), data: &entropy[0]}
	var out dpapiBlob
	proc := procCryptUnprotectData
	flags := uintptr(0)
	if protect {
		proc = procCryptProtectData
		flags = 1 // CRYPTPROTECT_UI_FORBIDDEN
	}
	result, _, callErr := proc.Call(uintptr(unsafe.Pointer(&in)), 0, uintptr(unsafe.Pointer(&ent)), 0, 0, flags, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(inputBytes)
	runtime.KeepAlive(entropy)
	if result == 0 || out.data == nil || out.size == 0 || out.size > 4096 {
		return "", fmt.Errorf("Windows 数据保护接口失败：%v", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.data)))
	plain := unsafe.Slice(out.data, int(out.size))
	if protect {
		return base64.StdEncoding.EncodeToString(plain), nil
	}
	return string(plain), nil
}

func (pt painter) loginLanding(form *lanLoginForm, version string, lr *layoutRegions) {
	if pt.as.witch != 0 {
		pt.drawImage(pt.as.witch, pt.rectL(25, 5, 88, 57))
	}
	brand := pt.rectL(126, 16, 178, 30)
	pt.fillRound(brand, pt.s(15), argb(0x78, 0x20, 0x1F, 0x30))
	pt.strokeRoundOver(brand, pt.s(15), pt.s(1), argb(0x20, 0xFF, 0xFF, 0xFF), argb(0x78, 0x20, 0x1F, 0x30))
	pt.textEx("115US  ·  阿拉德冒险", brand, 10.5, fontStyleRegular, argb(0xFF, 0xE5, 0xDD, 0xEF), stringAlignCenter, stringAlignCenter, false)

	pt.textEx("DUNGEON & FIGHTER", pt.rectL(43, 147, 390, 18), 9, fontStyleBold, argb(0xFF, 0xE3, 0xCF, 0xA9), stringAlignNear, stringAlignCenter, false)
	pt.textEx("重返阿拉德\n再启冒险征程", pt.rectL(42, 171, 420, 91), 29, fontStyleBold, argb(0xFF, 0xF0, 0xED, 0xF5), stringAlignNear, stringAlignCenter, true)

	news := pt.rectL(31, 307, 440, 190)
	pt.fillRound(rect{x: news.x, y: news.y + pt.s(4), w: news.w, h: news.h}, pt.s(18), black(0x6A))
	if pt.as.announcement != 0 {
		pt.drawImage(pt.as.announcement, news)
	} else {
		pt.fillRound(news, pt.s(18), argb(0xFF, 0x27, 0x23, 0x36))
	}
	pt.fillRectGradV(news.x, news.y, news.w, news.h, argb(0xCC, 0x1A, 0x15, 0x25), argb(0x18, 0x1A, 0x15, 0x25))
	pt.strokeRoundOver(news, pt.s(18), pt.s(1), argb(0x30, 0xE8, 0xE1, 0xF7), argb(0x1A, 0x1A, 0x15, 0x25))
	pt.textEx("冒险资讯", pt.rectL(52, 324, 350, 21), 10, fontStyleBold, argb(0xFF, 0xE3, 0xCF, 0xA9), stringAlignNear, stringAlignCenter, false)
	pt.textEx("阿拉德，久别重逢", pt.rectL(52, 360, 380, 38), 21, fontStyleBold, argb(0xFF, 0xF0, 0xED, 0xF5), stringAlignNear, stringAlignCenter, false)
	pt.textEx("愿每一次重逢，都成为新的冒险。", pt.rectL(52, 452, 390, 22), 10.5, fontStyleRegular, argb(0xFF, 0xDE, 0xD4, 0xE6), stringAlignNear, stringAlignCenter, false)
	pt.textEx("DNF_Start  ·  "+version, pt.rectL(31, 515, 420, 14), 8.5, fontStyleRegular, argb(0xFF, 0xC1, 0xB9, 0xCE), stringAlignNear, stringAlignCenter, false)
	pt.textEx("115US", pt.rectL(795, 515, 145, 14), 8.5, fontStyleRegular, argb(0xFF, 0xB8, 0xB0, 0xC6), stringAlignFar, stringAlignCenter, false)
	pt.lanLoginPanel(form, lr)
}

func (pt painter) drawImage(image uintptr, r rect) {
	if image != 0 {
		procGdipDrawImageRectI.Call(pt.g, image, uintptr(ir(r.x)), uintptr(ir(r.y)), uintptr(ir(r.w)), uintptr(ir(r.h)))
	}
}

func (pt painter) lanLoginPanel(form *lanLoginForm, lr *layoutRegions) {
	card := pt.rectL(652, 62, 287, 452)
	lr.lanLoginPanel = card
	shadow := card
	shadow.y += pt.s(6)
	pt.fillRound(shadow, pt.s(20), black(0x4F))
	cardFill := argb(0xF2, 0x1C, 0x1C, 0x29)
	pt.fillRoundGradV(card, pt.s(20), argb(0xF8, 0x27, 0x25, 0x36), cardFill)
	pt.strokeRoundOver(card, pt.s(20), pt.s(1), argb(0x26, 0xE8, 0xE1, 0xF7), cardFill)

	gold := argb(0xFF, 0xE3, 0xCF, 0xA9)
	light := argb(0xFF, 0xF0, 0xE9, 0xF4)
	muted := argb(0xFF, 0xB9, 0xAF, 0xC7)
	if pt.as.witch != 0 {
		pt.drawImage(pt.as.witch, pt.rectL(769, 70, 53, 44))
	}
	pt.textEx("欢迎回到阿拉德", pt.rectL(669, 111, 253, 25), 16, fontStyleRegular, light, stringAlignCenter, stringAlignCenter, false)
	pt.textEx("每一段冒险，都值得重新启程", pt.rectL(669, 136, 253, 16), 9, fontStyleRegular, muted, stringAlignCenter, stringAlignCenter, false)

	lr.lanLoginTab = pt.rectL(671, 158, 119, 31)
	lr.lanRegisterTab = pt.rectL(800, 158, 119, 31)
	pt.accountLoginTab(lr.lanLoginTab, "账号登录", !form.registering)
	pt.accountLoginTab(lr.lanRegisterTab, "账号注册", form.registering)

	pt.textEx("账号", pt.rectL(673, 193, 245, 16), 10, fontStyleRegular, muted, stringAlignNear, stringAlignCenter, false)
	accountField := pt.rectL(671, 210, 248, 39)
	pt.loginField(accountField)
	lr.lanAccountEdit = pt.rectL(683, 215, 222, 29)

	pt.textEx("密码", pt.rectL(673, 256, 245, 16), 10, fontStyleRegular, muted, stringAlignNear, stringAlignCenter, false)
	passwordField := pt.rectL(671, 273, 248, 39)
	pt.loginField(passwordField)
	lr.lanPasswordEdit = pt.rectL(683, 278, 182, 29)
	lr.lanPasswordVisibility = pt.rectL(866, 275, 48, 35)
	visibility := "显示"
	if form.showPassword {
		visibility = "隐藏"
	}
	pt.textEx(visibility, lr.lanPasswordVisibility, 9, fontStyleRegular, gold, stringAlignCenter, stringAlignCenter, false)

	statusRect := pt.rectL(671, 337, 248, 23)
	primaryY, footerY := float32(364), float32(417)
	if form.registering {
		pt.textEx("确认密码", pt.rectL(673, 315, 245, 16), 10, fontStyleRegular, muted, stringAlignNear, stringAlignCenter, false)
		confirmField := pt.rectL(671, 332, 248, 39)
		pt.loginField(confirmField)
		lr.lanConfirmEdit = pt.rectL(683, 337, 222, 29)
		statusRect = pt.rectL(671, 372, 248, 21)
		primaryY, footerY = 396, 449
	} else {
		lr.lanRememberAccount = pt.rectL(671, 315, 112, 20)
		lr.lanRememberPassword = pt.rectL(789, 315, 120, 20)
		pt.loginRememberBox(lr.lanRememberAccount, "记住账号", form.rememberAccount)
		pt.loginRememberBox(lr.lanRememberPassword, "记住密码", form.rememberPassword)
	}
	if form.status != "" {
		color := argb(0xFF, 0xA2, 0xDD, 0xB2)
		if form.statusError {
			color = argb(0xFF, 0xFF, 0xB9, 0xB4)
		}
		pt.textEx(form.status, statusRect, 9.5, fontStyleRegular, color, stringAlignCenter, stringAlignCenter, false)
	}

	lr.lanSubmit = pt.rectL(671, primaryY, 248, 45)
	lr.lanSubmitEnabled = form.ready && !form.submitting && !form.launched
	buttonColor := argb(0xFF, 0x70, 0x50, 0x38)
	if form.submitting || !form.ready || form.launched {
		buttonColor = argb(0xFF, 0x50, 0x43, 0x48)
	}
	pt.fillRound(lr.lanSubmit, pt.s(9), buttonColor)
	pt.strokeRoundOver(lr.lanSubmit, pt.s(9), pt.s(1), argb(0xFF, 0xB8, 0x8A, 0x54), buttonColor)
	buttonText := "登录并开始游戏"
	if form.registering {
		buttonText = "创建账号"
	} else if form.launched {
		buttonText = "游戏运行中"
	} else if form.submitting {
		buttonText = "正在连接…"
	} else if !form.ready && !form.statusError {
		buttonText = "正在准备连接…"
	}
	pt.textEx(buttonText, lr.lanSubmit, 13.5, fontStyleRegular, argb(0xFF, 0xFF, 0xE6, 0xBB), stringAlignCenter, stringAlignCenter, false)

	link := "还没有账号？注册"
	if form.registering {
		link = "已有账号？去登录"
	}
	lr.lanModeSwitch = pt.rectL(671, footerY, 248, 24)
	lr.loginControlsEnabled = !form.submitting && !form.launched
	pt.textEx(link, lr.lanModeSwitch, 9.5, fontStyleRegular, muted, stringAlignCenter, stringAlignCenter, false)
}

func (pt painter) accountLoginTab(r rect, text string, selected bool) {
	fill := argb(0x22, 0xFF, 0xFF, 0xFF)
	color := argb(0xFF, 0xB9, 0xAF, 0xC7)
	if selected {
		fill = argb(0x56, 0xD6, 0xAD, 0x72)
		color = argb(0xFF, 0xF0, 0xD1, 0xA0)
	}
	pt.fillRound(r, pt.s(7), fill)
	if selected {
		underline := rect{x: r.x + r.w/2 - pt.s(35), y: r.y + r.h - pt.s(3), w: pt.s(70), h: pt.s(2)}
		pt.fillRound(underline, pt.s(1), argb(0xFF, 0xD6, 0xAD, 0x72))
	}
	pt.textEx(text, r, 11.5, fontStyleRegular, color, stringAlignCenter, stringAlignCenter, false)
}

func (pt painter) loginField(r rect) {
	fill := argb(0xE8, 0x20, 0x1D, 0x2E)
	pt.fillRound(r, pt.s(8), fill)
	pt.strokeRoundOver(r, pt.s(8), pt.s(1), argb(0x2A, 0xDE, 0xD3, 0xF0), fill)
}

func (pt painter) loginRememberBox(r rect, label string, checked bool) {
	box := rect{x: r.x, y: r.y + r.h/2 - pt.s(7), w: pt.s(14), h: pt.s(14)}
	if checked {
		pt.fillRound(box, pt.s(3), argb(0xFF, 0xD6, 0xAD, 0x72))
		pt.thickLine(box.x+pt.s(3), box.y+pt.s(7), box.x+pt.s(6), box.y+pt.s(10), pt.s(1.8), argb(0xFF, 0x29, 0x24, 0x32))
		pt.thickLine(box.x+pt.s(6), box.y+pt.s(10), box.x+pt.s(12), box.y+pt.s(3), pt.s(1.8), argb(0xFF, 0x29, 0x24, 0x32))
	} else {
		pt.strokeRoundOver(box, pt.s(3), pt.s(1), argb(0x8D, 0x8D, 0x86, 0x9B), argb(0x00, 0, 0, 0))
	}
	pt.textEx(label, rect{x: box.x + pt.s(20), y: r.y, w: r.w - pt.s(20), h: r.h}, 10.5, fontStyleRegular, argb(0xFF, 0xB9, 0xAF, 0xC7), stringAlignNear, stringAlignCenter, false)
}

func (a *app) syncLANLoginControls(form *lanLoginForm, lr layoutRegions) {
	c := &a.loginControls
	if form == nil || !lr.hasLANLogin || lr.hasOverlay || lr.settingsOpen {
		if c.visible {
			for _, hwnd := range []uintptr{c.account, c.password, c.confirm} {
				if hwnd != 0 {
					procShowWindow.Call(hwnd, swHide)
				}
			}
			c.visible = false
		}
		return
	}
	if c.account == 0 {
		c.account = a.createLANEdit(lanEditAccountID, lr.lanAccountEdit, 32, "请输入游戏账号", false)
		c.password = a.createLANEdit(lanEditPasswordID, lr.lanPasswordEdit, 64, "请输入密码", true)
		c.confirm = a.createLANEdit(lanEditConfirmID, lr.lanConfirmEdit, 64, "再次输入密码", true)
		c.brush, _, _ = procCreateSolidBrush.Call(0x002E1D20)
	}
	if c.account == 0 || c.password == 0 || c.confirm == 0 {
		return
	}
	a.settingLANLoginFields = true
	defer func() { a.settingLANLoginFields = false }()
	positionLANEdit(c.account, lr.lanAccountEdit)
	positionLANEdit(c.password, lr.lanPasswordEdit)
	positionLANEdit(c.confirm, lr.lanConfirmEdit)
	setLANEditText(c.account, &c.lastAccount, form.account)
	setLANEditText(c.password, &c.lastPassword, form.password)
	setLANEditText(c.confirm, &c.lastConfirm, form.confirmation)
	procSendMessageW.Call(c.password, emSetPasswordChar, passwordChar(form.showPassword), 0)
	procSendMessageW.Call(c.confirm, emSetPasswordChar, uintptr('*'), 0)
	fieldsEnabled := !form.submitting && !form.launched
	procEnableWindow.Call(c.account, boolToUintptr(fieldsEnabled))
	procEnableWindow.Call(c.password, boolToUintptr(fieldsEnabled))
	procEnableWindow.Call(c.confirm, boolToUintptr(fieldsEnabled))
	procShowWindow.Call(c.account, swShow)
	procShowWindow.Call(c.password, swShow)
	if form.registering {
		procShowWindow.Call(c.confirm, swShow)
	} else {
		procShowWindow.Call(c.confirm, swHide)
	}
	if !c.visible {
		procSetFocus.Call(c.account)
		c.visible = true
	}
	c.showPassword = form.showPassword
}

func (a *app) createLANEdit(id int, r rect, limit int, hint string, password bool) uintptr {
	class, _ := syscall.UTF16PtrFromString("EDIT")
	empty, _ := syscall.UTF16PtrFromString("")
	style := uintptr(wsChild | wsTabStop | esAutoHScroll)
	if password {
		style |= esPassword
	}
	hwnd, _, _ := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(empty)), style,
		uintptr(int32(r.x)), uintptr(int32(r.y)), uintptr(int32(r.w)), uintptr(int32(r.h)),
		a.hwnd, uintptr(id), 0, 0)
	if hwnd == 0 {
		return 0
	}
	procSendMessageW.Call(hwnd, emSetLimitText, uintptr(limit), 0)
	font, _, _ := procGetStockObject.Call(stockDefaultGUIFont)
	procSendMessageW.Call(hwnd, wmSetFont, font, 1)
	cue, _ := syscall.UTF16PtrFromString(hint)
	procSendMessageW.Call(hwnd, emSetCueBanner, 1, uintptr(unsafe.Pointer(cue)))
	return hwnd
}

func positionLANEdit(hwnd uintptr, r rect) {
	if hwnd == 0 || r.w <= 0 || r.h <= 0 {
		if hwnd != 0 {
			procShowWindow.Call(hwnd, swHide)
		}
		return
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(int32(r.x)), uintptr(int32(r.y)), uintptr(int32(r.w)), uintptr(int32(r.h)), swpNoZOrder|swpNoActivate)
}

func setLANEditText(hwnd uintptr, last *string, value string) {
	if hwnd == 0 || *last == value {
		return
	}
	text, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return
	}
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(text)))
	*last = value
}

func readLANEditText(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLenW.Call(hwnd)
	if length == 0 || length > 4096 {
		return ""
	}
	buffer := make([]uint16, int(length)+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return syscall.UTF16ToString(buffer)
}

func passwordChar(show bool) uintptr {
	if show {
		return 0
	}
	return uintptr('*')
}

func boolToUintptr(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

func (a *app) destroyLANLoginControls() {
	for _, hwnd := range []uintptr{a.loginControls.account, a.loginControls.password, a.loginControls.confirm} {
		if hwnd != 0 {
			procDestroyWindow.Call(hwnd)
		}
	}
	if a.loginControls.brush != 0 {
		procDeleteObject.Call(a.loginControls.brush)
	}
}

func (a *app) loginEditBackground(hdc uintptr) uintptr {
	if a.loginControls.brush == 0 {
		return 0
	}
	procSetTextColor.Call(hdc, 0x00F4E9F0)
	procSetBkColor.Call(hdc, 0x002E1D20)
	return a.loginControls.brush
}
