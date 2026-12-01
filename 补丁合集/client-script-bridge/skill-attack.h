// Select a borrowed, actor-owned custom ATK for one declared job/state.
// No client object allocation, destruction, pointer exposure or damage claim.
static int luaSkillAttack(lua_State* l){
    auto vm=owner(l);luaL_checktype(l,1,LUA_TTABLE);
    if(vm->configurationClosed || vm->attacks.size()>=128)return luaL_error(l,"attacks require bounded initialization declarations");
    double job=numberField(l,1,"job"),id=numberField(l,1,"id"),state=numberField(l,1,"state"),index=numberField(l,1,"custom_index");
    if(job!=14 || id<1 || id>511 || std::floor(id)!=id || state<0 || state>INT32_MAX || std::floor(state)!=state || index<0 || index>1023 || std::floor(index)!=index)return luaL_error(l,"attack requires job14, skill1..511, int32 state and custom_index0..1023");
    bool declared=false;for(auto& rule:vm->states)if(rule.job==job && rule.id==id && rule.state==state){declared=true;break;}
    if(!declared)return luaL_error(l,"declare the same job/skill/state before its attack");
    SkillAttackRule rule{14,static_cast<int>(id),static_cast<int>(state),static_cast<int>(index)};
    rule.path=pathField(l,"path");rule.expected=hashField(l,"expected_sha256");rule.characterExpected=hashField(l,"expected_character_sha256");rule.customDataExpected=hashField(l,"expected_custom_data_sha256");
    if(rule.path.rfind(L"character/priest/",0)!=0 || !suffix(rule.path,L".atk"))return luaL_error(l,"attack path must be a character/priest ATK");
    for(auto& before:vm->attacks){
        if(before.state==rule.state)return luaL_error(l,"duplicate state attack selection");
        if(before.characterExpected!=rule.characterExpected || before.customDataExpected!=rule.customDataExpected || (before.index==rule.index && (before.path!=rule.path || before.expected!=rule.expected)))return luaL_error(l,"inconsistent character/custom-index attack source");
    }
    vm->attacks.push_back(std::move(rule));return 0;
}
static void observeAttackSources(const NativeRecord* record,const std::wstring& path){
    // Native calls made from a Lua callback already hold vmLock. Never try
    // to reacquire it if such a call reads a resource as a side effect.
    if(!attackCount.load() || inSkillCallback)return;
    VMGuard lock;auto vm=activeRuntimeVM;if(!vm)return;
    bool wanted=path==L"character/priest/atpriest.chr" || path==L"character/priest/atpriestcustomdata.chr";
    for(auto& rule:vm->attacks)if(rule.path==path)wanted=true;
    if(!wanted)return;
    size_t size=0;std::string hash;
    if(span(record,size) && size)hash=dataSha(record->begin,size);
    for(auto& rule:vm->attacks){
        if(path==L"character/priest/atpriest.chr")rule.characterObserved=!hash.empty() && hash==rule.characterExpected;
        if(path==L"character/priest/atpriestcustomdata.chr")rule.customDataObserved=!hash.empty() && hash==rule.customDataExpected;
        if(path==rule.path)rule.definitionObserved=!hash.empty() && hash==rule.expected;
    }
    // Record addresses never escape this synchronous read observation.
}
static void* selectedAttackInfoLocked(void* actor,VM* vm,int ownerID=-1){
    if(!actor || !customAttackInfo || !defaultAttackWrapper || !actorStateQuery || nativeActorJob(actor)!=14)return nullptr;
    auto table=*static_cast<void***>(actor);
    if(table[0x218/8]!=reinterpret_cast<void*>(actorStateQuery) || table[0xfb8/8]!=reinterpret_cast<void*>(customAttackInfo) || table[0x16b0/8]!=defaultAttackWrapper)return nullptr;
    if(!vm)return nullptr;
    int current=actorStateQuery(actor);
    for(auto& rule:vm->attacks){
        if(rule.state!=current)continue;
        if(ownerID>=0 && rule.id!=ownerID)return nullptr;
        if(!rule.characterObserved || !rule.customDataObserved || !rule.definitionObserved){++attackRejected;return nullptr;}
        // The original getter lacks a negative-index check. Rules reject it;
        // validate all three vector pointers and the actual owned slot before
        // calling the native getter. Element stride is proven to be 0x410.
        auto vector=reinterpret_cast<uintptr_t*>(static_cast<unsigned char*>(actor)+0xe80);
        uintptr_t begin=vector[0],end=vector[1],capacity=vector[2];
        if(begin<65536 || end<begin || capacity<end || capacity-begin>0x410*1024 || (end-begin)%0x410 || (capacity-begin)%0x410 || static_cast<size_t>(rule.index)>=(end-begin)/0x410){++attackRejected;return nullptr;}
        void* value=customAttackInfo(actor,rule.index);
        if(reinterpret_cast<uintptr_t>(value)!=begin+static_cast<size_t>(rule.index)*0x410){++attackRejected;return nullptr;}
        ++attackSelected;return value; // Borrowed until the original consumer returns.
    }
    return nullptr;
}
static void* selectedAttackInfo(void* actor){VMGuard lock;return selectedAttackInfoLocked(actor,activeRuntimeVM);}
static int luaApplySkillAttack(lua_State* l){
    auto c=skillActorContext;
    if(!c || !c->actor || !c->stateCallback)return luaL_error(l,"apply_attack requires the current native state callback");
    if(c->attackAttempted)return luaL_error(l,"one attack application attempt is allowed per native callback");
    c->attackAttempted=true;bool applied=false;
    auto table=*static_cast<void***>(c->actor);
    if(nativeAttackSetter && table[0x9c0/8]==reinterpret_cast<void*>(nativeAttackSetter)){
        // The callback already holds vmLock; do not acquire it recursively.
        // The guarded setter copies this borrowed actor-owned ATK to actor+a28
        // synchronously and preserves attachment updates and source restoration.
        if(void* value=selectedAttackInfoLocked(c->actor,owner(l),c->id)){nativeAttackSetter(c->actor,value);++attackApplied;applied=true;}
    }
    if(!applied)++attackRejected;
    lua_pushboolean(l,applied);return 1;
}
static void* invokeAttackInfo(void* actor,int input){
    if(actor && attackCount.load() && !inSkillCallback){
        inSkillCallback=true;void* selected=nullptr;
        try{selected=selectedAttackInfo(actor);}catch(...){++attackRejected;logLine("skill_attack=exception native_default_retained");}
        inSkillCallback=false;if(selected)return selected;
    }
    return originalAttackInfo(actor,input); // Every fallback preserves the exact input once.
}
static void* __fastcall hookedAttackInfo(void* actor,int input){return invokeAttackInfo(actor,input);}
static bool installSkillAttackAPI(unsigned char* image){
    const unsigned char defaultBytes[]={0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x74,0x24,0x10,0x57,0x48,0x83,0xec,0x30};
    const unsigned char customBytes[]={0x4c,0x8b,0x89,0x80,0x0e,0,0,0x48,0xb8,0xc1,0x0f,0xfc,0xc0,0x0f,0xfc,0xc0,0x0f,0x48,0x8b,0x89,0x88,0x0e,0,0,0x4c,0x63,0xc2,0x49,0x2b,0xc9,0x48,0xf7,0xe9,0x48,0xc1,0xfa,0x06,0x48,0x8b,0xc2,0x48,0xc1,0xe8,0x3f,0x48,0x03,0xd0,0x44,0x3b,0xc2,0x7d,0x0b,0x49,0x69,0xc0,0x10,0x04,0,0,0x49,0x03,0xc1,0xc3,0x33,0xc0,0xc3};
    const unsigned char wrapperBytes[]={0xe9,0x9b,0x5c,0xc5,0x01};
    if(std::memcmp(image+0x5789e00,defaultBytes,sizeof(defaultBytes)) || std::memcmp(image+0x5d6d900,customBytes,sizeof(customBytes)) || std::memcmp(image+0x3b34160,wrapperBytes,sizeof(wrapperBytes))){logLine("skill_attack_api=guard_rejected");return false;}
    customAttackInfo=reinterpret_cast<AttackInfo>(image+0x5d6d900);defaultAttackWrapper=image+0x3b34160;attackInfoTarget=image+0x5789e00;
    const unsigned char setterBytes[]={0x48,0x85,0xd2,0x0f,0x85,0x57,0x07,0x5a,0,0xc3};
    const unsigned char consumerBytes[]={0x48,0x89,0x5c,0x24,0x10,0x48,0x89,0x6c,0x24,0x18,0x48,0x89,0x74,0x24,0x20,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x30};
    // The local running-collision balance patch replays this copy helper's
    // CMP in its leaf. Accept only that exact body AND its exact 260-byte
    // leaf, preserving the established scale and the original copy ABI.
    if(!std::memcmp(image+0x578fc10,setterBytes,sizeof(setterBytes)) && !std::memcmp(image+0x5d30370,consumerBytes,sizeof(consumerBytes)) &&
       (nativeBodyMatches(image,0x5d30370,0x3be,"b690c6221e5f22619553a4995d63245bac4cc447d863dfe3e0208908b1d873a9") ||
        (nativeBodyMatches(image,0x5d30370,0x3be,"d8bcc3e2143893e53f2d33472772994c479cfcc1fc337e5af695887518e2672f") &&
         nativeBodyMatches(image,0x9185b80,260,"114b061bc155f0dc4d7c62cd259bccb4a4e6f83b060eaceda4e4b9eb59ef5525"))) &&
       nativeBodyMatches(image,0x5c39ce0,0x71,"b93dbe7d9355c377982798d69e97b91b22822ea56d1d01b951fa8408076872fb") &&
       nativeBodyMatches(image,0x5d834f0,0x42,"0d36cdf9532f1480a63f5e7dc4a2a594097efc3caa918412b3927ca01d33a32b"))nativeAttackSetter=reinterpret_cast<SetAttack>(image+0x578fc10);
    if(MH_CreateHook(attackInfoTarget,reinterpret_cast<void*>(&hookedAttackInfo),reinterpret_cast<void**>(&originalAttackInfo))!=MH_OK || MH_EnableHook(attackInfoTarget)!=MH_OK){removeSkillAttackAPI();logLine("skill_attack_api=install_failed");return false;}
    logLine("skill_attack_api=installed default=0x5789e00 custom=0x5d6d900 stride=0x410 sources=observed borrowed=1");return true;
}
static void removeSkillAttackAPI(){if(attackInfoTarget){MH_DisableHook(attackInfoTarget);MH_RemoveHook(attackInfoTarget);}attackInfoTarget=nullptr;customAttackInfo=nullptr;defaultAttackWrapper=nullptr;nativeAttackSetter=nullptr;}
