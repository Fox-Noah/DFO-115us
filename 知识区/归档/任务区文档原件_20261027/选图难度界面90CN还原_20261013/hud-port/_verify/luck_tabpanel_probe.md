# 未定位项取证：幸运值条 / bottabpanel（PVF 侧闭合尝试）

来源：`exe-resource-indexer` 的 EXE 侧结论（`exe-index\HUD_EXE_绘制与补丁方案.md`）指出两代 EXE 均无 `luck_gauge`/`luck_icon`/`bottabpanel`/`toptabpanel` 路径串，
建议我在 PVF 侧查 `Etc/TechImageIndexFile*.etc` 或 HUD 相关 etc 列表以闭合。

> **⚠️ 本文已更正（2026-10-13 二轮 + 三轮）**：初版 §2/§5 的「ID 表不含路径名」**结论无效**（已撤回）。三轮进一步把**根因**钉准了：
> 该条目 body 是**二进制数值表**（不是文本、也不是压缩流），逐行 `[u8 hdr][u16 id][u8 hdr][u16 tag][u32 payload]`，`payload` 是**由客户端/decompiler 解析成资源路径的引用**，body 内**不含明文路径** ⇒ 在其上 grep 文本必然 0 命中。
> （二轮我曾沿用「压缩态」解释，**不准确**：extracted 字节里能直接看到**顺序递增的 u16 id**，说明该 body 未被压缩；真正的假阴性原因是**引用间接**。）
> 旧脚本 `_etc_scan.py` / `_etc_idtable_cmp.py` / `_etc_hashprobe.py` **已作废**（在数值表字节上做文本/哈希分析无意义），替代为 `_etc_idtable_cmp2.py`（对 `decompile` 文本比对）。

### 原始行结构（三轮已证，`_etc_scan.py` 作废后的直接验证）

| 表 | 大小 | 行宽 | 行数 | id 区间 | `[4:6]` tag |
|---|---|---|---|---|---|
| 115US `techimageindexfile.etc` | 79,720 | **10 B** | 7,972 | 1 – 7,972（顺序） | 恒 0x0600 |
| 115US `techimageindexfile1.etc` | 900,000 | **15 B** | 60,000 | 1 – 60,000（顺序） | 0（多出 5 B/行 ⇒ 第 3 列，对应解编译里的 `auxnum`） |
| 115US `techimageindexfile2.etc` | 612,890 | **10 B** | 61,289 | 60,001 – 121,290（顺序） | 0x0600 / 0x0800 |
| 90CN `techimageindexfile1.etc` | 600,000 | **10 B** | 60,000 | 1 – 60,000（顺序） | 恒 0x0600 |
| 90CN `techimageindexfile2.etc` | 685,200 | **10 B** | 68,520 | 60,001 – 128,520（顺序） | 恒 0x0600 |

逐行 `[u8][u16 id][u8][u16 tag][u32 payload]`（id 在 bytes[1:3]，**不是** u32@[0:4]——初版把前导 `00` 读进 id 才导致「行宽 8/10/16 皆整除」的困惑；file1 因 115US 多一列而变 15 B，这就是「行宽无法唯一确定」的答案）。
每种表的 `行数 == decompile 条目数`（7,972 / 60,000 / 61,289 / 60,000 / 68,520），**四路对齐** ⇒ `decompile` 口径可信。

---

## 1. `find-paths`（PVF 目录编目，只读）—— 已证

```
$ pvfUtility find-paths "tabpanel"
ui/hud/bottabpanel_on_00.ani.als   ui/hud/toptabpanel_on_00.ani.als
ui/hud/bottabpanel_off_00.ani      ui/hud/bottabpanel_off_01.ani
ui/hud/bottabpanel_on_00.ani       ui/hud/bottabpanel_on_01.ani
ui/hud/toptabpanel_off_00.ani      ui/hud/toptabpanel_off_01.ani
ui/hud/toptabpanel_on_00.ani       ui/hud/toptabpanel_on_01.ani
# catalog-only matches=10
$ pvfUtility find-paths "luck"     → 只有 contents/**/monster/**/luckyattack*.act、lucky_gilt_bronze_bug（无 ui/hud/luck*）
$ pvfUtility find-paths "hud/luck" → 0 命中
$ pvfUtility find-paths "hudtab"   → 只有 ui/hud/specialgauge/{delezie_of_plague,siroco}/*_hudtabiconeffect_*.ani（Raid SpecialGauge）
```

### 1.1 全量 `ui/**.xui` 引用扫描（二轮新增，**决定性**）

```bash
# PVF 共 5214 个 ui/**.xui
$ pvfUtility search "bottabpanel" "ui/" all   → # matches: 2   （仅 ui/hud/bottabpanel_on_00.ani.als 与其自身，**无 .xui**）
$ pvfUtility search "toptabpanel" "ui/" all   → # matches: 2   （同上，**无 .xui**）
$ pvfUtility search "luck_gauge"  "ui/" all   → # matches: 0
$ pvfUtility search "luck_icon"   "ui/" all   → # matches: 0
```
⇒ **PVF 侧全部 5,214 个 `ui/**.xui` 中，没有任何一个引用 `bottabpanel` / `toptabpanel` / `luck_gauge` / `luck_icon`。**

---

## 2. `etc/techimageindexfile*.etc`：**确实含资源路径登记**（更正）

- `batch-extract` 得到的是**数值引用表 body**（79,720 / 900,000 / 612,890 B），其上 ascii/UTF-16 全 0 命中 —— 属**假阴性**（body 不含明文路径），不可作为判据。
- 用 `decompile`（`PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8`）解出后是 `#PVF_File` + 「ID 行 / 路径行」交替的**两份制文本**，**含完整资源路径**（引用被解析为路径）：

| 文件 | 条目数 | ID 区间 | 形态 |
|---|---|---|---|
| 115US `techimageindexfile.etc` | **7,972** | 1 – 7,972 | `<TAB>id` ↵ `<TAB>path` |
| 115US `techimageindexfile1.etc` | 60,000 | 1 – 60,000 | `<TAB>id<TAB>auxnum` ↵ `<TAB>path` |
| 115US `techimageindexfile2.etc` | 61,289 | 60,001 – 121,290 | `<TAB>id` ↵ `<TAB>path` |
| 90CN `techimageindexfile1.etc` | 60,000 | 1 – 60,000 | `<TAB>id` ↵ `<TAB>path` |
| 90CN `techimageindexfile2.etc` | 68,520 | 60,001 – 128,520 | `<TAB>id` ↵ `<TAB>path` |
| （90CN **无** `techimageindexfile.etc`） | — | — | — |

### 2.1 目标资源在两代的登记（已证，与 `exe-resource-indexer` 一致）

| 世代/表 | 路径 | ID |
|---|---|---|
| 115US `techimageindexfile.etc` 第 1506 行 | `sprite/interface2/hud/luck_gauge/luck_gauge.img` | **752** |
| 115US `techimageindexfile.etc` 第 1508 行 | `sprite/interface2/hud/luck_icon/luck_icon.img` | **753** |
| 115US `techimageindexfile2.etc` 第 89818 行 | 同上 luck_gauge | **104909** |
| 115US `techimageindexfile2.etc` 第 89820 行 | 同上 luck_icon | **104910** |
| 90CN `techimageindexfile2.etc` 第 98026 行 | 同上 luck_gauge | **109012** |
| 90CN `techimageindexfile2.etc` 第 98028 行 | 同上 luck_icon | **109013** |

> **ID 命名空间彼此独立**（已证）：同一个 ID 752 在 115US `file.etc` = `interface2/hud/luck_gauge/luck_gauge.img`，在 115US `file1.etc` = `character/demonicswordsman/.../kalla/finish_front_normal.img`，在 90CN `file1.etc` = `character/creator.img`。
> ⇒ 这些表是 **generation-specific 的「槽位号 → 资源路径」**，ID 不跨代稳定；消费者按上下文选用哪张表。

### 2.2 两代表比对（`_etc_idtable_cmp2.py`，对 decompile 文本）

| 表 | ID 数（us/cn） | ID 交集 | 同 ID 同路径 | 路径集（us/cn） | 路径交集 |
|---|---|---|---|---|---|
| `file1`（ID 1–60000） | 60,000 / 60,000 | 60,000 | **252** | 60,000 / 60,000 | 52,275 |
| `file2`（ID 60,001+） | 61,289 / 68,520 | 61,289 | **0** | 61,289 / 68,520 | 57,659 |

⇒ ID 是**代内序号**（同 ID 不同路径极多），不是稳定标识；两代**功能等价但不可整表互替**（115US 另有一张 90CN 没有的 `file.etc`）。

---

## 3. 结论（更正后）

1. **ID 表确实登记了 `luck_gauge`/`luck_icon`**（两代皆然）⇒ 初版「否掉 ID 表假设」**撤回**。该表**不能**用来定位「谁在绘制」——它只提供「槽位号 → 资源路径」，没有控件类/消费者信息。
2. **bottabpanel / toptabpanel**：PVF 侧资源齐（10 条），但
   - 全部 5,214 个 `ui/**.xui` **无任何引用**（本轮 `search "ui/"` 全量实测）；
   - EXE 侧四路口径全空（`exe-resource-indexer`）。
   ⇒ 两侧一致：**现役无消费者，疑死资源**。
3. **幸运值条**：归「**间接引用（ID 表）型**、消费链未闭合」——EXE 无直接路径消费，但 ID 表有登记；且路径**已能解析**（115US 由 `sprite_interface2_hud_aura_gauge.NPK` 内别名块提供，见 `luck_gauge_落盘结论.md`）⇒ **无需任何落盘**。
4. 已同步到 `port_plan.md` §7 第 3/4 条与 `layout_report.md` §1.1(b)/§3.2/§4.3（「消费者未定位 / 疑死资源」）。

---

## 4. 复现命令（更正后）

```bash
# 编目 + 全量 xui 引用扫描
pvfUtility find-paths "tabpanel" / "luck" / "hudtab" / "imageindex"
PVF_PATH=<115US Script.pvf> pvfUtility search "bottabpanel" "ui/" all
PVF_PATH=<115US Script.pvf> pvfUtility search "toptabpanel" "ui/" all
PVF_PATH=<115US Script.pvf> pvfUtility search "luck_gauge"  "ui/" all
PVF_PATH=<115US Script.pvf> pvfUtility search "luck_icon"   "ui/" all

# ID 表：必须先 decompile（extract 出来的是数值引用表，无明文路径）
export PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8
PVF_PATH=<115US Script.pvf> pvfUtility decompile "etc/techimageindexfile.etc"  > _etc/decomp/us_techimageindexfile.etc.txt
PVF_PATH=<115US Script.pvf> pvfUtility decompile "etc/techimageindexfile1.etc" > _etc/decomp/us_techimageindexfile1.etc.txt
PVF_PATH=<115US Script.pvf> pvfUtility decompile "etc/techimageindexfile2.etc" > _etc/decomp/us_techimageindexfile2.etc.txt
PVF_PATH=<90CN  Script.pvf> pvfUtility decompile "etc/techimageindexfile1.etc" > _etc/decomp/cn_techimageindexfile1.etc.txt
PVF_PATH=<90CN  Script.pvf> pvfUtility decompile "etc/techimageindexfile2.etc" > _etc/decomp/cn_techimageindexfile2.etc.txt

# 解析与两代比对
python _etc_idtable_cmp2.py
```

---

## 5. 未闭合

1. 消费者链：ID 表提供「槽位号→路径」，但**谁**按该槽位号去取图、以及 luck 槽（752 / 104909 / 109012）由哪段 EXE 逻辑使用，**未定位**（`exe-resource-indexer` 的 EXE 四路口径全空）。
2. bottabpanel/toptabpanel：两侧均无消费者，判「疑死资源」，但**未做实机验证**（例如是否由某活动态运行期路径加载）。
3. `techimageindexfile.etc`（115US 独有，ID 1–7972）与 `file1`（ID 1–60000）**ID 区间重叠**：两者命名空间如何区分（按调用上下文？按 ID 高位？）未闭合。

---

## 6. 相关产物

| 路径 | 内容 |
|---|---|
| `_etc/decomp/{us,cn}_techimageindexfile*.etc.txt` | 两代 ID 表 **decompile 文本**（正确口径） |
| `_etc/{out,cn/out}/etc/*.etc` | `batch-extract` 的**数值引用表**原始字节（仅存证；**不可**直接 grep） |
| `_etc_idtable_cmp2.py` | 对 decompile 文本解析 + 两代比对（**现役脚本**） |
| `_etc_scan.py` / `_etc_idtable_cmp.py` / `_etc_hashprobe.py` | **已作废**（在数值表字节上做文本/哈希分析无意义，保留仅为可追溯） |
