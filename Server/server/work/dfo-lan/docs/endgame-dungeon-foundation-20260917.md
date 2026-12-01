# 终局副本（征讨/军团/攻坚战）接入基础盘点 — 2026-09-17/18

> 任务来源：用户提出"终局玩法拓展"，两段指令：①"无限制进入是否可行+打通基础"（已证可行）；
> ②2026-09-17 深夜裁定"征讨全开（含旧系）、征讨 10 次/周、军团 3 次/周，掉落倍率先探查"。
> 本文是 115US 模拟端的终局副本支撑现状与改动面盘点；客户端 EXE 侧结论见
> `docs/protocol/weekly-entry-reverse-20260917.md`。通用 PVF 知识沉淀于
> `通用知识区\PVF\PVF文件百科\dungeon-entry-count-incount.zh-CN.md` 与
> `itemdropinfo-drop-tables.zh-CN.md`。

## 1. 内容面（PVF 已证事实）

- 110~115 终局副本定义在 `Contents/2022..2026/**`（非 `Dungeon/` 旧树）：
  攻坚=`BakalRaid`(2022)/`AsrahanRaid`(2024)/`ArtificialGodRaid`(2025)/`Delezie_of_Plague`(2025)/`LabyrinthOfParadox`(2026)；
  军团=`Venus`(venus legion)；征讨(每周)=`DreamyWhiteCloudValley`(白云溪谷)/`DreamySolidaris`(索利达里斯)/`the_final_trial`(最后的试炼)等。
- `.dgn` 分类标签 `[dungeon type]`（字符串）：asrahan/bakal/nabel/delezie raid/venus legion/dreamy white cloud valley/dreamy solidaris/labyrinth of paradox/the_final_trial…
- 攻坚注册表 `etc/raid/raid.lst`：Anton0…Bakal8、Asrahan11、ArtificialGod12、InaeDuskWar13。
- 205 个终局 .dgn 普查：**无入场次数、无门票**；178/205 `[no fatigue]`、172/205 `[enter without fatigue]`；
  通用门=`[minimum required level]`（白云溪谷 115、阿斯拉罕攻坚 100/basis 140）+ `[quest connection]`（剧情本）。
- 115 城镇/世界图在 `list/town.lst`、`list/worldmap.lst`：ChestTown(中天)、Asrahan 系、Mu_Shelter 等。

## 2. 限制面（PVF 声明 + 服务端执行）

- 总表 `etc/dungeonetc/dungeonincountinfo.etc`：角色级周次行（`n 个ID + a b c d`，c=每周上限，-1=无周上限；
  白云溪谷 100003312=周1）、账号级表、进图互扣表、通关扣次表、登录下发清单、单排分组、周二重置。
- 攻坚 .etc：Asrahan `[WEEKLY CLEAR COUNT] 1`；ArtificialGod `[DUNGEON INCOUNT INFO INDEX] 1 100004097`。
- **执行完全在官方服务端**；自建模拟端的限制=我们自己写多少。当前模拟端**没有任何次数执行代码**——
  目录进了就能进图，天然"无限制"。

## 3. 模拟端现状与缺口（按进图链路）

进图链路：频道(town) → 城镇门区 `[dungeon gate]` → 客户端 SELECT(副本ID) → `dungeon.Select` 校验 → 会话。

已有：
- `cmd/dungeonimport` → `internal/catalog/dungeons.go`：按 ID 从 `list/dungeon.lst`+`list/map.lst` 导入 .dgn；
  解析 `[minimum required level]`/`[basis level]`/`[no fatigue]`/`[maze info]`（rooms/quest connection，不认识进 Pending）。
  **注意 `-source` 必须给内层 PVF `runtime/pvf_source/Script.inner.pvf`；给在役外层 Script.pvf 会报 unsupported archive format。**
- `internal/dungeon/session.go Select`：目录在册 + 等级门 + 任务门 + 疲劳门（NoFatigue 豁免）；**无次数概念**。
- 在役目录 `configs/dungeons.generated.json` 仅 2 个教学副本；`dungeons.next28.json` 11 个 act1 低级图。
- **冒烟已过（2026-09-18 00:43）**：`go run ./cmd/dungeonimport -source runtime/pvf_source/Script.inner.pvf
  -ids 100003312,100004134 -output …/pvfut-out/endgame-import-smoke.json` → dungeons=2 maps=10，
  两者 1 迷宫、0 Pending、NoFatigue=true（白云溪谷 min110/basis140，寂灭圣所 min115/basis145）。
  临时产物在 `../pvfut-out/endgame-import-smoke.json`，未动在役配置。

客户端侧（EXE 静态任结论，详见 docs/protocol/weekly-entry-reverse-20260917.md）：
- **入场次数零本地拦截**：周次数 UI 纯服务端下发（NOTI 706 WEEKLY_DUNGEON_INFO/707/708、1334、1943），
  键缺失只显示 0/0，无拒绝分支；进图最终以服务端 NOTI 5（DUNGEON_PERMISSION）为准。
- 频道类型：22/28/33 有自动资格；「征讨(每周)=22」可定（工作假设级）——**现有 type 22 频道即征讨类**。
- `[dungeon type]` 各取值在客户端解析器有哈希注册点（含 dreamy white cloud valley/solidaris/venus legion 等）；
  负发现：`the_final_trial` 无注册，客户端不匹配该值（涉及"最后的试炼"时须改类型值或走别名）。

缺口（终局副本按依赖序）：
1. **副本目录未导入**：`dungeons.generated.json` 仅 2 个教学副本。终局副本全部可由现有
   `cmd/dungeonimport -ids …` 导入（冒烟已过，见上）；`list/dungeon_indexhash.etc`（ID→哈希，9,432 条）
   为并行客户端索引，非导入前置。多迷宫攻坚 .dgn 解析器容忍但选路/搬房未实测（征讨本为单迷宫，不受影响）。
2. **115 城镇已就绪、运行时可达性未测**：`world.generated.json` 已含 175 城镇、694 区、
   280 个 `[dungeon gate]`（中天待机室=80/1、月湖=215/2、阿斯拉罕攻坚=184/1、Seon 活动镇门=188/0）。
   缺的是"角色实际走到这些城镇"的运行时链（切城/传送）实测。
3. **频道**：EXE 任结论「征讨(每周)=22」= 现有 type 22 频道已具资格（工作假设级）；
   若要独立征讨频道/特殊频道分类，再按 0x144474E30 的类型分派补映射。
4. **组队**：`Select` 现仅单排（party=65535）；攻坚 `[RAID MEMBER MAX] 12` 等纯展示，不影响单刷。
5. **次数下发（可选）**：若将来想让每周信息窗显示次数，服务端补 NOTI 706-708；
   无限制目标下不需要（0/0 显示不影响进入）。

## 4. "无限制进入"结论（已可定）

- **可行，且模拟端天然无限制**：官方的次数限制=PVF 声明 + 官方服务端执行；本模拟端没有次数执行层，
  客户端也无本地拦截（EXE 实锚），副本一旦在册即可反复进入，疲劳亦豁免（.dgn 自带 `[no fatigue]`）。
- PVF **不需要改**；若还想让"每周信息窗"不显示 0/0 而是显示富余次数，才需要服务端补 NOTI 706-708（可选件）。
- 真正的工作量在"可进入"本身：目录导入（冒烟已过）→ 城镇可达 → 单排进图实测。

## 5. 建议实施序

1. 批量导入征讨组 ID 到新目录文件（白云溪谷 100003312、寂灭圣所 100004134、月湖系、索利达里斯系等，
   以 incount 总表 ID 清单为准）→ 在役加载。
2. 运行时把角色置于对应城镇门区 → SELECT → 进图清怪（第一目标：白云溪谷单刷通关）。
3. 军团/攻坚跟进（多迷宫/机制房实测，组队另立项）。
4. 可选打磨：NOTI 706-708 次数下发、独立征讨频道、战斗数值随难度对标线复核。

## 6. batch40 落地记录（2026-09-18 夜班，commit fdeb28b）

**用户裁定 → 执行口径**：征讨全开含旧系（12 个入口全导入）；征讨 10 次/周；军团 3 次/周；
PVF 声明面不改（显示面维持官方基准值，进图执行按本表）。

- 副本池定案（`configs/endgame-entry.current40.json`，gates=城镇进图扣次 ID）：
  - 征讨 10 次/周：100003312 白云溪谷、100003318 索利达里斯、100003694 the borderline、
    100003689 pre asrahan、100003899 scriptorium、100004134 寂灭圣所、100004131 azure main、
    100004137 月湖、100004520+100004521 梦魇（官方共享组沿用）、100005013 龟甲图书馆、100003630 背教者城。
  - 军团 3 次/周：100003921 venus 入口 phase（2-4 phase+reward 随局推进不扣次）。
  - 重置锚：周二 06:00（Asia/Seoul，表值 `[reset info] 1 2` 口径；改 JSON 即可换）。
- 实现：`internal/character/endgame.go`（EndgameService：池解析/周锚/校验）+
  `internal/storage/endgame.go`（`character_endgame_entries(character_id,pool,week,used)`，
  INSERT..ON CONFLICT 原子翻转+扣次，超限=`ErrEndgameExhausted`）+
  `cmd/wireprobe`：`-endgame-entry-rules` 旗标、worldSession.endgame、selectDungeon 疲劳门后扣次。
  未登记 ID=不扣次（普通/教学/攻坚不受影响）。
- 目录：`configs/dungeons.next40.json` = next28 全量 + 终局 17 件（28 副本/246 图/零冲突，
  由 `dungeonimport -source runtime/pvf_source/Script.inner.pvf` 导入后 python 合并）。
- 接线：`launch_local.py` tag→`_next40`；`channel_probe.py` candidate40 分支（换目录+挂 endgame 规则）；
  `launcher.local.json` server_binary→`bin/wireprobe-dungeon40.exe`（Build-Server.ps1 全测试后构建）。
  回滚：server_binary 退回 dungeon39 + tag 退回 _next37（二进制均保留）。
- 验收状态：go test ./... 全绿；语法级+导入级验证完成；**实机 E2E（选道→中天/月湖门区→SELECT→
  进图→10/3 次数核验）待用户启动客户端后进行**（主客户端调用须用户同意）。
- 并行事故记录：商店域并行批 355a728 提交时把本批在飞的 main.go 一并带入（跨域 add 撞车），
  本提交 fdeb28b 补齐其引用实现，HEAD 自此可编译。后续批次提交前先 `git status` 核对暂存面。

## 7. 掉落面探查结论（用户问："掉落倍率能改吗"）

**能改，两层**：
1. 配置旋钮（现成）：`configs/drop.current36.json` 的 `difficulty_bonus`（5 难度档，乘掉落概率与金币），
   改 JSON 即生效，无需代码。
2. 代码层：`internal/loot/rules.go Roll()` 可加全局倍率字段（结构校验在 LoadRules）。

**但有两道硬边界（接终局掉落前的必做项）**：
- 模拟端掉落=90CN 参考兼容模型，非官方数值复刻；装备池内均匀选择（官方字典权重未恢复）。
- 源表导入面只到低等级段（`MaximumGrade=20`；roll 检查 `level+3 > MaximumGrade` 直接报错）→
  **110+ 级终局怪当前 roll 必失败=不掉落**。必做：扩 `cmd/lootimport` 导入高段
  `etc/itemdropinfo_monseter.etc` 行 + 复核装备品级轴 110+ 池（equipment.current37 目录）。
- 官方团本/征讨"奖励面"（翻牌/竞价/进度奖励：raid .etc、weeklybidding.etc）是独立管线，另行立项。
