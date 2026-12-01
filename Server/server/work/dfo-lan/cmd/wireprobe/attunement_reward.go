package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"

	"dfolan/internal/loot"
)

// noti 2859 BOUNDARY_OF_ATTUNEMENT_REWARD —— 调律之边界的奖励通知。
//
// ## 这条包的形状（L0 证据）
//
// `opcodes.tsv`（dfocap 从进程内存取的名字表）给出名字与 `table_slot_va`；
// 派发表在 .data 的 BSS 里（运行时才填），所以改用**注册调用**的机器码形状反查：
//
//	lea  r8, <handler>
//	mov  edx, <packet id>
//	call sub_14599D5D0        ; S→C（noti）注册
//
// 用已知的 `2838 → sub_140656A00` 自检通过后，得到 **2859 → sub_1406B18D0**。
// 它的完整反编译（`runtime/ida-attunement/probe7-out.txt`）就是载荷的全部依据：
//
//	__int64 sub_1406B18D0()
//	{
//	  int v1, v2, v3;
//	  v1 = 0; v2 = 72; v3 = 72;      // 短包时的兜底
//	  sub_146EA0BE0(&v1, 12);         // 定长读 12 字节：v1=packet[0:4] v2=[4:8] v3=[8:12]
//	  *(_DWORD *)(sub_1406B1BD0() + 80) = v2;
//	  *(_DWORD *)(sub_1406B1BD0() + 84) = v3;
//	  *(_DWORD *)(sub_1406B1BD0() + 88) = v1;
//	  return sub_1406B1BD0();
//	}
//
// ⇒ **载荷 = 12 字节 = 3 × little-endian u32**；它们写进同一个 240 字节的
// 「调律模块」实例（`sub_1406B1520` 是它的 init，注册了 noti 2756/2859 与 cmd 2343/2406）。
// 模块 init 里的初值是 `+80 = 72`、`+84 = 72`、`+88 = -1`；
// **我们从来没发过这条包**，所以这三个字段一直是初值 —— 这就是「这块还没接线」。
//
// ## 三个 u32 各是什么：**未取证**
//
// 已排除的路径（见 next176 §8.2）：模块 vtable（24 槽位只有 3 个实函数，都不读这三个偏移）、
// getter `sub_1406B1BD0` 的 19 个调用方、以及 `sub_1406B19C0` / `sub_1406B1C50` /
// `sub_1406B1D10` / `sub_1406B2980`。按项目硬约束「禁止猜包」，**默认一个字节都不发**，
// 只提供这个诊断开关，由业主在实机上一组组试值、看珠子/演出怎么变。
//
// ## 与 noti 2838 的关系
//
// 2838（ENDKEEPER_OF_ORDER_REWARD，边界之守）是两个 u32 → 小深渊那条线；
// 2859 的**第一个 u32 落在同一个位移（+88）**，说明两者共享同一套「档位」语义的两个入口。
// 所以试值时优先按 2838 的两个数（引子 / 誓约）去猜前两位，第三位待定 ——
// 但**不因此默认发送**：写错档位会让客户端的珠子演出与实际掉落实质性不符，比不发更糟。

// attuneConfirmAckBody 是 CMD2406 下行应答的正文。
//
// 分发器在把包交给处理器**之前**替处理器读掉体首：sub_1459A1BB0 的 kind==1 分支里
// `v55[0]=0; sub_146EA09F0(v55,1)` 先读 1 字节 flag，且**只在 flag==0** 时再用
// `sub_146EA1920(&Time_1)` 读一个 u16；这两个值才是处理器
// `sub_1406B1860(unsigned char flag, unsigned short)` 的实参（包号本身走
// `*(u16*)(frame+1)` 去查 CMD 表 qword_14E6836F8）。所以正文至少 3 字节。
//
// flag 取 0：处理器会先关旧实例（sub_1406B4440 → 窗口 vtable+264，要求「尚未提交」
// 闩 win+1816==0），再无条件跑类级收尾 sub_146694510(mgr, 3843, 1)。非 0 只跑收尾。
// 0 两条路都覆盖。
var attuneConfirmAckBody = []byte{0, 0, 0}

// attuneHiddenWeaponPart 是隐藏表里**不给套装下拉**的那一格（部位 0 = 武器，
// 客户端下拉第 1 项，dstr 101038052 "Weapon"）。
//
// 它和另外三档不是一套机制，源给的事实：
//   - 载体 10409487(史诗) / 10409488(太初) 是 `[booster]`，`[etc] 1` 下挂两条各
//     500000 ⇒ 先掷「普通 / 传承」，落到的组 21377..21380 各 **42 件、权重全是 0**；
//   - 42 件按号段分 9 个职业系（101/102/104/106/108/109/114/116/117），同系 4~5 件
//     是不同武器子型，`[usable grow type]` 全空 ⇒ **职业筛不完，源第二层没有规则**；
//   - 客户端这一档**不给选**：实机 16:11:32 那条 `part=0 set=0`，弹窗里 Weapon
//     没有可选项（业主口径），所以第二个 u32 在武器格恒 0。
//
// 第二层因此是**服主 policy**（业主 2026-10-12「就按鬼剑士系 掉一把」）：按本角色
// 职业筛剩的那 5 件里等概率取一件，实现见 loot.AttuneWeaponChoice，消费点唯一
// （attuneWeaponTemplate），日志会念出筛剩几件。
//
// ⚠️ 这一层**不能交给通用的礼包展开**：全 0 权重不代表掷不出来，`poolWeight` 把 0 当
// 1 用 ⇒ 42 件等概率，约 88% 会掉到别的职业的武器上。必须先按职业筛。
const attuneHiddenWeaponPart = 0

// answerAttuneConfirm 回 CMD2406 BOUNDARY_OF_ATTUNEMENT_HIDDEN_SELECT。
//
// 玩家在大深渊/调律之边界里点「Confirm Selected Set/Part」的 OK，客户端的按钮回调
// sub_1406B30C0 **只发包、不关窗**（发完把 win+1816 置 1 防重复提交），而关掉这个窗
// 的唯一入口就是上面那个注册在 CMD 表上的处理器 —— 且只有**信封 kind==1** 的帧才会
// 查那张表。本仓此前对 2406 一帧都不回，实机表现就是「点 OK 弹窗不消失」
// （2026-10-12 会话 04:30:18 / 04:42:57 两条 id=2406，服务端零应答）。
//
// 上行正文那两个 u32 的语义已经用实机钉住（见 loot.HiddenSelection 的三点数据）：
// 第 1 个是部位大类、第 2 个是套装号。客户端自己**不落地任何一件**（业主实机：
// 弹窗能关了、地上/背包/邮件都没有），所以发放是服务端这一格。
func (w *worldSession) answerAttuneConfirm(plaintext []byte) []outboundPacket {
	plan := []outboundPacket{{"attune_confirm_ack", 1, 2406, attuneConfirmAckBody}}
	if len(plaintext) < 8 {
		log.Printf("attune confirm (cmd 2406): body=%s too short to carry (part, set)", hex.EncodeToString(plaintext))
		return plan
	}
	part := binary.LittleEndian.Uint32(plaintext[0:])
	set := binary.LittleEndian.Uint32(plaintext[4:])
	log.Printf("attune confirm (cmd 2406): body=%s part=%d set=%d", hex.EncodeToString(plaintext), part, set)
	frames, err := w.armAttuneHiddenDrop(part, set)
	if err != nil {
		log.Printf("attune confirm (cmd 2406): part=%d set=%d not paid: %v", part, set, err)
		return plan
	}
	// 那件比本场奖单高时，同一批里还要跟上一帧把球色抬上去（见 raiseBorderSphereGrade）。
	return append(plan, frames...)
}

// pendingAttuneHiddenDrop 返回本场还没搭上下一次掉落帧的那一件（没有则 nil）。
// 只读，供结算那一处的「确认了却没掉」告警和测试用。
func pendingAttuneHiddenDrop(w *worldSession) []loot.Award {
	if w == nil || w.drops == nil {
		return nil
	}
	return w.drops.PendingDrop()
}

// armAttuneHiddenDrop 把玩家所选那一格记进掉落会话，等本场下一帧掉落带出。
//
// 另外三档（防具/首饰/特殊装备）记的是**源给的载体**，展开与掷哪一件都交给掉落
// 那条统一的包装步骤；武器档要在这里就定成一件（见 loot.AttuneWeaponChoice），
// 因为那张组 42 件权重全 0，走通用选择器会把所有人都发成同一把。
//
// 返回的帧是「球色要抬到这一件的档位」那一帧（不需要抬就为空），调用方贴在关窗应答后面发。
func (w *worldSession) armAttuneHiddenDrop(part, set uint32) ([]outboundPacket, error) {
	if w.activeDungeon == nil || w.loot == nil || !w.loot.Attunement.Enabled() {
		return nil, fmt.Errorf("not inside a dungeon with an attunement table")
	}
	dungeon := w.activeDungeon.Definition.ID
	maze := uint32(w.activeDungeon.Maze.Index)
	sel, ok := w.loot.Attunement.HiddenSelection(dungeon, maze, part, set)
	if !ok {
		return nil, fmt.Errorf("hidden table has no cell for dungeon %d maze %d part %d set %d", dungeon, maze, part, set)
	}
	w.ensureDropSession()
	if w.drops == nil {
		return nil, fmt.Errorf("drop session unavailable")
	}
	// 同一场的第二次确认**只在该件还没落地时**顶掉前一次：弹窗自己写着「Reselecting
	// will reset the selected Part and Set」，所以改了主意要以最后一次为准；
	// 而它已经跟着掉落帧掉出去了，就绝不能再记第二件 —— 那才是一次确认掉两件的真风险。
	if w.attuneHiddenRun == w.activeDungeon.RunID && len(w.drops.PendingDrop()) == 0 {
		return nil, fmt.Errorf("already paid in this run")
	}
	award := loot.Award{Template: sel.Carrier, Amount: 1}
	if part == attuneHiddenWeaponPart {
		template, err := w.attuneWeaponTemplate(sel.Carrier)
		if err != nil {
			return nil, err
		}
		award = loot.Award{Template: template, Amount: 1}
	}
	w.drops.SetPendingDrop(award)
	w.attuneHiddenRun = w.activeDungeon.RunID
	// 念出来：这一件是玩家选的、我们记下了，但它要等下一帧掉落才落地；
	// 事后对不上账时这一行是唯一能说清「哪一格、哪一场、什么档」的记录。
	log.Printf("attune hidden selected: dungeon %d maze %d part %d set %d tier=%s pays %d, waiting for the next drop frame",
		dungeon, maze, part, set, sel.Tier, award.Template)
	return w.raiseBorderSphereGrade(loot.TierGradeValue(sel.Tier)), nil
}

// attuneWeaponGuaranteedEffect 是 epic.ctp `[additional drop table]` 里**神兵认主**那一行的
// `[effect index]`（源表的行号；只有 epic 那张表有这一行）。
const attuneWeaponGuaranteedEffect = 305

// resolveAttuneGuaranteedWeapon 把「神兵认主」掷中的那张**载体**就地换成本角色用得了的那一件。
//
// 这一行的载体与「命运的凝械」武器格是同一张（`10409487` 史诗 / `10409488` 太初），业主口径
// 这一行发的就是**本基础职业那一把**。不换成就交给统一展开：它落到组 21377..21380 是 42 件、
// 权重全 0，而 `poolWeight` 把 0 当 1 用 ⇒ 等于 42 件等概率、约 88% 发成别的职业的武器
// （2026-10-12 实机两场 305 都掉成圣职者的 `Soul Hunter` / `Shooting Star Rosary`）。
//
// 判据认**源表的行号**而不是物品号：301「祝福气息的武器」按源就是随机武器，那行不筛。
func (w *worldSession) resolveAttuneGuaranteedWeapon(tiers *loot.RunTiers) {
	if tiers.OathEffect != attuneWeaponGuaranteedEffect || tiers.OathTemplate == 0 {
		return
	}
	template, err := w.attuneWeaponTemplate(tiers.OathTemplate)
	if err != nil {
		// 走到这里最常见的是这个职业在那 42 件里筛剩 0 件。把玩家挡在副本外不是解决办法，
		// 所以保留载体交给通用展开，但「为什么没筛」必须当场念出来。
		log.Printf("attune guaranteed weapon (effect %d) kept carrier %d: %v",
			attuneWeaponGuaranteedEffect, tiers.OathTemplate, err)
		return
	}
	tiers.OathTemplate = template
}

// attuneWeaponTemplate 把武器格定成**这一角色的**那一件。
func (w *worldSession) attuneWeaponTemplate(carrier uint32) (uint32, error) {
	prof, ok := w.professions.Professions[w.role.Profession]
	if !ok {
		return 0, fmt.Errorf("weapon row needs the character profession (%d)", w.role.Profession)
	}
	var state struct {
		Advancement byte `json:"advancement"`
	}
	if err := json.Unmarshal(w.role.State, &state); err != nil {
		return 0, fmt.Errorf("weapon row needs the character advancement: %w", err)
	}
	src := w.loot.InstantlyOpenBoxes
	if src == nil {
		src = w.loot.RewardBoxes
	}
	seed, err := randomSeed()
	if err != nil {
		return 0, err
	}
	template, eligible, _, err := loot.AttuneWeaponChoice(seed, src, w.loot.Equipment, prof.Job, state.Advancement, carrier)
	if err != nil {
		return 0, err
	}
	// 候选数必须念出来：第二层是服主口径而不是源口径，哪天业主想知道「这行为什么是这把」,
	// 这一行是唯一说明「本职业筛剩几件、等概率取了一件」的现场证据。
	log.Printf("attune hidden weapon: job=%s advancement=%d carrier %d left %d usable candidate(s) %v, paying %d",
		prof.Job, state.Advancement, carrier, len(eligible), eligible, template)
	return template, nil
}
