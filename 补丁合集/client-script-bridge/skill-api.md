# Lua 技能行为接口（v12兼容）

此页描述已有技能接口。主用途为客户端原生行为扩展；PVF 已支持的普通技能数值应直接改 SKL。v12正式源码与原生 MP 规则见 [README](README.md) 和 [native-api](native-api.md)。v11新增的受控施放/状态/攻击接口已随本轮重新构建；隔离测试不代表完整自定义技能的实机结果。职业14之外的动作接口、通用命中/效果工厂仍有边界。

## 已实现的入口

- `dnf.skill.modify{path, expected_sha256, edits}`：修改精确SKL条目的整数或浮点单元。每项edit为`{at=一基单元序号,type='int'|'float',expect=原值,value=新值}`。先校验全条目SHA256、所有位置、类型与原值，再一次写入；一个条件不符则整个条目保留原值。浮点值按原生float32保存，拒绝非有限值/溢出。
- `dnf.skill.append{index,id,path,manifest,expected_index_sha256,expected_manifest_sha256,expected_definition_sha256}`：把已有数据包中的新SKL登记到指定职业索引。manifest为`clientonly/lua115/*.lst`，保存新ID与相对SKL路径。所有文件通过原生PVF reader读取，字符串池引用从该manifest取得；不存在的定义、变动的文件、错误索引形状、重复ID和任一追加失败均拒绝整份索引改写。
- `dnf.skill.on{job,id,event,handler}`：初始化时注册精确职业/技能的回调。`event='check_cast'`在原生检查**之前**执行，false会直接拒绝且不调用原生检查；true、nil、异常、预算耗尽或非法返回继续原生检查一次，不能绕过原生失败。原生检查可能排入状态事件，所以不能等它执行后再否决。`event='used'`在原生调用完成后通知，不改变原调用参数或消耗。最多128项，重复职业/技能/事件或非法定义拒绝整次重载。
- `dnf.skill.capabilities()`：返回`load_time_numeric_edits=true`、`load_time_registration=true`、`cast_filters=true`、`cast_filters_before_native=true`、`native_use_callbacks=true`、`live_loaded_object_reload=false`、`custom_action_callbacks=false`。
- `dnf.skill.probe(true|false)`：显式启用一次原生记录自检。于成功加载剧情索引的线程读取/修改/扩容/释放临时记录，标记`origin=native_record_probe gameplay=0`。这些记录不安装成玩家对象，不是正常技能消费者或施放/命中证据。
- `dnf.skill.animation{job,id,path,expected_sha256,expected_frames}`：初始化时登记ANI。当前支持已核实的职业14，路径限定character/priest下的ANI；一份职业/技能只登记一份，最多128份。执行前从原生reader读取真实条目并核验完整载荷SHA；缺失或变化拒绝装载。v6还通过原生查询检查帧数必须为1..16384，空对象或零帧不能安装到角色；可选expected_frames要求与源ANI声明完全一致。
- `dnf.skill.play_animation()`：只能在当前原生`used`或v7状态回调内执行，使用该回调自己的角色和技能，不接受或返回对象指针。调用原生ANI工厂，再经女圣职者原有虚表动画包装应用，保留附件更新；原生包装消费参数引用，桥接层不再二次释放。每次回调最多尝试一次。这个操作不设置动作状态、攻击数据或伤害，也不替代施放检查。
- `dnf.skill.animation_probe(true|false)`：一次临时原生装载/释放诊断，在成功索引加载线程执行。日志包括原生frames与expected_frames，标记actor_installed=0、gameplay=0；证明条目守卫、工厂返回对象与解析帧数，不证明帧绘制、实际技能动作或命中。

能力位另含`guarded_native_animation=true`与`animation_api_available`（当前原生函数是否成功安装）；后者在启动初始化脚本执行时可能为false，因为安装在首次配置加载之后进行。v7增加`native_state_callbacks=true`与`state_api_available`，后者也只说明守卫挂钩安装。v11增加`native_state_entry_callbacks`、`missing_native_cast_registration`、`native_attack_application`和`native_state_finish`，对应可用位为`state_entry_api_available`、`cast_registration_api_available`、`attack_application_api_available`和`state_finish_api_available`。声明能力不等于守卫已安装，也不等于技能已在游戏内验证；`custom_action_callbacks`仍为false。

`dnf.skill.state{job=14,id,state,on_set=function(e)...end,on_proc=function(e)...end}`在初始化期间登记职业/状态的唯一技能归属；至少提供一个回调，最多128组。id限定1..511，这是实际女圣职者SkillData getter的界限。state是非负int32的已证原生状态号，登记不创建该状态，也不排入动作。第五技能上勾拳的专属状态尚未激活，不能任取一个数就声称导入完成。

`on_set`位于原生onSetState处理之后，保留`void(actor,int,void*,bool)`四参数调用；事件`state/requested_state`是输入状态，`current_state`是getter当时读到的状态，两者可能不同，不能把回调返回当作已完成转移。事件另含`parameters_present`和`native_flag`，不暴露参数内容或指针。`on_proc`位于原生onProc之后，保留原有基础更新、原生proc/end/keyframe分派；按getter的当前状态匹配。事件均含`job/id/event/phase/producer_thread/synthetic/animation_present/animation_ended`。缺动画时两个动画布尔值均false。

当前动画查询返回角色持有的共享引用别名，仅同步读取object并调用原生结束getter，不增加/释放引用，不保存角色或动画。Lua回调在该角色原生调用线程上、VM锁内执行；重载成功才原子替换。异常和预算耗尽不能取消已经执行的原生处理，嵌套调用保留原生但跳过Lua，避免递归进入VM锁。逐帧成功仅增加诊断计数，不逐帧刷日志。诊断导出`DNFLuaStateDelivered/DNFLuaStateRejected`区分送达和失败。

v8增加`dnf.skill.request_state(state)`：仅在当前原生used或状态回调中，向当前角色请求同一职业/技能在本代脚本登记的状态。每次回调至多一次有效尝试；不允许隐含的idle/finish状态、不允许借用其他技能的状态，不接受对象指针或状态参数向量。调用前核对职业14、状态getter与虚表+0x2920队列分派。调用完整原生四参数包装`0x14578fdf0(actor,state,0,false)`，保留原生许可门槛、排队和时序，不写状态字段。true只表示包装调用已返回，状态是否变化应读后续事件的current_state；原生可能拒绝或延迟请求。API能力位为`native_state_requests`与`state_request_api_available`，计数为`DNFLuaStateRequested/DNFLuaStateRequestRejected`。

当前状态主循环`0x145d131c0`在`0x145d18df2`调用实际角色虚表+0x23c8，原生女圣职者分派器会在找不到编译状态名时跳过自身脚本分派；桥接回调在保留该分派器后独立匹配。此证据关闭逐帧入口，不代表任意未定义状态均满足状态机其他消费者。

v9增加`dnf.skill.attack`，v10明确完整声明为`{job=14,id,state,custom_index,path,expected_sha256,expected_character_sha256,expected_custom_data_sha256}`：先声明相同职业/技能/状态，再登记唯一的状态攻击数据。index限定0..1023，path限定character/priest下的ATK；同代所有规则须使用相同主CHR和自定义CHR摘要，同一index须指向相同路径和摘要。原生读取确实观察到匹配的atpriest.chr、atpriestcustomdata.chr与ATK载荷后才允许选择；重载成功清空观察，失败保留上一代。配置作者还须用正式条目和原生解析证据证明CHR的自定义列表路径与index对应，观察摘要本身不证明列表关系。美服当前自定义列表有227个攻击槽和456个动画槽，包含空占位；不得按非空条目重排。

选择发生于原生默认攻击数据getter中。只借用角色自身+0xe80列表里的0x410字节元素，验证begin/end/capacity、实际长度、职业和三个虚表入口；原生custom getter没有负索引保护，接口先拒绝负数。getter返回必须恰好等于已验证槽位。缺源观察、状态不符、槽位缺失或入口变化均调用原默认getter一次并保留input。桥接不分配、销毁或缓存ATK，不暴露指针，不自行结算伤害；这不替代施放、状态进入或命中消费者。能力位为`borrowed_native_attack_selection`与`attack_api_available`，诊断为`DNFLuaAttackSelected/DNFLuaAttackRejected`。当前现役脚本没有状态或攻击声明。

规则只在脚本初始化时声明。重载完整成功才同时替换规则；语法、预算或规则错误保留上一代。规则最多128份修改、128份追加，单份编辑最多4096项，读取记录最多1MiB。热重载影响之后的读取，不热重建已加载技能对象；通常应重启客户端。

Lua可用函数、表和公式计算`value`，最终发布确定的数值规则。追加仍需正式工具准备SKL与资源数据包，服务端还需配置学习/转职/授予/持久化；脚本不能自行授予角色技能或结算伤害。

行为回调的事件表含`job,id,event,producer_thread,synthetic,phase`。检查的phase是`before_native_check`，原生结果尚未发生，`native_result`为nil；使用通知的phase是`after_native_use`，另含`native_arg3:int,native_arg4:bool,native_arg5:bool`。后三项保持原生参数，尚未证明业务语义，不能把arg3称作技能等级。回调在原生调用线程执行，Lua VM由锁串行保护，重载也取得同一锁；不暴露或向工作线程转交角色指针。递归原生调用跳过Lua回调。

```lua
dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e)
    -- 此处可追加条件；原生判定为false时无法用true强制施放。
    return true -- 继续原生检查；其结果仍可拒绝施放。
end}
dnf.skill.on{job=14,id=287,event='used',handler=function(e)
    dnf.log('uppercut used, native thread=' .. e.producer_thread)
end}
```

## 原生边界

当前115US PE架构/时间戳/SizeOfImage、ReadRecord入口与剧情调用者均有字节守卫。另验证编译单元装载`RVA 0x7ccf2b0`、五字节向量resize`0x7ccf1f0`、记录释放`0x708cb50`。

行为挂钩另守卫`RVA 0x57884c0`的`bool(actor,int id)`和`0x578eb00`的`void(actor,int id,int arg3,bool arg4,bool arg5)`，保留第五个栈参数。职业查询由已核实虚表`+0x12e0`提供。错误版本不安装对应挂钩。

v7另守卫状态设置`0x578e630`和逐帧`0x578e080`、当前状态getter`0x5790070`以及当前动画getter`0x5b89a50`/尾跳别名getter`0x251bc0`、动画结束getter`0x6b34270`。实际女圣职者虚表+0x23e0/+0x23c8覆盖前两个消费者；回调前要求职业14且+0x218仍是已守卫的状态getter。当前动画getter只返回actor+0x1b0或其委托对象+0x68的地址，没有引用增减。结束getter读取ANI标志bit3。叶函数没有异常表记录不等于缺少消费者，边界已由ret/尾跳和原生调用点闭合。

v7同时约束女圣职者append/on/animation/state的技能ID不超过511，拒绝发布原生索引查询不会接收的ID；其他职业的未证界限没有一概改成511。

v8另守卫状态请求包装完整74字节及女圣职者队列分派入口16字节；当前磁盘EXE逐字节核对一致。宿主检查覆盖未声明/其他技能状态、隐含idle、非法值、职业包装变化、初始化/施放前调用拒绝、单次请求、原生嵌套回调和重载清除。按用户最新边界不启动DFO；客户端客观效果未验，不能改称已通过或仅待主观验收。

v9守卫默认ATK入口0x145789e00前15字节、自定义getter0x145d6d900完整66字节及女圣职者虚表+0x16b0的5字节尾跳0x143b34160。155项隔离宿主检查通过，包含来源变化、实际列表越界/步长/容量、错误借用指针、嵌套状态与资源读取、有效/无效重载及旧规则清除。静态字节与部署回读通过；没有启动客户端。这些检查不证明真实碰撞、WillOfFist类型或技能伤害。

v10的165项隔离检查额外覆盖自定义CHR观察/变化、真实国服上勾拳index229的有界取值及index1024拒绝。修正v9把128个回调规则的数量上限误用于攻击槽位的问题。实际可取范围仍由角色列表长度决定。上勾拳最小候选在美服末尾追加为攻击227/动画456，旧列表全部保留；这份数据候选没有部署。

v4修正v3过滤时机：原生`checkExecutableSkill_MultiShot`实例0x144bc2680先做条件检查，再向状态参数向量写值并通过0x14578fdf0排入动作；它不是纯读取函数。v4在原生检查前否决，取消v3事件中的`native_result`，增加phase及能力位。当前发布的init.lua没有行为回调，数据规则不受这次语义调整影响。

原生32字节记录为`cursor:u64, begin, end, capacity`，每单元`tag:u8,value:i32`。原生装载器检查长度能被5整除、resize并复制原始载荷，cursor置零。扩容和释放使用客户端自己的函数，保留其对齐、allocator及原有记录生命周期。没有跨VM使用客户端内嵌Lua状态。

宿主夹具测试走相同规则执行器，另有只允许本目录`bridge-test.exe`使用的测试导出；它们不能在DFO内使用。日志区分`origin=host_fixture`、`native_record_probe`、`consumer`。原生记录自检成功仍不代表业务解析、角色施放或画面通过。

ANI层另验证RVA0x47241e0的`shared_ptr_output*(out,wide_prefix,wide_path,bool,bool)`工厂、0x1dc510的control释放与女圣职者0x3b35880包装字节。原生16字节共享引用为object/control；工厂返回的所有权由局部对象持有，探查/失败走原生control释放，应用则按原生调用点契约转移给包装。包装的正常与异常清理负责消费该参数。应用前还要求实际actor虚表+0x380仍指向已守卫的职业包装；其他职业、被替换的包装和线程外调用均拒绝。

宿主检查覆盖字节变化不调用工厂、空对象释放control、实际职业包装调用顺序、单次参数消费、探查不安装角色、重复声明/无效重载保留，以及初始化/施放前过滤不能执行动画。它们是接口契约测试；实际角色应用仍待实机证据。

v6另守卫RVA0x6b33e50的原生帧数查询，空帧/帧数不符均释放工厂引用并拒绝调用角色包装；宿主检查同时验证这些失败路径与非法expected_frames重载。上勾拳原生装载诊断于2026-10-01T05:01:33Z返回frames=8、expected_frames=8，客户端到55秒观察上限仍存活；这不包含真实玩家应用或伤害证据。正式脚本已关闭一次性探查。

## 当前上勾拳实践

现役已通过官方CLI注入7个新增条目：女蓝拳上勾拳SKL、最小ANI/ALS/ATK及两份效果ANI、注册manifest。女圣职者CHR、旧技能索引和学习分支尚未开放；默认身体已定向追加231..235上勾拳帧，两张真实ANI引用的特效IMG已转V2并装入最小新NPK、映射到NpkIndex。其他时装部件与实际渲染未验。

现役`lua115/init.lua`通过append登记职业14的新ID287，并用modify把该未授予技能的两项冷却数据从源2000ms改为1500ms，作为有真实数值差异的接口例子。可将值改回2000或移除对应规则；现役旧技能不受影响。

v3构建和55项宿主检查通过，含真实五参数转发夹具、原生先执行、过滤/错误回退、预算、重载与清除。2026-10-01T02:00:29Z真实DFO安装行为挂钩，并再次自然读取技能追加/修改与90CN索引。该次启动没有角色施放，因此未证明实际回调、动画或命中。

这一数据包尚缺其他外观部件兼容、技能伤害到当前ATK的绑定、碰撞生产入口与WillOfFist效果实际构造/渲染证明。当时v11状态/动画/ATK操作为未发布候选，现已随v12构建部署，但整套技能仍未交付；第五转职与学习授予的最终整合由主控维护，不能据此宣称女蓝拳导入完成。原任务区过程材料已于2026-10-11归档清理；女蓝拳现状见 `知识区/07_未决项与验收台账.md`（未发布候选）。

## v11增加的接口与持续边界（现随v12构建）

`dnf.skill.cast{job=14,id,state,path,expected_sha256,callback}`在初始化时登记一份缺失的原生检查，最多128份。先声明相同职业、技能和状态；id为1..511，state限定257..65535，path限定精确`skill/atpriest/*.skl`，callback须是完整ASCII原生名字，例如已证的`checkExecutableSkill_uppercut`。重复技能或名字、错误路径和非法范围拒绝整次重载。

桥接先执行原生CheckSkill及其原生查找一次。仅当前角色、技能、本次线程上下文、精确回调名和查找返回点`0x145788520`匹配，而且原生16字节结果明确标记missing时，才替换这一空项；已有回调及其false完全保留，其他调用者原样返回。结果中的7字节padding保持原值。

补充回调先核验职业虚表、完整SKL载荷SHA及目标状态空缺，再调用`0x1454e1140(actor,id)`一次。这是原生59字节检查包装，构造完整16字节请求后调用VT+0x2198，保留原生有效学习等级、禁用/状态、资源、库存与冷却判定和使用事件路径；原生false立即返回，不重试成本，不另调useSkill或onUseSkill。SP购买/授予仍由服务端拥有。许可true后只请求`0x14578fdf0(actor,state,0,false)`一次；true表示原生许可和请求包装返回，不能证明队列已接纳或状态已进入。原生MP/HP数值的脚本标签对应关系及type7使用事件最终接收者尚未全部闭合，不能据隔离permit桩声称成本链完全验收。

目标状态空缺来自只读核验，而非任意选号：检查职业状态名RB树不存在该号或值为null、原生插件getter无对象、customMotion的真实向量与索引有效且无对象，保留原生默认状态分派。通用原生状态提交分支允许大于256的状态，但每个具体角色仍须通过上述守卫。夹具中的501仅测试值，未指定为上勾拳上线状态。

`dnf.skill.state{job=14,id,state,on_set=...,on_enter=...,on_proc=...,native_finish=true}`增加`on_enter`和可选显式布尔`native_finish`。`on_enter`保留并执行完整五参数`0x145c771a0(actor,state,parameters,flag,arg5)`，返回后读取current_state；只有当前状态确实等于请求值才送达，时机在原生提交与默认ANI处理之后。事件为`event='enter_state'`、`phase='after_native_state_transition'`，含`requested_state`、`native_flag`、`native_arg5`及原有动画快照，仍不暴露指针。原生拒绝、不匹配、Lua异常或嵌套调用不能取消原生处理。

`dnf.skill.apply_attack()`只能在当前原生set/enter/proc状态回调执行，每个回调至多一次尝试。它复用`dnf.skill.attack`的职业、当前状态、技能归属、CHR/自定义CHR/ATK摘要、角色自有列表长度、步长和getter结果守卫，再调用女圣职者原生VT+0x9c0包装`0x14578fc10(actor,borrowed_atk)`。原生setter同步复制到actor+0xa28，更新附件并恢复源数据；桥接不分配、释放或保存ATK。true表示setter返回，尚不证明碰撞、伤害、击中特效或SKL伤害系数已经绑定。

`dnf.skill.finish_state()`只能在当前原生状态回调执行，须匹配本技能当前状态、显式`native_finish=true`、有效且已结束的当前ANI，以及本地控制和队列虚表守卫。调用原生`0x144bc2ed0(actor,0)`一次，由它保留本地控制门槛、选择原生idle0或状态6并构造原生参数。它与`request_state`共享每回调一次尝试限制，true只表示帮助函数返回；没有ANI、未结束、不匹配或无显式许可均拒绝。

v11的252项隔离宿主检查覆盖缺失查找/已有回调false/上下文与padding/一次原生成本/状态名树/五参数提交后回调/来源守卫与ATK复制/结束许可/嵌套与重载。构建与完整字节及函数载荷摘要原在任务区`lua-v11/`（2026-10-11随任务区归档清理，可由Build-Bridge.ps1重建）；候选DLL不能作为施放、碰撞、伤害或画面证据。
