package launcher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// portselect.go 实现「网关端口自动避让」：基准端口可配 + 向上找第一个空闲口。
//
// 背景（业主 2026-10-14）：多个版本（115US / 90 等）常驻同一台机器时 7001 会被别的
// 版本占用；网关端口不再写死：基准取 DFO_GATEWAY_PORT > launcher.local.json 的
// gateway_port > 默认 7001，启动时从基准向上找第一个未被监听的口。
// 选定值经 DFO_GATEWAY_PORT 传遍全链：wireprobe 的频道目录监听（channelrefresh.Load
// 覆盖 Listen 的端口部分）、客户端启动载荷（channel_probe.py / clientrun 读 run.json
// 的 gateway_port），以及启动器自己的就绪检查。

// GatewayPortScanLimit 是自动避让的候选数量：base .. base+GatewayPortScanLimit-1。
const GatewayPortScanLimit = 32

// ResolveGatewayPort 决定本次会话的网关端口（只读，可安全用于 --check/--dry-run）。
// source 说明取值理由（日志用）：environment / base free / avoidance。
func ResolveGatewayPort(root string) (port int, source string, err error) {
	if raw := strings.TrimSpace(os.Getenv("DFO_GATEWAY_PORT")); raw != "" {
		p, perr := strconv.Atoi(raw)
		if perr != nil || p < 1 || p > 65535 {
			return 0, "", fmt.Errorf("DFO_GATEWAY_PORT 无效：%q", raw)
		}
		return p, "environment", nil
	}
	base := gatewayPortSetting(root)
	for i := 0; i < GatewayPortScanLimit; i++ {
		p := base + i
		if !PortListening(p, portProbeTimeout) {
			if i == 0 {
				return p, fmt.Sprintf("base %d free", base), nil
			}
			return p, fmt.Sprintf("base %d busy, avoided to %d", base, p), nil
		}
	}
	return 0, "", fmt.Errorf("网关端口段 %d..%d 全部被占用；请释放端口或修改 launcher.local.json 的 gateway_port",
		base, base+GatewayPortScanLimit-1)
}

// gatewayPortSetting 宽容读取 launcher.local.json 的 gateway_port；缺失/非法时回退默认值。
func gatewayPortSetting(root string) int {
	raw, err := os.ReadFile(filepath.Join(root, "server", "launcher.local.json"))
	if err != nil {
		return GatewayPort
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) // 容忍 UTF-8 BOM
	var settings struct {
		GatewayPort int `json:"gateway_port"`
	}
	if json.Unmarshal(raw, &settings) != nil || settings.GatewayPort < 1 || settings.GatewayPort > 65535 {
		return GatewayPort
	}
	return settings.GatewayPort
}

// GatewaySessionPort 报告端口段（GatewayPortsForRoot(root)）内【本包】网关的监听
// 端口与是否在听：监听进程的镜像必须位于 <root>/server/work/dfo-lan/bin 之下且名为
// wireprobe*.exe。包外程序（其他版本服务端等）占着候选端口不算"本包网关"——这正是
// 多版本共存时 stop / 备份守卫不能误报的关键。核对失败（netstat 执行失败、进程镜像
// 读取失败）时保守当作"可能在跑"：宁可多报，不能错报"已停止"。
func GatewaySessionPort(root string) (int, bool) {
	ports := GatewayPortsForRoot(root)
	owners, err := netstatListenerOwners(ports)
	if err != nil {
		for _, port := range ports {
			if PortListening(port, portProbeTimeout) {
				return port, true
			}
		}
		return 0, false
	}
	binDir := filepath.Join(root, "server", "work", "dfo-lan", "bin")
	best := 0
	for pid, held := range owners {
		image, ierr := processImageForPID(pid)
		if ierr != nil {
			// 读不到镜像：无法排除是本包残留，保守计入。
			best = minPortInto(best, held)
			continue
		}
		if imageOwnedByGateway(binDir, image) {
			best = minPortInto(best, held)
		}
	}
	return best, best != 0
}

// imageOwnedByGateway 判断监听者镜像是否属于本包网关：目录在 binDir 之下（含其
// 子目录）且文件名为 wireprobe*.exe。与启动器端 launcher-115us 的归属规则一致。
func imageOwnedByGateway(binDir, image string) bool {
	dir := strings.ToLower(filepath.Clean(filepath.Dir(image)))
	root := strings.ToLower(filepath.Clean(binDir))
	if dir != root && !strings.HasPrefix(dir, root+string(filepath.Separator)) {
		return false
	}
	base := strings.ToLower(filepath.Base(image))
	return strings.HasPrefix(base, "wireprobe") && strings.HasSuffix(base, ".exe")
}

func minPortInto(best int, ports []int) int {
	for _, port := range ports {
		if best == 0 || port < best {
			best = port
		}
	}
	return best
}

// parseNetstatListeners 从 netstat -ano 输出里取出 wanted 端口的 LISTENING 行，
// 汇成 {pid: 端口列表}。纯函数：解析与执行分离，便于测试（执行包装见各平台文件）。
func parseNetstatListeners(output string, ports []int) map[uint32][]int {
	wanted := make(map[int]bool, len(ports))
	for _, port := range ports {
		wanted[port] = true
	}
	owners := make(map[uint32][]int)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 5 || fields[0] != "TCP" || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		colon := strings.LastIndexByte(fields[1], ':')
		if colon < 0 {
			continue
		}
		port, err := strconv.Atoi(fields[1][colon+1:])
		if err != nil || !wanted[port] {
			continue
		}
		pid, err := strconv.ParseUint(fields[4], 10, 32)
		if err != nil || pid == 0 {
			continue
		}
		already := false
		for _, previous := range owners[uint32(pid)] {
			if previous == port {
				already = true
				break
			}
		}
		if !already {
			owners[uint32(pid)] = append(owners[uint32(pid)], port)
		}
	}
	return owners
}

// GatewayPortsForRoot 返回该部署下的网关端口候选段（DFO_GATEWAY_PORT >
// launcher.local.json 的 gateway_port > 默认 7001，共 32 个）。供「服务端是否
// 在跑」这类守卫做端口段判定使用。
func GatewayPortsForRoot(root string) []int {
	base := GatewayPort
	if raw := strings.TrimSpace(os.Getenv("DFO_GATEWAY_PORT")); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p >= 1 && p <= 65535 {
			base = p
		}
	} else {
		base = gatewayPortSetting(root)
	}
	ports := make([]int, 0, GatewayPortScanLimit)
	for i := 0; i < GatewayPortScanLimit; i++ {
		ports = append(ports, base+i)
	}
	return ports
}
