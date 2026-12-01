# 115US 客户端 Lua 原生逻辑桥 v12

正式源码与依赖在本目录，运行入口为客户端根 `lua115/init.lua`，加载链为 `DFO → DNFUI → DNFLog → DNFLua → System32 DirectInput`。这是一个独立 Lua 5.1.5 VM；不接用 EXE 内嵌的扩展 Lua 状态。

Lua 用于接管 EXE 硬编码流程和 PVF 无法表达的额外规则。SKL 的普通冷却、消耗、数值及 NPK 资源继续直接修改现役资产；服务端直接修改 Go 源码。本组件不要求 Mod 包、Mod 管理器或服务端 Lua。

脚本按原改造任务组织：MP体力化、普攻与冲撞平衡、血条显示、死亡表现、有限复活显示、自动任务提示、主线剧情副本推荐队伍、经典装备说明。每个任务在自己的 `do ... end` 中放置 `local config` 和对应规则/原生映射；日常只改目标任务。脚本末尾的 `dnf.patch.configure(native_options)` 仅负责一次提交，不作为独立功能清单。剧情副本入场检查与选图卡片「推荐队伍」的「允许组队」查表放行、人数回退用独立守卫事务提交，旧启动站点守卫漂移不会把它们一起拒绝。

MP体力化块中的 `recovery_delay_ms` 与 `recover_mp` 函数共同定义回复规则；现行1.5秒等待和按秒回复保持，持续耗蓝不重置。其它块继续消费现有桥接，配置默认值及30个原生位置的消费方式不变。详见 [原生规则接口](native-api.md)。已存在的技能回调、受控状态/动画/ATK 等接口继续保留，范围见 [技能接口](skill-api.md)。它们尚不构成全职业、任意硬编码行为通用接口。

现役脚本已移除旧上勾拳数据/ANI实验及其SHA声明，只保留剧情入口和正式任务分组；现有技能API实现保留供明确的后续技能任务使用。

## 构建与部署

```powershell
& ./Build-Bridge.ps1
python ./deploy_bridge.py update --expect-module-sha256 <dist/DNFLua.dll的SHA256>
```

构建为 x64 `/MT`，输出固定 `dist/`。Lua/MinHook 的来源摘要与许可证在 `vendor/`。构建入口只编译，不运行测试、夹具或客户端。现役交付不启动服务端。MP 原生适配器编入相邻 `tooltip90/build.ps1` 的 DNFUI，因此修改该适配器还须按其正常 `update` 入口部署 DNFUI。

部署器只替换 DNFLua 并刷新 DNFUI/DNFLog 的 Lua 依赖收据，保护现役脚本与整条加载链，不写 EXE/import。旧工具的固定 FOA 和 apply/revert 导入编辑已退役。单份 `deploy-state/previous-DNFLua.dll` 保存首次迁移前独有 v10 模块；部署事务及原依赖收据在 `deployment.json`。需要回到 v10 时恢复这一个模块和收据中的两个旧 bridge_sha256，移除 init.lua 从 TASK_GROUPED_RULES_V12 起的分组规则及末尾统一提交；新版 DNFUI 在无新导出时仍使用既有 C++ MP 规则。不要再把旧 v10 的 raw 0x73A4 补丁施加到新 DLL。

## 脚本加载与证据

加载单文件 `lua115/init.lua`，支持 base/table/string/math；不开放 OS/IO/package、任意内存或客户端对象指针。初始化成功后原子替换 VM；失败保留旧 VM。脚本上限 256 KiB，VM 上限 8 MiB；原生 MP 回调使用每20000条指令触发的预算，异常/非法返回将本代 MP 回调停用，成功重载恢复。

更新 `lua115/reload.request` 修改时间可请求重载，也可由已有原生调用者调用 RequestDNFLuaReload。重载只替换规则与回调，不重建已加载的 SKL 对象。

`lua115/bridge.log` 记录版本、重载与首个 MP 结果送达；根 `日志/装备说明.jsonl` 记录 MP 适配器安装。隔离测试和字节核对分别证明桥接控制流与当前二进制兼容，游戏操作与实际效果由用户正常启动验收。

## 冴手逐HIT恢复（2026-11-01）

DNFUI已移除5D0E250技能使用与5790070状态查询hook，DNFLua的skill-data／skill-state恢复原有完整原生body／prefix检查。DNFUISaeteNativePrefix及其校验副本特例均退出，无需为逐HIT生成共同拥有技能状态入口。构建入口只编译，不执行测试或启动游戏。
