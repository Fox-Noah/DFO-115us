> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# GBF尺寸与元素颜色改版：Git协调

## 2026-10-29 开工远端检查

- 现役目录：`./Server`；分支 `master`；HEAD `7cca771194ec6f31f74b79ed9732583884c1920f`。
- 原始上游：`https://gitgud.io/fuckworld/115.git`；正式参考目录执行 `git fetch --filter=blob:none --no-tags origin main` 成功；上游仍为 `3840db8a87240d9b3e43a6f5c04cecf83f82812d`，相对 fetch 前无新增。
- 正式参考目录：`./上游参考`；分支 `skills-port`；HEAD `02c7bccb71bc01a71a619f272539c01fa5c076d2`；相对最新 `origin/main` 独有 2 提交、落后 0。原有未跟踪 `client-script-bridge/`、`launcher-115us/` 保留。本轮未修改参考文件。
- 自有远端：`https://github.com/KamishiroRei/DOF115.git`；现役目录执行 `git fetch --filter=blob:none --no-tags origin master` 成功；`origin/master` 仍为 `f63638aad907646dbe6cc7d65bf02f3c2327089d`，无新增。
- 已发布内容：现役 HEAD 与自有 `origin/master` tree 均为 `44be0d0290f35fda5e684c8c2e430835a67d6eaf`，跟踪内容一致。承接既有 GitHub 当前 tree 发布路线，后续发布继续以最新自有远端为 parent 普通快进推送，并回读 tree。
- `upstream/main` 不是现役 HEAD 的祖先（本轮只如实登记既有提交图，不由此推断纯净内容缺失）；本轮原始上游无新增，不制造额外整合提交。

## 保留的范围外工作

- `server/work/dfo-lan/internal/cashshop/wardrobe_current_test.go`（已修改）
- `server/work/dfo-lan/internal/dungeon/session.go`（已修改）
- `补丁合集/mp-stamina/tests/test_scale_mp.py`（未跟踪）

以上文件未暂存、未提交、未覆盖。

## 发布归属与下一步

本任务仅 Git 协调执行者操作现役索引、提交与发布。主控交付精确文件清单及构建/部署结果前，不提交正在制作的内容。未启动游戏客户端或启动器。

## 本轮允许出站范围（主控明确，尚未提交）

- `补丁合集/gbf-damagefont/README.md`
- `补丁合集/gbf-damagefont/element_bridge.cpp`
- `补丁合集/gbf-damagefont/element_bridge.h`
- `补丁合集/gbf-damagefont/gbf_damagefont.cpp`
- `补丁合集/gbf-damagefont/gbf_damagefont.h`
- `补丁合集/gbf-damagefont/guards.h`
- `补丁合集/tooltip90/Tooltip90.cpp`
- `补丁合集/tooltip90/build.ps1`
- `补丁合集/monster-level/monster_level.cpp`

初查 3 份既有文件仅 GBF 安装接线、两个 CPP 构建输入、N28 入口元素上下文清理，共 5 行增加 / 1 行替换；新目录当前仅 6 份正式源码/README，无 build 产物。opcode20 尚在制作，此处数量仅记初查状态，最终以构建后内容为准。

索引为空；3 份范围外未提交文件仍保持未暂存。PVF、DB、NPK、任务区材料与构建输出不纳入 Server Git。等待主控正式构建部署通知后统一检查并发布。

## 2026-10-29 提交与发布完成

主控通知完整正式构建 `tooltip90/build.ps1` 退出 0（FixedStatus 最终版、38 条 guards）及 `tooltip90/deploy.py update` 退出 0，正常根 DNFUI.dll 与 owned receipt 已更新，EXE 未修改。Git 协调者随后仅暂存上列 9 份文件，提交共 1057 行增加 / 1 行删除；PVF、DB、NPK、任务区材料与构建输出均未入 Server Git。

- 现役 `master` 本地提交：`3d5c934101425027fe79b2b39d01d333c91708e4`（`Render GBF damage numbers by hit element`）。
- 发布前再次 fetch 自有 `origin/master`：仍为 `f63638aad907646dbe6cc7d65bf02f3c2327089d`，其 tree 与上一现役提交一致，无远端独有内容。
- 沿既有当前 tree 发布路线创建 publication commit：`d4eb84ffa07da205d380ab36999cafb4661bd2c1`，唯一 parent 为上述自有远端提交。
- 普通推送成功：`f63638aad..d4eb84ffa -> master`，未 force、未改写现役 master 历史。
- 发布后重新 fetch 成功；远端主线为 `d4eb84ffa07da205d380ab36999cafb4661bd2c1`。
- 现役提交与远端发布 tree 均为 `428194052e070e0bc3ef3dafcdd29a6c8c603888`；直接 `git diff --quiet HEAD origin/master` 返回 0，跟踪内容一致。
- 索引为空。上述 3 份范围外未提交文件仍存在于工作树，未暂存、未提交、未覆盖。

本轮未向原始上游投稿。本次 Git 发布不替代用户客户端实机验收。
