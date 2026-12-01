#pragma once
#include <cstddef>
#include <cstdint>
#include <cstring>
#include "package_job_groups.h"

namespace cashshop {
using NativePopulate = std::uintptr_t(__fastcall*)(void*, const void*);
using NativePageCount = std::uintptr_t(__fastcall*)(void*);
using NativeRefresh = void(__fastcall*)(void*, unsigned char);
inline constexpr std::size_t BeginOffset = 0xd8;
inline constexpr std::size_t EndOffset = 0xe0;

template<class T> T Read(const void* object, std::size_t offset) {
    T value{};
    std::memcpy(&value, static_cast<const unsigned char*>(object) + offset, sizeof(value));
    return value;
}
template<class T> void Write(void* object, std::size_t offset, T value) {
    std::memcpy(static_cast<unsigned char*>(object) + offset, &value, sizeof(value));
}

struct FilterStats {
    std::size_t input{}, kept{}, unknown{};
    std::uint64_t populateUs{}, filterUs{};
    bool applied{};
};

struct Runtime {
    NativePopulate populate{};
    NativePageCount pageCount{};
    NativeRefresh refresh{};

    struct Context {
        const Runtime* owner{};
        void* list{};
        int group{-1};
        FilterStats* stats{};
        bool pending{};
        int requestedSort{-1};
    };
    inline static thread_local Context refreshContext{};
    inline static thread_local Context populateContext{};

    void Refresh(void* tab, unsigned char preserve, void* list, int group,
                 FilterStats& stats) const {
        const auto previous = refreshContext;
        // Native 8A33D0 reads the requested mode with 193D40(tab + 0x180).
        refreshContext = {this, list, group, &stats, false, Read<int>(tab, 0x190)};
        struct Restore {
            Context previous;
            ~Restore() { refreshContext = previous; }
        } restore{previous};
        refresh(tab, preserve);
    }

    std::uintptr_t Populate(void* list, const void* catalog) const {
        if (!catalog) {
            auto* fields = static_cast<unsigned char*>(list);
            // The list borrows 96-byte records from the catalog manager.
            // Reopening rebuilds that manager, invalidating the old entries.
            // Its null-catalog branch clears tiles but leaves this range.
            // Empty it before native cleanup callbacks can read the list.
            std::memcpy(fields + EndOffset, fields + BeginOffset,
                        sizeof(std::uintptr_t));
        }
        const auto previous = populateContext;
        populateContext = refreshContext.owner == this && refreshContext.list == list && catalog
            ? Context{this, list, refreshContext.group, refreshContext.stats, true,
                      refreshContext.requestedSort}
            : Context{};
        struct Restore {
            Context previous;
            ~Restore() { populateContext = previous; }
        } restore{previous};
        // The original first calls PageCount after rebuilding borrowed pointers,
        // before computing dimensions or creating tiles. Filter at that boundary.
        return populate(list, catalog);
    }

    std::uintptr_t PageCount(void* list) const {
        auto& context = populateContext;
        if (context.owner == this && context.list == list && context.pending) {
            context.pending = false;
            if (context.group >= 0 &&
                static_cast<std::size_t>(context.group) < PackageJobGroupCount) {
                auto* begin = Read<const void**>(list, BeginOffset);
                const auto* end = Read<const void**>(list, EndOffset);
                auto* output = begin;
                FilterStats stats{};
                for (auto* entry = begin; entry != end; ++entry) {
                    ++stats.input;
                    const auto group = PackageGroup(Read<std::uint32_t>(*entry, 4));
                    if (group < 0) ++stats.unknown;
                    // Only authored package membership changes native visibility.
                    if (group < 0 || group == context.group) {
                        *output++ = *entry;
                        ++stats.kept;
                    }
                }
                stats.applied = true;
                Write(list, EndOffset, output);
                // 856450 skips sorting when its cached +0x14 mode matches.
                // Population just rebuilt the pointer order, so invalidate only
                // that matching cache with another native-valid mode. The next
                // original sort writes the requested mode before its comparator.
                if (context.requestedSort >= 0 && context.requestedSort <= 2 &&
                    Read<int>(list, 0x14) == context.requestedSort)
                    Write(list, 0x14, context.requestedSort == 0 ? 1 : 0);
                if (context.stats) *context.stats = stats;
            }
        }
        return pageCount(list);
    }
};
} // namespace cashshop
