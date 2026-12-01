package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// gatewayPorts.go —— 网关端口段（基准 .. 基准+31）的自动避让。
//
// 基准端口：DFO_GATEWAY_PORT（启动器显式传入）> <server>/server/launcher.local.json
// 的 gateway_port > 默认 7001。外部程序占住基准口不再阻止启动（业主 2026-10-14：
// 多个版本共存时 7001 可能被别的版本占用）：本包启动链从基准向上找第一个
// 「空闲或本包会话」的口，选定值经 DFO_GATEWAY_PORT 传给
// launch_local.py → dfolauncher → wireprobe → 客户端载荷，全链一致。

// gatewayPortScanLimit 是自动避让的候选数量：base .. base+gatewayPortScanLimit-1。
const gatewayPortScanLimit = 32

// gatewayBasePort 解析基准端口：DFO_GATEWAY_PORT > launcher.local.json 的
// gateway_port > 默认 7001。
func (p paths) gatewayBasePort() int {
	if raw := strings.TrimSpace(os.Getenv("DFO_GATEWAY_PORT")); raw != "" {
		if port, err := strconv.Atoi(raw); err == nil && port >= 1 && port <= 65535 {
			return port
		}
	}
	if p.serverDir != "" {
		if local, err := readJSONMap(filepath.Join(p.serverDir, "server", "launcher.local.json")); err == nil {
			if port, ok := jsonPortValue(local["gateway_port"]); ok {
				return port
			}
		}
	}
	return gatewayPort
}

// jsonPortValue 把 JSON 标量转成合法端口号；其他形态一律不接受。
func jsonPortValue(v any) (int, bool) {
	if n, ok := v.(float64); ok && n == float64(int(n)) && n >= 1 && n <= 65535 {
		return int(n), true
	}
	return 0, false
}

// gatewayCandidates 返回端口段的全部候选（升序）。
func gatewayCandidates(base int) []int {
	ports := make([]int, 0, gatewayPortScanLimit)
	for i := 0; i < gatewayPortScanLimit; i++ {
		ports = append(ports, base+i)
	}
	return ports
}

// classifyOwners 判断某端口的监听者是否全部属于本包网关。
// 返回 (own=true) 或第一个包外占用者的 (pid, image)（用于日志），或探测错误。
func classifyOwners(owners map[uint32][]int, rules []killRule) (own bool, foreignPID uint32, foreignImage string, err error) {
	for pid := range owners {
		image, ierr := processImagePath(pid)
		if ierr != nil {
			return false, 0, "", ierr
		}
		if !listenerOwned(image, rules) {
			return false, pid, image, nil
		}
	}
	return true, 0, "", nil
}

// findGatewaySession 在端口段里找正在运行（或残留）的本包网关，供复用/就绪判定。
func findGatewaySession(p paths, cfg config) (int, bool) {
	ports := gatewayCandidates(p.gatewayBasePort())
	listeners, err := portListeners(ports)
	if err != nil || len(listeners) == 0 {
		return 0, false
	}
	byPort := make(map[int]map[uint32][]int)
	for pid, ownedPorts := range listeners {
		for i, port := range ownedPorts {
			if byPort[port] == nil {
				byPort[port] = make(map[uint32][]int)
			}
			byPort[port][pid] = ownedPorts[i : i+1]
		}
	}
	rules := gatewayKillRules(p, cfg)
	for _, port := range ports {
		owners := byPort[port]
		if len(owners) == 0 {
			continue
		}
		if own, _, _, cerr := classifyOwners(owners, rules); cerr == nil && own {
			return port, true
		}
	}
	return 0, false
}

// reclaimGatewayRange 回收端口段里的本包残留；外部占用只记录、留给自动避让。
// 段内至少有一个端口可用（空闲或回收后释放）则返回 nil；整段不可用才是错误。
func reclaimGatewayRange(p paths, cfg config, lg *logger) error {
	base := p.gatewayBasePort()
	rules := gatewayKillRules(p, cfg)
	usable := false
	for _, port := range gatewayCandidates(base) {
		owners, err := portListeners([]int{port})
		if err != nil {
			return err
		}
		if len(owners) == 0 {
			usable = true
			continue
		}
		own, pid, image, err := classifyOwners(owners, rules)
		if err != nil {
			return err
		}
		if !own {
			lg.line("clean: 网关端口 %d 被外部程序占用（PID %d：%s）；保留，启动时自动避让", port, pid, image)
			continue
		}
		for opid := range owners {
			if err := stopPortListener(opid, owners[opid], rules, lg); err != nil {
				return err
			}
		}
		if left, err := portListeners([]int{port}); err == nil && len(left) == 0 {
			usable = true
		}
	}
	if !usable {
		return fmt.Errorf("网关端口段 %d..%d 全部被占用，无法启动", base, base+gatewayPortScanLimit-1)
	}
	return nil
}

// resolveGatewayPort 选定本次会话的网关端口：段内第一个「空闲或本包监听（复用）」的口。
// 选定值由 startChain 写入 DFO_GATEWAY_PORT，供全链消费。
func resolveGatewayPort(p paths, cfg config, lg *logger) (int, error) {
	base := p.gatewayBasePort()
	rules := gatewayKillRules(p, cfg)
	for _, port := range gatewayCandidates(base) {
		owners, err := portListeners([]int{port})
		if err != nil {
			return 0, err
		}
		if len(owners) == 0 {
			if port != base {
				lg.line("gateway port: 基准 %d 不可用，自动避让到 %d", base, port)
			}
			return port, nil
		}
		own, pid, image, err := classifyOwners(owners, rules)
		if err != nil {
			return 0, err
		}
		if own {
			if port != base {
				lg.line("gateway port: 复用本包会话于 %d（基准 %d 被占用）", port, base)
			}
			return port, nil
		}
		lg.line("gateway port: %d 被外部程序占用（PID %d：%s），跳过", port, pid, image)
	}
	return 0, fmt.Errorf("网关端口段 %d..%d 全部被占用，无法启动", base, base+gatewayPortScanLimit-1)
}
