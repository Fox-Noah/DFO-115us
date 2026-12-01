# 死亡窗口点券复活

死亡时复活币为零，确认购买后发送现有CMD41；服务端原子扣100点券并回复复活状态和余额。普通有币复活继续扣钱包，副本额度、死亡状态、禁复活地图和扣费防重仍由既有服务端事务判断。游戏效果由用户实机验收。

## 原生链与修复

原生按键入口 `1466A6DA0` 打开Type2399、dstr39335购买确认。`1467B9DF0`仅在该确认类型把目标存入窗口`+590`。Yes处理`1467B9200`的非零分支原来调用商城`1408895B0`，经CMD64/252购买；商品/购物车未就绪可不发请求，现役CMD64又只允许城镇。已有无币扣CERA事务在 `cmd/wireprobe/dungeon_revive.go`，只由CMD41接入。

`manifest.json`是从原生基底直接升级到100点券的完整清单，只改三段共102字节：

- `1467B921C..1467B9274`的88字节专用分支，取本地actor及其wireID，调用原生包写入器发CMD41＋u16 wireID，然后恢复原栈并返回；不自行扣款、发币或修改存活状态。
- `145596A5A`与`1466A7452`各7字节，将这两个复活窗口/按键专用的余额比较从共享常量200改为立即数100，不修改共享常量及其其他消费者。

`threshold-upgrade.json`是上一轮已部署版本的升级清单，只含上述两个7字节余额门，将15改为100；从该15点券版本升级时用它，不要对已改过的镜像重复应用原生基底清单。

保留原prologue、`+590==0`分支及取消处理。外层`1467BAAB0`在Yes返回后调用原生关闭函数，`1467B7AA0`解除busy并清`+590`；补丁不重复关窗或重新进入复活按键函数。包写入器与普通原生CMD41相同，服务端仍读取填充后的8字节请求。

`patch_text.py apply`将dstr39335和`string/ui.uv.str`的`use_coin_window_text_01`报价从15改为100点券；`revert`将100恢复为15。其他文本、占位和编码保持不变。实际扣款、两处原生余额门和这两个报价统一为100点券。

## 部署与恢复

使用当前脱壳客户端的通用精确字节部署器；manifest保存before、after、地址、布局和相邻控制流守卫，不保留EXE/PVF/sk.dat整包副本。客户端退出由项目既有部署权限处理，工具本身不启动客户端。

在115US根目录执行：

```powershell
python 补丁合集/unpacked-repatch/patch.py apply --manifest 补丁合集/revive-cera/manifest.json
python 补丁合集/revive-cera/patch_text.py apply
$env:PVF_PATH = 'Script.pvf'
Server/server/work/dfo-lan/bin/pvf-sync.exe sync-script script --paths 补丁合集/revive-cera/script-paths.txt
```

从原生基底安装时对`manifest.json`执行`apply`；从上一轮已部署的15点券版本升级时改用`threshold-upgrade.json`。恢复时对所用清单执行`revert`，并对`patch_text.py`执行`revert`，随后以同一显式清单重新打包。`check`只读取本模块声明范围和报价。正常入口仍为根DNF_Start，由用户启动并操作。

本次故障会话、部署结果与待验项见[修复与交付](../../知识区/维护记录/死亡无币购买复活修复/修复与交付.md)。
