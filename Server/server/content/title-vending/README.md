# 称号售货机与卡妮娜杂货店

titles.json 记录纳入的称号、身份合并、原始来源和逐项效果。pool 标记是两条获取途径共同使用的奖池。原有封装／解封及纯属性档位只占一个收藏身份，同源现役定义沿同一玩法改造。单抽消耗1枚黑钻硬币，十一连消耗10枚。每个稀有称号的抽取权重为2，每个神器称号为1，自选礼盒包含两档。当前抽奖与自选各174个身份，142个稀有和32个神器。黑钻硬币沿用50021739，普通世界掉落每个符合原生掉落条件的怪物1%，卡妮娜的自选礼盒消耗300个称号碎片。

## 生成与打包

在游戏根目录的制作环境执行以下命令。每批实际写入使用新的任务工作目录保存精确前值。

```powershell
python -X utf8 Server/server/content/title-vending/apply.py --titles-only --apply --work <本轮任务工作目录>
```

只修改称号及两份奖池时使用 --titles-only。修改硬币、药品或杂货店时移除此参数。按该目录生成的 paths.txt 显式同步 script/ 到现役 Script.pvf。DSTR 文本另由 [客户端补丁](../../../../补丁合集/title-vending/README.md) 维护。服务端的正式构建部署入口为 Server/server/Build-Server.ps1 -UpdatePVFDefault。现役网关读取 PVF 里的 VM 和 STK，核对两者奖池完全相同。

名望表统一到基础称号档。称号名、原始外观与交易定义按逐项身份映射维护。基础静态词条和原有礼包通用增益已由逐项设计替换。带条件的附加伤害按覆盖和属性换算定价，恢复兼顾单次收益与冷却。少数称号沿用装备词条的资源交换机制，触发时分别扣除和恢复对应资源。普通及白金保留可区分的称号身份，技能档位版本收束后按统一的新玩法显示，不沿用旧等级增伤含义。

[称号汉化术语表](术语表.md) · [实施和验收记录](../../../../知识区/维护记录/称号售货机与卡妮娜_20261104/实施与交付.md)

卡妮娜的四档 HP、MP 百分比恢复药剂由[城镇补给](../town-supplies/README.md)维护。称号模块重新生成卡妮娜货架时共用这份药剂清单。

## 称号分解与碎片（2026-11-06）

正式材料为199990120（stackable/titlevending/title_fragment.stk），账号绑定、材料栏、每组上限10000，复用material.img/316金色星形图标。它不属于固定槽位的账号灵魂仓库，不出售、不加入世界掉落。自选礼盒199990119的[need material]独立改为300碎片；VM仍为硬币50021739、单抽1枚，网关多抽10枚发11件，174项奖池与顺序保持。

仅改本轮材料和费用时执行：

```powershell
python -X utf8 Server/server/content/title-vending/apply.py --recycling-only --apply --work <任务目录>
python -X utf8 Server/server/content/title-vending/generate_recycling_catalog.py
```

前一命令只维护材料、stackable注册、自选费用与硬币说明四个路径；完整生成及--titles-only同样采用新碎片费用，不会恢复旧硬币价。后一命令从现役注册和EQU生成补丁合集/title-recycling/title_catalog.h，覆盖4023称号。新增称号须重新生成白名单并构建DNFUI。

产物归inventory/title_recycling.go，按原生rarity均匀随机：0/1为1～2，2为1～3，3/5为2～4，4/6为3～5，7/8为4～5。只发称号碎片，普通装备分解产物不变。Bag.Disjoint仍校验空间、定义和材料容量，整批失败不提交；含称号的批次以inventory.title_disjoint_seq区分同槽同模板的后续操作，扣称号、发碎片及序号在同一事务落库。

客户端消费者和构建在[title-recycling](../../../../补丁合集/title-recycling/README.md)；本批分层交付与实机边界见[实施记录](../../../../知识区/维护记录/称号分解与转职配置_20261106/调查与实施.md)。
