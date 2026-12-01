> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# Opcode20 原生业务 payload 与同 S 交接

## 实际生产范围

`145C26FC0(target,S)` 的同 S 执行路径在 `145C280C7` 调 `145C356B0(resultStruct,1)`。构造参数由该 S 和本次 target/source 填入，原证 `opcode20-same-S.asm`、`opcode20-producer-S-struct.asm`；本契约只承接该已证实际路径。

`resultStruct+16` 是 `*(void**)(S+768)` 这个 position/input-data 指针的值，不是 S+768 的地址。`resultStruct+64` 为本次 contribution36 vector。主/贡献元素元数据应由同一 S 作用域带入，不能从结果伤害值反推。

## 完整业务边界

原生 `145C356B0` 先调用 writer virtual+0x10(opcode20,type2)，随后顺序写入业务字段。writer 的各原语直接按以下长度写当前 cursor：

| 原语 | 宽度 |
|---|---|
| 1466642E0 | u8 / 1B |
| 1466644F0 | u16 / 2B |
| 146664340 | u32 / 4B |
| 146664360 | float / 4B |
| 146664300 | 原始 n B |

字段前缀固定83B，payload[83]是 contribution36 条数，每条17B，数据起点84：

```text
entry: type:u8, relative:u8, value8:f32, value12:f32,
       critical:u8, random19:u8, random20:u8, actualDamage24:f32
c = 84 + 17 * payload[83]
```

其后两个状态byte；payload[c+2]是 mapcount，每个map条目9B（u32标识、float值、u8标志）；再有3个flag byte与末尾8B值。所以**完整业务 canonical 长度**为：

```text
m = payload[c+2]
businessLength = c + 14 + 9*m
key = payload[0:businessLength]
```

此范围包含全部业务尾部，不能只截到 contribution 末尾。EF80 reader 对应字段由 element_contract 独立核过，双方按相同完整业务范围匹配。

## 最终 writer span 与原生校验尾

writer 结构的 packet 起点为 `writer+0x30`，当前末尾指针存于 `*(uint8_t**)(writer+0x100030)`；packet header为3B（type1B、opcode2B），业务从 writer+0x33 起。

`14665AA60(u8 flag,int argument)` 是薄包装，调用 `14665F210(global14EF418F8,flag,-1,argument,3)`。F210在发送前的 `14665F256` 调 `1456B9770(packet=writer+0x30,writer)`，返回地址 `14665F25B`。

`1456B9770` 对type2/opcode20解析业务并在末尾通过 `146664340` **追加4B原生校验尾**，不是padding。因而AA60之前的buffer不等于最终packet。精确的final span采集点是在该原函数返回后，仍处于严格C356B0同S scope内：

```text
packetSpan = [writer+0x30, *(uint8_t**)(writer+0x100030))
payloadStart = writer+0x33
canonicalKey = payloadStart[0:businessLength]
```

实现核对 postprocessor 的 writer 参数与该C356 scope所用 `qword14E683C68` 指针相同，packet参数等于writer+0x30；不依赖两个全局缓存未经检查总相等。按完整业务长度取key，原生校验尾在上游reader是否剥离不会改变该业务边界。

## 实际发送登记点

postprocessor后 F210 仍可能因本次连接/通道条件不发送。因此先只在当前 C356 scope暂存final key，在实际 `14707E700` 调用且 data==捕获packet、length==捕获span长度时，登记该scope的一份pending metadata。

`14707E700` 的当前实际ABI为：

```cpp
int64_t __fastcall sendOrQueue(
  void* network, void* packet, int length,
  int peer, int sendFlag, int mode);
```

第5/6参均为int。返回没有统一成功语义：self-peer分支复制完整packet进队列并返回存储地址，其他分支返回不同传输helper、原值或日志结果。因此该调用只能作为实际send/queue**尝试**的生产点，不能用非零返回声称网络成功。

所有上述入口guard与精确完整指令边界已写 `element-hook-guards.json`。F210 postprocessor call前12B原文为 `488bd14883c130e815a505ff`；postprocessor ABI为 `uintptr_t(void* packet,void* writer)`，按原返回值原样返回。

## 原证身份

当前PE与指定IDA库以下函数整段逐字节相符，结果分别见 `opcode20-writer-query.json`、`opcode20-buffer-helpers-summary.json`、`opcode20-send-boundary-summary.json`、`opcode20-send-and-tick-summary.json`：

- `145C356B0` 2400B、`14665AA60` 41B、`14665F210` 1155B。
- 六个writer/发送辅助函数、`1456B9770` 791B、`146665DC0` 528B。
- 实际send/queue入口`14707E700` 880B。

原文均为同目录对应地址的 `.c`，关键callsite当前PE原段为 `opcode20-finalize-callsite.asm`。未手工改写原生packet或校验流程，未改伤害值。
