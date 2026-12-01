继续固定原会话 workbuddy/deepseek-v4.1-flash/MAX，本次只定向扩展你写的 Server/server/content/equipment-balance/apply_epic_payloads.py；写回执到任务区/史诗本体特色复核_20261026/独立载荷实施回执.md末段。其他两个CLI/设计JSON/script/PVF/Git不写。禁止测试、mock、回放、py_compile、执行本工具、构建或游戏；只按真实已证数据契约编程和审读源码。

真实必要缺口：首饰私有APD88004是[type]continuation damage，float data唯一值88005，原生会据此生成子dot damage88005；EQU只应挂父88004，不能再直挂子来通过工具门。当前工具把子报owner-without-reference是错误的直接引用限制。当前首饰作者正为88005添加parent_appendages:[88004]（可读最新版epic-design-jewelry.json）。本项不改变游戏设计/数值。

实现最小合同：顶appendages条目可选parent_appendages正整数列表，保存于Entry。所有主文件载荷读取完成后，为每个owner根解决其到载荷的引用链。原EQU changes实际[appendage]ID直挂仍是根入口。间接入口只接受本次明确使用的原生类型：父type为continuation damage（带不带backtick都正规读取），其[float data]首个且本合同唯一值必须精确为子ID（允许88005或88005.0同数，不猜其他位置），父子同主配置，父owner_roots包含同一root，父到此root必须已经可达且revise。未知父、跨文件、错owner、非该type/float不匹配、循环均明确报配置错误或unresolved，不私自当数字出现即可。不要扫描任意数字自动猜ID，不为其他未知类型泛化。可把确实未来有别的父型列unsupported，不新增无关框架。

load完后再计算，不能依赖条目排序或ID先后。已有直挂行为保持；同根同时有合法直挂和间接引用是单次注册，不重复。所有APD真source/registry guard与一次整批写、status门、恢复ZIP保持。计划中记录实际parent链便于审阅；无active-owner依旧不写。实现完只审读代码与真实声明，不运行入口或任何变名测试，主控随后正常生成计划。
