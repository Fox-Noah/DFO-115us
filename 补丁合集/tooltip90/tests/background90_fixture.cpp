#include "../background90.h"
#include <cstdio>
#include <vector>
#include <string>
#include <limits>
#include <cstdlib>
using namespace tooltip90_background;
static int checks;
#define CHECK(x) do { ++checks; if(!(x)) { std::fprintf(stderr,"line %d: %s\n",__LINE__,#x); std::exit(1); } } while(0)
struct Object { void** vt; std::int32_t refs; int id; };
static void* managerVT[16]{};
static void* resourceVT[16]{};
static void* frameVT[2]{};
static Object resource{resourceVT,1,-1}, images[9];
static int failFrame=-1, destroyed;
static void __fastcall Destroy(void*) { ++destroyed; }
static NativeRef* __fastcall LoadFake(void*,NativeRef* out,const wchar_t* name) {
    CHECK(std::wstring(name)==L"Interface/Tooltip90/body.img");
    ++resource.refs; out->object=&resource; return out;
}
static NativeRef* __fastcall FrameFake(void* owner,NativeRef* out,int id) {
    CHECK(owner==&resource); CHECK(id>=0 && id<9);
    if(id!=failFrame) { ++images[id].refs; out->object=&images[id]; }
    return out;
}
static std::vector<Tile> calls;
static std::uint8_t tintAlpha=255;
static void* expectedContext=reinterpret_cast<void*>(0x123456789abcdef0ull);
static std::uint64_t __fastcall DrawFake(void* context,float x,float y,NativeRef* ref,
    float a5,float a6,float a7,std::uint32_t tint,float a9,float a10) {
    CHECK(context==expectedContext); CHECK(ref && ref->object);
    auto image=static_cast<Object*>(ref->object);
    CHECK(image->refs==2); CHECK(image->id>=0 && image->id<9);
    CHECK(a5==1 && a6==1 && a7==0 && a9==0 && a10==4294967296.0f);
    CHECK(tint==((std::uint32_t(tintAlpha)<<24)|0xffffffu));
    calls.push_back(Tile{image->id,x,y,0,0});
    return 0xfedcba9876543210ull; // RAX must not be interpreted as bool visibility.
}
static void Baseline() {
    CHECK(resource.refs==1);
    for(const auto& image:images) CHECK(image.refs==1);
}
int main() {
    managerVT[2]=reinterpret_cast<void*>(&LoadFake);
    resourceVT[15]=reinterpret_cast<void*>(&FrameFake);
    frameVT[1]=reinterpret_cast<void*>(&Destroy);
    resourceVT[1]=frameVT[1];
    Object manager{managerVT,1,-2};
    for(int i=0;i<9;++i) images[i]=Object{frameVT,1,i};
    Api api{NativeLoad,NativeFrame,NativeRelease,DrawFake};
    Body body;
    CHECK(!body.Submit(expectedContext,Grid{}));
    CHECK(body.Open(api,&manager,L"Interface/Tooltip90/body.img"));
    Grid g{31.0f,-17.0f,16,3,255};
    CHECK(Width(g)==204 && Height(g)==51);
    std::vector<Tile> expected;
    CHECK(Visit(g,[&](Tile t){expected.push_back(t);}));
    CHECK(expected.size()==90); // (16+2)*(3+2)
    // Exact no-overlap/no-gap coverage, not just mirroring the emit sequence.
    std::vector<unsigned char> coverage(204*51);
    for(const auto& t:expected) {
        int x=static_cast<int>(t.x-g.x),y=static_cast<int>(t.y-g.y);
        CHECK(x>=0 && y>=0 && x+t.width<=204 && y+t.height<=51);
        for(int dy=0;dy<t.height;++dy) for(int dx=0;dx<t.width;++dx)
            ++coverage[(y+dy)*204+x+dx];
    }
    for(auto n:coverage) CHECK(n==1);
    CHECK(body.Submit(expectedContext,g)); CHECK(calls.size()==90);
    for(std::size_t i=0;i<calls.size();++i) {
        CHECK(calls[i].frame==expected[i].frame);
        CHECK(calls[i].x==expected[i].x && calls[i].y==expected[i].y);
    }
    CHECK(calls.front().frame==0 && calls.back().frame==8);
    calls.clear(); tintAlpha=127; g.cfgAlpha=127;
    CHECK(body.Submit(expectedContext,g)); CHECK(calls.size()==90);
    auto count=calls.size(); g.rows=-1;
    CHECK(!body.Submit(expectedContext,g)); CHECK(calls.size()==count);
    g.rows=0; g.x=std::numeric_limits<float>::infinity();
    CHECK(!body.Submit(expectedContext,g)); CHECK(calls.size()==count);
    g.x=0; CHECK(!body.Submit(nullptr,g));
    std::vector<Tile> corners; CHECK(Visit(Grid{0,0,0,0},[&](Tile t){corners.push_back(t);}));
    CHECK(corners.size()==4 && corners[0].frame==0 && corners[1].frame==2 &&
          corners[2].frame==6 && corners[3].frame==8);
    body.Reset(); Baseline(); CHECK(destroyed==0);
    for(int bad=0;bad<9;++bad) {
        failFrame=bad; CHECK(!body.Open(api,&manager,L"Interface/Tooltip90/body.img"));
        Baseline(); CHECK(!body.Submit(expectedContext,Grid{}));
    }
    failFrame=-1;
    CHECK(!body.Open(api,nullptr,L"Interface/Tooltip90/body.img")); Baseline();
    CHECK(!body.Open(api,&manager,L"")); Baseline();
    {
        Body processLifetime;
        CHECK(processLifetime.Open(api,&manager,L"Interface/Tooltip90/body.img"));
    }
    CHECK(resource.refs==2); // Destructor never calls native after teardown.
    for(auto& image:images) CHECK(image.refs==2);
    // Offline fake cleanup is explicit; production keeps these refs to exit.
    for(auto& image:images) { NativeRef held{&image}; NativeRelease(held); }
    NativeRef heldResource{&resource}; NativeRelease(heldResource); Baseline();
    Object one{frameVT,1,99}; NativeRef last{&one}; NativeRelease(last);
    CHECK(last.object==nullptr && one.refs==0 && destroyed==1);
    NativeRelease(last); CHECK(destroyed==1);
    std::printf("background candidate: %d checks passed (offline only)\n",checks);
}
