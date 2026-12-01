// Included inside world_loot_native after its native string and RVA helpers.
using Unary=std::uintptr_t(__fastcall*)(void*);
inline Unary rowsOriginal{},layoutOriginal{};
inline void(*browseLog)(const char*,const char*){};
struct Ref {void* object{};void* owner{};};
struct Point {float x,y;};
struct ClipRect {float left,top,right,bottom;};
struct NativeRow {unsigned id;int group;unsigned owned,flags;int selection;};
static_assert(sizeof(NativeRow)==20);
template<class T> struct View {const T* begin;const T* end;const T* capacity;};
struct BrowseApi {
 void(__fastcall* clear)(void*);
 void(__fastcall* append)(void*,void*,const NativeRow*);
 void(__fastcall* footerLayout)(void*,char);
 std::uintptr_t(__fastcall* addSection)(void*);
 std::uintptr_t(__fastcall* sectionSize)(void*,int);
 std::uintptr_t(__fastcall* sectionFill)(void*,unsigned,View<NativeRow>*,const wchar_t*,void**);
 int(__fastcall* sectionHeight)(void*);
 Ref*(__fastcall* find)(void*,Ref*,const wchar_t*);
 void(__fastcall* position)(void*,const Point*);
 Point*(__fastcall* getPosition)(void*,Point*);
 float(__fastcall* height)(void*);
 void(__fastcall* scroll)(void*);
 void(__fastcall* scrollPosition)(void*,unsigned,char,int);
 float(__fastcall* width)(void*);
 void(__fastcall* setSize)(void*,const Point*);
 void(__fastcall* setClip)(void*,const ClipRect*);
} inline api{};
inline void InitBrowseApi(){
 api={Native<decltype(api.clear)>(0x19f78e0),Native<decltype(api.append)>(0x28ffb0),Native<decltype(api.footerLayout)>(0x19fcf30),
 Native<decltype(api.addSection)>(0x19f5b20),Native<decltype(api.sectionSize)>(0x19fba00),Native<decltype(api.sectionFill)>(0x19fa280),Native<decltype(api.sectionHeight)>(0x19f87c0),
 Native<decltype(api.find)>(0x6ec8e30),Native<decltype(api.position)>(0x6ecc720),Native<decltype(api.getPosition)>(0x6ec94a0),Native<decltype(api.height)>(0x6ec9470),
 Native<decltype(api.scroll)>(0x19fb970),Native<decltype(api.scrollPosition)>(0x6ee5740),Native<decltype(api.width)>(0x6eca0b0),Native<decltype(api.setSize)>(0x6ecd290),Native<decltype(api.setClip)>(0x6ed3220)};
}
inline void Release(Ref& r){
 if(r.owner){auto p=static_cast<int*>(r.owner);if(_InterlockedDecrement(reinterpret_cast<volatile long*>(p+2))==0){
  reinterpret_cast<void(__fastcall*)(void*)>(At<std::uintptr_t>(At<void*>(p,0),0))(p);
  if(_InterlockedDecrement(reinterpret_cast<volatile long*>(p+3))==0)reinterpret_cast<void(__fastcall*)(void*)>(At<std::uintptr_t>(At<void*>(p,0),8))(p);
 }}r={};
}
inline void Visible(void* p,bool value){if(p)reinterpret_cast<void(__fastcall*)(void*,bool)>(At<std::uintptr_t>(At<void*>(p,0),16))(p,value);}
inline void Text(void* p,const std::wstring& value){if(p)reinterpret_cast<void(__fastcall*)(void*,const wchar_t*)>(At<std::uintptr_t>(At<void*>(p,0),688))(p,value.c_str());}
// Use the verified UIControl size setter. A guessed vslot is not this API.
// 146ECD290 borrows a Point and writes the fields used by width/height getters.
inline void Size(void* p,float x,float y){if(p){const Point size{x,y};api.setSize(p,&size);}}
// 1419F8C60 initializes a separate cached clip, unaffected by SetSize.
// Match its local X/Y scale contract; 146ED3220 updates both clip copies.
inline ClipRect ViewportClip(void* p){
 auto scale=[&](unsigned offset){return reinterpret_cast<float(__fastcall*)(void*)>(At<std::uintptr_t>(At<void*>(p,0),offset))(p);};
 return {0,0,api.width(p)*scale(160),api.height(p)*scale(168)};
}
inline void* FindControl(void* root,const wchar_t* name){Ref r{};api.find(root,&r,name);auto p=r.object;Release(r);return p;}
inline void* Find(void* window,const wchar_t* name){return FindControl(At<void*>(window,208),name);}
struct BrowseState {
 void* window{};world_loot_browse::Page catalog;
 void* body{};void* close{};Point bodyOrigin{},closeOrigin{},bodySize{},clipSize{},boardSize{},scrollSize{},rootSize{};bool bodyMoved{};
 ClipRect clipOrigin{};bool hadClip{};
} inline browsing;
inline Point ControlSize(void* p){return p?Point{api.width(p),api.height(p)}:Point{};}
inline void RestoreSize(void* p,const Point& size){Size(p,size.x,size.y);}
inline void HideBrowse(void* window){
 if(browsing.window==window&&browsing.bodyMoved){if(browsing.body)api.position(browsing.body,&browsing.bodyOrigin);if(browsing.close)api.position(browsing.close,&browsing.closeOrigin);RestoreSize(browsing.body,browsing.bodySize);RestoreSize(At<void*>(window,1632),browsing.clipSize);RestoreSize(Find(window,L"itemBoard"),browsing.boardSize);RestoreSize(At<void*>(window,1696),browsing.scrollSize);RestoreSize(At<void*>(window,208),browsing.rootSize);if(auto clip=At<void*>(window,1632))api.setClip(clip,browsing.hadClip?&browsing.clipOrigin:nullptr);browsing.bodyMoved=false;}
 if(browsing.window==window){
  const auto count=(At<std::uintptr_t>(window,1744)-At<std::uintptr_t>(window,1736))/16;
  for(std::size_t i=0;i<count;++i){
   auto section=At<void*>(At<void*>(window,1736),i*16);
   Visible(FindControl(At<void*>(section,8),L"world_portrait_frame"),true);Visible(At<void*>(section,40),true);
   Point label{27,7};if(At<void*>(section,56)){api.position(At<void*>(section,56),&label);Size(At<void*>(section,56),190,12);}
  }
 }
 Visible(At<void*>(window,1600),true);
}
inline void __fastcall PopulateList(void* window){
 ClearPreviewItems();
 if(!Managed(window)){HideBrowse(window);populateOriginal(window);return;}
 HideBrowse(window);
 browsing={};browsing.window=window;
 const auto& d=*world_loot::FindDungeon(At<unsigned>(window,1544));
 browsing.catalog=world_loot_browse::Catalog(d,ActorLevel(),At<unsigned>(window,1548)+1,world_loot_browse::Rarity(At<unsigned>(window,1540)));
 api.clear(window);At<unsigned>(window,1564)=0;
 // The original opener checks these vectors before showing the window.
 // Nine lightweight sentinels retain its lifecycle; rows are built on demand.
 NativeRow row{At<unsigned>(window,1540),0,0,0,-1};
 for(unsigned i=0;i<9;++i){void* vec=static_cast<char*>(window)+1760+24*i;api.append(vec,At<void*>(vec,8),&row);}
 api.footerLayout(window,false);
 browsing.body=Find(window,L"panel_body");if(browsing.body)api.getPosition(browsing.body,&browsing.bodyOrigin);
 browsing.close=Find(window,L"close");if(browsing.close)api.getPosition(browsing.close,&browsing.closeOrigin);
 browsing.bodySize=ControlSize(browsing.body);browsing.clipSize=ControlSize(At<void*>(window,1632));browsing.boardSize=ControlSize(Find(window,L"itemBoard"));browsing.scrollSize=ControlSize(At<void*>(window,1696));browsing.rootSize=ControlSize(At<void*>(window,208));
 if(auto clip=At<void*>(window,1632))if(auto rect=At<ClipRect*>(clip,688)){browsing.clipOrigin=*rect;browsing.hadClip=true;}
}
inline std::uintptr_t __fastcall LayoutBrowse(void* window){
 if(!Managed(window))return layoutOriginal(window);
 Visible(At<void*>(window,1600),false);
 if(browsing.body){Point p{browsing.bodyOrigin.x,3};api.position(browsing.body,&p);browsing.bodyMoved=true;Size(browsing.body,248,268);}
 Size(At<void*>(window,1632),230,240);Size(Find(window,L"itemBoard"),248,268);Size(At<void*>(window,1696),9,239);
 if(auto clip=At<void*>(window,1632)){const auto rect=ViewportClip(clip);api.setClip(clip,&rect);}
 if(browsing.close){Point p{94,278};api.position(browsing.close,&p);}
 Size(At<void*>(window,208),258,330);
 return 0;
}
using LoadFrame=void*(__fastcall*)(const wchar_t*,unsigned);
inline void* __fastcall SourceFrame(const wchar_t* path,unsigned index){
 auto manager=*reinterpret_cast<void**>(image+0xf1c39c8);Ref pack{};
 reinterpret_cast<Ref*(__fastcall*)(void*,Ref*,const wchar_t*)>(At<std::uintptr_t>(At<void*>(manager,0),16))(manager,&pack,path);
 void* frame{};
 if(pack.object)reinterpret_cast<void**(__fastcall*)(void*,void**,int)>(At<std::uintptr_t>(At<void*>(pack.object,0),120))(pack.object,&frame,static_cast<int>(index));
 Release(pack);return frame;
}
inline LoadFrame loadFrame=SourceFrame;
inline bool BindIcon(void* slot,unsigned id){
 const auto& m=world_loot_browse::Meta(id);void* frame=loadFrame(world_loot_browse_data::Images[m.image],m.frame);
 if(!frame)return false;
 // ItemControl +864 owns the native intrusive image reference; +856 and
 // +880 remain the real item identity/object used by hover and tooltips.
 auto old=At<void*>(slot,864);At<void*>(slot,864)=frame;
 if(old&&_InterlockedDecrement(reinterpret_cast<volatile long*>(static_cast<char*>(old)+8))==0)
  reinterpret_cast<void(__fastcall*)(void*)>(At<std::uintptr_t>(At<void*>(old,0),8))(old);
 return true;
}
inline std::uintptr_t __fastcall BuildBrowseRows(void* window){
 if(!Managed(window))return rowsOriginal(window);
 ClearPreviewItems();
 const auto& page=browsing.catalog;
 auto sections=[&](){return (At<std::uintptr_t>(window,1744)-At<std::uintptr_t>(window,1736))/16;};
 while(sections()<page.groups.size())api.addSection(window);
 float y{};unsigned missing{};
 for(std::size_t i=0;i<sections();++i){
  auto section=At<void*>(At<void*>(window,1736),i*16);Visible(At<void*>(section,8),i<page.groups.size());
  if(i>=page.groups.size())continue;
  const auto& g=page.groups[i];api.sectionSize(section,static_cast<int>(g.ids.size()));
  std::vector<NativeRow> rows;for(auto id:g.ids)rows.push_back({id,0,0,0,-1});
  View<NativeRow> view{rows.data(),rows.data()+rows.size(),rows.data()+rows.size()};void* noPortrait{};
  const auto title=world_loot_browse::Heading(g);api.sectionFill(section,42,&view,title.c_str(),&noPortrait);
  Visible(At<void*>(section,40),false);
  Visible(FindControl(At<void*>(section,8),L"world_portrait_frame"),false);
  Point label{7,7};if(At<void*>(section,56)){api.position(At<void*>(section,56),&label);Size(At<void*>(section,56),215,12);}
  auto slots=At<void*>(section,128);
  for(std::size_t j=0;j<rows.size();++j){
   auto slot=At<void*>(slots,j*40);
   if(!BindIcon(slot,rows[j].id))++missing;
   RememberPreviewItem(slot);
  }
  Point p{0,y};api.position(At<void*>(section,8),&p);y+=api.sectionHeight(section)+2;
 }
 LayoutBrowse(window);
 At<int>(window,1732)=std::max(0,static_cast<int>(y-api.height(At<void*>(window,1632))));
 // 1419FB970 publishes the range to the native scrollbar. Without this,
 // its item count remains zero even though the content extends below it.
 if(At<void*>(window,1696)&&At<void*>(window,1632)){
  api.scroll(window);
  api.scrollPosition(At<void*>(window,1696),0,true,true);
 }
 if(auto list=At<void*>(window,1648)){Point p{};api.getPosition(list,&p);p.y=0;api.position(list,&p);}
 Text(At<void*>(window,1616),L"特色掉落 "+std::to_wstring(page.count)+L" 件");
 LootRates(window);
 if(browseLog){char msg[192];auto clip=At<void*>(window,1632);const auto rect=clip?At<ClipRect*>(clip,688):nullptr;sprintf_s(msg,"rarity=%d items=%u groups=%zu missing_icons=%u viewport=%.0f clip=%.0f content=%.0f overflow=%d",world_loot_browse::Rarity(At<unsigned>(window,1540)),page.count,page.groups.size(),missing,clip?api.height(clip):0,rect?rect->bottom-rect->top:0,y,At<int>(window,1732));browseLog("world_loot_list",msg);}
 return 0;
}
