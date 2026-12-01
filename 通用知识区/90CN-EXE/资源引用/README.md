# 90CN EXE 资源引用目录

本目录把 90CN `DNF.exe` 的字符串索引转成"资源路径 → 引用点 → 所在函数"的反查表，用于回答**「某个 IMG/XUI/ANI/… 被 EXE 的谁引用、在哪个函数」**。

## 文件

| 文件 | 内容 |
|---|---|
| `exe-res-refs.tsv` | 主表：28,700 行（含目录的路径）；只收严格资源路径（含 `/`） |
| `exe-res-refs-bare.tsv` | 附加表：487 行"裸文件名"（无 `/`，如 `%s_Start.ani`、`PreloadMonster.etc`——运行时拼接片段） |
| `xui-control-refs.tsv` | XUI 控件名表：443 行（`IDC_/ID_/CTRL_` 前缀控件名 → 引用点 → 函数；UI 修改参考） |
| `stats.md` | 统计（按扩展名、按顶层目录）与生成方法 |

## 表格式（两张表相同）

```
res_path        资源路径文本（EXE 中解码所得）
full_path_va    该字符串在 EXE 中的数据地址
ref_va          引用/解码调用点 VA
func_start      所在函数起始 VA（映射失败为 -）
func_name       所在函数名（sub_XXX；映射失败为 -）
res_ext         扩展名（小写）
mode            抽样模式（adjacent-push / nearby-push-heuristic）
```

## 用法

```bash
# 查某资源被谁引用（例：NowLoading.img）
rg -i "nowloading" "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv"

# 查某函数引用了哪些资源（例：sub_2254AE0 / 载入驱动）
rg "sub_2254AE0" "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv"

# 拿到 ref_va 后进 IDA 语料看上下文
python "D:/Game/DNF/通用工具区/逆向工具/ida_query/ida_query.py" --corpus "D:/Game/DNF/90-CNC/逆向库/corpus" func 0x2254AE0
```

## 数据源与边界

- 源：（已作废）（135,417 行，90CN 全量字符串解码基底）+ `90-CNC/逆向库/corpus/functions.tsv`（函数边界映射）。
- **适用样本**：90CN `DNF.exe`（SHA-256 `8a7af614…`）。不同样本 VA 不互套。
- 边界：`mode` 为 `nearby-push-heuristic` 的行是"邻近压栈"启发式命中，可能有假阳性；`adjacent-push` 为直接相邻模式，可靠性更高。字符串"存在/被引用"不等于运行期必然消费；消费语义仍需函数级取证（`ida_query`）。
- NPK 侧（IMG 在哪张 NPK/哪个 NPK 有该图）用 `Tools/Combat/npk_find.py --root "D:/Game/DNF/90-CNC/ImagePacks2" --substr <名>`。
- 重新生成（主表）：（已作废）（脚本）；裸名表为同口径附加过滤。

*生成：2026-10-14（WorkBuddy/肥鱼大人 + 子代理）。*
