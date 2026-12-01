#define NOMINMAX
#include "gbf_damagefont.h"
#include "element_bridge.h"
#include <MinHook.h>
#include <intrin.h>
#include <algorithm>
#include <cstdio>
#include <cstring>
#include <cwchar>
#include <iterator>
#include <memory>
#include <unordered_map>

void Tooltip90Log(const char*, const char*);

namespace gbf_damagefont {
std::uintptr_t image{};
using Initialize = void(__fastcall*)(void*, int, int, int, std::int64_t, int,
                                    int, unsigned, const void*, unsigned, unsigned short);
using Render = std::intptr_t(__fastcall*)(void*);
using GlyphDraw = void(__fastcall*)(void*, float, float, void**, std::uint64_t,
                                   std::uint32_t, float, float);
Initialize initialize{};
Render render{};
Render release{};
GlyphDraw glyphDraw{};
using Sort = void(__fastcall*)(void*, void*, std::uint64_t, bool(__fastcall*)(const void*, const void*));
Sort sort{};
using Create = std::intptr_t(__fastcall*)(void*, int, int, int, std::int64_t, int,
                                         const void*, unsigned, unsigned short, int, int);
Create create{};
thread_local const NumberBinding* activeNumberBinding{};
thread_local bool activeFixedStatus{};
SRWLOCK bindingLock = SRWLOCK_INIT;
std::unordered_map<void*, std::shared_ptr<const NumberBinding>> bindings;

template<class T> T Read(const void* object, std::size_t offset) {
    T value;
    std::memcpy(&value, static_cast<const unsigned char*>(object) + offset, sizeof(value));
    return value;
}
template<class T> void Write(void* object, std::size_t offset, T value) {
    std::memcpy(static_cast<unsigned char*>(object) + offset, &value, sizeof(value));
}

int ElementBank(GbfDamageElement element) {
    switch (element) {
    case GbfDamageElement::Neutral: return 0;
    case GbfDamageElement::Fire: return 1;
    case GbfDamageElement::Water: return 2;
    case GbfDamageElement::Light: return 3;
    case GbfDamageElement::Dark: return 4;
    case GbfDamageElement::Destruction: return 5;
    default: return -1;
    }
}
void Forget(void* number) {
    AcquireSRWLockExclusive(&bindingLock);
    bindings.erase(number);
    ReleaseSRWLockExclusive(&bindingLock);
}
std::shared_ptr<const NumberBinding> BoundElement(void* number) {
    AcquireSRWLockShared(&bindingLock);
    const auto found = bindings.find(number);
    const auto element = found == bindings.end() ? nullptr : found->second;
    ReleaseSRWLockShared(&bindingLock);
    return element;
}

// This is a rendering scope for this exact object, never a "latest hit" element.
// Re-entrant native draws restore the previous scope when they return.
struct Group {
    int bank{};
    std::size_t expected{};
    std::size_t submitted{};
    float left{};
    float top{};
    float scaleX{};
    float scaleY{};
    std::uint32_t tint{};
    unsigned visibleTop{};
    bool decorated{};
    bool critical{};
};
struct RenderContext {
    void* number;
    std::shared_ptr<const NumberBinding> binding;
    Group main;
    Group contribution;
    const void* entry{};
};
thread_local RenderContext* activeRender{};
struct RenderScope {
    RenderContext* previous;
    explicit RenderScope(RenderContext& context) : previous(activeRender) { activeRender = &context; }
    ~RenderScope() { activeRender = previous; }
};

const wchar_t* Digits(const void* text) {
    return Read<std::size_t>(text, 24) >= 8 ? Read<const wchar_t*>(text, 0)
        : static_cast<const wchar_t*>(text);
}
unsigned VisibleTop(const void* text) {
    // Alpha top in the common 26x48 prepared canvas, minimum across all five
    // ordinary families for each digit. A color change cannot move the label.
    constexpr unsigned tops[] = {8, 7, 7, 8, 8, 8, 0, 8, 0, 7};
    const auto size = Read<std::size_t>(text, 16);
    const auto* digits = Digits(text);
    unsigned top = 48;
    for (std::size_t i = 0; i < size; ++i) {
        if (digits[i] < L'0' || digits[i] > L'9') continue;
        top = std::min(top, tops[digits[i] - L'0']);
    }
    return top;
}

struct Frame {
    void* value{};
    ~Frame() {
        if (!value) return;
        auto* count = reinterpret_cast<int*>(static_cast<unsigned char*>(value) + 8);
        if (--*count <= 0) {
            using Destroy = void(__fastcall*)(void*);
            Read<Destroy>(Read<const void*>(value, 0), 8)(value);
        }
    }
};
void GetFrame(void* number, unsigned index, Frame& frame) {
    auto* atlas = Read<void*>(number, 256);
    using Getter = void*(__fastcall*)(void*, void**, std::int64_t);
    const auto getFrame = Read<Getter>(Read<const void*>(atlas, 0), 120);
    getFrame(atlas, &frame.value, index);
}
void DrawFrame(RenderContext& context, const Group& group, unsigned index, float x, float y) {
    Frame frame;
    GetFrame(context.number, index, frame);
    if (frame.value) {
        glyphDraw(static_cast<unsigned char*>(context.number) + 8, x, y, &frame.value,
                  0, group.tint, group.scaleX, group.scaleY);
    }
}
void DrawCritical(RenderContext& context, const Group& group) {
    // The 86x20 label and 26x48 attention mark share the digits' 48px source
    // coordinate system. At the critical hold scale (1.35), the gap is 2px.
    constexpr float sourceGap = 2.0f / 1.35f;
    DrawFrame(context, group, group.bank==5?95:75 + group.bank, group.left,
              group.top + (static_cast<float>(group.visibleTop) - 20.0f - sourceGap) * group.scaleY);
    DrawFrame(context, group, group.bank==5?96:80 + group.bank,
              group.left + 22.0f * static_cast<float>(group.expected) * group.scaleX, group.top);
}

void __fastcall DrawGlyph(void* owner, float x, float y, void** frame,
                          std::uint64_t layer, std::uint32_t tint,
                          float scaleX, float scaleY) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    const auto* nativeReturnSlot = static_cast<const unsigned char*>(_AddressOfReturnAddress());
    auto* context = activeRender;
    if (!context || owner != static_cast<unsigned char*>(context->number) + 8 ||
        (caller != 0x47e924a && caller != 0x47e9be9)) {
        glyphDraw(owner, x, y, frame, layer, tint, scaleX, scaleY);
        return;
    }
    Group* group = &context->main;
    Frame replacement;
    if (caller == 0x47e9be9) {
        const auto* entry = Read<const unsigned char*>(nativeReturnSlot, 0xf8);
        const auto* begin = Read<const unsigned char*>(context->number, 192);
        const auto* end = Read<const unsigned char*>(context->number, 200);
        if (entry < begin || entry >= end || (entry - begin) % 24) {
            glyphDraw(owner, x, y, frame, layer, tint, scaleX, scaleY);
            return;
        }
        const auto index = static_cast<std::size_t>(entry - begin) / 24;
        const auto* text = nativeReturnSlot + 0x1b0;
        if (context->entry != entry) {
            context->entry = entry;
            context->contribution = {};
            auto element = GbfDamageElement::Unknown;
            if (context->binding && index < context->binding->contributions.size())
                element = context->binding->contributions[index];
            context->contribution.bank = std::max(0, ElementBank(element));
            context->contribution.expected = Read<std::size_t>(text, 16);
            context->contribution.visibleTop = VisibleTop(text);
            context->contribution.critical = Read<unsigned char>(entry, 8) != 0;
        }
        group = &context->contribution;
        const auto* vertices = Read<const unsigned char*>(nativeReturnSlot, 0x60);
        const auto distance = reinterpret_cast<const unsigned char*>(frame) - vertices - 8;
        auto digitIndex = static_cast<std::size_t>(distance) / 16;
        if (distance < 0 || distance % 16 || digitIndex >= group->expected) {
            glyphDraw(owner, x, y, frame, layer, tint, scaleX, scaleY);
            return;
        }
        const auto* record = Read<const void*>(context->number, 232);
        if (record && Read<unsigned char>(record, 624)) digitIndex = group->expected - 1 - digitIndex;
        const auto digit = Digits(text)[digitIndex];
        if (digit >= L'0' && digit <= L'9') {
            GetFrame(context->number, static_cast<unsigned>((group->bank==5?85:group->bank*10) + digit - L'0'), replacement);
            if (replacement.value) frame = &replacement.value;
        }
    }
    glyphDraw(owner, x, y, frame, layer, tint, scaleX, scaleY);
    if (!group->submitted || x < group->left) {
        group->left = x; group->top = y;
        group->scaleX = scaleX; group->scaleY = scaleY; group->tint = tint;
    }
    ++group->submitted;
    if (!group->decorated && group->submitted == group->expected) {
        group->decorated = true;
        // Still inside the native ANI's blend/tint scope, before its reset and
        // time advance. Sorting the glyph array cannot change the left anchor.
        if (group->critical) DrawCritical(*context, *group);
    }
}

std::intptr_t __fastcall DrawNumber(void* number) {
    if (Read<unsigned>(number, 400) != 95) return render(number);
    // Hide only this object's obsolete independent label. Ownership remains in
    // +144; the borrowed +136 pointer is restored on return, unwind and re-entry.
    struct NativeLabel {
        void* object; void* saved;
        explicit NativeLabel(void* value) : object(value), saved(Read<void*>(value, 136)) { Write(value, 136, static_cast<void*>(nullptr)); }
        ~NativeLabel() { Write(object, 136, saved); }
    } label(number);
    if (Read<unsigned char>(number, 336)) return render(number);
    RenderContext context{number, BoundElement(number)};
    const bool fixedStatus = context.binding && context.binding->displayKind == GbfDamageDisplayKind::FixedStatus;
    const auto element = !fixedStatus && context.binding ? context.binding->main : GbfDamageElement::Unknown;
    context.main.bank = fixedStatus ? 0 : std::max(0, ElementBank(element));
    context.main.expected = Read<std::size_t>(number, 280);
    context.main.visibleTop = VisibleTop(static_cast<const unsigned char*>(number) + 264);
    context.main.critical = (Read<unsigned>(number, 184) & 0x10) != 0;
    Write(number, 248, context.main.bank==5?85:context.main.bank * 10);
    static LONG unknownLogged{};
    if (!fixedStatus && element == GbfDamageElement::Unknown && InterlockedCompareExchange(&unknownLogged, 1, 0) == 0)
        Tooltip90Log("gbf_damagefont_unknown", "first unmatched hit uses warm-white visuals; element identity remains Unknown");
    RenderScope scope(context);
    return render(number);
}

struct ConstructionContext {
    void* number;
    const NumberBinding* input;
    std::vector<GbfDamageElement> sorted;
};
thread_local ConstructionContext* activeConstruction{};
std::intptr_t __fastcall CreateNumber(void* target, int x, int y, int z,
    std::int64_t damage, int flags, const void* contributions, unsigned skin,
    unsigned short serial, int decorationKind, int decorationId) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    // The two proven E19310 state-removal display calls have no S or element.
    // Their known category takes priority over any enclosing hit scope.
    const bool fixedStatus = caller == 0x5e1942e || caller == 0x5e1951d;
    NumberBinding statusBinding;
    statusBinding.displayKind = GbfDamageDisplayKind::FixedStatus;
    const bool resultCaller = caller == 0x5bb0c8f || caller == 0x5bb0d39 ||
        caller == 0x5bb0e49 || caller == 0x5bb0f09 || caller == 0x6644e88;
    const auto* binding = fixedStatus ? &statusBinding
        : resultCaller && CurrentHitTarget() == target ? CurrentHitBinding() : nullptr;
    struct Scope {
        const NumberBinding* previous;
        bool previousStatus;
        Scope(const NumberBinding* value, bool status) : previous(activeNumberBinding), previousStatus(activeFixedStatus) {
            activeNumberBinding = value;
            activeFixedStatus = status;
        }
        ~Scope() { activeNumberBinding = previous; activeFixedStatus = previousStatus; }
    } scope(binding, fixedStatus);
    return create(target, x, y, z, damage, flags, contributions, skin, serial, decorationKind, decorationId);
}
void __fastcall SortContributions(void* begin, void* end, std::uint64_t count,
                                  bool(__fastcall* compare)(const void*, const void*)) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    auto* context = activeConstruction;
    if (!context || !context->input || caller != 0x47ec3a1 ||
        Read<unsigned>(context->number, 400) != 95 || begin != Read<void*>(context->number, 192) ||
        end != Read<void*>(context->number, 200) || count != context->input->contributions.size()) {
        sort(begin, end, count, compare);
        return;
    }
    struct Stamps {
        unsigned char* begin;
        std::vector<int> coordinates;
        Stamps(void* value, std::size_t size) : begin(static_cast<unsigned char*>(value)), coordinates(size) {
            for (std::size_t i = 0; i < size; ++i) {
                coordinates[i] = Read<int>(begin + i * 24, 12);
                Write(begin + i * 24, 12, static_cast<unsigned>(i));
            }
        }
        ~Stamps() {
            for (std::size_t i = 0; i < coordinates.size(); ++i)
                Write(begin + i * 24, 12, coordinates[Read<unsigned>(begin + i * 24, 12)]);
        }
    } stamps(begin, static_cast<std::size_t>(count));
    sort(begin, end, count, compare);
    context->sorted.reserve(static_cast<std::size_t>(count));
    for (std::size_t i = 0; i < count; ++i)
        context->sorted.push_back(context->input->contributions[Read<unsigned>(stamps.begin + i * 24, 12)]);
}

void __fastcall InitializeNumber(void* number, int x, int y, int z, std::int64_t damage,
                                 int flags, int screenX, unsigned screenY,
                                 const void* contributions, unsigned skin,
                                 unsigned short random) {
    Forget(number);
    ConstructionContext context{number,
        activeFixedStatus || activeNumberBinding == CurrentHitBinding() ? activeNumberBinding : nullptr};
    struct Scope {
        ConstructionContext* previous;
        explicit Scope(ConstructionContext& value) : previous(activeConstruction) { activeConstruction = &value; }
        ~Scope() { activeConstruction = previous; }
    } scope(context);
    initialize(number, x, y, z, damage, flags, screenX, screenY, contributions, skin, random);
    if (Read<unsigned>(number, 400) == 95 && context.input) {
        NumberBinding binding{context.input->main, std::move(context.sorted)};
        binding.displayKind = context.input->displayKind;
        auto value = std::make_shared<const NumberBinding>(std::move(binding));
        AcquireSRWLockExclusive(&bindingLock);
        bindings[number] = std::move(value);
        ReleaseSRWLockExclusive(&bindingLock);
        const auto bank = context.input->displayKind == GbfDamageDisplayKind::FixedStatus
            ? 0 : std::max(0, ElementBank(context.input->main));
        Write(number, 248, bank==5?85:bank * 10);
    }
}
std::intptr_t __fastcall ReleaseNumber(void* number) {
    Forget(number);
    return release(number);
}

} // namespace gbf_damagefont

bool BindGbfDamageElement(void* number, GbfDamageElement element) {
    const int bank = gbf_damagefont::ElementBank(element);
    if (!number || bank < 0 || gbf_damagefont::Read<unsigned>(number, 400) != 95) return false;
    struct Lock {
        Lock() { AcquireSRWLockExclusive(&gbf_damagefont::bindingLock); }
        ~Lock() { ReleaseSRWLockExclusive(&gbf_damagefont::bindingLock); }
    } lock;
    const auto found = gbf_damagefont::bindings.find(number);
    if (found != gbf_damagefont::bindings.end() &&
        found->second->displayKind == GbfDamageDisplayKind::FixedStatus) return false;
    gbf_damagefont::NumberBinding binding;
    binding.main = element;
    gbf_damagefont::bindings[number] = std::make_shared<const gbf_damagefont::NumberBinding>(std::move(binding));
    gbf_damagefont::Write(number, 248, bank==5?85:bank * 10);
    return true;
}

bool InstallGbfDamagefont(HMODULE executable) {
    using namespace gbf_damagefont;
    image = reinterpret_cast<std::uintptr_t>(executable);
    SetElementImage(image);
    MH_Initialize();
    std::vector<NativeHook> hooks = {
        {0x47e7440, reinterpret_cast<void*>(&CreateNumber), reinterpret_cast<void**>(&create)},
        {0x47ebed0, reinterpret_cast<void*>(&InitializeNumber), reinterpret_cast<void**>(&initialize)},
        {0x47e7ce0, reinterpret_cast<void*>(&ReleaseNumber), reinterpret_cast<void**>(&release)},
        {0x47e8bf0, reinterpret_cast<void*>(&DrawNumber), reinterpret_cast<void**>(&render)},
        {0x6ebbd30, reinterpret_cast<void*>(&DrawGlyph), reinterpret_cast<void**>(&glyphDraw)},
        {0x08f9060, reinterpret_cast<void*>(&SortContributions), reinterpret_cast<void**>(&sort)},
    };
    std::size_t elementHookCount{};
    const auto* elementHooks = ElementHooks(elementHookCount);
    hooks.insert(hooks.end(), elementHooks, elementHooks + elementHookCount);
    std::vector<void*> targets;
    targets.reserve(hooks.size());
    for (const auto& hook : hooks) targets.push_back(reinterpret_cast<void*>(image + hook.rva));
    for (std::size_t i=0;i<targets.size();++i)
        MH_CreateHook(targets[i],hooks[i].detour,hooks[i].original);
    for (auto* target : targets) MH_QueueEnableHook(target);
    MH_ApplyQueued();
    Tooltip90Log("gbf_damagefont_install",
        "ready: skin95 exact-event element bindings; per-hit critical label and attention; unknown identity uses warm-white visuals");
    return true;
}
