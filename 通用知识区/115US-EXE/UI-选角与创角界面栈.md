# UI-选角与创角界面栈（国服 115 / 115US）

## 适用范围

- 样本：115US `DFO.exe`（258,972,712 B, x64, ImageBase 0x140000000）、`Script.pvf`（pvf110+sk.dat, 5,650,173 条目）、`ImagePacks2`（NpkIndex.etc 14423 组/363500 记录）。
- 场景：登录后选角列表与创角流程的客户端数据面（非协议层; 协议见 `协议-进入流程与角色列表.md`）。
- 定位方式：pvfUtility CLI `list/search/decompile/extract`；EXE 内 UTF-16LE 扩展名机制字符串；NPK 包直接按索引解析。

## 已证事实

- **选角栈 = ver2**：`etc/selectcharacterver2/selectcharacterver2.etc`（type=1, 5215B）= 背景组配置（基础 4 组 + 50xx 事件组; 每组 [name]=dstr 文案 / [bgm tag] / [amb tag] / [adv tap offset Y pos]; 事件组另带 [slot image]/[background image] 路径+帧）。UI 定义 = `ui/selectcharacterver2/selectcharacterunder.xui`（type=3, 37KB）+ selectcharactersetup*.xui + favoritecharacterpageguide.xui。ver1 `ui/selectcharacter/selectcharacterover|under.xui` 仍并存。
- **创角栈**：`ui/charactercreatever2/mainwindow.xui`（bg=CharacterBackground.img、backStep 返回钮、DepthFirst/DepthSecond 两个 UIContainer）→ `createcharacter_1depth.xui`（character_job_NN 网格, 每格 UIContainer 实例化 `CreateCharacter_1depth_slot.xui`）→ `createcharacter_2depth.xui`（ClassIllust.img 立绘 + character_NN 分支槽 × 2depth_slot 模板 + selectgrow_N(Lv.50/75/100)）→ `characternamecheckpopup.xui`（CNBoardImage 容器下 check_proper/confirm/cancel）。创建总配置 = `etc/charactercreate/charactercreatemode.etc`（[character icon button order] 17 职业 / [character grow type max count] 6 / [character grow change possible] / grade・攻击・护甲・武器类型）。
- **槽位格不在 XUI 内**：under.xui 无槽位/INSTANCE 声明（仅底部条/页签/按钮），角色格由 EXE 动态构建；1depth/2depth 的格位网格则在 XUI 声明。
- **字符串证据范围**：早期普通编码扫描未命中创角文件名，不构成EXE全局不存在证明。后续定向解密找到charactercreatemode、grow_05、ClassIllust及创角控制器的实际消费者；见下方第五转职链。
- **文案四命名空间**（XUI 属性与 .etc 值引用形如 `<ns::key>`、.etc 内为 `{S08}<ns::key>`）：`0`=string/character.uv.str（growtype_name_* 等）、`4`=string/etc.uv.str（character_create_mode_*、character_job_name_<job>_<grow> 等）、`20`=string/ui.uv.str（create_character_Depth_*、common_* 等）、`99`=dstr.dat 数值 id（21287=删除、21288=结束游戏、7620/7621=删除判定词对）。.str 均为 UTF-16LE `key>文本` 行式。
- **字体**：115US `Fonts\` 无 Gasinamu（90CN 字体）; 现役 DNFForgedBlade-Medium/DNFBitBitv2 的 OS/2 fsType=8（仅位图嵌入）→ Windows GDI `AddFontResourceExW(FR_PRIVATE)`/`AddFontMemResourceEx` 全部拒载（err 实测; 系统 CJK 字体如 msyh 可载）。原版客户端经自有字体栈渲染不受 GDI 限制。GDI 返回**本地化家族名**（微软雅黑非 Microsoft YaHei），按家族名绑定必须用本地化名。
- **职业 etc 命名**：`character/characteretc/<token 去空格>.etc`（knight.etc / gunblader.etc…）; `[key value string] secondGrowTypeEquipmentFileName` 的值行数 = 创角分支槽位数（knight=5）。
- **部分 NPK 条目名为哈希名**（如 sprite_interface2_selectcharacter_ver2_background_large.NPK）：字母序枚举挂载后无法按路径寻址，只有 NpkIndex.etc 能给出真名（而全量索引在子集部署下 fail-closed）。解法 = 工程自有 PAK 树：`Tools\npkutil.exe npk2pak <pack.NPK> -out resources/imagepacks` 转换后经 pakBridge 挂载, FindIMG 命中（实测 3 条目/93 帧）。
- **ver2 背景资产**：基础组大背景 = `Interface2/selectcharacter_Ver2/BackGround/large/BackGround_Large.img`，帧号 = 组内 [image] 序号（事件组用 `BackGround_Large_event_univ.img` 等显式路径）。所在包 = `sprite_interface2_selectcharacter_ver2_background_large.NPK`。

## 推断

- 1depth 网格左/右 moveGroup（±360/±1024 偏移）= 职业卡横向分页机制; 同一容器 id 在多页组重复出现，程序侧消费需去重（首个 = 缺省页）。
- selectgrow_N（Lv.50/75/100）为分支觉醒段选择显示，与创建期分支槽（character_NN）并存，语义分工待 EXE 侧确认。

## 未知及影响

- under.xui 槽位格的运行时构建函数与几何未定位 → 复刻端列表区暂以 provisional 布局呈现。
- 职业显示名 `character_job_name_<job>_00` 在 etc.uv.str 仅覆盖部分职业（at 系/knight 等缺失）→ 真实查表源（可能 dstr/其它表）未定。
- 创建名称校验规则（长度/字符集）未取证。

## 工程接口（DNF复刻）

- 数据面：按消费者闭包用 pvfUtility CLI 定向提取至工程 `script\`（保留原相对路径），运行时零 PVF；dstr.dat 解密导出为 `data\dstr\dstr.txt` 部署。
- XUI 解析：UTF-16LE XML + 类型前缀值（STR:/NUM:/VECTOR:/BOOL:/COLOR:），UIContainer=模板实例（实例 id=容器 id, 多页组去重），CNBoardImage=容器需递归。
- 命名空间解析器按上表映射; 键未命中 fail-honest（日志+键标注），不回退 invented 文案。

## 可重放证据

- CLI：`工具区/pvf-cli\Pvf110.Cli.dll`（env 见 `环境\profiles\115US.profile.json`）。
- dstr 导出：`115US\../../115US/知识区/06_客户端补丁与资源.md dump`。
- 复刻端提取产物：`DNF复刻\script\`（188 文件）; 运行装配日志：`DNF复刻\EngineCpp\build_windows_current\log\boot_log.txt`。
- 字体 fsType/家族名：TTF name/OS-2 表直读（本次用 python struct 探针）。

## 第五转职创角链（当前115US样本）

样本SHA256为739937f4610527e1d56fe4a035754e650ab9b11f666a3c3dd5fafa0cc879d324。五份创角XUI已经有grow_05与第五槽；`0x14172fa60`绑定五张分支卡，`0x14173b270`实际使用AdvIllustCard_Neo.img，职业14/分支5对应帧67。`0x14173bab0`三阶段ClassIllust帧为190/195/200。名称ID为0x6059cbd+job*21+slot，觉醒名ID为0x6059cbe+job*21+stage*5+zero_based_grow，简介为0x6059f15+job*6+slot。当前dstr已有女蓝拳名称/简介，不能把源图片末尾新增的其他职业帧当女蓝拳资源。

本页技能演示由`0x1444839b0`选择类别Intro/Intro1/Intro2与job*6+grow编号；`0x144481be0`从ClientOnly/ReplayList.co及ClientOnly/ReplayList/*.co读文件名/矩形，再调用`0x146f90750` ScenePlayer。女蓝拳编号89，现役三表为dummy，国服引用Replay/Intro/ATPriestInfighter.rep及ATPriestInfighter3rd.rep。background AVI表不是此技能演示消费者，不能整表照搬。

REP外层为CRC32、载荷大小及载荷，`0x146fc6e70`验证后，`0x146fc71e0`读取带类型的record info。`0x146fc72c6`调用`0x146fd2fd0`精确查版本集合，完整构造`0x146fd0f60`登记1.0..1.8；末尾1.7用立即数树键，1.8加载`0x1491f5f00`后经`0x146fd0e40`插入，不能只搜索movss xmm6。当前国服两份女蓝拳演示为1.8，版本入口及外层CRC/大小兼容；graph/drawable和实际播放仍未验，没有依据先打版本补丁。

创建opcode5可以传分支5；`0x141734600`体验事件使用职业/分支/觉醒选择值，完整体验对象链尚未闭合。任务内精确资源与消费者证据位于115US/知识区/04_成长任务与地区.md
