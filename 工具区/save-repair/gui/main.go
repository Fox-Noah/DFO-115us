// Thin Windows GUI. Save operations execute the adjacent editable Python source.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var ole = syscall.NewLazyDLL("ole32.dll")
var create = user.NewProc("CreateWindowExW")
var send = user.NewProc("SendMessageW")
var post = user.NewProc("PostMessageW")
var setText = user.NewProc("SetWindowTextW")
var getText = user.NewProc("GetWindowTextW")
var enable = user.NewProc("EnableWindow")
var move = user.NewProc("MoveWindow")
var app *application

const wmApp = 0x8001

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }
type message struct {
	Hwnd           uintptr
	Msg            uint32
	Wparam, Lparam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type browseInfo struct {
	Owner, Root     uintptr
	Display, Title  *uint16
	Flags           uint32
	Callback, Param uintptr
	Image           int32
}
type backup struct {
	ID string `json:"id"`
}
type event struct {
	Event, Phase, Message, Status string
	Backups                       []backup
	Report                        string `json:"report_path"`
	Warnings                      []string
	Exit                          int
	Operation                     string
	Line                          string
}
type application struct {
	hwnd, root, rootLabel, browse, backupLabel, correct, restore, log, status, note, font uintptr
	codeRoot                                                                              string
	copy                                                                                  map[string]any
	busy                                                                                  atomic.Bool
	events                                                                                chan event
	backups                                                                               []backup
}

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func str(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }
func (a *application) text(key string) string {
	v := a.copy
	parts := strings.Split(key, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := v[p].(map[string]any)
		if !ok {
			return key
		}
		v = next
	}
	if s, ok := v[parts[len(parts)-1]].(string); ok {
		return s
	}
	return key
}
func put(hwnd uintptr, s string) { setText.Call(hwnd, str(wide(s))) }
func read(hwnd uintptr) string {
	b := make([]uint16, 32768)
	getText.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func (a *application) append(s string) {
	if s == "" {
		return
	}
	send.Call(a.log, 0xB1, ^uintptr(0), ^uintptr(0))
	send.Call(a.log, 0xC2, 0, str(wide(s+"\r\n")))
}
func (a *application) push(e event) { a.events <- e; post.Call(a.hwnd, wmApp, 0, 0) }
func (a *application) control(class, text string, style uint32, id int) uintptr {
	h, _, _ := create.Call(0, str(wide(class)), str(wide(text)), uintptr(style|0x50000000), 0, 0, 10, 10, a.hwnd, uintptr(id), 0, 0)
	send.Call(h, 0x30, a.font, 1)
	return h
}
func (a *application) layout() {
	var r rect
	user.NewProc("GetClientRect").Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := r.Right, r.Bottom
	place := func(handle uintptr, x, y, cw, ch int32) {
		move.Call(handle, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 1)
	}
	place(a.rootLabel, 20, 18, 90, 24)
	place(a.root, 112, 14, w-244, 28)
	place(a.browse, w-120, 13, 100, 30)
	place(a.backupLabel, 20, 64, w-40, 24)
	place(a.correct, 20, 106, 190, 38)
	place(a.restore, 224, 106, 170, 38)
	place(a.log, 20, 160, w-40, h-224)
	place(a.status, 20, h-56, w-40, 23)
	place(a.note, 20, h-29, w-40, 22)
}
func (a *application) lock(yes bool) {
	v := uintptr(1)
	if yes {
		v = 0
	}
	for _, h := range []uintptr{a.root, a.browse, a.correct, a.restore} {
		enable.Call(h, v)
	}
}
func (a *application) run(operation string) {
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	root := strings.TrimSpace(read(a.root))
	a.lock(true)
	go func() {
		args := []string{"-X", "utf8", "-B", filepath.Join(a.codeRoot, "upgrade.py"), operation, "--root", root}
		command := exec.Command(filepath.Join(root, "Server", "tools", "python", "python.exe"), args...)
		command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		stdout, err := command.StdoutPipe()
		if err != nil {
			a.push(event{Event: "error", Message: err.Error()})
			a.push(event{Event: "done", Exit: 1, Operation: operation})
			return
		}
		command.Stderr = command.Stdout
		if err = command.Start(); err != nil {
			a.push(event{Event: "error", Message: err.Error()})
			a.push(event{Event: "done", Exit: 1, Operation: operation})
			return
		}
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 65536), 8*1024*1024)
		for scanner.Scan() {
			var e event
			if json.Unmarshal(scanner.Bytes(), &e) != nil {
				e = event{Event: "line", Line: scanner.Text()}
			}
			a.push(e)
		}
		scanErr := scanner.Err()
		err = command.Wait()
		code := 0
		if err != nil {
			code = 1
		}
		if scanErr != nil {
			a.push(event{Event: "error", Message: scanErr.Error()})
			code = 1
		}
		a.push(event{Event: "done", Exit: code, Operation: operation})
	}()
}
func (a *application) consume() {
	for {
		select {
		case e := <-a.events:
			switch e.Event {
			case "progress":
				s := a.text("status." + e.Phase)
				put(a.status, s)
				a.append(s)
			case "line":
				a.append(e.Line)
			case "error":
				put(a.status, e.Message)
				a.append(e.Message)
			case "backups":
				a.backups = e.Backups
				key := "backup_empty"
				if len(a.backups) > 0 {
					key = "backup_available"
				}
				put(a.backupLabel, a.text(key))
			case "result":
				key := "messages.upgrade_failed"
				if e.Status == "updated" || e.Status == "verified" {
					key = "messages.upgrade_success"
					if len(e.Warnings) > 0 {
						key = "messages.upgrade_partial_success"
					}
				} else if e.Status == "not_applied" {
					key = "messages.upgrade_not_applied"
				} else if e.Status == "restored" {
					key = "messages.restore_success"
				}
				s := a.text(key)
				put(a.status, s)
				a.append(s)
				if e.Report != "" {
					a.append(a.text("report_label") + "：" + e.Report)
				}
				for _, w := range e.Warnings {
					a.append(a.text("warnings_label") + "：" + w)
				}
			case "done":
				a.busy.Store(false)
				a.lock(false)
				if e.Operation != "list" {
					a.run("list")
				}
			}
		default:
			return
		}
	}
}
func (a *application) browseRoot() {
	var display [260]uint16
	b := browseInfo{Owner: a.hwnd, Display: &display[0], Title: wide(a.text("game_directory_label")), Flags: 0x41}
	pidl, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&b)))
	if pidl == 0 {
		return
	}
	defer ole.NewProc("CoTaskMemFree").Call(pidl)
	var path [32768]uint16
	if ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&path[0]))); ok != 0 {
		put(a.root, syscall.UTF16ToString(path[:]))
		a.run("list")
	}
}
func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := app
	if a == nil {
		v, _, _ := user.NewProc("DefWindowProcW").Call(hwnd, msg, wp, lp)
		return v
	}
	switch msg {
	case 5:
		if a.log != 0 {
			a.layout()
		}
		return 0
	case 0x24: // minimum track size
		values := (*[10]int32)(unsafe.Pointer(lp))
		values[6] = 660
		values[7] = 420
		return 0
	case 0x111:
		switch int(wp & 0xffff) {
		case 1:
			a.browseRoot()
		case 3:
			a.run("correct")
		case 4:
			a.run("restore")
		}
		return 0
	case wmApp:
		a.consume()
		return 0
	case 0x10:
		if a.busy.Load() {
			put(a.status, a.text("messages.close_during_operation"))
			return 0
		}
		user.NewProc("DestroyWindow").Call(hwnd)
		return 0
	case 2:
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	v, _, _ := user.NewProc("DefWindowProcW").Call(hwnd, msg, wp, lp)
	return v
}
func main() {
	runtime.LockOSThread()
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	user.NewProc("SetProcessDPIAware").Call()
	exe, err := os.Executable()
	if err != nil {
		return
	}
	root := filepath.Dir(exe)
	a := &application{codeRoot: filepath.Join(root, "工具区", "save-repair"), events: make(chan event, 256)}
	raw, err := os.ReadFile(filepath.Join(a.codeRoot, "ui-copy.json"))
	if err == nil {
		err = json.Unmarshal(raw, &a.copy)
	}
	if err != nil {
		user.NewProc("MessageBoxW").Call(0, str(wide(fmt.Sprint(err))), str(wide("存档升级工具")), 0x10)
		return
	}
	app = a
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	wc := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Proc: syscall.NewCallback(wndProc), Instance: instance, Cursor: cursor, Background: 6, Name: wide("DNF115SaveUpgrade")}
	if registered, _, _ := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); registered == 0 {
		return
	}
	a.hwnd, _, _ = create.Call(0, str(wc.Name), str(wide(a.text("title"))), 0x00CF0000, 0x80000000, 0x80000000, 880, 620, 0, 0, instance, 0)
	if a.hwnd == 0 {
		return
	}
	height := int32(-18)
	a.font, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(height), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, str(wide("Microsoft YaHei UI")))
	defer gdi.NewProc("DeleteObject").Call(a.font)
	a.rootLabel = a.control("STATIC", a.text("game_directory_label"), 0, 0)
	a.root = a.control("EDIT", root, 0x00810080, 0)
	a.browse = a.control("BUTTON", a.text("browse"), 0x00010000, 1)
	a.backupLabel = a.control("STATIC", a.text("backup_empty"), 0, 0)
	a.correct = a.control("BUTTON", a.text("upgrade_button"), 0x00010001, 3)
	a.restore = a.control("BUTTON", a.text("restore_button"), 0x00010000, 4)
	a.log = a.control("EDIT", "", 0x00B008C4, 0)
	a.status = a.control("STATIC", a.text("status.ready"), 0, 0)
	a.note = a.control("STATIC", a.text("source_note"), 0, 0)
	a.layout()
	user.NewProc("ShowWindow").Call(a.hwnd, 1)
	user.NewProc("UpdateWindow").Call(a.hwnd)
	a.run("list")
	var m message
	for {
		result, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		if handled, _, _ := user.NewProc("IsDialogMessageW").Call(a.hwnd, uintptr(unsafe.Pointer(&m))); handled != 0 {
			continue
		}
		user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
}
