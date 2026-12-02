#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <unknwn.h>
#include <atomic>
#include <cstdio>
#include <cstring>
#include <cwchar>
#include <cstdlib>
#include <cstdint>
#include <string>
#include <cmath>
#include <intrin.h>
#include "native_rule_api.h"
#include "patch-settings.h"
extern "C" {
#include "lua.h"
#include "lauxlib.h"
#include "lualib.h"
#include "MinHook.h"
}

// No client lua_State pointers are shared with this independent runtime.
static HMODULE module;
static HANDLE wakeEvent, readyEvent, workerThread;
static std::atomic<bool> stopping{false}, reloadPending{false}, legacyIndex{false};
static std::atomic<unsigned> delivered{0}, dropped{0}, generation{0};
static std::wstring root;
static SRWLOCK queueLock=SRWLOCK_INIT, logLock=SRWLOCK_INIT;
struct Event {bool success; bool legacy; bool synthetic; DWORD producer; int fileRead=-1;};
static Event queue[64]; static unsigned head=0,tail=0;
using LoadIndex=bool(__fastcall*)(const wchar_t*,const wchar_t*);
static LoadIndex originalIndex;
static void* hookTarget;
using ReadRecord=bool(__fastcall*)(void**,const wchar_t*,const wchar_t*,bool);
static ReadRecord originalRead;
static void* readTarget;
static thread_local bool observingIndex=false;
static thread_local int indexFileRead=-1;
static bool installSkillBehaviorAPI(unsigned char* image);
static void removeSkillBehaviorAPI();
static bool installSkillStateAPI(unsigned char* image);
static void removeSkillStateAPI();
static bool installSkillAttackAPI(unsigned char* image);
static void removeSkillAttackAPI();
static bool installSkillCastAPI(unsigned char* image);
static void removeSkillCastAPI();
static bool installInternalAssist(unsigned char* image);
static bool installAvatarPresetPage(unsigned char* image);
static void removeInternalAssist();
static bool invokeNativeCastChecked(void* actor,int id,bool synthetic);
static bool skillCastAvailable();
using AttackInfo=void*(__fastcall*)(void*,int);
static AttackInfo originalAttackInfo,customAttackInfo;
static void *attackInfoTarget,*defaultAttackWrapper;
static std::atomic<unsigned> attackCount{0},attackSelected{0},attackRejected{0};
using SetAttack=void(__fastcall*)(void*,void*);
static SetAttack nativeAttackSetter;
using FinishState=void(__fastcall*)(void*,int);
static FinishState nativeFinishState;
static void* nativeControlQueryEntry;
static void *stateSetTarget,*stateProcTarget,*stateTransitionTarget;
using StateRequest=void(__fastcall*)(void*,int,int,bool);
static StateRequest nativeStateRequest;
static void* nativeStateRequestDispatch;

static void logLine(const char* text) {
    if(!text)text="non-string Lua error";
    AcquireSRWLockExclusive(&logLock);
    FILE* f=nullptr;
    _wfopen_s(&f,(root+L"\\lua115\\bridge.log").c_str(),L"ab");
    if(f) {SYSTEMTIME t;GetSystemTime(&t);std::fprintf(f,"%04d-%02d-%02dT%02d:%02d:%02dZ tid=%lu %s\n",t.wYear,t.wMonth,t.wDay,t.wHour,t.wMinute,t.wSecond,GetCurrentThreadId(),text);std::fclose(f);}
    ReleaseSRWLockExclusive(&logLock);
}
#include "skill-data.h"
#include "skill-animation.h"
static void observeAttackSources(const NativeRecord* record,const std::wstring& path);
static void enqueue(Event e) {
    if(!TryAcquireSRWLockExclusive(&queueLock)){++dropped;return;}
    unsigned next=(tail+1)%64;
    if(next==head)++dropped;else{queue[tail]=e;tail=next;}
    ReleaseSRWLockExclusive(&queueLock);SetEvent(wakeEvent);
}
static bool pop(Event& e) {
    AcquireSRWLockExclusive(&queueLock);
    bool ok=head!=tail;if(ok){e=queue[head];head=(head+1)%64;}
    ReleaseSRWLockExclusive(&queueLock);return ok;
}
static bool __fastcall hookedRead(void** output,const wchar_t* prefix,const wchar_t* name,bool flag) {
    bool result=originalRead(output,prefix,name,flag);
    if(observingIndex && indexFileRead<0)indexFileRead=result?1:0;
    if(result && output && *output && resizeCells && releaseRecord){
        try{auto path=canonical(prefix,name);applySkillRecord(static_cast<NativeRecord*>(*output),path);observeAttackSources(static_cast<NativeRecord*>(*output),path);}
        catch(...){++skillRejected;logLine("skill_data=native_exception original_read_retained");}
    }
    return result;
}
static bool __fastcall hookedIndex(const wchar_t* prefix,const wchar_t* name) {
    // The verified caller passes an empty prefix and the FULL index path.
    bool quest=prefix && name && (prefix[0]==0) && (_wcsicmp(name,L"List/Quest.lst")==0 || _wcsicmp(name,L"List\\Quest.lst")==0);
    bool old=quest && legacyIndex.load();
    observingIndex=quest;indexFileRead=-1;
    bool result=originalIndex(prefix,old?L"List/Story90Quest.lst":name);
    observingIndex=false;
    if(quest)enqueue({result,old,false,GetCurrentThreadId(),indexFileRead});
    if(quest && result)probeNativeSkillRecords();
    if(quest && result)probeNativeAnimations();
    return result;
}
using NativeWideCopy = int (*)(wchar_t*,size_t,const wchar_t*);
static NativeWideCopy originalWideCopy;
static const unsigned char* peerTextCopyReturn;

static int copyPeerText(wchar_t* destination,size_t capacity,const wchar_t* source) {
    if(_ReturnAddress()!=peerTextCopyReturn || capacity!=13 || !destination)
        return originalWideCopy(destination,capacity,source);
    // This network field is read fully before the copy. Clip only its
    // local representation so the next fields retain their wire offsets.
    size_t count=0;
    while(source && count<capacity-1 && source[count])++count;
    if(count && source[count-1]>=0xd800 && source[count-1]<=0xdbff)--count;
    if(count)std::wmemcpy(destination,source,count);
    destination[count]=0;
    return 0;
}

static void installPeerTextCopy(unsigned char* image) {
    const unsigned char prologue[]={0x40,0x53,0x48,0x83,0xec,0x20,0x33,0xdb,0x48,0x85,0xc9,0x74,0x0d};
    const unsigned char call[]={0xe8,0x32,0x59,0x83,0x00,0x4c,0x8b,0xc0,0x49,0x8b,0xd6,0x48,0x8b,0xce,0xe8,0xa8,0xe9,0x45,0x02,0x48,0x8b,0xcd};
    auto target=image+0x8ab9d74;
    if(std::memcmp(target,prologue,sizeof(prologue)) || std::memcmp(image+0x665b3b9,call,sizeof(call))){
        logLine("peer_text_copy=guard_mismatch");return;
    }
    peerTextCopyReturn=image+0x665b3cc;
    if(MH_CreateHook(target,reinterpret_cast<void*>(&copyPeerText),reinterpret_cast<void**>(&originalWideCopy))!=MH_OK){
        logLine("peer_text_copy=create_failed");return;
    }
    if(MH_EnableHook(target)!=MH_OK){
        MH_RemoveHook(target);logLine("peer_text_copy=enable_failed");return;
    }
    logLine("peer_text_copy=installed");
}

static bool installHook() {
    auto image=reinterpret_cast<unsigned char*>(GetModuleHandleW(nullptr));
    wchar_t host[MAX_PATH];GetModuleFileNameW(nullptr,host,MAX_PATH);
    if(_wcsicmp(host,(root+L"\\DFO.exe").c_str())!=0){logLine("hook_guard=wrong_host no_client_hook");return false;}
    auto dos=reinterpret_cast<IMAGE_DOS_HEADER*>(image);
    auto pe=reinterpret_cast<IMAGE_NT_HEADERS64*>(image+dos->e_lfanew);
    if(dos->e_magic!=IMAGE_DOS_SIGNATURE || pe->Signature!=IMAGE_NT_SIGNATURE || pe->FileHeader.Machine!=IMAGE_FILE_MACHINE_AMD64 ||
       pe->FileHeader.TimeDateStamp!=0x6a969118 ||
       (pe->OptionalHeader.SizeOfImage!=0x10486000 && pe->OptionalHeader.SizeOfImage!=0x0f89f000)){logLine("hook_guard=unsupported_image");return false;}
    if(MH_Initialize()!=MH_OK){logLine("hook_install=initialization_failed");return false;}
    installPeerTextCopy(image);
    const unsigned char prologue[]={0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x74,0x24,0x10,0x57,0x48,0x83,0xec,0x20};
    const unsigned char caller[]={0x48,0x8d,0x0d,0xd4,0xe1,0xee,0x04,0xe8,0xb7,0x9a,0x46,0x01,0x48,0x8b,0xd0,0x48,0x8d,0x0d,0xe5,0x51,0x0d,0x06,0xe8,0xa8,0xb8,0xc5,0x01};
    hookTarget=image+0x767e5d0;
    if(std::memcmp(hookTarget,prologue,sizeof(prologue)) || std::memcmp(image+0x5a22d0d,caller,sizeof(caller))){logLine("hook_guard=changed_target_or_caller");hookTarget=nullptr;return false;}
    if(MH_CreateHook(hookTarget,reinterpret_cast<void*>(&hookedIndex),reinterpret_cast<void**>(&originalIndex))!=MH_OK || MH_EnableHook(hookTarget)!=MH_OK){logLine("hook_install=failed");hookTarget=nullptr;return false;}
    const unsigned char readPrologue[]={0x48,0x8b,0xc4,0x56,0x57,0x41,0x56,0x48,0x81,0xec,0x90,0,0,0};
    readTarget=image+0x7095020;
    if(std::memcmp(readTarget,readPrologue,sizeof(readPrologue)) || MH_CreateHook(readTarget,reinterpret_cast<void*>(&hookedRead),reinterpret_cast<void**>(&originalRead))!=MH_OK || MH_EnableHook(readTarget)!=MH_OK){readTarget=nullptr;logLine("index_file_observer=unavailable");}
    if(readTarget)installSkillRecordAPI(image);
    if(readTarget)installAnimationAPI(image);
    installSkillBehaviorAPI(image);
    installSkillStateAPI(image);
    installSkillAttackAPI(image);
    installSkillCastAPI(image);
    installInternalAssist(image);
    installAvatarPresetPage(image);
    logLine("hook_install=ok rva=0x767e5d0 ABI=bool(wchar_prefix,wchar_name)");return true;
}

struct SkillCallback {int job,id;bool check;int function;};
struct SkillStateRule {int job,id,state,set=LUA_NOREF,proc=LUA_NOREF,enter=LUA_NOREF;bool finish=false;};
struct SkillAttackRule {int job,id,state,index;std::wstring path;std::string characterExpected,customDataExpected,expected;bool characterObserved=false,customDataObserved=false,definitionObserved=false;};
struct SkillCastRule {int job,id,state;std::wstring path,callback;std::string expected;};
struct VM {lua_State* state=nullptr;size_t used=0;bool legacy=false,configurationClosed=false,probeSkills=false,probeAnimations=false;int callback=LUA_NOREF,mpRegenRule=LUA_NOREF;bool mpRegenFaulted=false,mpRegenObserved=false,patchDeclared=false;dnflua::PatchValues patchValues=dnflua::DefaultPatchValues();SkillConfig skills;std::vector<SkillCallback> behavior;std::vector<SkillAnimation> animations;std::vector<SkillStateRule> states;std::vector<SkillAttackRule> attacks;std::vector<SkillCastRule> casts;};
struct SkillActorContext {void* actor;int job,id;bool canAnimate,attempted=false,stateAttempted=false,stateCallback=false,attackAttempted=false;};
static thread_local SkillActorContext* skillActorContext=nullptr;
static thread_local bool inSkillCallback=false;
struct ActorContextGuard {SkillActorContext* previous;ActorContextGuard(SkillActorContext& current):previous(skillActorContext){skillActorContext=&current;}~ActorContextGuard(){skillActorContext=previous;}};
static SRWLOCK vmLock=SRWLOCK_INIT;
static VM* activeRuntimeVM=nullptr; // Used only while vmLock is held.
static std::atomic<unsigned> behaviorCount{0},behaviorDelivered{0},behaviorRejected{0};
static std::atomic<unsigned> stateCount{0},stateDelivered{0},stateRejected{0};
static std::atomic<unsigned> stateRequested{0},stateRequestRejected{0};
static std::atomic<unsigned> castCount{0},castRequested{0},castRejected{0};
static std::atomic<unsigned> attackApplied{0};
struct VMGuard {VMGuard(){AcquireSRWLockExclusive(&vmLock);}~VMGuard(){ReleaseSRWLockExclusive(&vmLock);}};
static void* allocator(void* ud,void* ptr,size_t oldSize,size_t newSize) {
    auto vm=static_cast<VM*>(ud);if(!ptr)oldSize=0;
    if(!newSize){std::free(ptr);vm->used-=oldSize;return nullptr;}
    if(vm->used-oldSize+newSize>8*1024*1024)return nullptr;
    void* result=std::realloc(ptr,newSize);if(result)vm->used=vm->used-oldSize+newSize;return result;
}
static VM* owner(lua_State* l){return static_cast<VM*>(lua_touserdata(l,lua_upvalueindex(1)));}
static int luaLog(lua_State* l){logLine(luaL_checkstring(l,1));return 0;}
static int luaOn(lua_State* l){auto vm=owner(l);if(std::strcmp(luaL_checkstring(l,1),"quest_index_loaded"))return luaL_error(l,"unknown event");luaL_checktype(l,2,LUA_TFUNCTION);if(vm->callback!=LUA_NOREF)luaL_unref(l,LUA_REGISTRYINDEX,vm->callback);lua_pushvalue(l,2);vm->callback=luaL_ref(l,LUA_REGISTRYINDEX);return 0;}
static int luaSource(lua_State* l){auto vm=owner(l);const char* p=luaL_checkstring(l,1);if(!std::strcmp(p,"115US"))vm->legacy=false;else if(!std::strcmp(p,"90CN"))vm->legacy=true;else return luaL_error(l,"quest_source accepts 115US or 90CN only");return 0;}
static int luaBuild(lua_State* l){lua_pushliteral(l,"115US-2.38.2.34-script-api-v12");return 1;}
static std::wstring pathField(lua_State* l,const char* key){lua_getfield(l,1,key);const char* text=luaL_checkstring(l,-1);auto result=asciiPath(text);lua_pop(l,1);if(result.empty())luaL_error(l,"invalid relative path: %s",key);return result;}
static std::string hashField(lua_State* l,const char* key){lua_getfield(l,1,key);size_t size;const char* text=luaL_checklstring(l,-1,&size);if(size!=64)luaL_error(l,"%s must be a SHA256 hex string",key);for(size_t i=0;i<size;++i)if(!((text[i]>='0' && text[i]<='9') || (text[i]>='a' && text[i]<='f')))luaL_error(l,"%s must be lowercase SHA256 hex",key);std::string result(text,size);lua_pop(l,1);return result;}
static double numberField(lua_State* l,int at,const char* key){lua_getfield(l,at,key);if(lua_type(l,-1)!=LUA_TNUMBER)luaL_error(l,"%s must be a number",key);double value=lua_tonumber(l,-1);lua_pop(l,1);return value;}
static int32_t editValue(lua_State* l,int at,const char* key,bool floating){double n=numberField(l,at,key);if(!std::isfinite(n))luaL_error(l,"%s must be finite",key);if(floating){float f=static_cast<float>(n);if(!std::isfinite(f))luaL_error(l,"float overflow");int32_t bits;std::memcpy(&bits,&f,4);return bits;}if(n<INT32_MIN || n>INT32_MAX || std::floor(n)!=n)luaL_error(l,"%s must be an int32",key);return static_cast<int32_t>(n);}
static int luaSkillModify(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed)return luaL_error(l,"skill rules are declared during script initialization only");
    if(vm->skills.modify.size()>=128)return luaL_error(l,"skill modify rule limit");
    vm->skills.modify.emplace_back();auto& rule=vm->skills.modify.back();rule.path=pathField(l,"path");rule.expected=hashField(l,"expected_sha256");
    if(!skillPath(rule.path))return luaL_error(l,"modify supports exact skill/*.skl paths");
    for(size_t i=0;i+1<vm->skills.modify.size();++i)if(vm->skills.modify[i].path==rule.path)return luaL_error(l,"duplicate skill modification");
    lua_getfield(l,1,"edits");luaL_checktype(l,-1,LUA_TTABLE);size_t count=lua_objlen(l,-1);
    if(!count || count>4096)return luaL_error(l,"edits must contain 1..4096 cells");
    for(size_t i=1;i<=count;++i){
        lua_rawgeti(l,-1,static_cast<int>(i));luaL_checktype(l,-1,LUA_TTABLE);
        double at=numberField(l,lua_gettop(l),"at");if(at<1 || at>209715 || std::floor(at)!=at)return luaL_error(l,"at is a one-based cell number");
        for(auto& edit:rule.edits)if(edit.at==static_cast<size_t>(at)-1)return luaL_error(l,"duplicate edit cell");
        lua_getfield(l,-1,"type");const char* type=luaL_checkstring(l,-1);bool floating=!std::strcmp(type,"float");if(!floating && std::strcmp(type,"int"))return luaL_error(l,"edit type must be int or float");lua_pop(l,1);
        int32_t before=editValue(l,lua_gettop(l),"expect",floating),after=editValue(l,lua_gettop(l),"value",floating);
        rule.edits.push_back({static_cast<size_t>(at)-1,static_cast<unsigned char>(floating?2:0),before,after});lua_pop(l,1);
    }
    lua_pop(l,1);return 0;
}
static int luaSkillAppend(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed)return luaL_error(l,"skill rules are declared during script initialization only");
    if(vm->skills.append.size()>=128)return luaL_error(l,"skill append rule limit");
    vm->skills.append.emplace_back();auto& rule=vm->skills.append.back();rule.index=pathField(l,"index");rule.manifest=pathField(l,"manifest");rule.path=pathField(l,"path");
    rule.expected=hashField(l,"expected_index_sha256");rule.manifestExpected=hashField(l,"expected_manifest_sha256");
    rule.definitionExpected=hashField(l,"expected_definition_sha256");
    double id=numberField(l,1,"id");if(id<1 || id>65535 || std::floor(id)!=id)return luaL_error(l,"skill id must be 1..65535");rule.id=static_cast<int>(id);
    if(rule.index==L"skill/atpriestskill.lst" && rule.id>511)return luaL_error(l,"native female priest skill lookup supports IDs up to 511");
    if(!skillIndex(rule.index) || !skillPath(rule.path) || rule.manifest.rfind(L"clientonly/lua115/",0)!=0 || !suffix(rule.manifest,L".lst"))return luaL_error(l,"invalid skill index, definition or manifest path");
    for(size_t i=0;i+1<vm->skills.append.size();++i)if(vm->skills.append[i].index==rule.index && vm->skills.append[i].id==rule.id)return luaL_error(l,"duplicate appended skill ID");
    return 0;
}
static int luaSkillCapabilities(lua_State* l){
    lua_newtable(l);
    const char* supported[]={"load_time_numeric_edits","load_time_registration","cast_filters","cast_filters_before_native","native_use_callbacks","guarded_native_animation","native_state_callbacks","native_state_entry_callbacks","native_state_requests","borrowed_native_attack_selection","missing_native_cast_registration","native_attack_application","native_state_finish"};
    for(auto name:supported){lua_pushboolean(l,true);lua_setfield(l,-2,name);}
    for(auto name:{"live_loaded_object_reload","custom_action_callbacks"}){lua_pushboolean(l,false);lua_setfield(l,-2,name);}
    lua_pushboolean(l,loadAnimation && releaseAnimationControl && femalePriestSetAnimation);lua_setfield(l,-2,"animation_api_available");
    lua_pushboolean(l,stateSetTarget && stateProcTarget);lua_setfield(l,-2,"state_api_available");
    lua_pushboolean(l,stateTransitionTarget!=nullptr);lua_setfield(l,-2,"state_entry_api_available");
    lua_pushboolean(l,nativeStateRequest && nativeStateRequestDispatch);lua_setfield(l,-2,"state_request_api_available");
    lua_pushboolean(l,attackInfoTarget && customAttackInfo && defaultAttackWrapper);lua_setfield(l,-2,"attack_api_available");
    lua_pushboolean(l,nativeAttackSetter!=nullptr);lua_setfield(l,-2,"attack_application_api_available");
    lua_pushboolean(l,nativeFinishState && nativeControlQueryEntry);lua_setfield(l,-2,"state_finish_api_available");
    lua_pushboolean(l,skillCastAvailable());lua_setfield(l,-2,"cast_registration_api_available");return 1;
}
static int luaSkillOn(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed)return luaL_error(l,"skill callbacks are declared during initialization only");
    if(vm->behavior.size()>=128)return luaL_error(l,"skill callback limit");
    double job=numberField(l,1,"job"),id=numberField(l,1,"id");
    if(job<0 || job>255 || std::floor(job)!=job || id<1 || id>65535 || std::floor(id)!=id)return luaL_error(l,"job/id must be bounded integers");
    if(job==14 && id>511)return luaL_error(l,"native female priest skill lookup supports IDs up to 511");
    lua_getfield(l,1,"event");const char* event=luaL_checkstring(l,-1);bool check=!std::strcmp(event,"check_cast");
    if(!check && std::strcmp(event,"used"))return luaL_error(l,"skill event must be check_cast or used");lua_pop(l,1);
    for(auto& c:vm->behavior)if(c.job==job && c.id==id && c.check==check)return luaL_error(l,"duplicate skill callback");
    lua_getfield(l,1,"handler");luaL_checktype(l,-1,LUA_TFUNCTION);int callback=luaL_ref(l,LUA_REGISTRYINDEX);
    vm->behavior.push_back({static_cast<int>(job),static_cast<int>(id),check,callback});return 0;
}
static int luaSkillProbe(lua_State* l){auto vm=owner(l);if(vm->configurationClosed)return luaL_error(l,"probe is configured during initialization only");luaL_checktype(l,1,LUA_TBOOLEAN);vm->probeSkills=lua_toboolean(l,1)!=0;return 0;}
static int luaSkillAnimation(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed || vm->animations.size()>=128)return luaL_error(l,"animations require bounded initialization declarations");
    double job=numberField(l,1,"job"),id=numberField(l,1,"id");
    if(job!=14 || id<1 || id>511 || std::floor(id)!=id)return luaL_error(l,"animation currently supports verified job14 and skill id1..511");
    vm->animations.emplace_back();auto& rule=vm->animations.back();rule.job=14;rule.id=static_cast<int>(id);
    rule.path=pathField(l,"path");rule.expected=hashField(l,"expected_sha256");
    lua_getfield(l,1,"expected_frames");
    if(!lua_isnil(l,-1)){
        double frames=luaL_checknumber(l,-1);
        if(frames<1 || frames>16384 || std::floor(frames)!=frames)return luaL_error(l,"expected_frames must be an integer in 1..16384");
        rule.expectedFrames=static_cast<int>(frames);
    }
    lua_pop(l,1);
    if(rule.path.rfind(L"character/priest/",0)!=0 || !suffix(rule.path,L".ani"))return luaL_error(l,"animation must be a character/priest ANI resource");
    for(size_t i=0;i+1<vm->animations.size();++i)if(vm->animations[i].job==rule.job && vm->animations[i].id==rule.id)return luaL_error(l,"duplicate animation job/skill");
    return 0;
}
static int luaPlaySkillAnimation(lua_State* l){
    auto c=skillActorContext;
    if(!c || !c->actor || !c->canAnimate)return luaL_error(l,"play_animation requires the current native used or state callback");
    if(c->attempted)return luaL_error(l,"one animation attempt is allowed per native callback");
    c->attempted=true;bool applied=false;
    try{applied=playSkillAnimation(c->actor,c->job,c->id);}catch(...){++animationRejected;logLine("skill_animation=native_exception");}
    lua_pushboolean(l,applied);return 1;
}
static int luaAnimationProbe(lua_State* l){auto vm=owner(l);if(vm->configurationClosed)return luaL_error(l,"animation_probe is initialization only");luaL_checktype(l,1,LUA_TBOOLEAN);vm->probeAnimations=lua_toboolean(l,1)!=0;return 0;}
static void budget(lua_State* l,lua_Debug*){luaL_error(l,"script instruction budget exceeded");}
static int protectedCall(lua_State* l,int args,int results){lua_sethook(l,budget,LUA_MASKCOUNT,200000);int result=lua_pcall(l,args,results,0);lua_sethook(l,nullptr,0,0);return result;}
#include "native-rule.h"
#include "patch-rule.h"
#include "internal-assist.h"
#include "avatar-preset-page.h"
static bool dispatchSkill(int job,int id,bool check,bool nativeResult,int arg3,bool arg4,bool arg5,bool synthetic){
    VMGuard lock;auto vm=activeRuntimeVM;if(!vm)return nativeResult;
    for(auto& cb:vm->behavior){
        if(cb.job!=job || cb.id!=id || cb.check!=check)continue;
        auto l=vm->state;int top=lua_gettop(l);lua_rawgeti(l,LUA_REGISTRYINDEX,cb.function);lua_newtable(l);
        lua_pushinteger(l,job);lua_setfield(l,-2,"job");lua_pushinteger(l,id);lua_setfield(l,-2,"id");
        lua_pushstring(l,check?"check_cast":"used");lua_setfield(l,-2,"event");
        lua_pushinteger(l,GetCurrentThreadId());lua_setfield(l,-2,"producer_thread");
        lua_pushboolean(l,synthetic);lua_setfield(l,-2,"synthetic");
        lua_pushstring(l,check?"before_native_check":"after_native_use");lua_setfield(l,-2,"phase");
        // Native checkExecutableSkill callbacks may enqueue state changes. A
        // veto must precede them, so there is no native_result in this event.
        if(!check){lua_pushinteger(l,arg3);lua_setfield(l,-2,"native_arg3");lua_pushboolean(l,arg4);lua_setfield(l,-2,"native_arg4");lua_pushboolean(l,arg5);lua_setfield(l,-2,"native_arg5");}
        ++behaviorDelivered;
        if(protectedCall(l,1,check?1:0)){++behaviorRejected;logLine(lua_tostring(l,-1));lua_settop(l,top);return nativeResult;}
        bool result=nativeResult;
        if(check){
            if(lua_type(l,-1)==LUA_TBOOLEAN)result=nativeResult && lua_toboolean(l,-1)!=0;
            else if(!lua_isnil(l,-1)){++behaviorRejected;logLine("skill_callback=invalid_result native_check_retained");}
        }
        lua_settop(l,top);
        char line[220];std::snprintf(line,sizeof(line),"skill_callback=%s job=%d id=%d synthetic=%d phase=%s allow=%d producer=%lu generation=%u",check?"check_cast":"used",job,id,synthetic,check?"before_native_check":"after_native_use",result,GetCurrentThreadId(),generation.load());logLine(line);
        return result;
    }
    return nativeResult;
}
using CheckCast=bool(__fastcall*)(void*,int);
using SkillUsed=void(__fastcall*)(void*,int,int,bool,bool);
static CheckCast originalCheckCast;
static SkillUsed originalSkillUsed;
static void *checkCastTarget,*skillUsedTarget;
static int nativeActorJob(void* actor){using Job=int(__fastcall*)(void*);auto vt=*static_cast<void***>(actor);return reinterpret_cast<Job>(vt[0x12e0/8])(actor);}
static bool invokeCheckCast(void* actor,int id,bool synthetic){
    if(actor && behaviorCount.load() && !inSkillCallback){
        inSkillCallback=true;bool allow=true;
        try{allow=dispatchSkill(nativeActorJob(actor),id,true,true,0,false,false,synthetic);}catch(...){++behaviorRejected;logLine("skill_callback=exception native_check_retained");}
        inSkillCallback=false;
        if(!allow)return false; // Never enqueue an action before a script veto.
    }
    return invokeNativeCastChecked(actor,id,synthetic); // Original checker runs exactly once.
}
static bool __fastcall hookedCheckCast(void* actor,int id){return invokeCheckCast(actor,id,false);}
static void invokeSkillUsed(void* actor,int id,int arg3,bool arg4,bool arg5,bool synthetic){
    originalSkillUsed(actor,id,arg3,arg4,arg5); // Preserve all five arguments and the native consume/state path.
    if(!actor || !behaviorCount.load() || inSkillCallback)return;
    inSkillCallback=true;
    try{SkillActorContext context{actor,nativeActorJob(actor),id,true};ActorContextGuard scope(context);dispatchSkill(context.job,id,false,false,arg3,arg4,arg5,synthetic);}catch(...){++behaviorRejected;logLine("skill_callback=exception native_use_preserved");}
    inSkillCallback=false;
}
static void __fastcall hookedSkillUsed(void* actor,int id,int arg3,bool arg4,bool arg5){invokeSkillUsed(actor,id,arg3,arg4,arg5,false);}
static bool installSkillBehaviorAPI(unsigned char* image){
    const unsigned char checkBytes[]={0x48,0x89,0x74,0x24,0x10,0x57,0x48,0x83,0xec,0x30,0x48,0x8b,0x01,0x41,0xb0,0x01};
    const unsigned char useBytes[]={0x40,0x55,0x57,0x41,0x56,0x48,0x83,0xec,0x40,0x48,0x8b,0x01,0x41,0x8b,0xe8,0x48,0x89,0x5c,0x24,0x60};
    if(std::memcmp(image+0x57884c0,checkBytes,sizeof(checkBytes)) || std::memcmp(image+0x578eb00,useBytes,sizeof(useBytes))){logLine("skill_behavior_guard=changed_entry no_behavior_hooks");return false;}
    checkCastTarget=image+0x57884c0;skillUsedTarget=image+0x578eb00;
    if(MH_CreateHook(checkCastTarget,reinterpret_cast<void*>(&hookedCheckCast),reinterpret_cast<void**>(&originalCheckCast))!=MH_OK ||
       MH_CreateHook(skillUsedTarget,reinterpret_cast<void*>(&hookedSkillUsed),reinterpret_cast<void**>(&originalSkillUsed))!=MH_OK ||
       MH_QueueEnableHook(checkCastTarget)!=MH_OK || MH_QueueEnableHook(skillUsedTarget)!=MH_OK || MH_ApplyQueued()!=MH_OK){removeSkillBehaviorAPI();logLine("skill_behavior_hooks=failed");return false;}
    logLine("skill_behavior_hooks=installed check=0x57884c0 use=0x578eb00 actors=calling_thread pointers_exposed=0");return true;
}
static void removeSkillBehaviorAPI(){for(void* p:{checkCastTarget,skillUsedTarget})if(p){MH_DisableHook(p);MH_RemoveHook(p);}checkCastTarget=skillUsedTarget=nullptr;}
#include "skill-state.h"
#include "skill-attack.h"
#include "skill-cast.h"
static void function(lua_State* l,VM* vm,const char* name,lua_CFunction f){lua_pushlightuserdata(l,vm);lua_pushcclosure(l,f,1);lua_setfield(l,-2,name);}
static VM* loadVM() {
    auto vm=new VM;vm->state=lua_newstate(allocator,vm);if(!vm->state){delete vm;return nullptr;}
    auto l=vm->state;
    lua_pushcfunction(l,luaopen_base);lua_pushliteral(l,"");lua_call(l,1,0);
    lua_pushcfunction(l,luaopen_table);lua_pushliteral(l,LUA_TABLIBNAME);lua_call(l,1,0);
    lua_pushcfunction(l,luaopen_string);lua_pushliteral(l,LUA_STRLIBNAME);lua_call(l,1,0);
    lua_pushcfunction(l,luaopen_math);lua_pushliteral(l,LUA_MATHLIBNAME);lua_call(l,1,0);
    // The base library's loaders and collectgarbage are not configuration APIs.
    const char* remove[]={"dofile","loadfile","loadstring","load","collectgarbage","newproxy"};
    for(auto name:remove){lua_pushnil(l);lua_setglobal(l,name);}
    lua_newtable(l);function(l,vm,"log",luaLog);function(l,vm,"on",luaOn);function(l,vm,"quest_source",luaSource);function(l,vm,"build",luaBuild);
    lua_newtable(l);function(l,vm,"on",luaNativeOn);lua_setfield(l,-2,"native");
    lua_newtable(l);function(l,vm,"configure",luaPatchConfigure);lua_setfield(l,-2,"patch");
    lua_newtable(l);function(l,vm,"modify",luaSkillModify);function(l,vm,"append",luaSkillAppend);function(l,vm,"on",luaSkillOn);function(l,vm,"state",luaSkillState);function(l,vm,"request_state",luaRequestSkillState);function(l,vm,"finish_state",luaFinishSkillState);function(l,vm,"attack",luaSkillAttack);function(l,vm,"apply_attack",luaApplySkillAttack);function(l,vm,"cast",luaSkillCast);function(l,vm,"capabilities",luaSkillCapabilities);function(l,vm,"probe",luaSkillProbe);function(l,vm,"animation",luaSkillAnimation);function(l,vm,"play_animation",luaPlaySkillAnimation);function(l,vm,"animation_probe",luaAnimationProbe);lua_setfield(l,-2,"skill");lua_setglobal(l,"dnf");
    FILE* file=nullptr;_wfopen_s(&file,(root+L"\\lua115\\init.lua").c_str(),L"rb");
    std::string text;char bytes[4096];size_t n;
    if(file){while((n=std::fread(bytes,1,sizeof(bytes),file))!=0){text.append(bytes,n);if(text.size()>256*1024)break;}std::fclose(file);}
    int result=(!file || text.size()>256*1024)?LUA_ERRFILE:luaL_loadbuffer(l,text.data(),text.size(),"@lua115/init.lua");
    if(result==0)result=protectedCall(l,0,0);
    if(result){const char* error=lua_tostring(l,-1);logLine(error?error:"script missing or exceeds 256 KiB");lua_close(l);delete vm;return nullptr;}
    if(startupPatchesClosed.load() && !dnflua::SameStartup(vm->patchValues,startupPatchValues)){
        logLine("script_reload=startup_patch_change_requires_client_restart previous_state_retained");
        lua_close(l);delete vm;return nullptr;
    }
    vm->configurationClosed=true;
    return vm;
}
static void closeVM(VM* vm){if(vm){lua_close(vm->state);delete vm;}}
static void commitSkills(VM* vm){publishPatchValues(vm);vm->skills.generation=generation.load();std::shared_ptr<const SkillConfig> copy=std::make_shared<SkillConfig>(vm->skills);std::atomic_store(&activeSkills,copy);std::shared_ptr<const std::vector<SkillAnimation>> animations=std::make_shared<std::vector<SkillAnimation>>(vm->animations);std::atomic_store(&activeAnimations,animations);stateCount=static_cast<unsigned>(vm->states.size());attackCount=static_cast<unsigned>(vm->attacks.size());castCount=static_cast<unsigned>(vm->casts.size());skillProbeRequested=vm->probeSkills;animationProbeRequested=vm->probeAnimations;char line[260];std::snprintf(line,sizeof(line),"skill_config=committed modifications=%zu additions=%zu animations=%zu states=%zu attacks=%zu casts=%zu generation=%u",copy->modify.size(),copy->append.size(),animations->size(),vm->states.size(),vm->attacks.size(),vm->casts.size(),copy->generation);logLine(line);}
static void dispatch(VM* vm,Event e){
    ++delivered;char line[192];std::snprintf(line,sizeof(line),"event=quest_index_loaded success=%d source=%s producer=%lu synthetic=%d generation=%u file_read=%d",e.success,e.legacy?"90CN":"115US",e.producer,e.synthetic,generation.load(),e.fileRead);logLine(line);
    if(!vm || vm->callback==LUA_NOREF)return;
    auto l=vm->state;lua_rawgeti(l,LUA_REGISTRYINDEX,vm->callback);lua_newtable(l);
    lua_pushboolean(l,e.success);lua_setfield(l,-2,"success");lua_pushboolean(l,e.synthetic);lua_setfield(l,-2,"synthetic");
    lua_pushinteger(l,e.producer);lua_setfield(l,-2,"producer_thread");lua_pushliteral(l,"quest_index_loaded");lua_setfield(l,-2,"name");
    lua_pushstring(l,e.legacy?"90CN":"115US");lua_setfield(l,-2,"source");
    if(protectedCall(l,1,0)){logLine(lua_tostring(l,-1));lua_pop(l,1);}
}
static unsigned long long reloadStamp(){WIN32_FILE_ATTRIBUTE_DATA data{};if(!GetFileAttributesExW((root+L"\\lua115\\reload.request").c_str(),GetFileExInfoStandard,&data))return 0;return (static_cast<unsigned long long>(data.ftLastWriteTime.dwHighDateTime)<<32)|data.ftLastWriteTime.dwLowDateTime;}
static DWORD WINAPI worker(void*){
    logLine("worker_start independent_lua=5.1.5 api=12 native_rule_callbacks=1");
    VM* vm=loadVM();if(vm){VMGuard lock;activeRuntimeVM=vm;behaviorCount=static_cast<unsigned>(vm->behavior.size());legacyIndex=vm->legacy;++generation;commitSkills(vm);logLine("script_commit generation=1");}
    installHook();applyStartupPatches(vm);SetEvent(readyEvent);auto stamp=reloadStamp();
    while(!stopping.load()){
        WaitForSingleObject(wakeEvent,250);
        auto now=reloadStamp();bool changed=now!=stamp;stamp=now;
        if(changed || reloadPending.exchange(false)){
            VM* next=loadVM();if(next){VMGuard lock;auto old=vm;vm=next;activeRuntimeVM=vm;behaviorCount=static_cast<unsigned>(vm->behavior.size());legacyIndex=vm->legacy;++generation;commitSkills(vm);closeVM(old);logLine("script_reload=committed");}else logLine("script_reload=rejected previous_state_retained");
        }
        Event e;while(pop(e)){VMGuard lock;dispatch(vm,e);}
    }
    removeSkillCastAPI();removeSkillAttackAPI();removeSkillStateAPI();removeSkillBehaviorAPI();
    removeInternalAssist();
    removeAvatarPresetPage();
    if(readTarget){MH_DisableHook(readTarget);MH_RemoveHook(readTarget);}
    if(hookTarget){MH_DisableHook(hookTarget);MH_RemoveHook(hookTarget);MH_Uninitialize();}
    {VMGuard lock;activeRuntimeVM=nullptr;behaviorCount=0;stateCount=0;attackCount=0;castCount=0;closeVM(vm);}logLine("worker_stop");return 0;
}

extern "C" __declspec(dllexport) BOOL WINAPI RequestDNFLuaReload(){reloadPending=true;return SetEvent(wakeEvent);}
extern "C" __declspec(dllexport) BOOL WINAPI WaitDNFLuaReady(DWORD ms){return WaitForSingleObject(readyEvent,ms)==WAIT_OBJECT_0;}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaGeneration(){return generation.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaDelivered(){return delivered.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaDropped(){return dropped.load();}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaLegacySource(){return legacyIndex.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaSkillApplied(){return skillApplied.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaSkillRejected(){return skillRejected.load();}
static bool testHost(){wchar_t path[MAX_PATH];GetModuleFileNameW(nullptr,path,MAX_PATH);return _wcsicmp(path,(root+L"\\bridge-test.exe").c_str())==0;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStartupReset(){
    if(!testHost())return FALSE;
    VMGuard lock;startupPatchValues=dnflua::DefaultPatchValues();startupPatchesClosed=false;return TRUE;
}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStartupApply(void* image){
    if(!testHost()||!image)return FALSE;
    VMGuard lock;if(!activeRuntimeVM)return FALSE;
    std::vector<StartupWrite> writes;
    std::vector<StartupWrite> independentWrites;
    if(!buildStartupWrites(static_cast<unsigned char*>(image),activeRuntimeVM->patchValues,writes)||
       !startupWriteTransaction(writes,true)||
       !buildIndependentWrites(static_cast<unsigned char*>(image),activeRuntimeVM->patchValues,independentWrites)||
       !startupWriteTransaction(independentWrites,true))return FALSE;
    startupPatchValues=activeRuntimeVM->patchValues;startupPatchesClosed=true;return TRUE;
}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestCheckCast(int job,int id,BOOL nativeResult){if(!testHost())return nativeResult;return dispatchSkill(job,id,true,true,0,false,false,true) && nativeResult!=FALSE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestSkillUsed(int job,int id,int arg3,BOOL arg4,BOOL arg5){if(!testHost())return FALSE;dispatchSkill(job,id,false,false,arg3,arg4!=FALSE,arg5!=FALSE,true);return TRUE;}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaBehaviorDelivered(){return behaviorDelivered.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaBehaviorRejected(){return behaviorRejected.load();}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestBehaviorIO(CheckCast cast,SkillUsed used){if(!testHost() || !cast || !used)return FALSE;originalCheckCast=cast;originalSkillUsed=used;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestNativeCast(void* actor,int id){if(!testHost() || !originalCheckCast)return FALSE;return invokeCheckCast(actor,id,true);}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestNativeUsed(void* actor,int id,int arg3,BOOL arg4,BOOL arg5){if(!testHost() || !originalSkillUsed)return FALSE;invokeSkillUsed(actor,id,arg3,arg4!=FALSE,arg5!=FALSE,true);return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestSkillIO(ReadRecord read,ResizeCells resize,ReleaseRecord release){if(!testHost())return FALSE;originalRead=read;resizeCells=resize;releaseRecord=release;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestAnimationIO(LoadAnimation load,ReleaseAnimationControl release,SetAnimation setter,AnimationFrameCount frames){if(!testHost() || !load || !release || !setter || !frames)return FALSE;loadAnimation=load;releaseAnimationControl=release;femalePriestSetAnimation=setter;animationFrameCount=frames;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestAnimationProbe(){if(!testHost())return FALSE;animationProbeDone=false;animationProbeRequested=true;probeNativeAnimations();return TRUE;}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAnimationLoaded(){return animationLoaded.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAnimationPlayed(){return animationPlayed.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAnimationRejected(){return animationRejected.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaStateDelivered(){return stateDelivered.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaStateRejected(){return stateRejected.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaStateRequested(){return stateRequested.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaStateRequestRejected(){return stateRequestRejected.load();}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStateRequestIO(StateRequest request,void* dispatch){if(!testHost() || !request || !dispatch)return FALSE;nativeStateRequest=request;nativeStateRequestDispatch=dispatch;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStateIO(StateSet set,StateProc proc,ActorState state,CurrentAnimation animation,AnimationEnded ended){if(!testHost() || !set || !proc || !state || !animation || !ended)return FALSE;originalStateSet=set;originalStateProc=proc;actorStateQuery=state;currentAnimationQuery=animation;animationEndedQuery=ended;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestNativeStateSet(void* actor,int state,void* parameters,BOOL flag){if(!testHost() || !originalStateSet)return FALSE;invokeStateSet(actor,state,parameters,flag!=FALSE,true);return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestNativeStateProc(void* actor){if(!testHost() || !originalStateProc)return FALSE;invokeStateProc(actor,true);return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStateTransitionIO(StateTransition transition){if(!testHost() || !transition)return FALSE;originalStateTransition=transition;stateTransitionTarget=reinterpret_cast<void*>(transition);return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestNativeStateTransition(void* actor,int state,void* parameters,BOOL flag,BOOL arg5){if(!testHost() || !originalStateTransition)return FALSE;invokeStateTransition(actor,state,parameters,flag!=FALSE,arg5!=FALSE,true);return TRUE;}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAttackSelected(){return attackSelected.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAttackRejected(){return attackRejected.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaAttackApplied(){return attackApplied.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaCastRequested(){return castRequested.load();}
extern "C" __declspec(dllexport) DWORD WINAPI DNFLuaCastRejected(){return castRejected.load();}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestCastIO(CallbackLookup lookup,SkillPermit permit,void* permitEntry,void* skillDataEntry,void* checkerEntry,StateVacancy vacancy){if(!testHost() || !lookup || !permit || !permitEntry || !skillDataEntry || !checkerEntry || !vacancy)return FALSE;originalCallbackLookup=lookup;nativeSkillPermit=permit;nativePermitEntry=permitEntry;nativeSkillDataEntry=skillDataEntry;nativeCheckerEntry=checkerEntry;nativeStateVacancy=vacancy;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestStateNameVacant(void* map,int state){return testHost() && stateNameIsVacant(map,state);}
extern "C" __declspec(dllexport) NativeCallbackResult* WINAPI DNFLuaTestLookup(NativeCallbackResult* output,const wchar_t* name){if(!testHost() || !originalCallbackLookup)return nullptr;return invokeCallbackLookup(output,name,nullptr,true);}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestFinishIO(FinishState finish,void* controlQuery){if(!testHost() || !finish || !controlQuery)return FALSE;nativeFinishState=finish;nativeControlQueryEntry=controlQuery;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestAttackSetterIO(SetAttack setter){if(!testHost() || !setter)return FALSE;nativeAttackSetter=setter;return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestAttackIO(AttackInfo original,AttackInfo custom,void* wrapper){if(!testHost() || !original || !custom || !wrapper)return FALSE;originalAttackInfo=original;customAttackInfo=custom;defaultAttackWrapper=wrapper;return TRUE;}
extern "C" __declspec(dllexport) void* WINAPI DNFLuaTestNativeAttack(void* actor,int input){if(!testHost() || !originalAttackInfo)return nullptr;return invokeAttackInfo(actor,input);}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaTestSkillRead(void** output,const wchar_t* prefix,const wchar_t* name){if(!testHost() || !originalRead)return FALSE;bool ok=originalRead(output,prefix,name,false);if(ok && output && *output){auto path=canonical(prefix,name);applySkillRecord(static_cast<NativeRecord*>(*output),path,true);observeAttackSources(static_cast<NativeRecord*>(*output),path);}return ok;}
extern "C" __declspec(dllexport) BOOL WINAPI DNFLuaSyntheticEvent(){wchar_t path[MAX_PATH];GetModuleFileNameW(nullptr,path,MAX_PATH);if(_wcsicmp(path,(root+L"\\bridge-test.exe").c_str()))return FALSE;enqueue({true,legacyIndex.load(),true,GetCurrentThreadId()});return TRUE;}
extern "C" __declspec(dllexport) BOOL WINAPI StopDNFLuaBridge(){stopping=true;SetEvent(wakeEvent);return WaitForSingleObject(workerThread,5000)==WAIT_OBJECT_0;}

extern "C" __declspec(dllexport) HRESULT WINAPI DirectInput8Create(HINSTANCE instance,DWORD version,REFIID iid,LPVOID* output,LPUNKNOWN outer){
    using Create=HRESULT(WINAPI*)(HINSTANCE,DWORD,REFIID,LPVOID*,LPUNKNOWN);
    static Create create=[](){wchar_t path[MAX_PATH];GetSystemDirectoryW(path,MAX_PATH);wcscat_s(path,L"\\dinput8.dll");auto real=LoadLibraryW(path);return real?reinterpret_cast<Create>(GetProcAddress(real,"DirectInput8Create")):nullptr;}();
    return create?create(instance,version,iid,output,outer):E_FAIL;
}
BOOL WINAPI DllMain(HINSTANCE h,DWORD why,LPVOID){
    if(why==DLL_PROCESS_ATTACH){module=h;DisableThreadLibraryCalls(h);wchar_t path[MAX_PATH];GetModuleFileNameW(h,path,MAX_PATH);root=path;root.resize(root.find_last_of(L"\\/"));CreateDirectoryW((root+L"\\lua115").c_str(),nullptr);wakeEvent=CreateEventW(nullptr,FALSE,FALSE,nullptr);readyEvent=CreateEventW(nullptr,TRUE,FALSE,nullptr);workerThread=CreateThread(nullptr,0,worker,nullptr,0,nullptr);return wakeEvent && readyEvent && workerThread;}
    if(why==DLL_PROCESS_DETACH){stopping=true;if(wakeEvent)SetEvent(wakeEvent);}
    return TRUE;
}
