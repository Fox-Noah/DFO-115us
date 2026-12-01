package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// gatewayBasePort 的优先级：DFO_GATEWAY_PORT > launcher.local.json > 默认 7001。
func TestGatewayBasePortPrecedence(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "7100")
	p := paths{serverDir: t.TempDir()}
	if got := p.gatewayBasePort(); got != 7100 {
		t.Fatalf("env 优先失败：%d", got)
	}

	t.Setenv("DFO_GATEWAY_PORT", "")
	if got := p.gatewayBasePort(); got != gatewayPort {
		t.Fatalf("缺配置应回退默认基准：%d", got)
	}

	if err := os.MkdirAll(filepath.Join(p.serverDir, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.serverDir, "server", "launcher.local.json"),
		[]byte(`{"gateway_port": 7020}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := p.gatewayBasePort(); got != 7020 {
		t.Fatalf("配置基准失败：%d", got)
	}
}

// 非法配置值（字符串/越界）一律回退默认，不把坏值带进链路。
func TestGatewayBasePortRejectsBadValues(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "")
	p := paths{serverDir: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(p.serverDir, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.serverDir, "server", "launcher.local.json"),
		[]byte(`{"gateway_port": "7001"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := p.gatewayBasePort(); got != gatewayPort {
		t.Fatalf("字符串值应回退默认：%d", got)
	}
}

// 候选段：32 个、升序、从基准起。
func TestGatewayCandidates(t *testing.T) {
	got := gatewayCandidates(7001)
	want := make([]int, 0, gatewayPortScanLimit)
	for i := 0; i < gatewayPortScanLimit; i++ {
		want = append(want, 7001+i)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("候选段 = %v\nwant %v", got, want)
	}
}

// jsonPortValue：只接受合法整数端口。
func TestJSONPortValue(t *testing.T) {
	if port, ok := jsonPortValue(float64(7001)); !ok || port != 7001 {
		t.Fatalf("7001 应合法：%d %v", port, ok)
	}
	if _, ok := jsonPortValue("7001"); ok {
		t.Fatal("字符串不应合法")
	}
	if _, ok := jsonPortValue(float64(7001.5)); ok {
		t.Fatal("小数不应合法")
	}
	if _, ok := jsonPortValue(float64(70000)); ok {
		t.Fatal("越界不应合法")
	}
}
