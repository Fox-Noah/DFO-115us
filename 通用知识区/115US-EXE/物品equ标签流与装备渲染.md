# 115US 客户端 .equ 物品标签流与装备渲染机制（已证）

来源：20260923 武器不显示修复。对照源：纯净 115US PVF（`D:\Game\DNF\Script.pvf`）
与国服115官方 PVF（`D:\地下城与勇士：创新世纪(1)`）。

## type-1 .equ 标签流解析（已证）

- 客户端按标签流顺序解析 .equ；遇到非法标签会中止该文件后续字段的消费 →
  之后所有标签（icon、equipment type、animation job、layer variation）全部失效。
  经验症状：**tooltip 只显示首个非法标签之前的属性，图标缺失，武器不渲染**。
- `[level linear ability] loLevel hiLevel ... [/level linear ability]` 是合法块，
  但块内词汇表是封闭白名单（官方 310 块归纳 + 纯净版验证）：
  - 四值（lo_min lo_max hi_min hi_max）：`[equipment physical attack]`
    `[equipment magical attack]` `[equipment physical defense]`
    `[equipment magical defense]` `[separate attack]`
  - 两值（lo hi）：`[grade]` `[repair price]` `[physical attack]`
    `[magical attack]` `[physical defense]` `[magical defense]`
  - `[add *]` 全族、`[HP MAX]`、`[MP MAX]`、`[all elemental attack]`
    不应由平值字段新移入 LLA；块外 flat 形式合法。
  - `[anti evil]` 有 2 件纯净 115 原生成长装备在 LLA 内使用，
    是既有例外。不要批量新增，也不要因上述白名单规则删除原生字段。
- LLA 块位置（文件中部 vs 末尾）不影响解析；官方惯例放末尾。
- 某批量改写工具把 flat 属性移入 LLA 块时编码为 `lo hi` / 4 值，
  **hi 端点 = 原 flat 值**（多例验证），把非法标签还原为 flat 时取 hi 端。

## ★ 行首 TAB 是语义性的：`\t[tag]` 会被编译成「值」而不是「标签」（2026-10-14 实证）

**这一条与「非法标签」是并列的第二条中止机制，且更容易被整批写入而无声失败。**

PVF type-1 文本的编译规则里，**行的首个字符是不是 TAB 决定该 token 的类别**：

| 文本形态 | 编译出的 token | 客户端侧含义 |
|---|---|---|
| `[grade]`（顶格） | `type=3` | **标签** |
| `\t[grade]`（行首一个 TAB） | `type=6` | **括号字符串值**（与 `[swordman]`、`[sealing]`、`[weapon]` 同类） |
| `\t74` | `type=0` | 整数/浮点值 |
| `\t{S08}<3::name_x>` | `type=8` | 字符串引用 |

⇒ **给标签行加上 TAB 缩进，等于把它从「标签」降级成「值」。** 客户端标签流解析器
在需要标签的位置读到 `type=6` 的值即无法映射 → 与该文件「遇到非法标签」同路
中止 → `[icon]` / `[equipment type]` / `[animation job]` / `[layer variation]`
全部不再生效。

判据与复核工具（只读，`pvfUtility CLI`）：

- `batch-json-records <pathlist>` 输出每个条目的 typed cells（`type` 字段），
  可直接读出每个 token 的真实类别；这是判定该缺陷的**唯一权威口径**。
- `search "$(printf '\t[')…]"` 可全库定位「带 TAB 的标签」残留。

**写入侧硬规则（务必遵守）**：

1. 用文本方式回写 `.equ` 时，**任何标签行都必须顶格**（行首不得有 TAB）。
   TAB 只用于「值行」。
2. `[level linear ability]` 块内的子标签（`[grade]`、`[equipment physical attack]` …）
   与块外被驱逐的 flat 标签（`[add *]`、`[physical attack]` …）一律顶格。
3. 原生对照：纯净 115US 全量 3,917 个含 LLA 的 `.equ` 里，块内标签 **100% 顶格**
   （27,012 次顶格，0 次带 TAB）。
4. 纯净 115US 中**本来就带 TAB** 的括号名只有三个：`[cooltime]`、`[buff]`、`[pvp]`
   —— 它们在纯净里是合法值形态，**不要**把它们顶格化。
   其余 22 个 `.equ` 属性标签名（`[grade]` `[physical attack]` `[magical attack]`
   `[physical defense]` `[magical defense]` `[equipment physical attack]`
   `[equipment magical attack]` `[equipment physical defense]`
   `[equipment magical defense]` `[separate attack]` `[add physical attack]`
   `[add magical attack]` `[add physical defense]` `[add magical defense]`
   `[add separate attack]` `[add equipment physical attack]`
   `[add equipment magical attack]` `[add equipment physical defense]`
   `[add equipment magical defense]` `[all elemental attack]` `[HP MAX]`
   `[MP MAX]` `[anti evil]`）在纯净里**从不**带 TAB；现役里若出现带 TAB 形态，
   即为格式缺陷，应去 TAB 还原为 `type=3`。

### 2026-10-14 现场（已完成并回读验证）

- 现役 `Script.pvf` 中 **30,229 个 `.equ`**、共 **170,462 行**标签被打上了行首 TAB
  （全部来自 10-10 `知识区/tools/equipment-transform/transform_equ.py` 的
  `lla_lines.append('\t[grade]')` / `f'\t[{t}]'` 写法）。
- 症状与 09-23 同族：tooltip 只显示 `[name]`/`[basic explain]`/`[grade]`/`[rarity]`/
  `[usable job]`/`[attach type]`（都在 `[level linear ability]` 之前），
  **图标空白**、`[attack speed]`/`[durability]`/`[weight]`/`[equipment type]` 全丢；
  百科辞典列表与详情图标同时空白。
- 修复 = 只去掉这 170,462 行的行首 TAB，其余字节零改动；逐条 `type 6 → 3`。
- 复核：99,387 条回读后缺陷行 0；全库 `search "\t[grade]"` / `"\t[add physical attack]"`
  命中 0；抽样 201 条 typed cells 差异 1,136 处，**全部**是 `type6→3` 且值相同。
- 当时的结论及技术记录：`115US/知识区/归档/任务区文档原件_20261027/百科辞典文案与飘零图标_20261014/`
  （`fix_tabtag.py`、`fix_manifest.tsv`、`all_src/`）。

## 装备图层渲染（已证，与国服不同！）

2026-10-23现役复发样例：镇魂曲幽游板甲腰带100240009的顶层`\t[mp max]`为S06，之后图标、部位及能力读取被截断，预览可出现空头部并比较到隐藏DragonKnightShield。标准战斗装备40,957条文本普查修复461件624处HP/MP标签，统一顶格及官方`[HP MAX]`/`[MP MAX]`大小写；数值及合法枚举不变。669条配套变更95,098单元逐一回读，仅624标签和1,478受控面板值变化。修后在顶层及LLA范围复扫已知属性标签，残留误缩进为0；游戏显示仍待用户。证据在115US/知识区/归档/任务区文档原件_20261027/世界掉落与等级同步_20261022/预览滚动与装备显示修复/。

- **115US PVF 原生几乎全部不使用 `[equipment ani script]`**——仅 2,320 个文件
  含该标签。武器/时装的 `[layer variation]` 图层靠 `[animation job]` 职业名
  约定解析 .lay，不需要显式绑定。
- 国服 PVF 约 250k 文件逐 LV 绑定 ani script（可分组），这是国服格式惯例，
  **不能套用到 115US**。以国服为参照"恢复"ani 会向 115US 写入多余标签。
- 现役名池 lay 字符串：archer / atfighter / atgunner / atmage / atpriest /
  atswordman / creatormage / demonicLancer / dsswordman / fighter / gunblader /
  gunner / knight / mage / priest / swordman / thief → `equipment/character/<名>.lay`。
  注意与国服差异：国服为 `gunBlader.lay`、`demoniclancer.lay`（大小写不同），
  creator mage 段国服用 `mage.lay`、现役池为 `creatormage.lay`。写入非名池
  字符串会被 `string not in name pool` 拒绝。
