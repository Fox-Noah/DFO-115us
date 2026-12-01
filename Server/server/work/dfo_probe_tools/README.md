# 启动桥与原生探针

`channel_probe.py`调用本包原生`dfolauncher.exe --host-client`；`client_crash_log.py`记录该会话的退出结果。这两份脚本与`probe.exe`属于发布时保留的运行依赖。

源码整合包同时保留`probe.cpp`和`Build-Probe.cmd`，来自同一删除前原件。需要修改探针时，在x64 Visual Studio开发者命令行中执行构建脚本；输出为`probe-rebuilt.exe`候选，不自动启动游戏，也不自动替换现役`probe.exe`。

此目录属于服务端启动链，不是客户端补丁制作目录；DLL和EXE补丁定义统一在项目根`补丁合集/`维护。个人会话、日志和存档不随源码包发布。

旧增量修复BAT及 `maintenance_windows.ps1` 已由根GUI存档升级工具替代并退役；当前明文执行作者见 [save-repair](../../../../工具区/save-repair/README.md)。本目录仍保留原生启动所需 `channel_probe.py`、`client_crash_log.py`、`probe.exe` 与共有默认设置作者，不作为旧档修复入口。
