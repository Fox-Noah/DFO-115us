# 中文输入支持（qol.chinese-input-probe 2.0.4）

这是有诊断日志和门禁修正的中文输入插件，实际会修改进程内 API 接线、门禁和输入消息行为。它由明确开启的客户端模组框架加载，文件位于 `.115us-mods/ChineseInputProbe.dll`。宿主和中文插件默认关闭，由 DNF_Start 模组页选择；缺失或非法 plugins.json 不加载。

2.0.4 适配现役脱壳 PE：不再扫描旧 Themida 固定槽区，而从当前主模块的 PE 导入描述符、OriginalFirstThunk 名称和 FirstThunk 指针取得实际 IAT 槽。API 名称和原函数指针都符合才修改，异名、异指针、越界及已修改项均跳过。

现役静态核收表明，IME 门禁 RVA 0x6F22469 调用 thunk 0x8A6EDCA，其 `FF25 38747100` 指向 IAT RVA 0x9186208，导入 API 是 `ImmGetIMEFileNameA`。旧2.0.3只有W包装，不能覆盖此消费者；本版补齐A包装，在主模块需要时给出同样的传统IME白名单文件名，系统模块照原样转发。门禁0x6F22400及布局写入0x6F23070的原生字节守卫仍匹配现役文件；运行时每次安装仍先核对原字节。布局写入钩子的500ms尝试使用独立计时，修复被200ms槽核收计时持续重置而从不安装的问题。

保留既有2.0.3功能：传统HKL/IME文件名/ImmIsIME门禁、取消组字拦截、候选窗定位、窗口消息与组字日志及可选上屏桥接。配置 `chinese-input.ini` 在插件自身目录，缺失才创建，用户既有开关继续读取。`fix_slots=1` 现在表示按PE命名IAT接线，不表示Themida扫描。诊断日志为同目录 `chinese-input-probe.log`。ModStart同步创建观察线程后返回；返回成功不等于输入效果已通过。

正式构建：`build-probe.cmd [隔离输出目录]`，输出 `ChineseInputProbe.dll`，x64 /MT，使用本机D盘VS2022 BuildTools。`iat-test.c`直接复用正式代码，在独立内存PE中核收名称/原指针/边界/幂等和A版主模块与系统转发，不装系统hook、不运行游戏。

当前技术证据不代替实机。用户下次从普通 DNF_Start 入口开启框架和中文支持后，在聊天/角色命名输入界面测试中文切换、组字、候选窗和一次上屏，再检查英文及重复字。失败提供操作与插件/宿主日志。全部客户端启动、操作和退出由用户执行。
