> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 本次命中属性到 GBF 字体的同事件桥

只读取证；本页承接 `attribute-source.md` 与 `render-contract.md`。没有改伤害协议、公式、源码、PE或资源，没有启动游戏。

## 已闭合主链

当前 PE 的 common actor 虚表 `1491D5080`：

| 槽 | 当前函数 | 作用 |
|---|---|---|
| D50 | 145BA83A0 | 同一命中S的执行者 |
| EE8 | 145D62040 | 主伤害构建与计算 |
| DD8 | 145D57940 | 储存待发送eventKind与intVec |
| DF8 | 145D6B180 | 序列化并发送当前事件 |

`14663EF80` 请求分支 `146643F28` 调 `14665B5D0(S)`；S+472为36B贡献vector，S+584/+592为source引用、+704/+712为target引用。B5D0先调 `145D59760(contrib,source,target)`，再调用target D50，因此普通actor进入上述145BA83A0并保持同一个S。player具有D50 override，不能仅从common表推导所有player行为。

145BA83A0在 `145BA84A0` 调target EE8进行主计算；在 `145BA873B` 调 `145BA6A90` 建真实结果intVec；再于 `145BA876D` 调target DD8储存eventKind1和结果，于 `145BA877B` 调DF8发送。`145D57940` 在 `145D57E62..E71` 将outVec复制进target+F68，+F58保存eventKind。`145D6B180` 从+F68序列化，逐字节写原生writer，再调用14665AA60/AA90进入正常发送。

不采用此前两条已否定线索：145D7EBC0仅按最终damage调整S数值；14665BF00只按贡献条数做combo统计，它们都不是结果writer。B5D0返回后S析构并跳离当前分支，不能以“下一条地址”为依据把146644E83当同一个TLS事件。

## 完整原生结果身份

`145BA6A90(target,outIntVec,source,damage64,HP64,x,y,z,critical,contrib24)` 重置并生成以下原生int32向量：

| int index | 内容 |
|---|---|
| 0/1 | damage64低/高 |
| 2/3 | HP64低/高 |
| 4/5/6 | xyz |
| 7 | source owner类别/类型ID（native ushort145B8A420） |
| 8 | source owner UID（145B8C670） |
| 9 | critical |
| 10 | skinId |
| 11 | 完整32位PRNG值 |
| 12 | 贡献count |
| 13+3*i / +1 / +2 | 贡献damage64低/高、critical |

PRNG不是递增唯一ID；不得单用其低16位当key。可以使用target当前实例身份加**完整原生向量**作为精确事件键，并按相同key队列保存重复事件的元数据；只消费准确匹配本事件的项。

**现役精确消费者就是145BB08F0**，无需引入新协议：

```cpp
void Reader(void* target,int eventKind,uint32_t** vectorHeader,
            int64_t a4,char a5); // 145BB08F0
```

它在eventKind==1时逐格读取同一向量：先damage/HP，再xyz/source双ID/crit/skin；向1447E7440传PRNG时才截低16位，原a3[11]完整int32在Reader入口仍在。因此可在Reader入口按target实例+完整向量消费对应元数据，建立当前Reader作用域；内部四个1447E7440调用点145BB0C8A、0D34、0E44、0F04随后进入1447EBED0，由既有constructor callback把元数据绑定实际number。无需把“全局最近一次属性”带过网络事件。

## 贡献身份的完整三次转换

1. 145D59760在原36B集合中进行本次贡献的元素修正。在唯一146631390调用 `145D59CE3`，inputDamage指针位于caller SP+20；当前entry index在该指针+8。仅ReturnAddress==145D59CE8且145D59760严格作用域内，可由此确定entry=vector.begin+36*index。具体机器码见contribution-element-entry.asm。
2. 145BA83A0持S+472原36B集合，在145BA8510..85C7按原顺序遍历所有项，无过滤；percent标记+4决定是否以主damage计算实际+24，然后把+24实际damage转int64、+16 critical拷入24B生产结果vector。145BA6A90再按顺序串行写三int。
3. 145BB08F0按serialized三int顺序重建36B贡献集合（type7、damage+24、critical+16），1447EBED0按原顺序再拷入24B绘制记录。原36B输入的其它字段不会自然保留。

最后一个constructor有额外降序排序：唯一调用1408F9060于1447EC39C，返回1447EC3A1；ABI为 `Sort(begin,end,count,compare)`，RCX/RDX/R8/R9对应参数，count=(end-begin)/24。比较器1447E7CD0仅比较每条int64 damage，返回left>right，不读布局+12/+16。

为精确保留重复damage条目的元素，可在该精确sort作用域：备份每条原+12，临时在+12写原index→调用原生sort→按index重排metadata→恢复每条对应原+12。原布局是在sort之后才计算；不得改变比较器或依赖仅按damage匹配身份。该方案不永久占用字段、不改变排序算法或实际坐标。

## 贡献glyph的原记录定位

1447E8BF0的当前PE固定prologue令其RBP=调用GlyphDraw前SP+0x100。仅在GlyphDraw原返回点1447E9BE9，令 `retSlot=_AddressOfReturnAddress()`：

- 当前24B贡献entry指针槽为retSlot+0xF8；这来自native[rbp-0x10]，在E962F写入，每条外循环更新。
- 验entry位于object+192..+200内且stride24，即可得排序后metadata index，不通过damage猜。
- 当前贡献临时wstring位于retSlot+0x1B0；size在retSlot+0x1C0，capacity在retSlot+0x1C8。
- 当前glyph vertexBegin槽为retSlot+0x60；frameRef=begin+vertexIndex*16+8，所以(vertexRef-begin-8)/16取得实际vertexIndex。
- skin record+624仅执行**全反转**，不是任意排序：主数字调用1447E3D50，贡献E9B50..B89内联同样首尾swap16。故开启该标志时stringIndex=count-1-vertexIndex；否则stringIndex=vertexIndex。
- 对每条entry独立计已提交glyph，最后一位之后在原blend作用域内追加一次同色CRITICAL与!，复用该条原生x/y/tint/sx/sy。

这些rawret偏移只在严格原返回点及当前函数prologue字节守卫成立时使用，不能推广到其他调用者。

## 实施接口及剩余范围

码作者负责既有constructor唯一hook与渲染hook，其他模块通过绑定接口/constructor resolve callback接入，避免同入口重复MinHook。主元素必须捕获同一实际146631390(S)调用；raw bypass与division混合等口径依attribute-source.md及主控设计。贡献skip、原型失败或未知来源保留Unknown，不据失败推成Neutral。

本轮正常本包产生并消费的完整结果intVec可闭合关联；没有对应本机计算元数据的其他来源不应伪造属性。未知若仍使用旧暴击bank1，会随新素材被误呈为火红，应由显示策略明确，内部身份不得把Unknown与Neutral合并。

当前函数入口原字节已集中保存event-bridge-guards.json。原生取消、actor卸载与场景切换的pending清理由同任务属性取证继续确认，不以任意TTL制造确定性。

第二条实际本机 opcode20 结果路径已单独闭合，见 opcode20-reader-contract.md；它不能概括为远端专用旁路。该文记录同 S producer、原始 reader、完整业务长度98+17*n+9*m、贡献过滤后原索引映射。特殊状态 tick145E19310直接7440的路径仍须与同 S 路径区别，不能凭 flags20/30声称覆盖。

## 主控补充显示裁定

Unknown与Neutral在内部保留不同身份；二者视觉均暖白。未知属性的真实暴击仍按flags0x10显示一次暖白CRITICAL与末!。未匹配元数据时禁止回到原生暴击bank1，以免把未知暴击误呈为火属性。此暖白显示只避免误报元素，不作为已覆盖真实元素的证明。最终报告仍需逐路列明已桥接和未知来源。
