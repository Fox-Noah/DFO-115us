# 登录 → 选角 → 进镇只读诊断（2026-10-11）

对象：`new-base/server/work/dfo-lan` 当前源码、用户会话 `runtime/roles_persist_select_actor_town_world_live_detail_dungeon_manual_20261011_202437_340475_next37`、该会话指定 SQLite。未运行/关闭客户端或服务，未修改代码或存档。SQLite 查询使用 `sqlite3 -readonly`。

## 已证故障 1：首次直连地址与监听地址不一致

- `ready.json` / `gateway.out`：游戏网关为 `127.0.0.2:53636`。
- `launch/channel_probe_newbase.py`：命令带 `-game-listen 127.0.0.2:0`，客户端 payload 却写 `13?127.0.0.1?{port}?probe?...`。
- 用户 `client_trace.txt:316-320`：12:27:10 尝试 `127.0.0.1:53636`，12:27:12 connect 错误 `0x274D`（WSAECONNREFUSED）。随后 12:27:20 用户频道流程转向 7001，才发生成功登录。
- 上游正式 `internal/launcher/clientrun.go:94-109`：next35/36/37 标签先降到 next34，默认 payload 是 `3?127.0.0.1?7001?...`。任务 Python 只复制部分命令面，漏掉正式入口选择。

实施建议：使用上游正式 launcher 的完整会话/入口选择，保留 7001 频道目录入口；若明确使用 13 直连，则 host 与 port 必须同取实际 advertised endpoint。修复不是把 127.0.0.1/127.0.0.2 任一处孤立替换。

## 已证故障 2：导入的金库身份为空，SELECT 在任何入场包前中断

- `events.jsonl:67`：CMD4 checksum_ok=true，plain 为槽位0加12字节零；`:68` 已恢复角色2的教程状态；`:71` 记录 `vault_entry_rejected` / `vault requires configuration migration`。
- SQLite 当前角色：id=2 / account=1 / wire_id=1 / 米蕾薇儿，角色 config_version 长64。
- SQLite `character_vaults`：角色2、slots=8、config_version 空串、items=[]；`character_secondary_vaults`：角色2、slots=24、config_version 空串、items=[]。
- `configs/pvf-vault-policy.json` 身份为 `fda6c33f2a155124a4262f3e7cd6f7a18d4e2191e5f147aec5754716afe5aa7c`；8和24均在合法档位中。
- `internal/workflow/vault.go:23-32`：LoadVault 后比较 v.ConfigVersion 与 Rules.SourceSHA256，并检查容量；当前失败由空身份引起。
- `internal/database/vault.go:57-82`：Ensure 仅建缺行，已存在行的空身份不更新。
- `internal/database/pgimport.go:257-266`：旧 PostgreSQL 缺失 config_version/source_version 时统一填空串，注释假设启动 MigrateSaveIdentity 会归一。`internal/database/source_rebaseline.go:39-42` 明确排除两金库表；因此角色等六类身份归一不能修这两行。
- `cmd/wireprobe/client_entry.go:285-301`：两个人金库恢复发生在入场序列构造前，失败即 dispatchHandled，无 SELECT 成功帧与城镇帧。当前用户会话未到 NOTI2827 或 actor_appearance_ready，不能归因于它们的帧序。

实施建议：迁移器按业务域处理缺失身份，金库按实际容量/物品结构验证后使用金库契约身份；对已经导入的活动SQLite提供同样的平滑迁移，保留容量、物品和角色进度，不重建存档。该身份独立于PVF归档hash；不要把当前脚本变化重新变成来源版本资格门。现有导入器不能仅因为1359行入库成功就判定存档契约完整。

## 登录、密钥与帧序判断

- 当前已发生 CMD1554/1/8/4 checksum_ok=true，客户端 CMD1554/1 Result:Ok，服务端发角色列表480B并正确选中角色2；不存在本会话密钥/解密失败证据。
- 当前 `responses.json` 实际含1554和1。Python注释说“不映射1”与代码不符；不要依注释删除CMD1。
- `cmd/wireprobe/client_dispatch.go:137-188`：固定CMD1模板发送后设 bootstrapped=true，初始化server time并发频道身份；CMD8/选角依赖这个状态。
- 上游启动响应构造优先 `cmd/wireprobe/testdata/login-normal22.bin`，任务Python优先 `configs/login-normal22.bin`。当前登录成功，不能仅据路径不同声称模板错误；整合应统一由正式构造器选择。
- `cmd/wireprobe/entry_flow.go:526-541` 已保持 actor_appearance_ready → 342 → 21 → 2310 → 2827 尾序。当前拒绝发生前，无证据要求改此序或改roles option block。
- `gateway.out`实际调用的是 `Server/server/work/dfo-lan/bin/wireprobe-pvf.exe`，由继承的DFO_SERVER_BINARY覆盖候选默认路径。路径本身不能证明二进制源码版本，但整合必须消除入口/源码/部署物身份的歧义。
- trace 还存在部分资源Image错误，发生于网络连接前后；当前未建立它们与用户报错弹窗的对象关系，不能作为已证进镇根因。初始连接拒绝与选角金库拒绝已有直接证据。

## 必要局部验证（交主控）

1. 对正式launcher仅构造/读取计划，确认next37默认入口、真实监听与advertise、账号、storage、binary均出自当前统一配置；不启动客户端。
2. 导入迁移夹具覆盖：缺失vault身份；已有合法非空items与已购容量；两容器；重复迁移幂等。验证数据与容量完全保留，只补正确契约。
3. 用临时存储与真实VaultService.BootstrapSpace检查迁移前拒绝、迁移后合法payload；接现有SELECT局部接口检查已迁移角色能够生成成功帧与城镇入场序列。无需制作客户端probe。
4. 技术部署之后由用户从正常DNF_Start入口验收：首次不再连接拒绝、原角色列表保留、选择米蕾薇儿可进入城镇。实机效果尚未验收。

## 授权实施：金库兼容恢复

主控后续授权实现金库兼容。`VaultService.BootstrapSpace` 已调用 `Store.LoadVaultWithRules`：在一个事务内按账号归属读取金库、校验现役容量及扩展物品结构，再只更新旧/空 `config_version`。已购容量、物品原始JSON、角色state与通用SaveIdentity不改变；无法通过现役slots/items校验的行回滚，不改身份。转移/购买事务已有同版本比较保留，入场归一后继续使用同一金库契约。

新增SQLite规范查询与内部类型/适配接口；定向夹具覆盖两容器、空及任意旧身份、非空物品和容量264、重复加载、非法容量/重复槽/越界/零数量/未知字段、账号拥有关系和归一后的事务版本比较。旧reward_vault_identity测试已依最新目标更新为旧身份恢复成功且保留物品容量。

依赖收齐后定向测试已通过：`TestLoadVaultWithRules*`、`TestGrantVaultSlots*`、`TestSQLiteGeneratedSignatureParity`（database 1.841s），以及网关真实workflow恢复的 `TestVaultCapacityRowMustCarryTheVaultRulesIdentity`（1.383s）。`go vet`三包首次执行遇到并行quest模块正在落盘导致的重复声明/缺类型/缺import；第二次已越过该问题，当前被并行 `internal/character/normal_combat_experience.go` 的未齐 `ClearGain` 定义阻断。统一vet交主控在整合齐后执行。未修改pgimport.go、未手工更新生产SQLite、未部署或提交。
