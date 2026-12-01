// app.go — 账号登录页的状态机与局域网操作编排。
//
// 登录页按本机地址自动准备主机服务端或连接客机。游戏运行期间可从设置中关闭游戏、
// 重启主机服务端或更新服务器数据；关闭时按本包服务进程状态决定是否收尾。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type app struct {
	p      paths
	cfg    config
	lg     *logger
	assets *uiAssets

	hwnd                  uintptr
	dpi                   float32
	cw, ch                int
	regions               layoutRegions
	hover                 hoverKind
	pressed               hoverKind
	spin                  float32
	exitSt                int32
	modScrollDragging     bool
	modScrollGrab         float32
	paintDirty            atomic.Bool
	frame, backdrop       paintBuffer
	drawnOverlay          *overlay
	loginControls         lanLoginControls
	settingLANLoginFields bool

	mu             sync.Mutex
	polling        bool
	opSerial       uint64
	closePending   bool
	warm           *derivedWarmup
	srv            srvState
	cli            cliState
	busy           opKind
	stage          string
	progTarget     int
	progShown      int
	detail         string
	note           string
	noteErr        bool
	noteTill       time.Time
	noteGone       bool
	overlay        *overlay
	mods           *modManagerView
	cliPids        []uint32
	verText        string
	lanHostMode    bool
	lanHostActive  bool
	lanGatewayPort int
	lanLogin       *lanLoginForm
	settingsOpen   bool
}

func newApp(p paths, cfg config, lg *logger, _ options) *app {
	short := releaseTag
	if fields := strings.Fields(releaseTag); len(fields) > 0 {
		short = fields[0]
	}
	return &app{
		p:              p,
		cfg:            cfg,
		lg:             lg,
		assets:         newUIAssets(),
		srv:            srvDetecting,
		cli:            cliNone,
		verText:        short,
		lanGatewayPort: gatewayPort,
	}
}

// ---------------------------------------------------------------- 状态视图

func (a *app) snapshot(cw, ch int) *uiState {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := &uiState{
		S:             float32(cw) / 960.0,
		srv:           a.srv,
		cli:           a.cli,
		busy:          a.busy,
		stage:         a.stage,
		detail:        a.detail,
		progress:      a.progShown,
		note:          a.note,
		noteErr:       a.noteErr,
		noteTill:      a.noteTill,
		now:           time.Now(),
		overlay:       a.overlay,
		lanHostActive: a.lanHostActive,
		lanHostMode:   a.lanHostMode,
		settingsOpen:  a.settingsOpen,
		lanLogin:      nil,
		hover:         a.hover,
		pressed:       a.pressed,
		spin:          a.spin,
		ver:           a.verText,
	}
	if a.lanLogin != nil {
		form := *a.lanLogin
		st.lanLogin = &form
	}
	if a.mods != nil {
		copy := *a.mods
		st.mods = &copy
	}
	if st.busy == opNone {
		st.progress = 0
	}
	return st
}

func (a *app) invalidateView() {
	a.repaint()
}

func (a *app) setViewLocked(srv srvState, setSrv bool, cli cliState, setCli bool) {
	if setSrv {
		a.srv = srv
	}
	if setCli {
		a.cli = cli
	}
}

func (a *app) setServerState(s srvState) {
	a.mu.Lock()
	a.srv = s
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) setStage(text string) {
	a.mu.Lock()
	a.stage = text
	a.mu.Unlock()
	a.invalidateView()
	if a.lg != nil && text != "" {
		a.lg.line("stage: %s", text)
	}
}

func (a *app) setNote(text string, errText bool) {
	a.mu.Lock()
	a.note = text
	a.noteErr = errText
	a.noteTill = time.Now().Add(8 * time.Second)
	a.noteGone = false
	a.mu.Unlock()
	a.invalidateView()
}

// setDetail 更新阶段内的细化提示，不写日志（秒级更新）。
func (a *app) setDetail(text string) {
	a.mu.Lock()
	changed := a.detail != text
	a.detail = text
	a.mu.Unlock()
	if changed {
		a.invalidateView()
	}
}

func (a *app) setProgressTarget(v int) {
	a.mu.Lock()
	if v > a.progTarget {
		a.progTarget = v
	}
	a.mu.Unlock()
}

func (a *app) creepProgress(ceiling int) {
	a.mu.Lock()
	if a.progTarget < ceiling {
		a.progTarget++
	}
	a.mu.Unlock()
}

func (a *app) hasOverlay() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.overlay != nil
}

func (a *app) currentOverlay() *overlay {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.overlay
}

func (a *app) showOverlay(ov *overlay) {
	a.mu.Lock()
	if !a.closePending {
		a.overlay = ov
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) dismissOverlay() {
	a.mu.Lock()
	a.overlay = nil
	a.mu.Unlock()
	a.invalidateView()
}

// ---------------------------------------------------------------- 动画与轮询

func (a *app) tickAnim() {
	a.mu.Lock()
	animate := false
	if a.busy != opNone {
		a.spin += 0.17
		animate = true
	}
	if a.progShown != a.progTarget {
		step := 1
		if a.progTarget-a.progShown > 16 {
			step = 2
		}
		a.progShown += step
		if a.progShown > a.progTarget {
			a.progShown = a.progTarget
		}
		animate = true
	}
	if !a.noteGone && !a.noteTill.IsZero() && time.Now().After(a.noteTill) {
		a.noteGone = true
		animate = true
	}
	a.mu.Unlock()
	if animate {
		a.repaint()
	}
}

// 定时器只发起一次后台复核。操作开始后丢弃此前的探测结果。
func (a *app) pollStatus() {
	a.mu.Lock()
	if a.polling || a.busy != opNone || a.closePending {
		a.mu.Unlock()
		return
	}
	a.polling = true
	serial, checkClient := a.opSerial, a.cli == cliNone
	a.mu.Unlock()
	go a.detectStatus(serial, checkClient)
}

func (a *app) detectStatus(serial uint64, checkClient bool) {
	want := srvStopped
	if serverReady(a.p, a.cfg) {
		want = srvRunning
	}
	var pids []uint32
	if checkClient {
		pids = clientProcesses(a.p.clientDir)
	}
	a.mu.Lock()
	a.polling = false
	if a.opSerial != serial {
		a.mu.Unlock()
		return
	}
	changed := a.srv != want
	a.srv = want
	adopted := a.cli == cliNone && len(pids) > 0
	if adopted {
		a.cli = cliRunning
		a.cliPids = append([]uint32(nil), pids...)
	}
	a.mu.Unlock()
	if changed || adopted {
		a.invalidateView()
	}
	if adopted {
		a.lg.line("poll: adopting client pid(s) %v", pids)
		go a.observeClientExit(pids)
	}
}

func (a *app) refreshServerState() {
	if serverReady(a.p, a.cfg) {
		a.setServerState(srvRunning)
		return
	}
	a.mu.Lock()
	srv, busy := a.srv, a.busy
	a.mu.Unlock()
	// 启动/重启进行中，端口还没监听是正常的等待，不是"未运行"。
	// 以前这里会把 srvStarting 一起打回 srvStopped，界面上就出现
	// 「正在启动数据库与游戏服务端」配「服务端 未运行」的矛盾状态。
	if busy != opNone && (srv == srvStarting || srv == srvRestarting) {
		return
	}
	if srv == srvRunning || srv == srvDetecting || srv == srvStarting || srv == srvRestarting {
		a.setServerState(srvStopped)
	}
}

// ---------------------------------------------------------------- 生命周期入口

// onOpen 在窗口创建后发起后台体检与状态识别。
func (a *app) onOpen() {
	a.openLANLogin(lanHostIP, gatewayPort)
	a.pollStatus()
	go a.initialDetect()
}

func (a *app) initialDetect() {
	a.lg.line("gui open: dpi=%.2f size=%dx%d", a.dpi, a.cw, a.ch)
	role, err := detectLANRole()
	if err != nil {
		a.setLANLoginReadiness(false, "本机地址需为 192.168.1.2 或 192.168.1.3", true)
		a.lg.line("gui open: LAN role detection failed: %v", err)
		return
	}
	if role == lanRoleGuest {
		a.setLANLoginReadiness(true, "", false)
		a.lg.line("gui open: LAN guest client; host=%s", lanHostIP)
		return
	}
	a.mu.Lock()
	a.lanHostMode = true
	a.mu.Unlock()
	a.setLANLoginReadiness(false, "正在启动服务…", false)
	a.lg.line("gui open: LAN host; starting service automatically")
	go a.opStartLANHost()
}

func (a *app) observeClientExit(pids []uint32) {
	outcomes := waitForClientExit(a.p, a.lg, pids)
	text, abnormal := clientExitText(outcomes)
	a.clientEnded(text, abnormal)
}

func (a *app) clientEnded(text string, abnormal bool) {
	a.mu.Lock()
	busy := a.busy
	a.cli = cliEnded
	if abnormal {
		a.cli = cliCrashed
	}
	a.note = text
	a.noteErr = abnormal
	a.noteTill = time.Now().Add(10 * time.Second)
	a.noteGone = false
	if form := a.lanLogin; form != nil && form.launched {
		form.launched = false
		form.submitting = false
		form.status = "游戏已退出"
		if abnormal {
			form.status = "游戏异常退出"
		}
		form.statusError = abnormal
	}
	if busy == opStopGame || busy == opStart {
		a.busy = opNone
		a.stage = ""
	}
	a.mu.Unlock()
	a.lg.line("client session end: %s", text)
	a.invalidateView()
}

// beginOp 占用操作位；同时只能有一个操作，覆盖面板打开时也不允许。
func (a *app) beginOp(kind opKind, srv srvState, setSrv bool, cli cliState, setCli bool) bool {
	a.mu.Lock()
	if a.busy != opNone || a.overlay != nil || a.closePending {
		a.mu.Unlock()
		return false
	}
	a.opSerial++
	a.busy = kind
	a.stage = ""
	a.detail = ""
	a.progTarget = 0
	a.progShown = 0
	a.setViewLocked(srv, setSrv, cli, setCli)
	a.mu.Unlock()
	a.repaint()
	return true
}

func (a *app) endOp(kind opKind) {
	a.mu.Lock()
	if a.busy == kind {
		a.busy = opNone
		a.stage = ""
		a.detail = ""
	}
	if kind == opLANJoin && a.cli == cliLaunching {
		// 登录失败路径结束：客户端状态回到未启动。
		a.cli = cliNone
	}
	a.mu.Unlock()
	a.invalidateView()
}

// pr 把链路进度接进界面；clean/startChain/shutdown 直接复用。
func (a *app) pr() *guiProgress { return &guiProgress{a: a} }

type guiProgress struct {
	a *app
}

func (g *guiProgress) Stage(text string) {
	if g != nil {
		g.a.setStage(text)
	}
}

func (g *guiProgress) Set(percent int) {
	if g != nil {
		g.a.setProgressTarget(percent)
	}
}

func (g *guiProgress) Creep(ceiling int) {
	if g != nil {
		g.a.creepProgress(ceiling)
	}
}

func (g *guiProgress) Log(format string, args ...any) {
	if g != nil && g.a.lg != nil {
		g.a.lg.line(format, args...)
	}
}

func (g *guiProgress) Detail(text string) {
	if g != nil {
		g.a.setDetail(text)
	}
}

var _ progressReporter = (*guiProgress)(nil)

// ---------------------------------------------------------------- 输入动作

func (a *app) onClick(hv hoverKind) {
	switch hv {
	case hvMin:
		// 最小化 = 收进托盘图标：窗口隐藏、图标常驻、本地环境继续跑。
		// 关闭（×）才走停止链路，两者语义分开。
		a.minimize()
	case hvClose:
		a.requestClose()
	case hvSettings:
		a.mu.Lock()
		a.settingsOpen = !a.settingsOpen
		a.mu.Unlock()
		a.invalidateView()
	case hvSettingsCloseGame:
		a.closeSettingsMenu()
		go a.opCloseGame()
	case hvSettingsRestart:
		a.closeSettingsMenu()
		a.mu.Lock()
		hostActive := a.lanHostActive
		a.mu.Unlock()
		if hostActive {
			a.restartAction()
		} else {
			go a.opStartLANHost()
		}
	case hvSettingsRefreshData:
		a.closeSettingsMenu()
		a.refreshDataAction()
	case hvSettingsMods:
		a.closeSettingsMenu()
		a.openModManager()
	case hvLANLoginTab:
		a.switchLANLoginMode(false)
	case hvLANRegisterTab:
		a.switchLANLoginMode(true)
	case hvLANRememberAccount:
		a.toggleLANRememberAccount()
	case hvLANRememberPassword:
		a.toggleLANRememberPassword()
	case hvLANPasswordVisibility:
		a.toggleLANPasswordVisibility()
	case hvLANModeSwitch:
		a.mu.Lock()
		registering := a.lanLogin != nil && !a.lanLogin.registering
		a.mu.Unlock()
		a.switchLANLoginMode(registering)
	case hvLANSubmit:
		a.submitLANLogin()
	case hvRestart:
		a.restartAction()
	case hvRefreshData:
		a.refreshDataAction()
	case hvMods:
		a.openModManager()
	case hvModsBack, hvModsHost, hvModsChinese, hvModsSave, hvModsReset:
		a.modManagerAction(hv)
	case hvCheckbox:
		a.toggleCheckbox()
	default:
		if hv >= hvModsRowBase {
			a.modManagerAction(hv)
			return
		}
		if idx := int(hv) - int(hvOvBtn0); idx >= 0 && idx <= 2 {
			if ov := a.currentOverlay(); ov != nil && idx < len(ov.buttons) {
				a.overlayAction(ov.buttons[idx].action)
			}
		}
	}
}

func (a *app) closeSettingsMenu() {
	a.mu.Lock()
	a.settingsOpen = false
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) toggleCheckbox() {
	a.mu.Lock()
	if a.overlay != nil && a.overlay.checkbox != "" {
		a.overlay.checked = !a.overlay.checked
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) opStartLANHost() {
	if !a.beginOp(opStart, srvStarting, true, cliNone, false) {
		return
	}
	defer a.endOp(opStart)
	a.stopDerivedWarmup()
	p, cfg, lg, pr := a.p, a.cfg, a.lg, a.pr()

	a.mu.Lock()
	active := a.lanHostActive
	activePort := a.lanGatewayPort
	a.mu.Unlock()
	if active && serverReady(p, cfg) {
		a.setStage("正在打开主机登录")
		a.setLANLoginPort(activePort)
		a.setLANLoginReadiness(true, "", false)
		return
	}
	if serverReady(p, cfg) {
		if len(clientProcesses(p.clientDir)) > 0 {
			a.setLANLoginReadiness(false, "请先关闭正在运行的游戏", true)
			a.showOpError("本机服务端已在运行。", "请先关闭当前游戏，再启动服务。")
			a.refreshServerState()
			return
		}
		a.setStage("正在切换服务模式")
		if err := shutdown(p, cfg, lg, pr); err != nil {
			a.setLANLoginReadiness(false, "无法切换服务模式", true)
			a.showOpError("无法切换服务模式。", err.Error())
			a.refreshServerState()
			return
		}
	}
	a.setStage("正在检查服务")
	problems, _ := verify(p, cfg)
	if len(problems) > 0 {
		a.setLANLoginReadiness(false, "运行环境检查未通过", true)
		a.showOverlay(errorOverlay("运行环境检查未通过", problems))
		a.refreshServerState()
		return
	}
	healConfigs(p, lg)
	if err := configureLANFirewall(filepath.Join(p.serverBinDir, "wireprobe-pvf.exe")); err != nil {
		a.setLANLoginReadiness(false, "服务防火墙配置失败", true)
		a.showOpError("服务防火墙配置失败。", err.Error())
		a.refreshServerState()
		return
	}

	a.setStage("正在清理上一局残留")
	if err := clean(p, cfg, lg, pr); err != nil {
		a.setLANLoginReadiness(false, "清理未完成，已拒绝启动", true)
		a.showOpError("清理未完成，已拒绝启动。", err.Error())
		a.refreshServerState()
		return
	}
	lg.line("script sync: skipped (manual packaging policy)")

	a.setStage("正在启动服务")
	hostGatewayPort := gatewayPort
	err := withLANHostEnvironment(func() error {
		if err := startChain(p, cfg, lg, pr, options{progress: true, serverOnly: true, lanHost: lanHostIP}); err != nil {
			return err
		}
		port, _ := findGatewaySession(p, cfg)
		if port > 0 {
			hostGatewayPort = port
		}
		return nil
	})
	if err != nil {
		a.setStage("服务启动失败，正在关闭服务")
		a.setLANLoginReadiness(false, "服务启动失败", true)
		_ = shutdown(p, cfg, lg, pr)
		a.showOpError("服务启动失败。", err.Error()+"\n最近一次会话日志：\n"+recentSessionLog(p))
		a.refreshServerState()
		return
	}
	a.mu.Lock()
	a.srv = srvRunning
	a.cli = cliNone
	a.lanHostActive = true
	a.lanGatewayPort = hostGatewayPort
	a.note = "服务已启动，登录界面已就绪"
	a.noteErr = false
	a.noteTill = time.Now().Add(8 * time.Second)
	a.noteGone = false
	a.mu.Unlock()
	a.invalidateView()
	a.setLANLoginPort(hostGatewayPort)
	a.setLANLoginReadiness(true, "", false)
	lg.line("LAN host ready: host=%s guest=%s", lanHostIP, lanGuestIP)
}

func (a *app) restartAction() {
	a.mu.Lock()
	busy, ov, cli := a.busy, a.overlay, a.cli
	a.mu.Unlock()
	if busy != opNone || ov != nil {
		return
	}
	if cli == cliRunning || cli == cliClosing {
		a.showOverlay(confirmRestartOverlay())
		return
	}
	go a.opRestartDo()
}

func (a *app) overlayAction(action int) {
	switch action {
	case actCancel, actDismiss:
		a.dismissOverlay()
	case actMinimizeToTray:
		a.dismissOverlay()
		a.minimize()
	case actExitConfirm:
		a.dismissOverlay()
		a.closeProceed()
	case actOpenLog:
		openLogFile(a.p.exeDir, a.lg)
	case actRestartGo:
		a.dismissOverlay()
		go a.opRestartDo()
	}
}

func (a *app) requestClose() {
	a.startClose(false)
}

// closeProceed 处理托盘「退出」及面板内已确认的退出。
func (a *app) closeProceed() {
	a.startClose(true)
}

func (a *app) startClose(confirmed bool) {
	a.mu.Lock()
	if a.closePending || (!confirmed && a.overlay != nil) {
		a.mu.Unlock()
		return
	}
	a.closePending = true
	a.opSerial++
	busy := a.busy != opNone
	a.mu.Unlock()
	go a.finishClose(confirmed, busy)
}

func (a *app) finishClose(confirmed, busy bool) {
	a.stopDerivedWarmup()
	p, cfg, lg := a.p, a.cfg, a.lg
	if !busy && !serverSessionPresent(p, cfg) {
		a.quit()
		return
	}
	if !busy && !confirmed {
		a.mu.Lock()
		a.overlay = confirmExitOverlay()
		a.closePending = false
		a.mu.Unlock()
		a.invalidateView()
		return
	}
	a.mu.Lock()
	a.overlay = nil
	a.busy = opStopEnv
	a.srv = srvStopping
	a.stage = "正在停止本地环境"
	a.detail = ""
	a.progShown, a.progTarget = 0, 0
	a.mu.Unlock()
	a.invalidateView()
	if confirmed {
		procPostMessageW.Call(a.hwnd, wmAppRestore, 0, 0)
	}
	if err := shutdown(p, cfg, lg, a.pr()); err != nil && !busy {
		want := srvStopped
		if serverReady(p, cfg) {
			want = srvRunning
		}
		ov := a.opErrorOverlay("本地环境停止未完成。", err.Error())
		a.mu.Lock()
		a.closePending = false
		a.busy, a.srv = opNone, want
		a.stage, a.detail = "", ""
		a.overlay = ov
		a.mu.Unlock()
		a.invalidateView()
		return
	}
	lg.line("stop: environment exit from gui")
	a.quit()
}

// 就绪端口消失时，仍在收尾的编排器或本包存储进程也需要正常关闭。
func serverSessionPresent(p paths, cfg config) bool {
	rules := append(gatewayKillRules(p, cfg), storageKillRules(p)...)
	rules = append(rules, killRule{dir: p.serverBinDir, exact: []string{"dfolauncher.exe"}})
	return len(matchingProcesses(rules)) != 0
}

// minimize 把窗口收进托盘后台：窗口隐藏、托盘图标保留，点托盘左键恢复；
// 启动器与本地环境都保持运行。
func (a *app) minimize() {
	procShowWindow.Call(a.hwnd, swHide)
}

func (a *app) quit() {
	if a.hwnd != 0 {
		procPostMessageW.Call(a.hwnd, wmAppQuit, 0, 0)
	} else {
		procPostQuitMessage.Call(0)
	}
}

func (a *app) exitCode() int { return int(atomic.LoadInt32(&a.exitSt)) }

func openLogFile(exeDir string, lg *logger) {
	path := filepath.Join(exeDir, logName)
	target, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	dir, _ := syscall.UTF16PtrFromString(exeDir)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)),
		0, uintptr(unsafe.Pointer(dir)), swShownormal)
	_ = lg
}

// ---------------------------------------------------------------- 覆盖面板

func errorOverlay(title string, lines []string) *overlay {
	return &overlay{
		title:   title,
		lines:   lines,
		errText: true,
		buttons: []overlayButton{
			{label: "打开日志", action: actOpenLog},
			{label: "知道了", primary: true, action: actDismiss},
		},
	}
}

func confirmRestartOverlay() *overlay {
	return &overlay{
		title: "重启服务端",
		lines: []string{
			"游戏正在运行，重启服务端会断开当前连接。",
			"重启完成后在游戏里重新登录即可继续。",
		},
		buttons: []overlayButton{
			{label: "取消", action: actCancel},
			{label: "重启服务端", primary: true, action: actRestartGo},
		},
	}
}

// confirmExitOverlay 是关闭（×）时的选择面板。默认建议收进托盘：本地环境
// 继续跑，托盘左键随时恢复窗口；只有明确选「停止并退出」才结束服务端。
func confirmExitOverlay() *overlay {
	return &overlay{
		title: "关闭启动器",
		lines: []string{
			"最小化到托盘：窗口收起，本地环境继续运行，点托盘图标随时打开。",
			"停止并退出：同时关闭本地环境，游戏连接会断开。",
		},
		buttons: []overlayButton{
			{label: "最小化到托盘", primary: true, action: actMinimizeToTray},
			{label: "停止并退出", action: actExitConfirm},
			{label: "取消", action: actCancel},
		},
	}
}

// ---------------------------------------------------------------- 设置

func (a *app) settingsPath() string { return filepath.Join(a.p.exeDir, settingsName) }

// saveSetting 只改 settings 里一个字段，其余内容原样保留；写成功返回 true。
func (a *app) saveSetting(field, mode string) bool {
	path := a.settingsPath()
	text := ""
	if raw, err := os.ReadFile(path); err == nil {
		text = string(raw)
	}
	var next string
	if text != "" {
		if updated := replaceJSONField(text, field, mode); updated != "" {
			next = updated
		} else if trimmed := strings.TrimSpace(text); strings.HasPrefix(trimmed, "{") && len(trimmed) > 1 {
			next = "{\n  \"" + field + "\": \"" + mode + "\"," + trimmed[1:]
		}
	} else {
		next = "{\n  \"" + field + "\": \"" + mode + "\"\n}\n"
	}
	if next == "" || next == text {
		return false
	}
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		return false
	}
	a.lg.line("settings: %s <- %s", field, mode)
	return true
}

// ---------------------------------------------------------------- 操作

// opRestartDo 是「重启服务端」的执行体：结束本包网关后重跑 server-only 链，
// 存储保持原状（未运行会被链路拉起）。
func (a *app) opRestartDo() {
	if !a.beginOp(opRestart, srvRestarting, true, cliNone, false) {
		return
	}
	defer a.endOp(opRestart)
	a.stopDerivedWarmup()
	p, cfg, lg, pr := a.p, a.cfg, a.lg, a.pr()
	a.mu.Lock()
	lanHost := a.lanHostActive
	a.mu.Unlock()

	a.setStage("正在重启服务端")
	if targets := matchingProcesses(gatewayKillRules(p, cfg)); len(targets) > 0 {
		lg.line("restart: stopping %s", processLabel(targets))
		terminateProcesses(targets, lg)
	}
	coldInputs := warmFingerprint(p, cfg)
	start := func() error {
		if lanHost {
			if err := configureLANFirewall(filepath.Join(p.serverBinDir, "wireprobe-pvf.exe")); err != nil {
				return err
			}
		}
		opts := options{progress: true, serverOnly: true}
		if lanHost {
			opts.lanHost = lanHostIP
		}
		return startChain(p, cfg, lg, pr, opts)
	}
	var err error
	if lanHost {
		err = withLANHostEnvironment(start)
	} else {
		err = start()
	}
	if err != nil {
		a.showOpError("重启服务端失败。", err.Error()+"\n最近一次会话日志：\n"+recentSessionLog(p))
		a.refreshServerState()
		return
	}
	recordWarmInputs(warmStateDir(p), coldInputs, lg)
	a.setServerState(srvRunning)
	a.setNote("服务端已就绪", false)
}

// opCloseGame 是「关闭游戏」：先向客户端窗口投递 WM_CLOSE 优雅退出；
// 结束条件只有两个真实信号——客户端进程退出，或其窗口被系统判定为不响应
// （IsHungAppWindow：消息泵已死，不是人为计时上限）。不响应时按镜像归属
// 结束进程；最终状态由客户端观察器恢复。
func (a *app) opCloseGame() {
	if !a.beginOp(opStopGame, srvStopped, false, cliClosing, true) {
		return
	}
	defer a.endOp(opStopGame)
	p, lg := a.p, a.lg

	a.setStage("正在请求游戏退出")
	start := time.Now()
	tick := 0
	for {
		pids := clientProcesses(p.clientDir)
		if len(pids) == 0 {
			lg.line("close game: client exited gracefully")
			return
		}
		// 窗口已被系统判定不响应时，继续投 WM_CLOSE 没有意义——转进程结束。
		// 前两轮只投递不判定，让刚收到 WM_CLOSE 的正常客户端先消化。
		if tick >= 2 && windowsHung(pids) {
			lg.line("close game: client window unresponsive; force terminating")
			break
		}
		postCloseToPids(pids)
		tick++
		if tick%5 == 0 {
			a.setStage(fmt.Sprintf("正在请求游戏退出（%ds）", int(time.Since(start).Seconds())))
		}
		time.Sleep(400 * time.Millisecond)
	}

	a.setStage("正在结束游戏进程")
	targets := matchingProcesses([]killRule{clientKillRule(p)})
	if len(targets) > 0 {
		terminateProcesses(targets, lg)
	}
	for {
		if len(clientProcesses(p.clientDir)) == 0 {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func (a *app) showOpError(headline, detail string) {
	ov := a.opErrorOverlay(headline, detail)
	a.mu.Lock()
	if !a.closePending {
		a.busy = opNone
		a.stage = ""
		a.overlay = ov
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) opErrorOverlay(headline, detail string) *overlay {
	lines := append([]string{headline}, strings.Split(firstLines(detail, 8), "\n")...)
	for i := range lines {
		lines[i] = a.lg.relText(lines[i])
	}
	lines = append(lines, "详细记录见 "+logName+"。")
	return errorOverlay(headline, lines)
}

// ---------------------------------------------------------------- 服务端就绪

// serverReady 以「本包网关监听端口段中任一口」为服务端就绪判据（端口会按基准+自动避让
// 选定，会话不一定在 7001），与启动链一致。
func serverReady(p paths, cfg config) bool {
	_, up := findGatewaySession(p, cfg)
	return up
}
