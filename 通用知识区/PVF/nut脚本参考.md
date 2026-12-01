# nut 脚本参考

适用范围：(PVF)

## 常用 API

| API | 说明 |
|-----|------|
| `sq_getJob(obj)` | 返回职业枚举值 |
| `sq_getGrowType(obj)` | 返回转职类型 |
| `sq_IsMyCharacter(obj)` | 是否本方角色 |
| `sq_isPVPMode()` | 是否 PVP 模式 |
| `obj.sq_GetState()` | 获取当前状态 |
| `obj.sq_AddSetStatePacket(state, priority, force)` | 切换状态 |
| `obj.sq_IsCommandEnable(skillIndex)` | 技能指令是否可用 |
| `sq_GetSkillLevel(obj, skillIndex)` | 技能等级 |
| `sq_GetSkill(obj, skillIndex)` | 获取技能对象 |

## UI 加载链

```
loadstate.nut
  → common_function.nut    (通用绘制函数)
  → ui/ui_function.nut     (UI 功能，含 COMBO_UI_APPENDAGE)
  → apjh/lue.nut            (UI 主入口)
      → apjh/skillcooltime.nut
      → apjh/useskill_before.nut
      → apjh/onstartdungeon.nut
      → apjh/oncriticalhit.nut
      → ui/preload/preload_function.nut
      → ui/preload/preload_skill_config.nut
```
