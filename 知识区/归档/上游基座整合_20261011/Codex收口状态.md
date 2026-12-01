# 上游全量整合：正常交付记录

用户要求重新吸收完整上游修复、保留本地独特设计与存档，修复启动/登录/角色进入错配，并使服务端适配当前本地PVF。本轮整合直接落在正常Server/master。正式二进制已部署到正常路径。

## 来源与正常入口

- 固定上游输入：296f2d653375ed5b4865aac50ae55e69cd46f68d，包含R5/R7正式撤回和后续HoneyTime313/event路径修复。
- 本地原源码与接手前进度：946f2aed2bd79870bd24a5ddccb00c93af11bead；中间整合来源：62bb8a8d079f9783a76e289f710c23037b1d497d。
- 正常master合并提交：`e685deeb1325eee7a7e864249282db48dcded782`。
- 正常源码：Server/server/work/dfo-lan；GUI：Server/launcher-115us；任务区new-base仅保留来源与恢复材料，正常启动不依赖它。

正常链为根DNF_Start.exe→Server内Python薄桥→原生dfolauncher.exe→wireprobe-pvf.exe，客户端载荷由原生host-client承接。SQLite模式不依赖PG/Redis。

## 保留的本地设计与当前PVF适配

正式100级上限、普通经验1/1、588共通锚点/771主线节点固定奖励、50/75/100觉醒、三件初装与职业差异保留。原有115等高等级角色不降级。当前装备完整属性、普通池1,531件、14,282选择ID、三件初始武器排除与普通LLA(1,100)策略保持；显式奖励、初装和既有装备不被普通池范围改写。

本地任务序列/复合/问答、飞船、多APC、通配引用、SeekMeet、UnderClear，以及共享材料和觉醒同步接入当前原生模型与SQLite锁/事务/回执。旧成就、回归、Chronology、怪物图鉴、副职业消费保留，上游撤回的新实验功能未重新开启。

角色职业/初始技能、城镇出生点、当前商店LIST与别名、奥德赛章节/奖励/路线/任务引用、塔层/地图、矿山组与阶段、Apocalypse奖励与原生装备池、增强材料、盾装备、名望、HoneyTime窗口与签到天数改按当前声明读取。历史SHA、旧条目数量和固定原版集合不作加载资格。真实语法、索引引用、当前资格、材料/奖励事务与协议容量仍验证。联合开箱字段补齐，名望合法空段按零贡献，训练场当前条目优先、补充只补缺项；派生缓存PVFJNT03使旧语义投影失效。

经验换表通过持久experience_basis适配，保留已有等级和级内比例，再应用真实新增奖励；旧基准缺失时保留原等级并审计旧经验，不凭换表送等级/SP。装备图鉴与Apocalypse筛选的本地策略明确放在可编辑JSON，不能伪称未声明的PVF规则。

覆盖范围及尚未实现字段见[服务端目录说明](../../05_服务端协议与目录同步.md)与[目录架构](../../../Server/server/work/dfo-lan/docs/目录同步架构.md)。分解independent/special journal及ban-tradable选项、矿山Town218/Area1/2、HoneyTime替换奖励组、签到稀疏天号和眩惑层推进仍有明确缺口，不能宣称所有脚本机制自动完成。装备更新按钮仍只运行中刷新装备域。

## 奥德赛按最新要求最小整合

用户指出“后继推荐等级补足经验”可能是错误设计。本轮已撤回新增推荐等级补经验；ImagineLevel只作源元数据，没有恢复固定floor5。暂保留合并前按当前后继接取MinimumLevel的最小衔接，使用锁内重基经验与100级目标限制。普通任务继续固定奖励。

百级奥德赛流程压缩、任务量、奖励节奏与配置调整留到服务器技术收口后的新会话；用户暂不玩奥德赛，本轮不借合并继续扩设计。详见[当前成长消费链](../../../Server/server/work/dfo-lan/docs/experience-progression.md)。

## 分层证据

| 层级 | 实际结果 |
|---|---|
| 源码整合 | 正常Server/master：e685deeb1325eee7a7e864249282db48dcded782；恢复来源及精确变更保留 |
| 定向测试 | 当前目录改动、普通范围/奖励、SQLite一次提交/重放/回滚、经验重基、Oath直达入口、完整CLI/帮助、模块边界均通过；各叶子回执与日志保留在本任务 |
| 正式测试/构建 | 完整Build-Server.ps1 -UpdatePVFDefault通过：go test ./...、go vet ./...及网关/原生launcher/dfo-tool构建；[日志](final-master-build.log) |
| 存档部署 | 正常SQLite已部署，9个关键表canonical内容比较一致；42迁移checksum匹配，quick_check=ok，外键检查无错误 |
| 根启动器 | v3.5.0已部署到正常DNF_Start.exe，三按钮/托盘/关闭偏好与装备刷新保留；精确旧版本恢复材料保留 |
| 独立服务端运行 | 仅server-only启动，当前PVF目录与SQLite初始化完成，本包网关监听/ready/run相符；检查后只停止本次拥有进程，详情server-only-receipt.json |
| 客户端实机/用户接受 | 尚未执行，本轮启动、选角、进镇、任务、战斗与重登保存完全由用户完成；以上证据不替代 |

前几轮全测修正了历史指纹/固定数量测试和缺少新配置hook的夹具；架构检查还发现真实领域耦合及公开持久字段，已通过组合根resolver和私有字段/显式setter修正，未增加泛化检查豁免。当前源码与当前readonly原生导入/消费者比较仍保留。

## 存档、二进制与恢复

正常存档Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3，local.json为driver=sqlite、sqlite_path=dfolan.sqlite3。原probe账号与角色、任务、奖励、事件、世界、仓库、货币和图鉴保留。旧PG配置local.postgres.20261011.json及其数据保留，本轮没有清库或启停用户原有PG服务。

逐表算法和迁移证据：[迁移前](sqlite-pre-canonical-digest-v1.json)、[测试后](sqlite-post-tests-digest-v1.json)、[正常部署](sqlite-canonical-deployment-digest-v1.json)。sqlite-digest-v1.py只读记录列/行排序与BLOB编码的canonical SHA，不输出私人行内容，不以数据库整体文件SHA代替内容核对。

产物摘要见[产物回读](final-artifacts.json)，合并父提交、上游包含关系与受测树对应见[合并回执](final-integration-receipt.json)。独立服务端运行后9张关键表与迁移前内容一致，42项迁移均匹配当前实际嵌入SQL internal/database/sql/sqlite/migrations/0001_initial.sql；[运行后只读比较](sqlite-final-after-runtime-digest.json)包含具体范围和算法。精确恢复使用旧源码提交、原GUI文件及各配置before；回退源码不推定撤销已提交玩家奖励。

独立服务端检查使用正常原生dfolauncher的server-only入口，约53秒完成当前PVF目录与SQLite初始化，ready/run的PID和端口相符，7001监听属于该网关。验证结束后仅停止本次拥有的网关与父进程，确认无剩余网关/7001监听；客户端动作数为0。[运行回执](server-only-receipt.json)不证明客户端登录、选角或进镇。

本任务不修改或复制DFO.exe、Script.pvf、sk.dat、dstr.dat，不重写Lua、NPK或其他既有客户端补丁。旧tmp_evdec取证材料移到legacy-module-evidence保留，未删除玩家或并行内容。

## 用户实机入口

技术部署完成后直接打开正常根DNF_Start.exe，选择原有角色进入城镇。先确认没有前置报错或退回选角，再看技能、穿戴与背包，提交一次普通任务、检查普通副本掉落，退出重登确认保存。无需候选路径、特殊flag或选库。

失败时反馈报错与发生时间；日志位于根DNF_Start.log、服务端本次runtime/roles_*会话gateway.err/events.jsonl以及日志/客户端闪退.jsonl。AI继续分析和修复，保留用户现场；不代替启动器/客户端实机操作。受影响验收沿[权威台账](../../07_未决项与验收台账.md)登记。
