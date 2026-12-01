# font-cn-align2 — 按「真实生效路径」对齐国服字体（第二版，取代 font-cn-align 的绑定串改法）

## 为什么有第二版

第一版（`../font-cn-align/`）把 `InitFontSystem` 里 22 处绑定串改成 `SimSun`，还写了 4 个
国服里根本不存在的路径（`gulim.ttc` / `SimSun.ttc`）→ 客户端「字体系统初始化失败 (6)」。
**整包已 revert。** 那一版错在：把「绑定表里出现的名字」当成了目标，而不是「实际生效的字体」。

## 这一版的依据：gulim.ttc 存在性分支

`InitFontSystem`（115US VA `0x145999470`）第一槽的开头：

```
0x0145999571  call  0x146ec0de0      ; 谓词：系统里有没有 gulim.ttc
0x0145999576  test  al, al
0x0145999578  jne   0x1459995dd      ; 有 → 用另一套常量
0x014599957a  lea   rcx,[rip+..]     ; 没有 → 走这里的兜底常量（面名）
0x01459995aa  lea   rcx,[rip+..]     ; 兜底常量（路径）
```

中国 Windows 上系统 `gulim.ttc` 不存在 ⇒ **两端都走兜底分支**，所以差别只在兜底常量：

| | 兜底 面名 | 兜底 路径 | 实际生效 |
|---|---|---|---|
| 115US（改前） | `Noto Sans SC Bold` | `Fonts/NotoSansSC-Bold.otf` | **黑体（无衬线）** |
| 国服 | `Noto SerifSC SemiBold` | `Fonts\gulim.ttc`（国服没有该文件）→ 按面名落到 `NotoSerifSC-SemiBold.otf` | **宋体体（有衬线）** |

**这就是「国服像宋体、115US 像黑体」的根因。**

国服首槽的面名由两种独立方法一致得出：
- `work/slotre.py`（跟踪 `rcx = lea [rbp-0x60]` 栈上槽对象 + `rdx = lea [rbp+X]` wstring 暂存区）
- `work/slotpair.py`（setter 与最近一次 decode 配对）

## ⭐ 真正的病灶：`Fonts\simsun.ttc` 被换过内容（正文变黑体 + 发虚）

用户指出：「最早版本里正文是对的，现在非正文对了、正文不对了」。

115US 的绑定表里有一个槽绑 **面名 `SimSun` + 路径 `Fonts\simsun.ttc`**（`InitFontSystem` @ `0x145999ca1`）：

| | `Fonts\simsun.ttc` 实际内容 | 正文（该槽）渲染 |
|---|---|---|
| 115US 最早版本 | **真 Windows SimSun** `73cfc7ea…` | 真宋体，清晰 ✅ |
| 汉化之后（本次改前） | 名叫 `SimSun`/`宋体`、**字形其实是 Noto Sans SC** 的 TTC `cb84589a…` | 黑体，小字号发虚 ❌ |
| 国服 | **没有这个文件** → 按面名回落到系统真宋体 | 真宋体 ✅ |

⇒ 无论"对齐最早版本"还是"对齐国服"，结论都是：**这个文件必须是真宋体**。

```
python fonts-simsun.py status
python fonts-simsun.py apply
python fonts-simsun.py revert
```

已 apply：`Fonts\simsun.ttc` = `73cfc7ea003795574ce8ea5da111fc42`（18,316,748 B，与
`C:\Windows\Fonts\simsun.ttc` 同字节）；改前那份备份在 `fonts-backup/simsun.ttc`。
fontTools 复核：face0 家族名 = `SimSun` / `宋体`。

**教训**：排查「字体不对」时，**先核每个被绑定文件的真实字形**（文件名叫 A、字形可能是 B），
再考虑改 EXE —— 本轮前面一直在改绑定串/参数，方向就偏了。

## 本模块已应用的 EXE 补丁（6 条，全部已 apply）

| 组 | 条数 | 内容 |
|---|---|---|
| `P1-default-serif` | 2 | 默认字体（首槽）兜底常量对齐国服：`0x14599957a` `Noto Sans SC Bold`→`Noto SerifSC SemiBold`；`0x1459995aa` `Fonts/NotoSansSC-Bold.otf`→`Fonts\NotoSerifSC-SemiBold.otf` |
| `P2-fontmetrics-revert` | 3 | **字号度量函数回退**（`0x14522a123/127/152`，共 77B）。115US 把它改成 `min([0x490]/[0x8d8]*[0x138],[0x138])` + `cvttss2si` ⇒ **非整数字号 ⇒ 发虚**；国服同函数（`0x1431727bd`）= 原版形态，**整数字号** |
| `P4-fontcap-cn` | 1 | 字号上限回退：`0x14DC6C270` 384 → **96**（国服同语义常量 `0x14EC2D4A4` = 96） |

> **原 `P3-raster-cn`（2 条）已于 2026-10-14 从本模块移出**，原因见下节。`.

⚠ `pdata 0x145229d30-0x14522a1ed` 里 `0x145229de0` 那 6 字节是**血条标度**（hp-gauge-scale），
**不属于字体，未动**。

### 为什么移出 P3：两个 90CN 模块的字节契约优先

`0x14700C31F` / `0x14700C327` 是 `14700C140` 启动 callback 末尾
`fixed(font0, size, multiplier, threshold)` 的两个立即数：

| 状态 | 值 | 谁主张 |
|---|---|---|
| 原版 / 国服 | `r9b=2`、`r8b=0x0b`（= 11/2/14） | 本模块原 P3 |
| font-clarity | `r9b=1`、`r8b=0`（= 0/1/14） | `../font-clarity/`（**该两字节的独占所有者**） |

这两字节被 `../tooltip90/` 的 123 条启动字节守卫**逐字节锁定在 font-clarity 态**，
且 tooltip90 的 README 明确规定部署顺序为「font-clarity apply → tooltip90 update」；
v8/v9 模块均无「接受原策略」的分支。

2026-10-13 本模块 apply 时按国服值回退了这两字节，结果：

* `日志/装备说明.jsonl` 于 16:50:57、16:54:18 两个会话输出
  `{"event":"guard_failed","detail":"native-bytes-rva-0700c31d"}`，**此后不再有 `installed`**；
* 整个 90CN 装备说明组件（76 hook / 29 producer / 百科辞典渲染路径）在客户端上**完全不安装**。

**收敛规则（本工作区）**：同一个 RVA 被两个模块声明时，**独占所有权方优先**。
font-clarity 的 README 第一句即声明 "Own only two bytes in the default font's native
startup policy"，因此这两字节归 font-clarity；本模块不再声明它们，也不再把国服值写回
（需要对照时只读）。

**结果**：10-14 恢复 font-clarity 态后离线复核 123/123 守卫通过，
本模块 `status` = 6 条全 `after`。P3 的两条记录完整保留在 `manifest.json` 的
`superseded` 段，含原 before/after 与移出理由，便于回溯。

⚠ 如果将来确需把这两字节改成国服值，必须**同时**重建 tooltip90 的匹配守卫并重新部署
`DNFUI.dll`，且该动作归 tooltip90 一侧，不能只改本模块。

```
python patch.py status
python patch.py apply  --expect-exe-sha256 <当前 sha>
python patch.py revert --expect-exe-sha256 <当前 sha>
```

EXE：`daeb02d7…` → `4a107753…` → `166deb31…` →（10-14 恢复 font-clarity 两字节）→ **`96998e24757387906886c3d9a7f4d81be92101ac0cd42cbb2267eaee561fad21`**。
预检闸 `work/fontcheck.py` exit=0（所有绑定路径都存在）。

## 已核对"不是问题"的东西

- 绑定的**面名字符串两端逐字相同**（`Noto SerifSC SemiBold` 里 Serif 与 SC 之间确实没有空格，
  国服 blob `0x14b6e3d68` 与 115US blob `0x14b1c0c60` 内容一致）；`Fonts\simsun.ttc` 也是上游串。
- 两端绑定的 8 个 Noto 文件 md5 逐一相同。

## 硬不变量（必须遵守）

1. **被绑定的 `Fonts\` 路径必须真实存在**（否则字体系统初始化失败）。
2. 改绑定串时，目标 blob 与目标文件都要先确认存在。
3. 一次只上一组，上完请用户启动确认。

## 下一步

- 其余 16 处 `Noto Sans SC Regular/Bold`（blob `0x14a8ff318` / `0x14a8ff390`）要不要整体换成
  `Noto SerifSC SemiBold`：国服那张表里它出现频率很高，但国服也确实用了 `Noto Sans SC Light/Regular`。
  先把国服逐槽表用 `slotre.py` 解干净（现仍有少量 `None`/串位噪声，来自 wstring 暂存区复用）再决定。
- `Fonts\simsun.ttc`（自称 `SimSun`/`宋体`、字形其实是 Noto Sans SC）是否换成真宋体，
  取决于「国服 `SimSun` 槽最终回落到哪个字体」——未定，先不动。
