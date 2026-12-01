#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "apc_balance.h"
#include "gateway.h"
#include <MinHook.h>
#include <cstdio>
#include <cstring>
#include <cwchar>

void Tooltip90Log(const char*,const char*);
namespace {
constexpr DWORD NativeBegin=0x5c79190,NativeEnd=0x5c7a728,Point=0x5c792a9;
unsigned char* allocation{};
RUNTIME_FUNCTION* registered{};
void* unusedTrampoline{};

bool Readable(const void* value,std::size_t length) {
    auto p=reinterpret_cast<std::uintptr_t>(value),end=p+length;
    if(end<p)return false;
    while(p<end) {
        MEMORY_BASIC_INFORMATION m{};
        if(!VirtualQuery(reinterpret_cast<const void*>(p),&m,sizeof(m)) ||
            m.State!=MEM_COMMIT || (m.Protect&(PAGE_NOACCESS|PAGE_GUARD)))return false;
        const auto next=reinterpret_cast<std::uintptr_t>(m.BaseAddress)+m.RegionSize;
        if(next<=p)return false;
        p=next;
    }
    return true;
}
template<std::size_t N> bool Match(std::uintptr_t image,DWORD rva,const unsigned char(&bytes)[N]) {
    const auto* p=reinterpret_cast<const unsigned char*>(image+rva);
    return Readable(p,N) && std::memcmp(p,bytes,N)==0;
}
bool Host(HMODULE exe) {
    wchar_t host[32768]{},own[32768]{};HMODULE module{};
    const auto hostLength=GetModuleFileNameW(exe,host,32768);
    if(!hostLength || hostLength>=32768 ||
       !GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS|GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                           reinterpret_cast<LPCWSTR>(&InstallApcBalance),&module))return false;
    const auto ownLength=GetModuleFileNameW(module,own,32768);
    if(!ownLength || ownLength>=32768)return false;
    auto* h=wcsrchr(host,L'\\');auto* o=wcsrchr(own,L'\\');
    if(!h||!o||_wcsicmp(h+1,L"DFO.exe"))return false;
    *h=*o=0;return _wcsicmp(host,own)==0;
}
const IMAGE_NT_HEADERS64* Headers(std::uintptr_t image) {
    const auto* dos=reinterpret_cast<const IMAGE_DOS_HEADER*>(image);
    if(!Readable(dos,sizeof(*dos)) || dos->e_magic!=IMAGE_DOS_SIGNATURE || dos->e_lfanew<=0 || dos->e_lfanew>0x100000)return nullptr;
    const auto* pe=reinterpret_cast<const IMAGE_NT_HEADERS64*>(image+dos->e_lfanew);
    if(!Readable(pe,sizeof(*pe)) || pe->Signature!=IMAGE_NT_SIGNATURE ||
       pe->FileHeader.Machine!=IMAGE_FILE_MACHINE_AMD64 || pe->OptionalHeader.Magic!=IMAGE_NT_OPTIONAL_HDR64_MAGIC)return nullptr;
    return pe;
}
const RUNTIME_FUNCTION* OriginalUnwind(std::uintptr_t image,const IMAGE_NT_HEADERS64* pe) {
    const auto& dir=pe->OptionalHeader.DataDirectory[IMAGE_DIRECTORY_ENTRY_EXCEPTION];
    if(dir.VirtualAddress>=pe->OptionalHeader.SizeOfImage || dir.Size>pe->OptionalHeader.SizeOfImage-dir.VirtualAddress)return nullptr;
    const auto* first=reinterpret_cast<const RUNTIME_FUNCTION*>(image+dir.VirtualAddress);
    if(!Readable(first,dir.Size))return nullptr;
    std::size_t lo=0,hi=dir.Size/sizeof(RUNTIME_FUNCTION);
    while(lo<hi) {
        const auto mid=(lo+hi)/2;
        if(first[mid].BeginAddress<NativeBegin)lo=mid+1;else hi=mid;
    }
    if(lo>=dir.Size/sizeof(RUNTIME_FUNCTION) || first[lo].BeginAddress!=NativeBegin || first[lo].EndAddress!=NativeEnd)return nullptr;
    if(first[lo].UnwindData>=pe->OptionalHeader.SizeOfImage-4)return nullptr;
    const auto* info=reinterpret_cast<const unsigned char*>(image+first[lo].UnwindData);
    if(!Readable(info,4) || (info[0]&7)!=1)return nullptr;
    return first+lo;
}
unsigned char* AllocateNear(std::uintptr_t image,DWORD imageSize) {
    // Stay above the image, inside both the 32-bit unwind RVA domain and
    // MinHook's relative branch range. Never replace an existing mapping.
    auto p=(image+imageSize+0xffff)&~std::uintptr_t(0xffff);
    const auto end=image+0x70000000;
    while(p<end) {
        MEMORY_BASIC_INFORMATION m{};
        if(!VirtualQuery(reinterpret_cast<const void*>(p),&m,sizeof(m)))break;
        if(m.State==MEM_FREE && m.RegionSize>=0x2000) {
            if(auto* result=static_cast<unsigned char*>(VirtualAlloc(reinterpret_cast<void*>(p),0x2000,
                 MEM_RESERVE|MEM_COMMIT,PAGE_READWRITE)))return result;
        }
        const auto next=reinterpret_cast<std::uintptr_t>(m.BaseAddress)+m.RegionSize;
        if(next<=p)break;p=(next+0xffff)&~std::uintptr_t(0xffff);
    }
    return nullptr;
}
bool Fail(const char* reason,void* target=nullptr,bool hookCreated=false) {
    if(hookCreated)MH_RemoveHook(target);
    if(registered){RtlDeleteFunctionTable(registered);registered=nullptr;}
    if(allocation){VirtualFree(allocation,0,MEM_RELEASE);allocation=nullptr;}
    Tooltip90Log("apc_balance_install",reason);return false;
}
} // namespace

bool InstallApcBalance(HMODULE executable) {
    if(registered)return true;
    const auto image=reinterpret_cast<std::uintptr_t>(executable);
    const auto* pe=Headers(image);
    if(!pe || pe->OptionalHeader.SizeOfImage<0x75580c2 || !Host(executable))return Fail("failed: host identity");
    constexpr unsigned char entry[]{0x48,0x89,0x5c,0x24,0x10,0x48,0x89,0x74,0x24,0x18,0x55,0x57,0x41,0x54,0x41,0x56,0x41,0x57};
    constexpr unsigned char point[]{0x48,0x8b,0x07,0x48,0x8b,0xcf,0xff,0x90,0x98,0x00,0x00,0x00};
    constexpr unsigned char selector[]{0x8b,0xcb,0x85,0xdb,0x74,0x58,0x41,0x2b,0xcc,0x74,0x30,0x41,0x3b,0xcc,0x0f,0x85,0xa2,0x02,0x00,0x00};
    constexpr unsigned char loop[]{0xff,0xc3,0x83,0xfb,0x03,0x0f,0x8c,0x3f,0xfd,0xff,0xff};
    constexpr unsigned char chr[]{0xf3,0x0f,0x10,0x3d,0x36,0x45,0xc5,0x01};
    constexpr unsigned char hp[]{0xf3,0x0f,0x10,0x05,0x6b,0x04,0x4f,0x03};
    constexpr unsigned char getter[]{0xe9,0xb3,0x00,0x00,0x00,0x90};
    if(!Match(image,NativeBegin,entry) || !Match(image,Point,point) || !Match(image,0x5c79295,selector) || !Match(image,0x5c7954b,loop) ||
       !Match(image,0x75580ba,chr) || !Match(image,0x5cce555,hp) || !Match(image,0x7220f48,getter))return Fail("failed: APC/CHR/native-unit byte guards");
    const auto* original=OriginalUnwind(image,pe);
    if(!original)return Fail("failed: original APC unwind entry");
    allocation=AllocateNear(image,pe->OptionalHeader.SizeOfImage);
    if(!allocation)return Fail("failed: gateway allocation");
    const auto code=apc_balance::BuildGateway(image+Point+6);
    if(code.size()>0x1000)return Fail("failed: gateway size");
    std::memcpy(allocation,code.data(),code.size());
    auto* unwind=allocation+0x1040;
    unwind[0]=0x21;unwind[1]=0;unwind[2]=0;
    unwind[3]=*reinterpret_cast<const unsigned char*>(image+original->UnwindData+3);
    std::memcpy(unwind+4,original,sizeof(*original));
    registered=reinterpret_cast<RUNTIME_FUNCTION*>(allocation+0x1000);
    registered->BeginAddress=static_cast<DWORD>(reinterpret_cast<std::uintptr_t>(allocation)-image);
    registered->EndAddress=registered->BeginAddress+static_cast<DWORD>(code.size());
    registered->UnwindData=static_cast<DWORD>(reinterpret_cast<std::uintptr_t>(unwind)-image);
    if(!RtlAddFunctionTable(registered,1,image)){registered=nullptr;return Fail("failed: chained unwind registration");}
    DWORD previous{};
    if(!VirtualProtect(allocation,0x1000,PAGE_EXECUTE_READ,&previous) || !FlushInstructionCache(GetCurrentProcess(),allocation,code.size()))return Fail("failed: executable gateway protection");
    const auto initialized=MH_Initialize();
    if(initialized!=MH_OK && initialized!=MH_ERROR_ALREADY_INITIALIZED)return Fail("failed: MinHook initialization");
    auto* target=reinterpret_cast<void*>(image+Point);
    if(MH_CreateHook(target,allocation,&unusedTrampoline)!=MH_OK)return Fail("failed: APC gateway detour creation");
    if(MH_EnableHook(target)!=MH_OK)return Fail("failed: APC gateway enable",target,true);
    Tooltip90Log("apc_balance_install","ready: APC local CHR packet fixed-point units before custom growth; native player/monster HP getter retained");
    return true;
}
