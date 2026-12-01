// Use the production hook plan and installer with real MinHook, but only
// anonymous synthetic instructions. No DFO image/process/function is loaded.
#include "../native_hooks.cpp"
#include <cstdlib>
#include <set>
namespace {
int checks;
std::string installFailure;
void Check(bool ok,const char* label) {
    ++checks;if(!ok){std::printf("FAIL hook installation: %s\n",label);std::exit(1);}
}
std::uintptr_t __fastcall AppendOracle(void* payload,const wchar_t* text,std::uint32_t color,int secondary) {
    auto* span=Field<Byte*>(payload,48);
    Field<unsigned>(span,0)=0;Field<unsigned>(span,4)=static_cast<unsigned>(std::wcslen(text));
    Field<std::uint32_t>(span,8)=color;Field<int>(span,12)=secondary;
    Field<Byte*>(payload,48)=span+28;
    return 0xfedcba9876543210ULL;
}
}
void Tooltip90Log(const char* event,const char* detail) {
    if(std::strcmp(event,"install_failed")==0)installFailure=detail;
}
int main() {
    std::setvbuf(stdout,nullptr,_IONBF,0);
    const auto hooks=TooltipHookPlan();
    Check(hooks.size()==97,"complete production plan retains the original 97 hooks");
    std::set<std::uint32_t> targets,guardTargets;
    for(const auto& guard:Guards)Check(guardTargets.insert(guard.rva).second,"byte guard targets are unique");
    unsigned appendTargets=0;
    for(const auto& hook:hooks) {
        Check(targets.insert(hook.rva).second,"production hook target must be registered once");
        Check(guardTargets.count(hook.rva)==1,"every installed hook has a current byte guard");
        if(hook.rva==0x5a40450) {
            ++appendTargets;
            Check(hook.replacement==reinterpret_cast<void*>(&Append)&&hook.original==reinterpret_cast<void**>(&append),
                  "numeric tint shares the existing Append detour and trampoline");
        }
    }
    Check(appendTargets==1,"one shared rich-text Append registration");
    std::puts("hook installation: production plan and guards checked");
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,UnpackedImageSize,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"anonymous synthetic address space");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,
          "synthetic native theme colors consumed by the real Append wrapper");
    const auto commitCodePage=[&](std::uint32_t rva) {
        Check(VirtualAlloc(allocation+(rva&~0xfffU),0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE)!=nullptr,
              "synthetic code page");
    };
    std::vector<std::array<Byte,32>> originals;
    for(const auto& hook:hooks) {
        commitCodePage(hook.rva);
        std::array<Byte,32> code{};code.fill(0x90);
        if(hook.rva==0x5a40450) {
            code[0]=0x48;code[1]=0xb8;
            const auto oracle=reinterpret_cast<std::uintptr_t>(&AppendOracle);
            std::memcpy(code.data()+2,&oracle,8);code[10]=0xff;code[11]=0xe0;
        } else if(hook.rva==0x576fc20) {
            code.fill(0xcc);
            const Byte getter[]={0x48,0x8b,0x81,0xfc,0,0,0,0xc3};
            const Byte neighbour[]={0x0f,0xb7,0x81,0xef,0,0,0,0xc3};
            std::memcpy(code.data(),getter,sizeof(getter));
            std::memcpy(code.data()+16,neighbour,sizeof(neighbour));
        } else {code[0]=0xb8;code[1]=42;code[2]=code[3]=code[4]=0;code[5]=0xc3;}
        std::memcpy(allocation+hook.rva,code.data(),code.size());originals.push_back(code);
    }
    // Reproduce revision13's actual failure, including cleanup of all earlier
    // created hooks. This is the real MH_ERROR_ALREADY_CREATED, not a mock.
    auto duplicate=hooks;
    const auto appendHook=*std::find_if(hooks.begin(),hooks.end(),[](const Hook& hook){return hook.rva==0x5a40450;});
    duplicate.push_back(appendHook);
    Check(!InstallHookPlan(duplicate)&&installFailure.find("rva=05a40450 status=MH_ERROR_ALREADY_CREATED")!=std::string::npos,
          "duplicate Append registration reproduces the observed installation failure");
    std::puts("hook installation: duplicate failure reproduced");
    for(std::size_t i=0;i<hooks.size();++i) {
        Check(std::memcmp(allocation+hooks[i].rva,originals[i].data(),32)==0,"failed plan leaves target bytes intact");
        Check(MH_RemoveHook(allocation+hooks[i].rva)==MH_ERROR_NOT_CREATED,"failed plan removes previously created hooks");
    }
    Check(InstallHookPlan(hooks),"actual complete production plan creates, queues and enables successfully");
    std::puts("hook installation: complete production plan enabled");
    for(const auto& hook:hooks) {
        Check(allocation[hook.rva]==0xe9,"each synthetic target receives the enabled detour");
        if(hook.rva==0x576fc20) {
            std::array<Byte,300> record{};Field<std::uint64_t>(record.data(),252)=0x123456789abcdef0ULL;
            auto getter=reinterpret_cast<custom_growth::AggregateExperience>(allocation+hook.rva);
            Check(getter(record.data())==0x123456789abcdef0ULL,"8-byte getter's relocated trampoline retains its actual RCX/u64 ABI");
            Field<std::uint16_t>(record.data(),239)=custom_growth::Options.front().id;
            Check(getter(record.data())==0,"the installed detour excludes only managed per-option experience");
            const auto index=static_cast<std::size_t>(&hook-hooks.data());
            Check(std::memcmp(allocation+hook.rva+16,originals[index].data()+16,16)==0,
                  "short getter detour leaves the adjacent ID accessor untouched");
        } else if(hook.rva!=0x5a40450)
            Check(reinterpret_cast<int(*)()>(*hook.original)()==42,"real trampoline preserves synthetic original");
    }
    std::puts("hook installation: original trampolines checked");
    // Real CALL instructions end at the four numeric return addresses. They
    // enter the installed Append detour, including its actual _ReturnAddress.
    const std::array<std::uint32_t,5> callers{0x30b5fd0,0x30b63f1,0x30b6828,0x30b6c67,0x30bbbbb};
    std::array<Byte,2600> owner{};
    ContextScope scope(owner.data());context.equipment=true;context.section=Section::Attributes;
    AttributeColorScope colors(tooltip90::White);
    using Invoke=std::uintptr_t(__fastcall*)(void*,const wchar_t*,std::uint32_t,int);
    for(const auto caller:callers) {
        commitCodePage(caller-9);commitCodePage(caller+4);
        // sub rsp,28; call Append; add rsp,28; ret (Windows x64 ABI).
        Byte code[]{0x48,0x83,0xec,0x28,0xe8,0,0,0,0,0x48,0x83,0xc4,0x28,0xc3};
        const auto displacement=static_cast<std::int32_t>(0x5a40450)-static_cast<std::int32_t>(caller);
        std::memcpy(code+5,&displacement,4);std::memcpy(allocation+caller-9,code,sizeof(code));
        FlushInstructionCache(GetCurrentProcess(),allocation+caller-9,sizeof(code));
        std::array<Byte,64> payload{};std::array<Byte,28> span{};Field<Byte*>(payload.data(),48)=span.data();
        const auto result=reinterpret_cast<Invoke>(allocation+caller-9)(payload.data(),L"synthetic attribute",0xff5b5b5b,0x12345678);
        Check(result==0xfedcba9876543210ULL&&Field<int>(span.data(),12)==0x12345678,
              "installed shared detour preserves original append and full return");
        Check(Field<std::uint32_t>(span.data(),8)==(caller==callers.back()?0xff5b5b5b:tooltip90::White),
              "real numeric callers brighten while other profession caller retains gray");
    }
    Check(MH_DisableHook(MH_ALL_HOOKS)==MH_OK,"synthetic teardown disables all hooks");
    for(std::size_t i=0;i<hooks.size();++i) {
        Check(MH_RemoveHook(allocation+hooks[i].rva)==MH_OK,"synthetic teardown removes each hook");
        Check(std::memcmp(allocation+hooks[i].rva,originals[i].data(),32)==0,"synthetic teardown restores original bytes");
    }
    Check(MH_Uninitialize()==MH_OK,"synthetic MinHook cleanup");
    VirtualFree(allocation,0,MEM_RELEASE);
    std::printf("hook installation fixture: %d checks passed; 97 production hooks, actual duplicate failure and numeric CALL/Append path; no DFO execution\n",checks);
}
