# 115US 常驻闪退日志

每次用户正常启动 `DNF_Start.exe` 后，`DFO.exe` 经 `DNFLog.dll` 转发原 `DNFLua.DirectInput8Create`，并自动安装被动异常记录器。独立装备说明前端安装时，链路为 `DFO.exe → DNFUI → DNFLog → DNFLua`；记录器及其收据仍由本组件拥有。唯一日志为客户端根目录下的 `日志/客户端闪退.jsonl`；已有日志持续追加，任务不另建转储组件或切换日志路径。旧任务取证材料保留原证据身份。

记录器保存 UTC 时间、PID/TID、异常码和地址、故障模块/基址、寄存器、最多 64 个栈字和 32 层原生展开帧。访问违规附读写类型与访问地址；少量格式串仅作格式故障取证。非法指令、整数除零和MSVC C++异常`0xE06D7363`也记录。C++记录为`cpp_exception`，带有界原始参数；可读x64 EH元数据时附`cpp_type`，标准异常对象可读ASCII消息时附`cpp_message`。不调用异常对象的虚函数，损坏或不支持的数据只保留原始现场。C++ 与原生异常分别计数，每进程最多记录 32 条 C++ 异常与 256 条原生异常。超额时各写一次 `cpp_capture_limit_reached` 或 `native_capture_limit_reached`。首次机会异常可能被客户端处理，单条记录不等于最终闪退。

正常启动链的 `channel_probe.py` 在用户客户端退出后，经 `client_crash_log.record_client_exit` 将真实退出码和会话日志目录追加到同一个文件。终止、快速失败、栈耗尽等未进入被动处理器的退出仍可留退出摘要；没有客户端退出码时明确记为 `observer_exit`，不会伪造故障位置。日志不是完整内存 dump，不能恢复所有对象状态。

## 维护入口

- 源码：`CrashLogger115.cpp`。记录器返回 `EXCEPTION_CONTINUE_SEARCH`，不吞异常、不改变成就或购买行为，也不附加调试器。
- 构建：`Build-CrashLogger.ps1`。独立测试程序验证异常派发、真实写访问违规、真实可捕获`std::out_of_range`、损坏C++元数据的有界读取、完整五参数转发及日志不可写时仍保持派发；普通及64KiB保留栈均验证C++记录。不加载游戏，不向CRT派发刻意损坏的C++异常记录。
- 异常回调及安装/提示记录缓冲驻留模块数据区，分别由原子守卫独占，不在故障线程栈上分配大缓冲。正式构建还验证64KiB保留栈线程的安装、访问违规记录、继续派发和卸载。2026-10-04初版的约96KiB异常回调栈帧会在小栈线程上引发次生崩溃；隔离夹具修复前0xc0000005且无日志，修复后通过（原取证记录随任务区于2026-10-11归档清理，现役状态见[现役基线](../../知识区/01_现役基线与指纹.md)）。该组件缺陷证据不替代游戏实际根因与恢复验收。
- 退出摘要测试：`python -X utf8 test_exit_log.py`，用隔离目录验证异常/正常/未知三次会话追加到同一文件。
- 安装/检查/恢复：`python -X utf8 deploy.py check|install|revert`。写入操作必须带当前 `--expect-exe-sha256`，先证明客户端已退出。安装仅替换当前 EXE 的 12 字节导入名称及本组件 DLL；原始名称、偏移、哈希和部署状态固定保存在 `deployment.json`。
- 已安装 `DNFUI` 前端时，本入口支持 `check` 和下述独立 `update`：核对 tooltip90 独立收据、前端 DLL 摘要及 `DNFUI → DNFLog → DNFLua` 转发入口，并核对现役 logger 的收据与 DLL 归属。日志组件的 `install/revert` 会明确要求先通过 [tooltip90 部署入口](../tooltip90/README.md) 恢复前端；独立 `update` 保留导入槽及前端 DLL，只更新日志 DLL 和真实依赖收据。
- 从临时 `Diag115.dll` 迁入时，额外传该组件准确的 `--legacy-receipt`；只在 EXE/DLL/原字节都匹配时迁入并移除本任务旧 DLL。既有 `DNFLua.dll`、`dstr.dat` 和其他 EXE 字节保留。
- 若替换了 EXE，共享 `directinput_import.py` 从当前 `DirectInput8Create` descriptor 的 Name RVA 解析真实12字节名称槽，支持 `DNFLua.dll` 与脱壳后的 `dinput8.dll` 入口。安装将真实入口写入收据 `original_hex`，不沿用旧文件偏移；恢复 `revert` 保留固定日志，并只还原收据记录的12字节。

日志、部署收据、构建缓存为本机材料。源码与调用契约由本目录维护；异常记录及实际游戏验收由用户正常启动后产生。AI可读取证据继续修复，不主动启动或操作客户端。

## 2026-10-12 可选中文模组接线

DirectInput8Create 从PE导出转发改为同签名的薄wrapper：第一次调用使用 InitOnce 从DNFLog自身目录解析本包DNFLua.dll的原入口，并且仅在 `.115us-mods/plugins.json` schema 1有效且hostEnabled=true时同步启动 ChineseLocalization。其余五参数、返回值与调用前LastError原样传给DNFLua；宿主关闭、清单缺失或非法时不加载宿主/插件。实际清单合同见相邻 [宿主文档](../client-host/HOST-README.md)。日志安装、关注异常、小栈静态缓冲和EXCEPTION_CONTINUE_SEARCH保持；没有重建DNFLua v11。

构建入口新增可选 `-OutputDir` 隔离输出；内含DNFLua.dll是五参数转发测试oracle，严禁部署。候选DNFLog.dll单独交主控部署；原异常派发/不可写日志/64KiB线程和模组清单夹具是独立进程技术观察，不是客户端实机。

## 已安装日志DLL的独立更新

`deploy.py update --candidate <已验证DNFLog.dll> --expect-exe-sha256 <当前EXE摘要> --expect-module-sha256 <候选摘要>`仅原子更新当前收据拥有的DNFLog及依赖收据；现役DNFUI前端、DNFLua和EXE字节保留。允许既有导出转发和本轮实际五参数转发夹具验证的DNFLua wrapper，wrapper的实际摘要与收据必须相符。更新不运行或停止客户端，观察到客户端仍在运行则不写入。`check`和tooltip90的`check`共用此合同读取器；新的日志DLL不要求撤销装备说明前端。
