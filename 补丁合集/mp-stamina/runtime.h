#pragma once
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <limits>
#include <mutex>
#include "../client-script-bridge/native_rule_api.h"

#ifdef _MSC_VER
#define MP_STAMINA_CALL __fastcall
#else
#define MP_STAMINA_CALL
#endif

namespace mp_stamina {
constexpr std::uint32_t RecoveryDelayMs = 1500;
// Native UI consumers display raw regeneration * 3; natural MP integrates
// raw regeneration * elapsed_ms / 20000. The rule receives the UI scale so
// the displayed MP amount is restored each second, including Lua callbacks.
constexpr std::int64_t PanelRateMultiplier = 3;
constexpr double NativeRatePerSecondMultiplier = 20.0;

struct Bindings {
    void* (MP_STAMINA_CALL *localActor)(){};
    std::uint32_t (*clock)(void*){};
    std::uint32_t (*previousTick)(void*){};
    int (*currentMp)(void*){};
    void (MP_STAMINA_CALL *initialSpend)(void*, void*, unsigned char){};
    std::uintptr_t (MP_STAMINA_CALL *regenerate)(void*){};
    int (MP_STAMINA_CALL *effectiveRate)(void*){};
    int (*maximumMp)(void*){};
    bool (*evaluateRule)(const dnflua::MpRegenContext&, double&){};
    int (*scaleNatural)(void*, int){};
};

struct DelayState {
    void* actor{};
    std::uint32_t observedClock{}, castClock{};
    bool armed{};

    void Observe(void* currentActor, std::uint32_t now) {
        // Unsigned differences also handle the native 32-bit clock wrapping.
        if (actor != currentActor || (now - observedClock) > 0x7fffffffu) {
            actor = currentActor;
            armed = false;
        }
        observedClock = now;
    }
    void InitialSpend(void* currentActor, std::uint32_t now) {
        Observe(currentActor, now);
        castClock = now;
        armed = true;
    }
    std::uint32_t EligibleMs(void* currentActor, std::uint32_t now,
                             std::uint32_t frameElapsed) {
        Observe(currentActor, now);
        if (frameElapsed > 0x7fffffffu) return 0;
        if (!armed) return frameElapsed;
        const auto sinceCast = now - castClock;
        if (sinceCast <= RecoveryDelayMs) return 0;
        return std::min(frameElapsed, sinceCast - RecoveryDelayMs);
    }
};

class Runtime {
public:
    Bindings api{};

    void InitialSpend(void* actor, void* skill, unsigned char flags) {
        if (actor != api.localActor()) {
            api.initialSpend(actor, skill, flags);
            return;
        }
        const int before = api.currentMp(actor);
        api.initialSpend(actor, skill, flags);
        // This is the native initial skill-cost helper, not a generic MP
        // setter. Its zero-cost/refused outcomes cannot restart the delay.
        if (api.currentMp(actor) < before) {
            const auto now = api.clock(actor);
            std::lock_guard<std::mutex> lock(stateMutex);
            state.InitialSpend(actor, now);
        }
    }

    std::uintptr_t Regenerate(void* actor) {
        const Context previous = context;
        const bool local = actor == api.localActor();
        context = {this, local ? actor : nullptr, 0, 0};
        if (local) {
            context.now = api.clock(actor);
            context.elapsed = context.now - api.previousTick(actor);
        }
        struct Restore {
            Context previous;
            ~Restore() { context = previous; }
        } restore{previous};
        // HP, fractional MP carry, current-MP clamping and native submission
        // all remain in the original function.
        return api.regenerate(actor);
    }

    int EffectiveRate(void* stats, bool nativeMpCallsite) {
        const int rate = api.effectiveRate(stats);
        if (!nativeMpCallsite || context.owner != this || !context.actor ||
            context.actor != api.localActor() || rate <= 0) return rate;
        const auto elapsed = context.elapsed;
        if (!elapsed || elapsed > 0x7fffffffu) return 0;
        std::uint32_t eligible;
        dnflua::MpRegenContext event{};
        event.elapsedMs = elapsed;
        event.gameTimeMs = context.now;
        event.effectiveRegen = static_cast<int>(std::min(
            static_cast<std::int64_t>(rate) * PanelRateMultiplier,
            static_cast<std::int64_t>(std::numeric_limits<int>::max())));
        event.currentMp = api.currentMp(context.actor);
        event.maximumMp = api.maximumMp ? api.maximumMp(context.actor) : 0;
        {
            std::lock_guard<std::mutex> lock(stateMutex);
            eligible = state.EligibleMs(context.actor, context.now, elapsed);
            event.hasInitialSpend = state.armed;
            event.sinceInitialSpendMs = state.armed ? context.now - state.castClock : 0;
        }
        // Cropping the crossing frame prevents the wait interval from being
        // paid back. Native integer rate quantization is at most half a rate
        // unit; its existing fractional MP accumulator retains sub-MP gains.
        double scaled = static_cast<double>(event.effectiveRegen) * NativeRatePerSecondMultiplier
            * static_cast<double>(eligible) / static_cast<double>(elapsed);
        double amount{};
        // Lua receives the full frame, before the fallback's fixed delay.
        // Keep the state mutex out of the cross-module/VM call.
        if (api.evaluateRule && api.evaluateRule(event, amount) &&
            std::isfinite(amount) && amount >= 0 &&
            amount <= static_cast<double>(std::numeric_limits<int>::max()))
            scaled = amount * 20000.0 / static_cast<double>(elapsed);
        const auto recovery = static_cast<int>(std::min(std::round(scaled),
            static_cast<double>(std::numeric_limits<int>::max())));
        return api.scaleNatural ? api.scaleNatural(context.actor, recovery) : recovery;
    }

private:
    struct Context {
        Runtime* owner{};
        void* actor{};
        std::uint32_t now{}, elapsed{};
    };
    inline static thread_local Context context{};
    DelayState state{};
    std::mutex stateMutex;
};
} // namespace mp_stamina
