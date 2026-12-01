package main

import "dfolan/internal/legion"

// 维纳斯副本按原有状态报文处理阶段切换。
func (w *worldSession) scaleStatus(p []byte, event func(map[string]any)) ([]outboundPacket, error) {
	if w.activeDungeon != nil && legion.IsVenusStageDungeon(w.activeDungeon.Definition.ID) {
		return w.venusPhaseShift(p, event)
	}
	return nil, nil
}
