# 角色背景控件与原生皮肤初始化

适用：2026-09-26 读取的 .\DFO.exe、当前 Script.pvf 与同日国服登录抓包。地址是该样本定位，复用前核对所需指令。

## 已证消费链

`SKIN_CARGO_INFO (NOTI1545) → 拥有皮肤 → SELECT_SKIN_LIST (NOTI1546) → 当前选择 → 装备窗角色背景刷新 → 隐藏/替换 CharBG_Ani`

- 当前 XUI `ui/inventory/inventory_item_2021.xui` 的 `CharBG_Ani` 默认动画为 `UI/Event/CommonAni/infomation_new.ani`，Pos=(-3,42)、Size=(25,29)，未设默认隐藏。其定义及动画帧引用与所比较的国服 PVF 相同；该资源显示金色圆形 N。真正物品 NEW 控件另有 ID1701，不能混淆。
- 初始化 `0x1458d33f0` 将 CharBG_Ani 绑定到装备栏实现对象 +0x578；静态背景位于 +0x568。
- 皮肤管理器全局地址 `0x14e638f28`。其构造 `0x1444e81c0` 注册 NOTI1545 reader `0x1444ed900`、NOTI1546 reader `0x1444ed4f0`。
- 1545 category 0 reader `0x1444eff40`：u8 类别之后两组 `u16 count + count * (u32 skinID, u32 expiry)`。第一组的 expiry=0 构成永久拥有，检查见 `0x1444ec2c0`。
- 1546 category 0 reader `0x1444eeca0`：类别之后三项 u32 ID，再 u16 附加计数及对应 ID。每项必须存在于拥有集合且未到期，才加入选择；因此发送顺序必须拥有在先。
- 背景消费者 `0x1458d0540` 通过 `0x1444ebc10` 读取 category 0 选择，解析定义 `0x1444ebab0`，找 subtype(+0xc)=1。动画字符串(+0x240，长度+0x250)为空时，在 `0x1458d069a` 调 CharBG_Ani setVisible(false)，并显示静态背景；非空则替换动画并显示。
- 若选择集合为空或没有对应定义，循环直接结束，不执行该隐藏/替换分支，XUI 默认 NEW 动画会残留。

## 官服对照与版本边界

同日国服登录实际先发送 1545，随后发送 1546。category 0 拥有集合包含默认公共皮肤 20000 / 50000 / 60000，选择的前三项按此顺序发送。当前 US 的 Skin.lst 将三者映射到默认组队框、默认申请框、默认角色背景。

国服全量标志为 11；当前 US 两个 reader 对输入先检查 <=10。官服包不能直接回放到 US。应按 US 已证 category 0 契约从服务器真实状态编码，不复制其他账户皮肤或整包填充。

## 与 1759 的区别

NOTI1759 的 reader `0x1452e2c30` 处理另一套角色展示/引导数据，不写入上述皮肤选择管理器。没有证据证明 CMD1759 的条目标看 ACK 可以恢复这条 CharBG_Ani 链；历史上将二者直接关联的结论已被本次控件身份与消费者证据纠正。其他 1759 功能是否正确属于独立验证范围，不能据此直接删改。

## 已证与待证

dump 直接观察到 CharBG_Ani 可见、拥有及选择集合为空；PVF、EXE 消费链和官服正确初始化序列三者一致，支持服务端缺失皮肤恢复的根因判断。服务端现已实现独立 character_profile_skins 快照、事务回读与 category 0 的 1545→1546 登录恢复，接口说明见 .\Server\server\work\dfo-lan\docs\profile-skins.md。用户在 2026-09-26 明确反馈“确认已修复”，因此本次错误 NEW 标记的实际修复已获用户确认；不扩张为未单独反馈的所有皮肤、切角色或重登分支验收。游戏内实际效果仍由用户操作验收，AI 不代验；客户端及 PVF 未修改。

证据入口：.\Server\analysis\tasks\20260926-inventory-new-marker\official-decode-findings.md，包含原包哈希、有效连接提取与解密路径；同目录保留对应函数反汇编及只读 dump。完整密钥和个人明文不进入本知识区。
