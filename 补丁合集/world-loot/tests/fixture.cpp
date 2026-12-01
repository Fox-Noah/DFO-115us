#include <cassert>
#include <iostream>
#include <fstream>
#include <set>
#include <map>
#include "../policy.h"

int main(int argc,char** argv){
 using namespace world_loot;unsigned checks{};
 for(const auto& d:Dungeons){
  assert(FindDungeon(d.id)==&d);assert(Level(d,1)>=d.base);assert(Level(d,100)>=100);checks+=3;
 }
 const auto* early=std::begin(Dungeons);assert(!FindDungeon(1)&&!FindDungeon(2));
 for(const auto& g:GearPool){assert(g.rarity!=5);assert(g.id);checks+=2;}
 std::ofstream out;if(argc>1)out.open(argv[1]);
 for(unsigned level:{1u,14u,15u,59u,60u,79u,80u,100u})for(unsigned difficulty=1;difficulty<=5;++difficulty){
  auto d=*early;d.base=1;auto ids=Preview(d,level,difficulty,false);std::set<unsigned> found(ids.begin(),ids.end());
  unsigned count[9]{};std::uint64_t sum{},weighted{};
  for(const auto& g:GearPool){
   const bool eligible=InPool(d,g)&&Eligible(g,level,difficulty);assert(found.count(g.id)==unsigned(eligible));++checks;
   if(eligible){++count[g.rarity];sum+=g.id;weighted+=std::uint64_t(g.id)*Weight(d,g);}
  }
  if(out){out<<level<<'\t'<<difficulty<<'\t'<<ids.size()<<'\t'<<sum<<'\t'<<weighted;for(auto n:count)out<<'\t'<<n;out<<'\n';}
  assert(count[0]>0&&count[1]>0&&count[5]==0);
  if(difficulty==1)assert(count[2]==0&&count[4]==0&&count[7]==0&&count[8]==0);
  if(difficulty==2)assert(count[4]==0&&count[7]==0&&count[8]==0);
  if(level<15)assert(count[4]==0);if(level<60)assert(count[8]==0);if(level<80)assert(count[7]==0);
 }
 const auto text=Rates(*early,100,3);assert(text.find(L"稀有")==text.npos&&text.find(L"太初")==text.npos&&text.find(L"神器30%")!=text.npos&&text.find(L"史诗12%")!=text.npos&&text.find(L"神话")==text.npos);++checks;
 auto low=*early;low.base=1;const auto locked=Rates(low,1,3);assert(locked.find(L"史诗")==locked.npos&&locked.find(L"神话")==locked.npos);++checks;
 const auto king=Rates(*early,100,4);assert(king.find(L"×2")!=king.npos);++checks;
 const auto nightmare=Rates(*early,100,5);assert(nightmare.find(L"×3")!=nightmare.npos);++checks;
 std::cout<<"world-loot policy checks="<<checks<<"\n";
}
