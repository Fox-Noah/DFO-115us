# PVF 命令行工具

当前Pvf110查询、定向导出与写回CLI，随包提供框架依赖的运行文件和对应CLI/Core源码。运行DLL需要.NET 10运行时，编译需要.NET 10 SDK。它不是游戏启动依赖。

从发布根目录执行：

```powershell
dotnet ./工具区/pvf-cli/Pvf110.Cli.dll help
```

实际读取或写回前，从发布根目录指定本包文件：

```powershell
$env:PVF_PATH = (Resolve-Path ./Script.pvf).Path
$env:PVF_SKDAT = (Resolve-Path ./sk.dat).Path
$env:PVF_CLIENT_EXE = (Resolve-Path ./DFO.exe).Path
$env:PVF_OUTPUT_DIR = Join-Path (Get-Location) '任务区/PVF'
```

用CLI的list/search定位目标，用decompile或明确清单的batch-decompile-script导出当前要改的条目，用write/batch-write/inject-int等按实际命令帮助写回，再部署CLI输出并回读。不得全量导出PVF或一级根目录；不创建运行归档的备份。路径、格式与选项先以CLI帮助及.agents/skills/dnf-pvf-operations为准。这里未附带作者的script解包树。

CLI源码为source/cli/Pvf110.Cli/Pvf110.Cli.csproj，引用同树SourceLibraries/Pvf110.Core及其实际需要的PvfAlgorithmHelper.cs；没有GUI依赖。既有服务端内置dfo-tool的pvfinspect等命令也可查询，但不提供同等写回能力。
