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
	"syscall"
)

type dataRefreshResult struct {
	Mode       string `json:"mode"`
	Message    string `json:"message"`
	Generation string `json:"generation"`
	Registered int    `json:"registered"`
	Changed    int    `json:"changed"`
	Removed    int    `json:"removed"`
	Reused     int    `json:"reused"`
	Parsed     int    `json:"parsed"`
}

func serverDataRefreshCommand(p paths, cfg config) ([]string, error) {
	prefix := p.pythonPrefix()
	script := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "scripts", "refresh_server_data.py")
	if len(prefix) == 0 {
		return nil, fmt.Errorf("找不到可用的 Python 解释器")
	}
	if !regularFile(script) {
		return nil, fmt.Errorf("缺少 PVF 刷新入口：%s", script)
	}
	if cfg.serverBinary == "" {
		return nil, fmt.Errorf("launcher.local.json 未指定 server_binary")
	}
	binary := absFrom(filepath.Join(p.serverDir, "server"), cfg.serverBinary)
	if !underDir(binary, p.serverDir) || !regularFile(binary) {
		return nil, fmt.Errorf("服务端程序不属于本包或不存在：%s", binary)
	}
	return append(append([]string{}, prefix...), script, "--storage-config", p.storageCfg, "--client-dir", p.clientDir, "--server-binary", binary), nil
}

// The script calls the current runtime's PVF consumer. Success requires a
// complete receipt and successful process exit; generated JSON is not a refresh.
func readServerDataRefresh(reader io.Reader, progress func(string), lg *logger) (dataRefreshResult, error) {
	var result dataRefreshResult
	var complete bool
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		lg.line("refresh: %s", line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var message struct {
			Kind   string            `json:"kind"`
			Stage  string            `json:"stage"`
			Error  string            `json:"error"`
			Result dataRefreshResult `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			return result, fmt.Errorf("刷新入口返回无效结果：%w", err)
		}
		switch message.Kind {
		case "progress":
			if progress != nil {
				progress(message.Stage)
			}
		case "error":
			return result, fmt.Errorf("%s", message.Error)
		case "complete":
			result, complete = message.Result, true
		}
	}
	if err := scanner.Err(); err != nil {
		return result, fmt.Errorf("读取刷新结果失败：%w", err)
	}
	if !complete {
		return result, fmt.Errorf("服务器更新未返回完成结果")
	}
	return result, nil
}

func requestServerDataRefresh(p paths, cfg config, progress func(string), lg *logger) (dataRefreshResult, error) {
	argv, err := serverDataRefreshCommand(p, cfg)
	if err != nil {
		return dataRefreshResult{}, err
	}
	// 不设执行时限：数据刷新是批处理，计时器只会把正常推进的工作掐死。
	// cancel 只用于自身出错时停掉子进程，不是计时器。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = p.serverDir
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1", "PYTHONUNBUFFERED=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return dataRefreshResult{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	lg.line("run refresh_server_data.py %s", lg.relArgs(argv[1:]))
	if err := cmd.Start(); err != nil {
		return dataRefreshResult{}, err
	}
	result, receiptErr := readServerDataRefresh(stdout, progress, lg)
	if receiptErr != nil {
		cancel()
	}
	exitErr := cmd.Wait()
	if receiptErr != nil {
		return result, receiptErr
	}
	if exitErr != nil {
		return result, fmt.Errorf("服务器数据刷新失败：%w\n%s", exitErr, strings.TrimSpace(stderr.String()))
	}
	return result, nil
}

func (a *app) refreshDataAction() {
	a.mu.Lock()
	busy, overlay, srv := a.busy, a.overlay, a.srv
	a.mu.Unlock()
	if busy != opNone || overlay != nil || srv != srvRunning {
		return
	}
	go a.opRefreshData()
}

func (a *app) opRefreshData() {
	if !a.beginOp(opRefreshData, srvRunning, false, cliNone, false) {
		return
	}
	defer a.endOp(opRefreshData)
	a.setStage("正在更新服务器数据")
	result, err := requestServerDataRefresh(a.p, a.cfg, a.setDetail, a.lg)
	if err != nil {
		a.showOpError("服务器数据更新未完成", err.Error())
		a.refreshServerState()
		return
	}
	if !serverReady(a.p, a.cfg) {
		a.showOpError("服务器数据更新未完成", "刷新返回后，本包网关未就绪")
		a.refreshServerState()
		return
	}
	a.setServerState(srvRunning)
	a.lg.line("server data refreshed: mode=%s generation=%s registered=%d changed=%d removed=%d reused=%d parsed=%d", result.Mode, result.Generation, result.Registered, result.Changed, result.Removed, result.Reused, result.Parsed)
	message := result.Message
	if message == "" {
		message = fmt.Sprintf("装备数据更新完成：变更 %d，移除 %d，沿用 %d", result.Changed, result.Removed, result.Reused)
	}
	a.setNote(message, false)
}
