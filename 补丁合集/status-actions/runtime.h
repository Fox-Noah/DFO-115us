#pragma once
#include "data.h"
#include "../resource-events/runtime.h"

namespace status_actions {
using namespace final_hit;
using Action = std::uint64_t(__fastcall*)(void*);
inline Action recovery{};

inline std::uint64_t __fastcall Recover(void* context) {
    auto* params = Get<void*>(context, 104);
    if (!params) return recovery(context);
    auto* values = Get<float*>(params, 0);
    if (static_cast<int>(values[1]) < 19) return recovery(context);
    auto** begin = Get<void**>(context, 72);
    auto** end = Get<void**>(context, 80);
    bool controlled = false;
    for (auto** p = begin; p != end; ++p) {
        if (!*p) continue;
        auto* manager = Virtual<void*(__fastcall*)(void*)>(*p, 0xbe0)(*p);
        auto* marker = manager ? resource_events::Counter(manager, status_actions_data::SingleRecoveryMarker) : nullptr;
        if (marker && resource_events::Count(marker)) { controlled = true; break; }
    }
    if (!controlled) return recovery(context);
    const float original = values[1];
    std::uint64_t result{};
    for (auto** p = begin; p != end; ++p) {
        if (!*p) continue;
        auto* manager = Virtual<void*(__fastcall*)(void*)>(*p, 0xbe0)(*p);
        auto* marker = manager ? resource_events::Counter(manager, status_actions_data::SingleRecoveryMarker) : nullptr;
        int status = -1;
        if (marker && resource_events::Count(marker)) {
            resource_events::SetCount(marker, 0);
            for (int i = 0; i < 19; ++i) {
                if (i != 12 && i != 13 && Native<unsigned char(__fastcall*)(void*, int)>(0x5c243b0)(*p, i)) {
                    status = i;
                    break;
                }
            }
            if (status < 0) continue;
            values[1] = static_cast<float>(status);
        } else {
            values[1] = original;
        }
        Put(context, 72, p);
        Put(context, 80, p + 1);
        result = recovery(context);
    }
    values[1] = original;
    Put(context, 72, begin);
    Put(context, 80, end);
    return result;
}
}
