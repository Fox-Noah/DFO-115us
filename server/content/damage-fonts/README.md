# 伤害字体默认值与开关

正式作者为本目录 `defaults.json`：`normal` 与 `cumulative` 各取 `95`（GBF）或 `0`（原生），只用于从未保存该分类选择的角色。当前两项均为95，沿用作者现用外观；已有应用、解除及其他字体选择优先，发布不携带作者账号或角色记录。

修改作者后运行 `Server/tools/python/python.exe -B Server/server/content/damage-fonts/generate.py`，生成 `Server/server/work/dfo-lan/cmd/wireprobe/damage_font_defaults_gen.go`，再用 `Server/server/Build-Server.ps1 -UpdatePVFDefault` 正式构建部署。生成器只读本配置，不读取存档、不修改PVF或资源。

所有账号的皮肤仓库始终显示原生普通字体1；GBF95在现役目录确认为模板19900095、路径 `skin/damagefont/gbf.skn`、类型 `damage font` 时作为随包可用项显示。其余皮肤仍只由实际账号资格决定。选择由角色自己的 `character_skin_selection` 保存；普通伤害与累计伤害分别管理。

游戏内进入皮肤仓库→伤害字体，选择GBF并应用即开启。选择原生普通字体，或对当前GBF点击解除，即恢复原生；普通与累计两页各自设置。原生字体行在两页共用，但选择时分别发送该页已证的原生复位ID：普通1、累计99999999，不把普通skin1强行作为累计皮肤。关闭保存为0，重登或进图不会被默认95重新开启。当前本体不强行改字体，不新增启动器开关。

恢复显式0时仍发送该页原生复位，不只省略GBF通知，避免切换角色时沿用上个角色的字体持有器。普通skin1已随page2提供，NOTI1546可沿已拥有分支真正设为1；累计仍走原生99999999复位分支。

客户端制作源与运行消费者：根 `补丁合集/gbf-damagefont/` 合编进 `DNFUI.dll`；`Script.pvf` 持有SKN、ANI/ALS、注册及外部资源索引；独立 `ImagePacks2/sprite_common_etc_damagefontskin_gbf.NPK` 提供GBF数字与图标。原生DamageFont00图集保持原有文件与像素。当前交付、发布闭包和用户待验归[字体发布核查](../../../../知识区/维护记录/GAF发布与BUFF覆盖率_20261103/字体发布核查.md)。
