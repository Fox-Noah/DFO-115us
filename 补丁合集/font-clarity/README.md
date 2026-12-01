# 默认字体按目标字号光栅

现役默认font0在native启动callback中注册固定11px、multiplier2、threshold14。字形缓存policy1且请求>=14时，实际光栅11，再按requested/11缩放advance、offset和quad。字号12/13未达到门槛，不受这条固定策略影响。

2026-10-11已经部署并回读为`0,1,14`，现役DFO SHA`dcad2df18d25b341a9fe8dbce1ee64ec0eabc93f9e9e04ca2fff971b37de1842`；本段原策略描述的是本轮修复前态。两字节精确写入及其它字节保全证明见[部署收据](deployment.json)，完整模块配套回读见第八轮回读（历史记录当前不可用）。

只把启动调用的两个BYTE立即数`2→1`、`11→0`改为策略`0,1,14`。fixed0使字形和高度消费者保ratio1/真实requested；multiplier1避免剩余atlas倍增。该调用在两个新字形缓存创建后、首次lookup前执行，磁盘补丁不依赖DNFUI异步安装时机。不替换Fonts、不改字号/字体族/halftexel或其它字体策略。

`patch.py check/apply/revert --expect-exe-sha256 <现役摘要>`只拥有RVA700C31F与700C327两个字节；23B上下文守卫及当前PE映射定位，写后整文件摘要与仅替换这两字节的预期一致。无完整EXE/PVF/sk副本。apply/revert要求本包客户端已由用户退出；复用tooltip90的精确镜像查询，不控制进程。

revision8的tooltip90含修复后启动字节守卫，先应用本组件再更新模块。恢复两个字节必须配套能接受原策略的模块或重新构建相应守卫；单独revert会使revision8严格守卫不满足，不能视为可继续运行的完整回退。

## 2026-10-14 冲突实际发生并已收敛

上面第 11 行的告警不是假设，10-13 被另一条并行字体线触发过一次：

- `../font-cn-align2/` 的 `P3-raster-cn`（2 条）以「国服与原版都是 2 / 0x0b」为由把本组件
  的两个字节回退成 `02` / `0b`。EXE 变成 `166deb31…`。
- 后果：`../tooltip90/` 的 123 条启动守卫第 `0x700c31d` 条不匹配，
  `日志/装备说明.jsonl` 在 16:50:57 / 16:54:18 输出 `guard_failed native-bytes-rva-0700c31d`，
  90CN 装备说明组件**不再安装**（此前的 16:03 会话还是 `installed revision=9`）。
- 离线复核（`知识区/归档/任务区必要原证/百科辞典文案与飘零图标_20261014/work/guardcheck.py`，按 PE 节表把 RVA
  映到文件偏移后逐条比对）确认：**123 条里只有这一条失败**，差异正是本组件拥有的两个字节。

收敛动作（10-14）：

1. 用本目录 `patch.py apply --expect-exe-sha256 166deb31…` 恢复两字节；现役 EXE =
   `96998e24757387906886c3d9a7f4d81be92101ac0cd42cbb2267eaee561fad21`，
   `check` 回读 `state=applied`、`startup_policy=[0,1,14]`；
2. 逐条复跑守卫脚本：**FAILED guards = 0 / 123**；
3. 把 `P3-raster-cn` 从 `font-cn-align2/manifest.json` 移出（保留在 `superseded` 段），
   使该模块 `apply` 不再回退这两个字节，冲突不可再无声复发。

**字节归属规则**：RVA `0x700C31F` / `0x700C327` 由本组件独占（本 README 首句即为该声明）。
任何想要它们变成国服值 `2` / `0x0b` 的改动，都必须同时重建 tooltip90 的匹配守卫并重新部署
`DNFUI.dll`，不能只改这两个字节。

静态链、当前样本、恢复字节及glyph被动采样见本轮字体证据（历史记录当前不可用）。技术部署不证明实际清晰度；12/13字形的实际字号、光栅和采样继续由用户运行数据区分。
