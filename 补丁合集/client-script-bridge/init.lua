-- The 90CN archive/catalog closure must pass before changing this to '90CN'.
dnf.quest_source('115US')
dnf.log('script loaded; API '..dnf.build())
dnf.on('quest_index_loaded', function(event)
    dnf.log('Lua callback: source='..event.source..' success='..tostring(event.success)..' synthetic='..tostring(event.synthetic))
end)


-- TASK_GROUPED_RULES_V12
-- 按原改造任务维护：每个 do ... end 内的 config 与规则属于同一批任务。
-- SKL/PVF/NPK 的静态数据仍在原资产中维护；这里保留已接通的原生部分。
-- native_options 只是现有桥接接口的汇总，不作为日常调参入口。
local native_options = {}

-- ======================================================================
-- MP体力化
-- 本批次的技能发动耗蓝/分级仍在 SKL；持续耗蓝不重置发动计时。
-- 此处配置与回复函数可热重载，默认保持实扣后1500ms等待和按秒回复。
-- ======================================================================
do
    local config = {
        recovery_delay_ms = 1500
    }

    local function recover_mp(event)
        local eligible_ms = event.elapsed_ms
        if event.since_initial_spend_ms then
            eligible_ms = math.min(eligible_ms,
                math.max(0, event.since_initial_spend_ms - config.recovery_delay_ms))
        end
        return event.effective_regen * eligible_ms / 1000
    end

    dnf.native.on('mp_regen', recover_mp)
end

-- ======================================================================
-- 普攻与冲撞平衡（修改后重启客户端）
-- 倍率相对原补丁输入；冲撞保留额外减半，保持当前正式基线。
-- ======================================================================
do
    local config = {
        basic_attack_scale = 0.5,
        running_collision_scale = 0.5
    }

    native_options.basic_attack_scale = config.basic_attack_scale
    native_options.running_collision_scale = config.running_collision_scale
end

-- ======================================================================
-- 血条显示改造（修改后重启客户端）
-- 怪物每管单位由DNFUI按实际等级的标准HP刷新；末管算法保留。
-- 以下参数只维护仍保留的旧默认回退路径。
-- ======================================================================
do
    local config = {
        default_bar_scale = { numerator = 20, denominator = 9 }
    }

    native_options.default_hp_gauge_numerator = config.default_bar_scale.numerator
    native_options.default_hp_gauge_denominator = config.default_bar_scale.denominator
end

-- ======================================================================
-- 死亡表现改造（修改后重启客户端）
-- 默认档位与五处发射器的数量范围作为同一套表现配置。
-- ======================================================================
do
    local config = {
        default_tier = 1,
        particles = { minimum = 10, maximum = 30 }
    }

    native_options.death_default_tier = config.default_tier
    native_options.death_particle_min = config.particles.minimum
    native_options.death_particle_max = config.particles.maximum
end

-- ======================================================================
-- 有限复活次数显示（修改后重启客户端）
-- 只选择现有窗口显示模式，钱包、复活资格和无限/特殊模式保持原逻辑。
-- ======================================================================
do
    local config = { show_finite_count = true }

    native_options.finite_revive_count = config.show_finite_count
end

-- ======================================================================
-- 自动新任务提示（修改后重启客户端）
-- 仅控制自动提示；手动任务界面和任务实际状态由原逻辑维护。
-- ======================================================================
do
    local config = { automatic_popup = false }

    native_options.auto_quest_popup = config.automatic_popup
end

-- ======================================================================
-- 主线剧情副本推荐队伍（修改后重启客户端）
-- 原生人数检查会先查「允许组队的副本」表，未命中就把上限压成 1；
-- 表里没有的剧情副本即使 PVF 已改成 4 人，UI 仍显示无法组队。
-- story_party_whitelist 让入场检查的查表按命中处理，直接使用 PVF 副本上限；
-- story_party_ui_whitelist 让选图卡片「推荐队伍」的同一张查表也按命中处理，
--   这样界面显示与实际能否进本一致；story_party_limit 是回退值兜底。
-- ======================================================================
do
    local config = {
        story_party_whitelist = true,
        story_party_ui_whitelist = true,
        story_party_limit = 4
    }

    native_options.story_party_whitelist = config.story_party_whitelist and 1 or 0
    native_options.story_party_ui_whitelist = config.story_party_ui_whitelist and 1 or 0
    native_options.story_party_limit = config.story_party_limit
end

-- ======================================================================
-- 经典装备说明
-- hide_fame 修改后重启；行距和语义配色可热重载。
-- 布局/绘制与特殊内容继续由说明组件执行，资源仍直接修改 NPK。
-- ======================================================================
do
    local config = {
        hide_fame = true,
        line_pitch = 13,
        palette = {
            white  = 0xffffffff,
            green  = 0xff1eff96,
            red    = 0xff3232ff,
            gray   = 0xffaaaaaa,
            yellow = 0xff00ffff,
            cyan   = 0xffedd568
        }
    }

    native_options.hide_fame = config.hide_fame
    native_options.tooltip_line_pitch = config.line_pitch
    native_options.tooltip_color_white = config.palette.white
    native_options.tooltip_color_green = config.palette.green
    native_options.tooltip_color_red = config.palette.red
    native_options.tooltip_color_gray = config.palette.gray
    native_options.tooltip_color_yellow = config.palette.yellow
    native_options.tooltip_color_cyan = config.palette.cyan
end

-- 一次提交各任务的原生配置，由现有桥接统一校验；日常只改上方对应任务。
dnf.patch.configure(native_options)
