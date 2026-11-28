# 支线动态等级与地区罐奖励

`design.json`维护用户的分类、两个原始等级分档与三个罐子身份；`apply.py`只处理`script/list/quest.lst`已注册的side和common普通支线。现役common普通一次性任务的实际PVF标签为`[common unique]`，没有另造`[common]`身份。每日、重复、主线及其它任务分类不并入。

当前作者输出290项动态支线（side 208、common unique 82）。接取最低等级、前置、职业和已有完成状态保留，旧最高等级统一放宽至10000，避免原68～99等区间在满级失效；原生`[ignore quest level 4 exp]`设为1。实际奖励经验／金币由服务端`catalog.QuestDefinition.LevelForCharacter`按当前角色等级取表，等级差为0，普通主线固定经验覆盖不再套到支线。无难度、零经验等原生零奖励规则保持。

`quests.json`由作者生成，保存改动态前的等级和任务身份，供选奖励档及客户端名单生成。它不是服务端第二份奖励真源：游戏仍消费QST和STK。升级、重开任务页的当前等级显示由[quest-level](../../../../补丁合集/quest-level/README.md)编入DNFUI；不通过重写QST的最低接取等级伪造动态显示。

有明确前置／后续引用的支线，只有链尾追加罐子：原始1～15级神器、16～50级传说、51级以上史诗。独立common普通支线：原始1～30级神器、31～80级传说、81级以上史诗。均为1个；原生物品奖励保留。标明2/3等未完阶段且没有现役后续的任务不能误当链尾，当前2110记录为未闭合，不追加。宠物进化等特殊奖励按用户后续要求忽略。

当前追加37个链尾、23个独立common，共60项（神器14／传说16／史诗30）。三个罐子ID为199994001～199994003，分别从当前`etc/localworldequipment.cos`各地区特色掉落的并集中按稀有度3／6／4取池，当前969／591／1070件，每次等权一件。它们是统一地区装备随机罐，不是全史诗池，不按完成时等级改变品质。使用原生booster装备列表，注册于`list/stackable.lst`。

`disabled-abyss-quests.json`保存18项深渊资格及其专属前后环，作者从`list/quest.lst`精准移除两行注册，不删除QST、不伪造已完成。只沿本族`n_quest/hell/`前后关系收口，不移除作为解锁条件的主线。已经完成的状态与已有物品保持；不额外开放深渊内容。

```powershell
python -B -X utf8 Server/server/content/side-quests/apply.py --work 任务区/<本次任务>/支线 --apply
```

省略`--apply`只生成修改计划，不改变正式源；正式应用保存实际条目前值并生成显式`paths.txt`。脚本改动必须打包，客户端名单变化后正式构建并正常部署DNFUI。当前环境可直接调用现役CLI：

```powershell
$env:PVF_PATH = '.\Script.pvf'
$env:PVF_SKDAT = '.\sk.dat'
$env:PVF_CLIENT_EXE = '.\DFO.exe'
$env:PVF_OUTPUT_DIR = '.\任务区\<本次任务>\pvf-cli-output'
dotnet 工具区/pvf-cli\Pvf110.Cli.dll sync-script script --paths 任务区/<本次任务>/支线/paths.txt
```

恢复时只回写任务材料中的目标QST／LST前值并重新显式打包；恢复客户端源码后需重新正式构建部署。没有整卷PVF、sk.dat或EXE副本。实际打包、构建、部署与用户实机状态见[持续记录](../../../../知识区/维护记录/英杰与支线动态等级_20261102/实施与交付.md)。
