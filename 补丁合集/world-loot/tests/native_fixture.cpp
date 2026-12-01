#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <array>
#include <iostream>
#include "../implementation.h"

using namespace world_loot_native;
namespace {
unsigned originals{},writes{},checks{};
constexpr std::uintptr_t OriginalResult=0x112233;
struct Control { std::uintptr_t* table; bool shown; std::wstring text; };
std::uintptr_t __fastcall Original(void*) { ++originals;return OriginalResult; }
void __fastcall FixtureVisible(void* self,bool shown) { ++writes;static_cast<Control*>(self)->shown=shown; }
void __fastcall FixtureText(void* self,const WideView* view) {
 ++writes;
 static_cast<Control*>(self)->text.assign(view->capacity<8?view->small:view->pointer,view->length);
}
__declspec(noinline) std::uintptr_t Invoke(void* window) {return LootRates(window);}
int InvokeObserved(void* window,std::uintptr_t* result) {
 __try { *result=Invoke(window);return 0; }
 __except(GetExceptionCode()==EXCEPTION_ACCESS_VIOLATION?EXCEPTION_EXECUTE_HANDLER:EXCEPTION_CONTINUE_SEARCH) {return 1;}
}
}
int main() {
 // The native actor manager is absent in this isolated host. No client code
 // or process is loaded; the full production footer wrapper is exercised.
 void* manager{};image=reinterpret_cast<std::uintptr_t>(&manager)-0xe683c08;
 footerOriginal=&Original;
 std::array<std::uintptr_t,85> vtable{};
 vtable[2]=reinterpret_cast<std::uintptr_t>(&FixtureVisible);vtable[84]=reinterpret_cast<std::uintptr_t>(&FixtureText);
 alignas(8) std::array<unsigned char,2048> window{};
 const auto* dungeon=std::begin(world_loot_data::Dungeons);
 for(unsigned carrier:{199990010u,199990011u,199990012u,199990013u,199990014u,199990016u,199990017u,199990018u})for(unsigned diff=0;diff<5;++diff)for(unsigned mask=0;mask<8;++mask) {
  Control label{vtable.data(),true,L""},blank{vtable.data(),true,L""},rich{vtable.data(),false,L""};
  At<unsigned>(window.data(),1540)=carrier;At<unsigned>(window.data(),1544)=dungeon->id;At<unsigned>(window.data(),1548)=diff;
  At<void*>(window.data(),1584)=mask&1?&label:nullptr;
  At<void*>(window.data(),1976)=mask&2?&blank:nullptr;
  At<void*>(window.data(),1992)=mask&4?&rich:nullptr;
  const auto before=originals;writes=0;std::uintptr_t result{};
  if(InvokeObserved(window.data(),&result)) {
   std::cerr<<"access violation: carrier="<<carrier<<" difficulty="<<diff<<" native footer controls mask="<<mask<<"\n";
   return 10;
  }
  if(mask!=7||world_loot_browse::Rarity(carrier)<0) {
   if(originals!=before+1||writes||result!=OriginalResult)return 11;
  }else {
   if(originals!=before||writes!=3||blank.shown||!rich.shown||rich.text!=world_loot::Rates(*dungeon,0,diff+1))return 12;
  }
  ++checks;
 }
 // Other native reward carriers and unknown dungeons stay with the original.
 for(unsigned carrier:{10411368u,199990010u}) {
  At<unsigned>(window.data(),1540)=carrier;At<unsigned>(window.data(),1544)=carrier==10411368?1:0xffffffffu;
  std::uintptr_t result{};const auto before=originals;
  if(InvokeObserved(window.data(),&result)||originals!=before+1||result!=OriginalResult)return 13;
  ++checks;
 }
 std::cout<<"world-loot native footer: "<<checks<<" cases passed; visible and retired rarity carriers, five difficulties, every optional-control combination; no client process\n";
}
