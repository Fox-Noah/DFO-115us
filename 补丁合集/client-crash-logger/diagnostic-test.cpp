#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdio.h>
using Test=BOOL(WINAPI*)(const wchar_t*);
struct LowStackTest { Test test; const wchar_t* path; BOOL result; };
static DWORD WINAPI runLowStackTest(void* value) {
    auto args=(LowStackTest*)value;
    args->result=args->test(args->path);
    return args->result?0:4;
}
int wmain(int argc,wchar_t** argv){
    SetErrorMode(SEM_FAILCRITICALERRORS|SEM_NOGPFAULTERRORBOX|SEM_NOOPENFILEERRORBOX);
    if(argc!=3 && argc!=4)return 2;
    auto module=LoadLibraryW(argv[1]);if(!module){printf("LoadLibrary failed %lu\n",GetLastError());return 3;}
    auto test=(Test)GetProcAddress(module,"DiagnosticSelfTest");
    if(argc==4 && wcscmp(argv[3],L"--low-stack")==0) {
        if(!test)return 4;
        LowStackTest args={test,argv[2],FALSE};
        auto thread=CreateThread(nullptr,64*1024,runLowStackTest,&args,STACK_SIZE_PARAM_IS_A_RESERVATION,nullptr);
        if(!thread)return 5;
        WaitForSingleObject(thread,INFINITE);CloseHandle(thread);
        printf("64-KiB thread exception dispatch: %s\n",args.result?"PASS":"FAIL");
        FreeLibrary(module);return args.result?0:4;
    }
    bool ok=test && test(argv[2]);printf("isolated exception dispatch: %s\n",ok?"PASS":"FAIL");
    using Create=HRESULT(WINAPI*)(HINSTANCE,DWORD,const void*,LPVOID*,void*);
    auto create=(Create)GetProcAddress(module,"DirectInput8Create");void* output=nullptr;
    bool forwarded=create && create((HINSTANCE)0x123,0x456,(void*)0x789,&output,(void*)0xabc)==0x12345678 && output==(void*)0x123456789abcdef0;
    printf("five-argument forwarding: %s\n",forwarded?"PASS":"FAIL");
    wchar_t unavailable[MAX_PATH];wcscpy_s(unavailable,argv[2]);wcscat_s(unavailable,L"\\fault.jsonl");
    bool failure=test && test(unavailable);printf("unwritable log preserves dispatch: %s\n",failure?"PASS":"FAIL");
    FreeLibrary(module);return ok && forwarded && failure?0:4;
}
