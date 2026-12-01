#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
using Create=HRESULT(WINAPI*)(HINSTANCE,DWORD,const void*,LPVOID*,void*);
int wmain(int argc,wchar_t** argv) {
    if(argc!=4)return 2;
    int expectHost=_wtoi(argv[2]),expectPlugin=_wtoi(argv[3]);
    auto log=LoadLibraryW(argv[1]);if(!log)return 3;
    auto create=(Create)GetProcAddress(log,"DirectInput8Create");void* out=nullptr;
    for(int i=0;i<2;i++) {
        SetLastError(1234);
        if(!create||create((HINSTANCE)0x123,0x456,(void*)0x789,&out,(void*)0xabc)!=0x12345678||out!=(void*)0x123456789abcdef0||GetLastError()!=1234)return 4;
    }
    auto host=GetModuleHandleW(L"ChineseLocalization.dll");
    auto plugin=GetModuleHandleW(L"ChineseInputProbe.dll");
    if((!!host)!=expectHost|| (!!plugin)!=expectPlugin)return 5;
    if(GetModuleHandleW(L"Unlisted.dll")||GetModuleHandleW(L"Recursive.dll"))return 6;
    if(plugin){using Started=DWORD(WINAPI*)(void);auto started=(Started)GetProcAddress(plugin,"FixtureStarted");
        if(!started||started()!=1)return 7;
        using Count=DWORD(WINAPI*)(void);auto count=(Count)GetProcAddress(host,"GetPluginCount");if(!count||count()!=1)return 8;
        using Name=const char*(WINAPI*)(DWORD);auto name=(Name)GetProcAddress(host,"GetPluginNameAt");if(!name||strcmp(name(0),"\xe4\xb8\xad\xe6\x96\x87\xe8\xbe\x93\xe5\x85\xa5\xe6\x94\xaf\xe6\x8c\x81"))return 9;
    }
    printf("forwarding + LastError + once + host=%d plugin=%d + unlisted/recursive absent: PASS\n",expectHost,expectPlugin);return 0;
}
