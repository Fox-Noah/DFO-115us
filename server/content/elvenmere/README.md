# 艾尔文泪湖维护

现役副本100003126按活动原生COS/ACT的逐层等级生成。服务端`internal/dungeon/elvenmere.go::MonsterLevelOverride()`对该副本返回0；普通及无缝N28入口不追加固定LVL1，客户端既有N28清缓存后不再把原生17级等楼层怪物改成整场94级。普通副本和其他特殊模式仍用原有固定等级覆盖。不要通过修改全局基表、玩家技能或血条分母弥补此问题。

`design.json`是活动史诗奖励配置，`apply.py`读取当前`script/etc/localworldequipment.cos`，取全部rarity4战斗装备，包括global=false的区域专属史诗。原有测试、用途专属及退役装备不因本罐恢复普通随机资格。2026-11-02池为7467件，包含280件区域专属；每件等权、每次一件，不限制武器、等级、部位或区域。

- 商店及旧随机/预览道具10333015/10333016/10333031/10333032/10333157统一为全史诗随机罐，价格、限购和绑定保留。原105级成长操作字段随旧定向选择器退出，实际装备实例仍走正常发放及自定义词条生成。
- 赛季40/45/60/65/70层直发10333031；服务端`ElvenmereFloorSeasonReward`和COS同步维护。50/55/75/80层组合中的史诗替换为同罐，完成券、契约等保留；85层两份史诗仍为两个罐。
- 三份史诗返物道具只同步名称和被返物名称，原材料、退款金额及期限保持。
- 神器自选前缀清理由`rename_artifact_boxes.py`维护，只改注册STK的`name`，其余字节语义与奖励不改。它从原名字典及当前注册源的实际名称共同定位，避免只查旧名字典漏掉本地作者。

```powershell
python Server/server/content/elvenmere/apply.py --work 任务区/<本次任务>/rewards --apply
python Server/server/content/elvenmere/rename_artifact_boxes.py --work 任务区/<本次任务>/names --apply
```

两者输出显式paths、改前条目及范围报告；合并路径后用现役Pvf110.Cli的`sync-script <script绝对路径> --paths <清单>`打包。服务端沿`Server/server/Build-Server.ps1`正式构建后发布到正常`wireprobe-pvf.exe`，不自行启动、重启或重载验收。静态、打包、构建部署和游戏效果分别登记于[本轮记录](../../../../知识区/维护记录/艾尔文泪湖数值奖励与装备说明_20261102/调查与交付.md)。
