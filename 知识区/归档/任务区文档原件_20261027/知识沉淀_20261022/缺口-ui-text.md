> 分析员 gap-ui-text，2026-10-22，只读分析。

**前置提醒（影响"只存在于任务区"这一前提）**：`115US/任务区/` 下这批目录已在 `115US/知识区/归档/<同名目录>/` 有逐字节镜像（我抽样 4 份 md5 全同）。所以下列条目是"未进正文/未进通用知识区"，不是"只存在于任务区"。落点建议按"正文文件"给。

## A. 未覆盖的可复用结论（25 条，价值降序）

- 115US 的 HUD 世代由 EXE 硬编码为 2026：唯一加载 `UI/HUD/2026/main.xui`（blob `0x149CF4310`，唯一引用点 `0x143046561`→`0x143046568`），无版本分支；`ui/hud/hud.xui`/`hud2.xui`/`2019style*` 在 xorstr 全量 216,815 条里 0 命中=死资源 | 来源:选图难度界面90CN还原_20261013/exe-index/HUD_世代与选择机制.md:19-46 | 落点:通用知识区/115US-EXE/HUD主HUD装配与世代.md | 类型:机制
- 2026 子面板全由 `UIPath` 数据驱动（EXE 只硬编码主入口+主图集 `Interface2/hud/2026/HUD.img`@`0x143048C60`，子 xui 由 UI 框架递归加载）；解析器 `0x143046470` 按 **81 个控件名**取件（`hud`/`drawOrder%i`/`center`/`left`/`right`/`hp`/`mp`/`fatigueGauge`/`expBar*`/`informationFolder`…）⇒ 可纯 PVF 改几何，铁律「只改 Pos/Size/ImagePack/imageIndex，不增删控件、不改类型」 | 来源:选图难度界面90CN还原_20261013/center-hud/中央主HUD_机制对比.md:137,310 | 落点:同上 | 类型:机制
- 90CN 中央主 HUD 布局是 `ui/hud/hud2.xui`（不是 `hud.xui`）：虚拟空间 800×600 内根容器 `Pos(0,508) Size 800×92`（`0x5C`=92、`0x320`=800、`0x1FC`=508）；三条横排循环各 6 格、**28×28、步距 30**：物品 (92,54)、技能 (532,62)、EX 技能 (532,24)，且 **92 高自洽/无第三排** | 来源:HUD与字体国服化_20261013/work/90cn_hud_coords.md:15-23,39 | 落点:通用知识区/115US-EXE/HUD主HUD装配与世代.md | 类型:数字
- 球位分区：左侧 `[0,92)` 是 HP 球、右侧 `[710,800]` 是 MP 球位，MP 按 `xRight−GetWidth(img0)`（=800−88/90）右锚定（`sub_1CBD4A0` 的 `this+500`）| 来源:同上:24,144 | 落点:同上 | 类型:数字
- 槽位 28×28 三重印证：`SetSize(28,28)` 立即数 3 处 ＝ `Interface/ExSkillQuickSlot.img` 唯一帧 28×28 ＝ `Interface/keyshortcut.img` 每帧 28×28；槽框覆盖层画在 **(x−1,y−1)**（即 30×30 级）| 来源:同上:158-163,177 | 落点:同上 | 类型:数字
- 90CN 状态/活动图标行由 EXE 平铺：x **步进 21**、数字堆叠偏移 **(+9,+7)**、起点 `a2+2`、图集 `Interface/status_icon.img`（234 帧 23×23）/`status_icon_cn.img`（126 帧），帧号由图标 ID 换算，返回 **99999** 则跳过不画 | 来源:同上:44,169 | 落点:同上 | 类型:数字
- 115US「活动」按钮=专用控件类 `InfomationButtonFolderBox`（类 blob `0x14A6C9CD8`、注册桩 `0x144FEFDA0`、源 `RDAR/InformationButtonFolderBox.cpp`）；`widthMaxCount` 默认 7 **只是每行上限**，改大不展开；折叠排布在 `0x14332D230`（唯一直接调用 `0x143329DAF`），显示项 **stride 0x40**、`+0x00 type`(0=行容器/1=图标项)、`+0x868/+0x870` 为列表 X/Y 偏移 | 来源:选图难度界面90CN还原_20261013/center-hud/exe_m6/M5_活动图标平铺_设计.md:22-40,53-60 | 落点:同上 | 类型:机制
- 90CN **没有** `InfomationButtonFolderBox`（grep 0 命中），其图标行由 EXE 平铺 ⇒ 「折叠→平铺」不是单点补丁，必须重写控件类排布（PVF 只能改位置与上限）| 来源:中央主HUD_机制对比.md:103-109 | 落点:同上 | 类型:边界
- 2026 与经典主图集 **0 帧内容相同**（PNG-md5 全异，仅 index 87 同尺寸 27×27；跨索引按尺寸反查只 24/103 可配且多对多歧义）⇒ 「按索引把经典帧换进 `2026/HUD.img`」不可行，只能整条目换或改 xui 指向 | 来源:hud-port/port_plan.md:39-41 | 落点:HUD主HUD装配与世代.md | 类型:边界
- `Interface2/hud/hud.img`（v5/187 帧/509,866B）整条目 sha256 `40234e11…` 两侧相同；`hud.img`↔`hud02.img` 同包同索引 **165/169 帧逐像素全同**，例外仅 77/78/79（35×35 内容异）与 80（35×35 vs 34×35），且这 4 帧在 2026 五子 xui 与 90CN hud2/hud.xui **零引用** | 来源:center-hud/resources/图集对照册.md:211-217,246-251 | 落点:HUD主HUD装配与世代.md | 类型:数字
- 外部索引客户端的「既有包内新增条目」是第③类原语，官方 `npkindex-sync` 三条路都不覆盖：`--allow-prefix-extra` 只平移既有行（新行仅记 unmapped，L237-238）、`append-groups` 拒绝既有包（L384 `pack in groups`）、`apply` 要求行数/总数不变（L301-309）| 来源:center-hud/resources/ETC补行结论.md:14-18,95-99 | 落点:通用知识区/115US-EXE/NPK外部索引与资源加载.md | 类型:方法
- `NpkIndex.etc` 结构：expanded=组序列，每组 `count u32 + plen u32 + 组名 + count×(path_len u32 + path + offset u32 + size u32)`；zlib level 9、14,443 组/363,907 记录；补行算法=目标组记录块尾部插入 + 组头 count+N，插入点前后字节逐字节保持 | 来源:ETC补行结论.md:107-114 | 落点:同上 | 类型:方法
- 新增 1 条 NPK 条目 ⇒ 索引头 **+264B**，全部既有条目 offset 均匀平移（4 条=+1056，row0 6388→7444）| 来源:center-hud/resources/候选与同步计划.md:106-107,215 | 落点:同上 | 类型:数字
- 硬链接隔离镜像法：37GB/14,491 文件 `cp -al` 建镜像，只对镜像内 `NpkIndex.etc` **先 rm 断链再 cp** 候选（避免写穿伤现役），跑完 `rm -rf` 并复核现役哈希未变 | 来源:ETC补行结论.md:144-154 | 落点:同上 | 类型:方法
- 官方 `append-groups` 走「全新小包」可行，两个坑：磁盘文件名必须**小写 `.npk`**（否则 `requested NPK basenames not found`）、`pack_prefix` 须以 `/` 结尾；原组残留 1 条 unmapped 属可接受外观偏差 | 来源:ETC补行结论.md:193-209 | 落点:同上 | 类型:方法
- 「资源缺失」假象真因：`sprite/interface2/hud/luck_gauge/luck_gauge.img` 已由既有组 `sprite_interface2_hud_aura_gauge.npk` row=1 **off=580 size=5,195** 以别名块提供（该包 entries=2，`aura_gauge.img` 与 `luck_gauge.img` 共用同一物理块）⇒ 零落盘 | 来源:exe-index/HUD_剩余项_消费者定位.md:324-327 | 落点:NPK外部索引与资源加载.md | 类型:机制
- 假阴性口径：Pvf110 body 是 `LCG("mAIn")+zlib` 压缩态，`extract` 上 grep 文本**必然 0 命中**，须用 `decompile`/`search`；`etc/techimageindexfile.etc` 每行 10B = `[u8 00][u16 id][u8 00][u16 0x0600][u32 payload]`，id 连续且==行号（7,972 条=79,720B÷10）| 来源:HUD_剩余项_消费者定位.md:203-228,268-276 | 落点:同上 | 类型:方法
- ID 表是**代内序号**：同 ID 在两代/两表指向不同路径（115US file1 同ID同路径仅 252/60000、file2 0/61,289）⇒ 不可跨代当标识；`NpkIndex.etc` 整体加密，ascii/utf16 对包名 0 命中，只能走工具 | 来源:同上:309,338 | 落点:同上 | 类型:边界
- 手术式帧替换的可复用命令链：`npkutil copy-frames <源> <img> -base-npk … -map map.json -out new.img -replace-live`（`-replace-live` 为本轮新增开关：允许覆盖 `direct` 活帧、仍拒 `link`；原实现只能填 1×1 占位）；`-map` 为 `[{"source":N,"target":N}]` 按语义索引；回注 `replace-entry … -expected-npk-sha256 H1 -expected-body-sha256 H2` 双守卫 | 来源:选图难度界面90CN还原_20261013/方案与取证.md:84-88 | 落点:06_客户端补丁与资源.md | 类型:方法
- 汉化源侧禁则：90CN 对应帧是**韩文**时不可作汉化源——`Interface/selectdungeon02.img` #207-209（일/시간/분）、#220（무료입장）保留英文，属已知未闭合缺口 | 来源:方案与取证.md:103 | 落点:06_客户端补丁与资源.md | 类型:边界
- 新增字符串不必复刻加密：blob 首 2 字节 `A1 2C` 是"已就地解密"哨兵，写 `A1 2C 00 00`+UTF-16LE+`00 00`，解码器直接 `ret rcx+4`；新 blob 可放 `.text` 末页零填充区 `0x149185D80` 起（raw 覆盖到 `0x149186000`，可执行）| 来源:HUD与字体国服化_20261013/work/字体三端差异表.md:21-35 | 落点:通用知识区/115US-EXE/EXE字符串混淆与xorstr解码.md | 类型:方法
- 「国服像宋体、本端像黑体」真因**不是字体名**：`InitFontSystem`(0x145999470) 首槽先 `call 0x146EC0DE0` 判系统有无 `gulim.ttc`，中文 Windows 都走兜底，差别只在兜底常量——115US `Noto Sans SC Bold`/`Fonts/NotoSansSC-Bold.otf` vs 国服 `Noto SerifSC SemiBold`/`Fonts\gulim.ttc`；修 `0x14599957A`+`0x1459995AA` 两条 lea 即切换（font-cn-align2）| 来源:HUD与字体国服化_20261013/work/字体补丁故障分析.md:161-193 | 落点:通用知识区/115US-EXE/字体栈与文本渲染.md | 类型:机制
- 闪退硬不变量与具体坑：凡被 `InitFontSystem`/合成器绑定的 `Fonts\` 路径必须真实存在；把 4 处改成不存在的 `Fonts/gulim.ttc`(×3)+`Fonts\SimSun.ttc`(×1) 后启动弹「字体系统初始化失败 (6)」→ `exit code=0x00000001`；其中 `0x14700E07D` 是**合成器默认字体**（原值 `Fonts\NotoSansSC-Regular.otf`）| 来源:同上:35-68 | 落点:同上 | 类型:边界
- 口径纠正：115US 绑定表**本来就是国服那张表**（7 个面名集合逐字相同、路径集合 国服⊇115US），那 22 处「改成 SimSun」是在改已对齐部分；国服多出的 `gulim.ttc`/`SimSun.ttc`/`simsun.ttc` 四写法国服自身也不存在（靠面名回落）| 来源:同上:120-138 | 落点:同上 | 类型:口径
- 改字体前的预检闸：`fontcheck.py <exe> 0x145999470 0x14599B798 0x146E8C7D0 <root>`，把 `InitFontSystem` 46 个解码点还原成 (路径,面名) 并逐条核文件存在性，任一缺失 exit=1 即禁写 EXE | 来源:同上:75-84 | 落点:同上 | 类型:方法
- 定向回退法（改界面不伤并行任务）：先 `pvfUtility hash-index` 对 `ui/`(34,744)+`worldmap/`(660)=35,404 条双侧比对，只回写 **13 条**差异；NPK 取「M3 之前」备份而非最早 `.orig`，因中间夹着他方汉化帧替换 | 来源:HUD与字体国服化_20261013/work/revert-20261013/还原说明.md:18-58 | 落点:06_客户端补丁与资源.md | 类型:方法
- 选图页底部键位条：#76（553×28，整条烘焙 3 组提示）在 115US IMG 内**原样存在且与 90CN 逐字节相同**，改 `imageIndex` 360→76 并删 `KEY_GUIDE_{NORMAL,WITH_HEROES}` 两子树即可（28,332B→19,984B）；代价=丢 115US 的「Shift 选择最低/最高难度」提示 | 来源:方案与取证.md:158-164,200-203 | 落点:通用知识区/115US-EXE/选图界面资源组合机制.md | 类型:机制
- SDU 校验口径：每条=`职业 技能ID 范围 类型 索引 运算 值`，索引=目标列号，`[level info]` 首 token=cols、行数=(总token−1)/cols，**idx≥cols 即越界**；判定链六步=level info 列值形态族→`[check change old info]`→`[tool AttackRate Level Data]` 首字段→`[option group]→[tooltip data]`+`skill.uv.str`→90 版旧 property 三元组→装备文案；`holymace.skl` 缺 `[/level info]`（全库唯一，US/国服同源）按 `[/dungeon]` 收束后 cols=8/30 行 ⇒ NO-LEVELINFO 是扫描器假异常 | 来源:百科辞典文案与飘零图标_20261014/校对记录.md:7-13;实现与交付.md:295-302;work/holymace_no_levelinfo_resolution.md:20-32 | 落点:通用知识区/115US-EXE/技能数据读取与Lua扩展.md | 类型:方法
- Lua 生效边界：MP 公式与说明配色/行距**可热重载**（改 `lua115/reload.request` 修改时间即请求整份重载）；普攻/冲撞/默认血条比/死亡参数/复活显示/自动提示/名望行属**启动参数**，改了必须重启（运行中重载会保留旧 VM 并记录需重启）；验收看 `lua115/bridge.log` 的 `API12`、`startup_patches=applied changed_sites=0 disk_exe_unchanged=1`、`native_rule=mp_regen first_result_delivered` | 来源:Lua实际Mod工具_20261019/实施与交付.md:9,30 | 落点:06_客户端补丁与资源.md | 类型:机制

## B. 已在正文、无需搬运（8 条）
1. NPK 手术式帧替换 + 三件套自校验 + `--all-existing/--allow-direct-realign` 语义（06:59,69；沉淀:2）
2. 全量帧级汉化 851 包/24,376 帧、`text-diff` 判据、排除 monster_hp 与 sprite_interface2_hud（06:68；沉淀:1）
3. 字体真伪按**轮廓坐标**判定 + A/B 类替换规则（06:54；沉淀:1）
4. `dstr 46229` 双语义（变身活动 vs 可装备职业行，唯一消费者 `0x14685879B`）（06:63）
5. `\t[x]` 编译成 type=6 导致标签流中止、`[cooltime]/[buff]/[pvp]` 是原生合法 TAB（06:64）
6. 选图页资源链与 `SwitchBoxForRDAR` 运行期覆盖 389 号帧、旧 XUI 属性 `BaseImgIndex=91` 不代表实际绘制（选图界面资源组合机制:11,19）
7. font-clarity 两字节独占 + P3 被 font-cn-align2 回退致 90CN 组件守卫失败（06:49）
8. 副本难度五位向量 + `[designate dungeon difficulty]` + 服务端 `Select` 校验（副本难度选择机制:9-11）

## C. 已作废/被否决（10 条）
1. 「90CN 只有经典 `hud.xui`」→ 实为 `hud2.xui`（`hud.xui` 在两代都是死资源）；依据:HUD探查_主HUD与活动图标行.md:52-56 vs 中央主HUD_机制对比.md:18-19
2. 「改 `MainMenuWindowVer3→Ver2` 两处 .rdata 等长串即还原经典 HUD」→ 单独落**必坏**（2026 解析器按 2026 控件名取件，取件全空）；依据:中央主HUD_复原方案.md:79-80,206
3. 「幸运值条资源缺失，补 `sprite_interface2_hud_luck_gauge.NPK` 即可」→ 零落盘，候选包**不得部署**（别名块已提供，误放文件删除即恢复）；依据:HUD_剩余项_消费者定位.md:320-328
4. 「`techimageindexfile*.etc` 是纯整数表、不含路径」→ 压缩态 grep 的假阴性，结论撤回；依据:同上:21,337
5. 「`bottabpanel/toptabpanel` 由 EXE 硬编码绘制」→ 两代 EXE + 5,214 个 `ui/**.xui` 四路零命中=死资源；依据:hud-port/port_plan.md:100
6. 「22 处绑定改 SimSun + 4 处 gulim/SimSun.ttc 可对齐国服」→ 触发失败(6)，34 条补丁整体回退；依据:字体补丁故障分析.md:115-138
7. 「往 `Fonts\` 塞 5 个 face 别名文件」→ 用户裁定为旁路修补，且 5 个名字全树+EXE 零引用=无效；依据:HUD与字体国服化_20261013/状态.md:142-151
8. 「把 LLA 块搬到 `[icon]` 之后修图标空白」→ 用户否决，逐字节回滚（SHA 与回滚前完全相同）；依据:百科辞典…/实现与交付.md:129-145
9. 「fix2：技能全死→折算 `[skill attack data]`」→ 用户裁定不等价，折算范围 9 组收缩到 1 组；依据:同上:347-359
10. 「`atlas_report.md` §1.1：115US 全包缺 `Interface2/HUD/HUD.img`」→ 已过期（现役含该条目且与 90CN 逐字节相同）；依据:中央主HUD_机制对比.md:267

## D. 明确未闭合（8 条）
1. M5′ 活动图标平铺：仅完成设计与 list item 结构实证，**代码洞未实现**、未进候选 EXE（唯一直接调用点 `0x143329DAF` 已定位）。
2. 球体实际取哪套图集未闭环：`0x145215A90` 同时加载经典 `UI/HUD/hpmp_vessel.ani` 与 `Interface2/HUD/2026/HPMP_vessel.img`，`0x144A7AF60` 只用 2026。
3. 90CN 侧 HP/MP 器皿精确 rect（疑由 ANI 数据决定）、状态图标行绝对起点、经验条/Lv/SP 帧号均未定位。
4. 新增 `hud.img` 在 ETC 未映射时运行期能否解析未实机（先例：现役 10 个 darkelftemple 包各 1 条 unmapped 仍正常）；新增同名条目是否影响公会争霸战/连击燃烧/booster/PvP 取图未回归。
5. 字体：国服 SimSun/gulim「文件不存在」的回落终点未定；其余 16 处 `Noto Sans SC Regular/Bold` 逐槽未定；`simsun.ttc`/`NotoSansKR-*.ttf` 名字与字形不符（实为 Noto Sans SC）未处置。
6. SDU 校对三个待裁定项（EZ-10 残余 `{1}` 实为「爆炸大小比率+10%」、奔流伽蓝 `[priest]21 col0=持续时间`、惩罚之锤 `{18}→{0}` 轴选择）；P1 余约 15,600 条未做。
7. 幸运值条「谁按槽位号取图」未定位（`techimageindexfile*.etc` 在 115US EXE 里的装载点按名未定位）。
8. 界面 90CN 化已按用户裁定整体回退，现役**无**任何 90CN HUD 效果；重启需从 `work/revert-20261013/current/` 三件套切回。

（全程只读，未修改任何文件。）
