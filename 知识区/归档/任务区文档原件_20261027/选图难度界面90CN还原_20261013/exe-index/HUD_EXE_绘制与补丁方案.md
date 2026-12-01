# HUD EXE 侧绘制与补丁方案（115US 现役 DFO.exe）

任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port` 的 EXE 逆向定位
样本：`.\DFO.exe` size=246,480,896 B
SHA-256 `DAEB02D78E2CA9CB82E979F0399B9FD5BFE176CC128B14F8C77538E3E148C2C4`（＝`115US\知识区\01_现役基线与指纹.md` 现役值）
image_base `0x140000000`　日期 2026-10-13

> 本文只做**只读取证 + 补丁方案**；**未改动现役 EXE**、未启动客户端。
> 工具：`exe-index\` 下 `dump_by_va.py` / `dump_disasm.py` / `scan_disp.py` / `list_funcs_range.py`（自写，基于 `pe_static`）；
> 串表 `xorstr_current.txt`（216,815 条，本次全量解码）；`resource_refs.tsv`（引用册）。
> 跨版本对照复用 90CN 既有索引 `90-CNC\任务区\20260929-90CN字符串与PE工具\index\strings_all.tsv`（未重复解码）。
> 美术侧结论来源：`hud-port\port_plan.md` / `layout_report.md` / `atlas_report.md`。

---

## 0. 结论速览

| # | 项 | EXE 侧证据 | 判定 | 可补丁性 |
|---|---|---|---|---|
| ① | 活动/系统图标「折叠 vs 平铺」 | 控件类 `InfomationButtonFolderBox`（源 `RDAR/InformationButtonFolderBox.cpp`）＋属性解析 `0x14332a020`＋排布 `0x14332d230` | **EXE 行为**：折叠是该专用控件类的固有实现；`widthMaxCount`(默认 7) 只是"每行上限" | **无单点补丁点**；不建议补丁 |
| ② | HP/MP 球 | 2026 球图集选择器 `0x144a7af60`；含经典 `UI/HUD/hpmp_vessel.ani` 的装配函数 `0x145215a90`；数值控件在 HUD 初始化器 `0x143046470` | **EXE 装配 + xui 几何**：外观可 PVF 改，数值/帧选择在 EXE | **低**（帧选择含硬编码 case）；PVF 侧可先行 |
| ③ | 幸运值条 | 115US EXE **无** `luck_gauge`/`luck_icon` 串；90CN EXE **也无** `luck_gauge` 串；115US 缺 `sprite_interface2_hud_luck_gauge.NPK`（90CN 有） | **非"改一条路径"可解**：无任何 EXE 取件点 | **不可行（无目标点）**；需补资源 + 另找消费者 |
| ④ | `bottabpanel`/`toptabpanel` | 115US EXE **无** 该两串（xorstr＋明文）；90CN EXE **也无** | **非 EXE 硬编码路径绘制**；消费者未定位 | **不可行（无目标点）** |

**总判定**：4 项里**只有 ②** 存在"EXE 内可定位的绘制/装配点"（但改动性价比低）；①③④ 的关键前提（"由 EXE 画某条路径"）**均不成立或不可单点补丁**。
⇒ 与美术侧 `port_plan.md` 首选 **B′（不动 EXE）** 一致：**这 4 项都不构成必须动 EXE 的充分理由**。

---

## 1. 总览：2026 HUD 在 EXE 侧的分工

- **主布局解析器** `0x143046470`（`.pdata [0x143046470,0x143049bbd)`，函数内 81 条 xorstr）：
  仅硬编码两处资源串 —— 主入口 `UI/HUD/2026/main.xui`（blob `0x149cf4310`，唯一引用点 `0x143046561`）与主图集 `Interface2/hud/2026/HUD.img`；
  其余按**控件名**从已加载的 xui 取件：`hud`/`drawOrder%i`/`center`/`left`/`right`/`hp`/`mp`/`shield`/`custom0`/`custom1`/`HPMPPercentage`/`fatigueGauge`/`expBar*`/`skillSlot%d`/`itemSlot%d`/**`informationFolder`**(0x1430497ab)/`hudOptionButton`/`quickSlotOptionButton`/`cerashop_button` …
- **HUD 管理器** mega 函数 `[0x145526430,0x14552c1fb)`（≈24KB，被 `0x145513a64` 调用）在 `0x145526f43` 调 `0x143046470`，并加载各子元素图集。
- ⇒ EXE 只认「主入口 + 主图集」两个路径串；**子面板内容/位置/图集全在 PVF**（B′ 立论成立，与 `layout_report.md` §0 一致）。

---

## 2. ① 活动/系统图标「折叠 vs 平铺」

### 已证事实

1. **控件类型由 PVF xui 声明**（不是 EXE 写死）：`hud-port\xui\us_ui_hud_2026_right.xui.xml` 第 30 行
   `<InfomationButtonFolderBox ... ID="STR:informationFolder" Pos="VECTOR:143, 26" Size="VECTOR:27, 27" widthMaxCount="NUM:7" buttonListXOffset="NUM:6" buttonListYOffset="NUM:5" listYOffset="NUM:-37" normalAniPath=".../InformationNoti_Normal00.ani" notifyAniPath=".../InformationNoti_Alarm00.ani" />`。
2. EXE 内有该类名与源文件（xorstr）：
   - `InfomationButtonFolderBox`（类名）blob `0x14a6c9cd8`，调用点 `0x144fefdf1`；其所在小函数 `0x144fefda0`（size 0x122）＝「返回类名」注册桩。邻近还有 `CNRDSkillFolderBox`、`CNSlideFolderBox` ⇒ 控制类工厂/注册区。
   - 源路径 `D:\Work\Jenkins5\src\DNFClient\RDAR\InformationButtonFolderBox.cpp`（blob `0x149d92cd0`）。
   - 断言串 `InfomationButtonFolderBox::getSortedButtonList`（blob `0x149d92e20`）。
3. **属性解析函数** `0x14332a020`（`.pdata [0x14332a020,0x14332a691)`），逐条 `GetIntAttr/GetStringAttr`：
   - `widthMaxCount` @`0x14332a1f5`，**默认值 `mov r8d,7` @`0x14332a201`** → 结果 `mov [rax+0x810], r13d` @`0x14332a324`
   - `buttonListXOffset`/`buttonListYOffset` → 打包存 `[rcx+0x868]` @`0x14332a343`
   - `listXOffset`/`listYOffset` → 存 `[rcx+0x870]` @`0x14332a35c`
   - `boxDirection`、`notifyAniPath`、`normalAniPath`（vtable+0x68 GetStringAttr）
   - `Interface/windowcommon.img`（@`0x14332a382`，控件底框图集）
4. **排布函数** `0x14332d230`（`.pdata [0x14332d230,0x14332db26)`，size 0x8f6）：
   - 调 `getSortedButtonList`（`0x14332d230`+`call 0x14332b5d0`，该函数 `.pdata [0x14332b5d0,0x14332c7a3)` size 0x11d3）取排序后的按钮列表存入 `this+0x8a8`；
   - 用 `[r15+0x868]`(buttonListX/YOffset) 与 `[r15+0x870]`/`[+0x874]`(listX/YOffset) 逐项算位置：`imul ebx, [r15+0x868]` @`0x14332d4d1`、`movd xmm13, [r15+0x870]` @`0x14332d532`；
   - 列表项按 `[rsi]` 的 type `test ecx,ecx / cmp ecx,1` 分两种（普通项 / 通知项）分别处理。
5. EXE 按控件名 `informationFolder` 绑定该控件（HUD 初始化器 `0x1430497ab`）。

### 反汇编（关键片段，capstone）

```
; 0x14332a020 属性解析
0x014332a1f5  lea  rcx, [rip + 0x6a687fc]      ; "widthMaxCount"
0x014332a1fc  call 0x146e8c7d0                 ; xorstr wchar stub -> 串
0x014332a201  mov  r8d, 7                      ; 默认值 7（第3参数）
0x014332a20a  mov  rcx, rsi                    ; script node
0x014332a20d  call rbx                         ; GetIntAttr(name, default=7)
0x014332a324  mov  dword ptr [rax + 0x810], r13d   ; this->widthMaxCount

; 0x14332d230 排布
0x014332d3e7  call 0x14332b5d0                 ; getSortedButtonList()
0x014332d4d1  imul ebx, dword ptr [r15 + 0x868]    ; buttonListXOffset
0x014332d532  movd xmm13, dword ptr [r15 + 0x870]  ; listXOffset
0x014332d5f4  je   0x14332d761                  ; item type == 0
0x014332d5fd  jne  0x14332d905                  ; item type != 1
```

### 是否可补丁

**不建议补丁。**
- 「折叠成一个活动按钮」是 `InfomationButtonFolderBox` **这个专用控件类**的固有行为（有独立的 `getSortedButtonList` 与排布逻辑），**不是**由单个阈值（`widthMaxCount`）在 `if` 里切换展开/折叠。
- `widthMaxCount` 语义是"每行最多几个"，把它从 7 改大**不会**把文件夹展开成 90CN 的平铺行——因为按钮的**数据源**（哪些通知/活动存在）由 EXE 通知系统喂进该控件，且该类只以"文件夹"形式绘制。
- 控件类型虽然写在 PVF xui 里，但 EXE 在 HUD 初始化器里**按 ID `informationFolder` 绑定该类并走其 vtable**；把标签换成普通容器会让 EXE 取件/绑定的对象类型不符（取件失败或行为丢失），属"改控件类型"风险区（`port_plan.md` §3.3 已列为红线）。

### 补丁候选

**无干净单点候选。** 若后续单独立项要动，可探索点（**未验证，非交付候选**）：
- `0x14332a201` 的默认 `mov r8d, 7`（仅影响缺省值）；
- 排布函数 `0x14332d230` 的项类型分支（`0x14332d5f4`/`0x14332d5fd`）。
这两处都不足以把类改成"平铺行"，需重写该类，收益低、风险高。

### 风险 / 未闭合

- 风险：任何改动触及控制类 vtable/绑定，可能引发 HUD 取件失败。
- 未闭合：`boxDirection` 的实际取值语义（水平/垂直）与其对最终形态的影响未逐路径验证；列表项 type 0/1 的确切含义（普通 vs 通知）未定名。

---

## 3. ② HP/MP 球

### 已证事实

1. **2026 球图集选择器** `0x144a7af60`（`.pdata [0x144a7af60,0x144a7b346)`，size 0x3e6）：
   - 加载 `Interface2/HUD/2026/HPMP_vessel.img`（blob `0x14a53d380`）两次（`0x144a7b0e9` / `0x144a7b215`，HP 与 MP 两支）；
   - 由状态值选帧：`cmp edx,0xf` 后接 `cmp ecx,1..6 → mov [rbx+0x58],1..7`，再 `cmp edx,0x14/0x15/0x16/0x17`。
2. **含经典器皿动画的装配函数** `0x145215a90`（`.pdata [0x145215a90,0x1452163fb)`，size 0x96b）同时引用：
   - `Interface2/HUD/2026/HUD.img`、**`UI/HUD/hpmp_vessel.ani`**（经典路径！`0x14521602d`/`0x1452160a9`）、
     `UI/HUD/hud_event/summer_2019/hpmp_vessel_event_1_top.ani`、`UI/HUD/Blood_Mage_MP_01/02.ani` 及其 event 变体；
   - 该函数以 `rdi` 指向的 HUD 对象为宿主，检测成员 `[rdi+0x410/0x420/0x430/0x440/0x8e8/0x8f8/0x908/0x918]` 与标志 `[rdi+0x8dc]`，按需加载动画。
3. 相关图集串（`resource_refs.tsv` 可查引用点）：
   `Interface2/HUD/2026/HPMP_vessel.img`、`Interface2/hud/2026/HUD.img`、`Interface2/hud/OrbHor.img`、
   `Interface2/hud/HP_shield/HP_shield.img`、`Interface2/hud/hud_event/hpmp_vessel_event_1.img`。
4. 数值装配控件在 HUD 初始化器 `0x143046470` 内取件：`hp`/`mp`/`shield`/`custom0`/`custom1`/`HPMPPercentage`/`ShiledGaugeEffect`/`hpStartPos`/`mpStartPos`（`layout_report.md` §2 亦列）。

### 是否可补丁

**可补，但性价比低；PVF 侧可先行。**
- 球体**外观**（球底器皿帧、环、百分比）绝大部分走 xui 几何 + 图集指向 → 纯 PVF 可改（B′ 步骤 2）。
- 球体**帧选择**（哪些状态用 vessel 的哪一帧/动画）在 EXE `0x144a7af60`，含硬编码 case（0xf/0x14..0x17），若要贴合 90CN 经典球需改这些 case 或改图集内容——成本高。
- 建议：先做 B′ 的 PVF 几何/图集，EXE 侧不动。

### 补丁候选

**无必要（未出）。** 若确认必须改帧映射，候选点在 `0x144a7af60` 的 `cmp edx,0x1?` 与 `mov [rbx+0x58],imm` 序列（需逐句实测语义后另立方案，本文不臆造字节）。

### 风险 / 未闭合

- 未闭合：`0x144a7af60` 的 `edx` 语义（16 进制状态码 → 帧）与 90CN 经典球的帧对应关系未逐值核对。
- 未闭合：经典 `UI/HUD/hpmp_vessel.ani` 在 115US 是否仍实际生效（该 ANI 属 `ui/hud/` 前缀；`hud-port` 未确认其 NPK 归属）。

---

## 4. ③ 幸运值条

### 已证事实

1. **115US EXE 中没有** `luck_gauge` / `luck_icon` / `hud_luck` 等 HUD 幸运值路径串：
   - xorstr 全量解码 `xorstr_current.txt` 0 命中；`luck` 的 114 条命中全部是协议/活动枚举（`ENUM_NOTIPACKET_LUCKY_*` 等），无 HUD 路径。
   - 明文/UTF-16 全文件扫描（ascii+utf16）0 命中。
2. **90CN EXE 中也没有** `luck_gauge`（复用 90CN 既有索引 `strings_all.tsv` grep，0 命中）。
3. **资源存在性**（`ImagePacks2` 目录）：
   - 115US：有 `sprite_interface2_hud_luck_icon.NPK`；**缺** `sprite_interface2_hud_luck_gauge.NPK`。
   - 90CN：`sprite_interface2_hud_luck_gauge.NPK` **存在**、`sprite_interface2_hud_luck_icon.NPK` 存在。

### 是否可补丁

**不可行（无目标点）。**
- 由于**两代 EXE 均无该路径串**，"由 EXE 硬编码一条 `luck_gauge` 路径来绘制"这一前提不成立 → 不存在可改的取件路径/常量。
- 90CN 里能看到幸运值条，说明其消费者是**间接引用**（很可能经资源 ID 表 `Etc/TechImageIndexFile*.etc`——见 `通用知识区\90CN-EXE\资源ID索引表TechImageIndex.md`：EXE 字符串里搜不到完整路径时先查该表），或由某 `.etc`/`.lst` 列表驱动；该消费者**本轮未定位**。
- ⇒ 结论：**不是"补资源即可"、也不是"改一条路径"**。正确路线是先补 `sprite_interface2_hud_luck_gauge.NPK`（资源），再定位消费者（ID 表 / etc 列表）；若消费者所在机制在 115US 已被移除，则还需 EXE 工作（当前无落点）。

### 补丁候选

**无（无 EXE 目标点）。**

### 风险 / 未闭合

- 未闭合（阻断项）：幸运值条的**消费者**（谁加载 `luck_gauge`）未定位——既非 EXE 明文/加密路径串，也不在 HUD xui（`hud-port\xui\*` grep `luck` 0 命中）。下一步应查 `Script.pvf` 的 `etc/techimageindexfile*.etc` 与 HUD 相关 `.etc` 列表。

---

## 5. ④ `bottabpanel` / `toptabpanel`

### 已证事实

1. **115US EXE 中无** `bottabpanel` / `toptabpanel` 串（xorstr 全量 0 命中；ascii+utf16 明文 0 命中）。
2. **90CN EXE 中亦无**（复用 `strings_all.tsv`，0 命中）。
3. 相近但**不是**该标签条的串（避免误判）：
   - `Interface2/hud/HUDTabIcon.img`（blob `0x1491cfa10`）：消费者是 **Raid/SpecialGauge 的 Tab 图标**——函数 `[0x14023f900,…)`（同函数含 `SpecialGaugeCommon.img`、`UI/hud/SpecialGauge/SpecialGauge_On_00.ani`、Siroco `Gauge_Number.img`）与 `[0x14070d020,…)`（Delezie Party）。
   - `tab_panel`（blob `0x1498cd110`）：消费者 `[0x141faf800,…)`，配 `home/dungeon_select/my_information/inventory/package/store/mission/collection/tab_btn_%d` ⇒ 是**游玩模式页签条**，非 HUD 底部标签。
   - `tabPanel_%d`（blob `0x14965f5e0`）：消费者 `[0x1412174e0,…)`，配 `accountView/characterList/guildItemNum/Etc/TimeLimitedItemsList_Univ.etc` ⇒ 是**账号/公会仓库页签**，非 HUD。
4. 与"图标/通知条"相关的**真实**EXE 机制：
   - 类 `CNRDEventNotificationBar`（类名 blob `0x14a6c97a0`，桩 `0x144fece70` 邻域；源 `.../UserNotification/CNRDEventNotificationBar.cpp`，见 `0x145f8211d`/`0x145f8212c`）。
   - 动画 `UI/HUD/EventNotification/EventNotification_00.ani`（blob `0x14a85bd80`）由函数 `[0x1455a6b10,0x1455a772c)`（size 0xc1c）加载；同函数还加载 `UI/Event/CommonAni/infomation_new.ani`、`infomation_complete.ani`、`.../Levelup/balloon_00.ani`、`Exciting_DFO_HUD.ani`、`ARADBall_hud_pop_up.ani`、`HUD_epic.ani`、`Missionicon_glow.ani` ⇒ 这是**事件通知气泡/图标分发**。
   - 图集 `Interface2/HUD/Information_button/Information_button.img`（+ `_cn`/`_jp`/`_univ`）存在（信息按钮图标图集）。

### 是否可补丁

**不可行（无目标点）。**
- 无 EXE 路径串 ⇒ 不存在"改路径"的补丁点。
- `bottabpanel_*.ani` 的绘制/显隐消费者本轮**未定位**；其资源是否在 115US 存在（美术侧记为存在）需按 NPK 条目核实，但**即便资源齐，也没有 EXE 取件串可改**。

### 补丁候选

**无。**

### 风险 / 未闭合

- 未闭合（阻断项）：`bottabpanel_on/off_*.ani` / `toptabpanel_*.ani` 的真实消费者未定位（EXE 无串、HUD xui 无声明）。需在 `Script.pvf` 的 UI 配置/`.etc` 与 NPK 条目索引里继续查；或确认它们是否为 115US 的**死资源**。

---

## 6. 上游两个 `.rdata` 串补丁：在 B′ 下是否还需要

**在 B′（保留 `UI/HUD/2026/main.xui` 主入口与 `Interface2/hud/2026/HUD.img` 主图集）前提下：不需要，且不建议落。**

| 补丁 | 位置 | B′ 下评估 |
|---|---|---|
| #1 `UI/HUD/2026/main.xui` → `UI/HUD/hud.xui` | blob `0x149cf4310`（foff `0x9cf4310`）期望字节(34B) `00000f00f54c389a9adb824eef11ad3f345d31cca1e9e4a78f8b8922b85ce325e858` | **不需要**：B′ 就是改 `2026/*.xui` 子面板，主入口保持 2026。落它反而**必坏** |
| #2 `Interface2/hud/2026/HUD.img` → `Interface2/HUD/HUD.img` | blob `0x149cf48c0`（foff `0x9cf48c0`）期望字节(50B) `00001700e94c1f9adddb8a4e790f734946b4fc0b9f55e590c42862fb5112d7f87e6f313e4b653fcf99e2d6745acb3f9ef6ba` | **不需要** |

**若非要走"经典解析器"路线（B″/C）会踩的坑：**
1. **补丁 #1 单独落 = 必坏**：`UI/HUD/2026/main.xui` 的解析器 `0x143046470` 是按 **2026 控件名**（`hud`/`drawOrder%i`/`center`/`left`/`right`/`fatigueGauge`/`expBar*`/`informationFolder`…）取件；经典 `hud.xui` 里没有这些名字 ⇒ 取件全部落空，HUD 残缺（多半不崩）。要能用，必须**另写一份"经典几何 + 2026 控件名占位"的 `hud.xui` 兼容版**。
2. **补丁 #2 单独落 = 指向不存在**：115US 全包缺 `Interface2/HUD/HUD.img`（`atlas_report.md` §1.1）⇒ 必须与美术侧候选 **C1（补 `sprite/interface2/hud/hud.img`）同时发**。
3. 顺序/纪律：先 C1 补图集 → 再造兼容 `hud.xui` → 才落 #1/#2；正式落盘走 `Server\client-patchs\unpacked-repatch`（精确原字节＋恢复＋相邻守卫，无整 EXE 副本，见 `115US\知识区\06_客户端补丁与资源.md`）。
4. 两个 blob 都在 `.rdata`，**不在**现役 `.text` 补丁洞（RVA `0x91857xx..0x9185D65`）内；落盘前仍须核 DNFUI 尺寸/ByteGuard 守卫是否覆盖该数据区。

> 本质：B″ 的工作量 ≈ B′（都要重写布局），却多了改 EXE 的风险 ⇒ 与 `port_plan.md` 一致，**不推荐**。

---

## 7. 未闭合（汇总）

1. ① 中 `boxDirection` 语义、列表项 type 0/1 命名未定；「平铺」需重写控件类，无单点补丁。
2. ② `0x144a7af60` 的 `edx` 状态码 ↔ 帧映射未逐值核对；经典 `UI/HUD/hpmp_vessel.ani` 在 115US 的 NPK 归属与实际生效未确认。
3. ③ 幸运值条**消费者未定位**（两代 EXE 皆无路径串）——阻断"补资源即可"的判断。
4. ④ `bottabpanel`/`toptabpanel` **消费者未定位**（两代 EXE 皆无路径串、HUD xui 无声明）。
5. 全库 `.rdata` blob 引用点以自写 disp32 扫描为准；IDA 库（现役 `115US\DFO.exe.i64`，建于 2026-10-07）仅对 `0x149cf4310` 抽样一致，对另外 4 个 blob 返回空（详见 `README.md` §5.6），不构成覆盖性结论。

---

## 8. 证据与复现

- 串表/引用册：`exe-index\xorstr_current.txt`、`exe-index\resource_refs.tsv`。
- 函数定位/反汇编：`exe-index\dump_by_va.py <VA>`、`dump_disasm.py <VA>`（capstone，.pdata 边界）。
- 字段访问扫描：`exe-index\scan_disp.py <disp…>`。
- 区间函数清单：`exe-index\list_funcs_range.py <lo> <hi>`。
- 90CN 对照：`90-CNC\任务区\20260929-90CN字符串与PE工具\index\strings_all.tsv`（既有，复用）。
- 命令示例：
  ```
  python exe-index\dump_by_va.py 0x14332a1fc 0x144a7b0f0 0x145215a02d
  python exe-index\dump_disasm.py 0x14332d230
  grep -iE "(luck_gauge|bottabpanel|toptabpanel)" exe-index\xorstr_current.txt   # 0 命中
  ```
