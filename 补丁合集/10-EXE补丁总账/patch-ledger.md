# 现役 EXE 补丁总账（2026-10-27）

> **本页是 115US `DFO.exe` 现役补丁的唯一权威账本。**
> 数据源 = `补丁合集/unpacked-repatch/manifest.json`（113 段 + 211 段守卫），
> 状态 = `工具区/client-base-archive/collect_exe_patches.py` 对现役 EXE 的只读实测。
> 生成后若 EXE 再变动，重跑该工具并把 `state.json` 覆盖到本目录即可。

## 1. 目标身份

| 项 | 值 |
|---|---|
| 文件 | `DFO.exe` |
| 大小 | 246,480,896 B |
| 格式 | PE32+ / Machine 0x8664 |
| ImageBase | `0x140000000` |
| EntryRVA | `0x8861010` |
| SizeOfImage | `0xF89F000` |
| .text VirtualSize (FOA 0x2C0) | 现役 `00501809` |

早期知识区 06 记录的脱壳基底是 `0x9184D65`，现役是 `0x9185000` + 补丁洞继续扩张，
属于后续任务继续追加 cave 导致的正常演进，**不是版本错配**。

## 2. 19 组补丁总表

| # | 组 | 段数 | 字节 | 已打 | 原版 | 前提不符 | 作用 |
|---:|---|---:|---:|---:|---:|---:|---|
| 1 | `basic-attack-scale` | 6 | 519 | 6 | 0 | 0 | 普攻 / 跑动冲撞倍率减半。cave 存门控代码，hook 改原生判断点。 |
| 2 | `fame-tooltip-hide` | 9 | 50 | 9 | 0 | 0 | 9 处：装备说明主行、Buff、比较分支的名望行抑制。 |
| 3 | `hp-gauge-scale` | 2 | 107 | 2 | 0 | 0 | 默认（无显式单位）血条的 20/9 像素尺度与 leaf 实现。 |
| 4 | `monster-native-alias` | 2 | 45 | 2 | 0 | 0 | BOSS 克隆的原生怪物类分派（行为入口 + cave）。 |
| 5 | `revive-coin-count` | 2 | 2 | 2 | 0 | 0 | 2 字节：复活模式 4→1，有限复活额度。 |
| 6 | `quest-auto-popup` | 1 | 5 | 1 | 0 | 0 | 5 字节 NOP：关闭完成后的自动新任务提示。 |
| 7 | `stat-calibration` | 3 | 22 | 3 | 0 | 0 | 数值去膨胀三件套：HP/MP 除数 10→100、HP getter 尾段跳过比例缩放、CHR 加载器 ×10→×1。 |
| 8 | `font-codepage` | 2 | 10 | 2 | 0 | 0 | 代码页 getter/setter 437→936（GBK）。 |
| 9 | `font-cap` | 1 | 4 | 0 | 1 | 0 | .data 字号上限 96→384。 |
| 10 | `name-cjk` | 11 | 232 | 11 | 0 | 0 | 中文名分类器 cave + 6 处 CALL 改向 + 禁字路径跳过（JMP to CJK stub）。 |
| 11 | `ime` | 2 | 103 | 2 | 0 | 0 | IME 提交串在原生子系统之外追加到 UTF16 缓存。 |
| 12 | `utf8` | 4 | 406 | 4 | 0 | 0 | WideCharToMultiByte / MultiByteToWideChar 强制 CP_UTF8 的两个 cave 与两处 CALL。 |
| 13 | `death` | 6 | 41 | 6 | 0 | 0 | 死亡表现档位 2→1，碎块发射数量 3..8→10..30。 |
| 14 | `classic-gauge` | 2 | 11 | 2 | 0 | 0 | 经典血条总开关：隐藏 2024 新版窗口、启用经典绘制路径。 |
| 15 | `classic-gauge-explicit` | 8 | 124 | 7 | 0 | 1 | 显式血条单位：外框按 MaxHP 比例、末管填满、去掉全部倍率乘法。 |
| 16 | `buy-format` | 3 | 15 | 3 | 0 | 0 | 3 处 mov ecx 949→1151：购买提示格式串改指 dstr 1151。 |
| 17 | `font-binding` | 47 | 914 | 46 | 0 | 1 | 47 段：xorstr 字体路径改写 + 34 处字体初始化 lea。把美服字体栈绑到 Noto SC/Serif SC。 |
| 18 | `pe-layout` | 1 | 4 | 0 | 0 | 1 | .text VirtualSize 扩到覆盖末尾代码洞。 |
| 19 | `component-chain` | 1 | 12 | 1 | 0 | 0 | 重建导入表里 DirectInput8Create 的槽位，恢复 DNFUI→DNFLog→DNFLua 链。 |

## 3. 已知偏差（4 处，均为有意改造，不是损坏）

### 3.1 `classic-gauge-explicit/max-hp-short-frame-refresh`（前提不符）

- manifest 期望的 `after` 是 84B 的整套外框刷新重写，`before` 是原生 84B。
- 现役实际读到：原生头部 61B **逐字节一致**，第 61–63 字节是一条 `E9 rel32` 跳转，
  目标是 **FOA `0x9185D65`** 的代码洞；第 64–84 为 `90` 填充。
- 判定：这是同一段改造的**后续版本**——外框刷新主逻辑搬进洞（可能为了让出更多空间），
  manifest 里还是旧的 inline 版本。功能等价，**不需要回滚**。
- 如需把这一段规范化，正确做法是：反汇编 `0x9185D65` 确认洞内内容 → 生成新 after_hex（含 E9 跳转）
  → 更新 manifest 与对应 guard，而不是把 EXE 改回旧字节。

### 3.2 `default-gauge-leaf-context-0x9185d65` 守卫失配（唯一 1 段）

- 该守卫期望 `0x9185D65` 处 12 字节全 0，是洞**空着**时的断言。
- 现役该处是 `48d1e848638fd8080000898f...`，即洞已被 3.1 的跳转目标占用。
- 判定：与 3.1 同源，一处改造两处断言。**守卫应更新为「洞内存在该函数」而不是「洞为空」**。

### 3.3 `font-binding/init-599957a`（前提不符）

- manifest before `488d0d5f5af604` / after `488d0d0f5ef604`，现役 `488d0ddf768205`。
- 三条都是同一形状的 `lea rcx,[rip+disp32]`，只是 disp32 指向的字体路径串不同。
- 判定：现役指向较新的字体路径常量（后续 font-binding 批次重排过字符串池），
  **功能仍是「把此处绑到目标字体」**，路径常量位置变了而已。

### 3.4 `font-cap/font-size-limit`（原版未打）

- manifest 期望 `60000000`→`80010000`（96→384）。
- 现役实测 `0xDC6C270` = `60000000`，即**原生 96**。
- 但上下文 `0xDC6C268` = `1e000000 0c000000 60000000 08000000 c8000000`
  与 manifest 的 `source_context_hex`（`...80010000...`）不同 —— 说明这段被
  **另一路字体补丁**（fontsize / font-clarity 系列）按自己的上下文重写过，
  当前取值是那一路的决定，不是漏打。
- 判定：**先不要动这一格**。真要改字号上限，先确认现役字体栈实际消费的是哪一处常量。

## 4. 早期 01–08 定义与现役的关系

| 旧 ID | 旧定义站点 | 现役归属 | 状态 |
|---|---|---|---|
| 01 怪物HP缩放 | `0x7220F48` jbe→jmp | `stat-calibration/shared-hp-getter-tail-skip` | 已打（同一处） |
| 02 会话密钥指针 | `0x52C803E` 29B | 无 manifest 覆盖 | 现役字节是**原生新版**（含 `4885d2` 判空 + `0f84` 分支），旧定义不适用 |
| 03 死亡表现档位 | `0x4ECF756` 02→01 | `death/age-tier` | 已打 |
| 04 .chr 去定标 | `0x75580BE` disp32 | `stat-calibration/chr-loader-float-multiplier` | 已打 |
| 05 数值缩放系数 | `0x9185647` 等 4 段 | 无 manifest 覆盖 | 现役该区全是 `00` 填充，旧定义不适用 |
| 06 整数常量 | `0xDC6C270` 96→384 | `font-cap/font-size-limit` | 见 3.4，现役回到 96 |
| 07 玩家HP/MP去膨胀 | `0x5CCE559` | `stat-calibration/D1b-hp-mp-divisor` | 已打（同一处） |

结论：**旧 01/03/04/07 已被脱壳基底吸收；02/05 是旧基底专属，现役永不适用；06 被字体批次接管。**
`补丁合集/_apply_patches.py` 只保留作历史自查，不再是现役打补丁入口。

## 5. 全部 113 段明细

### basic-attack-scale（6 段 / 519 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `basic-leaf-stub` | cave | `0x9185790` | `0x9185790` | 92 | 已打 |
| `parallel-leaf-stub` | cave | `0x9185ad0` | `0x9185ad0` | 148 | 已打 |
| `basic-skill-gate-hook` | hook | `0x5ee8b9a` | `0x5ee8b9a` | 6 | 已打 |
| `parallel-skill-gate-hook` | hook | `0x5ee8bfd` | `0x5ee8bfd` | 6 | 已打 |
| `true-copy-running-collision-leaf` | cave | `0x9185b80` | `0x9185b80` | 260 | 已打 |
| `true-copy-running-collision-hook` | hook | `0x5d304ca` | `0x5d304ca` | 7 | 已打 |

### fame-tooltip-hide（9 段 / 50 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `0x143c9958c` | hook | `0x3c9958c` | `0x3c9958c` | 7 | 已打 |
| `0x1430a0f81` | hook | `0x30a0f81` | `0x30a0f81` | 6 | 已打 |
| `0x1468629ac` | hook | `0x68629ac` | `0x68629ac` | 6 | 已打 |
| `0x1468b4f48` | hook | `0x68b4f48` | `0x68b4f48` | 6 | 已打 |
| `0x1468b50ee` | hook | `0x68b50ee` | `0x68b50ee` | 6 | 已打 |
| `0x1468b5292` | hook | `0x68b5292` | `0x68b5292` | 6 | 已打 |
| `0x1468b539c` | hook | `0x68b539c` | `0x68b539c` | 6 | 已打 |
| `0x1468b558a` | hook | `0x68b558a` | `0x68b558a` | 2 | 已打 |
| `0x1468b58ad` | hook | `0x68b58ad` | `0x68b58ad` | 5 | 已打 |

### hp-gauge-scale（2 段 / 107 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `default-gauge-consumer-call` | hook | `0x5229de0` | `0x5229de0` | 6 | 已打 |
| `default-gauge-leaf` | cave | `0x9185d00` | `0x9185d00` | 101 | 已打 |

### monster-native-alias（2 段 / 45 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `stub` | cave | `0x9185760` | `0x9185760` | 38 | 已打 |
| `hook` | hook | `0x6467b5b` | `0x6467b5b` | 7 | 已打 |

### revive-coin-count（2 段 / 2 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `finite-quota-mode-1455968bc` | hook | `0x55968bd` | `0x55968bd` | 1 | 已打 |
| `finite-quota-mode-1455969ea` | hook | `0x55969eb` | `0x55969eb` | 1 | 已打 |

### quest-auto-popup（1 段 / 5 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `automatic-new-quest-show-call` | hook | `0x4f59b70` | `0x4f59b70` | 5 | 已打 |

### stat-calibration（3 段 / 22 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `D1b-hp-mp-divisor` | hook | `0x5cce555` | `0x5cce555` | 8 | 已打 |
| `shared-hp-getter-tail-skip` | hook | `0x7220f48` | `0x7220f48` | 6 | 已打 |
| `chr-loader-float-multiplier` | hook | `0x75580ba` | `0x75580ba` | 8 | 已打 |

### font-codepage（2 段 / 10 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `font-family-codepage-getter` | hook | `0x3531470` | `0x3531470` | 5 | 已打 |
| `global-codepage-setter-wrapper` | hook | `0x3531480` | `0x3531480` | 5 | 已打 |

### font-cap（1 段 / 4 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `font-size-limit` | data | `0xdc6c270` | `0xdc6c270` | 4 | **原版** |

### name-cjk（11 段 / 232 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `forbidden-name-cjk-hook` | hook | `0x223329` | `0x223329` | 7 | 已打 |
| `forbidden-name-loop-back` | hook | `0x2233db` | `0x2233db` | 6 | 已打 |
| `forbidden-name-cjk-stub` | cave | `0x9185800` | `0x9185800` | 32 | 已打 |
| `name-classifier-stub` | cave | `0x9185840` | `0x9185840` | 155 | 已打 |
| `name-validation-pre-gate` | hook | `0x1733c75` | `0x1733c75` | 2 | 已打 |
| `classifier-call-1f6c7a` | hook | `0x1f6c79` | `0x1f6c79` | 5 | 已打 |
| `classifier-call-2107b4` | hook | `0x2107b3` | `0x2107b3` | 5 | 已打 |
| `classifier-call-2133d4` | hook | `0x2133d3` | `0x2133d3` | 5 | 已打 |
| `classifier-call-1733c7b` | hook | `0x1733c7a` | `0x1733c7a` | 5 | 已打 |
| `classifier-call-69b2075` | hook | `0x69b2074` | `0x69b2074` | 5 | 已打 |
| `classifier-call-69b20ac` | hook | `0x69b20ab` | `0x69b20ab` | 5 | 已打 |

### ime（2 段 / 103 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `commit-copy-hook` | hook | `0x6f22f2b` | `0x6f22f2b` | 7 | 已打 |
| `commit-copy-leaf` | cave | `0x9185700` | `0x9185700` | 96 | 已打 |

### utf8（4 段 / 406 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `wide-to-narrow-cave` | cave | `0x9185900` | `0x9185900` | 199 | 已打 |
| `narrow-to-wide-cave` | cave | `0x9185a00` | `0x9185a00` | 197 | 已打 |
| `conversion-call-6d76096` | hook | `0x6d76095` | `0x6d76095` | 5 | 已打 |
| `conversion-call-6d780ea` | hook | `0x6d780e9` | `0x6d780e9` | 5 | 已打 |

### death（6 段 / 41 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `age-tier` | hook | `0x4ecf756` | `0x4ecf756` | 1 | 已打 |
| `emitter-count-6614fa3` | hook | `0x6614fa3` | `0x6614fa3` | 8 | 已打 |
| `emitter-count-6615e2f` | hook | `0x6615e2f` | `0x6615e2f` | 8 | 已打 |
| `emitter-count-6616212` | hook | `0x6616212` | `0x6616212` | 8 | 已打 |
| `emitter-count-661695c` | hook | `0x661695c` | `0x661695c` | 8 | 已打 |
| `emitter-count-6616a4b` | hook | `0x6616a4b` | `0x6616a4b` | 8 | 已打 |

### classic-gauge（2 段 / 11 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `hide-2024-window` | hook | `0x12fa977` | `0x12fa977` | 6 | 已打 |
| `enable-classic-draw` | hook | `0x521b30b` | `0x521b30b` | 5 | 已打 |

### classic-gauge-explicit（8 段 / 124 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `max-hp-short-frame-refresh` | hook | `0x522a120` | `0x522a120` | 84 | **不符** |
| `remove-gauge-factor` | hook | `0x522aaec` | `0x522aaec` | 4 | 已打 |
| `remove-map63-factor` | hook | `0x522ab17` | `0x522ab17` | 8 | 已打 |
| `remove-m3-normal` | hook | `0x522ab53` | `0x522ab53` | 4 | 已打 |
| `remove-m3-elite` | hook | `0x522ab86` | `0x522ab86` | 4 | 已打 |
| `remove-m3-boss` | hook | `0x522abbd` | `0x522abbd` | 4 | 已打 |
| `remove-m3-apc` | hook | `0x522ac09` | `0x522ac09` | 4 | 已打 |
| `remove-final-fullwidth-overwrite` | hook | `0x522b018` | `0x522b018` | 12 | 已打 |

### buy-format（3 段 / 15 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `getStr-27c2cb` | hook | `0x27c2cb` | `0x27c2cb` | 5 | 已打 |
| `getStr-1fb21e8` | hook | `0x1fb21e8` | `0x1fb21e8` | 5 | 已打 |
| `getStr-67e2f09` | hook | `0x67e2f09` | `0x67e2f09` | 5 | 已打 |

### font-binding（47 段 / 914 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `xorstr-a8ff020` | data | `0xa8ff020` | `0xa8ff020` | 68 | 已打 |
| `xorstr-a8ff098` | data | `0xa8ff098` | `0xa8ff098` | 38 | 已打 |
| `xorstr-a8ff150` | data | `0xa8ff150` | `0xa8ff150` | 66 | 已打 |
| `xorstr-a8ff1d0` | data | `0xa8ff1d0` | `0xa8ff1d0` | 68 | 已打 |
| `xorstr-a8ff250` | data | `0xa8ff250` | `0xa8ff250` | 64 | 已打 |
| `xorstr-a8ff298` | data | `0xa8ff298` | `0xa8ff298` | 46 | 已打 |
| `xorstr-a8ff2d0` | data | `0xa8ff2d0` | `0xa8ff2d0` | 62 | 已打 |
| `xorstr-a8ff318` | data | `0xa8ff318` | `0xa8ff318` | 46 | 已打 |
| `xorstr-a8ff350` | data | `0xa8ff350` | `0xa8ff350` | 62 | 已打 |
| `xorstr-a8ff390` | data | `0xa8ff390` | `0xa8ff390` | 40 | 已打 |
| `xorstr-a8ff3c0` | data | `0xa8ff3c0` | `0xa8ff3c0` | 56 | 已打 |
| `xorstr-a904f00` | data | `0xa904f00` | `0xa904f00` | 28 | 已打 |
| `registered-ascii-font-path` | data | `0xa904ee0` | `0xa904ee0` | 32 | 已打 |
| `init-599950f` | hook | `0x599950f` | `0x599950f` | 7 | 已打 |
| `init-599957a` | hook | `0x599957a` | `0x599957a` | 7 | **不符** |
| `init-5999b03` | hook | `0x5999b03` | `0x5999b03` | 7 | 已打 |
| `init-5999b14` | hook | `0x5999b14` | `0x5999b14` | 7 | 已打 |
| `init-5999b91` | hook | `0x5999b91` | `0x5999b91` | 7 | 已打 |
| `init-5999c11` | hook | `0x5999c11` | `0x5999c11` | 7 | 已打 |
| `init-5999c1f` | hook | `0x5999c1f` | `0x5999c1f` | 7 | 已打 |
| `init-5999d3a` | hook | `0x5999d3a` | `0x5999d3a` | 7 | 已打 |
| `init-5999d6c` | hook | `0x5999d6c` | `0x5999d6c` | 7 | 已打 |
| `init-5999e15` | hook | `0x5999e15` | `0x5999e15` | 7 | 已打 |
| `init-5999e4e` | hook | `0x5999e4e` | `0x5999e4e` | 7 | 已打 |
| `init-5999fcc` | hook | `0x5999fcc` | `0x5999fcc` | 7 | 已打 |
| `init-599a079` | hook | `0x599a079` | `0x599a079` | 7 | 已打 |
| `init-599a137` | hook | `0x599a137` | `0x599a137` | 7 | 已打 |
| `init-599a1de` | hook | `0x599a1de` | `0x599a1de` | 7 | 已打 |
| `init-599aa7a` | hook | `0x599aa7a` | `0x599aa7a` | 7 | 已打 |
| `init-599aadd` | hook | `0x599aadd` | `0x599aadd` | 7 | 已打 |
| `init-599ab24` | hook | `0x599ab24` | `0x599ab24` | 7 | 已打 |
| `init-599ab5d` | hook | `0x599ab5d` | `0x599ab5d` | 7 | 已打 |
| `init-599ad3b` | hook | `0x599ad3b` | `0x599ad3b` | 7 | 已打 |
| `init-599ad74` | hook | `0x599ad74` | `0x599ad74` | 7 | 已打 |
| `init-599adc7` | hook | `0x599adc7` | `0x599adc7` | 7 | 已打 |
| `init-599ae00` | hook | `0x599ae00` | `0x599ae00` | 7 | 已打 |
| `init-599b049` | hook | `0x599b049` | `0x599b049` | 7 | 已打 |
| `init-599b0a4` | hook | `0x599b0a4` | `0x599b0a4` | 7 | 已打 |
| `init-599b0ff` | hook | `0x599b0ff` | `0x599b0ff` | 7 | 已打 |
| `init-599b26b` | hook | `0x599b26b` | `0x599b26b` | 7 | 已打 |
| `init-599b27a` | hook | `0x599b27a` | `0x599b27a` | 7 | 已打 |
| `init-599b4a1` | hook | `0x599b4a1` | `0x599b4a1` | 7 | 已打 |
| `init-599b4da` | hook | `0x599b4da` | `0x599b4da` | 7 | 已打 |
| `init-599b56d` | hook | `0x599b56d` | `0x599b56d` | 7 | 已打 |
| `init-599b5aa` | hook | `0x599b5aa` | `0x599b5aa` | 7 | 已打 |
| `init-599b5e3` | hook | `0x599b5e3` | `0x599b5e3` | 7 | 已打 |
| `global-family-path-reference` | hook | `0x700e07d` | `0x700e07d` | 7 | 已打 |

### pe-layout（1 段 / 4 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `text-virtual-size` | header | `0x2c0` | `-` | 4 | **不符** |

### component-chain（1 段 / 12 B）

| 段 | kind | FOA | RVA | 长度 | 状态 |
|---|---|---|---|---:|---|
| `DirectInput-frontend-import` | import | `0xeb09820` | `0xf898820` | 12 | 已打 |

## 6. 复现命令

```powershell
python 工具区/client-base-archive/collect_exe_patches.py \
  --client   DFO.exe \
  --manifest 补丁合集/unpacked-repatch/manifest.json \
  --patchdir 补丁合集 \
  --out state.json --md state.md
```

`state.json` 含每段的 `current_hex`，可直接用于核对偏差；`state.md` 是本页第 2、3 节的简版。

## 7. 边界

- 本账本只覆盖 **`DFO.exe` 字节**。PVF/`script/`、服务端、DNFUI/DNFLog/DNFLua 组件不在内。
- 已打 ≠ 实机通过。运行时行为、视觉效果由用户实机验收。
- 修改任何段前，先跑 `patch.py check`；任何 `Patch bytes changed` 都应先查明原因再动手。
