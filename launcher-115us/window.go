// window.go — 窗口创建、消息循环与输入命中。
//
// 窗口是 WS_POPUP 无边框窗口：整个客户区由 drawSurface 一幅画完，标题栏拖动
// 通过 WM_NCHITTEST 返回 HTCAPTION 实现；最小化/关闭/两个胶囊按钮都是命中
// 区域。操作动画（旋转、进度缓动、状态灯呼吸）由 33ms 定时器驱动，空闲时不
// 重绘；服务端/客户端状态由 2s 定时器在空闲时复核。
package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// guiApps 把窗口句柄映射到 app 实例（窗口消息只带句柄，不带 Go 指针）。
var guiApps sync.Map

// runGUI starts the copied Flutter frontend and waits for it. The Go process
// remains the elevated bootstrapper and is also the single LAN login core.
func runGUI(p paths, cfg config, lg *logger, opts options) int {
	frontend := filepath.Join(p.exeDir, "DNF_Start_UI", "DNF_Start_UI.exe")
	if !regularFile(frontend) {
		fail(lg, "缺少 Flutter 登录界面。", "请使用 launcher-115us/build.cmd 完整构建并部署 DNF_Start_UI。")
		return 1
	}
	cmd := exec.Command(frontend)
	cmd.Dir = p.exeDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		fail(lg, "Flutter 登录界面启动失败。", err.Error())
		return 1
	}
	lg.line("flutter frontend started: %s", lg.rel(frontend))
	if err := cmd.Wait(); err != nil {
		lg.line("flutter frontend exited: %v", err)
		return 1
	}
	return 0
}

func systemDPI() float32 {
	hdc, _, _ := procGetDCProc.Call(0)
	if hdc == 0 {
		return 1
	}
	defer procReleaseDCProc.Call(0, hdc)
	dpi, _, _ := procGetDeviceCaps.Call(hdc, logpixelsx)
	if dpi == 0 {
		return 1
	}
	return float32(dpi) / 96.0
}

func (a *app) createWindow() bool {
	a.dpi = systemDPI()
	if a.dpi < 0.5 {
		a.dpi = 1
	}
	a.cw = int(960 * a.dpi)
	a.ch = int(540 * a.dpi)

	instance, _, _ := procGetModuleHandleW.Call(0)
	classNamePtr, _ := syscall.UTF16PtrFromString(launcherWindowClass)
	arrow, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{
		cbSize:    uint32(unsafe.Sizeof(wndClassEx{})),
		style:     csHredraw | csVredraw,
		wndProc:   syscall.NewCallback(guiWndProc),
		instance:  instance,
		cursor:    arrow,
		className: uintptr(unsafe.Pointer(classNamePtr)),
	}
	if r, _, e := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		a.lg.line("gui: RegisterClassExW failed: %v", e)
		return false
	}

	sw, _, _ := procGetSystemMetrics.Call(smcxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smcyScreen)
	x := (int(sw) - a.cw) / 2
	y := (int(sh) - a.ch) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	titlePtr, _ := syscall.UTF16PtrFromString(appName + " · 115US")
	style := uintptr(wsPopup | wsMinimizeBox | wsSysmenu | wsClipChildren)
	exStyle := uintptr(wsExAppWindow)
	hwnd, _, e := procCreateWindowExW.Call(exStyle, uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(titlePtr)), style,
		uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(a.cw)), uintptr(int32(a.ch)),
		0, 0, instance, 0)
	if hwnd == 0 {
		a.lg.line("gui: CreateWindowExW failed: %v", e)
		return false
	}
	a.hwnd = hwnd
	guiApps.Store(hwnd, a)
	a.addTrayIcon()

	// 无边框窗口的投影与（Win11 上的）圆角；失败只影响观感。
	var margins struct{ l, r, t, b int32 }
	margins.b = 1
	procDwmExtendFrame.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
	pref := int32(dwmcpRound)
	procDwmSetWndAttr.Call(hwnd, dwmwaCornerPref, uintptr(unsafe.Pointer(&pref)), 4)

	procSetTimer.Call(hwnd, timerAnim, 33, 0)
	procSetTimer.Call(hwnd, timerPoll, 2000, 0)

	a.paintDirty.Store(true)
	procShowWindow.Call(hwnd, swShownormal)
	return true
}

func (a *app) runLoop() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		// 0 = WM_QUIT，-1 = 错误。
		if r == 0 || r == ^uintptr(0) {
			return
		}
		if a.hasLANLogin() {
			if m.message == wmKeyDown && m.wParam == 0x0D { // VK_RETURN
				a.submitLANLogin()
				continue
			}
			if handled, _, _ := procIsDialogMessageW.Call(a.hwnd, uintptr(unsafe.Pointer(&m))); handled != 0 {
				continue
			}
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func guiWndProc(hwnd, message, wp, lp uintptr) uintptr {
	v, _ := guiApps.Load(hwnd)
	a, _ := v.(*app)
	if a == nil {
		return defWindowProc(hwnd, message, wp, lp)
	}
	switch message {
	case wmPaint:
		a.paint()
		return 0
	case wmCommand:
		if wp>>16 == enChange {
			a.onLANEditChanged(wp&0xFFFF, lp)
		}
		return 0
	case wmCtlColorEdit:
		return a.loginEditBackground(wp)
	case wmEraseBkgnd:
		return 1
	case wmNCHitTest:
		if a.hitTestCaption(lp) {
			return htCaption
		}
		return htClient
	case wmMouseMove:
		a.onMouseMove(lp)
		return 0
	case wmMouseWheel:
		x, y := a.clientPoint(lp)
		a.modManagerWheel(float32(int16(uint16(wp>>16))), x, y)
		return 0
	case wmCaptureChanged:
		a.modScrollPointerUp()
		a.pressed = hvNone
		return 0
	case wmMouseLeave:
		a.onMouseLeave()
		return 0
	case wmLButtonDown:
		a.onButtonDown(lp)
		return 0
	case wmLButtonUp:
		a.onButtonUp(lp)
		return 0
	case wmKeyDown:
		if wp == 0x1B { // VK_ESCAPE
			a.onEscape()
		}
		return 0
	case wmTimer:
		a.onTimer(wp)
		return 0
	case wmClose:
		a.requestClose()
		return 0
	case wmSysCommand:
		// 只拦我们自定义处理的命令；任务栏图标发来的恢复/关闭必须交给
		// 默认窗口过程，否则最小化后点任务栏图标窗口拉不回来、右键菜单
		// 的关闭也被静默吞掉——这正是「任务栏图标点不开」的成因。
		switch wp & 0xFFF0 {
		case scMinimize, scRestore, scClose:
			return defWindowProc(hwnd, message, wp, lp)
		}
		return 0
	case wmTrayIcon:
		a.onTray(lp)
		return 0
	case wmAppRestore:
		a.restoreWindow()
		return 0
	case wmAppQuit:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		a.destroyLANLoginControls()
		a.removeTrayIcon()
		guiApps.Delete(hwnd)
		procKillTimer.Call(hwnd, timerAnim)
		procKillTimer.Call(hwnd, timerPoll)
		procPostQuitMessage.Call(0)
		return 0
	}
	return defWindowProc(hwnd, message, wp, lp)
}

func defWindowProc(hwnd, message, wp, lp uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wp, lp)
	return r
}

// ---------------------------------------------------------------- 鼠标与命中

// lParamPoint 取消息坐标：WM_MOUSEMOVE/WM_LBUTTON* 的 lParam 本就是客户区
// 坐标，直接解；只有 WM_NCHITTEST 给的是屏幕坐标，那一路才走 clientPoint。
func lParamPoint(lp uintptr) (float32, float32) {
	sx := int32(int16(uint16(lp & 0xFFFF)))
	sy := int32(int16(uint16(lp >> 16)))
	return float32(sx), float32(sy)
}

func (a *app) clientPoint(lp uintptr) (float32, float32) {
	x, y := lParamPoint(lp)
	pt := struct{ x, y int32 }{x: int32(x), y: int32(y)}
	procScreenToClient.Call(a.hwnd, uintptr(unsafe.Pointer(&pt)))
	return float32(pt.x), float32(pt.y)
}

func (a *app) hitTestCaption(lp uintptr) bool {
	x, y := a.clientPoint(lp)
	lr := a.regions
	titleH := (46 * int(a.dpi))
	if int(y) >= titleH {
		return false
	}
	if lr.min.hit(x, y) || lr.close.hit(x, y) {
		return false
	}
	if lr.hasOverlay || lr.lanLoginPanel.hit(x, y) {
		return false
	}
	return true
}

func (a *app) viewDrawn() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	loginVisible := a.lanLogin != nil && a.mods == nil
	return a.overlay == a.drawnOverlay && (a.mods != nil) == a.regions.hasMods && loginVisible == a.regions.hasLANLogin
}

func (a *app) hitRegion(x, y float32) hoverKind {
	lr := a.regions
	if lr.close.hit(x, y) {
		return hvClose
	}
	if lr.min.hit(x, y) {
		return hvMin
	}
	if lr.hasOverlay {
		for i := 0; i < 3; i++ {
			if br, ok := lr.overlayButtonRect(i); ok && br.hit(x, y) {
				return hoverKind(int(hvOvBtn0) + i)
			}
		}
		if lr.ovCheckbox.w > 0 {
			// 命中区域放大到整行，方便点选。
			row := lr.ovCheckbox
			row.x -= 6 * a.dpi
			row.w = (176 - 24) * a.dpi
			row.h += 6 * a.dpi
			if row.hit(x, y) {
				return hvCheckbox
			}
		}
		return hvNone
	}
	if lr.hasMods {
		switch {
		case lr.modsBack.hit(x, y):
			return hvModsBack
		case lr.modsScrollThumb.hit(x, y):
			return hvModsScrollThumb
		case lr.modsScrollTrack.hit(x, y):
			return hvModsScrollTrack
		case lr.modsSave.hit(x, y):
			return hvModsSave
		case lr.modsReset.hit(x, y):
			return hvModsReset
		}
		if lr.modsViewport.hit(x, y) {
			for _, row := range lr.modsRows {
				if row.region.hit(x, y) {
					return hvModsRowBase + hoverKind(row.index)
				}
			}
		}
		return hvNone
	}
	if lr.settings.hit(x, y) {
		return hvSettings
	}
	if lr.hasSettingsMenu {
		switch {
		case lr.settingsCloseGame.hit(x, y):
			return hvSettingsCloseGame
		case lr.settingsRestart.hit(x, y):
			return hvSettingsRestart
		case lr.settingsRefreshData.hit(x, y):
			return hvSettingsRefreshData
		case lr.settingsMods.hit(x, y):
			return hvSettingsMods
		case lr.settingsMenu.hit(x, y):
			return hvNone
		default:
			return hvSettings
		}
	}
	if lr.hasLANLogin {
		if lr.lanSubmit.hit(x, y) && lr.lanSubmitEnabled {
			return hvLANSubmit
		}
		if lr.loginControlsEnabled {
			switch {
			case lr.lanLoginTab.hit(x, y):
				return hvLANLoginTab
			case lr.lanRegisterTab.hit(x, y):
				return hvLANRegisterTab
			case lr.lanRememberAccount.hit(x, y):
				return hvLANRememberAccount
			case lr.lanRememberPassword.hit(x, y):
				return hvLANRememberPassword
			case lr.lanPasswordVisibility.hit(x, y):
				return hvLANPasswordVisibility
			case lr.lanModeSwitch.hit(x, y):
				return hvLANModeSwitch
			}
		}
		return hvNone
	}
	switch {
	case lr.refreshData.hit(x, y):
		return hvRefreshData
	case lr.restart.hit(x, y):
		return hvRestart
	case lr.mods.hit(x, y):
		return hvMods
	}
	return hvNone
}

func (a *app) onMouseMove(lp uintptr) {
	x, y := lParamPoint(lp)
	if a.modScrollPointerMove(y) {
		return
	}
	hv := a.hitRegion(x, y)
	if hv != a.hover {
		a.hover = hv
		a.trackMouse()
		a.repaint()
		a.updateCursor(hv)
	}
}

func (a *app) trackMouse() {
	tm := trackMouse{cbSize: uint32(unsafe.Sizeof(trackMouse{})), dwFlags: tmeLeave, hwndTrack: a.hwnd}
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
}

func (a *app) onMouseLeave() {
	if a.hover != hvNone {
		a.hover = hvNone
		a.repaint()
	}
}

func (a *app) updateCursor(hv hoverKind) {
	id := uintptr(idcArrow)
	if hv != hvNone {
		id = idcHand
	}
	cur, _, _ := procLoadCursorW.Call(0, id)
	procSetCursorProc.Call(cur)
}

func (a *app) onButtonDown(lp uintptr) {
	if !a.viewDrawn() {
		return
	}
	x, y := lParamPoint(lp)
	if a.modScrollPointerDown(x, y) {
		a.pressed = hvModsScrollThumb
		if a.modScrollDragging && a.hwnd != 0 {
			procSetCapture.Call(a.hwnd)
		}
		return
	}
	a.pressed = a.hitRegion(x, y)
	a.hover = a.pressed
	if a.pressed != hvNone {
		a.trackMouse()
	}
	a.repaint()
}

func (a *app) onButtonUp(lp uintptr) {
	if a.modScrollPointerUp() {
		a.pressed = hvNone
		if a.hwnd != 0 {
			procReleaseCapture.Call()
		}
		a.repaint()
		return
	}
	x, y := lParamPoint(lp)
	target := a.hitRegion(x, y)
	pressed := a.pressed
	a.pressed = hvNone
	a.repaint()
	if target == hvNone || target != pressed || !a.viewDrawn() {
		return
	}
	a.onClick(target)
}

func (a *app) onEscape() {
	if a.modScrollPointerUp() && a.hwnd != 0 {
		procReleaseCapture.Call()
	}
	a.mu.Lock()
	settingsOpen := a.settingsOpen
	a.mu.Unlock()
	if settingsOpen {
		a.closeSettingsMenu()
	} else if a.hasOverlay() {
		a.overlayAction(actCancel)
	} else {
		a.modManagerAction(hvModsBack)
	}
}

func (a *app) onTimer(id uintptr) {
	switch id {
	case timerAnim:
		a.tickAnim()
	case timerPoll:
		a.pollStatus()
	}
}

// ---------------------------------------------------------------- 绘制

func (a *app) repaint() {
	if a.hwnd == 0 {
		return
	}
	a.paintDirty.Store(true)
	// 仅标记更新区域，让消息循环合并重绘。窗口线程和后台线程都无需等待绘制。
	procInvalidateRect.Call(a.hwnd, 0, 0)
}

type paintBuffer struct {
	dc, bmp, previous uintptr
	w, h              int
}

func (b *paintBuffer) close() {
	if b.dc != 0 {
		procSelectObject.Call(b.dc, b.previous)
		procDeleteObject.Call(b.bmp)
		procDeleteDC.Call(b.dc)
		*b = paintBuffer{}
	}
}

func (b *paintBuffer) resize(hdc uintptr, w, h int) bool {
	b.close()
	dc, _, _ := procCreateCompatibleDC.Call(hdc)
	if dc == 0 {
		return false
	}
	bmp, _, _ := procCreateCompatibleBmp.Call(hdc, uintptr(w), uintptr(h))
	if bmp == 0 {
		procDeleteDC.Call(dc)
		return false
	}
	previous, _, _ := procSelectObject.Call(dc, bmp)
	if previous == 0 {
		procDeleteObject.Call(bmp)
		procDeleteDC.Call(dc)
		return false
	}
	*b = paintBuffer{dc: dc, bmp: bmp, previous: previous, w: w, h: h}
	return true
}

func (a *app) paint() {
	var ps paintStruct
	procBeginPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	if ps.hdc == 0 {
		return
	}
	var cr struct{ l, t, r, b int32 }
	procGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&cr)))
	cw, ch := int(cr.r-cr.l), int(cr.b-cr.t)
	if cw <= 0 || ch <= 0 {
		return
	}
	if a.backdrop.w != cw || a.backdrop.h != ch {
		if !a.backdrop.resize(ps.hdc, cw, ch) {
			return
		}
		var g uintptr
		status, _, _ := procGdipCreateFromHDC.Call(a.backdrop.dc, uintptr(unsafe.Pointer(&g)))
		if status != 0 || g == 0 {
			a.backdrop.close()
			return
		}
		drawBackdrop(g, cw, ch, a.assets)
		procGdipFlush.Call(g, flushIntentionFlush)
		procGdipDeleteGraphics.Call(g)
		a.paintDirty.Store(true)
	}
	if a.frame.w != cw || a.frame.h != ch {
		if !a.frame.resize(ps.hdc, cw, ch) {
			return
		}
		a.paintDirty.Store(true)
	}
	if a.paintDirty.Swap(false) {
		procBitBlt.Call(a.frame.dc, 0, 0, uintptr(cw), uintptr(ch), a.backdrop.dc, 0, 0, bitbltSrcCopy)
		var g uintptr
		status, _, _ := procGdipCreateFromHDC.Call(a.frame.dc, uintptr(unsafe.Pointer(&g)))
		if status != 0 || g == 0 {
			a.paintDirty.Store(true)
			return
		}
		st := a.snapshot(cw, ch)
		if st.overlay != a.drawnOverlay || (st.mods != nil) != a.regions.hasMods {
			a.hover, a.pressed = hvNone, hvNone
			st.hover, st.pressed = hvNone, hvNone
		}
		a.regions = *drawControls(g, cw, ch, st, a.assets)
		a.drawnOverlay = st.overlay
		procGdipFlush.Call(g, flushIntentionFlush)
		procGdipDeleteGraphics.Call(g)
	}
	procBitBlt.Call(ps.hdc, 0, 0, uintptr(cw), uintptr(ch), a.frame.dc, 0, 0, bitbltSrcCopy)
	st := a.snapshot(cw, ch)
	a.syncLANLoginControls(st.lanLogin, a.regions)
}

// renderPreview 把一个界面状态离线渲染成 PNG，供测试与视觉审查使用；
// 不创建窗口、不触碰任何进程与端口。
func renderPreview(as *uiAssets, st *uiState, cw, ch int, file string) error {
	_, err := renderPreviewWithRegions(as, st, cw, ch, file)
	return err
}

func renderPreviewWithRegions(as *uiAssets, st *uiState, cw, ch int, file string) (*layoutRegions, error) {
	var bmp uintptr
	status, _, _ := procGdipCreateBitmapFromScan0.Call(uintptr(int32(cw)), uintptr(int32(ch)), 0,
		pixelFormat32bppARGB, 0, uintptr(unsafe.Pointer(&bmp)))
	if status != 0 || bmp == 0 {
		return nil, fmt.Errorf("bitmap create failed: 0x%X", status)
	}
	defer procGdipDisposeImage.Call(bmp)
	var g uintptr
	if status, _, _ = procGdipGetImageGraphicsCtx.Call(bmp, uintptr(unsafe.Pointer(&g))); status != 0 || g == 0 {
		return nil, fmt.Errorf("graphics create failed: 0x%X", status)
	}
	defer procGdipDeleteGraphics.Call(g)
	regions := drawSurface(g, cw, ch, st, as)
	target, _ := syscall.UTF16PtrFromString(file)
	status, _, _ = procGdipSaveImageToFile.Call(bmp, uintptr(unsafe.Pointer(target)), uintptr(unsafe.Pointer(&pngEncoder)), 0)
	if status != 0 {
		return nil, fmt.Errorf("save %s failed: 0x%X", file, status)
	}
	return regions, nil
}

// focusExistingLauncher 把已经在运行的启动器窗口带回前台（二次双击场景）。
// 窗口可能收进了托盘（隐藏），先恢复显示再置前台。
func focusExistingLauncher() {
	title, _ := syscall.UTF16PtrFromString("DNF_Start · 115US")
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd == 0 {
		cls, _ := syscall.UTF16PtrFromString(launcherWindowClass)
		hwnd, _, _ = procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	}
	if hwnd == 0 {
		return
	}
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		procShowWindowAsync.Call(hwnd, swRestore)
	} else {
		procShowWindowAsync.Call(hwnd, swShow)
	}
	procSetForegroundProc.Call(hwnd)
}

// ---------------------------------------------------------------- 托盘图标

// trayIconHandle 取 EXE 资源 1 号图标（build.cmd 每次构建从 DFO.ico 刷新）；
// 拿不到就退回系统默认应用图标。
func trayIconHandle() uintptr {
	inst, _, _ := procGetModuleHandleW.Call(0)
	cx, _, _ := procGetSystemMetrics.Call(smIconCX)
	if cx == 0 {
		cx = 16
	}
	icon, _, _ := procLoadImageW.Call(inst, 1 /*MAKEINTRESOURCE*/, 1 /*IMAGE_ICON*/, cx, cx, 0x8000 /*LR_SHARED*/)
	if icon == 0 {
		icon, _, _ = procLoadIconW.Call(0, 32512 /*IDI_APPLICATION*/)
	}
	return icon
}

func (a *app) addTrayIcon() {
	var d notifyIconData
	d.cbSize = uint32(unsafe.Sizeof(d))
	d.hwnd = a.hwnd
	d.id = 1
	d.flags = nifMessage | nifIcon | nifTip | nifShowTip
	d.cbMsg = wmTrayIcon
	d.icon = trayIconHandle()
	tip, _ := syscall.UTF16FromString(appName + " · 115US")
	copy(d.tip[:], tip)
	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
}

func (a *app) removeTrayIcon() {
	var d notifyIconData
	d.cbSize = uint32(unsafe.Sizeof(d))
	d.hwnd = a.hwnd
	d.id = 1
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
}

// onTray 处理托盘回调：左键恢复窗口，右键弹菜单。
func (a *app) onTray(lp uintptr) {
	switch lp {
	case wmLButtonUp:
		a.restoreWindow()
	case wmRButtonUp:
		a.showTrayMenu()
	}
}

// restoreWindow 把隐藏（收进托盘）或最小化的窗口恢复并带到前台。
func (a *app) restoreWindow() {
	if r, _, _ := procIsIconic.Call(a.hwnd); r != 0 {
		procShowWindow.Call(a.hwnd, swRestore)
	} else {
		procShowWindow.Call(a.hwnd, swShow)
	}
	procSetForegroundProc.Call(a.hwnd)
}

// showTrayMenu 在光标处弹右键菜单并同步派发命令；操作进行中禁用两个动作项。
func (a *app) showTrayMenu() {
	a.mu.Lock()
	busy, cli, hostActive := a.busy, a.cli, a.lanHostActive
	a.mu.Unlock()

	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	add := func(id uintptr, label string, enabled bool) {
		t, _ := syscall.UTF16PtrFromString(label)
		flags := uintptr(0)
		if !enabled {
			flags = mfGrayed
		}
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(t)))
	}
	gameRunning := cli == cliRunning || cli == cliClosing
	if gameRunning {
		add(trayCmdCloseGame, "关闭游戏", busy == opNone)
	}
	opOK := busy == opNone
	add(trayCmdOpen, "打开启动器", true)
	if hostActive {
		add(trayCmdRestart, "重启服务", opOK)
		a.mu.Lock()
		refreshOK := opOK && a.srv == srvRunning
		a.mu.Unlock()
		add(trayCmdRefreshData, "更新服务器数据", refreshOK)
	}
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	add(trayCmdExit, "退出", true)

	var pt struct{ x, y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// 标准收回约定：先把宿主窗口置前台，选完再补一个空消息让菜单收尾。
	procSetForegroundProc.Call(a.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu,
		tpmReturnCmd|tpmNoNotify|tpmRightBtn,
		uintptr(int32(pt.x)), uintptr(int32(pt.y)), 0, a.hwnd, 0)
	procPostMessageW.Call(a.hwnd, 0, 0, 0)
	if cmd == 0 {
		return
	}
	a.trayCommand(cmd)
}

// trayCommand 派发托盘菜单；所有会出覆盖面板/进度的动作都先把窗口拉回来。
func (a *app) trayCommand(cmd uintptr) {
	if cmd == trayCmdExit {
		a.closeProceed()
		return
	}
	a.restoreWindow()
	switch cmd {
	case trayCmdCloseGame:
		go a.opCloseGame()
	case trayCmdRestart:
		a.restartAction()
	case trayCmdRefreshData:
		a.refreshDataAction()
	}
}

// postCloseToPids 给属于目标 PID 的全部顶层窗口投递 WM_CLOSE（优雅关闭请求）。
func postCloseToPids(pids []uint32) {
	if len(pids) == 0 {
		return
	}
	target := make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		target[pid] = true
	}
	cb := syscall.NewCallback(func(hwnd, lp uintptr) uintptr {
		var pid uint32
		procGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if target[pid] {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
}

// windowsHung 报告目标 PID 的顶层窗口是否被系统判定为不响应——IsHungAppWindow
// 只在窗口持续无法处理消息时为真，是「WM_CLOSE 永远不会有效果」的确定性信号，
// 不是人为计时。
func windowsHung(pids []uint32) bool {
	if len(pids) == 0 {
		return false
	}
	target := make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		target[pid] = true
	}
	hung := false
	cb := syscall.NewCallback(func(hwnd, lp uintptr) uintptr {
		var pid uint32
		procGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if target[pid] {
			if r, _, _ := procIsHungAppWindow.Call(hwnd); r != 0 {
				hung = true
				return 0 // 已有结论，停止枚举
			}
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return hung
}
