#pragma once
#include "world_loot_data.h"
#include <iterator>
#include <string>
#include <cwchar>
#include <cmath>
namespace world_loot {
using namespace world_loot_data;
inline const Dungeon* FindDungeon(unsigned id){
 auto p=std::lower_bound(std::begin(Dungeons),std::end(Dungeons),id,[](const Dungeon& d,unsigned n){return d.id<n;});
 return p!=std::end(Dungeons)&&p->id==id?p:nullptr;
}
inline const Region& FindRegion(unsigned id){return Regions[id-1];}
inline unsigned Level(const Dungeon& d,unsigned actorLevel){return std::max<unsigned>(d.base,std::min(actorLevel,100u));}
inline const Gear& FindGear(unsigned id){return *std::lower_bound(std::begin(GearPool),std::end(GearPool),id,[](const Gear& g,unsigned n){return g.id<n;});}
inline bool Featured(const Dungeon& d,unsigned id){return std::binary_search(LootItems+d.start,LootItems+d.start+d.count,id);}
inline bool InPool(const Dungeon& d,const Gear& item){(void)d;return item.global;}
inline unsigned Weight(const Dungeon& d,const Gear& item){
 if(item.common)return 1;
 const auto& r=FindRegion(d.region);unsigned weight=1;
 if(Continents[d.continent]&(1u<<item.kind))weight+=Bonus[0];
 if((item.themes&r.theme)||(r.kinds&(1u<<item.kind)))weight+=Bonus[1];
 if((item.themes&d.theme)||item.kind==d.focus)weight+=Bonus[2];
 return weight;
}
inline bool Eligible(const Gear& item,unsigned level,unsigned difficulty){
 if(difficulty<1)difficulty=1;
 const auto quality=Quality[std::min(level,100u)-1][item.rarity];
 // Every monster rank now shares this quality table after its rank gate.
 // Do not list the retired ordinary-enemy white/blue branch as obtainable.
 return item.level<=level&&(Allowed[difficulty-1]&(1u<<item.rarity))&&quality!=0;
}
inline std::vector<unsigned> Preview(const Dungeon& dungeon,unsigned actorLevel,unsigned difficulty,bool regional){
 const auto level=Level(dungeon,actorLevel);
 std::vector<const Gear*> rows;
 for(const auto& item:GearPool)if(InPool(dungeon,item)&&Eligible(item,level,difficulty)&&(!regional||Featured(dungeon,item.id)))rows.push_back(&item);
 std::stable_sort(rows.begin(),rows.end(),[&](auto a,auto b){return Weight(dungeon,*a)>Weight(dungeon,*b);});
 std::vector<unsigned> result;result.reserve(rows.size());for(auto row:rows)result.push_back(row->id);
 return result;
}
inline std::wstring Rates(const Dungeon& d,unsigned actorLevel,unsigned difficulty){
 difficulty=std::clamp(difficulty,1u,5u);
 const auto level=Level(d,actorLevel);
 const auto& base=Quality[std::min(level,100u)-1];
 unsigned row[9]{};
 unsigned remaining=10000,fallback=9;
 for(unsigned r=0;r<9;++r)if(Allowed[difficulty-1]&(1u<<r)){
  row[r]=base[r];remaining-=base[r];fallback=std::min(fallback,r);
 }
 row[fallback]+=remaining;
 for(unsigned rarity:{4u,7u,8u}){
  if(!row[rarity]||!MonsterHighQualityBPS[rarity])continue;
  row[2]+=row[rarity];
  row[rarity]=MonsterHighQualityBPS[rarity];
  row[2]-=row[rarity];
 }
 const auto rolls=DifficultyRolls[difficulty-1];
 unsigned total{};for(unsigned r=0;r<9;++r)if(Allowed[difficulty-1]&(1u<<r))total+=row[r];
 const wchar_t* names[]{L"普通",L"冒险",L"勇士",L"王者",L"噩梦"};
 std::wstring text=std::wstring(names[difficulty-1])+L" Lv."+std::to_wstring(level)+L" · 领主装备×"+std::to_wstring(rolls)+L"\n";
 // Unadvertised mythic and primeval tiers still participate in the denominator.
 const unsigned rarities[]{3,6,4};const wchar_t* labels[]{L"神器",L"传说",L"史诗"};unsigned shown{};
 for(unsigned i=0;i<3;++i){
  const auto rarity=rarities[i];if(!(Allowed[difficulty-1]&(1u<<rarity))||!row[rarity])continue;
  if(shown)text+=shown%2?L"  ":L"\n";
  const double chance=static_cast<double>(row[rarity])/total;
  text+=labels[i];wchar_t number[32];swprintf_s(number,L"%.2f",100.0*(1.0-std::pow(1.0-chance,rolls)));std::wstring value=number;
  while(value.back()==L'0')value.pop_back();if(value.back()==L'.')value.pop_back();text+=value+L"%";++shown;
 }
 return text;
}
}
