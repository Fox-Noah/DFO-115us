#pragma once
#include <windows.h>
#include <array>
#include <cstdint>
#include <cstring>
#include "MinHook.h"
#include "../tooltip90/background90.h"

// Native 90CN SwitchBox: count-1 background, count-indexed marker/spacing.
// The 115US owner still decides the available slots, selection and requests.
namespace worldmap90 {
using Ref = tooltip90_background::NativeRef;
using Draw = void (__fastcall*)(void*,float,float,Ref*,float,float,float,std::uint32_t);
struct Point { float x, y; };
template<class T> T& At(void* p, std::size_t off) {
    return *reinterpret_cast<T*>(static_cast<char*>(p)+off);
}
constexpr int Bases[5] = {2,144,91,24,2};
constexpr int Selected[6] = {0,-1,150,156,72,21};
constexpr int Steps[6] = {21,-1,28,18,14,11};
constexpr int Markers[30] = {
    -1,-1,-1,-1,-1, -1,-1,-1,-1,-1,
    145,146,147,148,149, 151,152,153,154,155,
    25,26,27,28,29, 16,17,18,19,20};
std::uintptr_t image;
void (*logger)(const char*,const char*);
using Unary = std::uintptr_t (__fastcall*)(void*);
using Flag = bool (__fastcall*)(void*);
using SetPos = std::uintptr_t (__fastcall*)(void*,float,float);
using SetDungeon = std::uintptr_t (__fastcall*)(void*,void*);
using Mode = void* (__fastcall*)();
using Leader = bool (__fastcall*)();
Unary drawOriginal;
SetPos absOriginal, localOriginal;
SetDungeon dungeonOriginal;
Flag visible, excludedDungeon, customMarkers, excludedMode, pressed, hovered, enabled;
Mode mode, party;
Leader leader;
Draw draw;
using Assign=void (__fastcall*)(void*,Ref*);
using Scale=Point* (__fastcall*)(void*,Point*);
Assign assignBase;
Unary commitPosition;
Scale scale;
void** partyOwner;
void (*attachments)(void*);
struct Placement {
    float x,y,sx,sy;
    Point Position(float dx,float dy) const { return {x+dx*sx,y+dy*sy}; }
};
Placement Geometry(void* self) {
    Point factor;
    scale(self,&factor);
    // Native SwitchBox frames use A8/AC with EBD640. These coordinates
    // include the UI transform used by the hit rectangles in ECB810.
    return {At<float>(self,0xa8),At<float>(self,0xac),factor.x,factor.y};
}
// 90CN 32F4C10 sets margin=(9,4); 35A3B00 positions the right button
// from the actual bar width minus that margin and the button's 20px width.
constexpr float ArrowMargin=9.0f,ArrowTop=4.0f,ArrowWidth=20.0f,ArrowHeight=19.0f;
float BarWidth(void* self) { return At<int>(self,0x550)==4?119.0f:118.0f; }
float RightArrow(void* self) { return BarWidth(self)-ArrowMargin-ArrowWidth; }

bool Classic(void* self) {
    auto selection=At<void*>(self,0x590);
    if(!selection) return false;
    auto dungeon=At<void*>(selection,8);
    const int count=At<int>(self,0x550);
    if(count<1 || count>5 || At<int>(dungeon,0xe08)!=0
        || At<int>(dungeon,0x834)==122 || excludedDungeon(dungeon)) return false;
    return !excludedMode(mode());
}
bool Switch(void* self) {
    return At<std::uintptr_t>(self,0)==image+0xb13d9d0;
}
void* Context(void* self) {
    auto vb=At<void*>(self,0x38);
    return static_cast<char*>(self)+0x38+At<int>(vb,4);
}
void Frame(void* self, int id,const Placement& geometry,float x,float y) {
    if(id<0) return;
    Ref ref{};
    tooltip90_background::NativeFrame(At<void*>(self,0x588),&ref,id);
    const auto tint=(std::uint32_t(At<unsigned char>(self,0x360))<<24)|0xffffff;
    const auto point=geometry.Position(x,y);
    draw(Context(self),point.x,point.y,&ref,geometry.sx,geometry.sy,0.0f,tint);
    tooltip90_background::NativeRelease(ref);
}
void Arrow(void* self,std::size_t offset,int first) {
    void* child=At<void*>(self,offset+0x38);
    // Read the position and scale used by the native button's hit rectangle.
    const int state=pressed(child)?2:hovered(child)?1:!enabled(child)?3:0;
    Frame(self,first+state,Geometry(child),0,0);
}
void Size(void* control,float w,float h) {
    using Fn=void (__fastcall*)(void*,float,float);
    auto vt=At<std::uintptr_t*>(control,0);
    reinterpret_cast<Fn>(vt[0x140/8])(control,w,h);
}
void Child(void* self,std::size_t offset,float x,float y) {
    void* child=At<void*>(self,offset+0x38);
    Size(child,ArrowWidth,ArrowHeight);
    // 147007EE0 passes the logical page point to the button's +70 setter.
    // ECCCD0 clears +155 so the commit subtracts the parent's origin first.
    localOriginal(child,At<float>(self,0xcc)+x,At<float>(self,0xd0)+y);
    commitPosition(child);
}
void Buttons(void* self) {
    commitPosition(self);
    Child(self,0x4c0,ArrowMargin,ArrowTop);
    Child(self,0x508,RightArrow(self),ArrowTop);
}
void Layout(void* self) {
    const int count=At<int>(self,0x550);
    Ref base{};
    tooltip90_background::NativeFrame(At<void*>(self,0x588),&base,Bases[count-1]);
    assignBase(self,&base); // consumes base
    Size(self,BarWidth(self),27);
    Buttons(self);
}
std::uintptr_t __fastcall Absolute(void* self,float x,float y) {
    const bool classic=Switch(self)&&Classic(self);
    if(classic) { x+=49; y+=77; }
    auto result=absOriginal(self,x,y);
    if(classic) Buttons(self);
    return result;
}
std::uintptr_t __fastcall Local(void* self,float x,float y) {
    const bool classic=Switch(self)&&Classic(self);
    if(classic) { x+=49; y+=77; }
    auto result=localOriginal(self,x,y);
    if(classic) Buttons(self);
    return result;
}
std::uintptr_t __fastcall Dungeon(void* self,void* selection) {
    const bool was=Classic(self);
    auto result=dungeonOriginal(self,selection);
    const bool now=Classic(self);
    // Balloon positions can be supplied before the new dungeon is attached.
    // Convert once when crossing between classic and special presentations.
    if(now!=was) {
        const float sign=now?1.0f:-1.0f;
        // Native +155 distinguishes absolute screen positions from relative
        // positions. Do not reinterpret an absolute story-card anchor as local.
        auto position=At<unsigned char>(self,0x155)?absOriginal:localOriginal;
        position(self,At<float>(self,0x90)+49*sign,At<float>(self,0x94)+77*sign);
    }
    if(now) Layout(self);
    return result;
}
std::uintptr_t __fastcall Render(void* self) {
    if(!Classic(self)) return drawOriginal(self);
    if(!visible(self)) return 0;
    Buttons(self); // commit this frame's parent/position before native draw/hit areas
    const int count=At<int>(self,0x550);
    const int current=At<int>(self,0x570);
    const auto geometry=Geometry(self);
    Frame(self,Bases[count-1],geometry,0,0);
    Arrow(self,0x4c0,3);
    Arrow(self,0x508,7);
    auto selection=At<void*>(self,0x590);
    auto dungeon=At<void*>(selection,8);
    if(current>=0&&current<count) {
        const int actual=At<int>(self,0x5c8+current*4);
        // The existing Chinese name frame scales with the bar.
        Frame(self,139+actual,geometry,34,1);
    }
    bool isLeader=true;
    if(*partyOwner&&party()) isLeader=leader();
    int ordinal=-1;
    for(int slot=0;slot<5;++slot) {
        const int actual=At<int>(self,0x5c8+slot*4);
        if(actual==-1||At<unsigned char>(dungeon,0xcfc+actual)==0) continue;
        ++ordinal;
        if(!At<unsigned char>(dungeon,0x12d0)&&actual>At<int>(selection,20)
            &&(isLeader||slot!=current)) continue;
        int id;
        if(slot==current) id=Selected[count];
        else if(customMarkers(dungeon)) id=At<int>(dungeon,0xd2c+actual*4);
        else id=Markers[count*5+actual];
        Frame(self,id,geometry,29+ordinal*Steps[count],16);
    }
    attachments(self);
    return 0;
}
void NativeAttachments(void* self) {
    // Same native notification tree and hint renderer as 6B07108..6B07229.
    auto head=At<void*>(self,0x5a8);
    for(auto node=At<void*>(head,0);node!=head;) {
        auto animation=At<void*>(node,0x28);
        if(At<unsigned char>(node,0x38)&&animation) {
            reinterpret_cast<void (__fastcall*)(void*)>(image+0x6b34310)(animation);
            using Animate=void (__fastcall*)(void*,float,float,int,bool,float,bool);
            reinterpret_cast<Animate>(image+0x6b456f0)(animation,
                At<float>(self,0xcc)-8,At<float>(self,0xd0)-8,0,true,-1.0f,true);
        }
        auto right=At<void*>(node,0x10);
        if(!At<unsigned char>(right,0x19)) {
            node=right;
            while(!At<unsigned char>(At<void*>(node,0),0x19))node=At<void*>(node,0);
        } else {
            auto parent=At<void*>(node,8);
            while(!At<unsigned char>(parent,0x19)&&node==At<void*>(parent,0x10)) {
                node=parent;parent=At<void*>(parent,8);
            }
            node=parent;
        }
    }
    auto hint=At<void*>(self,0x5b8);
    if(hint) {
        Point factor;
        scale(self,&factor);
        using Hint=void (__fastcall*)(void*,float,float,Point*);
        reinterpret_cast<Hint>(image+0x6b08d80)(hint,At<float>(self,0xcc),At<float>(self,0xd0),&factor);
    }
}
}

inline bool InstallWorldmap90(HMODULE exe,void (*log)(const char*,const char*)) {
    using namespace worldmap90;
    image=reinterpret_cast<std::uintptr_t>(exe); logger=log;
    struct Guard { unsigned rva; std::array<unsigned char,16> bytes; };
    constexpr Guard guards[]={
        {0x6b06990,{0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d}},
        {0x6b09770,{0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d}},
        {0x6ecc700,{0x48,0x83,0xec,0x28,0x48,0x8d,0x54,0x24,0x48,0xf3,0x0f,0x11,0x4c,0x24,0x48,0xf3}},
        {0x6ecccd0,{0x48,0x83,0xec,0x28,0x48,0x8b,0x01,0x48,0x8d,0x54,0x24,0x30,0xf3,0x0f,0x11,0x4c}},
        {0x6ebd640,{0x48,0x8b,0xc4,0x57,0x48,0x83,0xec,0x70,0x48,0xc7,0x40,0xc8,0xfe,0xff,0xff,0xff}},
        {0x6ecb810,{0x48,0x8b,0xc4,0x55,0x53,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48}},
        {0x6ec9ed0,{0x40,0x57,0x48,0x83,0xec,0x40,0x48,0xc7,0x44,0x24,0x20,0xfe,0xff,0xff,0xff,0x48}},
        {0x6ecff40,{0x48,0x83,0xec,0x28,0x80,0xb9,0x8d,0x00,0x00,0x00,0x00,0x74,0x1d,0x8b,0x81,0xf0}},
        {0x6ed0090,{0x80,0xb9,0x8d,0x00,0x00,0x00,0x00,0x74,0x21,0x8b,0x81,0xf0,0x01,0x00,0x00,0x39}},
        {0x6eca4a0,{0x0f,0xb6,0x81,0x8d,0x00,0x00,0x00,0xc3,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc}},
    };
    for(auto& g:guards) if(std::memcmp(reinterpret_cast<void*>(image+g.rva),g.bytes.data(),16)) {
        log("worldmap90_guard_failed","native-entry-bytes");return false;
    }
    visible=reinterpret_cast<Flag>(image+0x1fb6530);
    excludedDungeon=reinterpret_cast<Flag>(image+0x5b36ae0);
    customMarkers=reinterpret_cast<Flag>(image+0x5b34650);
    mode=reinterpret_cast<Mode>(image+0x22a7a60);
    excludedMode=reinterpret_cast<Flag>(image+0x22b2960);
    party=reinterpret_cast<Mode>(image+0x2e0a3e0);
    leader=reinterpret_cast<Leader>(image+0x5f152a0);
    draw=reinterpret_cast<Draw>(image+0x6ebd640);
    assignBase=reinterpret_cast<Assign>(image+0x7008290);
    pressed=reinterpret_cast<Flag>(image+0x6ecff40);
    hovered=reinterpret_cast<Flag>(image+0x6ed0090);
    enabled=reinterpret_cast<Flag>(image+0x6eca4a0);
    commitPosition=reinterpret_cast<Unary>(image+0x6ecb810);
    scale=reinterpret_cast<Scale>(image+0x6ec9ed0);
    partyOwner=reinterpret_cast<void**>(image+0xe66c090);
    attachments=NativeAttachments;
    struct Hook {unsigned rva;void* replacement;void** original;};
    Hook hooks[]={
        {0x6b06990,reinterpret_cast<void*>(&Render),reinterpret_cast<void**>(&drawOriginal)},
        {0x6b09770,reinterpret_cast<void*>(&Dungeon),reinterpret_cast<void**>(&dungeonOriginal)},
        {0x6ecc700,reinterpret_cast<void*>(&Absolute),reinterpret_cast<void**>(&absOriginal)},
        {0x6ecccd0,reinterpret_cast<void*>(&Local),reinterpret_cast<void**>(&localOriginal)}};
    int made=0;
    for(auto& h:hooks) {
        if(MH_CreateHook(reinterpret_cast<void*>(image+h.rva),h.replacement,h.original)!=MH_OK) {
            for(int i=0;i<made;++i) MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
            log("worldmap90_install_failed","create");return false;
        }
        ++made;
    }
    for(auto& h:hooks) if(MH_QueueEnableHook(reinterpret_cast<void*>(image+h.rva))!=MH_OK) {
        for(auto& item:hooks) MH_RemoveHook(reinterpret_cast<void*>(image+item.rva));
        log("worldmap90_install_failed","queue");return false;
    }
    if(MH_ApplyQueued()!=MH_OK) {
        for(auto& h:hooks) MH_RemoveHook(reinterpret_cast<void*>(image+h.rva));
        log("worldmap90_install_failed","enable");return false;
    }
    log("worldmap90_installed","revision=7;native-frame-ui-transform;native-child-position-setter;native-button-hit-origin;story-anchor-mode;five-slots");
    return true;
}
