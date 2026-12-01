# NUT 装备制作体系

## 核心链路

NUT 装备不是由 `.equ` 直接执行脚本，而是由全局加载入口进入职业脚本，再由职业脚本每帧/周期检测装备状态，按条件挂载或移除 AP。

```text
sqr/loadstate.nut
  -> sq_RunScript("equipment/equipment_main.nut")
  -> equipment/equipment_main.nut
  -> equipment_gunner.nut / equipment_atgunner.nut
  -> procAppend_Gunner / procAppend_ATGunner
  -> 判断装备识别标记
  -> 判断动态条件
  -> 挂载 equipment/ap/ap_xxx.nut
  -> AP onStart / onEnd 执行和清理效果
```

## 文件分工

### sqr/loadstate.nut

加载装备 NUT 总入口：

```nut
sq_RunScript("equipment/equipment_main.nut");
```

已有装备 NUT 系统时只追加缺失入口，不能覆盖原文件。

### sqr/equipment/equipment_main.nut

加载职业装备脚本：

```nut
sq_RunScript("equipment/equipment_gunner.nut");
sq_RunScript("equipment/equipment_atgunner.nut");
```

已有快捷栏装备时，需要合并已有 `equipment_gunner`、`equipment_atgunner` 相关逻辑。

### sqr/equipment/equipment_gunner.nut

男枪手装备检测脚本，常见函数：

```nut
function isUsableItem_Gunner(obj, itemIndex)
function drawMainCustomUI_Gunner(obj)
function procAppend_Gunner(obj)
```

核心是 `procAppend_Gunner(obj)`：

1. 判断角色对象有效。
2. 检查 AP 是否已挂载。
3. 读取装备识别标记。
4. 装备不匹配时移除 AP。
5. 判断快捷栏/技能栏等动态条件。
6. 条件满足时挂载 AP。
7. 条件失效时移除 AP。

### sqr/equipment/equipment_atgunner.nut

女枪手装备检测脚本，结构与男枪手一致，函数名通常为：

```nut
function isUsableItem_ATGunner(obj, itemIndex)
function drawMainCustomUI_ATGunner(obj)
function procAppend_ATGunner(obj)
```

### sqr/equipment/ap/ap_xxx.nut

真正执行装备动态效果的 appendage 脚本。

常见入口：

```nut
function sq_AddFunctionName(appendage)
{
	appendage.sq_AddFunctionName("onStart", "onStart_appendage_xxx")
	appendage.sq_AddFunctionName("onEnd", "onEnd_appendage_xxx")
}
```

`onStart` 添加效果，`onEnd` 清理效果。

常见效果包括：

- 光谱效果。
- 被动对象召唤。
- 攻速、移速、释放速度修改。
- 冷却缩减。
- 霸体或特殊伤害类型。
- 音效或动画对象。

### .equ 装备文件

`.equ` 本身不执行 NUT，只提供装备本体和识别标记。

示例：

```text
[skill data up]
	`[gunner]`	169	`[dungeon type]`	`[static]`	19	`+`	13
	`[at gunner]`	169	`[dungeon type]`	`[static]`	19	`+`	13
[/skill data up]
```

职业脚本读取：

```nut
local id = obj.sq_GetIntData(169, 19);
if(id != 13)
{
	local appendage = obj.GetSquirrelAppendage("equipment/ap/ap_115lv_revolver.nut");
	if(appendage)
	{
		appendage.setValid(false);
	}
	return 0;
}
```

这里 `169, 19, 13` 共同构成装备识别方案；制作新装备时应使用唯一识别值，避免互相误判。

## 注册内容

### equipment/equipment.lst

注册装备 ID 与装备路径：

```text
770000001	`character/gunner/weapon/revolver/ren_lv115_myqsdwq.equ`
```

同一装备 ID 可通过修改路径行重定向引用对象。用于职业替换后的默认时装适配时，只改目标 ID 的路径行；若目标职业缺少对应时装部位，路径行可回退到目标职业 basic 同类型装备。

### passiveobject/passiveobject.lst

注册被动对象：

```text
77001	`diy/115lv_revolver/revolver_og.obj`
77002	`diy/115lv_revolver/revolver_smoke.obj`
77003	`diy/115lv_revolver/revolver_people.obj`
77004	`diy/115lv_revolver/revolver_light.obj`
77005	`diy/115lv_revolver/revolver_light_a.obj`
```

AP 中召唤：

```nut
sq_SendCreatePassiveObjectPacketPos(obj, 77001, 0, obj.getXPos(), obj.getYPos(), 0);
```

### audio.xml

注册音效：

```xml
<EFFECT ID="115LV_REVOLVER_BIHWARANG" FILE="sounds\mon\sirocco\bihwarang_finger_snap.ogg"/>
<EFFECT ID="115LV_REVOLVER_BIHWARANG_F" FILE="sounds\mon\sirocco\bihwarang_f_snap_shot.ogg"/>
<EFFECT ID="115LV_REVOLVER_BIHWARANG_A" FILE="sounds\effect\weapon_object\ob_wp_knuckle_invincibility.ogg"/>
```

## 动态检测示例

### 判断 AP 是否已存在

```nut
local isAppend = CNSquirrelAppendage.sq_IsAppendAppendage(obj, "equipment/ap/ap_115lv_revolver.nut");
```

### 统计技能快捷栏空位

```nut
local emptySlotNum = 0;
local skillmgr = obj.getSkillManager();

for(local i = 0; i < 6; ++i)
{
	local skill = skillmgr.getSkill(i);
	if(!skill) emptySlotNum += 1;
}

for(local i = 198; i < 204; ++i)
{
	local skill = skillmgr.getSkill(i);
	if(!skill) emptySlotNum += 1;
}
```

### 条件满足时挂载 AP

```nut
if(!isAppend)
{
	if(emptySlotNum >= 3)
	{
		local appendage = CNSquirrelAppendage.sq_AppendAppendage(obj, obj, -1, false, "equipment/ap/ap_115lv_revolver.nut", true);
	}
}
```

### 条件失效时移除 AP

```nut
if(isAppend)
{
	if(emptySlotNum < 3)
	{
		local appendage = obj.GetSquirrelAppendage("equipment/ap/ap_115lv_revolver.nut");
		if(appendage)
		{
			appendage.setValid(false);
		}
	}
}
```

## AP 效果结构

### onStart

```nut
function onStart_appendage_revolver(appendage)
{
	if(!appendage) return;

	local obj = appendage.getParent();
	if(!obj)
	{
		appendage.setValid(false);
		return;
	}

	local spectrumAppendage = appendage.sq_GetOcularSpectrum("ocularSpectrum");
	if(!spectrumAppendage)
	{
		spectrumAppendage = appendage.sq_AddOcularSpectrum("ocularSpectrum", obj, obj, 100);
	}

	sq_SetParameterOcularSpectrum(spectrumAppendage, 700, 100, true, sq_RGBA(255, 138, 36, 155), sq_RGBA(255, 118, 94, 0), 2, 2, 2);
	sq_SendCreatePassiveObjectPacketPos(obj, 77001, 0, obj.getXPos(), obj.getYPos(), 0);
	sq_SetCustomDamageType(obj, true, 1);

	local attackSpeed = 20;
	local moveSpeed = 20;
	local castSpeed = 20;
	local cooltime = 20;

	local change_appendage = appendage.sq_getChangeStatus("revolver");
	if(!change_appendage)
	{
		change_appendage = appendage.sq_AddChangeStatus("revolver", obj, obj, 0, 37, false, attackSpeed);
	}

	if(change_appendage)
	{
		change_appendage.clearParameter();
		change_appendage.addParameter(CHANGE_STATUS_TYPE_ATTACK_SPEED, true, attackSpeed.tofloat());
		change_appendage.addParameter(CHANGE_STATUS_TYPE_MOVE_SPEED, true, moveSpeed.tofloat());
		change_appendage.addParameter(CHANGE_STATUS_TYPE_CAST_SPEED, true, castSpeed.tofloat());
		change_appendage.addParameter(CHANGE_STATUS_TYPE_COOLTIME_DECLINE, true, -cooltime.tofloat());
	}
}
```

### onEnd

```nut
function onEnd_appendage_revolver(appendage)
{
	if(!appendage) return;

	local obj = appendage.getParent();
	if(!obj) return;

	sq_SetCustomDamageType(obj, false, 0);

	local spectrumAppendage = appendage.sq_GetOcularSpectrum("ocularSpectrum");
	if(spectrumAppendage)
	{
		spectrumAppendage.endCreateSpectrum();
	}

	local po = obj.getMyPassiveObject(77001, 0);
	if(po)
	{
		po.sendDestroyPacket(true);
	}
}
```

## 制作新 NUT 装备步骤

1. 制作装备 `.equ`。
2. 在 `.equ` 写入唯一识别标记。
3. 在 `equipment/equipment.lst` 注册装备。
4. 在 `sqr/loadstate.nut` 加载 `equipment/equipment_main.nut`。
5. 在 `equipment_main.nut` 加载对应职业脚本。
6. 在职业 `procAppend_*` 中合并装备检测逻辑。
7. 在 `sqr/equipment/ap/` 新建 AP 脚本。
8. 在 AP `onStart` 写入效果。
9. 在 AP `onEnd` 写入清理。
10. 如有对象，在 `passiveobject/passiveobject.lst` 注册。
11. 如有音效，在 `audio.xml` 注册。
12. 测试穿戴、脱下、条件满足、条件失效、换图、死亡、复活。

## 合并规则

- 不能覆盖已有 `equipment_main.nut`。
- 不能重复定义同名 `procAppend_*` 函数。
- 新装备逻辑必须合并进已有职业函数。
- AP 路径字符串必须在检测、挂载、获取、移除处完全一致。
- 条件失效和脱装时必须 `appendage.setValid(false)`。
- `onEnd` 必须清理光谱、被动对象、特殊状态。

## 内置手搓增伤框架

此PVF的 `common_common.nut` 中已内置了一套"快捷栏空槽增伤"机制，无需为每件手搓装备单独编写AP脚本。

### 常量（`common_common.nut:1-3`）

```squirrel
increase_damage_rate <- 5       // 每空1个快捷栏槽位 +5%
enable_shoucuo_id <- 10001      // 手搓装备识别ID
EMPTY_SLOT_NUMBER <- 0          // 全局空槽计数
```

### 装备侧（`.equ`）

只需写入正确的 `[skill data up]` 标记即可起效：

```text
[skill data up]
    `[swordman]`    169    `[dungeon type]`    `[static]`    19    `+`    10001
[/skill data up]
```

- 技能ID：169（BackStep，所有职业通用数据通道）
- 数据类型：`[static]`
- 数据索引：19（装备识别标记位）
- 运算符：`+`
- 数值：10001（匹配 `enable_shoucuo_id`）

### 运行侧（`common_common.nut:593-618`）

```squirrel
function setEmptySlotNumber(obj) {
    local id = obj.sq_GetIntData(169, 19);
    if (id == enable_shoucuo_id) {
        // 统计主快捷栏(0-5) + 扩展快捷栏(198-203) 空槽数
        EMPTY_SLOT_NUMBER = emptySlotNum;
    } else {
        EMPTY_SLOT_NUMBER = 0;
    }
}

function getIncreaseDamageRateByEmptySlotNumber(obj) {
    return (increase_damage_rate * EMPTY_SLOT_NUMBER).tofloat() / 100.0;
}
```

### 适用场景

- **使用内置框架**：装备效果为"每空一个快捷栏槽位+X%伤害"时，只需在 `.equ` 写入 10001 识别标记，无需创建 AP 脚本。
- **需要自定义逻辑**：装备有额外特效（光谱、被动对象、攻速移速等）时，仍需走标准NUT装备流程：创建 `ap_*.nut`，在 `procAppend_*` 中合并检测逻辑，可复用内置框架的空槽计数逻辑。

### 已确认的手搓装备实例

| 装备ID | 名称 | 职业 | 武器类型 |
|--------|------|------|----------|
| 101040148 | 巴鲁姆克之剑 | 鬼剑士/缔造者 | 光剑(beamswd) |
| 109000106 | 耀眼女王的银妆刀 | 盗贼 | 匕首(dagger) |

两件装备均只有 `[skill data up]` 标记（`169 static[19] = 10001`），无专用AP脚本，完全依赖内置框架。

## 与传统 .equ 触发装备的区别

传统 `.equ [if]/[then]` 适合固定条件、固定概率、固定冷却：

```text
[if]
	[attack success]
		1
[/if]

[then]
	[appendage]
		3100
	[passive object]
		224303	0	0	0	0	-1	``
	[/passive object]
[/then]
```

NUT 装备适合复杂动态逻辑，例如：

- 判断技能栏空位。
- 判断自定义标记。
- 持续检测条件。
- 动态挂载/移除状态。
- 创建和销毁特效对象。
- 组合光谱、速度、冷却、音效、被动对象。

## 成长装备触发效果实验结论

`[level section ability]` 已实验不支持内嵌完整 `[if]...[then]`，会导致客户端闪退。

成长装备应分层处理：

- 基础面板、属强、暴击等普通属性：继续使用 `[level linear ability]` / `[level section ability]`。
- 固定触发效果：可保留在 `.equ` 根部 `[if]/[then]`。
- 需要随等级成长的触发效果：迁移到 NUT 装备框架，由 `procAppend_*` 检测装备与条件，由 `ap_*.nut` 根据等级或阶段动态计算效果。

结论：`.equ` 负责装备和识别，`procAppend_*` 负责检测，`ap_*.nut` 负责执行和清理。