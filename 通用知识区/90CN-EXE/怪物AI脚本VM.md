# 怪物 AI 脚本（.ai）与 think 树求值（90CN）

适用样本：`D:\Game\DNF\90-CNC\DNF.exe`（SHA-256 `8a7af614…`，Base 0x400000）。取证：2026-10-14（WorkBuddy/肥鱼大人）。

本页登记 90CN 怪物 AI 的脚本格式（PVF 侧 `.ai`）、EXE 侧谓词注册表、think 树求值器与关键谓词 `is target in attack area()` 的完整判定逻辑。**此前复刻侧未读 `.ai` 文件**（只按 `m.ai` 字符串粗分类）——本页是接入决策树的取证基础。

## 1. 脚本形态（PVF 侧，明文树 `90-CNC/script/monster/<M>/ai/`）

每个怪物目录下有 5 个脚本：`action.ai`、`action_quest.ai`、`destinationselect.ai`、`event.ai`、`movemethod.ai`。

结构：`[ai pattern]` 内嵌套 `[think]` 树，节点形式：

```
[think]
  <谓词>          ← 条件（如 [hp] `%>=` 45.0 / [target state] 4.0 / [void] `is target in attack area()` 320.0 320.0 250.0 250.0）
  [true]  ...     ← 真分支（可嵌套 [think] 或 [return] <码>）
  [false] ...     ← 假分支
[/think]
```

- `[void]` + 反引号函数名 = **调用 VM 内置谓词**（带回显参数，如 4 个 float）。
- `[return] <code>` = 决策结果码。
- `[hp]` `%>=` 45.0 —— 百分比比较（HP ≥ 45%）。
- `[target state] 4.0` —— 目标状态判定。

实例（`monster/goblin/ai/destinationselect.ai`）：HP≥45% 时——在 `320,320,250,250` 区 → 返回 **0**；否则在 `400,400,85,85` 区 → 返回 **2**；否则返回 **0**。HP<45% 时——在 320 区 → 返回 **10**；在 400 区 → 返回 **2**；否则 **10**。这只是文件里的整数。`goblin.mob` 没有 `[ai pattern]`，EXE 里也没有 `DestinationSelect.ai` 这个文件名，所以这些整数没有被证明装到哥布林上。索引 1 的消费者（仅当 `[ai pattern]` 列出脚本时）是 `sub_262FC50` 写入 `+1440`，下一帧 `sub_2633170`：0 走到目标旁，2 在自身左右 400 像素选点，10 把目的地写成当前位置因此不发移动。不是「0 停 / 2 接近 / 10 后退」。详见 （已作废）。

## 2. 谓词名字 → ID 注册（EXE 侧）

**注册函数：`sub_261EB70`**（0x261EB70，751B）：把脚本里的函数名与 ID 绑定（名字为 xor 解码字符串，与参数 `a2` 用 `sub_73A4E0`（带长度精确比较）/`sub_7594A0` 比对，命中返回 ID）。

| ID | 名字 | 说明 |
|---|---|---|
| 14 | `is target in attack area()` | 目标在攻击区（4 float 参数）→ 实现 `sub_261F830` |
| 15 | `is target in attack area_box()` | 盒形 → `sub_261F9B0` |
| 16 | `is target in attack area_surround()` | 环绕形 → `sub_261FBB0` |
| 17 | `is target in attack area_absolute()` | 绝对坐标 → `sub_261FE20` |
| 18 | `enemy number of in attack area()` | 区域内敌方数量（在求值器内联遍历） |
| 19 | `is the skill in cooltime()` | 技能冷却（→`sub_2630920`） |
| 20 | `number of in attack area()` | 区域内数量（在求值器内联，参数选中模式 -1/0/1/100…） |
| 21 | `party member number()` | 队员数量 |
| 22 | `is attack action enable()` | 可攻击动作 |
| 23 | `is custom action enable()` | 自定义动作允许 |
| 24 | `damage check()` | 伤害检查 |
| 25 | `is target object in area()` | 目标对象在区域 |
| 26 | `total number of in attack area()` | 区域总数 |
| 27 | `is the load skill in cooltime()` | 载入技能冷却 |
| 28 | `is free state()` | 自由状态 |
| 29 | `enemy job type in area()` | 区域内敌人职业 |

## 3. think 树求值器

**`sub_26203F0`**（0x26203F0，5514B）：`switch (node[7])` 按 ID 分派；`node[2]` = 执行对象（怪物），`node[7]` = 谓词 ID；参数经 **`sub_262A2A0(&idx)`** 从节点参数区取（idx 0..n 的 float）。分派（前段）：

```c
case 0xE:  if (node[2]==0) goto L;  return sub_261F830(node, target);   // 14
case 0xF:  return sub_261F9B0(node, target);                             // 15
case 0x10: return sub_261FBB0(node, target);                             // 16
case 0x11: return sub_261FE20(node, target);                             // 17
case 0x12: ... 遍历场景对象计数/筛选（sub_25AD960/25AD920 枚举） ...     // 18
case 0x13: ... sub_2630920 ...                                          // 19
case 0x14: ... 按参数模式 (-1/0/1/……) 遍历对象 ...                       // 20
...
```

目标对象：由 `sub_2632C00(执行对象)` 解出（case 0xE 入口处 `v134 = sub_2632C00(v1[2])`）。

## 4. `is target in attack area()` 判定逻辑（已完整破译）

实现 **`sub_261F830`**（0x261F830，373B）。参数 a b c d 即脚本里的 4 个 float（如 320 320 250 250）。

```
x_self = sub_23B2170()            // 自身 x（= sub_25C1FF0(0)）
y_self = sub_23B2180()            // 自身 y（= sub_25C1FF0(1)）
facing = (*(obj+316))(obj)        // 面向判定（非 0 = 朝正 x）

若 facing（朝右）：
    x 下界 = x_self - b(p[1])     // 后方距离 = b
    x 上界 = x_self + a(p[0])     // 前方距离 = a
否则（朝左）：
    x 下界 = x_self - a(p[0])
    x 上界 = x_self + b(p[1])

y 下界 = y_self - c(p[2])         // 上方距离 = c
y 上界 = y_self + d(p[3])         // 下方距离 = d

返回 target.x ∈ [x下, x上] && target.y ∈ [y下, y上]
```

**语义总结（参数 = 前方 a、后方 b、上方 c、下方 d，单位为世界像素）**：
- 攻击区 = 以怪物为原点、**随面向翻转**的矩形：
  - 水平：前方 a（默认 320）、后方 b（默认 320）
  - 垂直：上方 c（默认 250）、下方 d（默认 250）
- 与复刻侧"用 ANI 攻击盒 reach 判定"相比，这是**独立的 AI 距离判定层**（640×500 与动作攻击盒无关）。
- `400,400,85,85`（goblin 的"走廊"参数）= 800 宽 × 170 高的扁长条——用于"是否大致沿追击方向对齐"。

## 5. VM 对象与函数表（2026-10-14 补）

- **VM 对象构造**：`sub_261E1E0`（0x261E1E0，94B）：`*this = &off_45CE00C`（写入函数表基址）+ `sub_2629F60()`。即 **0x45CE00C 起是一张 VM 对象的函数/回调表**（实测表内容含：求值器 `sub_26203F0` @表+0x20、注册 `sub_261EB70` @+0x30，以及 `sub_261F150`/`sub_261E090`/`sub_261E240`/`sub_261E010`/`sub_261DFF0`/`sub_26224E0`/`sub_2629830/40` 等）。
- 表的头部附近还有非代码数据（0x04C0B64C、0x01812E00、0x00D2C7F0）——对象内嵌状态而非函数指针。
- `sub_26224E0`（4845B，表内成员）：大函数，形参含 double+对象，疑为 think 执行/驱动的主入口（**待核**）。

## 6. 与复刻（GameCore）的接口意义

1. 复刻要"怪够得着"，需接入本判定：把 `reach`（ANI 攻击盒）替换/并行为 `attack area` 谓词（640×500 量级），并让 decision 结果驱动 aiState。
2. `.ai` 文件是明文（PVF 树可读），但要**按 EXE 的 VM 语义执行**（本页的谓词表 + 求值器），不要自造解释。
3. 先接 `destinationselect.ai`（决定 0/2/10 移动决策）与 `movemethod.ai`/`action.ai` 的消费链；返回码消费点（谁读 0/2/10）**待取证**。

## 7. 未知（下一步）

- **返回码消费**：`sub_26203F0` 的输出（0/2/10）由谁读取、如何转成目标选择/移动（`sub_26203F0` 的调用者/上层驱动）。
- **VM 对象的使用者**：谁构造/持有 VM 对象（`sub_261E1E0` 的调用者）、`sub_26224E0` 在表中的作用。
- think 树的**加载/构造**（PVF `.ai` → node 数组）的 EXE 侧解析器。
- `sub_262A2A0` 参数区结构与节点内存布局（node[2]=对象、node[7]=ID 之外的槽位）。
- 其余谓词（15/16/17 的坐标变换、19/27 冷却、20 的选中模式枚举）。
- `[target state]`/`[hp]` 等"基础条件"节点的求值分支（在 `sub_26203F0` 后段）。

## 8. 证据入口

- 谓词注册：`ida_query func 0x261EB70`；名字解密：`strings_all.tsv` 0x45CEE30 起（全部 16 个谓词名）
- 求值器：`func 0x26203F0`（case 0xE..0x14 前段在文件头 150-360 行）
- 攻击区实现：`func 0x261F830`；坐标：`func 0x23B2170 / 0x23B2180 / 0x25C1FF0`
- 脚本实例：`D:/Game/DNF/90-CNC/script/monster/goblin/ai/destinationselect.ai`

*写入：2026-10-14。出现反证时修正本文。*

## 9. 攻击列序与无脚本怪默认行为（2026-10-14 补，子代理机器码取证）

### [attack kind] 行 8 个 int 的列序（已证，纠正名字）
- **第 5 列（如投掷怪 300）= front（面朝方向外边界）**；第 7 列 = back；朝右时 front 对应 +x。
- 90CN 判定链 0xADCAE0 起；"朝右"分支窗口 `[sx-col7, sx+col5]`。与 115 实现数值窗口完全等价，但 115 反编译字段名（backOuter/frontOuter）与语义相反——**调用方必须把"朝右"喂给 `facingNegative=true` 的支路**（复刻调用点已修为 `input.facingNegative=self.facingRight`，修复前投掷怪 300 窗口判成"背后 300"永不通过）。
- **"几何全 0 + enabled=1"（普通哥布林行1）= 永不通过**（机器码证据）。普通哥布林的挥砍不靠 attack kind 准入。

### 无 [ai pattern] 怪的默认行为链
- owner 1760B 初值：`sub_2631AF0` 写 **owner+1440=101（currentAction）**、+1444=100、+1448=50、+1512/+1516=-1。
- 无脚本 ⇒ `sub_D5A220(owner,1/2/3)` 恒 -1；`sub_2DE6E10` 的 else 分支（monster+23144≠-1）直接 `sub_262FC50(owner,2)` ⇒ **DestinationSelect=2（±400px 游走）**；monster+23144 由 `sub_2DE6320` 随机写 rand()%3+2 或 -1。
- 出手：v14（怪物动作队列 monster+2376；无则脚本索引 2/Action.ai）→ `sub_2DE8650`（怪物虚槽+3048）→ **`sub_253D700(monster, 8, ...)`** + `sub_2558250(monster)`（≈[warlike]）掷骰。**动作队列写入者未闭**（"原生何时决定出手"最后一环）。

### 投掷怪全链（投掷哥布林样本）
- [attack kind] 前300/上下15 窗口通过（列序修正后）→ 概率掷骰 → Throw.ani → **帧 2 生成 passive object 30001**（`Particle/ThrowStone.ptl`：直线 250px/s、life 1200、landing vanish；图 `Monster/Goblin/PassiveObject/ThrowStone.img`）→ 命中走独立层（sub_255CC30/sub_255BD10）。
- 复刻教训：投掷物边界 rb 未烘焙（dgn 无 minx/maxx）会导致"石头生成即删"（0 帧寿命）；应用 walk 瓦片范围兜底。

*追加：2026-10-14。详细版：（已作废）。*
