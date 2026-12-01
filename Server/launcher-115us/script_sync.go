package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// script_sync.go — 「开始游戏」冷启动链中的脚本源增量同步。
//
// 客户端根 script/ 目录是脚本的实际源头（由 pvf-sync.exe unpack-script 全量
// 导出生成，附 .pvf-sync/manifest.tsv 基线清单）；每次冷启动在拉起服务端之前
// 调用 pvf-sync.exe sync-script，把源目录的增量变更重编译回 Script.pvf 供
// 客户端读取。服务端消费的内层 PVF 由 dfolauncher 按其四态门控（客户端三件套
// 指纹）在本次启动中自动重建，因此同一次同步对客户端与服务端同时生效。
//
// 边界（与项目裁定一致）：
//   - 功能未部署（缺工具 / 缺源目录 / 缺基线清单）时静默跳过，不阻断启动；
//   - 功能已部署但同步失败时返回错误，调用方展示原因并拒绝启动——绝不在
//     脚本存在编译错误时用旧数据悄悄继续；
//   - 仅在冷启动链执行；服务端已在运行的二次「开始游戏」不触碰 Script.pvf，
//     避免客户端与服务端读到不同版本的数据。

type scriptSyncResult struct {
	Skipped  bool
	Noop     bool
	Rebuilt  bool
	Scanned  int
	Modified int
	Added    int
	Touched  int
	Missing  int
	Elapsed  time.Duration
}

func scriptSyncToolPath(p paths) string {
	return filepath.Join(p.serverDir, "server", "work", "dfo-lan", "bin", "pvf-sync.exe")
}

// 后台预扫的单一句柄（见 prefetchScriptSync/stopPrefetchScriptSync）。
var (
	prefetchMu   sync.Mutex
	prefetchCmd  *exec.Cmd
	prefetchDone chan struct{}
)

func scriptSyncSourceDir(p paths) string {
	return filepath.Join(p.clientDir, "script")
}

// scriptSyncPercent 把重建百分比映射进清理与拉起服务端之间的进度段。
func scriptSyncPercent(percent int) int {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return pctCleanEnd + 1 + percent*(pctStore-pctCleanEnd-2)/100
}

// runScriptSync 执行一次增量同步；stdout 的 NDJSON 事件用于进度回报。
// 返回的 error 只在"已部署但同步失败"时非空；未部署时返回 Skipped 结果。
func runScriptSync(p paths, lg *logger, pr progressReporter) (scriptSyncResult, error) {
	var res scriptSyncResult
	tool := scriptSyncToolPath(p)
	sourceDir := scriptSyncSourceDir(p)
	manifest := filepath.Join(sourceDir, ".pvf-sync", "manifest.tsv")
	pvfPath := filepath.Join(p.clientDir, "Script.pvf")

	if !regularFile(tool) {
		res.Skipped = true
		lg.line("script sync: 工具未部署，跳过（%s）", lg.rel(tool))
		return res, nil
	}
	if !regularFile(manifest) {
		res.Skipped = true
		lg.line("script sync: 源目录未初始化，跳过（缺 %s）", lg.rel(manifest))
		return res, nil
	}
	if !regularFile(pvfPath) {
		res.Skipped = true
		lg.line("script sync: 缺少 %s，跳过", lg.rel(pvfPath))
		return res, nil
	}

	pr.Stage("正在校验脚本源变更")
	pr.Set(pctCleanEnd)
	pr.Detail("正在扫描源目录…")

	// 正式同步独占：先结束后台预扫，避免两个 sync-script 同时遍历 565 万条目。
	stopPrefetchScriptSync(lg)

	// 不设同步执行时限：冷扫实测 1–4 分钟，计时器只会把正常推进的校验掐死。
	cmd := exec.CommandContext(context.Background(), tool, "sync-script", sourceDir)
	cmd.Dir = p.clientDir
	cmd.Env = append(os.Environ(), "PVF_PATH="+pvfPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return res, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	lg.line("run pvf-sync sync-script %s", lg.rel(sourceDir))

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return res, err
	}

	res, complete, syncErr, scanErr := consumeScriptSyncEvents(stdout, pr)
	waitErr := cmd.Wait()
	res.Elapsed = time.Since(start)

	// 把 pvf-sync 的诊断行（[sync] 开头：走了增量还是退回全量、扫描多少、重建多少）
	// 转进启动日志。以前这些只在失败时作为错误尾部出现，成功路径完全看不到，
	// 于是「增量到底有没有生效」只能靠猜。
	for _, line := range strings.Split(stderr.String(), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[sync]") {
			lg.line("script sync: %s", line)
		}
	}

	if waitErr != nil {
		msg := syncErr
		if msg == "" && scanErr != nil {
			msg = scanErr.Error()
		}
		if msg == "" {
			tail := strings.TrimSpace(stderr.String())
			if lines := strings.Split(tail, "\n"); len(lines) > 4 {
				tail = strings.Join(lines[len(lines)-4:], "\n")
			}
			msg = tail
		}
		if msg == "" {
			msg = waitErr.Error()
		}
		lg.line("script sync: 失败：%s", strings.ReplaceAll(msg, "\n", " | "))
		return res, fmt.Errorf("脚本源同步失败：%s", msg)
	}
	if scanErr != nil {
		return res, fmt.Errorf("脚本源同步读取中断：%s", scanErr.Error())
	}
	if !complete {
		return res, fmt.Errorf("脚本源同步未返回完成结果")
	}
	lg.line("script sync: scanned=%d modified=%d added=%d touched=%d missing=%d noop=%v rebuilt=%v elapsed=%s",
		res.Scanned, res.Modified, res.Added, res.Touched, res.Missing, res.Noop, res.Rebuilt, res.Elapsed.Round(time.Millisecond))
	return res, nil
}

// prefetchScriptSync 在图形界面打开、服务端未就绪时后台跑一次只读预扫
// （sync-script --plan 不写 PVF，也不改清单，只更新同步报告）。它把 560 万条
// 目的源目录元数据与清单读进系统缓存；用户点「开始游戏」时的正式同步因此走
// 热缓存，冷扫的几分钟可缩到约一分钟。预扫结果不作数，正式链照常完整校验。
//
// 并发约束（2026-10-17）：预扫与正式同步都是遍历 565 万条目、峰值 4 GB 内存的
// 重活。两者同时跑会各占数 GB、互相抢盘，实测扫描到 550 万条后再无进展（两个
// 进程合计 10 GB 常驻）。因此这里只保留一个句柄，正式同步开始前强制结束它。
func prefetchScriptSync(p paths, lg *logger) {
	tool := scriptSyncToolPath(p)
	sourceDir := scriptSyncSourceDir(p)
	manifest := filepath.Join(sourceDir, ".pvf-sync", "manifest.tsv")
	pvfPath := filepath.Join(p.clientDir, clientPvf)
	if !regularFile(tool) || !regularFile(manifest) || !regularFile(pvfPath) {
		return
	}
	prefetchMu.Lock()
	if prefetchCmd != nil {
		prefetchMu.Unlock()
		lg.line("script sync prefetch: already running (pid %d), skip duplicate", prefetchCmd.Process.Pid)
		return
	}
	cmd := exec.Command(tool, "sync-script", sourceDir, "--plan")
	cmd.Dir = p.clientDir
	cmd.Env = append(os.Environ(), "PVF_PATH="+pvfPath)
	// 低优先级 + 无窗口：用户可能马上点「开始游戏」，预扫不能拖慢正式同步。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | 0x00004000}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		prefetchMu.Unlock()
		return
	}
	done := make(chan struct{})
	prefetchCmd, prefetchDone = cmd, done
	prefetchMu.Unlock()
	lg.line("script sync prefetch: started (pid %d)", cmd.Process.Pid)
	go func() {
		_ = cmd.Wait()
		prefetchMu.Lock()
		if prefetchCmd == cmd {
			prefetchCmd, prefetchDone = nil, nil
		}
		prefetchMu.Unlock()
		close(done)
	}()
}

// stopPrefetchScriptSync 结束后台预扫并等它真正退出。
//
// 正式同步开始前必须调用：两个 sync-script 并发扫描同一棵树只会互相拖慢到分钟级。
// 停止链（关面板 / 退出 / 停止环境）也调用它，避免 pvf-sync 变成没人收的孤儿进程
// —— 2026-10-17 实测启动器退出后仍有两个预扫进程在后台跑了半小时。
func stopPrefetchScriptSync(lg *logger) {
	prefetchMu.Lock()
	cmd, done := prefetchCmd, prefetchDone
	prefetchCmd, prefetchDone = nil, nil
	prefetchMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	if done != nil {
		<-done
	}
	if lg != nil {
		lg.line("script sync prefetch: stopped (pid %d)", cmd.Process.Pid)
	}
}

// consumeScriptSyncEvents 消费 sync-script 的 NDJSON 事件流（供测试直接注入）。
// 返回：累计结果、是否见到 complete、error 事件的消息、读取错误。
func consumeScriptSyncEvents(r io.Reader, pr progressReporter) (scriptSyncResult, bool, string, error) {
	var res scriptSyncResult
	var syncErr string
	var complete bool
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var ev struct {
			Kind     string  `json:"kind"`
			Stage    string  `json:"stage"`
			Message  string  `json:"message"`
			Files    float64 `json:"files"`
			Percent  float64 `json:"percent"`
			Scanned  float64 `json:"scanned"`
			Modified float64 `json:"modified"`
			Added    float64 `json:"added"`
			Touched  float64 `json:"touched"`
			Missing  float64 `json:"missing"`
			Noop     bool    `json:"noop"`
			Rebuilt  bool    `json:"rebuilt"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		switch ev.Kind {
		case "progress":
			switch ev.Stage {
			case "scan":
				if pr != nil {
					pr.Detail(fmt.Sprintf("正在扫描源目录：已检查 %d 个文件…", int64(ev.Files)))
				}
			case "rebuild":
				if pr != nil {
					pr.Stage(fmt.Sprintf("正在重建 Script.pvf（%d%%）", int(ev.Percent)))
					pr.Set(scriptSyncPercent(int(ev.Percent)))
				}
			case "verify":
				if pr != nil {
					pr.Stage("正在校验重建结果")
					pr.Set(scriptSyncPercent(100))
				}
			}
		case "scan_done":
			res.Scanned = int(ev.Scanned)
			res.Modified = int(ev.Modified)
			res.Added = int(ev.Added)
			res.Touched = int(ev.Touched)
			res.Missing = int(ev.Missing)
			if pr != nil {
				pr.Detail(fmt.Sprintf("扫描完成：修改 %d、新增 %d、触达 %d、缺失 %d",
					res.Modified, res.Added, res.Touched, res.Missing))
			}
		case "complete":
			complete = true
			res.Noop = ev.Noop
			res.Rebuilt = ev.Rebuilt
			if ev.Scanned > 0 {
				res.Scanned = int(ev.Scanned)
			}
		case "error":
			syncErr = ev.Message
		}
	}
	return res, complete, syncErr, scanner.Err()
}
