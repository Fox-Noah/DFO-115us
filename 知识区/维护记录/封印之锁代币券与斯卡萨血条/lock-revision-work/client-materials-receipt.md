> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/封印之锁代币券与斯卡萨血条/lock-revision-work)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 客户端材料消费者交接

原始目标：保留用户截图中的 Lost 宝藏窗口和开启动作，只将封印之锁 896 的开启费用改为正式 STK 声明的稀有灵魂 10099773 × 100。没有恢复旧工厂补丁、普通 booster 替代入口或独立红 X 美术路线。

## 本职责修改

- `补丁合集/sealed-lock/sealed_lock.h`
- `补丁合集/sealed-lock/sealed_lock.cpp`
- `补丁合集/sealed-lock/guards.h`
- `补丁合集/sealed-lock/README.md`
- `补丁合集/tooltip90/Tooltip90.cpp`：include 和一处安装接线，在 SoulSidebar 前。
- `补丁合集/tooltip90/build.ps1`：正式 DLL 编译源加入 sealed_lock.cpp。

没有修改 native_hooks.cpp、custom_option_data.h、Go/STK/NPK、现役 EXE/DLL，没有 Git 提交。接手时 Tooltip90 的 custom_option_data.h 及服务端多处已有未提交内容继续保留。

## 已实现

四个 MinHook 包装器：无参 bool CanOpen `141949180`，单 this/64 位返回 WindowProc `1440F4E40`，普通背包 Slot(inventory,id) `145AD55B0`，四参/64 位返回 Dialog `14668C520`。费用数量只取定义 `+9E4`，名称取 `14500A970`。普通包正式 ID/旧别名与账号品质魂槽 371 真实数量求和。

选项依据当前 PE 的 `1419502C2`：读取 controller+1F8 的控件，再调 `1421B2820` 取得选项 0/非 0，随后读取 +1A8/+1D8 ItemControl 的模板 ID；没有把 +1F8 当 int，也没有对 UI 控件调用物品数量虚函数。

仅 896 的材料槽 lookup 精确返回地址 `141950308` 返回 -1；原 sender 后续无材料槽负数拦截，`141950376/37D` 会写出 FFFF。其他调用全部转发。选中其他箱子时 CanOpen 原样。

现有费用控件显示正式材料名×count、持有数及原生足够/不足颜色。KeyHave 已有原生 MultiMark（文字 `X `），独立审核指出双乘号后已将 KeyCount 改为纯数字并沿用该 MultiMark。两个固定钥匙图标仅 896 隐藏；控件位置、尺寸、窗口、资源不改。每次原处理前恢复上一帧原生文字/颜色/可见快照；以当前控制器持有指针判定窗口控件仍属于本次窗口。FindControl 取得的右图标引用使用原生引用块释放器归还。

两处原缺钥匙购物弹窗仅在 896、window=995、arg3=0、arg4=30100 时转原生 B3B 纯告知；其他 popup 原样。B3B 文字指针使用进程期稳定存储，避免原管理器延迟建窗引用临时字符串。

## 定点回读

当前 `DFO.exe` 26 处精确 ByteGuard 保存在模块 guards.h，完整字节及决定性汇编保存在同目录 `client-native-slices.txt`。关键原段包括四个 hook 入口、普通 owner 树计数、定义两个字段、选项与源槽、材料槽调用、CMD208 两个 u16 writer、文字/颜色赋值、账号魂 owner、图标可见状态读写、两处缺钥匙调用及原生 B3B 调用先例。

`145AD9120` 完整 145AD9120–145AD92C4 的当前 PE 原段只访问传入 owner 的 +80 模板树，只调用物品虚函数和 145ADA8E0 树迭代器；没有读 CD0 或切账号 owner，因此不会自动把账号魂再计入普通包。账号槽返回的真实 item 采用原生 vtable+E0 数量合同。

`14500A970` 返回 NUL 结尾 wchar 指针：14500A9A1 将 RAX 定位到定义+1F0 的 wstring；14500A9A7/A9AC 检查容量+18 是否小于8，长串分支14500A9AE将首qword解引用为字符缓冲地址再返回，短串分支14500A9DE保留内联缓冲地址返回。原生消费者141951A4B调用后直接将RAX置入文本setter的RDX（141951A50），随后调用控件vtable+2B0；没有返回wstring对象/引用或要求调用方释放。

## 证据与待续

已完成：源码修改、共享差异保护、当前 PE 定点机器码与调用合同回读。未执行任何测试、fixture、lint、vet、正式构建、部署、游戏启动或操作；本职责未占用 IDA。原型和额外对象证据由独立设计职责提供，再以当前 PE 定点核收。

主控已在 KeyCount 双乘号小修后重新完成 Tooltip90 正式构建，并经正式 update 入口部署到项目根 DNFUI.dll；模块SHA256为`e9e35c6bca3bed7a362080f59dafd7850d0f7818ec634245108e1991aa857ebf`。服务端 CMD208 与最终费用 STK/PVF 也已正常部署。客户端 runtime hook 安装、窗口实际刷新、开包扣料/奖励和其他箱切换尚未由游戏实机观察；最终由用户手动验收。
