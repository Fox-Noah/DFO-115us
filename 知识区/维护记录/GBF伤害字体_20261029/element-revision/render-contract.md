> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# GBF 普通数字与贡献数字的现役绘制合同

本页只读核对现役 `DFO.exe` 与当前 DLL 源。原函数读取经 `ida_query.DB` 锁串行、`close(save=False)`。`query-contract-summary.json` 与 `query-draw-summary.json` 记录整函数当前 PE 字节一致。未启动客户端、未写共享源码。

## 构造及对象

`1447E7440(target,x,y,z,damage,flags,contributions,skinId,serial,decorationKind,decorationId)` 创建普通 408B 数字对象；两个调用点 `1447E7998` / `1447E7BDB` 转到：

```cpp
void NativeCreate(void* object,int x,int y,int z,int64_t damage,int flags,
                  int screenX,unsigned screenY,void* contributions,
                  unsigned skinId,uint16_t serial); // 1447EBED0
```

以上末项的 serial 是用于最大 ANI 变体取模的输入；尚未闭合其生产命名，不应独自当唯一 hit key。

- object+184：flags；+232/+240：皮肤记录 shared ref；+248：主数字 IMG 起始帧；+256：IMG intrusive ref；+264：原生 wstring，+280 size，+288 capacity；+296：原生 bank；+336：达到上限；+400：skinId。
- object+348/+352 在调用后写入，`1447EF6E0` 把它们用于额外装饰 ANI 表，不能当元素。
- +224 是最大 ANI 克隆成功后使用整段 ANI 的标志；它不等于达到阈值本身。达到阈值应看 +336。
- bank 由 flags 推出；原生七bank没有四属性选择字段。原 flags 0x10 是暴击标记，0x20 与持续/附加分支组合；`(flags & 0x30)==0x10` 只决定普通crit ANI槽1。独立crit标签原生判断是单看0x10。
- 主数字构造时已经按当时 bank 读取所有字形宽度形成 +96/+380 布局；改色资源必须统一每个对应数字的几何/轴点/字距，才能在后续绘制替换帧而保留布局。

## 实际绘制与单次暴击标签

`1447E8BF0(object)` 仅处理上述普通数字对象，累计对象不走这一个函数。主数字在 `1447E90AA` 从 `object+256` IMG 的虚表+120读取 `object+248 + digit`；`1447E9245` 提交，返回点 `1447E924A`。贡献数字在 `1447E99E0` 取帧，`1447E9BE4` 提交，返回 `1447E9BE9`。

当前 PE `146EBBD30` 的真实 ABI：

```cpp
using GlyphDraw = void(__fastcall*)(void* drawContext,float x,float y,
    NativeRef* image,uint64_t zero,uint32_t tint,float scaleX,float scaleY);
struct NativeRef { void* object; }; // intrusive, 8B
```

`drawContext=object+8`；native 在调用前已完成整串共享 ANI 的插值位置、缩放与RGBA。IMG虚表+120：`NativeRef* GetFrame(void* img,NativeRef* out,int64_t index)`。引用释放按现役源：`--*(int*)(frame+8)`，<=0调frame虚表+8，不能按 shared ref 释放。

最小标签路线：用 `1447E8BF0` detour 建立仅当前对象的作用域，要求 skin95、可绘制、非 +336；在 `146EBBD30` detour 中同时检查原调用返回地址及 `ctx==object+8`，收集主数字每个glyph的原生 x/y/tint/scale。原皮肤 record+624 可触发字形排序，故不要假定第一个提交一定是左边；用 minX。提交个数达到 +280 时，在最后数字后、仍位于原生 `146ED7180 → 146ED70A0` 混合作用域内，通过原 GlyphDraw trampoline 追加一次 CRITICAL 帧和一次 ! 帧，复用完全相同的坐标尺度透明度。若在整个Draw返回后才补，原混合状态已退出，不能称完全等价。

当前制作规格：CRITICAL=75+显示bank（五色），!=80+bank；标签统一几何锚，不按各颜色alpha bbox分别算。末!=minX+22*数位数*scaleX；标签相对原数字y由统一设计锚决定。额外图必须走原 trampoline，避免 detour 递归。

原生 object+136 确有单次crit ANI，但构造和绘制都受 `!145E94BB0()` 门控制；不可全局修改该feature以强开GBF。上述逐字提交接口可完整解决此限制。

## 贡献字与累计字边界

输入 contribution 是36B记录。`1447EBED0` 只复制其 +24 float damage、+16 critical、+19/+20 随机位移幅度，形成 object+192 vector 的24B记录：+0 int64伤害、+8 critical、+9/+10随机幅度、+12/+16实际布局坐标。原输入 +0/+4 等字段未传下，当前不能猜为元素。

贡献绘制每次重新由 critical 与 flags0x20 选择 SKN intdata[2]/[6]/[7]。只改 object+248 不能覆盖贡献。替代帧路线需要为每个贡献保留已证本次元素，或在原生逐字提交点按每条已闭合元数据重定向所用IMG帧；不可用主hit属性覆盖不同元素追伤。

`1447EB510` 的400B累计对象按 target 汇总历史 abs(main damage)+贡献，skin在+104，+248/+252是float缩放，完全不同于普通对象。`1447E54A0` 从SKN intdata[1]取bank0并重建glyph树。累计总和没有单一结算元素；本轮主控确定使用暖白中性bank0，因此无需额外累计钩子。

## 当前原字节守卫

- 1447E8BF0（前32B）：`48 8b c4 55 41 54 41 55 41 56 41 57 48 8d a8 98 fe ff ff 48 81 ec 40 02 00 00 48 c7 85 80 00 00`
- 146EBBD30：`48 8b c4 57 48 83 ec 70 48 c7 40 c8 fe ff ff ff 48 89 58 08 48 89 70 10 0f 29 70 e8 0f 29 78 d8`
- 1447EBED0：`48 8b c4 55 41 54 41 55 41 56 41 57 48 8d a8 b8 fd ff ff 48 81 ec 20 03 00 00 48 c7 85 e0 01 00`
- 1447E7440：`48 8b c4 44 89 48 20 44 89 40 18 89 50 10 55 56 57 41 54 41 55 41 56 41 57 48 8d 68 c1 48 81 ec`

这些是当前输入字节，MinHook实际覆盖边界由其disassembler决定，不应把32字节直接当补丁长度。

## 未闭合主线

真正属性输入/候选公式/枚举见 `attribute-source.md`。本页不重演已有枚举取证。当前仍需闭合 snapshot S 到 `146644E83 → 1447E7440` 的同一次命中载体，以及贡献每条的终态属性生产字段；“最近一次元素”TLS/全局值不足以实现正确关联。
