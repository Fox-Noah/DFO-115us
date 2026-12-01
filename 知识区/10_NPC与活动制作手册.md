# NPC与活动修改、制作入口

本手册用于调整当前115US的城镇NPC和运营活动。活动是否开放归正式启动配置，内容和奖励归当前PVF，服务端负责状态、协议与奖励事务。NPC要区分自身定义、具体摆放和任务可见性，按实际出现位置修改。

## 四个活动的开关

编辑[正常服务配置](../Server/server/work/dfo-lan/configs/pvf-default.json)已有的`environment`对象。值必须是JSON字符串`"0"`或`"1"`；`"0"`关闭，`"1"`开启。正常启动器会读取该配置，配置值覆盖从启动器环境继承的同名变量。

| 活动 | 正式开关 | 对应活动行 | 本轮配置 |
|---|---|---|---|
| BOOST UP直升、训练与后续挑战 | `DFO_BOOSTUP_EVENT` | 662、665、10017、10018 | `"0"` |
| 7天签到 | `DFO_EVENT_INFO_ATTENDANCE` | 331 | `"0"` |
| Honey Time在线奖励 | `DFO_EVENT_INFO_HONEYTIME` | 313 | `"0"` |
| 阿拉德战令 | `DFO_EVENT_INFO_ARADPASS` | 516、10005 | `"0"` |

`DFO_EVENT_INFO_ACTIVITY="0"`是签到、在线奖励、战令三个运营模块的总开关，其关闭优先于各自开关；BOOST UP沿用独立开关。正常配置采用上表四个明确开关，便于以后分别开放。未声明开关时保持既有默认开启行为；这不表示缺少PVF内容时会凭空生成活动。

改值后需要重新启动本包服务，新的客户端会话才会读取完整配置。修改PVF后也需由用户退出并重新启动正常游戏。AI不启停现有用户游戏或启动器；客户端实机验收归用户。

关闭会同时去掉活动入口和服务端运行目录绑定。签到不再推送NOTI1379；在线奖励不再恢复、累计或推送NOTI1294；战令不再自动发票、激活、换日或推送NOTI2209/2210；BOOST UP不再装配直升、训练、挑战及其配套入口。已领取的物品、邮件、角色和活动存档保留，重新开启后仍由当前活动内容及存档决定可用状态。

## 活动内容与消费链

客户端的NOTI108活动信息是整表替换。选择角色和进城必须使用同一份完整快照，保留军团、攻坚战等原有频道开放行，并追加本次实际开放的活动；不能先发频道行、再发一张只含新活动的表。

| 职责 | 当前源码入口 |
|---|---|
| 正式键和值校验、启动环境 | [profile.go](../Server/server/work/dfo-lan/internal/launcher/profile.go)、[env.go](../Server/server/work/dfo-lan/internal/launcher/env.go)；旧Python读取器同步于[repair_profile.py](../Server/server/work/dfo-lan/scripts/repair_profile.py) |
| 三个运营模块的开关和运行目录投影 | [event_info_policy.go](../Server/server/work/dfo-lan/cmd/wireprobe/event_info_policy.go) |
| 完整NOTI108快照及BOOST UP配套行 | [event_info_variant.go](../Server/server/work/dfo-lan/cmd/wireprobe/event_info_variant.go)、[bootstrap.go](../Server/server/work/dfo-lan/cmd/wireprobe/bootstrap.go) |
| 选角和进镇实际发包 | [boostup_flow.go](../Server/server/work/dfo-lan/cmd/wireprobe/boostup_flow.go)、[client_entry.go](../Server/server/work/dfo-lan/cmd/wireprobe/client_entry.go)、[entry_flow.go](../Server/server/work/dfo-lan/cmd/wireprobe/entry_flow.go)；进镇使用`ChannelEventInfo`携带的运行快照，不重新读取包级旧表 |
| 签到官方记录、在线奖励和战令构造记录 | [event_info_activity.go](../Server/server/work/dfo-lan/cmd/wireprobe/event_info_activity.go)、[event_info_activity_constructed.go](../Server/server/work/dfo-lan/cmd/wireprobe/event_info_activity_constructed.go) |
| 登录恢复与会话运行目录 | [client_entry.go](../Server/server/work/dfo-lan/cmd/wireprobe/client_entry.go)、[client_connection.go](../Server/server/work/dfo-lan/cmd/wireprobe/client_connection.go) |
| 内容导入 | [gamedata目录](../Server/server/work/dfo-lan/internal/gamedata/catalogs.go)，活动相关`catalogs_attendance.go`、`catalogs_honeytime.go`、`catalogs_aradpass.go`、`catalogs_boostup.go` |

当前PVF中，签到入口来自`list/event.lst`的331索引，在线奖励来自同索引的313；解析器按当前索引读取路径。BOOST UP来源由`catalogs_boostup.go`读取，战令由`catalogs_aradpass.go`读取季节与奖励定义。使用[PVF操作技能](../.agents/skills/dnf-pvf-operations/SKILL.md)查找、定向读取和注入当前条目，不用旧目录快照或旧摘要拒绝本地内容。

`gatewayRuntime.boostEventInfo`虽然沿用历史名称，实际保存的是频道和活动的完整快照。选角发送它，进镇由`plan.ChannelEventInfo`传给真实announce消费者；只有没有传入运行快照时才用诊断默认表。新增活动后应检查实际发包消费者，不能仅检查表构造函数或一个未被读取的字段。

修改既有活动的奖励、容量或任务时，先看对应解析器已经消费的字段，再编辑当前PVF条目。当前自动适配包含在线奖励窗口和容量、签到当前天数；签到稀疏天号、HoneyTime替换奖励组等尚未接入的机制，需补齐解析和真实消费。签到及战令公告仍有已有编码字段，不能把修改任意PVF字段称为客户端全部自动适配。

制作新活动时，按以下实际职责补齐：

1. 在PVF中定义活动及其索引、物品和界面引用，先确定客户端现有机制如何识别活动号与动作。
2. 在`gamedata`导入当前内容，由对应模块拥有进度和持久状态。已有活动号与领奖接口不能作为任意新玩法的自动实现。
3. 若需要独立开放开关，增加正式profile白名单，并让完整NOTI108、运行目录绑定、登录恢复、计时、激活和领奖共用该策略。增加官方记录时，同时维护`eventInfoActivityIDs`、记录字节与逐项过滤；当前官方片段只有签到331，不能把它当作通用的多活动注册器。
4. 奖励通过现有`database/workflow`事务及持久收据提交，再构造客户端增量通知。客户端请求不能替代拥有状态、材料或领取次数。
5. 源码修改使用[正式构建入口](../Server/server/Build-Server.ps1)部署网关及原生启动组件；活动效果由用户在正常游戏中验收。

## 城镇NPC

西海岸对应Town40。用户截图位于Area3南侧通道，实际希曼为NPC400001047，定义`npc/chn_miniminikingdom_himanstella_harbor.npc`，使用`Animation/GContents/20190924_MiniKingdom/Normal_HimanStela.ani`；现役NPK首帧与截图一致。普通`westcoast_d.map`与风暴`westcoast_d_storm.map`分别直接放置它于`(643,240,0)`和`(535,250,0)`。同名周年NPC100002929是另一个对象；此前在其`[hide at town]`追加40不能解决本截图，用户已确认重启后实体仍存在。

用户最终要求保留活动内容，使用统一关闭入口。本轮只在`etc/hiddennpc.etc`的`[hidden npc]`追加小小王国整组10个NPC：400001033/34/35/36/47/46/45/44/43/42，覆盖希曼、船员、商人和前后阶段。没有删除地图或NPC，也没有修改活动时间、奖励与任务。该表控制NPC可见性，不能把它说成活动计时、奖励执行和所有玩法的总开关；实体、交互及地图图标等待用户实机。

小小王国活动定义是`event/190924_minimini_kingdom/minimini_kingdom.evt`，现役活动列表未注册此路径，自身没有独立enabled字段；相关NPC定义也未绑定活动显示ID。保留原内容时先查已有活动总控与实际消费，再选择可表达目标的统一策略。本次删除MAP记录的候选已撤销且未部署；正式单条控制表注入与回读见关闭与交付（该归档已于历史整理中清理），恢复使用该任务`close-source-before/etc/hiddennpc.etc`重新注入。

`[hide at town]`的原生字段结论继续有效，具体地址见[城镇隐藏规则](../通用知识区/115US-EXE/默认活动NPC的城镇隐藏规则.md)，但不能由同名或外观近似认定运行ID。通用创建器已证还支持`[upgrade]`模板替换；同名NPC100002960默认隐藏并受活动3138控制，本次保持未改。

通用城镇摆放和配对地图语法见[赛利亚房间配置与NPC摆放](../通用知识区/115US-EXE/赛利亚房间配置与NPC摆放.md)，当前NPC投影职责见[placement.go](../Server/server/work/dfo-lan/internal/npcpresence/placement.go)、[map.go](../Server/server/work/dfo-lan/internal/npcpresence/map.go)。

NPC自身的名字、动画和商店定义不等于场景摆放。定点移除要沿城镇区域的MAP、`[import]`、阶段地图、事件追加和世界地图图标找到实际引用，保存目标条目前值，删掉对应摆放或追加记录。不要因同名或数字一致删除全局NPC定义、所有地区引用或商店。

MAP的`[NPC]`语法按完整记录解析：ID、可选条件、方向、X/Y/Z，不按文本行删除；同一行可能同时含上一条Z与下一条ID。每个地图解析器的多个`[NPC]`段存在后段覆盖行为，导入脚本分别解析；需要核对实际配对`(r)`/`(f)`容器及阶段消费者。

制作NPC时，以职责相近的现役NPC为语法参照，分配实际索引中未占用的ID，补齐`list/npc.lst`的路径、名称/动画/交互区域和`[role]`，再在实际消费的MAP加入完整摆放记录。小地图图标需要在相应`.rgn → .mm`链单独配置；坐标分别按场景和图标的消费者确定，不从截图像素抄地图坐标。商店、任务和对话还需确认当前服务端能识别NPCID、role及相应内容；未实现接口需补齐消费者，添加一份NPC脚本不代表业务自动实现。

搜索要覆盖实际文件类型：官方CLI的`type1`只搜相应二进制脚本；原生UTF16的`.cos`/`.mm`需用`all`并声明`PVF_TEXT_ENCODING=utf-16le`。有限编辑条目使用`batch-decompile-script`导出write兼容文本，`batch-json-records`读取typed cells用于前后比较。不要把只供浏览的反编译显示文本直接当成可写输入。

PVF修改只由现役CLI完成，保存定向条目前值与清单，注入并回读现役`Script.pvf`。禁止整包或一级根全量导出，不制造或留存PVF、sk.dat副本。

## 本轮交付与验收

四个活动配置和服务端消费链的此前构建部署证据继续保留；它们不代替小小王国NPC的本轮修改。小小王国统一NPC隐藏表已单条注入正常PVF，现役回读与未改范围检查通过，地图及活动内容保留。没有启动游戏客户端，全部临时PVF/sk.dat均已清除，存档及已发奖励保留。

四活动技术记录归原任务（该归档已于历史整理中清理），小小王国后续归统一关闭记录（该归档已于历史整理中清理），游戏表现归[验收台账](07_未决项与验收台账.md)。用户从正常`DNF_Start.exe`启动后确认西海岸希曼、小小王国其他NPC及入口、地图图标；四个独立活动入口和在线奖励控件沿原验收项确认。以上游戏效果均待用户，不以回读代替。
