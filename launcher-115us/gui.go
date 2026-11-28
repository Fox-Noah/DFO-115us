// gui.go — 图形启动器窗口：GDI+ 绘制的仿官方登录器界面。
//
// 双击 DNF_Start.exe 打开的本窗口是 GUI 子系统进程里的普通顶层窗口：
// 无边框客户区整幅绘制背景与控件，标题栏拖动、最小化与关闭都是自绘命中。
// 界面提供「开始游戏 / 关闭游戏」、「重启服务端」与「更新服务器数据」，其余状态
// （服务端/客户端、阶段进度、错误与退出选择）都画在同一幅表面里。
// 绘制全部走 gdiplus 平面 API，不引入第三方依赖；离线预览渲染与 WM_PAINT
// 共用 drawSurface 一份代码（见 gui_render_test.go）。
package main

import (
	_ "embed"
	"fmt"
	"math"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed bg.jpg
var bgJPG []byte

// ---------------------------------------------------------------- 界面状态

type srvState int

const (
	srvDetecting srvState = iota
	srvStopped
	srvStarting
	srvRunning
	srvRestarting
	srvStopping
)

type cliState int

const (
	cliNone cliState = iota
	cliLaunching
	cliRunning
	cliClosing
	cliEnded
	cliCrashed
)

type opKind int

const (
	opNone opKind = iota
	opStart
	opRestart
	opStopGame
	opStopEnv
	opRefreshData
)

type hoverKind int

const (
	hvNone hoverKind = iota
	hvMin
	hvClose
	hvMain
	hvRestart
	hvRefreshData
	hvOvBtn0
	hvOvBtn1
	hvOvBtn2
	hvCheckbox
	hvMods
	hvModsBack
	hvModsHost
	hvModsChinese
	hvModsSave
	hvModsReset
	hvModsScrollThumb
	hvModsScrollTrack
)

const (
	wmAppRestore = 0x8000 // WM_APP：恢复窗口
	wmAppQuit    = 0x8001 // WM_APP+1：关闭窗口并退出
	wmTrayIcon   = 0x8002 // WM_APP+2：托盘图标回调
	timerAnim    = 1      // 33ms：动画与进度缓动
	timerPoll    = 2      // 2s：空闲时复核服务端/客户端状态

	nimAdd     = 0
	nimDelete  = 2
	nifMessage = 1
	nifIcon    = 2
	nifTip     = 4
	nifShowTip = 0x80

	mfGrayed     = 1
	mfSeparator  = 0x800
	tpmReturnCmd = 0x100
	tpmNoNotify  = 0x80
	tpmRightBtn  = 0x2

	swShow    = 5
	swRestore = 9
	smIconCX  = 49 // SM_CXSMICON

	trayCmdOpen        = 1
	trayCmdStart       = 2
	trayCmdRestart     = 3
	trayCmdExit        = 4
	trayCmdRefreshData = 5
)

// overlayButton 是覆盖面板里的一个按钮；action 是 app 侧定义的动作编号。
type overlayButton struct {
	label   string
	primary bool
	action  int
}

// 覆盖面板动作（app.go 消费）。
const (
	actNone = iota
	actCancel
	actRestartGo
	actOpenLog
	actDismiss
	actMinimizeToTray // 关闭面板：收进托盘，环境继续
	actExitConfirm    // 关闭面板：停止本地环境并退出
)

type overlay struct {
	title    string
	lines    []string
	buttons  []overlayButton
	checkbox string
	checked  bool
	errText  bool
}

type uiState struct {
	S        float32
	srv      srvState
	cli      cliState
	busy     opKind
	stage    string
	detail   string
	progress int
	note     string
	noteErr  bool
	noteTill time.Time
	now      time.Time
	overlay  *overlay
	mods     *modManagerView
	hover    hoverKind
	pressed  hoverKind
	spin     float32
	ver      string
}

type rect struct{ x, y, w, h float32 }

func (r rect) hit(x, y float32) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

type layoutRegions struct {
	min             rect
	close           rect
	main            rect
	restart         rect
	refreshData     rect
	mods            rect
	hasMods         bool
	modsBack        rect
	modsViewport    rect
	modsRows        []modRowRegion
	modsScrollTrack rect
	modsScrollThumb rect
	modsSave        rect
	modsReset       rect
	hasOverlay      bool
	ovButtons       [3]rect
	ovCheckbox      rect
}

func (lr *layoutRegions) overlayButtonRect(i int) (rect, bool) {
	if lr == nil || i < 0 || i >= 3 {
		return rect{}, false
	}
	if i > 0 && lr.ovButtons[i].w == 0 {
		return rect{}, false
	}
	return lr.ovButtons[i], true
}

// ---------------------------------------------------------------- GDI+/Win32 绑定

var (
	gdiplus = syscall.NewLazyDLL("gdiplus.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	dwmap   = syscall.NewLazyDLL("dwmapi.dll")
	shlwapi = syscall.NewLazyDLL("shlwapi.dll")

	procGdiplusStartup            = gdiplus.NewProc("GdiplusStartup")
	procGdiplusShutdown           = gdiplus.NewProc("GdiplusShutdown")
	procGdipCreateBitmapFromScan0 = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	procGdipGetImageGraphicsCtx   = gdiplus.NewProc("GdipGetImageGraphicsContext")
	procGdipLoadImageFromStream   = gdiplus.NewProc("GdipLoadImageFromStream")
	procGdipDrawImageRectI        = gdiplus.NewProc("GdipDrawImageRectI")
	procGdipCreateFontFromDC      = gdiplus.NewProc("GdipCreateFontFromDC")
	procGdipSaveImageToFile       = gdiplus.NewProc("GdipSaveImageToFile")
	procGdipDisposeImage          = gdiplus.NewProc("GdipDisposeImage")
	procGdipCreateFromHDC         = gdiplus.NewProc("GdipCreateFromHDC")
	procGdipDeleteGraphics        = gdiplus.NewProc("GdipDeleteGraphics")
	procGdipFlush                 = gdiplus.NewProc("GdipFlush")
	procGdipSetClipRectI          = gdiplus.NewProc("GdipSetClipRectI")
	procGdipResetClip             = gdiplus.NewProc("GdipResetClip")
	procGdipSetSmoothingMode      = gdiplus.NewProc("GdipSetSmoothingMode")
	procGdipSetTextRenderingHint  = gdiplus.NewProc("GdipSetTextRenderingHint")
	procGdipCreateSolidFill       = gdiplus.NewProc("GdipCreateSolidFill")
	procGdipCreateLineBrushI      = gdiplus.NewProc("GdipCreateLineBrushI")
	procGdipDeleteBrush           = gdiplus.NewProc("GdipDeleteBrush")
	procGdipCreatePen1            = gdiplus.NewProc("GdipCreatePen1")
	procGdipDeletePen             = gdiplus.NewProc("GdipDeletePen")
	procGdipDrawLine              = gdiplus.NewProc("GdipDrawLine")
	procGdipFillRectangle         = gdiplus.NewProc("GdipFillRectangle")
	procGdipCreatePath            = gdiplus.NewProc("GdipCreatePath")
	procGdipDeletePath            = gdiplus.NewProc("GdipDeletePath")
	procGdipStartPathFigure       = gdiplus.NewProc("GdipStartPathFigure")
	procGdipClosePathFigure       = gdiplus.NewProc("GdipClosePathFigure")
	procGdipAddPathArcI           = gdiplus.NewProc("GdipAddPathArcI")
	procGdipAddPathLineI          = gdiplus.NewProc("GdipAddPathLineI")
	procGdipFillRectangleI        = gdiplus.NewProc("GdipFillRectangleI")
	procGdipDrawLineI             = gdiplus.NewProc("GdipDrawLineI")
	procGdipFillPath              = gdiplus.NewProc("GdipFillPath")
	procGdipDrawPath              = gdiplus.NewProc("GdipDrawPath")
	procGdipCreateFontFamily      = gdiplus.NewProc("GdipCreateFontFamilyFromName")
	procGdipGenericSansSerif      = gdiplus.NewProc("GdipGetGenericFontFamilySansSerif")
	procGdipDeleteFontFamily      = gdiplus.NewProc("GdipDeleteFontFamily")
	procGdipCreateFont            = gdiplus.NewProc("GdipCreateFont")
	procGdipDeleteFont            = gdiplus.NewProc("GdipDeleteFont")
	procGdipCreateStringFormat    = gdiplus.NewProc("GdipCreateStringFormat")
	procGdipDeleteStringFormat    = gdiplus.NewProc("GdipDeleteStringFormat")
	procGdipSetFormatAlign        = gdiplus.NewProc("GdipSetStringFormatAlign")
	procGdipSetLineAlign          = gdiplus.NewProc("GdipSetStringFormatLineAlign")
	procGdipDrawString            = gdiplus.NewProc("GdipDrawString")

	procBitBlt              = gdi32.NewProc("BitBlt")
	procCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procDeleteDC            = gdi32.NewProc("DeleteDC")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procGetDeviceCaps       = gdi32.NewProc("GetDeviceCaps")
	procCreateFontW         = gdi32.NewProc("CreateFontW")
	procSHCreateMemStream   = shlwapi.NewProc("SHCreateMemStream")
	procDwmExtendFrame      = dwmap.NewProc("DwmExtendFrameIntoClientArea")
	procDwmSetWndAttr       = dwmap.NewProc("DwmSetWindowAttribute")

	procRegisterClassExW  = user32.NewProc("RegisterClassExW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procGetMessageW       = user32.NewProc("GetMessageW")
	procTranslateMessage  = user32.NewProc("TranslateMessage")
	procDispatchMessageW  = user32.NewProc("DispatchMessageW")
	procPostQuitMessage   = user32.NewProc("PostQuitMessage")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procBeginPaint        = user32.NewProc("BeginPaint")
	procEndPaint          = user32.NewProc("EndPaint")
	procInvalidateRect    = user32.NewProc("InvalidateRect")
	procDestroyWindow     = user32.NewProc("DestroyWindow")
	procShowWindowAsync   = user32.NewProc("ShowWindowAsync")
	procGetClientRect     = user32.NewProc("GetClientRect")
	procScreenToClient    = user32.NewProc("ScreenToClient")
	procSetTimer          = user32.NewProc("SetTimer")
	procKillTimer         = user32.NewProc("KillTimer")
	procTrackMouseEvent   = user32.NewProc("TrackMouseEvent")
	procSetCapture        = user32.NewProc("SetCapture")
	procReleaseCapture    = user32.NewProc("ReleaseCapture")
	procSetCursorProc     = user32.NewProc("SetCursor")
	procLoadCursorW       = user32.NewProc("LoadCursorW")
	procFindWindowW       = user32.NewProc("FindWindowW")
	procIsIconic          = user32.NewProc("IsIconic")
	procSetForegroundProc = user32.NewProc("SetForegroundWindow")
	procGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	procGetDCProc         = user32.NewProc("GetDC")
	procReleaseDCProc     = user32.NewProc("ReleaseDC")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procGetWindowPID      = user32.NewProc("GetWindowThreadProcessId")
	procIsHungAppWindow   = user32.NewProc("IsHungAppWindow")

	procShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	procCreatePopupMenu = user32.NewProc("CreatePopupMenu")
	procAppendMenuW     = user32.NewProc("AppendMenuW")
	procTrackPopupMenu  = user32.NewProc("TrackPopupMenu")
	procDestroyMenu     = user32.NewProc("DestroyMenu")
	procGetCursorPos    = user32.NewProc("GetCursorPos")
	procLoadImageW      = user32.NewProc("LoadImageW")
	procLoadIconW       = user32.NewProc("LoadIconW")
)

const (
	wsPopup       = 0x80000000
	wsVisible     = 0x10000000
	wsMinimizeBox = 0x00020000
	wsSysmenu     = 0x00080000
	wsExAppWindow = 0x00040000

	wmDestroy        = 2
	wmPaint          = 15
	wmEraseBkgnd     = 20
	wmClose          = 16
	wmKeyDown        = 256
	wmSysCommand     = 274
	wmTimer          = 275
	wmMouseMove      = 512
	wmMouseWheel     = 522
	wmCaptureChanged = 533
	wmLButtonDown    = 513
	wmLButtonUp      = 514
	wmMouseLeave     = 675
	wmNCHitTest      = 132
	wmRButtonUp      = 517

	htClient   = 1
	htCaption  = 2
	scMinimize = 0xF020
	scRestore  = 0xF120
	scClose    = 0xF060

	csVredraw = 1
	csHredraw = 2

	smcxScreen = 0
	smcyScreen = 1
	logpixelsx = 88

	idcArrow = 32512
	idcHand  = 32649

	tmeLeave = 2

	bitbltSrcCopy = 0x00CC0020

	gwlpUserData = ^uintptr(20) // -21，64 位 SetWindowLongPtr 语义

	// GDI+ 常量。
	pixelFormat32bppARGB = 0x26200A
	unitPixel            = 2
	smoothingAntiAlias   = 4
	textAntiAliasGridFit = 3
	stringAlignNear      = 0
	stringAlignCenter    = 1
	stringAlignFar       = 2
	fontStyleRegular     = 0
	fontStyleBold        = 1
	fontStyleItalic      = int32(2)
	fillModeAlternate    = 0
	wrapTileFlipXY       = 3
	flushIntentionFlush  = 1
	dwmwaCornerPref      = 33
	dwmcpRound           = 2

	// CreateFontW 的整型参数取值。
	defaultCharset     = 1
	outTtPrecis        = 4
	clipTtPrecis       = 4
	antialiasedQuality = 4
)

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	ExternalSuppressed       int32
}

type gpPoint struct{ x, y int32 }

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var pngEncoder = guid{Data1: 0x557CF406, Data2: 0x1A04, Data3: 0x11D3,
	Data4: [8]byte{0x9A, 0x73, 0x00, 0x00, 0xF8, 0x1E, 0xF3, 0x2E}}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type paintStruct struct {
	hdc      uintptr
	fErase   int32
	rcPaint  struct{ l, t, r, b int32 }
	fRestore int32
	fIncUpd  int32
	reserved [32]byte
}

type trackMouse struct {
	cbSize    uint32
	dwFlags   uint32
	hwndTrack uintptr
	dwHover   uint32
}

// notifyIconData 对应 NOTIFYICONDATAW（x64 全长布局，cbSize=984）。
type notifyIconData struct {
	cbSize     uint32
	hwnd       uintptr
	id         uint32
	flags      uint32
	cbMsg      uint32
	icon       uintptr
	tip        [128]uint16
	state      uint32
	stateMask  uint32
	info       [256]uint16
	version    uint32
	infoTitle  [64]uint16
	infoFlags  uint32
	guidItem   guid
	balloonIco uintptr
}

type wndClassEx struct {
	cbSize     uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   uintptr
	className  uintptr
	smallIcon  uintptr
}

func argb(a, r, g, b uint32) uint32 { return a<<24 | r<<16 | g<<8 | b }

// 配色（0xAARRGGBB）：白底主胶囊 + 金色强调，与官方登录器一致。
const (
	colTextDark  uint32 = 0xFF24282E
	colGold      uint32 = 0xFFF2B23E
	colGoldHover uint32 = 0xFFF8C363
	colGoldDark  uint32 = 0xFFB47C18
	colGreen     uint32 = 0xFF58C472
	colRed       uint32 = 0xFFFF6B6B
	colAmber     uint32 = 0xFFF5B942
	colGrayDot   uint32 = 0xE6A8AEB6
	colCyan      uint32 = 0xFF3FC1F2
	colPanelBg   uint32 = 0xF723262B
	colPanelText uint32 = 0xFFC9CED6
	colNoteErr   uint32 = 0xFFFF9A8C
	colCloseRed  uint32 = 0xFFE81123
)

func white(a uint32) uint32 { return argb(a, 0xFF, 0xFF, 0xFF) }
func black(a uint32) uint32 { return argb(a, 0x00, 0x00, 0x00) }

const launcherWindowClass = "DNF_Start_115US_Main"

// ---------------------------------------------------------------- 绘制资产

type fontKey struct {
	size  float32
	style int32
}

type fontEntry struct {
	gp    uintptr // GpFont，GdipDrawString 使用
	hfont uintptr // CreateFontW 句柄，保持存活
}

type uiAssets struct {
	mu        sync.Mutex
	token     uintptr
	started   bool
	bg        uintptr
	scratchDC uintptr
	fonts     map[fontKey]fontEntry
}

func newUIAssets() *uiAssets { return &uiAssets{fonts: map[fontKey]fontEntry{}} }

// start 初始化 GDI+、载入内嵌背景并准备字体工作 DC；重复调用是空操作。
// 字体一律走 CreateFontW + GdipCreateFontFromDC（全整型参数）：GDI+ 的
// GdipCreateFont 需要浮点寄存器传参，Go 的 syscall 做不到，而从 Go 栈直接
// 裸 CALL 的汇编桥在本机稳定复现 GDI+ 内部崩溃，故全部绕开浮点 API。
func (as *uiAssets) start() error {
	as.mu.Lock()
	defer as.mu.Unlock()
	if as.started {
		return nil
	}
	var input gdiplusStartupInput
	input.GdiplusVersion = 1
	// 注意参数顺序：GdiplusStartup(token, input, output)。
	status, _, _ := procGdiplusStartup.Call(uintptr(unsafe.Pointer(&as.token)), uintptr(unsafe.Pointer(&input)), 0)
	if status != 0 {
		return fmt.Errorf("GdiplusStartup 状态 0x%X", status)
	}
	as.started = true

	if len(bgJPG) == 0 {
		return fmt.Errorf("内嵌背景缺失")
	}
	stream, _, _ := procSHCreateMemStream.Call(uintptr(unsafe.Pointer(&bgJPG[0])), uintptr(uint32(len(bgJPG))))
	if stream == 0 {
		return fmt.Errorf("SHCreateMemStream 失败")
	}
	status, _, _ = procGdipLoadImageFromStream.Call(stream, uintptr(unsafe.Pointer(&as.bg)))
	if status != 0 || as.bg == 0 {
		return fmt.Errorf("背景解码失败，状态 0x%X", status)
	}

	as.scratchDC, _, _ = procCreateCompatibleDC.Call(0)
	if as.scratchDC == 0 {
		return fmt.Errorf("字体工作 DC 创建失败")
	}
	return nil
}

func (as *uiAssets) stop() {
	as.mu.Lock()
	defer as.mu.Unlock()
	if !as.started {
		return
	}
	for _, entry := range as.fonts {
		procGdipDeleteFont.Call(entry.gp)
		procDeleteObject.Call(entry.hfont)
	}
	as.fonts = map[fontKey]fontEntry{}
	if as.scratchDC != 0 {
		procDeleteDC.Call(as.scratchDC)
		as.scratchDC = 0
	}
	if as.bg != 0 {
		procGdipDisposeImage.Call(as.bg)
		as.bg = 0
	}
	procGdiplusShutdown.Call(as.token)
	as.started = false
}

// font 返回（并缓存）像素字号对应的 GpFont。
func (as *uiAssets) font(size float32, style int32) uintptr {
	as.mu.Lock()
	defer as.mu.Unlock()
	key := fontKey{size: size, style: style}
	if entry, ok := as.fonts[key]; ok {
		return entry.gp
	}
	weight := uintptr(400)
	if style == fontStyleBold {
		weight = 700
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	hfont, _, _ := procCreateFontW.Call(
		uintptr(uint32(-ir(size))), 0, 0, 0, weight,
		boolU(style&fontStyleItalic != 0), 0, 0,
		defaultCharset, outTtPrecis, clipTtPrecis, antialiasedQuality, 0,
		uintptr(unsafe.Pointer(face)))
	if hfont == 0 {
		return 0
	}
	old, _, _ := procSelectObject.Call(as.scratchDC, hfont)
	var fnt uintptr
	status, _, _ := procGdipCreateFontFromDC.Call(as.scratchDC, uintptr(unsafe.Pointer(&fnt)))
	procSelectObject.Call(as.scratchDC, old)
	if status != 0 || fnt == 0 {
		procDeleteObject.Call(hfont)
		return 0
	}
	as.fonts[key] = fontEntry{gp: fnt, hfont: hfont}
	return fnt
}

func boolU(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------- painter

type painter struct {
	g  uintptr
	S  float32
	as *uiAssets
}

func (pt painter) s(v float32) float32 { return v * pt.S }

// rectL 以逻辑坐标构造实际像素矩形。
func (pt painter) rectL(x, y, w, h float32) rect {
	return rect{x: x * pt.S, y: y * pt.S, w: w * pt.S, h: h * pt.S}
}

// ir 把像素坐标取整为 GDI+ 整数变体需要的 INT。
func ir(v float32) int32 {
	if v >= 0 {
		return int32(v + 0.5)
	}
	return -int32(-v + 0.5)
}

func (pt painter) solid(color uint32) uintptr {
	var brush uintptr
	procGdipCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&brush)))
	return brush
}

func (pt painter) gradV(y0, y1 float32, top, bottom uint32) uintptr {
	p1, p2 := gpPoint{0, int32(y0)}, gpPoint{0, int32(y1)}
	c1, c2 := top, bottom
	var brush uintptr
	procGdipCreateLineBrushI.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)),
		uintptr(c1), uintptr(c2), wrapTileFlipXY, uintptr(unsafe.Pointer(&brush)))
	return brush
}

func (pt painter) gradH(x0, x1 float32, left, right uint32) uintptr {
	p1, p2 := gpPoint{int32(x0), 0}, gpPoint{int32(x1), 0}
	c1, c2 := left, right
	var brush uintptr
	procGdipCreateLineBrushI.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)),
		uintptr(c1), uintptr(c2), wrapTileFlipXY, uintptr(unsafe.Pointer(&brush)))
	return brush
}

func (pt painter) drop(brush, path uintptr) {
	if brush != 0 {
		procGdipDeleteBrush.Call(brush)
	}
	if path != 0 {
		procGdipDeletePath.Call(path)
	}
}

// roundPath 构造圆角矩形路径（调用方负责删除）；失败返回 0。
// 圆角用线段逼近：GdipAddPathArcI 的起止角是 REAL（浮点寄存器传参），
// syscall.Call 传不了浮点，传整数进去得到的是垃圾角度，路径会随机退化。
func (pt painter) roundPath(r rect, radius float32) uintptr {
	var path uintptr
	status, _, _ := procGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&path)))
	if status != 0 || path == 0 {
		return 0
	}
	if radius > r.w/2 {
		radius = r.w / 2
	}
	if radius > r.h/2 {
		radius = r.h / 2
	}
	lineTo := func(x, y float32) {
		procGdipAddPathLineI.Call(path, uintptr(ir(x)), uintptr(ir(y)), uintptr(ir(x)), uintptr(ir(y)))
	}
	corner := func(cx, cy, a0 float32) {
		for i := 1; i <= cornerSegs; i++ {
			a := (a0 + 90*float32(i)/cornerSegs) * math.Pi / 180
			lineTo(cx+radius*float32(math.Cos(float64(a))), cy+radius*float32(math.Sin(float64(a))))
		}
	}
	procGdipStartPathFigure.Call(path)
	lineTo(r.x+radius, r.y)
	lineTo(r.x+r.w-radius, r.y)
	corner(r.x+r.w-radius, r.y+radius, 270)
	lineTo(r.x+r.w, r.y+r.h-radius)
	corner(r.x+r.w-radius, r.y+r.h-radius, 0)
	lineTo(r.x+radius, r.y+r.h)
	corner(r.x+radius, r.y+r.h-radius, 90)
	lineTo(r.x, r.y+radius)
	corner(r.x+radius, r.y+radius, 180)
	procGdipClosePathFigure.Call(path)
	return path
}

const cornerSegs = 7

func (pt painter) fillRound(r rect, radius float32, color uint32) {
	path := pt.roundPath(r, radius)
	if path == 0 {
		return
	}
	brush := pt.solid(color)
	procGdipFillPath.Call(pt.g, brush, path)
	pt.drop(brush, path)
}

// strokeRoundOver 在内部颜色已知的形状上画描边：先填充外扩一圈的描边色，
// 再回填内部。GDI+ 的描边宽度是浮点寄存器参数，这里用双填充等价实现。
func (pt painter) strokeRoundOver(r rect, radius, width float32, color, interior uint32) {
	outer := rect{x: r.x - width/2, y: r.y - width/2, w: r.w + width, h: r.h + width}
	pt.fillRound(outer, radius+width/2, color)
	pt.fillRound(r, radius, interior)
}

func (pt painter) fillRoundGradV(r rect, radius float32, top, bottom uint32) {
	path := pt.roundPath(r, radius)
	if path == 0 {
		return
	}
	brush := pt.gradV(r.y, r.y+r.h, top, bottom)
	procGdipFillPath.Call(pt.g, brush, path)
	pt.drop(brush, path)
}

func (pt painter) fillRectColor(color uint32, x, y, w, h float32) {
	brush := pt.solid(color)
	procGdipFillRectangleI.Call(pt.g, brush, uintptr(ir(x)), uintptr(ir(y)), uintptr(ir(w)), uintptr(ir(h)))
	pt.drop(brush, 0)
}

func (pt painter) fillRectGradV(x, y, w, h float32, top, bottom uint32) {
	brush := pt.gradV(y, y+h, top, bottom)
	procGdipFillRectangleI.Call(pt.g, brush, uintptr(ir(x)), uintptr(ir(y)), uintptr(ir(w)), uintptr(ir(h)))
	pt.drop(brush, 0)
}

// thickLine 用填充四边形画粗线段（整数路径 API 等价实现）。
func (pt painter) thickLine(x1, y1, x2, y2, width float32, color uint32) {
	dx, dy := x2-x1, y2-y1
	length := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if length < 0.01 {
		return
	}
	hx, hy := -dy/length*width/2, dx/length*width/2
	var path uintptr
	status, _, _ := procGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&path)))
	if status != 0 || path == 0 {
		return
	}
	procGdipAddPathLineI.Call(path, uintptr(ir(x1+hx)), uintptr(ir(y1+hy)), uintptr(ir(x2+hx)), uintptr(ir(y2+hy)))
	procGdipAddPathLineI.Call(path, uintptr(ir(x2+hx)), uintptr(ir(y2+hy)), uintptr(ir(x2-hx)), uintptr(ir(y2-hy)))
	procGdipAddPathLineI.Call(path, uintptr(ir(x2-hx)), uintptr(ir(y2-hy)), uintptr(ir(x1-hx)), uintptr(ir(y1-hy)))
	procGdipClosePathFigure.Call(path)
	brush := pt.solid(color)
	procGdipFillPath.Call(pt.g, brush, path)
	pt.drop(brush, path)
}

// thickArc 用粗线段逼近一段圆弧（旋转指示器与重启图标）。
func (pt painter) thickArc(cx, cy, radius, startDeg, sweepDeg, width float32, color uint32) {
	n := int(math.Abs(float64(sweepDeg)) / 12)
	if n < 4 {
		n = 4
	}
	if n > 48 {
		n = 48
	}
	px, py := arcPoint(cx, cy, radius, startDeg)
	for i := 1; i <= n; i++ {
		a := startDeg + sweepDeg*float32(i)/float32(n)
		x, y := arcPoint(cx, cy, radius, a)
		pt.thickLine(px, py, x, y, width, color)
		px, py = x, y
	}
}

func arcPoint(cx, cy, radius, deg float32) (float32, float32) {
	rad := float64(deg) * math.Pi / 180
	return cx + radius*float32(math.Cos(rad)), cy + radius*float32(math.Sin(rad))
}

// tri 填充一个三角形（播放箭头、重启箭头头部）。
func (pt painter) tri(x1, y1, x2, y2, x3, y3 float32, color uint32) {
	var path uintptr
	status, _, _ := procGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&path)))
	if status != 0 || path == 0 {
		return
	}
	procGdipAddPathLineI.Call(path, uintptr(ir(x1)), uintptr(ir(y1)), uintptr(ir(x2)), uintptr(ir(y2)))
	procGdipAddPathLineI.Call(path, uintptr(ir(x2)), uintptr(ir(y2)), uintptr(ir(x3)), uintptr(ir(y3)))
	procGdipClosePathFigure.Call(path)
	brush := pt.solid(color)
	procGdipFillPath.Call(pt.g, brush, path)
	pt.drop(brush, path)
}

func (pt painter) dot(cx, cy, radius float32, color uint32) {
	path := pt.circlePath(cx, cy, radius)
	if path == 0 {
		return
	}
	brush := pt.solid(color)
	procGdipFillPath.Call(pt.g, brush, path)
	pt.drop(brush, path)
}

func (pt painter) circlePath(cx, cy, radius float32) uintptr {
	var path uintptr
	status, _, _ := procGdipCreatePath.Call(fillModeAlternate, uintptr(unsafe.Pointer(&path)))
	if status != 0 || path == 0 {
		return 0
	}
	const segs = 26
	for i := 0; i <= segs; i++ {
		a := float64(i) / segs * 2 * math.Pi
		x := uintptr(ir(cx + radius*float32(math.Cos(a))))
		y := uintptr(ir(cy + radius*float32(math.Sin(a))))
		procGdipAddPathLineI.Call(path, x, y, x, y)
	}
	procGdipClosePathFigure.Call(path)
	return path
}

// text 绘制一行文字；halign: 0 左 1 中 2 右，valign: 0 上 1 中。
func (pt painter) text(s string, r rect, size float32, style int32, color uint32, halign, valign int32) {
	pt.textEx(s, r, size, style, color, halign, valign, false)
}

func (pt painter) textEx(s string, r rect, size float32, style int32, color uint32, halign, valign int32, shadow bool) {
	if s == "" {
		return
	}
	fnt := pt.as.font(size*pt.S, style)
	if fnt == 0 {
		return
	}
	var format uintptr
	if status, _, _ := procGdipCreateStringFormat.Call(0, 0, uintptr(unsafe.Pointer(&format))); status != 0 || format == 0 {
		return
	}
	defer procGdipDeleteStringFormat.Call(format)
	procGdipSetFormatAlign.Call(format, uintptr(halign))
	procGdipSetLineAlign.Call(format, uintptr(valign))
	ptr, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return
	}
	if shadow {
		shBrush := pt.solid(black(0x8C))
		r2 := rect{x: r.x, y: r.y + pt.s(1), w: r.w, h: r.h}
		procGdipDrawString.Call(pt.g, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), fnt,
			uintptr(unsafe.Pointer(&r2)), format, shBrush)
		procGdipDeleteBrush.Call(shBrush)
	}
	brush := pt.solid(color)
	procGdipDrawString.Call(pt.g, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), fnt,
		uintptr(unsafe.Pointer(&r)), format, brush)
	procGdipDeleteBrush.Call(brush)
}

// wrapText 按估计宽度折行：CJK 字符按 size 计，ASCII 按 0.55*size 计。
func wrapText(s string, maxWidth, size float32) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var lines []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		width := float32(0)
		var cur strings.Builder
		for _, r := range para {
			w := size * 0.55
			if r > 0x2E80 {
				w = size
			}
			if width+w > maxWidth && cur.Len() > 0 {
				lines = append(lines, cur.String())
				cur.Reset()
				width = 0
			}
			cur.WriteRune(r)
			width += w
		}
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
		}
	}
	return lines
}

// ---------------------------------------------------------------- 表面绘制

// drawSurface 把一帧完整界面画到 graphics 上，返回命中区域。
// WM_PAINT 与离线预览渲染共用这一份实现。
func drawSurface(g uintptr, cw, ch int, st *uiState, as *uiAssets) *layoutRegions {
	drawBackdrop(g, cw, ch, as)
	return drawControls(g, cw, ch, st, as)
}

func drawBackdrop(g uintptr, cw, ch int, as *uiAssets) {
	pt := painter{g: g, S: float32(cw) / 960.0, as: as}
	procGdipSetSmoothingMode.Call(g, smoothingAntiAlias)
	procGdipSetTextRenderingHint.Call(g, textAntiAliasGridFit)
	W, H := float32(cw), float32(ch)

	// 背景：整幅拉伸。不用 DrawImageRectRectI——对来自内存流的图像，该变体
	// 会崩在 GDI+ 内部；DrawImageRectI 的“整图缩放到目标矩形”正是本处需要。
	if as.bg != 0 {
		procGdipDrawImageRectI.Call(pt.g, as.bg, 0, 0, uintptr(int32(cw)), uintptr(int32(ch)))
	} else {
		pt.fillRectGradV(0, 0, W, H, argb(0xFF, 0x14, 0x1B, 0x2A), argb(0xFF, 0x3A, 0x22, 0x28))
	}

	// 上下渐晕，保证标题与底部控件可读。
	pt.fillRectGradV(0, 0, W, pt.s(64), black(0x55), black(0x00))
	pt.fillRectGradV(0, H-pt.s(150), W, pt.s(150), black(0x00), black(0x8C))

	// 标题。
	titleRect := pt.rectL(24, 9, 420, 26)
	pt.textEx(appName, titleRect, 19, fontStyleBold, white(0xF2), stringAlignNear, stringAlignCenter, true)
	subRect := pt.rectL(25, 33, 420, 16)
	pt.textEx("115US 本地环境", subRect, 11.5, fontStyleRegular, white(0xB4), stringAlignNear, stringAlignCenter, true)
}

func drawControls(g uintptr, cw, ch int, st *uiState, as *uiAssets) *layoutRegions {
	pt := painter{g: g, S: float32(cw) / 960.0, as: as}
	procGdipSetSmoothingMode.Call(g, smoothingAntiAlias)
	procGdipSetTextRenderingHint.Call(g, textAntiAliasGridFit)
	W, H := float32(cw), float32(ch)
	lr := &layoutRegions{}
	lr.close = pt.rectL(960-54, 8, 44, 30)
	lr.min = pt.rectL(960-54-4-40, 8, 40, 30)
	lr.refreshData = pt.rectL(700, 398, 232, 46)
	lr.mods = pt.rectL(508, 398, 176, 46)
	lr.main = pt.rectL(960-28-232, 540-24-58, 232, 58)
	lr.restart = pt.rectL(960-28-232-16-176, 540-24-58+(58-46)/2, 176, 46)

	// 窗口按钮。
	pt.windowButton(lr.min, st.hover == hvMin || st.pressed == hvMin, argb(0x26, 0xFF, 0xFF, 0xFF))
	cy := lr.min.y + lr.min.h/2
	pt.fillRectColor(white(0xE6), lr.min.x+lr.min.w/2-pt.s(5), cy-pt.s(1), pt.s(10), pt.s(2))
	closeHover := st.hover == hvClose || st.pressed == hvClose
	pt.windowButton(lr.close, closeHover, colCloseRed)
	ccx, ccy := lr.close.x+lr.close.w/2, lr.close.y+lr.close.h/2
	arrowCol := white(0xE6)
	if closeHover {
		arrowCol = white(0xFF)
	}
	d := pt.s(5)
	pt.thickLine(ccx-d, ccy-d, ccx+d, ccy+d, pt.s(2), arrowCol)
	pt.thickLine(ccx-d, ccy+d, ccx+d, ccy-d, pt.s(2), arrowCol)

	if st.mods != nil {
		lr.hasMods = true
		pt.modManagerPanel(st, lr)
		if st.overlay != nil {
			lr.hasOverlay = true
			pt.overlayPanel(st, lr)
		}
		return lr
	}

	mainEnabled := st.overlay == nil && st.busy == opNone
	restartEnabled := st.overlay == nil && st.busy == opNone

	// 状态芯片。
	srvCol, srvText := chipServer(st)
	cliCol, cliText := chipClient(st)
	chip1 := pt.rectL(24, 540-70, 168, 30)
	chip2 := pt.rectL(24+168+10, 540-70, 168, 30)
	pt.chip(chip1, srvCol, "服务端 "+srvText, st)
	pt.chip(chip2, cliCol, "客户端 "+cliText, st)

	// 提示/阶段行。
	noteRect := pt.rectL(24, 540-104, 560, 22)
	noteColor := white(0xE6)
	if !st.busyActive() {
		if st.noteErr {
			noteColor = colNoteErr
		} else if st.now.After(st.noteTill) {
			noteColor = white(0x00) // 过期不画
		} else {
			noteColor = white(0xD9)
		}
	}
	if st.busyActive() {
		pt.textEx(st.stage, noteRect, 13, fontStyleRegular, white(0xF0), stringAlignNear, stringAlignCenter, true)
		if st.detail != "" {
			detRect := pt.rectL(24, 540-84, 560, 13)
			pt.textEx(st.detail, detRect, 10.5, fontStyleRegular, white(0xA0), stringAlignNear, stringAlignCenter, true)
		}
	} else if st.note != "" && st.now.Before(st.noteTill) {
		pt.textEx(st.note, noteRect, 13, fontStyleRegular, noteColor, stringAlignNear, stringAlignCenter, true)
	}

	// 底部进度条（仅操作期间）。
	if st.busyActive() {
		pt.fillRectColor(black(0x3C), 0, H-pt.s(4), W, pt.s(4))
		if st.progress > 0 {
			brush := pt.gradH(0, W, colCyan, colGreen)
			procGdipFillRectangleI.Call(pt.g, brush, 0, uintptr(ir(H-pt.s(4))), uintptr(ir(W*float32(st.progress)/100)), uintptr(ir(pt.s(4))))
			procGdipDeleteBrush.Call(brush)
		}
	}

	pt.refreshDataPill(lr.refreshData, st, st.overlay == nil && st.busy == opNone && st.srv == srvRunning)
	pt.overlayButton(lr.mods, overlayButton{label: "模组管理"}, st.hover == hvMods || st.pressed == hvMods, st.pressed == hvMods)
	// 重启服务端胶囊。
	pt.restartPill(lr.restart, st, restartEnabled)
	// 开始游戏 / 关闭游戏 主胶囊。
	pt.mainPill(lr.main, st, mainEnabled)

	// 版本行。
	verRect := pt.rectL(W/2-240, H-pt.s(26), 480, 16)
	pt.textEx(st.ver, verRect, 10.5, fontStyleRegular, white(0x8C), stringAlignCenter, stringAlignCenter, true)

	// 覆盖面板。
	if st.overlay != nil {
		lr.hasOverlay = true
		pt.overlayPanel(st, lr)
	} else {
		lr.hasOverlay = false
	}
	return lr
}

func (st *uiState) busyActive() bool {
	return st.busy == opStart || st.busy == opRestart || st.busy == opStopEnv || st.busy == opStopGame || st.busy == opRefreshData
}

func chipServer(st *uiState) (uint32, string) {
	switch st.srv {
	case srvRunning:
		return colGreen, "运行中"
	case srvStarting, srvRestarting, srvStopping:
		return colAmber, "启动中"
	case srvDetecting:
		return colGrayDot, "检测中"
	default:
		return colGrayDot, "未运行"
	}
}

func chipClient(st *uiState) (uint32, string) {
	switch st.cli {
	case cliRunning:
		return colGreen, "运行中"
	case cliLaunching:
		return colAmber, "启动中"
	case cliClosing:
		return colAmber, "正在关闭"
	case cliEnded:
		return colGrayDot, "已退出"
	case cliCrashed:
		return colRed, "异常退出"
	default:
		return colGrayDot, "未启动"
	}
}

func (pt painter) windowButton(r rect, hover bool, hoverColor uint32) {
	if hover {
		pt.fillRound(r, pt.s(6), hoverColor)
	}
}

func (pt painter) chip(r rect, dotColor uint32, label string, st *uiState) {
	pt.fillRound(r, r.h/2, black(0x6E))
	pulse := float32(0)
	if st.busyActive() && dotColor == colAmber {
		pulse = float32(sin01(st.spin) * pt.s(1.2))
	}
	pt.dot(r.x+pt.s(18), r.y+r.h/2, pt.s(4)+pulse, dotColor)
	textRect := rect{x: r.x + pt.s(30), y: r.y, w: r.w - pt.s(34), h: r.h}
	pt.textEx(label, textRect, 12.5, fontStyleRegular, white(0xE8), stringAlignNear, stringAlignCenter, true)
}

func sin01(x float32) float32 {
	// 0..1 正弦脉冲，驱动忙碌状态灯呼吸。
	return 0.5 + 0.5*float32(math.Sin(float64(x)))
}

func (pt painter) mainPill(r rect, st *uiState, enabled bool) {
	hover := st.hover == hvMain
	pressed := st.pressed == hvMain
	// 投影。
	shadow := r
	shadow.y += pt.s(3)
	shadow.x -= pt.s(2)
	shadow.w += pt.s(4)
	shadow.h += pt.s(4)
	pt.fillRound(shadow, shadow.h/2, black(0x52))

	gameRunning := st.cli == cliRunning || st.cli == cliClosing
	busyHere := st.busy == opStart

	if gameRunning && !busyHere {
		// 关闭游戏：深色玻璃胶囊；正在结束时换文案并压暗。
		closing := st.cli == cliClosing
		base := argb(0xC8, 0x14, 0x16, 0x1C)
		label := "关闭游戏"
		if closing {
			base = argb(0xB4, 0x10, 0x12, 0x18)
			label = "正在关闭…"
		} else if pressed {
			base = argb(0xD8, 0x1F, 0x22, 0x2A)
		} else if hover && st.busy == opNone {
			base = argb(0xD2, 0x24, 0x28, 0x32)
		}
		iconCol, textCol := colRed, white(0xF2)
		if st.busy != opNone {
			base = argb(0x96, 0x10, 0x12, 0x18)
			iconCol = white(0x66)
			textCol = white(0x66)
		}
		pt.fillRound(r, r.h/2, base)
		pt.strokeRoundOver(r, r.h/2, pt.s(1.2), white(0x3A), base)
		// 停止图标。
		ix := r.x + pt.s(38)
		iy := r.y + r.h/2
		s := pt.s(9)
		pt.fillRound(rect{x: ix - s, y: iy - s, w: 2 * s, h: 2 * s}, pt.s(3), iconCol)
		textRect := rect{x: r.x + pt.s(56), y: r.y, w: r.w - pt.s(66), h: r.h}
		pt.textEx(label, textRect, 19, fontStyleBold, textCol, stringAlignNear, stringAlignCenter, true)
		return
	}

	// 白色胶囊（开始游戏 / 忙碌）。
	base := white(0xFF)
	if pressed {
		base = argb(0xFF, 0xE9, 0xE9, 0xEB)
	} else if hover && enabled {
		base = argb(0xFF, 0xFF, 0xF6, 0xDF)
	}
	if !enabled {
		base = argb(0xFF, 0xC9, 0xCB, 0xCE)
	}
	pt.fillRound(r, r.h/2, base)
	pt.strokeRoundOver(r, r.h/2, pt.s(1), black(0x14), base)

	textCol := colTextDark
	if !enabled {
		textCol = argb(0xFF, 0x70, 0x74, 0x79)
	}
	cy := r.y + r.h/2
	switch {
	case busyHere:
		// 环形进度：弧长随真实进度增长，不再是一条恒定 260° 的旋转弧。
		// 还没拿到任何进度时（progress<=0）才退回旋转，表示"在忙但不知道到哪"。
		sweep := float32(260) * float32(st.progress) / float32(pctDone)
		start := float32(-90)
		if st.progress <= 0 {
			sweep, start = 260, deg(st.spin)
		} else if sweep < 26 {
			sweep = 26 // 起步留一小段，避免看起来像没开始
		}
		pt.thickArc(r.x+pt.s(38), cy, pt.s(10), start, sweep, pt.s(3.4), colGoldDark)
		pt.dot(r.x+pt.s(38), cy, pt.s(2.4), colGoldDark)
		pct := ""
		if st.progress > 0 {
			pct = fmt.Sprintf(" %d%%", st.progress)
		}
		label := "正在启动"
		if st.stage != "" {
			label = stageShort(st.stage)
		}
		textRect := rect{x: r.x + pt.s(58), y: r.y, w: r.w - pt.s(66), h: r.h}
		pt.textEx(label+pct, textRect, 16, fontStyleBold, textCol, stringAlignNear, stringAlignCenter, false)
	default:
		// 金币 + 播放三角。
		coinR := pt.s(14)
		ccx := r.x + pt.s(38)
		ccy := cy
		coinPath := pt.circlePath(ccx, ccy, coinR)
		if coinPath != 0 {
			brush := pt.gradV(ccy-coinR, ccy+coinR, argb(0xFF, 0xFF, 0xDF, 0x9C), colGoldDark)
			procGdipFillPath.Call(pt.g, brush, coinPath)
			pt.drop(brush, coinPath)
		}
		rimPath := pt.circlePath(ccx, ccy, coinR+pt.s(1.2))
		if rimPath != 0 {
			brush := pt.solid(argb(0xFF, 0xC8, 0x8E, 0x28))
			procGdipFillPath.Call(pt.g, brush, rimPath)
			pt.drop(brush, rimPath)
		}
		pt.tri(ccx-pt.s(4.5), ccy-pt.s(6.5), ccx-pt.s(4.5), ccy+pt.s(6.5), ccx+pt.s(7.5), ccy, colGoldDark)
		textRect := rect{x: r.x + pt.s(58), y: r.y, w: r.w - pt.s(72), h: r.h}
		pt.textEx("开始游戏", textRect, 19, fontStyleBold, textCol, stringAlignNear, stringAlignCenter, false)
	}
}

func deg(x float32) float32 { return x * 57.29578 }

// stageShort 把阶段句子里最关键的动词短语留给胶囊按钮显示。
func stageShort(stage string) string {
	switch {
	case strings.Contains(stage, "检查"):
		return "正在检查"
	case strings.Contains(stage, "清理"):
		return "正在清理"
	case strings.Contains(stage, "服务端"):
		return "正在启动服务端"
	case strings.Contains(stage, "客户端"):
		return "正在启动客户端"
	case strings.Contains(stage, "停止"):
		return "正在停止"
	case strings.Contains(stage, "重启"):
		return "正在重启"
	}
	if len([]rune(stage)) > 8 {
		r := []rune(stage)
		return string(r[:8])
	}
	return stage
}

func (pt painter) restartPill(r rect, st *uiState, enabled bool) {
	hover := st.hover == hvRestart
	pressed := st.pressed == hvRestart
	busyHere := st.busy == opRestart

	base := black(0x6E)
	if pressed {
		base = black(0x8C)
	} else if hover && enabled {
		base = black(0x9E)
	}
	if !enabled {
		base = black(0x3C)
	}
	pt.fillRound(r, r.h/2, base)
	border := white(0x3C)
	if !enabled {
		border = white(0x1E)
	}
	pt.strokeRoundOver(r, r.h/2, pt.s(1), border, base)

	cy := r.y + r.h/2
	ix := r.x + pt.s(26)
	textCol := white(0xE6)
	if !enabled {
		textCol = white(0x78)
	}
	switch {
	case busyHere:
		pt.thickArc(ix, cy, pt.s(7.5), deg(st.spin), 270, pt.s(2.6), colAmber)
		textRect := rect{x: r.x + pt.s(42), y: r.y, w: r.w - pt.s(48), h: r.h}
		pct := ""
		if st.progress > 0 {
			pct = fmt.Sprintf(" %d%%", st.progress)
		}
		pt.textEx("重启中"+pct, textRect, 13.5, fontStyleRegular, textCol, stringAlignNear, stringAlignCenter, true)
	default:
		// 重启图标：圆弧 + 箭头。
		pt.thickArc(ix, cy, pt.s(7.5), -60, 290, pt.s(2.4), textCol)
		pt.tri(ix+pt.s(5.5), cy-pt.s(8.5), ix+pt.s(9.5), cy-pt.s(2.5), ix+pt.s(1.5), cy-pt.s(3.5), textCol)
		textRect := rect{x: r.x + pt.s(42), y: r.y, w: r.w - pt.s(48), h: r.h}
		pt.textEx("重启服务端", textRect, 13.5, fontStyleRegular, textCol, stringAlignNear, stringAlignCenter, true)
	}
}

func (pt painter) refreshDataPill(r rect, st *uiState, enabled bool) {
	base, textColor := black(0x6E), white(0xE6)
	if enabled && st.hover == hvRefreshData {
		base = black(0x9E)
	}
	if enabled && st.pressed == hvRefreshData {
		base = black(0x8C)
	}
	if !enabled {
		base, textColor = black(0x3C), white(0x78)
	}
	pt.fillRound(r, r.h/2, base)
	pt.strokeRoundOver(r, r.h/2, pt.s(1), white(0x3C), base)
	label := "更新服务器数据"
	ix, cy := r.x+pt.s(27), r.y+r.h/2
	if st.busy == opRefreshData {
		label = "正在更新数据"
		textColor = white(0xE6)
		pt.thickArc(ix, cy, pt.s(7.5), deg(st.spin), 270, pt.s(2.6), colAmber)
	} else {
		pt.thickArc(ix, cy, pt.s(7.5), -60, 290, pt.s(2.4), textColor)
		pt.tri(ix+pt.s(5.5), cy-pt.s(8.5), ix+pt.s(9.5), cy-pt.s(2.5), ix+pt.s(1.5), cy-pt.s(3.5), textColor)
	}
	pt.textEx(label, rect{x: r.x + pt.s(46), y: r.y, w: r.w - pt.s(54), h: r.h}, 13.5, fontStyleRegular, textColor, stringAlignNear, stringAlignCenter, true)
}

func (pt painter) overlayPanel(st *uiState, lr *layoutRegions) {
	ov := st.overlay
	W := pt.s(960)
	H := pt.s(540)
	pt.fillRectColor(black(0x8C), 0, 0, W, H)

	innerW := pt.s(412)
	const lineH = 20.0
	const titleH = 30.0
	wrapped := make([]string, 0, len(ov.lines)*2)
	for _, line := range ov.lines {
		wrapped = append(wrapped, wrapText(line, 405, 13)...)
	}
	if len(wrapped) > 10 {
		wrapped = append(wrapped[:10], "……详情见日志")
	}
	hasCheckbox := ov.checkbox != ""
	panelH := pt.s(24+titleH+8) + float32(len(wrapped))*pt.s(lineH) + pt.s(14)
	if hasCheckbox {
		panelH += pt.s(34)
	}
	panelH += pt.s(38 + 22)
	panelW := pt.s(460)
	px := (W - panelW) / 2
	py := (H - panelH) / 2
	panel := rect{x: px, y: py, w: panelW, h: panelH}

	shadow := panel
	shadow.y += pt.s(4)
	shadow.x -= pt.s(3)
	shadow.w += pt.s(6)
	shadow.h += pt.s(6)
	pt.fillRound(shadow, pt.s(14), black(0x66))
	pt.fillRound(panel, pt.s(14), colPanelBg)
	pt.strokeRoundOver(panel, pt.s(14), pt.s(1), white(0x1E), colPanelBg)

	titleRect := rect{x: px + pt.s(24), y: py + pt.s(18), w: panelW - pt.s(48), h: pt.s(26)}
	pt.text(ov.title, titleRect, 16.5, fontStyleBold, white(0xF0), stringAlignNear, stringAlignCenter)

	y := py + pt.s(18+titleH+6)
	bodyCol := colPanelText
	if ov.errText {
		bodyCol = colNoteErr
	}
	for _, line := range wrapped {
		lineRect := rect{x: px + pt.s(24), y: y, w: innerW, h: pt.s(lineH)}
		pt.text(line, lineRect, 12.5, fontStyleRegular, bodyCol, stringAlignNear, stringAlignCenter)
		y += pt.s(lineH)
	}
	y += pt.s(10)

	if hasCheckbox {
		cb := rect{x: px + pt.s(24), y: y, w: pt.s(18), h: pt.s(18)}
		lr.ovCheckbox = cb
		rowHover := st.hover == hvCheckbox
		if rowHover {
			pt.fillRound(rect{x: cb.x - pt.s(6), y: cb.y - pt.s(3), w: panelW - pt.s(36), h: pt.s(24)}, pt.s(6), white(0x0F))
		}
		if ov.checked {
			pt.fillRound(cb, pt.s(4), colGold)
			pt.thickLine(cb.x+pt.s(4), cb.y+pt.s(9), cb.x+pt.s(8), cb.y+pt.s(13.5), pt.s(2.4), colTextDark)
			pt.thickLine(cb.x+pt.s(8), cb.y+pt.s(13.5), cb.x+pt.s(14), cb.y+pt.s(4.5), pt.s(2.4), colTextDark)
		} else {
			pt.strokeRoundOver(cb, pt.s(4), pt.s(1.4), white(0x59), colPanelBg)
		}
		labelRect := rect{x: cb.x + pt.s(26), y: cb.y - pt.s(2), w: innerW - pt.s(30), h: pt.s(20)}
		pt.text(ov.checkbox, labelRect, 12.5, fontStyleRegular, white(0xD0), stringAlignNear, stringAlignCenter)
		y += pt.s(34)
	}

	// 按钮行：右对齐。
	bh := pt.s(36)
	by := py + panelH - pt.s(24) - bh
	// Button widths are fitted to the panel instead of hard-coded: three
	// 170/150/150 buttons plus gaps need 494px, which overflowed the 412px
	// of usable width inside a 460px panel and drew past its right edge.
	btnPad := pt.s(12)
	n := len(ov.buttons)
	if n > 3 {
		n = 3
	}
	usable := panelW - pt.s(48)
	gapTotal := btnPad * float32(n-1)
	avail := usable - gapTotal
	if n == 0 || avail < pt.s(60) {
		return
	}
	// The primary button keeps a 20px lead over the rest, and the remainder is
	// shared evenly so no button ever crosses the panel border.
	primaries, extras := 0, 0
	for i := 0; i < n; i++ {
		if ov.buttons[i].primary {
			primaries++
		} else {
			extras++
		}
	}
	unit := avail / float32(n)
	base := unit
	if extras > 0 && primaries > 0 {
		base = (avail - pt.s(20)) / float32(n)
	}
	x := px + panelW - pt.s(24)
	x = px + panelW - pt.s(24)
	draw := func(i int, width float32) {
		btn := ov.buttons[i]
		br := rect{x: x, y: by, w: width, h: bh}
		if slot, ok := overlaySlot(i); ok {
			lr.ovButtons[slot] = br
		}
		hover := hoverForSlot(st.hover, i) || hoverForSlot(st.pressed, i)
		pt.overlayButton(br, btn, hover, st.pressed == hoverKind(hvOvBtn0)+hoverKind(i))
		x -= btnPad
	}
	for i := n - 1; i >= 0; i-- {
		w := base
		if ov.buttons[i].primary && extras > 0 {
			w = base + pt.s(20)
		}
		x -= w
		draw(i, w)
	}
}

func overlaySlot(i int) (int, bool) {
	if i < 0 || i > 2 {
		return 0, false
	}
	return i, true
}

func hoverForSlot(h hoverKind, i int) bool {
	return h == hoverKind(int(hvOvBtn0)+i)
}

func (pt painter) overlayButton(r rect, btn overlayButton, hoverOrPressed bool, pressed bool) {
	if btn.primary {
		base := colGold
		if pressed {
			base = argb(0xFF, 0xDE, 0xA0, 0x32)
		} else if hoverOrPressed {
			base = colGoldHover
		}
		pt.fillRound(r, r.h/2, base)
		pt.text(btn.label, r, 13.5, fontStyleBold, argb(0xFF, 0x2A, 0x21, 0x18), stringAlignCenter, stringAlignCenter)
		return
	}
	base := white(0x1A)
	if pressed {
		base = white(0x26)
	} else if hoverOrPressed {
		base = white(0x24)
	}
	pt.fillRound(r, r.h/2, base)
	pt.strokeRoundOver(r, r.h/2, pt.s(1), white(0x40), base)
	pt.text(btn.label, r, 13.5, fontStyleRegular, white(0xE6), stringAlignCenter, stringAlignCenter)
}
