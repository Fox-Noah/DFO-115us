#include "../native_hooks.cpp"
#include <cstdlib>
void Tooltip90Log(const char*,const char*){}
namespace {
int checks;
void Check(bool ok,const char* label){++checks;if(!ok){std::printf("FAIL talent: %s\n",label);std::exit(1);}}
float __fastcall Legacy(float base,int rank,int){return base*rank;}
float __fastcall Evaluate(void*,void*) {return talent_native::PolicyGrowth(100,2,1);}
int __fastcall Job(void*){return 0;}
}
int main(){
 using namespace talent_native;
 unsigned previous=0;
 for(const auto& c:Curves){
  Check(c.key>previous,"unique sorted profession and skill identity");previous=c.key;
  Check(c.count==10||c.count==14||c.count==20,"equipment bonus ceiling");
  Check(Find(c.key>>16,c.key&65535)==&c,"all skill curves registered");
  for(unsigned rank=1;rank<=c.count;++rank){
   Check(Value(&c,rank)>0,"positive finite damage curve");
   if(rank>1)Check(Value(&c,rank)>=Value(&c,rank-1),"invested ranks do not reduce damage");
  }
 }
 growthOriginal=Legacy;current=nullptr;
 Check(Grow(100,2,1)==200,"unmanaged and unrelated consumers retain native growth");
 Check(Find(0,481)==nullptr && Find(0,174)==nullptr,"ordinary attack and innate mastery preserved");
 const auto* c=Find(0,5);Check(c!=nullptr,"ghost slash curve");current=c;
 Check(std::abs(PolicyGrowth(100,2,1)-140)<0.001,"second rotation rank has substantive damage gain");
 Check(PolicyGrowth(100,0,1)==0,"unlearned damage remains zero");
 Check(Grow(100,2,1)==200,"unrelated native growth callers inside a skill scope retain their formula");
 Check(Value(c,100)==Value(c,c->count),"bonus rank respects the authored ceiling");
 alignas(8) unsigned char skill[256]{},control[16]{},actor[96]{};
 std::vector<std::uintptr_t> vtable(0x12e0/8+1);vtable[0x12e0/8]=reinterpret_cast<std::uintptr_t>(&Job);
 auto* table=vtable.data();std::memcpy(actor,&table,8);int live=1;std::memcpy(control+8,&live,4);
 auto* ctrl=control;auto* owner=actor+48;unsigned encoded=(5+4)^0x1f2a025c;
 std::memcpy(skill+224,&ctrl,8);std::memcpy(skill+232,&owner,8);std::memcpy(skill+240,&encoded,4);
 damageOriginal=Evaluate;
 Check(std::abs(Calculate(skill,nullptr)-140)<0.001,"native Skill identity and owner select the right growth");
 Check(current==c,"nested damage scope restores prior context");
 encoded=(481+4)^0x1f2a025c;std::memcpy(skill+240,&encoded,4);
 Check(Calculate(skill,nullptr)==200,"basic attack in nested scope keeps native calculation");
 Check(current==c,"unmanaged nested scope restores outer skill");
 std::printf("talent rules: %d checks, %zu skill identities passed\n",checks,std::size(Curves));
}
