# 装备槽位1级开放

本组件随`../tooltip90/build.ps1`正式编译进DNFUI，由`Tooltip90.cpp`安装。玩家装备最低等级唯一来源为`../../server/content/talent-skills/awakening-levels.json`的`equipment_minimum_level`，由现役作者生成`awakening_levels.h`；当前值为1。

誓约页及其锁层原生使用`qword_14E6346A0`所属配置的最低等级。`140568C60`只是通用的`*(object->data + 4)`读取器，其他系统也会调用，因此保留此共享函数，仅在以下三个已证的誓约消费点将纯读取结果替换为同源最低等级：

| RVA | 原始16字节 | 作用 |
|---|---|---|
| `045CCEC` | `e86fbf1000400fb6f6b9010000003bd8` | `14045CC40`控制誓约栏等级遮罩 |
| `057B153` | `e908dbfeffcccccccccccccccc405348` | `14057B100`的誓约专用等级读取尾跳，调用者包含誓约页`140584560`和`14170D440` |
| `5CF7B8E` | `e8cd1087fa3bd87c2f488b06488bceff` | `145CF7B00`中誓约／晶石资格的等级部分 |

两个CALL原段各写5字节`mov eax, level`，尾跳写6字节`mov eax, level; ret`，使用尾跳后的INT3填充，不改变栈平衡。先对全部位置作16字节原段守卫，再写内存；失败恢复已写位置并记录`equipment_access`日志。磁盘DFO.exe、原生功能开关、角色对象与已有誓约核心的有效性判定保持。共享读取器的其他调用不在本组件修改范围。

辅助装备、魔法石、耳环及光环／宠物幻化的默认开启由服务端`DefaultEquipSlotFlags`维护；三槽旧解封任务已从注册表移除。物品自身等级由[装备等级作者](../../Server/server/content/equipment-access/README.md)修改并显式打包。固定提示沿`../awakening-access/patch_text.py`维护，不能只改说明代替资格。

正常发布使用`../tooltip90/deploy.py update --expect-exe-sha256 <现役身份>`，仅更新DNFUI及所属收据。停用内存补丁时删除安装调用并正式重建部署；原字节保存在上表和源码，退出客户端即撤去内存修改。玩法整体回退还需恢复相应数据和服务端默认值，不能只卸载DLL。

当前构建、部署、角色存档修正与用户待验见[持续记录](../../知识区/维护记录/装备槽位一级全开_20261101/实施与交付.md)。AI不启动客户端、启动器或修改后服务端。
