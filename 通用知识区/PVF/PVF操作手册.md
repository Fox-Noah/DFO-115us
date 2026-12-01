# PVF 操作手册

> 统一规范：本手册定义 PVF 相关工作的标准操作流程、工具链速查、变更管理与验证纪律。
> 所有 PVF 操作（读取、分析、修改、编译、部署）以此为准。

---

## 1. PVF 全景速查卡

### 1.1 当前项目 PVF

| 项目 | 值 |
|---|---|
| 项目代号 | 90CN |
| PVF 文件 | `D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf` |
| 文件大小 | 不固化；必须由 pvfUtility AI CLI 的 `info` 实测 |
| 归档格式 | `protected_nkpi` |
| 文本编码 | `Cn` (简体中文 GBK/GB18030) |
| 服务端路径 | 客户端同目录，无独立服务端 PVF |
| 旧版参考样本 | `D:\Game\DNF\1031.pvf`（640,303,449 bytes，仅作旧版对照） |
| 国服参考样本 | `D:\Game\DNF\国服115.pvf`（已转换为 90CN/ProtectedNKPI 容器的 115 内容，仅作国服对照） |

### 1.2 简要说明

- 当前 PVF 为 **90CN 版本**，是唯一指定的修改目标。
- `1031.pvf` 是旧版 PVF，仅作**装备设计、字段结构、词条模式和版本差异**参考，不直接复制内容。
- `国服115.pvf` 是**已转换为 90CN/ProtectedNKPI 容器的国服 115 内容参考**，只用于国服字段、资源和版本差异对照，不是 90CN 运行输入，也不需要 `sk.dat`。
- 所有修改以 `Script.pvf` 为准，修改前必须读取当前内容确认现场。

### 1.3 身份与优先级

| 文件 | 身份 | 默认用途 | 禁止事项 |
|---|---|---|---|
| `D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf` | 当前 90CN 客户端 PVF | 90CN 默认读取、编辑和服务端运行输入 | 不得被参考 PVF 静默替换 |
| `D:\Game\DNF\1031.pvf` | 旧版 PVF | 显式版本差异/历史参考 | 不得直接作为 90CN 输入 |
| `D:\Game\DNF\国服115.pvf` | 已转换为 90CN/ProtectedNKPI 的国服 115 内容参考 | 显式国服版本参考，无需 sk.dat | 不得复制覆盖 90CN PVF |
| `D:\Game\DNF\90-CNC\90CN\runtime\data\dnf\Script.pvf` | 旧服务端复制位置 | 仅用于识别历史配置或残留 | 不作为当前来源；当前不要求存在 |
| `.\Script.pvf`（格式 `Pvf110`） | **115US 工程自己的客户端 PVF**（美服 2.38.2.34） | 115US 项目的读写目标；配套 `115US\sk.dat` + `115US\DFO.exe`（见 §12） | 不是 90CN 的输入，也不得复制进 90CN；`D:\Game\DNF\国服115.pvf` 是另一份 ProtectedNKPI 参考，二者不可互推 |

如果任务描述只写“1031”，按本机实际文件解释为 `D:\Game\DNF\1031.pvf`；如果只写“90CN PVF”，必须解析为客户端目录下的 `Script.pvf`。任何比较报告都要同时写明左/右文件完整路径。

---

## 1A. 历史外部 115 原始样本（非当前工具输入）

### 概况

本节记录的是 `D:\WeGameApps\rail_apps\地下城与勇士：创新世纪(1)\Script.pvf` 这套**另一份、未转换的原始 Pvf110 研究样本**及其 `sk.dat`。它与本机 `D:\Game\DNF\国服115.pvf` 不是同一个容器，不能按文件名“115”合并判断。本机 `国服115.pvf` 已经转换为 90CN/ProtectedNKPI，不需要本节的 `sk.dat`、RSA/AES 密钥或 Pvf110 解密链。任务未明确指定时，按 1.3 节的本机路径身份处理。

### 误判来源与纠正

过去把本机国服115.pvf误判为需要sk.dat，来源是把两类事实错误合并：

1. 历史研究记录描述的是 WeGame 原始 115 Pvf110 样本，确实有配套 sk.dat 和密钥。
2. 旧公共 Node/PVF110 工具在识别失败时使用 protected-or-unsupported 或“缺少 PVF_SKDAT”的通用失败路径，旧任务记录又把“115 Script.pvf”直接和 sk.dat 放在一起。
3. 工具目录名 Pvf110 和文件名 国服115.pvf 被当成了容器格式，而没有先读取实际归档头。

纠正后的唯一规则是：先看容器格式，再决定是否需要密钥；版本或内容来源不能决定密钥需求。当前 AI CLI 会先探测 StandardNKPI/ProtectedNKPI，成功后 requiresSkDat=false；只有探测失败且确认为独立 Pvf110 归档时，才允许设置 PVF_SKDAT。

| 项目 | 值 |
|---|---|
| 客户端路径 | `D:\WeGameApps\rail_apps\地下城与勇士：创新世纪(1)` |
| DNF.exe 版本 | 55.9.17.0（115 级时代） |
| Script.pvf | 820 MB，`protected_nkpi` 格式 |
| sk.dat | 2,816 字节（PVF 密钥文件） |
| dstr.dat | 1.94 MB（本地化字符串表，**暂未解密**） |
| PVF 条目数 | 6,078,229 文件 / 92,785 groups |
| 名称表 | UTF-16 池 497 MB（无 UTF-8 池） |

### 解密原理（从 DNF.exe 提取）

115 版 PVF 使用 `Pvf110` Builder 保护链，完整解密链为：

```
sk.dat → RSA-2048(PKCS#1) → metadata(2528B=79×32 chunk keys)
       → AES-256-CBC(static key) → 79 chunk keys
       → 每 0xA00000 字节一个 chunk，前 0x2800 字节 AES 解密
       → header/group/body 用 LCG 流解密（iNfO/HSrm/Gidx/mAIn）
```

从 DNF.exe 中提取的密钥：

| 密钥 | 值 | DNF.exe 位置 |
|---|---|---|
| RSA 私钥 | PEM `MIICdw...`（Key #3） | 偏移 0x0BAF8200 附近 |
| AES-256 key | `25BA2FC5D473E61D9ACA862FF88D8B2784FD291E0CFCA2E4964BDC1D983E834A` | 偏移 0x0BAFEE10（RSA 私钥后） |

> 注意：PVF110 工具原始内置的 RSA/AES key 属于旧版本（110 时代），115 版必须用上表新密钥。

### 使用（仅限本节指定的外部原始样本）

```powershell
$env:PVF_PATH = 'D:\WeGameApps\rail_apps\地下城与勇士：创新世纪(1)\Script.pvf'
$env:PVF_SKDAT = 'D:\WeGameApps\rail_apps\地下城与勇士：创新世纪(1)\sk.dat'
cd D:\Game\DNF\pvfUtility
dotnet .\cli\Pvf110.Cli\bin\Release\net10.0\Pvf110.Cli.dll info          # 概览
dotnet .\cli\Pvf110.Cli\bin\Release\net10.0\Pvf110.Cli.dll decompile 'equipment/.../*.equ'   # 解编译
```

### dstr.dat 状态（**已解决，2026-09-16；本段此前标注"未解决"，已过时**）

- dstr.dat 的整体加密链已破解，**唯一正文在 `.\dstr.dat-解密与读取-核心思路.md`**
  （保护链、密钥定位法、加解密伪代码、往返校验判据）。本段此前列出的"候选密钥试探均失败"
  只是历史排除记录，不再作为当前结论；按上述正文执行即可，不要重复试探。
- 保护形态：`AES-256-CBC`（IV 全零，两遍串联，只作用于前 `len & ~0xFF` 字节，尾部余数字节不参与）
  → `SC01` 容器（`'SC01'` + u32le 文本长度 + 断链式异或载荷，初值 `0x5819AF17`）→ UTF-8 文本表（`\r\n` 分行，`id>文本`）。
- 同引擎下 **密钥不同、格式相同**：115US 用 `K1=9D6C4A33…` / `K2=C50796A3…`；国服那份
  （`D:\WeGameApps\...\dstr.dat`，1,971,740 B，注意与 115US 的 1,941,444 B **不是同一文件**）
  用 `K1=DC30C5AE…` / `K2=76D57C89…`，可解出 40,689 条，可直接作汉语译文来源。
- **必须遵守的判据**：`wrap(unwrap(原文件)) == 原文件` 逐字节相等才可动文本；密钥顺序必须由往返校验确认。
- 适用范围边界：`dstr.dat` 只承载 `数值 id → 文本`。`Select Server` / `Connect to Server` 一类
  界面英文在表中零命中，属 `ImagePacks2\*.NPK` 图集内嵌字，不在本线程范围。

---

## 2. 工作目录结构

### 2.1 工程目录

| 路径 | 用途 |
|---|---|
| `D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf` | **当前 PVF 原件**，默认只读打开；写回前必须备份并获得授权 |
| `D:\Game\DNF\1031.pvf` | 旧版参考样本，只读参考 |
| `D:\Game\DNF\国服115.pvf` | 已转换为 90CN/ProtectedNKPI 的国服 115 内容参考，只读参考 |
| `D:\Game\DNF\环境\profiles\90CN.profile.json` | 项目配置；`pvfPath` 默认指向当前客户端 PVF |
| `D:\Game\DNF\项目适配\90CN\` | 项目适配说明、差异记录 |
| `D:\Game\DNF\pvfUtility\` | PVF 唯一工具主线；用户使用 GUI，AI 使用 CLI |
| `D:\Game\DNF\pvfUtility\cli\Pvf110.Cli\` | AI CLI 源工程；合同 `pvfUtility-ai-cli-20260831` |
| `D:\Game\DNF\通用工具区\PVF工具\`、`D:\Game\DNF\通用工具区\PVF110\` | 历史脚本/证据，不是当前入口 |
| `通用知识区\PVF\` | PVF 格式知识、字段词典、官方注释样例库、索引、任务卡 |

### 2.2 工作目录（约定）

| 约定路径 | 用途 |
|---|---|
| `$env:PVF_OUTPUT_DIR` | 提取、扫描、变更集的输出目录 |
| 变更集工作目录 | 每次修改前建立独立子目录，如 `90CN/work/changeset-日期-用途` |
| 备份目录 | 修改前备份原始 PVF 到 `90CN/work/backup/` |

---

## 3. 标准操作流程

### 3.0 标签与结构语义查证（读取/分析 PVF 的强制前置）

读取 `decompile`/`file` 输出或真实 PVF 内容时，遇到不认识的 `[标签]`、字段、数值结构或版式，先查注释知识，再下结论；禁止凭标签英文名、样例直觉或模型记忆推测语义：

1. `通用知识区\PVF\字段词典\PVF标签注释_pvfut整合_v1.md`：pvfut `Options\PvfTabComments.bin` 全量导出（约 6900 条逐标签注释，按 FileType 分域），查单个标签语义先查这里。
2. `通用知识区\PVF\字段词典\*.zh-CN.md`：pvfut AgentKnowledge 域字典（观察形态 + 边界）。
3. `通用知识区\PVF\官方注释样例库\`（入口 `导读.md`）：pvfut 内置官方注释样例正文全集（80 个文件），用于查看一个文件类型的完整官方写法、参数顺序与标签组合；`actionlibrary\`、`ai_doc\`、`table\` 另含官方动作库、APC/AI 编辑教程与死亡之塔修正表。
4. `通用知识区\PVF\索引\注释覆盖对照.zh-CN.md`：三方注释覆盖地图、官方未注释标签清单（203 个，含手工资料摘录）、官方注释库质量注记与实战查证案例。

查证纪律：

- **官方注释未命中 ≠ 无资料**。官方注释不覆盖全部标签（2026-09-04 对照：203 个标签仅有手工注释），必须继续走完上述 2→4 级，不得在第一级落空后判定"无此标签语义"或自行推测。
- **PVFUT CLI `search` 不索引脚本内容**（2026-09-04 实测：对确定存在的 `[pass type]` 等标签返回 0）。判定标签是否存在或内容是什么，必须 `list` + `decompile` 真实文件后做本地文本搜索；`search` 只用于文件名与字符串池线索。
- **官方样例是旧时代版式**。样例字段数、嵌套结构与当前 90CN 实测存在漂移（如 `[NPC]`、`[extended tile]`），样例只提供字段语义锚点，版式以真实文件为准。
- 注释与样例是社区/工具侧线索级证据；语义采信必须与当前 PVF 实测（同类型真实条目 `decompile` 对照）交叉验证。
- 上述入口都未覆盖的标签按 `注释覆盖对照.zh-CN.md` §5 的登记格式登记为未定案，不得臆测实现。
- pvfut 更新注释资源后按对应刷新方式同步（见样例库 `导读.md` 与整合文档头部）。

### 3.1 通用工作流

```
┌─────────────────────────────────────────────────┐
│ 1. 设置环境变量                                   │
│    PVF_PATH, PVF_ENCODING, PVF_OUTPUT_DIR        │
├─────────────────────────────────────────────────┤
│ 2. 读取现场（只读阶段）                             │
│    info → list → file → decompile → search      │
├─────────────────────────────────────────────────┤
│ 3. 分析依赖（必要时）                               │
│    list / search / file / decompile              │
├─────────────────────────────────────────────────┤
│ 4. 提取到工作目录                                   │
│    extract → 在工作目录中修改                       │
├─────────────────────────────────────────────────┤
│ 5. 校验修改（写回前）                               │
│    validate → file/decompile → 字段检查           │
├─────────────────────────────────────────────────┤
│ 6. 写回 PVF                                       │
│    write / add → 立即 info/validate/回读           │
├─────────────────────────────────────────────────┤
│ 7. 部署验证                                       │
│    server_validate → 启动客户端验证                │
└─────────────────────────────────────────────────┘
```

### 3.2 第一阶段：设置环境（历史示例，禁止执行）

### 当前唯一 AI CLI 流程（优先于本节历史命令）

AI/自动化只能使用 pvfUtility 的 CLI，不启动 GUI。统一通过 Release DLL + dotnet 调用；以下代码块是当前唯一示例。



```powershell
$cli = '工具区/pvf-cli\Pvf110.Cli.dll'
dotnet $cli version
$env:PVF_PATH = 'D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf'
Remove-Item Env:PVF_SKDAT -ErrorAction SilentlyContinue
$env:PVF_OUTPUT_DIR = 'D:\Game\DNF\项目适配\90CN\work\pvf-output'
dotnet $cli info
dotnet $cli list equipment
dotnet $cli decompile 'equipment/character/swordman/sword.equ'
dotnet $cli search '史诗' equipment
dotnet $cli extract $env:PVF_OUTPUT_DIR 'equipment/character'
dotnet $cli validate
# 修改输出目录中的文件后，在新的输出目录生成 Script.pvf
dotnet $cli write 'equipment/character/swordman/sword.equ' 'D:\Game\DNF\项目适配\90CN\work\pvf-output\sword.equ' 'D:\Game\DNF\项目适配\90CN\work\pvf-output\rebuilt'
```




### 3.3 第二阶段：读取现场（历史 Node 示例，禁止执行）

```powershell
# 工具入口
cd D:\Game\DNF\通用工具区\PVF工具

# 查看 PVF 概览
node pvf_tool.js info

# 列出目录
node pvf_tool.js list
node pvf_tool.js list equipment --limit 50 --compact
node pvf_tool.js list equipment/character --limit 100

# 只显示目录
node pvf_tool.js list --dirs

# 读文件内容
node pvf_tool.js read 'equipment/character/swordman/sword.equ' --lines 1-30

# 查看文件大小
node pvf_tool.js read 'equipment/character/swordman/sword.equ' --size

# 搜索
node pvf_tool.js search '史诗' --limit 20
node pvf_tool.js search '暗黑城' --type equipment --compact

# 目录树
node pvf_tool.js tree equipment --depth 2
```

### 3.4 第三阶段：分析依赖（历史 Node 示例，禁止执行）

```powershell
# 引用检查
node pvf_validate_refs.js --pvf $env:PVF_PATH --path 'equipment/...'

# 引用链分析
node pvf_ref_chain.js --pvf $env:PVF_PATH --target 'stackable/...'

# 差异对比（两个 PVF 文件）
node pvf_compare_v2.js --left '...\Script.pvf' --right '...\1031.pvf'
```

### 3.5 第四阶段：提取 → 修改（历史 Node 示例，禁止执行）

```powershell
# 提取单个文件到工作目录
node pvf_tool.js extract 'equipment/character/swordman/sword.equ' --out $env:PVF_OUTPUT_DIR

# 批量提取
node pvf_batch_scan.js --pvf $env:PVF_PATH --task '...\task.json' --out $env:PVF_OUTPUT_DIR
```

**修改规则：**

1. 只修改 `$env:PVF_OUTPUT_DIR` 中的提取文件。
2. 保持 UTF-8 编码，**禁止 BOM**。
3. 保持字段结构完整（数量、顺序、格式）。
4. 修改前先在工作目录内备份原文件。
5. 涉及数值修改，记录原始值和修改后值。

### 3.6 第五阶段：校验（历史 Node 示例，禁止执行）

```powershell
# 归档校验
node pvf_validate.js $env:PVF_PATH

# 独立校验
node pvf_validator_standalone.js $env:PVF_PATH --path 'equipment/...'

# 服务端规则模拟校验
node pvf_server_validate.js $env:PVF_PATH --module all
```

### 3.7 第六阶段：写回（历史 Node 示例，禁止执行）

```powershell
# 单个写回
node pvf_tool.js write 'equipment/character/swordman/sword.equ' `
  --file "$env:PVF_OUTPUT_DIR\sword.equ" --require-extracted

# 批量写回：任务目录下必须存在 pvf/，并按需限定子目录
node pvf_batch_inject.js `
  --pvf $env:PVF_PATH `
  --task $env:PVF_OUTPUT_DIR `
  --dirs equipment,etc,stackable `
  --record "$env:PVF_OUTPUT_DIR\inject-record.json"
```

**写回纪律：**

1. 单个条目写回必须使用 `--require-extracted`；批量任务必须使用 `--task` 并保留 `--record` 结果记录（禁止无记录的范围写回）。
2. 写回后**立即回读**确认内容正确。
3. 单个条目写回只修改一个文件；批量写回必须限定 `--dirs` 或 `--files-file`，避免范围扩散。
4. 写回失败时保留原始 PVF，不覆盖。

### 3.8 第七阶段：部署验证（流程保留；下方旧 Node 命令禁止执行）

```powershell
# 服务端模拟验证
node pvf_server_validate.js $env:PVF_PATH --module all

# 启动客户端测试（手动）
# 启动 DNF.exe → 验证修改是否生效
```

> 编译通过（JSON 无错误）不代表客户端业务生效。客户端启动测试是唯一最终验证手段。

---

## 4. 变更管理规范

### 4.1 每次修改必须有记录

每个修改任务必须记录以下信息（建议写入 `项目适配/90CN/work/changelog/` 下的 Markdown 文件）：

```
## 变更记录 YYYY-MM-DD-序号

变更范围：equipment/character/swordman/sword.equ
修改内容：调整武器攻击力，从 500 改为 600
修改原因：平衡性调整
原始值：attack=500
修改后值：attack=600
引用影响：无
验证结果：回读确认，服务端校验通过，客户端启动验证通过
备注：
```

### 4.2 备份策略

| 时机 | 操作 |
|---|---|
| 每次修改前 | 备份 `Script.pvf` 到 `work/backup/Script.pvf.YYYYMMDD_HHmmss` |
| 批量修改前 | 由 pvfUtility CLI 输出目录和变更记录生成；旧 `pvf_batch_inject.js` 仅是历史脚本 |
| 重要里程碑 | 完整备份 PVF + 修改记录到独立目录 |

### 4.3 变更集

多文件、跨区域修改使用变更集机制：

```powershell
# 先从两份 PVF 生成任务区变更集，再注入指定目标
node pvf_changeset.js --base '...\base.pvf' --target '...\modified.pvf' --out '...\task\pvf'
node pvf_inject_changeset.js --task '...\task' --pvf $env:PVF_PATH
# 或从源目录按 PVF 内部路径做精确合并；先 dry-run
node pvf_merge_inject.js --pvf $env:PVF_PATH --source '...\task\pvf' --paths 'equipment/.../sample.equ' --dry-run
node pvf_merge_inject.js --pvf $env:PVF_PATH --source '...\task\pvf' --paths 'equipment/.../sample.equ'
```

---

## 5. 工具链速查表

### 5.0 唯一工具合同（绝对规则）

当前 PVF 主线只有 pvfUtility（PVFUT）。用户使用 GUI；AI/自动化使用 CLI 的 Pvf110.Cli.dll + dotnet，合同标识为 pvfUtility-ai-cli-20260831；AI 不得启动 pvfUtility.exe。

CLI 以**同一套命令**覆盖两种容器：`StandardNKPI` / `ProtectedNKPI`（90CN 等）与 `Pvf110`（115 美服 Builder 包装 + `sk.dat`）。格式由打开时探测决定，命令名、清单格式、校验链与部署纪律两种格式一致；差异只在环境变量与写入后的文件集合（见 §12）。

命令行有两个等价入口，同一份代码：

| 入口 | 用途 | 说明 |
|---|---|---|
| `dotnet <工具根>\cli\Pvf110.Cli\bin\Release\net10.0\Pvf110.Cli.dll` | AI 合同入口 | 需本机 .NET 10 运行时；profile 的 `pvfAiCliAssembly` 指向它 |
| `<工具根>\Pvf110.Cli.exe` | 对外交付入口 | **自包含单文件**（win-x64，~38 MB），目标机器无需安装 .NET 运行时；无外部依赖文件 |

自包含单文件 exe 的发布命令与验证见 `pvfUtility\README.md`「独立单文件发布（对外交付）」；仓库为 GUI 注入的 `lib/` 依赖树已在 CLI 项目中被剥离，因此该 exe 与 GUI 依赖无关。

**绝对规则：AI 的一切任务需要 PVF 数据时，只能通过 pvfUtility AI CLI 获取**（读取：`version`/`info`/`list`/`file`/`decompile`/`batch-decompile`/`batch-decompile-script`/`search`/`extract`/`validate`/`scan-all`/`tags`/`hash-test`；写入：`write`/`batch-write`/`add`/`repack`/`roundtrip`/`rebuild-test`；完整清单与能力边界见 `version` 输出）。**一切非 PVFUT 的 PVF 解析实现禁止用于 AI 任务，也禁止新建**，包括但不限于：

1. 服务端工程的 internal PVF 库（如 go-server `internal/modules/dnf/pvf`、`internal/platform/pvf`）——它们只服务于服务端模拟器运行时，不是 AI 工具，AI 工具不得 import 或封装它们；
2. 旧 `PVF工具`、`PVF110`、`pvf-parser-ts` 脚本副本——只保留历史证据，禁止执行；
3. 在任何 scratch 工具、临时脚本或独立工程中自建的 PVF 解析器。

PVFUT CLI 能力不足时，先维护 pvfUtility CLI 补齐命令并验证，再用它执行任务；不得绕开 PVFUT 另建解析路径。旧的 PVF工具、PVF110、pvf-parser-ts 只保留历史证据，禁止作为当前 PVF 工具。

### 5.0A 预解包目录（当前基线快照，2026-09-04 用户指定）

`D:\Game\DNF\90-CNC\script\` = 当前客户端 PVF 的**规范反编译文本快照**（用户提供的解包产物，用户指令：以后 AI 读取 PVF 数据优先用这里）：

- **结构**：完整镜像 PVF 内部路径（aicharacter/…/town/map/…），实测 1,057,623 个文件（与 PVF 基线 1,057,644 条目口径差 21，登记为解包工具口径差异）。
- **格式**：`#PVF_File` 头 + 规范标签文本；**值按逻辑组分行**（如 `[pvp start area]` 12 值分 3 组×4；`.til [pass type]` 每行 14 值=矩阵一行）——比 CLI `decompile` 的紧凑行更可读、组边界显式；标签名保留原文大小写（`[IMAGE]`/`[img pos]`）。
- **AI 读取优先级（用户指令）**：AI 任务需要 PVF 脚本数据时**优先直接读本目录**（纯文本，零解码成本）；CLI `decompile` 用于一致性抽查、本目录未覆盖条目的兜底、以及一切写回链路。
- **身份纪律不变**：本快照必须与 PVF 基线身份绑定（现行基线见 §1.1 与格式规格文档漂移表）；PVF 更新（uu 热更）后**解包目录需重新生成**方可继续作为权威源；抽查方法 = 对同一文件跑 CLI `decompile` 与本目录文本比对标签与数值一致性。
- **禁令不变**：本目录只作读取源；写回仍走 PVFUT CLI 变更集链（§3/§4），不得直接编辑本目录冒充"PVF 已改"。

### 5.1 PVF 工具（历史脚本，禁止执行）

| 文件 | 命令/用途 | 说明 |
|---|---|---|
| `pvf_tool.js` | `info`, `list`, `read`, `search`, `tree`, `write`, `extract`, `delete` | 主入口，SSH 友好 |
| `pvf_validate.js` | 归档校验 | 检查 PVF 结构完整性 |
| `pvf_validator_standalone.js` | 独立校验 | 无需外部服务的校验 |
| `pvf_server_validate.js` | 服务端规则模拟 | 模拟服务端读写逻辑 |
| `pvf_compare.js` / `pvf_compare_v2.js` | 差异对比 | 两个 PVF 文件的差异报告 |
| `pvf_batch_scan.js` | 批量检索提取 | 按任务 JSON 批量操作 |
| `pvf_batch_inject.js` | 批量写回 | 按任务目录批量写回并记录 |
| `pvf_changeset.js` / `pvf_inject_changeset.js` / `pvf_merge_inject.js` | 变更集 | 结构化变更管理 |
| `pvf_ref_checker.js` / `pvf_ref_chain.js` / `pvf_ref_graph.js` | 引用分析 | 引用关系扫描与可视化 |
| `pvf_id_refs.js` / `pvf_remove_refs.js` | ID 引用管理 | 管理/清理引用关系 |
| `pvf_encoding_audit.js` | 编码审计 | 检查文本编码正确性 |
| `pvf_debug_paths.js` | 路径调试 | 调试 PVF 路径解析 |
| `pvf_extract_by_content.js` | 按内容提取 | 按内容匹配提取 |
| `pvf_idrop_checker.js` | ID 重复检查 | 检查 ID 冲突 |
| `lst_lookup.py` / `lst_filter.js` | LST 查询 | 注册表查询 |
| `merge_avatar_equ.py` | 时装装备合并 | 合并时装装备文本 |

### 5.2 PVF110 工具（历史副本，禁止执行）

| 工具 | 用途 |
|---|---|
| `pvfUtility` (C#) | 桌面 GUI 工具，可视化操作 |
| `pvf-tools` | PVF110 CLI、UI 扫描和格式实验 |
| `pvf-parser-ts` (TypeScript) | PVF110 核心解析库 |

恢复版桌面工具/CLI 的工程与运行产物在 `D:\Game\DNF\pvfUtility\`；不要把旧资料目录 `D:\Game\DNF\Options\` 当作当前工具的运行目录，也不要把工具目录复制到 90CN 客户端或服务端运行目录。AI 固定使用 `cli\Pvf110.Cli\bin\Release\net10.0\Pvf110.Cli.dll` + `dotnet`，用户使用 `pvfUtility.exe` GUI；两者以本手册和 `pvfUtility\README.md` 为准。

### 5.3 环境变量对照

| 变量 | 用途 | 当前值 |
|---|---|---|
| `PVF_PATH` | 目标 PVF 文件路径 | `D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf` |
| `PVF_FORMAT` | 归档格式提示 | `protected_nkpi` |
| `PVF_ENCODING` | 文本编码 | `Cn` |
| `PVF_OUTPUT_DIR` | 提取输出目录 | `D:\Game\DNF\项目适配\90CN\work\pvf-output` |
| `PVF_UNPACKED_ROOT` | 解包工作目录 | 可选，按需设置 |
| `PVF_SKDAT` | Pvf110 `sk.dat` 路径 | 仅 Pvf110，且**只在换客户端版本时**使用；当前 115 固定版已内置 sk.dat 与密钥集，缺省无需任何配套文件（见 §12.8） |
| `PVF_CLIENT_EXE` | Pvf110 客户端主程序（外层包装密钥来源） | 仅 Pvf110 且仅在换客户端版本时用；当前 115 固定版密钥已内置（`ClientAesKeyHex` + 内置 sk.dat），默认无需客户端 EXE |
| `PVF_TEXT_ENCODING` | 非 type-1 文本块解码编码（`.str` 等） | `utf-16le`（Pvf110 字符串表）/ `gb18030`（国服） |
| `PVF_TEXT_CHARS` | 非 type-1 文本块输出字符上限 | 缺省 300；`0` 输出全部 |

---

## 6. 常见场景速查

本节下方的旧 Node 示例仅是历史记录，禁止执行。当前 AI 一律按 3.2 的 pvfUtility CLI 命令运行；若命令尚未覆盖所需能力，先维护 CLI，再执行任务。

### 6.1 "我需要知道当前 PVF 的结构"（历史 Node 示例，禁止执行）

```powershell
# 查看概览
node pvf_tool.js info

# 看顶层目录
node pvf_tool.js list --dirs

# 看某个区域
node pvf_tool.js list equipment --limit 100 --compact
```

### 6.2 "我需要修改一个装备文件"（历史 Node 示例，禁止执行）

```powershell
# 1. 先读取确认当前内容
node pvf_tool.js read 'equipment/character/swordman/sword.equ'

# 2. 提取到工作目录
node pvf_tool.js extract 'equipment/character/swordman/sword.equ' --out $env:PVF_OUTPUT_DIR

# 3. 修改工作目录中的文件（用文本编辑器）

# 4. 校验
node pvf_validator_standalone.js $env:PVF_PATH --path 'equipment/character/swordman/sword.equ'

# 5. 写回
node pvf_tool.js write 'equipment/character/swordman/sword.equ' `
  --file "$env:PVF_OUTPUT_DIR\swordman\sword.equ" --require-extracted

# 6. 回读确认
node pvf_tool.js read 'equipment/character/swordman/sword.equ' --lines 1-30
```

### 6.3 "1031.pvf 的某个装备怎么写的"（历史 Node 示例，禁止执行）

```powershell
# 临时切换环境变量参考 1031
$env:PVF_PATH = 'D:\Game\DNF\1031.pvf'
$env:PVF_ENCODING = 'Cn'

# 参考读取
node pvf_tool.js read 'equipment/character/swordman/sword.equ' --lines 1-30

# 对比差异
node pvf_compare_v2.js --left 'D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf' `
  --right 'D:\Game\DNF\1031.pvf' --path 'equipment/character/swordman/sword.equ'

# 切回当前 PVF
$env:PVF_PATH = 'D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf'
```

### 6.4 "我改了多个文件，需要批量写回"（历史 Node 示例，禁止执行）

```powershell
# 1. 把所有修改好的文件放在一个目录下
# 2. 批量写回：$env:PVF_OUTPUT_DIR\pvf\ 下的文件才会按 PVF 路径注入
node pvf_batch_inject.js `
  --pvf $env:PVF_PATH `
  --task $env:PVF_OUTPUT_DIR `
  --dirs equipment,etc,stackable `
  --record "$env:PVF_OUTPUT_DIR\inject-record.json"
```

### 6.5 "需要做全局引用检查"（历史 Node 示例，禁止执行）

```powershell
node pvf_validate_refs.js --pvf $env:PVF_PATH
node pvf_ref_checker.js --pvf $env:PVF_PATH --path 'equipment'
```

---

## 7. 编码与格式纪律

### 7.1 编码规则

1. 以目标 PVF 的实际编码为准，不凭文件名猜测。
2. 90CN 使用 `Cn`（简体 GBK/GB18030）。
3. 写入文件**禁止 BOM**。
4. 写入后检查替换符（``、`?`）、HTML 数字实体和乱码片段。

### 7.2 字段规则

1. 保持字段数量、顺序和格式不变。
2. 数值字段确认正负号、边界和溢出。
3. 文本字段确认编码兼容。
4. 引用字段确认目标存在。

### 7.3 引号与转义

PVF 文本使用**双引号包裹字段值**，不要使用单引号。注意转义字符。


## 8. 验证层级

| 层级 | 操作 | 验证内容 |
|---|---|---|
| L1 静态 | AI CLI `validate` | 归档结构完整 |
| L2 条目 | AI CLI `file` / `decompile` | 条目格式正确 |
| L3 服务端 | 90CN 项目校验入口 | 服务端读写兼容 |
| L4 回读 | AI CLI `info` / `file` / `decompile` | 写回后内容正确 |
| L5 客户端 | 启动 DNF.exe | 真实业务生效 |

> 前 4 层通过不代表客户端业务生效。L5 是最终验证。


## 9. 注意事项

1. **PVF_PATH 必须准确**。当前 profile 的 `pvfPath` 指向 `D:\Game\DNF\90-CNC\地下城与勇士\Script.pvf`；90CN 服务端没有专用 PVF，控制器会从客户端目录解析同一文件并生成服务配置。
2. **1031.pvf 仅限参考**。由于版本差异，字段结构、数值范围、文件位置可能不同，禁止直接复制内容。
3. **国服115.pvf 仅限参考**。它是已转换为 90CN/ProtectedNKPI 的 115 内容参考，不需要 sk.dat，用于国服字段/资源对照，不能替换 90CN 当前 PVF。
4. **写回不可逆**。每次写回前必须备份当前客户端 PVF；写回后必须回读同一文件。
5. **先读后改**。任何修改前必须先读取当前内容，确认现场。
6. **单次聚焦**。一次只做一个修改，完成后验证，再继续下一个。
7. **记录留痕**。每次修改必须有变更记录，方便回溯。

## 10. 90CN PVF 整合变更

90CN 的整合目标是“客户端 PVF 单一来源”：服务端不再携带或维护专门的 `Script.pvf`。`go-server/cmd/server/control/assets.go` 中的 `resolveClientPVFPath` 按 `client.directory` 或便携目录寻找客户端 `Script.pvf`，`validateClientPVF` 在启动/检查时校验文件存在、类型和 `game.pvfMaxBytes`，随后生成的 `runtime/configs/dnfbridge.toml` 直接使用该路径。`runtime/data/dnf/channel_info.etc` 仍是服务端频道表，不是 PVF。

因此，90CN PVF 的正确变更链是：

```text
客户端 Script.pvf
   ↓ 只读读取/提取
pvfUtility AI CLI + 90CN 项目工作目录
   ↓ 校验、备份、变更集/写回
同一个客户端 Script.pvf
   ↓ 重新执行项目入口
服务端重新生成配置并读取客户端 PVF
   ↓
真实 DNF.exe 客户端验证
```

服务端 PVF 复制品位置 `90CN\runtime\data\dnf\Script.pvf` 已从运行链移除；若历史备份中出现，只能作为历史证据。修改后不要手工编辑生成的 `runtime\configs`，也不要把 `1031.pvf` 或 `国服115.pvf` 复制进 90CN。

---

## 11. 90CN/经典统一解析管线（pvfUtility 内部，2026-09-01 固化）

PVFUT 的 GUI 侧对 90CN(NKPI/ProtectedNKPI) 与经典 PVF 使用**同一条解析管线**：90CN 不是平行实现，而是经适配层继承旧版全部能力（富格式反编译、`[标签]`排版、名称扫描、注释悬浮、IMG 链接、LST 工具、搜索）。

### 11.1 适配层事实（GUI 侧）

- `Pvf110.Core/ClassicViewAdapter` 在 110 token 流（5 字节：标签+int32，字符串引名称池）与经典视图（`0xD0B0` 魔数 + 经典 ScriptType 2..10，字符串引虚拟串表 ID）之间双向转换；`PvfGroup.EnsureFileData` 对 type-1 条目存经典视图，`PvfFile.IsScriptFile` 成立，旧版整条解析栈原样生效。
- `Stringtable.LoadFromNamePool` 用名称池构建虚拟串表（文本不做转换，编码固定 UTF-8），`[name]` 等名称标签 ID 照常注册；90CN 无 StringLink token（`0x08`/`0x09` 全量普查零出现），`Strview` 保持空表。
- 编辑保存：文本经 `ScriptFileCompilerOl` 编译为经典视图；包保存时 `CompileModifiedContentForSave` 反向适配回 110 token，池外新字符串经 `NkpiNamePoolBuilder` 追加。未修改条目在保存中字节保真（直通原始密文）。
- CLI（`Pvf110.Cli`）**保持 110 扁平文本合同不变**（`ToText/FromText` 直引名称池偏移）；经典视图适配仅是 GUI 内部实现，不影响 CLI 的 decompile/write 输出格式与往返语义。

### 11.2 110 token 标签 ↔ 经典 ScriptType 对应（实测锁定）

2026-09-01 对 90CN 客户端 `Script.pvf` 全量普查（1,055,164 个 type-1 条目，约 1.35 亿 token）：

| 110 标签 | 出现次数 | 实测语义 | 经典 ScriptType |
|---|---|---|---|
| `0x00` | 72,337,592 | Int32 | Int(2) |
| `0x01` | 70 | Int32（极少） | IntEx(3) |
| `0x02` | 3,424,328 | Float32 | Float(4) |
| `0x03` | 40,258,089 | 字符串，100% 以 `[` 开头（含 `[/xxx]` 闭合标签） | Section(5) |
| `0x04` | 0 | 未出现 | — |
| `0x05` | 5,255 | 命令串（`(UP)/(DOWN)/(LEFT)`） | Command(6) |
| `0x06` | 16,998,102 | 字符串值（名称/路径等） | String(7) |
| `0x07` | 4,192 | 分隔符（`,`） | CommandSeparator(8) |
| `0x08` | 0 | 未出现 | StringLinkIndex(9)（对称映射保留） |
| `0x09` | 0 | 未出现 | StringLink(10)（对称映射保留） |

映射规律：数值族经典值 = 110 标签 + 2；字符串族（含 Section）经典值 = 110 标签 + 1；两个字符串族的所有 payload 都需要"名称池偏移 ↔ 虚拟串表 ID"换算，数值族 payload 原样直通。

### 11.3 版式专项兼容（已解决，2026-09-01）

- `etc/equipmentpartset.etc` 的 `[equipment part set]` 存在至少三种合法版式，`PvfGroup.GetEquipmentpartsetInfo` 已做**整段行版式走查自适应**（对两个候选行起点各做一次 `(String,String,Int,Int)` 四字段模拟消费，取违例更少者；平手取经典起点）：
  1. **经典**：`索引 + 套装文件路径` 后直接是行（部件名, `[类型]`, int, int）；
  2. **90CN partset1**：path 后多一个"套装名" token（如 `稀有装扮  套装`），行结构同经典；
  3. **90CN partset2**（`character/partset2/` 家族）：行首部件名可为 `[活动]…` 等方括号文本甚至空串（无法用 `[` 前缀判别套装名，必须走查），且**同一套装允许同 `[类型]` 多行**（如两条 `[amulet]` 变体项链）——类型重复是合法数据，解析器按类型归并（保留首条），不再报"类型不能重复"。
- 90CN 实测：套装表 2565 组加载成功、零解析报错。

### 11.4 `StringLinkIndex`（0x08）的链接元数：1 token vs 2 token（2026-09-16 定案）

同一个经典 `ScriptType.StringLinkIndex`(9) 有两种承载版式，**解析时不能一律取后一项**：

| 版式 | token 序列 | 出现位置 | 名称文本来源 |
|---|---|---|---|
| **1 token** | `StringLinkIndex` 直接接下一个字段 | **Pvf110/115**（也用 NKPI/ProtectedNKPI 适配视图） | 链接自身的虚拟串表文本（110 payload 指向名称池，形如 `<3::equipmentpartset_0>`） |
| **2 token** | `StringLinkIndex` + 名称 `String` + 类型/数值 | 经典 `pvfUtility` 格式 | `Strview`（stringlist 索引）解析，`String` 为回退名称 |

判据（`ScriptLinkText.TryGetLinkedLiteral`，前置要求本项自身是 `StringLinkIndex`）：
其后第一项是 `String`/`StringLinkIndex`，**且再后一项也是 `String`**（典型为类型字段）时判为 2 token 版式；否则 1 token。

- 90CN 全量普查 0x08 零出现 ⇒ 判据对既有 90CN 行为无影响（`TryGetLinkedLiteral` 恒返回 null）。
- 115 实测：`etc/equipmentpartset.etc` 2943 组中每行的"套装名/部件名"都是 1 token 链接（全表 21950 个 0x08）。
  旧实现把链接后的**类型字段**当成名称字面量并跳过它，导致整段行错位，逐行报"套装文件错误 … 第二个参数为 String型 当前类型：Int"。
- 已同步的取文本点：`PvfGroup.GetEquipmentpartsetInfo`（含行版式测量）、`ScriptFileParserNew.GetSectionValue`、`PieceSetAbility` 的 `[parameter basic explain]`。

> 版本差异提示：115 的 `.equ`/`.stk` 等条目的 `[name]`/`[flavor text]` 字段同样是 `{S08}<域::key>`；**显示文本**在 `string\<域>.<lang>.str`（见 §12.1），工具侧的字符串表（`Strtable`/`Strview`）只承载引用键本身，不会自动替换为译文。

---

## 12. Pvf110（115 版本）统一管线（2026-09-16 固化）

同一支 CLI、同一套命令、同一条验收链服务于 `Pvf110`。本节只写 Pvf110 特有的执行面差异；未在此列出的条目与 §3、§4、§7、§8 完全一致。

### 12.1 身份与输入

| 项 | 值 |
|---|---|
| 项目 | `115US`（美服 DFO 2.38.2.34 本地模拟端） |
| 归档 | `.\Script.pvf` |
| 格式 | `Pvf110`：RSA(`sk.dat`) → metadata AES-256-CBC → 每 `0xA00000` 字节前 `0x2800` 字节 AES 前缀 → header/hash/group/body LCG 段 |
| 配套件 | `.\sk.dat`（2,560 B）、`.\DFO.exe`（密钥来源） |
| profile | `D:\Game\DNF\环境\profiles\115US.profile.json` |
| 文本编码 | 脚本层无显示文本；显示文本在 `string\<域>.<lang>.str`（type-3，UTF-16LE，`key>value` 行） |

`Script.pvf` / `sk.dat` / `DFO.exe` 三件套必须同时成立；任一不符即停止并取证。

### 12.2 环境变量

```bash
export PVF_PATH="./Script.pvf"
export PVF_SKDAT="./sk.dat"         # 一般不需要：115 固定版已内置 sk.dat
export PVF_CLIENT_EXE="./DFO.exe"   # 一般不需要：115 固定版密钥已内置，无需客户端 EXE
export PVF_TEXT_ENCODING="utf-16le"                  # 读/写 .str 字符串表时使用
export PVF_OUTPUT_DIR="./Server/server/work/pvfut-out"
```

- `sk.dat` 由客户端自身 RSA/AES 密钥加密；工具**不内置 115 客户端密钥**，在运行时从 `DFO.exe` 现场派生（`info` 的 `keySet=` 显示 `client-derived` / `built-in`）。
- **115 固定版单机客户端：密钥与 sk.dat 都已内置**，打开 `Script.pvf` 不需要任何配套文件，也不需要任何环境变量（见 §12.8）。
- 其他客户端版本仍走"文件优先、运行时派生兜底"：`sk.dat` / `DFO.exe` 放在 PVF 同目录或上溯 3 层内即自动识别；`PVF_SKDAT` / `PVF_CLIENT_EXE` 只作显式覆盖。

调用入口（二选一，同一份代码；`<CLI>` 代指）：

```bash
export CLI="工具区/pvf-cli/Pvf110.Cli.dll"  # AI 合同入口
dotnet "$CLI" info

export CLI="D:/Game/DNF/pvfUtility/Pvf110.Cli.exe"                                     # 自包含单文件入口
"$CLI" info
```

### 12.3 能力矩阵（`Pvf110`）

| 命令 | Pvf110 | 说明 |
|---|---|---|
| `info` / `list` / `file` / `extract` / `validate` / `scan-all` / `tags` | 支持 | `info` 额外输出 skdat、密钥来源、chunk key 槽位是否够用 |
| `decompile` / `batch-decompile` / `batch-decompile-script` | 支持 | 非 type-1 按 `PVF_TEXT_ENCODING` 解码，与 `decompile` 同一解码器 |
| `search <text> [prefix] [type1\|all]` | 支持 | `all` 时同时检索非 type-1 文本块（字符串表），依赖 `PVF_TEXT_ENCODING` |
| `write` / `batch-write` | 支持 | 增量：只重压缩含修改条目的组，其余组与 HASH/name 段逐字节复用 |
| `add` | 支持 | 名称池尾部追加 + HASH 段增量 + 末尾新组，既有条目不移动 |
| `roundtrip` / `repack` / `rebuild-test` / `hash-test` | 支持 | `roundtrip == original` 为写入链路的字节级判据 |
| `pvf110-incremental-test` | 支持 | 五阶段合成回归（无修改/单改/新增/改+增/仅名称池） |
| `mainline-epicdiff` / `tune-monster-base` | **不支持** | 90CN 项目专用设计命令（好战度、怪物基础表曲线绑定 90CN 规则），不是格式能力；在 Pvf110 上显式报错 |

`batch-write` 清单（两种格式同一格式）：每行 `PVF路径<TAB>内容文件[<TAB>模式]`，模式可省：

| 模式 | 语义 |
|---|---|
| `auto`（缺省） | type-1 按脚本文本编译；其他类型逐字节替换 |
| `text` | 强制按 `ToScriptText` 脚本文本编译（仅 type-1） |
| `raw` | 内容文件字节逐字节写入（任意类型，含 `.str` 字符串表） |
| `block` | 非 type-1 原始文本块：按 `PVF_TEXT_ENCODING` 解码后回编码（字符串表文本编辑）。**见下方警告** |
| `raw` | 内容文件字节逐字节写入。编辑 `.str` 字符串表时**优先用此模式** |

> **字符串表写入警告（2026-09-16，115US 实测）**：`block` 模式的实现是
> `Encoding.GetBytes(Encoding.GetString(File.ReadAllBytes(file)))`——即把内容文件的**全部字节**
> 当作 `PVF_TEXT_ENCODING` 文本做一次原样往返。给它 UTF-8 内容文件不会报错，只会把 UTF-8 字节
> 当作 UTF-16LE 数据存入：条目从 4,995,510 B 变成 2,502,360 B，回读全乱码。这是**静默错误**。
> 正确做法：脚本自行按 **UTF-16LE 无 BOM + CRLF + 尾部保留原有 0x00 对齐**生成内容文件，
> 以 `raw` 模式写入；或用 `block` 但内容文件必须已经是 UTF-16LE 字节。
> 成功判据：回读 `decompile` 显示中文正确、`500 sampled unedited entries byte-identical`、
> `roundtrip == original: True`。

> **补充（2026-09-17，115US 实测，对象是 type-3 `.xui`）**：同一警告适用于**所有非 type-1 块**，
> 不只是 `.str` 字符串表。`contents/system/monsterhpbar_2024/normal.xui` 这类 UI 布局块
> 也是 type-3，其块内容就是**整份 XML 文档**（不是 `key>value` 文本），
> 改造方式为「读原块字节 → 精确字符串替换 → 原样编码」，仍走 `raw` 模式。
>
> 实测块结构：**UTF-16LE、无 BOM、换行为 `\r\r\n`、末尾 1 个 `\x00`**
> （`8282 B = 4141 字符`；`\r\r\n` 是该类块的既有存储形态，改造时保持一致即可）。
>
> **另一个坑**：`decompile` 读 type-3 块时**不要设 `PVF_TEXT_ENCODING`**——
> 不设时输出正确的 UTF-8；设成 `utf-8` 反而输出错位（观察到仍是 UTF-16LE 字节流）。
> 另外 `batch-decompile-script` 只处理 type-1，对 `.xui` 会报
> `not a type-1 script, skipped`，这是预期行为，不代表块有问题。
>
> 最小改动校验法（本次采用，可复用）：对原块做「读→替换→重编码」，再用独立脚本
> **重放同一组替换并逐字节比对**产物，最后用 `difflib.SequenceMatcher` 做**逐字符 diff**
> 确认差异集合恰等于预期改动集合。三步全过才写盘。

清单中的内容文件路径按当前工作目录解析，建议写绝对路径。

### 12.4 写入语义与验收判据

1. **增量**：未修改组的 body 密文逐字节复用；只有含修改条目的组重压缩。5.65 M 条目的真实归档上，4 条修改的写回耗时约 2 s。
2. **HASH/name 段**：无新增条目时整段密文原样搬运；新增条目走增量插值——既有 pair 与既有尾部字节原样保留，新 pair 追加在表尾，新 magic 按同一字节序规则插入尾部集合。
3. **`sk.dat`**：chunk key 槽位够用时**原样复用原 `sk.dat`**（输出 `unchanged=True`），此时部署面只有 `Script.pvf` 一个文件；槽位不足才用打开时生效的密钥集重建 `sk.dat`。据此，90CN 的"部署只有客户端 PVF 一处"纪律在 115 上同样成立。
4. **校验链（命令内建，不通过即抛错）**：写回后重开产物 → 条目/组数不变 → HASH/name 段尺寸不变 → 逐条回读内容一致 → 抽样 200~500 条未修改条目逐字节一致。
5. **静态层判据**：`roundtrip == original: True`（写入链路无损）、`hash-test` 的 `RESULT PASS(layout)`、`validate` 的 `bad=0`。

部署纪律（沿用 §3.7/§4 的写回纪律，差异只在文件集合）：

1. 写回前备份客户端 `Script.pvf`（按 §4.2）；Pvf110 还要备份 `sk.dat`。
2. 部署时把命令实际输出到输出目录的**全部**文件替换回客户端目录；若 CLI 报告 `sk.dat unchanged=True`，客户端 `sk.dat` 保持原文件不动。
3. 项目侧的身份记录（如 `115US\Server\server\client-requirements.json` 的三件套 sha256）在 PVF 变更后**同步更新**，否则记录与实际不符。
4. 写回后回读同一文件确认内容；再按项目入口重启，客户端级表现由用户验收。

### 12.5 已知边界

1. `hash-test` 在真实 115 归档上报告 `mismatchBytes≈45`、尾部唯一集合 2,144,693 项中 **1 处相邻排序偏差**（源归档固有）。判据来自对照：同一条实现与比较器在 90CN `Script.pvf` 上给出 `mismatchBytes=0`、排序违例 `0 / 558,373`、`RESULT PASS`；在 115 归档上 pairs 与文件表零差异、尾部集合等势，仅这 1 处逆序 ⇒ 偏差属于源归档，不属于实现。写回路径不放大该偏差：无新增时整段保留，新增时只做插入。
2. type-1 内容中的新字符串在 CLI `write`/`batch-write` 路径下必须已存在于名称池（与 NKPI 同一条合同）；GUI 保存与 `add` 走 `Pvf110NamePool` 追加路径。
3. 客户端级验收（进游戏、文本显示、技能页、不崩溃）需管理员提权后由用户执行，静态通过不代表客户端业务生效。
4. `dstr.dat` 与 PVF 内 `string\*.str` 的运行时优先级、`.kor`/`.uv`/`.translate` 语言选择机制**仍未取证**；未取证前不得据此写入客户端。

### 12.6 特大型归档（百万级条目 / 百 MB 级 body）的性能与内存约束

以 115 归档（5,650,173 条 / 760 MB）为基准的实测与设计约束：

| 环节 | 量级 | 约束与做法 |
|---|---|---|
| 打开（CLI `info` / GUI） | 全量名称池解析 + 全表路径解析 | GUI 打开必然为全部条目解析路径（建字典键），故对 `Pvf110Reader` 开启**路径记忆化**（`PathMemoEnabled`，只多存引用数组，约 8 B/条），打开/保存/扫描复用同一批字符串；CLI 流式命令（`list`/`validate`）保持关闭 |
| 名称池反向索引（判重） | 2.1 M 条 / 494 MB 池 | **惰性 + 轻量**：`Pvf110NamePool` 只存 `FNV-1a 64 位哈希 → 偏移桶`（约 12 B/条，冲突按池内真实字节复核），首次需要判重时才构建；旧实现 `Dictionary<string,int>` 约 1 GB 常驻 |
| name 表段重建 | 494 MB 池 → 约 42 MB 密文 | 仅在确实追加了新字符串时执行；压缩直接把 `List<byte>` 分块喂入压缩流，不再 `ToArray()` 复制一份池 |
| body 组解压缓存 | 全包 body 528 MB | `GroupCache` 为 256 MiB 预算的 LRU（有上限，不随浏览/搜索无界增长） |
| 单条/批量写回 | 只重压缩含修改条目的组 | 未修改组密文逐字节复用；4 条修改约 2 s；`add` 一条（含全量既有条目逐字节校验）约 50 s |
| `validate` 全量 | 5.65 M 条解编译 | 约 145 s（144–186 s 区间），属全量成本，不是增量路径 |

> 尚未做的下一步（若保存仍报内存不足）：把 `Pvf110Rebuilder` 的"先拼 760 MB 新流再落盘"改为**流式落盘**（头部/文件表/组表在内存，body 逐组写入并对输出文件做原地 LCN/AES 段加密），可再省约 700 MB 峰值。当前未做，原因：未取得实际报错文本前不改变已验证的写入链。

### 12.7 经典管线对 110 数据的适配（2026-09-16 第 2 轮修复）

统一管线的读侧把 110 token 转成经典视图（`ClassicViewAdapter.ToClassicView`），之后所有解析/编辑/渲染都走经典管线。经典管线原先假定"`StringLinkIndex` 必有伴生项"，对 110（1 token 链接）不成立，表现为：套装信息整段行错位、打开含链接文件抛 `NullReferenceException`/`ArgumentOutOfRangeException`。

1. **链接字面量自适应**：`ScriptLinkText.TryGetLinkedLiteral(children, index, count)` 为唯一判据入口——本项自身是 `StringLinkIndex`，且其后第一项是 `String`/`StringLinkIndex`、再后一项是 `String` 时判为经典 2 token 版式（返回字面量），否则返回 `null`（110 1 token 版式）。判据前置"本项自身必须是链接"，90CN 无 `0x08` ⇒ 对既有行为零影响。套装解析、行版式测量、`PvfSection.GetValueCount/GetValues`、`ScriptFileParserNew`、`TitleBook`、`PieceSetAbility`、35 个 `CustomSectionFormat/*` 与表行格式化器均已统一走该入口。
2. **`ScriptItem` 文本形式**：`GetItemText`/`GetItemTextNotChar` 的 `StringLinkIndex` 分支在 `nextItem == null` 时输出 `{9=<payload>}`（9 即 `StringLinkIndex` 的经典标签号，payload 为经典视图域的虚拟串表 ID）。编译器按 `{n=value}` 原样写回**单个** token，因此保存时逐 token 还原；不使用 `<id::name\`text\`>` 形式——后者会额外生成伴生 `StringLink`(0x09) token，改变客户端可见 token 流。旧实现无条件解引用 `nextItem`，对 110 数据必然抛异常。
3. **边界防护**：`section.Children[i + 1]` 一类的末项越界、以及空名 Section（payload 不映射到池内字符串）在 `text.Remove(0, 1)` 上的崩溃均已消除。空名 Section 无法用文本表达，保存该文件时这一 token 会丢失，已改为 `Warning` 明示（实测 90CN `.equ` 存在此数据形态；属经典文本管线固有限制，CLI 写回链不受影响）。
4. **验收（真实归档）**：115（5,650,173 条）服务层全流程 PASS——打开、套装表 2,943 组、`SavePvfPack(progress=null)` 无错误且无 `(1).pvf` 回退、未修改保存产物与源 **sha256 一致**、富格式文本往返经典视图 token 流逐字节一致（仅尾部 0 填充 3 B）、编辑保存后条目差异仅 1 处（`[grade] 1→99`，2 个 `{S08}` 链接保留）；富格式反编译抽样 2,000 文件 0 失败。90CN：抽样 2,000 文件 0 失败 + 全流程（编辑 → 保存 → 300 条抽样逐字节一致）PASS。
5. **保存链路空进度缺陷**：GUI 自动备份以 `SavePvfPack(..., progress: null)` 调用，Pvf110 保存尾部 `progress.Report(100.0)` 未做空安全 ⇒ 每次自动备份都以 `NullReferenceException` 结束并落入 `(1).pvf` 回退（文件其实已写出）。已把全部 `progress.Report` 收敛为 `progress?.Report`；同一缺陷在 Pvf110/NKPI 打开路径与文件提取路径同样存在，一并修掉。

### 12.8 内置密钥与流式重建（2026-09-16 第 3 轮）

**内置密钥（按用户要求，单机改版不做程序安全设计）**

密钥材料由 **`Pvf110KeyMaterial` 数据注册表**（机制通用、按数据驱动，无版本分叉代码）提供，条目分内置与外部材料文件两来源，按归档 header magic 逐条验证择优：

| 项 | 内容 | 说明 |
|---|---|---|
| 内置条目 | 115 客户端：AES `BFCB117EC7208BF46…` + RSA 私钥 PEM + 配套 sk.dat（2,560 B，sha256 前缀 `59d78371335d22da`） | 随工具编译发布（`Pvf110KeyMaterial.EmbeddedEntries`，标注来源 `DFO.exe 1d3948784e5e0f77`），保证"零外部文件即可用" |
| 外部材料文件 | `Pvf110KeyMaterial.json`（外部条目优先于内置条目） | 发现顺序：`PVF_KEY_MATERIAL` → PVF 同目录及上溯 3 层 → 工具自身目录 → 内置条目。项目侧登记在 profile：`115US.profile.json` 的 `pvfKeyMaterial` / `pvfEnv.PVF_KEY_MATERIAL` = `环境\profiles\115US.keymaterial.json` |
| sk.dat 取用链 | `PVF_SKDAT` → 文件探测（同目录/上溯 3 层）→ 材料注册表（外部条目 → 内置条目） | `Pvf110Support.LoadSkDat`；命令输出 `skdatSource=explicit/file/material/embedded` 可核对 |
| 效果 | 打开 115 `Script.pvf` **不需要 sk.dat，也不需要 DFO.exe** | 实测：PVF 单独放置时 `skdatSource=embedded`；设 `PVF_KEY_MATERIAL` 后 `skdatSource=material`（指向 profile 材料文件）；两种情形 `roundtrip == original: True` |
| 换客户端版本 | **写数据即可，不改代码**：`keyset-probe <新DFO.exe> --write <材料文件>` | 也支持 `--emit` 打印条目 JSON；写完后材料文件条目自动优先，无需重新编译 |
| 诊断命令 | `keyset-probe [clientExe] [--emit] [--write <file>]` | 打印实际生效密钥集（AES 全量 + PEM）与 sk.dat 来源 |

**流式重建（特大型归档的保存路径）**

旧实现保存时同时驻留"整包明文逻辑流 + 整包密文输出"（760 MB 归档 ≈ 1.5 GB 瞬时），是 GUI 保存 OOM 的成因之一。现改为 `Pvf110Rebuilder.RebuildToStream`：只重压缩/重加密**确有修改的组**，其余组与 hash/name 段从原逻辑流直接搬运，file table 分块写出，header 与 group 表就地 LCG，最后就地为各 chunk 前缀做 AES；写入可 seek 的目标流（GUI 写临时文件后原子替换）。

| 指标 | 旧（整包 byte[]） | 现（流式） |
|---|---|---|
| 保存 760 MB 归档的堆增量 | 约 +1.5 GB（LOH，长期驻留） | **约 +3 MB**（分段实测：`heap[after-open]=9964 MB → after-save1=9967 MB → after-save2=9968 MB`） |
| 单条修改重建耗时（真实归档） | 约 2 s | **1.4 s** |
| 逐字节自证 | `roundtrip == original: True` | `roundtrip == original: True`（760,531,281 B 完全一致；未修改保存产物 sha256 与源相同） |

同时修正一处真实缺陷：`namePoolGrew` 原先在**重编译之前**判定，编辑内容引入池外新字符串时不会重建 name 表段（组内容引用了盘上不存在的 magic）。现改为重编译之后判定，合成回归 phase5 覆盖（`nameTableGrew=True newStringResolved=True`）。

**打开路径的内存水位（实测，供后续优化定位）**：GUI 打开 115 归档常驻堆约 **8.4 GB**（`FileList` 5.65 M 条 + 虚拟串表 2.1 M 串 + 路径记忆化 + LST 代码表），`Pvf110Reader` 单独约 **1.5 GB**（逻辑流 725 MB + utf16 池 472 MB + 5.65 M entry）。未做的下一步：LST 代码表惰性加载、`_entryIndex` 与 `FileList` 键去重（约 300 MB）。保存路径已不再贡献峰值。

### 12.9 exe 侧（GUI）的文本形态契约（2026-09-17 修复，115 实测）

AI 侧（`Pvf110.Cli`）直接对 110 token 流读写，本身不含这一层问题；本节记录**面向用户的 `pvfUtility.exe`** 在 115 归档上的实测缺陷与修复后的契约。历史缺陷的共同根因：exe 侧把 115 归档当作"经典 PVF 的变体"处理——读入时把 110 token 流翻译成经典视图，写回时再翻译回去，而这一层翻译对四类数据不成立。

| # | 缺陷（修复前实测） | 证据 |
|---|---|---|
| 1 | **type-3 文本块按 `DefaultEncoding`（Pvf110 打开时被设为 UTF8）解码/回编码**：打开即乱码，保存即整块改写 | `string/ui.uv.str` 3,489,056 → **3,909,316 B**；`string/adventurecollection.kor.str` 55,334 → **89,524 B**；`.xui` 因纯 ASCII+CJK 的 UTF-16LE 字节流恰好是合法 UTF-8 而未暴露 |
| 2 | **`etc/equipmentpartset.etc` 经典文本往返丢 token** | 453,630 → **438,915 B**；77,526 个 token 记录变化（0x08 StringLinkIndex → 0x06 等），套装数据被改写 |
| 3 | **含 110 标签 `0x0A` 的 type-1 条目经典视图无对应标签** | 抽样 3,000 条：`.act` 70/259、`.obj` 8/60 抛 `未知的 110 token 标签 0x0A（偏移 …）`，条目标为空 |
| 4 | **二进制 type-3 块（`.lua`/`.ctp`/`.skel`/`.cos`/`.db`…）同样被当文本编解码** | 全库 15,179 个非 type-1 条目中，`.ctp` 38、`.skel` 32、`.db` 1 为二进制载荷（字节长度本就为奇数），文本路径对其解码必然产生替换符再回写 |

**根因判定**：经典**富文本**不是无损容器——池字符串本身长得像经典语法时（`[韩国语标题]`、`//comment`、纯数字串）会被当成结构与注释，回编译即改 token 类型；经典标签表也没有 110 `0x0A` 的位置。因此"把 110 数据翻成经典富文本再翻回去"这条路对上述数据**不可修**，只能换编解码面。

修复（源码 `SourceLibraries/PvfCode.Services`、`SourceLibraries/PvfCode.Models`；CLI 与 `Pvf110.Core` 未改）——按条目形态分流，**没有任何条目被降级为只读**：

| 形态 | 判据 | 文本面 | 保存 |
|---|---|---|---|
| 文本块 | 非 type-1 且按容器编码「解码→回编码」可逆（`.str`/`.xui`/部分 `.lua`） | 容器编码（Pvf110 = **UTF-16LE**，`PVF_TEXT_ENCODING` 可覆盖）；剥掉的尾部 NUL 码元记数后原样补回 | 按同编码编码后原样落字节（不做 4 字节对齐） |
| 二进制块 | 非 type-1 且编码往返不可逆（`.ctp`/`.skel`/`.db`…） | 无文本面（不给伪文本、不提示） | 原始字节原样写回 |
| 经典视图 | type-1 且经典富文本往返逐 token 无损 | 经典富文本（原有体验） | 经经典编译器回编译 |
| **原生文本** | type-1 且经典视图不存在（如 110 `0x0A`）或经典富文本往返丢 token（如 `etc/equipmentpartset.etc`、`clientonly/*.co`） | **110 原生文本**（`Pvf110Compiled.ToScriptText`，与 CLI 同格式：`{S08}` 标记、`RAW` 行、制表符缩进）——**照旧可编辑** | 文本原样落地，整包保存时由 `Pvf110Compiled.FromText` 编译回 token |

配套：扫描/名称解析路径对"原生文本形态/二进制块"按原始 token 流处理，不再抛错、不再刷日志；GUI 不向用户输出内部诊断（原先的"已置为只读""二进制块"等提示已全部移除）。


验收（判据均为归档级 110 token 字节对比；测试工具 `pvfUtility	ests\Pvf110.IntegrationTests`，headless 走 GUI 同一套服务层）：

- **空转保存**（打开→不改→保存）逐条目比对，9 类代表条目**全部字节不变**：`.str`、`.xui`、`.co`、`.db`（114 MB 二进制块）、`.etc`（套装表）、`.act`（含 0x0A）、`.tbl`、`.stk`、`indexhash`。
- **原生文本形态可编辑且最小改动**：`clientonly/gmcmdmap.co` 与 `monster/…/cannonattack.act` 各改一个 int 值 → 归档条目与原条目相比 **token 数不变、恰好一个 token 变化、payload = 新值**（实测 rec#1 与 rec#35）；`string/ui.uv.str` 的 `common_01>确定` → `…·改` 亦为单点替换。
- **全库非 type-1 损伤扫描**（15,179 条）：`.str` 86、`.xui` 9,862、`.lua` 3,584、`.cos` 1,434 无 `EF BF BD`/`U+FFFD`/奇数长度签名 ⇒ 在役归档无历史 GUI 保存留下的既有损伤；`odd-length` 仅命中二进制载荷（`.ctp` 38、`.skel` 32、`.db` 1，属正常）。
- **GUI 服务层全回归**：打开 → 套装表 2,943 → 未修改保存与源 sha256 一致、无 `(1).pvf` 回退 → 编辑保存 → 抽样未修改条目逐字节一致；PASS。
- **经典文本往返扫描**（3,000 条 type-1）：丢 token 0、打开失败 0、走原生文本形态 78（`.act` 70 + `.obj` 8）。
- 90CN（NKPI）同套回归 PASS，无回归。

已知边界（未做的部分）：

1. 二进制块（`.ctp`/`.skel`/`.db` 等）在 exe 侧**没有文本面**（无伪文本、不提示）；要改这类载荷仍走 CLI（`extract` 取原始字节 → 改 → `raw` 模式写回）。
2. 本轮不含 90CN（NKPI）type-3 的容器编码契约；NKPI 仍沿用 `DefaultEncoding` 解码其文本块（形态分流与"不输出内部诊断"两项已同样生效）。
3. type-3 的**导入**（`UpdateFile`）沿用"内容文件按 UTF-8 文本 → 落 UTF-16LE 字节"的约定，与"导出为原始字节"不对称，换版本时需按容器编码复核。

### 12.10 `inject-int` 与 `FromText` 文本写回契约（2026-09-18 实测，115 归档）

两处非直觉行为，均已在 `终局等级100` 任务批量注入（2,255+ 条目）中实证：

1. **`FromText` 值行必须以 tab 开头**（`Pvf110Compiled.cs`）：解析器只把 `StartsWith('\t')` 的行按「tab 分隔的 int/float/字符串值序列」处理；不以 tab 开头的行一律按 S03 字符串行走 name pool 查询——一行平铺数字会整行变成一个字符串 token 并报 `string not in name pool`。Python 生成内容文件时 `'\t'.join(...)` 不给首元素加前缀，**必须显式 `'\t' + '\t'.join(...)`**。`RAW\t<hex>` 行（type-9 等非 int/float token 的原字节）在值行区域原样回写，roundtrip 字节一致（`exptable.tbl` 64 位阈值行实证）。
2. **`inject-int` 的 set/setn 行 tagText 列不能留空**：CLI 清单解析把 `Anchor` 与 `Tag` 都塞进全局 name pool 必查集合（`Program.cs InjectInt`），而 set/setn 的实际改写行为只用 Anchor+occurrence，Tag 仅 insert 使用。留空 tagText ⇒ `tag text not present in name pool: `（查的是空串）。**填 anchor 自身**（如 `[level]`）即可，无副作用。
3. 平铺 int 序列（无标签 type-1，如 `character/exptable.tbl`）的裁剪/改值走 `batch-write`（text 模式），带标签条目的单值改写走 `inject-int set`（最小性自检内建：非目标 token 逐字节不变）。

---

*初次创建：2026-08-22；最近更新：2026-09-18（§12.10 inject-int/FromText 写回契约两坑）；§12.9（2026-09-17 exe 侧文本形态契约）*
*适用范围：90CN 项目 PVF 操作，可推广至其他项目；其他项目必须重新确认 profile 和 PVF 身份*
