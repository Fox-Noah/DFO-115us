// gui.go — 图形启动器窗口：GDI+ 绘制的局域网账号登录界面。
//
// 双击 DNF_Start.exe 打开的本窗口是 GUI 子系统进程里的普通顶层窗口：
// 无边框客户区整幅绘制背景与控件，标题栏拖动、最小化与关闭都是自绘命中。
// 首页只提供账号登录与注册；局域网主机、客机由本机地址自动识别。重启服务端、更新
// 数据与模组管理收在设置菜单中。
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

//go:embed assets/purple_background.jpg
var purpleBackground []byte

//go:embed assets/purple_announcement.jpg
var purpleAnnouncement []byte

//go:embed assets/purple_witch.png
var purpleWitch []byte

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
	opLANJoin
)

type hoverKind int

const (
	hvNone hoverKind = iota
	hvMin
	hvClose
	hvMain
	hvLAN
	hvSettings
	hvSettingsCloseGame
	hvSettingsRestart
	hvSettingsRefreshData
	hvSettingsMods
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
	hvLANLoginTab
	hvLANRegisterTab
	hvLANRememberAccount
	hvLANRememberPassword
	hvLANPasswordVisibility
	hvLANModeSwitch
	hvLANSubmit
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
	trayCmdCloseGame   = 2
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
	S             float32
	srv           srvState
	cli           cliState
	busy          opKind
	stage         string
	detail        string
	progress      int
	note          string
	noteErr       bool
	noteTill      time.Time
	now           time.Time
	overlay       *overlay
	mods          *modManagerView
	hover         hoverKind
	pressed       hoverKind
	spin          float32
	ver           string
	lanHostMode   bool
	lanHostActive bool
	lanLogin      *lanLoginForm
	settingsOpen  bool
}

type rect struct{ x, y, w, h float32 }

func (r rect) hit(x, y float32) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

type layoutRegions struct {
	min                   rect
	close                 rect
	settings              rect
	settingsMenu          rect
	settingsCloseGame     rect
	settingsRestart       rect
	settingsRefreshData   rect
	settingsMods          rect
	hasSettingsMenu       bool
	settingsOpen          bool
	main                  rect
	lan                   rect
	restart               rect
	refreshData           rect
	mods                  rect
	hasMods               bool
	modsBack              rect
	modsViewport          rect
	modsRows              []modRowRegion
	modsScrollTrack       rect
	modsScrollThumb       rect
	modsSave              rect
	modsReset             rect
	hasOverlay            bool
	ovButtons             [3]rect
	ovCheckbox            rect
	hasLANLogin           bool
	lanLoginPanel         rect
	lanLoginTab           rect
	lanRegisterTab        rect
	lanAccount            rect
	lanPassword           rect
	lanConfirm            rect
	lanRememberAccount    rect
	lanRememberPassword   rect
	lanPasswordVisibility rect
	lanModeSwitch         rect
	lanSubmit             rect
	loginControlsEnabled  bool
	lanSubmitEnabled      bool
	lanAccountEdit        rect
	lanPasswordEdit       rect
	lanConfirmEdit        rect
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
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procSetWindowTextW    = user32.NewProc("SetWindowTextW")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procGetWindowTextLenW = user32.NewProc("GetWindowTextLengthW")
	procSendMessageW      = user32.NewProc("SendMessageW")
	procSetFocus          = user32.NewProc("SetFocus")
	procEnableWindow      = user32.NewProc("EnableWindow")
	procGetFocus          = user32.NewProc("GetFocus")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procGetWindowPID      = user32.NewProc("GetWindowThreadProcessId")
	procIsHungAppWindow   = user32.NewProc("IsHungAppWindow")

	procShellNotifyIcon  = shell32.NewProc("Shell_NotifyIconW")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procLoadImageW       = user32.NewProc("LoadImageW")
	procLoadIconW        = user32.NewProc("LoadIconW")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procGetStockObject   = gdi32.NewProc("GetStockObject")
)

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsClipChildren = 0x02000000
	wsTabStop      = 0x00010000
	wsMinimizeBox  = 0x00020000
	wsSysmenu      = 0x00080000
	wsExAppWindow  = 0x00040000
	esAutoHScroll  = 0x0080
	esPassword     = 0x0020

	wmDestroy         = 2
	wmPaint           = 15
	wmEraseBkgnd      = 20
	wmClose           = 16
	wmKeyDown         = 256
	wmSysCommand      = 274
	wmTimer           = 275
	wmMouseMove       = 512
	wmMouseWheel      = 522
	wmCaptureChanged  = 533
	wmLButtonDown     = 513
	wmLButtonUp       = 514
	wmMouseLeave      = 675
	wmNCHitTest       = 132
	wmRButtonUp       = 517
	wmCommand         = 273
	wmCtlColorEdit    = 307
	wmSetFont         = 48
	emSetLimitText    = 197
	emSetCueBanner    = 0x1501
	emSetPasswordChar = 204
	enChange          = 0x0300

	stockDefaultGUIFont = 17
	swpNoZOrder         = 0x0004
	swpNoActivate       = 0x0010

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
	mu           sync.Mutex
	token        uintptr
	started      bool
	bg           uintptr
	announcement uintptr
	witch        uintptr
	scratchDC    uintptr
	fonts        map[fontKey]fontEntry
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

	var err error
	if as.bg, err = loadEmbeddedImage(purpleBackground); err != nil {
		return fmt.Errorf("背景解码失败：%w", err)
	}
	if as.announcement, err = loadEmbeddedImage(purpleAnnouncement); err != nil {
		return fmt.Errorf("公告图片解码失败：%w", err)
	}
	if as.witch, err = loadEmbeddedImage(purpleWitch); err != nil {
		return fmt.Errorf("品牌图片解码失败：%w", err)
	}

	as.scratchDC, _, _ = procCreateCompatibleDC.Call(0)
	if as.scratchDC == 0 {
		return fmt.Errorf("字体工作 DC 创建失败")
	}
	return nil
}

func loadEmbeddedImage(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("内嵌图片缺失")
	}
	stream, _, _ := procSHCreateMemStream.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(uint32(len(data))))
	if stream == 0 {
		return 0, fmt.Errorf("SHCreateMemStream 失败")
	}
	var image uintptr
	status, _, _ := procGdipLoadImageFromStream.Call(stream, uintptr(unsafe.Pointer(&image)))
	if status != 0 || image == 0 {
		return 0, fmt.Errorf("GDI+ 状态 0x%X", status)
	}
	return image, nil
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
	if as.announcement != 0 {
		procGdipDisposeImage.Call(as.announcement)
		as.announcement = 0
	}
	if as.witch != 0 {
		procGdipDisposeImage.Call(as.witch)
		as.witch = 0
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

	// 柔化背景，保证登录卡和公告区域的对比度。
	pt.fillRectGradV(0, 0, W, H, black(0x22), black(0x78))
}

func drawControls(g uintptr, cw, ch int, st *uiState, as *uiAssets) *layoutRegions {
	pt := painter{g: g, S: float32(cw) / 960.0, as: as}
	procGdipSetSmoothingMode.Call(g, smoothingAntiAlias)
	procGdipSetTextRenderingHint.Call(g, textAntiAliasGridFit)
	lr := &layoutRegions{}
	lr.close = pt.rectL(922, 13, 28, 28)
	lr.min = pt.rectL(884, 13, 28, 28)
	lr.settings = pt.rectL(846, 13, 28, 28)
	if st.mods != nil {
		lr.settings = rect{}
	}
	lr.settingsOpen = st.settingsOpen
	pt.windowButtons(lr, st)

	if st.mods != nil {
		lr.hasMods = true
		pt.modManagerPanel(st, lr)
		if st.overlay != nil {
			lr.hasOverlay = true
			pt.overlayPanel(st, lr)
		}
		return lr
	}

	if st.lanLogin != nil {
		lr.hasLANLogin = true
		pt.loginLanding(st.lanLogin, st.ver, lr)
	}
	if st.settingsOpen && st.overlay == nil {
		pt.settingsMenu(st, lr)
	}

	if st.overlay != nil {
		lr.hasOverlay = true
		pt.overlayPanel(st, lr)
	} else {
		lr.hasOverlay = false
	}
	return lr
}

func (pt painter) settingsMenu(st *uiState, lr *layoutRegions) {
	type menuItem struct {
		label string
		kind  hoverKind
		hit   *rect
	}
	items := []menuItem{{label: "模组管理", kind: hvSettingsMods, hit: &lr.settingsMods}}
	if st.lanHostMode {
		restartLabel := "启动服务"
		if st.lanHostActive {
			restartLabel = "重启服务"
		}
		items = []menuItem{{label: restartLabel, kind: hvSettingsRestart, hit: &lr.settingsRestart}}
		if st.lanHostActive {
			items = append(items, menuItem{label: "更新服务器数据", kind: hvSettingsRefreshData, hit: &lr.settingsRefreshData})
		}
		items = append(items, menuItem{label: "模组管理", kind: hvSettingsMods, hit: &lr.settingsMods})
	}
	if st.cli == cliRunning || st.cli == cliClosing {
		items = append([]menuItem{{label: "关闭游戏", kind: hvSettingsCloseGame, hit: &lr.settingsCloseGame}}, items...)
	}
	menu := pt.rectL(706, 52, 226, float32(30+27*len(items)))
	lr.settingsMenu = menu
	lr.hasSettingsMenu = true
	pt.fillRound(rect{x: menu.x, y: menu.y + pt.s(5), w: menu.w, h: menu.h}, pt.s(14), black(0x70))
	pt.fillRoundGradV(menu, pt.s(14), argb(0xF5, 0x29, 0x26, 0x38), argb(0xF5, 0x1B, 0x1A, 0x28))
	pt.strokeRoundOver(menu, pt.s(14), pt.s(1), argb(0x35, 0xEE, 0xE5, 0xFF), argb(0xF5, 0x22, 0x20, 0x30))
	pt.textEx("设置", pt.rectL(721, 58, 192, 21), 11, fontStyleBold, argb(0xFF, 0xD6, 0xC7, 0xE9), stringAlignNear, stringAlignCenter, false)
	startY := float32(82)
	for i, row := range items {
		r := pt.rectL(716, startY+float32(i)*27, 206, 25)
		*row.hit = r
		if st.hover == row.kind || st.pressed == row.kind {
			pt.fillRound(r, pt.s(6), argb(0x38, 0xD6, 0xAD, 0x72))
		}
		pt.textEx(row.label, rect{x: r.x + pt.s(11), y: r.y, w: r.w - pt.s(18), h: r.h}, 10.5, fontStyleRegular, argb(0xFF, 0xE8, 0xE1, 0xF0), stringAlignNear, stringAlignCenter, false)
	}
}

func (pt painter) windowButtons(lr *layoutRegions, st *uiState) {
	pt.windowButton(lr.settings, st.hover == hvSettings || st.pressed == hvSettings, argb(0x26, 0xFF, 0xFF, 0xFF))
	pt.textEx("⚙", lr.settings, 17, fontStyleRegular, argb(0xFF, 0xD0, 0xC8, 0xDF), stringAlignCenter, stringAlignCenter, false)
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
}

func (pt painter) windowButton(r rect, hover bool, hoverColor uint32) {
	if hover {
		pt.fillRound(r, pt.s(6), hoverColor)
	}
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
