package main

import "testing"

// TestGMPhaseExposedInState 验证 GM 后台阶段通过 state 下发给前端：
// GM 工作台靠 gmPhase 判断「正在准备 / 已就绪 / 失败」，不再靠阻塞式调用。
func TestGMPhaseExposedInState(t *testing.T) {
	c := &coreServer{role: lanRoleHost}
	if got := c.state()["gmPhase"]; got != "idle" {
		t.Fatalf("initial gmPhase: got %v, want idle", got)
	}

	c.gm.mu.Lock()
	c.gm.phase = "starting"
	c.gm.message = "正在准备 GM 数据，首次读取物品目录约一分钟…"
	c.gm.mu.Unlock()
	st := c.state()
	if got := st["gmPhase"]; got != "starting" {
		t.Fatalf("gmPhase: got %v, want starting", got)
	}
	if got := st["gmReady"]; got != false {
		t.Fatalf("gmReady while starting: got %v, want false", got)
	}
	if got := st["gmMessage"]; got != "正在准备 GM 数据，首次读取物品目录约一分钟…" {
		t.Fatalf("gmMessage: got %v", got)
	}

	c.gm.mu.Lock()
	c.gm.phase = "ready"
	c.gm.message = "在线 GM 已就绪 · 可发物品、金币/点券与等级"
	c.gm.mu.Unlock()
	if got := c.state()["gmReady"]; got != true {
		t.Fatalf("gmReady after ready: got %v, want true", got)
	}
}

// TestServiceReadyIgnoresActiveClient 验证 serviceReady 与 canLogin 分离：
// 玩家在游戏里（客户端已启动）时 canLogin 为 false，但服务端仍在线，
// GM 工作台必须还能连上。
func TestServiceReadyIgnoresActiveClient(t *testing.T) {
	c := &coreServer{role: lanRoleHost}
	c.setStatus("ready", "连接已就绪", true)
	c.mu.Lock()
	c.serviceReady = true // 服务端在线，与登录表单的 canLogin 分开存
	c.mu.Unlock()

	if got := c.state()["serviceReady"]; got != true {
		t.Fatalf("serviceReady: got %v, want true", got)
	}
	if got := c.state()["canLogin"]; got != true {
		t.Fatalf("canLogin before client: got %v, want true", got)
	}

	c.mu.Lock()
	c.clientActive = true
	c.mu.Unlock()
	if got := c.state()["serviceReady"]; got != true {
		t.Fatalf("serviceReady with client running: got %v, want true", got)
	}
	if got := c.state()["canLogin"]; got != false {
		t.Fatalf("canLogin with client running: got %v, want false", got)
	}
}
