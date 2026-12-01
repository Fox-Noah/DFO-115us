#pragma once
#include "data.h"
#include "../resource-events/runtime.h"
#include <windows.h>
#include <algorithm>
#include <atomic>
#include <deque>
#include <iterator>
#include <vector>

namespace item_events {
using namespace final_hit;
struct Row { int slot; unsigned count; };
struct Rows { const Row* begin; const Row* end; const Row* capacity; };
using Request = unsigned char(__fastcall*)(void*, const Rows*, int);
using Reply = std::int64_t(__fastcall*)(void*, unsigned char);
inline Request request{};
inline Reply reply{};
struct Pending {
    std::uint64_t sequence;
    void* actor;
    std::vector<unsigned> listeners;
};
inline std::deque<Pending> pending;
inline std::atomic<std::uint64_t> sequence{0};
inline SRWLOCK lock = SRWLOCK_INIT;
inline void* ownerActor{};

inline unsigned Template(void* owner, int slot) {
    auto* item = Native<void*(__fastcall*)(void*, int)>(0x5ad8d10)(owner, slot);
    if (!item) return 0;
    auto* definition = Virtual<void*(__fastcall*)(void*)>(item, 0x98)(item);
    auto* value = static_cast<unsigned char*>(definition) + 24;
    Native<void(__fastcall*)(void*, int, char, char, void*)>(0x80a6620)(value, 4, 50, 1, value + 4);
    return Get<unsigned>(value, 0);
}

inline unsigned char __fastcall Submit(void* owner, const Rows* rows, int reason) {
    if (Get<unsigned char>(owner, 184)) return request(owner, rows, reason);
    auto* actor = Native<void*(__fastcall*)()>(0x5efafb0)();
    auto* manager = actor ? Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor) : nullptr;
    Pending next{++sequence, actor, {}};
    if (reason >= 2 && reason <= 5 && manager) {
        for (const auto* row = rows->begin; row != rows->end; ++row) {
            const auto item = Template(owner, row->slot);
            for (unsigned i = 0; i < std::size(item_events_data::OnConsume); ++i) {
                const auto& rule = item_events_data::OnConsume[i];
                if (rule.item != item || !resource_events::Counter(manager, rule.gate)) continue;
                if (rule.ticket) {
                    auto* ticket = resource_events::Counter(manager, rule.ticket);
                    if (reason != 3 || !ticket || !resource_events::Count(ticket)) continue;
                    resource_events::SetCount(ticket, 0);
                }
                if (std::find(next.listeners.begin(), next.listeners.end(), i) == next.listeners.end())
                    next.listeners.push_back(i);
            }
        }
    }
    const auto token = next.sequence;
    AcquireSRWLockExclusive(&lock);
    if (ownerActor != actor) { pending.clear(); ownerActor = actor; }
    pending.push_back(std::move(next));
    ReleaseSRWLockExclusive(&lock);
    const auto result = request(owner, rows, reason);
    if (!result) {
        AcquireSRWLockExclusive(&lock);
        const auto it = std::find_if(pending.begin(), pending.end(), [token](const Pending& p) { return p.sequence == token; });
        if (it != pending.end()) pending.erase(it);
        ReleaseSRWLockExclusive(&lock);
    }
    return result;
}

inline std::int64_t __fastcall Acknowledge(void* context, unsigned char success) {
    Pending completed{};
    AcquireSRWLockExclusive(&lock);
    if (!pending.empty()) {
        completed = std::move(pending.front());
        pending.pop_front();
    }
    ReleaseSRWLockExclusive(&lock);
    const auto result = reply(context, success);
    auto* actor = Native<void*(__fastcall*)()>(0x5efafb0)();
    if (!success || !actor || actor != completed.actor) return result;
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager) return result;
    for (const auto i : completed.listeners) {
        const auto& rule = item_events_data::OnConsume[i];
        if (!resource_events::Counter(manager, rule.gate)) continue;
        auto* signal = resource_events::Counter(manager, rule.signal);
        if (signal) resource_events::SetCount(signal, 1);
    }
    return result;
}

inline void Clear() {
    AcquireSRWLockExclusive(&lock);
    pending.clear();
    ownerActor = nullptr;
    ReleaseSRWLockExclusive(&lock);
}
}
