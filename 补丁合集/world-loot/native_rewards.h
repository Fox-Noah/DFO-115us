// The native difficulty reward-group getter returns a shared, read-only
// 200-byte record. Its first field is vector<unsigned> item_index. The other
// fields are maps/strings keyed by item id and remain borrowed from the PVF.
using RewardGroup=void*(__fastcall*)(void*,unsigned);
using DungeonDefinition=void*(__fastcall*)(void*);
inline RewardGroup groupOriginal{};
inline DungeonDefinition definitionOf{};
struct RewardView {
 alignas(8) std::array<unsigned char,200> record{};
 std::vector<unsigned> ids;
 RewardView(){ids.reserve(8);}
};
inline void* FilterRewards(void* original,const world_loot_data::Dungeon& dungeon,unsigned actor,unsigned difficulty,RewardView& view){
 const auto mask=world_loot_browse::AvailableRarities(dungeon,actor,difficulty+1);
 view.ids.clear();
 const auto& source=At<View<unsigned>>(original,0);
 for(auto p=source.begin;p!=source.end;++p){
  const int rarity=world_loot_browse::Rarity(*p);
  if(rarity>=0&&(mask&(1u<<rarity)))view.ids.push_back(*p);
 }
 std::memcpy(view.record.data(),original,view.record.size());
 const auto first=view.ids.data();
 At<View<unsigned>>(view.record.data(),0)={first,first+view.ids.size(),first+view.ids.size()};
 return view.record.data();
}
inline void* __fastcall DifficultyRewards(void* owner,unsigned difficulty){
 auto original=groupOriginal(owner,difficulty);if(!original)return original;
 const auto definition=definitionOf(owner);
 const auto dungeon=world_loot::FindDungeon(At<unsigned>(definition,212));
 if(!dungeon)return original;
 // Stable addresses let native callers retain their borrowed group pointer
 // while other reward consumers query a different dungeon or difficulty.
 thread_local std::map<std::pair<unsigned,unsigned>,RewardView> views;
 return FilterRewards(original,*dungeon,ActorLevel(),difficulty,views[{dungeon->id,difficulty}]);
}
