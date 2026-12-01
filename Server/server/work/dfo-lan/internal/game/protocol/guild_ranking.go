package protocol

// SEARCH_GUILD_RANKING（CMD1499 / S2C1499）——公会排名列表查询。
//
// 证据：官服全部会话（gf115-20260921/0922/0924 六个批次）客户端在登录后
// 周期性发出 CMD1499，请求体恒为 8 字节明文
//
//	01 00 01 00 00 00 00 00
//
// （u8 类别=1、u8 页、u16=1、余 0——具体子字段未逐位证）。服务端立刻以同 id
// S2C1499 应答：cmd 通道 kind=1，帧头字节 15 压缩标志=1，正文为 zlib 流。
// 客户端 trace 把该命令号绑定为 ENUM_CMDPACKET_SEARCH_GUILD_RANKING
// （20260926 实机会话 NET.SEND/RECV 对照）。
//
// 官方应答解压后固定 426 字节，结构：
//
//	偏移 0  u8   结果/子通道，恒 1
//	偏移 1  u8   恒 1
//	偏移 2  u16  恒 1
//	偏移 4  u16  条目数（样本=5）
//	其后     count 条定长记录（含 u32 条目 id、u32 时间戳、GBK 双字符串名——
//	         公会名/会长名一类排名条目；字段未逐位证）
//
// 本地没有公会排名数据，诚实返回 count=0 的空列表；不向客户端伪造排名。
const guildRankingReplySize = 6

// GuildRankingList 编码 S2C1499 正文（未压缩）：{u8=1, u8=1, u16=1,
// u16=0 条目数}。由发送方按需要再套 ZlibCompress。原 ItemDictionaryList 命名已更正。
func GuildRankingList() []byte {
	p := make([]byte, guildRankingReplySize)
	p[0] = 0x01
	p[1] = 0x01
	p[2] = 0x01
	return p
}
