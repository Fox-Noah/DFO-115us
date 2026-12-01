# 称号售货机窗口汉化

原生窗口类型5在 1466E9D70 读取 DSTR 60490，1466E6AE0 和 1466EA190 使用 101032089／101032090。1466E6AE0 的多抽按钮读取 101032087，显示「抽取11次」。NPC 原名从 PVF npc/vendingmachine_pc.npc 消费。正式补丁精确维护 21380、60479、60490、101032087、101032089、101032090 六个 DSTR 键，并在写前核对原值、写后回读。

在客户端制作环境使用 python -X utf8 补丁合集/title-vending/patch_text.py apply。用 check 读取五个当前值，用 revert 恢复该补丁维护的键。打包交付根目录 dstr.dat。玩法、NPC 和 UV 源由 [称号制作模块](../../Server/server/content/title-vending/README.md) 维护。
