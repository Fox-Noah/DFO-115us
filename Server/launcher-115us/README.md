# 115US 启动器

在本目录运行 `python run.py` 打开桌面窗口。Vue、JavaScript 和 CSS 通过 Vite 热更新，Rust 文件变化由 Tauri 重新编译。首次运行会安装 npm 依赖。

- 桌面开发需要 Node.js 22.12+、npm、Rust/Cargo、MSVC C++ 构建工具和 WebView2。
- `python run.py --web` 仅运行网页，地址为 `http://127.0.0.1:1420/`。
- `npm run build` 构建前端，`npm run tauri -- build` 构建独立桌面程序。

`src/features/` 按业务拆分页面、状态和模拟数据，`src/shared/` 放通用界面组件，`src-tauri/` 管理桌面窗口。账号、启动进度和 MOD 设置使用模拟数据。GM 工具保留独立工作区，等待接入 Go 服务。

主题由 `src/features/theme/` 维护。`themePalette.js` 定义预设和颜色转换，`useThemeStore.js` 管理偏好、持久化和跨窗口同步，`theme.css` 定义供组件使用的 CSS 变量，`ThemeControls.vue` 提供外观页的主题控件。新增主题预设只需修改色板。窗体将主题变量和毛玻璃变量分别绑定到根节点，壁纸和毛玻璃设置仍由外观与设置模块管理。
