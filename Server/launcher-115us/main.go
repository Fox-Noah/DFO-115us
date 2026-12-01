// DNF_Start — 115US 局域网账号登录器。
//
// 无参数打开账号登录页。启动器按本机地址自动识别 .2 主机或 .3 客机；主机自动
// 准备局域网服务端，客机直接连接主机。账号登录取得服务端票据后拉起 DFO.exe。
// 本程序按实际存储驱动与镜像归属执行停止。
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	appName    = "DNF_Start"
	releaseTag = "v3.5.9 (2026-11-30 任务栏显示与界面文案精简)"

	logName      = "DNF_Start.log"
	checkName    = "DNF_Start.check.txt"
	settingsName = "DNF_Start.json"

	clientExe   = "DFO.exe"
	clientPvf   = "Script.pvf"
	clientSkdat = "sk.dat"

	// 网关频道端口的默认基准：可被 <server>/server/launcher.local.json 的 gateway_port
	// 或 DFO_GATEWAY_PORT 覆盖；启动时按「基准+自动避让」选定（见 gatewayPorts.go），
	// 选定值经 DFO_GATEWAY_PORT 传遍全链。
	gatewayPort      = 7001
	defaultPGPort    = 25438
	defaultRedisPort = 26388

	// 不设任何等待时间上限：拍秒数的计时器只会把正常推进的启动掐死
	// （2026-10-17 网关冷启动在 600s 内层上限处被裁断）。各等待循环一律
	// 以真实信号结束——进程退出、就绪文件/端口出现、资源释放。
)

// ---------------------------------------------------------------- 选项

type options struct {
	lanHost      string
	lanJoin      string
	check        bool
	quiet        bool
	stop         bool
	cleanOnly    bool
	keepServices bool
	progress     bool
	noProgress   bool
	serverOnly   bool
	noElevate    bool
	initStore    bool
	elevated     bool
	help         bool
}

func usage() string {
	return strings.Join([]string{
		appName + " " + releaseTag,
		"",
		"用法：",
		"  （无参数）        打开账号登录页：主机自动开服，客机自动连接主机",
		"  --check          只读检查文件、路径配置、存储与服务端依赖、端口与残留进程",
		"  --check --quiet  同上，只写 " + checkName + "，不弹窗（脚本用）",
		"  --stop           停止本包客户端、服务端与所选存储依赖",
		"  --clean-only     只做启动前清理：结束残留进程、停止存储、校验端口释放",
		"  --init-store     初始化新的所选存储（已有存档时拒绝重建）",
		"  --server-only    只拉起存储与游戏服务端，不启动客户端；完成后环境保持运行",
		"  --lan-host=IP    仅启动服务端（图形界面内完成账号登录）",
		"  --lan-join=IP    打开图形登录页并连接指定主机",
		"  --keep-services  客户端退出后保留存储与服务端（仅命令行会话模式）",
		"  --progress       显示阶段进度窗口（仅命令行会话模式，默认开启）",
		"  --no-progress    不显示进度窗口（脚本用）",
		"  --no-elevate     诊断：不提权，按当前权限运行",
		"  --help           显示本说明",
		"",
		"图形登录器（无参数双击）说明：",
		"  192.168.1.2 自动启动服务端，192.168.1.3 自动连接主机；",
		"  输入账号密码登录后，使用服务端票据启动游戏；",
		"  游戏运行中可在设置内关闭游戏或重启服务；",
		"  点关闭＝直接停止本地环境并退出启动器，不再询问；",
		"  想留在后台请用标题栏「–」最小化到任务栏。",
		"",
		"可选覆盖：" + settingsName + "（与本程序同目录，字段全可省，相对值按本程序目录解析）",
		`  { "clientDir": "", "serverDir": "", "stopOnExit": true }`,
	}, "\n")
}

func parseArgs(args []string) (options, error) {
	o := options{progress: true}
	for _, arg := range args {
		if name, host, ok := strings.Cut(arg, "="); ok && (name == "--lan-host" || name == "--lan-join") {
			if host == "" || o.lanHost != "" || o.lanJoin != "" {
				return o, errors.New("请为一次连接操作提供一个主机地址")
			}
			if name == "--lan-host" {
				o.lanHost = host
				o.serverOnly = true
			} else {
				o.lanJoin = host
			}
			continue
		}
		switch arg {
		case "--check", "-check":
			o.check = true
		case "--quiet", "-quiet":
			o.quiet = true
		case "--stop", "-stop":
			o.stop = true
		case "--clean-only", "-clean-only":
			o.cleanOnly = true
		case "--init-store", "-init-store":
			o.initStore = true
		case "--keep-services", "-keep-services":
			o.keepServices = true
		case "--progress", "-progress":
			o.progress = true
		case "--no-progress", "-no-progress":
			o.noProgress = true
		case "--server-only", "-server-only":
			o.serverOnly = true
		case "--no-elevate", "-no-elevate":
			o.noElevate = true
		case "--elevated", "-elevated":
			// 内部标记：提权重启时附加，用来打断「提权失败→再提权」的死循环。
			o.elevated = true
		case "--help", "-help", "-h", "/?":
			o.help = true
		default:
			return o, errors.New("无法识别的参数：" + arg)
		}
	}
	if err := validateLANOptions(o); err != nil {
		return o, err
	}
	return o, nil
}

// ---------------------------------------------------------------- 路径与配置

type paths struct {
	exeDir    string
	clientDir string
	serverDir string

	launchScript  string
	stopScript    string
	channelProbe  string
	clientCfg     string
	storageCfg    string
	storageDriver string
	sqlitePath    string
	storageErr    string

	pythonPortable string
	probeDir       string
	serverBinDir   string
	pgdataDir      string

	pgBin     string
	redisBin  string
	pgPort    int
	redisPort int
}

type config struct {
	storageDriver string
	sqlitePath    string
	clientDir     string
	serverBinary  string
	pgBin         string
	redisBin      string
	pgData        string
	pgDSN         string
	redisAddr     string
	redisPass     string
	pgPort        int
	redisPort     int
}

func (p paths) clientFiles() []string {
	return []string{
		filepath.Join(p.clientDir, clientExe),
		filepath.Join(p.clientDir, clientPvf),
		filepath.Join(p.clientDir, clientSkdat),
	}
}

func (p paths) ports() []int {
	if p.storageDriver == "sqlite" {
		return []int{gatewayPort}
	}
	return []int{p.pgPort, p.redisPort, gatewayPort}
}

// storagePorts 是清洁/停止时按「本包严格回收」处理的存储端口（PG/Redis）；网关端口另有
// 端口段级的回收与自动避让（reclaimGatewayRange / resolveGatewayPort，见 gatewayPorts.go）。
func (p paths) storagePorts() []int {
	if p.storageDriver == "sqlite" {
		return nil
	}
	return []int{p.pgPort, p.redisPort}
}

// pythonExe 返回实际要用的解释器路径，用于进程归属判定。
func (p paths) pythonExe() string {
	if regularFile(p.pythonPortable) {
		return p.pythonPortable
	}
	for _, name := range []string{"python.exe", "python"} {
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
	}
	return p.pythonPortable
}

// pythonPrefix 是执行一个 .py 所需的命令前缀。
func (p paths) pythonPrefix() []string {
	if regularFile(p.pythonPortable) {
		return []string{p.pythonPortable}
	}
	for _, name := range []string{"python.exe", "python"} {
		if found, err := exec.LookPath(name); err == nil {
			return []string{found}
		}
	}
	if found, err := exec.LookPath("py.exe"); err == nil {
		return []string{found, "-3"}
	}
	if found, err := exec.LookPath("py"); err == nil {
		return []string{found, "-3"}
	}
	return nil
}

// resolvePaths 推导全部位置：其余位置一律相对本程序所在目录，程序里没有任何
// 写死的绝对路径，因此整包复制到任意位置都能直接使用。
func resolvePaths(exeDir string, lg *logger) (paths, config, error) {
	p := paths{exeDir: exeDir}
	var cfg config

	override, _ := readJSONMap(filepath.Join(exeDir, settingsName))

	p.clientDir = chooseDir(exeDir, stringField(override, "clientDir"))
	if d := stringField(override, "clientDir"); d != "" {
		p.clientDir = absFrom(exeDir, d)
	}
	p.serverDir = chooseDir(filepath.Join(exeDir, "Server"), stringField(override, "serverDir"))
	if d := stringField(override, "serverDir"); d != "" {
		p.serverDir = absFrom(exeDir, d)
	}
	// 程序若被放在服务端目录里运行，客户端目录就从上层的 launcher.local.json 取。
	if !regularFile(filepath.Join(p.clientDir, clientExe)) && dirExists(filepath.Join(p.serverDir, "server")) {
		if alt := clientDirFromConfig(p.serverDir); alt != "" && regularFile(filepath.Join(alt, clientExe)) {
			p.clientDir = alt
		}
	}

	p.launchScript = filepath.Join(p.serverDir, "server", "work", "dfo-lan", "scripts", "launch_local.py")
	p.stopScript = filepath.Join(p.serverDir, "stop_environment.py")
	p.channelProbe = filepath.Join(p.serverDir, "server", "work", "dfo_probe_tools", "channel_probe.py")
	p.clientCfg = filepath.Join(p.serverDir, "server", "launcher.local.json")
	p.storageCfg = filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime", "storage", "local.json")
	p.pythonPortable = filepath.Join(p.serverDir, "tools", "python", "python.exe")
	p.probeDir = filepath.Join(p.serverDir, "server", "work", "dfo_probe_tools")
	p.serverBinDir = filepath.Join(p.serverDir, "server", "work", "dfo-lan", "bin")
	p.pgdataDir = filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime", "storage", "pgdata")

	cfg.pgPort, cfg.redisPort = defaultPGPort, defaultRedisPort
	cfg.storageDriver = "postgres"

	serviceRoot := filepath.Join(p.serverDir, "server")
	// 客户端目录：服务端配置说了算，读不出来就退回推导值。
	if local, err := readJSONMap(p.clientCfg); err == nil {
		if v := stringField(local, "client_dir"); v != "" {
			cfg.clientDir = absFrom(serviceRoot, v)
		}
		cfg.serverBinary = stringField(local, "server_binary")
	} else if lg != nil && !errors.Is(err, os.ErrNotExist) {
		lg.line("read %s failed: %v", lg.rel(p.clientCfg), err)
	}
	// 存储配置：二进制位置与端口都从这里读，不在程序里重复硬编码。
	if storage, err := readJSONMap(p.storageCfg); err == nil {
		cfg.storageDriver = normalizeStorageDriver(stringField(storage, "driver"))
		cfg.sqlitePath = absFrom(filepath.Dir(p.storageCfg), stringField(storage, "sqlite_path"))
		if stringField(storage, "driver") == "" && cfg.sqlitePath != "" {
			cfg.storageDriver = "sqlite"
		}
		cfg.pgBin = absFrom(p.serverDir, stringField(storage, "postgres_bin"))
		cfg.redisBin = absFrom(p.serverDir, stringField(storage, "redis_bin"))
		cfg.pgData = absFrom(p.serverDir, stringField(storage, "postgres_data"))
		cfg.pgDSN = stringField(storage, "postgres_dsn")
		cfg.redisAddr = stringField(storage, "redis_address")
		cfg.redisPass = stringField(storage, "redis_password")
		if port := portFromDSN(cfg.pgDSN); port > 0 {
			cfg.pgPort = port
		}
		if _, port, ok := splitHostPort(cfg.redisAddr); ok {
			cfg.redisPort = port
		}
	} else {
		p.storageErr = err.Error()
		if lg != nil {
			lg.line("read %s failed: %v", lg.rel(p.storageCfg), err)
		}
	}

	p.pgBin = firstNonEmpty(cfg.pgBin, filepath.Join(p.serverDir, "tools", "pg", "pgsql", "bin"))
	p.redisBin = firstNonEmpty(cfg.redisBin, filepath.Join(p.serverDir, "tools", "redis"))
	if !dirExists(p.pgBin) {
		p.pgBin = filepath.Join(p.serverDir, "tools", "pg", "pgsql", "bin")
	}
	if !dirExists(p.redisBin) {
		p.redisBin = filepath.Join(p.serverDir, "tools", "redis")
	}
	p.pgPort, p.redisPort = cfg.pgPort, cfg.redisPort
	p.storageDriver, p.sqlitePath = cfg.storageDriver, cfg.sqlitePath
	return p, cfg, nil
}

func clientDirFromConfig(serverDir string) string {
	local, err := readJSONMap(filepath.Join(serverDir, "server", "launcher.local.json"))
	if err != nil {
		return ""
	}
	return absFrom(filepath.Join(serverDir, "server"), stringField(local, "client_dir"))
}

// chooseDir 优先取 override 指定的目录，否则退回 fallback。
func chooseDir(fallback, override string) string {
	if override != "" && dirExists(override) {
		return absFrom(fallback, override)
	}
	return fallback
}

func absFrom(base, value string) string {
	if value == "" {
		return ""
	}
	value = filepath.FromSlash(strings.TrimSpace(value))
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(base, value))
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func readJSONMap(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw = stripBOM(raw)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func stripBOM(raw []byte) []byte {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return raw[3:]
	}
	return raw
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func portFromDSN(dsn string) int {
	if dsn == "" {
		return 0
	}
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		return 0
	}
	rest := dsn[at+1:]
	slash := strings.Index(rest, "/")
	if slash < 0 {
		return 0
	}
	hostPort := rest[:slash]
	if _, port, ok := splitHostPort(hostPort); ok {
		return port
	}
	return 0
}

func splitHostPort(value string) (string, int, bool) {
	idx := strings.LastIndex(value, ":")
	if idx < 0 {
		return value, 0, false
	}
	port, err := strconv.Atoi(strings.TrimSpace(value[idx+1:]))
	if err != nil || port <= 0 {
		return value, 0, false
	}
	return value[:idx], port, true
}

// ---------------------------------------------------------------- 配置自愈

var jsonFieldPatterns = map[string]*regexp.Regexp{}

func jsonFieldPattern(field string) *regexp.Regexp {
	if re, ok := jsonFieldPatterns[field]; ok {
		return re
	}
	re := regexp.MustCompile(`("` + regexp.QuoteMeta(field) + `"\s*:\s*")([^"]*)(")`)
	jsonFieldPatterns[field] = re
	return re
}

// replaceJSONField 只改该字段的值，其余文本一字不动。
func replaceJSONField(text, field, value string) string {
	re := jsonFieldPattern(field)
	if !re.MatchString(text) {
		return ""
	}
	return re.ReplaceAllString(text, "${1}"+strings.ReplaceAll(value, `\`, `\\`)+"${3}")
}

// healConfigs 把指向旧位置的路径就地改写为本包当前位置。改写只发生在「原值
// 确实不可用」时——仍然指向可用目标的路径不会被碰。
func healConfigs(p paths, lg *logger) {
	healClientConfig(p, lg)
	healStorageConfig(p, lg)
}

func healClientConfig(p paths, lg *logger) {
	raw, err := os.ReadFile(p.clientCfg)
	if err != nil {
		return
	}
	text := string(raw)
	got := ""
	if m, err := readJSONMap(p.clientCfg); err == nil {
		got = stringField(m, "client_dir")
	}
	serviceRoot := filepath.Join(p.serverDir, "server")
	if !regularFile(filepath.Join(absFrom(serviceRoot, got), clientExe)) &&
		regularFile(filepath.Join(p.clientDir, clientExe)) {
		next := replaceJSONField(text, "client_dir", filepath.ToSlash(p.clientDir))
		if next != "" && next != text {
			if err := os.WriteFile(p.clientCfg, []byte(next), 0o644); err == nil {
				lg.line("heal: %s client_dir <- %s", lg.rel(p.clientCfg), filepath.ToSlash(p.clientDir))
			}
		}
	}
}

func healStorageConfig(p paths, lg *logger) {
	if p.storageDriver == "sqlite" {
		return
	}
	raw, err := os.ReadFile(p.storageCfg)
	if err != nil {
		return
	}
	text := string(raw)
	next := text
	fields := []struct {
		key     string
		current string
		want    string
		usable  bool
	}{
		{"redis_bin", "redis-server.exe", p.redisBin, dirExists(filepath.Join(p.redisBin, "redis-server.exe")) || dirExists(p.redisBin)},
		{"postgres_bin", "pg_ctl.exe", p.pgBin, dirExists(p.pgBin)},
		{"postgres_data", "PG_VERSION", p.pgdataDir, dirExists(p.pgdataDir)},
	}
	for _, f := range fields {
		if !f.usable {
			continue
		}
		re := jsonFieldPattern(f.key)
		match := re.FindStringSubmatch(next)
		if match == nil {
			continue
		}
		old := absFrom(p.serverDir, match[2])
		if regularFile(filepath.Join(old, f.current)) || dirExists(filepath.Join(old, f.current)) {
			continue
		}
		if updated := replaceJSONField(next, f.key, filepath.ToSlash(f.want)); updated != "" && updated != next {
			next = updated
			lg.line("heal: %s %s <- %s", lg.rel(p.storageCfg), f.key, filepath.ToSlash(f.want))
		}
	}
	if next != text {
		if err := os.WriteFile(p.storageCfg, []byte(next), 0o644); err == nil {
			lg.line("heal: wrote %s", lg.rel(p.storageCfg))
		}
	}
}

// ---------------------------------------------------------------- 主流程

// progressReporter 是链路进度的呈现接口：命令行模式由控制台 panel 实现，
// 图形启动器由 guiProgress 实现。clean/startChain/shutdown 只依赖它。
type progressReporter interface {
	Stage(string)
	Set(int)
	Creep(int)
	Log(string, ...any)
	// Detail 是阶段内的细化提示（正在等待谁、已等多久），不抄进日志。
	Detail(string)
}

// guiRequested 判断这次调用是否走图形启动器：双击（无参数），或提权重启后
// 只带内部 --elevated 标记。
func guiRequested(args []string) bool {
	if len(args) == 0 {
		return true
	}
	return len(args) == 1 && (args[0] == "--elevated" || args[0] == "-elevated")
}

// gatewayKillRules 匹配本包游戏服务端（wireprobe 及配置指向的服务端二进制），
// 服务端就绪探测与「重启服务端」共用。
func gatewayKillRules(p paths, cfg config) []killRule {
	rules := []killRule{{dir: p.serverBinDir, prefix: []string{"wireprobe"}}}
	if cfg.serverBinary != "" {
		binary := absFrom(filepath.Join(p.serverDir, "server"), cfg.serverBinary)
		if underDir(binary, p.serverDir) {
			rules = append(rules, killRule{dir: filepath.Dir(binary), exact: []string{strings.ToLower(filepath.Base(binary))}})
		}
	}
	return rules
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--core-stdio" {
		runCoreStdio()
		return
	}
	opts, err := parseArgs(os.Args[1:])
	exeDir := executableDir()
	lg := newLogger(filepath.Join(exeDir, logName), exeDir)
	lg.silent = opts.quiet

	if err != nil {
		messageBox(appName, err.Error()+"\n\n"+usage(), mbError)
		os.Exit(2)
	}
	if opts.help {
		messageBox(appName, usage(), mbInfo)
		return
	}

	lg.line("=== %s %s ===", appName, releaseTag)
	lg.line("args: %s", strings.Join(os.Args[1:], " "))

	p, cfg, _ := resolvePaths(exeDir, lg)
	lg.line("session start: client=%s server=%s", lg.rel(p.clientDir), lg.rel(p.serverDir))

	if opts.check {
		os.Exit(runCheck(exeDir, p, cfg, opts))
	}
	guiMode := guiRequested(os.Args[1:]) || opts.lanJoin != ""
	skipElevation := opts.lanJoin != ""
	if guiMode && !skipElevation {
		if role, roleErr := detectLANRole(); roleErr == nil && role == lanRoleGuest {
			skipElevation = true
		}
	}

	// 清理与停止都不需要把整局跑起来，但清理存储要提权。
	if !opts.noElevate && !skipElevation && !isElevated() {
		if opts.elevated {
			// 已经带着内部标记提权过一次，仍不是管理员：报错退出，
			// 否则会无限弹授权框。
			fail(lg, "已请求管理员权限，但当前仍不是管理员，停止以免反复弹出授权框。", "")
			os.Exit(3)
		}
		lg.line("not elevated; relaunching with runas")
		args := append(append([]string{}, os.Args[1:]...), "--elevated")
		if err := relaunchElevated(args); err != nil {
			fail(lg, "无法取得管理员权限。启动链使用 WFP 网络隔离，需要管理员权限运行。", err.Error())
			os.Exit(3)
		}
		return
	}

	// 图形启动器：默认双击路径。同一时刻只允许一个实例，二次启动把已开的
	// 窗口带回前台。
	if guiMode {
		release, err := acquireSingleInstance(`Local\DNF_Start_115US`)
		if err != nil {
			lg.line("single instance refused: %v (focusing existing window)", err)
			focusExistingLauncher()
			return
		}
		if release != nil {
			defer release()
		}
		if code := runGUI(p, cfg, lg, opts); code != 0 {
			os.Exit(code)
		}
		return
	}

	if opts.initStore {
		os.Exit(runInitStore(p, lg))
	}

	if release, err := acquireSingleInstance(`Local\DNF_Start_115US`); err != nil {
		lg.line("single instance refused: %v", err)
		if !opts.quiet {
			messageBox(appName, "已经有一个 "+appName+" 在运行，请先等它结束。", mbInfo)
		}
		os.Exit(4)
	} else if release != nil {
		defer release()
	}

	if opts.stop {
		runStop(p, cfg, lg)
		return
	}
	if opts.cleanOnly {
		pr := openPanelIfNeeded("115US 本地环境 · 清理", opts, lg)
		pr.Stage("正在清理上一局残留")
		if err := clean(p, cfg, lg, pr); err != nil {
			pr.Close()
			fail(lg, "清理未完成，已拒绝继续。", err.Error())
			return
		}
		pr.Close()
		return
	}
	if opts.lanHost != "" {
		if err := configureLANHost(opts.lanHost); err != nil {
			fail(lg, "无法配置主机。", err.Error())
			os.Exit(6)
		}
	}
	if code := runSession(p, cfg, lg, opts); code != 0 {
		os.Exit(code)
	}
}

func openPanelIfNeeded(headline string, opts options, lg *logger) *panel {
	if opts.noProgress || !opts.progress {
		return nil
	}
	return openPanel(headline, lg)
}

func headline(opts options) string {
	switch {
	case opts.serverOnly:
		return "115US 本地环境 · 仅服务端"
	case opts.cleanOnly:
		return "115US 本地环境 · 清理"
	default:
		return "115US 本地环境 · 启动"
	}
}

// runSession 是一趟完整生命周期。任何一步失败都先收掉已经启动的部分，再报出
// 一句可执行的话并把证据留在日志里。
func runSession(p paths, cfg config, lg *logger, opts options) int {
	pr := openPanelIfNeeded(headline(opts), opts, lg)
	defer func() {
		pr.WaitForDismissal()
		pr.Close()
	}()

	pr.Stage("正在检查运行环境")
	pr.Set(pctCheck)
	problems, _ := verify(p, cfg)
	if len(problems) > 0 {
		pr.Stage("运行环境检查未通过，请查看错误提示")
		fail(lg, "运行环境检查未通过，"+strconv.Itoa(len(problems))+" 项缺失：", strings.Join(problems, "\n"))
		return 5
	}
	healConfigs(p, lg)
	pr.Set(pctCheck)

	pr.Stage("正在清理上一局残留")
	pr.Set(pctClean)
	if err := clean(p, cfg, lg, pr); err != nil {
		pr.Stage("清理未完成，已拒绝启动")
		fail(lg, "清理未完成，已拒绝启动。", err.Error())
		return 5
	}
	pr.Set(pctCleanEnd)

	// 2026-10-18 用户裁定：启动链不再自动检测/打包脚本源变更。
	// `script/` 是 AI 的编辑面，改完由 AI 主动跑 pvf-sync 打进 `Script.pvf`
	// （规则见项目 AGENTS.md）。启动器只消费现成的 PVF，不再为 565 万个文件
	// 的全量比对把用户挡在进度条前三分钟，也不再依赖 USN 日志增量。
	lg.line("script sync: skipped (manual packaging policy)")

	pr.Stage("正在启动数据库与游戏服务端")
	pr.Set(pctStore)
	if err := startChain(p, cfg, lg, pr, opts); err != nil {
		pr.Stage("启动失败，正在关闭本地环境")
		_ = shutdown(p, cfg, lg, pr)
		pr.Stage("启动失败，请查看错误提示")
		fail(lg, "启动数据库或游戏服务端失败。", err.Error()+"\n最近一次会话日志：\n"+recentSessionLog(p))
		return 6
	}
	if opts.serverOnly {
		pr.Stage("服务端已就绪")
		pr.Set(pctDone)
		// 报实际会话端口（可能已自动避让）；查不到才退回基准。
		port, _ := findGatewaySession(p, cfg)
		if port == 0 {
			port = p.gatewayBasePort()
		}
		lg.line("server-only ready: ports %s", portList(append(p.storagePorts(), port)))
		return 0
	}

	pr.Stage("正在启动游戏客户端")
	pr.Set(pctClient)
	pids, err := waitForClient(p, pr)
	if err != nil {
		pr.Stage("未找到游戏客户端，正在关闭环境")
		_ = shutdown(p, cfg, lg, pr)
		pr.Stage("游戏客户端没有出现，请查看错误提示")
		fail(lg, "游戏客户端没有出现。", err.Error()+"\n最近一次会话日志：\n"+recentSessionLog(p))
		return 7
	}
	pr.Log("client pid(s): %v", pids)

	pr.Stage("客户端进程已启动，本窗口可最小化")
	pr.Set(pctDone)
	lg.line("client started; status window retained until user dismissal")
	outcomes := waitForClientExit(p, lg, pids)
	exitText, abnormal := clientExitText(outcomes)

	if opts.keepServices {
		lg.line("keep-services: leaving storage and server running")
		pr.Stage(exitText + "；服务保持运行")
		return 0
	}
	pr.Stage(exitText + "；正在关闭本地环境")
	if err := shutdown(p, cfg, lg, pr); err != nil {
		pr.Stage(exitText + "；环境清理未完成")
		fail(lg, "环境收尾未完成。", err.Error())
		return 8
	}
	pr.Stage(exitText + "；本地环境已关闭")
	lg.line("session end")
	if abnormal {
		return 9
	}
	return 0
}

// clean 是启动前清理，与 --clean-only 共用同一段代码。
func clean(p paths, cfg config, lg *logger, pr progressReporter) error {
	// 1. postmaster.pid 记录的是已消失的进程时删掉它（PID 被复用会让
	//    PostgreSQL 拒绝启动）。
	pidFile := filepath.Join(p.pgdataDir, "postmaster.pid")
	if raw, err := os.ReadFile(pidFile); p.storageDriver != "sqlite" && err == nil {
		if fields := strings.Fields(string(raw)); len(fields) > 0 {
			if pid, err := strconv.ParseUint(fields[0], 10, 32); err == nil {
				if _, alive := processByPID(uint32(pid)); !alive {
					if err := os.Remove(pidFile); err == nil {
						lg.line("clean: removed stale postmaster.pid (pid %d)", pid)
					}
				}
			}
		}
	}

	// 2. 结束本包进程（文件名 ＋ 镜像路径双重条件）。
	targets := matchingProcesses(append(runKillRules(p), gatewayKillRules(p, cfg)...))
	if len(targets) > 0 {
		pr.Log("clean: stopping %s", processLabel(targets))
		_, failed := terminateProcesses(targets, lg)
		if len(failed) > 0 && pr != nil {
			pr.Log("clean: survived %s", strings.Join(failed, "、"))
		}
	}

	// 3. 优雅关闭存储；脚本报「本来就没运行」属正常。
	if err := stopStorage(p, cfg, lg); err != nil {
		lg.line("clean: storage graceful stop notice: %v", err)
	}

	// 4. 仍存活的存储进程强制结束，然后校验端口全部释放。
	for _, rule := range storageKillRules(p) {
		survivors := matchingProcesses([]killRule{rule})
		if len(survivors) > 0 {
			pr.Log("clean: forcing %s", processLabel(survivors))
			terminateProcesses(survivors, lg)
		}
	}
	// 5. 存储端口只回收本包进程；包外监听者报告身份并保留。
	if err := reclaimRequiredPorts(p.storagePorts(), append(allKillRules(p), gatewayKillRules(p, cfg)...), lg); err != nil {
		lg.line("clean: port reclamation failed: %v", err)
		return err
	}
	// 5.1 网关端口段（基准+32）：回收本包残留；外部占用（别的版本）只记录、不触碰，
	//     启动时自动避让（业主 2026-10-14：多版本共存不互相挤端口）。
	if err := reclaimGatewayRange(p, cfg, lg); err != nil {
		lg.line("clean: gateway port reclamation failed: %v", err)
		return err
	}
	lg.line("clean: finished, ports released")
	return nil
}

func stopStorage(p paths, cfg config, lg *logger) error {
	if p.storageDriver == "sqlite" {
		return nil
	}
	var notices []string
	if ownedPortReachable(p.pgPort, []killRule{{dir: p.pgBin, exact: []string{"postgres.exe"}}}) {
		if !underDir(p.pgBin, filepath.Join(p.serverDir, "tools", "pg")) ||
			!samePath(p.pgdataDir, filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime", "storage", "pgdata")) {
			notices = append(notices, "PostgreSQL 路径不属于本包")
		} else {
			pgctl := filepath.Join(p.pgBin, "pg_ctl.exe")
			if regularFile(pgctl) && dirExists(p.pgdataDir) {
				argv := []string{pgctl, "stop", "-D", p.pgdataDir, "-m", "fast", "-w", "-t", "15"}
				if _, err := runExternal(lg, "pg_ctl stop", p.pgBin, argv); err != nil {
					notices = append(notices, "pg_ctl stop: "+err.Error())
				}
			}
		}
	}
	if !underDir(p.redisBin, filepath.Join(p.serverDir, "tools", "redis")) {
		notices = append(notices, fmt.Sprintf("Redis path is outside package, not stopping it: %s", p.redisBin))
	} else if ownedPortReachable(p.redisPort, []killRule{{dir: p.redisBin, exact: []string{"redis-server.exe"}}}) {
		if err := redisShutdown(cfg, p.redisPort); err != nil {
			notices = append(notices, "Redis graceful shutdown: "+err.Error())
		} else {
			lg.line("redis: sent AUTH/SHUTDOWN NOSAVE on %d", p.redisPort)
		}
	}
	if len(notices) > 0 {
		return errors.New(strings.Join(notices, "; "))
	}
	return nil
}

func redisShutdown(cfg config, defaultPort int) error {
	host, port := "127.0.0.1", defaultPort
	if h, p, ok := splitHostPort(cfg.redisAddr); ok {
		host, port = h, p
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	reader := bufio.NewReader(conn)
	if cfg.redisPass != "" {
		if err := writeRESP(conn, "AUTH", cfg.redisPass); err != nil {
			return err
		}
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		if strings.HasPrefix(line, "-") {
			return errors.New("AUTH rejected")
		}
	}
	return writeRESP(conn, "SHUTDOWN", "NOSAVE")
}

func writeRESP(w io.Writer, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len([]byte(arg)), arg)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// startChain 把整条链路交给 launch_local.py，并用实际驱动依赖的就绪事件推动
// 进度条——进度从不由时间估算。
func startChain(p paths, cfg config, lg *logger, pr progressReporter, opts options) error {
	prefix := p.pythonPrefix()
	if len(prefix) == 0 {
		return errors.New("找不到可用的 Python 解释器")
	}
	if !regularFile(p.launchScript) {
		return errors.New("启动编排脚本不存在：" + lg.rel(p.launchScript))
	}
	// 网关端口：基准可配 + 自动避让（外部占用跳过、本包会话复用）。选定值经
	// DFO_GATEWAY_PORT 传给 launch_local.py → dfolauncher → wireprobe → 客户端载荷。
	gwPort, err := resolveGatewayPort(p, cfg, lg)
	if err != nil {
		return err
	}
	if err := os.Setenv("DFO_GATEWAY_PORT", strconv.Itoa(gwPort)); err != nil {
		return err
	}
	if opts.lanHost != "" && gwPort != gatewayPort {
		return fmt.Errorf("频道端口 %d 已被占用", gatewayPort)
	}
	lg.line("gateway port = %d", gwPort)
	argv := append(append([]string{}, prefix...), p.launchScript)
	if opts.serverOnly {
		argv = append(argv, "--server-only")
	}

	type result struct {
		err  error
		text string
	}
	done := make(chan result, 1)
	go func() {
		text, err := runExternal(lg, "launch_local.py", p.serverDir, argv)
		done <- result{err: err, text: text}
	}()

	// 端口必须由本包对应服务监听，且启动脚本必须成功返回。
	pgRules := []killRule{{dir: p.pgBin, exact: []string{"postgres.exe"}}}
	redisRules := []killRule{{dir: p.redisBin, exact: []string{"redis-server.exe"}}}
	gatewayRules := gatewayKillRules(p, cfg)
	pgReady, redisReady, serverReady := p.storageDriver == "sqlite", p.storageDriver == "sqlite", false
	launchStart := time.Now()
	pendingSince := launchStart
	refreshReady := func() bool {
		pgNow, redisNow := true, true
		if p.storageDriver != "sqlite" {
			pgNow = ownedPortReachable(cfg.pgPort, pgRules)
			redisNow = ownedPortReachable(cfg.redisPort, redisRules)
		}
		gatewayNow := ownedPortReachable(gwPort, gatewayRules)
		if pgNow && !pgReady {
			pr.Set(pctPostgres)
			lg.line("ready: PostgreSQL on %d (package-owned)", cfg.pgPort)
			pendingSince = time.Now()
		}
		if redisNow && !redisReady {
			pr.Set(pctRedis)
			lg.line("ready: Redis on %d (package-owned)", cfg.redisPort)
			pendingSince = time.Now()
		}
		if gatewayNow && !serverReady {
			pr.Set(pctServer)
			lg.line("ready: gateway on %d (package-owned)", gwPort)
			pendingSince = time.Now()
		}
		pgReady, redisReady, serverReady = pgNow, redisNow, gatewayNow
		return pgNow && redisNow && gatewayNow
	}
	tick := 0
	for {
		refreshReady()
		select {
		case r := <-done:
			if r.err != nil {
				return fmt.Errorf("%w\n%s", r.err, strings.Join(lastLines(r.text, 12), "\n"))
			}
			// 启动链返回后等本包端口就绪：只凭真实信号——端口被本包监听，
			// 或对应进程已退出（此时端口永远不会来）。
			for !refreshReady() {
				if len(matchingProcesses(gatewayRules)) == 0 {
					return errors.New("启动链返回后网关进程已退出，本包服务端端口未就绪")
				}
				if p.storageDriver != "sqlite" {
					if len(matchingProcesses(pgRules)) == 0 {
						return errors.New("启动链返回后 PostgreSQL 进程已退出，端口未就绪")
					}
					if len(matchingProcesses(redisRules)) == 0 {
						return errors.New("启动链返回后 Redis 进程已退出，端口未就绪")
					}
				}
				time.Sleep(pollInterval)
			}
			if p.storageDriver == "sqlite" {
				return sqliteExistingStoreError(p.sqlitePath)
			}
			return nil
		case <-time.After(pollInterval):
			tick++
			// 网关装载期的真实子步骤：wireprobe 每备好一个数据域就往会话目录的
			// gateway.err 写一条标记日志，按已完成的具体步骤驱动进度条与细化提示，
			// 代替原来纯按秒爬升的假进度。
			bootLabel, bootPct, bootSteps, bootSeen := "", 0, 0, false
			if pgReady && redisReady && !serverReady {
				bootLabel, bootPct, bootSteps, bootSeen = gatewayBootMark(p, launchStart)
			}
			if tick%5 == 0 {
				// 秒级细化提示：正在等待谁 + 编排脚本 helper.out 里
				// 的真实子步骤（目录刷新/同步/网关监听/拉起客户端）。
				pr.Detail(chainDetail(p, launchStart, pendingSince,
					pgReady, redisReady, serverReady, bootLabel, bootSteps, bootSeen))
			}
			if !serverReady {
				switch {
				case bootSeen:
					// 具体域完成才推进；缓存、告警、重复行不消耗后续域的进度。
					pr.Set(bootPct)
				case tick%8 == 0:
					// 网关还没产出任何可识别标记时不动进度，只保持"在跑"的感知。
					pr.Creep(chainCreepCeiling(pgReady, redisReady))
				}
			} else if !opts.serverOnly {
				// 链路仍在等客户端出现，这一段的进度只作缓慢爬升。
				pr.Creep(pctClient - 1)
			}
		}
	}
}

// chainCreepCeiling 是各等待段的爬升上限：停在下个真实检查点前一格。
func chainCreepCeiling(pgReady, redisReady bool) int {
	switch {
	case !pgReady:
		return pctPostgres - 1
	case !redisReady:
		return pctRedis - 1
	default:
		// 网关装载段：还没读到任何数据域标记时就停在起点不动，不假装在推进。
		return pctStore
	}
}

// chainDetail 生成阶段内细化提示：当前等待的组件 + 网关装载标记（gateway.err
// 里 wireprobe 每备好一个数据域写一条）或 helper.out 最新标记（目录刷新、
// 地下城同步、网关监听、拉起客户端）+ 本段已等待秒数。
func chainDetail(p paths, launchStart, pendingSince time.Time, pgReady, redisReady, gwReady bool,
	bootLabel string, bootSteps int, bootSeen bool) string {
	var what string
	switch {
	case !pgReady:
		what = "PostgreSQL"
	case !redisReady:
		what = "Redis"
	case !gwReady:
		what = "游戏服务端"
	default:
		what = "客户端拉起"
	}
	elapsed := int(time.Since(pendingSince).Seconds())
	if pgReady && redisReady && !gwReady && bootSeen {
		if bootLabel == "" {
			bootLabel = "正在初始化网关进程"
		}
		return fmt.Sprintf("服务端装载 · %s（已完成 %d 项，%ds）", bootLabel, bootSteps, elapsed)
	}
	if sub := helperTailMark(p, launchStart); sub != "" {
		return fmt.Sprintf("正在等待%s · %s（%ds）", what, sub, elapsed)
	}
	return fmt.Sprintf("正在等待%s（%ds）", what, elapsed)
}

// helperTailMark 读当前会话目录 helper.out 的最后非空行，映射成一句中文
// 子步骤；找不到会话目录或行无可识别标记时返回空。
func helperTailMark(p paths, launchStart time.Time) string {
	line := helperTailLine(p, launchStart)
	if line == "" {
		return ""
	}
	switch {
	case strings.Contains(line, "[catalog-lock]"):
		return "刷新装备目录"
	case strings.Contains(line, "[live-catalog]"):
		return "校验装备目录"
	case strings.Contains(line, "[dungeon-catalog-sync]"):
		return "同步地下城目录"
	case strings.Contains(line, "Server listening"):
		return "网关已监听"
	case strings.Contains(line, "Client launch requested"):
		return "正在拉起客户端"
	case strings.Contains(line, "WARNING"), strings.Contains(line, "ERROR"):
		if len(line) > 48 {
			line = line[:48] + "…"
		}
		return line
	}
	return ""
}

// helperTailLine 定位本次启动生成的最新 roles_persist_* 会话目录，取
// helper.out 末尾 4KB 的最后一条非空行。
func helperTailLine(p paths, launchStart time.Time) string {
	root := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime")
	newest := newestSessionDirectory(root, launchStart.Add(-3*time.Second), "helper.out")
	if newest == "" {
		return ""
	}
	return fileTailLine(filepath.Join(newest, "helper.out"))
}

// Existing session directories are reused by the normal launcher. Rewriting
// a log does not update the directory's timestamp; select the actual log the
// caller consumes. With no specific name, error reporting uses all session logs.
func newestSessionDirectory(root string, notBefore time.Time, logNames ...string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	if len(logNames) == 0 {
		logNames = []string{"gateway.err", "helper.out", "client.log", "native-launch.err", "native-launch.out", "client-helper.err", "client-helper.out", "helper.err"}
	}
	var bestDir string
	var bestMod time.Time
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "roles_") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		for _, name := range logNames {
			info, err := os.Stat(filepath.Join(dir, name))
			if err != nil || info.ModTime().Before(notBefore) {
				continue
			}
			if bestDir == "" || info.ModTime().After(bestMod) {
				bestDir, bestMod = dir, info.ModTime()
			}
		}
	}
	return bestDir
}

// fileTailLine 返回文件末尾 sizeHint 字节内的最后一条非空行。
func fileTailLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() == 0 {
		return ""
	}
	const tail = 4096
	start := fi.Size() - tail
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return ""
	}
	buf, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(buf), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(lines[i]); s != "" {
			return s
		}
	}
	return ""
}

// waitForClient 以 DFO.exe 进程出现为「链路到达游戏」的判据，不设时间上限。
// 进程快照探测之外还认 client.log 的 ROOT_PID——宿主拉起客户端时先挂起创建，
// 这段窗口里镜像路径查询可能失败，快照会漏掉一个已经存在的 DFO.exe。唯一的
// 失败通道是真实信号：本包客户端拉起链（编排 Python/宿主/probe.exe）全部退出。
func waitForClient(p paths, pr progressReporter) ([]uint32, error) {
	waitStart := time.Now()
	helpersSeen := false
	tick := 0
	for {
		if pids := clientProcesses(p.clientDir); len(pids) > 0 {
			return pids, nil
		}
		mark, rootPid := clientLogMark(p, waitStart)
		if rootPid != 0 && pidAlive(rootPid) {
			return []uint32{rootPid}, nil
		}
		// 拉起链还活着吗：channel_probe 的便携 Python、宿主 dfolauncher、
		// 兜底 probe.exe 都在本包镜像内。见到过又全部消失且没有客户端，
		// 说明链路已终结但没交出客户端——失败，继续等没有意义。
		helpers := matchingProcesses(clientHelperRules(p))
		if len(helpers) > 0 {
			helpersSeen = true
		} else if helpersSeen {
			return nil, errors.New("客户端拉起链已退出，但没有看到 " + clientExe + "；常见原因是安全软件拦截 probe.exe，或客户端目录配置有误（详见会话目录 client-helper.err/client.log）")
		}
		tick++
		if tick%5 == 0 {
			elapsed := int(time.Since(waitStart).Seconds())
			if mark != "" {
				pr.Detail(fmt.Sprintf("正在启动游戏客户端 · %s（%ds）", mark, elapsed))
			} else {
				pr.Detail(fmt.Sprintf("正在等待 %s 进程出现（%ds）", clientExe, elapsed))
			}
		}
		pr.Creep(pctClientMax)
		time.Sleep(pollInterval)
	}
}

// clientHelperRules 匹配本包客户端拉起链上可能出现的进程：编排的便携 Python、
// Go 宿主 dfolauncher 与 C++ 兜底 probe.exe（按镜像归属判定，不数包外同名程序）。
func clientHelperRules(p paths) []killRule {
	return []killRule{{
		dir:   p.serverDir,
		exact: []string{"python.exe", "pythonw.exe", "dfolauncher.exe", "probe.exe"},
	}}
}

// clientLogMark 读本次会话 client.log（客户端宿主日志）的标记行，返回最近的
// 中文子步骤与已见到的 ROOT_PID。文件由宿主在拉起客户端时截断重写；早于本轮
// 等待的旧文件不算数。
func clientLogMark(p paths, waitStart time.Time) (label string, rootPid uint32) {
	root := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime")
	dir := newestSessionDirectory(root, waitStart.Add(-3*time.Second), "client.log")
	if dir == "" {
		return "", 0
	}
	path := filepath.Join(dir, "client.log")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.Contains(line, "ROOT_PID "):
			fields := strings.Fields(line)
			if n, convErr := strconv.ParseUint(fields[len(fields)-1], 10, 32); convErr == nil {
				rootPid = uint32(n)
				label = "客户端进程已创建，正在初始化"
			}
		case strings.Contains(line, "SYNTHETIC_TEST_ARGUMENTS"):
			label = "登录载荷已就绪，正在拉起客户端进程"
		case strings.Contains(line, "WRAPPER_HOST"):
			label = "客户端宿主已接管"
		case strings.Contains(line, "WRAPPER_ERROR"),
			strings.Contains(line, "WRAPPER_ATTACH_ERROR"),
			strings.Contains(line, "CREATE_ERROR"):
			if len(line) > 48 {
				line = line[:48] + "…"
			}
			label = line
		case strings.Contains(line, "HOST WFP"):
			if strings.Contains(line, "未安装") {
				label = "网络隔离不可用，按兼容模式拉起"
			} else {
				label = "网络隔离已就绪"
			}
		}
	}
	return label, rootPid
}

// shutdown 是客户端退出后的收尾，每一步都写日志。
// 客户端既已退出，本包网关与助手进程不再服务：直接按镜像归属结束——
// SQLite 事务保证进程被结束时已提交/回滚原子完成，没有「不自停」的
// 确定性信号可等，计时宽限只是延迟同一个结果。
func shutdown(p paths, cfg config, lg *logger, pr progressReporter) error {
	gwPort, _ := findGatewaySession(p, cfg) // 本次实际会话端口（可能已自动避让）；下面等它退出

	// 先收掉自己起的脚本源后台预扫：它不属于服务端进程族，漏掉就会变成
	// 启动器退出后仍在扫描 565 万条目的孤儿（2026-10-17 实测残留半小时）。
	stopPrefetchScriptSync(lg)

	for _, rule := range append(runKillRules(p), gatewayKillRules(p, cfg)...) {
		if survivors := matchingProcesses([]killRule{rule}); len(survivors) > 0 {
			terminateProcesses(survivors, lg)
		}
	}
	if err := stopStorage(p, cfg, lg); err != nil {
		lg.line("shutdown: storage graceful stop notice: %v", err)
	}
	for _, rule := range storageKillRules(p) {
		if survivors := matchingProcesses([]killRule{rule}); len(survivors) > 0 {
			terminateProcesses(survivors, lg)
		}
	}
	if busy := waitPortsClosed(p.storagePorts(), p.serverDir); len(busy) > 0 {
		lg.line("shutdown: ports still busy: %s", strings.Join(describePorts(busy), "；"))
		return errors.New("环境停止后仍有端口占用：\n" + strings.Join(describePorts(busy), "\n"))
	}
	if port, up := findGatewaySession(p, cfg); up {
		return fmt.Errorf("环境停止后本包网关仍在监听 %d", port)
	}
	if gwPort == 0 {
		gwPort = p.gatewayBasePort()
	}
	lg.line("shutdown: ports released (%s)", portList(append(p.storagePorts(), gwPort)))
	return nil
}

// runInitStore 初始化一个新的存储。它只做一件事：在 local.json 与 pgdata 都
// 不存在时，把 bootstrap_local.py 交给本包的 PostgreSQL/Redis 组件去建库。
// 已有存储时一律拒绝——重新初始化会丢掉全部存档。
func runInitStore(p paths, lg *logger) int {
	if p.storageDriver == "sqlite" {
		return initSQLiteStore(p, lg)
	}
	script := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "scripts", "bootstrap_local.py")
	if !regularFile(script) {
		fail(lg, "缺少建库脚本 bootstrap_local.py。", lg.rel(script))
		return 1
	}
	var blockers []string
	if regularFile(p.storageCfg) {
		blockers = append(blockers, "存储配置已存在："+filepath.ToSlash(p.storageCfg))
	}
	if dirExists(p.pgdataDir) {
		blockers = append(blockers, "数据目录已存在："+filepath.ToSlash(p.pgdataDir))
	}
	if len(blockers) > 0 {
		fail(lg, "已有存储，拒绝重新初始化（重新初始化会丢掉全部存档）。",
			strings.Join(blockers, "\n")+"\n已有存档请恢复原路径；本入口不会覆盖或重建。")
		return 1
	}
	for _, dep := range []string{
		filepath.Join(p.pgBin, "initdb.exe"),
		filepath.Join(p.pgBin, "pg_ctl.exe"),
		filepath.Join(p.pgBin, "createdb.exe"),
		filepath.Join(p.redisBin, "redis-server.exe"),
	} {
		if !regularFile(dep) {
			fail(lg, "缺少存储组件："+filepath.ToSlash(dep),
				"Server\\tools 下的 PostgreSQL 与 Redis 便携组件不在版本控制内，需先取得。")
			return 1
		}
	}
	prefix := p.pythonPrefix()
	if len(prefix) == 0 {
		fail(lg, "找不到可用的 Python 解释器。", "")
		return 1
	}
	argv := append(append([]string{}, prefix...), script,
		"--postgres-bin", p.pgBin,
		"--redis-bin", p.redisBin,
		"--postgres-port", strconv.Itoa(p.pgPort),
		"--redis-port", strconv.Itoa(p.redisPort),
	)
	if _, err := runExternal(lg, "bootstrap_local.py", p.serverDir, argv); err != nil {
		fail(lg, "存储初始化失败。", err.Error())
		return 1
	}
	lg.line("init-store: storage initialized")
	return 0
}

func runStop(p paths, cfg config, lg *logger) {
	pr := openPanelIfNeeded("115US 本地环境 · 停止", options{}, lg)
	defer pr.Close()
	pr.Stage("正在停止本地环境")
	pr.Set(30)
	if err := shutdown(p, cfg, lg, pr); err != nil {
		pr.Close()
		fail(lg, "本地环境停止未完成。", err.Error())
		return
	}
	pr.Stage("环境已停止")
	pr.Set(pctDone)
	pr.Close()
	lg.line("stop: environment stopped, ports released")
}

// recentSessionLog 汇总最近一次会话的错误文件，供失败对话框指路。
func recentSessionLog(p paths) string {
	root := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime")
	newest := newestSessionDirectory(root, time.Time{})
	if newest == "" {
		return "（没有会话日志目录）"
	}
	var lines []string
	for _, name := range []string{"native-launch.err", "native-launch.out", "client-helper.err", "client-helper.out", "helper.err", "helper.out", "client.log", "gateway.err"} {
		path := filepath.Join(newest, name)
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			continue
		}
		lines = append(lines, name+":")
		for _, line := range lastLines(string(raw), 4) {
			lines = append(lines, "  "+line)
		}
	}
	if len(lines) == 0 {
		return newest
	}
	return newest + "\n" + strings.Join(lines, "\n")
}

// lastLines 取文本末尾的若干非空行，供失败对话框与日志尾部引用。
func lastLines(text string, limit int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	all := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	out := make([]string, 0, len(all))
	for _, line := range all {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// ---------------------------------------------------------------- 外部程序

// runExternal 运行一个外部程序直到它自己退出，把它自己的原始输出按 out: 前缀
// 写进日志，窗口里一句都不显示。不设执行时限——计时器只会把正常推进的工作
// 掐死；要中止由外层结束子进程，不靠计时器。
func runExternal(lg *logger, tag, dir string, argv []string) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("空命令")
	}
	lg.line("run %s %s", tag, lg.relArgs(argv[1:]))
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Start(); err != nil {
		lg.line("run %s start failed: %v", tag, err)
		return "", err
	}
	err := cmd.Wait()
	text := stdout.String() + stderr.String()
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimRight(line, "\r"); strings.TrimSpace(trimmed) != "" {
			lg.line("out: %s", trimmed)
		}
	}
	lg.line("run %s exit=%v", tag, err)
	return text, err
}
