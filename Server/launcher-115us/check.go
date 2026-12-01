// check.go — 环境自检：把「启动需要的东西到底在不在这台机器上」逐条说清楚。
//
// 启动链的依赖分三层：客户端文件、服务端与启动编排脚本、运行环境（便携
// Python/PostgreSQL/Redis 与服务端可执行文件）。前两层在版本控制里，第三层
// 不在（.gitignore 忽略），所以换服务端版本时最容易丢的正是第三层。本文件
// 的作用就是让缺失一眼可见，而不是等到启动链深处抛一句看不懂的错。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// finding 是一条自检结论。
type finding struct {
	level  string // 通过 / 提示 / 失败
	text   string
	remedy string
}

func (f finding) line() string {
	return "[" + f.level + "] " + f.text
}

// verify 只返回阻断启动的硬问题，供启动前门禁使用。
func verify(p paths, cfg config) (problems []string, notes []string) {
	for _, f := range audit(p, cfg) {
		switch f.level {
		case "失败":
			problems = append(problems, f.text+(remedySuffix(f)))
		case "提示":
			notes = append(notes, f.text)
		}
	}
	return problems, notes
}

func remedySuffix(f finding) string {
	if f.remedy == "" {
		return ""
	}
	return "　→ " + f.remedy
}

// audit 逐条检查全部依赖，返回完整结论。这是 --check 与启动前门禁共用的
// 唯一事实来源。
func audit(p paths, cfg config) []finding {
	var out []finding
	add := func(level, text, remedy string) {
		out = append(out, finding{level: level, text: text, remedy: remedy})
	}

	// ---- 第一层：客户端文件 ----
	for _, name := range []string{clientExe, clientPvf, clientSkdat} {
		path := filepath.Join(p.clientDir, name)
		if regularFile(path) {
			add("通过", "客户端核心文件 "+name+" 存在", "")
			continue
		}
		add("失败", "缺少客户端核心文件 "+name, "确认客户端目录选对了，且该目录是完整的 115 级客户端")
	}

	// ---- 第二层：服务端与启动编排 ----
	layout := filepath.Join(p.serverDir, "server", "work", "dfo-lan")
	if dirExists(layout) {
		add("通过", "服务端目录结构存在", "")
	} else {
		add("失败", "服务端目录结构不存在："+filepath.ToSlash(layout), "确认 Server 目录内容已放好")
	}
	clientHostLabel, clientHostPath := "探针 probe.exe", filepath.Join(p.probeDir, "probe.exe")
	if p.storageDriver == "sqlite" {
		clientHostLabel, clientHostPath = "本机启动与客户端宿主 dfolauncher.exe", filepath.Join(p.serverBinDir, "dfolauncher.exe")
	}
	for _, item := range []struct{ label, path, remedy string }{
		{"启动编排脚本 launch_local.py", p.launchScript, "服务端包内容不完整，重新放好 server 目录"},
		{"探针驱动 channel_probe.py", p.channelProbe, "服务端包内容不完整，重新放好 server 目录"},
		{clientHostLabel, clientHostPath, "使用正式服务端构建入口生成本包启动宿主"},
	} {
		if regularFile(item.path) {
			add("通过", item.label+" 存在", "")
		} else {
			add("失败", "缺少 "+item.label, item.remedy)
		}
	}

	// ---- 第三层：运行环境（不在版本控制内，迁移时最易丢）----
	if len(p.pythonPrefix()) == 0 {
		add("失败", "找不到可用的 Python 解释器", "放回便携 Python（Server\\tools\\python\\python.exe），或在本机安装 Python 并加入 PATH")
	} else if regularFile(p.pythonPortable) {
		add("通过", "便携 Python 存在："+filepath.ToSlash(p.pythonPortable), "")
	} else {
		add("提示", "便携 Python 缺失，已改用系统 Python："+p.pythonExe(), "放回 Server\\tools\\python 可让启动链与交付基线完全一致")
	}

	if p.storageErr != "" {
		add("失败", "读取存储配置失败："+p.storageErr, "恢复本包 runtime/storage/local.json，保留原存档路径")
	} else {
		add("通过", "存储驱动："+p.storageDriver, "")
	}
	switch p.storageDriver {
	case "sqlite":
		if err := sqliteStoreError(p); err != nil {
			add("失败", err.Error(), "恢复配置指向的原存档；本入口不会重建已有状态")
		} else if regularFile(p.sqlitePath) {
			add("通过", "SQLite 存档存在："+filepath.ToSlash(p.sqlitePath), "")
		} else {
			add("提示", "SQLite 首次建库路径："+filepath.ToSlash(p.sqlitePath), "启动链仅在无旧状态时创建新库")
		}
	case "postgres":
		pgctl := filepath.Join(p.pgBin, "pg_ctl.exe")
		if !underDir(p.pgBin, filepath.Join(p.serverDir, "tools", "pg")) {
			add("失败", "PostgreSQL 组件路径不属于本包："+filepath.ToSlash(p.pgBin), "把组件放入 Server\\tools\\pg\\pgsql\\bin，避免停止时误触碰包外实例")
		} else if regularFile(pgctl) {
			add("通过", "PostgreSQL 便携组件存在："+filepath.ToSlash(p.pgBin), "")
		} else {
			add("失败", "缺少 PostgreSQL 便携组件（pg_ctl.exe）："+filepath.ToSlash(p.pgBin), "Server\\tools\\pg 不在版本控制内，需重新取得或由启动器修复通道补取")
		}
		redis := filepath.Join(p.redisBin, "redis-server.exe")
		if !underDir(p.redisBin, filepath.Join(p.serverDir, "tools", "redis")) {
			add("失败", "Redis 组件路径不属于本包："+filepath.ToSlash(p.redisBin), "把组件放入 Server\\tools\\redis，避免停止时误触碰包外实例")
		} else if regularFile(redis) {
			add("通过", "Redis 便携组件存在："+filepath.ToSlash(p.redisBin), "")
		} else {
			add("失败", "缺少 Redis 便携组件（redis-server.exe）："+filepath.ToSlash(p.redisBin), "Server\\tools\\redis 不在版本控制内，需重新取得或由启动器修复通道补取")
		}
		if regularFile(filepath.Join(p.pgdataDir, "PG_VERSION")) {
			add("通过", "数据库数据目录已初始化（PG_VERSION 存在）", "")
		} else {
			add("失败", "数据库数据目录未初始化："+filepath.ToSlash(p.pgdataDir),
				"该目录里没有 PG_VERSION 就没有可用存档；备齐 PG/Redis 组件后用 --init-store 建新库")
		}
		if cfg.pgData != "" && !samePath(cfg.pgData, p.pgdataDir) {
			add("失败", "数据库数据目录指向包外路径："+filepath.ToSlash(cfg.pgData), "只允许使用本包 Server\\server\\work\\dfo-lan\\runtime\\storage\\pgdata")
		}
	default:
		add("失败", "不支持的存储驱动："+p.storageDriver, "driver 应为 sqlite 或 postgres")
	}

	// 服务端可执行文件：配置里点名的那个优先，其次目录内任意 wireprobe*。
	binary := ""
	if cfg.serverBinary != "" {
		candidate := absFrom(filepath.Join(p.serverDir, "server"), cfg.serverBinary)
		if regularFile(candidate) {
			binary = candidate
		} else if hit := newestEntry(p.serverBinDir, func(name string) bool {
			return strings.HasPrefix(strings.ToLower(name), "wireprobe") && strings.HasSuffix(strings.ToLower(name), ".exe")
		}); hit != "" {
			binary = hit
		}
	} else {
		binary = newestEntry(p.serverBinDir, func(name string) bool {
			return strings.HasPrefix(strings.ToLower(name), "wireprobe") && strings.HasSuffix(strings.ToLower(name), ".exe")
		})
	}
	if binary != "" {
		add("通过", "服务端可执行文件存在："+filepath.ToSlash(binary), "")
	} else {
		add("失败", "缺少服务端可执行文件（"+filepath.ToSlash(p.serverBinDir)+" 下没有 wireprobe*.exe）",
			"该目录不在版本控制内；用 server\\Build-Server.ps1 从 Go 源码重编，或取回已编译的程序")
	}

	// probe 的客户端根：新版 probe 从命令行参数接收，没有编译期路径门；
	// 老版本把门编进二进制，此时门必须是客户端目录的严格祖先。
	probeExe := filepath.Join(p.probeDir, "probe.exe")
	if p.storageDriver != "sqlite" && regularFile(probeExe) {
		if raw, err := os.ReadFile(probeExe); err == nil {
			gates := widePathCandidates(raw)
			switch {
			case len(gates) == 0:
				add("通过", "probe 以运行参数接收客户端目录，无编译期路径门（无需重指向）", "")
			default:
				matched := ""
				for _, gate := range gates {
					if underPath(p.clientDir, gate) {
						matched = gate
						break
					}
				}
				if matched != "" {
					add("通过", "probe 路径门匹配（门 = "+matched+"）", "")
				} else {
					add("失败", "probe 路径门不匹配：门 = "+gates[0]+"，客户端目录 = "+filepath.ToSlash(p.clientDir),
						"门必须是客户端目录的严格祖先；用 patch_probe_gate.py 重指向，或把客户端放回门覆盖范围内")
				}
			}
		}
	}
	return out
}

// quarantineHits 列出被改名隔离的旧存储件。
func quarantineHits(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var hits []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.Contains(name, ".bak-") || strings.Contains(name, ".stale-") {
			hits = append(hits, name)
		}
	}
	return hits
}

// widePathCandidates 收集二进制里的 UTF-16LE 盘符绝对路径字面量。
func widePathCandidates(data []byte) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i+8 < len(data); i += 2 {
		letter := data[i]
		if !(letter >= 'A' && letter <= 'Z' || letter >= 'a' && letter <= 'z') {
			continue
		}
		if data[i+1] != 0 || data[i+2] != ':' || data[i+3] != 0 || data[i+4] != '\\' || data[i+5] != 0 {
			continue
		}
		j, buf := i, make([]byte, 0, 64)
		for j+1 < len(data) && data[j+1] == 0 && data[j] >= 32 && data[j] < 127 {
			buf = append(buf, data[j])
			j += 2
		}
		s := string(buf)
		lower := strings.ToLower(s)
		if len(s) < 4 || len(s) > 240 || strings.Contains(lower, ".exe") ||
			strings.Contains(lower, ".dll") || strings.Contains(lower, ".pdb") {
			continue
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ---------------------------------------------------------------- 检查报告

func runCheck(exeDir string, p paths, cfg config, opts options) int {
	findings := audit(p, cfg)
	report := renderCheckReport(exeDir, p, cfg, findings)

	path := filepath.Join(exeDir, checkName)
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		messageBox(appName, "写入检查报告失败："+err.Error(), mbError)
		return 1
	}

	problems, _ := verify(p, cfg)
	if opts.quiet {
		return len(problems)
	}
	if len(problems) > 0 {
		messageBox(appName, report, mbError)
		return len(problems)
	}
	messageBox(appName, report, mbInfo)
	return 0
}

func renderCheckReport(exeDir string, p paths, cfg config, findings []finding) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 环境检查（只读，不启动任何东西）\n", appName)
	fmt.Fprintf(&b, "版本：%s\n", releaseTag)
	fmt.Fprintf(&b, "时间：%s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "路径基准：本程序所在目录（以下路径均相对该目录）\n\n")
	fmt.Fprintf(&b, "客户端目录：%s\n", relText(exeDir, p.clientDir))
	fmt.Fprintf(&b, "服务端目录：%s\n", relText(exeDir, p.serverDir))
	fmt.Fprintf(&b, "便携 Python：%s\n", relText(exeDir, p.pythonPortable))
	fmt.Fprintf(&b, "启动编排：%s\n", relText(exeDir, p.launchScript))
	fmt.Fprintf(&b, "停止脚本：%s\n", relText(exeDir, p.stopScript))
	fmt.Fprintf(&b, "客户端配置：%s\n", relText(exeDir, p.clientCfg))
	fmt.Fprintf(&b, "存储配置：%s\n", relText(exeDir, p.storageCfg))
	fmt.Fprintf(&b, "存储驱动：%s\n", p.storageDriver)
	if p.storageDriver == "sqlite" {
		fmt.Fprintf(&b, "SQLite 存档：%s\n", relText(exeDir, p.sqlitePath))
	} else {
		fmt.Fprintf(&b, "存储组件：PG=%s　Redis=%s\n", relText(exeDir, p.pgBin), relText(exeDir, p.redisBin))
		fmt.Fprintf(&b, "数据目录：%s\n", relText(exeDir, p.pgdataDir))
	}
	fmt.Fprintf(&b, "服务端程序：%s\n\n", relText(exeDir, p.serverBinDir))

	failed, hinted := 0, 0
	for _, f := range findings {
		switch f.level {
		case "失败":
			failed++
		case "提示":
			hinted++
		}
	}
	if failed == 0 {
		fmt.Fprintf(&b, "[通过] 启动链全部硬依赖齐备，可以双击启动。\n")
	} else {
		fmt.Fprintf(&b, "[失败] 有 %d 项硬依赖缺失，启动会被拦下。\n", failed)
	}
	if hinted > 0 {
		fmt.Fprintf(&b, "[提示] 另有 %d 项非阻断提醒。\n", hinted)
	}
	fmt.Fprintf(&b, "\n逐条结论：\n")
	for _, f := range findings {
		fmt.Fprintf(&b, "  %s\n", f.line())
		if f.remedy != "" {
			fmt.Fprintf(&b, "        → %s\n", f.remedy)
		}
	}

	fmt.Fprintf(&b, "\n残留进程与端口：\n")
	pids := clientProcesses(p.clientDir)
	if len(pids) == 0 {
		fmt.Fprintf(&b, "  客户端进程：%s 未运行\n", clientExe)
	} else {
		fmt.Fprintf(&b, "  客户端进程：%s 正在运行（%s）\n", clientExe, pidLabel(pids))
	}
	owned := matchingProcesses(append(allKillRules(p), gatewayKillRules(p, cfg)...))
	if len(owned) == 0 {
		fmt.Fprintf(&b, "  残留进程：无\n")
	} else {
		fmt.Fprintf(&b, "  残留进程：%s\n", processLabel(owned))
	}
	portLines := describePorts(p.ports())
	for i, line := range portLines {
		label := ""
		if i == len(portLines)-1 {
			label = "网关基准端口 "
		}
		fmt.Fprintf(&b, "  %s%s\n", label, line)
	}

	fmt.Fprintf(&b, "\n说明：此报告只证明文件与依赖检查。网关端口被包外进程占用时不会结束该进程，\n"+
		"而是从基准端口（launcher.local.json 的 gateway_port）自动避让；存储端口被占用仍会拒绝启动。\n"+
		"启动与退出只按本包镜像归属管理进程；SQLite 不操作 PG/Redis。\n"+
		"SQLite 相对路径按 local.json 所在目录解析，已有存档路径不会自动改写。\n"+
		"本程序不比较历史 PVF 哈希；实际游戏启动与效果由用户验收。\n"+
		"过程写入同目录日志 %s。\n", logName)

	return b.String()
}

func relText(base, path string) string {
	if path == "" {
		return "（未配置）"
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	if rel == "." {
		return "."
	}
	return filepath.ToSlash(rel)
}

func pidLabel(pids []uint32) string {
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		parts = append(parts, fmt.Sprintf("%d", pid))
	}
	return strings.Join(parts, "、")
}
