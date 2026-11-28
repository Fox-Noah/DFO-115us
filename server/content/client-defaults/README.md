# 发布基础设置

正式作者为 `defaults.json`。只包含原生 COMMON 画面字段及统一系统设置的位置/数值，不包含账号/角色 ID、时间戳、技能加点、快捷栏、进度或皮肤。`generate.py` 生成运行时 Python 默认文件和 Go 内嵌模板；修改作者后运行生成器，再正式构建服务端。

根 `一键应用增量修改.bat` 经 `work/dfo_probe_tools/maintenance_windows.ps1` 执行 `apply_incremental_defaults.py`，用弹窗显示退出码对应的结果和实际处理摘要。外置 cfg 只补缺失 COMMON 白名单键，已有字段与全部账号/角色段原字节保留。SQLite 对已经存在的账号/角色补缺失普通设置，并在同一事务中将不足目标的账号角色栏扩展提升至正式值，不创建新库。数据库或配置跳过时显示「部分完成」。检测到运行中程序时显示「未执行」。字体资格及选择独立由 `../damage-fonts/` 维护。

账号 24 项、角色 21 项的匿名默认编入服务端，组包时已保存值优先，空库与新角色直接使用默认。原有保存仍走原生请求及事务；不因登录把默认写回私人库。

角色栏唯一作者是 `work/dfo-lan/configs/character-rules.odyssey-release.json` 的 `max_characters`、`default_character_slots_bonus`、`native_max_characters`。本模块生成器从该文件生成运行 `roster` 对象，不在自己的 defaults.json 双录数值。当前原生总上限 100、基础 24，对应扩展 76。BAT 只对 `accounts.character_slots_bonus` 做不足时提升，带真实前值守卫；已有不小于目标的值、所有角色、排序和其它状态均保持。新账号 Go 默认由角色规则消费者负责。便携 Python 及其依赖由适用对外版基线已有环境提供，本轮不重发完整环境。

工具只写接收者本机的小字段 JSON 回执，记录新增字段的原值为空、写后值及实际状态，不制作数据库或完整 cfg 备份。回执位于游戏根 `日志/`，不加入发布包。正常启动和游戏内效果由用户验收。
