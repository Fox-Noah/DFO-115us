// proc.go — 进程归属、结束与端口检查。
//
// 本包会运行的每个程序都住在自己拥有的目录里：客户端及其反外挂镜像在客户端
// 目录下；probe.exe、wireprobe 服务端、便携 Python、PostgreSQL 与 Redis 在
// 服务端目录下。因此归属一律按「文件名 ＋ 镜像路径」双重条件判定——机器上
// 启动清理与常规收尾都只触碰本包路径；包外监听者报告身份，见 ports.go。
package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	th32csSnapProcess       = 0x00000002
	processQueryLimitedInfo = 0x1000
	processTerminate        = 0x0001
	synchronize             = 0x00100000

	pollInterval = 200 * time.Millisecond

	// terminateGrace 是 TerminateProcess 之后留给进程消失的时间：该调用是
	// 异步的，不等一下，紧接着的端口探测还会看到正在退场的进程。
	terminateGrace = 1500
)

type processEntry32 struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	_               uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// liveProcess 是一个进程及其解析出的镜像路径。
type liveProcess struct {
	pid  uint32
	name string
	path string
}

func (proc liveProcess) label() string {
	if proc.name == "" {
		return fmt.Sprintf("PID %d", proc.pid)
	}
	return fmt.Sprintf("%s(%d)", proc.name, proc.pid)
}

// snapshotProcesses 列出所有能读到镜像路径的进程。路径是唯一不会被改名的
// 信号：wireprobe、probe.exe 与便携 Python 都能据此和别处的同名程序区分开。
func snapshotProcesses() []liveProcess {
	snapshot, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snapshot == 0 || snapshot == invalidHandle {
		return nil
	}
	defer procCloseHandle.Call(snapshot)

	var entry processEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var out []liveProcess

	ok, _, _ := procProcess32FirstW.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	for ok != 0 {
		if path, err := processImagePath(entry.ProcessID); err == nil && path != "" {
			out = append(out, liveProcess{
				pid:  entry.ProcessID,
				name: filepath.Base(syscall.UTF16ToString(entry.ExeFile[:])),
				path: path,
			})
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		ok, _, _ = procProcess32NextW.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	}
	return out
}

func processByPID(pid uint32) (liveProcess, bool) {
	for _, proc := range snapshotProcesses() {
		if proc.pid == pid {
			return proc, true
		}
	}
	return liveProcess{}, false
}

// pidAlive 仅按 PID 查活，不读镜像路径。client.log 里宿主写下的 ROOT_PID 就是
// 客户端 pid——它被挂起创建后镜像查询可能暂时失败，快照探测会漏掉它。
func pidAlive(pid uint32) bool {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInfo|synchronize, 0, uintptr(pid))
	if handle == 0 {
		return false
	}
	defer procCloseHandle.Call(handle)
	var code uint32
	ok, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&code)))
	return ok != 0 && code == 259 // STILL_ACTIVE
}

func processImagePath(pid uint32) (string, error) {
	// OpenProcess 收三个参数，pid 是第三个。省掉继承标志会把 pid 挪到
	// bInheritHandle 上，于是打开的是别的进程。
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if handle == 0 {
		return "", errors.New("open process failed")
	}
	defer procCloseHandle.Call(handle)

	return imagePathFromHandle(handle)
}

func imagePathFromHandle(handle uintptr) (string, error) {
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ok, _, _ := procQueryFullProcessImageNameW.Call(handle, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return "", errors.New("query image name failed")
	}
	return syscall.UTF16ToString(buf[:size]), nil
}

// clientProcesses 返回客户端目录下的客户端进程。probe.exe 先挂起创建客户端
// 再恢复它，所以「进程出现」是链路抵达游戏的最早可靠信号。
func clientProcesses(root string) []uint32 {
	var pids []uint32
	for _, proc := range snapshotProcesses() {
		if strings.EqualFold(proc.name, clientExe) && underDir(proc.path, root) {
			pids = append(pids, proc.pid)
		}
	}
	return pids
}

// underDir 判断 path 是否落在 dir 内（大小写不敏感、按分隔符截断）。与
// underPath 不同，它接受相等——客户端二进制本身就躺在客户端目录里。
func underDir(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	x := strings.ToLower(strings.ReplaceAll(filepath.Clean(path), "/", `\`))
	y := strings.TrimRight(strings.ToLower(strings.ReplaceAll(filepath.Clean(dir), "/", `\`)), `\`)
	if x == y {
		return true
	}
	return strings.HasPrefix(x, y+`\`)
}

// underPath 是严格的祖先判定：相等不算通过（probe 的路径门用的就是这个语义）。
func underPath(child, ancestor string) bool {
	if child == "" || ancestor == "" {
		return false
	}
	x := strings.ToLower(strings.ReplaceAll(filepath.Clean(child), "/", `\`))
	y := strings.TrimRight(strings.ToLower(strings.ReplaceAll(filepath.Clean(ancestor), "/", `\`)), `\`)
	return strings.HasPrefix(x, y+`\`)
}

// killRule 按文件名在一个自有目录内匹配进程。
type killRule struct {
	dir    string
	exact  []string
	prefix []string
}

func (rule killRule) matches(proc liveProcess) bool {
	if !underDir(proc.path, rule.dir) {
		return false
	}
	name := strings.ToLower(proc.name)
	for _, want := range rule.exact {
		if name == want {
			return true
		}
	}
	for _, want := range rule.prefix {
		if strings.HasPrefix(name, want) {
			return true
		}
	}
	return false
}

// clientKillRule 匹配客户端目录下的客户端及其加载的反外挂镜像。优雅关闭
// （GUI 的关闭游戏）与强制收尾共用这一归属口径。
func clientKillRule(p paths) killRule {
	return killRule{
		dir: p.clientDir,
		exact: []string{
			"dfo.exe", "cef.exe", "awesomium_process.exe",
			"blackcipher64.aes", "blackcall64.aes", "blackxchg.aes", "ngclient64.aes",
		},
	}
}

// runKillRules 覆盖一局会话会拉起的进程：客户端与它的启动器辅助程序、它加载的
// 反外挂镜像、probe.exe、游戏服务端以及管着它们的 python 驱动。
func runKillRules(p paths) []killRule {
	rules := []killRule{
		clientKillRule(p),
		{dir: p.probeDir, exact: []string{"probe.exe", "probe-rebuilt.exe"}},
		{dir: p.serverBinDir, prefix: []string{"wireprobe"}},
		// 脚本源同步/预扫：以前漏了它，用户中途点「停止」时 pvf-sync 会变成孤儿
		// 继续扫 565 万条（实测残留十几分钟、占满一个核）。按本包 bin 目录核对。
		{dir: p.serverBinDir, exact: []string{"pvf-sync.exe"}},
	}
	if p.storageDriver == "sqlite" {
		rules = append(rules, killRule{dir: p.serverBinDir, exact: []string{"dfolauncher.exe"}})
	}
	// A system/PATH Python is shared with unrelated work. It is never a package
	// owned process; only the bundled interpreter may be collected here.
	if regularFile(p.pythonPortable) {
		rules = append(rules, killRule{
			dir:   filepath.Dir(p.pythonPortable),
			exact: []string{"python.exe", "pythonw.exe"},
		})
	}
	return rules
}

// storageKillRules 覆盖 PostgreSQL 与 Redis：它们先走优雅关闭，只有不肯走的
// 才被强杀。
func storageKillRules(p paths) []killRule {
	if p.storageDriver == "sqlite" {
		return nil
	}
	rules := make([]killRule, 0, 2)
	if underDir(p.pgBin, filepath.Join(p.serverDir, "tools", "pg")) {
		rules = append(rules, killRule{dir: p.pgBin, exact: []string{"postgres.exe", "pg_ctl.exe"}})
	}
	if underDir(p.redisBin, filepath.Join(p.serverDir, "tools", "redis")) {
		rules = append(rules, killRule{dir: p.redisBin, exact: []string{"redis-server.exe"}})
	}
	return rules
}

func allKillRules(p paths) []killRule {
	return append(runKillRules(p), storageKillRules(p)...)
}

// matchingProcesses 返回本包拥有的活动进程，不含调用者自己。
func matchingProcesses(rules []killRule) []liveProcess {
	self := uint32(os.Getpid())
	var out []liveProcess
	for _, proc := range snapshotProcesses() {
		if proc.pid == self {
			continue
		}
		for _, rule := range rules {
			if rule.matches(proc) {
				out = append(out, proc)
				break
			}
		}
	}
	return out
}

// terminateProcesses 结束全部目标并报告幸存者。扫描与结束之间已经消失的进程
// 算成功，不算失败。
func terminateProcesses(targets []liveProcess, lg *logger) (killed []liveProcess, failed []string) {
	for _, target := range targets {
		if err := terminatePID(target); err != nil {
			if _, alive := processByPID(target.pid); alive {
				failed = append(failed, target.label()+"（"+err.Error()+"）")
				lg.line("terminate %s failed: %v", target.label(), err)
				continue
			}
		}
		killed = append(killed, target)
		lg.line("terminated %s (%s)", target.label(), lg.rel(target.path))
	}
	return killed, failed
}

func terminatePID(target liveProcess) error {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInfo|processTerminate|synchronize, 0, uintptr(target.pid))
	if handle == 0 {
		return errors.New("无法打开进程")
	}
	defer procCloseHandle.Call(handle)
	if processHandleExited(handle) {
		return nil
	}
	image, err := imagePathFromHandle(handle)
	if err != nil {
		return err
	}
	if !samePath(image, target.path) {
		return fmt.Errorf("进程镜像已变化，未结束 PID %d: %s", target.pid, image)
	}

	if ok, _, _ := procTerminateProcess.Call(handle, 1); ok == 0 {
		return errors.New("结束进程调用失败")
	}
	if result, _, _ := procWaitForSingleObject.Call(handle, terminateGrace); result != 0 {
		return errors.New("进程未在时限内退出")
	}
	return nil
}

func processLabel(procs []liveProcess) string {
	parts := make([]string, 0, len(procs))
	for _, proc := range procs {
		parts = append(parts, proc.label())
	}
	return strings.Join(parts, "、")
}

// ---------------------------------------------------------------- 端口

// portHolders 包含 IPv4/IPv6 TCP 监听者并按 PID 去重；严格错误处理见 portListeners。
func portHolders(port int) []uint32 {
	owners, err := portListeners([]int{port})
	if err != nil {
		return nil
	}
	pids := make([]uint32, 0, len(owners))
	for pid := range owners {
		pids = append(pids, pid)
	}
	return pids
}

func portBusy(port int) bool {
	owners, err := portListeners([]int{port})
	return err != nil || len(owners) > 0
}

func busyPorts(ports []int) []int {
	var busy []int
	for _, port := range ports {
		if portBusy(port) {
			busy = append(busy, port)
		}
	}
	return busy
}

// waitPortsClosed 轮询到所有端口释放，返回仍被占用的那些。不设时间上限——
// 真实的结束信号是「存活的本包占用者」：只要还有本包进程占着就等它释放
// （进程已结束时 socket 必然随之释放）；只剩包外持有者时等下去没有出路，
// 直接把占用清单交给调用方处理。ownedDirs 是本包目录，用它判定占用者归属。
func waitPortsClosed(ports []int, ownedDirs ...string) []int {
	for {
		busy := busyPorts(ports)
		if len(busy) == 0 {
			return busy
		}
		owners, err := portListeners(busy)
		if err != nil {
			return busy
		}
		ownedAlive, anyAlive := false, false
		for pid := range owners {
			proc, found := processByPID(pid)
			if !found {
				continue // 已死，socket 随之释放，交给下一轮端口表确认
			}
			anyAlive = true
			owned := false
			for _, dir := range ownedDirs {
				if underDir(proc.path, dir) {
					owned = true
					break
				}
			}
			ownedAlive = ownedAlive || owned
		}
		if ownedAlive {
			time.Sleep(pollInterval)
			continue
		}
		if !anyAlive {
			// 持有者都死了但端口表还报占用：多等一拍让 socket 收尾，避免误报。
			time.Sleep(pollInterval)
		}
		return busyPorts(ports)
	}
}

// describePorts 渲染成「25438：空闲」或「25438：已占用 postgres.exe(1234)」。
func describePorts(ports []int) []string {
	lines := make([]string, 0, len(ports))
	owners, err := portListeners(ports)
	if err != nil {
		for _, port := range ports {
			lines = append(lines, fmt.Sprintf("%d：无法核对监听者 (%v)", port, err))
		}
		return lines
	}

	for _, port := range ports {
		var pids []uint32
		for pid, held := range owners {
			for _, heldPort := range held {
				if heldPort == port {
					pids = append(pids, pid)
				}
			}
		}
		if len(pids) == 0 {
			lines = append(lines, strconv.Itoa(port)+"：空闲")
			continue
		}
		var holders []liveProcess
		for _, pid := range pids {
			if proc, ok := processByPID(pid); ok {
				holders = append(holders, proc)
				continue
			}
			holders = append(holders, liveProcess{pid: pid})
		}
		lines = append(lines, strconv.Itoa(port)+"：已占用 "+processLabel(holders))
	}
	return lines
}

func portList(ports []int) string {
	parts := make([]string, 0, len(ports))
	for _, port := range ports {
		parts = append(parts, strconv.Itoa(port))
	}
	return strings.Join(parts, " / ")
}

// reachable 判断是否有东西接受回环连接，是启动过程中最便宜的就绪探测。
func reachable(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// ---------------------------------------------------------------- 小工具

func captureCommand(name string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

func newestEntry(dir string, match func(string) bool) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best, bestTime := "", time.Time{}
	for _, entry := range entries {
		if entry.IsDir() || !match(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(bestTime) {
			best, bestTime = filepath.Join(dir, entry.Name()), info.ModTime()
		}
	}
	return best
}
