#pragma once
#include <limits>

static std::atomic<unsigned> nativeRuleDelivered{0}, nativeRuleRejected{0};

static int luaNativeOn(lua_State* l) {
    auto current = owner(l);
    if (current->configurationClosed)
        return luaL_error(l, "native rules are declared during initialization only");
    if (std::strcmp(luaL_checkstring(l, 1), "mp_regen"))
        return luaL_error(l, "unknown native rule; available: mp_regen");
    luaL_checktype(l, 2, LUA_TFUNCTION);
    if (current->mpRegenRule != LUA_NOREF)
        return luaL_error(l, "duplicate mp_regen native rule");
    lua_pushvalue(l, 2);
    current->mpRegenRule = luaL_ref(l, LUA_REGISTRYINDEX);
    return 0;
}

static int invokeMpRule(lua_State* l) {
    const auto event = static_cast<const dnflua::MpRegenContext*>(lua_touserdata(l, 1));
    lua_rawgeti(l, LUA_REGISTRYINDEX, activeRuntimeVM->mpRegenRule);
    lua_createtable(l, 0, 9);
    const auto number = [&](const char* name, double value) {
        lua_pushnumber(l, value); lua_setfield(l, -2, name);
    };
    number("elapsed_ms", event->elapsedMs);
    number("game_time_ms", event->gameTimeMs);
    number("effective_regen", event->effectiveRegen);
    number("current_mp", event->currentMp);
    number("max_mp", event->maximumMp);
    if (event->hasInitialSpend) number("since_initial_spend_ms", event->sinceInitialSpendMs);
    number("generation", generation.load());
    lua_call(l, 1, 1);
    return 1;
}

extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaEvaluateMpRegen(
    const dnflua::MpRegenContext* event, double* amount) {
    if (!event || !amount || event->size != sizeof(*event) || event->version != 1 ||
        !event->elapsedMs || event->elapsedMs > 0x7fffffffu || inSkillCallback)
        return FALSE;
    VMGuard lock;
    auto current = activeRuntimeVM;
    if (!current || current->mpRegenRule == LUA_NOREF || current->mpRegenFaulted)
        return FALSE;
    auto l = current->state;
    const int top = lua_gettop(l);
    // Table allocation and the user callback both run inside pcall, so the
    // VM memory limit cannot longjmp across the native caller's frames.
    lua_pushcfunction(l, invokeMpRule);
    lua_pushlightuserdata(l, const_cast<dnflua::MpRegenContext*>(event));
    // Per-frame rules are pure scalar calculations. A failed generation falls
    // back once, without retrying an error or instruction loop every frame.
    inSkillCallback = true;
    lua_sethook(l, budget, LUA_MASKCOUNT, 20000);
    const int error = lua_pcall(l, 1, 1, 0);
    lua_sethook(l, nullptr, 0, 0);
    inSkillCallback = false;
    if (error) {
        ++nativeRuleRejected;
        current->mpRegenFaulted = true;
        logLine(lua_tostring(l, -1));
        logLine("native_rule=mp_regen disabled_until_valid_reload; previous_native_policy_retained");
        lua_settop(l, top);
        return FALSE;
    }
    if (lua_isnil(l, -1)) {
        lua_settop(l, top);
        return FALSE;
    }
    const double result = lua_type(l, -1) == LUA_TNUMBER ? lua_tonumber(l, -1) : -1.0;
    lua_settop(l, top);
    if (!std::isfinite(result) || result < 0 ||
        result > static_cast<double>(std::numeric_limits<int>::max())) {
        ++nativeRuleRejected;
        current->mpRegenFaulted = true;
        logLine("native_rule=mp_regen invalid_amount disabled_until_valid_reload");
        return FALSE;
    }
    *amount = result;
    if (!current->mpRegenObserved) {
        current->mpRegenObserved = true;
        logLine("native_rule=mp_regen first_result_delivered");
    }
    ++nativeRuleDelivered;
    return TRUE;
}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaNativeRuleDelivered() {
    return nativeRuleDelivered.load();
}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaNativeRuleRejected() {
    return nativeRuleRejected.load();
}
