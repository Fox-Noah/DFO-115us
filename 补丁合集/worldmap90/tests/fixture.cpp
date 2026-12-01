#include "../worldmap90.h"
#include <vector>
#include <cstdio>
#include <cstdlib>
using namespace worldmap90;
namespace {
int checks,buttons,extras,fallbacks,assigned;
struct FakeFrame {void** vt;int refs;int id;};
FakeFrame frames[448];
void* frameVt[2]{};void* resourceVt[16]{};void** resource=resourceVt;
std::uintptr_t controlVt[50]{};
std::array<unsigned char,0x700> self{};
std::array<unsigned char,0x400> left{},right{};
std::array<unsigned char,0x1400> dungeon{};
std::array<unsigned char,0x30> selection{};
int vb[2]{};
void* owner=nullptr;
struct Call {int id;float x,y,sx,sy;};
std::vector<Call> calls;
std::vector<Call> arrowCalls;
std::vector<Call> paintCalls;
struct ButtonState { bool down=false,over=false,active=true; };
ButtonState states[2];
bool shown=true, special=false, inParty=false, isLeader=true, custom=false;
Point parentOrigin{0,0},factor{1,1};
Point drawCacheDelta{0,0};
bool absoluteModeLost=false;
void Check(bool ok) {++checks;if(!ok){std::fprintf(stderr,"worldmap check %d failed\n",checks);std::exit(1);}}
bool __fastcall Visible(void*){return shown;}
bool __fastcall Excluded(void*){return special;}
bool __fastcall No(void*){return false;}
bool __fastcall Custom(void*){return custom;}
void* __fastcall ModeValue(){return nullptr;}
void* __fastcall PartyValue(){return inParty?selection.data():nullptr;}
bool __fastcall LeaderValue(){return isLeader;}
Ref* __fastcall GetFrame(void*,Ref* ref,int id){Check(id>=0&&id<448);ref->object=&frames[id];++frames[id].refs;return ref;}
std::uint64_t __fastcall DrawValue(void* context,float x,float y,Ref* ref,float sx,float sy,float a,std::uint32_t color,float,float){
    Check(context==Context(self.data()));
    Check(sx==factor.x&&sy==factor.y&&a==0&&color==0xffffffff);
    const int id=static_cast<FakeFrame*>(ref->object)->id;
    const Call value{id,x,y,sx,sy};
    (id>=3&&id<=10?arrowCalls:calls).push_back(value);
    paintCalls.push_back(value);return 0;
}
std::uintptr_t __fastcall Commit(void* p){
    float x=At<float>(p,0x90),y=At<float>(p,0x94);
    // Native buttons can belong to the page rather than the SwitchBox.
    // Model the observed page-space button drawing and a translated story parent.
    if(!At<unsigned char>(p,0x155)&&p==self.data()) {x+=parentOrigin.x;y+=parentOrigin.y;}
    At<float>(p,0xcc)=At<float>(p,0xa8)=At<float>(p,0x90)=x;
    At<float>(p,0xd0)=At<float>(p,0xac)=At<float>(p,0x94)=y;
    if(p==self.data()) {
        At<float>(p,0xa8)+=drawCacheDelta.x;
        At<float>(p,0xac)+=drawCacheDelta.y;
    }
    At<unsigned char>(p,0x155)=1;return 1;
}
std::uintptr_t __fastcall AbsolutePosition(void* p,float x,float y){
    At<float>(p,0x90)=x;At<float>(p,0x94)=y;At<unsigned char>(p,0x155)=1;
    Commit(p);return 7;
}
std::uintptr_t __fastcall LocalPosition(void* p,float x,float y){
    if(p==self.data()&&parentOrigin.x!=0)absoluteModeLost=true;
    At<float>(p,0x90)=x;At<float>(p,0x94)=y;At<unsigned char>(p,0x155)=0;
    Commit(p);return 7;
}
Point* __fastcall ScaleValue(void*,Point* out){*out=factor;return out;}
void __fastcall SetSize(void* p,float w,float h){At<float>(p,0xb0)=w;At<float>(p,0xb4)=h;}
std::uintptr_t __fastcall OriginalDungeon(void* p,void* data){At<void*>(p,0x590)=data;return 8;}
std::uintptr_t __fastcall Fallback(void*){++fallbacks;return 9;}
void __fastcall AssignValue(void*,Ref* ref){assigned=static_cast<FakeFrame*>(ref->object)->id;tooltip90_background::NativeRelease(*ref);}
bool __fastcall Pressed(void* child){
    ++buttons;
    void* p=self.data();
    const bool isLeft=child==left.data();
    Check(isLeft||child==right.data());
    const float offset=isLeft?9.0f:(At<int>(p,0x550)==4?90.0f:89.0f);
    Check(At<float>(child,0xa8)==At<float>(p,0xcc)+offset*factor.x);
    Check(At<float>(child,0xac)==At<float>(p,0xd0)+4*factor.y);
    Check(At<float>(child,0xcc)==At<float>(child,0xa8));
    return states[isLeft?0:1].down;
}
bool __fastcall Hovered(void* child){return states[child==left.data()?0:1].over;}
bool __fastcall Enabled(void* child){return states[child==left.data()?0:1].active;}
void Extras(void*){++extras;}
void Reset(){calls.clear();arrowCalls.clear();paintCalls.clear();buttons=extras=0;}
}
int main(int argc,char** argv){
    for(int i=0;i<448;++i)frames[i]={frameVt,1,i};
    resourceVt[15]=reinterpret_cast<void*>(&GetFrame);
    controlVt[40]=reinterpret_cast<std::uintptr_t>(&SetSize);
    image=reinterpret_cast<std::uintptr_t>(controlVt)-0xb13d9d0;
    At<void*>(self.data(),0)=controlVt;
    At<void*>(left.data(),0)=At<void*>(right.data(),0)=controlVt;
    At<void*>(self.data(),0x38)=vb;
    At<void*>(self.data(),0x588)=&resource;
    At<void*>(self.data(),0x4f8)=left.data();
    At<void*>(self.data(),0x540)=right.data();
    At<unsigned char>(self.data(),0x360)=255;
    At<int>(self.data(),0x550)=3;
    At<int>(self.data(),0x570)=1;
    for(int i=0;i<5;++i)At<int>(self.data(),0x5c8+i*4)=i<3?i:-1;
    At<void*>(selection.data(),8)=dungeon.data();
    At<int>(selection.data(),20)=2;
    for(int i=0;i<5;++i)At<unsigned char>(dungeon.data(),0xcfc+i)=1;
    visible=Visible;excludedDungeon=Excluded;excludedMode=No;customMarkers=Custom;
    mode=ModeValue;party=PartyValue;leader=LeaderValue;partyOwner=&owner;
    absOriginal=AbsolutePosition;localOriginal=LocalPosition;
    commitPosition=Commit;scale=ScaleValue;
    dungeonOriginal=OriginalDungeon;drawOriginal=Fallback;
    draw=DrawValue;assignBase=AssignValue;attachments=Extras;
    pressed=Pressed;hovered=Hovered;enabled=Enabled;

    // Parent supplies the modern balloon offset before attaching its dungeon.
    Check(Absolute(self.data(),100,50)==7);
    Check(At<float>(self.data(),0x90)==100);
    Check(Dungeon(self.data(),selection.data())==8);
    Check(At<float>(self.data(),0x90)==149&&At<float>(self.data(),0x94)==127);
    Check(At<float>(self.data(),0xb0)==118&&At<float>(self.data(),0xb4)==27&&assigned==91);
    Check(At<float>(left.data(),0x90)==158&&At<float>(left.data(),0x94)==131);
    Check(At<float>(right.data(),0x90)==238&&At<float>(right.data(),0x94)==131);
    Check(At<float>(left.data(),0xb0)==20&&At<float>(right.data(),0xb4)==19);
    Dungeon(self.data(),selection.data());
    Check(At<float>(self.data(),0x90)==149); // no accumulated translation
    Absolute(self.data(),200,100);
    Check(At<float>(self.data(),0x90)==249&&At<float>(self.data(),0x94)==177);
    Local(self.data(),100,50);
    Reset();Render(self.data());
    Check(calls.size()==5&&buttons==2&&extras==1);
    Check(calls[0].id==91&&calls[0].x==149&&calls[0].y==127);
    Check(calls[1].id==140&&calls[1].x==183&&calls[1].y==128);
    Check(calls[2].id==151&&calls[2].x==178&&calls[2].y==143);
    Check(calls[3].id==156&&calls[3].x==196&&calls[3].y==143);
    Check(calls[4].id==153&&calls[4].x==214);

    // Locked later slots remain hidden; party non-leader keeps its current slot.
    At<int>(selection.data(),20)=0;
    Reset();Render(self.data());Check(calls.size()==3);
    owner=selection.data();inParty=true;isLeader=false;
    Reset();Render(self.data());Check(calls.size()==4&&calls[3].id==156);
    At<unsigned char>(dungeon.data(),0x12d0)=1;
    Reset();Render(self.data());Check(calls.size()==5);
    owner=nullptr;inParty=false;At<unsigned char>(dungeon.data(),0x12d0)=0;
    At<int>(selection.data(),20)=4;

    // Missing difficulty indices retain their actual index and compact ordinal.
    At<int>(self.data(),0x5d0)=4;
    Reset();Render(self.data());Check(calls.back().id==155&&calls.back().x==214);
    custom=true;At<int>(dungeon.data(),0xd2c+16)=220;
    Reset();Render(self.data());Check(calls.back().id==220);custom=false;
    shown=false;Reset();Render(self.data());Check(calls.empty()&&buttons==0);shown=true;

    // Native presentation survives the special-mode transition and return.
    special=true;
    // Model old-classic -> special: its old selection is classic until original returns.
    excludedDungeon=No;
    auto old=dungeonOriginal;
    dungeonOriginal=+[](void* p,void* data)->std::uintptr_t{At<void*>(p,0x590)=data;excludedDungeon=Excluded;return 8;};
    Dungeon(self.data(),selection.data());
    Check(At<float>(self.data(),0x90)==100&&At<float>(self.data(),0x94)==50);
    Check(Render(self.data())==9&&fallbacks==1);
    special=false;dungeonOriginal=old;
    // Position setter supplies the unconverted special coordinates before next attach.
    special=true;Absolute(self.data(),100,50);special=false;
    At<void*>(self.data(),0x590)=nullptr;
    Dungeon(self.data(),selection.data());
    Check(At<float>(self.data(),0x90)==149);
    // All legal widths, including every selection in the five-slot layout.
    // Native click objects and visibility flags remain the same instances.
    for(int count=1;count<=5;++count) {
        At<int>(self.data(),0x550)=count;
        for(int i=0;i<5;++i)At<int>(self.data(),0x5c8+i*4)=i<count?i:-1;
        Layout(self.data());
        Check(assigned==Bases[count-1]);
        Check(At<float>(self.data(),0xb0)==(count==4?119.0f:118.0f));
        Check(At<void*>(self.data(),0x4f8)==left.data()&&At<void*>(self.data(),0x540)==right.data());
        for(int selected=0;selected<count;++selected) {
            At<int>(self.data(),0x570)=selected;
            Reset();Render(self.data());
            Check(buttons==2&&extras==1);
            Check(arrowCalls.size()==2);
            Check(arrowCalls[0].id==3&&arrowCalls[0].x==158&&arrowCalls[0].y==131);
            Check(arrowCalls[1].id==7&&arrowCalls[1].x==(count==4?239:238)&&arrowCalls[1].y==131);
            Check(calls[0].id==Bases[count-1]&&calls[1].id==139+selected);
            Check(calls.size()==static_cast<std::size_t>(count==1?2:count+2));
            if(count>1)for(int slot=0;slot<count;++slot) {
                Check(calls[2+slot].id==(slot==selected?Selected[count]:Markers[count*5+slot]));
                Check(calls[2+slot].x==149+29+slot*Steps[count]&&calls[2+slot].y==143);
            }
        }
    }
    // First story selection under a shifted parent: the old implementation
    // changed absolute -> local here and produced one bad frame, then recovered.
    At<int>(self.data(),0x550)=3;
    for(int i=0;i<5;++i)At<int>(self.data(),0x5c8+i*4)=i<3?i:-1;
    At<int>(self.data(),0x570)=0;
    At<void*>(self.data(),0x590)=nullptr;
    parentOrigin={-161,0};absoluteModeLost=false;
    Absolute(self.data(),768,329);
    Dungeon(self.data(),selection.data());
    Check(!absoluteModeLost&&At<unsigned char>(self.data(),0x155)==1);
    Check(At<float>(self.data(),0xcc)==817&&At<float>(self.data(),0xd0)==406);
    Reset();Render(self.data());
    Check(calls[0].x==817&&calls[0].y==406);
    Absolute(self.data(),768,329);
    Reset();Render(self.data());
    Check(calls[0].x==817&&calls[0].y==406); // first and later frames agree
    // A moved parent/cache cannot leave the bar and native button hit areas apart.
    At<float>(self.data(),0xa8)=-100;At<float>(left.data(),0xa8)=4;
    Reset();Render(self.data());Check(calls[0].x==817);
    factor={1.25f,1.25f};
    Absolute(self.data(),500,200);
    Reset();Render(self.data());
    Check(At<float>(left.data(),0xcc)==560.25f&&At<float>(right.data(),0xcc)==660.25f);
    Check(At<float>(left.data(),0xd0)==282);
    factor={1,1};parentOrigin={0,0};
    // EBBA60 uses the screen origin. A8/AC belong to the other native renderer;
    // different cached coordinates must not move pixels off their click areas.
    drawCacheDelta={-37,19};
    const Point scales[]={{0.75f,0.75f},{1,1},{1.2f,1.2f},{1.25f,0.8f},{1.5f,1.5f},{2,2}};
    for(const auto& value:scales)for(int count=1;count<=5;++count) {
        factor=value;
        At<int>(self.data(),0x550)=count;
        for(int i=0;i<5;++i)At<int>(self.data(),0x5c8+i*4)=i<count?i:-1;
        Absolute(self.data(),500,200);
        for(int selected=0;selected<count;++selected) {
            At<int>(self.data(),0x570)=selected;
            Reset();Render(self.data());
            Check(calls[0].x==At<float>(self.data(),0xcc)&&calls[0].y==At<float>(self.data(),0xd0));
            Check(calls[0].x!=At<float>(self.data(),0xa8));
            Check(calls[1].x==calls[0].x+34*factor.x&&calls[1].y==calls[0].y+factor.y);
            for(int side=0;side<2;++side) {
                void* child=side?right.data():left.data();
                Check(arrowCalls[side].x==At<float>(child,0xcc));
                Check(arrowCalls[side].y==At<float>(child,0xd0));
                Check(20*arrowCalls[side].sx==At<float>(child,0xb0)*factor.x);
                Check(19*arrowCalls[side].sy==At<float>(child,0xb4)*factor.y);
            }
        }
    }
    drawCacheDelta={0,0};factor={1,1};
    // Pixels must actually reach the same frame/context consumer as the bar.
    // Cover independent native button states and their pressed > hover > disabled priority.
    for(int l=0;l<8;++l)for(int r=0;r<8;++r) {
        states[0]={(l&1)!=0,(l&2)!=0,(l&4)!=0};
        states[1]={(r&1)!=0,(r&2)!=0,(r&4)!=0};
        Reset();Render(self.data());
        Check(arrowCalls.size()==2);
        for(int side=0;side<2;++side) {
            const int bits=side?r:l;
            const int expected=(side?7:3)+((bits&1)?2:(bits&2)?1:(bits&4)?0:3);
            Check(arrowCalls[side].id==expected);
            Check(arrowCalls[side].x==calls[0].x+(side?89:9));
            Check(arrowCalls[side].y==calls[0].y+4);
        }
    }
    for(const auto& f:frames)Check(f.refs==1);
    std::printf("worldmap90 fixture: %d checks passed; no client process\n",checks);
    if(argc>1) {
        factor={1,1};parentOrigin={0,0};drawCacheDelta={0,0};
        At<int>(self.data(),0x550)=2;At<int>(self.data(),0x570)=1;
        for(int i=0;i<5;++i)At<int>(self.data(),0x5c8+i*4)=i<2?i:-1;
        states[0]={false,false,true};states[1]={false,false,false};
        Absolute(self.data(),-49,-77);Reset();Render(self.data());
        FILE* output=nullptr;fopen_s(&output,argv[1],"w");Check(output!=nullptr);
        std::fprintf(output,"{\"frames\":[");
        int emitted=0;
        auto emit=[&](const Call& c) {
            std::fprintf(output,"%s{\"id\":%d,\"x\":%g,\"y\":%g,\"sx\":%g,\"sy\":%g}",
                         emitted++?",":"",c.id,c.x,c.y,c.sx,c.sy);
        };
        for(const auto& c:paintCalls)emit(c);
        std::fprintf(output,"]}\n");std::fclose(output);
    }
}
