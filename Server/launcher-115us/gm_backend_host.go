package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The GM backend is a hidden local HTTP service owned by the launcher core.
// The Flutter UI never sees its port or token; all calls go through stdio.
//
// 后台首次启动要读 PVF 物品目录（约一分钟），所以拉起动作一律异步：
// 状态机 phase 走 "" -> "starting" -> "ready"/"error"，由 state 推送，
// 前端等状态而不是阻塞一次 stdio 调用。
type gmHost struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	endpoint   string
	token      string
	starting   bool
	phase      string
	message    string
	generation uint64 // 每次启动/停止自增，防止已取消的启动 goroutine 复活后台
}

// setPhase 更新 GM 后台状态；状态变化立刻推送，前端据此显示进度文案。
func (c *coreServer) gmPhaseUpdate(phase, message string) {
	c.gm.mu.Lock()
	changed := c.gm.phase != phase || c.gm.message != message
	c.gm.phase, c.gm.message = phase, message
	c.gm.mu.Unlock()
	if changed {
		c.publishState()
	}
}

func (c *coreServer) gmPhaseNow() (string, string) {
	c.gm.mu.Lock()
	defer c.gm.mu.Unlock()
	phase, message := c.gm.phase, c.gm.message
	if phase == "" {
		phase = "idle"
	}
	return phase, message
}

// gmGenerationActive 判断一次后台启动是否仍是当前意图。
func (c *coreServer) gmGenerationActive(gen uint64) bool {
	c.gm.mu.Lock()
	defer c.gm.mu.Unlock()
	return c.gm.generation == gen
}

var gmReadyPattern = regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+/#([a-f0-9]{32})`)
var gmSecretPattern = regexp.MustCompile(`(?i)(token[=: ]+|#)[a-f0-9]{16,}`)

func (c *coreServer) gmBackendPath() string {
	dir := filepath.Join(c.p.exeDir, "DNF_Start_UI")
	// 正常部署写 gmtool-backend.exe；若上次后台还在运行导致文件被占用，
	// build.cmd 会写 .next 替身。核心优先用它，随后退出清理会收掉旧后台。
	next := filepath.Join(dir, "gmtool-backend.next.exe")
	if regularFile(next) {
		return next
	}
	return filepath.Join(dir, "gmtool-backend.exe")
}

func gmRedact(line string) string {
	return gmSecretPattern.ReplaceAllString(line, "$1[已隐藏]")
}

func gmValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(v)
	}
}

// gmStart 只做快速前置检查并异步拉起后台，绝不阻塞 dispatch。
// 首次启动要读 PVF 物品目录（约一分钟），阻塞会让启动器所有请求排队。
func (c *coreServer) gmStart() (map[string]any, error) {
	c.mu.Lock()
	role := c.role
	c.mu.Unlock()
	if role != lanRoleHost {
		return nil, errors.New("GM 工具只能在主机上使用。")
	}
	c.gm.mu.Lock()
	if c.gm.phase == "ready" && c.gm.endpoint != "" && c.gm.cmd != nil && c.gm.cmd.ProcessState == nil {
		c.gm.mu.Unlock()
		return map[string]any{"ready": true, "starting": false, "phase": "ready"}, nil
	}
	if c.gm.starting {
		c.gm.mu.Unlock()
		return map[string]any{"ready": false, "starting": true, "phase": "starting"}, nil
	}
	c.gm.mu.Unlock()
	// 上次异常退出可能留下未被当前核心记下的后台，启动前先按镜像路径清掉。
	c.stopStaleGMBackends()
	// 服务没起就绝不拉 GM 后台：那会拿不到在线桥，8 秒后 log.Fatal，
	// 前端只看到「正在启动 GM」→「后台尚未就绪」。先开服，再连 GM。
	c.mu.Lock()
	serviceReady := c.serviceReady
	c.mu.Unlock()
	if !serviceReady {
		return nil, errors.New("游戏服务未启动：请先点左下角「启动服务」，服务就绪后 GM 会自动连接。")
	}
	c.gm.mu.Lock()
	// 上一轮可能失败或被判定失联：先清掉残留进程和地址，避免复用到死连接。
	// generation 让仍在启动中的旧 goroutine 自动作废，不能晚到复活后台。
	stale := c.gm.cmd
	c.gm.generation++
	gen := c.gm.generation
	c.gm.cmd = nil
	c.gm.endpoint = ""
	c.gm.token = ""
	c.gm.starting = true
	c.gm.mu.Unlock()
	if stale != nil && stale.Process != nil {
		_ = stale.Process.Kill()
	}

	reject := func(message string) (map[string]any, error) {
		c.gm.mu.Lock()
		c.gm.starting = false
		c.gm.mu.Unlock()
		c.gmPhaseUpdate("error", message)
		return nil, errors.New(message)
	}

	backend := c.gmBackendPath()
	if !regularFile(backend) {
		return reject("未找到 GM 后台，请重新部署启动器。")
	}
	if !regularFile(c.p.storageCfg) {
		return reject("未找到本机存档配置，请先进入游戏创建角色。")
	}
	if c.cfg.storageDriver != "sqlite" || c.cfg.sqlitePath == "" {
		return reject("GM 工具只管理本地 SQLite 存档。")
	}
	if !regularFile(c.cfg.sqlitePath) {
		return reject("未找到已有存档，请先进入游戏创建角色。")
	}
	clientPVF := filepath.Join(c.p.clientDir, "Script.pvf")
	if !regularFile(clientPVF) {
		return reject("未找到客户端 Script.pvf，无法装载 GM 物品目录。")
	}

	args := []string{
		"-root", c.p.serverDir,
		"-client-pvf", clientPVF,
		"-image-packs", filepath.Join(c.p.clientDir, "ImagePacks2"),
		"-expected-database", c.cfg.sqlitePath,
		"-open=false",
	}
	c.gmPhaseUpdate("starting", "正在准备 GM 数据，首次读取物品目录约一分钟…")
	c.lg.line("gm backend starting: %s", backend)
	go c.gmBoot(backend, args, gen)
	return map[string]any{"ready": false, "starting": true, "phase": "starting"}, nil
}

// gmBoot 拉起 GM 后台并等它打印带 token 的本地地址。
// 全程只更新状态、不占用 dispatch；失败时把最后一行日志（脱敏）作为原因上报。
// gen 与 gmHost.generation 绑定：启动器关闭/重启后台时旧 goroutine 立刻失效，
// 不能再把自己的进程挂回新状态，也不能覆盖新状态。
func (c *coreServer) gmBoot(backend string, args []string, gen uint64) {
	var cmd *exec.Cmd
	fail := func(message string) {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		if !c.gmGenerationActive(gen) {
			return
		}
		c.gm.mu.Lock()
		c.gm.starting = false
		c.gm.cmd = nil
		c.gm.endpoint = ""
		c.gm.token = ""
		c.gm.mu.Unlock()
		c.gmPhaseUpdate("error", message)
		c.lg.line("gm backend failed: %s", message)
	}
	progress := func(message string) {
		if c.gmGenerationActive(gen) {
			c.gmPhaseUpdate("starting", message)
		}
	}

	cmd = exec.Command(backend, args...)
	cmd.Dir = c.p.serverDir
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	cmd.Stdout = io.Discard
	env := make([]string, 0, len(os.Environ()))
	for _, item := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(item), "DFO_") {
			continue
		}
		env = append(env, item)
	}
	cmd.Env = env
	stderr, err := cmd.StderrPipe()
	if err != nil {
		fail("无法读取 GM 后台日志。")
		return
	}
	if err := cmd.Start(); err != nil {
		fail("启动 GM 后台失败：" + err.Error())
		return
	}
	// 关键：进程一拉起就登记，不等 ready！以前只在就绪后写 c.gm.cmd，
	// 启动途中关闭启动器时 gmStop 看不到进程，后台就变成孤儿。
	c.gm.mu.Lock()
	active := c.gm.generation == gen
	if active {
		c.gm.cmd = cmd
	}
	c.gm.mu.Unlock()
	if !active {
		_ = cmd.Process.Kill()
		return
	}

	type readyResult struct {
		_match []string
		err    error
	}
	ready := make(chan readyResult, 1)
	go func() {
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 4096), 64*1024)
		last := ""
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if match := gmReadyPattern.FindStringSubmatch(line); match != nil {
				ready <- readyResult{_match: match}
				return
			}
			if line == "" {
				continue
			}
			last = gmRedact(line)
			// 目录读完后 gmtool 会打印索引统计，用它把「读目录」和「建服务」分开显示。
			if strings.Contains(line, "物品索引") || strings.Contains(line, "GM原生目录") {
				progress("正在装载物品索引…")
			}
		}
		message := "GM 后台已退出，请检查配套文件和存档位置。"
		if last != "" {
			message = last
		}
		ready <- readyResult{err: errors.New(message)}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var matched []string
	timer := time.NewTimer(180 * time.Second)
	defer timer.Stop()
	select {
	case result := <-ready:
		if result.err != nil {
			fail(result.err.Error())
			return
		}
		matched = result._match
	case err := <-done:
		if err == nil {
			fail("GM 后台提前退出，请重新连接。")
		} else {
			fail("GM 后台提前退出：" + gmRedact(err.Error()))
		}
		return
	case <-timer.C:
		fail("GM 物品目录准备超时，后台已清理，可重新连接。")
		return
	}
	if !c.gmGenerationActive(gen) {
		_ = cmd.Process.Kill()
		return
	}

	readyURL := matched[0]
	hash := strings.IndexByte(readyURL, '#')
	if hash < 0 {
		fail("GM 后台返回的地址格式无效。")
		return
	}
	endpoint := readyURL[:hash]
	token := matched[1]
	progress("正在连接 GM 后台…")
	status, err := gmHTTP(context.Background(), endpoint, token, http.MethodGet, "/api/gm/status", nil, nil)
	if err != nil {
		fail(err.Error())
		return
	}
	statusMap, _ := status.(map[string]any)
	if value(statusMap, "edition") != "local" {
		fail("拒绝非本地 GM 后台。")
		return
	}
	if !c.gmGenerationActive(gen) {
		_ = cmd.Process.Kill()
		return
	}

	c.gm.mu.Lock()
	c.gm.cmd = cmd
	c.gm.endpoint = endpoint
	c.gm.token = token
	c.gm.starting = false
	c.gm.mu.Unlock()
	online := false
	if raw, ok := statusMap["online"].(bool); ok {
		online = raw
	}
	message := "GM 已就绪（维护模式：修改前自动备份）"
	if online {
		message = "在线 GM 已就绪 · 可发物品、金币/点券与等级"
	}
	c.gmPhaseUpdate("ready", message)
	c.lg.line("gm backend ready: online=%v", online)
}

// gmMarkDead 收尸一个失联的 GM 后台：杀掉进程、清空地址、标记 error。
func (c *coreServer) gmMarkDead(message string) {
	c.gm.mu.Lock()
	cmd := c.gm.cmd
	c.gm.generation++
	c.gm.cmd = nil
	c.gm.endpoint = ""
	c.gm.token = ""
	c.gm.starting = false
	c.gm.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	c.gmPhaseUpdate("error", message)
}

// gmStatus 让前端在不依赖状态推送时也能主动补一次 GM 后台进度。
func (c *coreServer) gmStatus() (map[string]any, error) {
	phase, message := c.gmPhaseNow()
	return map[string]any{
		"phase": phase, "message": message,
		"ready": phase == "ready", "starting": phase == "starting",
	}, nil
}

func (c *coreServer) gmStop() (map[string]any, error) {
	c.gm.mu.Lock()
	cmd := c.gm.cmd
	c.gm.generation++
	c.gm.cmd = nil
	c.gm.endpoint = ""
	c.gm.token = ""
	c.gm.starting = false
	c.gm.mu.Unlock()
	c.gmPhaseUpdate("idle", "")
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return map[string]any{"stopped": true}, nil
}

// gmBackendKillRule 只匹配本包 UI 目录里的 GM 后台镜像，避免误杀别处的同名程序。
func gmBackendKillRule(exeDir string) killRule {
	return killRule{
		dir:   filepath.Join(exeDir, "DNF_Start_UI"),
		exact: []string{"gmtool-backend.exe", "gmtool-backend.next.exe"},
	}
}

// stopStaleGMBackends 收掉任何没被当前核心记下的 GM 后台——历史上启动途中
// 关启动器会留下孤儿，即使这次会话也没启动过 GM，退出时也要一并清理。
func (c *coreServer) stopStaleGMBackends() {
	targets := matchingProcesses([]killRule{gmBackendKillRule(c.p.exeDir)})
	if len(targets) == 0 {
		return
	}
	c.lg.line("core exit: stopping %d stale GM backend process(es)", len(targets))
	terminateProcesses(targets, c.lg)
}

func (c *coreServer) gmProxy(args map[string]any) (map[string]any, error) {
	path := argString(args, "path")
	if !strings.HasPrefix(path, "/api/") {
		return nil, errors.New("GM 请求路径无效。")
	}
	method := strings.ToUpper(argString(args, "method"))
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodPost {
		return nil, errors.New("GM 请求方法无效。")
	}
	query, _ := args["query"].(map[string]any)
	body, _ := args["body"].(map[string]any)
	c.gm.mu.Lock()
	endpoint, token := c.gm.endpoint, c.gm.token
	c.gm.mu.Unlock()
	if endpoint == "" || token == "" {
		return nil, errors.New("请先连接 GM 后台。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	result, err := gmHTTP(ctx, endpoint, token, method, path, query, body)
	if err != nil {
		// 传输层失败（不是 gmtool 返回的业务错误）说明后台已经死了，
		// 标记成 error 让前端提示重启，而不是一直用一个死连接。
		if strings.HasPrefix(err.Error(), "GM 后台无响应") {
			c.gmMarkDead("GM 后台已失去响应，请点左下角「重启服务」。")
		}
		return nil, err
	}
	return map[string]any{"result": result}, nil
}

func gmHTTP(ctx context.Context, endpoint, token, method, path string, query, body map[string]any) (any, error) {
	// stderr 抓到的地址自带尾部 "/"，直接拼会变成 //api/...，靠服务端 307 兜底太脆弱。
	address := strings.TrimRight(endpoint, "/") + path
	if len(query) > 0 {
		values := url.Values{}
		for key, value := range query {
			text := gmValue(value)
			if text != "" {
				values.Set(key, text)
			}
		}
		if encoded := values.Encode(); encoded != "" {
			address += "?" + encoded
		}
	}
	var payload io.Reader
	if method == http.MethodPost && len(body) > 0 {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, payload)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-GM-Token", token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 90 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GM 后台无响应：%w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	var decoded any
	if len(bytes.TrimSpace(data)) > 0 {
		_ = json.Unmarshal(data, &decoded)
	}
	if res.StatusCode >= 400 {
		if object, ok := decoded.(map[string]any); ok {
			if message := value(object, "error"); message != "" {
				return nil, errors.New(message)
			}
		}
		return nil, fmt.Errorf("GM 请求失败：%d", res.StatusCode)
	}
	if decoded == nil {
		return map[string]any{}, nil
	}
	return decoded, nil
}

func value(object map[string]any, key string) string {
	if object == nil {
		return ""
	}
	return gmValue(object[key])
}
