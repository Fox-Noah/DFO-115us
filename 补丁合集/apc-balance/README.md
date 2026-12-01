# APC本地属性包定点单位兼容

本组件纠正AIC本地产包与玩家网络包的单位差。当前CHR加载器`147557E90`在`1475580BA`把原×10改成×1；玩家服务端仍对HP／MP、四维、抗性、回复和速度等生产定点×10。AIC的专用`145C79190`从同一CHR加载结果直接复制91B包并交`VT1E30=145D2E760`，后者原样写保护字，下游四维／速度等仍÷10。因此APC有缺少十倍定点单位的问题，不能用放大装备／恢复旧技能伤害补偿。

只在`145C792A9`纠正本地栈包的38个有单位数值；尾部BasePercent／Extra五字节保持。逐标签的当前EXE解码和完整字段表见本轮`怪物APC/chr_wire_fields.json`、`wire_unit_range_audit.json`。四维是包内四个Core WORD，装备武器攻击另有自己的合成链，本组件不乘装备数值。保留当前CHR逐字段取整带来的小数精度；只修单位，不重建旧版CHR曲线。

这个地址只在第三次成长迭代进入：EBX0转基础成长，EBX1转转职成长，EBX2到本地址，再调用原生自定义成长。故先修CHR初值／成长的单位，再让AIC自身成长、附加值、倍率及地图／难度规则按原逻辑处理。三处直接调用来自AIC载入`145C6DCB0`（职业虚表28C0）、AIC自定义属性刷新和检查descriptor非空的`146DCC150`。玩家网络统计包不经过这个producer；普通怪共用HP getter也不改。

Gateway不调用C++或移动RSP，使用当前函数未使用的outgoing shadow space保存RAX（+0）、RCX（+8）、LAHF+OF（+10）及续址（+18）。恢复算术标志和寄存器，重放原6B的两个MOV后，以`JMP [RSP+18]`接原间接调用；正常gateway控制流直接回原调用，不走MinHook trampoline。这个带位移的内存跳转不会被Windows识别成已退栈的tail epilog。`RtlAddFunctionTable`将gateway链到当前原函数的真实unwind记录。安装核对函数入口、三路selector、目标指令、循环回边及既有CHR／HP补丁，只触达该6B detour，失败清理自身hook、函数表与内存。

当前1659个登记／17职业的CHR贡献转换无整数溢出：HP wire1150～63960、MP1000～44970。唯一原生HP倍率溢出候选35012宗师，HP500000会将wire包扩大到319.8亿，超过DWORD；配套正式数据将其HP倍率500000→50000，使补单位后的HP包与原生F32取整前态完全相同，均为3198000128，其他倍率保留。10项当前原生HP乘法机器码夹具验证此相等。这个数据格与组件共同部署／恢复，不把机制演员提升成新的超量血量。普通战斗APC保留各自HP与攻击倍率。

本轮技术验证：C++实际生成的461B gateway执行80场景，包含64种算术标志组合与DF，证明38字段转换、尾5B保持、GPR／XMM恢复及RSP逐指令不变。Windows `RtlVirtualUnwind`在全部125个真实指令边界与原函数body对照一致；换回被移除的`FF25 [RIP]`尾跳，负控稳定复现不同展开。早期NOP控制点只证明一般body的链式记录，不再作为完整unwind依据。此展开测试使用`UNW_FLAG_NHANDLER`，不模拟语言异常处理器派发。原生复制／三路循环60场景×3次刷新的独立夹具证明每次仅访问一次EBX2，刷新不累计乘十，AIC自定义成长在转换后追加。验证均为隔离内存，无客户端进程；DLL构建／部署与用户游戏实机验收另行登记。

正式入口为`InstallApcBalance(HMODULE)`；现有DNFUI安装链调用。单独编译`fixture.cpp`可导出C++生成字节，默认续址为`1122334455667788`，也支持一个十六进制续址参数。正式回归入口为`python tests/gateway_fixture.py --fixture-exe <fixture.exe> --client-exe <DFO.exe> --output <结果.json>`，从C++输出取得实际生产字节，检查字段／ABI及逐边界原生展开。
