// ui.go — Windows 控制台绘制、对话框、提权、单实例与唯一日志。
//
// 本程序是 GUI 子系统（-H windowsgui），自身没有控制台。启动段用
// AllocConsole 申请一个命令提示符窗口；客户端运行和退出结果保留供用户查看，
// 完成收尾后按Enter才释放窗口。窗口里只有阶段文字与进度条，路径、PID、端口号
// 与子进程原始输出一律只进日志。
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procAllocConsole                = kernel32.NewProc("AllocConsole")
	procFreeConsole                 = kernel32.NewProc("FreeConsole")
	procGetConsoleWindow            = kernel32.NewProc("GetConsoleWindow")
	procGetStdHandle                = kernel32.NewProc("GetStdHandle")
	procWriteConsoleW               = kernel32.NewProc("WriteConsoleW")
	procReadConsoleW                = kernel32.NewProc("ReadConsoleW")
	procSetConsoleTitleW            = kernel32.NewProc("SetConsoleTitleW")
	procSetConsoleOutputCP          = kernel32.NewProc("SetConsoleOutputCP")
	procSetConsoleCP                = kernel32.NewProc("SetConsoleCP")
	procGetConsoleMode              = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode              = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo  = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procSetConsoleCursorPosition    = kernel32.NewProc("SetConsoleCursorPosition")
	procFillConsoleOutputCharacterW = kernel32.NewProc("FillConsoleOutputCharacterW")
	procCreateFileW                 = kernel32.NewProc("CreateFileW")
	procCreateMutexW                = kernel32.NewProc("CreateMutexW")
	procCloseHandle                 = kernel32.NewProc("CloseHandle")
	procGetCurrentProcess           = kernel32.NewProc("GetCurrentProcess")
	procProcess32FirstW             = kernel32.NewProc("Process32FirstW")
	procProcess32NextW              = kernel32.NewProc("Process32NextW")
	procCreateToolhelp32Snapshot    = kernel32.NewProc("CreateToolhelp32Snapshot")
	procOpenProcess                 = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW  = kernel32.NewProc("QueryFullProcessImageNameW")
	procTerminateProcess            = kernel32.NewProc("TerminateProcess")
	procWaitForSingleObject         = kernel32.NewProc("WaitForSingleObject")
	procGetExitCodeProcess          = kernel32.NewProc("GetExitCodeProcess")
	procOpenProcessToken            = advapi32.NewProc("OpenProcessToken")
	procGetTokenInformation         = advapi32.NewProc("GetTokenInformation")

	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
)

const (
	stdOutputHandle             = ^uintptr(11) // (DWORD)-11, STD_OUTPUT_HANDLE
	enableVirtualTerminalOutput = 0x0004
	swHide                      = 0
	swShownormal                = 1
	cpUTF8                      = 65001

	mbOK           = 0x00000000
	mbInfo         = 0x00000040
	mbError        = 0x00000010
	mbSetForegnd   = 0x00010000
	createNoWindow = 0x08000000

	// barWidth 是进度条方括号之间的格数；frameEvery 是重绘间隔，同时驱动
	// 缓动与阶段文字末尾的点；minPanelWidth 是允许原地重绘的最小窗口宽度。
	barWidth      = 32
	frameEvery    = 90 * time.Millisecond
	minPanelWidth = 48

	ansiReset = "\x1b[0m"
	ansiCyan  = "\x1b[36m"
	ansiDim   = "\x1b[90m"
)

var invalidHandle = ^uintptr(0)

// ---------------------------------------------------------------- 日志

const (
	maxLogBytes  = 1 << 20
	keepLogBytes = 256 << 10
)

// logger 是唯一的运行记录。行内路径一律相对本程序目录书写，因此把日志连包
// 一起搬到别处仍然可读。
type logger struct {
	mu       sync.Mutex
	path     string
	base     string
	silent   bool
	notified bool
}

func newLogger(path, base string) *logger { return &logger{path: path, base: base} }

func (l *logger) line(format string, args ...any) {
	if l == nil {
		return
	}
	text := fmt.Sprintf(format, args...)
	stamp := time.Now().Format("2006-01-02 15:04:05")
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s %s\n", stamp, text)
	f.Close()
	l.trimLocked()
}

// trimLocked 让日志不会无限增长：超过上限时只保留最新的一段。
func (l *logger) trimLocked() {
	info, err := os.Stat(l.path)
	if err != nil || info.Size() <= maxLogBytes {
		return
	}
	raw, err := os.ReadFile(l.path)
	if err != nil || len(raw) <= keepLogBytes {
		return
	}
	tail := raw[len(raw)-keepLogBytes:]
	if cut := indexByteAfter(tail, '\n'); cut >= 0 {
		tail = tail[cut+1:]
	}
	head := []byte("# 日志超过容量上限，以下只保留最新部分。\n")
	body := make([]byte, 0, len(head)+len(tail))
	body = append(body, head...)
	body = append(body, tail...)
	_ = os.WriteFile(l.path, body, 0o644)
}

func indexByteAfter(data []byte, target byte) int {
	for i, b := range data {
		if b == target {
			return i
		}
	}
	return -1
}

// rel 把绝对路径写成相对本程序目录的形式，包外路径原样保留。
func (l *logger) rel(path string) string {
	if l == nil || path == "" {
		return ""
	}
	rel, err := filepath.Rel(l.base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}

func (l *logger) relText(text string) string {
	if l == nil || text == "" {
		return text
	}
	return strings.ReplaceAll(text, l.base+string(filepath.Separator), "")
}

func (l *logger) relArgs(args []string) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		parts = append(parts, l.rel(a))
	}
	return strings.Join(parts, " ")
}

// ---------------------------------------------------------------- 控制台面板

type coord struct{ x, y int16 }

type smallRect struct{ left, top, right, bottom int16 }

type consoleScreenBufferInfo struct {
	size       coord
	cursor     coord
	attributes uint16
	window     smallRect
	maxWindow  coord
}

// 进度阶梯：每个数值都是链路真实抵达的检查点，进度条从不由时间抬高。
const (
	pctCheck     = 8
	pctClean     = 12
	pctCleanEnd  = 22
	pctStore     = 26
	pctPostgres  = 40
	pctRedis     = 52
	pctServer    = 94
	pctClient    = 96
	pctClientMax = 99
	pctDone      = 100
)

type panel struct {
	mu    sync.Mutex
	out   syscall.Handle
	lg    *logger
	live  bool
	owned bool
	vt    bool
	start time.Time

	stage  string
	target int
	shown  int
	phase  int

	origin     int16
	width      int16
	paintReady bool
	drawn      bool

	frames   int
	failures int

	closed    bool
	animating bool
	stop      chan struct{}
	done      chan struct{}
}

// openPanel 为一次启动显示窗口。若本程序本来就有控制台则复用它且不关闭；
// 窗口建不出来也不算错误——整趟照常运行，只是没有窗口。
func openPanel(headline string, lg *logger) *panel {
	p := &panel{
		start: time.Now(),
		lg:    lg,
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
	}
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd == 0 {
		if ok, _, _ := procAllocConsole.Call(); ok == 0 {
			return p
		}
		p.owned = true
	}
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd == 0 {
		if p.owned {
			procFreeConsole.Call()
		}
		return p
	}

	// CONOUT$ 以读写方式打开：从 stdout 被重定向的 shell 启动时标准句柄是
	// 文件，而光标 API 又需要 GetConsoleMode 要求的读权限。
	if handle, err := consoleOut(); err == nil {
		p.out, p.live = handle, true
	} else if std, _, _ := procGetStdHandle.Call(stdOutputHandle); std != 0 && std != invalidHandle {
		p.out, p.live = syscall.Handle(std), true
	}
	if !p.live {
		if p.owned {
			procFreeConsole.Call()
		}
		return p
	}

	if name, err := syscall.UTF16PtrFromString(appName + " · " + headline); err == nil {
		procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(name)))
	}
	procSetConsoleOutputCP.Call(cpUTF8)
	procSetConsoleCP.Call(cpUTF8)
	p.enableVT()
	if p.owned {
		if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
			procShowWindow.Call(hwnd, swShownormal)
			procSetForegroundWindow.Call(hwnd)
		}
	}
	p.writeLocked("\r\n   " + headline + "\r\n")
	p.measureLocked()
	p.animating = true
	go p.animate()
	if lg != nil {
		lg.line("progress window: allocated=%v vt=%v panel=%v width=%d", p.owned, p.vt, p.paintReady, p.width)
	}
	return p
}

func consoleOut() (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString("CONOUT$")
	if err != nil {
		return 0, err
	}
	if h, _, _ := procCreateFileW.Call(uintptr(unsafe.Pointer(name)),
		uintptr(syscall.GENERIC_READ|syscall.GENERIC_WRITE),
		uintptr(syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE), 0, uintptr(syscall.OPEN_EXISTING), 0, 0); h != 0 && h != invalidHandle {
		return syscall.Handle(h), nil
	}
	if h, _, _ := procCreateFileW.Call(uintptr(unsafe.Pointer(name)),
		uintptr(syscall.GENERIC_WRITE),
		uintptr(syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE), 0, uintptr(syscall.OPEN_EXISTING), 0, 0); h != 0 && h != invalidHandle {
		return syscall.Handle(h), nil
	}
	return 0, errors.New("no console")
}

func (p *panel) enableVT() {
	var mode uint32
	if ok, _, _ := procGetConsoleMode.Call(uintptr(p.out), uintptr(unsafe.Pointer(&mode))); ok == 0 {
		return
	}
	set, _, _ := procSetConsoleMode.Call(uintptr(p.out), uintptr(mode|enableVirtualTerminalOutput))
	p.vt = set != 0
}

func (p *panel) measureLocked() {
	var info consoleScreenBufferInfo
	ok, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(p.out), uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return
	}
	width := info.window.right - info.window.left + 1
	if width < minPanelWidth {
		return
	}
	p.origin, p.width, p.paintReady = info.cursor.y, width, true
}

// Stage 是当前阶段的一句话，也是窗口除计数外唯一显示的文字；同一句话会
// 抄进日志，因此一趟启动可以只靠日志复现。
func (p *panel) Stage(text string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.stage = text
	p.phase = 0
	p.renderLocked(true)
	p.mu.Unlock()
	if p.lg != nil {
		p.lg.line("stage: %s", text)
	}
}

// Set 把进度条抬到某个真实事件挣来的检查点，数值单调不回退。
func (p *panel) Set(percent int) {
	if p == nil {
		return
	}
	if percent < 0 {
		percent = 0
	}
	if percent > pctDone {
		percent = pctDone
	}
	p.mu.Lock()
	if percent > p.target {
		p.target = percent
	}
	p.mu.Unlock()
}

// Creep 在不越过 ceiling 的前提下每帧加一点，用于耗时未知但确实在推进的阶段。
func (p *panel) Creep(ceiling int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.target < ceiling {
		p.target++
	}
	p.mu.Unlock()
}

func (p *panel) Log(format string, args ...any) {
	if p == nil || p.lg == nil {
		return
	}
	p.lg.line(format, args...)
}

// Detail 是秒级的细化提示，控制台面板保持单行阶段文案，不显示也不记日志。
func (p *panel) Detail(string) {}

func (p *panel) animate() {
	defer close(p.done)
	ticker := time.NewTicker(frameEvery)
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.mu.Lock()
			if !p.live {
				p.mu.Unlock()
				continue
			}
			if p.shown < p.target {
				step := 1
				if p.target-p.shown > 16 {
					step = 2
				}
				p.shown += step
				if p.shown > p.target {
					p.shown = p.target
				}
			}
			if p.stage != "" {
				p.phase++
			}
			p.renderLocked(false)
			p.mu.Unlock()
		}
	}
}

// Close 释放申请来的控制台，窗口随之消失。nil 接收者与重复调用都安全。
func (p *panel) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	owned, live, animating := p.owned, p.live, p.animating
	drawn, frames, failed := p.drawn, p.frames, p.failures
	if live && owned {
		if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
			procShowWindow.Call(hwnd, swHide)
		}
	}
	p.live = false
	p.mu.Unlock()

	if animating {
		close(p.stop)
		<-p.done
	}
	if owned {
		procFreeConsole.Call()
	}
	if p.lg != nil {
		p.lg.line("progress window: closed drawn=%v frames=%d failures=%d elapsed=%s",
			drawn, frames, failed, p.Elapsed())
	}
}

// WaitForDismissal keeps our own status window after success or failure.
// Existing shell consoles and explicit --no-progress never wait for input.
func (p *panel) WaitForDismissal() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if !p.live || !p.owned || p.closed {
		p.mu.Unlock()
		return
	}
	animating := p.animating
	p.animating = false
	p.mu.Unlock()
	if animating {
		close(p.stop)
		<-p.done
	}
	p.mu.Lock()
	p.shown = p.target
	p.renderLocked(true)
	p.writeLocked("\r\n   结果保留在本窗口。按 Enter 关闭窗口。\r\n")
	p.mu.Unlock()
	p.Log("status window: waiting for user dismissal")
	name, _ := syscall.UTF16PtrFromString("CONIN$")
	handle, _, _ := procCreateFileW.Call(uintptr(unsafe.Pointer(name)),
		uintptr(syscall.GENERIC_READ), uintptr(syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE),
		0, uintptr(syscall.OPEN_EXISTING), 0, 0)
	if handle == 0 || handle == invalidHandle {
		messageBox(appName, "启动与退出结果已保留。点击确定关闭本窗口。", mbInfo)
		return
	}
	defer procCloseHandle.Call(handle)
	var input [128]uint16
	var count uint32
	if ok, _, _ := procReadConsoleW.Call(handle, uintptr(unsafe.Pointer(&input[0])),
		uintptr(len(input)), uintptr(unsafe.Pointer(&count)), 0); ok == 0 {
		messageBox(appName, "无法读取控制台输入。点击确定关闭本窗口。", mbInfo)
	}
}

func (p *panel) Elapsed() string {
	if p == nil {
		return "0.0s"
	}
	return fmt.Sprintf("%.1fs", time.Since(p.start).Seconds())
}

func (p *panel) stageLineLocked() string {
	stage := p.stage
	if stage == "" {
		stage = "准备中"
	}
	return "   " + stage + strings.Repeat("·", 1+p.phase%3)
}

func (p *panel) barLineLocked() string {
	filled := p.shown * barWidth / pctDone
	full := strings.Repeat("█", filled)
	rest := strings.Repeat("░", barWidth-filled)
	counter := fmt.Sprintf("%3d%%", p.shown)
	bar := "[" + full + rest + "]"
	if p.vt {
		bar = "[" + ansiCyan + full + ansiReset + ansiDim + rest + ansiReset + "]"
		counter = ansiDim + counter + ansiReset
	}
	return "   " + bar + "   " + counter
}

// renderLocked 原地重绘两行动态行。窗口窄到放不下面板、或拿不到光标位置时，
// 退化为「阶段文字 + 百分比」逐行追加，内容仍然完整。
func (p *panel) renderLocked(force bool) {
	if !p.live {
		return
	}
	stageLine, barLine := p.stageLineLocked(), p.barLineLocked()
	if !p.paintReady {
		if !force {
			return
		}
		stage := p.stage
		if stage == "" {
			stage = "准备中"
		}
		p.writeLocked(fmt.Sprintf("\r\n   %s   %d%%\r\n", stage, p.shown))
		p.drawn, p.frames = true, p.frames+1
		return
	}
	p.clearLineLocked(p.origin)
	p.clearLineLocked(p.origin + 1)
	p.moveLocked(0, p.origin)
	p.writeLocked(stageLine)
	p.moveLocked(0, p.origin+1)
	p.writeLocked(barLine)
	p.moveLocked(0, p.origin+2)
	p.drawn, p.frames = true, p.frames+1
}

func (p *panel) moveLocked(x, y int16) {
	pos := coord{x, y}
	procSetConsoleCursorPosition.Call(uintptr(p.out), uintptr(*(*uint32)(unsafe.Pointer(&pos))))
}

func (p *panel) clearLineLocked(y int16) {
	pos := coord{0, y}
	var written uint32
	procFillConsoleOutputCharacterW.Call(uintptr(p.out), uintptr(' '), uintptr(p.width),
		uintptr(*(*uint32)(unsafe.Pointer(&pos))), uintptr(unsafe.Pointer(&written)))
}

func (p *panel) writeLocked(text string) {
	if !p.live || text == "" {
		return
	}
	units := utf16.Encode([]rune(text))
	if len(units) == 0 {
		return
	}
	var written uint32
	ok, _, _ := procWriteConsoleW.Call(uintptr(p.out), uintptr(unsafe.Pointer(&units[0])),
		uintptr(len(units)), uintptr(unsafe.Pointer(&written)), 0)
	if ok == 0 {
		p.failures++
	}
}

// ---------------------------------------------------------------- 对话框与小工具

func messageBox(title, text string, flags uint32) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)),
		uintptr(flags|mbSetForegnd))
}

func fail(lg *logger, headline, detail string) {
	if lg != nil {
		lg.line("FAILED: %s", oneLine(headline))
		if detail != "" {
			for _, line := range strings.Split(lg.relText(detail), "\n") {
				if strings.TrimSpace(line) != "" {
					lg.line("  %s", line)
				}
			}
		}
	}
	if lg != nil && lg.silent {
		return
	}
	body := headline
	if detail != "" {
		body += "\n\n" + firstLines(detail, 8)
	}
	body += "\n\n详细记录见 " + logName + "（与本程序同目录）。"
	messageBox(appName, body, mbError)
}

func firstLines(text string, max int) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, max)
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
		if len(out) >= max {
			break
		}
	}
	return strings.Join(out, "\n")
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, "\n", " ")), " ")
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		if cwd, err2 := os.Getwd(); err2 == nil {
			return cwd
		}
		return "."
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe)
}

func regularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// ---------------------------------------------------------------- 权限与单实例

const tokenElevation = 20

func isElevated() bool {
	process, _, _ := procGetCurrentProcess.Call()
	var token uintptr
	if ok, _, _ := procOpenProcessToken.Call(process, 0x0008 /*TOKEN_QUERY*/, uintptr(unsafe.Pointer(&token))); ok == 0 {
		return false
	}
	defer procCloseHandle.Call(token)
	var elevation, returned uint32
	ok, _, _ := procGetTokenInformation.Call(token, tokenElevation,
		uintptr(unsafe.Pointer(&elevation)), unsafe.Sizeof(elevation), uintptr(unsafe.Pointer(&returned)))
	return ok != 0 && elevation != 0
}

// relaunchElevated 用 runas 重新拉起自己。返回 nil 表示新进程已交给系统，
// 调用方应立即退出。
func relaunchElevated(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(quoteArgs(args))
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	r, _, callErr := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)), uintptr(unsafe.Pointer(dir)), swShownormal)
	if r <= 32 {
		return fmt.Errorf("提权启动失败（ShellExecute=%d %v）", r, callErr)
	}
	return nil
}

func quoteArgs(args []string) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		if a == "" {
			parts = append(parts, `""`)
			continue
		}
		if strings.ContainsAny(a, " \t") {
			parts = append(parts, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
			continue
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// acquireSingleInstance 用命名互斥体保证同一时刻只有一个实例，避免二次双击
// 撞同一实例的网关端口。
func acquireSingleInstance(name string) (release func(), err error) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(ptr)))
	if handle == 0 {
		return nil, callErr
	}
	const alreadyExists = 183
	if errno, ok := callErr.(syscall.Errno); ok && errno == alreadyExists {
		procCloseHandle.Call(handle)
		return nil, errors.New("已经有一个实例在运行")
	}
	return func() { procCloseHandle.Call(handle) }, nil
}
