> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# opcode 20：同 S 生产与原生 reader

本记录只读当前 DFO.exe；没有启动客户端。身份与原字节见 opcode20-reader-guards.json。全部地址为当前 PE VA，DLL 运行时以 imageBase + RVA 定位。

## 实际本机路线

玩家目标虚表 +D50 = 145C71D50，调用 145D083B0(target,S)，后者调用 145C26FC0(target,S)。C26FC0 保留 R14=S、R15=target，在 145C27A1B 调用 145C0BD70(target,S)；该函数经 target+EE8 调用当前 145D62040(S) 建立并结算元素快照。

随后同 C26FC0 在 145C280C7 调用 145C356B0(&result,1)，返回 145C280CC。result+8=target、result+64=*(void**)(S+472) 原始贡献向量，result+16=*(void**)(S+768) 位置对象指针。这里不能将 S+768 误写成直接位置地址，也不是伤害值。

因此 metadata 仅在严格 C26FC0(target,S) 作用域、精确 C356B0 返回点、target 与贡献向量全部一致时携带。同 S 外层 14665B5D0 已先调用 145D59760 计算贡献，嵌套 C26FC0 scope 应继承该同 S binding；不能清空已有贡献。

145C356B0 还有大量其他调用者，单凭其入口不能取得真实元素。那些没有对应本机 S 的调用不得臆造属性。

原始证据：opcode20-same-S.asm、opcode20-producer-S-struct.asm、0x145c0bd70.asm、0x145c71d50.asm、0x145d083b0.asm、0x145c356b0.c。

## Reader 原包接口

14663EF80 的原生入参寄存器：RCX=manager，EDX=channel，R8=rawPacket，R9D=packetSize。prologue 将 R8 保存为 R13、R9D 保存为 ESI。

在 14663F00E 将 payload=rawPacket+3；14663F024 得 payloadSize=packetSize-3。原生 opcode 从 rawPacket+1 读取 uint16。manager 的 reader 状态为：

| 偏移 | 类型 | 本次原生含义 |
|---|---|---|
| +0x10A038 | const byte* | current，逐字段读取时前移 |
| +0x10A040 | const byte* | start，固定 payload |
| +0x10A048 | int32 | payloadSize |

可在 EF80 入口对 opcode==20 复制下述完整业务 payload 字节，使用 producer 同一原生明文业务 payload 的完整 key 找到 metadata 队列。每个相同 key 保留 FIFO 重复事件语义。复制与作用域不移动原生 reader。原函数即使因为资格过滤而不绘制，该次 metadata 也在 reader scope 退出时释放。

opcode20 唯一主数字调用为 146644E83→1447E7440，返回 146644E88；目标 RCX 是当前目标实例（native[rbp+28]）。绑定还必须核 CurrentHitTarget()==RCX，不能只凭 packet 内的 ID 对任意实例上色。

## 贡献过滤及原索引

reader 对贡献保留了原顺序，但存在真实过滤：读完一条后，若 raw entry+8 的 float 不大于 0，且 1459A90F0()==4，则 146644437 跳过 append。其余条目在 1466444A2 调用 14665D120，返回 1466444A7。过滤不能通过复制整组 metadata 或按相同 damage 匹配解决。

从 payload 起固定字段宽度为：

| 字节区间 | 实际读取字段 |
|---|---|
| 0..3 | source 双 uint16 ID |
| 4..7 | source token uint32 |
| 8 | producer a2 byte |
| 9..12 | source owner 双 uint16 ID |
| 13..16 | target 双 uint16 ID |
| 17..18 | target type uint16 |
| 19..22 | target native uint32 |
| 23..25 | 三个 state byte |
| 26..29 | 位置首 float 原字节 |
| 30..39 | 后五个 int16 位置分量 |
| 40..71 | 四个 uint64（主伤害、第二伤害、HP、额外量） |
| 72..76 | 五个 crit/state/flag byte |
| 77..80 | skin uint32 |
| 81..82 | PRNG uint16 |
| 83 | contribution count uint8 |
| 84 起 | 每条 17 字节，原顺序 |

每条17字节是 type u8、percent bool u8、entry+8 float、entry+12 float、crit u8、jitter19 u8、jitter20 u8、entry+24 float。原36字节结构中没有序列化的 padding 不进入 key。

## 完整业务长度与传输 footer

84+17*n 后仍有业务字段，不能将此前缀当成完整结果。令 c=84+17*n，后续原生字段为：

| 相对 c 偏移 | 实际字段 |
|---|---|
| +0 | D75370(target) state byte |
| +1 | D70720(target) state byte |
| +2 | extra map count m，uint8 |
| +3 起 | m 条，每条 uint32 key、float value、uint8 flag，共9字节 |
| +3+9*m | producer v7 byte |
| +4+9*m | producer v66 bool byte |
| +5+9*m | resultStruct+56 byte |
| +6+9*m .. +13+9*m | resultStruct+80 uint64 |

因此完整业务长度为 **98+17*n+9*m**，n=payload[83]、m=payload[84+17*n+2]。两侧取相同完整业务范围作为 canonical key，包含上述所有尾部业务，不包含 header 和后加的4B传输 footer。解析时先核至少84字节，再核至少c+3字节，再核完整业务长度不超过当前原包可读范围。无须假设上层接收器保留或剥离 footer。

producer 在 145C356B0 先调用 writer vtable+10 开 opcode20/type2，字段写入 qword14E683C68。14665AA60(1,0)→14665F210，其内 14665F256 调用 1456B9770(packet,writer)，返回14665F25B。仅该严格 producer scope 且 writer==已捕获 writer、packet==writer+30 时，finalizer 原函数返回后读取 [writer+30, *(byte**)(writer+100030)) 是最终明文包范围；去3B header，再按上式归一化。finalizer 会增添4B footer，不能把 AA60 入口取得的 span 与接收 span 原样比较。

原段 opcode20-business-tail.asm 可与 0x145c356b0.c 的尾部逐项核对。writer 更精确实际发送尝试入口及字段宽度由本任务 attribute-source 代理补充，canonical 业务范围本身不依赖选择 finalizer 还是 actual send hook。

最小精确映射只需 hook 14665D120（ABI void(Vector36* RCX,const Entry36* RDX)），限定 return==1466444A7 和当前 EF80 opcode20 scope：

1. 读取 manager+10A038/current，核 start==本 scope 的 payload 且 size 相同。
2. delta=current-(payload+84)，核 delta>=17 且 delta%17==0；原 index=delta/17-1，必须小于 payload[83] 与 producer metadata 原条目数。
3. 仅在原 append 成功后按此 index 追加对应元素 metadata；因此跳过条目自然不进入最终 metadata，重复数值仍有精确身份。
4. hook 的 retSlot=_AddressOfReturnAddress()。EF80 prologue 固定 RBP=调用前 SP+100，所以本调用的 RCX 必须等于 retSlot+0xB78（native[rbp+A70] vector header），RDX 必须等于 retSlot+0x578（native[rbp+470] 当前 entry）。这些 raw stack 偏移只适用于该守卫和精确返回点。
5. 同 native 36→24 constructor 拷贝/降序排序后，继续沿已有 sort stamp 方案将过滤后的 metadata 精确同步至最终绘制记录。

原始证据：opcode20-reader-prologue.asm、native-reader-bytes.asm、native-reader-u16.asm、opcode20-contribution-filter.asm、opcode20-contribution-append.asm。

## 显示边界

同 S 两条结果路线有真实计算元数据时按最终结算元素显示；无对应元数据的来源保持内部 Unknown，视觉暖白，真实 crit 仍可显示白色标签和末 !。特殊状态 tick 145E19310 直接给 1447E7440 flags20/30，它的函数体没有 S/146631390，不能因为 flags 表示持续伤害就宣称已经纳入 opcode20 元素桥。

本记录不改变协议、伤害计算、原生资格、贡献过滤、显示阈值。两侧完整业务 canonical key 已闭合；实现、构建、部署和用户实机结果另行登记，静态契约不能替代运行结果。
