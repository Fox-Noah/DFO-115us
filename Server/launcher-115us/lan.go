package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

const (
	lanHostIP  = "192.168.1.2"
	lanGuestIP = "192.168.1.3"
)

type lanRole uint8

const (
	lanRoleUnknown lanRole = iota
	lanRoleHost
	lanRoleGuest
)

// detectLANRole 自动识别这套固定双机配置中的主机或客机。
func detectLANRole() (lanRole, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return lanRoleUnknown, err
	}
	found := map[string]bool{}
	for _, address := range addresses {
		ip, _, _ := net.ParseCIDR(address.String())
		if ip != nil {
			found[ip.String()] = true
		}
	}
	if found[lanHostIP] {
		return lanRoleHost, nil
	}
	if found[lanGuestIP] {
		return lanRoleGuest, nil
	}
	return lanRoleUnknown, fmt.Errorf("本机地址不是 %s（主机）或 %s（客机）", lanHostIP, lanGuestIP)
}

func validateLANOptions(opts options) error {
	if opts.lanHost == "" && opts.lanJoin == "" {
		return nil
	}
	if opts.lanHost != "" && opts.lanJoin != "" || opts.check || opts.cleanOnly || opts.stop || opts.initStore || (opts.lanJoin != "" && opts.serverOnly) {
		return fmt.Errorf("开服和加入不能与其他运行模式同时使用")
	}
	host := opts.lanHost
	if host == "" {
		host = opts.lanJoin
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil || ip.String() != host || !ip.IsPrivate() {
		return fmt.Errorf("该模式需要私有 IPv4 地址")
	}
	return nil
}

func configureLANHost(host string) error {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	found := false
	for _, address := range addresses {
		ip, _, _ := net.ParseCIDR(address.String())
		if ip != nil && ip.String() == host {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("本机没有配置地址 %s", host)
	}
	for key, value := range map[string]string{
		"DFO_GATEWAY_PORT": strconv.Itoa(gatewayPort), "DFO_ACCOUNT_AUTH": "1",
		"DFO_ACCOUNT_LISTEN":   net.JoinHostPort(host, "7301"),
		"DFO_GAME_LISTEN":      net.JoinHostPort(host, "55000"),
		"DFO_ADVERTISE_HOST":   host,
		"DFO_PARTY_RELAY_HOST": host,
	} {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}

// configureLANFirewall 只允许本机与指定客机访问本机局域网服务端端口。
// DNF_Start 启动时已经按现有生命周期要求取得管理员权限。
func configureLANFirewall(gateway string) error {
	if !regularFile(gateway) {
		return fmt.Errorf("服务端程序不存在：%s", gateway)
	}
	rules := []struct {
		name, protocol, ports string
	}{
		{"DFO115US-LAN-TCP", "TCP", "7001,7301"},
		{"DFO115US-LAN-TCP-RELAY", "TCP", "20000"},
		{"DFO115US-LAN-GAME", "TCP", "55000-55050"},
		{"DFO115US-LAN-UDP", "UDP", "20000-20999"},
	}
	for _, rule := range rules {
		_, _ = captureCommand("netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+rule.name)
	}
	for _, rule := range rules {
		args := []string{
			"advfirewall", "firewall", "add", "rule",
			"name=" + rule.name, "dir=in", "action=allow", "enable=yes",
			"program=" + gateway, "profile=any", "protocol=" + rule.protocol,
			"localport=" + rule.ports, "localip=" + lanHostIP, "remoteip=" + lanHostIP + "," + lanGuestIP,
		}
		output, err := captureCommand("netsh.exe", args...)
		if err != nil {
			return fmt.Errorf("添加防火墙规则 %s 失败：%w: %s", rule.name, err, strings.TrimSpace(output))
		}
	}
	return nil
}

func withLANHostEnvironment(run func() error) error {
	keys := []string{
		"DFO_GATEWAY_PORT", "DFO_ACCOUNT_AUTH", "DFO_ACCOUNT_LISTEN",
		"DFO_GAME_LISTEN", "DFO_ADVERTISE_HOST", "DFO_PARTY_RELAY_HOST",
		// 在线 GM 桥必须随游戏服务一起开：网关不开它，GM 后台就只能进维护模式。
		"DFO_LOCAL_GM",
	}
	type priorValue struct {
		value string
		set   bool
	}
	prior := make(map[string]priorValue, len(keys))
	for _, key := range keys {
		value, set := os.LookupEnv(key)
		prior[key] = priorValue{value: value, set: set}
	}
	defer func() {
		for _, key := range keys {
			if v := prior[key]; v.set {
				_ = os.Setenv(key, v.value)
			} else {
				_ = os.Unsetenv(key)
			}
		}
	}()
	// profile 缺省就是 true，这里显式钉住，避免外部环境把开关改成 0 后
	// 网关静默关掉在线桥、GM 工作台永远只能维护模式。
	if err := os.Setenv("DFO_LOCAL_GM", "1"); err != nil {
		return err
	}
	if err := configureLANHost(lanHostIP); err != nil {
		return err
	}
	return run()
}
