> 2026-10-30本组EXE六段减半补丁已撤除并恢复原字节。下文只保留历史实现说明，不是现役待安装改造；当前普攻／冲撞与伤害压缩见[知识区02](../../知识区/02_数值平衡基线.md)。

# 普攻原生系数减半补丁构建器

提供准备、回读、应用和恢复小范围 EXE 补丁的完整入口，不复制 EXE、不启动或停止客户端及服务。基础普攻补丁已由主控部署；新增跑动普通攻击扩展也已按本目录 `collision-half-root-manifest.json` 部署，3个写区271B回读均after，独立审核通过，等待用户实机验收。回执为本目录 `collision-installed.json`，当前DFO.exe SHA256为 `FED1BC9FFB41BCDBB34B8D18EC33ADBD4E428EEB07475A245D71CA683E547470`（其后另有补丁，现役指纹见知识区/01）。所有 `skill/`、SKL 和 catalog 保持不变。

基础补丁部署后，不重新运行旧 `patch.py prepare`，也不覆盖旧 manifest。旧构建器要求原始 MOV/零槽，不能把现役 after 文件重新当成未应用基线。新增扩展从已部署旧 root manifest 的 after 状态准备，并保留其每条 stub/hook 的 after 原段作为 guard；本轮已部署后也禁止重新prepare覆盖新root manifest。后续check/revert只用本轮root manifest；revert恢复本轮前的普通half。

`145EE8B40(Skill, ATK, descriptor)` 保留 Skill 于 RDI，原生 `145EC9860` 已完成当前等级曲线及相关增益运算。将 `145EE8B9A` 的两条 MOV（6 字节）替换为 CALL leaf + NOP。leaf 先重放两条 MOV，再按现役保护 I32 解码 `Skill+F0`。只有正式 BasicAttack ID 481..486 进入减半；kind0 用 `(bonus+100)*0.5-100`，kind1 用 `raw*0.5`，其余 kind 保留。其他技能 ID 保留原值。

leaf 返回 `145EE8BA0`，继续调用未经修改的 `1474B3870`，因此武器、STR、等级曲线和其他原生后继消费继续生效。种类、职业和连段的相对关系来自各自当前原生数据，不使用统一职业首段归一化。17 个职业 catalog 的正式 ID 配对事实由任务证据 `current-basic-catalog-bindings.json` 维护。

平行 `145EE8BE0` 路径不经过 `145EE8B40`。将 `145EE8BFD` 的两条 MOV（6 字节）替换为另一个 CALL leaf + NOP，重放 `movaps xmm1,xmm6; mov rcx,rbx` 后读取 `[RSP+40]` 的原 helper 调用者返回地址。仅匹配 `1405A8C32`、`1405A8FEF`、`146213A39`、`146214065` 时，按对应已证消费者保留于 R15 的 Skill 对象读取其 ID；再以 ID481..486 和真实 R8D kind 执行同样减半。未匹配的调用者立即返回，不读取不属于本合同的 R15；同一调用点的主动技能 ID 也保持原值。两条路径都继续原生终写，覆盖的是不同的最终覆盖写入分支，不把先前值再次累乘。

原生 kind0 writer 截断 bonus 为 I32：181% 在 leaf 中成为 90.5%，bonus -9.5 写为 -9，最终有效百分比为 91%。本补丁保留该原生精度；kind1 保留原生固伤表示和写入流程。

主 leaf 分配范围是 `149185790..149185800`（112 字节），实际含常量占 92 字节，止于 `1491857EC`。平行 leaf 在已核收的 raw 零段 `149185AD0` 起，占 148 字节，止于 `149185B64`。两条 hook 各 6 字节；另将 PE 的 `.text` VirtualSize（FOA `2C0`）从 152586272 提升到 152587108，精确增加 836 字节至平行 leaf 末尾。合计仅 256 字节差异。不改变异常目录、section raw 布局、文件长度或现役 `149185800..149185AC5` 的其它补丁。主 leaf 与怪物补丁 `149185760..149185786` 不相交。

两条 leaf 都无 PUSH/POP、栈分配、内部 CALL 或非易失寄存器写入。x64 异常展开可按 leaf 规则取 `[RSP]` 返回各自原 helper；原 helper 的原生帧、清理和 UNWIND_INFO 保持有效。无需注册函数表或复制异常目录。

基础补丁的原12项检查与root manifest属于上一阶段交付证据。本轮部署后只使用下文新增扩展的check入口核对组合状态；需要恢复本轮时使用同一新manifest的revert。进程判定按参数 `--client` 的绝对镜像路径，不按全局进程名，不结束任何进程。

构建器核对两条真实 helper、Skill ID reader、七个正常攻击调用锚点、writer 调用和空洞范围。manifest 记录原字节、替换字节、FOA 及不修改的消费者与 PE 布局原段。应用/恢复在同一文件句柄上再次核对所有 guard、文件长度和每个目标范围的精确字节，任一漂移都拒绝写入；完成后逐范围回读。恢复只回写 manifest 五个范围的 `before_hex`，顺序先取消 hook、再还原 leaf、最后还原 VirtualSize。唯一 PE header 范围带 `pe_mapping: header`，需按 FOA 读写，不能当作 section 内 VA 映射。

局部检查使用 Unicorn 执行两条实际 leaf 字节，覆盖 ID 481..486、主动技能和边界 ID、百分比和固伤种类、float32 算术、原生百分比截断、四个平行调用点、同调用点主动技能、不匹配调用点的无效 R15、RSP/非易失寄存器、RCX 与 R8 保持。Capstone 核对两条 leaf 不修改栈或非易失寄存器、不做内部调用。最小合成 PE fixture 检查真实 apply/revert/header 回读往返、初查后消费者漂移拒写、目标范围漂移拒写、绝对镜像进程范围和无关字节保持；fixture 是独立构造的小 PE，不是现役 EXE 副本。此证据不代表游戏客户端实机验收；覆盖范围还取决于任务取证确认的正式调用链。

新增跑动碰撞扩展使用 `collision_patch.py`、`collision.json` 和 `test_collision_patch.py`。唯一 hook 是真实非空拷贝完成后的 `145D304CA`，原生 `CMP [RSI+270],4`（7B）重放于 leaf 末尾，保留分支 flags。RDI 是真实 owner actor，只有主普通跑攻调用者 `145D3BDB8` 才调整其 `actor+A48/A4C` 的保护 bonus/校验字。leaf 从 `[SP+60]` 读取 setter 返回；四个明确 wrapper 分别从 `[SP+90]` 或 `[SP+A0]` 读取实际调用者。`14634EF6E` 对应 wrapper 使用 `push8+sub30`，跨度为 `40`；其他三层使用跨度 `30`。不进行任意层数的栈遍历。

组件 `140AC70E0` 和桥接 `14538D6EF` 属于可继续写入主动 Skill 的路径，明确排除。空 source 经原生 `14578FC10` 直接返回，不会触发真实拷贝 hook。新扩展修改 actor 的当次 ATK 副本，保留 source、raw、weapon apply 和绝对伤害字段。已证普通 ATK 消费者在 weapon apply 关闭时仍以 `(bonus*.01+1)` 乘 raw，因此 bonus 0→-50 可通过总系数使固定 raw 生效减半；特殊覆盖以任务消费者证据为界。

新增 leaf 占 `149185B80..149185C84` 的260B，另写7B hook、4B VirtualSize，共271B；`.text` VirtualSize 从旧 after 的152587108提升到152587396。原生保护编码为 `(decoded+4) XOR 1F2A025C`，校验字为 `encoded+decoded+C4`（32位环绕）。总系数按 float32 乘0.5，再把 bonus 向零截整数；骑士当前跑攻112%→56%，例如111%的理想半值55.5%沿原字段精度实际成为56%。

```powershell
& python 补丁合集/basic-attack-scale/collision_patch.py check --client DFO.exe --manifest 补丁合集/basic-attack-scale/collision-half-root-manifest.json
```

扩展的 `apply/revert` 复用原组件的绝对镜像退出检查、全部 guard 同句柄复核和写后回读。恢复扩展时将 VirtualSize 还原到旧已部署 after，保留旧两条普攻 leaf/hook。应用扩展以后，旧 manifest 的独立 check 会因 VirtualSize 被合法扩展而报告该字段不同；扩展 manifest 同时覆盖当前 VirtualSize 和旧 after 的不变 stub/hook，应以它检查组合状态。恢复基础补丁前先恢复扩展。

新增五项局部检查只执行本次 collision leaf，覆盖直接主调用、四个 wrapper 的逐帧偏移（含特殊40跨度）、bonus/保护校验字、全部无关 actor 字节、非易失寄存器/RSP、CMP flags、主动组件及邻近调用者不访问 actor、NULL source 原生分派直接返回、leaf 指令和空洞容量。不重复基础补丁的12项检查，不启动客户端或服务。
