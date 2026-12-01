# 客户端模组框架（qol.client-host 1.2.0）

现役客户端已经脱壳，实际链是 `DFO → DNFUI → DNFLog → DNFLua v10 → 系统 DirectInput`。旧 dinput8 代理不再负责调用宿主。DNFLog 在第一次 DirectInput8Create 调用中读取开关，先启动宿主，再原样转发到本包 DNFLua；异常日志代码保持原行为。不改 DFO、DNFUI 或 DNFLua。

`ChineseLocalization.dll` 位于客户端根，仅在有效清单的 `hostEnabled=true` 时加载。宿主只启动一个允许插件：`.115us-mods/ChineseInputProbe.dll`。默认全关，缺失或非法配置均不加载；没有自动扫描、递归、隐式依赖或额外插件入口。

配置由 DNF_Start 的模组管理页维护，DLL 只读取。路径为客户端根 `.115us-mods/plugins.json`：

```json
{
  "schema": 1,
  "hostEnabled": false,
  "recurse": false,
  "autoDiscover": false,
  "plugins": [
    {"name": "中文输入支持", "path": "ChineseInputProbe.dll", "enabled": false, "entrypoint": true}
  ]
}
```

全部五个顶层字段及四个插件字段必填，类型必须正确，重复或未知字段拒绝。`plugins`必须只有上述一项，名称固定为“中文输入支持”；仅启框架时也保留该项并设置`enabled=false`。中文输入开启而框架关闭属于非法配置。`recurse/autoDiscover`必须false，`entrypoint`必须true。UTF-8中文名称和JSON Unicode转义均支持；插件路径不能换成其他DLL或子目录。

执行顺序是宿主初始化 → 同步调用中文插件 ModStart → 返回 → DirectInput 原转发。插件 ModStart 创建它自己的观察线程；入口返回成功表示启动请求已受理，不表示全部 hook 已安装或游戏效果已通过。宿主和转发入口均 InitOnce，每个进程只启动一次；设置变化在用户下次启动时读取。

宿主仍导出 `GetPlugin`、`GetPluginCount`、`GetPluginNameAt`、`GetHostVersion`（ABI 1.2，0x10002）。名称使用清单的中文名，`GetPlugin("ChineseInputProbe")` 也可取得句柄。`client-host.log` 写宿主自身目录；中文日志写插件自身目录。

正式构建：`build-host.cmd [隔离输出目录]`；不带参数写 `dist`。使用本机 D 盘 VS2022 BuildTools，x64、/MT。DNFLog 的正式入口是相邻目录 `client-crash-logger/Build-CrashLogger.ps1 -OutputDir <目录>`。旧宿主包单独落位不会接通现役链，必须配套本轮 DNFLog。

有界技术验证：`Test-ClientModChain.ps1 -OutputDir <已含host/probe/logger候选的目录>`。它使用独立 chain-test.exe、转发 oracle 和无游戏行为的插件夹具；不启动客户端。清单开关、同步入口、零自动发现、转发/LastError/只启动一次均可由此判断。中文候选 DLL 的真实 hook 命中、聊天输入、候选窗、上屏与异常由用户正常 DNF_Start 入口实机确认。
