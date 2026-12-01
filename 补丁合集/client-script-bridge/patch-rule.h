#pragma once
#include <TlHelp32.h>

static std::shared_ptr<const dnflua::PatchValues> activePatchValues =
    std::make_shared<const dnflua::PatchValues>(dnflua::DefaultPatchValues());
static dnflua::PatchValues startupPatchValues = dnflua::DefaultPatchValues();
static std::atomic<bool> startupPatchesClosed{false};

static int luaPatchConfigure(lua_State* l) {
    auto vm = owner(l);
    if (vm->configurationClosed || vm->patchDeclared)
        return luaL_error(l, "patch.configure is declared once during initialization");
    luaL_checktype(l, 1, LUA_TTABLE);
    lua_pushnil(l);
    while (lua_next(l, 1)) {
        if (lua_type(l, -2) != LUA_TSTRING) return luaL_error(l, "patch option key must be a string");
        const char* key = lua_tostring(l, -2);
        size_t index = 0;
        while (index < dnflua::PatchFieldCount && std::strcmp(key, dnflua::PatchFields[index].name)) ++index;
        if (index == dnflua::PatchFieldCount) return luaL_error(l, "unknown patch option: %s", key);
        double value;
        if (lua_type(l, -1) == LUA_TBOOLEAN) value = lua_toboolean(l, -1) ? 1 : 0;
        else if (lua_type(l, -1) == LUA_TNUMBER) value = lua_tonumber(l, -1);
        else return luaL_error(l, "patch option requires number/boolean: %s", key);
        vm->patchValues[index] = value;
        lua_pop(l, 1);
    }
    if (!dnflua::ValidPatchValues(vm->patchValues)) return luaL_error(l, "patch option outside range or min > max");
    vm->patchDeclared = true;
    return 0;
}

static void publishPatchValues(VM* vm) {
    std::shared_ptr<const dnflua::PatchValues> next = std::make_shared<const dnflua::PatchValues>(vm->patchValues);
    std::atomic_store(&activePatchValues, next);
}
extern "C" __declspec(dllexport) double WINAPI DNFLuaPatchNumber(const char* name, double fallback) {
    if (!name) return fallback;
    const auto values = std::atomic_load(&activePatchValues);
    for (size_t i = 0; i < dnflua::PatchFieldCount; ++i)
        if (!std::strcmp(name, dnflua::PatchFields[i].name)) return (*values)[i];
    return fallback;
}

struct StartupWrite {unsigned char* address;std::vector<unsigned char> before,after;DWORD protection{};};
static bool startupWriteTransaction(std::vector<StartupWrite>& writes, bool suspendPeers) {
    if (writes.empty()) return true;
    size_t protectedCount = 0;
    for (auto& write : writes) {
        if (!VirtualProtect(write.address, write.after.size(), PAGE_EXECUTE_READWRITE, &write.protection)) break;
        ++protectedCount;
    }
    if (protectedCount != writes.size()) {
        while (protectedCount) {auto& w = writes[--protectedCount];DWORD ignored;VirtualProtect(w.address,w.after.size(),w.protection,&ignored);}
        return false;
    }
    // Allocate/plan before suspension. No CRT locks, Lua, logging, allocation
    // or thread creation while peers are paused. Refuse a current instruction
    // inside a mutable span rather than moving its instruction pointer.
    std::array<HANDLE,2048> threads{};
    size_t count = 0;
    bool okay = true;
    if (suspendPeers) {
        HANDLE snapshot = CreateToolhelp32Snapshot(TH32CS_SNAPTHREAD,0);
        if (snapshot == INVALID_HANDLE_VALUE) okay = false;
        else {
            THREADENTRY32 entry{};entry.dwSize=sizeof(entry);
            if (!Thread32First(snapshot,&entry)) okay = false;
            else do {
                if (entry.th32OwnerProcessID != GetCurrentProcessId() || entry.th32ThreadID == GetCurrentThreadId()) continue;
                HANDLE thread = OpenThread(THREAD_SUSPEND_RESUME|THREAD_GET_CONTEXT|THREAD_QUERY_INFORMATION,FALSE,entry.th32ThreadID);
                if (!thread) {if(GetLastError()==ERROR_INVALID_PARAMETER)continue;okay=false;break;}
                if (count == threads.size() || SuspendThread(thread)==static_cast<DWORD>(-1)) {CloseHandle(thread);okay=false;break;}
                threads[count++]=thread;
                CONTEXT context{};context.ContextFlags=CONTEXT_CONTROL;
                if (!GetThreadContext(thread,&context)) {okay=false;break;}
                for (const auto& w : writes) {
                    const auto start=reinterpret_cast<uintptr_t>(w.address);
                    if(context.Rip>=start && context.Rip<start+w.after.size()) okay=false;
                }
                if(!okay)break;
            } while(Thread32Next(snapshot,&entry));
            CloseHandle(snapshot);
        }
    }
    for (const auto& w : writes)
        if (std::memcmp(w.address,w.before.data(),w.before.size())) okay=false;
    if (okay) {
        for (auto& w : writes) std::memcpy(w.address,w.after.data(),w.after.size());
        if (!FlushInstructionCache(GetCurrentProcess(),nullptr,0)) {
            for (auto& w : writes) std::memcpy(w.address,w.before.data(),w.before.size());
            FlushInstructionCache(GetCurrentProcess(),nullptr,0);
            okay=false;
        }
    }
    // Restore page protection in reverse order because sites may share pages.
    bool protectionsOkay = true;
    for(size_t i=writes.size();i;--i){auto& w=writes[i-1];DWORD ignored;if(!VirtualProtect(w.address,w.after.size(),w.protection,&ignored))protectionsOkay=false;}
    while(count){auto t=threads[--count];ResumeThread(t);CloseHandle(t);}
    if(!protectionsOkay)logLine("startup_patches=page_protection_restore_failed");
    return okay;
}

static bool buildStartupWrites(unsigned char* image, const dnflua::PatchValues& values,
                               std::vector<StartupWrite>& writes) {
    if(!dnflua::ValidPatchValues(values))return false;
    for(const auto& leaf:dnflua::PatchLeaves){
        const auto bytes=dnflua::Decode(leaf.before);
        if(std::memcmp(image+leaf.rva,bytes.data(),bytes.size()))return false;
    }
    for(const auto& site:dnflua::PatchSites){
        const auto guard=dnflua::Decode(site.guard);
        if(std::memcmp(image+site.guardRva,guard.data(),guard.size()))return false;
        auto before=dnflua::Decode(site.before), after=dnflua::PatchBytes(site,values);
        if(before!=after)writes.push_back({image+site.rva,std::move(before),std::move(after)});
    }
    return true;
}

static bool buildIndependentWrites(unsigned char* image, const dnflua::PatchValues& values,
                                   std::vector<StartupWrite>& writes) {
    if(!dnflua::ValidPatchValues(values))return false;
    for(const auto& site:dnflua::IndependentPatchSites){
        const auto guard=dnflua::Decode(site.guard);
        if(std::memcmp(image+site.guardRva,guard.data(),guard.size()))return false;
        auto before=dnflua::Decode(site.before), after=dnflua::PatchBytes(site,values);
        if(before!=after)writes.push_back({image+site.rva,std::move(before),std::move(after)});
    }
    return true;
}

static void applyStartupPatches(VM* vm) {
    startupPatchesClosed=true;
    if(!vm)return;
    auto pending=vm->patchValues;
    for(size_t i=0;i<pending.size();++i)if(dnflua::PatchFields[i].startup)pending[i]=dnflua::PatchFields[i].initial;
    std::shared_ptr<const dnflua::PatchValues> defaults=std::make_shared<const dnflua::PatchValues>(pending);
    std::atomic_store(&activePatchValues,defaults);
    wchar_t host[32768]{};GetModuleFileNameW(nullptr,host,32768);
    if(_wcsicmp(host,(root+L"\\DFO.exe").c_str()))return;
    auto image=reinterpret_cast<unsigned char*>(GetModuleHandleW(nullptr));
    auto dos=reinterpret_cast<IMAGE_DOS_HEADER*>(image);
    auto pe=reinterpret_cast<IMAGE_NT_HEADERS64*>(image+dos->e_lfanew);
    if(dos->e_magic!=IMAGE_DOS_SIGNATURE||pe->Signature!=IMAGE_NT_SIGNATURE||
       pe->FileHeader.Machine!=0x8664||pe->FileHeader.TimeDateStamp!=0x6a969118||
       pe->OptionalHeader.SizeOfImage!=0xf89f000){logLine("startup_patches=unsupported_host");return;}
    // Let DNFUI and this DLL finish their original-byte hook checks first.
    using FrontendStatus=LONG(WINAPI*)();
    auto frontend=GetModuleHandleW(L"DNFUI.dll");
    auto status=frontend?reinterpret_cast<FrontendStatus>(GetProcAddress(frontend,"Tooltip90NativeStatus")):nullptr;
    if(!status){logLine("startup_patches=missing_frontend_handshake");return;}
    for(int n=0;n<500 && status()<3;++n)Sleep(10);
    if(status()!=3){logLine("startup_patches=frontend_not_ready_or_failed");return;}
    std::vector<StartupWrite> writes;
    bool legacyOk=buildStartupWrites(image,vm->patchValues,writes)&&startupWriteTransaction(writes,true);
    std::vector<StartupWrite> independentWrites;
    bool storyOk=buildIndependentWrites(image,vm->patchValues,independentWrites)&&
        startupWriteTransaction(independentWrites,true);
    if(!legacyOk){
        // Keep published values aligned with what actually remains in memory.
        auto fallback=vm->patchValues;
        for(size_t i=0;i<fallback.size();++i)if(dnflua::PatchFields[i].startup)fallback[i]=dnflua::PatchFields[i].initial;
        if(storyOk){
            fallback[dnflua::StoryPartyLimitField]=vm->patchValues[dnflua::StoryPartyLimitField];
            fallback[dnflua::StoryPartyWhitelistField]=vm->patchValues[dnflua::StoryPartyWhitelistField];
            fallback[dnflua::StoryPartyUIWhitelistField]=vm->patchValues[dnflua::StoryPartyUIWhitelistField];
        }
        std::shared_ptr<const dnflua::PatchValues> copy=std::make_shared<const dnflua::PatchValues>(fallback);
        std::atomic_store(&activePatchValues,copy);
        logLine("startup_patches=rejected no_configuration_commit");
    }else{
        startupPatchValues=vm->patchValues;
        publishPatchValues(vm);
        char line[100]{};std::snprintf(line,sizeof(line),"startup_patches=applied changed_sites=%zu disk_exe_unchanged=1",writes.size());logLine(line);
    }
    char storyLine[200]{};std::snprintf(storyLine,sizeof(storyLine),
        "story_party_limit=%s value=%.0f story_party_whitelist=%s story_party_ui_whitelist=%s",
        storyOk?"applied":"guard_mismatch",vm->patchValues[dnflua::StoryPartyLimitField],
        storyOk?(vm->patchValues[dnflua::StoryPartyWhitelistField]?"applied":"native"):"guard_mismatch",
        storyOk?(vm->patchValues[dnflua::StoryPartyUIWhitelistField]?"applied":"native"):"guard_mismatch");logLine(storyLine);
}
