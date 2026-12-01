# 商城原生消费者收拢

本轮全程只读，未修改现役 script/Server，未打包，未启动客户端。

## 可以用于落地的结论

- 单件14列行 cell5 的正数 Cera 是商城采用的价格。parser `1477C7870` 写入对象 `+0x68`，`14730D2F0` 原样复制；`1446FFF70` 在该值大于0时直接返回。卡片、购买总价、购物车合计分别在 `1408571DB`、`140849103`、`140882AE9` 调用同一 getter。设为500后装备旧6500不会覆盖该路径，不必为此同步装备价格列。
- 新横幅四元组可使用 `实际礼包SKU(非3400162), frameID, 0, 0`。第三值控制额外详情URL按钮：`14089E310` 中0明确隐藏且不读取URL字符串。主图点击 `14089D930` 经 `1408AC160` 打开原生SKU商品结果；只有硬编码3400162直接ShellExecuteW。
- SKU是普通整数标识，当前直购Rose Bow SKU3400408反证31前缀路由。新增4000000区间不会与当前最大3600133相撞。
- native价格、filter容器使用QWORD动态vector，行遍历及可见索引32/64位；固定25为类别数，固定30为复用卡片控件数。没有在已验证路径发现65535的行数量限制。321k动态加载耗时、内存与游戏内操作仍需用户实机。

## Kind与装备表的证据边界

`[avatar type select]` token9984分支 `14710A71D` 插入row0，再追加文本行；文本第1行对应原生索引1。每行40B，第4值存+0xC，第7值存+0x10为孔数且<=5。无tag时构造/重置向量为空。Kind标签函数 `14716B590` 是固定enum映射，购买选择框实际枚举catalog产品行。

尚未找到新商城把Kind直接索引装备此表的真实消费者，因此不能把Kind3/4与表第3/4行的数字对应升级为已证，也不能称缺表必崩。新增特殊槽补4行永久零孔可作为兼容性完整化；其必要性与缺省行为未证。

## 预览仍由独审补齐的一项

当前样本与标签注册只证明 `[cs display only]` token0x69CA及原生8件显示列表。实际读pair容器并绑定预览UI的分支正由 wardrobe_review 追踪，不能将标签注册单独当作consumer闭环。

## 证据文件

- `preview_evidence.json`：源样本、Server契约、XUI、容量与横幅结论。
- `capacity_native_functions.json`：关键native完整伪代码（含Home横幅、价格源parser）。
- `capacity_current_pe.json`：容量关键PE字节/指令。
- `price_kind_evidence.json`：价格分支与UI调用PE指令。
- `avatar_typeselect_native.json`：type-select parser及构造/重置PE指令。
