# APC 原生 ABI 与 Windows 展开复核

裁决：发现的 FF25 尾跳展开阻断已修复，正式 gateway 的定向 ABI／展开检查通过。DLL 完整构建、部署及用户游戏实机验收由主控后续登记。本审核最初只读；主控在实证阻断后明确移交 `gateway.h`、`fixture.cpp`、正式 gateway 测试及 README 的修复权，因此下述修法测试属于修复者验证，不冒充另一轮独立复审。

## 实证故障与修订

旧 gateway 456B、123 个真实指令边界中，122 个与原函数 body 的 Windows 展开相同；唯一失败是 offset442 的 `FF25 00000000`，即 `JMP [RIP]`。早期把控制点填 NOP 的夹具没有执行 Windows 对真实尾跳的 epilog 识别，不能证明这个边界正确。原失败记录保留在 `APC_unwind_edges.json`。

正式代码改为：保存原 RAX／RCX／算术标志后，将 continuation 经 RAX 写入 `[RSP+18]`；处理38个字段；恢复标志及寄存器、重放原6B；以 `FF642418 / JMP [RSP+18]`直接回 `145C792AF`。RSP 全程不动，不增加 live 寄存器占用。新 gateway461B，共125个指令边界。

`Server/client-patchs/apc-balance/tests/gateway_fixture.py`从独立编译的 `fixture.cpp`实际输出读取生产字节，没有另写Python发射器。对当前 `DFO.exe`的真实 unwind记录（RVA D5AED08，头192C0B00）构造同样链式记录，调用真正的 Windows `RtlVirtualUnwind`。125／125边界均与原函数body的恢复GPR、RSP、RIP和EstablisherFrame相同；将尾跳替回FF25，负控稳定复现不同展开。正式结果为 `APC正式gateway验证.json`。

## 逐项判断

| 项目 | 裁决 | 依据 |
|---|---|---|
| Shadow space／RSP | 通过 | 当前原生prolog压栈28h后分配120h，body中home区无活局部读写；原先入口保存RBX／RSI位于当前RSP+158h／160h。新增scratch限于+0..13及+18..1F；原临时+30、包+40及后续第5参数槽+20均不重叠。80场景逐指令检查RSP，并限制全部写地址。 |
| GPR／XMM／flags | 通过 | RAX和RCX恢复后才重放原`MOV RAX,[RDI]; MOV RCX,RDI`；其他GPR、16个XMM均保持。LAHF保存五标志，SETO保存OF；ADD AL,7F重建OF后SAHF恢复其余五标志。64种算术flags组合及DF全部通过。 |
| 字段宽度／signedness | 通过 | 5个DWORD、33个WORD恰好无重叠覆盖包0..85；末尾BasePercent／Extra五字节不写。WORD先MOVZX再低16位写回，与有符号负数乘十的二补码结果一致；DWORD低32位乘法同理。当前AIC域范围报告无补单位整数溢出。 |
| 一次性转换／位置 | 通过 | 当前PE的selector令EBX0跳792F3、EBX1跳792D0，EBX2才到792A9；回边自增直到3。每次刷新先重新复制CHR91B，转换位于AIC+700自定义成长和后续倍率前。控制流夹具已改读正式C++输出并成功执行60场景×3次刷新，180次均仅在EBX2转换一次、自定义成长随后追加，各次刷新结果完全相同。结果为`怪物APC/native_packet_control_flow.json`。 |
| replay／跳回 | 通过 | 正式执行末尾为原6B及`JMP [RSP+18]`，续址为Point+6、即原间接CALL；模拟执行到指定续址，RAX=原vtable，RCX=原actor。 |
| unwind链 | 通过（NHANDLER范围） | 动态RF以原映像为Base、gateway地址减image为Begin，End覆盖461B；链式头21/0/0/0复制原RF；分配位于image以上70000000h内，满足RVA和跳转距离。真实逐125边界检查及FF25负控通过。 |
| 失败回收 | 静态通过 | 注册失败只释放分配；保护或MH初始化／创建失败先删自身动态表再释放；MHEnable失败移除刚创建且未成功启用的自身hook。当前MinHook EnableHookLL失败点位于写patch之前，不存在本流程“已写patch后返回失败却释放gateway”的路径。 |
| 同DNFUI hooks | 通过（当前源码范围） | 对client-patchs目标地址和原函数范围搜索，仅apc-balance占用该point；当前PE入口、point、selector、loop、CHR、HP divisor、getter共7组实际字节与安装守卫逐字相符。详见 `APC当前PE守卫核对.json`。 |
| 玩家网络／普通怪／尾5B | 通过（改动范围） | 唯一detour在APC本地producer；没有修改共享getter或玩家reader。尾5B由正式gateway执行检查保持；实际APC最终游戏属性仍待用户实机确认。 |

## 检查边界

- 展开验证使用 `UNW_FLAG_NHANDLER`，未模拟C++语言异常处理器／SEH handler派发，不能将结果扩大成完整异常派发验收。
- 正常gateway控制流不执行MinHook trampoline；MinHook在启用时可将恰好停在原指令span内的线程IP迁往其内部trampoline。当前是DLL_PROCESS_ATTACH工作线程安装，不增加游戏中热替换入口；本次测试未声称证明任意热安装时序。
- 已完成MSVC `/std:c++17 /EHsc /W4 /WX /O2 /MT`的独立fixture编译和80个隔离机器码场景。未运行DFO／DNF_Start，未操作游戏。当前文件检查和隔离测试不替代完整DNFUI构建、部署及用户实机验收。

## 正式改动与复现

正式修改仅 `Server/client-patchs/apc-balance/gateway.h`、`fixture.cpp`、`README.md`及新增 `tests/gateway_fixture.py`。安装器 `apc_balance.cpp`未修改。主控已接管Tooltip90安装／构建链。

```text
python -X utf8 Server/client-patchs/apc-balance/tests/gateway_fixture.py --fixture-exe 任务区/改版问题修订_20261024/APC_gateway_fixture.exe --output 任务区/改版问题修订_20261024/APC正式gateway验证.json
```
