// Native onSetState/onProc dispatchers. Registration observes exact state IDs;
// it neither assigns IDs nor queues transitions or grants skills.
using StateSet=void(__fastcall*)(void*,int,void*,bool);
using StateProc=void(__fastcall*)(void*);
using StateTransition=void(__fastcall*)(void*,int,void*,bool,bool);
using ActorState=int(__fastcall*)(void*);
using CurrentAnimation=NativeAnimation*(__fastcall*)(void*); // Borrowed alias: never release or retain it.
using AnimationEnded=bool(__fastcall*)(void*);
static StateSet originalStateSet;
static StateProc originalStateProc;
static StateTransition originalStateTransition;
static ActorState actorStateQuery;
static CurrentAnimation currentAnimationQuery;
static AnimationEnded animationEndedQuery;

static int luaSkillState(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed || vm->states.size()>=128)return luaL_error(l,"states require bounded initialization declarations");
    double job=numberField(l,1,"job"),id=numberField(l,1,"id"),state=numberField(l,1,"state");
    if(job!=14 || id<1 || id>511 || std::floor(id)!=id || state<0 || state>INT32_MAX || std::floor(state)!=state)return luaL_error(l,"state callbacks require job14, skill1..511 and a nonnegative int32 state");
    for(auto& rule:vm->states)if(rule.job==job && rule.state==state)return luaL_error(l,"one skill may own a job/state callback pair");
    vm->states.push_back({14,static_cast<int>(id),static_cast<int>(state)});auto& rule=vm->states.back();
    lua_getfield(l,1,"native_finish");
    if(!lua_isnil(l,-1)){luaL_checktype(l,-1,LUA_TBOOLEAN);rule.finish=lua_toboolean(l,-1)!=0;}lua_pop(l,1);
    lua_getfield(l,1,"on_set");
    if(lua_isnil(l,-1))lua_pop(l,1);else{luaL_checktype(l,-1,LUA_TFUNCTION);rule.set=luaL_ref(l,LUA_REGISTRYINDEX);}
    lua_getfield(l,1,"on_proc");
    if(lua_isnil(l,-1))lua_pop(l,1);else{luaL_checktype(l,-1,LUA_TFUNCTION);rule.proc=luaL_ref(l,LUA_REGISTRYINDEX);}
    lua_getfield(l,1,"on_enter");
    if(lua_isnil(l,-1))lua_pop(l,1);else{luaL_checktype(l,-1,LUA_TFUNCTION);rule.enter=luaL_ref(l,LUA_REGISTRYINDEX);}
    if(rule.set==LUA_NOREF && rule.proc==LUA_NOREF && rule.enter==LUA_NOREF)return luaL_error(l,"state requires on_set, on_enter or on_proc");
    return 0;
}
static bool verifiedStateActor(void* actor){
    if(!actor || !actorStateQuery || !currentAnimationQuery || !animationEndedQuery)return false;
    auto table=*static_cast<void***>(actor);
    return nativeActorJob(actor)==14 && table[0x218/8]==reinterpret_cast<void*>(actorStateQuery);
}
static int luaRequestSkillState(lua_State* l){
    auto c=skillActorContext;auto vm=owner(l);
    if(!c || !c->actor || !c->canAnimate)return luaL_error(l,"request_state requires the current native used or state callback");
    if(c->stateAttempted)return luaL_error(l,"one state request attempt is allowed per native callback");
    if(lua_type(l,1)!=LUA_TNUMBER)return luaL_error(l,"requested state must be a number");
    double n=lua_tonumber(l,1);
    if(!std::isfinite(n) || n<0 || n>INT32_MAX || std::floor(n)!=n)return luaL_error(l,"requested state must be a nonnegative int32");
    int target=static_cast<int>(n);bool declared=false;
    for(auto& rule:vm->states)if(rule.job==c->job && rule.id==c->id && rule.state==target){declared=true;break;}
    // No implicit idle/finish state and no state owned by another skill.
    if(!declared)return luaL_error(l,"requested state must be declared for the current job and skill");
    c->stateAttempted=true;bool issued=false;
    if(nativeStateRequest && nativeStateRequestDispatch && verifiedStateActor(c->actor)){
        auto table=*static_cast<void***>(c->actor);
        if(table[0x2920/8]==nativeStateRequestDispatch){
            try{
                // Exact four-argument native wrapper, no actor parameter
                // vector, no pointer transfer, no direct state-field write.
                nativeStateRequest(c->actor,target,0,false);++stateRequested;issued=true;
            }catch(...){logLine("skill_state_request=native_exception");}
        }
    }
    if(!issued)++stateRequestRejected;
    // true means only that the native request returned. Queue gates and
    // timing remain native; this is not a claim that the actor changed state.
    lua_pushboolean(l,issued);return 1;
}
static int luaFinishSkillState(lua_State* l){
    auto c=skillActorContext;auto vm=owner(l);
    if(!c || !c->actor || !c->stateCallback)return luaL_error(l,"finish_state requires the current native state callback");
    if(c->stateAttempted)return luaL_error(l,"one state request attempt is allowed per native callback");
    c->stateAttempted=true;bool issued=false,declared=false;
    if(verifiedStateActor(c->actor)){
        int current=actorStateQuery(c->actor);
        for(auto& rule:vm->states)if(rule.job==c->job && rule.id==c->id && rule.state==current && rule.finish){declared=true;break;}
        auto table=*static_cast<void***>(c->actor);
        auto animation=currentAnimationQuery(c->actor);
        if(declared && nativeFinishState && nativeControlQueryEntry && table[0x570/8]==nativeControlQueryEntry && table[0x2920/8]==nativeStateRequestDispatch && animation && animation->object && animationEndedQuery(animation->object)){
            // Retain the native exit helper's local-control gate and choice of
            // state0 or state6 plus its original state-parameter construction.
            // No universal idle state, raw vector or actor pointer is exposed.
            nativeFinishState(c->actor,0);++stateRequested;issued=true;
        }
    }
    if(!issued)++stateRequestRejected;
    lua_pushboolean(l,issued);return 1; // Helper returned; native queue may reject/delay.
}
static void dispatchState(void* actor,bool setting,int requested,void* parameters,bool flag,bool synthetic,bool entered=false,bool arg5=false){
    if(!verifiedStateActor(actor))return;
    VMGuard lock;auto vm=activeRuntimeVM;if(!vm)return;
    int current=actorStateQuery(actor),key=setting?requested:current;
    if(entered && current!=requested)return; // A returning native call need not have accepted its target.
    for(auto& rule:vm->states){
        if(rule.job!=14 || rule.state!=key)continue;
        int function=entered?rule.enter:setting?rule.set:rule.proc;if(function==LUA_NOREF)return;
        // Native getter returns an alias of the actor's shared_ptr, not a new
        // owning reference. Only read its object and query it synchronously.
        auto animation=currentAnimationQuery(actor);bool present=animation && animation->object;
        bool ended=present && animationEndedQuery(animation->object);
        auto l=vm->state;int top=lua_gettop(l);lua_rawgeti(l,LUA_REGISTRYINDEX,function);lua_newtable(l);
        lua_pushinteger(l,rule.job);lua_setfield(l,-2,"job");lua_pushinteger(l,rule.id);lua_setfield(l,-2,"id");
        lua_pushinteger(l,key);lua_setfield(l,-2,"state");lua_pushinteger(l,current);lua_setfield(l,-2,"current_state");
        lua_pushstring(l,entered?"enter_state":setting?"set_state":"proc_state");lua_setfield(l,-2,"event");
        lua_pushstring(l,entered?"after_native_state_transition":setting?"after_native_state_callback":"after_native_state_proc");lua_setfield(l,-2,"phase");
        lua_pushinteger(l,GetCurrentThreadId());lua_setfield(l,-2,"producer_thread");lua_pushboolean(l,synthetic);lua_setfield(l,-2,"synthetic");
        lua_pushboolean(l,present);lua_setfield(l,-2,"animation_present");lua_pushboolean(l,ended);lua_setfield(l,-2,"animation_ended");
        if(setting){lua_pushinteger(l,requested);lua_setfield(l,-2,"requested_state");lua_pushboolean(l,parameters!=nullptr);lua_setfield(l,-2,"parameters_present");lua_pushboolean(l,flag);lua_setfield(l,-2,"native_flag");if(entered){lua_pushboolean(l,arg5);lua_setfield(l,-2,"native_arg5");}}
        SkillActorContext context{actor,rule.job,rule.id,true};context.stateCallback=true;ActorContextGuard scope(context);++stateDelivered;
        if(protectedCall(l,1,0)){++stateRejected;logLine(lua_tostring(l,-1));}
        lua_settop(l,top);
        // No per-frame log flood; counters expose proc delivery and errors.
        if(setting){char line[260];std::snprintf(line,sizeof(line),"skill_state=%s job=%d id=%d requested=%d current=%d synthetic=%d producer=%lu generation=%u native_preserved=1",entered?"enter":"set",rule.job,rule.id,requested,current,synthetic,GetCurrentThreadId(),generation.load());logLine(line);}
        return;
    }
}
static void invokeStateSet(void* actor,int state,void* parameters,bool flag,bool synthetic){
    originalStateSet(actor,state,parameters,flag); // Original parameters and callback run exactly once.
    if(!actor || !stateCount.load() || inSkillCallback)return;
    inSkillCallback=true;
    try{dispatchState(actor,true,state,parameters,flag,synthetic);}catch(...){++stateRejected;logLine("skill_state=exception native_set_preserved");}
    inSkillCallback=false;
}
static void invokeStateProc(void* actor,bool synthetic){
    originalStateProc(actor); // Preserve the base update and original proc/end/keyframe dispatch.
    if(!actor || !stateCount.load() || inSkillCallback)return;
    inSkillCallback=true;
    try{dispatchState(actor,false,0,nullptr,false,synthetic);}catch(...){++stateRejected;logLine("skill_state=exception native_proc_preserved");}
    inSkillCallback=false;
}
static void __fastcall hookedStateSet(void* actor,int state,void* parameters,bool flag){invokeStateSet(actor,state,parameters,flag,false);}
static void __fastcall hookedStateProc(void* actor){invokeStateProc(actor,false);}
static void invokeStateTransition(void* actor,int state,void* parameters,bool flag,bool arg5,bool synthetic){
    originalStateTransition(actor,state,parameters,flag,arg5); // Full five-argument transition, exactly once.
    if(!actor || !stateCount.load() || inSkillCallback)return;
    inSkillCallback=true;
    try{dispatchState(actor,true,state,parameters,flag,synthetic,true,arg5);}catch(...){++stateRejected;logLine("skill_state=exception native_transition_preserved");}
    inSkillCallback=false;
}
static void __fastcall hookedStateTransition(void* actor,int state,void* parameters,bool flag,bool arg5){invokeStateTransition(actor,state,parameters,flag,arg5,false);}
static bool installSkillStateAPI(unsigned char* image){
    const unsigned char setBytes[]={0x40,0x55,0x53,0x56,0x57,0x41,0x56,0x41,0x57,0x48,0x8d,0x6c,0x24,0xd9,0x48,0x81,0xec,0x88,0,0,0};
    const unsigned char procBytes[]={0x48,0x89,0x5c,0x24,0x18,0x48,0x89,0x74,0x24,0x20,0x57,0x48,0x83,0xec,0x30};
    const unsigned char stateBytes[]={0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8d,0x99,0x94,0x60,0,0};
    const unsigned char animationBytes[]={0x48,0x8b,0x81,0x48,0x02,0,0,0x48,0x85,0xc0,0x74,0x08,0x48,0x8b,0xc8,0xe9,0x5c,0x81,0x6c,0xfa,0x48,0x8d,0x81,0xb0,0x01,0,0,0xc3};
    const unsigned char aliasBytes[]={0x48,0x8d,0x41,0x68,0xc3};
    const unsigned char endedBytes[]={0x48,0x85,0xc9,0x75,0x03,0x32,0xc0,0xc3,0x8b,0x81,0x58,0x04,0,0,0xc1,0xe8,0x03,0x24,0x01,0xc3};
    if(std::memcmp(image+0x578e630,setBytes,sizeof(setBytes)) || std::memcmp(image+0x578e080,procBytes,sizeof(procBytes)) || std::memcmp(image+0x5790070,stateBytes,sizeof(stateBytes)) || std::memcmp(image+0x5b89a50,animationBytes,sizeof(animationBytes)) || std::memcmp(image+0x251bc0,aliasBytes,sizeof(aliasBytes)) || std::memcmp(image+0x6b34270,endedBytes,sizeof(endedBytes))){logLine("skill_state_api=guard_rejected");return false;}
    actorStateQuery=reinterpret_cast<ActorState>(image+0x5790070);currentAnimationQuery=reinterpret_cast<CurrentAnimation>(image+0x5b89a50);animationEndedQuery=reinterpret_cast<AnimationEnded>(image+0x6b34270);
    const unsigned char requestBytes[]={0x48,0x83,0xec,0x48,0x48,0x8b,0x01,0x45,0x84,0xc9,0xc6,0x44,0x24,0x38,0,0x45,0x8b,0xd0,0xc6,0x44,0x24,0x30,0x01,0x45,0x8b,0xc8,0x48,0xc7,0x44,0x24,0x28,0,0,0,0,0xc6,0x44,0x24,0x20,0,0x74,0x12,0x4c,0x8d,0x81,0xf8,0x94,0x01,0,0xff,0x90,0x20,0x29,0,0,0x48,0x83,0xc4,0x48,0xc3,0x45,0x33,0xc0,0xff,0x90,0x20,0x29,0,0,0x48,0x83,0xc4,0x48,0xc3};
    const unsigned char dispatchBytes[]={0x48,0x8b,0xc4,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x70};
    if(!std::memcmp(image+0x578fdf0,requestBytes,sizeof(requestBytes)) && !std::memcmp(image+0x5788210,dispatchBytes,sizeof(dispatchBytes))){nativeStateRequest=reinterpret_cast<StateRequest>(image+0x578fdf0);nativeStateRequestDispatch=image+0x5788210;logLine("skill_state_request_api=installed wrapper=0x578fdf0 dispatch=0x5788210 params=null status=request_only");}
    else logLine("skill_state_request_api=guard_rejected");
    if(nativeStateRequest && nativeStateRequestDispatch &&
       nativeBodyMatches(image,0x4bc2ed0,0x90,"5c759c7342b18c857da90ea96c6248b9c86cfa157878d1e124272c3ea909bb5a") &&
       nativeBodyMatches(image,0x5c70f30,0xcc,"40c32ef435294163bca44a169c6424c9d9b687382a8154b96cb9f2f950b364ed")){
        nativeFinishState=reinterpret_cast<FinishState>(image+0x4bc2ed0);nativeControlQueryEntry=image+0x5c70f30;
        logLine("skill_state_finish_api=installed helper=0x4bc2ed0 native_target=0_or_6 opt_in=1 ended_only=1");
    }else logLine("skill_state_finish_api=guard_rejected");
    stateSetTarget=image+0x578e630;stateProcTarget=image+0x578e080;
    if(MH_CreateHook(stateSetTarget,reinterpret_cast<void*>(&hookedStateSet),reinterpret_cast<void**>(&originalStateSet))!=MH_OK || MH_CreateHook(stateProcTarget,reinterpret_cast<void*>(&hookedStateProc),reinterpret_cast<void**>(&originalStateProc))!=MH_OK || MH_QueueEnableHook(stateSetTarget)!=MH_OK || MH_QueueEnableHook(stateProcTarget)!=MH_OK || MH_ApplyQueued()!=MH_OK){removeSkillStateAPI();logLine("skill_state_api=install_failed");return false;}
    // The job callback at 0x578e630 runs before the base transition commits
    // actor+6094. The enclosing 0x5c771a0 also finishes native default ANI
    // selection, so entry Lua cannot be overwritten by its later fallback.
    if(nativeBodyMatches(image,0x5c771a0,0x7c3,"22ee35ed056ee17f5312390c7096ee382e22cd71b443f0d38ebd47407656a35f")){
        stateTransitionTarget=image+0x5c771a0;
        if(MH_CreateHook(stateTransitionTarget,reinterpret_cast<void*>(&hookedStateTransition),reinterpret_cast<void**>(&originalStateTransition))!=MH_OK || MH_EnableHook(stateTransitionTarget)!=MH_OK){if(stateTransitionTarget){MH_RemoveHook(stateTransitionTarget);stateTransitionTarget=nullptr;}logLine("skill_state_entry_api=install_failed");}
        else logLine("skill_state_entry_api=installed transition=0x5c771a0 args=5 phase=after_commit_and_default_animation current_matches_requested=1");
    }else logLine("skill_state_entry_api=guard_rejected");
    logLine("skill_state_api=installed set=0x578e630 proc=0x578e080 current_state=0x5790070 animation=borrowed actors=calling_thread pointers_exposed=0");return true;
}
static void removeSkillStateAPI(){for(void* p:{stateSetTarget,stateProcTarget,stateTransitionTarget})if(p){MH_DisableHook(p);MH_RemoveHook(p);}stateSetTarget=stateProcTarget=stateTransitionTarget=nullptr;nativeStateRequest=nullptr;nativeStateRequestDispatch=nullptr;nativeFinishState=nullptr;nativeControlQueryEntry=nullptr;}
