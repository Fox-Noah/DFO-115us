# mod管理接口与允许内容

现役115US仅保留两项客户端mod：

| 用户名称 | 源码 | 用途 | 加载顺序 |
| --- | --- | --- | --- |
| 客户端插件框架 | [client-host](../../补丁合集/client-host/HOST-README.md) | 为客户端扩展提供运行支持 | 1 |
| 中文输入支持 | [chinese-input](../../补丁合集/chinese-input/PROBE-README.md) | 接入现役客户端的中文输入通路 | 2，依赖框架 |

DNF_Start主页的“模组管理”控制是否加载。选择中文输入自动启用框架，关闭框架同步关闭中文输入；保存后在用户下次正常启动游戏时生效。缺配置默认全部关闭，非法配置不装载，需要用户在管理页明确重置。管理器只处理以上两项，不扫描目录、不递归或自动发现，也不下载其他mod。

管理页配置在客户端根`.115us-mods/plugins.json`；宿主按此清单加载`ChineseInputProbe.dll`。实际加载接线与部署路径见[客户端补丁入口](../../补丁合集/客户端组件说明.md)，管理页源码及配置合同见[DNF_Start](../launcher-115us/README.md)。

其余实际mod源码已移除，不更新、不下载；允许源码目录归[mod-policy.json](../.agents/mod-policy.json)。原始上游检查、参考目录和现役目录的过滤整合统一沿[115US Git技能](../../.agents/skills/dnf115-git-workflow/SKILL.md)。历史Git对象保留，不改写历史。直接PVF、服务端、NPK及原生客户端组件的既有修改继续按各自业务入口维护。

服务端管理API和内置奖励规则保留。`Config.ServerMods`/`DFO_SERVER_MODS`默认关闭，正常`configs/pvf-default.json`为`0`；关闭时不注册Go mod、不运行mod钩子/声明核对/命令，也不读取外部Lua mod脚本。内置规则继续正常参与奖励事务。未加载mod的声明不会阻断启动。

[modkit-web](modkit-web)是保留的管理接口。通用接口资料见[MOD-DEVELOPMENT.md](MOD-DEVELOPMENT.md)和[MOD-MANAGER-INTEGRATION.md](MOD-MANAGER-INTEGRATION.md)；文档中的历史示例不表示本地已安装，也不产生新增、下载或启用授权。
