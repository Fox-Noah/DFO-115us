# APC原生算例输入

只读现役注册MAP、AIC及武器EQU；未修改源或运行文件。下面提供明确输入，不把这些参数直接算成最终HP或伤害。完整minimum-info、41格比例向量、37格加值向量、MAP原块与装备字段见`APC代表输入.json`。

## 真实敌方注册

| AIC ID／名字 | AIC当前等级 | 注册MAP ID与文件 | 原MAP属性 | 服务端当前转换 |
|---|---:|---|---|---|
|100002 虫之狄桑（ordinary克隆）|16|36213，`map/groznyoutside/grozny10.map`|`[monster] [normal]`，尾值5／0|Team100，Rank5，wire Level0，由AIC取级|
|100001 爆炎里格哈文（ordinary克隆）|19|58895，`map/whiteland/whiteland5.map`|`[monster] [normal]`，尾值5／0|同上|
|408 疾行者霍利奥（未克隆普通APC）|18|15988，`map/aganzo/15988(2,2)apc.map`|`[monster] [normal]`，尾值5／0|同上|
|2002 虫之狄桑（真实主线专用AIC）|16|76217，`map/cataclysm/northmyre/01_grozny/1_nearforest/3333_76217.map`|`[monster] [boss]`，尾值0／0|Team100，Rank8，wire Level0，由AIC取级|

地图与AIC ID均已核`list/map.lst`、`list/aicharacter.lst`实际登记。`appendFixedAPCs`在`Server/server/work/dfo-lan/internal/dungeon/session.go`明确把`[monster]`转成Team100、normal→Rank5、boss→Rank8；尾值5／0不是Team5。此段是当前生产代码的静态结果，没有发包／客户端实测。

对应AIC路径：

- `aicharacter/swordman/desyan/desyan_ordinary_lv16_100002.aic`
- `aicharacter/swordman/ingelheim/ingelheim_ordinary_lv19_100001.aic`
- `aicharacter/swordman/rio/rio.aic`
- `aicharacter/cataclysm/northmyre/desyan/2002_desyan_quest.aic`

## HP与输出系数原值

| AIC ID | character status rate首格（HP上限比例） | 第2格（MP） | additional character status首格 | attack damage rate | add equipment status from level |
|---|---:|---:|---:|---:|---:|
|100002|12|10|0|0.08|1|
|100001|10|10|0|0.038|1|
|408|18|10|0|0.04|1|
|2002|60|10|0|0.15|1|

这些AIC的additional-status前16格全为0；HP基础不能只用此0推成零HP，还要经职业基础、装备与原生缩放。HP比例首格语义在本地`11365_人偶基础属性比例解析.docx`有字段说明，与当前待核原生入口相互印证；没有把民间资料直接当当前倍率执行结果。

## 武器原始字段

AIC equipment第一组三元组如下，三个值原样列出，不猜后两格的品质／强化最终换算。三把武器最低等级均为1、`level linear ability`区间均为1～100。下面四元组属于该LLA块的原生插值输入，不能当成四个同时相加的攻击值。

| AIC ID | 武器三元组 | 武器ID／名称 | equipment physical attack | equipment magical attack | 额外平加 |
|---|---|---|---|---|---|
|100002／2002|27999／2／0|27999 傀儡之棒|未配置|未配置|物攻／魔攻／独立均未配置|
|100001|27988／1／0|27988 传承 : 冥火精灵之龙骨棒|85／82／1063／1023|73／71／918／882|add physical attack 18；add separate attack 1／1|
|408|27672／1／5|27672 影虎刀|78／78／980／980|86／86／1081／1081|add magical attack 1|

EQU路径：

- `equipment/character/swordman/weapon/club/club_dummy.equ`
- `equipment/character/swordman/weapon/club/lgcy_skullcrs_efreet.equ`
- `equipment/character/swordman/weapon/katana/n_kageto.equ`

傀儡之棒的LLA块只有grade1～100，没有物魔攻击或独立攻击字段。**这不能单独证明该APC最终无攻击**：四个AIC都有`add equipment status from level=1`，且狄桑有召唤／技能攻击；应由原生属性组装确认该开关与HP／攻击系数怎样应用。低attack-damage原值也是待解释输入，未据此直接改成1。

## 交接边界

本记录用于原生公式算例与修改前对照。未启动客户端，未调整AIC／装备，没有将模板最低等级当成APC当前等级，也没有把纯脚本参数推定为实机最终数值。主控应将原生公式、装备插值和本记录的输入组合后判断是否及如何修正。
