#define WIN32_LEAN_AND_MEAN
#include <windows.h>
extern "C" __declspec(dllexport) HRESULT WINAPI DirectInput8Create(
    HINSTANCE instance, DWORD version, const void* iid, LPVOID* output, void* outer) {
    if (instance != reinterpret_cast<HINSTANCE>(0x123) || version != 0x456 ||
        iid != reinterpret_cast<void*>(0x789) || outer != reinterpret_cast<void*>(0xabc) || !output)
        return E_INVALIDARG;
    *output = reinterpret_cast<void*>(0x123456789abcdef0ULL);
    return static_cast<HRESULT>(0x12345678);
}
