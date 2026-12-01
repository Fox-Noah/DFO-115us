#pragma once
#include "policy.h"
#include "browse_data.h"
#include <array>
#include <map>
#include <tuple>
namespace world_loot_browse {
using world_loot_data::Gear;
constexpr unsigned FirstCarrier=199990010,Columns=7;
inline int Rarity(unsigned carrier){
 if(carrier!=FirstCarrier+3&&carrier!=FirstCarrier+4&&carrier!=FirstCarrier+6)return -1;
 return static_cast<int>(carrier-FirstCarrier);
}
inline const auto& Meta(unsigned id){
 auto& a=world_loot_browse_data::Items;
 return *std::lower_bound(std::begin(a),std::end(a),id,[](auto& g,unsigned v){return g.id<v;});
}
inline const wchar_t* SetName(unsigned id){
 if(!id)return L"散件";
 auto& a=world_loot_browse_data::Sets;
 return std::lower_bound(std::begin(a),std::end(a),id,[](auto& g,unsigned v){return g.id<v;})->name;
}
inline const wchar_t* PartName(unsigned kind){
 constexpr const wchar_t* names[]{L"武器",L"胸甲",L"下装",L"头肩",L"腰带",L"鞋",L"项链",L"手镯",L"戒指",L"辅助装备",L"魔法石",L"耳环"};return names[kind];
}
inline unsigned Tab(unsigned kind){constexpr unsigned map[]{1,3,4,2,5,6,7,7,7,8,8,8};return map[kind];}
inline unsigned AvailableRarities(const world_loot_data::Dungeon& d,unsigned actor,unsigned diff){
 const auto level=world_loot::Level(d,actor);unsigned mask{};
 for(unsigned i=0;i<d.count;++i){const auto& g=world_loot::FindGear(world_loot_data::LootItems[d.start+i]);if(Rarity(FirstCarrier+g.rarity)>=0&&world_loot::Eligible(g,level,diff))mask|=1u<<g.rarity;}
 return mask;
}
struct Group {unsigned set,kind;std::vector<unsigned> ids;};
struct Page {std::vector<Group> groups;unsigned rows{},count{};};
inline Page Catalog(const world_loot_data::Dungeon& d,unsigned actor,unsigned diff,unsigned rarity){
 std::vector<const Gear*> items;
 const auto level=world_loot::Level(d,actor);
 for(unsigned i=0;i<d.count;++i){const auto& g=world_loot::FindGear(world_loot_data::LootItems[d.start+i]);if(g.rarity==rarity&&world_loot::Eligible(g,level,diff))items.push_back(&g);}
 std::sort(items.begin(),items.end(),[](auto a,auto b){
  const auto sa=Meta(a->id).set,sb=Meta(b->id).set;
  return std::make_tuple(sa!=0,sa,a->kind,a->level,a->id)<std::make_tuple(sb!=0,sb,b->kind,b->level,b->id);
 });
 Page out;
 for(auto item:items){
  const auto set=Meta(item->id).set;
  if(out.groups.empty()||out.groups.back().set!=set)out.groups.push_back({set,0,{}});
  out.groups.back().ids.push_back(item->id);++out.count;
 }
 for(const auto& group:out.groups)out.rows+=static_cast<unsigned>((group.ids.size()+Columns-1)/Columns);
 return out;
}
inline std::wstring Heading(const Group& g){return SetName(g.set);}
}
