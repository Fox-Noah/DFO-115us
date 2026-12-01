2026-11-12：[mechanic-support](mechanic-support/README.md)维护狂风导弹指令、电能转换光属性附魔和机场VP形态；替代的只是本轮三个消费点，不恢复已退役mechanical-command模块。

# 115US 客户端补丁合集

[quest-level](quest-level/README.md)负责同源支线当前等级在两个原生任务面板中的显示，由tooltip90正式编入DNFUI；原QST最低解锁与主线资格保持，业务规则归[side-quests](../Server/server/content/side-quests/README.md)，不建立第二份任务作者。

本目录是各种客户端补丁的正式制作入口：DLL组件、EXE补丁定义、字体／资源工具、生成头文件和第三方源码直接按模块维护。服务端源码包应包含本合集，保留源码、vendor和构建入口；编译缓存与个人运行记录按发布清单排除。规则见[AGENTS](AGENTS.md)，运行组件关系见[客户端组件说明](客户端组件说明.md)。

## 现役制作入口

| 制作对象 | 模块 |
|---|---|
| DNFUI与原生UI组件 | [tooltip90](tooltip90/README.md)、[商城](cashshop/README.md)、[侧栏](soul-sidebar/README.md) |
| 战斗与文字输入时的原生输入法关联 | [ime-focus](ime-focus/README.md) |
| 无等级上限转职入口、宠物经验胶囊原生请求 | [character-utility](character-utility/README.md) |
| 日志转发、Lua桥与脚本接口 | [client-crash-logger](client-crash-logger/README.md)、[client-script-bridge](client-script-bridge/README.md) |
| 两项允许的可选mod | [客户端插件框架](client-host/HOST-README.md)、[中文输入支持](chinese-input/PROBE-README.md) |
| 称号分解原生入口 | [title-recycling](title-recycling/README.md) |
| 装备、词条与资格 | [magic-seal](magic-seal/README.md)、[equipment-access](equipment-access/README.md)、[awakening-access](awakening-access/README.md) |
| 地图、怪物与伤害字体 | [worldmap90](worldmap90/README.md)、[monster-gauge](monster-gauge/README.md)、[monster-level](monster-level/README.md)、[gbf-damagefont](gbf-damagefont/README.md) |
| 怪兽宠物召唤、成长显示和大招指令 | [客户端消费](monster-companions/runtime.h)、[正式内容源](../Server/server/content/monster-companions/README.md) |
| EXE清单与现状账本 | [unpacked-repatch](unpacked-repatch/README.md)、[EXE补丁总账](10-EXE补丁总账/patch-ledger.md) |

服务端内容作者仍在`Server/server/content/`，向本合集对应模块生成头文件。编译后的DLL按模块部署工具进入客户端根或`.115us-mods/`；`Server/server/work/dfo_probe_tools/`属于启动运行依赖。2026-11-01目录归位没有改写已部署DLL、EXE、PVF或存档。

## 早期EXE补丁与历史扫描

以下保留2026-10-27对Neople DFO 2.38.2.34、ImageBase `0x140000000`的扫描快照。后续效果与数值以项目知识和各现役模块为准，不据本快照恢复已被覆盖的旧修改。

> **2026-10-27 整理**：本页已按现役真实状态重写。
> 现役 EXE 是**脱壳基底**（`unpacked-repatch`），共 **113 段 / 19 组**业务补丁 + 211 段消费者守卫。
> 早期 01–08 是本目录自带的独立小补丁定义；其中 01/03/04/07 已在脱壳基底里同名重打，
> 02/05/06 属于**旧基底**的历史定义，在现役脱壳布局上不适用（见下表）。
> 完整现状扫描与逐段状态见 [10-EXE补丁总账](10-EXE补丁总账/patch-ledger.md)。

## 目录结构

```
补丁合集\
  ├ README.md                      本文件：总览、现状、上手
  ├ _apply_patches.py              早期 01–08 的独立应用/回滚/校验工具
  ├ 01-怪物HP缩放补丁\              已并入脱壳基底（stat-calibration）
  ├ 02-会话密钥指针补丁\            旧基底历史定义；现役布局不适用
  ├ 03-死亡表现档位补丁\            已并入脱壳基底（death/age-tier）
  ├ 04-chr加载器去定标补丁\        已并入脱壳基底（stat-calibration/chr-loader-float-multiplier）
  ├ 05-数值缩放系数补丁\            旧基底历史定义；现役布局不适用（来源本就未登记）
  ├ 06-整数常量补丁\                旧基底历史定义；现役已由字体补丁重打为 0x0180
  ├ 07-玩家HPMP刷新去固定膨胀补丁\  已并入脱壳基底（stat-calibration/D1b-hp-mp-divisor）
  ├ 08-Lua剧情索引接口\            非 EXE 字节补丁，客户端 Lua 桥组件，见其 patch.json
  └ 10-EXE补丁总账\                 ★ 现役全部 113 段的权威账本与扫描入口
```

## 现役真实状态（2026-10-27 实测）

扫描方式：`工具区/client-base-archive/collect_exe_patches.py`，只读比对现役 `DFO.exe`
（246,480,896 B，PE32+，EntryRVA `0x8861010`，SizeOfImage `0xF89F000`）。

| 账本 | 段数 | 已打 | 原版 | 前提不符 |
|---|---:|---:|---:|---:|
| unpacked-repatch manifest（现役权威） | 113 | 109 | 1 | 3 |
| 01 怪物 HP 缩放 | 1 | 1 | 0 | 0 |
| 02 会话密钥指针 | 1 | 0 | 0 | 1 |
| 03 死亡表现档位 | 1 | 1 | 0 | 0 |
| 04 .chr 加载器去定标 | 1 | 1 | 0 | 0 |
| 05 数值缩放系数 | 4 | 1 | 1 | 2 |
| 06 整数常量 | 1 | 0 | 1 | 0 |
| 07 玩家 HP/MP 刷新去膨胀 | 1 | 1 | 0 | 0 |

- **消费者守卫 211 段，失配 1 段**（`default-gauge-leaf-context-0x9185d65`）。
- manifest 的 3 段「前提不符」与 1 段「原版」都是**后续任务有意改造**造成的，不是损坏，
  逐条解释见 [10-EXE补丁总账](10-EXE补丁总账/patch-ledger.md) 的「已知偏差」节。
- 02/05/06 属于旧基底布局，**不要再对现役 EXE 执行** `_apply_patches.py --apply 02 05 06`。

## 现役 19 组补丁（摘要）

| 组 | 段数 | 字节 | 作用 |
|---|---:|---:|---|
| `basic-attack-scale` | 6 | 519 | 普攻与跑动冲撞倍率减半 |
| `stat-calibration` | 3 | 22 | HP/MP 除数、HP getter 尾段、CHR 加载器去 ×10 |
| `classic-gauge` + `classic-gauge-explicit` | 10 | 135 | 经典血条：外框按 MaxHP、末管填满、去倍率 |
| `hp-gauge-scale` | 2 | 107 | 默认血条 20/9 像素尺度 |
| `death` | 6 | 41 | 死亡表现档位与碎块发射数量 |
| `font-binding` / `font-codepage` / `font-cap` | 50 | 928 | 字体绑定、代码页 936、字号上限 |
| `name-cjk` | 11 | 232 | 中文名分类器与禁字跳过 |
| `utf8` / `ime` | 6 | 509 | UTF-8 转换与 IME 提交串追加 |
| `fame-tooltip-hide` | 9 | 50 | 装备说明名望行隐藏 |
| `buy-format` | 3 | 15 | 购买格式 dstr 1151 |
| `revive-coin-count` | 2 | 2 | 有限复活模式 |
| `quest-auto-popup` | 1 | 5 | 关闭自动新任务提示 |
| `monster-native-alias` | 2 | 45 | BOSS 克隆原生分派 |
| `pe-layout` / `component-chain` | 2 | 16 | .text VirtualSize、DirectInput 导入槽 |

## 快速上手

现役权威入口是脱壳基底的清单工具（**不是**本目录的 `_apply_patches.py`）：

```powershell
# 只校验（不改字节）：EXE 113 段 + 211 段守卫
python 补丁合集/unpacked-repatch/patch.py check

# 客户端 Lua 桥组件校验
python 补丁合集/client-script-bridge/deploy_bridge.py check
```

`check` 输出 `installed` / `ready` / `mixed`；`mixed` 是正常的中间态（部分段已被后续任务改造）。
只要不抛 `Patch bytes changed` / `Consumer bytes changed` 就没有破坏性偏差。

本目录 `_apply_patches.py` 仅用于早期 01–08 定义的自查：

```bat
python _apply_patches.py --list     rem 清单
python _apply_patches.py --check    rem 只校验
```

## 现状扫描（通用工具）

```powershell
python 工具区/client-base-archive/collect_exe_patches.py ^
  --client  DFO.exe ^
  --manifest 补丁合集/unpacked-repatch/manifest.json ^
  --patchdir 补丁合集 ^
  --out state.json --md state.md
```

站点全部从清单读取，换客户端版本只需换清单，不写死任何地址。

## 重要提示

1. **EXE 字节补丁不再是主要改造手段**。2026-10 之后绝大多数改动走 PVF/`script/`、
   服务端 Go 源码和客户端 DLL（DNFUI/DNFLog/DNFLua）。脱壳基底那一批是最后一次大规模 EXE 打补丁。
2. **静态成功不等于游戏内正确**。本目录所有验证都是「写入回读 + 最小性」层级；
  实机表现需在游戏中确认，且客户端实机验收归用户。
3. 早期EXE字节工具只处理`DFO.exe`；本合集的其他模块按各自消费者处理DLL、字体或资源，服务端内容源继续由所属作者维护。
4. **永远不要保留整份 EXE 或 PVF 副本**；恢复靠各清单记录的 before 字节与工具。
