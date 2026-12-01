#define WIN32_LEAN_AND_MEAN
#include <windows.h>
static DWORD started;
__declspec(dllexport) DWORD WINAPI ModStart(void){
    typedef DWORD(WINAPI* Version)(void);HMODULE host=GetModuleHandleW(L"ChineseLocalization.dll");
    Version version=host?(Version)GetProcAddress(host,"GetHostVersion"):NULL;
    if(!version||version()!=0x10002)return ERROR_INVALID_STATE;
    ++started;return 0;
}
__declspec(dllexport) DWORD WINAPI FixtureStarted(void){return started;}
BOOL WINAPI DllMain(HINSTANCE h,DWORD reason,LPVOID reserved){(void)reserved;if(reason==DLL_PROCESS_ATTACH)DisableThreadLibraryCalls(h);return TRUE;}
