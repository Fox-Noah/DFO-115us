#pragma once
#include <windows.h>
#include <imm.h>
#include <MinHook.h>
#include <cstdint>
#include <cstring>

#pragma comment(lib, "imm32.lib")
#pragma comment(lib, "user32.lib")

// The native input control already decides whether composition is allowed.
// Keep its window association in step with that decision, on the owning thread.
namespace ime_focus {
using Log = void (*)(const char*, const char*);
using SetAllowed = void (__fastcall*)(unsigned char);
using Initialize = std::intptr_t (__fastcall*)(void*, HWND);
using Dispose = std::intptr_t (__fastcall*)(void*);

struct WindowApi {
    decltype(&ImmGetContext) getContext{&ImmGetContext};
    decltype(&ImmReleaseContext) releaseContext{&ImmReleaseContext};
    decltype(&ImmAssociateContext) associateContext{&ImmAssociateContext};
    decltype(&GetWindowThreadProcessId) windowThread{&GetWindowThreadProcessId};
    decltype(&GetCurrentThreadId) currentThread{&GetCurrentThreadId};
    decltype(&GetCurrentProcessId) currentProcess{&GetCurrentProcessId};
};
inline WindowApi api;
inline HWND* nativeWindow{};
inline volatile unsigned char* nativeAllowed{};
inline SetAllowed setAllowedOriginal{};
inline Initialize initializeOriginal{};
inline Dispose disposeOriginal{};
inline WNDPROC windowProcOriginal{};

struct Association {
    HWND window{};
    HIMC detached{}; // Borrowed from this window; never create or destroy it.
    bool known{}, allowed{}, busy{};
    unsigned lifecycle{};
};
inline thread_local Association association;

inline bool OwnedWindow(HWND window) {
    if (!window) return false;
    DWORD process{};
    const DWORD thread = api.windowThread(window, &process);
    return thread && thread == api.currentThread() && process == api.currentProcess();
}

inline HIMC CurrentContext(HWND window) {
    HIMC context = api.getContext(window);
    if (context) api.releaseContext(window, context);
    return context;
}

inline void Restore() {
    auto& state = association;
    if (state.detached && OwnedWindow(state.window) && !CurrentContext(state.window))
        api.associateContext(state.window, state.detached);
    state.window = nullptr;
    state.detached = nullptr;
    state.known = false;
}

inline void Synchronize(bool force = false) {
    auto& state = association;
    if (!nativeWindow || !nativeAllowed || state.busy || state.lifecycle) return;
    const HWND window = *nativeWindow;
    const bool allowed = *nativeAllowed != 0;
    if (!force && state.known && state.window == window && state.allowed == allowed) return;
    if (window && !OwnedWindow(window)) return;
    state.busy = true;
    // Association can synchronously dispatch window messages. Read the native
    // policy again afterward rather than overwriting a reentrant focus change.
    for (unsigned pass = 0; pass != 2; ++pass) {
        const HWND target = *nativeWindow;
        const bool permit = *nativeAllowed != 0;
        if (target && !OwnedWindow(target)) break;
        if (state.window != target) Restore();
        state.window = target;
        if (target) {
            if (permit) {
                if (state.detached && !CurrentContext(target))
                    api.associateContext(target, state.detached);
                state.detached = nullptr;
            } else {
                const HIMC previous = api.associateContext(target, nullptr);
                if (previous) state.detached = previous;
            }
        }
        state.allowed = permit;
        state.known = true;
        if (target == *nativeWindow && permit == (*nativeAllowed != 0)) break;
        state.known = false;
    }
    state.busy = false;
}

inline void __fastcall SetCompositionAllowed(unsigned char allowed) {
    setAllowedOriginal(allowed);
    Synchronize();
}

inline std::intptr_t __fastcall InitializeInput(void* object, HWND window) {
    auto& state = association;
    ++state.lifecycle;
    Restore();
    const auto result = initializeOriginal(object, window);
    --state.lifecycle;
    Synchronize(true);
    return result;
}

inline std::intptr_t __fastcall DisposeInput(void* object) {
    auto& state = association;
    ++state.lifecycle;
    Restore();
    const auto result = disposeOriginal(object);
    --state.lifecycle;
    return result;
}

inline LRESULT CALLBACK WindowProc(HWND window, UINT message, WPARAM word, LPARAM value) {
    auto& state = association;
    const bool lifecycle = message == WM_CREATE || message == WM_DESTROY || message == WM_NCDESTROY;
    const bool changed = message == WM_SETFOCUS || message == WM_INPUTLANGCHANGE;
    if (lifecycle) {
        ++state.lifecycle;
        if (message != WM_CREATE) Restore();
    } else {
        Synchronize(changed);
    }
    const LRESULT result = windowProcOriginal(window, message, word, value);
    if (lifecycle) --state.lifecycle;
    if (message == WM_CREATE || changed) Synchronize(true);
    return result;
}

inline bool Install(HMODULE module, Log log) {
    const auto image = reinterpret_cast<std::uintptr_t>(module);
    const unsigned char setter[]{0x88,0x0d,0x70,0xfd,0x29,0x08,0xc3,0xcc};
    const unsigned char initializer[]{0x48,0x89,0x5c,0x24,0x18,0x57,0x48,0x81,0xec,0x40,0x01,0x00,0x00,0x48,0x8b,0x05};
    const unsigned char disposer[]{0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0x15,0xdb,0x17,0x2a,0x08,0x48,0x8b,0xd9};
    const unsigned char procedure[]{0x40,0x53,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x81,0xec};
    const unsigned char getter[]{0x48,0x8b,0x05,0xc9,0x0d,0x2a,0x08,0xc3};
    struct Guard { std::uint32_t rva; const unsigned char* bytes; std::size_t size; };
    const Guard guards[]{
        {0x6f23ca0, setter, sizeof setter}, {0x6f220a0, initializer, sizeof initializer},
        {0x6f22220, disposer, sizeof disposer}, {0x56f9d10, procedure, sizeof procedure},
        {0x6f22c30, getter, sizeof getter}};
    for (const auto& guard : guards) {
        if (std::memcmp(reinterpret_cast<const void*>(image + guard.rva), guard.bytes, guard.size)) {
            if (log) log("ime_focus_skipped", "native-input-bytes-mismatch");
            return false;
        }
    }
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) {
        if (log) log("ime_focus_skipped", "minhook-init");
        return false;
    }
    struct Hook { std::uint32_t rva; void* replacement; void** original; };
    const Hook hooks[]{
        {0x6f23ca0, reinterpret_cast<void*>(&SetCompositionAllowed), reinterpret_cast<void**>(&setAllowedOriginal)},
        {0x6f220a0, reinterpret_cast<void*>(&InitializeInput), reinterpret_cast<void**>(&initializeOriginal)},
        {0x6f22220, reinterpret_cast<void*>(&DisposeInput), reinterpret_cast<void**>(&disposeOriginal)},
        {0x56f9d10, reinterpret_cast<void*>(&WindowProc), reinterpret_cast<void**>(&windowProcOriginal)}};
    std::size_t made{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.replacement, hook.original) != MH_OK) break;
        ++made;
    }
    bool enabled = made == sizeof hooks / sizeof *hooks;
    nativeWindow = reinterpret_cast<HWND*>(image + 0xf1c3a00);
    nativeAllowed = reinterpret_cast<volatile unsigned char*>(image + 0xf1c3a16);
    if (enabled) {
        for (const auto& hook : hooks) {
            if (MH_QueueEnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) {
                enabled = false;
                break;
            }
        }
        if (enabled) enabled = MH_ApplyQueued() == MH_OK;
    }
    if (!enabled) {
        for (std::size_t i = 0; i != made; ++i) {
            auto target = reinterpret_cast<void*>(image + hooks[i].rva);
            MH_DisableHook(target);
            MH_RemoveHook(target);
        }
        if (log) log("ime_focus_skipped", "minhook-install");
        return false;
    }
    if (log) log("ime_focus_installed", "native-composition-policy;original-context-restored;no-key-probe");
    return true;
}
} // namespace ime_focus
