// Supply only an absent checkExecutableSkill entry in the natural job checker.
// Existing callbacks (including their false returns) remain entirely native.
using SkillPermit=bool(__fastcall*)(void*,int);
using NativeSkillCallback=bool(__fastcall*)(void*);
struct NativeCallbackResult {NativeSkillCallback function;unsigned char missing;unsigned char padding[7];};
static_assert(sizeof(NativeCallbackResult)==16,"verified native lookup result");
using CallbackLookup=NativeCallbackResult*(__fastcall*)(NativeCallbackResult*,const wchar_t*);
static CallbackLookup originalCallbackLookup;
static SkillPermit nativeSkillPermit;
using StateObject=void*(__fastcall*)(void*,int);
using StateBase=int(__fastcall*)(void*);
using StateVacancy=bool(__fastcall*)(void*,int);
static StateObject nativeStatePlugin,nativeCustomMotion;
static StateBase nativeCustomStateBase;
static StateVacancy nativeStateVacancy;
static void *callbackLookupTarget,*nativePermitEntry,*nativeSkillDataEntry,*nativeCheckerEntry,*nativeLookupCaller;
static bool skillCastAvailable(){return originalCallbackLookup && nativeSkillPermit && nativeStateVacancy && nativeStateRequest && nativeStateRequestDispatch && stateTransitionTarget;}
struct CastContext {void* actor;SkillCastRule rule;bool synthetic,attempted=false,lookupMatched=false;};
static thread_local CastContext* castContext=nullptr;
struct CastContextGuard {CastContext* previous;CastContextGuard(CastContext& c):previous(castContext){castContext=&c;}~CastContextGuard(){castContext=previous;}};
struct CallbackFlagGuard {bool previous;CallbackFlagGuard():previous(inSkillCallback){inSkillCallback=true;}~CallbackFlagGuard(){inSkillCallback=previous;}};

static int luaSkillCast(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed || vm->casts.size()>=128)return luaL_error(l,"casts require bounded initialization declarations");
    double job=numberField(l,1,"job"),id=numberField(l,1,"id"),state=numberField(l,1,"state");
    if(job!=14 || id<1 || id>511 || std::floor(id)!=id || state<257 || state>65535 || std::floor(state)!=state)return luaL_error(l,"cast requires job14, skill1..511 and an unoccupied state257..65535");
    bool declared=false;for(auto& rule:vm->states)if(rule.job==job && rule.id==id && rule.state==state){declared=true;break;}
    if(!declared)return luaL_error(l,"declare the same job/skill/state before its cast");
    SkillCastRule rule{14,static_cast<int>(id),static_cast<int>(state)};
    rule.path=pathField(l,"path");rule.expected=hashField(l,"expected_sha256");
    if(rule.path.rfind(L"skill/atpriest/",0)!=0 || !suffix(rule.path,L".skl"))return luaL_error(l,"cast supports exact skill/atpriest SKL paths");
    lua_getfield(l,1,"callback");size_t size=0;const char* name=luaL_checklstring(l,-1,&size);
    const char prefix[]="checkExecutableSkill_";
    if(size<=sizeof(prefix)-1 || size>120 || std::memcmp(name,prefix,sizeof(prefix)-1))return luaL_error(l,"cast callback must name an exact checkExecutableSkill entry");
    for(size_t i=0;i<size;++i){unsigned char c=name[i];if(!((c>='A' && c<='Z') || (c>='a' && c<='z') || (c>='0' && c<='9') || c=='_'))return luaL_error(l,"cast callback must be an ASCII identifier");rule.callback+=static_cast<wchar_t>(c);}
    lua_pop(l,1);
    for(auto& before:vm->casts)if(before.id==rule.id || before.callback==rule.callback)return luaL_error(l,"duplicate cast id or callback name");
    vm->casts.push_back(std::move(rule));return 0;
}
static bool verifiedCastActor(void* actor){
    if(!actor || !nativeSkillPermit || !nativePermitEntry || !nativeSkillDataEntry || !nativeCheckerEntry || !nativeStateRequest || !nativeStateRequestDispatch || !stateTransitionTarget || !actorStateQuery)return false;
    auto table=*static_cast<void***>(actor);
    return nativeActorJob(actor)==14 && table[0x218/8]==reinterpret_cast<void*>(actorStateQuery) && table[0x2048/8]==nativeSkillDataEntry && table[0x2198/8]==nativePermitEntry && table[0x2408/8]==nativeCheckerEntry && table[0x2920/8]==nativeStateRequestDispatch;
}
static bool castDefinitionMatches(const SkillCastRule& rule){
    if(!originalRead || !releaseRecord)return false;
    NativeRecord* record=nullptr;bool valid=false;
    try{bool found=originalRead(reinterpret_cast<void**>(&record),L"",rule.path.c_str(),false);size_t size=0;valid=found && span(record,size) && size && dataSha(record->begin,size)==rule.expected;}
    catch(...){valid=false;}
    if(record)releaseRecord(record);
    return valid;
}
static bool stateNameIsVacant(void* map,int target){
    // Read the same native RB tree queried by 140738030, without inserting an
    // empty node before the native onSetState performs its own lookup.
    if(reinterpret_cast<uintptr_t>(map)<65536)return false;
    auto words=static_cast<uintptr_t*>(map);uintptr_t headNode=words[0];size_t count=words[1];
    if(headNode<65536 || count>16384)return false;
    auto head=reinterpret_cast<unsigned char*>(headNode);
    if(!head[0x19])return false;
    auto node=*reinterpret_cast<unsigned char**>(head+8);
    for(size_t step=0;step<=count;++step){
        if(reinterpret_cast<uintptr_t>(node)<65536)return false;
        if(node[0x19])return node==head;
        int key=*reinterpret_cast<int*>(node+0x20);
        if(target==key)return *reinterpret_cast<void**>(node+0x28)==nullptr;
        node=*reinterpret_cast<unsigned char**>(node+(target<key?0:0x10));
    }
    return false; // Corrupt/cyclic tree or a declared bound mismatch.
}
static bool unoccupiedNativeState(void* actor,int target){
    if(!actor || target<257 || target>65535 || !nativeStatePlugin || !nativeCustomMotion || !nativeCustomStateBase)return false;
    auto table=*static_cast<void***>(actor);
    if(table[0x3b8/8]!=reinterpret_cast<void*>(nativeCustomMotion) || table[0xa68/8]!=reinterpret_cast<void*>(nativeCustomStateBase))return false;
    if(!stateNameIsVacant(static_cast<unsigned char*>(actor)+0x19378+14*0x10,target))return false;
    int base=nativeCustomStateBase(actor);
    if(base<0 || base>target || nativeStatePlugin(actor,target))return false;
    // Validate the owning pointer vector before using the native getter. An
    // existing object would let the later native default dispatcher replace ANI.
    auto vector=reinterpret_cast<uintptr_t*>(static_cast<unsigned char*>(actor)+0x5730);
    uintptr_t begin=vector[0],end=vector[1],capacity=vector[2];
    if(end<begin || capacity<end || capacity-begin>8*16384 || (end-begin)%8 || (capacity-begin)%8 || (begin && begin<65536))return false;
    return nativeCustomMotion(actor,target-base)==nullptr;
}
static bool __fastcall customCastCallback(void* actor){
    auto c=castContext;
    if(!c || actor!=c->actor || !c->lookupMatched || c->attempted){++castRejected;return false;}
    c->attempted=true; // A lookup/callback repetition must never spend twice.
    CallbackFlagGuard flag;
    if(!verifiedCastActor(actor) || !nativeStateVacancy || !nativeStateVacancy(actor,c->rule.state) || !castDefinitionMatches(c->rule)){++castRejected;return false;}
    // The same 59-byte wrapper used by a native check callback constructs the
    // complete 16-byte request and invokes VT+2198. It retains learning level,
    // actor disable/state, inventory and resource checks and native type7 event.
    // Never invoke onUseSkill/useSkill again from this callback.
    if(!nativeSkillPermit(actor,c->rule.id)){++castRejected;return false;}
    nativeStateRequest(actor,c->rule.state,0,false);++castRequested;
    return true; // Native permit returned true and request returned; entry is asynchronous.
}
static NativeCallbackResult* invokeCallbackLookup(NativeCallbackResult* output,const wchar_t* name,void* caller,bool synthetic){
    auto result=originalCallbackLookup(output,name); // Exact lookup once for every name/caller.
    auto c=castContext;
    if(!c || !output || result!=output || !output->missing || !name || c->attempted || c->synthetic!=synthetic || (!synthetic && caller!=nativeLookupCaller))return result;
    if(c->rule.callback!=name)return result;
    c->lookupMatched=true;output->function=&customCastCallback;output->missing=0;
    return result; // Preserve the seven untouched native padding bytes.
}
static NativeCallbackResult* __fastcall hookedCallbackLookup(NativeCallbackResult* output,const wchar_t* name){return invokeCallbackLookup(output,name,_ReturnAddress(),false);}
static bool invokeNativeCastChecked(void* actor,int id,bool synthetic){
    // Nested native calls still run their original checker; they never acquire
    // another Lua lock, substitute a callback or open another resource attempt.
    if(!actor || !castCount.load() || inSkillCallback || castContext || !originalCallbackLookup || !verifiedCastActor(actor))return originalCheckCast(actor,id);
    SkillCastRule selected;bool found=false;
    {VMGuard lock;auto vm=activeRuntimeVM;if(vm)for(auto& rule:vm->casts)if(rule.job==14 && rule.id==id){selected=rule;found=true;break;}}
    if(!found)return originalCheckCast(actor,id);
    CastContext context{actor,std::move(selected),synthetic};CastContextGuard scope(context);
    return originalCheckCast(actor,id); // Natural SKL lookup/name construction remains native.
}
static bool installSkillCastAPI(unsigned char* image){
    const unsigned char lookupBytes[]={0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8b,0xec,0x48,0x81,0xec,0x80,0,0,0};
    const unsigned char callerBytes[]={0xe8,0x90,0xe4,0xff,0xff,0x48,0x8b,0x5c,0x24,0x40,0x40,0x38,0x7c,0x24,0x28,0x75,0x0a,0x48,0x8b,0xce,0xff,0x54,0x24,0x20};
    const unsigned char permitBytes[]={0x48,0x83,0xec,0x38,0x48,0x8b,0x01,0x89,0x54,0x24,0x20,0x48,0x8d,0x54,0x24,0x20,0x66,0xc7,0x44,0x24,0x24,0x01,0x01,0xc6,0x44,0x24,0x26,0x01,0xc7,0x44,0x24,0x28,0xff,0xff,0xff,0xff,0x66,0xc7,0x44,0x24,0x2c,0,0,0xc6,0x44,0x24,0x2e,0x01,0xff,0x90,0x98,0x21,0,0,0x48,0x83,0xc4,0x38,0xc3};
    if(!checkCastTarget || !nativeStateRequest || !nativeStateRequestDispatch || !stateTransitionTarget || std::memcmp(image+0x57869b0,lookupBytes,sizeof(lookupBytes)) || std::memcmp(image+0x578851b,callerBytes,sizeof(callerBytes)) || std::memcmp(image+0x54e1140,permitBytes,sizeof(permitBytes)) ||
       !nativeBodyMatches(image,0x57869b0,0x2e4,"483885d0e31d828af7c3fdb696f5bcc292951b8345899bd689069dabee66008a") ||
       !nativeBodyMatches(image,0x5c7e350,0x1b1,"bad56870896122a9419bdf7574a81e614169bd66149dcdad10146406a42b6903") ||
       !nativeBodyMatches(image,0x5d4cb80,0x1f0a,"41eb008b497277d83fc27ef467c1aabdb3b1b53f923d4c45528c0d0c7fcdec0f") ||
       !nativeBodyMatches(image,0x5d3a230,0x3aed,"65195bcfc992fdba41ceb945cc5298cf965cb99515f85211136bf1caeea34a1b") ||
       !nativeBodyMatches(image,0x5c5c2e0,0x759f,"8fdb2578e1da958a267ca729673cf9ef4f695baf5a3ed32340dbd7497bf6a947") ||
       !nativeBodyMatches(image,0x5ce53a0,0x202,"9e2e1626f6b207143fb7ee101751f1459bd14adb818cff02f04f3aa680577d96")){logLine("skill_cast_api=guard_rejected");return false;}
    // Preserve the current native timer predicate and native use tail. These
    // bodies are not bridge hook targets, so checking them after state/use hook
    // installation cannot accidentally hash our own trampolines.
    if(!nativeBodyMatches(image,0x5ee1620,0x4e,"b2d9773377585078975d6585ddb6a26e691d324b8069efc2e96a614e57209a62") ||
       !nativeBodyMatches(image,0x5ee01c0,0x102,"69e355c1da71331128d048b71aaeff6d602fced899a96f19fa329ae8460474e2") ||
       !nativeBodyMatches(image,0x5ecb6b0,0x25a,"2c5d5baeabd15cb75d5e925af88318caa0a3da66fae08c2029209c06c8dfefe6") ||
       !nativeBodyMatches(image,0x5ecb910,0x27c,"54049a3acb4311c98f5600a911201e0063dbc3cf16ac16dac3a2c7fd387e7a71") ||
       !nativeBodyMatches(image,0x5ee9760,0x20a,"5b9a4dfe8fba4434fa2355437cff02edb4e63ba81b44d403c7ee1916e23b5680") ||
       !nativeBodyMatches(image,0x5eec300,0x4ef,"fbd8fc1e72cbebe04f8ee69298e63a994ae7e0647d64ebd97420cb5ffe75337a") ||
       !nativeBodyMatches(image,0x5d0e250,0x16f3,"bbfd8934909e9131504d65a4642abd48fc5270e0355d173f1cca196d53684d9e")){logLine("skill_cast_native_lifecycle=guard_rejected");return false;}
    if(!nativeBodyMatches(image,0x738030,0x105,"68174bd8606764d076d17200f9bbd94cd260548eb5c64deb09e34e5bd5d1250a") || !nativeBodyMatches(image,0x5ce5810,0x245,"dd31f5212f2d02b2ed6188cfedc28361745a67fc657baef4c504701a83c0a2e5") || !nativeBodyMatches(image,0x5c16d80,0x28,"46534d40956f9c91dfa52d790cc5c7218ecd8caf3dcc27cf536d81795ce71de6") || !nativeBodyMatches(image,0x5c1d720,0x5d,"a3083552f03bfb83f1fd1c7fce06f443672e78fe4410cda4e75dc3f809118b77")){logLine("skill_cast_state_api=guard_rejected");return false;}
    nativeStatePlugin=reinterpret_cast<StateObject>(image+0x5ce5810);nativeCustomMotion=reinterpret_cast<StateObject>(image+0x5c16d80);nativeCustomStateBase=reinterpret_cast<StateBase>(image+0x5c1d720);nativeStateVacancy=&unoccupiedNativeState;
    nativeSkillPermit=reinterpret_cast<SkillPermit>(image+0x54e1140);nativePermitEntry=image+0x5c7e350;nativeSkillDataEntry=image+0x5ce53a0;nativeCheckerEntry=checkCastTarget;nativeLookupCaller=image+0x5788520;
    callbackLookupTarget=image+0x57869b0;
    if(MH_CreateHook(callbackLookupTarget,reinterpret_cast<void*>(&hookedCallbackLookup),reinterpret_cast<void**>(&originalCallbackLookup))!=MH_OK || MH_EnableHook(callbackLookupTarget)!=MH_OK){removeSkillCastAPI();logLine("skill_cast_api=install_failed");return false;}
    logLine("skill_cast_api=installed lookup=0x57869b0 scope=natural_check caller=0x5788520 missing_only=1 permit=0x54e1140 resource_attempts=1 queue=0x578fdf0");return true;
}
static void removeSkillCastAPI(){if(callbackLookupTarget){MH_DisableHook(callbackLookupTarget);MH_RemoveHook(callbackLookupTarget);}callbackLookupTarget=nullptr;originalCallbackLookup=nullptr;nativeSkillPermit=nullptr;nativeStateVacancy=nullptr;nativeStatePlugin=nativeCustomMotion=nullptr;nativeCustomStateBase=nullptr;nativePermitEntry=nativeSkillDataEntry=nativeCheckerEntry=nativeLookupCaller=nullptr;}
