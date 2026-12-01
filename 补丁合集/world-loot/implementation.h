#pragma once
#include <windows.h>
#include <MinHook.h>
#include <cstring>
#include <intrin.h>
#include <map>
#include "policy.h"
#include "browse.h"
namespace world_loot_native {
inline std::uintptr_t image{};
template<class T> T& At(void* p,std::size_t offset){return *reinterpret_cast<T*>(static_cast<char*>(p)+offset);}
template<class Fn> Fn Native(std::uintptr_t rva){return reinterpret_cast<Fn>(image+rva);}
// Retain the native weak control block, not a naked borrowed item address.
// Closing/replacing the preview may destroy an item and reuse its address;
// its original owner's live-reference count must still be nonzero to match.
inline std::map<void*,void*> previewItems;
inline void ClearPreviewItems(){
 for(const auto& entry:previewItems){
  auto owner=entry.second;
  if(_InterlockedDecrement(reinterpret_cast<volatile long*>(static_cast<char*>(owner)+12))==0)
   reinterpret_cast<void(__fastcall*)(void*)>(At<std::uintptr_t>(At<void*>(owner,0),8))(owner);
 }
 previewItems.clear();
}
inline void RememberPreviewItem(void* control){
 // 14501A490 calls 1402DCDC0(control+872,...); that wrapper stores
 // its object at +8 and the shared owner at +16, hence +880/+888.
 auto owner=At<void*>(control,888);auto item=At<void*>(control,880);
 if(owner && item && At<int>(owner,8)>0 && previewItems.emplace(item,owner).second)
  _InterlockedIncrement(reinterpret_cast<volatile long*>(static_cast<char*>(owner)+12));
}
inline bool IsPreviewItem(void* item){
 const auto found=previewItems.find(item);
 return found!=previewItems.end() && At<int>(found->second,8)>0;
}
using Populate=void(__fastcall*)(void*);
using Range=std::uintptr_t(__fastcall*)(void*,int*,int*,void*);
inline Populate populateOriginal{};
inline Range rangeOriginal{};
using Footer=std::uintptr_t(__fastcall*)(void*);
inline Footer footerOriginal{};
inline unsigned ActorLevel(){
 auto manager=*reinterpret_cast<void**>(image+0xe683c08);
 if(!manager)return 0;
 auto actor=Native<void*(__fastcall*)(void*)>(0x5f0ba60)(manager);
 if(!actor)return 0;
 int level{};Native<std::uintptr_t(__fastcall*)(void*,int*)>(0x6e920a0)(static_cast<char*>(actor)+164,&level);
 return static_cast<unsigned>(level);
}
inline void __fastcall PopulateList(void* window);
inline bool Managed(void* window){return world_loot_browse::Rarity(At<unsigned>(window,1540))>=0&&world_loot::FindDungeon(At<unsigned>(window,1544));}
struct WideView {
 union{wchar_t small[8];const wchar_t* pointer;};
 std::size_t length,capacity;
 explicit WideView(const std::wstring& text):length(text.size()),capacity(text.size()<8?7:text.size()){
  if(capacity==7){std::memset(small,0,sizeof(small));std::memcpy(small,text.data(),length*sizeof(wchar_t));}
  else pointer=text.c_str();
 }
};
static_assert(sizeof(WideView)==32&&offsetof(WideView,length)==16);
inline std::uintptr_t __fastcall LootRates(void* window){
 const auto carrier=At<unsigned>(window,1540);
 const auto* dungeon=world_loot::FindDungeon(At<unsigned>(window,1544));
 if(!dungeon||world_loot_browse::Rarity(carrier)<0)return footerOriginal(window);
 auto* blank=At<void*>(window,1976);auto* rich=At<void*>(window,1992);
 // Native 1419FB3D0 requires all three optional footer controls. The classic
 // reward window may omit this whole area while retaining its item list.
 if(!At<void*>(window,1584)||!blank||!rich)return footerOriginal(window);
 auto text=world_loot::Rates(*dungeon,ActorLevel(),At<unsigned>(window,1548)+1);WideView view(text);
 auto visible=[](void* control,bool value){reinterpret_cast<void(__fastcall*)(void*,bool)>(At<std::uintptr_t>(At<void*>(control,0),16))(control,value);};
 visible(blank,false);visible(rich,true);
 // Native 1419FB3D0 calls this same const-reference setter, then destroys
 // its source string. The rich control copies the text and retains no view.
 reinterpret_cast<void(__fastcall*)(void*,const WideView*)>(At<std::uintptr_t>(At<void*>(rich,0),672))(rich,&view);
 return 0;
}
inline std::uintptr_t __fastcall LevelRange(void* selection,int* minimum,int* maximum,void* dungeonOwner){
 const auto result=rangeOriginal(selection,minimum,maximum,dungeonOwner);
 // Only the region-map balloon presentation. Entry qualifications keep their
 // original minimum level and quest/awakening consumers.
 if(reinterpret_cast<std::uintptr_t>(_ReturnAddress())==image+0x6b04cfd){
  auto definition=Native<void*(__fastcall*)(void*)>(0x157c80)(dungeonOwner);
  if(const auto* dungeon=world_loot::FindDungeon(At<unsigned>(definition,212))){
   *minimum=*maximum=static_cast<int>(world_loot::Level(*dungeon,ActorLevel()));
  }
 }
 return result;
}
#include "native_browse.h"
#include "native_rewards.h"
#include "native_map.h"
inline bool Install(HMODULE exe,void(*log)(const char*,const char*)){
 image=reinterpret_cast<std::uintptr_t>(exe);
 browseLog=log;
 InitBrowseApi();
 findMapButton=Native<FindAction>(0x5f6b3d0);findMapImage=Native<FindAction>(0x5f6b5e0);
 definitionOf=Native<DungeonDefinition>(0x157c80);
 struct Guard{unsigned rva;unsigned char bytes[16];};
 constexpr Guard guards[]{
  {0x19fab30,{0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d,0x6c,0x24}},
  {0x6d34ec0,{0x41,0x56,0x48,0x83,0xec,0x30,0x48,0xc7,0x44,0x24,0x20,0xfe,0xff,0xff,0xff,0x48}},
  {0x19f6670,{0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d}},
  {0x5f0ba60,{0x40,0x57,0x48,0x83,0xec,0x50,0x48,0xc7,0x44,0x24,0x20,0xfe,0xff,0xff,0xff,0x48}},
  {0x6e920a0,{0x8b,0x01,0x35,0x5c,0x02,0x2a,0x1f,0x83,0xe8,0x04,0x89,0x02,0xc3,0xcc,0xcc,0xcc}},
  {0x19fb3d0,{0x48,0x8b,0xc4,0x55,0x41,0x56,0x41,0x57,0x48,0x8d,0x68,0xd8,0x48,0x81,0xec,0x10}},
  #include "browse_guards.h"
  {0x5a88860,{0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0x01,0x48,0x8b,0xd9,0xff,0x90,0xf0,0x03}},
  {0x5a86190,{0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0x01,0x48,0x8b,0xd9,0xff,0x90,0xf0,0x03}},
 };
 for(const auto& g:guards)if(std::memcmp(reinterpret_cast<void*>(image+g.rva),g.bytes,16)){log("world_loot_install","failed: native consumer bytes");return false;}
 struct Hook{unsigned rva;void* replacement;void** original;};
 const Hook hooks[]{
  {0x6d533a0,reinterpret_cast<void*>(&RefreshMapActions),reinterpret_cast<void**>(&mapRefreshOriginal)},
  {0x6d511a0,reinterpret_cast<void*>(&RefreshHellMode),reinterpret_cast<void**>(&hellModeOriginal)},
  {0x6d527b0,reinterpret_cast<void*>(&ShowMapAction),reinterpret_cast<void**>(&actionVisibleOriginal)},
  {0x19fab30,reinterpret_cast<void*>(&PopulateList),reinterpret_cast<void**>(&populateOriginal)},
  {0x6d34ec0,reinterpret_cast<void*>(&LevelRange),reinterpret_cast<void**>(&rangeOriginal)},
  {0x19fb3d0,reinterpret_cast<void*>(&LootRates),reinterpret_cast<void**>(&footerOriginal)},
  {0x19fbe10,reinterpret_cast<void*>(&BuildBrowseRows),reinterpret_cast<void**>(&rowsOriginal)},
  {0x19fbc60,reinterpret_cast<void*>(&LayoutBrowse),reinterpret_cast<void**>(&layoutOriginal)},
  {0x5b2e740,reinterpret_cast<void*>(&DifficultyRewards),reinterpret_cast<void**>(&groupOriginal)},
 };
 unsigned made{},enabled{};
 for(const auto& h:hooks){if(MH_CreateHook(reinterpret_cast<void*>(image+h.rva),h.replacement,h.original)!=MH_OK)break;++made;}
 if(made==std::size(hooks))for(const auto& h:hooks){if(MH_EnableHook(reinterpret_cast<void*>(image+h.rva))!=MH_OK)break;++enabled;}
 if(enabled!=std::size(hooks)){
  for(unsigned i=0;i<enabled;++i)MH_DisableHook(reinterpret_cast<void*>(image+hooks[i].rva));
  for(unsigned i=0;i<made;++i)MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
  log("world_loot_install","failed: own hooks rolled back");return false;
 }
 log("world_loot_install","ready: featured rarity / complete sets / merged standalone; native scrolling; global and target routes");return true;
}
}
