# font-cn-align — 把 115US 字体链对齐国服

> ## ⛔ 2026-10-14：本模块的 manifest.json（34 条）**直接 apply 会让客户端起不来**
>
> 实机现象：「字体系统初始化失败 (6)」后客户端退出（`exit code=0x00000001`）。
> 已整体 revert，`DFO.exe` = `daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4`。
>
> **原因**：115US 上有一条硬不变量 —— **凡是被 `InitFontSystem` / 合成器绑定的
> `Fonts\` 路径都必须真实存在**（可工作状态下 8 条绑定路径 100% 存在；
> 美服原版绑定的 `tahoma.ttf`/`calibri.ttf`/`gulim.ttc` 在 115US 的 `Fonts\` 里都没有，
> 所以 115US 发行版把它们逐条改成了真实存在的文件）。
> 本 manifest 的 B/E 组把 4 条绑定改成了不存在的文件：
> `0x14599950f`、`0x1459995aa`（`Fonts/gulim.ttc`）、`0x145999d9a`（`Fonts\SimSun.ttc`）、
> `0x14700e07d`（合成器默认字体，`Fonts/gulim.ttc`）。
>
> **要重新启用前**：原预检脚本 fontcheck.py 当前不可用，先重新建立同等预检并核对补丁守卫
> （退出码 0 才允许写），并按 `work/字体补丁故障分析.md` §四 的「外科式改法」裁剪 manifest
> —— 只绑已存在的 `Fonts\simsun.ttc`，不用 `gulim.ttc` / `SimSun.ttc`。
>
> 完整分析：`知识区/归档/任务区文档原件_20261027/HUD与字体国服化_20261013/work/字体补丁故障分析.md`

目标：让 115US 客户端的字体行为与国服（《地下城与勇士：创新世纪》）**逐字节可验证地一致**，
而不是靠改字体文件名/别名文件绕路。

## 取证基线（纯静态逆向，不做任何像素/字形目测裁决）

| 样本 | 说明 |
|---|---|
| 国服 | `D:\迅雷下载\DNF.exe`（56.1.14.0，299,630,592 B，脱壳） |
| 美服原版 | `D:\迅雷下载\DFO.exe`（2.38.2.34，246,480,896 B，脱壳） |
| 115US 现役 | `DFO.exe` |

工具：`D:\Game\DNF\通用工具区\逆向工具\pe_static\pe_reverse.py`（capstone，无 IDA）。

关键机制（已在三端逐条反汇编确认）：

* xorstr 解码 **thunk** 在 `0x146e8c7d0`（国服 `0x14756c7b0`）：
  `movzx eax,word [rcx]; cmp ax,0x2ca1; jne 真解码器; lea rax,[rcx+4]; ret`。
  ⇒ blob 首 2 字节 `A1 2C` 即“已解密”哨兵，`+4` 起为 UTF-16LE 明文。
  因此**新增字符串**只需写 `A1 2C 00 00` + UTF-16LE + NUL，不必复刻加密算法。
* `InitFontSystem` 每槽按“面名 + 路径（+ 备面名）”绑定；三端**绑定串**已全量还原
  （`bind_us_full.txt` / `bind_base_full.txt` / `bind_cn_full.txt`）。
* 国服 `Fonts\` **没有** `simsun.ttc` / `gulim.ttc`：它绑定 `Fonts\simsun.ttc`+`SimSun`
  时文件缺失 → 按 face 名回落。115US 要与国服同效果，就只能把 `Fonts\simsun.ttc`
  换成**真正的 Windows SimSun**（`md5 73cfc7ea…`，与国服回落命中的是同一份字节）。

## 本模块改了什么

34 条补丁，全部在 `manifest.json` 声明、逐条带 before/after 守卫。

| 组 | 条数 | 内容 |
|---|---|---|
| `A-gfx-revert` | 3 | 回退 `font-clarity` 改的默认字体载入策略（`0x14700C31F` 01→02、`0x14700C327` 00→0b）与 `font-cap` 的 字号上限（`0x14DC6C270` 384→96）。国服与原版这两处都是 2 / 0x0b / 96 |
| `B-initfont-cn` | 22 | `InitFontSystem` 22 处绑定串的 lea 位移：`Noto Sans SC Regular`→`SimSun`、`Fonts\NotoSansSC-Regular.otf`→`Fonts\simsun.ttc`，并让 slot0 回到国服的 `Fonts/gulim.ttc` / `Fonts\SimSun.ttc` |
| `C-cave-blob` | 2 | 在 `.text` 末页零填充区 `0x149185d80` 写 2 个新 blob（`Fonts/gulim.ttc`、`Fonts\SimSun.ttc`） |
| `D-facetbl-cn` | 6 | face 名表槽 11/12/13 回归原版=国服的 `Noto Sans KR Regular/Medium/Bold`（115US 被改成 `Noto Sans SC *`）；同样在代码洞补 3 个 blob |
| `E-composer-cn` | 1 | 合成器默认字体路径 `0x14700E07D`：`Fonts\NotoSansSC-Regular.otf` → 原版=国服的 `Fonts/gulim.ttc` |

配套 `fonts-align.py` 处理字体文件集：

* `Fonts\simsun.ttc` ← 真 Windows SimSun（`73cfc7ea…`，来自
  `知识区/归档/任务区必要原证/深度汉化_20261013/work/fonts_backup_original/simsun.ttc`）；
* 删除 5 个 face 别名文件（`notosans-*` / `notoserif-*`）——经全树扫描确认这些名字
  在 115US 的 EXE 类型注册表、`Script.pvf`、XUI、NPK 里**零引用**，属无效旁路修补；
  国服 `Fonts\` 也没有它们。

## 用法

```bat
python patch.py status
python patch.py apply  --expect-exe-sha256 <当前 sha256>
python patch.py revert --expect-exe-sha256 <当前 sha256>

python fonts-align.py status
python fonts-align.py apply
python fonts-align.py revert
```

`patch.py` 只写差异字节、写前写后都做守卫，回执落在 `deployment.json`、日志落 `font-cn-align.log`。
不启动、不停止游戏客户端（由用户实机启动验收）。

## 已知仍未对齐（纯逆向结论，未打补丁）

* **face 名表索引位**：115US 用 18/19 放 `Noto Sans CJK SC Regular/Bold`，国服用 20/21/22 放
  `Noto Sans SC Light/Regular/Bold`（国服表 36 条、115US 35 条）。改索引需再插 1 条表项
  （要动栈帧与代码布局），且两端查询侧源码代次不同，风险高于收益，本轮不动。
* **字号度量函数 `pdata 0x145229D30–0x14522A1ED`**：`fontsize` 用 SSE 重写了公式
  （`0x14522A123/127/152`）。该区间与 `hp-gauge-scale` / `classic-gauge-explicit` 的改动
  同段，无法静态区分“字体度量”与“血条标度”两类消费者，故不纳入本模块（避免误伤血条）。
* **硬编码字体路径 `0x14A904EE6`**：115US=`NotoSerifSC-Bold.otf`、原版=`DNFForgedBlade-Medium.ttf`；
  国服对应位置是另一套 build（该 VA 不通用），尚未定位国服取值，暂不动。
* **字体类型注册表 5 个 Noto 专用名**（`notosans regular` 等）：国服有、115US 没有；
  但全树扫描证明没有任何 PVF/XUI/Lua 引用它们，故不补。
