# 主线复活额度与罗特斯抓取

update.py从现役注册QST中选择[grade]=[epic]，按任务明确的[dungeon info]引用定位521个实际DGN，将[coin limit]从1改为3。历史DGN的同任务编号连接不能代替当前QST选择；非目标DGN和其他限制均保持原值。

服务端通用复活沿实际DungeonDefinition.CoinLimit检查，成功复活次数归同一RunID的死亡状态；切房、重复请求和扣费失败不刷新或额外占用额度，新Run重新计数。普通复活币与无币CERA回退共用资格门，既有奥德赛测试复活也沿同一源声明检查，不改其费用和发放。

罗特斯107004987的call_leg动作创建109007023，后者是专用缠身对象。Grab_success的2/4/6/8帧重置攻击框产生循环命中，Grab.atk按weapon damage apply=1使用攻击倍率；本轮加入damage bonus=-40，对应原值的60%。末段RESTORE HP -15%同步改成-9%，保持抓取、挣脱、频率、AI、其他四招和MOB基础数值。

从115US根运行python 补丁合集/story-accessibility/update.py预览，加--apply写入，并将累计paths.txt交现役pvf-sync显式打包。前值和本轮结果在知识区/归档/任务区文档原件_20261027/普通装备追加定制词条探查/MP机制词缀与主线难度调整_20261021/；不复制PVF或sk.dat。文件、构建及服务端就绪分别验证，游戏效果由用户实机验收。
