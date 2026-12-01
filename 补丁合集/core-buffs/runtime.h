#pragma once
#include <windows.h>
#include <MinHook.h>
#include <intrin.h>
#include <array>
#include <climits>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include "../equipment-basic-attacks/runtime.h"
#include "../equipment-conditions/epic_jewelry_events.h"
extern "C" {
#include "../client-script-bridge/vendor/minhook-1.3.4/src/buffer.h"
}

namespace core_buffs {
struct Buff {
    int job;
    int skill;
    std::uint64_t appendage;
};

inline constexpr Buff Robotics{5, 46, 18};
inline constexpr Buff LightWeapon{1, 30, 0x3ef};
inline constexpr Buff StrongFist{1, 37, 5};
inline constexpr Buff Faithful{12, 114, 0x3c9};
inline std::uintptr_t image{};
inline bool installed{};

template<class F> F Native(std::uintptr_t rva) {
    return reinterpret_cast<F>(image + rva);
}
template<class T> T Read(const void* object, std::size_t offset) {
    T value;
    std::memcpy(&value, static_cast<const unsigned char*>(object) + offset, sizeof value);
    return value;
}
template<class F> F Method(const void* object, std::size_t offset) {
    return Read<F>(Read<void*>(object, 0), offset);
}

using GetObject = void*(__fastcall*)(void*);
using GetInt = int(__fastcall*)(void*);
using SkillData = void*(__fastcall*)(void*, int, bool);
using SkillLevel = int(__fastcall*)(void*, int);
using StaticData = int(__fastcall*)(void*, int, void*);
using ActorEvent = void(__fastcall*)(void*, void*);
using RegisterAppendage = void(__fastcall*)(void*, void*, void*, bool, void**, std::uint64_t, int, void*, int);
using SetAppendageActive = void(__fastcall*)(void*, bool);
using FindAction = void*(__fastcall*)(void*, int);
using StateAction = void(__fastcall*)(void*);
using ElementStrength = int(__fastcall*)(void*, int);
using WriteAttack = void(__fastcall*)(void*, void*, void*);
using WriteActionAttack = void(__fastcall*)(void*, void*, int);
using SpawnFireBreath = void(__fastcall*)(void*, const int*, void*, float);
using ReadClock = std::uint32_t(__fastcall*)(void*);
using TickTimer = bool(__fastcall*)(void*, int);

inline ActorEvent actorEvent{};
inline RegisterAppendage registerAppendage{};
inline SetAppendageActive setAppendageActive{};
inline thread_local bool* roboticsReplacement{};
inline GetInt actionLevel{};
inline StateAction processGOperator{};
inline StaticData staticData{};
inline SkillLevel skillLevel{};
inline int(*extraSkillLevel)(void*, int, int){};
inline StateAction fireEnergyBall{}, applyFaithful{};
inline ElementStrength elementStrength{};
inline WriteAttack writeAttack{};
inline WriteActionAttack writeActionAttack{};
inline SpawnFireBreath spawnFireBreath{};
inline ReadClock coronaFireClock{};
inline TickTimer tickTimer{};
inline GetInt lightningAngle{};
inline GetInt formLifetime{};

inline bool Dungeon() {
    if (!installed) return false;
    auto* scene = *Native<void**>(0xe66c090);
    return scene && Native<GetInt>(0x59a90f0)(scene) == 3;
}

inline int Job(void* actor) {
    return Method<GetInt>(actor, 0x12e0)(actor);
}

inline void* CurrentScene() {
    auto* manager = *Native<void**>(0xe66c090);
    return manager ? Native<GetObject>(0x59a9080)(manager) : nullptr;
}

inline std::uint32_t ActorTime(void* actor) {
    return Native<std::uint32_t(__fastcall*)(void*)>(0x6e9f840)(
        static_cast<unsigned char*>(actor) + 0x138);
}

struct RoboticsWindow {
    void* actor{};
    void* scene{};
    std::uint32_t start{};
    std::uint32_t duration{};
};
inline RoboticsWindow roboticsWindow{};

inline bool RoboticsActive(void* actor) {
    return roboticsWindow.actor == actor && roboticsWindow.duration &&
        roboticsWindow.scene == CurrentScene() &&
        ActorTime(actor) - roboticsWindow.start < roboticsWindow.duration;
}

inline bool HasAppendage(void* actor, const Buff& buff) {
    auto* manager = Method<GetObject>(actor, 0xbe0)(actor);
    using Count = int(__fastcall*)(void*, std::uint64_t);
    return manager && Native<Count>(0x5f43c00)(manager, buff.appendage) > 0;
}

inline bool Active(void* actor, const Buff& buff) {
    if (!installed || !actor || Job(actor) != buff.job) return false;
    if (buff.skill == Robotics.skill && buff.job == Robotics.job) return RoboticsActive(actor);
    return Dungeon() && HasAppendage(actor, buff);
}

inline void* GetSkill(void* actor, int id) {
    return Method<SkillData>(actor, 0x2048)(actor, id, true);
}

inline int Value(void* actor, const Buff& buff, int column) {
    if (!Active(actor, buff)) return 0;
    auto* skill = GetSkill(actor, buff.skill);
    using LevelValue = float(__fastcall*)(void*, int, void*);
    return skill ? static_cast<int>(Native<LevelValue>(0x5ed3150)(skill, column, actor)) : 0;
}

inline int SkillId(const void* skill) {
    int id{};
    using ReadInt = void(__fastcall*)(const void*, int*);
    Native<ReadInt>(0x6e920a0)(static_cast<const unsigned char*>(skill) + 0xf0, &id);
    return id;
}

inline void* Owner(const void* skill, std::size_t weak, std::size_t tagged) {
    const auto* control = Read<void*>(skill, weak);
    if (!control || !Read<int>(control, 8)) return nullptr;
    const auto pointer = Read<std::uintptr_t>(skill, tagged);
    return pointer ? reinterpret_cast<void*>(pointer - 0x30) : nullptr;
}

inline void* LocalPlayer() {
    return Native<void*(__fastcall*)()>(0x5efafb0)();
}

inline constexpr int StormRideState = 0x7b;
inline constexpr int FallingState = 6;
struct StormDismount {
    void* action{};
    void* rider{};
    void* scene{};
    void* body{};
    void* bodyControl{};
    int x{}, y{};
    bool detached{};
};
inline StormDismount stormDismount{};

using StateExit = void(__fastcall*)(void*, int, int);
inline StateExit stormStateExit{};

inline bool SameStormCast(void* action) {
    const auto& cast = stormDismount;
    return cast.action == action && cast.scene == CurrentScene() &&
        cast.rider == Owner(action, 0xa0, 0xa8) &&
        cast.bodyControl == Read<void*>(action, 0x3e0) &&
        cast.body == Owner(action, 0x3e0, 0x3e8);
}

inline void __fastcall CancelStormByJump(void* action, void* body) {
    // This CALL is reached only after the native jump check has succeeded.
    // Do not poll or consume the input a second time from a state getter.
    using Close = void(__fastcall*)(void*, void*);
    if (!installed || Native<GetInt>(0x5387690)(action) != StormRideState) {
        Native<Close>(0x3bb3630)(action, body);
        return;
    }
    auto* rider = Owner(action, 0xa0, 0xa8);
    stormDismount = {action, rider, CurrentScene(), body, Read<void*>(action, 0x3e0)};

    // DD8 rejects the fall before ExitStormRide can run if the rider's native
    // state queue is disabled. Restore its normal exit setting first.
    // Restore the native cancel marker and reopen the queue before requesting
    // the fall; leave the dragon's state and remaining breath timer untouched.
    const unsigned char cancelled = 1;
    std::memcpy(static_cast<unsigned char*>(action) + 0x440, &cancelled, sizeof cancelled);
    using EnableRider = void(__fastcall*)(void*, bool);
    Method<EnableRider>(rider, 0xdd0)(rider, true);

    // Same fall request as Dragon Knight's native Sky Rush exit. The rider
    // and the body are separated when the queued transition is applied.
    struct StateArgs { const int* begin; const int* end; const int* capacity; };
    const int cells[]{1, 0, 50};
    const StateArgs args{cells, cells + 3, cells + 3};
    using QueueState = void(__fastcall*)(void*, int, const StateArgs*, int, bool, void*, bool);
    Native<QueueState>(0x537c400)(action, FallingState, &args, 0, false, nullptr, true);
}

inline void __fastcall ExitStormRide(void* action, int previous, int next) {
    if (previous != StormRideState || next == previous || stormDismount.detached || !SameStormCast(action)) {
        stormStateExit(action, previous, next);
        return;
    }
    if (next != FallingState) {
        stormDismount = {};
        stormStateExit(action, previous, next);
        return;
    }

    auto* rider = stormDismount.rider;
    auto* body = stormDismount.body;
    stormDismount.x = Native<GetInt>(0x5b8c7d0)(body);
    stormDismount.y = Native<GetInt>(0x5b8c890)(body);
    stormDismount.detached = true;

    // Keep the base exit and all rider cleanup. The original override also
    // closes Astra and the damage object here, which this exit must skip.
    Native<StateExit>(0x5389350)(action, previous, next);
    if (Read<unsigned char>(action, 0x441) == 1) {
        Native<StateAction>(0x3baa890)(action);
        const std::uint16_t cleared{};
        std::memcpy(static_cast<unsigned char*>(action) + 0x441, &cleared, sizeof cleared);
    }
    using EnableRider = void(__fastcall*)(void*, bool);
    Method<EnableRider>(rider, 0xdd0)(rider, true);
    using RemoveAppendage = void(__fastcall*)(void*, std::uint64_t);
    Native<RemoveAppendage>(0x5d23250)(rider, 0x3b9);
}

inline int __fastcall ReadStormOwnerState(void* action) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    const auto state = Native<GetInt>(0x5387690)(action);
    if (stormDismount.detached &&
        (caller == 0x3bb0340 || caller == 0x3bb04d2 || caller == 0x3bb051c) && SameStormCast(action)) {
        if (caller == 0x3bb0340) return StormRideState; // Keep Astra alive.
        if (caller == 0x3bb04d2) return 0x9b; // Stop routing the rider's jump key to Astra.
        return FallingState; // Keep native expiry independent of the rider's current action.
    }
    return state;
}

inline int __fastcall ReadStormOwnerX(void* action) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    if (stormDismount.detached && caller == 0x3bb0419 && SameStormCast(action)) return stormDismount.x;
    return Native<GetInt>(0x5387950)(action);
}

inline int __fastcall ReadStormOwnerY(void* action) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    if (stormDismount.detached && caller == 0x3bb0435 && SameStormCast(action)) return stormDismount.y;
    return Native<GetInt>(0x5387990)(action);
}

// Restrict the adaptation to Storm Breath's own CALL instructions. The shared
// native getters remain untouched for Summon Astra and every other action.
inline bool InstallStormCalls() {
    struct Call { std::uintptr_t rva; unsigned relay; };
    constexpr Call calls[] = {{0x3bb033b,0},{0x3bb04cd,0},{0x3bb0517,0},
                              {0x3bb0414,1},{0x3bb0430,2},{0x3bb0503,3}};
    auto* relay = static_cast<unsigned char*>(AllocateBuffer(Native<void*>(calls[0].rva)));
    if (!relay) return false;
    const void* targets[] = {reinterpret_cast<void*>(&ReadStormOwnerState),
        reinterpret_cast<void*>(&ReadStormOwnerX), reinterpret_cast<void*>(&ReadStormOwnerY),
        reinterpret_cast<void*>(&CancelStormByJump)};
    const unsigned char jump[] = {0xff,0x25,0,0,0,0};
    for (unsigned i=0; i<4; ++i) {
        std::memcpy(relay+i*16, jump, sizeof jump);
        std::memcpy(relay+i*16+sizeof jump, &targets[i], sizeof targets[i]);
    }
    FlushInstructionCache(GetCurrentProcess(), relay, 64);
    std::array<std::array<unsigned char,5>,6> before{};
    std::size_t changed{};
    for (const auto& site : calls) {
        auto* call = Native<unsigned char*>(site.rva);
        const auto offset = reinterpret_cast<std::intptr_t>(relay+site.relay*16)
            - reinterpret_cast<std::intptr_t>(call+5);
        DWORD prior{};
        if (offset<INT32_MIN || offset>INT32_MAX ||
            !VirtualProtect(call,5,PAGE_EXECUTE_READWRITE,&prior)) break;
        std::memcpy(before[changed].data(),call,5);
        const auto relative = static_cast<std::int32_t>(offset);
        std::memcpy(call+1,&relative,sizeof relative);
        DWORD ignored{}; VirtualProtect(call,5,prior,&ignored);
        FlushInstructionCache(GetCurrentProcess(),call,5);
        ++changed;
    }
    if (changed==std::size(calls)) return true;
    while (changed) {
        --changed; auto* call = Native<void*>(calls[changed].rva); DWORD prior{};
        if (VirtualProtect(call,5,PAGE_EXECUTE_READWRITE,&prior)) {
            std::memcpy(call,before[changed].data(),5);
            DWORD ignored{}; VirtualProtect(call,5,prior,&ignored);
            FlushInstructionCache(GetCurrentProcess(),call,5);
        }
    }
    FreeBuffer(relay);
    return false;
}

inline constexpr int GOperatorSkill = 246;
enum RoboticsLevelColumn {
    AircraftAttackRate = 7,
    CoronaFireIntervalReduction,
    CoronaExplosionSize,
    RollingThunderChargeReduction,
    RollingThunderDischargeAttack,
    RaptorAttackIntervalReduction,
    LightningRotationSpeed,
};
inline constexpr std::uintptr_t FormGetters[] = {0x358750, 0x3589e0, 0x358bb0};

constexpr std::uintptr_t ImageRva(std::uintptr_t preferredAddress) {
    return preferredAddress - 0x140000000ull;
}
inline constexpr auto GOperatorRefresh = ImageRva(0x14476df90ull);
inline constexpr auto GOperatorProcess = ImageRva(0x14476edf0ull);

inline void* SkillAction(void* actor, int id) {
    auto* action = Native<FindAction>(0x5ce56f0)(actor, id);
    return action && Read<int>(action, 0x90) == id && Owner(action, 0xa0, 0xa8) == actor
        ? action : nullptr;
}

inline void RefreshGSeries(void* actor) {
    auto* action = SkillAction(actor, GOperatorSkill);
    if (action && Read<void*>(action, 0) == Native<void*>(0xa3bb9d0))
        Native<StateAction>(GOperatorRefresh)(action);
}

inline void EndRobotics(void* actor) {
    if (!actor || actor != roboticsWindow.actor || actor != LocalPlayer()) return;
    roboticsWindow = {};
    RefreshGSeries(actor);

    auto* corona = Native<GetObject>(0x358750)(actor);
    if (!corona) return;
    // G-X clears the overload flag, but a Corona already showing motion 5
    // keeps that animation until its next state transition.
    struct Motion { void* animation; void* control; };
    const auto* motions = Read<const Motion*>(corona, 0x200);
    const auto* end = Read<const Motion*>(corona, 0x208);
    constexpr int overloadMotion = 5;
    const int normalMotion = Read<int>(corona, 0x2f00) > 0 ? 6 : 0;
    if (!motions || end - motions <= overloadMotion || end - motions <= normalMotion ||
        !motions[normalMotion].animation || !motions[overloadMotion].animation ||
        Read<void*>(corona, 0x1b0) != motions[overloadMotion].animation)
        return;
    using GetMotion = Motion*(__fastcall*)(void*, Motion*, int);
    using SetMotion = void(__fastcall*)(void*, Motion*);
    Motion motion{};
    auto* selected = Method<GetMotion>(corona, 0x178)(corona, &motion, normalMotion);
    Method<SetMotion>(corona, 0x380)(corona, selected); // Consumes the native reference.
}

inline void* RobotOwner(void* robot) {
    auto* owner = Method<GetObject>(robot, 0x538)(robot);
    return owner ? Native<GetObject>(0x50be2c0)(owner) : nullptr;
}

inline int RoboticsStatic(void* actor, int column) {
    if (!Active(actor, Robotics)) return 0;
    auto* robotics = GetSkill(actor, Robotics.skill);
    return robotics ? staticData(robotics, column, actor) : 0;
}

inline std::uint32_t __fastcall ReadCoronaFireClock(void* clock) {
    const auto now = coronaFireClock(clock);
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image != 0x43afec ||
        !roboticsWindow.duration)
        return now;

    auto* robot = static_cast<unsigned char*>(clock) - 0x118;
    const int reduction = Value(RobotOwner(robot), Robotics, CoronaFireIntervalReduction);
    if (reduction <= 0) return now;

    // The fire check compares this clock with last shot + native interval.
    // Apply the reduction to that comparison without changing either clock.
    const int base = Read<int>(robot, 0x2e60) + Read<int>(robot, 0x2f00) - Read<int>(robot, 0x2f04);
    const int interval = base > 100 ? base : 100;
    return now + interval * reduction / 100;
}

inline int __fastcall FormDisplayDeadline(void* robot) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    if ((caller == 0x43ab8e || caller == 0x44125d || caller == 0x448734) && Dungeon()) {
        auto* actor = RobotOwner(robot);
        if (actor && Job(actor) == Robotics.job) {
            // Only the model fade readers receive a value that selects normal opacity.
            constexpr std::size_t elapsedOffsets[] = {0x2e70, 0x2e60, 0x2e68};
            for (std::size_t i = 0; i < std::size(FormGetters); ++i) {
                if (Native<GetObject>(FormGetters[i])(actor) != robot) continue;
                const auto elapsed = ActorTime(robot) + Read<std::uint32_t>(robot, elapsedOffsets[i]);
                constexpr std::uint32_t normalOpacity = 2000;
                return static_cast<int>(elapsed + normalOpacity);
            }
        }
    }
    return formLifetime(robot);
}

inline int AircraftFireRateBonus(void* timer, std::size_t timerOffset) {
    auto* aircraft = static_cast<unsigned char*>(timer) - timerOffset;
    // The native projectile producers obtain the summoner through this slot.
    auto* summoner = Method<GetObject>(aircraft, 0x120)(aircraft);
    return summoner == roboticsWindow.actor ? Value(summoner, Robotics, AircraftAttackRate) : 0;
}

inline bool __fastcall TickRobotTimer(void* timer, int now) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    int reduction{};
    int rateBonus{};
    switch (caller) {
    case 0x448df1:
        reduction = Value(RobotOwner(static_cast<unsigned char*>(timer) - 0x2e90), Robotics, RaptorAttackIntervalReduction);
        break;
    case 0x4a23a12:
        reduction = RoboticsStatic(RobotOwner(static_cast<unsigned char*>(timer) - 0x2e98), 6);
        break;
    case 0x598cea:
    case 0x599345:
    case 0x649283a:
    case 0x6492e97:
        rateBonus = AircraftFireRateBonus(timer, 0x992c); // Gale Force machine gun.
        break;
    case 0x598d9f:
    case 0x64928ef:
        rateBonus = AircraftFireRateBonus(timer, 0x9968); // Gale Force missiles.
        break;
    case 0x593269:
    case 0x648cd6b:
    case 0x648d98d:
        rateBonus = AircraftFireRateBonus(timer, 0x9988); // Sparrow bullets.
        break;
    default:
        return tickTimer(timer, now);
    }
    if (reduction <= 0 && rateBonus <= 0) return tickTimer(timer, now);

    using ReadInt = void(__fastcall*)(const void*, int*);
    using WriteInt = void(__fastcall*)(const int*, void*);
    int interval{};
    Native<ReadInt>(0x6e920a0)(timer, &interval);
    if (interval <= 1) return tickTimer(timer, now);

    const auto original = Read<std::uint64_t>(timer, 0);
    int adjusted = interval - reduction; // Lightning attack timer uses milliseconds.
    if (rateBonus > 0) {
        adjusted = static_cast<int>(static_cast<std::int64_t>(interval) * 100 / (100 + rateBonus));
    } else if (caller == 0x448df1) {
        adjusted = static_cast<int>(static_cast<std::int64_t>(interval) * (100 - reduction) / 100);
    }
    const auto faster = adjusted > 0 ? adjusted : 1;
    Native<WriteInt>(0x6e922e0)(&faster, timer);
    const auto checksum = Read<unsigned>(timer, 0) + 0xc4u + faster;
    std::memcpy(static_cast<unsigned char*>(timer) + 4, &checksum, sizeof checksum);
    const auto hit = tickTimer(timer, now);
    std::memcpy(timer, &original, sizeof original);
    return hit;
}

inline int __fastcall GetLightningAngle(void* robot) {
    const auto* control = Read<void*>(robot, 0x2e68);
    if (control && Read<int>(control, 8) && Read<void*>(robot, 0x2e70)) {
        const auto bonus = Value(RobotOwner(robot), Robotics, LightningRotationSpeed);
        if (bonus > 0) {
            auto* bytes = static_cast<unsigned char*>(robot);
            const auto mode = Read<int>(robot, 0x2fd8);
            const bool forward = mode == 0 || (mode != 3 && Read<unsigned char>(robot, 0x2f7c));
            const int now = Native<GetInt>(0x6e9f840)(bytes + 0x118) - Read<int>(robot, 0x2ed8);
            const int delta = now - Read<int>(robot, 0x3048);
            // Preserve phase as the buff starts and ends. Only the native
            // angular increment for this tick is accelerated.
            if (delta > 0) {
                const auto step = delta * bonus / 100;
                const auto phase = Read<int>(robot, 0x3044) + (forward ? step : -step);
                std::memcpy(bytes + 0x3044, &phase, sizeof phase);
            }
        }
    }
    return lightningAngle(robot);
}

inline constexpr int ClosePunchWave = 21009;
inline constexpr int FaithfulWave = 300083;

struct HitProc {
    void* owner{};
    int object{};
    int x{}, y{}, z{};
};

inline HitProc PrepareHit(void* owner, void* source, void* target, bool skillHit) {
    if (!installed || !owner || !source || !target) return {};
    const auto job = Job(owner);
    if (job != StrongFist.job && job != Faithful.job) return {};
    if (owner != LocalPlayer()) return {};
    const bool faithful = job == Faithful.job;
    if ((faithful && !skillHit) || !Active(owner, faithful ? Faithful : StrongFist)) return {};
    const auto monster = Native<GetObject>(0x50be640);
    if (!monster(target)) return {};
    const auto index = Method<GetInt>(source, 0x100);
    if (index == Native<GetInt>(0x5ba4b20)) {
        const auto object = index(source);
        if (object == ClosePunchWave || object == FaithfulWave) return {};
    }
    auto* origin = faithful ? owner : target;
    return {owner, faithful ? FaithfulWave : ClosePunchWave,
            Native<GetInt>(0x5b8c7d0)(origin), Native<GetInt>(0x5b8c890)(origin) - 1,
            Native<GetInt>(0x5b8c8c0)(origin)};
}

inline void RunHit(const HitProc& hit) {
    if (!hit.owner || hit.owner != LocalPlayer()) return;
    const bool faithful = hit.object == FaithfulWave;
    const auto& buff = faithful ? Faithful : StrongFist;
    if (!Active(hit.owner, buff)) return;
    auto* skill = GetSkill(hit.owner, buff.skill);
    if (!skill) return;
    if (faithful) {
        using GetScene = void*(__fastcall*)(void*);
        auto* scene = Native<GetScene>(0x59a9080)(*Native<void**>(0xe66c090));
        struct Trigger { void* owner; void* scene; ULONGLONG next; };
        static thread_local Trigger timer{};
        const auto now = GetTickCount64();
        if (timer.owner == hit.owner && timer.scene == scene && now < timer.next) return;
        timer = {hit.owner, scene, now + 500};
    }

    // Native CPOCreateParams owns the dynamic arguments and copies them to
    // the object. Neither proc changes the current action or spends a skill.
    alignas(16) std::array<unsigned char, 0x130> params;
    Native<StateAction>(0x5985760)(params.data());
    const auto put = [&](std::size_t offset, auto value) {
        std::memcpy(params.data() + offset, &value, sizeof value);
    };
    put(0, hit.owner);
    put(0x10, hit.object);
    put(0x14, buff.skill);
    put(0x20, hit.x);
    put(0x24, hit.y);
    put(0x28, hit.z);
    put(0x3c, Method<GetInt>(hit.owner, 0x2e0)(hit.owner));
    put(0x88, Native<GetInt>(0x5f73510)(skill));
    if (!faithful) {
        put(0x8c, 1.0f);
        put(0x100, static_cast<unsigned char>(1));
        const double delay = 1.0;
        using InsertArg = void(__fastcall*)(void*, void*, const double*);
        Native<InsertArg>(0x295d90)(params.data() + 0xc0, nullptr, &delay);
    }
    Native<StateAction>(0x5985c70)(params.data());
    Native<StateAction>(0x1ddb70)(params.data());
}

inline void __fastcall RegisterSkillAppendage(void* actor, void* appendage, void* source,
    bool visible, void** reference, std::uint64_t key, int limit, void* options, int flags) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    const bool robotics = installed && actor == roboticsWindow.actor && key == Robotics.appendage &&
        (caller == ImageRva(0x1402d4491ull) || caller == ImageRva(0x1402d77adull));

    bool removed = false;
    auto* previous = roboticsReplacement;
    if (robotics) roboticsReplacement = &removed;
    registerAppendage(actor, appendage, source, visible, reference, key, limit, options, flags);
    roboticsReplacement = previous;

    // Registration can synchronously remove the old instance before adding
    // the replacement. Only end the window if no active instance remains.
    if (removed && actor == LocalPlayer() && !HasAppendage(actor, Robotics))
        EndRobotics(actor);
}

inline void __fastcall SetSkillAppendageActive(void* appendage, bool enabled) {
    void* actor = nullptr;
    if (installed && !enabled && roboticsWindow.actor && Read<unsigned char>(appendage, 0x124) &&
        Read<void*>(appendage, 0) == Native<void*>(ImageRva(0x14a786200ull)) &&
        Read<std::uint64_t>(appendage, 0x140) == Robotics.appendage &&
        Read<int>(appendage, 0x528) == Robotics.skill) {
        actor = Owner(appendage, 0x60, 0x68);
    }

    setAppendageActive(appendage, enabled);
    if (!actor || actor != roboticsWindow.actor) return;
    if (roboticsReplacement) *roboticsReplacement = true;
    else EndRobotics(actor);
}

inline void BeginRobotics(void* actor) {
    auto* skill = GetSkill(actor, Robotics.skill);
    if (!skill) return;
    using LevelValue = float(__fastcall*)(void*, int, void*);
    const int duration = static_cast<int>(Native<LevelValue>(0x5ed3150)(skill, 0, actor));
    if (duration <= 0) return;

    roboticsWindow = {actor, CurrentScene(), ActorTime(actor), static_cast<std::uint32_t>(duration)};
    RefreshGSeries(actor);

    auto* action = SkillAction(actor, Robotics.skill);
    if (!action || HasAppendage(actor, Robotics)) return;
    const auto* table = Read<void*>(action, 0);
    if (table == Native<void*>(0x91fcb18)) Native<StateAction>(0x2d7530)(action);
    else if (table == Native<void*>(0x91f97a8)) Native<StateAction>(0x2d4220)(action);
}

inline void __fastcall DispatchActorEvent(void* actor, void* event) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    bool robotics = false;
    if (installed && caller == 0x5d0f346 && actor == LocalPlayer() && Read<int>(event, 0) == 6) {
        const auto* skills = Read<const void*>(event, 0x28);
        const auto* first = skills ? Read<const int*>(skills, 0) : nullptr;
        if (first && first != Read<const int*>(skills, 8)) {
            epic_jewelry::OnCast(actor, *first);
            robotics = Job(actor) == Robotics.job && *first == Robotics.skill;
        }
    }
    actorEvent(actor, event);
    if (robotics && actor == LocalPlayer()) BeginRobotics(actor);
}

inline int __fastcall GOperatorVisualLevel(void* state) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    switch (caller) {
    case ImageRva(0x14476dfa6ull): // Refresh the active forms.
    case ImageRva(0x14476e7b5ull): // G-1 creation or conversion.
    case ImageRva(0x14476e815ull): // G-2.
    case ImageRva(0x14476e87aull): // G-3.
    case ImageRva(0x14476e8f5ull): // G-4.
        if (installed && Read<int>(state, 0x90) == GOperatorSkill) {
            auto* actor = Owner(state, 0xa0, 0xa8);
            if (actor && Job(actor) == Robotics.job) return RoboticsActive(actor) ? 1 : 0;
        }
        break;
    }
    return actionLevel(state);
}

inline void SummonG1OnEntry(void* state, void* actor) {
    static void* entryScene{};
    static void* entryActor{};
    if (!Dungeon()) {
        entryScene = nullptr;
        entryActor = nullptr;
        return;
    }
    auto* scene = CurrentScene();
    if (!scene || (scene == entryScene && actor == entryActor) || actionLevel(state) <= 0) return;
    using IsLocal = bool(__fastcall*)(void*);
    using CurrentHp = std::int64_t(__fastcall*)(void*);
    if (!Method<IsLocal>(actor, 0x570)(actor) || Method<CurrentHp>(actor, 0xbc0)(actor) <= 0) return;
    for (auto getter : FormGetters) {
        if (Native<GetObject>(getter)(actor)) {
            entryScene = scene;
            entryActor = actor;
            return;
        }
    }
    // Reuse the object producer and the initial Corona state from manual use.
    // The passive does not submit a skill-use request or consume MP.
    using SpawnCorona = void(__fastcall*)(void*, int, int, bool, bool, int, bool);
    entryScene = scene;
    entryActor = actor;
    Native<SpawnCorona>(0x347d00)(actor, 5, 0, true, false, 4, false);
}

inline void __fastcall ProcessGOperator(void* state) {
    auto* actor = Owner(state, 0xa0, 0xa8);
    if (actor && actor == LocalPlayer() && Job(actor) == Robotics.job) {
        if (actor == roboticsWindow.actor && !RoboticsActive(actor)) EndRobotics(actor);
        SummonG1OnEntry(state, actor);
    }
    processGOperator(state);
}

inline void __fastcall FireEnergyBall(void* state) {
    auto* owner = Owner(state, 0xa0, 0xa8);
    if (Read<int>(state, 0x90) == 12 && Active(owner, LightWeapon) && owner == LocalPlayer()) {
        auto* cannon = SkillAction(owner, 24);
        if (cannon && Read<int>(cannon, 0x90) == 24 && Owner(cannon, 0xa0, 0xa8) == owner &&
            Native<bool(__fastcall*)(void*)>(0x5388560)(cannon)) {
            // The energy-ball release event has already committed skill 12.
            // Use only the native cannon projectile producer, without casting 24.
            static_cast<unsigned char*>(state)[0x3f0] = 1;
            Native<StateAction>(0x4be80b0)(cannon);
            return;
        }
    }
    fireEnergyBall(state);
}

inline int __fastcall ReadElementStrength(void* stats, int element) {
    const auto value = elementStrength(stats, element);
    if (element != 3 || !Dungeon()) return value;
    auto* owner = LocalPlayer();
    if (!owner || Job(owner) != LightWeapon.job) return value;
    using GetStats = void*(__fastcall*)(void*, int);
    if (Method<GetStats>(owner, 0x12c8)(owner, 3) != stats) return value;
    return value + Value(owner, LightWeapon, 4);
}

inline void __fastcall ApplyFaithful(void* state) {
    applyFaithful(state);
    if (Read<int>(state, 0x90) != Faithful.skill) return;
    auto* owner = Owner(state, 0xa0, 0xa8);
    if (!Active(owner, Faithful)) return;
    auto* skill = GetSkill(owner, Faithful.skill);
    if (!skill) return;
    const int duration = staticData(skill, 0, owner);
    if (duration <= 0) return;
    using Allocate = void*(__fastcall*)(int);
    auto* armor = Native<Allocate>(0x29cc70)(230);
    if (!armor) return;
    using SetDuration = void(__fastcall*)(void*, int);
    Method<SetDuration>(armor, 0x188)(armor, duration);
    void* reference{};
    registerAppendage(owner, armor, owner, false, &reference, 0x10000072, -1, nullptr, 0);
}

inline float AstraDamageMultiplier(void* actor) {
    if (!installed || !actor || Job(actor) != 12) return 1.0f;
    auto* summon = GetSkill(actor, 131);
    if (!summon || skillLevel(summon, 1) <= 0) return 1.0f;
    using LevelValue = float(__fastcall*)(void*, int, void*);
    const float tenthsOfPercent = Native<LevelValue>(0x5ed3150)(summon, 5, actor);
    return 1.0f + tenthsOfPercent * 0.001f;
}

inline void __fastcall CreateFireBreath(void* action, const int* position, void* source, float damage) {
    // Only the summon actor's Fire Breath event carries Astra as its source.
    if (source && reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image == 0x3bb69ad)
        damage *= AstraDamageMultiplier(Owner(action, 0xa0, 0xa8));
    spawnFireBreath(action, position, source, damage);
}

inline void __fastcall WriteParticipationAttack(void* action, void* query, int skill) {
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image != 0x38151d9 ||
        !Read<unsigned char>(action, 0x3e8)) {
        writeActionAttack(action, query, skill);
        return;
    }

    // The ending action also runs for the solo attack. Its mounted flag
    // distinguishes the ending that follows the Astra ride.
    auto* scale = static_cast<unsigned char*>(query) + 0x28;
    const auto original = Read<float>(query, 0x28);
    const auto modified = original * AstraDamageMultiplier(Owner(action, 0xa0, 0xa8));
    std::memcpy(scale, &modified, sizeof modified);
    writeActionAttack(action, query, skill);
    std::memcpy(scale, &original, sizeof original);
}

inline void __fastcall WriteSkillAttack(void* skill, void* attack, void* query) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    float factor = 1.0f;
    if (skill && attack && query) {
        if (caller == 0x442524 || caller == 0x442bb6) {
            const int bonus = Value(Owner(skill, 0xe0, 0xe8), Robotics, RollingThunderDischargeAttack);
            if (bonus > 0) factor += bonus * 0.01f;
        } else if (caller == 0x3baf8e1 || caller == 0x270f32c) {
            // Mounted Participation shares the name "finish" with its solo version.
            factor = AstraDamageMultiplier(Owner(skill, 0xe0, 0xe8));
        }
        factor *= equipment_basic_attacks::Factor(Owner(skill, 0xe0, 0xe8), caller, image);
    }
    if (factor == 1.0f) {
        writeAttack(skill, attack, query);
        return;
    }
    auto* scale = static_cast<unsigned char*>(query) + 0x28;
    const auto original = Read<float>(query, 0x28);
    const auto modified = original * factor;
    std::memcpy(scale, &modified, sizeof modified);
    writeAttack(skill, attack, query);
    std::memcpy(scale, &original, sizeof original);
}

inline int __fastcall ReadStatic(void* skill, int column, void* actor) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    const int value = staticData(skill, column, actor);
    // Both Corona bullet producers serialize the explosion-size percentage.
    if (caller == 0x637c0de || caller == 0x34829e)
        return value + value * Value(actor, Robotics, CoronaExplosionSize) / 100;
    // The two charge readers consume the native G-2 interval in milliseconds.
    if (caller == 0x378b45 || caller == 0x63af775) {
        if (value <= 1) return value;
        const int reduction = Value(actor, Robotics, RollingThunderChargeReduction);
        const int adjusted = value * (100 - reduction) / 100;
        return adjusted > 0 ? adjusted : 1;
    }
    if (!skill || column < 4 || column > 10 || SkillId(skill) != GOperatorSkill) return value;
    auto* owner = Owner(skill, 0xe0, 0xe8);
    if (!owner || Job(owner) != Robotics.job) return value;
    // Lightning's attack timer applies this reduction while ticking. Do not
    // also bake it into the duration copied to newly created objects.
    if (caller == 0x2d54878) return 0;
    // Former Limit Over parameters. The passive's other columns still belong
    // to G-Operator, including its independent damage and cooldown rules.
    if (Active(owner, Robotics)) {
        if (auto* robotics = GetSkill(owner, Robotics.skill))
            return staticData(robotics, column - 3, owner);
    }
    return 0;
}

inline int __fastcall ReadSkillLevel(void* skill, int mode) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    const auto value = skillLevel(skill, mode);
    // The G-4 parameter builder tests the old passive rank before reading its
    // interval. Only this read is allowed to see a temporary positive rank.
    if (caller == 0x2d5483e && value <= 0 && skill &&
        Active(Owner(skill, 0xe0, 0xe8), Robotics)) return 1;
    return extraSkillLevel ? extraSkillLevel(skill, mode, value) : value;
}

struct Guard { std::uintptr_t rva; const char* bytes; };
inline const char* GuardFailure(const Guard& guard, std::size_t imageSize) {
    constexpr std::size_t length = 16;
    if (imageSize < length || guard.rva > imageSize - length) return "outside client image";
    const auto address = image + guard.rva;
    const auto* data = reinterpret_cast<const void*>(address);
    MEMORY_BASIC_INFORMATION page{};
    if (!VirtualQuery(data, &page, sizeof(page)) || page.State != MEM_COMMIT ||
        page.AllocationBase != reinterpret_cast<void*>(image) ||
        (page.Protect & (PAGE_NOACCESS | PAGE_GUARD)) != 0)
        return "native code unreadable";
    const auto offset = address - reinterpret_cast<std::uintptr_t>(page.BaseAddress);
    if (page.RegionSize < length || offset > page.RegionSize - length)
        return "native code unreadable";
    return std::memcmp(data, guard.bytes, length) == 0 ? nullptr : "native bytes differ";
}

inline bool InstallGFormBranches(std::size_t imageSize, void(*log)(const char*, const char*)) {
    struct Branch { Guard source; std::uintptr_t resume; };
    constexpr Branch branches[] = {
        // Skip all three lifetime icon producers, before they allocate any UI data.
        {{0x34ecbe, "\x48\x85\xd2\x74\x1e\x44\x39\x6a\x08\x74\x18\x49\x8b\x84\x24\xb0"}, 0x34f107},
        // Continue native processing without consulting the form deadline.
        {{0x43b0c7, "\xe8\x14\xf4\xff\xff\x3b\xd8\x0f\x8c\x9c\x07\x00\x00\x48\x8b\x06"}, 0x43b870},
        {{0x43b668, "\xe8\x73\xee\xff\xff\x3b\xd8\x0f\x8c\xfb\x01\x00\x00\x80\xbe\x0c"}, 0x43b870},
        {{0x4419cc, "\xe8\x0f\x8b\xff\xff\x3b\xd8\x7c\x0e\x48\x8b\x06\x33\xd2\x48\x8b"}, 0x4419e3},
        {{0x449102, "\xe8\xd9\x13\xff\xff\x3b\xd8\x0f\x8c\x79\x01\x00\x00\x48\x8b\x06"}, 0x449288},
        // Raptor may attack whenever the existing owner and child checks pass.
        {{0x448b8d, "\xe8\x4e\x19\xff\xff\x2d\x2c\x01\x00\x00\x3b\xf8\x7f\x04\xb0\x01"}, 0x448b9b},
    };
    for (const auto& branch : branches) {
        if (const auto* reason = GuardFailure(branch.source, imageSize)) {
            char detail[96]{};
            std::snprintf(detail, sizeof detail, "G-series branch RVA %08llx: %s",
                          static_cast<unsigned long long>(branch.source.rva), reason);
            log("core_buffs_install", detail);
            return false;
        }
    }

    constexpr std::size_t jumpSize = 5;
    std::array<DWORD, std::size(branches)> oldProtection{};
    std::size_t writable{};
    for (const auto& branch : branches) {
        if (!VirtualProtect(Native<void*>(branch.source.rva), jumpSize,
                            PAGE_EXECUTE_READWRITE, &oldProtection[writable])) break;
        ++writable;
    }
    bool applied = writable == std::size(branches);
    if (applied) {
        for (const auto& branch : branches) {
            unsigned char jump[jumpSize]{0xe9};
            const auto displacement = static_cast<std::int32_t>(
                static_cast<std::intptr_t>(branch.resume) - branch.source.rva - jumpSize);
            std::memcpy(jump + 1, &displacement, sizeof displacement);
            std::memcpy(Native<void*>(branch.source.rva), jump, jumpSize);
        }
        applied = FlushInstructionCache(GetCurrentProcess(), nullptr, 0) != FALSE;
        if (!applied) {
            for (const auto& branch : branches)
                std::memcpy(Native<void*>(branch.source.rva), branch.source.bytes, jumpSize);
            FlushInstructionCache(GetCurrentProcess(), nullptr, 0);
        }
    }
    while (writable) {
        const auto index = --writable;
        DWORD ignored{};
        VirtualProtect(Native<void*>(branches[index].source.rva), jumpSize,
                       oldProtection[index], &ignored);
    }
    if (!applied) log("core_buffs_install", "G-series branches could not be installed");
    return applied;
}

inline bool Install(HMODULE host, void(*log)(const char*, const char*)) {
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(host);
    if (!dos || dos->e_magic != IMAGE_DOS_SIGNATURE || dos->e_lfanew <= 0) return false;
    image = reinterpret_cast<std::uintptr_t>(host);
    const auto* pe = Native<const IMAGE_NT_HEADERS64*>(dos->e_lfanew);
    if (pe->Signature != IMAGE_NT_SIGNATURE ||
        pe->OptionalHeader.SizeOfImage < 0xe66c098) return false;
    constexpr Guard guards[] = {
        {0x5c350f0, "\x40\x55\x56\x57\x41\x54\x41\x55\x41\x56\x41\x57\x48\x83\xec\x60"},
        {0x5d0f341, "\xe8\xaa\x5d\xf2\xff\x44\x8b\x6d\xa8\x48\x8b\x1d\x0f\x57\x97\x08"},
        {0x5387080, "\x48\x89\x5c\x24\x08\x57\x48\x83\xec\x20\x8b\xb9\x90\x00\x00\x00"},
        {GOperatorProcess, "\x40\x57\x48\x83\xec\x40\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x48"},
        {GOperatorRefresh, "\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\xe8\xf2\xfe\x9d\xfb\x48\x8b"},
        {0x2d4220, "\x40\x53\x55\x56\x57\x41\x56\x48\x83\xec\x70\x48\xc7\x44\x24\x50"},
        {0x2d7530, "\x40\x55\x56\x57\x41\x56\x41\x57\x48\x83\xec\x70\x48\xc7\x44\x24"},
        {0x5ed07a0, "\x40\x55\x56\x57\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8b\xec\x48"},
        {0x5ed23a0, "\x40\x57\x48\x83\xec\x30\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x48"},
        {0x5ed3150, "\x48\x89\x5c\x24\x08\x48\x89\x74\x24\x10\x57\x48\x83\xec\x50\x8b"},
        {0x5f43c00, "\x48\x89\x5c\x24\x18\x48\x89\x6c\x24\x20\x48\x89\x54\x24\x10\x57"},
        {0x59a90f0, "\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\x48\x8b\x0d\xf0\xa8\xcd\x08"},
        {0x5efafb0, "\x48\x8b\x0d\xd1\x1a\x03\x09\x45\x33\xc9\x48\x8b\x15\xcf\x1a\x03"},
        {0x1f6b960, "\x48\x8b\xc4\x55\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8d\xa8\xb8"},
        {0x4be80b0, "\x40\x57\x48\x81\xec\x70\x01\x00\x00\x48\xc7\x44\x24\x20\xfe\xff"},
        {0x5388560, "\x40\x53\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xd9\xff\x90\x80\x05"},
        {0x5ce56f0, "\x40\x57\x4c\x8b\x81\xc0\x21\x01\x00\x48\x8b\xf9\x4d\x8b\xc8\x49"},
        {0x721fc00, "\x48\x89\x5c\x24\x18\x55\x56\x57\x48\x83\xec\x20\x48\x63\xea\x48"},
        {0x3b89350, "\x48\x8b\xc4\x55\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8d\x68\xa1"},
        {0x29cc70, "\x40\x53\x48\x83\xec\x30\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x8b"},
        {0x5c01600, "\x40\x55\x56\x57\x41\x56\x41\x57\x48\x8b\xec\x48\x83\xec\x70\x48"},
        {0x5f3f9b0, "\x88\x91\x24\x01\x00\x00\xc3\xcc\xcc\xcc\xcc\xcc\xcc\xcc\xcc\xcc"},
        {0x358750, "\x48\x8b\x81\xa8\xc4\x01\x00\x33\xd2\x48\x85\xc0\x74\x18\x39\x50"},
        {0x3589e0, "\x48\x8b\x81\xc0\xc4\x01\x00\x33\xd2\x48\x85\xc0\x74\x18\x39\x50"},
        {0x358bb0, "\x48\x8b\x81\xd8\xc4\x01\x00\x33\xd2\x48\x85\xc0\x74\x18\x39\x50"},
        {0x347d00, "\x40\x55\x56\x57\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8d\xac\x24"},
        {0x43a4e0, "\x40\x53\x48\x83\xec\x20\x48\x8d\x99\x58\x2e\x00\x00\x48\x8b\xcb"},
        {0x43ab89, "\xe8\x52\xf9\xff\xff\x8b\xf0\x2b\xf3\x81\xfe\x08\x07\x00\x00\x7d"},
        {0x441258, "\xe8\x83\x92\xff\xff\x2b\xc3\x44\x8b\xc0\x48\x8d\x55\x67\x48\x8d"},
        {0x44872f, "\xe8\xac\x1d\xff\xff\x2b\xc3\x48\x8d\x54\x24\x78\x44\x8b\xc0\x48"},
        {ImageRva(0x1402d4491ull), "\x90\x48\x8b\x8c\x24\xa8\x00\x00\x00\x48\x85\xc9\x74\x10\xff\x49"},
        {ImageRva(0x1402d77adull), "\x90\x48\x8b\x8c\x24\xa8\x00\x00\x00\x48\x85\xc9\x74\x0f\xff\x49"},
        {0x5ee8b40, "\x48\x85\xd2\x0f\x84\x92\x00\x00\x00\x57\x48\x81\xec\xb0\x00\x00"},
        {0x3b8a000, "\x40\x55\x53\x56\x57\x41\x56\x48\x8d\x6c\x24\x80\x48\x81\xec\x80"},
        {0x3bb69a8, "\xe8\x53\x36\xfd\xff\x4c\x8b\x6c\x24\x58\xeb\x09\x4c\x8b\x6c\x24"},
        {0x3baf8dc, "\xe8\x5f\x92\x33\x02\x90\x48\x8d\x4d\xb8\xe8\x45\x19\x5b\xfc\x90"},
        {0x270f327, "\xe8\x14\x98\x7d\x03\x90\x48\x8d\x8c\x24\x98\x00\x00\x00\xe8\xf6"},
        {0x538d700, "\x48\x89\x5c\x24\x08\x48\x89\x74\x24\x10\x57\x48\x83\xec\x20\x41"},
        {0x38151d4, "\xe8\x27\x85\xb7\x01\x90\x48\x8d\x8d\x08\x05\x00\x00\xe8\x4a\xc0"},
        {0x44251f, "\xe8\x1c\x66\xaa\x05\xeb\x25\x48\x8d\x0d\xa3\x35\xd8\x08\xe8\x9e"},
        {0x442bb1, "\xe8\x8a\x5f\xaa\x05\x8b\x44\x24\x34\xff\xc8\x89\x86\x5c\x2e\x00"},
        {0x5985760, "\x48\x89\x4c\x24\x08\x55\x56\x57\x48\x83\xec\x30\x48\xc7\x44\x24"},
        {0x5985c70, "\x48\x8b\xc4\x57\x41\x56\x41\x57\x48\x83\xec\x60\x48\xc7\x40\xc8"},
        {0x1ddb70, "\x48\x89\x4c\x24\x08\x57\x48\x83\xec\x30\x48\xc7\x44\x24\x20\xfe"},
        {0x295d90, "\x4c\x89\x44\x24\x18\x48\x89\x4c\x24\x08\x53\x56\x57\x41\x54\x41"},
        {0x5f73510, "\x40\x57\x48\x83\xec\x40\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x48"},
        {0x43afbf, "\x44\x8b\x86\x00\x2f\x00\x00\x44\x2b\x86\x04\x2f\x00\x00\x44\x03"},
        {0x43afe7, "\xe8\x54\x48\xa6\x06\x8b\x96\x74\x2e\x00\x00\x03\xd3\x3b\xc2\x0f"},
        {0x6d66260, "\x40\x55\x53\x56\x57\x41\x57\x48\x8b\xec\x48\x83\xec\x20\x80\x79"},
        {0x448dec, "\xe8\x6f\xd4\x91\x06\x84\xc0\x0f\x84\x25\x01\x00\x00\x45\x84\xf6"},
        {0x4a23a0d, "\xe8\x4e\x28\x34\x02\x84\xc0\x74\x0c\x49\x8b\x06\x49\x8b\xce\xff"},
        {0x598cde, "\x48\x8d\x8e\x2c\x99\x00\x00\xe8\x76\xd5\x7c\x06\x84\xc0\x74\x08"},
        {0x598d93, "\x48\x8d\x8e\x68\x99\x00\x00\xe8\xc1\xd4\x7c\x06\x84\xc0\x74\x17"},
        {0x599339, "\x48\x8d\x8e\x2c\x99\x00\x00\xe8\x1b\xcf\x7c\x06\x84\xc0\x74\x08"},
        {0x649282e, "\x48\x8d\x8e\x2c\x99\x00\x00\xe8\x26\x3a\x8d\x00\x84\xc0\x74\x08"},
        {0x64928e3, "\x48\x8d\x8e\x68\x99\x00\x00\xe8\x71\x39\x8d\x00\x84\xc0\x74\x17"},
        {0x6492e8b, "\x48\x8d\x8e\x2c\x99\x00\x00\xe8\xc9\x33\x8d\x00\x84\xc0\x74\x08"},
        {0x593264, "\xe8\xf7\x2f\x7d\x06\x84\xc0\x0f\x84\x72\x02\x00\x00\x48\x8b\x07"},
        {0x648cd66, "\xe8\xf5\x94\x8d\x00\x84\xc0\x0f\x84\x46\x02\x00\x00\x48\x8b\x07"},
        {0x648d988, "\xe8\xd3\x88\x8d\x00\x84\xc0\x0f\x84\xcb\x01\x00\x00\x48\x8b\x07"},
        {0x2d54873, "\xe8\x28\xbf\x17\x03\x8b\xe8\x48\x8b\x8b\xa0\x00\x00\x00\x48\x85"},
        {0x6e922e0, "\x48\x89\x6c\x24\x20\x56\x57\x41\x56\x48\x83\xec\x20\x48\x8b\xf2"},
        {0x6e920a0, "\x8b\x01\x35\x5c\x02\x2a\x1f\x83\xe8\x04\x89\x02\xc3\xcc\xcc\xcc"},
        {0x637c0d9, "\xe8\xc2\x46\xb5\xff\x8b\xd8\x0f\xb7\xd6\x48\x8d\x0d\x9e\x9e\x32"},
        {0x348299, "\xe8\x02\x85\xb8\x05\x8b\xd8\x0f\xb7\xd6\x48\x8d\x0d\xde\xdc\x35"},
        {0x4a21de0, "\x48\x89\x5c\x24\x08\x57\x48\x83\xec\x20\x48\x8b\x81\x68\x2e\x00"},
        {0x6e9f840, "\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\x8b\x49\x04\x8b\xc1\x83\xe0"},
        {0x3bae330, "\x41\x56\x48\x83\xec\x40\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x48"},
        {0x3baa890, "\x48\x89\x5c\x24\x08\x57\x48\x83\xec\x40\x80\xb9\x42\x04\x00\x00"},
        {0x3bb033b, "\xe8\x50\x73\x7d\x01\x83\xf8\x7b\x74\x1d\x48\x8b\xce\xe8\x43\x73"},
        {0x3bb0414, "\xe8\x37\x75\x7d\x01\x44\x8b\xc0\x33\xd2\x48\x8b\xcf\xff\xd3\x48"},
        {0x3bb0430, "\xe8\x5b\x75\x7d\x01\x44\x8b\xc0\xba\x01\x00\x00\x00\x48\x8b\xcf"},
        {0x3bb04cd, "\xe8\xbe\x71\x7d\x01\x3d\x9b\x00\x00\x00\x74\x2f\x48\x8b\x06\x48"},
        {0x3bb04d9, "\x48\x8b\x06\x48\x8b\xce\xff\x90\x28\x05\x00\x00\x48\x8b\x08\x4c"},
        {0x3bb0503, "\xe8\x28\x31\x00\x00\x48\x8b\xce\xe8\x50\x80\x7d\x01\x84\xc0\x74"},
        {0x3bb0517, "\xe8\x74\x71\x7d\x01\x3d\x9b\x00\x00\x00\x74\x1f\x41\x83\x7e\x10"},
        {0x5387690, "\x40\x53\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xd9\xff\x90\x80\x05"},
        {0x5387950, "\x40\x53\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xd9\xff\x90\x80\x05"},
        {0x5387990, "\x40\x53\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xd9\xff\x90\x80\x05"},
        {0x537c400, "\x48\x89\x5c\x24\x08\x48\x89\x6c\x24\x10\x48\x89\x74\x24\x18\x57"},
        {0x5389350, "\x4c\x8b\xdc\x41\x56\x48\x83\xec\x70\x49\xc7\x43\xa8\xfe\xff\xff"},
        {0x5d23250, "\x48\x89\x5c\x24\x08\x57\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xfa"},
    };
    for (const auto& guard : guards) {
        if (const auto* reason = GuardFailure(guard, pe->OptionalHeader.SizeOfImage)) {
            char detail[96]{};
            std::snprintf(detail, sizeof(detail), "RVA %08llx: %s",
                          static_cast<unsigned long long>(guard.rva), reason);
            log("core_buffs_install", detail);
            return false;
        }
    }

    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) return false;
    struct Hook { std::uintptr_t rva; void* detour; void** original; };
    const Hook hooks[] = {
        {0x5c350f0, reinterpret_cast<void*>(&DispatchActorEvent), reinterpret_cast<void**>(&actorEvent)},
        {0x5c01600, reinterpret_cast<void*>(&RegisterSkillAppendage), reinterpret_cast<void**>(&registerAppendage)},
        {0x5f3f9b0, reinterpret_cast<void*>(&SetSkillAppendageActive), reinterpret_cast<void**>(&setAppendageActive)},
        {0x5387080, reinterpret_cast<void*>(&GOperatorVisualLevel), reinterpret_cast<void**>(&actionLevel)},
        {GOperatorProcess, reinterpret_cast<void*>(&ProcessGOperator), reinterpret_cast<void**>(&processGOperator)},
        {0x5ed07a0, reinterpret_cast<void*>(&ReadStatic), reinterpret_cast<void**>(&staticData)},
        {0x5ed23a0, reinterpret_cast<void*>(&ReadSkillLevel), reinterpret_cast<void**>(&skillLevel)},
        {0x1f6b960, reinterpret_cast<void*>(&FireEnergyBall), reinterpret_cast<void**>(&fireEnergyBall)},
        {0x721fc00, reinterpret_cast<void*>(&ReadElementStrength), reinterpret_cast<void**>(&elementStrength)},
        {0x3b89350, reinterpret_cast<void*>(&ApplyFaithful), reinterpret_cast<void**>(&applyFaithful)},
        {0x5ee8b40, reinterpret_cast<void*>(&WriteSkillAttack), reinterpret_cast<void**>(&writeAttack)},
        {0x3b8a000, reinterpret_cast<void*>(&CreateFireBreath), reinterpret_cast<void**>(&spawnFireBreath)},
        {0x538d700, reinterpret_cast<void*>(&WriteParticipationAttack), reinterpret_cast<void**>(&writeActionAttack)},
        {0x6e9f840, reinterpret_cast<void*>(&ReadCoronaFireClock), reinterpret_cast<void**>(&coronaFireClock)},
        {0x43a4e0, reinterpret_cast<void*>(&FormDisplayDeadline), reinterpret_cast<void**>(&formLifetime)},
        {0x6d66260, reinterpret_cast<void*>(&TickRobotTimer), reinterpret_cast<void**>(&tickTimer)},
        {0x4a21de0, reinterpret_cast<void*>(&GetLightningAngle), reinterpret_cast<void**>(&lightningAngle)},
        {0x3bae330, reinterpret_cast<void*>(&ExitStormRide), reinterpret_cast<void**>(&stormStateExit)},
    };
    std::size_t created{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(Native<void*>(hook.rva), hook.detour, hook.original) != MH_OK) break;
        ++created;
    }
    if (created == sizeof hooks / sizeof *hooks) {
        bool queued = true;
        for (const auto& hook : hooks)
            if (MH_QueueEnableHook(Native<void*>(hook.rva)) != MH_OK) queued = false;
        if (queued && MH_ApplyQueued() == MH_OK && InstallGFormBranches(pe->OptionalHeader.SizeOfImage, log)
            && InstallStormCalls()) {
            installed = true;
            log("core_buffs_install", "native appendage and G-series data; storm-queue-unlock-v5");
            return true;
        }
    }
    while (created) {
        auto* target = Native<void*>(hooks[--created].rva);
        MH_DisableHook(target);
        MH_RemoveHook(target);
    }
    log("core_buffs_install", "detours unavailable");
    return false;
}
} // namespace core_buffs
