# 任务与成长域实施回执（2026-10-11）

本节是当前实施状态；后附核对清单记录最初候选缺口，不再代表仍缺失。基底为已合最新上游06172149的e872125c；没有提交、部署、启动服务/游戏客户端或写生产存档。

## 已闭合的实际消费链

- `configs/normal-story-pacing.json` 原样保留本地正式771条策略（588共通主线锚点及职业/问答分支），769 fixed、2 none。ID与现役路径引用绑定，SHA仅审计；1000/672/363等逐任务固定奖励实际由workflow奖励事务消费，login/completed不补发历史经验，premium不放大固定设计值。
- `experience.compat90.json` cap100；实际monster/clear消费者使用当前1/1与100级表基础。已有101..115级存档保留等级、经验、SP，不降级、不再升级；50/75/100觉醒、两页VP与当前职业授予保留。ApplyGain/Advancement/Awakening不以已存SourcePath/SourceSHA/ConfigVersion作资格，仍核对当前职业ID、真实分支、技能授予、等级、阶段、SP与持久事务。
- 正式初装策略只weapon/coat/pants，actual creationWorn过滤并按请求growtype选当前PVF初装；上游自动授技/技能学习消费者继续使用现役目录，未搬旧工具。
- 问答/答案前置、反向角色条件、穿戴宠物种类+实例等级、composite依赖及主/子归属，落到接取与奖励锁内二次验证。Collection通过当前目录RegisteredID使用新上游图鉴表。
- 顺序任务按当前ID/order/真实progress shape维护plan，隐藏子步骤一次结算、receipt重放不重复发奖，源正文/reward摘要漂移不丢进度。上游单怪物、多/APC/通配/计数狩猎接 owned-death+run/entity去重；未来步骤不会借用此前清场证据。
- seek-meet双9bit槽513保留真实物品与真实NPC两部分；shared/account材料与角色背包锁内原子扣除，物品readiness可逆，旧flat1有兼容升级。under-clear以base坐标统计，占用/清理/重复Map与layer形状正确；root已接RoomClear到拥有的当前room成功事件。
- 12122飞艇无限物品10312154：CMD20/206精确解析、owned普通背包slot与有效期检查、不消耗该道具、原子任务进度+world位置提交；正式世界与角色快照由wire consumer发出。
- CMD33问答/两槽交互与CMD34真实type flag、消耗行、19B奖励行恢复；库存与共享材料快照仍以提交状态为权威，隐藏子步骤不弹重复CMD34。

## 技术证据与接口归属

- cmd/wireprobe全包PASS（111.423s）、cmd/dfo-tool全包PASS（1.294s）。正式三件初装实际creationWorn fixture PASS。
- quest、character、dungeon、workflow、game/protocol全包测试PASS（最后全包15.544s/16.439s/cached）；最后source/Index缓存变更后定向主线/ActClear/宠物测试PASS。
- 新真实SQLite workflow测试：两个隐藏步骤分别发固定1000，重开数据库后父奖励replay不再发奖，累计2000，未知角色JSON字段保留。
- 新当前combat1/1+怪物115使用100表测试、cap100且保留旧115账本、saved provenance变化成长/转职正例与unknown profession反例PASS。
- 新实际宠物13种类/35级门：未穿戴/错误种类/仅在背包/34级拒，真实穿戴35及以上接取条件通过；当前PVF2109/2110定义与锁内CheckRole均覆盖。
- 协作数据库代理真实SQLite事务测试8组PASS，包含metadata漂移、receipt保留、材料回滚/重放、readiness0↔1与login plan refresh；导入代理保留7张旧任务表及图鉴旧模型归一（由各域回执证明）。
- root统一装配已含Local=Store、Characters、Collection、NormalPacing+NormalCombat、NormalAwakening、CreationPolicy、RoomClear、AbandonLocalQuest；没有剩余必需hook。
- 新任务源码处于原gitignore覆盖目录，主控提交时需要明确纳入新文件，不能仅依git status判断闭合。

## 边界

自选奖励仍保持旧与上游共同的65535入口约束，没有新增未证客户端选奖协议。生产旧进度的正式转换/合入由存档代理与root负责；本回执仅证明源码、disposable SQLite fixture、协议字节与包测试，客户端问答、宠物、主线节奏、顺序奖励窗、飞艇跃迁仍由用户实机验收。掉落/图鉴/技能/现金/登录启动链的完成状态由其负责代理及root统一回执。

---

## 以下为最初只读候选核对记录

# 本地语义合入核对（只读）

核对对象：旧现役 `Server/server/work/dfo-lan` 的磁盘源码；候选 `new-base/server/work/dfo-lan`，候选提交 `9f791ad2` / 上游基底 `4c13d9b8`。已查看最新上游 `06172149` 的差量文件清单；新增主要为 boostup、aradpass、签到/活动与选箱，未覆盖下述成长/任务缺口。主控正在合入最新上游，本文记录核对时源码事实，不代替整合后的复查。

仅写本报告；未改源码、未运行游戏或服务、未读写实际存档、未操作 PVF。判据为源码与配置消费链，未作客户端实机接受结论。

## 优先修补事实

### 1. 等级100确定漏合

- 候选 `configs/experience.compat90.json:4` 为 `level_cap:115`，旧同文件为100。
- 候选 `cmd/wireprobe/config.go:66` 默认加载该文件；任务 `launch/channel_probe_newbase.py:159` 也显式选择它。
- 应沿上游 GrowthRules/ApplyGain 正式入口承接100级本地裁定，不重新改 PVF 原版150行累计经验门槛。

### 2. 本地固定任务奖励被上游后继等级补足替代

- 旧 `internal/quest/normal_story_pacing.go` 及 `configs/normal-story-pacing.json` 是本地正式规则，示例3145=1000、4873=672；旧 `cmd/wireprobe/main.go:689` 装配，`NormalCombat` 同源装配。
- 候选没有 NormalStoryPacing/NormalPacing 消费面；`internal/quest/finish.go` 直接调用 `rewards.Experience`。
- 新职责落点是 `internal/workflow/quest_finish.go:44` 的奖励回调，现调用 `GrowthQuestExperience` 后 `growthTopUpExperience`。后者按后继任务最低等级补足，与固定奖励、额外击杀经验不被吞没的本地语义不同。
- 建议以本地规则数据保留ID+路径绑定，奖励回调对绑定任务采用固定数值，非绑定任务继续上游算法；正常登录/跳过/重登不生成一次新任务奖励。不复活旧JSON目录导入器，也不照搬旧PG事务。
- 战斗经验当前配置是1/1，`知识区/02_数值平衡基线.md` 第7节仍写1/1000，与 `04_成长任务与地区.md` 及实际 normal-story-pacing 配置冲突；按实际现役配置1/1承接。

### 3. 任务类型扩展与持久化未合入

- 旧 `internal/quest/progress.go:127` 识别飞艇物品、物理怪通配、多目标/多次狩猎、APC、question、sequence、counted hunt等。候选 InitialProgress 只收更窄形状。
- 旧 `composite.go`：`[quest clear]` 子任务集合、`[main quest]` 归属；旧 `sequence.go`：subtype2 顺序子任务与逐步奖励。候选没有相应模型或事务承接。
- 旧 `question.go` + `storage/quest_answers.go` 真实处理问答和已完成答案前置。候选 `catalog/quests.go:192` 明写 question 未实现，使用硬编码 `factionBranchGroups` 替代寂静城阵营选择；不能把这个过渡策略算等价覆盖。
- 旧 `use_airship_item.go` 与初始模型 `source-airship-item-use-remaining-v1` 消费背包物品、提交世界跃迁及任务进度。候选没有该任务模型。
- 旧 `ClearMapObjective` 允许一个ID或ID+`-1`尾字段（源码注释明确3292）；候选 InitialProgress 仅允许单cell clear-map形状。
- 旧 seek-meet 用两个9bit槽初始513，候选为1且以boss清场+持物判定完成。新架构需要保留物品与真实NPC两部分进度，不应仅为让旧存档加载而把513改为1。

### 4. 宠物任务资格与反向角色条件漏合

- 旧 `internal/quest/creature_conditions.go` 读取 `[creature kind]`/`[creature level]`，从装备中的真实宠物实例取得等级，按当前定义 `[creature species]` 判资格。
- 候选 `quest/available.go`、`service.go` 无此调用；inventory 亦没有旧 `EquippedCreatureStatus` 接口。现有宠物功能不等于任务资格等价实现。
- 旧 `character_target.go` 同时处理 `[target character]` 与 `[non target character]`，后者匹配即排除。候选 `target_character.go` 仅有正向条件，需在索引与接取两个消费点补负向资格。

### 5. subtype11 under-clear仅部分覆盖

- 候选 `condition_under_clear.go` 只接受正RoomHint，还要求 `len(Maze.Rooms)-1 == RoomHint`、每个Map已visited、无layers、Map不得重复。
- 旧 `under_clear.go` 已支持第三字段-1按 OccupiedBaseRoomCount，正数N按N+1，并用 ClearedBaseRoomCount 坐标与完整Run判断。-1/0、重复Map坐标形状不会由候选等价承接。
- 候选已有 subtype11 模块应保留并扩展已证本地形状，不整体覆盖成旧文件；旧模型字符串与存档进度需要显式迁移。

### 6. 普通掉落本地选择边界与初始武器排除漏合

- 旧 `configs/drop.next41.json` 的 `excluded_equipment_ids=[27118,27850,33679]`；旧 `loot.Rules.equipmentPool` 只过滤普通怪物随机装备池，明确不改变初装、任务、已有装备与显式掉落。
- 候选 Rules 无该字段/过滤函数；新launch使用 `drop.current36.json`，其中也无排除。
- 新 `loot/session.go:154` 先取DropPool，但普通原生目录启用时切换 `OrdinaryPool` 与 `RollOrdinary`。旧普通选择是既定ID按当前PVF Basic()生成的2794池；新日志中的legacy pool=2794不证明实际普通消费者还用它。
- 候选 `pvf-drop-policy.json.excluded_loot_ids` 属于上游6013+870件115级装备排除，且在 source.go 同时用于普通池、Hell池、世界/怪物池与掉落组。把本地三件直接塞入这里会扩大排除范围。
- 建议在上游新池/新模式架构内增本地普通随机装备选择策略，沿实际roll处绑定；普通Basic选择和三件排除分别承接，副本显式声明组、任务/GM/初装及Hell保持各自域规则。旧custom_pool_ids当前未使用，无需为移植完整性复活机制。

### 7. CMD34正式奖励/消耗行消费链回退

- 旧 `internal/game/protocol/quest_finish.go` 的 `QuestFinished` 支持PVF type flag、flag0/25消耗行、19B物品/金币奖励行。旧 `cmd/wireprobe/quest_flow.go:92` 调用正式编码器，提交后另发库存快照。
- 候选 `quest_flow.go:116` 使用 `QuestFinishedNoItems`，固定flag0和零消耗/奖励计数。持久化库存正确不能证明奖励窗与耗材消费者仍闭合。
- 应在新FinishReceipt上生成真实type flag/消耗行/奖励行并使用正式编码器，继续保持已提交库存权威。
- 不额外声称自选奖励已闭合：核对时旧与新PlanFinish都拒绝 `RewardSelection!=65535`，知识正文对此的完成声明未由当前代码证实。

### 8. 觉醒重新引入旧脚本哈希资格门

- 候选 `internal/character/awakening.go:127` 仍要求 `prof.RawSHA256 == state.SourceSHA256`；旧现役awakening.go已取消这一门。
- 本地CHR或字符串池合法变化后，已有角色会被拒绝觉醒；这不是拥有状态或技能资格证据。应使用职业、当前SourcePath及真实授予/阶段条件，保留上游50/75/100序列门。

### 9. PG→SQLite迁移不包含本地独有状态表/转换

- 候选 `database/pgimport.go:103` 只枚举SQLite已存在表，然后按同名列导入。报告Skipped只列新库表在PG缺失；旧库有而新库无的表根本不会出现在报告。
- 旧storage DDL与新SQLite DDL差量：`account_adventure_equipment_collection`、`account_group_options`、`character_endgame_entries`、`character_quest_answers`、`character_quest_dependencies`、`character_quest_dungeon_objectives`、`character_quest_enemy_deaths`、`character_quest_hunt_targets`、`character_quest_sequence_steps`、`character_sequence_room_clears`。
- 明确转译：旧 `account_adventure_equipment_collection.registered` 是ID数组；新 `account_adventures.data.collection_equipment` 是ID→bool映射（`sqlite/queries/adventure.sql:65`）。只导入同名account_adventures不能承接旧独立表集合。
- 应随任务领域落地建立对应新表/查询，或明确转译成新状态字段，再导入该域；保留已完成、已领取、去重与子任务归属。角色JSON中monster_collection/achievement可保持原字段，不能在修补Typed State时重新序列化丢未知字段。
- 条件性转换缺陷：`pgTableColumns` 读取information_schema.data_type，PG数组为`ARRAY`，而convertPGValue只识别后缀`[]`。旧 `account_bleeding_mine_teams.members bigint[]` 若有行会报未映射类型，需查udt_name或按ARRAY解码；此次未读取存档行数。
- 新导入器使用一次源连接，但没有显式跨表只读快照；若未来在运行服务仍写存档时导入，不可据通用逐表导入宣称一致快照。此轮不启动或控制存档。

## 已由新上游架构等价或更完整承接的内容

- 原生PVF→装备lazy reader、当前定义穿戴/发放/耐久/解封：`gamedata/catalogs.go`、`inventory.EquipmentCatalog`；旧equipment-full.data补缺、compact刷新/导入链不要搬回。
- 正向target character多三元组择一、50/75/100觉醒顺序等级门：候选已有真实实现，只补本地差量。
- profile skin恢复及SQLite查询/表、fatigue recovery事务与每日/冷却状态：候选原本就有，新移植工作表的“零覆盖”不足以裁定整包移植。
- town-arrival源白名单→新网关pending场景→CMD36同源同步→加载链存在，应核对本地特殊形状，不机械搬旧TownArrivalScenes。
- 解封缺Record使用EquipmentRow合成、词条与金币原子提交、181B记录存档：上游workflow/unseal.go与inventory/randomoption.go已覆盖；可保留上游实际随机词条与当前PVF费用，而非回旧默认100金币/未证词条旧壳。
- 成就/回归事件在拾取、清场、任务、分解、出售调用点已有候选接线，Achievement状态存在character JSON、回归两表已移入SQLite；这是接线存在事实，未独立跑事件事务或客户端。
- chronology/achievement/monstercollection/expertjob原生读取已注册；读失败会记日志置nil，启动成功不证明四域实际可用。需以主控目录准备日志/定向接口的实际结果收口。

## 建议修补顺序

1. 先整合最新上游并闭合现有选角迁移问题（主控负责），保留新PVF/SQLite层。
2. 立即承接level_cap100、当前PVF/EXE正常输入与固定主线奖励策略，去掉已有角色CHR哈希觉醒门。
3. 将本地任务资格（宠物、negative target）和CMD34完整奖励/消耗编码补到新接口。
4. 任务领域按依赖迁移：问答/答案前置 → composite/dependencies → sequence/狩猎记账 → seek-meet两槽/under-clear坐标 → 飞艇事务；每域同步新SQLite存储及旧进度转换。
5. 落普通Basic选择和三件普通随机装备排除，保持上游新模式与显式来源规则；目录存在与实际消费者选择分别登记。
6. 最后补PG importer旧表覆盖清单、收藏转换和ARRAY解码，准备按域导入核对结果。不要把仅同名表迁移或启动通过称所有本地进度完整合入。

以上是有界语义核对完成回执；没有对475个独有文件、全部500个同名差异作全量闭合声明。主控可按本清单修补真实缺口，同时弃用被新架构替代的工具/存储代码。
