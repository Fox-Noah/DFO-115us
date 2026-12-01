# patch_record — M6′ EXE 补丁段记录

对齐 `.\Server\client-patchs\`（`unpacked-repatch` 的 `manifest.json`、`hp-gauge-scale\default-gauge.patch.json`、`quest-auto-popup\patch.json`）的既有原则：

1. **不保留整 EXE 副本**（本目录只存补丁段）；
2. **精确原字节 + 期望字节 + 长度 + 文件偏移**；
3. **相邻守卫**（补丁前后各若干字节的原值，用于确认落点未漂移）；
4. **可恢复**（`apply.py --restore` 逐段回写原字节）。

## 文件

| 文件 | 内容 |
|---|---|
| `segment.json` | 主记录：`schema/source/purpose/before_sha256/after_sha256/patches[]/restore/rollback`；每段含 `va/rva/foa/length/before_hex/after_hex/guard_context/note` |
| `guards.json` | 逐段守卫汇总：段原值/期望值 sha256（前 16 位）、`guard`（紧邻上下文偏移、原值、`expect_present`/`unchanged_in_candidate` 布尔） |
| `apply.py` | 落地/回滚脚本（对齐 `quest-auto-popup\apply.py` 的「先校验上下文、再写、再回读」流程） |

## 三段补丁

| 名称 | 类型 | foa | 长度 | 原 → 期望 |
|---|---|---|---|---|
| `hud-classic-init-cave` | cave | `0x9185D70` | 125 | `00…`（全零填充） → `56574883…`（`HudClassicInit`） |
| `hud-manager-parser-call` | code | `0x5526F43` | 5 | `E828F5B1FD`（`call 0x143046470`） → `E828EEC503`（`call 0x149185D70`） |
| `text-virtual-size` | header | `0x2C0` | 4 | `654D1809`（VS `0x9184D65`） → `00501809`（VS `0x9185000`） |

详见 `..\M6_设计.md` §5–§7。

## 用法

```powershell
# 无损预检（不改文件）
python exe_m6\patch_record\apply.py --check   --client exe_m6\candidate\DFO.exe

# 应用到候选（默认目标即 exe_m6\candidate\DFO.exe）
python exe_m6\patch_record\apply.py --apply   --client exe_m6\candidate\DFO.exe

# 逐段回滚（把候选还原为现役字节）
python exe_m6\patch_record\apply.py --restore --client exe_m6\candidate\DFO.exe
```

- `--check`：只读，报告每段当前处于 `before` / `after` / `unknown`，并校验守卫上下文是否在位；**写文件前必须先通过**。
- `--apply` / `--restore`：仅在对应段为 `before`（apply）或 `after`（restore）时才写；任何 `unknown` 直接中止，绝不盲写。
- 脚本**不启动、不结束游戏进程**，只对给定路径的文件做读写。

## 回滚方式

1. **整文件回滚**：删除 `exe_m6\candidate\` 即回到现役；或把现役 `.\DFO.exe`（sha256 `daeb02d7…c2c4`）复制进 `candidate\DFO.exe`。
2. **逐段回滚**：`apply.py --restore`（按 `segment.json` 的 `after_hex` → `before_hex`）。
3. **现役文件从未被写**：本任务全程只写 `exe_m6\candidate\DFO.exe`。

## 守卫哈希

- 现役源：`daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4`
- 候选：`8168d8e76075957630f2f65fcb386007a7a36bef21704f6361e3e0860192a7fc`
- 逐段 sha256、守卫上下文与布尔校验见 `guards.json`。
