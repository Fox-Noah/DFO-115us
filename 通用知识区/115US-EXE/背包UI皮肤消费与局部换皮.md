# 背包UI皮肤消费与局部换皮

## 样本与适用范围

2026-10-01定向静态观察115US当前`DFO.exe`，SHA256 `739937F4610527E1D56FE4A035754E650AB9B11F666A3C3DD5FAFA0CC879D324`。下列地址是该样本的VA，只适用于已定位的背包窗口、CNTab/CNButton及POPUPWINDOW读取/绘制链。没有进程附加或客户端运行观察，其他版本需重新确认消费者。

证据入口：`./知识区/06_客户端补丁与资源.md

## 实际入口

背包构造链约`0x1458D5E35`引用解码字符串`UI/Inventory/ItemInventoryWindow_2021.xui`，向`0x145F6DA20`传窗口ID `0x219`。不能因为旧版同名XUI存在，或资源包写入成功，就认定旧版脚本是当前消费入口。

## CNTab材质合同

已证静态链：`0x146F8B2B0`解析CNTab，并在`0x146F8B65A`调用通用按钮解析器`0x146EDD5D0`。后者读取`ImagePack`、`UpImg`、`OverImg`、`DownImg`、`DisableImg`、`ButtonDrawType`、状态偏移、缩放及NinePatch等。该已检查的解析链未读取旧90CN的`patternImgPack`、`PatternImgWidth`和`PatternLeft/Middle/RightImgIndex_*`。

`0x146F784E0`识别`PatternDraw`、`CustomImageDraw`、`DodgeDraw`，CustomImageDraw返回1。CNTab解析器相应选择回调`0x146F8AAB0`（选择位置`0x146F8B74D`）；该回调调用`0x146EBBA60`绘制状态图像，再保留通用文字。旧Pattern切片可按当前控件尺寸组装成完整四态帧，通过当前字段引用，不必改全局共用纹理。

接口意义：局部换皮可采用`TabButtonDrawType=CustomImageDraw`及`ButtonDrawType=NORMALIMAGE`、完整状态帧，避免只复制旧字段。原生端帽、中段、状态、逻辑尺寸与动态文字是资源合同的一部分。最终状态选择、字体和后续覆盖尚无本次运行证明。

## POPUPWINDOW解析与绘制分离

`0x145F6F850`解析`IsCustomImageWindow`、CustomBody/Title/TitleDeco的ImagePackName和图像索引，以及标题高亮索引。`TileStartingFrame`、`TileSize`等旧字段不是此解析器的有效皮肤入口。字段读取成功仅证明值进入皮肤状态。

`0x1467AB910`调用`0x141324150`设置类型，原类型5映射为14。绘制分派`0x1467A2110`在其条件下选择现代Body/标题装饰`0x144A8A920`、`0x144A88440`或旧式Body/标题`0x144A89D70`、`0x144A878D0`。现代Body核心`0x144A8A980`硬编码NinePatch167/168及中段X=40:148、Y=20:111，未使用自定义Body包/帧。该事实解释“自定义字段已读入但背景不变”的一种静态原因；没有本次运行归因证明。

皮肤解析`0x1467A52F0`在自定义标志下把Body、Title、Glow、Deco包/帧填入绘制信息。旧式Body核心`0x144A89DD0`读取所选Body帧，中段固定X=9:22、Y=9:24；旧式标题`0x144A87C40`读取Title与Glow，默认标题中段X=22:34，高亮经`0x144A87950`加色叠加。`0x144A881C0`仍负责动态标题文字，缺省Deco不会取消该文字调用。

接口意义：只改自定义字段不够，还须证明最终绘制分支使用这些字段。对于静态可达的旧式路线，候选资源可保留原生边缘，再把中段适配至固定区间；例如31×33 Body、56×36 Title。TileType0能否让具体背包实例最终采用旧式路线，还依赖运行窗口类型/分支状态，当前只作候选推断。

## 原始材质与标题附件

90CN主窗口默认WindowCommon97–105的中心与旧CN备份包相同索引的蓝色中心不同。使用原始90CN截图及对应脚本确认真实材质族，不能凭文件名或索引相近互换。

标题9/10/11是36px逻辑画布，Y基点8；高亮109/114/115为独立加色层。保留画布/基点并分开图层，避免预烘焙高亮再叠一次。`CustomTitleDecoImageIndex`参与居中装饰，不是左侧背包徽标的挂点；左侧专用徽标须另查附件消费者或以局部非交互图像承载，不能声称候选坐标已有运行证据。

## 格区与隔离边界

`0x146F40170`检查到的格区字段包括GridColumn、GridRow、CellStartPos、CellWidth/Height、四向边距及滚动配置，没有格框材质字段。格框/滚动条最终绘制链尚未在本次闭合；没有证据支持用任意旧字段直接换皮。

背包局部材质可追加到已有专用Inventory IMG尾部，保留原帧、链接、载荷及其他条目，同时维护独立NpkIndex偏移/大小合同。禁止将共用WindowCommon/NinePatch全局换色当作背包局部效果。资源回读、索引和脚本哈希仅是文件证据，不能替代客户端加载及交互证明。
