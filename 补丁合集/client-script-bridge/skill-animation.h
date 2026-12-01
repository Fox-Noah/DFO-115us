// Native ANI ownership only. This is not a cast, state machine or hit API.
struct NativeAnimation {void* object=nullptr;void* control=nullptr;};
static_assert(sizeof(NativeAnimation)==16,"verified native shared_ptr argument");
using LoadAnimation=NativeAnimation*(__fastcall*)(NativeAnimation*,const wchar_t*,const wchar_t*,bool,bool);
using ReleaseAnimationControl=void(__fastcall*)(void*);
using SetAnimation=void(__fastcall*)(void*,NativeAnimation*); // Consumes its by-value shared_ptr argument.
using AnimationFrameCount=int(__fastcall*)(void*);
static LoadAnimation loadAnimation;
static ReleaseAnimationControl releaseAnimationControl;
static SetAnimation femalePriestSetAnimation;
static AnimationFrameCount animationFrameCount;
struct SkillAnimation {int job,id,expectedFrames=0;std::wstring path;std::string expected;};
static std::shared_ptr<const std::vector<SkillAnimation>> activeAnimations=std::make_shared<std::vector<SkillAnimation>>();
static std::atomic<bool> animationProbeRequested{false},animationProbeDone{false};
static std::atomic<unsigned> animationLoaded{0},animationPlayed{0},animationRejected{0};
struct AnimationOwner {
    NativeAnimation value;
    int frames=0;
    ~AnimationOwner(){if(value.control && releaseAnimationControl)releaseAnimationControl(value.control);}
    NativeAnimation transfer(){auto moved=value;value={};return moved;}
};
static bool animationDefinitionMatches(const SkillAnimation& rule){
    if(!originalRead || !releaseRecord)return false;
    NativeRecord* record=nullptr;bool valid=false;
    try{
        bool found=originalRead(reinterpret_cast<void**>(&record),L"",rule.path.c_str(),false);size_t size=0;
        valid=found && span(record,size) && size && dataSha(record->begin,size)==rule.expected;
    }catch(...){valid=false;}
    if(record)releaseRecord(record);
    return valid;
}
static bool loadSkillAnimation(const SkillAnimation& rule,AnimationOwner& output){
    if(!loadAnimation || !releaseAnimationControl || !animationFrameCount || !animationDefinitionMatches(rule)){++animationRejected;return false;}
    auto returned=loadAnimation(&output.value,L"",rule.path.c_str(),true,false);
    if(returned!=&output.value || !output.value.object || !output.value.control){++animationRejected;return false;}
    output.frames=animationFrameCount(output.value.object);
    if(output.frames<=0 || output.frames>16384 || (rule.expectedFrames && output.frames!=rule.expectedFrames)){++animationRejected;return false;}
    ++animationLoaded;return true;
}
static bool playSkillAnimation(void* actor,int job,int id){
    if(!actor || job!=14 || !femalePriestSetAnimation){++animationRejected;return false;}
    auto table=*static_cast<void***>(actor);
    // Retain the actual job wrapper and its attachment update, never bypass it.
    if(table[0x380/8]!=reinterpret_cast<void*>(femalePriestSetAnimation)){++animationRejected;return false;}
    auto rules=std::atomic_load(&activeAnimations);
    for(auto& rule:*rules)if(rule.job==job && rule.id==id){
        AnimationOwner owner;if(!loadSkillAnimation(rule,owner))return false;
        auto argument=owner.transfer(); // Native wrapper destroys the argument, including its unwind path.
        femalePriestSetAnimation(actor,&argument);++animationPlayed;
        logLine("skill_animation=applied native_job_wrapper=1 argument_consumed=1 pointers_exposed=0");return true;
    }
    ++animationRejected;return false;
}
static void probeNativeAnimations(){
    if(!animationProbeRequested.load() || !loadAnimation || !releaseAnimationControl || animationProbeDone.exchange(true))return;
    auto rules=std::atomic_load(&activeAnimations);
    for(auto& rule:*rules){
        bool accepted=false;int frames=0;
        try{AnimationOwner owner;accepted=loadSkillAnimation(rule,owner);frames=owner.frames;}catch(...){++animationRejected;}
        char line[420];std::string path;for(auto c:rule.path)path+=static_cast<char>(c); // Declared paths are ASCII only.
        std::snprintf(line,sizeof(line),"animation_probe path=%s accepted=%d frames=%d expected_frames=%d released=1 actor_installed=0 gameplay=0 producer=%lu",path.c_str(),accepted,frames,rule.expectedFrames,GetCurrentThreadId());logLine(line);
    }
}
static bool installAnimationAPI(unsigned char* image){
    const unsigned char factoryBytes[]={0x4c,0x8b,0xdc,0x53,0x55,0x56,0x57,0x41,0x56,0x41,0x57,0x48,0x81,0xec,0x88,0,0,0};
    const unsigned char releaseBytes[]={0x48,0x89,0x5c,0x24,0x08,0x57,0x48,0x83,0xec,0x20,0xbf,0xff,0xff,0xff,0xff};
    const unsigned char setterBytes[]={0x4c,0x8b,0xdc,0x49,0x89,0x53,0x10,0x57,0x48,0x83,0xec,0x60};
    const unsigned char framesBytes[]={0x48,0x85,0xc9,0x75,0x03,0x33,0xc0,0xc3,0x48,0x8b,0x81,0x28,0x01,0,0};
    if(std::memcmp(image+0x47241e0,factoryBytes,sizeof(factoryBytes)) || std::memcmp(image+0x1dc510,releaseBytes,sizeof(releaseBytes)) || std::memcmp(image+0x3b35880,setterBytes,sizeof(setterBytes)) || std::memcmp(image+0x6b33e50,framesBytes,sizeof(framesBytes))){logLine("skill_animation_api=guard_rejected");return false;}
    loadAnimation=reinterpret_cast<LoadAnimation>(image+0x47241e0);
    releaseAnimationControl=reinterpret_cast<ReleaseAnimationControl>(image+0x1dc510);
    femalePriestSetAnimation=reinterpret_cast<SetAnimation>(image+0x3b35880);
    animationFrameCount=reinterpret_cast<AnimationFrameCount>(image+0x6b33e50);
    logLine("skill_animation_api=installed native_shared_ownership=1 job=14");return true;
}
