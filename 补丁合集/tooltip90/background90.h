#pragma once
#include <array>
#include <cmath>
#include <cstdint>
#include <utility>

// Candidate only: no Install, hooks, image loading at static initialization,
// global renderer mutation, NPK writes, or client execution.
namespace tooltip90_background {
struct NativeRef { void* object{}; };
static_assert(sizeof(NativeRef) == 8);
using Load = NativeRef* (__fastcall*)(void*, NativeRef*, const wchar_t*);
using Frame = NativeRef* (__fastcall*)(void*, NativeRef*, int);
using Release = void (*)(NativeRef&);
// Current PE 146EBBA60: RCX context, XMM1 X, XMM2 Y, R9 ref;
// stack slots are float,float,float,DWORD,float,float, NOT integer aliases.
using Draw = std::uint64_t (__fastcall*)(void*, float, float, NativeRef*,
    float, float, float, std::uint32_t, float, float);
struct Api { Load load{}; Frame frame{}; Release release{}; Draw draw{}; };

inline NativeRef* __fastcall NativeLoad(void* manager, NativeRef* out,
                                       const wchar_t* logicalName) {
    auto vt = *static_cast<void***>(manager);
    return reinterpret_cast<Load>(vt[16 / 8])(manager, out, logicalName);
}
inline NativeRef* __fastcall NativeFrame(void* resource, NativeRef* out, int id) {
    auto vt = *static_cast<void***>(resource);
    return reinterpret_cast<Frame>(vt[120 / 8])(resource, out, id);
}
inline void NativeRelease(NativeRef& ref) {
    void* object = std::exchange(ref.object, nullptr);
    if (!object) return;
    // Exact UI-thread intrusive ownership from A52F0 and E40. Not shared_ptr.
    auto count = reinterpret_cast<std::int32_t*>(static_cast<char*>(object) + 8);
    if (--*count <= 0) {
        auto vt = *static_cast<void***>(object);
        reinterpret_cast<void (__fastcall*)(void*)>(vt[8 / 8])(object);
    }
}

struct Grid {
    float x{}, y{};
    int columns{}, rows{}; // 90 bundle[15]/[16], NOT current pixel dimensions.
    std::uint8_t cfgAlpha{255}; // Native tint; source alpha remains unchanged.
};
struct Tile { int frame; float x, y; int width, height; };
inline bool Valid(const Grid& g) {
    return std::isfinite(g.x) && std::isfinite(g.y) &&
        g.columns >= 0 && g.rows >= 0 && g.columns <= 4096 && g.rows <= 4096;
}
inline int Width(const Grid& g) { return 12 + 12 * g.columns; }
inline int Height(const Grid& g) { return 12 + 13 * g.rows; }
// BC00 default, cfg56=0. No scaling, partial tiles, cropping or interpolation.
template<class Sink> bool Visit(const Grid& g, Sink&& sink) {
    if (!Valid(g)) return false;
    auto emit = [&](int id, int col, int row, int w, int h) {
        sink(Tile{id, g.x + col, g.y + row, w, h});
    };
    emit(0, 0, 0, 6, 6);
    for (int i = 0; i < g.columns; ++i) emit(1, 6 + 12*i, 0, 12, 6);
    emit(2, 6 + 12*g.columns, 0, 6, 6);
    for (int j = 0; j < g.rows; ++j) {
        int y = 6 + 13*j;
        emit(3, 0, y, 6, 13);
        for (int i = 0; i < g.columns; ++i) emit(4, 6 + 12*i, y, 12, 13);
        emit(5, 6 + 12*g.columns, y, 6, 13);
    }
    int bottom = 6 + 13*g.rows;
    emit(6, 0, bottom, 6, 6);
    for (int i = 0; i < g.columns; ++i) emit(7, 6 + 12*i, bottom, 12, 6);
    emit(8, 6 + 12*g.columns, bottom, 6, 6);
    return true;
}

class Body {
    Api api_{};
    NativeRef resource_{};
    std::array<NativeRef,9> frames_{};
public:
    Body() = default;
    Body(const Body&) = delete;
    Body& operator=(const Body&) = delete;
    // A static production cache may outlive native teardown. Never dispatch
    // native release from DLL detach/C++ static destruction. Root can Reset
    // explicitly on the live UI thread; a process-lifetime cache holds refs.
    ~Body() = default;
    void Reset() {
        if (api_.release) {
            for (auto& f : frames_) api_.release(f);
            api_.release(resource_);
        }
        api_ = {};
    }
    // Root supplies the actual manager and normally registered logical IMG.
    // Call only on the native UI thread. Failure never starts submitting tiles.
    bool Open(const Api& api, void* manager, const wchar_t* logicalName) {
        Reset();
        if (!api.load || !api.frame || !api.release || !api.draw ||
            !manager || !logicalName || !*logicalName) return false;
        api_ = api;
        NativeRef loaded{};
        auto result = api_.load(manager, &loaded, logicalName);
        if (!result || result != &loaded || !loaded.object) {
            api_.release(loaded); Reset(); return false;
        }
        resource_ = std::exchange(loaded, {});
        for (int i=0; i<9; ++i) {
            auto frame = api_.frame(resource_.object, &frames_[i], i);
            if (frame != &frames_[i] || !frames_[i].object) { Reset(); return false; }
        }
        return true;
    }
    // true means valid native calls submitted. The native renderer may suppress
    // drawing; this is not evidence of runtime visibility or visual acceptance.
    bool Submit(void* drawContext, const Grid& g) {
        if (!drawContext || !api_.draw || !Valid(g)) return false;
        for (const auto& f : frames_) if (!f.object) return false;
        std::uint32_t tint = (std::uint32_t(g.cfgAlpha) << 24) | 0xffffffu;
        return Visit(g, [&](const Tile& t) {
            api_.draw(drawContext, t.x, t.y, &frames_[t.frame],
                1.0f, 1.0f, 0.0f, tint, 0.0f, 4294967296.0f);
        });
    }
};
}
