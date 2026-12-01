# 经典怪物读条与范围提示

2026-10-20：大头像读条统一为经典头顶细条；通用红色落点圈复用原版黄色魔法阵，不能直接表达的红色直线、扇形、实心范围层移除。没有生成新图片，没有修改NPK。

## 读条

`convert_casting.py`只改两种呈现定义：ACT的`CASTING EX`以及MOB的`ex gauge mode`。后者独立于`player screen gauge=0`，是马赛尔（审判者马塞尔，`name_1754`）此前仍显示头像条的来源。

共1185份ACT／1264块和25份MOB／105块。TIME、NEXT BEHAVIOR、施法索引、起止动作、casting time、打断和消息逻辑保留。明文源与现役PVF同时修正，避免以后重新打包恢复旧样式。`casting_changes.json`保留原呈现段、改后段和块序号；旧ACT明文曾带EX而运行包已是CASTING，不能把恢复旧明文误作正确的运行基线。

第三条路径由`convert_target_casting.py`覆盖：全局10678份带吟唱定义的ACT中，TARGET CASTING还包含6258块EX头像模式，另有screen=1/2/3和自定义圆形进度条。再改5613份ACT中的6314个TARGET CASTING及270个普通CASTING：去EX/圆形呈现元数据、SCREEN GAUGE设0、清屏幕定位与数字背景，保留TIME/CUSTOM VALUE、所有NEXT BEHAVIOR、MY CASTING GAUGE（原目标归属）、FRAME STOP、跨图/动作生命周期等控制字段。明确的玩家角色/装备目录6份保留，不据名字把它们当怪物。源修改自检包括控制字段、TRIGGER/BEHAVIOR结构及幂等性；全局怪物读条定义的EX/屏幕/圆形模式残留均为0。

## 范围提示

`restyle_warnings.py`处理已定位的通用WarningFloor资源引用，不修改伤害框、攻击数据或触发时序。`warning_assets.json`记录经npkutil定位/读帧的资源与几何；没有实际资源的旧通用别名只关闭显示，不能凭空拟合。绿色`warningfloor_line_g`与蓝绿紫等非红色提示保留。

- 素材：`sprite_common_commoneffect.NPK`中的`Common/CommonEffect/TerribleMagicCursor.img`，稳定帧0～3。原裁剪152×46、基点(20,37)、逻辑中心(96,60)。
- 圆形外环：按旧帧的裁剪宽高、中心、IMAGE POS与IMAGE RATE重新拟合；保留帧数、DELAY、INTERPOLATION、透明度与原位置/大小变化。使用LINEARDODGE加色混合，素材黑色不作为黑底显示。
- 13帧圆环族的第12帧是实心红底；7帧thin族的2/4/5/6为填充层。它们及通用直线/扇形/矩形地毯只隐藏IMAGE EX，帧时序及其他事件保留。
- 隐藏关键帧也参与变换插值，因此与相邻被替换外环使用同一坐标系。非红色相邻帧的隐藏端点保留。IMAGE RATE明确输出F32记法，避免1.0变成I32的1。
- ACT的CREATE SIMPLE WARNING有纯显示用途。移除RED/default及实测为红底的Venus、Delezie、Memory等调色板调用；BEHAVIOR个数与索引保留。共享的原生系统ANI不改，避免影响蓝绿等机制提示。
- Identitat三张白色矩形边框属于中性素材，须按ANI实际RGBA判断：关闭红色版本，保留黄色、绿色与白色版本。MahnArval的蓝色专属预警经抽帧保留。

工具接受明确的ACT/ANI路径清单，`--apply`才写源文件；不扫描加载mod，不启动游戏。源文件改完必须按显式paths清单调用正式`pvf-sync sync-script`，再通过官方`batch-json-records`逐类型回读。

## 恢复与验收

本机本轮任务目录：`知识区/归档/任务区必要原证/经典读条与范围提示及血量调整_20261020/`。定向源条目原文保存在`target_casting_before.jsonl.gz`、`neutral_rect_warning_before.jsonl.gz`、`warning_additional_before.jsonl.gz`与`warning_source_before.jsonl.gz`；整批恢复依次处理target、neutral、additional、source，最后显式打包相应条目。初批MOB呈现段另见 `知识区/归档/任务区文档原件_20261027/经典读条与范围提示及血量调整_20261020/casting_changes.json`。不保留PVF/sk.dat副本；工具以独占方式创建前值收据，后续任务不能覆盖已有恢复材料。

源/归档回读与离线检查不代表游戏通过。用户正常启动后核对马赛尔等怪物细条、落点魔法阵及无红色范围地毯的效果。局部专属美术与非红色机制提示继续使用原资源。
