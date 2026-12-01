# PVF 文本文件格式规范

## 行尾约定

PVF 内的文本文件（`.etc`、`.equ`、`.stk`、`.lst` 等）统一使用 **`\r\n`**（CRLF）作为行尾分隔符。

### 常见错误

**Python `write_text()` / `Path.write_text()` 在 Windows 上会把 `\n` 自动转为 `\r\n`。** 如果字符串中已经含有 `\r\n`，结果会变成 `\r\r\n`，导致 PVF 解析异常。

```python
# ❌ 错误：write_text 在 Windows 上将 \n → \r\n
#    已有 \r\n 会变成 \r\r\n
out.write_text(content, encoding='utf-8')

# ✅ 正确：用 write_bytes 手动编码
out.write_bytes(content.encode('utf-8'))
```

**Node.js `fs.writeFileSync()` 不会自动转换行尾**，可以直接使用 `'utf8'` 编码写入。

```js
// ✅ 安全：writeFileSync 不转换行尾
fs.writeFileSync(path, content, 'utf8');
```

## 缩进约定

PVF 文本文件（特别是 `independent_drop.etc` 等配置文件）使用 **前导 tab** 表示嵌套层级。

### 层级规则

| 层级 | 前导 tab 数 | 内容类型 | 示例 |
|------|-------------|----------|------|
| 0 | 0 | 文件头、节标记 | `#PVF_File`, `[independent drop]`, `[/independent drop]`, 空行 |
| 1 | 1 | 数据行（组定义） | `↹0↹20↹0↹50000↹100000↹…` |
| 2 | 2 | 子列表标记 | `↹↹[list]`, `↹↹[/list]` |
| 3 | 3 | 子列表条目 | `↹↹↹14400↹800` |

### 正确示例 — mode=1（内联列表）

```
[independent drop]
↹0↹20↹0↹50000↹100000↹1000000↹1000000↹1000000↹1↹1↹1↹1↹1↹0↹0↹-1↹1
↹↹[list]
↹↹↹14400↹800
↹↹[/list]
↹0↹50003↹3015↹200000↹200000↹200000↹200000↹0↹1↹1↹1↹1↹1↹1↹30↹-1↹0↹0↹10↹3015↹…
↹↹[list]
↹↹↹24136↹110↹24135↹166
↹↹[/list]
[/independent drop]
```

### 正确示例 — mode=2（引用命名列表）

mode=2 用于引用预定义的掉落列表（通过 `etc/itemdictionary/(r)independentdropinfo.etc` 映射到实际道具）。

```
[independent drop]
↹0↹9↹0↹5000↹10000↹15000↹20000↹0↹1↹1↹1↹1↹1↹0↹0↹-1↹2
↹↹[list]
↹↹↹200
↹↹[/list]
[/independent drop]
```

字段说明（tab 分隔，17 个字段）：

| 索引 | 字段 | 说明 |
|------|------|------|
| 1 | `0` | 记录类型，固定 `0` |
| 2 | `{monster_id}` | 怪物编号，对应 `monster/monster.lst` |
| 3 | `0` | 直接掉落物品 ID；为 `0` 时使用后续 `[list]` |
| 4~8 | `{rate_N/E/M/K/H}` | 五个难度的触发概率，1000000 = 100% |
| 9~13 | `{bound_N/E/M/K/H}` | 五个难度的掉落数量/抽取次数 |
| 14 | `{minLv}` | 最低等级限制（0 为不限制） |
| 15 | `{maxLv}` | 最高等级限制（0 为不限制） |
| 16 | `-1` | 固定 `-1` |
| 17 | `{mode}` | 列表模式：`1`=内联列表, `2`=引用命名列表 |

### 易错点

1. **前导 tab 缺失** — 数据行必须有 1 个前导 tab，`[list]` 有 2 个，列表内容有 3 个
   ```diff
   - 0↹20↹0↹50000↹…         ← ❌ 缺前导 tab
   + ↹0↹20↹0↹50000↹…        ← ✅ 有 1 个前导 tab
   ```

2. **层级错乱** — `[list]` 必须比数据行多 1 层缩进，列表内容多 2 层

3. **行尾多余 tab** — 最后一个有效值后面不得有多余 tab
   ```diff
   - ↹0↹20↹0↹50000↹…↹1↹     ← ❌ 尾随 tab
   + ↹0↹20↹0↹50000↹…↹1       ← ✅ 无尾随 tab
   ```

4. **Hell bound 为 0** — 第 5 个 bound（`{bound_H}`）对应地狱难度，设为 0 会导致整个条目失效。应与其他难度一致。
   ```diff
   - ↹0↹…↹1↹1↹1↹1↹0↹…       ← ❌ Hell bound = 0
   + ↹0↹…↹1↹1↹1↹1↹1↹…       ← ✅ Hell bound = 同其他难度
   ```

5. **层级一致性** — `[list]` 与 `[/list]` 必须成对出现且层级相同

## 繁简转换注意事项

`StrConv`（`Microsoft.VisualBasic.Strings.StrConv`）在转换纯 ASCII 文件时理论上不应修改内容，但实测发现：

- **避免对纯数字/配置文件使用 `--traditionalize`**。繁简转换脚本可能因编码 round-trip 引入行尾或 tab 异常。
- 只有含中文字符的 `.equ`/`.stk`/`.nut` 文件才需要传统化，`.etc` 配置文件（字段值为纯数字/引用 ID）不要传统化。

## 使用 pvf_batch_inject.js 的推荐参数

```powershell
# 注入 .etc 类型的配置文件（不含中文）
node pvf_batch_inject.js --task <任务目录> --dirs etc --strip-bom

# 注入含中文字符的文件（装备/道具等）
node pvf_batch_inject.js --task <任务目录> --dirs equipment,stackable --traditionalize --strip-bom
```

`.etc` 配置文件**不传 `--traditionalize`**，防止繁简转换干扰纯 ASCII 内容。

## 校验方式

注入前用 Python 检查源文件格式：

```python
from pathlib import Path
data = Path('目标文件').read_bytes()

# 检查行尾
crlf = data.count(b'\r\n')
lf_only = data.count(b'\n') - crlf
print(f'CRLF: {crlf}, LF-only: {lf_only}')
assert lf_only == 0, '存在 Unix 行尾，需统一为 CRLF'

# 检查 \r\r\n 双回车
assert data.count(b'\r\r\n') == 0, '存在双回车行尾，write_text 自动转义导致'

# 检查尾随 tab
for i, line in enumerate(data.split(b'\n')):
    line = line.rstrip(b'\r')
    if line and not line.startswith(b'[') and not line.startswith(b'#'):
        assert not line.endswith(b'\t'), f'第 {i+1} 行有尾随 tab'

# 检查前导缩进与层级
# ...
```
