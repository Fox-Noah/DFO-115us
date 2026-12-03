# 115US 启动器

在本目录运行 `python run.py` 打开桌面窗口。Vue、JavaScript 和 CSS 通过 Vite 热更新，Rust 文件变化由 Tauri 重新编译。首次运行会安装 npm 依赖。

- 桌面开发需要 Node.js 22.12+、npm、Rust/Cargo、MSVC C++ 构建工具和 WebView2。
- `python run.py --web` 仅运行网页，地址为 `http://127.0.0.1:1420/`。
- `npm run build` 构建前端，`npm run tauri -- build` 构建独立桌面程序。

`src/features/` 按业务拆分页面、状态和模拟数据，`src/shared/` 放通用界面组件，`src-tauri/` 管理桌面窗口与本机辅助进程。启动器账号、游戏启动和 MOD 设置仍使用模拟数据，GM 工作区使用现有 115US GM 后台。

主题由 `src/features/theme/` 维护。`themePalette.js` 定义预设和颜色转换，`useThemeStore.js` 管理偏好、持久化和跨窗口同步，`theme.css` 定义供组件使用的 CSS 变量，`ThemeControls.vue` 提供外观页的主题控件。新增主题预设只需修改色板。窗体将主题变量和毛玻璃变量分别绑定到根节点，壁纸和毛玻璃设置仍由外观与设置模块管理。

## GM 时装搭配

在启动器选择 115US 客户端的 `DFO.exe` 后进入「GM 工具」。桌面壳自动启动同包 `DNF_Start_UI/gmtool-backend.exe`，账号和角色来自后台，连接凭据留在 Rust 进程中。页面只调用版本适配器，不读取连接地址或凭据。失败原因显示在底部状态栏，可从工作区或「GM 设置」重新连接。浏览器预览不启动本机后台。

试穿按页面所选预览职业生成默认角色外观。左列筛选和试穿单件，中间播放分层动画，右列套用游戏套装或个人预设。清单只用于预览，个人预设保存在启动器本地。界面通过现役 Go GM 的只读 API 取得目录、套装和各帧图层，未改动原有合成规则。

`src/features/gm/gmPages.js` 登记工作区页面。`src/features/gm/adapters/` 封装版本调用，`src-tauri/src/gm_host.rs` 管理本机进程和受限的 115US API 转发。角色、背包和发放等写操作通过原后台校验，需确认目标；审计原因由工具按操作名称自动填写。当前工作区尚未接入参考程序的 DLL 副本难度页。
