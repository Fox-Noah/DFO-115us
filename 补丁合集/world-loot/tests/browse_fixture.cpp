#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <cassert>
#include <iostream>
#include <set>
#include <memory>
#include <map>
#include <chrono>
#include <cmath>
#include "../implementation.h"
using namespace world_loot_native;
namespace {
using Memory=std::array<unsigned char,2048>;
std::array<std::uintptr_t,100> table{};
std::map<std::wstring,std::unique_ptr<Memory>> controls;
std::map<void*,std::wstring> texts;
struct Section {Memory bytes{},root{},caption{},portrait{};std::vector<std::unique_ptr<Memory>> slots;std::vector<std::array<void*,5>> entries;};
std::vector<std::unique_ptr<Section>> sections;
std::vector<Ref> refs;
void* currentWindow;
void* currentGroup;
void* __fastcall GroupMock(void*,unsigned){return currentGroup;}
void* __fastcall DefinitionMock(void* p){return p;}
unsigned filled{},bound{},fallback{},destroyed{},serial{};
std::map<void*,Point> positions;
std::map<void*,Point> sizes;
std::map<void*,ClipRect> clips;
float localScale=1;
float __fastcall Scale(void*){return localScale;}
void __fastcall SetClip(void* p,const ClipRect* r){if(r){clips[p]=*r;At<ClipRect*>(p,688)=&clips[p];}else{clips.erase(p);At<ClipRect*>(p,688)=nullptr;}}
struct Frame {std::uintptr_t* table;long count{1};};
std::vector<std::unique_ptr<Frame>> frames;
void Init(Memory& m){At<std::uintptr_t*>(m.data(),0)=table.data();}
void __fastcall Show(void* p,bool value){At<bool>(p,500)=value;}
void __fastcall WriteText(void* p,const wchar_t* text){texts[p]=text;}
void __fastcall Resize(void* p,const Point* size){assert(size&&std::isfinite(size->x)&&std::isfinite(size->y));sizes[p]=*size;}
void __fastcall Destroy(void*){++destroyed;}
void __fastcall Clear(void* p){for(unsigned i=0;i<9;++i)reinterpret_cast<std::vector<NativeRow>*>(static_cast<char*>(p)+1760+24*i)->clear();}
void __fastcall Append(void* p,void*,const NativeRow* r){reinterpret_cast<std::vector<NativeRow>*>(p)->push_back(*r);}
void __fastcall StubFooter(void*,char){}
void Sync(){At<void*>(currentWindow,1736)=refs.data();At<void*>(currentWindow,1744)=refs.data()+refs.size();}
std::uintptr_t __fastcall Add(void*){
 auto s=std::make_unique<Section>();for(auto p:{&s->bytes,&s->root,&s->caption,&s->portrait})Init(*p);
 At<void*>(s->bytes.data(),8)=s->root.data();At<void*>(s->bytes.data(),56)=s->caption.data();At<void*>(s->bytes.data(),40)=s->portrait.data();
 refs.push_back({s->bytes.data(),nullptr});sections.push_back(std::move(s));Sync();return 0;
}
Section& From(void* p){for(auto& s:sections)if(s->bytes.data()==p)return *s;std::abort();}
std::uintptr_t __fastcall SectionSize(void* p,int count){
 auto& s=From(p);const auto cap=((count+6)/7)*7;
 while(s.slots.size()<static_cast<unsigned>(cap)){auto m=std::make_unique<Memory>();Init(*m);s.entries.push_back({m->data(),nullptr,nullptr,nullptr,nullptr});s.slots.push_back(std::move(m));}
 At<void*>(p,128)=s.entries.data();At<void*>(p,136)=s.entries.data()+s.entries.size();return 0;
}
std::uintptr_t __fastcall Fill(void* p,unsigned type,View<NativeRow>* view,const wchar_t* title,void** portrait){
 assert(type==42&&!*portrait&&title&&*title);auto& s=From(p);unsigned i{};
 for(auto r=view->begin;r!=view->end;++r,++i){assert(r->selection==-1&&r->group==0);At<unsigned>(s.slots[i]->data(),856)=r->id;At<void*>(s.slots[i]->data(),880)=reinterpret_cast<void*>(std::uintptr_t(r->id));}
 At<unsigned>(p,180)=i;filled+=i;return 0;
}
int __fastcall Height(void* p){return 24+32*((At<unsigned>(p,180)+6)/7);}
Ref* __fastcall FindMock(void*,Ref* r,const wchar_t* name){
 auto& m=controls[name];if(!m){m=std::make_unique<Memory>();Init(*m);At<int>(m->data(),336)=10000+serial++;}*r={m->data(),nullptr};return r;
}
void __fastcall Position(void* p,const Point* pos){positions[p]=*pos;}
Point* __fastcall GetPosition(void*,Point* p){*p={5,26};return p;}
float __fastcall ClipHeight(void* p){return sizes.count(p)?sizes[p].y:177;}
float __fastcall ClipWidth(void* p){return sizes.count(p)?sizes[p].x:230;}
unsigned scrollRefreshes{},scrollResets{},scrollCount{},scrollIndex{};
// 1419FB970 sets the native item count, then translates panel_list by the
// current index * window+1728. Exercise that contract, not a no-op mock.
void __fastcall Scroll(void* w){
 ++scrollRefreshes;const int range=At<int>(w,1732),step=At<int>(w,1728);assert(step>0);
 scrollCount=range?range/step+1:0;scrollIndex=std::min(scrollIndex,scrollCount);
 positions[At<void*>(w,1648)]={0,-float(scrollIndex*step)};
}
void __fastcall ScrollPosition(void* p,unsigned index,char notify,int){
 assert(p==At<void*>(currentWindow,1696));++scrollResets;scrollIndex=std::min(index,scrollCount);
 if(notify)Scroll(currentWindow); // native event7 -> 1419FB970
}
void* __fastcall FrameMock(const wchar_t* path,unsigned frame){assert(path&&*path&&frame<65535);auto p=std::make_unique<Frame>();p->table=table.data();auto out=p.get();frames.push_back(std::move(p));++bound;return out;}
std::uintptr_t __fastcall Fallback(void*){++fallback;return 123;}
std::uintptr_t __fastcall FallbackFooter(void*){return 0;}
unsigned mapCalls{},lastAction{},lastVisible{};
std::uintptr_t __fastcall ActionMock(void*,unsigned action,unsigned char visible){lastAction=action;lastVisible=visible;return 421;}
void __fastcall RefreshMock(void*,unsigned char,void*){++mapCalls;for(auto name:{L"IDC_WORLDMAP_HELLPARTY_BUTTON",L"IDC_WORLDMAP_HELLPARTY_EVENT_BUTTON",L"IDC_WORLDMAP_HELLPARTY_PCBANG_BENEFIT",L"IDC_WORLDMAP_RETURN_BUTTON"}){Ref r{};FindMock(nullptr,&r,name);Show(r.object,true);}}
std::uintptr_t __fastcall ModeMock(void* p,char mode){RefreshMock(p,mode,nullptr);return 422;}

}
int main(){
 using namespace world_loot_browse;unsigned checks{};const auto start=std::chrono::steady_clock::now();
 void* absent{};image=reinterpret_cast<std::uintptr_t>(&absent)-0xe683c08;
 assert(Rarity(199990001)==-1&&Rarity(199990015)==-1);
 assert(Rarity(FirstCarrier)==-1&&Rarity(FirstCarrier+1)==-1&&Rarity(FirstCarrier+2)==-1&&Rarity(FirstCarrier+8)==-1&&Rarity(FirstCarrier+7)==-1);
 for(std::size_t i=0;i<std::size(world_loot_data::GearPool);++i){assert(world_loot_data::GearPool[i].id==world_loot_browse_data::Items[i].id);assert(*SetName(Meta(world_loot_data::GearPool[i].id).set));}
 auto d=*std::begin(world_loot_data::Dungeons);d.base=1;
 // The real native record's maps and strings remain untouched; only its
 // borrowed item-index vector changes with the effective level/difficulty.
 alignas(8) std::array<unsigned char,200> record{};
 const unsigned carriers[]{FirstCarrier,FirstCarrier+1,FirstCarrier+2,FirstCarrier+3,FirstCarrier+6,FirstCarrier+4,FirstCarrier+8,FirstCarrier+7};
 At<View<unsigned>>(record.data(),0)={carriers,carriers+8,carriers+8};
 std::fill(record.begin()+24,record.end(),static_cast<unsigned char>(0xa7));const auto before=record;RewardView reward;
 for(unsigned level:{1u,14u,15u,59u,60u,79u,80u,100u})for(unsigned diff=0;diff<5;++diff){
  auto filtered=FilterRewards(record.data(),d,level,diff,reward);auto list=At<View<unsigned>>(filtered,0);
  std::vector<unsigned> expected{FirstCarrier+3,FirstCarrier+6};if(diff>=2&&level>=15)expected.push_back(FirstCarrier+4);
  assert(std::vector<unsigned>(list.begin,list.end)==expected);assert(!std::memcmp(static_cast<char*>(filtered)+24,record.data()+24,176));assert(record==before);++checks;
 }
 auto high=d;high.base=80;FilterRewards(record.data(),high,1,2,reward);assert(reward.ids.size()==3);
 Memory definition{};At<unsigned>(definition.data(),212)=d.id;groupOriginal=GroupMock;definitionOf=DefinitionMock;currentGroup=record.data();
 assert(DifficultyRewards(definition.data(),0)!=record.data());At<unsigned>(definition.data(),212)=0xffffffffu;assert(DifficultyRewards(definition.data(),0)==record.data());currentGroup=nullptr;assert(!DifficultyRewards(definition.data(),0));
 assert(Meta(100300743).set==0);
 // A particular set need not belong to the first dungeon in the catalog.
 auto dragon=d;bool assignedDragon{};
 for(const auto& candidate:world_loot_data::Dungeons){auto page=Catalog(candidate,100,3,4);for(auto& g:page.groups)if(g.set==11002){dragon=candidate;assignedDragon=true;}}
 auto merged=Catalog(dragon,100,3,4);unsigned dragonGroups{},dragonItems{};
 for(auto& g:merged.groups)if(g.set==11002){++dragonGroups;dragonItems+=static_cast<unsigned>(g.ids.size());assert(Heading(g).find(L" · ")==std::wstring::npos);for(auto id:g.ids)assert(id!=100300743);}
 assert(!assignedDragon||(dragonGroups==1&&dragonItems==3));
 for(unsigned level:{1u,14u,15u,59u,60u,79u,80u,100u})for(unsigned diff=1;diff<=5;++diff)for(unsigned rarity:{0u,1u,2u,3u,4u,6u,7u,8u}){
  auto page=Catalog(d,level,diff,rarity);std::set<unsigned> found,groups;
  if(rarity==7||rarity==8)assert(page.count==0);
  for(const auto& group:page.groups){
   assert(groups.insert(group.set).second);if(!group.set)assert(Heading(group)==L"散件");
   for(auto id:group.ids){assert(Meta(id).set==group.set);assert(found.insert(id).second);++checks;}
  }
  for(const auto& gear:world_loot_data::GearPool){const bool yes=world_loot::Featured(d,gear.id)&&gear.rarity==rarity&&world_loot::Eligible(gear,level,diff);assert(found.count(gear.id)==unsigned(yes));}
 }
 std::set<unsigned> budgetSizes,setSizes;unsigned standaloneGroups{},setGroups{};
 for(const auto& dungeon:world_loot_data::Dungeons){unsigned total{};std::set<unsigned> dungeonSets;
  for(unsigned rarity:{3u,6u,4u}){
   auto c=Catalog(dungeon,100,3,rarity);assert(!c.groups.empty());bool seenSet{};
   for(auto& group:c.groups){assert(Heading(group).find(L"腐蚀之渊")==std::wstring::npos&&Heading(group).find(L"深渊之鳞")==std::wstring::npos);if(group.set){seenSet=true;++setGroups;dungeonSets.insert(group.set);}else{assert(!seenSet);++standaloneGroups;}total+=static_cast<unsigned>(group.ids.size());for(auto id:group.ids){const auto& g=world_loot::FindGear(id);assert(!g.common&&g.global);}}
  }
  assert(total>=20&&total<=100&&dungeonSets.size()>=3&&dungeonSets.size()<=10);budgetSizes.insert(total);setSizes.insert(static_cast<unsigned>(dungeonSets.size()));
 }
 assert(budgetSizes.size()>=15&&setSizes.size()>=6);assert(standaloneGroups&&setGroups);
 table[1]=reinterpret_cast<std::uintptr_t>(&Destroy);table[2]=reinterpret_cast<std::uintptr_t>(&Show);table[86]=reinterpret_cast<std::uintptr_t>(&WriteText);
 table[20]=table[21]=reinterpret_cast<std::uintptr_t>(&Scale);
 api={Clear,Append,StubFooter,Add,SectionSize,Fill,Height,FindMock,Position,GetPosition,ClipHeight,Scroll,ScrollPosition,ClipWidth,Resize,SetClip};
 loadFrame=FrameMock;rowsOriginal=layoutOriginal=Fallback;populateOriginal=reinterpret_cast<Populate>(&Fallback);footerOriginal=FallbackFooter;
 Memory w{},root{},clip{},tab{},scroll{},list{};Init(w);Init(root);Init(clip);Init(tab);Init(scroll);Init(list);currentWindow=w.data();
 for(unsigned i=0;i<9;++i)new(w.data()+1760+24*i)std::vector<NativeRow>();
 At<void*>(w.data(),208)=root.data();At<void*>(w.data(),1632)=clip.data();At<void*>(w.data(),1696)=scroll.data();At<void*>(w.data(),1600)=tab.data();
 At<void*>(w.data(),1648)=list.data();At<int>(w.data(),1728)=20;
 const ClipRect originalClip{0,0,230,177};SetClip(clip.data(),&originalClip);
 At<unsigned>(w.data(),1540)=FirstCarrier+4;At<unsigned>(w.data(),1544)=std::find_if(std::begin(world_loot_data::Dungeons),std::end(world_loot_data::Dungeons),[](auto& x){return x.base>=100;})->id;At<unsigned>(w.data(),1548)=2;
 PopulateList(w.data());assert(browsing.window==w.data());
 // Actual wrappers hide the original tabs, allocate all rows at once,
 // reclaim navigation space and retain native item identities for hover.
 filled=bound=0;BuildBrowseRows(w.data());assert(filled==browsing.catalog.count&&filled==bound&&sections.size()==browsing.catalog.groups.size());checks+=filled;
 assert(!At<bool>(tab.data(),500));assert(sizes[clip.data()].y==240);assert(positions[browsing.body].y==3);assert(positions[browsing.close].y==278);
 // Size and explicit clip are independent in the real control. Merely
 // resizing to 240 leaves 63px hidden: this assertion fails without SetClip.
 assert(clips[clip.data()].bottom==240&&clips[clip.data()].right==230);
 assert(scrollRefreshes>=1&&scrollResets==1&&positions[list.data()].y==0);
 float contentHeight{};for(auto& s:sections)contentHeight+=Height(s->bytes.data())+2;
 assert(At<int>(w.data(),1732)==std::max(0,int(contentHeight-240)));
 if(scrollCount){ScrollPosition(scroll.data(),scrollCount,true,0);assert(positions[list.data()].y<0&&-positions[list.data()].y+240>=contentHeight);}
 for(auto& s:sections)for(auto& slot:s->slots)if(At<void*>(slot->data(),864)){assert(At<unsigned>(slot->data(),856)==reinterpret_cast<std::uintptr_t>(At<void*>(slot->data(),880)));}
 // Locked epic content still opens as an empty managed list.
 At<unsigned>(w.data(),1540)=FirstCarrier+4;At<unsigned>(w.data(),1544)=d.id;At<unsigned>(w.data(),1548)=0;PopulateList(w.data());filled=0;BuildBrowseRows(w.data());assert(!filled);
 assert(scrollCount==0&&scrollIndex==0&&positions[list.data()].y==0);
 At<unsigned>(w.data(),1548)=2;At<unsigned>(w.data(),1544)=std::find_if(std::begin(world_loot_data::Dungeons),std::end(world_loot_data::Dungeons),[](auto& x){return x.base>=100;})->id;PopulateList(w.data());BuildBrowseRows(w.data());
 assert(!At<bool>(controls[L"world_portrait_frame"]->data(),500));
 At<unsigned>(w.data(),1540)=10411368;PopulateList(w.data());assert(At<bool>(controls[L"world_portrait_frame"]->data(),500));for(auto& section:sections)assert(At<bool>(section->portrait.data(),500));assert(fallback==1);
 BuildBrowseRows(w.data());LayoutBrowse(w.data());assert(fallback==3);assert(sizes[clip.data()].y==177);assert(clips[clip.data()].bottom==177);
 // The Alter variant has a 201px clip and 20x203 scrollbar. Restore its
 // own geometry when leaving, rather than imposing the Ver2 dimensions.
 sizes[clip.data()]={230,201};sizes[scroll.data()]={20,203};
 localScale=1.25f;const ClipRect alterClip{0,0,287.5f,251.25f};SetClip(clip.data(),&alterClip);
 At<unsigned>(w.data(),1540)=FirstCarrier+4;PopulateList(w.data());BuildBrowseRows(w.data());assert(sizes[clip.data()].y==240);
 assert(clips[clip.data()].bottom==300&&clips[clip.data()].right==287.5f);
 At<unsigned>(w.data(),1540)=10411368;PopulateList(w.data());assert(sizes[clip.data()].y==201&&sizes[scroll.data()].x==20&&sizes[scroll.data()].y==203);
 assert(clips[clip.data()].bottom==251.25f);localScale=1;
 // Native map refreshes re-show both normal/event variants; the production
 // wrappers remove them and the PC-cafe badge while keeping Return to Town.
 std::array<unsigned char,4096> mapOwner{};At<void*>(mapOwner.data(),2304)=root.data();findMapButton=findMapImage=FindMock;mapRefreshOriginal=RefreshMock;hellModeOriginal=ModeMock;actionVisibleOriginal=ActionMock;
 for(unsigned mode=0;mode<2;++mode){RefreshMapActions(mapOwner.data(),1,nullptr);assert(RefreshHellMode(mapOwner.data(),static_cast<char>(mode))==422);
  for(auto name:{L"IDC_WORLDMAP_HELLPARTY_BUTTON",L"IDC_WORLDMAP_HELLPARTY_EVENT_BUTTON",L"IDC_WORLDMAP_HELLPARTY_PCBANG_BENEFIT"})assert(!At<bool>(controls[name]->data(),500));
  assert(At<bool>(controls[L"IDC_WORLDMAP_RETURN_BUTTON"]->data(),500));
 }
 for(unsigned action=0;action<15;++action){assert(ShowMapAction(mapOwner.data(),action,1)==421);assert(lastAction==action&&lastVisible==(action==1?0u:1u));}
 for(unsigned i=0;i<9;++i)reinterpret_cast<std::vector<NativeRow>*>(w.data()+1760+24*i)->~vector();
 std::cout<<"world-loot browse: "<<checks<<" checks; production adapters, all rarity coverage, merged standalone, native scrolling, no navigation, icon ownership; elapsed_ms="<<std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now()-start).count()<<"\n";
}
