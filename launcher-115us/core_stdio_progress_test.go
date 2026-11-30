package main

import (
	"testing"
)

// TestCoreProgressState 验证服务启动进度能写入 state 并以下发百分比暴露给前端。
func TestCoreProgressState(t *testing.T) {
	c := &coreServer{role: lanRoleHost, phase: "ready", message: "就绪，点击开始游戏即可进入"}

	c.setStatusWithProgress("checking", "正在检查服务", false, 8)
	if got := c.state()["progress"]; got != float64(8) {
		t.Fatalf("progress after set=8: got %v, want 8", got)
	}
	if got := c.state()["phase"]; got != "checking" {
		t.Fatalf("phase: got %v, want checking", got)
	}

	c.setStatusWithProgress("checking", "正在启动服务", false, 52)
	if got := c.state()["progress"]; got != float64(52) {
		t.Fatalf("progress after set=52: got %v, want 52", got)
	}

	c.setStatusWithProgress("checking", "网关数据装载完成", false, 94)
	if got := c.state()["progress"]; got != float64(94) {
		t.Fatalf("progress after set=94: got %v, want 94", got)
	}
}

// TestSetStatusKeepsProgress 验证普通 setStatus 不改变已有进度值（progress<0 语义）。
func TestSetStatusKeepsProgress(t *testing.T) {
	c := &coreServer{role: lanRoleHost}
	c.setStatusWithProgress("checking", "正在启动服务", false, 40)
	c.setStatus("ready", "连接已就绪", true)
	if got := c.state()["progress"]; got != float64(40) {
		t.Fatalf("progress should stay 40 after setStatus: got %v", got)
	}
	if got := c.state()["canLogin"]; got != true {
		t.Fatalf("canLogin: got %v, want true", got)
	}
}

// TestStateClientVersionNoIP 验证下发的 clientVersion 不再带主机/客机 IP。
func TestStateClientVersionNoIP(t *testing.T) {
	for _, role := range []lanRole{lanRoleHost, lanRoleGuest} {
		c := &coreServer{role: role}
		got, _ := c.state()["clientVersion"].(string)
		if got != "115US" {
			t.Fatalf("clientVersion for role %v: got %q, want 115US", role, got)
		}
	}
}
