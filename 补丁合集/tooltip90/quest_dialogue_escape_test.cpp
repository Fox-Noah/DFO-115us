#include "quest_dialogue_escape.h"
#include <array>
#include <cassert>
#include <cstdio>

namespace q = quest_dialogue_escape;
q::Native api{};
int skips{}, advances{}, closes{};
void* other{};
void __fastcall NativeClose(void*) { ++closes; }
void __fastcall NativeAdvance(void* object) {
    ++advances;
    q::Field<unsigned char>(object,0xea8)=1; // native terminal: action controls ready
    q::Close(object,api); // native close branch must hold only the skipped window
    if(other)q::Close(other,api);
}
void __fastcall NativeSkip(void* object,bool finish) {
    ++skips;
    assert(finish);
    q::Field<int>(object,0xae8)=2;
    q::Advance(object,0x6975c08,api);
}

int main() {
    api={NativeSkip,NativeAdvance,NativeClose};
    for(auto caller:{std::uintptr_t{0x6947853},std::uintptr_t{0x6947772}}) {
        alignas(8) std::array<unsigned char,0x1800> object{};
        alignas(8) std::array<unsigned char,0x2d0> pages{};
        auto* dialogue=object.data();
        q::Field<int>(dialogue,0xa9c)=1;
        q::Field<void*>(dialogue,0x640)=dialogue;
        q::Field<std::uintptr_t>(dialogue,0x8a8)=reinterpret_cast<std::uintptr_t>(pages.data());
        q::Field<std::uintptr_t>(dialogue,0x8b0)=reinterpret_cast<std::uintptr_t>(pages.data()+pages.size());
        skips=advances=closes=0;
        q::Skip(dialogue,true,caller,api);
        assert(skips==1 && advances==1 && closes==0);
        assert(q::Field<int>(dialogue,0xae8)==2 && q::Field<unsigned char>(dialogue,0xea8)==1);
        assert(q::skipping==nullptr);
        // An ordinary action after Escape keeps its original close operation.
        q::Advance(dialogue,0x1234,api);
        assert(advances==2 && closes==1);
        // A different dialogue's close is never blocked by the scope.
        other=pages.data(); q::Field<unsigned char>(dialogue,0xea8)=0;
        q::Skip(dialogue,true,caller,api);
        assert(closes==2);other=nullptr;
        // Once choices are showing, Escape follows the native path.
        assert(!q::ShowChoices(dialogue,caller,api));
        q::Field<unsigned char>(dialogue,0xea8)=0;
        q::Field<std::uintptr_t>(dialogue,0x8b0)++;
        assert(!q::ShowChoices(dialogue,caller,api));
        assert(!q::ShowChoices(dialogue,0x1234,api));
    }
    std::puts("ESC native quest transition / scoped close / normal continuation passed");
}
