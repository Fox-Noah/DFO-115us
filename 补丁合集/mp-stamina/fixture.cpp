#include "runtime.h"
#include <cassert>
#include <cstdio>

namespace {
struct Actor {
    std::uint32_t now{}, previous{};
    int mp{1000}, hp{1000}, rate{30}, cost{10};
    double recovered{}, hpRecovered{}, fraction{}, hpFraction{};
};
Actor player, other;
bool ruleEnabled{};
int ruleCalls{};
dnflua::MpRegenContext observed{};
bool Rule(const dnflua::MpRegenContext& e, double& amount) {
    ++ruleCalls; observed = e; amount = 7.0; return ruleEnabled;
}
mp_stamina::Runtime engine;
void* MP_STAMINA_CALL Local() { return &player; }
std::uint32_t Clock(void* p) { return static_cast<Actor*>(p)->now; }
std::uint32_t Previous(void* p) { return static_cast<Actor*>(p)->previous; }
int Mp(void* p) { return static_cast<Actor*>(p)->mp; }
void MP_STAMINA_CALL Spend(void* p, void* skill, unsigned char) {
    auto& actor = *static_cast<Actor*>(p);
    if (skill && actor.cost > 0 && actor.mp >= actor.cost) actor.mp -= actor.cost;
}
int MP_STAMINA_CALL Rate(void* p) { return static_cast<Actor*>(p)->rate; }
std::uintptr_t MP_STAMINA_CALL Regenerate(void* p) {
    auto& actor = *static_cast<Actor*>(p);
    const auto delta = actor.now - actor.previous;
    actor.previous = actor.now;
    // Synthetic original models the confirmed native HP/MP integration;
    // the wrapper tested here is exactly the one production hooks invoke.
    actor.hpRecovered += 0.002 * delta;
    actor.hpFraction += 0.002 * delta;
    const int hp = static_cast<int>(actor.hpFraction);
    actor.hp += hp;
    actor.hpFraction -= hp;
    const double gain = engine.EffectiveRate(p, true) * 0.00005 * delta;
    actor.recovered += gain;
    actor.fraction += gain;
    const int mp = static_cast<int>(actor.fraction);
    actor.mp += mp;
    actor.fraction -= mp;
    return 123;
}
void Reset(std::uint32_t now = 0) {
    player = Actor{};
    other = Actor{};
    player.now = player.previous = now;
    other.now = other.previous = now;
    // Clock rewind starts a fresh native actor lifecycle in the real wrapper.
    engine.Regenerate(&player);
}
void Tick(std::uint32_t now) { player.now = now; assert(engine.Regenerate(&player) == 123); }
void Close(double actual, double expected, double tolerance = 0.001) {
    assert(std::abs(actual - expected) <= tolerance);
}
void Cast() { engine.InitialSpend(&player, &player, 0); }
}

int main() {
    engine.api = {Local, Clock, Previous, Mp, Spend, Regenerate, Rate};
    Reset();
    for (unsigned n = 1; n <= 100; ++n) Tick(n * 10);
    Close(player.recovered, 90.0);
    Close(player.hpRecovered, 2.0);
    assert(engine.EffectiveRate(&player, false) == 30);

    Reset(1000); Cast();
    Tick(1500); Tick(2490);
    Close(player.recovered, 0);
    Tick(2510);
    Close(player.recovered, 0.9); // only 10 eligible ms of the crossing frame
    Tick(3510);
    Close(player.recovered, 90.9);
    Close(player.hpRecovered, 5.02);

    Reset(1000); Cast();
    Tick(2000); player.mp -= 3; // channelled upkeep bypasses initial helper
    Tick(2500); player.mp -= 3;
    Tick(3000);
    Close(player.recovered, 45.0);

    Reset(1000); Cast(); Tick(2000);
    player.cost = 0; Cast();
    Tick(3000);
    Close(player.recovered, 45.0); // a zero-cost activation did not reset delay

    Reset(1000); Cast(); Tick(2000); Cast();
    Tick(3490); Close(player.recovered, 0);
    Tick(3510); Close(player.recovered, 0.9); // another paid activation restarts it

    Reset(1000); Cast(); Tick(2000);
    engine.InitialSpend(&player, nullptr, 0); // native helper refused/no cost
    Tick(3000); Close(player.recovered, 45.0);

    Reset(1000); Cast();
    other.now = 2000; other.previous = 1000;
    engine.Regenerate(&other);
    Close(other.recovered, 1.5); // other actors retain native raw rate / 20 per sec
    Tick(2000); Close(player.recovered, 0);
    player.rate = -10;
    Tick(2100); Close(player.recovered, -0.05); // a native negative rate is untouched

    Reset(1000); Cast(); Tick(2000);
    player.now = player.previous = 100;
    Tick(1100);
    Close(player.recovered, 90.0); // native clock/lifecycle reset clears stale delay

    Reset(0xffffff00u); Cast();
    Tick(0xffffff00u + 1490u); Close(player.recovered, 0);
    Tick(0xffffff00u + 1510u); Close(player.recovered, 0.9);

    Reset(); player.rate = 45;
    Tick(1000); Close(player.recovered, 135.0); // native panel includes equipment/passive regen
    Reset(); player.rate = 200; player.mp = 0;
    Tick(1000); Close(player.recovered, 600.0);
    assert(engine.EffectiveRate(&player, false) == 200); // panel still multiplies raw by 3
    Tick(6000); Close(player.recovered, 3600.0);
    Tick(6340); Close(player.recovered, 3804.0); // 3800 MP takes about 6.33 recovery seconds
    Reset(); player.rate = 200; Cast();
    Tick(1500); Close(player.recovered, 0);
    Tick(2500); Close(player.recovered, 600.0); // unchanged initial 1.5-second wait
    engine.api.evaluateRule = Rule;
    Reset(1000); Cast(); ruleEnabled = true; ruleCalls = 0;
    Tick(1100); Close(player.recovered, 7.0);
    assert(ruleCalls == 1 && observed.elapsedMs == 100 &&
        observed.hasInitialSpend && observed.sinceInitialSpendMs == 100 &&
        observed.currentMp == 990 && observed.effectiveRegen == 90);
    player.mp -= 3; Tick(1200); Close(player.recovered, 14.0);
    assert(observed.sinceInitialSpendMs == 200); // upkeep never restarts it
    ruleEnabled = false; Tick(1300); Close(player.recovered, 14.0);
    Tick(3000); Close(player.recovered, 59.0, 0.05); // fallback timing retained
    const auto calls = ruleCalls;
    engine.EffectiveRate(&player, false);
    other.now = 1000; engine.Regenerate(&other);
    player.rate = -10; Tick(3100);
    assert(ruleCalls == calls);
    std::puts("mp-stamina: 17 synthetic wrapper scenarios passed; no game client executed");
}
