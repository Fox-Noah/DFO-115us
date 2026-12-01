package main

import "dfolan/internal/game/protocol"

// auxiliaryReply returns the evidence-backed small acknowledgement for the
// session commands that do not own simulator state. Every shape here was
// captured in gf115_20261006-165615 as a direct request->reply pair; commands
// whose official flow produced no paired reply are left unhandled rather
// than answered with a fabricated body.
//
// 移植自本地 aux_flow.go，只保留上游没有真实处理的 id：1421/2420/782/680
// 在上游已有更完整的业务实现，不在此重复应答。
func auxiliaryReply(id uint16, p []byte) ([]byte, bool) {
	switch id {
	case 1716: // PING - echoes the client's timestamp word
		return protocol.EchoSessionAck16(p), true
	case 1953: // TENCENT_CLOUD_LOGIN_CHECK - echoes the check code
		return protocol.EchoSessionAck16(p), true
	case 2415: // SIDE_SERVER_INFO
		return protocol.GenericSessionAck(8), true
	case 2178: // SAVE_SKILL_EXPORT_DATA - the client stores its export blob
		return protocol.GenericSessionAck(8), true
	case 2477: // observed 8B generic ack
		return protocol.GenericSessionAck(8), true
	case 2498: // AETERNA telemetry block - acknowledged, not consumed
		return protocol.GenericSessionAck(8), true
	case 2262: // USER_PREMIUM_INFO
		return protocol.GenericSessionAck(8), true
	case 2286: // observed 144B sparse status reply
		return protocol.Cmd2286Reply(), true
	case 707: // SHOP_PURCHASE_COUNT - empty purchase lists (no tracking)
		return protocol.ShopPurchaseCountReply(), true
	case 2496: // observed 16B generic ack
		return protocol.GenericSessionAck(16), true
	case 1982: // MAIN_MISSION_SYSTEM
		return protocol.MainMissionSystemReply(), true
	case 943: // REQ_IGA_VER - activity banner metadata
		return protocol.IgaAdReply(), true
	case 48: // echoes the request's leading byte; no upstream state owner
		return protocol.EchoByteAck8(p), true
	}
	return nil, false
}
