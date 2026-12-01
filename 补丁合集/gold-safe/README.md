# 最高档金库的普通金制外观

服务端容量仍使用最高档，客户端城镇模型与商城预览复用最高档的 `sprite/map/17.img` 和 `sprite/map/17dodge.img`。本修改用 `sprite/map/gatestorage.img` 的第 4 帧（原生 72 格 Gold Safe）替换最高档主体的 16 帧，并清空 16 帧独立高亮。原本普通金库的像素不缩放，按两套 ANI 的位置及 IMG 裁剪基点对齐；原容量和其他 NPK 条目不变。

`prepare.py --work <新任务目录>` 使用现役 `npkutil` 从当前 `ImagePacks2/sprite_map.npk` 制作候选，同时保存本次被改的两个 IMG 原条目。候选不直接安装；通过 `npkindex-sync` 按 `sprite_map.npk` 生成索引候选，再按工具的守卫安装包和索引。须在无客户端资源占用时操作。回退时将保存的两个 IMG 通过 `npkutil replace-entry` 在现役包内逐条还原，再同步索引；不要用旧整包覆盖其他资源修改。

服务端全开规则与验收见 [仓库背包维护记录](../../知识区/维护记录/仓库背包默认全开_20261031/实施与交付.md)。客户端实机表现由用户正常启动验证。
