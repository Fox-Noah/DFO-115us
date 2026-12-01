#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <cstdio>
#include <cstring>
extern "C" __declspec(dllexport) __declspec(noinline) int WINAPI SyntheticHookTarget(int value) {
    // Enough real instructions for a MinHook trampoline; no DFO code or data is involved.
    volatile int result = value;
    result += 2; result += 3; result += 5;
    return result;
}
using Forward = HRESULT(WINAPI*)(HINSTANCE, DWORD, const void*, LPVOID*, void*);
using Status = LONG(WINAPI*)();
using Thread = DWORD(WINAPI*)();
int wmain(int argc, wchar_t** argv) {
    if (argc != 3) return 2;
    const bool fail = wcscmp(argv[2], L"failure") == 0;
    if (fail) SetEnvironmentVariableW(L"TOOLTIP90_TEST_FAIL", L"1");
    const DWORD loaderThread = GetCurrentThreadId();
    HMODULE module = LoadLibraryExW(argv[1], nullptr, LOAD_WITH_ALTERED_SEARCH_PATH);
    if (!module) { std::printf("FAIL load %lu\n", GetLastError()); return 1; }
    auto forward = reinterpret_cast<Forward>(GetProcAddress(module, "DirectInput8Create"));
    auto status = reinterpret_cast<Status>(GetProcAddress(module, "Tooltip90TestStatus"));
    auto worker = reinterpret_cast<Thread>(GetProcAddress(module, "Tooltip90TestWorkerThread"));
    if (!forward || !status || !worker) return 1;
    LPVOID output = nullptr;
    const HRESULT result = forward(reinterpret_cast<HINSTANCE>(0x123), 0x456,
        reinterpret_cast<void*>(0x789), &output, reinterpret_cast<void*>(0xabc));
    if (result != 0x12345678 || output != reinterpret_cast<void*>(0x123456789abcdef0ULL)) {
        std::puts("FAIL five parameter forward/result"); return 1;
    }
    const ULONGLONG deadline = GetTickCount64() + 5000;
    while (status() < 3 && GetTickCount64() < deadline) Sleep(1);
    if (status() != (fail ? 4 : 3) || worker() == 0 || worker() == loaderThread) {
        std::puts("FAIL worker scheduling/outcome"); return 1;
    }
    auto target = reinterpret_cast<int(WINAPI*)(int)>(GetProcAddress(GetModuleHandleW(nullptr), "SyntheticHookTarget"));
    if (!target || target(7) != (fail ? 17 : 117)) {
        std::puts("FAIL actual synthetic hook/original"); return 1;
    }
    output = nullptr;
    if (forward(reinterpret_cast<HINSTANCE>(0x123), 0x456, reinterpret_cast<void*>(0x789),
        &output, reinterpret_cast<void*>(0xabc)) != 0x12345678 ||
        output != reinterpret_cast<void*>(0x123456789abcdef0ULL)) return 1;
    std::printf("PASS %s: five parameter forward, worker scheduling, %s\n",
        fail ? "failure" : "success", fail ? "failure preserves forward" : "MinHook trampoline");
    // Process exit owns cleanup of this synthetic one-shot hook, no game involved.
    return 0;
}
