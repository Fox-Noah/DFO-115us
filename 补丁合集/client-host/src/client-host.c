/* qol.client-host 1.2: explicit two-mod policy; started by DNFLog outside DllMain. */
#define WIN32_LEAN_AND_MEAN
#define _CRT_SECURE_NO_WARNINGS
#include <windows.h>
#include <stdio.h>
#include "host-config.h"
static HMODULE self,plugin;
static wchar_t directory[MAX_PATH];
static char pluginName[128];
static INIT_ONCE once=INIT_ONCE_STATIC_INIT;
static DWORD startResult;
static void note(const char* text,DWORD code) {
    wchar_t path[MAX_PATH];FILE* f;
    if(swprintf_s(path,MAX_PATH,L"%s\\client-host.log",directory)<0)return;
    f=_wfopen(path,L"ab");if(f){fprintf(f,"pid=%lu %s code=%lu\n",GetCurrentProcessId(),text,code);fclose(f);}
}
static BOOL CALLBACK start_once(PINIT_ONCE init,void* context,void** out) {
    HostConfig config;wchar_t path[MAX_PATH];HMODULE h,pinned=NULL;
    typedef DWORD(WINAPI* StartFn)(void);StartFn start;
    (void)init;(void)context;(void)out;
    if(!hc_read(directory,&config)){note("manifest missing/invalid: disabled",0);return TRUE;}
    if(!config.hostEnabled){note("host disabled",0);return TRUE;}
    note("host started (no discovery/no recursion)",0);
    if(!config.havePlugin||!config.pluginEnabled){note("ChineseInputProbe disabled",0);return TRUE;}
    if(swprintf_s(path,MAX_PATH,L"%s\\.115us-mods\\ChineseInputProbe.dll",directory)<0){startResult=ERROR_BUFFER_OVERFLOW;return TRUE;}
    h=LoadLibraryExW(path,NULL,LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|LOAD_LIBRARY_SEARCH_SYSTEM32);
    if(!h){startResult=GetLastError();note("ChineseInputProbe load failed",startResult);return TRUE;}
    start=(StartFn)GetProcAddress(h,"ModStart");
    if(!start){startResult=ERROR_PROC_NOT_FOUND;note("ChineseInputProbe ModStart missing",startResult);FreeLibrary(h);return TRUE;}
    GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS|GET_MODULE_HANDLE_EX_FLAG_PIN,(LPCWSTR)h,&pinned);
    note("ChineseInputProbe ModStart begin",0);
    startResult=start();
    if(!startResult){plugin=h;strcpy_s(pluginName,sizeof(pluginName),config.name);}
    note("ChineseInputProbe ModStart end",startResult);
    return TRUE;
}
__declspec(dllexport) DWORD WINAPI StartLocalization(void){InitOnceExecuteOnce(&once,start_once,NULL,NULL);return startResult;}
__declspec(dllexport) HMODULE WINAPI GetPlugin(const char* name){return name&&plugin&&(!strcmp(name,pluginName)||!_stricmp(name,"ChineseInputProbe"))?plugin:NULL;}
__declspec(dllexport) DWORD WINAPI GetPluginCount(void){return plugin?1:0;}
__declspec(dllexport) const char* WINAPI GetPluginNameAt(DWORD index){return plugin&&index==0?pluginName:NULL;}
__declspec(dllexport) DWORD WINAPI GetHostVersion(void){return 0x00010002u;}
BOOL WINAPI DllMain(HINSTANCE instance,DWORD reason,LPVOID reserved){
    (void)reserved;
    if(reason==DLL_PROCESS_ATTACH){DWORD n;self=instance;DisableThreadLibraryCalls(instance);
        n=GetModuleFileNameW(self,directory,MAX_PATH);if(!n||n>=MAX_PATH)return FALSE;
        while(n&&directory[n-1]!=L'\\')--n;if(!n)return FALSE;directory[n-1]=0;
    }return TRUE;
}
