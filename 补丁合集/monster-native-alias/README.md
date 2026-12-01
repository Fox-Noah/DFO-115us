# BOSS克隆的原生怪物类分派

2026-10-03同批独立BOSS定义仍用新模板读取自身MOB数值，但未登记到原生怪物工厂。原编号1的哥布林、5004的白毛狼人克隆只有HP与原定义不同；不能直接合回地图并丢掉这一差值。此组件只让两个克隆在无脚本覆盖的native fallback选择原专用类，构造器继续接收原封不动的克隆模板编号。

配置在 `aliases.json`。现役工厂 `0x146467910` 已先载入克隆descriptor并处理脚本actor覆盖，再到native fallback `0x146467b5b`。这里7字节CMP改为跳入 `.text` 中 `0x149185760` 的38字节stub。stub只对500002812/500002859跳到原case，分别调用 `0x14657be70` / `0x14659bfc0`，原case的 `edx=r14d` 保持克隆数据。其他编号重放原CMP后回到+7，原JG/JE、寄存器、栈、rank与level不变。MOB/PVF、PE头、section、文件长度、证书overlay均不修改。

当前空槽160字节全零，处于 `.text` 声明VirtualSize内的可执行区域，无PDATA函数覆盖、现役IDA xrefs或绝对VA/RVA指针引用；已有邻近补丁保持。只使用前38字节，保留其余空槽。两个原case及其参数指令另作只读前值守卫。

正常入口使用本机Python，无C++编译或DLL加载。`prepare` 只生成定向manifest；`check` 只读；`apply/revert` 只按manifest精确原字节写回现役EXE，禁止整文件备份。

```powershell
& python 补丁合集/monster-native-alias/patch.py prepare --client DFO.exe --manifest 补丁合集/monster-native-alias/native-alias-exe-manifest.json
& python 补丁合集/monster-native-alias/patch.py check --client DFO.exe --manifest 补丁合集/monster-native-alias/native-alias-exe-manifest.json
```

部署与恢复把命令换成 `apply` / `revert`，且用户先退出本包DFO.exe。工具只检查该绝对镜像路径，不关闭或启动进程；apply先写stub再写hook，revert先恢复hook再清stub。不得同时修改本组件的两个精确范围；其余并行EXE改动保留。

本批另50个有同因构造器差异的克隆和原定义原始字节完全相同，由主控PVF清单合回原地图编号，当前rank数值及脚本不变；未受此构造器差异影响的354个克隆不改变。主控集成记录已归纳于 `知识区/02_数值平衡基线.md`（原任务区条目材料2026-10-11归档清理）。

离线机器码分派、文件回读与游戏实机分别登记。用户正常启动后验收本批怪物接敌、攻击、倒地起身和两例的当前血量；AI不启动或操作游戏。
