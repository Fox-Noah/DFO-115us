# HUD 剩余项消费者定位（③ 幸运值条 / ④ 事件通知条）

任务：`选图难度界面90CN还原_20261013` / `hud-port` 续查
样本：115US `.\`（只读）、90CN `D:\Game\DNF\90-CNC\`（只读）
日期：2026-10-13

> 只读取证 + 候选产物；**未部署**、**未改 EXE/PVF/ImagePacks2**。
> 候选放 `exe-index\candidate_rest\`；中间产物放 `exe-index\_pvfprobe\`。
> 新增工具：`exe-index\recover_fails.py`（全寄存器 `lea` 回搜抢救 FAIL 串）。

---

## 0. 结论速览

| 项 | 判定 | 关键事实 | 落点 |
|---|---|---|---|
| ③ 幸运值条 | **零落盘**（见 §8 最终更正）：资源**已存在**，只是以**别名块**形式挂在 `sprite_interface2_hud_aura_gauge.NPK` | 表登记已证（§7）；但 `NpkIndex.etc` 已把 `sprite/interface2/hud/luck_gauge/luck_gauge.img` 映射到既有组 `sprite_interface2_hud_aura_gauge.npk` row=1 (off=580/size=5195)；现役该 NPK entries=2（`aura_gauge.img` 与 `luck_gauge.img` 共用同一物理块） | **不落盘**；候选包**不得部署** |
| ④ bottabpanel/toptabpanel | **现役无消费者（疑死资源）** | EXE 对 `bottabpanel/toptabpanel/bottab/toptab/…` 全口径 **0 命中**；PVF 侧亦无任何 xui 引用（美术侧 `find-paths`：10 条 ANI 存在但 0 引用） | 无落点 |
| ④′ 事件通知条 vs "活动"按钮 | **不是宿主，二者并列**（见 §3） | `CNRDEventNotificationBar` 由 HUD 管理器 `0x145528f64` 创建；`informationFolder` 是 `right.xui` 控件 | 见 §3.2 |

> ⚠️ **对"ID 表否证"的复核（重要）**：美术侧《`_verify/luck_tabpanel_probe.md`》称 `etc/techimageindexfile*.etc` 抽出来是「纯整数 3 列表、不含路径名」，据此否掉 ID 表假设。**该结论不成立**——按 `通用知识区\115US-EXE\Pvf110容器与引擎读取.md` §2，Pvf110 **body 是 `LCG("mAIn")+zlib` 压缩存储**，`extract`（原始字节）拿到的是**压缩态**，在其上 grep 文本必然 0 命中（假阴性）；必须用 `decompile` 解码。实测与验证见 §6。

---

## 1. 方法与工具（可复现）

```
# PVF：全局检索 + 反编译（禁整包导出，仅按单文件）
PVF_PATH=<Script.pvf> PVF_CLIENT_EXE=<对应 exe> PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8 \
  D:/Game/DNF/pvfUtility/Pvf110.Cli.exe list "etc/"
  ... decompile "etc/techimageindexfile.etc" | techimageindexfile1 | techimageindexfile2
  ... search techimageindexfile "" all
# NPK
  D:/Game/DNF/通用工具区/NPK工具/npkutil/npkutil.exe verify|hash-entry|list|imginfo
# EXE
  exe-index\dump_by_va.py / dump_disasm.py / scan_disp.py / recover_fails.py（capstone + pe_static）
  跨版本对照复用 90-CNC\任务区\20260929-90CN字符串与PE工具\index\strings_all.tsv（既有，未重解）
```
中间产物（`exe-index\_pvfprobe\`）：`us_etc_list.txt`(15,045) / `cn_etc_list.txt`(3,025)、
`us_techimageindexfile{,1,2}.txt`、`cn_techimageindexfile{1,2}.txt`。

---

## 2. ③ 幸运值条

### 2.1 已证事实

**A. 两代 PVF 都有该表，且都登记了 luck_gauge 路径**

| PVF | 表 | 行 | 条目 |
|---|---|---|---|
| 115US | `etc/techimageindexfile.etc` | 1505/1506 | `752` → `sprite/interface2/hud/luck_gauge/luck_gauge.img` |
| 115US | `etc/techimageindexfile.etc` | 1507/1508 | `753` → `sprite/interface2/hud/luck_icon/luck_icon.img` |
| 115US | `etc/techimageindexfile2.etc` | 89817/89818 | `104909` → 同一 luck_gauge 路径 |
| 90CN | `etc/techimageindexfile2.etc` | 98025/98026 | `109012` → 同一 luck_gauge 路径 |
| 90CN | `etc/techimageindexfile2.etc` | 98027/98028 | `109013` → luck_icon 路径 |

> 格式：`数字 ID 行 + 图像路径行` 交替（type=1）。**115US 侧该路径登记是 115US 自带的**，不是本次添加。
> 表清单差异：115US 另有 `etc/techimageindexfile.etc`，90CN 无此表（90CN 只有 file1/file2）。

**B. 资源缺失（115US 缺 NPK）**

| 包 | 115US | 90CN |
|---|---|---|
| `sprite_interface2_hud_luck_gauge.NPK` | **不存在** | 存在（1 条目，`sprite/interface2/hud/luck_gauge/luck_gauge.img`，v5，23 帧，body 2862B） |
| `sprite_interface2_hud_luck_icon.NPK` | 存在（1 条目，v5） | 存在 |

**C. 全 PVF 检索该表名** → 仅命中表自身，无其它文件引用：
`search techimageindexfile "" all` → `# matches: 1 (mode=all)` ⇒ 消费者在客户端侧，不在 PVF 列表。

**D. EXE 侧：115US **无**该表名字符串**

- 115US xorstr 全量（216,815 条）**无** `TechImageIndexFile` / `techimageindexfile` / `ImageIndexFile`；
  明文 & UTF-16 全文件扫描亦 0 命中。
- 唯一相关名：`CCommonIndexFileManager::Initialize`（`0x14451e75e`），但同函数含
  `RDAR\TechnicalStatistic\CommonIndexOnHttp\CommonIndexHttpSender.cpp` ⇒ 属**遥测/统计**模块，非图像 ID 表装载器。
- 对照：**90CN EXE** 有 `Etc/TechImageIndexFile1.etc` / `TechImageIndexFile2.etc`（调用点 `0x1252121`/`0x1252135`，`strings_all.tsv`），由 90CN `sub_1252090` 装载（见 `通用知识区\90CN-EXE\资源ID索引表TechImageIndex.md`）。
- 抢救核查：对 188 条 FAIL 中 `blobs=[]` 的 156 条调用点做「全寄存器 `lea r,(rip+disp)` 回搜」，
  **抢救出 102 条**（`xorstr_recovered.txt`），其中**仍无**任何 ID 表串 ⇒ 115US 该表装载点**不是**一条可定位的路径常量。

### 2.2 判定

**归为"(a) 间接引用（ID 表）型、消费链未闭合"**（注：第二轮复核证实 ID 表确含该路径，见 §6.2）：

- 数据侧：115US 自带的 ID 表已登记 `sprite/interface2/hud/luck_gauge/luck_gauge.img`（(b) 不成立，无需加 PVF 行）。
- 但 EXE 侧对该路径名**零命中**（§6.1）⇒ 由 ID 表间接取件，而**该表的装载点在 115US EXE 中未按名定位**。
- ⇒ 补 NPK 是低风险且与 115US 自带数据一致的动作，但**"补完即恢复"仍需实机验证**。

### 2.3 改动清单（供主线部署用）

1. **新增资源包**：把 `sprite_interface2_hud_luck_gauge.NPK` 放入
   `.\ImagePacks2\`（115US 无同名文件 ⇒ 纯新增，不改任何现有包）。
2. **同步外部索引**：新增 NPK 后按 `npkindex-sync`（见 `115US\知识区\06_客户端补丁与资源.md`：`NpkIndex.etc` 经 npkindex-sync 门禁同步，按唯一物理块累计、拒绝别名分裂）重建 `NpkIndex.etc`。
3. **PVF**：**无需改动**（表已含行）。
4. 建议同时确认 `sprite_interface2_hud_luck_icon.NPK` 已存在（已确认存在，无需处理）。

### 2.4 候选产物（已生成并自检）

- 路径：`exe-index\candidate_rest\sprite_interface2_hud_luck_gauge.NPK`
- 来源：`D:\Game\DNF\90-CNC\ImagePacks2\sprite_interface2_hud_luck_gauge.NPK`（逐字节复制）
- 自检（命令见 §1）：
  - `npkutil verify` → `entries=1 hash_ok=true failed_imgs=0`；条目 `v5 frames=23 dds=1 roundtrip=true`。
  - `npkutil hash-entry` → 候选与源**同一哈希** `f2e231b43b7a5110c0d2f3f99cc48eacf7de6d1f3d93e952ec6d77ae05d9e87f`（2862B, offset 316）。
  - 整包 sha256：候选 `c6bc78b9d1c7a3a19b05476e43d75764282c902ee78c7cde71f3706d9ae5f989` ＝ 源（**逐字节一致**）。
  - 「非目标改动＝0」证明：115US `ImagePacks2\` 无同名文件（`ls | grep -i luck` 无 `..._luck_gauge.NPK`）⇒ 该候选为**纯新增**，不修改任何现有包。
  - 格式兼容：115US `sprite_interface2_hud_luck_icon.NPK` 与源 NPK 同为 v5、同 316B 头 ⇒ 可直接放入。

### 2.5 风险

- 若 115US 侧该 ID 表**实际未被装载**（§2.1D 未能按名定位装载点），补 NPK 可能看不出效果——属运行时验证项，不是资源错误。
- 新增 NPK 后若 `NpkIndex.etc` 未同步，客户端可能不识别新包。

### 2.6 未闭合

1. 115US EXE **未按名字定位** `techimageindexfile*.etc` 的装载点（无串；抢救 102 条后仍无）。可能：重构为其它名/其它模块（DLL）/已移除。
2. 该表「数字 ID →路径」的 ID 语义（是序号还是哈希）未定；因此"谁请求 luck_gauge 的 ID"未直接观测。
3. 结论 (a) 的**实机生效**需用户验证（补包 + 索引同步后）。

---

## 3. ④ 事件通知条（"活动"按钮宿主判定）

### 3.1 已证事实

1. **HUD 管理器同时创建 2026 主 HUD 与事件通知条**：
   `.pdata` 函数 `[0x145526430, 0x14552c1fb)`（≈24KB）内：
   - `0x145526f43` `call 0x143046470` —— 2026 `UI/HUD/2026/main.xui` 解析器；
   - `0x145528f64` `call 0x14552cae0` —— 该函数（`[0x14552cae0,0x14552cc8a)`）进而 `call 0x1455a6b10` 装载事件通知条。
   - 调用前置仅「对象非空（`test rax,rax; je`）」保护，**无版本/配置分支** ⇒ 通知条在 2026 HUD 下**无条件创建**。
2. **事件通知条本体**：
   - 类 `CNRDEventNotificationBar`（类名串 blob `0x14a6c97a0`，桩 `0x144fece70` 邻域；源 `RDAR\UserNotification\CNRDEventNotificationBar.cpp`；`::loadScript` 引用点 `0x145f82116`）。
   - 装载函数 `[0x1455a6b10,0x1455a772c)` 加载：`UI/HUD/EventNotification/EventNotification_00.ani`（`0x1455a712d`）、
     `UI/Event/CommonAni/infomation_new.ani`、`infomation_complete.ani`、`UI/Event/20150813_Levelup/balloon_00.ani`、
     `UI/Event/dfo/2016/0531/ExcitingDFO/Exciting_DFO_HUD.ani`、`ARADBall_hud_pop_up.ani`、`InfoCheck_00.ani`、`HUD_epic.ani`、`MissionQuest/Missionicon_glow.ani` 等。
3. **"活动"按钮是另一个东西**：`ui/hud/2026/right.xui` 第 30 行 `<InfomationButtonFolderBox ID="STR:informationFolder" Pos="(143,26)" widthMaxCount=7 normalAniPath="UI/HUD/2019StyleHUD/Animation/InformationNoti_Normal00.ani" …>`；
   其 ANI 路径 `InformationNoti_*` 在 EXE 中**0 命中** ⇒ 由 xui 属性提供。EXE 按控件 ID `informationFolder` 绑定（HUD 初始化器 `0x143046470` 的 `0x1430497ab`）。
4. **无任何 xui 声明事件通知条**：对 `hud-port\xui\*` 检索 `eventnotification|notification`（含大小写）**0 命中**
   ⇒ `CNRDEventNotificationBar` 是**纯代码创建**，位置/尺寸不由 PVF 控制。

### 3.2 判定

- **`CNRDEventNotificationBar` ≠ "活动"按钮的宿主。** 二者是 115US HUD 里**并列的两个子系统**：
  - "活动"按钮 = `InfomationButtonFolderBox`（`informationFolder`，在 `right.xui`，**PVF 可改**）；
  - 事件通知条 = `CNRDEventNotificationBar`（代码创建，**PVF 不可改**），装载 `EventNotification_00.ani` + 升级气球/史诗掉落/任务光效等。
- **能否仅靠 PVF 布局把「活动图标行」移到主 HUD 上方并展开？**
  - **可以移动**："活动"按钮本身是 `right.xui` 里的普通控件，改其 `Pos`/`Size`（或父容器）即可把它放到主 HUD 上方——**这一步纯 PVF 可行**。
  - **不能展开成平铺一行**：折叠/展开由 `InfomationButtonFolderBox` 类实现（排布 `0x14332d230`，取序 `getSortedButtonList` `0x14332b5d0`，属性解析 `0x14332a020`），EXE 按 ID 绑定其 vtable —— **卡在这一步**。
  - 若想直接改**事件通知条**的位置/显隐：**卡在"无 PVF 落点"**——它没有 xui，位置与显隐由 EXE 决定。

### 3.3 风险 / 未闭合

- 风险：把 `informationFolder` 换控件类型或增删控件会破坏 EXE 按 ID 的绑定（同 `port_plan.md` §3.3 红线）。
- 未闭合：`CNRDEventNotificationBar` 当前是否**可见**、绘制在屏幕何处、与 `informationFolder` 是否有内容联动（例如是否把通知喂给文件夹）未逐路径验证；其位置常量/绘制函数未定位。

---

## 4. 候选与命令清单

| 产物 | 路径 | 说明 |
|---|---|---|
| 候选 NPK | `exe-index\candidate_rest\sprite_interface2_hud_luck_gauge.NPK` | ③ 用；纯新增，sha256 `c6bc78b9…989` |
| 抢救串表 | `exe-index\xorstr_recovered.txt` | 102 条 FAIL 抢救结果（无 ID 表串） |
| PVF 中间产物 | `exe-index\_pvfprobe\` | 两代 etc 列表 + 三/两张 ID 表反编译 |
| 脚本 | `exe-index\recover_fails.py` | 全寄存器 lea 回搜 |

部署（由主线执行，非本任务）：
```
1) copy candidate_rest\sprite_interface2_hud_luck_gauge.NPK -> 115US\ImagePacks2\
2) npkindex-sync（重建 NpkIndex.etc）
3) 实机验证幸运值条
```

---

## 5. 未闭合汇总

1. ③ 115US 侧 ID 表装载点未按名定位；ID 语义未定；补包后实机效果待验。
2. ④ `CNRDEventNotificationBar` 的可见性/位置/与文件夹的内容联动未定位。
3. 「活动图标平铺」无论 PVF 还是 EXE 都无单点改法（① 结论，见 `HUD_EXE_绘制与补丁方案.md`）。

---

## 6. 第二轮：全口径资源名扫描 + 对"ID 表否证"的复核

### 6.1 资源名全口径扫描（脚本 `scan_rest_names.py`，输出 `_pvfprobe\scan_rest_names.out.txt`）

口径三选：**A** xorstr 全量解码表（217,003 行）；**B** FAIL 抢救表（102 行）；**C** EXE 原始字节的 ascii + UTF-16LE。

| 资源名族 | A 解码表 | B 抢救表 | C ascii | C utf16 |
|---|---|---|---|---|
| `luck_gauge` / `Luck_Gauge` / `LuckGauge` / `luckgauge` | **0** | **0** | **0** | **0** |
| `luck_icon` / `Luck_Icon` / `LuckIcon` / `luckicon` | **0** | **0** | **0** | **0** |
| `hud_luck` / `HudLuck` / `luck_bar` / `luckbar` / `luckgaugebar` | **0** | **0** | **0** | **0** |
| `bottabpanel` / `toptabpanel` / `BotTabPanel` / `TopTabPanel` | **0** | **0** | **0** | **0** |
| `bottab` / `toptab` / `bot_tab` / `top_tab` | **0** | **0** | **0** | **0** |
| （对照）`hpmp_vessel` / `HPMP_vessel` | **12** | **0** | **0** | **0** |

复现：`python exe-index\scan_rest_names.py`
（对照项 `hpmp_vessel` 有 12 命中，证明扫描口径有效、非"全表搜不到"。）

**⇒ EXE 对 luck / bottabpanel / toptabpanel 三类名字 **零命中**（三种口径均零）。**

### 6.2 对"ID 表不含路径"的复核（裁定：该否证无效）

**(1) 原始字节确为二进制/压缩态**（与美术侧观察一致）：
`extract etc/techimageindexfile.etc` → 79,720 B，开头 `0001 0000 0006 71A04C0F 0002 0000 0006 C9D5B30F …`（`<u16 id><u16 pad><u16 len>` 记录流）；
文件内 `#PVF_File` / `sprite/` / `.img` / `activestatus` 的 ascii 与 utf16 **全 0**；
`techimageindexfile1.etc`（900,000 B）同样 `.img` 0 命中。
⇒ 与 `Pvf110容器与引擎读取.md` §2「body = LCG("mAIn")+zlib」一致：**extract 拿到的是压缩态**。

**(2) `decompile` 解码后确有路径，且可复现**：
`decompile etc/techimageindexfile.etc`（`PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8`）输出 15,946 行，其中
```
	752
	sprite/interface2/hud/luck_gauge/luck_gauge.img
	753
	sprite/interface2/hud/luck_icon/luck_icon.img
```
（同表 id 750/751 = information_button_level02 等，符合 `interface2/hud/*` 邻域。）

**(3) 解编译口径经"既有知识"逐点验证**：
本任务对 **90CN** 的 `etc/techimageindexfile2.etc` 同法解码，得到
`104727 → sprite/common/etc/npcquest.img`、`60001 → sprite/character/mage/equipment/weapon/rod/mg_rod2803d.img`，
与既有正文 `通用知识区\90CN-EXE\资源ID索引表TechImageIndex.md` 记录**逐字一致**。
⇒ 解编译口径可信；"ID 表不含路径"是把**压缩字节**当文本 grep 造成的**假阴性**。

**(4) 结论修正**：`etc/techimageindexfile.etc` / `techimageindexfile2.etc` **确实**把 `sprite/interface2/hud/luck_gauge/luck_gauge.img` 登记为资源路径（115US id 752 / 104909；90CN id 109012）。
但 ③ 的 **EXE 侧仍无直接路径消费**（§6.1 三口径全零），且该 ID 表在 115US EXE 中的**装载点未按名定位** ⇒ ③ 归 **"间接引用（ID 表）型、消费链未闭合"**，不是"纯死资源"，也不是"已证间接消费"。

### 6.3 ④ 的最终判定

- EXE：`bottabpanel` / `toptabpanel` 及其变体**三口径全零** ⇒ 无直接消费。
- PVF：美术侧 `find-paths` 有 10 条 `ui/hud/{bot,top}tabpanel_{on,off}_0{0,1}.ani(+.als)`，但**全 PVF 无任何 xui 引用**（`ui/hud/*.xui` 与 `hud-port\xui\*` 检索均 0）。
- **⇒ 四路（EXE 串 / EXE 明文 / HUD xui / PVF 引用）皆无命中 ⇒ 判"现役无消费者（疑死资源）"。**

### 6.4 ④′ 事件通知条与"活动"按钮（§3 结论维持）

- 二者由**同一 HUD 管理器** `[0x145526430,0x14552c1fb)` 分别创建（`0x145526f43`→main.xui；`0x145528f64`→`0x14552cae0`→事件通知条），但**是不同对象、不同 ANI 组**：
  通知条 ANI = `UI/HUD/EventNotification/EventNotification_00.ani` 等；"活动"按钮 ANI = xui 属性给的 `UI/HUD/2019StyleHUD/Animation/InformationNoti_*.ani`（EXE 0 命中）。
- ⇒ **不是宿主关系**（判据：不同构造对象 + 不同 ANI 来源 + 文件夹自身带 `normalAniPath/notifyAniPath`）。
- 它是什么：事件/气球通知条（Levelup balloon、史诗掉落 HUD_epic、任务光效 Missionicon_glow、ExcitingDFO、ARADBall 等）。
- 由谁摆位：由 HUD 管理器创建、**无 xui 声明** ⇒ 位置/显隐在 EXE 内部；**具体位置常量未定位（未闭合）**。

---

## 7. 第三轮：与美术侧矛盾的**单一口径裁定**（(a) vs (b)）

### 7.1 我的读法（可复核）

**命令**（项目标准 PVF 读者，同一命令美术侧解 xui 亦在用）：
```
PVF_PATH=./Script.pvf PVF_CLIENT_EXE=./DFO.exe \
  PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8 \
  D:/Game/DNF/pvfUtility/Pvf110.Cli.exe decompile "etc/techimageindexfile.etc"
```
**行号 = 解编译文本的行号**（不是原始字节偏移）。文本第 1504–1510 行：
```
	751
	sprite/interface2/hud/level02.img
	752
	sprite/interface2/hud/luck_gauge/luck_gauge.img
	753
	sprite/interface2/hud/luck_icon/luck_icon.img
	754
```
（`techimageindexfile2.etc` 第 89817/89818 行同路径，id `104909`。）

**同 id 处的原始字节**（`_pvfprobe\raw\ext\etc\techimageindexfile.etc`，10B/行，id=752 → foff `(752-1)*10 = 7510`）：
```
00001d36: b40f 00ed 0200 0006 9bcb b40f 00ee 0200
00001d46: 0006 1bcc b40f 00ef 0200 0006 a5cc b40f
00001d56: 00f0 0200 0006 e9cc b40f 00f1 0200 0006   <-- id=752 行
00001d66: 49cd b40f 00f2 0200 0006 a5cd b40f 00f3
```
- 单行 10B，结构（实测）：`[u8 00][u16 id(LE)][u8 00][u16 0x0600][u32 payload]`；
  id 字段与解编译行号**逐条相等**（`id 连续且 == 行号: True`，共 **7,972** 条 = 79,720 B ÷ 10，无尾字节）。
- **原始字节里没有路径字符串**（`#PVF_File`/`sprite/`/`.img` 的 ascii 与 utf16 **全 0**）——**与美术侧观察一致**。

### 7.2 两条观察为何不矛盾

- 该表存的是「**id → 数值引用**」，`decompile` 把该引用**解析为路径串**后输出；所以"原始字节无路径" ≠ "表里没有该登记"。
- **计数一致**（三次全中，最有力的旁证）：

| 表 | raw 大小 | ÷10 | 解编译条目数 |
|---|---|---|---|
| 115US `...file.etc` | 79,720 | 7,972 | 7,972（15,946 行−2 头） |
| 115US `...file2.etc` | 612,890 | 61,289 | 61,289 |
| 90CN `...file2.etc` | 685,200 | 68,520 | 68,520 |

- **口径经既有知识逐字验证**：同命令/同 env 解 **90CN** 该表得 `104727 → sprite/common/etc/npcquest.img`、`60001 → sprite/character/mage/equipment/weapon/rod/mg_rod2803d.img`，与正文 `通用知识区\90CN-EXE\资源ID索引表TechImageIndex.md` **逐字一致**。
- **独立命令路径复核（决定性）**：用与 `decompile` 不同的 CLI 代码路径 `search`：
  ```
  Pvf110.Cli.exe search "luck_gauge" "" type1
  → etc/techimageindexfile.etc  type=1
  → etc/techimageindexfile2.etc type=1
     # matches: 2 (mode=type1)
  ```
  ⇒ **PVF 自身的全文检索在两张表里命中 `luck_gauge`**。压缩态原始字节 grep 得到 0 是**假阴性**。
  （同法 `search "bottabpanel" "" type1` → 仅 `ui/hud/bottabpanel_on_00.ani.als`、`ui/hud/toptabpanel_on_00.ani.als`，仍**无 xui** ⇒ ④ 结论不变。）

### 7.3 裁定

**结论 = (a)：表里确有 `752 → sprite/interface2/hud/luck_gauge/luck_gauge.img` 的登记**（以项目 PVF 读者的解编译/检索输出为准；原始字节为数值引用、不含内联路径，两者不矛盾）。

**残留（诚实标注）**：`payload(u32)` 到路径的**解析机制**（池偏移/索引）我未逐字节验证；若需绝对确证，可由美术侧用**同一 `decompile`** 重跑一次即可复现（口径一致即无争议）。

### 7.4 对部署问题的回答（NpkIndex.etc）

- `NpkIndex.etc`（4,309,261 B）**整体加密/混淆**：ascii / utf16 / utf16be 对 `luck_gauge`、`luck_icon`、`sprite_interface2_hud` **全 0** ⇒ 我无法直接读其行，须用项目 `npkindex-sync` 工具。
- 资源链（`通用知识区\115US-EXE\NPK外部索引与资源加载.md`）：`资源路径 → 解析 → NpkIndex.etc 的包名与位置 → NPK 条目数据`。⇒ **只放包、不动 ETC，只有在 ETC 已存在该路径且 (pack,offset,size) 与候选条目一致时才正确。**
- 候选包条目实测：`sprite/interface2/hud/luck_gauge/luck_gauge.img`，**header 316 B，body 2,862 B，v5**（整包 3,178 B，sha256 `c6bc78b9…f989`）。**核对点：ETC 行若存在，其 offset/size 应为 316/2862、包名 `sprite_interface2_hud_luck_gauge.NPK`。**
- `append-groups` 报 `new entry pathname is invalid or already mapped` 提示**该路径可能已在 ETC 中被映射**（→ 属"已有行"分支，则放包即可，但必须核对 offset/size）。
- `plan --packs sprite_interface2_hud_luck_gauge.npk` 报 `unknown or empty whitelist pack` ⇒ 该工具**只认既有白名单包名**；**新建包名会落在白名单外**。两条可行路线：
  1. **扩展白名单**后同步该新包（保留 90CN 的包名与内部路径，最贴合 115US 现役 ID 表登记）；
  2. **把该条目并入一个既有白名单包**（路径不变即可被解析），代价是该包 offset 顺延、需整体 ETC 同步，且不影响其它条目字节。
- 无论哪条，**都必须走项目的只读比较→候选→门禁安装→全量回验链**（同 `NPK外部索引与资源加载.md` §后续改动接口），并保留原 `NpkIndex.etc` 备份（现 `befa98d0…`）。

---

## 8. 最终更正（2026-10-13 收束轮，**覆盖 §7.3/§7.4**）

**③ 判定更正为「零落盘」——`luck_gauge` 资源在 115US 本来就存在，只是以别名块复用。**

- `NpkIndex.etc` 已把 `sprite/interface2/hud/luck_gauge/luck_gauge.img` 映射到**既有组** `sprite_interface2_hud_aura_gauge.npk` **row=1, offset=580, size=5195**（非独立组）。
- 现役 `ImagePacks2\sprite_interface2_hud_aura_gauge.NPK`（sha256 `20200839…4ce0ac`）**entries=2**：`aura_gauge.img` 与 `luck_gauge.img` **共用同一物理块**（off=580/size=5195，entry sha256 均 `b7d6d8d0…34b7`）；ETC 与该包逐字段一致（隔离镜像 `plan` → `changed_records=0`）。
- 内容与 90CN **等价**：23/23 帧尺寸一致，逐像素最大差 18 / 平均 2.207，与「115US aura vs 90CN aura」跨代重编码基线数值完全相同。
- ⇒ **§7.3 的 (a) 表述需限定**：表登记确实存在（该部分是**对的**，且被美术侧独立复核逐字一致），但**缺失的不是资源**，而是我把"ETC 里没有独立 luck_gauge 组"误读成了"资源缺失"。**结局是零落盘。**
- **候选 `candidate_rest\sprite_interface2_hud_luck_gauge.NPK` 不得部署**（team-lead 已删除误放文件；若曾误拷，直接删文件即恢复，ETC 无需同步）。`append-groups` 被拒根因是 `npkindex_sync.py:381` 的 `path.hex() in paths`（路径已被既有组映射），非形态非法；`plan --packs sprite_interface2_hud_luck_gauge.npk` → `unknown or empty whitelist pack`（ETC 无该组名 ⇒ 客户端按 ETC 不会加载该独立包）。

### 8.1 ④ 结案（双口径合并）

- EXE 侧三口径全零（§6.1）+ PVF 侧 `ui/` 全量 5,214 个 .xui 对 `bottabpanel`/`toptabpanel`/`luck_gauge`/`luck_icon` **0 引用**（美术侧 `search … "ui/" all`）⇒ **`bottabpanel`/`toptabpanel`＝现役无消费者（死资源），可结案**。
- ④′ 事件通知条 ≠ "活动"按钮宿主（并列；通知条纯代码创建、无 xui）——维持 §3/§6.4，位置常量未定位（未闭合）。

### 8.2 保留（经双方独立复核一致）

- **ID 表口径**：Pvf110 body 是 `LCG("mAIn")+zlib` 压缩态，`extract` 上 grep 文本必然**假阴性**，须以 `decompile`/`search` 为准。美术侧已撤回原否证并作废相关脚本。
- ID 表为**代内序号**：同一 ID 在两代/两表指向不同路径（115US file1 同ID同路径仅 252/60000、file2 0/61289）⇒ 不可跨代当标识。

### 8.3 附带发现（非本任务范围，供登记）

美术侧实测现役 `npkutil verify`：`field_mismatch_rows=558 / 65 包`（HUD 无关，多为 `sprite_common_etc*`、`sprite_contents_*_ui`；这些包 mtime=当日 17:48–17:49，当日共 66 个 NPK 被改写），而同日 17:35 在上一版 ETC（`92d14428…`）上为 0 ⇒ **疑有另一路批量部署未跑 npkindex-sync**。目标组不在失配列表内。
