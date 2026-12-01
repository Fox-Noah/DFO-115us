# 源码整合包发布入口

当前交付方式是先建立可试运行、可继续修改的独立目录，不生成 ZIP：

```powershell
& ./Server/tools/python/python.exe -X utf8 -B 工具区/source-release/prepare_folder.py --output ../115US-REALSE
```

`prepare_folder.py`复用基础过滤与便携配置，额外收录知识区、共享机制与教程、24项相关专业及通用SKILL、PVF读写CLI及其核心源码。根`script/`不复制；接收者使用随包CLI搜索、定向导出及写回。数据库只读取现役库的表结构与`storage_migrations`中的迁移名称／校验值，在发布目录新建玩家数据全空的SQLite，迁移时间由新库默认值生成；不复制个人记录、数据库页或WAL。输出已经存在时拒绝覆盖；不改现役存档，不启动客户端或服务端。

空库不能同时保留最终schema、清空迁移记录：`0038_omen_pity.sql`等含`ALTER TABLE ADD COLUMN`，丢失记录会重复升级并报`duplicate column name: misses`。`database.rows`统计玩家数据，`migration_rows`单列结构元数据，不能把后者当玩家记录剔除。

知识区只收录Markdown说明，排除归档中的原始数据、work工作树与备份源码；共享机制及教程按文档类型收录。CLI核心源码内随工具编译的归档格式密钥是PVF读写实现的一部分，保留其固定常量，不将其误当作者账号凭据删除；其他文本仍检查常见访问令牌与私钥。

基础`build_release.py`是早期清单／流式ZIP入口，`policy.json`管理基础取舍；它本身不补入本轮方法论和SKILL，不能用其旧ZIP结果代替当前完整发布目录。当前用户确认后，直接压缩整个`115US-REALSE`目录即可。

早期基础清单与ZIP命令（不在本轮执行）：

```powershell
& ./Server/tools/python/python.exe -B 工具区/source-release/build_release.py --plan
& ./Server/tools/python/python.exe -B 工具区/source-release/build_release.py --zip --output 任务区/客户端补丁归位_20261101/115US-源码整合包.zip
```

发布使用相对客户端路径与空SQLite配置，不打入作者数据库；首次建库由使用者正常启动入口执行。包内生成不含作者本机路径的AGENT，原本机AGENT和全局规则不随包。文本在发布流中检查访问令牌／私钥模式，并去除作者机器路径；命中疑似凭据时只输出文件位置并停止，不打印凭据。

已有字体回滚输入和vendor依赖不按backup或二进制扩展名盲删。原有Server/build-publish.ps1是旧服务端离线包，不是本轮客户端＋服务端源码整合包的入口。
