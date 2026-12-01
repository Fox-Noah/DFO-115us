# 115US 工具区

本目录存放 **115US 项目专用**的可复用工具：把散落在 `任务区/` 各任务里的临时脚本，
按「同一件事只留一个可复现入口」的原则通用化。

> 规则：任务区是过程材料，会被清理；工具区是可长期复用的入口。
> 判断标准——**下一个任务还会不会用**。会用的进这里，只用于本次交付的留任务区（归档）。

## 工具清单

| 工具 | 用途 | 依赖 | 验证状态 |
|---|---|---|---|
| [source-release](source-release/README.md) | 源码整合包的文件取舍、隐私处理、公共配置和流式ZIP入口；包含补丁合集 | Python 3 | 当前状态见发布清单；不启动服务端或客户端 |
| [client-base-archive](client-base-archive) | DFO.exe 补丁站点现状扫描 / 代码洞粗扫 / 基线差异归档 | Python 3、清单 JSON | 2026-10-27 在现役 EXE 实测通过 |
| [pvf-readback-verify](pvf-readback-verify) | script 明文源 ↔ Script.pvf 逐单元格回读校验 | Python 3、`pvf-sync.exe` | 2026-10-27 小样本实测通过 |

## client-base-archive

**解决什么问题**：EXE 打了补丁之后，「哪些段打了、哪些还是原版、哪些因为版本变了已经对不上」，
过去每次都要手工比对，而且一换客户端版本全得重来。

`collect_exe_patches.py` 把这件事变成一次命令：站点全部从清单读，不写死地址。

支持两种清单：
- `unpacked-repatch/manifest.json`（现役脱壳基底，113 段 + 211 守卫）
- `补丁合集/*/patch.json`（早期 01–08 独立定义）

输出：JSON（逐段状态 + 当前字节）+ Markdown（汇总表 + 偏差清单）。

```powershell
python collect_exe_patches.py --client  <客户端>\DFO.exe ^
  --manifest <客户端>\补丁合集\unpacked-repatch\manifest.json ^
  --patchdir <客户端>\..\补丁合集 ^
  --out state.json --md state.md
```

现状报告已归档到 [补丁合集/10-EXE补丁总账](../补丁合集/10-EXE补丁总账/patch-ledger.md)。

**边界**：只读，不写任何字节，不负责打补丁；打补丁仍走各清单自带的应用器。

## pvf-readback-verify

**解决什么问题**：改了 `script/` 之后必须证明「打包出来的 `Script.pvf` == 改过的源」。
任务区历史上散着 6 份几乎相同的 `verify_archive.py`，各自硬编码自己的清单文件名。

通用化后：清单从参数给，`.str` 自动走 hash-index，其余走 typed cells 逐项比对。

```powershell
python verify_pvf_readback.py --paths <清单.txt> ^
  --pvf <客户端>\Script.pvf --skdat <客户端>\sk.dat --client-exe <客户端>\DFO.exe ^
  --script-dir <客户端>\script ^
  --cli <服务端>\server\work\dfo-lan\bin\pvf-sync.exe ^
  --out readback.json
```

**判据**：官方 CLI 的 typed cells 是唯一权威，不自己解析 PVF 二进制。
**边界**：只读；前态与回滚不归本工具。

## 与通用工具区的分工

- `D:/Game/DNF/通用工具区/`：跨项目复用的工具（PVF CLI、NPK、逆向、启动链）。
- `115US/工具区/`：**只对 115US 有意义**的入口（上面两个都绑定 115US 的清单与目录布局）。

工具升级后要重新实测一遍真实入口，不把自测当成项目行为验收。
