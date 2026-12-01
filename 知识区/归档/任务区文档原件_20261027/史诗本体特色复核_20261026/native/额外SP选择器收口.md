# 额外SP选择器收口

2026-10-26，当前 DFO.exe 直接定向静态反汇编；没有运行测试、回放、构建、游戏或Git操作，未改PVF与script。

## specified remain skill cooltime change

原动作执行器 0x144FA8F90、opcode54、5360字节保持原样。0x144FA93E3调用0x1450BE2C0，结果存caller[rsp+40]，非空后进入候选路径。linked路径0x144FA9731调用0x140E54E40，0x144FA9736保存定义至RSI；普通路径0x144FA97D2调用同getter，0x144FA97D7保存至RBX。

两条required-level比较分别在0x144FA9795和0x144FA9836调用0x1401C1110，返回地址为0x144FA979A和0x144FA983B。EDX=caller[rsp+64]操作符，R8D=caller[rsp+68]阈值。0x144FA984F是当前冷却条件比较，不能改。比较函数原入口81c218fcffff83fa067744，对1000至1006执行==、>、<、>=、<=、!=、恒真，其他返回false。

新头sp_anchor_remain_selector.h以比较函数入口MinHook，仅两处返回地址进CompareDefinition。leaf桥不建栈、不调用、不写非易失寄存器：RCX=RSI或RBX定义，EDX/R8D保持，R9=hook入口[rsp+48]即原caller[rsp+40] actor，尾跳四参C++ helper。原call的返回地址、32字节shadow、16字节调用对齐完整保留。其他返回地址原参尾跳compareOriginal；984F的CD比较不匹配。

helper按静态定义原生ID与actor原生job查正式SP身份，调用conditions::CompareBySP；未登记身份原生读取definition+B8的required level并交原比较。没有伪造SKL学级，没有改公共定义，没有重写候选、觉醒排除、冷却排除、随机与不连续同技逻辑，也没有外部持久实例表。

安装：在conditions头之后include新头；调用remain::Guard(image)/remain::Prepare()后，以image+remain::CompareRVA为target、remain::entry为detour、reinterpret_cast<void**>(&remain::compareOriginal)为original创建并启用MinHook。只在MinHook正常禁用/移除且在途调用已排空后调用remain::Release；创建失败且从未启用可直接Release。桥先RW写入再转RX并FlushInstructionCache；进程退出可随进程回收，禁止在仍可执行时释放。

## change skill advantage

现有extra::AdvantageBySP保留。当前PE 0x141F20B00至0x141F20DBC证实两种mode都只读self：只读+500模式、+508/+50C范围、+504浮点值；后续owner/linked技能/appendage与容器规则用借用引用。0x145F37660只读self+60/+68并返回owner，不变更引用计数。0x510字节private view仅将两范围置-1，交原getter保留原分支和值，生命周期止于本次同步调用，不析构或保存该view。

补齐owner==nullptr时直接回原getter，以保持原生0x141F20B7B非空检查，避免预查询actor时解引用空owner。root安装extra::Guard、AdvantageRVA、AdvantageBySP、advantageOriginal；无须改写该getter。

技术状态：独立源码已完成，原PE关键原段已直接核回；由root统一接线、正式构建和部署，客户端实机仍由用户验收。
