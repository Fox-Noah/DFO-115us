// Production wrappers and native MSVC tree/string ABI; no DFO is loaded.
#include "../native_hooks.cpp"
#include <cstdlib>
void Tooltip90Log(const char*,const char*) {}
namespace {
int checks,formats,destroys;
void Check(bool ok,const char* message) {
    ++checks;if(!ok){std::printf("FAIL growth: %s\n",message);std::exit(1);}
}
unsigned NativeFind(void* table,std::size_t offset,unsigned key,bool exact) {
    auto* head=Field<Byte*>(table,offset);auto* found=head;auto* node=Field<Byte*>(head,8);
    while(!Field<Byte>(node,25)) {
        if(Field<unsigned>(node,28)>=key){found=node;node=Field<Byte*>(node,0);}
        else node=Field<Byte*>(node,16);
    }
    Check(found!=head&&(!exact||Field<unsigned>(found,28)==key),"native node key/value offsets match the compiled MSVC map");
    return Field<unsigned>(found,32);
}
std::uintptr_t __fastcall HeaderOracle(void* output,void*,int slot) {
    *static_cast<std::wstring*>(output)=L"属性"+std::to_wstring(slot+1);
    return 0x123456789abcdef0ULL;
}
std::uint64_t __fastcall ExperienceOracle(void*) {return 0xfedcba9876543210ULL;}
void* __fastcall AssignOracle(void* output,const wchar_t* text,std::size_t size) {
    static_cast<std::wstring*>(output)->assign(text,size);return output;
}
void __fastcall DestroyOracle(void* output) {
    ++destroys;reinterpret_cast<std::wstring*>(output)->~basic_string();
}
void* __fastcall FormatOracle(void* owner,void* output,int experience,int slot) {
    ++formats;
    auto* table=Field<void*>(owner,72);
    const auto level=NativeFind(table,568,experience,false);
    const auto base=NativeFind(table,552,level,true);
    const auto percent=level<15?100.0*(experience-base)/(NativeFind(table,552,level+1,true)-base):0.0;
    wchar_t text[128]{};
    swprintf_s(text,L"属性%d－Lv%u（EXP %.2f%%）",slot+1,level,percent);
    new(output)std::wstring(text);
    return output;
}
}
int main() {
    custom_growth::headerOriginal=HeaderOracle;custom_growth::experienceOriginal=ExperienceOracle;
    custom_growth::format=FormatOracle;custom_growth::assign=AssignOracle;custom_growth::destroy=DestroyOracle;
    std::array<Byte,300> record{};
    for(const auto& option:custom_growth::Options) {
        Check(custom_growth::Find(option.id)==&option,"all generated variants keep their exact 16-bit identity");
        Check(option.level>=1&&option.level<=15,"all actual effect variants have a level");
        const std::wstring name(custom_growth::Names[option.family]);
        Check(name.find(L"初阶")==name.npos&&name.find(L"精良")==name.npos&&name.find(L"极致")==name.npos,
              "one mechanic name has no item-quality tier");
    }
    for(unsigned level=1;level<=15;++level)for(int slot=0;slot<4;++slot) {
        record.fill(0);
        auto option=std::find_if(custom_growth::Options.begin(),custom_growth::Options.end(),
            [=](const custom_growth::Option& v){return v.family==0&&v.level==level;});
        Field<std::uint16_t>(record.data(),239+slot*2)=option->id;
        const unsigned progress=level<15?(custom_growth::Thresholds[level]-custom_growth::Thresholds[level-1])/3:0;
        Field<std::uint16_t>(record.data(),252+slot*2)=static_cast<std::uint16_t>(progress);
        std::wstring output=L"previous allocated output";
        const auto result=custom_growth::Heading(&output,record.data(),slot,true);
        const auto expectedPrefix=std::wstring(custom_growth::Names[option->family])+L"－Lv"+std::to_wstring(level);
        Check(result==0x123456789abcdef0ULL&&output.rfind(expectedPrefix,0)==0,
              "only numbered prefix changes; native level/EXP suffix and complete return survive");
        Check(output.find(L"（EXP ")!=output.npos&&output.find(L"属性")==output.npos,
              "original experience display belongs to the title");
        Check(custom_growth::Aggregate(record.data())==0,"per-option progress cannot become modern attack enhancement");
        custom_growth::Heading(&output,record.data(),slot,false);
        Check(output==L"属性"+std::to_wstring(slot+1),"foreign UI keeps its original header");
    }
    record.fill(0);Field<std::uint16_t>(record.data(),239)=1;
    std::wstring output;
    custom_growth::Heading(&output,record.data(),0,true);
    Check(output==L"属性1"&&custom_growth::Aggregate(record.data())==0xfedcba9876543210ULL,
          "unmanaged native items retain both native consumers");
    Check(formats==60&&destroys==formats,"native temporary strings are released exactly once");
    std::printf("option growth fixture: %d checks; native heading/map ABI, %zu identities, four independent slots, level15 cap\n",checks,custom_growth::Options.size());
}
