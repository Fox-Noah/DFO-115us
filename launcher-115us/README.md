# DNF_Start 源码

v3.5.5 将目录缓存准备接入窗口空闲阶段。`cache_warm.go` 启动所属的 prepare-only 任务，点击开始、重启服务端或关闭窗口时收尾。已发布缓存供实际启动使用，未完成文件随暂存目录清理。准备模式在打开存档前结束。进度继续显示实际完成阶段。[实施记录](../../知识区/维护记录/启动延迟与词条句号_20261109/调查与实施.md)

v3.5.4 修正复用会话目录时进度停在 26% 的问题。`main.go` 按各自日志的修改时间定位活动会话，错误汇总同样按实际日志活动选择。[续修记录](../../知识区/维护记录/启动进度26停滞_20261108/调查与实施.md)

现役源码归 `Server/launcher-115us`，成品位于客户端根 `DNF_Start.exe`。GUI 背景、三按钮、托盘、进度、日志与 CLI 保留。`main.go` 编排，`app.go` 管状态，`gui.go`/`ui.go`/`window.go` 绘制，`proc.go`/`ports.go` 管镜像归属，`storage.go` 按驱动检查存档，`data_refresh.go` 接 PVF 消费者刷新。

v3.5.3 的状态复核从后台单次读取网关候选段，结果以操作代次校验。窗口线程复用尺寸相符的背景和帧缓冲，只在界面变更时重画控件。退出按本包网关、编排器与存储进程判断是否收尾，无会话时直接关闭。见[窗口响应与退出实施](../../知识区/维护记录/启动器窗口响应与退出_20261104/实施与交付.md)。

主页“模组管理”进入同一 GDI+ 窗口内的管理页，由 `mod_manager.go` 负责配置与依赖、`mod_manager_gui.go` 负责绘制。只展示“客户端插件框架”和“中文输入支持”及中文用途，默认全部关闭，不新增、扫描、下载或更新其他模组。加载顺序固定为 1 框架、2 中文输入；启用中文输入自动启用框架，关闭框架同时关闭中文输入。勾选后点击“保存设置”持久化，返回或 Escape 放弃未保存的修改。游戏运行时可以保存；设置在下次游戏启动生效，不修改当前已载入 DLL。

管理器与客户端宿主共用客户端根 `.115us-mods/plugins.json`，不写入启动器的 `DNF_Start.json`。规范配置如下：

```json
{
  "schema": 1,
  "hostEnabled": false,
  "recurse": false,
  "autoDiscover": false,
  "plugins": [
    {
      "name": "中文输入支持",
      "path": "ChineseInputProbe.dll",
      "enabled": false,
      "entrypoint": true
    }
  ]
}
```

`hostEnabled` 控制“客户端插件框架”，插件列表只允许上述一项，`enabled=true` 必须同时 `hostEnabled=true`。文件缺失视为全部关闭，读取不自动创建文件；保存采用同目录临时文件写入完成后替换。格式错误、缺字段、未知字段、其他插件、自动发现、递归扫描或依赖冲突在管理页显示中文错误并禁用勾选/保存；用户明确点击“重置为全部关闭”才能替换错误文件。宿主负责按同一配置拒绝非法输入并控制真正的加载行为。

已有配置与绘制夹具仅供用户回报相关 BUG 后定位使用，不是构建与交付要求，不例行运行。离线预览使用 `DNF_LAUNCHER_PREVIEW_DIR` 指定 PNG 输出目录，默认 `build/preview`；预览不代替用户启动器交互或客户端实机验收。

模组行使用常规固定视口和内容列表（`mod_manager_scroll.go`），按一个垂直偏移绘制并裁剪，窗口和页内其他控件不随列表数量改变。内容溢出时显示垂直滚动条，支持鼠标滚轮、滑块拖动及轨道点击翻页；鼠标行命中同时应用滚动偏移和视口裁剪。当前两个获准项目正好适配视口，滚动条隐藏。列表渲染可接收不同数量的数据行；仅离线测试夹具提供多行，不影响严格的两项批准清单，不新增、发现、更新或下载模组。测试覆盖数量变化、滚动上下界、100%/150% DPI命中、窗口鼠标路由，另输出多行列表顶端/中部/底端预览。

SQLite 启动链为 `Server/server/work/dfo-lan/scripts/launch_local.py` → `bin/dfolauncher.exe launch --server-only`；客户端链为 `Server/server/work/dfo_probe_tools/channel_probe.py` → `bin/dfolauncher.exe --host-client`。脚本接收 `--server-only`，客户端由用户操作正常 GUI 启动；旧 PG 模式保留 probe.exe 检查。

服务端会话绑定真正的启动所有者：`launch_local.py` 在就绪后退出前，通过 `--owner-pid` 将其调用者（正常 GUI 路径为 `DNF_Start.exe`）传给原生编排器；直接执行 `dfolauncher launch` 则默认绑定调用它的父进程。原生编排器在启动任何网关前打开所有者进程句柄并建立不继承句柄的 Windows Job，自身及后续子孙属于该 Job。所有者退出会结束会话整组；原生编排器正常退出、崩溃或被强制结束时，系统关闭 Job 的唯一句柄并回收后代。使用进程句柄等待，不轮询 PID；所有者不存在、已退出或 PID 被复用时拒绝启动。`--check` / `--dry-run` 不建立 Job。

GUI 收进托盘时所有者仍在，服务端继续运行；“停止并退出”仍先走现有按包路径停止链。原生 `--server-only` 收到 Ctrl+C 或取消时会显式结束并等待网关，不依赖被隐藏的网关收到控制台信号。`internal/launcher/session_lifetime_windows_test.go` 使用隔离的测试进程和回环端口验证正常退出、强制结束编排器、所有者正常/强制退出、中转脚本退出、Ctrl+C 与取消，并核对端口释放、同名对照进程继续运行；不启动游戏客户端。

启动进度（v3.5.2）覆盖内部装载全过程：环境检查与清理到26%，随后按数据源、物品/角色/任务/装备、城镇与地下城、各奖励与副本规则的真实完成标记推进到93%；本包网关监听就绪才到94%，进入客户端启动阶段到96%，确认客户端进程后到100%。`boot_progress.go` 的步骤表对应 `gamedata.PreparePVFCatalogs` 的消费顺序，每个步骤使用独立的百分比检查点。缓存命中/未命中、告警、重复行和未写完的行不挤占后续步骤；冷热缓存走到同一完成步骤时百分比相同。文字显示最近完成项或真实的缓存重建状态及累计等待秒数；百分比表示启动阶段完成度，不是剩余时间估算。旧日志通过当前会话目录和日志修改时间隔离。离线测试覆盖装载中期日志泛滥、77%后各域继续推进、冷热缓存、部分行和陈旧日志，并以正式绘制函数生成84%预览；实际启动与等待体验由用户验收。

启动等待不设计时器上限（2026-10-17 起，此前的 startup-policy.json / --startup-deadline / 内层轮询计数全部移除）：每段等待只以真实信号结束——就绪文件或端口出现、子进程退出、客户端拉起链全灭、占用端口的本包进程释放。人工中止通道是窗口关闭（操作进行中按停止本地环境并退出处理）。

`runtime/storage/local.json` 的 `driver=sqlite` 只依赖本包 7001 网关与有效 `sqlite_path`；相对路径按 **local.json 所在目录**解析。首次创建由启动脚本负责，已有存档不得覆盖；主库缺失但存在 WAL/SHM/journal 或旧 pgdata 时拒绝建立替代存档。存档路径不自动改写。`--init-store` 显式调用 `bootstrap_local.py --driver sqlite --sqlite-path ABS`，仅允许不存在且无旧状态的新库。缺省 driver 且已有 sqlite_path 时按 SQLite；缺省 driver 的旧 PG 配置及 postgres/postgresql 继续使用旧 PostgreSQL/Redis 依赖与端口（需要相应旧服务端启动链）。SQLite 模式不启动、停止或清理 PG/Redis。

开始游戏、重启、清理与收尾只匹配本包目录和镜像名称。端口被包外监听者占用时报告端口、PID、镜像路径并保留该进程；包外监听不能当作就绪。Redis 优雅关闭也先确认该端口由本包 Redis 持有。

“更新服务器数据”调用 `scripts/refresh_server_data.py --storage-config ABS --client-dir ABS --server-binary ABS`，由脚本连接当前网关的 `/data/refresh`，刷新已接入的 PVF 装备消费者并保留客户端。stdout 为 NDJSON：`kind=progress` 带 stage，`kind=error` 带 error，`kind=complete` 带 result（mode/message 以及可选 generation/registered/changed/removed/reused/parsed）。只有完成回执、成功退出、7001 本包网关就绪同时成立才显示完成，不调用退役 JSON 生成器，不按历史 PVF 哈希拒绝当前数据；本按钮不声明刷新全部脚本机制。

正式构建：`build.cmd [输出EXE] [客户端根]`，以现役图标生成资源对象并执行 Go build，候选构建传两参数，构建不启动 EXE。构建入口已删除 test/vet 调用与开关。测试禁令与交付尺度统一沿[检查与验收](../../AGENTS.md#实施与判据)。
