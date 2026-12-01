继续原会话的机械制作，保持 provider=workbuddy/model=deepseek-v4.1-flash/reasoningEffort=max。不要新建会话，不改共享默认。

工作目录 .。你前两项 authoring CLI 已由主控接手，本项只新增 Server/server/content/equipment-balance/apply_epic_resources.py 及任务区/史诗本体特色复核_20261026/独立对象资源实施回执.md。禁止修改原两个CLI、设计JSON、script任何文件、PVF、Git、构建、服务端/客户端运行。禁止运行测试、mock、离线回放、临时验证脚本、compileall/py_compile；可阅读真实源和你写的代码，但不要执行本次入口。主控完成正常生成与审读。

要实现的确定性需求：消费五个主配置 epic-design-{shoes,armor,weapons,jewelry,special}.json 顶层 resources 数组。子稿不读。资源格式可读当前 weapons 主配置的两项：key/status/root_ids/files/registrations/relative_references。files 元素固定 op=clone_text/source_path/source_before/target_path/text，整段text由设计作者给定，工具不选数值/ID、不修中文/枚举、不猜路径。registrations 固定 list_path=list/passiveobject.lst/id/path。relative_references 指向现有ANI/ACT或同批新文件。

CLI --root --design-dir --work 必填，默认只生成可审阅计划，不修改script；--apply 只有涉及主配置 status=ready/complete、资源 status=ready/ready_source_contract 且至少一个root_ids在同文件roots中verdict=revise才可落源。默认计划应明确pending/inactive，不假称已激活。若任一 revise 根引用仍pending的本资源，apply整批拒绝，不部分写。新资源根的修改后文本应实际引用注册ID：根changes中的replace.after或append_block.text，或本资源其他ACT/OBJ文本中的引用闭包最终回到该根直接注册ID；不能为孤儿资源写入。root_ids与root_id用正整数。

文件白名单：目标只能在 script/PassiveObject/EquipmentPassiveObject/LocalEpic/ 下，新 .obj/.act/.atk；Windows大小写不敏感判冲突，保存作者原路径。源在现役script/PassiveObject/，只能同三后缀，无复制ANI/NPK。路径拒绝绝对盘符、上级越界、空段；引用里的相对 ../ 合法，但用posix normpath 后必须仍落script/PassiveObject且确实存在或同批目标。按当前文本树UTF8带/不带BOM读取，LF正规化后source_before与整个源必须相等，否则拒绝。目标已存在，仅在此前本工具清单登记归本资源所有且文本相同时可视幂等；未登记不允许覆盖。默认本轮新文件不存在无需备份空文件；已有合法本资源改写只在工具明确登记归属且有真实before时处理，未必要支持更新，可明确拒绝不同文本并返回主控。

注册表只处理list/passiveobject.lst。读取原字节，尊重BOM/换行，解析现有ID/路径成对形式。新ID必须未占或同ID同绑定；本轮不同ID冲突拒绝，但不重判现役其他历史多ID共路径。追加原生表路径形式，原字节前缀完整保留，不排序/重写全表。不把新ID注册视为原生专用factory成立：工具只接受资源status ready；SnowFall目前pending必须拒绝应用，不制造factory假通过。

整批在内存规划，先验证所有源码/路径/注册表/引用/状态，写前精确字节漂移守卫，避免部分apply。输出work/epic-resource-plan.json、epic-resource-paths.txt（每行相对script路径）、epic-resource-summary.json。源码恢复只保实际被覆盖的既有源码与注册表原始字节到work/epic-resource-before.zip，既有ZIP不可覆盖同名原始项，不包含PVF/sk.dat。新建文件登记到计划便于撤回，恢复信息不能杜撰空before。目录只为实际需要的目标建。

保持工具短小明确，复用前两CLI的guard/字节风格即可但不建通用框架。回执给实际写入文件、关键分支、尚需主控裁定的具体问题。禁止自己执行/测试入口或运行游戏，禁止删除材料；无法删除的文件移动当前项目delete文件夹，由主控收口。
