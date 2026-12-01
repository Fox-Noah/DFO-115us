// Actual producer/Compose wrappers with synthetic native callbacks. No game
// process, real hook installation or DFO function is executed.
#include "../native_hooks.cpp"
#include <cstdlib>
#include <stdexcept>
void Tooltip90Log(const char*,const char*) {}
namespace {
int checks,wrapped,emitted,copies,failCopy;
void Check(bool ok,const char* label) {
    ++checks;if(!ok){std::printf("FAIL panels: %s\n",label);std::exit(1);}
}
using Row=std::array<Byte,248>;
std::uint32_t observedColor;
void* observedDesc;
void __fastcall Emit(void* owner,int line,const wchar_t*,void* desc,std::uint32_t color,char,int) {
    ++emitted;observedColor=color;observedDesc=desc;
    auto* at=Field<Byte*>(owner,1640);std::memset(at,0,248);
    Field<int>(at,0)=line;Field<void*>(at,8)=desc;Field<std::uint32_t>(at,16)=color;
    Field<wchar_t>(at,24)=L'x';Field<std::uint64_t>(at,40)=1;Field<std::uint64_t>(at,48)=7;
    Field<int>(at,216)=1;Field<int>(at,132)=27;Field<std::uint32_t>(at,232)=0x12345678;
    Field<Byte*>(owner,1640)=at+248;
}
void __fastcall WrapOracle(void* owner,int* line,const wchar_t*,void* desc,std::uint32_t color) {
    ++wrapped;
    for(int i=0;i<3;++i)Plain(owner,(*line)++,L"native measured fragment",desc,color,0,0);
}
char __fastcall MaskOracle(std::uint32_t flags){return static_cast<char>(flags);}
std::uint64_t __fastcall PaletteOracle(int){return 0xff219abc;}
std::uint32_t __fastcall ResolveOracle(std::uint32_t value,int){return value;}
void __fastcall CommonOracle(int* line,void* spec) {
    auto* owner=Field<void*>(spec,88);
    Check(context.nativePanel&&context.capture->stage==tooltip90::Stage::Ability,
          "nested panel Common is not rescheduled as an ordinary Common phase");
    Check(Field<int>(owner,2232)==4,"native panel Common retains actual four-character indentation");
    Plain(owner,(*line)++,L"native nested extension",reinterpret_cast<void*>(image+DescriptorRvas[0]),static_cast<std::uint32_t>(Palette(100)),0,0);
}
std::uintptr_t __fastcall PanelOracle(void* owner,int* line) {
    Check(Active(owner)&&context.nativePanel&&!ClassicStyle(owner),"specialized producer enters native visual scope");
    Check(Palette(100)==0xff219abc&&Resolve(0xff219abc,100)==0xff219abc&&Mask(1)==1&&Mask(2)==2,
          "native panel keeps palette, conditional colors and mask decisions");
    Field<int>(owner,2232)=4;
    std::array<Byte,96> spec{};Field<void*>(spec.data(),88)=owner;Field<int>(spec.data(),44)=3;
    Common(line,spec.data());
    return 0xfedcba9876543210ULL;
}
std::uintptr_t __fastcall StatusOracle(void* owner,int* line,int mode) {
    Check(mode==0x5a1234,"native status decoration preserves the complete third argument");
    return PanelOracle(owner,line);
}
void* __fastcall Copy(void* dest,const void* source) {
    if(++copies==failCopy)throw std::runtime_error("copy failure");
    std::memcpy(dest,source,248);return dest;
}
void __fastcall Destroy(void*) {}
int expectedOffset;
std::uintptr_t __fastcall DrawOracle(void*,int offset,void* rows) {
    Check(offset==expectedOffset,"hybrid draw forwards its actual page/compare translation");
    auto* first=Field<Byte*>(rows,0);
    Check(Field<float>(first,224)==3&&Field<float>(first+248,224)==10,
          "mixed native panel restores its own inset9 while ordinary text uses inset7");
    return 0x123456789abcdef0ULL;
}
void DrawingAndExtent() {
    std::array<Row,2> rows{};std::array<Byte,24> vector{};std::array<Byte,112> metadata{};
    Field<Byte*>(vector.data(),0)=rows[0].data();Field<Byte*>(vector.data(),8)=rows[0].data()+496;
    Field<void*>(rows[0].data(),8)=equipmentDescriptors[0].data();
    Field<void*>(rows[1].data(),8)=panelDescriptors[0].data();
    Field<float>(rows[0].data(),224)=3;Field<float>(rows[1].data(),224)=8;
    draw=DrawOracle;
    for(int offset:{0,180}) {
        expectedOffset=offset==0?-2:228;
        Check(Draw(nullptr,offset,vector.data())==0x123456789abcdef0ULL&&Field<float>(rows[1].data(),224)==8,
              "native panel draw retains full result and restores exact cached indentation");
    }
    Field<void*>(rows[0].data(),8)=panelDescriptors[0].data();
    Field<int>(rows[0].data(),0)=40;Field<int>(rows[0].data(),216)=5;
    Field<int>(rows[1].data(),0)=40;Field<int>(rows[1].data(),216)=1;
    Check(!HasEquipmentRows(vector.data())&&HasManagedRows(vector.data())&&
          ClassicExtent(vector.data(),metadata.data(),1)==5,
          "panel-only continuation page keeps full rich-span extent without classic width tagging");
    std::array<Byte,2400> owner{};
    Field<std::uintptr_t>(owner.data(),24)=image+0xb0e4df8;
    std::memcpy(owner.data()+1784,vector.data(),24);
    Check(EquipmentFrame(owner.data()),"panel-only continuation frame retains its native background entry");
    const std::vector<tooltip90::RowSpec> specs{{Section::NativePanel,100,25,false,0},
                                              {Section::NativePanel,125,20,false,0}};
    const auto mapped=tooltip90::TranslatePanel({100,144},specs,{{0,40,0},{1,65,0}});
    Check(mapped.first==40&&mapped.last==84,"inclusive panel intervals remain correct across multiple 41-line pages");
}
void SetVector(void* owner,Row* rows,std::size_t count) {
    Field<Byte*>(owner,1632)=rows->data();Field<Byte*>(owner,1640)=rows->data()+248*count;
    Field<Byte*>(owner,1648)=rows->data()+248*16;
}
void __fastcall SealCommonOracle(int* line,void* spec) {
    auto* owner=Field<void*>(spec,88);
    Check(context.magicSeal&&!context.nativePanel&&context.capture->stage==tooltip90::Stage::MagicSeal,
          "random options retain their own bottom-body stage through nested Common");
    Check(Field<int>(owner,2232)==0,"magic-seal properties use ordinary classic indentation");
    std::array<Byte,120> nativeDescriptor{};
    Field<float>(nativeDescriptor.data(),4)=180;
    Field<void*>(nativeDescriptor.data(),16)=reinterpret_cast<void*>(0x26262626);
    Plain(owner,(*line)++,L"移动速度 +3.3%",nativeDescriptor.data(),static_cast<std::uint32_t>(Palette(100)),0,0);
}
std::uintptr_t __fastcall SealOracle(void* owner,int* line) {
    Check(context.magicSeal&&ClassicStyle(owner),"magic-seal creator no longer acquires specialized modern visual scope");
    std::array<Byte,96> spec{};Field<void*>(spec.data(),88)=owner;Field<int>(spec.data(),44)=0;
    Common(line,spec.data());return 0xabcdef0123456789ULL;
}
void MagicSealScope() {
    std::array<Byte,2600> owner{};std::array<Row,16> rows{};SetVector(owner.data(),rows.data(),0);
    ContextScope scope(owner.data());context.equipment=true;
    plain=Emit;common=SealCommonOracle;panelProducers[0]=SealOracle;
    Field<int>(owner.data(),2232)=4;int line=10;
    Check(ProducePanel<0>(owner.data(),&line)==0xabcdef0123456789ULL&&line==11,
          "magic-seal wrapper preserves producer return, data and one actual cursor advance");
    Check(!context.magicSeal&&!context.nativePanel&&Field<int>(owner.data(),2232)==4,
          "magic-seal source and indentation restore after generation");
    Check(context.sections==std::vector<Section>{Section::MagicSeal}&&EquipmentDescriptor(observedDesc)&&
          Field<float>(observedDesc,4)==230&&Field<void*>(observedDesc,16)!=reinterpret_cast<void*>(0x26262626),
          "magic-seal cached row uses the ordinary classic width and font, not a local modern descriptor");
}
int customCalls;
std::uintptr_t __fastcall CustomRichOracle(void* owner,int* line,void* payload,void* desc) {
    Check(context.customOptions&&ClassicStyle(owner)&&!context.magicSeal,
          "custom rich text enters the ordinary effects renderer");
    Check(Field<int>(owner,2232)==0&&Field<float>(owner,2236)==0.0f&&
          EquipmentDescriptor(desc)&&Field<float>(desc,4)==230.0f,
          "custom text gets the full classic width before native measurement, with both indent sources cleared");
    Check(std::wcscmp(PayloadText(payload),L"重击·飞跃截击·初阶\n技能攻击力 +18%\n冷却时间 +12%")==0,
          "the actual display payload contains real LF and retains its complete benefit and cost");
    for(int i=0;i<3;++i)Rich(owner,(*line)++,payload,desc);
    return 0xabcddcba;
}
std::uintptr_t __fastcall CustomRowOracle(void* owner,int line,void*,void* desc) {
    Emit(owner,line,L"x",desc,0xff219abc,0,0);return 0x1234;
}
void __fastcall CustomCommonOracle(int* line,void* spec) {
    ++customCalls;
    Check(Field<int>(spec,16)==48&&Field<int>(spec,44)==0&&context.section==Section::Effects,
          "custom option record type and native phase0 eligibility survive adaptation");
    Check(context.capture->stage==tooltip90::Stage::Ability&&context.capture->enclosingProducer==0x6864540,
          "formatter records its real custom-option producer and cursor");
    std::array<Byte,120> localDescriptor{};
    Field<float>(localDescriptor.data(),4)=180;Field<unsigned char>(localDescriptor.data(),10)=0;
    const wchar_t* text=L"重击·飞跃截击·初阶\n技能攻击力 +18%\n冷却时间 +12%";
    std::array<Byte,64> payload{};
    Field<const wchar_t*>(payload.data(),0)=text;Field<std::uint64_t>(payload.data(),16)=std::wcslen(text);
    Field<std::uint64_t>(payload.data(),24)=std::wcslen(text);
    const auto before=localDescriptor;
    Check(RichWrapFrom(Field<void*>(spec,88),line,payload.data(),localDescriptor.data(),image+0x30bf721)==0xabcddcba&&
          localDescriptor==before,"native rich payload and borrowed descriptor ownership remain intact");
}
std::uintptr_t __fastcall CustomOptionOracle(void* owner,int* line) {
    Check(context.customOptions&&!context.nativePanel,"custom creator is not a specialized modern skin");
    Field<int>(owner,2232)=3;Field<float>(owner,2236)=15;
    std::array<Byte,96> spec{};Field<void*>(spec.data(),88)=owner;
    Field<int>(spec.data(),16)=48;Field<int>(spec.data(),44)=0;const auto before=spec;
    Common(line,spec.data());
    Check(spec==before&&Field<int>(owner,2232)==3&&Field<float>(owner,2236)==15,
          "actual formatter record and both caller indent fields restore exactly");
    return 0xfedcba9876543210ULL;
}
void CustomOptionsBothOwners() {
    std::array<Byte,2600> main{},compared{};std::array<Row,16> first{},second{};
    SetVector(main.data(),first.data(),0);SetVector(compared.data(),second.data(),0);
    common=CustomCommonOracle;richWrap=CustomRichOracle;rich=CustomRowOracle;
    panelProducers[14]=CustomOptionOracle;customCalls=0;
    for(auto* owner:{main.data(),compared.data()}) {
        ContextScope scope(owner);context.equipment=true;int line=20;
        Check(ProducePanel<14>(owner,&line)==0xfedcba9876543210ULL&&line==23&&RowCount(owner)==3,
              "each complete source owner independently advances its actual custom-effect cursor");
        Check(!context.customOptions&&!context.nativePanel&&
              context.sections==std::vector<Section>(3,Section::Effects),
              "cached custom rows carry ordinary classic identity and scope restores");
        std::array<Byte,24> vector{};
        Field<Byte*>(vector.data(),0)=Field<Byte*>(owner,1632);
        Field<Byte*>(vector.data(),8)=Field<Byte*>(owner,1640);
        Check(HasEquipmentRows(vector.data())&&!HasPanelRows(vector.data()),
              "custom rows permit classic equipped comparison paint instead of forcing modern style11");
    }
    Check(customCalls==2,"main and equipped owner use separate complete format records");
}
std::vector<std::wstring> optionLines;
const wchar_t* optionText;
// The native 6EC01D0 backtracking rule, with a deterministic width oracle.
// Mode0 delegates the measured boundary directly to Font::Split instead.
std::uintptr_t __fastcall NewOptionRichOracle(void* owner,int* line,void* payload,void* desc) {
    Check(context.newRandomOptions&&context.nativePanel&&OptionDescriptor(desc),
          "A1920 owns its distinct local option descriptor before native rich measurement");
    Check(PayloadText(payload)==optionText&&Field<int>(owner,2232)==3&&Field<float>(owner,2236)==2,
          "option rich payload and both native insets remain unchanged");
    const wchar_t* p=PayloadText(payload);
    const auto width=Field<float>(desc,4)-3*6-2;
    while(*p) {
        const auto length=std::wcscspn(p,L"\n");
        auto take=std::min(length,static_cast<std::size_t>(width/12));
        if(Field<Byte>(desc,112)==1)
            while(length>take&&take>1&&p[take-1]!=L' ')--take;
        optionLines.emplace_back(p,take);
        Emit(owner,(*line)++,optionLines.back().c_str(),desc,0xff219abc,0,0);
        p+=take;
        if(*p==L'\n'||*p==L' ')++p;
    }
    return 0x9876543210ULL;
}
std::uintptr_t __fastcall NewOptionOracle(void* owner,int* line) {
    auto* desc=reinterpret_cast<Byte*>(image+DescriptorRvas[0]);
    const auto saved=Field<Byte>(desc,112);Field<Byte>(desc,112)=1;
    Field<int>(owner,2232)=3;Field<float>(owner,2236)=2;
    std::array<Byte,64> payload{};
    Field<const wchar_t*>(payload.data(),0)=optionText;
    Field<std::uint64_t>(payload.data(),16)=std::wcslen(optionText);Field<std::uint64_t>(payload.data(),24)=64;
    const auto result=RichWrapFrom(owner,line,payload.data(),desc,image+0x30a3cf0);
    Check(Field<Byte>(desc,112)==1,"shared native descriptor is not changed by Chinese line wrapping");
    Field<Byte>(desc,112)=saved;return result;
}
void NewOptionsBothOwners() {
    std::array<Byte,2600> main{},comparison{};std::array<Row,64> mainRows{},comparisonRows{};
    SetVector(main.data(),mainRows.data(),0);SetVector(comparison.data(),comparisonRows.data(),0);
    const wchar_t* texts[]={L"命中时有8%概率释放烈日火球，冷却3秒。",
        L"技能攻击力 +18%\n冷却时间 +12%",L"1～30级技能等级 +3\n攻击时附加5%无属性伤害。"};
    panelProducers[3]=NewOptionOracle;richWrap=NewOptionRichOracle;
    for(auto* owner:{main.data(),comparison.data()})for(auto* text:texts) {
        ContextScope scope(owner);context.equipment=true;optionText=text;optionLines.clear();int line=10;
        Check(ProducePanel<3>(owner,&line)==0x9876543210ULL&&line==10+optionLines.size(),
              "each real custom-option producer advances its own actual native wrap cursor");
        Check(!context.newRandomOptions&&!context.nativePanel&&!optionLines.empty()&&optionLines.front().size()>1,
              "Chinese sentence is not reduced to one-character lines and producer scope restores");
        std::wstring joined;for(const auto& part:optionLines)joined+=part;
        std::wstring expected(text);expected.erase(std::remove(expected.begin(),expected.end(),L'\n'),expected.end());
        Check(joined==expected,"mixed numerals, percent signs and authored lines retain every character");
        Check(HasPanelRows(owner+1632)&&HasOptionRows(owner+1632)&&!HasPanelRows(owner+1632,true),
              "local custom-option style does not claim the entire comparison frame");
        const auto before=*reinterpret_cast<std::array<Byte,120>*>(observedDesc);
        auto* native=reinterpret_cast<Byte*>(image+DescriptorRvas[0]);
        const auto width=Field<float>(native,4);Field<float>(native,4)=175;
        {NativePanelScope panel;context.newRandomOptions=true;
            Check(Descriptor(owner,native)!=observedDesc,"175px native body has a distinct persistent descriptor");}
        Field<float>(native,4)=width;context.newRandomOptions=false;
        Check(*reinterpret_cast<std::array<Byte,120>*>(observedDesc)==before,
              "later width changes cannot invalidate an earlier cached option row");
    }
}
void NativeDividersSurviveCompose() {
    std::array<Byte,2600> owner{};std::array<Row,16> rows{};
    const Section roles[]{Section::Header,Section::Base,Section::Other,Section::Attributes,
        Section::Other,Section::MagicSeal,Section::Other,Section::Enchantment,Section::Footer};
    for(std::size_t i=0;i<9;++i) {
        auto* r=rows[i].data();Field<int>(r,0)=static_cast<int>(i);Field<int>(r,216)=1;
        Field<void*>(r,8)=equipmentDescriptors[0].data();Field<unsigned>(r,228)=static_cast<unsigned>(i);
        if(i==2 || i==4 || i==6)Field<unsigned char>(r,56)=1;
        else {Field<wchar_t>(r,24)=L'x';Field<std::uint64_t>(r,40)=1;Field<std::uint64_t>(r,48)=7;}
    }
    SetVector(owner.data(),rows.data(),9);ContextScope scope(owner.data());context.equipment=true;
    context.sections.assign(roles,roles+9);context.eventIds={1,1,1,2,3,3,4,4,5};
    context.events={{tooltip90::Stage::Native,0,3,0,0,0,3},
        {tooltip90::Stage::Common1,3,4,0,0,3,4},
        {tooltip90::Stage::MagicSeal,4,6,0,0x68671a0,4,6},
        {tooltip90::Stage::Ability,6,8,0,0x30af130,6,8},
        {tooltip90::Stage::Native,8,9,0,0x30c7a90,8,9}};
    nativeRowCopy=Copy;nativeRowDestroy=Destroy;copies=0;failCopy=0;int line=9;
    Compose(owner.data(),&line);
    Check(context.composed&&RowCount(owner.data())==9,"actual Compose retains the three native divider objects");
    int positions[9]{};
    for(std::size_t i=0;i<RowCount(owner.data());++i) {
        auto* r=rows[i].data();const auto source=Field<unsigned>(r,228);positions[source]=Field<int>(r,0);
        if(source==2 || source==4 || source==6)
            Check(Field<unsigned char>(r,56)==1&&Field<std::uint64_t>(r,40)==0,
                  "native separator flag and empty text reach the final row cache unchanged");
    }
    Check(positions[7]<positions[5]&&positions[5]<positions[8],
          "enchanted body precedes magic-seal properties and operation hints follow them");
    Check(positions[2]+1==positions[3]&&positions[6]+1==positions[7]&&positions[4]+1==positions[5],
          "each native divider follows its own block through reordering without text overlap");
}
int attributeDepth;
std::uint32_t expectedAttributePaint;
std::uintptr_t __fastcall NumericAppendOracle(void* payload,const wchar_t* text,std::uint32_t color,int secondary) {
    auto* span=Field<Byte*>(payload,48);
    Field<unsigned>(span,0)=0;Field<unsigned>(span,4)=static_cast<unsigned>(std::wcslen(text));
    Field<std::uint32_t>(span,8)=color;Field<std::uint32_t>(span,12)=secondary;
    Field<Byte*>(payload,48)=span+28;
    return 0xfedcba9876543210ULL;
}
std::uint64_t __fastcall AttributePaletteOracle(int role) {
    if(role==10 || role==119)return tooltip90::Gray;
    if(role==100)return tooltip90::Cyan;
    return 0xff456789;
}
void __fastcall AttributeCommonOracle(int* line,void* spec) {
    auto* owner=Field<void*>(spec,88);
    const auto dim=static_cast<std::uint32_t>(Palette(10));
    // Native B3370 selects its cached role10 when its base color does not
    // match role100. Exercise that exact gray-selection counterexample.
    auto selected=Field<std::uint32_t>(spec,8);
    if(selected!=static_cast<std::uint32_t>(Palette(100)))selected=dim;
    Check((selected==tooltip90::Gray || selected==tooltip90::Cyan) && Palette(119)==tooltip90::Gray &&
          Resolve(tooltip90::Gray,10)==tooltip90::Gray,
          "shared role10/119 remain available to native profession and skill filtering");
    const std::array<std::uint32_t,4> callers{0x30b5fd0,0x30b63f1,0x30b6828,0x30b6c67};
    if(!attributeDepth)for(const auto caller:callers) {
        std::array<Byte,64> payload{};std::array<Byte,56> spans{};
        Field<Byte*>(payload.data(),40)=spans.data();Field<Byte*>(payload.data(),48)=spans.data();
        Check(AppendFrom(payload.data(),L"智力 6",0xff5b5b5b,0x12345678,image+caller)==0xfedcba9876543210ULL&&
              Field<std::uint32_t>(spans.data(),8)==expectedAttributePaint&&
              Field<std::uint32_t>(spans.data(),12)==0x12345678,
              "each real four-stat source writes a bright rich span, not only a bright outer row default");
        Field<Byte*>(payload.data(),48)=spans.data()+28;
        AppendFrom(payload.data(),L"其他职业技能+1",0xff5b5b5b,0x87654321,image+0x30bbbbb);
        Check(Field<std::uint32_t>(spans.data()+28,8)==0xff5b5b5b&&
              Field<std::uint32_t>(spans.data(),8)==expectedAttributePaint,
              "profession-skill span keeps its original gray alongside a corrected numeric attribute span");
    }
    if(!attributeDepth++) {
        const auto beforeColor=context.attributeNormalColor;const auto expectedBefore=expectedAttributePaint;
        std::array<Byte,96> nested{};Field<void*>(nested.data(),88)=owner;
        Field<std::uint32_t>(nested.data(),8)=0xff345678;Field<int>(nested.data(),44)=0;
        Common(line,nested.data());expectedAttributePaint=expectedBefore;
        Check(context.attributeColors&&context.attributeNormalColor==beforeColor,
              "nested formatter restores its enclosing source color rather than leaking a later option color");
    }
    --attributeDepth;
}
void AttributeAvailabilityColors() {
    std::array<Byte,2600> owner{};std::array<Row,16> rows{};SetVector(owner.data(),rows.data(),0);
    ContextScope scope(owner.data());context.equipment=true;plain=Emit;common=AttributeCommonOracle;
    palette=AttributePaletteOracle;resolve=ResolveOracle;
    append=NumericAppendOracle;
    for(const auto section:{Section::Attributes,Section::MagicSeal,Section::Enchantment,Section::NativePanel}) {
        context.nativePanel=section==Section::NativePanel;context.magicSeal=section==Section::MagicSeal;
        context.section=section;
        const auto color=section==Section::Attributes?tooltip90::White:
            section==Section::MagicSeal?tooltip90::Cyan:section==Section::Enchantment?tooltip90::EnchantGreen:0xffabcdef;
        expectedAttributePaint=color;attributeDepth=0;
        std::array<Byte,96> spec{};Field<void*>(spec.data(),88)=owner.data();Field<std::uint32_t>(spec.data(),8)=color;
        Field<int>(spec.data(),44)=section==Section::Attributes?1:0;const auto before=spec;int line=10;
        Common(&line,spec.data());
        Check(spec==before&&!context.attributeColors&&context.attributeNormalColor==0,
              "display policy leaves the actual attribute record, eligibility and outer color scope unchanged");
    }
    context.nativePanel=context.magicSeal=false;context.section=Section::Flavor;
    Check(Palette(10)==tooltip90::Gray,"lore/description gray is independent of automatic statistic filtering");
    context.section=Section::Requirement;
    Check(Palette(10)==tooltip90::Gray,"non-attribute requirement state is not repainted by the formatter scope");
    context.section=Section::Base;
    Check(SemanticColor(tooltip90::Gray,Section::Base)==tooltip90::BaseWhite&&
          SemanticColor(tooltip90::Red,Section::Base)==tooltip90::CompareRed,
          "basic stat gray is removed while an actual negative comparison retains its own color");
    context.section=Section::Attributes;
    Check(SemanticColor(tooltip90::Gray,Section::Attributes)==tooltip90::Gray,
          "a section-wide repaint cannot accidentally brighten profession-skill rows");
    context.attributeColors=false;
    std::array<Byte,64> payload{};std::array<Byte,28> span{};
    Field<Byte*>(payload.data(),48)=span.data();
    AppendFrom(payload.data(),L"智力 6",0xff5b5b5b,0x12345678,image+0x30b63f1);
    Check(Field<std::uint32_t>(span.data(),8)==0xff5b5b5b,"numeric caller outside an owned Common scope remains native");
}
void ScopeAndNativeWrapping() {
    std::array<Byte,2600> owner{};std::array<Row,16> rows{};SetVector(owner.data(),rows.data(),0);
    ContextScope scope(owner.data());context.equipment=true;context.section=Section::Effects;
    plain=Emit;wrap=WrapOracle;palette=PaletteOracle;resolve=ResolveOracle;mask=MaskOracle;common=CommonOracle;
    panelProducers[12]=PanelOracle;
    int line=12;wrapped=emitted=0;
    Check(ProducePanel<12>(owner.data(),&line)==0xfedcba9876543210ULL&&line==13,
          "mythic producer retains original 64-bit return and real cursor");
    Check(!context.nativePanel&&context.section==Section::Effects&&context.capture==nullptr,
          "native visual scope restores its ordinary parent");
    Check(context.sections==std::vector<Section>{Section::NativePanel}&&wrapped==0&&emitted==1,
          "native panel long text is not rerouted through ordinary measured wrap");
    Check(PanelDescriptor(observedDesc)&&!EquipmentDescriptor(observedDesc)&&
          Field<float>(observedDesc,4)==180&&observedColor==0xff219abc,
          "native descriptor and colors remain distinct in the cached row");
    Normalize(owner.data());
    Check(Field<int>(rows[0].data(),132)==27&&Field<std::uint32_t>(rows[0].data(),232)==0x12345678,
          "normalization preserves panel offsets and native backup color fields");
    Check(Palette(100)==tooltip90::Cyan&&Mask(1)==0,"ordinary parent resumes its classic policy");
    {
        StageCapture capture(owner.data(),&line,tooltip90::Stage::Ability,0x30cc260);
        Plain(owner.data(),line++,L"ordinary authored effect sentence",reinterpret_cast<void*>(image+DescriptorRvas[0]),0xff219abc,0,0);
    }
    Check(wrapped==1&&emitted==4&&line==16,
          "ordinary long Plain expands through native wrap and adds only N-1 to real cursor");
    Check(Field<float>(observedDesc,4)==230&&EquipmentDescriptor(observedDesc),
          "ordinary measured text keeps the 90CN body width");
    statusPanelProducer=StatusOracle;
    Check(StatusPanel(owner.data(),&line,0x5a1234)==0xfedcba9876543210ULL&&line==17,
          "legacy status panel retains full return, mode and cursor behavior");
}
void CompositionAndRanges(bool fail) {
    std::array<Byte,2600> owner{};std::array<Row,16> rows{};std::array<Byte,24> control{};
    const Section roles[]{Section::Header,Section::Base,Section::Effects,Section::NativePanel,
        Section::NativePanel,Section::Footer,Section::Weight,Section::Price};
    const int lines[]{0,4,8,12,14,17,20,21};
    for(std::size_t i=0;i<8;++i) {
        auto* r=rows[i].data();Field<int>(r,0)=lines[i];Field<int>(r,216)=i==3?2:1;
        Field<wchar_t>(r,24)=L'x';Field<std::uint64_t>(r,40)=1;Field<std::uint64_t>(r,48)=7;
        Field<void*>(r,8)=i==3||i==4?panelDescriptors[0].data():equipmentDescriptors[0].data();
        Field<std::uint32_t>(r,16)=0xff219abc;Field<int>(r,132)=33;
        Field<std::uint32_t>(r,232)=0x76543210;Field<unsigned>(r,228)=static_cast<unsigned>(i);
    }
    SetVector(owner.data(),rows.data(),8);
    Field<unsigned>(control.data(),0)=5;Field<std::uint16_t>(control.data(),4)=87;
    Field<std::uint16_t>(control.data(),16)=12;Field<std::uint16_t>(control.data(),18)=15;
    Field<float>(control.data(),20)=-1;
    Field<Byte*>(owner.data(),1408)=control.data();Field<Byte*>(owner.data(),1416)=control.data()+24;
    Field<Byte*>(owner.data(),1424)=control.data()+24;
    ContextScope scope(owner.data());context.equipment=true;context.sections.assign(roles,roles+8);
    nativeRowCopy=Copy;nativeRowDestroy=Destroy;copies=0;failCopy=fail?2:0;
    const auto before=control;int line=22;
    try {Compose(owner.data(),&line);Check(!fail,"expected copy failure was not exercised");}
    catch(const std::runtime_error&){Check(fail&&control==before&&line==22&&!context.composed,
          "copy failure leaves native panel ranges and publication unchanged");return;}
    Check(context.composed&&RowCount(owner.data())==8,"hybrid panel rows survive complete composition");
    Check(Field<std::uint16_t>(control.data(),16)==5&&Field<std::uint16_t>(control.data(),18)==8,
          "inclusive native range follows both panel rows and its authored trailing empty line");
    auto expected=before;Field<std::uint16_t>(expected.data(),16)=5;Field<std::uint16_t>(expected.data(),18)=8;
    Check(control==expected,"range remap keeps skin, type, flags and height bit-for-bit");
    for(std::size_t i=0;i<8;++i)if(Field<unsigned>(rows[i].data(),228)==3) {
        Check(Field<int>(rows[i].data(),0)==5&&Field<int>(rows[i].data(),132)==33&&
              Field<std::uint32_t>(rows[i].data(),16)==0xff219abc&&Field<std::uint32_t>(rows[i].data(),232)==0x76543210,
              "native panel offsets, actual color and backup survive adjacent classic reflow");
    }
}
}
int main() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)&&
          VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE),"synthetic native descriptor/theme pages");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<DescriptorRvas.size();++i){
        auto* d=allocation+DescriptorRvas[i];Field<float>(d,4)=180;Field<unsigned char>(d,10)=i==1?2:i==2?1:0;
    }
    ScopeAndNativeWrapping();MagicSealScope();CustomOptionsBothOwners();NewOptionsBothOwners();NativeDividersSurviveCompose();
    AttributeAvailabilityColors();
    CompositionAndRanges(false);CompositionAndRanges(true);DrawingAndExtent();
    VirtualFree(allocation,0,MEM_RELEASE);
    std::printf("panel fixture: %d checks passed; native scopes, long text, inclusive ranges, safe cache publication\n",checks);
}
