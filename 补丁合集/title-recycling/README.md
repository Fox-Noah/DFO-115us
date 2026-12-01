# 称号原生分解入口

本组件由tooltip90/Tooltip90.cpp集成，正式构建为tooltip90/build.ps1，通过tooltip90/deploy.py update更新根DNFUI。磁盘DFO.exe不变，不另装mod。

原生14669A6D0的action11在145A71020返回13时写错误409；批量筛选1466F8760也排除该类型。runtime.h只在两个调用返回地址RVA669ACFC、66F8882，且真实模板存在title_catalog.h的注册[title name]白名单时，将该次getter结果13投影为允许继续的12。其它调用者和物品保留原类型；原生锁定、背包拥有、后续操作资格及CMD26生命周期保留。

字段依据：CNRDEquipment虚表+152返回定义，定义+16经140256DC0读取受保护模板，与原生1466F8760一致。四处16字节守卫覆盖原getter、受保护读取函数和两处调用分支；失配不安装。它不接管发包、扣装备或随机奖励。

白名单由Server/server/content/title-vending/generate_recycling_catalog.py从现役注册与EQU生成；本轮4023项。服务端实际资格与产物仍由当前EQU和inventory/title_recycling.go负责，未登记新称号需同步生成白名单并正式构建。

撤回时移除本组件集成并重新构建部署DNFUI，无磁盘EXE恢复字节。仅允许背包中的未穿戴、未锁定称号操作；具体界面和分解显示待用户实机。原始证据位于任务区/称号分解与碎片_20261106，长期机制见通用知识区的称号与装备分解入口。
