// Compile the actual background entry and diagnostic wrappers. No Install/Host or native
// address is executed; only original pointers and the log sink are replaced.
#include "../native_hooks.cpp"
#include <cstdlib>
#include <stdexcept>
#include <limits>

namespace {
struct Sample { std::string event, detail; };
std::vector<Sample> samples;
int checks;
void Check(bool value,const char* label) {
    ++checks;
    if(!value){std::printf("FAIL background: %s\n",label);std::exit(1);}
}
}
void Tooltip90Log(const char* event,const char* detail) {
    samples.push_back({event,detail});
}
namespace {
constexpr std::uintptr_t CallbackResult=0xfedc0123456789abULL;
constexpr std::uintptr_t BackgroundResult=0xabcdef0123456789ULL;
constexpr std::uintptr_t BundleResult=0xf123456789abcdefULL;
constexpr std::uintptr_t ClassicResult=0xe23456789abcdef1ULL;
constexpr std::uintptr_t ModernResult=0xd3456789abcdef12ULL;
struct Scene {
    std::array<Byte,2400> owner{};
    std::array<Byte,1200> root{};
    std::array<Byte,256> config{};
    std::array<Byte,112> bundle{};
    std::array<Byte,248> row{};
    bool equipment;
    Scene(bool tagged,bool comparison=false):equipment(tagged) {
        for(std::size_t i=0;i<config.size();++i)config[i]=static_cast<Byte>(i*37+11);
        Field<unsigned char>(config.data(),53)=0; // Deliberately disabled.
        Field<unsigned char>(config.data(),28)=23; // Do not force opacity.
        Field<int>(config.data(),180)=79; // Do not force a replacement style.
        Field<void*>(owner.data(),40)=config.data();
        Field<void*>(owner.data(),208)=root.data();
        Field<std::uintptr_t>(owner.data(),24)=tagged?image+0xb0e4df8:0x1234;
        Field<unsigned char>(owner.data(),193)=1;
        Field<std::uint32_t>(owner.data(),1600)=1; // Native flag1 path by default.
        Field<void*>(row.data(),8)=tagged?equipmentDescriptors[0].data():root.data();
        auto* vector=owner.data()+(comparison?1816:1784);
        Field<Byte*>(vector,0)=row.data();Field<Byte*>(vector,8)=row.data()+row.size();
        Field<Byte*>(vector,16)=row.data()+row.size();
    }
    void* interior(){return owner.data()+24;}
};
Scene* a;Scene* b;Scene* foreign;
void* expectedReference;
void* expectedCallbackInterior;
void* shortOwner;
void* seenBundleOwner;void* seenBundleOutput;
void* seenClassicRoot;void* seenClassicBundle;
void* seenModernRoot;void* seenModernBundle;
int callbackCalls,backgroundCalls,bundleCalls,classicCalls,modernCalls,sizeCalls;
bool throwOriginal;
bool suppressUi;
bool __fastcall UiSuppressedOracle(){return suppressUi;}
enum class Mode { Simple, Nested };
Mode mode=Mode::Simple;
int nesting;
bool Has(const Sample& sample,const char* text){return sample.detail.find(text)!=std::string::npos;}
std::size_t Count(const char* stage) {
    std::size_t count=0;
    const std::string needle=std::string("stage=")+stage+" ";
    for(const auto& sample:samples)if(sample.detail.find(needle)!=std::string::npos)++count;
    return count;
}
const Sample& Last(const char* stage) {
    const std::string needle=std::string("stage=")+stage+" ";
    for(auto i=samples.rbegin();i!=samples.rend();++i)
        if(i->detail.find(needle)!=std::string::npos)return *i;
    Check(false,"expected actual wrapper diagnostic missing");return samples.front();
}
Scene* FindOwner(void* owner) {
    for(auto* scene:{a,b,foreign})if(scene && scene->owner.data()==owner)return scene;
    return nullptr;
}
void* __fastcall RootSizeOracle(void* root,void* output) {
    ++sizeCalls;
    Check(root==a->root.data()||root==b->root.data(),"getter receives exact current frame root");
    auto* size=static_cast<float*>(output);
    size[0]=root==a->root.data()?194.25f:389.5f;
    size[1]=root==a->root.data()?177.75f:299.25f;
    return output;
}
std::uintptr_t __fastcall CallbackOracle(void* interior,void* reference) {
    ++callbackCalls;
    Check(interior==expectedCallbackInterior&&reference==expectedReference,
          "callback original parameters must pass unchanged");
    if(interior&&(!shortOwner||interior!=static_cast<Byte*>(shortOwner)+24))
        Field<unsigned char>(static_cast<Byte*>(interior)-24,1904)=1;
    return CallbackResult;
}
std::uintptr_t __fastcall BundleOracle(void* owner,void* output) {
    ++bundleCalls;
    seenBundleOwner=owner;seenBundleOutput=output;
    auto* scene=FindOwner(owner);
    Check(scene&&output==scene->bundle.data(),"bundle receives exact owner and output object");
    // Resource appears only after the original; a pre-call trace is wrong.
    Field<void*>(output,0)=scene->row.data();
    Field<int>(output,8)=231;
    Field<void*>(output,32)=scene->config.data();
    Field<int>(output,12)=43;Field<int>(output,16)=59;
    return BundleResult;
}
std::uintptr_t __fastcall ClassicOracle(void* root,void* bundle) {
    ++classicCalls;
    seenClassicRoot=root;seenClassicBundle=bundle;
    Check((root==a->root.data()||root==b->root.data()||root==foreign->root.data()||!root)
          &&(bundle==a->bundle.data()||bundle==b->bundle.data()||bundle==foreign->bundle.data()||!bundle),
          "classic original pointer arguments remain exact");
    return ClassicResult;
}
std::uintptr_t __fastcall ModernOracle(void* root,void* bundle) {
    ++modernCalls;
    seenModernRoot=root;seenModernBundle=bundle;
    Check((root==a->root.data()||root==b->root.data()||root==foreign->root.data()||!root)
          &&(bundle==a->bundle.data()||bundle==b->bundle.data()||bundle==foreign->bundle.data()||!bundle),
          "modern original pointer arguments remain exact");
    return ModernResult;
}
void PaintCurrent(Scene& scene) {
    Check(BackgroundBundle(scene.owner.data(),scene.bundle.data())==BundleResult,
          "bundle wrapper preserves complete 64bit native return");
    Check(seenBundleOwner==scene.owner.data()&&seenBundleOutput==scene.bundle.data(),
          "bundle original receives the identical caller owner and output pointers");
    Check(ClassicPaint(scene.root.data(),scene.bundle.data())==ClassicResult,
          "classic wrapper preserves complete 64bit native return");
    Check(seenClassicRoot==scene.root.data()&&seenClassicBundle==scene.bundle.data(),
          "classic original receives the identical caller root and bundle pointers");
    Check(ModernPaint(scene.root.data(),scene.bundle.data())==ModernResult,
          "modern wrapper preserves complete 64bit native return");
    Check(seenModernRoot==scene.root.data()&&seenModernBundle==scene.bundle.data(),
          "modern original receives the identical caller root and bundle pointers");
}
std::uintptr_t __fastcall BackgroundOracle(void* interior,void* reference) {
    ++backgroundCalls;
    Check(reference==expectedReference,"background forwards exact root sharedref pointer");
    if(shortOwner&&interior==static_cast<Byte*>(shortOwner)+24) {
        Check(!backgroundContext.frame&&!backgroundContext.root,
              "short foreign original runs without equipment background TLS");
        return BackgroundResult;
    }
    auto* scene=interior?FindOwner(static_cast<Byte*>(interior)-24):nullptr;
    Check(!interior||scene,"background original interior identity retained");
    const bool tagged=scene&&scene->equipment;
    Check(backgroundContext.frame==(tagged?scene->owner.data():nullptr)
          &&backgroundContext.root==(tagged?scene->root.data():nullptr),
          "background TLS belongs only to the current tagged frame and root");
    if(throwOriginal)throw std::runtime_error("synthetic original failure");
    if(!scene)return BackgroundResult;
    if(mode==Mode::Nested&&scene==a&&nesting==0) {
        ++nesting;
        const auto saved=backgroundContext;
        const auto beforeClassic=Count("classic-paint"),beforeModern=Count("modern-paint"),beforeBundle=Count("bundle");
        Check(ClassicPaint(b->root.data(),b->bundle.data())==ClassicResult,
              "foreign root still reaches original classic painter");
        Check(seenClassicRoot==b->root.data()&&seenClassicBundle==b->bundle.data(),
              "mismatched root classic original pointer identity retained");
        Check(ModernPaint(b->root.data(),b->bundle.data())==ModernResult,
              "foreign root still reaches original modern painter");
        Check(seenModernRoot==b->root.data()&&seenModernBundle==b->bundle.data(),
              "mismatched root modern original pointer identity retained");
        Check(BackgroundBundle(b->owner.data(),b->bundle.data())==BundleResult,
              "foreign bundle still reaches original resource producer");
        Check(seenBundleOwner==b->owner.data()&&seenBundleOutput==b->bundle.data(),
              "foreign owner bundle original pointer identity retained");
        Check(Count("classic-paint")==beforeClassic&&Count("modern-paint")==beforeModern&&Count("bundle")==beforeBundle,
              "foreign root and foreign owner must not emit current equipment diagnostics");
        Check(Background(foreign->interior(),reference)==BackgroundResult,
              "nested non-equipment frame retains native return");
        Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
              "foreign nested background restores enclosing TLS");
        Check(Background(a->interior(),reference)==BackgroundResult,
              "recursive same frame retains native return");
        Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
              "same-frame recursion restores enclosing TLS");
        Check(Background(b->interior(),reference)==BackgroundResult,
              "nested other equipment frame retains native return");
        Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
              "nested tagged frame restores enclosing root isolation");
        throwOriginal=true;
        try {Background(foreign->interior(),reference);Check(false,"synthetic exception was swallowed");}
        catch(const std::runtime_error&) {}
        throwOriginal=false;
        Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
              "native original exception restores enclosing TLS");
        --nesting;
    }
    if(!tagged) {
        const auto count=samples.size();
        // A foreign native call may paint A's root internally. It must remain
        // unscoped while foreign B owns the background call.
        Check(BackgroundBundle(a->owner.data(),a->bundle.data())==BundleResult,
              "foreign nested native bundle original still runs");
        Check(ClassicPaint(a->root.data(),a->bundle.data())==ClassicResult,
              "foreign nested native classic original still runs");
        Check(ModernPaint(a->root.data(),a->bundle.data())==ModernResult,
              "foreign nested native modern original still runs");
        Check(samples.size()==count,"foreign frame internal A-root calls must not leak equipment TLS");
    } else PaintCurrent(*scene);
    return BackgroundResult;
}
void TransparentAndFirstEntry() {
    Check(EquipmentFrame(a->owner.data())&&EquipmentFrame(b->owner.data())
          &&!EquipmentFrame(foreign->owner.data())&&!EquipmentFrame(nullptr),
          "equipment identification covers both copied vectors without foreign positives");
    const auto configA=a->config,configB=b->config,configForeign=foreign->config;
    const auto rootA=a->root,rootB=b->root;
    const auto rowsA=a->row,rowsB=b->row;
    Field<unsigned char>(a->owner.data(),1904)=0;
    expectedCallbackInterior=a->interior();
    Check(FrameCallback(a->interior(),expectedReference)==CallbackResult,
          "callback preserves full 64bit original return");
    const auto& entry=Last("callback-entry");
    Check(Has(entry,"first-ready=0 ")&&Field<unsigned char>(a->owner.data(),1904)==1,
          "entry samples original first-ready before native callback writes it");
    Check(Has(entry,"enabled=0 ")&&Has(entry,"alpha=23 ")&&Has(entry,"style=79 ")
          &&Has(entry,"size-read=1 ")&&Has(entry,"width=194.250 ")&&Has(entry,"height=177.750 "),
          "passive sample records disabled configuration and actual getter dimensions");
    const auto ownerA=a->owner,ownerB=b->owner,ownerForeign=foreign->owner;
    const auto countBefore=samples.size();
    Field<int>(a->bundle.data(),8)=-999;Field<void*>(a->bundle.data(),32)=nullptr;
    backgroundContext={foreign->owner.data(),foreign->root.data()};
    const auto saved=backgroundContext;
    Check(Background(a->interior(),expectedReference)==BackgroundResult,
          "background preserves full 64bit original return");
    Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
          "top-level background restores preexisting TLS");
    Check(samples.size()==countBefore+4,"normal actual chain logs entry, produced bundle and both painters");
    Check(Has(Last("bundle"),"index=231")&&Has(Last("bundle"),"config=")
          &&Has(Last("bundle"),"enabled=0 ")&&Has(Last("bundle"),"alpha=23 "),
          "bundle diagnostic reads returned resource rather than stale output");
    Check(a->config==configA&&b->config==configB&&foreign->config==configForeign,
          "every byte of all shared configuration remains unchanged");
    Check(a->root==rootA&&b->root==rootB&&a->row==rowsA&&b->row==rowsB,
          "diagnostic wrappers leave all root and cached-row bytes untouched");
    Check(a->owner==ownerA&&b->owner==ownerB&&foreign->owner==ownerForeign,
          "background diagnostics do not change native owner gates or frame data");
    expectedCallbackInterior=nullptr;const auto before=samples.size();
    Check(FrameCallback(nullptr,expectedReference)==CallbackResult,
          "null callback preserves native invocation and return");
    Check(samples.size()==before,"null callback is not sampled as equipment");
    backgroundContext={};
}
void NestingAndIsolation() {
    mode=Mode::Nested;
    const auto configA=a->config,configB=b->config,configForeign=foreign->config;
    backgroundContext={foreign->owner.data(),foreign->root.data()};
    const auto saved=backgroundContext;
    Check(Background(a->interior(),expectedReference)==BackgroundResult,
          "nested equipment chain preserves outer original return");
    Check(backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
          "nested equipment chain restores complete preexisting background TLS");
    Check(a->config==configA&&b->config==configB&&foreign->config==configForeign,
          "recursive and foreign diagnostics never modify configuration");
    const auto before=samples.size();
    Check(Background(nullptr,expectedReference)==BackgroundResult,
          "null background forwards native parameters and return");
    Check(samples.size()==before&&backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
          "null background suppresses diagnostics and restores previous context");
    mode=Mode::Simple;backgroundContext={};
}
void ShortForeignTypeGuard() {
    auto* region=static_cast<Byte*>(VirtualAlloc(nullptr,0x2000,MEM_RESERVE,PAGE_NOACCESS));
    Check(region&&VirtualAlloc(region,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "short-owner guard page allocation failed");
    // Only 32 readable bytes precede an inaccessible page. Any read of the
    // copied-row tail (+1784/+1816) or +208/+1904 here would access-violate.
    shortOwner=region+0x1000-32;
    Field<std::uintptr_t>(shortOwner,24)=image+0xb0e4df0; // Neighbor, not exact interface type.
    Check(!EquipmentFrame(shortOwner),"foreign 32byte base must short-circuit before copied-row tail");
    const auto before=samples.size();
    expectedCallbackInterior=static_cast<Byte*>(shortOwner)+24;
    Check(FrameCallback(expectedCallbackInterior,expectedReference)==CallbackResult,
          "short foreign callback still forwards exact original pointers and 64bit return");
    const auto saved=BackgroundContext{a->owner.data(),a->root.data()};backgroundContext=saved;
    Check(Background(expectedCallbackInterior,expectedReference)==BackgroundResult,
          "short foreign background still reaches the original without touching its tail");
    Check(samples.size()==before&&backgroundContext.frame==saved.frame&&backgroundContext.root==saved.root,
          "short foreign background does not log or leak enclosing TLS");
    Field<std::uintptr_t>(shortOwner,24)=image+0xb0e4df8;
    const auto savedImage=image;image=0;
    Check(!EquipmentFrame(shortOwner),"uninitialized image short-circuits even matching-looking short interface");
    image=savedImage;backgroundContext={};shortOwner=nullptr;
    Check(VirtualFree(region,0,MEM_RELEASE)!=0,"short-owner guard page release failed");
}
void PerStageCap() {
    const auto configA=a->config;
    const auto rootA=a->root;
    for(int i=0;i<20;++i) {
        expectedCallbackInterior=a->interior();
        Check(FrameCallback(a->interior(),expectedReference)==CallbackResult,
              "callback original continues after diagnostic cap");
        Check(Background(a->interior(),expectedReference)==BackgroundResult,
              "entire native background chain continues after diagnostic cap");
    }
    for(const auto* stage:{"callback-entry","background-entry","bundle","classic-paint","modern-paint"})
        Check(Count(stage)==8,"each background stage has its own exact eight-sample ceiling");
    const auto before=samples.size();const auto getters=sizeCalls;
    const auto cb=callbackCalls,bg=backgroundCalls,bun=bundleCalls,cl=classicCalls,mo=modernCalls;
    Check(FrameCallback(a->interior(),expectedReference)==CallbackResult
          &&Background(a->interior(),expectedReference)==BackgroundResult,"capped wrappers keep 64bit original returns");
    Check(samples.size()==before&&sizeCalls==getters,"exhausted budgets stop logs and additional getter calls");
    Check(callbackCalls==cb+1&&backgroundCalls==bg+1&&bundleCalls==bun+1&&classicCalls==cl+1&&modernCalls==mo+1,
          "all five original functions still execute once when diagnostic budgets are exhausted");
    Check(a->config==configA&&a->root==rootA,"capped diagnostics preserve full config and root bytes");
}
void ClassicEntryGates() {
    auto* owner=a->owner.data();
    const auto config=a->config;
    const auto root=a->root;
    const auto row=a->row;
    Field<unsigned char>(owner,1904)=1;
    Field<unsigned char>(owner,1808)=0;
    Field<std::uint32_t>(owner,1600)=0;
    expectedCallbackInterior=a->interior();
    const auto invoke=[&](bool expectBody,const char* label) {
        const auto cb=callbackCalls,bg=backgroundCalls,bun=bundleCalls;
        Check(FrameCallback(a->interior(),expectedReference)==CallbackResult,label);
        Check(callbackCalls==cb+1,"entry fix retains exactly one original callback");
        Check(backgroundCalls==bg+(expectBody?1:0)&&bundleCalls==bun+(expectBody?1:0),
              "entry gate invokes native body and resource producer only when eligible");
    };
    invoke(true,"classic primary root enters actual native background");
    suppressUi=true;invoke(false,"UI19 suppression retains original no-body branch");suppressUi=false;
    Field<unsigned char>(owner,1808)=1;invoke(false,"native initial skip suppresses extra body");
    Field<unsigned char>(owner,1808)=0;
    Field<unsigned char>(owner,1904)=0;invoke(false,"first-ready zero keeps native first-frame skip");
    Field<unsigned char>(owner,1904)=1;
    Field<std::uint32_t>(owner,1600)=1;invoke(false,"native flag1 branch is not double painted");
    Field<std::uint32_t>(owner,1600)=16;invoke(false,"native modern flags stay outside classic restoration");
    Field<std::uint32_t>(owner,1600)=0;
    auto* reference=static_cast<void**>(expectedReference);const auto savedRoot=*reference;
    *reference=b->root.data();invoke(false,"child root is not converted to main body");*reference=savedRoot;
    auto* savedReference=expectedReference;expectedReference=nullptr;
    invoke(false,"null shared root reference does not enter replacement body");expectedReference=savedReference;
    Check(a->config==config&&a->root==root&&a->row==row,
          "entry restoration preserves every config, root and row byte");
    Check(!backgroundContext.frame&&!backgroundContext.root,"entry call restores background TLS");
    Field<std::uint32_t>(owner,1600)=1;
}

struct BodyObject { void** vtable;std::int32_t refs;int id; };
void* bodyResourceVtable[16]{};void* bodyFrameVtable[2]{};
BodyObject bodyManager{},bodyResource{},bodyFrames[9]{};
int bodyLoadCalls,bodyFrameCalls,bodyDestroyed,bodyFailFrame=-1;
bool bodyFailLoad;
float bodyEffectiveScaleX=1.0f,bodyEffectiveScaleY=1.0f;
float bodyRawWidth=240.0f,bodyRawHeight=52.0f;
void* bodyExpectedContext;
std::uint8_t bodyExpectedAlpha;
struct BodyDrawCall { int frame;float x,y; };
std::vector<BodyDrawCall> bodyDrawCalls;
void __fastcall BodyDestroy(void*) {++bodyDestroyed;}
tooltip90_background::NativeRef* __fastcall BodyLoad(void* manager,tooltip90_background::NativeRef* output,const wchar_t* name) {
    ++bodyLoadCalls;
    Check(manager==&bodyManager&&std::wcscmp(name,L"Interface/Tooltip90/body.img")==0,
          "actual Paint90Body loads only the private logical IMG through its manager");
    if(!bodyFailLoad){++bodyResource.refs;output->object=&bodyResource;}
    return output;
}
tooltip90_background::NativeRef* __fastcall BodyFrame(void* owner,tooltip90_background::NativeRef* output,int id) {
    ++bodyFrameCalls;
    Check(owner==&bodyResource&&id>=0&&id<9,"private body requests exact registered nine frame IDs");
    if(id!=bodyFailFrame){++bodyFrames[id].refs;output->object=&bodyFrames[id];}
    return output;
}
std::uint64_t __fastcall BodyDraw(void* drawContext,float x,float y,tooltip90_background::NativeRef* ref,
                                float sx,float sy,float rotation,std::uint32_t tint,float extra,float last) {
    auto* tile=ref?static_cast<BodyObject*>(ref->object):nullptr;
    Check(drawContext==bodyExpectedContext&&tile&&tile->id>=0&&tile->id<9&&tile->refs==2,
          "production body reaches native Draw with signed-vbtable context and held frame reference");
    Check(sx==1.0f&&sy==1.0f&&rotation==0.0f&&extra==0.0f&&last==4294967296.0f&&
          tint==((std::uint32_t(bodyExpectedAlpha)<<24)|0xffffffU),
          "actual production Draw preserves all ten ABI arguments, unit scale and cfg tint alpha");
    bodyDrawCalls.push_back({tile->id,x,y});
    return 0xfedcba9876543210ULL;
}
void* __fastcall BodyRawSize(void* root,void* output) {
    Check(root==a->root.data(),"production raw-size getter receives current root");
    auto* size=static_cast<float*>(output);size[0]=bodyRawWidth;size[1]=bodyRawHeight;return output;
}
void* __fastcall BodyEffectiveSize(void* root,void* output) {
    Check(root==a->root.data(),"production effective-size getter receives current root");
    auto* size=static_cast<float*>(output);
    size[0]=bodyRawWidth*bodyEffectiveScaleX;
    size[1]=bodyRawHeight*bodyEffectiveScaleY;return output;
}
int __fastcall BodyStyle(void* cfg) {
    Check(cfg==a->config.data(),"production style gate receives original bundle configuration");
    return Field<int>(cfg,180);
}
void BodyBaseline() {
    Check(bodyResource.refs==1,"private body releases temporary/resource reference after failure or reset");
    for(const auto& frame:bodyFrames)Check(frame.refs==1,"private body releases every acquired frame exactly once");
    Check(bodyDestroyed==0,"offline fake ownership never destroys externally held baseline objects");
}
void VerifyBodyTiles() {
    Check(bodyDrawCalls.size()==105,"19 columns and 3 rows produce exactly (19+2)*(3+2) native tile calls");
    const auto x=Field<float>(a->root.data(),168),y=Field<float>(a->root.data(),172);
    const int widths[]{6,12,6,6,12,6,6,12,6};
    const int heights[]{6,6,6,13,13,13,6,6,6};
    std::vector<unsigned char> coverage(240*51);
    unsigned frameMask=0;
    for(const auto& call:bodyDrawCalls) {
        const int dx=static_cast<int>(call.x-x),dy=static_cast<int>(call.y-y);
        Check(call.x-x==static_cast<float>(dx)&&call.y-y==static_cast<float>(dy)&&
              dx>=0&&dy>=0&&dx+widths[call.frame]<=240&&dy+heights[call.frame]<=51,
              "root position is used exactly and actual tile footprint is 240 by 51, not root height52");
        frameMask|=1U<<call.frame;
        for(int row=0;row<heights[call.frame];++row)for(int col=0;col<widths[call.frame];++col)
            ++coverage[(dy+row)*240+dx+col];
    }
    Check(frameMask==511&&std::all_of(coverage.begin(),coverage.end(),[](unsigned char value){return value==1;}),
          "all nine frames form exact nonoverlapping full coverage using true 12 by 13 repeat periods");
    Check(bodyDrawCalls.front().frame==0&&bodyDrawCalls.front().x==x&&bodyDrawCalls.front().y==y&&
          bodyDrawCalls.back().frame==8&&bodyDrawCalls.back().x==x+234&&bodyDrawCalls.back().y==y+45,
          "production nine-frame body retains source corner positions and submission order");
}
void ProductionBodyCases() {
    const auto savedRootSize=rootSize;const auto savedEffective=effectiveRootSize;const auto savedStyle=backgroundStyle;
    const auto savedApi=background90Api;const auto savedImage=image;
    const auto ownerBefore=a->owner;const auto rootBefore=a->root;
    const auto configBefore=a->config;const auto bundleBefore=a->bundle;
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c4000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xf1c3000,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "private-load fixture reserves synthetic image but commits only manager global page");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    bodyResourceVtable[15]=reinterpret_cast<void*>(BodyFrame);bodyResourceVtable[1]=reinterpret_cast<void*>(BodyDestroy);
    bodyFrameVtable[1]=reinterpret_cast<void*>(BodyDestroy);
    bodyManager={nullptr,1,-2};bodyResource={bodyResourceVtable,1,-1};
    for(int i=0;i<9;++i)bodyFrames[i]={bodyFrameVtable,1,i};
    Field<void*>(allocation,0xf1c39c8)=&bodyManager;
    rootSize=BodyRawSize;effectiveRootSize=BodyEffectiveSize;backgroundStyle=BodyStyle;
    background90Api={BodyLoad,tooltip90_background::NativeFrame,tooltip90_background::NativeRelease,BodyDraw};
    background90Attempted=background90Ready=false;
    std::array<Byte,8> vbtable{};Field<std::int32_t>(vbtable.data(),4)=-40;
    Field<Byte*>(a->root.data(),56)=vbtable.data();
    Field<float>(a->root.data(),168)=31.0f;Field<float>(a->root.data(),172)=-17.0f;
    Field<void*>(a->bundle.data(),0)=a->row.data();Field<void*>(a->bundle.data(),32)=a->config.data();
    Field<unsigned char>(a->config.data(),53)=1;Field<unsigned char>(a->config.data(),28)=127;
    Field<int>(a->config.data(),180)=7;
    bodyExpectedContext=a->root.data()+16;bodyExpectedAlpha=127;
    bodyLoadCalls=bodyFrameCalls=bodyDestroyed=0;bodyFailLoad=false;bodyFailFrame=-1;
    bodyEffectiveScaleX=bodyEffectiveScaleY=1.0f;
    backgroundContext={a->owner.data(),a->root.data()};
    const auto eligibleRoot=a->root;const auto eligibleConfig=a->config;const auto eligibleBundle=a->bundle;
    bodyDrawCalls.clear();const auto classicBefore=classicCalls;
    Check(ClassicPaint(a->root.data(),a->bundle.data())==0&&classicCalls==classicBefore&&
          background90Attempted&&background90Ready&&bodyLoadCalls==1&&bodyFrameCalls==9,
          "eligible ClassicPaint submits actual private body once and skips original body painter");
    VerifyBodyTiles();
    Field<std::int32_t>(vbtable.data(),4)=40;bodyExpectedContext=a->root.data()+96;
    bodyDrawCalls.clear();const auto modernBefore=modernCalls;
    Check(ModernPaint(a->root.data(),a->bundle.data())==ModernResult&&modernCalls==modernBefore+1&&bodyLoadCalls==1&&bodyFrameCalls==9&&bodyDrawCalls.empty(),
          "non-comparison modern painter keeps its native branch");
    Field<int>(a->config.data(),180)=11;
    bodyDrawCalls.clear();const auto ordinaryModernBefore=modernCalls;
    Check(ModernPaint(a->root.data(),a->bundle.data())==0&&modernCalls==ordinaryModernBefore,
          "ordinary currently-equipped style11 uses the same actual classic body renderer");
    VerifyBodyTiles();
    // A real specialized producer leaves a distinct descriptor in its cached
    // rows. The same native style value must not flatten that specialized UI.
    Field<void*>(a->row.data(),8)=panelDescriptors[0].data();
    bodyDrawCalls.clear();
    Check(ModernPaint(a->root.data(),a->bundle.data())==ModernResult&&bodyDrawCalls.empty(),
          "style11 with actual specialized rows retains its native panel skin");
    optionDescriptors.emplace_back();
    Field<void*>(a->row.data(),8)=optionDescriptors.back().data();
    bodyDrawCalls.clear();const auto optionModernBefore=modernCalls;
    Check(ModernPaint(a->root.data(),a->bundle.data())==0&&modernCalls==optionModernBefore,
          "local random-option styling keeps the actual comparison body's 90CN painter");
    VerifyBodyTiles();
    Field<void*>(a->row.data(),8)=equipmentDescriptors[0].data();
    Field<int>(a->config.data(),180)=7;
    Field<std::int32_t>(vbtable.data(),4)=-40;bodyExpectedContext=a->root.data()+16;
    Check(a->root==eligibleRoot&&a->config==eligibleConfig&&a->bundle==eligibleBundle,
          "replacement body does not mutate native root, config, bundle or source alpha");
    const auto fallback=[&](const char* label) {
        bodyDrawCalls.clear();const auto classicCount=classicCalls,modernCount=modernCalls;
        Check(ClassicPaint(a->root.data(),a->bundle.data())==ClassicResult&&
              ModernPaint(a->root.data(),a->bundle.data())==ModernResult&&
              classicCalls==classicCount+1&&modernCalls==modernCount+1&&bodyDrawCalls.empty(),label);
    };
    bodyDrawCalls.clear();
    Check(!Paint90Body(nullptr,a->bundle.data())&&!Paint90Body(a->root.data(),nullptr)&&bodyDrawCalls.empty(),
          "null root and null bundle never submit private body tiles");
    const auto nativeDraw=background90Api.draw;background90Api.draw=nullptr;
    fallback("missing native Draw API preserves both original painters");background90Api.draw=nativeDraw;
    const auto nativeEffective=effectiveRootSize;effectiveRootSize=nullptr;
    fallback("missing effective-size consumer preserves both original painters");effectiveRootSize=nativeEffective;
    Field<unsigned char>(a->config.data(),53)=0;fallback("disabled cfg53 preserves both complete native paint returns");
    Field<unsigned char>(a->config.data(),53)=1;Field<int>(a->config.data(),180)=6;fallback("native type6 gate preserves original painters");
    for(int style=0;style<32;++style) {
        if(style==7 || style==11)continue;
        Field<int>(a->config.data(),180)=style;
        fallback("other native specialized styles retain their own painters");
    }
    Field<int>(a->config.data(),180)=7;Field<void*>(a->bundle.data(),0)=nullptr;fallback("null bundle source image cannot acquire private body ownership");
    Field<void*>(a->bundle.data(),0)=a->row.data();Field<void*>(a->bundle.data(),32)=nullptr;fallback("null native configuration retains native paint");
    Field<void*>(a->bundle.data(),32)=a->config.data();Field<Byte*>(a->root.data(),56)=nullptr;fallback("missing root virtual-base table retains native paint");
    Field<Byte*>(a->root.data(),56)=vbtable.data();
    for(const auto size:std::array<std::array<float,2>,6>{{{241,52},{240,53},{11,52},{240,12},
          {std::numeric_limits<float>::infinity(),52},{240,std::numeric_limits<float>::quiet_NaN()}}}) {
        bodyRawWidth=size[0];bodyRawHeight=size[1];fallback("nonintegral, undersized or nonfinite raw dimensions retain native painter without partial tiles");
    }
    bodyRawWidth=240;bodyRawHeight=52;
    bodyEffectiveScaleX=2;fallback("effective versus raw width mismatch preserves native scaled branch");
    bodyEffectiveScaleX=1;bodyEffectiveScaleY=0.5f;fallback("effective versus raw height mismatch preserves native scaled branch");
    bodyEffectiveScaleY=1;
    Field<float>(a->root.data(),168)=std::numeric_limits<float>::quiet_NaN();
    fallback("nonfinite actual root position cannot submit private tiles");Field<float>(a->root.data(),168)=31;
    bodyDrawCalls.clear();const auto foreignClassic=classicCalls,foreignModern=modernCalls;
    Check(ClassicPaint(b->root.data(),b->bundle.data())==ClassicResult&&ModernPaint(b->root.data(),b->bundle.data())==ModernResult&&
          classicCalls==foreignClassic+1&&modernCalls==foreignModern+1&&bodyDrawCalls.empty(),
          "outer equipment scope never hijacks another root's classic or modern painter");
    backgroundContext={};fallback("unscoped eligible root continues through both original native painters");
    backgroundContext={a->owner.data(),a->root.data()};
    background90Body.Reset();BodyBaseline();background90Attempted=background90Ready=false;
    bodyFailFrame=4;bodyDrawCalls.clear();const auto loadsBefore=bodyLoadCalls,framesBefore=bodyFrameCalls;
    fallback("private frame load failure retains both native painters and submits no partial body");
    Check(background90Attempted&&!background90Ready&&bodyLoadCalls==loadsBefore+1&&bodyFrameCalls==framesBefore+5,
          "failed private body performs exactly one load attempt and releases the partial frame set");
    BodyBaseline();bodyFailFrame=-1;
    fallback("failed private cache is not retried on the next frame or painter");
    Check(bodyLoadCalls==loadsBefore+1&&bodyFrameCalls==framesBefore+5,"private load failure remains once-only across repeated paints");
    background90Body.Reset();background90Attempted=background90Ready=false;bodyFailLoad=true;
    const auto failLoads=bodyLoadCalls,failFrames=bodyFrameCalls;
    fallback("private IMG resource load failure preserves complete original paint returns");
    Check(bodyLoadCalls==failLoads+1&&bodyFrameCalls==failFrames&&!background90Ready,"missing private IMG never begins nine-frame acquisition");
    BodyBaseline();bodyFailLoad=false;
    background90Body.Reset();background90Attempted=background90Ready=false;
    Field<void*>(allocation,0xf1c39c8)=nullptr;
    const auto managerLoads=bodyLoadCalls;
    fallback("missing image manager preserves native body without invoking loader");
    Check(background90Attempted&&!background90Ready&&bodyLoadCalls==managerLoads,
          "null manager produces one failed acquisition state without dereferencing native manager");
    BodyBaseline();Field<void*>(allocation,0xf1c39c8)=&bodyManager;
    background90Body.Reset();background90Attempted=background90Ready=false;
    a->owner=ownerBefore;a->root=rootBefore;a->config=configBefore;a->bundle=bundleBefore;
    rootSize=savedRootSize;effectiveRootSize=savedEffective;backgroundStyle=savedStyle;background90Api=savedApi;image=savedImage;
    backgroundContext={};
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"private-load synthetic manager page released");
}
}
int main() {
    image=0x180000000ULL; // Type identity only; no mapped native address is read.
    Scene first(true),second(true,true),other(false);a=&first;b=&second;foreign=&other;
    void* rootReference=first.root.data();expectedReference=&rootReference;
    frameCallback=CallbackOracle;background=BackgroundOracle;backgroundBundle=BundleOracle;
    classicPaint=ClassicOracle;modernPaint=ModernOracle;rootSize=RootSizeOracle;
    uiSuppressed=UiSuppressedOracle;
    TransparentAndFirstEntry();NestingAndIsolation();ShortForeignTypeGuard();PerStageCap();
    ClassicEntryGates();
    for(const auto& sample:samples)Check(sample.event=="background_trace","passive wrappers use only expected event sink");
    ProductionBodyCases();
    Check(context.window==nullptr&&!context.equipment,"background diagnostics never acquire layout context");
    Check(backgroundContext.frame==nullptr&&backgroundContext.root==nullptr,"fixture ends without leaked background TLS");
    std::printf("background fixture: %d checks passed; actual wrappers, no Install/client\n",checks);
}
