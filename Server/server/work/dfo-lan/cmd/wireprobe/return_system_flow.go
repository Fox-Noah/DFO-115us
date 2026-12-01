package main

// 回归系统（RETURN SYSTEM）的 wireprobe 接线，移植自本地 cross_domain.go
// 的 CMD1759 段。状态所有权留在 internal/returnsys；本文件只负责把请求与
// 已提交的业务事件翻译成发包计划。
//
// 与本地一致：国服的 NOTI1800/1802 线上是 zlib 流，而既有出站路径按解压
// 后的业务体直接下发（客户端消费者看到同一布局）；NOTI1799/NOTI1972 未
// 建模，登录快照因此少这两份——登记为已知缺口，不用假包填补。
//
// 顺序证据：C-回归系统-20260921.md §6（先 1802 再同号应答；请求窗口无
// 1800/1970）；进度变化 1800 → 1970，Notice 为 nil 时不得发。

import (
	"context"
	"dfolan/internal/game/protocol"
	"dfolan/internal/returnsys"
	"errors"
	"time"
)

// cmd1759 与 noti 1759 是两张独立号表上的不同包：只有 kind=1（cmd 应答
// 通道）的才是本处理器的对象。
const returnSystemCommand = 1759

// cmd1759Packets 执行一次 CMD1759。
//
// 同一命令号承载两类语义，按请求的 u32 页签分流（gf115-20260924 实测）：
//   - 页签 0x900 → 回归系统开窗，走 returnsys 状态所有者；
//   - 其他页签（已证 0xe80）→ 窗口条目"标记已看"：客户端查看 CharBG 条目后
//     逐条上报，官服应答 {1, 页签&~0xFF, 条目回显, u64 戳, 补零}。应答错形状
//     （例如回归系统的结果位 0）会让装备窗 CharBG 的 infomation_new 徽标
//     永远无法消除。
func (client *gameConnection) cmd1759Packets(p []byte) ([]outboundPacket, error) {
	req, e := protocol.DecodeReturnSystemRequest(p)
	if e != nil {
		// 请求字段没解出来就无从回显，用结果位 0 的应答明确拒绝。
		return []outboundPacket{{"return_system_refused", 1, returnSystemCommand, protocol.ReturnSystemRefused(protocol.ReturnSystemRequest{})}}, nil
	}
	if req.SelectorA != protocol.CharacViewEntryPageReturnSystem {
		return []outboundPacket{{"characview_entry_marked", 1, returnSystemCommand, protocol.CharacViewEntryAck(protocol.CharacViewEntryMark{Page: req.SelectorA, Entry: req.SelectorB})}}, nil
	}
	if client.accountReturnSystem() == nil || client.worldState == nil || client.worldState.role.ID == 0 {
		return []outboundPacket{{"return_system_refused", 1, returnSystemCommand, protocol.ReturnSystemRefused(req)}}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, e := client.accountReturnSystem().Open(ctx, client.worldState.role.ID, req)
	if e != nil {
		return nil, e
	}
	plan := make([]outboundPacket, 0, 2)
	if res.SendGuide {
		plan = append(plan, outboundPacket{"return_system_guide", 0, 1802, res.Guide})
	}
	return append(plan, outboundPacket{"return_system_open_ack", 1, returnSystemCommand, res.Ack}), nil
}

// returnSystemEventPackets 提交一个已经成功的业务动作并返回
// NOTI1800 → NOTI1970。ErrNoMissionRule / ErrUnknownMission /
// ErrDuplicateEvent 表示"这次行为没有推进任何回归任务"，是正常结果，
// 不发通知也不报错；真正的仓储失败才回错误。
func (client *gameConnection) returnSystemEventPackets(characterID int64, ev returnsys.Event) ([]outboundPacket, error) {
	if client.accountReturnSystem() == nil || characterID <= 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, e := client.accountReturnSystem().ApplyEvent(ctx, characterID, ev)
	switch {
	case errors.Is(e, returnsys.ErrNoMissionRule),
		errors.Is(e, returnsys.ErrUnknownMission),
		errors.Is(e, returnsys.ErrDuplicateEvent):
		return nil, nil
	case e != nil:
		return nil, e
	}
	if res.Notice == nil {
		return nil, nil
	}
	return []outboundPacket{
		{"return_system_mission", 0, 1800, res.Notice.Mission},
		{"return_system_mission_clear_reward", 0, 1970, res.Notice.Reward},
	}, nil
}

// reportReturnSystemError 把跨域失败记成事件。业务已经提交，所以这里只
// 报告，不改变已经发出的回执。
func (client *gameConnection) reportReturnSystemError(characterID int64, scope string, e error) {
	if e == nil {
		return
	}
	client.event(map[string]any{"kind": "cross_domain_warning", "character_id": characterID, "warning": scope + ": " + e.Error()})
}
