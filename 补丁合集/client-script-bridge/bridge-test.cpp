#include "../mp-stamina/runtime.h"
#include "patch-settings.h"
#include "../tooltip90/style_rules.h"
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <unknwn.h>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <vector>
#include <cstdint>
#include <bcrypt.h>
#pragma comment(lib,"bcrypt.lib")

struct Record {uint64_t cursor;unsigned char *begin,*end,*capacity;};
static std::vector<unsigned char> skill,indexData,manifestData;
static bool missingManifest=false,missingDefinition=false;
static int outstanding=0;
struct ActorFixture {void** vtable;int job=14;};
static bool fixtureNativeCast=true;
static int fixtureCastCalls=0,fixtureUsedCalls=0,fixtureLastID=0,fixtureLastArg3=0;
static int fixtureQueuedStates=0;
using NativeSkillCallback=bool(__fastcall*)(void*);
struct CallbackResult {NativeSkillCallback function;unsigned char missing;unsigned char padding[7];};
static CallbackResult*(WINAPI* fixtureLookupCall)(CallbackResult*,const wchar_t*);
static bool fixtureUseLookup=false,fixtureMissingCallback=true,fixtureLookupTwice=false,fixtureSkillMissing=false;
static bool fixturePermitResult=true,fixturePermitNested=false;
static bool fixtureStateVacant=true;
static bool __fastcall fixtureVacancy(void*,int state){return fixtureStateVacant && state>=257 && state<=65535;}
static int fixtureLookupCalls=0,fixturePermitCalls=0,fixturePermitID=-1,fixtureExistingCalls=0;
static BOOL(WINAPI* fixtureNativeCastCall)(void*,int);
static const wchar_t* fixtureCallbackName=L"checkExecutableSkill_Test";
static bool __fastcall fixtureExistingCast(void*){++fixtureExistingCalls;return fixtureNativeCast;}
static CallbackResult* __fastcall fixtureLookup(CallbackResult* output,const wchar_t*){++fixtureLookupCalls;output->function=fixtureMissingCallback?nullptr:&fixtureExistingCast;output->missing=fixtureMissingCallback?1:0;return output;}
static bool __fastcall fixturePermit(void* actor,int id){++fixturePermitCalls;fixturePermitID=id;if(fixturePermitNested)fixtureNativeCastCall(actor,id);return fixturePermitResult;}
static void* __fastcall fixtureSkillData(void*,int,bool){return fixtureSkillMissing?nullptr:reinterpret_cast<void*>(1);}
static bool fixtureArg4=false,fixtureArg5=false;
static int __fastcall fixtureJob(void* actor){return static_cast<ActorFixture*>(actor)->job;}
static bool __fastcall fixtureCast(void* actor,int id){
    ++fixtureCastCalls;fixtureLastID=id;
    if(fixtureUseLookup){
        if(fixtureSkillMissing)return false;
        CallbackResult output{};std::memset(output.padding,0xa5,sizeof(output.padding));
        fixtureLookupCall(&output,fixtureCallbackName);
        bool allowed=!output.missing && output.function && output.function(actor);
        if(fixtureLookupTwice){CallbackResult second{};fixtureLookupCall(&second,fixtureCallbackName);if(!second.missing && second.function)second.function(actor);}
        for(auto byte:output.padding)if(byte!=0xa5)std::exit(4);
        return allowed;
    }
    if(fixtureNativeCast)++fixtureQueuedStates;return fixtureNativeCast;
}
static void __fastcall fixtureUsed(void*,int id,int arg3,bool arg4,bool arg5){++fixtureUsedCalls;fixtureLastID=id;fixtureLastArg3=arg3;fixtureArg4=arg4;fixtureArg5=arg5;}
struct AnimationFixture {void* object=nullptr;void* control=nullptr;};
static int animationOutstanding=0,animationFactories=0,animationSetters=0,animationReleases=0;
static bool animationNullObject=false,animationCallOrder=true;
static int animationFrames=8;
static bool animationNestedState=false;
static BOOL(WINAPI* fixtureInvokeStateProc)(void*);
static int __fastcall animationCount(void*){return animationFrames;}
static AnimationFixture* __fastcall animationLoad(AnimationFixture* output,const wchar_t* prefix,const wchar_t* path,bool flag4,bool flag5){
    ++animationFactories;animationCallOrder=animationCallOrder && !prefix[0] && std::wstring(path)==L"character/priest/test.ani" && flag4 && !flag5;
    auto control=new int(123);++animationOutstanding;output->control=control;output->object=animationNullObject?nullptr:control;return output;
}
static void __fastcall animationRelease(void* control){delete static_cast<int*>(control);--animationOutstanding;++animationReleases;}
static void __fastcall animationSet(void* actor,AnimationFixture* argument){++animationSetters;animationCallOrder=animationCallOrder && fixtureUsedCalls>0 && argument->object;animationRelease(argument->control);if(animationNestedState)fixtureInvokeStateProc(actor);}
static int fixtureState=0,fixtureRequested=0,fixtureStateSetCalls=0,fixtureStateProcCalls=0,fixtureEndedCalls=0;
static void* fixtureParameters=nullptr;
static bool fixtureStateFlag=false,fixtureANIEnded=false,fixtureANIAbsent=false,fixtureProcSets501=false;
static AnimationFixture borrowedAnimation{reinterpret_cast<void*>(1),reinterpret_cast<void*>(2)};
static void __fastcall fixtureStateSet(void*,int requested,void* parameters,bool flag){++fixtureStateSetCalls;fixtureRequested=requested;fixtureParameters=parameters;fixtureStateFlag=flag;fixtureState=900;}
static void __fastcall fixtureStateProc(void*){++fixtureStateProcCalls;if(fixtureProcSets501)fixtureState=501;}
static int __fastcall fixtureStateQuery(void*){return fixtureState;}
static AnimationFixture* __fastcall fixtureAnimationQuery(void*){return fixtureANIAbsent?nullptr:&borrowedAnimation;}
static bool __fastcall fixtureAnimationEnded(void* object){if(object!=borrowedAnimation.object)std::exit(4);++fixtureEndedCalls;return fixtureANIEnded;}
static int fixtureRequestCalls=0,fixtureRequestState=-1,fixtureRequestParam=-1;
static bool fixtureRequestFlag=true,fixtureRequestNested=false;
static void __fastcall fixtureRequest(void* actor,int state,int parameter,bool flag){++fixtureRequestCalls;fixtureRequestState=state;fixtureRequestParam=parameter;fixtureRequestFlag=flag;if(fixtureRequestNested)fixtureInvokeStateProc(actor);}
static int fixtureFinishCalls=0,fixtureFinishParam=-1;
static void __fastcall fixtureFinish(void* actor,int parameter){++fixtureFinishCalls;fixtureFinishParam=parameter;fixtureRequest(actor,0,parameter,false);}
static bool __fastcall fixtureControl(void*){return true;}
static int fixtureAttackDefaults=0,fixtureAttackCustoms=0,fixtureAttackInput=0,fixtureAttackIndex=-1;
static bool fixtureAttackWrong=false,fixtureAttackNested=false;
static std::vector<unsigned char> fixtureAttackValues(0x820);
static BOOL(WINAPI* fixtureSkillRead)(void**,const wchar_t*,const wchar_t*);
static bool fixtureAttackReadSource=false;
static int fixtureAttackSetters=0;
static void* fixtureAppliedAttack=nullptr;
static bool fixtureAttackSetterNested=false;
static void __fastcall fixtureAttackSetter(void* actor,void* value){++fixtureAttackSetters;fixtureAppliedAttack=value;if(fixtureAttackSetterNested)fixtureInvokeStateProc(actor);}
static int fixtureTransitions=0,fixtureTransitionState=-1;
static void* fixtureTransitionParams=nullptr;
static bool fixtureTransitionFlag=false,fixtureTransitionArg5=false,fixtureTransitionAccept=true;
static void __fastcall fixtureTransition(void*,int state,void* params,bool flag,bool arg5){++fixtureTransitions;fixtureTransitionState=state;fixtureTransitionParams=params;fixtureTransitionFlag=flag;fixtureTransitionArg5=arg5;if(fixtureTransitionAccept)fixtureState=state;}
static void __fastcall release(Record* r);
static void* __fastcall fixtureDefaultAttack(void*,int input){++fixtureAttackDefaults;fixtureAttackInput=input;return reinterpret_cast<void*>(static_cast<uintptr_t>(0x98765000));}
static void* __fastcall fixtureCustomAttack(void* actor,int index){++fixtureAttackCustoms;fixtureAttackIndex=index;if(fixtureAttackNested)fixtureInvokeStateProc(actor);if(fixtureAttackReadSource){Record* r=nullptr;fixtureSkillRead(reinterpret_cast<void**>(&r),L"",L"character/priest/atpriest.chr");release(r);}return fixtureAttackWrong?nullptr:fixtureAttackValues.data()+static_cast<size_t>(index)*0x410;}
static void cell(std::vector<unsigned char>& v,unsigned char type,int32_t value){v.push_back(type);auto bytes=reinterpret_cast<unsigned char*>(&value);v.insert(v.end(),bytes,bytes+4);}
static int32_t value(const unsigned char* p){int32_t result;std::memcpy(&result,p+1,4);return result;}
static std::string hash(const std::vector<unsigned char>& bytes){BCRYPT_ALG_HANDLE alg=nullptr;unsigned char digest[32];BCryptOpenAlgorithmProvider(&alg,BCRYPT_SHA256_ALGORITHM,nullptr,0);if(BCryptHash(alg,nullptr,0,const_cast<PUCHAR>(bytes.data()),static_cast<ULONG>(bytes.size()),digest,32)<0)std::exit(3);BCryptCloseAlgorithmProvider(alg,0);char result[65];for(int i=0;i<32;++i)std::snprintf(result+i*2,3,"%02x",digest[i]);return result;}
static void __fastcall release(Record* r){if(r){std::free(r->begin);delete r;--outstanding;}}
static void __fastcall resize(void* raw,size_t count){auto p=static_cast<unsigned char**>(raw);p[0]=static_cast<unsigned char*>(std::realloc(p[0],count*5));if(!p[0])std::exit(3);p[1]=p[2]=p[0]+count*5;}
static bool __fastcall read(void** result,const wchar_t* prefix,const wchar_t* name,bool){
    release(static_cast<Record*>(*result));*result=nullptr;
    const std::vector<unsigned char>* data=nullptr;std::wstring path=prefix?prefix:L"";if(!path.empty())path+=L'/';path+=name;
    if(path==L"skill/testskill.lst")data=&indexData;
    else if(path==L"clientonly/lua115/test.lst" && !missingManifest)data=&manifestData;
    else if(path==L"skill/test.skl" || (path==L"skill/atpriest/test.skl" && !missingDefinition) || path==L"character/priest/test.ani" || path==L"character/priest/atpriest.chr" || path==L"character/priest/atpriestcustomdata.chr" || path==L"character/priest/test.atk" || (path==L"skill/new.skl" && !missingDefinition))data=&skill;
    if(!data)return false;
    auto r=new Record{};++outstanding;resize(&r->begin,data->size()/5);std::memcpy(r->begin,data->data(),data->size());*result=r;return true;
}

static void script(const char* body){FILE* f=nullptr;fopen_s(&f,"lua115/init.lua","wb");if(!f)std::exit(2);fputs(body,f);fclose(f);}
static void require(bool pass,const char* name){printf("%s %s\n",pass?"PASS":"FAIL",name);if(!pass)std::exit(1);}
using MpEval=BOOL(WINAPI*)(const dnflua::MpRegenContext*,double*);
static MpEval evaluateMp;
static mp_stamina::Runtime mpEngine;
struct MpActor {unsigned now=1000,previous=1000;int mp=990;double recovered=0;};
static MpActor mpActor;
static int mpRawRate=30;
static void* MpLocal(){return &mpActor;}
static unsigned MpClock(void*){return mpActor.now;}
static unsigned MpPrevious(void*){return mpActor.previous;}
static int MpCurrent(void*){return mpActor.mp;}
static int MpMaximum(void*){return 1000;}
static int MpRate(void*){return mpRawRate;}
static void MpSpend(void*,void*,unsigned char){mpActor.mp-=10;}
static bool MpRule(const dnflua::MpRegenContext& e,double& amount){return evaluateMp(&e,&amount)!=FALSE;}
static uintptr_t MpRegenerate(void* actor){auto delta=mpActor.now-mpActor.previous;mpActor.previous=mpActor.now;mpActor.recovered+=mpEngine.EffectiveRate(actor,true)*.00005*delta;return 0;}
int main(int argc,char** argv){
    CreateDirectoryW(L"lua115",nullptr);script("dnf.quest_source('115US'); dnf.on('quest_index_loaded',function(e) assert(e.synthetic); dnf.log('test_callback build='..dnf.build()) end)");
    if(argc==2){
        FILE* input=nullptr;fopen_s(&input,argv[1],"rb");require(input!=nullptr,"open delivered Lua for isolated validation");
        std::string source;char block[4096];size_t count;
        while((count=fread(block,1,sizeof(block),input))!=0)source.append(block,count);
        fclose(input);script(source.c_str());
    }
    auto module=LoadLibraryW(L"DNFLua.dll");require(module!=nullptr,"load x64 bridge");
    auto ready=reinterpret_cast<BOOL(WINAPI*)(DWORD)>(GetProcAddress(module,"WaitDNFLuaReady"));
    auto reload=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"RequestDNFLuaReload"));
    auto gen=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaGeneration"));
    auto delivered=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaDelivered"));
    auto legacy=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"DNFLuaLegacySource"));
    auto event=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"DNFLuaSyntheticEvent"));
    require(ready(5000) && gen()==1 && !legacy(),"worker-owned VM and initial config");
    if(argc==2){
        auto query=reinterpret_cast<double(WINAPI*)(const char*,double)>(GetProcAddress(module,"DNFLuaPatchNumber"));
        require(query && query("basic_attack_scale",0)==.5 && query("hide_fame",0)==1 && query("tooltip_line_pitch",0)==13,"delivered script registers actual baseline configuration");
        evaluateMp=reinterpret_cast<MpEval>(GetProcAddress(module,"DNFLuaEvaluateMpRegen"));
        require(evaluateMp!=nullptr,"delivered script MP evaluator");
        mpRawRate=200;
        mpEngine.api={MpLocal,MpClock,MpPrevious,MpCurrent,MpSpend,MpRegenerate,MpRate,MpMaximum,MpRule};
        mpActor.now=2000;mpEngine.Regenerate(&mpActor);
        require(std::abs(mpActor.recovered-600)<.0001,"delivered Lua: raw200 displays600 and restores600 MP in one second");
        require(mpEngine.EffectiveRate(&mpActor,false)==200,"native panel getter retains raw value for its existing x3 formatter");
        mpEngine.InitialSpend(&mpActor,&mpActor,0);mpActor.now=3490;mpEngine.Regenerate(&mpActor);
        require(std::abs(mpActor.recovered-600)<.0001,"delivered Lua retains initial 1500ms recovery wait");
        mpActor.now=3510;mpEngine.Regenerate(&mpActor);
        require(std::abs(mpActor.recovered-606)<.0001,"delivered Lua restores only ten eligible milliseconds at the wait boundary");
        mpActor.now=4510;mpEngine.Regenerate(&mpActor);
        require(std::abs(mpActor.recovered-1206)<.0001,"delivered Lua continues at the displayed600 MP per second");
        auto stop=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"StopDNFLuaBridge"));require(stop()!=FALSE,"validation worker shutdown");FreeLibrary(module);return 0;
    }
    require(event()!=FALSE,"synthetic queue entry (host test only)");for(int i=0;i<100 && delivered()<1;i++)Sleep(10);require(delivered()==1,"event consumed on Lua worker");
    script("dnf.quest_source('90CN'); dnf.on('quest_index_loaded',function() error('test callback failure') end)");reload();for(int i=0;i<100 && gen()<2;i++)Sleep(10);require(gen()==2 && legacy(),"atomic valid reload and native config");
    event();for(int i=0;i<100 && delivered()<2;i++)Sleep(10);require(delivered()==2,"callback error isolated");
    script("dnf.quest_source('115US'); while true do end");reload();Sleep(350);require(gen()==2 && legacy(),"instruction budget retains previous state");
    script("this is invalid Lua");reload();Sleep(350);require(gen()==2 && legacy(),"syntax failure retains previous state");
    script("dnf.quest_source('115US')");reload();for(int i=0;i<100 && gen()<3;i++)Sleep(10);require(gen()==3 && !legacy(),"reload recovers after failures");
    cell(skill,3,100);cell(skill,0,10);cell(skill,2,0x3fa00000);cell(skill,3,200);
    cell(indexData,0,1);cell(indexData,6,1000);cell(manifestData,0,287);cell(manifestData,6,2000);
    using Read=bool(__fastcall*)(void**,const wchar_t*,const wchar_t*,bool);
    using Resize=void(__fastcall*)(void*,size_t);using Release=void(__fastcall*)(Record*);
    auto io=reinterpret_cast<BOOL(WINAPI*)(Read,Resize,Release)>(GetProcAddress(module,"DNFLuaTestSkillIO"));
    auto skillRead=reinterpret_cast<BOOL(WINAPI*)(void**,const wchar_t*,const wchar_t*)>(GetProcAddress(module,"DNFLuaTestSkillRead"));
    fixtureSkillRead=skillRead;
    auto applied=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaSkillApplied"));
    auto rejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaSkillRejected"));
    require(io(read,resize,release)!=FALSE,"isolated fixture IO cannot install client hooks");
    auto load=[&](const std::string& body){unsigned expected=gen()+1;script(body.c_str());reload();for(int i=0;i<100 && gen()<expected;i++)Sleep(10);require(gen()==expected,"skill configuration committed");};
    auto modify=[&](const std::string& expected,int before){return "dnf.skill.modify{path='skill/test.skl',expected_sha256='"+expected+"',edits={{at=2,type='int',expect="+std::to_string(before)+",value=42},{at=3,type='float',expect=1.25,value=2.5}}}";};
    auto append=[&](int id){return "dnf.skill.append{index='skill/testskill.lst',id="+std::to_string(id)+",path='skill/new.skl',manifest='clientonly/lua115/test.lst',expected_index_sha256='"+hash(indexData)+"',expected_manifest_sha256='"+hash(manifestData)+"',expected_definition_sha256='"+hash(skill)+"'}";};
    load(modify(hash(skill),10)+"\n"+append(287)+"\nassert(dnf.skill.capabilities().custom_action_callbacks==false)");
    void* result=nullptr;skillRead(&result,L"skill",L"test.skl");auto r=static_cast<Record*>(result);
    require(r && value(r->begin+5)==42 && value(r->begin+10)==0x40200000 && r->cursor==0,"Lua numeric edits consumed before native parsing");release(r);result=nullptr;
    skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==20 && value(r->begin+10)==287 && value(r->begin+15)==2000 && applied()==2,"append preserves existing entries and live-pool reference");release(r);result=nullptr;
    unsigned failures=rejected();missingManifest=true;skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==10 && rejected()==++failures,"missing manifest leaves original index");release(r);result=nullptr;missingManifest=false;
    missingDefinition=true;skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==10 && rejected()==++failures,"missing definition leaves original index");release(r);result=nullptr;missingDefinition=false;
    manifestData[6]^=1;skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==10 && rejected()==++failures,"changed pool reference rejected");release(r);result=nullptr;manifestData[6]^=1;
    load(modify(hash(skill),999));skillRead(&result,L"",L"skill/test.skl");r=static_cast<Record*>(result);
    require(r && value(r->begin+5)==10 && value(r->begin+10)==0x3fa00000 && rejected()==++failures,"one failed edit rolls back every edit");release(r);result=nullptr;
    load(modify(std::string(64,'0'),10));skillRead(&result,L"",L"skill/test.skl");r=static_cast<Record*>(result);
    require(r && value(r->begin+5)==10 && rejected()==++failures,"changed skill body rejected");release(r);result=nullptr;
    load(append(287)+"\n"+append(288));skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==10 && rejected()==++failures,"second failed addition rolls back whole index");release(r);result=nullptr;
    cell(indexData,0,287);cell(indexData,6,2000);load(append(287));skillRead(&result,L"",L"skill/testskill.lst");r=static_cast<Record*>(result);
    require(r && r->end-r->begin==20 && rejected()==++failures,"existing skill ID never overwritten");release(r);result=nullptr;
    unsigned previous=gen();script((append(287)+"\n"+append(287)).c_str());reload();Sleep(350);require(gen()==previous,"duplicate registration rejects complete reload");
    script("dnf.skill.append{index='../bad',id=1.5}");reload();Sleep(350);require(gen()==previous,"invalid path cannot partially replace skill configuration");
    load("dnf.quest_source('115US')");skillRead(&result,L"",L"skill/test.skl");r=static_cast<Record*>(result);require(r && value(r->begin+5)==10,"valid reload can remove prior skill overrides");release(r);result=nullptr;
    require(outstanding==0,"all native record ownership returned after success and rejection");
    auto check=reinterpret_cast<BOOL(WINAPI*)(int,int,BOOL)>(GetProcAddress(module,"DNFLuaTestCheckCast"));
    auto used=reinterpret_cast<BOOL(WINAPI*)(int,int,int,BOOL,BOOL)>(GetProcAddress(module,"DNFLuaTestSkillUsed"));
    auto behaviorDelivered=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaBehaviorDelivered"));
    auto behaviorRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaBehaviorRejected"));
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) assert(e.synthetic and e.job==14 and e.id==287 and e.producer_thread>0); assert(e.phase=='before_native_check' and e.native_result==nil); return false end}");
    require(check(14,287,TRUE)==FALSE,"Lua callback vetoes native cast check");
    unsigned callbacks=behaviorDelivered();require(check(14,288,TRUE)!=FALSE && check(13,287,TRUE)!=FALSE && behaviorDelivered()==callbacks,"unregistered job and skill retain native result");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) return true end}");
    require(check(14,287,FALSE)==FALSE && check(14,287,TRUE)!=FALSE,"script cannot turn native failure into accepted cast");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) return nil end}");
    require(check(14,287,TRUE)!=FALSE && check(14,287,FALSE)==FALSE,"nil callback preserves original result");
    unsigned behaviorErrors=behaviorRejected();
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) error('runtime cast failure') end}");
    require(check(14,287,TRUE)!=FALSE && behaviorRejected()==++behaviorErrors,"callback error retains original cast result");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) return 123 end}");
    require(check(14,287,TRUE)!=FALSE && behaviorRejected()==++behaviorErrors,"invalid callback result retains original cast result");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) while true do end end}");
    require(check(14,287,TRUE)!=FALSE && behaviorRejected()==++behaviorErrors,"runtime callback instruction budget recovers");
    load("dnf.skill.on{job=14,id=287,event='used',handler=function(e) assert(e.synthetic and e.native_arg3==7 and e.native_arg4 and not e.native_arg5); assert(e.phase=='after_native_use'); assert(e.actor==nil and e.pointer==nil) end}");
    callbacks=behaviorDelivered();used(14,287,7,TRUE,FALSE);require(behaviorDelivered()==callbacks+1 && behaviorRejected()==behaviorErrors,"used callback receives values without actor pointers");
    auto behaviorIO=reinterpret_cast<BOOL(WINAPI*)(bool(__fastcall*)(void*,int),void(__fastcall*)(void*,int,int,bool,bool))>(GetProcAddress(module,"DNFLuaTestBehaviorIO"));
    auto nativeCast=reinterpret_cast<BOOL(WINAPI*)(void*,int)>(GetProcAddress(module,"DNFLuaTestNativeCast"));
    auto nativeUsed=reinterpret_cast<BOOL(WINAPI*)(void*,int,int,BOOL,BOOL)>(GetProcAddress(module,"DNFLuaTestNativeUsed"));
    void* vtable[0x2920/8+1]{};vtable[0x12e0/8]=reinterpret_cast<void*>(&fixtureJob);ActorFixture actor{vtable};
    require(behaviorIO(fixtureCast,fixtureUsed)!=FALSE,"fixture-only native behavior IO");
    nativeUsed(&actor,287,7,TRUE,FALSE);
    require(fixtureUsedCalls==1 && fixtureLastID==287 && fixtureLastArg3==7 && fixtureArg4 && !fixtureArg5 && behaviorRejected()==behaviorErrors,"five argument native used call preserved before Lua callback");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) return false end}");
    require(nativeCast(&actor,287)==FALSE && fixtureCastCalls==0 && fixtureQueuedStates==0,"Lua veto prevents native check and queued-state side effects");
    previous=gen();script("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() return true end}; dnf.skill.on{job=14,id=287,event='check_cast',handler=function() return false end}");reload();Sleep(350);
    require(gen()==previous && nativeCast(&actor,287)==FALSE,"invalid behavior reload retains previous callbacks");
    require(fixtureCastCalls==0 && fixtureQueuedStates==0,"retained veto still prevents native side effects");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function(e) assert(e.native_result==nil); return true end}");
    fixtureNativeCast=false;
    require(nativeCast(&actor,287)==FALSE && fixtureCastCalls==1 && fixtureQueuedStates==0,"pre-filter true delegates once and preserves native rejection");
    fixtureNativeCast=true;
    require(nativeCast(&actor,287)!=FALSE && fixtureCastCalls==2 && fixtureQueuedStates==1,"accepted pre-filter invokes native action exactly once");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() return nil end}");
    require(nativeCast(&actor,287)!=FALSE && fixtureCastCalls==3 && fixtureQueuedStates==2,"nil pre-filter delegates to native action once");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() error('pre-filter failed') end}");
    require(nativeCast(&actor,287)!=FALSE && fixtureCastCalls==4 && fixtureQueuedStates==3 && behaviorRejected()==++behaviorErrors,"pre-filter error retains exactly one native call");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() dnf.skill.on{job=14,id=288,event='used',handler=function() end} end}");
    require(nativeCast(&actor,287)!=FALSE && behaviorRejected()==++behaviorErrors,"callbacks cannot mutate registration while executing");
    load("dnf.quest_source('115US')");require(nativeCast(&actor,287)!=FALSE,"valid reload removes old behavior callbacks");
    auto animationIO=reinterpret_cast<BOOL(WINAPI*)(AnimationFixture*(__fastcall*)(AnimationFixture*,const wchar_t*,const wchar_t*,bool,bool),void(__fastcall*)(void*),void(__fastcall*)(void*,AnimationFixture*),int(__fastcall*)(void*))>(GetProcAddress(module,"DNFLuaTestAnimationIO"));
    auto animationProbe=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"DNFLuaTestAnimationProbe"));
    auto animationPlayed=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaAnimationPlayed"));
    auto animationRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaAnimationRejected"));
    require(animationIO(animationLoad,animationRelease,animationSet,animationCount)!=FALSE,"fixture-only animation native IO");
    vtable[0x380/8]=reinterpret_cast<void*>(&animationSet);
    auto animationRule=[&](const std::string& expected){return "dnf.skill.animation{job=14,id=287,expected_frames=8,path='character/priest/test.ani',expected_sha256='"+expected+"'}";};
    std::string animationHandler="dnf.skill.on{job=14,id=287,event='used',handler=function() assert(dnf.skill.play_animation()); local ok=pcall(dnf.skill.play_animation); assert(not ok) end}";
    load(animationRule(hash(skill))+"\n"+animationHandler);
    nativeUsed(&actor,287,7,TRUE,FALSE);
    require(animationPlayed()==1 && animationSetters==1 && animationFactories==1 && animationOutstanding==0 && animationReleases==1 && animationCallOrder,"guarded animation retains job wrapper and transfers ownership exactly once");
    animationProbe();require(animationSetters==1 && animationFactories==2 && animationOutstanding==0 && animationReleases==2,"animation probe releases native object without installing it on actor");
    unsigned animationErrors=animationRejected();
    load(animationRule(std::string(64,'0'))+"\ndnf.skill.on{job=14,id=287,event='used',handler=function() assert(not dnf.skill.play_animation()) end}");
    nativeUsed(&actor,287,7,TRUE,FALSE);
    require(animationRejected()==++animationErrors && animationFactories==2 && animationOutstanding==0,"changed ANI bytes rejected before native factory or setter");
    load(animationRule(hash(skill))+"\ndnf.skill.on{job=14,id=287,event='used',handler=function() assert(not dnf.skill.play_animation()) end}");
    animationNullObject=true;nativeUsed(&actor,287,7,TRUE,FALSE);animationNullObject=false;
    require(animationRejected()==++animationErrors && animationFactories==3 && animationSetters==1 && animationOutstanding==0 && animationReleases==3,"null native animation releases control without actor mutation");
    vtable[0x380/8]=nullptr;nativeUsed(&actor,287,7,TRUE,FALSE);
    require(animationRejected()==++animationErrors && animationFactories==3,"changed actor wrapper rejected before native factory");vtable[0x380/8]=reinterpret_cast<void*>(&animationSet);
    previous=gen();script((animationRule(hash(skill))+"\n"+animationRule(hash(skill))).c_str());reload();Sleep(350);
    require(gen()==previous,"duplicate animation rejects full reload");
    previous=gen();script("dnf.skill.play_animation()");reload();Sleep(350);
    require(gen()==previous && animationSetters==1,"animation cannot execute during configuration or outside native callback");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() local ok=pcall(dnf.skill.play_animation); assert(not ok); return true end}");
    require(nativeCast(&actor,287)!=FALSE && animationSetters==1,"animation cannot mutate actor during pre-cast filter");
    require(animationOutstanding==0 && outstanding==0,"animation and record ownership balanced on every path");
    load(animationRule(hash(skill))+"\ndnf.skill.on{job=14,id=287,event='used',handler=function() assert(not dnf.skill.play_animation()) end}");
    unsigned settersBefore=animationSetters,releasesBefore=animationReleases;
    animationFrames=0;nativeUsed(&actor,287,7,TRUE,FALSE);
    require(animationSetters==settersBefore && animationReleases==releasesBefore+1 && animationOutstanding==0,"empty ANI object rejected and released before actor mutation");
    animationFrames=7;nativeUsed(&actor,287,7,TRUE,FALSE);
    require(animationSetters==settersBefore && animationReleases==releasesBefore+2 && animationOutstanding==0,"native ANI frame mismatch rejects actor mutation and releases ownership");
    animationFrames=8;
    previous=gen();script(("dnf.skill.animation{job=14,id=287,path='character/priest/test.ani',expected_sha256='"+hash(skill)+"',expected_frames=1.5}").c_str());reload();Sleep(350);
    require(gen()==previous,"invalid expected frame count rejects complete reload");
    auto stateIO=reinterpret_cast<BOOL(WINAPI*)(void(__fastcall*)(void*,int,void*,bool),void(__fastcall*)(void*),int(__fastcall*)(void*),AnimationFixture*(__fastcall*)(void*),bool(__fastcall*)(void*))>(GetProcAddress(module,"DNFLuaTestStateIO"));
    auto nativeStateSet=reinterpret_cast<BOOL(WINAPI*)(void*,int,void*,BOOL)>(GetProcAddress(module,"DNFLuaTestNativeStateSet"));
    fixtureInvokeStateProc=reinterpret_cast<BOOL(WINAPI*)(void*)>(GetProcAddress(module,"DNFLuaTestNativeStateProc"));
    auto stateDelivered=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaStateDelivered"));
    auto stateRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaStateRejected"));
    require(stateIO(fixtureStateSet,fixtureStateProc,fixtureStateQuery,fixtureAnimationQuery,fixtureAnimationEnded)!=FALSE,"fixture-only state IO");
    vtable[0x218/8]=reinterpret_cast<void*>(&fixtureStateQuery);
    load("assert(dnf.skill.capabilities().native_state_callbacks); dnf.skill.state{job=14,id=287,state=501,on_set=function(e) assert(e.synthetic and e.id==287 and e.job==14 and e.event=='set_state' and e.phase=='after_native_state_callback'); assert(e.requested_state==501 and e.state==501 and e.current_state==900 and e.parameters_present and e.native_flag); assert(e.animation_present and not e.animation_ended and e.actor==nil and e.parameters==nil and e.producer_thread>0) end,on_proc=function(e) assert(e.event=='proc_state' and e.phase=='after_native_state_proc' and e.current_state==501 and e.state==501); assert(e.animation_present and not e.animation_ended and e.requested_state==nil and e.native_flag==nil) end}");
    int parameter=123;unsigned statesBefore=stateDelivered(),stateErrors=stateRejected();
    nativeStateSet(&actor,501,&parameter,TRUE);
    require(fixtureStateSetCalls==1 && fixtureRequested==501 && fixtureParameters==&parameter && fixtureStateFlag && stateDelivered()==statesBefore+1 && stateRejected()==stateErrors,"state set preserves four native arguments and reports requested/current separately after original callback");
    fixtureState=500;fixtureProcSets501=true;fixtureInvokeStateProc(&actor);fixtureProcSets501=false;
    require(fixtureStateProcCalls==1 && stateDelivered()==statesBefore+2 && stateRejected()==stateErrors,"state proc invokes native update before thread-bound Lua callback");
    fixtureState=502;fixtureInvokeStateProc(&actor);nativeStateSet(&actor,502,nullptr,FALSE);
    require(fixtureStateProcCalls==2 && fixtureStateSetCalls==2 && stateDelivered()==statesBefore+2,"unregistered states leave original set/proc untouched");
    actor.job=13;fixtureState=501;fixtureInvokeStateProc(&actor);actor.job=14;
    require(fixtureStateProcCalls==3 && stateDelivered()==statesBefore+2,"other jobs retain native proc without female priest callbacks");
    vtable[0x218/8]=nullptr;fixtureInvokeStateProc(&actor);vtable[0x218/8]=reinterpret_cast<void*>(&fixtureStateQuery);
    require(fixtureStateProcCalls==4 && stateDelivered()==statesBefore+2,"changed actor state getter rejects Lua delivery after preserving native proc");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function(e) assert(e.animation_present and e.animation_ended) end}");
    fixtureANIEnded=true;releasesBefore=animationReleases;fixtureInvokeStateProc(&actor);fixtureANIEnded=false;
    require(stateDelivered()==statesBefore+3 && stateRejected()==stateErrors && animationReleases==releasesBefore && fixtureEndedCalls>0,"borrowed current animation is queried synchronously and never released");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function(e) assert(not e.animation_present and not e.animation_ended) end}");
    int endedBefore=fixtureEndedCalls;fixtureANIAbsent=true;fixtureInvokeStateProc(&actor);fixtureANIAbsent=false;
    require(stateDelivered()==statesBefore+4 && stateRejected()==stateErrors && fixtureEndedCalls==endedBefore,"absent current ANI does not call native ended query");
    load(animationRule(hash(skill))+"\ndnf.skill.state{job=14,id=287,state=501,on_set=function(e) assert(e.current_state==900); assert(dnf.skill.play_animation()); assert(not pcall(dnf.skill.play_animation)) end,on_proc=function() error('recursive Lua callback must be skipped') end}");
    animationNestedState=true;int procsBefore=fixtureStateProcCalls;settersBefore=animationSetters;releasesBefore=animationReleases;
    nativeStateSet(&actor,501,nullptr,FALSE);animationNestedState=false;
    require(animationSetters==settersBefore+1 && animationReleases==releasesBefore+1 && animationOutstanding==0 && fixtureStateProcCalls==procsBefore+1 && stateDelivered()==statesBefore+5 && stateRejected()==stateErrors,"state callback applies animation once and nested native proc preserves original without entering locked Lua recursively");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function() while true do end end}");
    fixtureState=501;procsBefore=fixtureStateProcCalls;fixtureInvokeStateProc(&actor);
    require(fixtureStateProcCalls==procsBefore+1 && stateRejected()==++stateErrors,"state callback instruction budget cannot suppress native proc");
    previous=gen();script("dnf.skill.state{job=14,id=287,state=501,on_proc=function() end}; dnf.skill.state{job=14,id=288,state=501,on_set=function() end}");reload();Sleep(350);
    require(gen()==previous,"two skills cannot own the same job/state pair in a reload");
    procsBefore=fixtureStateProcCalls;fixtureInvokeStateProc(&actor);
    require(fixtureStateProcCalls==procsBefore+1 && stateRejected()==++stateErrors,"failed state reload retains the previous callbacks");
    previous=gen();script("dnf.skill.state{job=14,id=287,state=-1,on_proc=function() end}");reload();Sleep(350);require(gen()==previous,"invalid state rejects complete reload");
    script("dnf.skill.state{job=14,id=287,state=501}");reload();Sleep(350);require(gen()==previous,"state without callbacks rejects complete reload");
    script("dnf.skill.state{job=14,id=512,state=501,on_proc=function() end}");reload();Sleep(350);require(gen()==previous,"female priest state callback obeys verified native skill ID limit");
    auto oversizedAppend=append(512);oversizedAppend.replace(oversizedAppend.find("testskill.lst"),13,"atpriestskill.lst");script(oversizedAppend.c_str());reload();Sleep(350);
    require(gen()==previous,"female priest appended skill ID above native lookup limit cannot publish");
    load("dnf.quest_source('115US')");statesBefore=stateDelivered();fixtureInvokeStateProc(&actor);nativeStateSet(&actor,501,nullptr,FALSE);
    require(stateDelivered()==statesBefore,"valid reload removes previous state callbacks");
    require(animationOutstanding==0 && outstanding==0,"state callbacks retain animation and record ownership balance");
    auto requestIO=reinterpret_cast<BOOL(WINAPI*)(void(__fastcall*)(void*,int,int,bool),void*)>(GetProcAddress(module,"DNFLuaTestStateRequestIO"));
    auto stateRequested=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaStateRequested"));
    auto requestRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaStateRequestRejected"));
    require(requestIO(fixtureRequest,reinterpret_cast<void*>(&fixtureRequest))!=FALSE,"fixture-only native state request IO");
    vtable[0x2920/8]=reinterpret_cast<void*>(&fixtureRequest);
    std::string requestRule="dnf.skill.state{job=14,id=287,state=501,on_proc=function() end}";
    std::string requestHandler="dnf.skill.on{job=14,id=287,event='used',handler=function() assert(dnf.skill.request_state(501)); assert(not pcall(dnf.skill.request_state,501)) end}";
    load(requestRule+"\n"+requestHandler);fixtureState=900;unsigned requestsBefore=stateRequested(),requestErrors=requestRejected();
    nativeUsed(&actor,287,7,TRUE,FALSE);
    require(fixtureRequestCalls==1 && fixtureRequestState==501 && fixtureRequestParam==0 && !fixtureRequestFlag && stateRequested()==requestsBefore+1 && fixtureState==900,"request preserves exact wrapper arguments without claiming an immediate state transition");
    load(requestRule+"\ndnf.skill.on{job=14,id=287,event='used',handler=function() assert(not pcall(dnf.skill.request_state,502)); assert(not pcall(dnf.skill.request_state,0)); assert(not pcall(dnf.skill.request_state,-1)); assert(not pcall(dnf.skill.request_state,1.5)); assert(not pcall(dnf.skill.request_state,'501')); assert(not pcall(dnf.skill.request_state,2147483648)) end}");
    nativeUsed(&actor,287,7,TRUE,FALSE);
    require(fixtureRequestCalls==1,"undeclared idle/other state, negative, fractional, string and oversized requests do not invoke native code");
    load("dnf.skill.state{job=14,id=288,state=502,on_proc=function() end}; dnf.skill.on{job=14,id=287,event='used',handler=function() assert(not pcall(dnf.skill.request_state,502)) end}");
    nativeUsed(&actor,287,7,TRUE,FALSE);require(fixtureRequestCalls==1,"a skill cannot request a state owned by another skill");
    load(requestRule+"\ndnf.skill.on{job=14,id=287,event='used',handler=function() assert(not dnf.skill.request_state(501)); assert(not pcall(dnf.skill.request_state,501)) end}");
    vtable[0x2920/8]=nullptr;nativeUsed(&actor,287,7,TRUE,FALSE);vtable[0x2920/8]=reinterpret_cast<void*>(&fixtureRequest);
    require(fixtureRequestCalls==1 && requestRejected()==++requestErrors,"changed actor queue dispatcher rejects mutation and consumes its single attempt");
    vtable[0x218/8]=nullptr;nativeUsed(&actor,287,7,TRUE,FALSE);vtable[0x218/8]=reinterpret_cast<void*>(&fixtureStateQuery);
    require(fixtureRequestCalls==1 && requestRejected()==++requestErrors,"changed current-state getter rejects state requests");
    load("dnf.skill.on{job=14,id=287,event='check_cast',handler=function() assert(not pcall(dnf.skill.request_state,501)); return true end}");
    require(nativeCast(&actor,287)!=FALSE && fixtureRequestCalls==1,"pre-cast filters cannot request state changes");
    previous=gen();script("dnf.skill.request_state(501)");reload();Sleep(350);require(gen()==previous && fixtureRequestCalls==1,"configuration cannot request state changes");
    load(requestRule+"\n"+requestHandler);fixtureRequestNested=true;statesBefore=stateDelivered();procsBefore=fixtureStateProcCalls;
    nativeUsed(&actor,287,7,TRUE,FALSE);fixtureRequestNested=false;
    require(fixtureRequestCalls==2 && fixtureStateProcCalls==procsBefore+1 && stateDelivered()==statesBefore,"nested native proc survives a state request without re-entering the Lua VM");
    load("dnf.skill.state{job=14,id=287,state=501,on_set=function() assert(dnf.skill.request_state(501)) end,on_proc=function() assert(dnf.skill.request_state(501)) end}");
    nativeStateSet(&actor,501,nullptr,FALSE);fixtureState=501;fixtureInvokeStateProc(&actor);
    require(fixtureRequestCalls==4 && stateRequested()==requestsBefore+4,"set/proc callbacks can request their own declared state on the calling thread");
    load("dnf.quest_source('115US')");nativeUsed(&actor,287,7,TRUE,FALSE);
    require(fixtureRequestCalls==4,"valid reload removes the old request-capable callbacks");
    auto attackIO=reinterpret_cast<BOOL(WINAPI*)(void*(__fastcall*)(void*,int),void*(__fastcall*)(void*,int),void*)>(GetProcAddress(module,"DNFLuaTestAttackIO"));
    auto nativeAttack=reinterpret_cast<void*(WINAPI*)(void*,int)>(GetProcAddress(module,"DNFLuaTestNativeAttack"));
    auto attackSelected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaAttackSelected"));
    auto attackRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaAttackRejected"));
    require(attackIO(fixtureDefaultAttack,fixtureCustomAttack,reinterpret_cast<void*>(&fixtureDefaultAttack))!=FALSE,"fixture-only borrowed attack IO");
    alignas(16) unsigned char attackActor[0xe98]{};
    *reinterpret_cast<void***>(attackActor)=vtable;*reinterpret_cast<int*>(attackActor+8)=14;
    auto attackVector=reinterpret_cast<uintptr_t*>(attackActor+0xe80);
    attackVector[0]=reinterpret_cast<uintptr_t>(fixtureAttackValues.data());attackVector[1]=attackVector[2]=attackVector[0]+fixtureAttackValues.size();
    vtable[0xfb8/8]=reinterpret_cast<void*>(&fixtureCustomAttack);vtable[0x16b0/8]=reinterpret_cast<void*>(&fixtureDefaultAttack);
    std::string attackDeclaration="dnf.skill.attack{job=14,id=287,state=501,custom_index=1,path='character/priest/test.atk',expected_sha256='"+hash(skill)+"',expected_character_sha256='"+hash(skill)+"',expected_custom_data_sha256='"+hash(skill)+"'}";
    std::string attackOwner="dnf.skill.state{job=14,id=287,state=501,on_proc=function() error('borrowed query cannot reenter Lua') end}";
    auto attackSources=[&](){Record* source=nullptr;require(skillRead(reinterpret_cast<void**>(&source),L"",L"character/priest/atpriest.chr"),"observe scoped character source");release(source);source=nullptr;require(skillRead(reinterpret_cast<void**>(&source),L"",L"character/priest/atpriestcustomdata.chr"),"observe scoped custom-data source");release(source);source=nullptr;require(skillRead(reinterpret_cast<void**>(&source),L"",L"character/priest/test.atk"),"observe scoped ATK source");release(source);};
    load(attackOwner+"\n"+attackDeclaration);fixtureState=501;
    auto nativeFallback=reinterpret_cast<void*>(static_cast<uintptr_t>(0x98765000));
    require(nativeAttack(attackActor,17)==nativeFallback && fixtureAttackDefaults==1 && fixtureAttackInput==17 && fixtureAttackCustoms==0,"unobserved source retains original default getter and exact input once");
    attackSources();unsigned selectedBefore=attackSelected();
    require(nativeAttack(attackActor,18)==fixtureAttackValues.data()+0x410 && fixtureAttackDefaults==1 && fixtureAttackCustoms==1 && fixtureAttackIndex==1 && attackSelected()==selectedBefore+1,"state selection returns the exact actor-owned borrowed ATK without allocating or freeing it");
    fixtureState=502;require(nativeAttack(attackActor,19)==nativeFallback && fixtureAttackDefaults==2 && fixtureAttackInput==19,"other states preserve the native default getter");fixtureState=501;
    *reinterpret_cast<int*>(attackActor+8)=3;require(nativeAttack(attackActor,20)==nativeFallback && fixtureAttackCustoms==1,"other professions do not use female priest attack selection");*reinterpret_cast<int*>(attackActor+8)=14;
    vtable[0xfb8/8]=nullptr;require(nativeAttack(attackActor,21)==nativeFallback && fixtureAttackCustoms==1,"changed custom getter falls back without querying it");vtable[0xfb8/8]=reinterpret_cast<void*>(&fixtureCustomAttack);
    vtable[0x16b0/8]=nullptr;require(nativeAttack(attackActor,22)==nativeFallback && fixtureAttackCustoms==1,"changed default wrapper preserves original input");vtable[0x16b0/8]=reinterpret_cast<void*>(&fixtureDefaultAttack);
    vtable[0x218/8]=nullptr;require(nativeAttack(attackActor,23)==nativeFallback && fixtureAttackCustoms==1,"changed state getter rejects attack selection");vtable[0x218/8]=reinterpret_cast<void*>(&fixtureStateQuery);
    auto savedEnd=attackVector[1],savedCapacity=attackVector[2];unsigned attackErrors=attackRejected();
    attackVector[1]=attackVector[0]+0x410;require(nativeAttack(attackActor,24)==nativeFallback && fixtureAttackCustoms==1 && attackRejected()==++attackErrors,"index beyond actual loaded custom vector never enters the unchecked native getter");attackVector[1]=savedEnd;
    attackVector[2]=attackVector[0];require(nativeAttack(attackActor,25)==nativeFallback && fixtureAttackCustoms==1 && attackRejected()==++attackErrors,"inconsistent vector capacity preserves native default");attackVector[2]=savedCapacity;
    attackVector[1]--;require(nativeAttack(attackActor,26)==nativeFallback && fixtureAttackCustoms==1 && attackRejected()==++attackErrors,"misaligned native ATK vector span is rejected");attackVector[1]=savedEnd;
    fixtureAttackWrong=true;require(nativeAttack(attackActor,27)==nativeFallback && fixtureAttackCustoms==2 && attackRejected()==++attackErrors,"borrowed getter result must equal the validated actor-owned slot");fixtureAttackWrong=false;
    fixtureAttackNested=true;statesBefore=stateDelivered();procsBefore=fixtureStateProcCalls;
    require(nativeAttack(attackActor,28)==fixtureAttackValues.data()+0x410 && fixtureStateProcCalls==procsBefore+1 && stateDelivered()==statesBefore,"nested native state update preserves original but skips locked Lua during the attack query");fixtureAttackNested=false;
    fixtureAttackReadSource=true;require(nativeAttack(attackActor,28)==fixtureAttackValues.data()+0x410 && outstanding==0,"native resource read inside a locked selection does not reenter its source observer lock");fixtureAttackReadSource=false;
    previous=gen();script((attackDeclaration).c_str());reload();Sleep(350);require(gen()==previous,"attack declaration without matching prior state owner rejects reload");
    auto invalidIndex=attackDeclaration;invalidIndex.replace(invalidIndex.find("custom_index=1"),14,"custom_index=-1");script((attackOwner+"\n"+invalidIndex).c_str());reload();Sleep(350);require(gen()==previous,"negative custom index cannot reach a native getter that lacks its own lower bound");
    auto duplicateAttack=attackOwner+"\n"+attackDeclaration+"\n"+attackDeclaration;script(duplicateAttack.c_str());reload();Sleep(350);require(gen()==previous,"duplicate attack state rejects complete reload");
    require(nativeAttack(attackActor,29)==fixtureAttackValues.data()+0x410,"failed attack reload retains previous observed rule");
    load(attackOwner+"\n"+attackDeclaration);require(nativeAttack(attackActor,30)==nativeFallback,"valid reload resets source observations rather than assuming cached objects were rebuilt");
    attackSources();auto priorCell=skill[1];skill[1]^=1;Record* changedSource=nullptr;skillRead(reinterpret_cast<void**>(&changedSource),L"",L"character/priest/test.atk");release(changedSource);skill[1]=priorCell;
    require(nativeAttack(attackActor,31)==nativeFallback,"observed ATK source hash change disables selection");
    attackSources();require(nativeAttack(attackActor,32)==fixtureAttackValues.data()+0x410 && outstanding==0 && animationOutstanding==0,"matching source observations restore selection without retaining record or animation ownership");
    skill[1]^=1;changedSource=nullptr;skillRead(reinterpret_cast<void**>(&changedSource),L"",L"character/priest/atpriestcustomdata.chr");release(changedSource);skill[1]^=1;
    require(nativeAttack(attackActor,33)==nativeFallback,"changed custom-data source rejects previously observed attack selection");
    auto highIndex=attackDeclaration;highIndex.replace(highIndex.find("custom_index=1"),14,"custom_index=229");
    load(attackOwner+"\n"+highIndex);attackSources();
    fixtureAttackValues.resize(0x410*230);attackVector[0]=reinterpret_cast<uintptr_t>(fixtureAttackValues.data());attackVector[1]=attackVector[2]=attackVector[0]+fixtureAttackValues.size();
    require(nativeAttack(attackActor,34)==fixtureAttackValues.data()+0x410*229 && fixtureAttackIndex==229,"real source Uppercut index229 is bounded by the actual actor-owned vector, not callback count128");
    auto tooHigh=highIndex;tooHigh.replace(tooHigh.find("custom_index=229"),16,"custom_index=1024");previous=gen();script((attackOwner+"\n"+tooHigh).c_str());reload();Sleep(350);
    require(gen()==previous,"custom index1024 rejects complete reload at the native vector bound");
    load("dnf.quest_source('115US')");int customBefore=fixtureAttackCustoms;require(nativeAttack(attackActor,35)==nativeFallback && fixtureAttackCustoms==customBefore,"valid empty reload removes previous native attack selection");
    // These fixtures prove bridge control flow and ownership only. They do not
    // stand in for the PE's learning, cooldown, resource or network consumers.
    auto transitionIO=reinterpret_cast<BOOL(WINAPI*)(void(__fastcall*)(void*,int,void*,bool,bool))>(GetProcAddress(module,"DNFLuaTestStateTransitionIO"));
    auto nativeTransition=reinterpret_cast<BOOL(WINAPI*)(void*,int,void*,BOOL,BOOL)>(GetProcAddress(module,"DNFLuaTestNativeStateTransition"));
    require(transitionIO(fixtureTransition)!=FALSE,"fixture-only complete five-argument transition binding");
    auto castIO=reinterpret_cast<BOOL(WINAPI*)(CallbackResult*(__fastcall*)(CallbackResult*,const wchar_t*),bool(__fastcall*)(void*,int),void*,void*,void*,bool(__fastcall*)(void*,int))>(GetProcAddress(module,"DNFLuaTestCastIO"));
    fixtureLookupCall=reinterpret_cast<CallbackResult*(WINAPI*)(CallbackResult*,const wchar_t*)>(GetProcAddress(module,"DNFLuaTestLookup"));fixtureNativeCastCall=nativeCast;
    auto castRequests=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaCastRequested"));
    auto castRejects=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaCastRejected"));
    require(castIO(fixtureLookup,fixturePermit,reinterpret_cast<void*>(&fixturePermit),reinterpret_cast<void*>(&fixtureSkillData),reinterpret_cast<void*>(&fixtureCast),fixtureVacancy)!=FALSE,"fixture-only missing-callback contract bindings");
    vtable[0x2048/8]=reinterpret_cast<void*>(&fixtureSkillData);vtable[0x2198/8]=reinterpret_cast<void*>(&fixturePermit);vtable[0x2408/8]=reinterpret_cast<void*>(&fixtureCast);
    std::string castOwner="dnf.skill.state{job=14,id=287,state=501,on_proc=function() end}";
    std::string castDeclaration="dnf.skill.cast{job=14,id=287,state=501,path='skill/atpriest/test.skl',callback='checkExecutableSkill_Test',expected_sha256='"+hash(skill)+"'}";
    load(castOwner+"\n"+castDeclaration+"\nassert(dnf.skill.capabilities().missing_native_cast_registration and dnf.skill.capabilities().cast_registration_api_available)");
    fixtureUseLookup=true;fixtureNativeCast=false;fixtureMissingCallback=true;fixturePermitResult=true;
    int priorRequests=fixtureRequestCalls,priorCasts=fixtureCastCalls,priorLookups=fixtureLookupCalls,priorUses=fixtureUsedCalls;
    unsigned castRequestsBefore=castRequests();
    require(nativeCast(&actor,287)!=FALSE && fixtureCastCalls==priorCasts+1 && fixtureLookupCalls==priorLookups+1 && fixturePermitCalls==1 && fixturePermitID==287 && fixtureRequestCalls==priorRequests+1 && fixtureRequestState==501 && fixtureRequestParam==0 && !fixtureRequestFlag && castRequests()==castRequestsBefore+1 && fixtureUsedCalls==priorUses,"missing-only callback invokes original checker, native permit and null-parameter state request once; no extra used call");
    CallbackResult outside{};fixtureLookupCall(&outside,fixtureCallbackName);require(outside.missing && outside.function==nullptr && fixturePermitCalls==1,"global lookup outside the current natural cast cannot inject a callback");
    fixturePermitResult=false;unsigned castErrors=castRejects();
    require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2 && fixtureRequestCalls==priorRequests+1 && castRejects()==++castErrors,"native permit false is final and cannot enqueue a state");fixturePermitResult=true;
    fixtureMissingCallback=false;int existingBefore=fixtureExistingCalls;
    require(nativeCast(&actor,287)==FALSE && fixtureExistingCalls==existingBefore+1 && fixturePermitCalls==2 && fixtureRequestCalls==priorRequests+1,"existing native callback false is retained without replacing it or spending again");
    fixtureNativeCast=true;require(nativeCast(&actor,287)!=FALSE && fixtureExistingCalls==existingBefore+2 && fixturePermitCalls==2,"existing native callback true also bypasses missing-handler bridge");fixtureMissingCallback=true;fixtureNativeCast=false;
    fixtureCallbackName=L"checkExecutableSkill_test";require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2,"callback name comparison preserves exact native case");fixtureCallbackName=L"checkExecutableSkill_Test";
    require(nativeCast(&actor,288)==FALSE && fixturePermitCalls==2,"unregistered skill id does not receive another skill's missing callback");
    actor.job=3;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2,"unregistered profession does not enter the cast permit wrapper");actor.job=14;
    fixtureSkillMissing=true;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2,"native missing-SKL early return remains unchanged");fixtureSkillMissing=false;
    fixtureStateVacant=false;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2 && castRejects()==++castErrors,"occupied native state is rejected before any permit or resource attempt");fixtureStateVacant=true;
    for(size_t slot:{size_t(0x2048/8),size_t(0x2198/8),size_t(0x2408/8),size_t(0x2920/8)}){auto original=vtable[slot];vtable[slot]=nullptr;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2,"changed actor contract slot preserves original missing-handler failure");vtable[slot]=original;}
    missingDefinition=true;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2 && outstanding==0 && castRejects()==++castErrors,"missing declared SKL prevents spending and releases resource ownership");missingDefinition=false;
    skill[1]^=1;require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==2 && outstanding==0 && castRejects()==++castErrors,"changed declared SKL hash prevents spending");skill[1]^=1;
    fixtureLookupTwice=true;require(nativeCast(&actor,287)!=FALSE && fixturePermitCalls==3 && fixtureRequestCalls==priorRequests+2,"second native lookup in the same check cannot spend or enqueue twice");fixtureLookupTwice=false;
    fixturePermitNested=true;int nestedCastBefore=fixtureCastCalls;
    require(nativeCast(&actor,287)!=FALSE && fixturePermitCalls==4 && fixtureRequestCalls==priorRequests+3 && fixtureCastCalls==nestedCastBefore+2,"nested native cast runs its checker but cannot open another missing-handler permit attempt");fixturePermitNested=false;
    load(castOwner+"\n"+castDeclaration+"\ndnf.skill.on{job=14,id=287,event='check_cast',handler=function() return false end}");
    priorCasts=fixtureCastCalls;require(nativeCast(&actor,287)==FALSE && fixtureCastCalls==priorCasts && fixturePermitCalls==4,"Lua pre-filter veto runs before the native checker and before permit side effects");
    load(castOwner+"\n"+castDeclaration);previous=gen();script((castOwner+"\n"+castDeclaration+"\n"+castDeclaration).c_str());reload();Sleep(350);require(gen()==previous && nativeCast(&actor,287)!=FALSE && fixturePermitCalls==5,"duplicate cast declaration rejects reload and retains the previous guarded cast");
    previous=gen();script(castDeclaration.c_str());reload();Sleep(350);require(gen()==previous,"cast declaration requires a prior state owner in the same generation");
    auto malformedCast=castDeclaration;malformedCast.replace(malformedCast.find("checkExecutableSkill_Test"),25,"checkExecutableSkill_Te.st");script((castOwner+"\n"+malformedCast).c_str());reload();Sleep(350);require(gen()==previous,"callback punctuation rejects complete cast reload");
    load("dnf.quest_source('115US')");require(nativeCast(&actor,287)==FALSE && fixturePermitCalls==5,"valid empty reload removes missing-handler casting");fixtureUseLookup=false;fixtureNativeCast=true;
    auto attackSetterIO=reinterpret_cast<BOOL(WINAPI*)(void(__fastcall*)(void*,void*))>(GetProcAddress(module,"DNFLuaTestAttackSetterIO"));
    auto attackApplied=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaAttackApplied"));
    require(attackSetterIO(fixtureAttackSetter)!=FALSE,"fixture-only native ATK setter binding");vtable[0x9c0/8]=reinterpret_cast<void*>(&fixtureAttackSetter);
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function() assert(dnf.skill.apply_attack()); assert(not pcall(dnf.skill.apply_attack)) end}\n"+attackDeclaration);attackSources();fixtureState=501;
    unsigned appliedBefore=attackApplied();fixtureInvokeStateProc(attackActor);
    require(fixtureAttackSetters==1 && fixtureAppliedAttack==fixtureAttackValues.data()+0x410 && attackApplied()==appliedBefore+1,"state-owned attack installation passes only the validated borrowed slot once to the native setter");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function() assert(not dnf.skill.apply_attack()) end}\n"+attackDeclaration);fixtureInvokeStateProc(attackActor);
    require(fixtureAttackSetters==1,"unobserved source cannot install an attack even from its state callback");attackSources();
    vtable[0x9c0/8]=nullptr;fixtureInvokeStateProc(attackActor);vtable[0x9c0/8]=reinterpret_cast<void*>(&fixtureAttackSetter);require(fixtureAttackSetters==1,"changed native attack setter prevents installation");
    load("dnf.skill.state{job=14,id=287,state=501,on_set=function() assert(not dnf.skill.apply_attack()) end}\n"+attackDeclaration);attackSources();nativeStateSet(attackActor,501,nullptr,FALSE);
    require(fixtureState==900 && fixtureAttackSetters==1,"requested state differing from current native state cannot install its attack");
    load("dnf.skill.on{job=14,id=287,event='used',handler=function() assert(not pcall(dnf.skill.apply_attack)) end}");nativeUsed(attackActor,287,7,TRUE,FALSE);require(fixtureAttackSetters==1,"used callback has no state attack installation authority");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function() assert(dnf.skill.apply_attack()) end}\n"+attackDeclaration);attackSources();fixtureState=501;fixtureAttackSetterNested=true;statesBefore=stateDelivered();procsBefore=fixtureStateProcCalls;fixtureInvokeStateProc(attackActor);fixtureAttackSetterNested=false;
    require(fixtureAttackSetters==2 && fixtureStateProcCalls==procsBefore+2 && stateDelivered()==statesBefore+1,"native setter's nested proc preserves native behavior without recursively entering Lua");
    auto finishIO=reinterpret_cast<BOOL(WINAPI*)(void(__fastcall*)(void*,int),void*)>(GetProcAddress(module,"DNFLuaTestFinishIO"));require(finishIO(fixtureFinish,reinterpret_cast<void*>(&fixtureControl))!=FALSE,"fixture-only native exit helper binding");vtable[0x570/8]=reinterpret_cast<void*>(&fixtureControl);
    fixtureANIAbsent=false;fixtureANIEnded=false;fixtureState=501;
    load("dnf.skill.state{job=14,id=287,state=501,native_finish=true,on_proc=function() assert(not dnf.skill.finish_state()); assert(not pcall(dnf.skill.finish_state)) end}");fixtureInvokeStateProc(attackActor);require(fixtureFinishCalls==0,"unfinished native animation cannot request exit and consumes one attempt");
    fixtureANIAbsent=true;fixtureInvokeStateProc(attackActor);require(fixtureFinishCalls==0,"missing borrowed native animation cannot request exit");fixtureANIAbsent=false;
    load("dnf.skill.state{job=14,id=287,state=501,native_finish=true,on_proc=function() assert(dnf.skill.finish_state()); assert(not pcall(dnf.skill.request_state,501)) end}");fixtureANIEnded=true;fixtureInvokeStateProc(attackActor);require(fixtureFinishCalls==1 && fixtureFinishParam==0,"ended animation with state opt-in invokes native exit helper once and shares the state-request attempt limit");
    load("dnf.skill.state{job=14,id=287,state=501,on_proc=function() assert(not dnf.skill.finish_state()) end}");fixtureInvokeStateProc(attackActor);require(fixtureFinishCalls==1,"state without explicit native_finish permission cannot request native exit");
    load("dnf.skill.state{job=14,id=287,state=501,native_finish=true,on_set=function() assert(not dnf.skill.finish_state()) end}");nativeStateSet(attackActor,501,nullptr,FALSE);require(fixtureFinishCalls==1,"state-set request is not authority to finish a different current native state");
    load("dnf.skill.state{job=14,id=287,state=501,native_finish=true,on_proc=function() assert(not dnf.skill.finish_state()) end}");fixtureState=501;vtable[0x570/8]=nullptr;fixtureInvokeStateProc(attackActor);vtable[0x570/8]=reinterpret_cast<void*>(&fixtureControl);require(fixtureFinishCalls==1,"changed local-control query prevents native exit helper call");
    load("dnf.skill.on{job=14,id=287,event='used',handler=function() assert(not pcall(dnf.skill.finish_state)) end}");nativeUsed(attackActor,287,7,TRUE,FALSE);require(fixtureFinishCalls==1,"used callbacks cannot finish state");
    previous=gen();script("dnf.skill.state{job=14,id=287,state=501,native_finish='true',on_proc=function() end}");reload();Sleep(350);require(gen()==previous,"native_finish must be an explicit boolean");
    require(outstanding==0 && animationOutstanding==0,"new cast, attack and finish paths retain no native record or animation ownership");
    load("dnf.skill.state{job=14,id=287,state=501,on_enter=function(e) assert(e.synthetic and e.event=='enter_state' and e.phase=='after_native_state_transition' and e.current_state==501 and e.requested_state==501 and e.native_flag and not e.native_arg5 and e.parameters_present); assert(dnf.skill.apply_attack()) end}\n"+attackDeclaration);attackSources();fixtureState=0;statesBefore=stateDelivered();int entryAttackSettersBefore=fixtureAttackSetters;int transitionMarker=42;
    nativeTransition(attackActor,501,&transitionMarker,TRUE,FALSE);
    require(fixtureTransitions==1 && fixtureTransitionState==501 && fixtureTransitionParams==&transitionMarker && fixtureTransitionFlag && !fixtureTransitionArg5 && fixtureState==501 && stateDelivered()==statesBefore+1 && fixtureAttackSetters==entryAttackSettersBefore+1,"entry callback runs after native transition commit, preserves all five arguments and installs the current state's ATK");
    fixtureTransitionAccept=false;fixtureState=0;statesBefore=stateDelivered();nativeTransition(attackActor,501,nullptr,FALSE,TRUE);fixtureTransitionAccept=true;require(fixtureTransitions==2 && fixtureTransitionArg5 && stateDelivered()==statesBefore && fixtureAttackSetters==entryAttackSettersBefore+1,"rejected native target does not emit a state-entry callback or mutate an attack");
    load("dnf.skill.state{job=14,id=287,state=501,on_enter=function() error('entry failed') end}");unsigned entryErrors=stateRejected();nativeTransition(attackActor,501,nullptr,FALSE,FALSE);require(fixtureTransitions==3 && fixtureState==501 && stateRejected()==entryErrors+1,"entry Lua error cannot undo or suppress the completed native transition");
    load("dnf.skill.state{job=14,id=287,state=501,on_enter=function() assert(dnf.skill.play_animation()) end}\n"+animationRule(hash(skill)));int animationBefore=animationSetters;nativeTransition(attackActor,501,nullptr,FALSE,FALSE);require(fixtureTransitions==4 && animationSetters==animationBefore+1 && animationOutstanding==0,"entry installs animation once after commit with native ownership returned");
    load("dnf.quest_source('115US')");statesBefore=stateDelivered();nativeTransition(attackActor,501,nullptr,FALSE,FALSE);require(fixtureTransitions==5 && stateDelivered()==statesBefore,"valid empty reload removes previous state-entry callbacks");
    auto stateVacant=reinterpret_cast<BOOL(WINAPI*)(void*,int)>(GetProcAddress(module,"DNFLuaTestStateNameVacant"));
    alignas(8) unsigned char stateHead[0x30]{},stateNode[0x30]{},stateLeft[0x30]{};uintptr_t stateMap[2]{reinterpret_cast<uintptr_t>(stateHead),0};stateHead[0x19]=1;*reinterpret_cast<void**>(stateHead+8)=stateHead;
    require(stateVacant(stateMap,501)!=FALSE && stateMap[1]==0,"native state-name tree vacancy check reads an empty tree without inserting");
    stateMap[1]=1;*reinterpret_cast<void**>(stateHead+8)=stateNode;*reinterpret_cast<void**>(stateNode)=stateHead;*reinterpret_cast<void**>(stateNode+0x10)=stateHead;*reinterpret_cast<int*>(stateNode+0x20)=501;*reinterpret_cast<void**>(stateNode+0x28)=reinterpret_cast<void*>(1);
    require(stateVacant(stateMap,501)==FALSE && stateVacant(stateMap,502)!=FALSE,"native state-name tree detects an existing handler and permits an absent key");
    *reinterpret_cast<void**>(stateNode+0x28)=nullptr;require(stateVacant(stateMap,501)!=FALSE,"native null-name map entry follows the native dispatcher's no-handler branch");
    stateMap[1]=2;*reinterpret_cast<void**>(stateNode)=stateLeft;*reinterpret_cast<void**>(stateLeft)=stateHead;*reinterpret_cast<void**>(stateLeft+0x10)=stateHead;*reinterpret_cast<int*>(stateLeft+0x20)=400;*reinterpret_cast<void**>(stateLeft+0x28)=reinterpret_cast<void*>(1);
    require(stateVacant(stateMap,400)==FALSE && stateVacant(stateMap,399)!=FALSE,"native state-name tree checks the signed ordered left branch");
    *reinterpret_cast<void**>(stateLeft)=stateLeft;require(stateVacant(stateMap,399)==FALSE,"cyclic state-name tree stops at the declared node bound");stateMap[1]=16385;require(stateVacant(stateMap,501)==FALSE,"oversized state-name tree fails closed");
    evaluateMp=reinterpret_cast<MpEval>(GetProcAddress(module,"DNFLuaEvaluateMpRegen"));
    auto ruleRejected=reinterpret_cast<DWORD(WINAPI*)()>(GetProcAddress(module,"DNFLuaNativeRuleRejected"));
    require(evaluateMp && ruleRejected,"native MP scalar ABI exports");
    dnflua::MpRegenContext mpEvent{};mpEvent.elapsedMs=100;mpEvent.effectiveRegen=30;
    mpEvent.currentMp=990;mpEvent.maximumMp=1000;double mpAmount=-1;
    std::string defaultMp="dnf.native.on('mp_regen',function(e) assert(e.actor==nil and e.max_mp==1000 and e.generation>0); local t=e.elapsed_ms; if e.since_initial_spend_ms then t=math.min(t,math.max(0,e.since_initial_spend_ms-1500)) end; return e.effective_regen*t/1000 end)";
    load(defaultMp);
    require(evaluateMp(&mpEvent,&mpAmount) && std::abs(mpAmount-3)<.0001,"no spend: Lua uses effective MP per second");
    mpEvent.hasInitialSpend=1;mpEvent.sinceInitialSpendMs=1490;
    require(evaluateMp(&mpEvent,&mpAmount) && mpAmount==0,"Lua blocks regen in initial-spend wait");
    mpEvent.sinceInitialSpendMs=1510;
    require(evaluateMp(&mpEvent,&mpAmount) && std::abs(mpAmount-.3)<.0001,"Lua crops crossing frame without paying back wait");
    mpEngine.api={MpLocal,MpClock,MpPrevious,MpCurrent,MpSpend,MpRegenerate,MpRate,MpMaximum,MpRule};
    mpEngine.InitialSpend(&mpActor,&mpActor,0);mpActor.now=1100;mpEngine.Regenerate(&mpActor);
    require(mpActor.recovered==0,"actual MP consumer reaches real Lua delay rule");
    load("dnf.native.on('mp_regen',function(e) return e.elapsed_ms*.07 end)");
    mpActor.now=1200;mpEngine.Regenerate(&mpActor);
    require(std::abs(mpActor.recovered-7)<.0001,"Lua-only reload changes actual consumer result during C++ fallback wait");
    previous=gen();script("dnf.native.on('mp_regen',function( broken");reload();Sleep(350);
    require(gen()==previous && evaluateMp(&mpEvent,&mpAmount) && std::abs(mpAmount-7)<.0001,"invalid reload retains previous native rule");
    load("dnf.native.on('mp_regen',function() return nil end)");
    require(!evaluateMp(&mpEvent,&mpAmount),"nil delegates frame to existing native policy");
    mpActor.now=1300;mpEngine.Regenerate(&mpActor);
    require(std::abs(mpActor.recovered-7)<.0001,"actual consumer falls back on nil");
    for(const char* body:{"error('rule failure')","return 'bad'","return 0/0","return -1","return 1/0","while true do end","local t={}; while true do t[#t+1]=string.rep('x',1048576) end"}){
        load(std::string("dnf.native.on('mp_regen',function() ")+body+" end)");
        const auto rejectedBefore=ruleRejected();
        require(!evaluateMp(&mpEvent,&mpAmount) && ruleRejected()==rejectedBefore+1,"bad native rule falls back safely");
        require(!evaluateMp(&mpEvent,&mpAmount) && ruleRejected()==rejectedBefore+1,"faulted generation avoids per-frame retries");
    }
    load(defaultMp);require(evaluateMp(&mpEvent,&mpAmount),"valid reload restores native rule after errors");
    mpEvent.version=2;require(!evaluateMp(&mpEvent,&mpAmount),"unknown native ABI rejected");mpEvent.version=1;
    mpEvent.size--;require(!evaluateMp(&mpEvent,&mpAmount),"truncated native ABI rejected");mpEvent.size++;
    require(!evaluateMp(nullptr,&mpAmount) && !evaluateMp(&mpEvent,nullptr),"null native ABI rejected");
    previous=gen();script("dnf.native.on('mp_regen',function() return 0 end);dnf.native.on('mp_regen',function() return 1 end)");reload();Sleep(350);
    require(gen()==previous,"duplicate rule rejects entire reload");
    script("dnf.native.on('unknown',function() return 0 end)");reload();Sleep(350);require(gen()==previous,"unknown native rule rejected");
    load("dnf.quest_source('115US')");require(!evaluateMp(&mpEvent,&mpAmount),"valid empty reload removes native rule");
    auto scalar=reinterpret_cast<double(WINAPI*)(const char*,double)>(GetProcAddress(module,"DNFLuaPatchNumber"));
    auto startupReset=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"DNFLuaTestStartupReset"));
    auto startupApply=reinterpret_cast<BOOL(WINAPI*)(void*)>(GetProcAddress(module,"DNFLuaTestStartupApply"));
    require(scalar && startupReset && startupApply,"native patch settings and isolated transaction exports");
    tooltip90::PolicyNumber=scalar;
    load("dnf.patch.configure{tooltip_line_pitch=17,tooltip_color_green=0xff112233}");
    require(tooltip90::LinePitch()==17 && tooltip90::Palette(5,0)==0xff112233,"Lua reload reaches actual tooltip pitch and palette consumers");
    require(scalar("missing",42)==42 && scalar(nullptr,17)==17,"unknown scalar query retains caller default");
    for(const char* bad:{"dnf.patch.configure{unknown=1}","dnf.patch.configure{basic_attack_scale=0}","dnf.patch.configure{death_particle_min=50,death_particle_max=10}","dnf.patch.configure{death_default_tier=1.5}","dnf.patch.configure{tooltip_line_pitch=0/0}"}){
        previous=gen();script(bad);reload();Sleep(350);require(gen()==previous && tooltip90::LinePitch()==17,"invalid patch options retain previous complete VM");
    }
    require(startupReset(),"fixture-only new startup epoch");
    std::string patchConfig="dnf.patch.configure{basic_attack_scale=.25,running_collision_scale=.75,default_hp_gauge_numerator=30,default_hp_gauge_denominator=7,death_default_tier=2,death_particle_min=2,death_particle_max=6,finite_revive_count=false,auto_quest_popup=true,hide_fame=false,tooltip_line_pitch=17}";
    load(patchConfig);
    require(!tooltip90::IsFameValueLine(L"冒险家名望 : 123"),"Lua fame policy reaches actual tooltip text filter");
    auto fixtureImage=static_cast<unsigned char*>(VirtualAlloc(nullptr,0xf89f000,MEM_RESERVE,PAGE_NOACCESS));
    require(fixtureImage!=nullptr,"reserve sparse synthetic image, no client copy");
    for(const auto& leaf:dnflua::PatchLeaves){
        auto bytes=dnflua::Decode(leaf.before);
        require(VirtualAlloc(fixtureImage+(leaf.rva&~0xfffU),4096,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"commit native fixture leaf page");
        std::memcpy(fixtureImage+leaf.rva,bytes.data(),bytes.size());
    }
    for(const auto& site:dnflua::PatchSites){
        auto guard=dnflua::Decode(site.guard);
        auto first=site.guardRva&~0xfffU,last=(site.guardRva+static_cast<unsigned>(guard.size())-1)&~0xfffU;
        for(auto page=first;page<=last;page+=4096)require(VirtualAlloc(fixtureImage+page,4096,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"commit only fixture guard pages");
        std::memcpy(fixtureImage+site.guardRva,guard.data(),guard.size());
    }
    for(const auto& site:dnflua::IndependentPatchSites){
        auto guard=dnflua::Decode(site.guard);
        auto before=dnflua::Decode(site.before);
        auto guardLast=site.guardRva+static_cast<unsigned>(guard.size())-1;
        auto siteLast=site.rva+static_cast<unsigned>(before.size())-1;
        auto first=(site.guardRva<site.rva?site.guardRva:site.rva)&~0xfffU;
        auto last=(guardLast>siteLast?guardLast:siteLast)&~0xfffU;
        for(auto page=first;page<=last;page+=4096)require(VirtualAlloc(fixtureImage+page,4096,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"commit independent story guard page");
        std::memcpy(fixtureImage+site.guardRva,guard.data(),guard.size());
        // The transaction verifies the original bytes before writing; seed them.
        std::memcpy(fixtureImage+site.rva,before.data(),before.size());
    }
    // The story whitelist site writes only 5 bytes; the following test al,al
    // must keep its native opcode for the "leaves the following test intact" check.
    const unsigned char storyTestTail[]={0x84,0xc0,0xb9,0x01,0x00,0x00,0x00};
    std::memcpy(fixtureImage+0x6d38e85,storyTestTail,sizeof(storyTestTail));
    auto firstSite=dnflua::PatchSites[0];fixtureImage[firstSite.guardRva]^=1;
    require(!startupApply(fixtureImage) && *reinterpret_cast<float*>(fixtureImage+0x91857e8)==.5f,"one guard drift rejects entire startup write transaction");
    fixtureImage[firstSite.guardRva]^=1;
    require(startupApply(fixtureImage),"real DLL applies Lua-built startup plan to sparse fixture");
    require(*reinterpret_cast<float*>(fixtureImage+0x91857e8)==.25f && *reinterpret_cast<float*>(fixtureImage+0x9185b60)==.25f && *reinterpret_cast<float*>(fixtureImage+0x9185c80)==.75f,"both normal attack consumers and running consumer use Lua scales");
    require(fixtureImage[0x9185d3d]==30 && *reinterpret_cast<unsigned*>(fixtureImage+0x9185d4e)==7 && fixtureImage[0x9185d46]==3 && fixtureImage[0x9185d4c]==3,"gauge ratio changes numerator, denominator and signed rounding together");
    require(*reinterpret_cast<unsigned*>(fixtureImage+0x6614fa4)==6 && fixtureImage[0x6614faa]==0xfc && fixtureImage[0x4ecf756]==2,"death emission min/max and default tier use Lua settings");
    require(fixtureImage[0x55968bd]==4 && fixtureImage[0x55969eb]==4 && fixtureImage[0x4f59b70]==0xe8 && fixtureImage[0x3c9958c]==0x41,"revive, quest and all fame suppression routes restore native choices");
    require(fixtureImage[0x6d38e88]==4,"story party fallback uses the configured four-player limit");
    require(fixtureImage[0x6d38e80]==0xb0 && fixtureImage[0x6d38e81]==1 && fixtureImage[0x6d38e85]==0x84,
        "story party whitelist check reports a hit and leaves the following test intact");
    for(const auto& site:dnflua::IndependentPatchSites){
        if(site.field!=dnflua::StoryPartyUIWhitelistField)continue;
        require(fixtureImage[site.rva]==0xb0 && fixtureImage[site.rva+1]==1 && fixtureImage[site.guardRva]==0x84,
            "every story party UI whitelist site reports a hit and keeps its following test intact");
    }
    // Save only three small native leaves, for Unicorn execution of these
    // exact Lua-produced constants. No EXE or complete mapped-image dump.
    FILE* leafFile=nullptr;fopen_s(&leafFile,"patch-native-leaves.bin","wb");
    fwrite(fixtureImage+0x9185790,1,100,leafFile);fwrite(fixtureImage+0x9185b80,1,260,leafFile);fwrite(fixtureImage+0x9185d00,1,101,leafFile);fclose(leafFile);
    previous=gen();script("dnf.patch.configure{basic_attack_scale=.5}");reload();Sleep(350);
    require(gen()==previous && scalar("basic_attack_scale",0)==.25,"startup machine-code option reload rejects and requires client restart");
    load(patchConfig.substr(0,patchConfig.size()-1)+",tooltip_color_red=0xff223344}");
    require(tooltip90::Palette(9,0)==0xff223344 && scalar("basic_attack_scale",0)==.25,"style reload keeps unchanged startup settings");
    VirtualFree(fixtureImage,0,MEM_RELEASE);require(startupReset(),"fixture startup reset");
    load("dnf.quest_source('115US')");tooltip90::PolicyNumber=nullptr;
    using Create=HRESULT(WINAPI*)(HINSTANCE,DWORD,REFIID,LPVOID*,LPUNKNOWN);
    auto input=reinterpret_cast<Create>(GetProcAddress(module,"DirectInput8Create"));GUID iid={0xbf798031,0x483a,0x4da2,{0xaa,0x99,0x5d,0x64,0xed,0x36,0x97,0x00}};IUnknown* object=nullptr;
    HRESULT inputResult=input(GetModuleHandleW(nullptr),0x0800,iid,reinterpret_cast<void**>(&object),nullptr);require(SUCCEEDED(inputResult) && object,"System32 DirectInput forwarding");object->Release();
    auto stop=reinterpret_cast<BOOL(WINAPI*)()>(GetProcAddress(module,"StopDNFLuaBridge"));require(stop()!=FALSE,"owned worker shutdown");FreeLibrary(module);return 0;
}
