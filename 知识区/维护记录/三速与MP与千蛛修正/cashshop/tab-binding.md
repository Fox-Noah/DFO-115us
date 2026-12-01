> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/三速与MP与千蛛修正/cashshop)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 独立礼包页菜单绑定修复（2026-10-28）

现役新版商城的独立礼包页缺少真实商品子菜单绑定。`etc/(r)cerashop.etc` 的 `[shop button list and sequence]` 不是新版界面最终的主类／子类配置；只改它不会补上 `CeraShopOption.cos` 的缺项。

## 根因与最小修改

`script/etc/cerashopoption.cos` 的 `[menu table]` 已定义：

- 第54行：`none -> package`，顶栏“礼包”。
- 第59行：`package -> package item`，实际礼包商品分类。
- 第60行：`package -> package related`，礼包相关商品分类。

但改前 `[menu order]` 第89–94行的 `package` 主类只列 `package related`。本次商品生成器将真实套装写到 `(r)cerashop.etc` 的 `[package]`，并清空 `[package related]`；于是礼包主页的已绑定类别为空，真实商品所在类别不在该主页的子菜单列表中。原生非空判定将顶栏礼包入口和对应内容页一起省略。

本次只在 `package` 的 `[sub]` 内增加 `package item`，保留 `package related` 及其余内容。修改后为第89–95行，新行在92行。

```text
 [main]
  [type] `package`
  [sub]
   `package item`
   `package related`
  [/sub]
 [/main]
```

## 原生消费者证据

当前 `DFO.exe` 的直接PE字节与 `DFO.exe.i64` 只读查询共同定位，IDA关闭时不保存。

| 原生位置 | 已证行为 |
|---|---|
| `0x140881A7A` | 解码并加载 `Etc/CeraShopOption.cos`。 |
| `0x1400E2390` | 初始化名称数组 `0x14F383FF0`，`std::wstring`步长0x20；`home=0`、`package=1`、`avatar=3`。 |
| `0x1400E262B` / `0x1400E266E` | 解码 `package item` 并写数组槽8（`0x14F3840F0`），因此该商品菜单枚举为8。 |
| `0x1400E271B` / `0x1400E275E` | 解码 `package related` 并写数组槽11（`0x14F384150`），因此该商品菜单枚举为11。 |
| `0x14777A6A5–0x14777A74F` | 遍历名称数组0–43建立名称→数字映射；不是根据COS当前行序分配枚举。 |
| `0x14777B790` | 通过上述映射将配置的菜单名称解析为数字枚举。 |
| `0x14777DF44` / `0x14777E4B0` | 分别解析COS的 `[menu table]` 与 `[menu order]`。 |
| `0x14777E629–0x14777E73D` | 读取主类的 `[sub]`，逐项解析名称并将子类枚举插入该主类的子菜单向量。 |
| `0x140876710–0x14087673E` | 商品装载分支：原价表分类8加入菜单8；原价表分类24加入菜单11，最终调用 `0x140875910`。 |
| `0x140875984–0x140875A95` | 按菜单枚举在商城管理器 `+0x10F0` 的商品分类map中建立／追加商品组，组内元素步长0x60。 |
| `0x140882BF0` | 查主菜单记录；先考虑主菜单枚举本身，主记录 `+0x48` 为真时再附加 `+0x58/+0x60` 子菜单向量；遍历管理器 `+0x10F0`，任何已绑定类别存在非空商品组才返回真，否则返回假。 |
| `0x1408AA4F0` | 调用 `0x140882BF0`，只让有商品的合法主页通过。 |
| `0x1408ADB20`，关键调用 `0x1408ADF23` | 按COS主菜单顺序重组顶栏；每个菜单先经过上述非空判定，通过才挂接顶栏按钮并设置相邻布局。 |
| `0x1408AD0F0`，关键调用 `0x1408AD36D` | 同样先经过非空判定，再挂接对应内容页。 |
| `0x1408A975F` / `0x1408AA040` | 分别按 `ctrl_top_menu_%02d` 与 `ctrl_body_%02d` 查找原生控件。 |

`script/ui/cerashop/main.xui` 第55行的 `ctrl_top_menu_01` 与第23行的 `ctrl_body_01` 对应礼包页，后者引用 `tab_package.xui`。未修改XUI坐标：`tab_package.xui:17` 的 `panel_showcase_base=-17956,1` 在可见的 `tab_avatar.xui:17` 与 `tab_item.xui:17` 中相同；这些初始坐标不能独立证明礼包页专有故障，原生阶段还会重新挂接布局。

数量减少、商品改名、恢复空价格段容器都没有补上这条实际菜单绑定。此前报告把规模视为“整页不显示”的机制性原因没有对应消费者依据，本次按已证缺项修正。

## 文件与回读

- 修改源：`script/etc/cerashopoption.cos`。
- 修改前值：`before/etc/cerashopoption.cos`（仅本条目的原字节）。
- 打包清单：`tab-binding-paths.txt`，仅 `etc/cerashopoption.cos` 一条。
- 原文件UTF-16LE、无BOM、LF换行；24606字节→24642字节，仅增加36字节的一行。
- 文件回读与计划字节一致；将新增片段移除后与修改前值逐字节一致，非目标字节不变。

主控已执行该单条目的正式 `pvf-sync` 并取回最终结果：`mode=explicit`、指定1条、修改1／新增0／触达0／缺失0；exit=0，elapsedMs=21930（21.93秒），rebuilt=true，skDatChanged=false。后续只读查询确认无 `pvf-sync.exe` 进程；现役 `Script.pvf` 修改时间为2026-10-28 12:59:06。

官方 `Pvf110.Cli decompile etc/cerashopoption.cos` 定向回读exit=0，现役归档的 `[menu order] package -> [sub]` 已包含 `package item` 与原 `package related`。没有再次打包，没有整包导出或复制。

本次未运行测试、构建或游戏客户端；页签显示、礼包筛选、预览与购买效果等待用户实机验收。商品重新分组属于并行的商品目录任务，本文件只记录独立页入口绑定。
