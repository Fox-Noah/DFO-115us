#define WIN32_LEAN_AND_MEAN
#include <windows.h>
// Isolated forwarding oracle only. Never deploy as the real DNFLua.dll.
extern "C" __declspec(dllexport) HRESULT WINAPI DirectInput8Create(HINSTANCE instance,DWORD version,const void* iid,LPVOID* output,void* outer) {
    if(instance!=(HINSTANCE)0x123 || version!=0x456 || iid!=(void*)0x789 || outer!=(void*)0xabc || !output)return E_INVALIDARG;
    *output=(void*)0x123456789abcdef0;return 0x12345678;
}
