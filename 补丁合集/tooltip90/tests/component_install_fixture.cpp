// Actual component startup order, native guard tables and MinHook plans on
// anonymous synthetic pages. No DFO image, process or native function executes.
#include "../native_hooks.cpp"
#include "../../magic-seal/magic_seal.cpp"
#include "../client_install.h"
#include <cstdlib>
#include <new>

namespace {
int checks,sealInstalls,staminaInstalls;
std::string guardFailure;
void Check(bool ok,const char* label) {
    ++checks;if(!ok){std::printf("FAIL component installation: %s\n",label);std::exit(1);}
}
bool Seal(HMODULE exe) {
    const bool installed=magic_seal_native::InstallHooks(reinterpret_cast<std::uintptr_t>(exe));
    if(installed)++sealInstalls;
    return installed;
}
bool Tooltip(HMODULE exe) {
    image=reinterpret_cast<std::uintptr_t>(exe);
    for(const auto& g:Guards)
        Check(std::memcmp(reinterpret_cast<void*>(image+g.rva),g.bytes.data(),g.bytes.size())==0,
              "seal installation preserves every tooltip native guard");
    return InstallHookPlan(TooltipHookPlan()) && gbf_native::Install(exe) && talent_native::Install(exe);
}
bool Stamina(HMODULE) {++staminaInstalls;return true;}
const wchar_t* __fastcall Prefix(unsigned id) {
    Check(id==37105 || id==37107,"native name text id");
    return id==37105?L"Magic ":L"Powerful Magic ";
}
void* __fastcall Substring(void* source,void* output,std::size_t position,std::size_t count) {
    return ::new(output) std::wstring(static_cast<std::wstring*>(source)->substr(position,count));
}
}
void Tooltip90Log(const char* event,const char* detail) {
    if(std::strcmp(event,"magic_seal_guard_failed")==0)guardFailure=detail;
}
int main() {
    std::setvbuf(stdout,nullptr,_IONBF,0);
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,UnpackedImageSize,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"anonymous component address space");
    const auto page=[&](std::uintptr_t rva) {
        Check(VirtualAlloc(allocation+(rva&~0xfffull),0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE)!=nullptr,
              "synthetic guard/code page");
    };
    for(const auto& g:Guards) {
        page(g.rva);page(g.rva+g.bytes.size());
        std::memcpy(allocation+g.rva,g.bytes.data(),g.bytes.size());
    }
    for(const auto& g:magic_seal::Guards) {
        page(g.rva);page(g.rva+g.bytes.size());
        std::memcpy(allocation+g.rva,g.bytes.data(),g.bytes.size());
    }
    for(const auto& g:gbf_native::Guards){
        page(g.rva);page(g.rva+g.bytes.size());
        std::memcpy(allocation+g.rva,g.bytes.data(),g.bytes.size());
    }
    for(const auto& g:talent_native::Guards){
        page(g.rva);page(g.rva+sizeof(g.bytes));
        std::memcpy(allocation+g.rva,g.bytes,sizeof(g.bytes));
    }
    const std::uintptr_t gbfHooks[]={0x39f20b0,0x5edc920,0x5ec8670,0x76c8310};
    const auto hooks=TooltipHookPlan();
    Check(MH_Initialize()==MH_OK,"real MinHook initialization");
    Check(Tooltip(reinterpret_cast<HMODULE>(allocation)),"old first tooltip installation succeeds");
    Check(!Seal(reinterpret_cast<HMODULE>(allocation)),"old order reproduces rejected seal installation");
    Check(guardFailure=="rva=0723c170","observed rejection belongs to tooltip's shared GetText detour");
    Check(sealInstalls==0,"old order leaves name fix uninstalled");
    Check(MH_DisableHook(MH_ALL_HOOKS)==MH_OK,"old order detours disabled");
    for(const auto& h:hooks)Check(MH_RemoveHook(allocation+h.rva)==MH_OK,"old tooltip teardown");
    for(const auto rva:gbfHooks)Check(MH_RemoveHook(allocation+rva)==MH_OK,"old GBF teardown");
    Check(InstallClientComponents(reinterpret_cast<HMODULE>(allocation),Seal,Tooltip,Stamina),
          "production startup plan installs both guarded components");
    Check(sealInstalls==1 && staminaInstalls==1,"both seal and following component run once");
    const std::uintptr_t sealHooks[]={0x5b02170,0x51a68f0,0x2baf20};
    for(const auto rva:sealHooks)Check(allocation[rva]==0xe9,"all three seal detours remain enabled");
    for(const auto& h:hooks)Check(allocation[h.rva]==0xe9,"all 97 tooltip detours remain enabled");
    for(const auto rva:gbfHooks)Check(allocation[rva]==0xe9,"both GBF detours remain enabled");
    // Exercise the installed Slice wrapper's real return-address filter with
    // Windows x64 CALL stubs at both guarded native caller addresses.
    magic_seal_native::nativeText=Prefix;
    magic_seal_native::sliceOriginal=Substring;
    using Invoke=void*(__fastcall*)(void*,void*,std::size_t,std::size_t);
    for(const auto caller:{0x5a749a2u,0x5a74a62u,0x5a75009u}) {
        page(caller-9);page(caller+4);
        Byte code[]={0x48,0x83,0xec,0x28,0xe8,0,0,0,0,0x48,0x83,0xc4,0x28,0xc3};
        const auto displacement=static_cast<std::int32_t>(0x2baf20)-static_cast<std::int32_t>(caller);
        std::memcpy(code+5,&displacement,4);std::memcpy(allocation+caller-9,code,sizeof(code));
        FlushInstructionCache(GetCurrentProcess(),allocation+caller-9,sizeof(code));
        for(const auto& name:{std::wstring(L"마법의 본 밴드"),std::wstring(L"普通装备的完整长名称必须原样保留"),
                              std::wstring(L"Powerful Magic 精良臂铠"),std::wstring(L"Magic 精良臂铠")}) {
            auto source=name;alignas(8) Byte output[32]{};
            const bool foreignCall=caller==0x5a75009;
            const std::wstring prefix=caller==0x5a749a2?L"Powerful Magic ":L"Magic ";
            const auto position=foreignCall?1:prefix.size();
            const auto expected=foreignCall?name.substr(1):
                name.compare(0,prefix.size(),prefix)==0?name.substr(prefix.size()):name;
            auto* result=static_cast<std::wstring*>(reinterpret_cast<Invoke>(allocation+caller-9)(
                &source,output,position,std::wstring::npos));
            Check(result==reinterpret_cast<std::wstring*>(output) && *result==expected,
                  "installed wrapper preserves real name/substring ABI at actual CALL sites");
            Check(source==name,"source name unchanged");result->~basic_string();
        }
    }
    Check(MH_DisableHook(MH_ALL_HOOKS)==MH_OK,"combined detours disabled");
    for(const auto& h:hooks)Check(MH_RemoveHook(allocation+h.rva)==MH_OK,"combined tooltip teardown");
    for(const auto rva:sealHooks)Check(MH_RemoveHook(allocation+rva)==MH_OK,"combined seal teardown");
    for(const auto rva:gbfHooks)Check(MH_RemoveHook(allocation+rva)==MH_OK,"combined GBF teardown");
    Check(MH_Uninitialize()==MH_OK,"combined MinHook cleanup");
    VirtualFree(allocation,0,MEM_RELEASE);
    std::printf("component installation: %d checks; old GetText guard conflict reproduced; production order enables %zu detours; real name CALL paths passed; no DFO execution\n",checks,hooks.size()+std::size(gbfHooks)+std::size(sealHooks));
}
