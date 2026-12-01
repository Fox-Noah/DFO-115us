#pragma once
#include <cstdint>

namespace epic_jewelry {
void Tick(void* actor);
void OnCast(void* actor, int id);
struct Cast {
    void* owner{};
    int id{};
    float skill{1.0f};
    float extra{};
    bool Active() const { return skill != 1.0f || extra != 0.0f; }
};
Cast Creating(void* params, const void* frame, std::uintptr_t caller);
void Created(void* params, const Cast& cast, std::uintptr_t uid);
int ScaleNaturalMp(void* actor, int recovery);
}
