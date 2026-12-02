#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <winnt.h>
#include <stdio.h>
#include <string.h>
#include <stdexcept>
#include "../client-host/src/host-config.h"

// Forwards DirectInput8Create through unmodified DNFLua, optionally starts the
// explicit mod host outside loader lock, and preserves exception dispatch.
static HMODULE selfModule;
static INIT_ONCE forwardOnce=INIT_ONCE_STATIC_INIT;
using DirectInputFn=HRESULT(WINAPI*)(HINSTANCE,DWORD,const void*,LPVOID*,void*);
static DirectInputFn realDirectInput;
static BOOL CALLBACK prepareForward(PINIT_ONCE,void*,void**) {
    wchar_t dir[MAX_PATH],path[MAX_PATH];HostConfig config;
    DWORD n=GetModuleFileNameW(selfModule,dir,MAX_PATH);
    if(!n||n>=MAX_PATH)return TRUE;
    while(n&&dir[n-1]!=L'\\')--n;if(!n)return TRUE;dir[n-1]=0;
    if(swprintf_s(path,MAX_PATH,L"%s\\DNFLua.dll",dir)<0)return TRUE;
    HMODULE lua=LoadLibraryExW(path,nullptr,LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|LOAD_LIBRARY_SEARCH_SYSTEM32);
    if(lua)realDirectInput=(DirectInputFn)GetProcAddress(lua,"DirectInput8Create");
    if(!realDirectInput || !hc_read(dir,&config) || !config.hostEnabled)return TRUE;
    if(swprintf_s(path,MAX_PATH,L"%s\\ChineseLocalization.dll",dir)<0)return TRUE;
    HMODULE host=LoadLibraryExW(path,nullptr,LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|LOAD_LIBRARY_SEARCH_SYSTEM32);
    if(host){using Start=DWORD(WINAPI*)(void);auto start=(Start)GetProcAddress(host,"StartLocalization");if(start)start();}
    return TRUE;
}
extern "C" __declspec(dllexport) HRESULT WINAPI DirectInput8Create(HINSTANCE instance,DWORD version,const void* iid,LPVOID* output,void* outer) {
    DWORD priorError=GetLastError();InitOnceExecuteOnce(&forwardOnce,prepareForward,nullptr,nullptr);SetLastError(priorError);
    return realDirectInput?realDirectInput(instance,version,iid,output,outer):HRESULT_FROM_WIN32(ERROR_PROC_NOT_FOUND);
}
static wchar_t logPath[MAX_PATH];
static PVOID handler;
static volatile LONG busy, headerBusy, nativeRecords, cppRecords;
static constexpr LONG nativeRecordLimit=256, cppRecordLimit=32;
static bool synthetic;
static DWORD64 imageBase;

struct Buffer {
    char bytes[48000]; DWORD size;
    void str(const char* s) { while (*s && size+1<sizeof(bytes)) bytes[size++]=*s++; }
    void hex(ULONG64 v) {
        const char digits[]="0123456789abcdef"; char out[16]; int n=0;
        do { out[n++]=digits[v&15]; v>>=4; } while(v && n<16);
        str("\"0x"); while(n && size+1<sizeof(bytes)) bytes[size++]=out[--n]; str("\"");
    }
    void key(const char* name, ULONG64 value) { str(",\"");str(name);str("\":");hex(value); }
};
static bool same(const wchar_t* a,const wchar_t* b) {
    for(;;a++,b++) { wchar_t x=*a,y=*b; if(x>=L'A'&&x<=L'Z')x+=32;if(y>=L'A'&&y<=L'Z')y+=32; if(x!=y)return false;if(!x)return true; }
}
static void copyText(wchar_t* out,const wchar_t* in) { DWORD n=0;while(in[n]&&n<MAX_PATH-1){out[n]=in[n];n++;}out[n]=0; }
static bool readSafe(ULONG64 address,void* out,SIZE_T size) {
    if(address<65536 || size>512)return false;
    MEMORY_BASIC_INFORMATION m;
    if(!VirtualQuery((void*)address,&m,sizeof(m)) || m.State!=MEM_COMMIT || (m.Protect&(PAGE_GUARD|PAGE_NOACCESS)))return false;
    if(address+size<address || address+size>(ULONG64)m.BaseAddress+m.RegionSize)return false;
    __try { const volatile BYTE* src=(const volatile BYTE*)address; BYTE* dst=(BYTE*)out;for(SIZE_T i=0;i<size;i++)dst[i]=src[i];return true; }
    __except(EXCEPTION_EXECUTE_HANDLER) { return false; }
}
static void writeRecord(Buffer* b, bool flush = false) {
    HANDLE f=CreateFileW(logPath,FILE_APPEND_DATA|FILE_READ_ATTRIBUTES,FILE_SHARE_READ|FILE_SHARE_WRITE,nullptr,OPEN_ALWAYS,FILE_ATTRIBUTE_NORMAL,nullptr);
    if(f==INVALID_HANDLE_VALUE)return;
    DWORD written=0;
    b->str("}\r\n");
    WriteFile(f,b->bytes,b->size,&written,nullptr);
    if(flush)FlushFileBuffers(f);
    CloseHandle(f);
}
static void stamp(Buffer* b) {
    SYSTEMTIME t; GetSystemTime(&t);
    char utc[32]; sprintf_s(utc,sizeof(utc),"%04u-%02u-%02uT%02u:%02u:%02u.%03uZ",t.wYear,t.wMonth,t.wDay,t.wHour,t.wMinute,t.wSecond,t.wMilliseconds);
    b->str(",\"utc\":\""); b->str(utc); b->str("\",\"schema_version\":1");
}
static void moduleName(Buffer* b, ULONG64 address) {
    MEMORY_BASIC_INFORMATION m;
    if(!VirtualQuery((void*)address,&m,sizeof(m)) || m.Type!=MEM_IMAGE) return;
    wchar_t path[MAX_PATH]; char utf8[3*MAX_PATH];
    DWORD n=GetModuleFileNameW((HMODULE)m.AllocationBase,path,MAX_PATH);
    if(!n || n>=MAX_PATH) return;
    int count=WideCharToMultiByte(CP_UTF8,0,path,n,utf8,sizeof(utf8),nullptr,nullptr);
    if(count<=0) return;
    b->key("module_base",(ULONG64)m.AllocationBase); b->str(",\"module\":\"");
    for(int i=0;i<count;i++){ char c=utf8[i]; if(c=='\\' || c=='\"')b->str("\\"); char one[]={c,0}; b->str(one); }
    b->str("\"");
}
static void header(const char* kind) {
    if(InterlockedCompareExchange(&headerBusy,1,0))return;
    static Buffer b; b.size=0;
    b.str("{\"kind\":\"");b.str(kind);b.str("\",\"synthetic\":");b.str(synthetic?"true":"false");b.key("pid",GetCurrentProcessId());b.key("exe_base",imageBase);stamp(&b);moduleName(&b,imageBase);writeRecord(&b);
    InterlockedExchange(&headerBusy,0);
}
static void preview(Buffer* b,ULONG64 address,int* budget) {
    // ASCII hex of at most 96 UTF-16 cells. No full memory or player-state dump.
    if(*budget<=0)return;
    WORD text[96];if(!readSafe(address,text,sizeof(text)))return;
    bool useful=false;DWORD n=0;for(;n<96 && text[n];n++){if(text[n]=='%')useful=true;if(text[n]<32 && text[n]!='\n' && text[n]!='\r' && text[n]!='\t')return;}
    if(!useful || n==96)return;
    --*budget;
    b->str(",\"utf16_format\":[");for(DWORD i=0;i<n;i++){if(i)b->str(",");b->hex(text[i]);}b->str("]");
}
static constexpr DWORD cppExceptionCode=0xe06d7363;
static bool asciiAt(ULONG64 address,char* out,SIZE_T capacity) {
    for(SIZE_T i=0;i<capacity;i++) {
        BYTE c;
        if(!readSafe(address+i,&c,1))return false;
        if(!c){out[i]=0;return true;}
        if(c<32 || c>126)return false;
        out[i]=(char)c;
    }
    return false;
}
static void quotedAscii(Buffer* b,const char* value) {
    b->str("\"");
    for(;*value;value++){if(*value=='\\' || *value=='\"')b->str("\\");char one[]={*value,0};b->str(one);}
    b->str("\"");
}
static void cppDetails(Buffer* b,const EXCEPTION_RECORD* e) {
    b->str(",\"exception_parameters\":[");
    for(DWORD i=0;i<e->NumberParameters && i<EXCEPTION_MAXIMUM_PARAMETERS;i++){if(i)b->str(",");b->hex(e->ExceptionInformation[i]);}
    b->str("]");
    if(e->NumberParameters<4 || !e->ExceptionInformation[2] || !e->ExceptionInformation[3])return;
    // MSVC x64 EH metadata uses image-relative RVAs (ehdata.h/ehdata_forceinclude.h).
    // Inspect bounded data only; never invoke a damaged object's virtual what().
    const ULONG64 base=e->ExceptionInformation[3],object=e->ExceptionInformation[1];
    DWORD info[4],count,typeRva,type[7];
    if(!readSafe(e->ExceptionInformation[2],info,sizeof(info)) || !info[3])return;
    const ULONG64 array=base+info[3];
    if(!readSafe(array,&count,4) || !count || count>128 || !readSafe(array+4,&typeRva,4)
        || !readSafe(base+typeRva,type,sizeof(type)))return;
    char name[192];
    if(!asciiAt(base+type[1]+16,name,sizeof(name)))return;
    b->str(",\"cpp_type\":");quotedAscii(b,name);
    // std::exception's MSVC x64 data has its message pointer after the vptr.
    // Restrict this preview to standard exception types; other objects remain opaque.
    if(strstr(name,"@std@@") && (strstr(name,"exception") || strstr(name,"error") || strstr(name,"bad_") || strstr(name,"out_of_range"))) {
        ULONG64 message;char text[256];
        if(readSafe(object+8,&message,8) && asciiAt(message,text,sizeof(text))) {
            b->str(",\"cpp_message\":");quotedAscii(b,text);
        }
    }
}
static LONG CALLBACK recordFault(EXCEPTION_POINTERS* p) {
    if(!p || !p->ExceptionRecord || !p->ContextRecord || (p->ExceptionRecord->ExceptionCode!=EXCEPTION_ACCESS_VIOLATION && p->ExceptionRecord->ExceptionCode!=EXCEPTION_ILLEGAL_INSTRUCTION && p->ExceptionRecord->ExceptionCode!=EXCEPTION_INT_DIVIDE_BY_ZERO && p->ExceptionRecord->ExceptionCode!=cppExceptionCode))return EXCEPTION_CONTINUE_SEARCH;
    if(InterlockedCompareExchange(&busy,1,0))return EXCEPTION_CONTINUE_SEARCH;
    const bool cpp=p->ExceptionRecord->ExceptionCode==cppExceptionCode;
    volatile LONG* count=cpp?&cppRecords:&nativeRecords;
    const LONG limit=cpp?cppRecordLimit:nativeRecordLimit;
    if(*count>=limit){
        if(*count==limit){
            InterlockedIncrement(count);
            header(cpp?"cpp_capture_limit_reached":"native_capture_limit_reached");
        }
        InterlockedExchange(&busy,0);
        return EXCEPTION_CONTINUE_SEARCH;
    }
    InterlockedIncrement(count);
    // The faulting thread may have only a small reserved stack. The existing
    // busy guard owns these scratch buffers; do not reserve 96 KiB on that stack.
    static Buffer b; b.size=0;
    b.str("{\"kind\":\"");b.str(p->ExceptionRecord->ExceptionCode==EXCEPTION_ACCESS_VIOLATION?"access_violation":p->ExceptionRecord->ExceptionCode==cppExceptionCode?"cpp_exception":"native_exception");b.str("\",\"synthetic\":");b.str(synthetic?"true":"false");
    stamp(&b); moduleName(&b,(ULONG64)p->ExceptionRecord->ExceptionAddress); FILETIME time;GetSystemTimeAsFileTime(&time);b.key("utc_filetime",((ULONG64)time.dwHighDateTime<<32)|time.dwLowDateTime);
    b.key("pid",GetCurrentProcessId());b.key("tid",GetCurrentThreadId());b.key("exe_base",imageBase);b.key("code",p->ExceptionRecord->ExceptionCode);b.key("address",(ULONG64)p->ExceptionRecord->ExceptionAddress);
    if(p->ExceptionRecord->ExceptionCode==EXCEPTION_ACCESS_VIOLATION && p->ExceptionRecord->NumberParameters>=2){b.key("access",p->ExceptionRecord->ExceptionInformation[0]);b.key("fault_address",p->ExceptionRecord->ExceptionInformation[1]);}
    if(p->ExceptionRecord->ExceptionCode==cppExceptionCode)cppDetails(&b,p->ExceptionRecord);
    CONTEXT c=*p->ContextRecord;
    const ULONG64 regs[]={c.Rax,c.Rcx,c.Rdx,c.Rbx,c.Rsp,c.Rbp,c.Rsi,c.Rdi,c.R8,c.R9,c.R10,c.R11,c.R12,c.R13,c.R14,c.R15,c.Rip};
    const char* names[]={"rax","rcx","rdx","rbx","rsp","rbp","rsi","rdi","r8","r9","r10","r11","r12","r13","r14","r15","rip"};
    b.str(",\"registers\":{");for(int i=0;i<17;i++){if(i)b.str(",");b.str("\"");b.str(names[i]);b.str("\":");b.hex(regs[i]);}b.str("}");
    MEMORY_BASIC_INFORMATION m;if(VirtualQuery((void*)c.Rip,&m,sizeof(m)))b.key("fault_allocation_base",(ULONG64)m.AllocationBase);
    b.str(",\"stack_words\":[");bool first=true;int budget=12;
    for(DWORD i=0;i<64;i++){ULONG64 value;if(!readSafe(c.Rsp+8*i,&value,8))break;if(!first)b.str(",");first=false;b.str("{\"offset\":");b.hex(8*i);b.key("value",value);preview(&b,value,&budget);b.str("}");}b.str("]");
    b.str(",\"register_formats\":[");first=true;
    static Buffer candidate;
    for(int i=0;i<17;i++){candidate.size=0;preview(&candidate,regs[i],&budget);if(!candidate.size)continue;if(!first)b.str(",");first=false;b.str("{\"register\":\"");b.str(names[i]);b.str("\"");candidate.bytes[candidate.size]=0;b.str(candidate.bytes);b.str("}");}b.str("]");
    b.str(",\"unwind_frames\":[");
    CONTEXT walk=c; bool frameFirst=true;
    for(int i=0;i<32 && walk.Rip;i++) {
        if(!frameFirst)b.str(","); frameFirst=false;
        b.str("{\"ip\":"); b.hex(walk.Rip); moduleName(&b,walk.Rip); b.str("}");
        ULONG64 priorIp=walk.Rip, priorSp=walk.Rsp; bool valid=true;
        __try {
            DWORD64 base=0; auto entry=RtlLookupFunctionEntry(walk.Rip,&base,nullptr);
            if(entry) { PVOID handlerData=nullptr; DWORD64 establisher=0; RtlVirtualUnwind(UNW_FLAG_NHANDLER,base,walk.Rip,entry,&walk,&handlerData,&establisher,nullptr); }
            else { ULONG64 ret=0; if(!readSafe(walk.Rsp,&ret,8))valid=false; else {walk.Rip=ret; walk.Rsp+=8;} }
        } __except(EXCEPTION_EXECUTE_HANDLER) { valid=false; }
        if(!valid || walk.Rsp<=priorSp || walk.Rip==priorIp) break;
    }
    b.str("]");
    writeRecord(&b,p->ExceptionRecord->ExceptionCode!=cppExceptionCode);InterlockedExchange(&busy,0);return EXCEPTION_CONTINUE_SEARCH;
}
static bool cppDispatchSelfTest() {
    try { throw std::out_of_range("diagnostic C++ exception"); }
    catch(const std::out_of_range&) { header("synthetic_cpp_exception_preserved");return true; }
    catch(...) { return false; }
}
static bool install(const wchar_t* path,bool test) {
    copyText(logPath,path);synthetic=test;nativeRecords=0;cppRecords=0;auto image=(BYTE*)GetModuleHandleW(nullptr);imageBase=(DWORD64)image;
    handler=AddVectoredExceptionHandler(1,recordFault);if(handler)header("logger_installed");return handler!=nullptr;
}
extern "C" __declspec(dllexport) BOOL WINAPI DiagnosticSelfTest(const wchar_t* path) {
    wchar_t host[MAX_PATH];GetModuleFileNameW(nullptr,host,MAX_PATH);const wchar_t* name=host;for(const wchar_t* p=host;*p;p++)if(*p=='\\'||*p=='/')name=p+1;
    if(!same(name,L"diagnostic-test.exe") || handler || !path)return FALSE;
    if(!install(path,true))return FALSE;
    ULONG_PTR args[]={0,1};
    __try { RaiseException(EXCEPTION_ACCESS_VIOLATION,0,2,args); }
    __except(EXCEPTION_EXECUTE_HANDLER) { header("synthetic_exception_preserved"); }
    __try { volatile int* p=(volatile int*)1; *p=123; }
    __except(EXCEPTION_EXECUTE_HANDLER) { header("synthetic_write_preserved"); }
    bool cppPreserved=cppDispatchSelfTest();
    // Test opaque metadata directly: raising a deliberately corrupt C++ EH
    // record would also feed it to the CRT's own metadata decoder.
    CONTEXT invalidContext;RtlCaptureContext(&invalidContext);
    EXCEPTION_RECORD invalidRecord{};invalidRecord.ExceptionCode=cppExceptionCode;
    invalidRecord.ExceptionAddress=(void*)invalidContext.Rip;invalidRecord.NumberParameters=4;
    invalidRecord.ExceptionInformation[0]=0x19930520;invalidRecord.ExceptionInformation[1]=1;
    invalidRecord.ExceptionInformation[2]=2;invalidRecord.ExceptionInformation[3]=3;
    EXCEPTION_POINTERS invalidPointers{&invalidRecord,&invalidContext};
    bool invalidPreserved=recordFault(&invalidPointers)==EXCEPTION_CONTINUE_SEARCH;
    header("synthetic_invalid_cpp_metadata_preserved");
    bool countsCorrect=nativeRecords==2 && cppRecords==2;
    cppRecords=cppRecordLimit;
    bool limitPreserved=recordFault(&invalidPointers)==EXCEPTION_CONTINUE_SEARCH;
    __try { RaiseException(EXCEPTION_ACCESS_VIOLATION,0,2,args); }
    __except(EXCEPTION_EXECUTE_HANDLER) { header("synthetic_native_after_cpp_limit_preserved"); }
    bool ok=cppPreserved && invalidPreserved && countsCorrect && limitPreserved &&
        nativeRecords==3 && cppRecords==cppRecordLimit+1 && busy==0;RemoveVectoredExceptionHandler(handler);handler=nullptr;return ok;
}
static bool productionPath(wchar_t* host) {
    GetModuleFileNameW(nullptr,host,MAX_PATH);
    wchar_t* name=host; for(wchar_t* p=host;*p;p++)if(*p=='\\'||*p=='/')name=p+1;
    if(!same(name,L"DFO.exe"))return false;
    *name=0; if(lstrlenW(host)+32>=MAX_PATH)return false;
    lstrcatW(host,L"日志"); CreateDirectoryW(host,nullptr);
    lstrcatW(host,L"\\客户端闪退.jsonl"); return true;
}
BOOL WINAPI DllMain(HINSTANCE h,DWORD reason,LPVOID) {
    if(reason==DLL_PROCESS_ATTACH){selfModule=h;DisableThreadLibraryCalls(h);wchar_t host[MAX_PATH];if(productionPath(host))install(host,false);}
    if(reason==DLL_PROCESS_DETACH && handler){RemoveVectoredExceptionHandler(handler);handler=nullptr;}
    return TRUE;
}



