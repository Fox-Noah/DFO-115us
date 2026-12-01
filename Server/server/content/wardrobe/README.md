# 永久装扮商城

此目录保存可重建的内容规则与源码。运行输入是现役 `script/` 的注册索引、物品与明确的原生套装来源。任务产物、before 字节、派生清单与运行归档不入库；不复制 PVF、EXE 或 sk.dat。

## 国服名称对应

`national_name_overrides.json` 保存现售礼包及其关联装扮的正式名称覆盖。装扮以当前装备 ID 与 `animation job / equipment type / variation` 外观键共同绑定；礼包以当前模板 ID 与完整实际成员集合绑定。`national_names.py` 由属性生成器和商城生成器共用，重新生成时保留匹配的正式名称。

礼包命名以现售商品的实际装扮为依据。多数根据同外观国服装扮名自然归纳套装或人物主题，保留实际职业与可辨认的款色；少数国服名称不明确时，根据现役礼包中的实际装扮内容命名。无需逐一找到对应国服礼包，也不把旧机翻当成套系依据。国服占位或测试名称不用于确定主题；同一现役装扮存在多个无法区分的国服名称时，不将未经确认的候选写成全局装扮名。

本轮 30,399 个现售礼包中，正式覆盖表登记了 29,603 个。其余 796 个保留现有名称，其中 659 个已是“经典装扮”加款式和职业，137 个为其他现有名称；这些数量不表示全部存在错误。其中 528 个礼包的装扮部件几乎全是款式编号，468 个部件全部为编号；这两组与前述名称分组重叠。对缺乏足够内容依据的礼包，不臆造套系名。未覆盖清单和本轮依据留在任务区；最终商城显示与购买效果由用户实机验收。

正式覆盖只修名称；当前商品 SKU、模板、价格、部位数量、奖励、预览、属性及职业限制不变。`build_catalog.py` 对已有 STK 的默认正文保留规则继续有效，只有此明确覆盖表授权的 `[name]` 值随生成更新，同时进入 R 表与 `cerashopfilter.dat`。

显示名不作购买键，同名礼包可以具有不同外观；现役 SKU、模板与成员绑定独立，生成器继续检查 SKU、模板 ID 和装扮成员集合的唯一性。现售名称按实际内容和款色命名，不要求为每个商品找到唯一的国服礼包。

## 内容契约

- 礼包页出售永久装扮礼包，每包 3000 点券；装扮页只直购未由礼包覆盖的散件，每件 500 点券。实际默认装备与明确系统假体不出售。
- 每包只发同职业、同款色的一套装扮，每槽唯一；不同款色独立成包。原生原子奖励组合和现役 EQU 中可明确回指的命名套系分别提供组合依据，不能以各部位相同的 variation 序号推断同套。
- 命名套系按其真实已有部位发布，几件就是几件，不机械要求八部位，也不补透明件。名称与说明准确表达款式和实际件数；皮肤、武器或光环不能冒充缺失的身体部位。
- 不从每槽候选池做笛卡尔组合，也不按 ID 顺序拉链拼套。同槽非等价外观未能确定各自款式时留在候选审阅，不合并售卖。既有原生原子组合及已购物品定义保留。
- 同槽、实际可用职业、完整视觉字段及永久属性字段均相同的等价 ID 可由含代表物品的已有礼包覆盖，从散卖撤下；物品定义不删除。名称、说明等非属性差异由候选证据逐 ID 披露，不能借此改写存量物品。
- 输出礼包的 `[package data]` 与 `[cs display only]` 使用同一组有序 `(装备 ID, 1)`，实际购买与原生预览一致。
- 新生成的 `stackable/cash/wardrobe_sets/` 不作为下一次提取的原生来源，避免循环自证。
- 所有非装扮商品从现役商城目录撤下。旧物品定义保留，避免改变已持有物品的使用语义。

## 生成目录

先完成[注册玩家装扮审计与属性统一](attribute_normalization/README.md)，再提取、命名并审核真实原子套装。将派生的 eligible/outfit 清单放在本次任务输出目录。Python 标准库与 `rg` 足够，无需从 PVF 解包分析。

```powershell
python -X utf8 attribute_normalization/normalize.py `
  --client-root <客户端根目录> --output <任务输出/avatars> --emit-eligible

python -X utf8 audit_outfits.py `
  --script-root <现役script目录> `
  --eligible <任务输出/avatars/eligible.json> `
  --output <任务输出/outfits>
```

`audit_outfits.py` 只读。它重新读取注册原生 STK/EQU、实际职业/部位、原子奖励分组和隐藏槽，生成原生组合的 `outfit_manifest.json`。现役 EQU 命名套系候选单独生成 `series_candidates.json`，保留同槽外观、等价字段、明确版型、自然部位和无法拆分的阻塞项；它补充原生组合，不以 variation 机械配套。`names.py`/`scope.py` 管理旧原生组合命名；小型语言/旧卡名优选映射仅保留源名称、优选权重和无 variation 的稳定序号，不存装备内容或最终售卖清单。正式发布应传入完整 eligible 清单。

`normalize.py` 默认只审计；若有需要应用的属性差分，按其 README 加 `--apply` 并在之后再次审计，不能让目录引用尚未写入的候选属性。

```powershell
python -X utf8 build_catalog.py `
  --script-root <现役script目录> `
  --eligible <本次派生eligible.json> `
  --outfits <本次派生outfit_manifest.json> `
  --output <本次任务输出目录>
```

默认只规划。核对报告后加 `--apply` 写源文件。正常构建自动读取本目录正式 `catalog_policy.json`，其中只存已审的命名套系、真实物品组合和等价代表／别名关系，重新构建不会把已被礼包覆盖的等价散件恢复上架。完整现役 EQU 比较证据与大候选报告留在任务区，不作为仓库内容。

更新作者裁定时显式传入 `--series-candidates <已完成设计审核的series_candidates.json>`。该输入只采用 `ready`；`review` 中同槽多外观等阻塞项不自动成包。真实原生分类明确列出同一部位两个款式、其余部位共用时，可将每个款式与这组原生共用部件组成独立已审组合，来源分类和真实内容保留于候选证据。生成器在任务输出写精简的 `catalog_policy.json` 草案，只有 `--apply` 才写入本目录正式策略。

原生分类的两个例外必须由原生来源本身证明，不能由遍历顺序或 ID 顺序推断：

- 同一原生分类的同一部位列出多个**显示名相同**的替代件时，它们是一个原生自选礼盒选项，合成**一个**礼包（该槽承载两件，其余槽各一件），名称不按序号拆分。候选把两个等价 ID 记入该槽 `looks`、`authoring.native_alternative_ids` 与 `native_series_evidence.native_alternative_evidence`；生成器据此放宽该包的 `one_per_slot`，其余包保持严格校验。
- 同一来源的多个分类共用 source caption、会产出同名礼包时，用该分类自身实际件的 `[variation]` 颜色索引导出 `·N号色`（沿用既有 colour_label 机制），证据写入候选的 `colour_disambiguation`。件上没有唯一颜色索引的组留在 review，不编号。

候选代表已全部被任一现有礼包覆盖时只撤对应等价散件，不重复创建子礼包；其余新组合按真实 ID 集合去重。礼包内物品和已证等价 ID 的并集退出散卖。`catalog_plan.json` 提供本轮具体新增包、撤售／保留 ID 与实际变更路径；每次规划覆盖同一输出，不积累版本。

生成器从当前 R 表保留仍售单件 SKU，从自己的既有礼包恢复 SKU/模板绑定、名称及购买内容；既有 STK 正文的业务数据（名称、说明、`[package data]`／`[cs display only]` 内容、`[suitable job]`、价格与 SKU 绑定）不重写，只让展示字段（当前即 `[icon]`）跟随本次审核结果变化，实际变动路径逐条列在 `catalog_plan.json` 的 `changed_paths`。已经发布的新套系在之后运行中同样恢复，不因原生组合清单早于它们而撤下。全体套装真实 ID 集合、商品 SKU、礼包模板均保持唯一；写入前确认本次输入清单未改变。写源前的字节保存在 `--output/before/`，其中包括被改写 icon 的既有 STK 原文。

单件源为 `[dont trade avatar]`，13 个整数加末尾空字符串，点券在第 6 格；保留原生 Kind 3/4。礼包源为 `[package]`，13 格，点券在第 5 格。新商品 SKU 从 4000000（单件）和 7000000（礼包）分配，避开现役各 cerashop 表已用 SKU。新礼包模板使用 199800000–199899999，且避开 stackable 索引已用 ID。再次运行应保留全部绑定，报告 `source_changes.noop=true`。

四张常青横幅使用真实礼包 SKU 与帧 311–314，额外外链标志与 dstr ID 均为零。主点击使用原生商品路径，不能把 URL 文本 ID 改成中文说明。首页主推选择有明确中文系列名的真实款式。

## 礼包图标

- `package_icons.json` 为每条礼包模板选定图标，取值是**原生精确整套图**或**包内主体静态图**，不用部位拼图，也不自动截取画布。每条绑定按 `(image, frame, 代表件 ID, 原生来源 ID)` 记录；代表件必须属于该包 `[package data]` 的实际内容，否则 `package_presentation.package_icon` 直接报错，不会静默取一张无关图。
- `package_presentation.py` 只对**已售（既有）STK 的 `[icon]` 块**做最小改动：`render_icon` 只替换正文里唯一一个静态 `[icon]` 块，名称、说明、`[package data]`／`[cs display only]`、`[suitable job]` 与价格一律不动；本轮新增包由生成器写自身 `[icon]`，不经过这条改写路径。
- 单独运行 `package_presentation.py --script-root <现役script目录> --output <任务输出目录>` 默认只报告，加 `--apply` 才回写 icon。改前字节存 `package-icons-before.zip`（同名条目只存首次），实际变动路径写 `package-icon-paths.txt`，结果写 `package-icon-apply.json`；单独运行产生的改动需把这些路径并入本轮打包清单，经 `build_catalog.py --apply` 走时 icon 改动已自动计入 `paths.txt`。

## 职业归组

- `package_jobs.py` 从当前 `etc/cerashopoption.cos` 的 `[job order]` 与各包实际职业集合生成 `补丁合集/cashshop/package_job_groups.h`：组号按**当前 COS job order** 的顺序，不用原生 job 枚举值；礼包职业来自生成时写入的 `common_jobs`，现役包则回读其 STK `[suitable job]`，两者都不按包名或模板 ID 猜职业。同一包跨组、职业缺失或出现未知职业时直接报错，不生成残表。
- `build_catalog.py` 只在 `--apply` 真正写源的路径末端、所有包与索引写出之后调用一次 `write_header(package_rows, SCRIPT, header_path)`，`header_path` 为 `Path(__file__).resolve().parents[4]/'补丁合集/cashshop/package_job_groups.h'`；dryrun 只写任务报告，不改脚本或客户端头文件。
- 新增包必须配真实 icon（`package_icons.json` 有对应绑定），图标脚本沿正常PVF打包生效；职业表变更随正常DNFUI构建部署，不能手改生成的 `.h`。职业下拉、默认选择及刷新由[客户端商城组件](../../../../补丁合集/cashshop/README.md)维护，客户端效果由用户实机验收。
- R表末格不是职业码：`[dont trade avatar]` 行为 13 个整数加末尾空字符串，`[package]` 行为 13 格，两者末格都仍是空字符串 S06，不是职业位。职业归属由上述 COS 归组表（`package_job_groups.h`）表达；生成器不写、也不应手改这些末格。

## 打包与验证

本工具写入 `script/`，并在 `--apply` 时更新客户端职业头文件，不直接操作PVF。使用输出 `paths.txt` 并集调用现役 `pvf-sync sync-script --paths`，再按本轮实际修改回读。`paths.txt` 包括新礼包、三张商城表及最新 stackable 索引；已有礼包只在展示字段实际变动时列入（icon 变动见 `package-icon-paths.txt`），正文业务数据未变不重复列入，不覆盖其他任务已追加的索引条目。

索引文本必须只包含成对ID与路径。现役编译器会把空白行编码为S03单元；不要在两组追加条目之间插入空行。源名称／路径普查通过也不能替代实际归档 `ParseIndex` 与购买验证，本轮实际购买测试曾据此发现并修复券索引的多余分隔行。

按项目 [检查与验收](../../../../AGENTS.md#实施与判据) 交付，不主动运行测试或 validator。价格、预览与实发使用同一正式生成数据；客户端加载、礼包页显示、搜索、滚动、预览和购买均由用户实机验收。AI 不启动游戏客户端或启动器。
