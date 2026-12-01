// Same translation unit as the actual native wrappers. Only original pointers
// are replaced with synthetic producers; InstallTooltip90/Host never run.
#include "../native_hooks.cpp"
#include <cstdlib>
int layoutContractFailures;
void Tooltip90Log(const char* event, const char*) {
    if(std::strcmp(event,"layout_contract_failed")==0)++layoutContractFailures;
}
namespace {
int checks;
int resetCalls, maskCalls, fameCalls, plainCalls, generatorCalls, wrapCalls, richCalls, richWrapCalls;
std::uint32_t seenMask;
int seenLine, seenSpecial;
int* seenLinePointer;
void* seenDescriptor;
int seenIndent;
float seenTitlePixels;
int speedCalls, weaponCalls, modernLine, speedMode;
bool modernWeaponActive;
bool speedAllowed=true;
int speedGateCalls;
void* speedDescriptor;
bool recordRows, splitWrap;
void* seenOwner;
float seenWidth;
unsigned seenHintId;
int seenHintColor;
Section seenHintSection;
std::uint32_t seenColor;
char seenFlag;
const wchar_t* seenText;
int separatorCalls;
Section separatorSeenSection;
constexpr std::uintptr_t SeparatorResult=0x13579bdf2468ace0ULL;
std::uintptr_t richResult = 0x13572468;
void Check(bool ok, const char* label) {
    ++checks;
    if (!ok) { std::printf("FAIL context: %s\n", label); std::exit(1); }
}
char __fastcall FakeReset(void*, void*) { ++resetCalls; return 37; }
char __fastcall FakeMask(std::uint32_t flags) { ++maskCalls; seenMask = flags; return flags == 0xffff ? 43 : 17; }
std::uint64_t __fastcall FakePalette(int) { return 0xff2468ac; }
char __fastcall FakeGenerator(void*, int* line) { ++generatorCalls; seenLinePointer = line; return 39; }
void __fastcall FakePlain(void* window, int line, const wchar_t* text, void* desc,
                         std::uint32_t color, char flag, int special) {
    ++plainCalls; seenLine = line; seenText = text; seenDescriptor = desc;
    seenColor = color; seenFlag = flag; seenSpecial = special;
    seenIndent = Field<int>(window, 2232);
    seenTitlePixels = Field<float>(window, 2236);
    if(recordRows) {
        auto* at=Field<Byte*>(window,1640);
        Check(at && at<Field<Byte*>(window,1648),"emission fixture capacity exhausted");
        std::memset(at,0,248);
        Field<int>(at,0)=line; Field<void*>(at,8)=desc;
        Field<std::uint32_t>(at,16)=color;
        Field<const wchar_t*>(at,24)=text;
        Field<std::uint64_t>(at,40)=std::wcslen(text);
        Field<std::uint64_t>(at,48)=32;
        Field<int>(at,216)=1;
        Field<Byte*>(window,1640)=at+248;
    }
}
void __fastcall FakeWrap(void* owner, int* line, const wchar_t* text, void* desc, std::uint32_t color) {
    ++wrapCalls;
    seenLinePointer = line; seenText = text; seenDescriptor = desc; seenColor = color;
    if(splitWrap) {
        Plain(owner,*line,text,desc,color,0,0);
        Plain(owner,*line,L"comparison fragment",desc,color,0,0);
    }
}
std::uintptr_t __fastcall FakeRich(void* owner, int line, void* row, void* desc) {
    ++richCalls;
    seenLine = line; seenDescriptor = desc;
    seenTitlePixels = Field<float>(owner,2236);
    if(recordRows) {
        auto* at=Field<Byte*>(owner,1640);
        Check(at&&at<Field<Byte*>(owner,1648),"rich emission fixture capacity exhausted");
        std::memcpy(at,row,248);
        Field<int>(at,0)=line;Field<void*>(at,8)=desc;
        Field<Byte*>(owner,1640)=at+248;
    }
    return richResult;
}
std::uintptr_t __fastcall FakeRichWrap(void*, int* line, void*, void* desc) {
    ++richWrapCalls;
    seenLinePointer = line; seenDescriptor = desc; return richResult;
}
void __fastcall FakeCommit(void*, void*) {}
void __fastcall FakeFame(void*, void*) { ++fameCalls; }
const wchar_t* __fastcall FakeText(unsigned id) {
    if(id==44131)return L"附魔";
    if(id==60916)return L"附魔";
    if(id==60919)return L"[X]";
    if(id==1033)return L"native attack speed";
    if(id==1034)return L"native cast speed";
    if(id==2109)return L"legacy MP percentage %d";
    if(id==2110)return L"legacy MP absolute %d";
    if(id==60952)return L"modern MP percentage %d";
    if(id==60953)return L"modern MP absolute %d";
    return L"native label";
}
std::uintptr_t __fastcall FakeAppend(void* payload,const wchar_t* text,std::uint32_t color,int flag) {
    seenOwner=payload;seenText=text;seenColor=color;seenSpecial=flag;
    return 0x24681357;
}
std::uintptr_t __fastcall FakeTitleWrap(void* owner,int* line,const wchar_t* text,void* desc,float width,std::uint32_t color) {
    seenOwner=owner;seenLinePointer=line;seenText=text;seenDescriptor=desc;seenWidth=width;seenColor=color;
    return 0x98765432;
}
void __fastcall FakeHint(void* owner,unsigned* line,unsigned id,int color) {
    seenOwner=owner;seenLinePointer=reinterpret_cast<int*>(line);seenHintId=id;seenHintColor=color;
    seenHintSection=context.section;
}
std::uintptr_t __fastcall FakeHeader(void* owner,int* line) {
    Plain(owner,*line,L"first title fragment",nullptr,tooltip90::White,0,0);
    Check(seenIndent==7,"entire real header producer starts at native icon indent");
    Plain(owner,*line+1,L"wrapped title fragment",nullptr,tooltip90::White,0,0);
    Check(seenIndent==7,"later wrapped title fragment retains header producer indent");
    *line+=3;return 0x8899;
}
std::uintptr_t __fastcall FakeSeparator(void* owner,int* line) {
    ++separatorCalls;separatorSeenSection=context.section;
    Plain(owner,*line,L"",nullptr,tooltip90::White,1,0);
    if(Active(owner))Field<int>(Field<Byte*>(owner,1640)-248,220)=30;
    ++*line;return SeparatorResult;
}
int* __fastcall FakeType(void* equipment) { return &Field<int>(equipment,8); }
bool __fastcall FakeSpeedAllowed(void* equipment) {
    ++speedGateCalls;
    Check(equipment&&Field<int>(equipment,8)==12,"native speed gate receives exact type12 equipment owner");
    return speedAllowed;
}
std::uintptr_t __fastcall FakeSpeed(void* owner,int* line,int mode) {
    ++speedCalls;speedMode=mode;
    Check(context.onlySpeed&&context.section==Section::Effects,"legacy speed helper enters effects-only filter");
    GetText(1033);Plain(owner,*line,GetText(1033),speedDescriptor,tooltip90::White,0,0);
    Check(seenColor==tooltip90::Cyan,"accepted native speed row uses cyan");
    GetText(1034);Plain(owner,*line+1,GetText(1034),speedDescriptor,tooltip90::Gray,0,0);
    const auto before=RowCount(owner);
    const auto plainBefore=plainCalls,wrapBefore=wrapCalls,richBefore=richCalls,richWrapBefore=richWrapCalls;
    GetText(60952);Plain(owner,*line+2,L"old helper MP must be omitted",nullptr,tooltip90::White,0,0);
    GetText(1033);Wrap(owner,line,L"legacy wrapped speed",nullptr,tooltip90::White);
    std::array<Byte,248> row{};std::array<Byte,32> payload{};
    Check(Rich(owner,*line,row.data(),nullptr)==0&&RichWrap(owner,line,payload.data(),nullptr)==0,
          "legacy helper rich and rich-wrap paths suppressed");
    Check(RowCount(owner)==before&&plainCalls==plainBefore&&wrapCalls==wrapBefore&&richCalls==richBefore&&richWrapCalls==richWrapBefore,
          "speed-only helper does not admit old MP/plain or any wrap/rich rows");
    *line+=100; // native helper's unused line advancement must not leak
    return 0x4455;
}
std::uintptr_t __fastcall FakeWeapon(void* owner,int* line) {
    ++weaponCalls;modernLine=*line;
    modernWeaponActive=Active(owner);
    Check(!context.onlySpeed,"complete modern weapon function executes outside speed-only filter");
    if(modernWeaponActive) {
        Check(context.weaponFormat&&context.section==Section::Effects,"modern weapon retains native call under effects scope");
        Check(std::wcscmp(GetText(60952),L"legacy MP percentage %d")==0&&
              std::wcscmp(GetText(60953),L"legacy MP absolute %d")==0,"modern MP only redirects its two text formats");
    }
    Plain(owner,*line,L"modern MP data owned by native producer",nullptr,tooltip90::Cyan,0,0);
    ++*line;
    return 0x55667788;
}
using Window = std::array<Byte, 2400>;
using Control = std::array<Byte, 16>;
Window MakeWindow(Control& control, bool equipment) {
    Window window{};
    control.fill(0);
    Field<int>(control.data(), 8) = equipment ? 1 : 0;
    Field<Byte*>(window.data(), 1496) = control.data();
    Field<void*>(window.data(), 1504) = reinterpret_cast<void*>(0x123);
    Field<float>(window.data(), 1436) = 98;
    Field<int>(window.data(), 2232) = 3;
    return window;
}
void SemanticEmissionCases() {
    Control control{};
    auto owner=MakeWindow(control,true);
    std::array<std::array<Byte,248>,24> rows{};
    std::array<Byte,120> descriptor{};
    Field<Byte*>(owner.data(),1632)=rows.front().data();
    Field<Byte*>(owner.data(),1640)=rows.front().data();
    Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
    ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
    getText=FakeText;append=FakeAppend;titleWrap=FakeTitleWrap;hint=FakeHint;header=FakeHeader;
    context.section=Section::Attributes;
    Check(RoleColor(100,0xff102030)==tooltip90::Cyan &&
          RoleColor(100,0xff102030)!=RoleColor(0,0xff102030),
          "native role comparison is retained independently of the display-only no-dimming policy");
    Check(RoleColor(5,0xff102030)==tooltip90::Green,"role5 uses current 90 green");
    Check(SemanticColor(tooltip90::White,Section::Base)==0xffe6e6e6 &&
          SemanticColor(tooltip90::Gray,Section::Base)==0xffe6e6e6 &&
          SemanticColor(tooltip90::Red,Section::Base)==0xff001adc,"90 base and comparison source colors applied");
    Check(SemanticColor(tooltip90::Cyan,Section::Base)==tooltip90::Cyan,
          "explicit cyan comparison/effect color is not a generic theme default");
    GetText(30231);
    Check(EmittedSection()==Section::Base,"actual base label arms the emitted section");
    GetText(999);
    Check(EmittedSection()==Section::Base,"formatter lookup does not lose pending base label");
    recordRows=true;splitWrap=true;
    int line=12;
    Wrap(owner.data(),&line,L"physical attack",descriptor.data(),tooltip90::White);
    Check(context.sections.size()==2 && context.sections[0]==Section::Base && context.sections[1]==Section::Base,
          "all same-line fragments of the wrapped base group retain their section");
    Check(Field<int>(rows[0].data(),0)==12&&Field<int>(rows[1].data(),0)==12,
          "base/comparison fragments share the original logical line");
    Check(!context.baseCandidate&&EmittedSection()==Section::Attributes,"wrapped base marker is consumed at outer boundary");
    splitWrap=false;
    GetText(30232);
    Plain(owner.data(),13,L"magic attack",descriptor.data(),tooltip90::White,0,0);
    Check(!context.baseCandidate && EmittedSection()==Section::Attributes,
          "plain base label cannot leak into the next unrelated attributes row");
    Check(context.stringId==0,"plain outer boundary consumes the base string ID");
    Plain(owner.data(),13,L"same-line base comparison",descriptor.data(),tooltip90::Red,0,0);
    Check(context.sections.back()==Section::Base,"real previously added base line preserves later comparison section");
    Plain(owner.data(),14,L"unrelated attributes",descriptor.data(),tooltip90::White,0,0);
    Check(context.sections.back()==Section::Attributes,"unrelated following stats do not inherit Base");
    std::array<Byte,248> richBase{};
    std::memcpy(richBase.data()+24,L"base",5*sizeof(wchar_t));
    Field<std::uint64_t>(richBase.data(),40)=4;Field<std::uint64_t>(richBase.data(),48)=7;
    Field<int>(richBase.data(),216)=2;
    GetText(30233);
    Check(Rich(owner.data(),16,richBase.data(),descriptor.data())==richResult&&context.sections.back()==Section::Base,
          "four-argument rich producer records its actual native Base row");
    Check(!context.baseCandidate&&context.stringId==0,"rich outer boundary consumes base candidate and string ID");
    Plain(owner.data(),17,L"rich second-line comparison",descriptor.data(),tooltip90::Red,0,0);
    Check(context.sections.back()==Section::Base,"actual rich Base span preserves comparison on its second native line");
    Plain(owner.data(),18,L"following unrelated statistic",descriptor.data(),tooltip90::White,0,0);
    Check(context.sections.back()==Section::Attributes,"rich Base span does not absorb following statistic");
    const unsigned fourDimensionalIds[]{1070,1071,1072,1073,100089003,100089004,100089005,100089006};
    int actualLine=19;
    for(const auto id:fourDimensionalIds) {
        GetText(id);
        Check(EmittedSection()==Section::Attributes,"actual four-dimensional DSTR ID keeps the Attributes role");
        Plain(owner.data(),actualLine++,L"four-dimensional attribute",descriptor.data(),tooltip90::White,0,0);
        Check(context.sections.back()==Section::Attributes,"GetText-to-Plain keeps strength/intellect/vitality/spirit in Attributes");
    }
    GetText(35071);
    Check(EmittedSection()==Section::Base,"actual modern independent-attack formatter ID 35071 arms its Base section");
    Plain(owner.data(),actualLine++,L"independent attack",descriptor.data(),tooltip90::White,0,0);
    Check(context.sections.back()==Section::Base,"actual Base ID 35071 classifies its produced independent-attack row");
    Plain(owner.data(),actualLine,L"following attack statistic",descriptor.data(),tooltip90::White,0,0);
    Check(context.sections.back()==Section::Attributes,"35071 classification is consumed at the outer Plain boundary");
    recordRows=false;
    context.section=Section::Effects;
    Check(RoleColor(100,0xff102030)==tooltip90::Cyan,"effect role100 retains cyan");
    GetText(60916);GetText(60919);
    Check(EmittedSection(L"普通效果 [X]")==Section::Effects,"deferred marker60919 does not classify all effects as enchantment");
    Check(EmittedSection(L"  附魔 [X]")==Section::Effects,"C3AD0 menu text cannot manufacture an AF130 enchantment producer scope");
    Check(EmittedSection(L"附魔以外的故事")==Section::Effects,"text alone does not establish a native enchantment stage");
    auto* payload=rows[7].data();
    Check(Append(payload,L"附魔 [X]",tooltip90::Yellow,6)==0x24681357 && seenOwner==payload &&
          seenSpecial==6 && seenColor==tooltip90::Yellow,"four-argument native Append preserves menu payload/flag/result and explicit color");
    Append(payload,L"普通效果 [X]",tooltip90::Yellow,9);
    Check(seenSpecial==9&&seenColor==tooltip90::Yellow,"other deferred effect payload keeps its explicit yellow");
    context.title=true;
    Check(TitleWrap(owner.data(),&line,L"native title",descriptor.data(),135.0f,0xff102030)==0x98765432 &&
          seenOwner==owner.data()&&seenLinePointer==&line&&seenDescriptor==descriptor.data()&&seenWidth==184.0f&&
          seenColor==0xff102030,"real six-argument title wrapper preserves fifth float ABI and native return");
    TitleWrap(owner.data(),&line,L"native title",descriptor.data(),130.0f,0xff405060);
    Check(seenWidth==130.0f&&seenColor==0xff405060,"other title width and explicit color remain native");
    context.title=false;
    TitleWrap(owner.data(),&line,L"effect",descriptor.data(),135.0f,0xff405060);
    Check(seenWidth==135.0f,"non-title uses the original measured wrap width");
    const auto oldSection=context.section;
    unsigned hintLine=31;
    Hint(owner.data(),&hintLine,101038800,123);
    Check(seenOwner==owner.data()&&seenLinePointer==reinterpret_cast<int*>(&hintLine)&&seenHintId==101038800&&
          static_cast<unsigned>(seenHintColor)==tooltip90::DetailGreen&&seenHintSection==Section::Footer,
          "four-argument real hint leaf forwards identity/line and uses footer green");
    Check(context.section==oldSection&&hintLine==31,"hint scope restores enclosing section and native line");
    Hint(owner.data(),&hintLine,999,123);
    Check(seenHintId==999&&seenHintColor==123&&seenHintSection==oldSection,"unrelated hint color and classification preserved");
    line=4;
    Check(Header(owner.data(),&line)==0x8899&&context.headerEnd==7&&line==7,
          "native header result and reserved trailing line boundary captured");
    Check(Field<int>(owner.data(),2232)==3&&!context.title,
          "entire header producer restores native indentation and enclosing title state");
}
std::uintptr_t __fastcall NegativeJobProducerOracle(void* owner,int* line) {
    GetText(101034697);
    Plain(owner,*line,L"无法穿戴 影舞者",nullptr,tooltip90::Red,0,0);
    ++*line;
    // CBBA0 continues to own independent level/requirement messages.
    GetText(60870);
    Plain(owner,(*line)++,L"native level requirement",nullptr,tooltip90::Cyan,0,0);
    return 0x7766554433221100ULL;
}
void ClassicMetadataTextCases() {
    Control control{},foreignControl{};
    auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,false);
    ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
    getText=FakeText;append=FakeAppend;plain=FakePlain;recordRows=false;
    {
        SectionScope quality(Section::Quality);
        auto* payload=owner.data();
        Check(AppendFrom(payload,L"(90%)",tooltip90::Cyan,7,image+0x30adb14)==0x24681357
            && seenColor==tooltip90::Gray && seenOwner==payload && seenSpecial==7,
            "exact native quality percentage append becomes gray with payload/flag/return intact");
        AppendFrom(payload,L"最上级",tooltip90::Yellow,0,image+0x30ad9f0);
        Check(seenColor==tooltip90::Yellow,"quality name retains native yellow");
        AppendFrom(payload,L"(90%)",tooltip90::Cyan,0,image+0x30adb15);
        Check(seenColor==tooltip90::Cyan,"neighboring call cannot recolor an arbitrary cyan rich span");
    }
    {
        SectionScope effects(Section::Effects);
        AppendFrom(owner.data(),L"伤害 +90%",tooltip90::Cyan,0,image+0x30adb14);
        Check(seenColor==tooltip90::Cyan,"source address without Quality owner does not tint effect percentages");
        Check(std::wcscmp(GetText(46229),L"native label")==0,"ordinary prose keeps original DSTR formats");
    }
    {
        SectionScope job(Section::Job);
        Check(std::wcscmp(GetText(46229),L"%s可以使用")==0&&
            std::wcscmp(GetText(22333),L"%s可以使用")==0,
            "available and unavailable class-list formats use the same positive classic sentence");
        Check(std::wcscmp(GetText(1053),L"native label")==0,"mastery requirement format remains native");
        NativePanelScope panel;
        Check(std::wcscmp(GetText(46229),L"native label")==0,"dedicated panel job text remains native");
    }
    const auto saved=producers[14];producers[14]=NegativeJobProducerOracle;
    int line=12;const auto calls=plainCalls;
    Check(Produce<14>(owner.data(),&line)==0x7766554433221100ULL&&line==13&&plainCalls==calls+1&&seenLine==12,
        "negative subclass display and its pending increment are removed while the later native requirement remains");
    line=12;
    Produce<14>(foreign.data(),&line);
    Check(line==14&&plainCalls==calls+3,"foreign owner retains native negative subclass display");
    producers[14]=saved;
    const auto before=plainCalls;
    GetText(101034697);Plain(owner.data(),20,L"unrelated native use of the same text",nullptr,tooltip90::Red,0,0);
    Check(plainCalls==before+1,"matching string outside the proven producer does not suppress other native requirements");
}
void TitlePixelConsumerCases() {
    Control control{};auto owner=MakeWindow(control,true);
    std::array<std::array<Byte,248>,4> rows{};
    Field<Byte*>(owner.data(),1632)=rows.front().data();
    Field<Byte*>(owner.data(),1640)=rows.front().data();
    Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
    Field<float>(owner.data(),2236)=35.0f;
    ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
    plain=FakePlain;rich=FakeRich;recordRows=false;
    context.title=true;context.titleEmitted=false;
    constexpr wchar_t title[]=L"       native title";
    int line=4;
    Plain(owner.data(),line,title,nullptr,tooltip90::White,0,0);
    Check(seenTitlePixels==0.0f&&seenIndent==7&&std::wcslen(seenText)==19&&
          std::all_of(seenText,seenText+7,[](wchar_t ch){return ch==L' ';})&&
          Field<float>(owner.data(),2236)==35.0f,
          "Plain consumes native 35-pixel title indent while preserving seven leading spaces and restoring owner state");
    std::array<Byte,248> richRow{};
    Field<const wchar_t*>(richRow.data(),24)=title;
    Field<std::uint64_t>(richRow.data(),40)=std::wcslen(title);
    Field<std::uint64_t>(richRow.data(),48)=31;
    Rich(owner.data(),line+1,richRow.data(),nullptr);
    Check(seenTitlePixels==0.0f&&Field<float>(owner.data(),2236)==35.0f,
          "Rich consumes native 35-pixel title indent and restores owner state around its consumer");
}
void HeaderSeparatorConsumerCases() {
    struct NativeSeparatorInput { int line; int padding; Byte* first; Byte* last; Byte* capacity; };
    static_assert(offsetof(NativeSeparatorInput,first)==8&&offsetof(NativeSeparatorInput,last)==16&&
                  offsetof(NativeSeparatorInput,capacity)==24);
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,false);
    std::array<std::array<Byte,248>,6> rows{};
    Field<Byte*>(owner.data(),1632)=rows.front().data();
    Field<Byte*>(owner.data(),1640)=rows.front().data();
    Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
    ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
    plain=FakePlain;header=FakeHeader;separator=FakeSeparator;recordRows=true;
    context.section=Section::Effects;
    int line=4;
    Check(Header(owner.data(),&line)==0x8899&&line==7&&context.headerEnd==7,
          "native Header establishes the actual first-separator boundary");
    NativeSeparatorInput firstInput{line,0,rows.front().data(),rows.front().data(),rows.front().data()+sizeof(rows)};
    separatorCalls=0;
    Check(Separator(owner.data(),&firstInput.line)==SeparatorResult&&firstInput.line==8&&separatorCalls==1&&
          separatorSeenSection==Section::Header&&context.section==Section::Effects,
          "first boundary separator forwards its native return and runs under temporary Header role");
    auto* reserved=rows[2].data();
    Check(context.sections[2]==Section::Header&&Field<int>(reserved,0)==7&&Field<int>(reserved,220)==30&&
          Field<std::uint64_t>(reserved,40)==0,
          "native 30-pixel empty separator remains a nonblank Header row after Header scope ends");
    std::vector<tooltip90::RowSpec> source;
    for(std::size_t i=0;i<3;++i) {
        auto* row=rows[i].data();
        source.push_back({context.sections[i],Field<int>(row,0),Field<int>(row,216),false,0});
    }
    source.push_back({Section::Quality,8,1,false,0});
    const auto plan=tooltip90::Plan(source);
    Check(plan.size()==4&&plan[2].source==2&&plan[2].line==3&&plan[3].source==3&&plan[3].line==4,
          "actual separator stays before Quality at lines relative to the Header origin");

    context.section=Section::Effects;
    NativeSeparatorInput laterInput{8,0,rows.front().data(),rows.front().data(),rows.front().data()+sizeof(rows)};
    Check(Separator(owner.data(),&laterInput.line)==SeparatorResult&&laterInput.line==9&&separatorSeenSection==Section::Effects&&
          context.sections[3]==Section::Effects,
          "later separator keeps its enclosing semantic role and forwards the original call");
    const auto before=context;recordRows=false;
    NativeSeparatorInput foreignInput{20,0,nullptr,nullptr,nullptr};
    Check(Separator(foreign.data(),&foreignInput.line)==SeparatorResult&&foreignInput.line==21&&separatorCalls==3&&
          separatorSeenSection==Section::Other&&context.window==before.window&&context.section==before.section,
          "foreign separator remains a direct native forward without borrowing the active Header role");
}
void WeaponCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"weapon synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
        VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,
        "weapon descriptor/color pages commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    speedDescriptor=allocation+DescriptorRvas[0];
    Field<float>(speedDescriptor,4)=180.0f;
    Control control{};auto owner=MakeWindow(control,true);
    std::array<Byte,16> equipment{};
    std::array<std::uintptr_t,131> vtable{};
    vtable[1040/8]=reinterpret_cast<std::uintptr_t>(FakeType);
    Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();
    Field<int>(equipment.data(),8)=12; // one DWORD returned by the real virtual ABI
    Field<void*>(owner.data(),1504)=equipment.data();
    std::array<std::array<Byte,248>,8> rows{};
    Field<Byte*>(owner.data(),1632)=rows.front().data();
    Field<Byte*>(owner.data(),1640)=rows.front().data();
    Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
    ContextScope scope(owner.data());Reset(owner.data(),nullptr);
    nativeWeaponSpeed=FakeSpeed;weapon=FakeWeapon;getText=FakeText;weaponSpeedAllowed=FakeSpeedAllowed;
    speedAllowed=true;speedGateCalls=0;
    recordRows=true;int line=20;
    Check(Weapon(owner.data(),&line)==0x55667788&&speedCalls==1&&weaponCalls==1&&speedMode==5,
          "type12 calls real legacy speed ABI then full original modern weapon function");
    Check(modernLine==22&&line==23&&RowCount(owner.data())==3,
          "only actually emitted speed row spans advance line before native modern MP data");
    Check(Field<void*>(rows[0].data(),8)==equipmentDescriptors[0].data()&&
        Field<void*>(rows[1].data(),8)==equipmentDescriptors[0].data(),
        "real Left descriptor speed rows bypass prose Wrap so onlySpeed cannot swallow them");
    Check(context.events.size()==1&&context.events.front().stage==tooltip90::Stage::Speed&&
          context.events.front().rowBegin==0&&context.events.front().rowEnd==RowCount(owner.data())&&
          context.eventIds.size()==RowCount(owner.data())&&
          std::all_of(context.eventIds.begin(),context.eventIds.end(),[](unsigned value){return value==1;}),
          "legacy speed and modern weapon rows are exclusively owned by the actual Weapon Speed event");
    Check(std::all_of(context.sections.begin(),context.sections.end(),[](Section s){return s==Section::Effects;}),
          "speed and original modern MP rows remain in effects");
    Check(!context.onlySpeed&&!context.weaponFormat&&context.section==Section::Other,
          "weapon wrapper restores enclosing filter and semantic state");
    speedAllowed=false;line=25;
    Check(Weapon(owner.data(),&line)==0x55667788&&speedCalls==1&&weaponCalls==2&&modernLine==25&&line==26&&speedGateCalls==2,
          "native special-mode gate false suppresses old speed without skipping modern MP or advancing its line");
    Check(!context.onlySpeed&&!context.weaponFormat&&context.section==Section::Other,
          "disallowed speed path restores enclosing weapon context");
    Field<int>(equipment.data(),8)=11;line=30;
    Check(Weapon(owner.data(),&line)==0x55667788&&speedCalls==1&&weaponCalls==3&&modernLine==30&&line==31&&speedGateCalls==2,
          "non-type12 skips old helper and still executes complete native modern MP function");
    recordRows=false;
    Control foreignControl{};auto foreign=MakeWindow(foreignControl,false);line=40;
    Check(Weapon(foreign.data(),&line)==0x55667788&&speedCalls==1&&weaponCalls==4&&!modernWeaponActive&&line==41&&speedGateCalls==2,
          "foreign owner forwards original weapon without speed or format policy");
    speedDescriptor=nullptr;image=0;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"weapon synthetic image release failed");
}
void* foreignOwner;
int foreignProbes;
void ProbeForeignGlobals(const char* consumer="owner wrapper") {
    ++foreignProbes;
    if(Active())std::printf("foreign native consumer: %s (probe %d)\n",consumer,foreignProbes);
    Check(!Active(),"foreign native function must not inherit equipment A's policy");
    const auto calls=maskCalls;
    Check(Mask(1)==17&&maskCalls==calls+1&&seenMask==1,"foreign global Mask forwards native bit1 behavior");
    Check(Palette(0)==0xff2468ac,"foreign global Palette retains native color");
    Check(std::wcscmp(GetText(30231),L"native label")==0&&!context.baseCandidate,
          "foreign global GetText cannot arm A's pending Base label");
    Check(std::wcscmp(GetText(60952),L"modern MP percentage %d")==0,
          "foreign text does not inherit A's weapon format substitution");
    std::array<Byte,248> payload{};
    Check(Append(payload.data(),L"附魔 [X]",tooltip90::White,19)==0x24681357&&
          seenColor==tooltip90::White&&seenSpecial==19,"foreign global Append retains native payload color and return");
}
void __fastcall ForeignPlain(void*,int,const wchar_t*,void*,std::uint32_t,char,int) { ProbeForeignGlobals(); }
void __fastcall ForeignWrap(void* owner,int* line,const wchar_t* text,void* desc,std::uint32_t color) {
    ProbeForeignGlobals();
    Plain(owner,*line,text,desc,color,0,0); // a second owner wrapper while already suspended
}
std::uintptr_t __fastcall ForeignRich(void*,int,void*,void*) { ProbeForeignGlobals();return 0x13572468; }
std::uintptr_t __fastcall ForeignRichWrap(void*,int*,void*,void*) { ProbeForeignGlobals();return 0x13572468; }
std::uintptr_t __fastcall ForeignHeader(void* owner,int* line) {
    ProbeForeignGlobals();Plain(owner,*line,L"foreign header",nullptr,tooltip90::White,0,0);
    *line+=2;return 0x8899;
}
char __fastcall ForeignGenerator(void*,int*) { ProbeForeignGlobals();return 39; }
char __fastcall ForeignReset(void*,void*) { ProbeForeignGlobals();return 37; }
void __fastcall ForeignCommit(void*,void*) { ProbeForeignGlobals(); }
void __fastcall ForeignFame(void*,void*) { ProbeForeignGlobals(); }
std::uintptr_t __fastcall ForeignTitle(void*,int*,const wchar_t*,void*,float,std::uint32_t) { ProbeForeignGlobals();return 0x98765432; }
void __fastcall ForeignHint(void*,unsigned*,unsigned,int) { ProbeForeignGlobals(); }
std::uintptr_t __fastcall ForeignProduce(void*,int*) { ProbeForeignGlobals();return 0x3344; }
std::uintptr_t __fastcall ForeignAuction(void*,int*,int) { ProbeForeignGlobals();return 0x4455; }
std::uintptr_t __fastcall ForeignHeight(void*,void*) { ProbeForeignGlobals("Height");return 0x5566; }
void RestoredEquipment(const Context& before) {
    Check(context.window==before.window&&context.equipment==before.equipment&&context.title==before.title&&
          context.titleEmitted==before.titleEmitted&&context.section==before.section&&context.stringId==before.stringId&&
          context.composed==before.composed&&context.baseCandidate==before.baseCandidate&&
          context.emissionDepth==before.emissionDepth&&context.headerEnd==before.headerEnd&&
          context.enchantLabel==before.enchantLabel&&context.baseLines==before.baseLines&&
          context.nativeEnchantHeading==before.nativeEnchantHeading&&
          context.onlySpeed==before.onlySpeed&&context.weaponFormat==before.weaponFormat&&
          context.originalTypeProducer==before.originalTypeProducer&&
          context.typeLabelEmitted==before.typeLabelEmitted&&context.legacyJobProducer==before.legacyJobProducer&&
          context.jobWrappedEnd==before.jobWrappedEnd&&context.jobPlainWrap==before.jobPlainWrap&&
          context.levelCursor==before.levelCursor&&
          context.parseFrame==before.parseFrame&&context.sections==before.sections&&
          context.capture==before.capture&&context.nextCaptureGroup==before.nextCaptureGroup&&context.eventIds==before.eventIds&&
          context.events.size()==before.events.size()&&
          std::equal(context.events.begin(),context.events.end(),before.events.begin(),[](const auto& a,const auto& b){
              return a.stage==b.stage&&a.nativeStart==b.nativeStart&&a.nativeEnd==b.nativeEnd&&
                     a.sourceRecord==b.sourceRecord&&a.producer==b.producer&&a.rowBegin==b.rowBegin&&a.rowEnd==b.rowEnd&&
                     a.cursorOwned==b.cursorOwned&&a.nativePhase==b.nativePhase&&
                     a.captureGroup==b.captureGroup&&a.enclosingProducer==b.enclosingProducer;
          }),
          "foreign return must restore all A context state including pending Base and native line groups");
}
char __fastcall RebuildWithForeign(void* owner,void* item) {
    if(owner==foreignOwner) {
        ProbeForeignGlobals();
        Plain(owner,10,L"nested foreign rebuild",nullptr,tooltip90::White,0,0);
        return 53;
    }
    reset=FakeReset;Reset(owner,item);reset=ForeignReset;
    context.title=true;context.titleEmitted=true;context.section=Section::Attributes;
    context.stringId=30231;context.baseCandidate=true;context.emissionDepth=2;
    context.headerEnd=9;context.enchantLabel=L"附魔";context.baseLines={12,13};
    context.onlySpeed=true;context.weaponFormat=true;context.sections={Section::Base,Section::Effects};
    const auto before=context;
    const auto foreignBefore=*static_cast<Window*>(foreignOwner);
    int line=10;unsigned hintLine=10;
    std::array<Byte,248> row{};Field<std::uint64_t>(row.data(),48)=7;
    std::array<Byte,32> payload{};Field<std::uint64_t>(payload.data(),24)=7;
    std::array<Byte,112> metadata{};
    Plain(foreignOwner,line,L"foreign",nullptr,tooltip90::White,0,0);RestoredEquipment(before);
    Wrap(foreignOwner,&line,L"foreign",nullptr,tooltip90::White);RestoredEquipment(before);
    Check(Rich(foreignOwner,line,row.data(),nullptr)==0x13572468,"foreign Rich native return retained");RestoredEquipment(before);
    Check(RichWrap(foreignOwner,&line,payload.data(),nullptr)==0x13572468,"foreign RichWrap native return retained");RestoredEquipment(before);
    Check(Header(foreignOwner,&line)==0x8899&&line==12,"foreign Header native result and line retained");RestoredEquipment(before);
    Check(TitleWrap(foreignOwner,&line,L"foreign",nullptr,135.0f,tooltip90::White)==0x98765432,
          "foreign TitleWrap native return retained");RestoredEquipment(before);
    Hint(foreignOwner,&hintLine,101038800,123);RestoredEquipment(before);
    Check(Pipeline(foreignOwner,&line)==39,"foreign Pipeline native return retained");RestoredEquipment(before);
    Check(Ordinary(foreignOwner,&line)==39,"foreign Ordinary native return retained");RestoredEquipment(before);
    Check(Legacy(foreignOwner,&line)==39,"foreign Legacy native return retained");RestoredEquipment(before);
    Check(Reset(foreignOwner,item)==37,"foreign Reset native return retained");RestoredEquipment(before);
    Commit(foreignOwner,metadata.data());RestoredEquipment(before);
    Fame(foreignOwner,payload.data());RestoredEquipment(before);
    Check(Produce<13>(foreignOwner,&line)==0x3344,"foreign section producer native return retained");RestoredEquipment(before);
    Check(Auction(foreignOwner,&line,5)==0x4455,"foreign Auction native return retained");RestoredEquipment(before);
    Check(Weapon(foreignOwner,&line)==0x3344,"foreign Weapon native return retained");RestoredEquipment(before);
    Check(Height(static_cast<Byte*>(foreignOwner)+1632,metadata.data())==0x5566,"foreign Height native return retained");RestoredEquipment(before);
    Check(Rebuild(foreignOwner,item)==53,"nested foreign Rebuild forwards native result");RestoredEquipment(before);
    Check(*static_cast<Window*>(foreignOwner)==foreignBefore,"foreign wrappers changed B's native window bytes");
    Check(EmittedSection()==Section::Base,"A's pending Base label remains usable after foreign work");
    return 61;
}
void ForeignNestedGlobalCases() {
    Control controlA{},controlB{};
    auto ownerA=MakeWindow(controlA,true),ownerB=MakeWindow(controlB,true);
    foreignOwner=&ownerB;foreignProbes=0;
    plain=ForeignPlain;wrap=ForeignWrap;rich=ForeignRich;richWrap=ForeignRichWrap;header=ForeignHeader;
    titleWrap=ForeignTitle;hint=ForeignHint;pipeline=ForeignGenerator;ordinary=ForeignGenerator;legacy=ForeignGenerator;
    commit=ForeignCommit;fame=ForeignFame;producers[13]=ForeignProduce;auction=ForeignAuction;weapon=ForeignProduce;
    height=ForeignHeight;rebuild=RebuildWithForeign;
    Check(Rebuild(ownerA.data(),nullptr)==61,"equipment A actual Rebuild preserves native return");
    Check(foreignProbes>=20,"foreign nested native consumers were not all exercised");
    Check(!Active()&&context.window==nullptr,"outer Rebuild restores inactive calling context");
    foreignOwner=nullptr;
}
enum class ParserMode : unsigned { Output,Empty,Nested,WrongCaller };
using ParserPayload=std::array<Byte,64>;
struct ParsedSpan { void* payload;std::uint32_t color;int flag; };
std::vector<ParsedSpan> parsedSpans;
void* parserForeignOwner;
ParserPayload* parserForeignPayload;
std::uint32_t NativeParserTheme() { return Field<std::uint32_t>((void*)image,0xf1c079c); }
std::uint32_t NativeParserReset() { return Field<std::uint32_t>((void*)image,0xf1c0880); }
std::uintptr_t __fastcall RecordParserAppend(void* payload,const wchar_t* text,std::uint32_t color,int flag) {
    parsedSpans.push_back({payload,color,flag});
    return FakeAppend(payload,text,color,flag);
}
void __fastcall ForeignParserPlain(void*,int,const wchar_t*,void*,std::uint32_t,char,int) {
    Check(!Active()&&context.parseFrame==nullptr,"foreign native parser enters with completely suspended parent ParseFrame");
    Check(Parse(parserForeignPayload->data())==0xabcddcba,"foreign parser forwards full native return");
    Check(!Active()&&context.parseFrame==nullptr,"foreign parser does not publish an equipment parsing frame");
}
std::uintptr_t __fastcall NativeParserOracle(void* payload) {
    const auto mode=static_cast<ParserMode>(Field<unsigned>(payload,36));
    const auto expected=Field<std::uint32_t>(payload,40);
    Check(Field<std::uint32_t>(payload,32)==expected,"native parser must read mapped default before it emits spans");
    if(mode==ParserMode::Empty)return 0xabcddcba;
    if(mode==ParserMode::Nested) {
        auto* parent=context.parseFrame;
        Check(parent&&parent->payload==payload&&!parent->output,"outer parsing frame starts without native output");
        auto* child=Field<ParserPayload*>(payload,48);
        Check(Parse(child->data())==0xabcddcba,"nested Parse preserves native return");
        Check(context.parseFrame==parent&&!parent->output,"nested native output belongs only to the child frame");
        const auto before=context;
        Plain(parserForeignOwner,10,L"foreign parser owner",nullptr,tooltip90::White,0,0);
        RestoredEquipment(before);
        Check(context.parseFrame==parent&&!parent->output&&Field<std::uint32_t>(payload,32)==expected,
              "foreign parser restores the outer frame and mapped default without claiming its output");
    }
    const auto caller=image+0x3c8ecd0+(mode==ParserMode::WrongCaller?1:0);
    Check(AppendFrom(payload,L"default-native",Field<std::uint32_t>(payload,32),17,caller)==0x24681357,
          "actual parser AppendFrom retains native result and default flag");
    if(mode==ParserMode::WrongCaller)return 0xabcddcba;
    Check(AppendFrom(payload,L"explicit-theme-equal",NativeParserTheme(),23,image+0x3c8ecd0)==0x24681357,
          "explicit native-theme-equal span forwards original return");
    AppendFrom(payload,L"explicit-white",tooltip90::White,31,image+0x3c8ecd0);
    Field<std::uint32_t>(payload,32)=NativeParserReset(); // emulate successful native clear, not hook cleanup
    return 0xabcddcba;
}
ParserPayload MakeParserPayload(ParserMode mode,std::uint32_t expected) {
    ParserPayload payload{};
    std::memcpy(payload.data(),L"effect",7*sizeof(wchar_t));
    Field<std::uint64_t>(payload.data(),16)=6;Field<std::uint64_t>(payload.data(),24)=7;
    Field<std::uint32_t>(payload.data(),32)=NativeParserTheme();
    Field<unsigned>(payload.data(),36)=static_cast<unsigned>(mode);
    Field<std::uint32_t>(payload.data(),40)=expected;
    return payload;
}
void CheckParserSpans(void* payload,std::uint32_t expectedDefault) {
    std::vector<ParsedSpan> own;
    for(const auto& span:parsedSpans)if(span.payload==payload)own.push_back(span);
    Check(own.size()==3,"native default and both explicit spans must remain separate");
    Check(own[0].color==expectedDefault&&own[0].flag==17,"default parser span color or original flag changed");
    Check(own[1].color==NativeParserTheme()&&own[1].flag==23,
          "explicit span equal to native default DWORD must retain its explicit color and flag");
    Check(own[2].color==tooltip90::White&&own[2].flag==31,"explicit native white must not be remapped during parsing");
}
void ParserControlFlowCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"parser synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,
          "parser native default/reset page commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    Field<std::uint32_t>(allocation,0xf1c079c)=0xff345678;
    Field<std::uint32_t>(allocation,0xf1c0880)=0xff876543;
    Control controlA{},controlB{};auto ownerA=MakeWindow(controlA,true),ownerB=MakeWindow(controlB,true);
    {
        ContextScope scope(ownerA.data());reset=FakeReset;Reset(ownerA.data(),nullptr);
        context.section=Section::Effects;context.stringId=60919;context.enchantLabel=L"附魔";
        context.baseLines={7,8};context.headerEnd=3;
        append=RecordParserAppend;parse=NativeParserOracle;
        auto output=MakeParserPayload(ParserMode::Output,tooltip90::Cyan);
        const auto before=context;parsedSpans.clear();
        Check(Parse(output.data())==0xabcddcba,"actual Parse forwards native result");
        CheckParserSpans(output.data(),tooltip90::Cyan);
        Check(Field<std::uint32_t>(output.data(),32)==NativeParserReset(),"successful parser must retain native clear's default reset");
        RestoredEquipment(before);
        auto empty=MakeParserPayload(ParserMode::Empty,tooltip90::Cyan);const auto emptyBefore=empty;
        parsedSpans.clear();Check(Parse(empty.data())==0xabcddcba&&parsedSpans.empty(),"empty native parse does not fabricate output");
        Check(empty==emptyBefore,"no-output parse must restore complete original payload default");RestoredEquipment(before);
        auto unrelated=MakeParserPayload(ParserMode::WrongCaller,tooltip90::Cyan);
        Check(Parse(unrelated.data())==0xabcddcba&&Field<std::uint32_t>(unrelated.data(),32)==NativeParserTheme(),
              "unverified Append returnsite cannot claim native parser output or suppress restoration");RestoredEquipment(before);
        auto child=MakeParserPayload(ParserMode::Output,tooltip90::Cyan);
        auto nested=MakeParserPayload(ParserMode::Nested,tooltip90::Cyan);Field<ParserPayload*>(nested.data(),48)=&child;
        auto foreign=MakeParserPayload(ParserMode::Output,NativeParserTheme());
        parserForeignOwner=ownerB.data();parserForeignPayload=&foreign;plain=ForeignParserPlain;parsedSpans.clear();
        Check(Parse(nested.data())==0xabcddcba,"outer Parse with child and foreign owner preserves native return");
        CheckParserSpans(child.data(),tooltip90::Cyan);CheckParserSpans(nested.data(),tooltip90::Cyan);
        CheckParserSpans(foreign.data(),NativeParserTheme());
        Check(Field<std::uint32_t>(child.data(),32)==NativeParserReset()&&
              Field<std::uint32_t>(nested.data(),32)==NativeParserReset()&&Field<std::uint32_t>(foreign.data(),32)==NativeParserReset(),
              "nested and foreign native success resets remain intact");RestoredEquipment(before);
    }
    Check(!Active()&&context.parseFrame==nullptr,"parser fixture restores complete inactive entry context");
    parserForeignOwner=nullptr;parserForeignPayload=nullptr;image=0;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"parser synthetic image release failed");
}
using GeometryRow=std::array<Byte,248>;
using GeometryPage=std::array<Byte,168>;
using GeometryVector=std::array<Byte,24>;
void SetGeometryVector(void* vector,Byte* first,std::size_t count,std::size_t stride) {
    Field<Byte*>(vector,0)=first;Field<Byte*>(vector,8)=first+count*stride;Field<Byte*>(vector,16)=first+count*stride;
}
std::array<GeometryPage,4> geometryPages;
GeometryVector geometryPageVector;
void* taggedFramePage;void* companionFramePage;
int pageSequence,pageRowsCalls,drawOffset;
void* geometryRowsArgument;void* geometryMetadataArgument;void* drawOwner;void* drawRows;
float frameWidth,frameHeight;
void* frameOwner;
std::uintptr_t __fastcall GeometrySize(void* owner,float width,float heightValue) {
    frameOwner=owner;frameWidth=width;frameHeight=heightValue;return 0xf123456789abcdefULL;
}
std::uintptr_t __fastcall GeometryFrame(void* page) {
    const bool tagged=page==taggedFramePage;
    Check(sizingEquipment==tagged,"Frame must derive equipment scope from cached descriptor pointers");
    const float widths[]{192.0f,216.0f,204.0f};
    const std::uint32_t callers[]{0x68bb8d0,0x68bb98d,0x68bbcc0};
    for(std::size_t i=0;i<3;++i) {
        Check(FrameSizeFrom(page,widths[i],357.5f,image+callers[i])==0xf123456789abcdefULL&&
              frameOwner==page&&frameWidth==widths[i]+(tagged?48.0f:0.0f)&&frameHeight==357.5f,
              "known native frame callsite adapts only width and preserves height/owner/RAX");
    }
    FrameSizeFrom(page,192.0f,321.0f,image+0x68bb8d1);
    Check(frameWidth==192.0f&&frameHeight==321.0f,"neighboring non-callsite must not receive frame width adjustment");
    FrameSizeFrom(page,168.0f,322.0f,image+0x68bb8d0);
    Check(frameWidth==168.0f&&frameHeight==322.0f,"native special frame width remains exact");
    Check(FrameSize(page,192.0f,323.0f)==0xf123456789abcdefULL&&frameWidth==192.0f,
          "real FrameSize wrapper uses its actual caller and does not broaden callsite eligibility");
    if(tagged) {
        Check(Frame(companionFramePage)==0x8877665544332211ULL,"nested companion Frame return preserved");
        Check(sizingEquipment,"nested companion Frame restores enclosing equipment size scope");
    }
    return 0x8877665544332211ULL;
}
__m128 __fastcall GeometryPageRows(void* rows,void* metadata) {
    ++pageRowsCalls;geometryRowsArgument=rows;geometryMetadataArgument=metadata;
    if(HasEquipmentRows(rows)) {
        const unsigned flags[]{1,0,0,1,0,1};
        auto* first=Field<Byte*>(rows,0);
        for(std::size_t i=0;i<6;++i)
            Check(Field<unsigned char>(first+i*248,128)==flags[i],"native paginator must see 41-line boundaries with same-line comparison kept together");
    }
    __m128 result{};result.m128_u32[0]=0x12345678;result.m128_u32[1]=0x23456789;
    result.m128_u32[2]=0x3456789a;result.m128_u32[3]=0x456789ab;return result;
}
bool __fastcall GeometryPages() {
    pageSequence=1;
    const float original[]{0.0f,202.0f,396.0f,501.0f};
    for(std::size_t i=0;i<4;++i)Field<float>(geometryPages[i].data(),0)=original[i];
    return false;
}
void* __fastcall GeometryPageVector() {
    Check(pageSequence==1,"Pages must call native builder before obtaining native page vector");pageSequence=2;
    return geometryPageVector.data();
}
std::uintptr_t __fastcall GeometryDraw(void* owner,int offset,void* rows) {
    drawOwner=owner;drawOffset=offset;drawRows=rows;return 0xfedcba9876543210ULL;
}
float alignmentWidthSeen,managedAlignmentWidthSeen,nestedManagedResult;
float __fastcall AlignmentManagedOracle(void*,void* desc,const wchar_t*) {
    managedAlignmentWidthSeen=Field<float>(desc,4);
    return managedAlignmentWidthSeen+0.5f;
}
float __fastcall AlignmentOracle(void* desc,const wchar_t*) {
    alignmentWidthSeen=Field<float>(desc,4);
    nestedManagedResult=ManagedAlignText(reinterpret_cast<void*>(0x234),desc,L"nested");
    return alignmentWidthSeen+0.25f;
}
std::uintptr_t __fastcall AlignmentProbeDraw(void*,int,void* rows) {
    auto* row=Field<Byte*>(rows,0);auto* right=Field<void*>(row,8);
    Check(Field<float>(right,4)==230.0f&&Field<float>(row,224)==35.0f&&
          Field<float>(right,4)-Field<float>(row,224)==195.0f,
          "right alignment enters Draw at native width230 with row extra-X35 and effective width195");
    const auto aligned=AlignText(right,L"right alignment");
    Check(alignmentWidthSeen==231.0f&&managedAlignmentWidthSeen==231.0f&&nestedManagedResult==231.5f&&
          aligned==231.25f&&Field<float>(right,4)==230.0f&&
          Field<float>(right,4)-Field<float>(row,224)==195.0f,
          "AlignText adds one pixel only inside its call, nested managed alignment does not add twice, and width is restored");
    const auto managed=ManagedAlignText(reinterpret_cast<void*>(0x234),right,L"managed right alignment");
    Check(managedAlignmentWidthSeen==231.0f&&managed==231.5f&&Field<float>(right,4)==230.0f,
          "ManagedAlignText sees the one-pixel alignment width and restores native width");

    Field<float>(right,4)=-4.0f;
    const auto negative=AlignText(right,L"negative width");
    Check(alignmentWidthSeen==-4.0f&&managedAlignmentWidthSeen==-4.0f&&negative==-3.75f&&
          Field<float>(right,4)==-4.0f,"negative-width alignment remains native through nested consumers");
    Field<float>(right,4)=230.0f;
    auto* left=equipmentDescriptors[0].data();Field<float>(left,4)=230.0f;
    const auto leftResult=AlignText(left,L"left");
    Check(alignmentWidthSeen==230.0f&&Field<float>(left,4)==230.0f&&leftResult==230.25f,
          "left-aligned equipment descriptor is not widened");
    Field<float>(left,4)=180.0f;

    Field<float>(right,116)=1.5f;
    const auto scaled=ManagedAlignText(reinterpret_cast<void*>(0x234),right,L"scaled");
    Check(managedAlignmentWidthSeen==230.0f&&scaled==230.5f&&Field<float>(right,4)==230.0f,
          "non-unit-scale right descriptor retains native alignment width");
    Field<float>(right,116)=1.0f;
    std::array<Byte,120> foreign{};Field<float>(foreign.data(),4)=230.0f;
    Field<unsigned char>(foreign.data(),10)=2;Field<float>(foreign.data(),116)=1.0f;
    const auto foreignResult=ManagedAlignText(reinterpret_cast<void*>(0x234),foreign.data(),L"foreign");
    Check(managedAlignmentWidthSeen==230.0f&&foreignResult==230.5f&&Field<float>(foreign.data(),4)==230.0f,
          "foreign descriptor is not widened by equipment Draw alignment scope");
    return 0x1122334455667788ULL;
}
void GeometryControlFlowCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"geometry synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"geometry native descriptor/color pages commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    std::array<Byte,32> nativeFont;nativeFont.fill(0x6c);const auto originalFont=nativeFont;
    std::array<std::array<Byte,120>,3> nativeDescriptors;
    for(std::size_t i=0;i<3;++i) {
        auto* desc=allocation+DescriptorRvas[i];std::memset(desc,0x20+static_cast<int>(i),120);
        Field<float>(desc,4)=i==1?177.0f:180.0f;Field<void*>(desc,16)=nativeFont.data();
        Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;Field<float>(desc,116)=1.0f;
        std::memcpy(nativeDescriptors[i].data(),desc,120);
    }
    Control controlA{},controlB{};auto ownerA=MakeWindow(controlA,true),ownerB=MakeWindow(controlB,true);
    std::array<GeometryRow,8> emitted{};GeometryRow cached{};
    plain=FakePlain;wrap=FakeWrap;rich=FakeRich;richWrap=FakeRichWrap;titleWrap=FakeTitleWrap;
    {
        ContextScope scope(ownerA.data());reset=FakeReset;Reset(ownerA.data(),nullptr);
        SetGeometryVector(ownerA.data()+1632,emitted.front().data(),0,248);
        Field<Byte*>(ownerA.data(),1648)=emitted.front().data()+sizeof(emitted);
        recordRows=true;splitWrap=false;int line=3;
        auto* left=allocation+DescriptorRvas[0];auto* right=allocation+DescriptorRvas[1];auto* center=allocation+DescriptorRvas[2];
        Plain(ownerA.data(),line,L"geometry",left,0xff13579b,5,48);
        Check(EquipmentDescriptor(seenDescriptor)&&seenDescriptor!=left&&Field<float>(seenDescriptor,4)==230.0f&&
              Field<void*>(seenDescriptor,16)==nativeFont.data()&&seenSpecial==48&&seenFlag==5,
              "Plain uses persistent 230 scalar descriptor and preserves borrowed font/special/flag");
        cached=emitted[0];
        Wrap(ownerA.data(),&line,L"geometry",right,0xff13579b);
        Check(EquipmentDescriptor(seenDescriptor)&&Field<float>(seenDescriptor,4)==230.0f&&Field<unsigned char>(seenDescriptor,10)==2,
              "Wrap maps native 177 right descriptor to persistent 230 while retaining alignment");
        GeometryRow row{};Field<std::uint64_t>(row.data(),48)=7;Field<int>(row.data(),216)=1;
        Check(Rich(ownerA.data(),line,row.data(),center)==richResult&&EquipmentDescriptor(seenDescriptor)&&Field<unsigned char>(seenDescriptor,10)==1,
              "Rich uses center descriptor clone and native result");
        std::array<Byte,32> payload{};Field<std::uint64_t>(payload.data(),24)=7;
        Check(RichWrap(ownerA.data(),&line,payload.data(),right)==richResult&&EquipmentDescriptor(seenDescriptor),
              "RichWrap uses the same persistent right descriptor clone");
        context.title=true;
        Check(TitleWrap(ownerA.data(),&line,L"title",left,135.0f,0xff13579b)==0x98765432&&seenWidth==184.0f&&
              EquipmentDescriptor(seenDescriptor),"title wrapper uses the 90 native measured width after its 35-pixel icon reservation");
        context.title=false;
        const auto beforeForeign=context;recordRows=false;
        Plain(ownerB.data(),line,L"foreign",left,0xff13579b,5,48);
        Check(seenDescriptor==left&&seenSpecial==48&&seenColor==0xff13579b,"foreign owner keeps native descriptor and text parameters");
        RestoredEquipment(beforeForeign);
        Wrap(ownerB.data(),&line,L"foreign",right,0xff13579b);
        Check(seenDescriptor==right,"foreign Wrap must retain native descriptor pointer");RestoredEquipment(beforeForeign);
        Check(Rich(ownerB.data(),line,row.data(),center)==richResult&&seenDescriptor==center,
              "foreign Rich must retain native descriptor pointer and return");RestoredEquipment(beforeForeign);
        Check(RichWrap(ownerB.data(),&line,payload.data(),right)==richResult&&seenDescriptor==right,
              "foreign RichWrap must retain native descriptor pointer and return");RestoredEquipment(beforeForeign);
        Check(TitleWrap(ownerB.data(),&line,L"foreign",left,135.0f,0xff13579b)==0x98765432&&seenDescriptor==left&&seenWidth==135.0f,
              "foreign TitleWrap must retain native descriptor and measured title width");RestoredEquipment(beforeForeign);
        const auto clone=cached;
        Field<float>(left,4)=168.0f;
        Plain(ownerA.data(),line,L"special",left,0xff13579b,5,48);
        Check(seenDescriptor==left&&Field<float>(seenDescriptor,4)==168.0f,"native special 168 descriptor is preserved");
        Wrap(ownerA.data(),&line,L"special",left,0xff13579b);Check(seenDescriptor==left,"special Wrap descriptor is preserved");
        Rich(ownerA.data(),line,row.data(),left);Check(seenDescriptor==left,"special Rich descriptor is preserved");
        RichWrap(ownerA.data(),&line,payload.data(),left);Check(seenDescriptor==left,"special RichWrap descriptor is preserved");
        context.title=true;TitleWrap(ownerA.data(),&line,L"special",left,123.0f,0xff13579b);
        Check(seenDescriptor==left&&seenWidth==123.0f,"special measured title descriptor/width are preserved");context.title=false;
        Check(cached==clone&&Field<float>(Field<void*>(cached.data(),8),4)==230.0f,
              "special producer does not replace or invalidate a previously cached descriptor pointer");
        Field<float>(left,4)=180.0f;
        std::array<Byte,120> unknownDescriptor{};Field<float>(unknownDescriptor.data(),4)=180.0f;
        Plain(ownerA.data(),line,L"unknown descriptor",unknownDescriptor.data(),0xff13579b,0,0);
        Check(seenDescriptor==unknownDescriptor.data()&&Field<float>(seenDescriptor,4)==180.0f,
              "unrecognized descriptor with ordinary width is not assumed to be an equipment global");
        for(std::size_t i=0;i<3;++i) {
            auto* desc=allocation+DescriptorRvas[i];
            Check(std::memcmp(desc,nativeDescriptors[i].data(),120)==0,"native shared descriptor bytes were modified");
            auto expected=nativeDescriptors[i];Field<float>(expected.data(),4)=230.0f;
            Check(std::memcmp(equipmentDescriptors[i].data(),expected.data(),120)==0,"descriptor clone changed fields beyond scalar width");
        }
        Check(nativeFont==originalFont,"descriptor adaptation mutated native font object");
    }
    Check(!Active()&&EquipmentDescriptor(Field<void*>(cached.data(),8))&&Field<float>(Field<void*>(cached.data(),8),4)==230.0f,
          "cached row descriptor remains valid after full equipment context lifetime");
    std::array<GeometryRow,6> paged{};
    const int positions[]{0,0,40,41,41,82};
    for(std::size_t i=0;i<6;++i) {
        paged[i]=cached;Field<int>(paged[i].data(),0)=positions[i];Field<unsigned char>(paged[i].data(),128)=9;
    }
    GeometryVector taggedRows{};SetGeometryVector(taggedRows.data(),paged.front().data(),6,248);
    GeometryRow ordinaryRow{};Field<void*>(ordinaryRow.data(),8)=allocation+DescriptorRvas[0];Field<unsigned char>(ordinaryRow.data(),128)=9;
    GeometryVector ordinaryRows{};SetGeometryVector(ordinaryRows.data(),ordinaryRow.data(),1,248);
    std::array<Byte,112> metadata{};pageRows=GeometryPageRows;pageRowsCalls=0;
    const auto paginated=PageRows(taggedRows.data(),metadata.data());
    Check(pageRowsCalls==1&&geometryRowsArgument==taggedRows.data()&&geometryMetadataArgument==metadata.data()&&
          paginated.m128_u32[0]==0x12345678&&paginated.m128_u32[1]==0x23456789&&
          paginated.m128_u32[2]==0x3456789a&&paginated.m128_u32[3]==0x456789ab,"PageRows preserves native arguments and complete SIMD return");
    PageRows(ordinaryRows.data(),metadata.data());
    Check(Field<unsigned char>(ordinaryRow.data(),128)==9&&pageRowsCalls==2,"ordinary native page row flags remain unchanged");
    geometryPages={};
    for(std::size_t i=0;i<4;++i) {
        auto* page=geometryPages[i].data();const bool tagged=i==0||i==2;
        SetGeometryVector(page+16,tagged?paged.front().data():ordinaryRow.data(),tagged?6:1,248);
        Field<float>(page,8)=i==2?0.5f:1.0f;Field<unsigned>(page,160)=0x12340000+static_cast<unsigned>(i);
    }
    SetGeometryVector(geometryPageVector.data(),geometryPages.front().data(),4,168);
    pages=GeometryPages;pageVector=GeometryPageVector;
    Check(!Pages()&&pageSequence==2,"Pages preserves native false result while applying tagged page spacing");
    const float offsets[]{0,248,442,570};
    for(std::size_t i=0;i<4;++i)Check(Field<float>(geometryPages[i].data(),0)==offsets[i]&&
        Field<unsigned>(geometryPages[i].data(),160)==0x12340000+i,"mixed native pages lose scale-derived cumulative offset or opaque field");
    Check(Field<float>(geometryPages[1].data(),0)-Field<float>(geometryPages[0].data(),0)==240.0f+8.0f&&
          Field<float>(geometryPages[3].data(),0)-Field<float>(geometryPages[2].data(),0)==120.0f+8.0f,
          "native object-group gap8 remains after equipment width/scale advance");
    taggedFramePage=geometryPages[0].data();companionFramePage=geometryPages[1].data();
    frame=GeometryFrame;frameSize=GeometrySize;sizingEquipment=false;
    Check(Frame(taggedFramePage)==0x8877665544332211ULL&&!sizingEquipment,"Frame forwards RAX and restores outer inactive geometry scope");
    sizingEquipment=true;Check(Frame(companionFramePage)==0x8877665544332211ULL&&sizingEquipment,
          "ordinary Frame restores preexisting equipment geometry scope");sizingEquipment=false;
    draw=GeometryDraw;
    Check(Draw(ownerA.data(),0,taggedRows.data())==0xfedcba9876543210ULL&&drawOwner==ownerA.data()&&
          drawRows==taggedRows.data()&&drawOffset==-2,"tagged main Draw adjusts inset and retains owner/rows/RAX");
    Check(Draw(ownerB.data(),180,taggedRows.data())==0xfedcba9876543210ULL&&drawOffset==228,
          "tagged comparison Draw follows widened descriptor and source90 inset");
    Draw(ownerB.data(),180,ordinaryRows.data());Check(drawOffset==180,"ordinary Draw preserves native comparison offset");
    GeometryRow rightAlignmentRow{};Field<int>(rightAlignmentRow.data(),0)=3;
    Field<void*>(rightAlignmentRow.data(),8)=equipmentDescriptors[1].data();
    Field<float>(rightAlignmentRow.data(),224)=35.0f;
    Field<unsigned char>(rightAlignmentRow.data(),128)=9;
    GeometryVector rightAlignmentRows{};SetGeometryVector(rightAlignmentRows.data(),rightAlignmentRow.data(),1,248);
    alignText=AlignmentOracle;managedAlignText=AlignmentManagedOracle;draw=AlignmentProbeDraw;
    Check(Draw(ownerA.data(),0,rightAlignmentRows.data())==0x1122334455667788ULL,
          "tagged Draw preserves the native alignment callback return while its right descriptor is scoped");
    Check(Field<float>(equipmentDescriptors[1].data(),4)==230.0f&&Field<float>(equipmentDescriptors[1].data(),116)==1.0f,
          "right descriptor width and scale are restored after the Draw consumer returns");
    alignmentWidthSeen=0;const auto outsideAlignment=AlignText(equipmentDescriptors[1].data(),L"outside Draw");
    Check(alignmentWidthSeen==230.0f&&outsideAlignment==230.25f&&Field<float>(equipmentDescriptors[1].data(),4)==230.0f,
          "alignment outside tagged Draw keeps the original descriptor width");
    const auto outsideManaged=ManagedAlignText(reinterpret_cast<void*>(0x234),equipmentDescriptors[1].data(),L"outside Draw");
    Check(managedAlignmentWidthSeen==230.0f&&outsideManaged==230.5f&&Field<float>(equipmentDescriptors[1].data(),4)==230.0f,
          "managed alignment outside tagged Draw keeps the original descriptor width");
    Check(nativeFont==originalFont,"cache/frame/page/draw chain changed native font");
    {
        const auto savedDescriptors=equipmentDescriptors;
        ContextScope scope(ownerA.data());Reset(ownerA.data(),nullptr);
        auto* nativeLeft=reinterpret_cast<void*>(image+DescriptorRvas[0]);
        const auto sourceFont=Field<void*>(nativeLeft,16);
        auto* adapted=Descriptor(ownerA.data(),nativeLeft);
        Check(Field<void*>(adapted,16)==sourceFont&&Field<void*>(nativeLeft,16)==sourceFont,
              "ordinary cached font retains the native producer font and leaves the shared descriptor unchanged");
        context.nativePanel=true;
        Check(Field<void*>(Descriptor(ownerA.data(),nativeLeft),16)==sourceFont,
              "dedicated panel retains its own native font");
        equipmentDescriptors=savedDescriptors;
    }
    image=0;Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"geometry synthetic image release failed");
}
std::array<GeometryPage,11> stackedNativePages,stackedOutputPages;
GeometryVector stackedOutputVector;
void* stackedVectorResult;
void* seenTree;
bool stackedNativeResult;
int stackedProducerCalls,treeProducerCalls,stackedVectorPhase;
void ProduceStackedNativePages() {
    stackedOutputPages=stackedNativePages;stackedVectorPhase=1;
}
bool __fastcall StackedNativeOracle() {
    ++stackedProducerCalls;ProduceStackedNativePages();return stackedNativeResult;
}
bool __fastcall TreeNativeOracle(void* tree) {
    ++treeProducerCalls;seenTree=tree;ProduceStackedNativePages();return stackedNativeResult;
}
void* __fastcall StackedVectorOracle() {
    Check(stackedVectorPhase==1,"stacked/tree native producer must finish before the page vector is read");
    stackedVectorPhase=2;return stackedVectorResult;
}
void CheckStackedOutput() {
    const float expectedX[]{0,0,245,245,245,245,733,733,935,935,1303};
    for(std::size_t i=0;i<stackedOutputPages.size();++i) {
        auto expected=stackedNativePages[i];Field<float>(expected.data(),0)=expectedX[i];
        Check(stackedOutputPages[i]==expected,"stacked geometry must alter only X, once per column using maximum tagged scale");
    }
    Check(Field<float>(stackedOutputPages[2].data(),0)==Field<float>(stackedOutputPages[5].data(),0),
          "vertical pages in one column must not accumulate individual equipment advances");
    Check(Field<float>(stackedOutputPages[6].data(),0)-Field<float>(stackedOutputPages[2].data(),0)==240.0f*2.0f+8.0f,
          "mixed column uses maximum tagged scale2, ignoring larger ordinary scales and retaining native gap8");
    Check(Field<float>(stackedOutputPages[8].data(),0)-Field<float>(stackedOutputPages[6].data(),0)==194.0f+8.0f,
          "ordinary-only column contributes no equipment width advance");
    Check(Field<float>(stackedOutputPages[10].data(),0)-Field<float>(stackedOutputPages[8].data(),0)==240.0f*1.5f+8.0f,
          "next tagged column retains scale1.5 and native gap8");
    Check(Field<float>(stackedOutputPages[2].data(),0)-Field<float>(stackedOutputPages[0].data(),0)==194.0f+8.0f+43.0f,
          "native extra X term43 is retained without deriving columns by X division");
}
void StackedAndTreeGeometryCases() {
    GeometryRow tagged{},untagged{};
    Field<void*>(tagged.data(),8)=equipmentDescriptors[0].data();
    std::array<Byte,120> ordinaryDescriptor{};Field<void*>(untagged.data(),8)=ordinaryDescriptor.data();
    const int origin[]{10,13,20,35,50,2,3,99,5,6,12};
    const int stackLine[]{0,7,0,10,20,30,0,40,0,4,0};
    const float pitch[]{13,13,13,13,13,0.5f,13,13,13,13,13};
    const float scale[]{20,20,7,0.5f,2,9,3,3,1.5f,0.25f,1};
    const float nativeX[]{0,0,245,245,245,245,641,641,843,843,1142};
    for(std::size_t i=0;i<stackedNativePages.size();++i) {
        auto* page=stackedNativePages[i].data();const bool equipment=i==3||i==4||i==8||i==9;
        SetGeometryVector(page+16,equipment?tagged.data():untagged.data(),1,248);
        Field<float>(page,0)=nativeX[i];
        Field<float>(page,4)=static_cast<float>(stackLine[i]-origin[i])*pitch[i];
        Field<float>(page,8)=scale[i];Field<int>(page,112)=origin[i];Field<float>(page,148)=pitch[i];
        Field<unsigned>(page,160)=0xbeef0000+static_cast<unsigned>(i);
        Check(StartsStackedColumn(page)==(stackLine[i]==0),
              "column start comes from Y=(stack-origin)*pitch and copied origin112/pitch148, not Y==0 or X");
    }
    GeometryPage invalid=stackedNativePages[0];
    Field<float>(invalid.data(),4)=0;
    Check(!StartsStackedColumn(invalid.data()),"zero Y with nonzero native origin is not a column start");
    Field<float>(invalid.data(),4)=std::numeric_limits<float>::infinity();
    Check(!StartsStackedColumn(invalid.data()),"infinite Y must not classify as a column start");
    invalid=stackedNativePages[0];Field<float>(invalid.data(),148)=std::numeric_limits<float>::quiet_NaN();
    Check(!StartsStackedColumn(invalid.data()),"nonfinite copied pitch must not classify as a column start");
    SetGeometryVector(stackedOutputVector.data(),stackedOutputPages.front().data(),stackedOutputPages.size(),168);
    stackedVectorResult=stackedOutputVector.data();pageVector=StackedVectorOracle;
    stackedPages=StackedNativeOracle;treePages=TreeNativeOracle;stackedProducerCalls=0;treeProducerCalls=0;
    const auto vectorBefore=stackedOutputVector;
    stackedNativeResult=false;
    Check(!StackedPages()&&stackedProducerCalls==1&&stackedVectorPhase==2,"StackedPages forwards native false BOOL and calls original producer once");
    CheckStackedOutput();Check(stackedOutputVector==vectorBefore,"stacked adaptation must not rewrite native vector ownership headers");
    std::array<Byte,32> tree{};stackedNativeResult=true;
    Check(TreePages(tree.data())&&treeProducerCalls==1&&seenTree==tree.data()&&stackedVectorPhase==2,
          "TreePages preserves original tree pointer and true BOOL return");CheckStackedOutput();
    stackedNativeResult=true;Check(StackedPages()&&stackedProducerCalls==2,"StackedPages also preserves native true BOOL");CheckStackedOutput();
    stackedNativeResult=false;Check(!TreePages(tree.data())&&treeProducerCalls==2&&seenTree==tree.data(),
          "TreePages also preserves native false BOOL and exact tree identity");CheckStackedOutput();
    for(int mode=0;mode<6;++mode) {
        stackedOutputVector={};stackedVectorResult=stackedOutputVector.data();
        auto* first=stackedOutputPages.front().data();
        if(mode==0)stackedVectorResult=nullptr;
        else if(mode==2)SetGeometryVector(stackedOutputVector.data(),first,0,168);
        else if(mode>=3) {
            Field<Byte*>(stackedOutputVector.data(),0)=first;
            Field<Byte*>(stackedOutputVector.data(),8)=mode==3?first+1:reinterpret_cast<Byte*>(
                reinterpret_cast<std::uintptr_t>(first)+(mode==4?-std::intptr_t{1}:std::intptr_t{168*8193}));
        }
        const auto invalidVector=stackedOutputVector;
        stackedNativeResult=(mode%2)==0;
        Check(StackedPages()==stackedNativeResult&&stackedOutputPages==stackedNativePages&&stackedOutputVector==invalidVector,
              "null/empty/backwards/partial/oversized stacked vector must not write any pages or headers");
        Check(TreePages(tree.data())==stackedNativeResult&&seenTree==tree.data()&&
              stackedOutputPages==stackedNativePages&&stackedOutputVector==invalidVector,
              "invalid tree page vector must preserve full native output, pointer and BOOL");
    }
}
int totalWidthCalls,totalVectorCalls,totalWidthPhase;
__m128 NativeTotalWidthValue() {
    __m128 value{};value.m128_f32[0]=1187.25f;
    value.m128_u32[1]=0x7fc12345;value.m128_u32[2]=0x89abcdef;value.m128_u32[3]=0xfedcba98;
    return value;
}
__m128 __fastcall TotalWidthOracle() { ++totalWidthCalls;totalWidthPhase=3;return NativeTotalWidthValue(); }
void* __fastcall TotalVectorOracle() {
    ++totalVectorCalls;
    if(stackedVectorPhase==1) { stackedVectorPhase=2;totalWidthPhase=2; }
    else { Check(totalWidthPhase==3,"total-width wrapper must call original native width before validating the page tuple");totalWidthPhase=4; }
    return stackedVectorResult;
}
void CheckTotalWidth(__m128 result,float extra) {
    const auto original=NativeTotalWidthValue();
    Check(result.m128_f32[0]==original.m128_f32[0]+extra,"total width low float lane must include full expansion including the final column");
    Check(result.m128_u32[1]==original.m128_u32[1]&&result.m128_u32[2]==original.m128_u32[2]&&
          result.m128_u32[3]==original.m128_u32[3],"native total-width high96bits including NaN payload must remain bit exact");
}
bool GeometryConsumed() { return !pageGeometry.vector&&!pageGeometry.first&&!pageGeometry.last&&pageGeometry.extra==0; }
void TotalWidthControlFlowCases() {
    GeometryRow tagged{},untagged{};std::array<Byte,120> ordinaryDescriptor{};
    Field<void*>(tagged.data(),8)=equipmentDescriptors[0].data();Field<void*>(untagged.data(),8)=ordinaryDescriptor.data();
    const float scales[]{10,0.5f,2,10,1,3};const float nativeX[]{0,0,105,105,501,501};
    for(std::size_t i=0;i<6;++i) {
        auto* page=stackedNativePages[i].data();const bool equipment=i==1||i==2||i==4||i==5;
        SetGeometryVector(page+16,equipment?tagged.data():untagged.data(),1,248);
        Field<float>(page,0)=nativeX[i];Field<float>(page,8)=scales[i];
        Field<int>(page,112)=3+static_cast<int>(i);Field<float>(page,148)=13.0f;
        const int stack=i%2==0?0:4;
        Field<float>(page,4)=static_cast<float>(stack-Field<int>(page,112))*13.0f;
    }
    const auto resetVector=[&] {
        SetGeometryVector(stackedOutputVector.data(),stackedOutputPages.front().data(),6,168);
        stackedVectorResult=stackedOutputVector.data();
    };
    const auto build=[&](bool stacked) {
        resetVector();stackedNativeResult=true;
        Check(stacked?StackedPages():Pages(),"geometry-producing wrapper preserves native true result");
        Check(pageGeometry.vector==stackedOutputVector.data()&&pageGeometry.first==stackedOutputPages.front().data()&&
              pageGeometry.last==stackedOutputPages.front().data()+168*6&&pageGeometry.extra==(stacked?253.0f:299.0f),
              "pending total width records exact vector tuple and true per-page/per-column sum");
    };
    pages=StackedNativeOracle;stackedPages=StackedNativeOracle;treePages=TreeNativeOracle;
    pageVector=TotalVectorOracle;totalWidth=TotalWidthOracle;totalWidthCalls=0;totalVectorCalls=0;
    const auto caller=image+0x68b72b7;
    build(false);
    Check(Field<float>(stackedOutputPages[5].data(),0)==501.0f+161.0f&&pageGeometry.extra==299.0f,
          "ordinary final page contributes extra138 to total width beyond its own preceding X displacement");
    auto result=TotalWidthFrom(caller);CheckTotalWidth(result,299);
    Check(GeometryConsumed(),"exact total-width consumer clears all tuple state");
    const auto vectorCalls=totalVectorCalls;
    CheckTotalWidth(TotalWidthFrom(caller),0);
    Check(totalVectorCalls==vectorCalls,"total width is consumed once without re-reading the native vector");
    build(true);
    Check(Field<float>(stackedOutputPages[5].data(),0)==501.0f+115.0f&&pageGeometry.extra==253.0f,
          "stacked final column contributes max-scale extra138 independently of preceding pageX delta115");
    CheckTotalWidth(TotalWidthFrom(caller+1),0);
    Check(pageGeometry.extra==253.0f,"neighboring non-callsite must not consume pending total width");
    CheckTotalWidth(TotalWidth(),0);
    Check(pageGeometry.extra==253.0f,"actual wrapper with unverified fixture returnsite must not consume pending geometry");
    CheckTotalWidth(TotalWidthFrom(caller),253);Check(GeometryConsumed(),"verified stacked width is consumed once");
    for(int tuplePart=0;tuplePart<3;++tuplePart) {
        build(true);auto foreignVector=stackedOutputVector;
        if(tuplePart==0)stackedVectorResult=foreignVector.data(); // same row interval, different vector identity
        else if(tuplePart==1)Field<Byte*>(stackedOutputVector.data(),0)+=168;
        else Field<Byte*>(stackedOutputVector.data(),8)-=168;
        const auto vectorBefore=stackedOutputVector;
        CheckTotalWidth(TotalWidthFrom(caller),0);
        Check(GeometryConsumed()&&stackedOutputVector==vectorBefore,
              "foreign vector identity/first/last mismatch preserves native width, consumes stale state and never rewrites headers");
    }
    std::array<Byte,32> tree{};resetVector();stackedNativeResult=false;
    Check(!TreePages(tree.data())&&seenTree==tree.data()&&pageGeometry.extra==253.0f,
          "tree producer publishes same stacked width sum while preserving false return and exact tree");
    CheckTotalWidth(TotalWidthFrom(caller),253);
    for(int mode=0;mode<6;++mode) {
        build(true); // seed a valid unconsumed pass before each malformed native output
        stackedOutputVector={};stackedVectorResult=stackedOutputVector.data();auto* first=stackedOutputPages.front().data();
        if(mode==0)stackedVectorResult=nullptr;
        else if(mode==2)SetGeometryVector(stackedOutputVector.data(),first,0,168);
        else if(mode>=3) {
            Field<Byte*>(stackedOutputVector.data(),0)=first;
            Field<Byte*>(stackedOutputVector.data(),8)=mode==3?first+1:reinterpret_cast<Byte*>(
                reinterpret_cast<std::uintptr_t>(first)+(mode==4?-std::intptr_t{1}:std::intptr_t{168*8193}));
        }
        const auto vectorBefore=stackedOutputVector;
        if(mode%2)TreePages(tree.data());else StackedPages();
        const bool cleared=GeometryConsumed()||(mode==2&&pageGeometry.extra==0&&pageGeometry.vector==stackedOutputVector.data()&&
            pageGeometry.first==first&&pageGeometry.last==first); // valid empty interval has no expansion
        Check(cleared&&stackedOutputPages==stackedNativePages&&stackedOutputVector==vectorBefore,
              "invalid/empty native page pass must clear previous pending expansion before returning unchanged");
        CheckTotalWidth(TotalWidthFrom(caller),0);
    }
    for(std::size_t i=0;i<6;++i)SetGeometryVector(stackedNativePages[i].data()+16,untagged.data(),1,248);
    resetVector();Pages();
    Check(pageGeometry.extra==0,"ordinary-only pages publish no equipment total-width expansion");
    CheckTotalWidth(TotalWidthFrom(caller),0);Check(GeometryConsumed(),"zero-extra pass consumes its tuple without changing native width");
    Check(totalWidthCalls==16,"native total-width provider must be called exactly once on each of the16 tested width queries");
}
int modernQualityCalls,typeFallbackCalls;
bool modernQualityEmits;
std::array<Byte,120> qualityUnknownDescriptor;
std::uintptr_t __fastcall ModernQualityOracle(void* owner,int* line) {
    ++modernQualityCalls;
    Check(Active(owner)&&context.section==Section::Quality,"full modern quality original executes under Quality scope");
    if(modernQualityEmits) {
        Plain(owner,*line,L"quality",reinterpret_cast<void*>(image+DescriptorRvas[0]),tooltip90::White,0,0);
        Plain(owner,*line+1,L"native-gated rarity",reinterpret_cast<void*>(image+DescriptorRvas[1]),tooltip90::White,0,0);
        GeometryRow row{};Field<std::uint64_t>(row.data(),48)=7;Field<int>(row.data(),216)=1;
        Rich(owner,*line+1,row.data(),equipmentDescriptors[1].data());
        Plain(owner,*line+2,L"unknown right-aligned quality",qualityUnknownDescriptor.data(),tooltip90::White,0,0);
        *line+=3;
    }
    return 0xfedc123456789abcULL;
}
Byte* __fastcall QualificationRecord(void* equipment) { return Field<Byte*>(equipment,8); }
std::uintptr_t __fastcall ModernTypeFallback(void* owner,int* line) {
    ++typeFallbackCalls;
    Check(Active(owner)&&context.section==Section::Type,"modern type fallback keeps its real producer semantic scope");
    seenOwner=owner;seenLinePointer=line;
    return 0xabcdef1234567890ULL;
}
template<Section role> std::uintptr_t __fastcall AddedProducerOracle(void* owner,int* line) {
    Check(Active(owner)&&context.section==role,"new native producer enters its exact section scope");
    auto* descriptor=reinterpret_cast<void*>(image+DescriptorRvas[role==Section::HeaderNotice?2:1]);
    Plain(owner,*line,L"native extra producer",descriptor,tooltip90::White,0,0);
    if constexpr(role==Section::Job) {
        GetText(1053);Plain(owner,*line+1,L"native mastery",descriptor,tooltip90::White,0,0);
    }
    ++*line;return 0x123456789abcdef0ULL;
}
void* headerNoticeExpectedOwner;
int* headerNoticeExpectedLine;
int headerNoticeCalls;
bool headerNoticeActiveExpected,headerNoticeEmit;
unsigned char headerNoticeNativeReturn;
std::uintptr_t headerNoticePipelineResult;
unsigned char __fastcall HeaderNoticeProducerOracle(void* owner,int* line) {
    ++headerNoticeCalls;
    Check(owner==headerNoticeExpectedOwner&&line==headerNoticeExpectedLine,
          "D590 caption callback receives the original owner and cursor exactly once");
    if(headerNoticeActiveExpected) {
        Check(Active(owner)&&context.section==Section::HeaderNotice&&context.capture&&
              context.capture->stage==tooltip90::Stage::Native&&context.capture->cursorOwned&&
              context.capture->producer==0x30cb370,
              "CB370 executes under the active HeaderNotice producer capture");
    } else {
        Check(!Active(owner)&&!context.capture&&context.events.empty(),
              "foreign CB370 is forwarded with equipment capture suspended");
    }
    const int oldLine=*line;
    ++*line;
    if(headerNoticeEmit) {
        const auto* caption=GetText(100086283);
        Plain(owner,oldLine,caption,reinterpret_cast<void*>(image+DescriptorRvas[2]),tooltip90::White,0,0);
    }
    return headerNoticeNativeReturn;
}
char __fastcall HeaderNoticePipelineOracle(void* owner,int* external) {
    Check(Active(owner)&&context.capture&&context.capture->producer==0x30cc4d0&&
          !context.capture->cursorOwned&&context.section==Section::Other,
          "CC4D0 remains the unowned parent while it invokes D590's caption callback");
    auto* const parent=context.capture;
    int local=30;
    headerNoticeExpectedOwner=owner;headerNoticeExpectedLine=&local;headerNoticeActiveExpected=true;
    headerNoticeEmit=false;headerNoticeNativeReturn=0x7f;
    Check(Produce<28>(owner,&local)==0x7f&&local==31&&context.capture==parent&&
          context.capture->producer==0x30cc4d0&&context.section==Section::Other,
          "CB370 return resumes its CC4D0 parent at the callback cursor before separator work");
    ++local; // CC4D0 owns the post-callback separator increment.
    *external=local;
    return static_cast<char>(headerNoticePipelineResult);
}
void HeaderNoticeCallbackCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)&&
          VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "D590 caption fixture commits the native descriptor and theme-global pages");
    const auto savedImage=image;const auto savedProducer=producers[28];
    const auto savedPlain=plain;const auto savedText=getText;const auto savedPipeline=pipeline;
    const auto savedRecordRows=recordRows;
    const auto savedDescriptors=equipmentDescriptors;
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<DescriptorRvas.size();++i) {
        auto* desc=allocation+DescriptorRvas[i];std::memset(desc,0,120);
        Field<float>(desc,4)=180.0f;Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;
    }
    Control control{},foreignControl{},nestedControl{};
    auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,true),nested=MakeWindow(nestedControl,true);
    std::array<GeometryRow,8> rows{},nestedRows{};
    producers[28]=reinterpret_cast<ProduceFn>(HeaderNoticeProducerOracle);
    plain=FakePlain;getText=FakeText;recordRows=true;headerNoticeCalls=0;
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        context.section=Section::Effects;context.stringId=30231;context.baseCandidate=true;
        int line=7;headerNoticeExpectedOwner=owner.data();headerNoticeExpectedLine=&line;
        headerNoticeActiveExpected=true;headerNoticeEmit=true;headerNoticeNativeReturn=0xa5;
        Check(Produce<28>(owner.data(),&line)==0xa5&&line==8&&headerNoticeCalls==1,
              "active CB370 preserves its unsigned AL return and advances the native cursor once");
        Check(RowCount(owner.data())==1&&context.sections==std::vector<Section>{Section::HeaderNotice}&&
              Field<int>(rows[0].data(),0)==7&&std::wcscmp(Field<const wchar_t*>(rows[0].data(),24),L"native label")==0&&
              Field<void*>(rows[0].data(),8)==equipmentDescriptors[2].data()&&
              Field<float>(equipmentDescriptors[2].data(),4)==230.0f&&
              Field<unsigned char>(equipmentDescriptors[2].data(),10)==1,
              "caption text is emitted on the old line as HeaderNotice with the persistent centered descriptor");
        Check(context.events.size()==1&&!context.capture&&context.events[0].stage==tooltip90::Stage::Native&&
              context.events[0].producer==0x30cb370&&context.events[0].cursorOwned&&
              context.events[0].nativeStart==7&&context.events[0].nativeEnd==8&&
              context.events[0].rowBegin==0&&context.events[0].rowEnd==1&&
              context.section==Section::Effects&&context.stringId==30231&&context.baseCandidate,
              "CB370 owns exactly its one-row native interval and restores the enclosing semantic inputs");

        line=12;headerNoticeExpectedLine=&line;headerNoticeEmit=false;headerNoticeNativeReturn=0;
        const auto beforeEmptyRows=RowCount(owner.data());
        Check(Produce<28>(owner.data(),&line)==0&&line==13&&headerNoticeCalls==2&&
              RowCount(owner.data())==beforeEmptyRows&&context.events.size()==2&&
              context.events.back().stage==tooltip90::Stage::Native&&
              context.events.back().producer==0x30cb370&&context.events.back().cursorOwned&&
              context.events.back().nativeStart==12&&context.events.back().nativeEnd==13&&
              context.events.back().rowBegin==beforeEmptyRows&&context.events.back().rowEnd==beforeEmptyRows,
              "empty CB370 still returns native AL and advances its owned cursor once without inventing a row");

        const auto beforeForeign=context;int foreignLine=22;
        headerNoticeExpectedOwner=foreign.data();headerNoticeExpectedLine=&foreignLine;
        headerNoticeActiveExpected=false;headerNoticeEmit=false;headerNoticeNativeReturn=0x5a;
        Check(Produce<28>(foreign.data(),&foreignLine)==0x5a&&foreignLine==23&&headerNoticeCalls==3,
              "foreign CB370 preserves its native AL byte and cursor behavior without capture");
        RestoredEquipment(beforeForeign);
    }
    {
        ContextScope scope(nested.data());reset=FakeReset;Reset(nested.data(),nullptr);
        SetGeometryVector(nested.data()+1632,nestedRows.front().data(),0,248);
        Field<Byte*>(nested.data(),1648)=nestedRows.front().data()+sizeof(nestedRows);
        pipeline=HeaderNoticePipelineOracle;
        headerNoticePipelineResult=0x39;int external=0;
        headerNoticeCalls=0;
        Check(Pipeline(nested.data(),&external)==0x39&&external==32&&headerNoticeCalls==1&&
              RowCount(nested.data())==0&&!context.capture,
              "nested CC4D0 preserves the callback AL/cursor, then owns its separate separator increment");
        Check(context.events.size()==3&&context.events[0].producer==0x30cc4d0&&
              !context.events[0].cursorOwned&&context.events[0].nativeStart==0&&context.events[0].nativeEnd==0&&
              context.events[1].producer==0x30cb370&&context.events[1].cursorOwned&&
              context.events[1].nativeStart==30&&context.events[1].nativeEnd==31&&
              context.events[1].enclosingProducer==0x30cc4d0&&
              context.events[1].rowBegin==0&&context.events[1].rowEnd==0&&
              context.events[2].producer==0x30cc4d0&&!context.events[2].cursorOwned&&
              context.events[2].nativeStart==0&&context.events[2].nativeEnd==32&&
              context.events[0].captureGroup!=0&&context.events[2].captureGroup==context.events[0].captureGroup&&
              context.events[1].captureGroup!=context.events[0].captureGroup,
              "CB370 capture suspends and resumes the actual CC4D0 parent without claiming separator cursor work");
    }
    image=savedImage;producers[28]=savedProducer;plain=savedPlain;getText=savedText;
    pipeline=savedPipeline;recordRows=savedRecordRows;equipmentDescriptors=savedDescriptors;
    headerNoticeExpectedOwner=nullptr;headerNoticeExpectedLine=nullptr;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"D590 caption fixture releases its synthetic image");
}
std::vector<std::uint32_t> enchantObservedColors;
std::vector<float> enchantObservedTitlePixels;
int enchantProducerCalls,nestedB3370Calls;
constexpr std::uintptr_t EnchantmentProducerResult=0x1029384756abcdefULL;
std::uint64_t __fastcall EnchantmentPaletteOracle(int role) {
    if(role==124)return Field<std::uint32_t>((void*)image,0xf1c07c4);
    if(role==4)return Field<std::uint32_t>((void*)image,0xf1c0734);
    if(role==10)return tooltip90::Gray;
    return 0xff123456;
}
std::uint32_t __fastcall EnchantmentResolveOracle(std::uint32_t value,int) { return value; }
void FakeUnhookedB3370(void* owner,int* line) {
    ++nestedB3370Calls;
    Check(Active(owner)&&context.section==Section::Enchantment,
          "unhooked B3370 emission inherits AF130 Enchantment scope through 8662A0");
    Plain(owner,(*line)++,L"nested enchantment requirement",reinterpret_cast<void*>(image+DescriptorRvas[0]),
          static_cast<std::uint32_t>(Palette(4)),0,0);
    enchantObservedColors.push_back(seenColor);
    enchantObservedTitlePixels.push_back(seenTitlePixels);
}
std::uintptr_t __fastcall EnchantmentProducerOracle(void* owner,int* line) {
    ++enchantProducerCalls;
    Check(Active(owner)&&context.section==Section::Enchantment,
          "AF130 producer19 enters its actual Enchantment semantic scope");
    auto* descriptor=reinterpret_cast<void*>(image+DescriptorRvas[0]);
    const auto* caption=GetText(44131);
    const std::wstring heading=std::wstring(L"<")+caption+L">";
    Field<float>(owner,2236)=15.0f;
    Plain(owner,(*line)++,heading.c_str(),descriptor,static_cast<std::uint32_t>(Palette(124)),0,0);
    enchantObservedColors.push_back(seenColor);
    enchantObservedTitlePixels.push_back(seenTitlePixels);
    Plain(owner,(*line)++,L"",descriptor,static_cast<std::uint32_t>(Palette(10)),0,0);
    enchantObservedColors.push_back(seenColor);
    enchantObservedTitlePixels.push_back(seenTitlePixels);
    Plain(owner,(*line)++,L"enchantment body",descriptor,static_cast<std::uint32_t>(Palette(4)),0,0);
    enchantObservedColors.push_back(seenColor);
    enchantObservedTitlePixels.push_back(seenTitlePixels);
    Plain(owner,(*line)++,L"explicit enchantment color",descriptor,Resolve(0xff123456,124),0,0);
    enchantObservedColors.push_back(seenColor);
    enchantObservedTitlePixels.push_back(seenTitlePixels);
    std::array<Byte,248> richRow{};
    std::memcpy(richRow.data()+24,heading.c_str(),(heading.size()+1)*sizeof(wchar_t));
    Field<std::uint64_t>(richRow.data(),40)=heading.size();
    Field<std::uint64_t>(richRow.data(),48)=7;
    Field<std::uint32_t>(richRow.data(),16)=Field<std::uint32_t>((void*)image,0xf1c07c4);
    Field<int>(richRow.data(),216)=1;
    Check(Rich(owner,(*line)++,richRow.data(),descriptor)==richResult&&context.sections.back()==Section::Enchantment,
          "actual Rich emitter preserves AF130 heading role and native color for composition");
    enchantObservedTitlePixels.push_back(seenTitlePixels);
    FakeUnhookedB3370(owner,line);
    Check(Field<float>(owner,2236)==15.0f,"AF130 restores its native 15-pixel owner value after its emitters");
    return EnchantmentProducerResult;
}
void __fastcall AddedJobWrapOracle(void* owner,int* line,const wchar_t* text,void* desc,std::uint32_t color) {
    Check(context.stringId!=1053,"mastery emission must not enter producer18 job conversion");
    Plain(owner,(*line)++,text,desc,color,0,0);
}
void ModernQualityAndQualificationCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"quality synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"quality descriptor/color pages commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<3;++i) {
        auto* desc=allocation+DescriptorRvas[i];Field<float>(desc,4)=180;
        Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;
    }
    qualityUnknownDescriptor={};Field<float>(qualityUnknownDescriptor.data(),4)=180;
    Field<unsigned char>(qualityUnknownDescriptor.data(),10)=2;
    Control controlA{},controlB{};auto ownerA=MakeWindow(controlA,true),ownerB=MakeWindow(controlB,true);
    std::array<GeometryRow,24> rows{};
    std::array<Byte,16> equipment{};std::array<std::uintptr_t,127> vtable{};std::array<Byte,8000> record{};
    vtable[1008/8]=reinterpret_cast<std::uintptr_t>(QualificationRecord);
    Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();Field<Byte*>(equipment.data(),8)=record.data();
    Field<void*>(ownerA.data(),1504)=equipment.data();
    {
        ContextScope scope(ownerA.data());reset=FakeReset;Reset(ownerA.data(),nullptr);
        SetGeometryVector(ownerA.data()+1632,rows.front().data(),0,248);Field<Byte*>(ownerA.data(),1648)=rows.front().data()+sizeof(rows);
        plain=FakePlain;rich=FakeRich;getText=FakeText;append=FakeAppend;recordRows=true;
        Field<std::uint32_t>(allocation,0xf1c07c4)=0xff123abc;
        Field<std::uint32_t>(allocation,0xf1c0734)=0xff456def;
        producers[0]=ModernQualityOracle;modernQualityCalls=0;modernQualityEmits=true;
        int line=18;
        Check(Produce<0>(ownerA.data(),&line)==0xfedc123456789abcULL&&modernQualityCalls==1&&line==21,
              "modern quality wrapper calls complete original producer and preserves full return/line behavior");
        Check(context.sections==std::vector<Section>{Section::Quality,Section::Rarity,Section::Rarity,Section::Quality},
              "native and persistent-clone right descriptors identify Rarity but unknown alignment2 remains Quality");
        Check(EquipmentDescriptor(Field<void*>(rows[0].data(),8))&&EquipmentDescriptor(Field<void*>(rows[1].data(),8)),
              "quality/rareness retain their actual persistent native descriptor clones");
        modernQualityEmits=false;const auto count=RowCount(ownerA.data());
        Check(Produce<0>(ownerA.data(),&line)==0xfedc123456789abcULL&&modernQualityCalls==2&&RowCount(ownerA.data())==count&&line==21,
              "native quality eligibility gates can emit no rows without old helper substitution or fabricated rarity");
        producers[16]=AddedProducerOracle<Section::HeaderNotice>;
        producers[17]=AddedProducerOracle<Section::Restriction>;producers[18]=AddedProducerOracle<Section::Job>;
        Check(Produce<16>(ownerA.data(),&line)==0x123456789abcdef0ULL&&context.sections.back()==Section::HeaderNotice&&
              Field<unsigned char>(Field<void*>(rows[4].data(),8),10)==1,"HeaderNotice original result and native center descriptor retained");
        Check(Produce<17>(ownerA.data(),&line)==0x123456789abcdef0ULL&&context.sections.back()==Section::Restriction,
              "additional restriction producer is retained under its correct role");
        const auto savedWrap=wrap;wrap=AddedJobWrapOracle;
        Check(Produce<18>(ownerA.data(),&line)==0x123456789abcdef0ULL&&context.sections[6]==Section::Job&&context.sections[7]==Section::Mastery,
              "additional Job producer and emitted1053 mastery preserve their actual classification");
        Check(context.eventIds.size()==8&&context.eventIds[4]!=0&&context.eventIds[5]!=context.eventIds[4]&&
              context.eventIds[6]==context.eventIds[7]&&context.eventIds[7]!=context.eventIds[5],
              "real producers own separate captured events while Job and its emitted1053 Mastery share actual ownership");
        wrap=savedWrap;
        const auto savedPalette=palette;const auto savedResolve=resolve;
        palette=EnchantmentPaletteOracle;resolve=EnchantmentResolveOracle;
        producers[19]=EnchantmentProducerOracle;
        enchantObservedColors.clear();enchantObservedTitlePixels.clear();enchantProducerCalls=nestedB3370Calls=0;
        Check(Produce<19>(ownerA.data(),&line)==EnchantmentProducerResult&&enchantProducerCalls==1&&nestedB3370Calls==1,
              "actual ProducerRvas[19] invokes AF130 Enchantment and its nested producer exactly once");
        Check(context.sections.size()==14&&
              std::all_of(context.sections.begin()+8,context.sections.end(),[](Section role){return role==Section::Enchantment;}),
              "AF130 heading, empty separator, body, explicit span and nested output retain Enchantment role");
        Check(enchantObservedColors==std::vector<std::uint32_t>{tooltip90::EnchantGreen,tooltip90::Gray,
              tooltip90::EnchantGreen,0xff123456,tooltip90::EnchantGreen},
              "AF130 native heading/body defaults map green while empty gray and explicit body color remain intact");
        Check(enchantObservedTitlePixels==std::vector<float>{0.0f,15.0f,15.0f,15.0f,0.0f,15.0f},
              "only exact <localized caption> heading consumers clear 15px and restore it; body rows retain it");
        Check(SemanticColor(Field<std::uint32_t>(allocation,0xf1c07c4),Section::Attributes)==
              Field<std::uint32_t>(allocation,0xf1c07c4)&&
              SemanticColor(Field<std::uint32_t>(allocation,0xf1c0734),Section::Effects)==
              Field<std::uint32_t>(allocation,0xf1c0734),
              "AF130-only defaults retain their source colors outside Enchantment");
        palette=savedPalette;resolve=savedResolve;
        producers[2]=ModernTypeFallback;typeFallbackCalls=0;
        for(const std::uint64_t size:{std::uint64_t{256},std::uint64_t{65536},std::uint64_t{1}}) {
            Field<std::uint64_t>(record.data(),1752)=size;Field<void*>(ownerA.data(),1472)=nullptr;
            Check(Produce<2>(ownerA.data(),&line)==0xabcdef1234567890ULL&&seenOwner==ownerA.data()&&seenLinePointer==&line,
                  "nonempty QWORD native qualification container requires complete modern fallback even when low byte is zero");
        }
        Check(typeFallbackCalls==3,"QWORD qualification sizes256/65536/1 each execute original modern fallback once");
        recordRows=false;context.section=Section::Attributes;context.baseCandidate=true;context.stringId=30231;
        const auto before=context;
        producers[16]=ForeignProduce;producers[17]=ForeignProduce;producers[18]=ForeignProduce;
        Check(Produce<16>(ownerB.data(),&line)==0x3344,"foreign HeaderNotice producer preserves original return");RestoredEquipment(before);
        Check(Produce<17>(ownerB.data(),&line)==0x3344,"foreign added restriction producer preserves original return");RestoredEquipment(before);
        Check(Produce<18>(ownerB.data(),&line)==0x3344,"foreign added Job producer preserves original return");RestoredEquipment(before);
    }
    image=0;Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"quality synthetic image release failed");
}

int jobNativeCalls,jobNativeWrapCalls;
std::uint32_t jobNativeColor;
void* jobNativeOwner;
void __fastcall JobWrapOracle(void* owner,int* line,const wchar_t* text,void* desc,std::uint32_t color) {
    ++jobNativeWrapCalls;
    Check(owner==jobNativeOwner&&Active(owner)&&context.section==Section::Job,
          "job wrap receives exact equipment owner and producer role");
    Check(context.jobPlainWrap&&context.emissionDepth==1&&color==jobNativeColor&&text&&*text,
          "job wrap retains native conditional/explicit color and enters one emission scope");
    Check(EquipmentDescriptor(desc)&&Field<unsigned char>(desc,10)==0&&Field<float>(desc,4)==230,
          "long native job sentence uses persistent left descriptor");
    // Native vfunc336's F870 thunk passes special0 for every measured fragment.
    // The still-active producer scope must not wrap these recursive Plain rows.
    for(int i=0;i<3;++i)Plain(owner,(*line)++,i==0?text:L"measured job continuation",desc,color,0,0);
}
std::uintptr_t __fastcall JobProducerOracle(void* owner,int* line) {
    ++jobNativeCalls;
    Plain(owner,*line,L"native long eligibility sentence",reinterpret_cast<void*>(image+DescriptorRvas[0]),
           jobNativeColor,0,0);
    ++*line; // Original Plain producer budgets one line; wrapper must publish real wrap end.
    return 0xfedc9876543210abULL;
}
int legacyAlignWrapCalls;
int* legacyAlignLinePointer;
const wchar_t* legacyAlignText;
void* legacyAlignDescriptor;
std::uint32_t legacyAlignColor;
bool legacyAlignEmitRows;
int legacyTypeProducerCalls,legacyNativeJobProducerCalls;
int legacyAssignmentCalls;
void* legacyAssignmentDestination;
void* legacyAssignmentSource;
void* legacyAssignmentReturn;
Byte legacyAssignmentReturnToken;
void* legacyProducerOwner;
constexpr std::uintptr_t LegacyJobProducerReturn=0x9abcdeff10203040ULL;
unsigned char __fastcall LegacyJobCanUseOracle(void*) { return 0; }
Byte* legacyJobRecord;
Byte* __fastcall LegacyJobRecordOracle(void*) { return legacyJobRecord; }
void* __fastcall LegacyJobAssignmentOracle(void* destination,void* source) {
    ++legacyAssignmentCalls;
    legacyAssignmentDestination=destination;
    legacyAssignmentSource=source;
    legacyAssignmentReturn=&legacyAssignmentReturnToken;
    return legacyAssignmentReturn;
}
std::uintptr_t __fastcall LegacyTypeProducerOracle(void* owner,int* line) {
    ++legacyTypeProducerCalls;
    Check(owner==legacyProducerOwner&&Active(owner)&&context.section==Section::Type&&!context.legacyJobProducer,
          "normal legacy fallback first invokes its native Type producer outside LegacyJobScope");
    Plain(owner,*line,L"legacy native type",reinterpret_cast<void*>(image+DescriptorRvas[0]),0xff385a7c,0,0);
    ++*line;
    return 0x10203040;
}
std::uintptr_t __fastcall LegacyNativeJobProducerOracle(void* owner,int* line) {
    ++legacyNativeJobProducerCalls;
    Check(owner==legacyProducerOwner&&Active(owner)&&context.section==Section::Job&&context.legacyJobProducer,
          "normal Produce2 alternative invokes legacy Job producer inside its scoped marker");
    WrapFrom(owner,line,L"legacy eligibility sentence",reinterpret_cast<void*>(image+DescriptorRvas[1]),
             0xff385a7c,image+0x685889b);
    return LegacyJobProducerReturn;
}
void WriteTailJump(Byte* at,std::uintptr_t target) {
    const Byte opcodes[]{0x48,0xb8,0,0,0,0,0,0,0,0,0xff,0xe0};
    std::memcpy(at,opcodes,sizeof(opcodes));std::memcpy(at+2,&target,sizeof(target));
}
void __fastcall LegacyJobAlignmentWrapOracle(void* owner,int* line,const wchar_t* text,void* desc,std::uint32_t color) {
    ++legacyAlignWrapCalls;
    legacyAlignLinePointer=line;legacyAlignText=text;legacyAlignDescriptor=desc;legacyAlignColor=color;
    if(legacyAlignEmitRows) {
        Check(Active(owner)&&context.legacyJobProducer&&context.section==Section::Job&&context.emissionDepth==1,
              "native Wrap consumer and lower Plain calls remain inside the active scoped legacy Job producer");
        Plain(owner,*line,text,desc,color,0,0);
        Plain(owner,*line+1,L"native measured continuation",desc,color,0,0);
        *line+=2;
    }
}
void LegacyJobAlignmentConsumerCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"legacy Job alignment fixture reserves synthetic image");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0x4cf000,0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0x6857000,0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0x6867000,0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE)!=nullptr,
          "legacy Job alignment fixture commits descriptor/color pages and its three exact native trampolines");
    const auto previousImage=image;image=reinterpret_cast<std::uintptr_t>(allocation);
    const auto descriptorsBefore=equipmentDescriptors;
    auto* nativeRight=allocation+DescriptorRvas[1];
    auto* nativeCenter=allocation+DescriptorRvas[2];
    for(std::size_t i=0;i<DescriptorRvas.size();++i) {
        auto* desc=allocation+DescriptorRvas[i];
        std::memset(desc,0,120);Field<float>(desc,4)=i==1?177.0f:180.0f;
        Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;Field<float>(desc,116)=1.0f;
    }
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,true);
    std::array<GeometryRow,12> rows{},foreignRows{};
    const auto previousWrap=wrap;const auto previousPlain=plain;const auto previousReset=reset;
    const auto previousRecordRows=recordRows;const auto previousEmitRows=legacyAlignEmitRows;
    wrap=LegacyJobAlignmentWrapOracle;plain=FakePlain;recordRows=true;legacyAlignWrapCalls=0;
    SetGeometryVector(foreign.data()+1632,foreignRows.front().data(),0,248);
    Field<Byte*>(foreign.data(),1648)=foreignRows.front().data()+sizeof(foreignRows);
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        auto* localRight=Descriptor(owner.data(),nativeRight);
        Check(localRight==equipmentDescriptors[1].data()&&Field<float>(localRight,4)==230.0f&&
              Field<unsigned char>(localRight,10)==2,"native right descriptor fixture prepares its persistent local clone");
        constexpr auto caller=0x685889b;
        constexpr auto nativeColor=std::uint32_t{0xff385a7c};
        constexpr wchar_t expectedJobText[]=L"legacy eligibility sentence";
        std::array<std::uintptr_t,128> equipmentVtable{};std::array<Byte,16> equipment{};
        std::array<Byte,8000> record{};legacyJobRecord=record.data();legacyProducerOwner=owner.data();
        equipmentVtable[816/8]=reinterpret_cast<std::uintptr_t>(LegacyJobCanUseOracle);
        equipmentVtable[1008/8]=reinterpret_cast<std::uintptr_t>(LegacyJobRecordOracle);
        Field<std::uintptr_t*>(equipment.data(),0)=equipmentVtable.data();
        Field<void*>(owner.data(),1504)=equipment.data();
        WriteTailJump(allocation+0x4cfad0,reinterpret_cast<std::uintptr_t>(LegacyJobAssignmentOracle));
        WriteTailJump(allocation+0x6867ab0,reinterpret_cast<std::uintptr_t>(LegacyTypeProducerOracle));
        WriteTailJump(allocation+0x6857630,reinterpret_cast<std::uintptr_t>(LegacyNativeJobProducerOracle));
        legacyAlignEmitRows=true;
        int line=26;const auto before=RowCount(owner.data());const auto plainBefore=plainCalls;
        legacyTypeProducerCalls=legacyNativeJobProducerCalls=legacyAssignmentCalls=0;
        legacyAssignmentDestination=legacyAssignmentSource=legacyAssignmentReturn=nullptr;
        Check(Produce<2>(owner.data(),&line)==LegacyJobProducerReturn&&line==29&&
              legacyTypeProducerCalls==1&&legacyNativeJobProducerCalls==1,
              "normal Produce2 fallback retains the native legacy return and Type-to-Job cursor flow");
        Check(legacyAssignmentCalls==1&&legacyAssignmentDestination==owner.data()+2048&&
              legacyAssignmentSource==owner.data()+1488&&legacyAssignmentReturn==&legacyAssignmentReturnToken,
              "normal Produce2 performs the native two-pointer smart-owner assignment once and preserves its pointer-return ABI");
        Check(!context.legacyJobProducer&&context.section==Section::Other&&context.events.size()==1&&
              context.events.back().producer==ProducerRvas[2]&&context.events.back().nativeStart==26&&
              context.events.back().nativeEnd==29&&context.events.back().rowBegin==before&&
              context.events.back().rowEnd==before+3,
              "Produce2 restores marker/role and captures exact outer cursor and row ownership");
        Check(legacyAlignWrapCalls==1&&legacyAlignDescriptor==equipmentDescriptors[0].data()&&
              Field<float>(legacyAlignDescriptor,4)==230.0f&&Field<unsigned char>(legacyAlignDescriptor,10)==0,
              "exact legacy Job callsite redirects native Right measurement to persistent Left 230 descriptor");
        Check(legacyAlignLinePointer==&line&&legacyAlignText&&std::wcscmp(legacyAlignText,expectedJobText)==0&&legacyAlignColor==nativeColor&&
              plainCalls==plainBefore+3&&RowCount(owner.data())==before+3,
              "redirect preserves native Wrap pointer/text/color and lower measured Plain fragments append rows");
        Check(context.sections.size()==3&&context.sections[before]==Section::Type&&
              context.sections[before+1]==Section::Job&&context.sections[before+2]==Section::Job&&
              Field<int>(rows[before].data(),0)==26&&Field<int>(rows[before+1].data(),0)==27&&
              Field<int>(rows[before+2].data(),0)==28,
              "actual lower Plain MarkAdded rows retain Type/Job roles and producer-measured native lines");
        legacyAlignEmitRows=false;
        {
            SectionScope job(Section::Job);
            {
                LegacyJobScope legacyJob;
                Check(context.legacyJobProducer,"normal legacy Job producer scope marks only its wrapped consumer interval");
                int localLine=31;
                WrapFrom(owner.data(),&localLine,L"local descriptor",localRight,nativeColor,image+caller);
                Check(legacyAlignWrapCalls==2&&legacyAlignDescriptor==equipmentDescriptors[0].data()&&
                      Field<unsigned char>(legacyAlignDescriptor,10)==0&&localLine==31,
                      "exact legacy Job callsite also maps a local Right descriptor without advancing it itself");
                {
                    LegacyJobScope nested;
                    Check(context.legacyJobProducer,"nested legacy Job scope retains its enclosing producer marker");
                }
                Check(context.legacyJobProducer,"nested legacy Job scope restores the outer marker rather than clearing it");

                // Foreign-owner suspension occurs while the marker is live;
                // complete context restoration must put that marker back.
                const auto beforeForeign=context;
                int foreignLine=38;
                WrapFrom(foreign.data(),&foreignLine,L"foreign legacy",nativeRight,nativeColor,image+caller);
                legacyAlignEmitRows=false;
                Check(legacyAlignWrapCalls==3&&legacyAlignDescriptor==nativeRight&&foreignLine==38,
                      "foreign owner at the matching callsite keeps its native Right descriptor");
                RestoredEquipment(beforeForeign);
            }
            Check(!context.legacyJobProducer,"outer legacy Job producer scope restores the prior inactive marker");
        }

        legacyAlignEmitRows=false;
        const auto checkNativeRight=[&](bool markLegacy,Section role,std::uintptr_t callsite,const char* label) {
            int line=44;const auto before=legacyAlignWrapCalls;
            {
                SectionScope roleScope(role);
                if(markLegacy) {
                    LegacyJobScope legacyJob;
                    WrapFrom(owner.data(),&line,L"negative legacy Job",nativeRight,nativeColor,callsite);
                } else {
                    WrapFrom(owner.data(),&line,L"negative legacy Job",nativeRight,nativeColor,callsite);
                }
            }
            Check(legacyAlignWrapCalls==before+1&&legacyAlignDescriptor==equipmentDescriptors[1].data()&&
                  Field<unsigned char>(legacyAlignDescriptor,10)==2&&line==44,label);
        };
        checkNativeRight(false,Section::Job,image+caller,
            "right alignment is unchanged when LegacyJobScope is inactive");
        checkNativeRight(true,Section::Effects,image+caller,
            "matching caller and producer marker do not redirect a non-Job role");
        checkNativeRight(true,Section::Job,image+caller+1,
            "neighboring native callsite does not redirect legacy Job alignment");

        std::array<Byte,120> unknown{};Field<float>(unknown.data(),4)=230.0f;
        {
            SectionScope job(Section::Job);LegacyJobScope legacyJob;
            int line=47;WrapFrom(owner.data(),&line,L"unknown descriptor",unknown.data(),nativeColor,image+caller);
            Check(legacyAlignDescriptor==unknown.data()&&Field<float>(legacyAlignDescriptor,4)==230.0f,
                  "exact legacy Job callsite preserves a descriptor outside both accepted Right identities");
            WrapFrom(owner.data(),&line,L"center descriptor",nativeCenter,nativeColor,image+caller);
            Check(legacyAlignDescriptor==equipmentDescriptors[2].data()&&
                  Field<unsigned char>(legacyAlignDescriptor,10)==1,
                  "exact legacy Job callsite preserves the native Center descriptor role");
        }
    }
    Check(!Active()&&!context.legacyJobProducer,"legacy Job fixture restores the inactive thread context");
    legacyJobRecord=nullptr;legacyProducerOwner=nullptr;
    recordRows=previousRecordRows;legacyAlignEmitRows=previousEmitRows;
    wrap=previousWrap;plain=previousPlain;reset=previousReset;
    equipmentDescriptors=descriptorsBefore;image=previousImage;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"legacy Job alignment fixture releases its synthetic image");
}
void JobPlainNativeWrapCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"job synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr&&
          VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,
          "job descriptor/color pages commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<3;++i) {
        auto* desc=allocation+DescriptorRvas[i];Field<float>(desc,4)=180;
        Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;
    }
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,false);
    std::array<GeometryRow,8> rows{};
    const auto previousProducer=producers[18];const auto previousWrap=wrap;const auto previousPlain=plain;
    producers[18]=JobProducerOracle;wrap=JobWrapOracle;plain=FakePlain;
    jobNativeOwner=owner.data();jobNativeCalls=0;jobNativeWrapCalls=0;
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        context.jobWrappedEnd=77;recordRows=true;
        for(const auto color:{std::uint32_t{0xff2468ac},tooltip90::Gray}) {
            jobNativeColor=color;int line=20;
            const auto before=RowCount(owner.data());const auto beforePlain=plainCalls;
            const auto beforeWrap=jobNativeWrapCalls;
            Check(Produce<18>(owner.data(),&line)==0xfedc9876543210abULL&&line==23,
                  "Job producer preserves native return and publishes measured three-line end");
            Check(jobNativeWrapCalls==beforeWrap+1&&plainCalls==beforePlain+3&&RowCount(owner.data())==before+3,
                  "one long Plain becomes one wrap and three actual Plain rows without recursion or duplication");
            for(std::size_t i=before;i<before+3;++i)
                Check(context.sections[i]==Section::Job&&Field<int>(rows[i].data(),0)==20+static_cast<int>(i-before)&&
                      Field<std::uint32_t>(rows[i].data(),16)==color,
                      "each native job fragment retains role, measured line and exact native color");
            Check(context.section==Section::Other&&!context.emissionDepth&&context.jobWrappedEnd==77&&!context.jobPlainWrap,
                   "job producer restores enclosing role, conversion scope, recursion depth and previous wrap-end cache");
        }
        const auto wrapsBefore=jobNativeWrapCalls;const auto plainsBefore=plainCalls;
        {
            SectionScope role(Section::Effects);
            Plain(owner.data(),30,L"non-job special row",allocation+DescriptorRvas[0],0xff2468ac,0,-2);
        }
        {
            SectionScope role(Section::Job);
            Plain(owner.data(),31,L"ordinary job fragment",allocation+DescriptorRvas[1],0xff2468ac,0,0);
        }
        Check(jobNativeWrapCalls==wrapsBefore&&plainCalls==plainsBefore+2&&context.jobWrappedEnd==77,
              "non-job -2 and Job Plain outside producer18 retain native direct path without arming wrap-end cache");
        recordRows=false;jobNativeColor=0xff2468ac;int line=40;
        const auto before=context;const auto beforeWrap=jobNativeWrapCalls;
        Check(Produce<18>(foreign.data(),&line)==0xfedc9876543210abULL&&line==41&&jobNativeWrapCalls==beforeWrap,
              "foreign Job producer preserves original single-Plain path and native line advancement");
        Check(context.window==before.window&&context.section==before.section&&context.jobWrappedEnd==77&&
               !context.emissionDepth&&!context.jobPlainWrap,"foreign job leaves enclosing owner and conversion/end scopes intact");
    }
    Check(jobNativeCalls==3,"job fixture uses only three synthetic producer calls");
    producers[18]=previousProducer;wrap=previousWrap;plain=previousPlain;jobNativeOwner=nullptr;
    image=0;Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"job synthetic image release failed");
}

enum class LevelEmitMode { Normal, Empty, Left, Flagged, Special, SpecialWidth, NonLevel, NestedForeign, ForeignOne };
constexpr std::uintptr_t LevelProducerResult=0x7fedcba987654321ULL;
constexpr unsigned LevelFixtureTextId=123456;
constexpr int LevelFixturePaletteRole=42;
constexpr std::uint32_t LevelFixtureColor=0xff2468ac;
void* levelExpectedOwner;
void* levelForeignOwner;
void* levelEquipment;
int* levelExpectedCursor;
unsigned char levelNativeVariant;
LevelEmitMode levelEmitMode;
int levelWrapFragments,levelWrapCalls,levelProducerCalls,levelNativeProducerCalls;
int levelTextCalls,levelPaletteCalls,levelSeenPaletteRole;
std::array<Byte,120> levelSpecialRight{};
const wchar_t* __fastcall LevelTextOracle(unsigned id) {
    ++levelTextCalls;
    Check(id==LevelFixtureTextId,"native Level callback preserves its GetText identifier");
    return L"native Level caption";
}
std::uint64_t __fastcall LevelPaletteOracle(int role) {
    ++levelPaletteCalls;levelSeenPaletteRole=role;return LevelFixtureColor;
}
unsigned char __fastcall LevelNativeVariantOracle(void* equipment) {
    Check(equipment==levelEquipment,"ADFF0/857020 gate reads the actual equipment object");
    return levelNativeVariant;
}
void EmitLevelOraclePlain(void* owner,int* line,bool incrementBefore) {
    const int sourceLine=*line;
    if(incrementBefore)++*line; // ADFF0 advances its live cursor but passes sourceLine to Plain.
    const auto* nativeText=GetText(LevelFixtureTextId);
    const auto color=static_cast<std::uint32_t>(Palette(LevelFixturePaletteRole));
    const auto* right=reinterpret_cast<void*>(image+DescriptorRvas[1]);
    const auto* left=reinterpret_cast<void*>(image+DescriptorRvas[0]);
    const wchar_t* text=nativeText;void* desc=const_cast<void*>(right);char flag=0;int special=0;
    auto mode=levelEmitMode;
    if(mode==LevelEmitMode::NestedForeign)mode=LevelEmitMode::Normal;
    switch(mode) {
    case LevelEmitMode::Empty:text=L"";break;
    case LevelEmitMode::Left:desc=const_cast<void*>(left);break;
    case LevelEmitMode::Flagged:flag=1;break;
    case LevelEmitMode::Special:special=7;break;
    case LevelEmitMode::SpecialWidth:desc=levelSpecialRight.data();break;
    case LevelEmitMode::Normal:case LevelEmitMode::NonLevel:case LevelEmitMode::NestedForeign:
    case LevelEmitMode::ForeignOne:break;
    }
    if(levelEmitMode==LevelEmitMode::NonLevel) {
        SectionScope other(Section::Effects);
        Plain(owner,sourceLine,text,desc,color,flag,special);
    } else {
        Plain(owner,sourceLine,text,desc,color,flag,special);
    }
    if(!incrementBefore)++*line;
}
std::uintptr_t __fastcall LevelProducerOracle(void* owner,int* line) {
    ++levelProducerCalls;
    Check(owner==levelExpectedOwner&&line==levelExpectedCursor,
          "ADFF0 receives the exact original owner and producer cursor");
    if(Active(owner)) {
        Check(context.capture&&context.capture->producer==ProducerRvas[1]&&
              context.capture->stage==tooltip90::Stage::Native&&context.section==Section::Level&&
              context.levelCursor==line,
              "ADFF0 owns a real Level event and exposes its producer cursor only during the callback");
    } else {
        Check(!context.capture&&!context.levelCursor,
              "foreign ADFF0 fallback does not inherit the equipment cursor scope");
    }
    const auto mode=levelEmitMode;
    if(mode==LevelEmitMode::NestedForeign) {
        const auto before=context;
        const auto oldOwner=levelExpectedOwner;const auto oldCursor=levelExpectedCursor;
        const auto oldMode=levelEmitMode;
        int foreignLine=50;levelExpectedOwner=levelForeignOwner;levelExpectedCursor=&foreignLine;
        levelEmitMode=LevelEmitMode::ForeignOne;
        const auto wrapsBefore=levelWrapCalls;
        Check(Produce<1>(levelForeignOwner,&foreignLine)==LevelProducerResult&&foreignLine==51&&
              levelWrapCalls==wrapsBefore,
              "nested foreign producer uses its actual one-row original path without Level measurement");
        RestoredEquipment(before);
        levelExpectedOwner=oldOwner;levelExpectedCursor=oldCursor;levelEmitMode=oldMode;
        Check(context.levelCursor==line&&context.capture&&context.capture->producer==ProducerRvas[1],
              "foreign nested producer restores the live Level cursor and parent capture");
    }
    EmitLevelOraclePlain(owner,line,true); // ADFF0 passes the saved old line after advancing the cursor.
    return LevelProducerResult;
}
std::uintptr_t __fastcall Native857020LevelOracle(void* owner,int* line) {
    ++levelNativeProducerCalls;
    Check(owner==levelExpectedOwner&&line==levelExpectedCursor&&Active(owner)&&context.levelCursor==line&&
          context.capture&&context.capture->producer==ProducerRvas[1]&&
          context.capture->stage==tooltip90::Stage::Native&&context.section==Section::Level,
          "857020 receives the same live Level cursor under its enclosing ADFF0 capture");
    EmitLevelOraclePlain(owner,line,false); // 857020 passes the current line, then advances after Plain.
    return LevelProducerResult;
}
void __fastcall LevelNativeWrapOracle(void* owner,int* end,const wchar_t* text,void* desc,std::uint32_t color) {
    ++levelWrapCalls;
    const int actualAtEntry=levelNativeVariant?*end+1:*end;
    Check(owner==levelExpectedOwner&&end!=levelExpectedCursor&&context.levelCursor==levelExpectedCursor&&
          context.section==Section::Level&&context.emissionDepth==1&&
          actualAtEntry==*context.levelCursor&&desc==equipmentDescriptors[1].data()&&Field<float>(desc,4)==230.0f&&
          Field<unsigned char>(desc,10)==2&&color==LevelFixtureColor&&text&&*text&&levelWrapFragments>0,
          "native FC50 right measurement sees the real 230px descriptor, color, cursor and recursion guard");
    for(int i=0;i<levelWrapFragments;++i) {
        const int sourceLine=*end;
        ++*end;
        Plain(owner,sourceLine,i?L"native Level continuation":text,desc,color,0,0);
    }
}
void LevelPlainNativeWrapCases() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)&&
          VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)&&
          VirtualAlloc(allocation+0x6857000,0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE),
          "Level fixture commits descriptor/theme globals and the 857020 trampoline page");
    const auto savedImage=image;const auto savedProducer=producers[1];const auto savedWrap=wrap;
    const auto savedPlain=plain;const auto savedText=getText;const auto savedPalette=palette;
    const auto savedRecordRows=recordRows;const auto savedDescriptors=equipmentDescriptors;
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<DescriptorRvas.size();++i) {
        auto* desc=allocation+DescriptorRvas[i];std::memset(desc,0,120);
        Field<float>(desc,4)=180.0f;Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;
    }
    std::memset(levelSpecialRight.data(),0,levelSpecialRight.size());
    Field<float>(levelSpecialRight.data(),4)=168.0f;Field<unsigned char>(levelSpecialRight.data(),10)=2;
    WriteTailJump(allocation+0x6857020,reinterpret_cast<std::uintptr_t>(Native857020LevelOracle));
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,true);
    std::array<GeometryRow,32> rows{},foreignRows{};
    std::array<Byte,16> equipment{};std::array<std::uintptr_t,128> vtable{};
    vtable[816/8]=reinterpret_cast<std::uintptr_t>(LevelNativeVariantOracle);
    Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();Field<void*>(owner.data(),1504)=equipment.data();
    Field<void*>(foreign.data(),1504)=equipment.data();levelEquipment=equipment.data();levelExpectedOwner=owner.data();
    levelForeignOwner=foreign.data();
    producers[1]=LevelProducerOracle;wrap=LevelNativeWrapOracle;plain=FakePlain;
    getText=LevelTextOracle;palette=LevelPaletteOracle;recordRows=true;
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        SetGeometryVector(foreign.data()+1632,foreignRows.front().data(),0,248);
        Field<Byte*>(foreign.data(),1648)=foreignRows.front().data()+sizeof(foreignRows);
        auto* right=Descriptor(owner.data(),allocation+DescriptorRvas[1]);
        Check(right==equipmentDescriptors[1].data()&&Field<float>(right,4)==230.0f&&
              Field<unsigned char>(right,10)==2,"Level fixture prepares the persistent right descriptor clone");
        levelWrapCalls=levelProducerCalls=levelNativeProducerCalls=levelTextCalls=levelPaletteCalls=0;
        levelSeenPaletteRole=-1;levelNativeVariant=1;levelEmitMode=LevelEmitMode::Normal;levelWrapFragments=1;
        int line=10;levelExpectedCursor=&line;
        const auto startRows=RowCount(owner.data());
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==11&&levelProducerCalls==1&&
              levelNativeProducerCalls==0&&levelWrapCalls==1&&context.levelCursor==nullptr,
              "ADFF0 one-line native measurement adds no extra cursor step and restores its temporary scope");
        Check(levelTextCalls==1&&levelPaletteCalls==1&&levelSeenPaletteRole==LevelFixturePaletteRole&&
              Field<int>(rows[startRows].data(),0)==10&&
              Field<std::uint32_t>(rows[startRows].data(),16)==LevelFixtureColor&&
              std::wcscmp(Field<const wchar_t*>(rows[startRows].data(),24),L"native Level caption")==0&&
              context.events.back().nativeStart==10&&context.events.back().nativeEnd==11&&
              context.events.back().rowBegin==startRows&&context.events.back().rowEnd==startRows+1&&
              context.sections[startRows]==Section::Level,
              "ADFF0 preserves GetText/color and records the exact one-fragment Level row/event");

        levelWrapFragments=3;levelEmitMode=LevelEmitMode::Normal;
        const auto longStart=line;const auto longRows=RowCount(owner.data());levelExpectedCursor=&line;
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==longStart+3&&
              levelWrapCalls==2&&context.levelCursor==nullptr,
              "ADFF0 long FC50 output adds exactly N-1 beyond its native pre-increment");
        Check(context.events.back().nativeStart==longStart&&context.events.back().nativeEnd==line&&
              context.events.back().rowBegin==longRows&&context.events.back().rowEnd==longRows+3&&
              Field<int>(rows[longRows].data(),0)==longStart&&
              Field<int>(rows[longRows+1].data(),0)==longStart+1&&
              Field<int>(rows[longRows+2].data(),0)==longStart+2&&
              Field<int>(rows[longRows-1].data(),0)<Field<int>(rows[longRows].data(),0),
              "ADFF0 long fragments retain source order, exact event span and nonoverlapping next-row line");

        levelNativeVariant=0;levelWrapFragments=3;levelEmitMode=LevelEmitMode::Normal;
        const auto nativeStart=20;line=nativeStart;levelExpectedCursor=&line;
        const auto nativeRows=RowCount(owner.data());
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==nativeStart+3&&
              levelNativeProducerCalls==1&&levelProducerCalls==2&&levelWrapCalls==3&&context.levelCursor==nullptr,
              "ADFF0 routes the nonmatching equipment gate to the real 857020 ABI and preserves its return");
        Check(context.events.back().nativeStart==nativeStart&&context.events.back().nativeEnd==line&&
              context.events.back().rowBegin==nativeRows&&context.events.back().rowEnd==nativeRows+3&&
              Field<int>(rows[nativeRows].data(),0)==nativeStart&&
              Field<int>(rows[nativeRows+2].data(),0)==nativeStart+2&&
              Field<int>(rows[nativeRows-1].data(),0)<Field<int>(rows[nativeRows].data(),0),
              "857020 long fragments use the post-Plain producer increment with no cursor overlap");
        levelWrapFragments=1;line=nativeStart+3;levelExpectedCursor=&line;
        const auto shortNativeRows=RowCount(owner.data());
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==nativeStart+4&&
              levelWrapCalls==4&&Field<int>(rows[shortNativeRows].data(),0)==nativeStart+3&&
              Field<int>(rows[shortNativeRows-1].data(),0)<Field<int>(rows[shortNativeRows].data(),0)&&
              context.events.back().nativeStart==nativeStart+3&&context.events.back().nativeEnd==line,
              "857020 one-fragment output adds zero extra lines and starts after the preceding long span");

        levelEmitMode=LevelEmitMode::Empty;levelWrapFragments=3;line=30;levelExpectedCursor=&line;
        const auto emptyRows=RowCount(owner.data());const auto wrapsBeforeEmpty=levelWrapCalls;
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==31&&
              levelWrapCalls==wrapsBeforeEmpty&&RowCount(owner.data())==emptyRows+1&&
              Field<std::uint64_t>(rows[emptyRows].data(),40)==0&&
              context.events.back().nativeStart==30&&context.events.back().nativeEnd==31&&
              context.events.back().rowBegin==emptyRows&&context.events.back().rowEnd==emptyRows+1,
              "empty Level text follows native Plain without invoking measurement or altering its cursor");

        const auto wrapsBeforeNegatives=levelWrapCalls;
        const auto runNegative=[&](LevelEmitMode mode,int start,Section expected,const char* label) {
            levelEmitMode=mode;line=start;levelExpectedCursor=&line;const auto row=RowCount(owner.data());
            Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==start+1&&
                  levelWrapCalls==wrapsBeforeNegatives&&RowCount(owner.data())==row+1&&
                  context.sections.back()==expected&&Field<int>(rows[row].data(),0)==start,label);
        };
        levelNativeVariant=1;levelWrapFragments=3;
        runNegative(LevelEmitMode::Left,40,Section::Level,"left-aligned Level Plain keeps its one-line native path");
        Check(Field<unsigned char>(Field<void*>(rows[RowCount(owner.data())-1].data(),8),10)==0,
              "left Level negative retains its native left alignment");
        runNegative(LevelEmitMode::Flagged,42,Section::Level,"nonzero native flag bypasses Level measurement");
        runNegative(LevelEmitMode::Special,44,Section::Level,"nonzero native special argument bypasses Level measurement");
        runNegative(LevelEmitMode::SpecialWidth,46,Section::Level,"168px right descriptor retains its native no-wrap mode");
        Check(Field<float>(Field<void*>(rows[RowCount(owner.data())-1].data(),8),4)==168.0f,
              "168px special Level descriptor remains unchanged");
        runNegative(LevelEmitMode::NonLevel,48,Section::Effects,"same Right Plain outside Level retains its native one-line path");

        levelEmitMode=LevelEmitMode::NestedForeign;line=60;levelExpectedCursor=&line;levelWrapFragments=1;
        const auto beforeNestedRows=RowCount(owner.data());const auto beforeForeignRows=RowCount(foreign.data());
        Check(Produce<1>(owner.data(),&line)==LevelProducerResult&&line==61&&levelWrapCalls==5&&
              RowCount(owner.data())==beforeNestedRows+1&&RowCount(foreign.data())==beforeForeignRows+1&&
              context.levelCursor==nullptr&&context.events.back().nativeStart==60&&context.events.back().nativeEnd==61,
              "nested foreign owner emission restores Level cursor scope before the parent wraps its own row");

        const auto beforeForeign=context;const auto beforeForeignCalls=levelProducerCalls;
        int foreignLine=70;levelExpectedOwner=foreign.data();levelExpectedCursor=&foreignLine;
        levelEmitMode=LevelEmitMode::ForeignOne;
        Check(Produce<1>(foreign.data(),&foreignLine)==LevelProducerResult&&foreignLine==71&&
              levelProducerCalls==beforeForeignCalls+1&&levelWrapCalls==5,
              "foreign top-level ADFF0 follows native one-line output without acquiring LevelCursorScope");
        RestoredEquipment(beforeForeign);
    }
    image=savedImage;producers[1]=savedProducer;wrap=savedWrap;plain=savedPlain;getText=savedText;
    palette=savedPalette;recordRows=savedRecordRows;equipmentDescriptors=savedDescriptors;
    levelExpectedOwner=levelForeignOwner=levelEquipment=nullptr;levelExpectedCursor=nullptr;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"Level fixture releases its synthetic image and native trampoline");
}

// These oracles call the production wrappers above, never install a detour,
// and distinguish original ABI/cursor behavior from the v6 capture protocol.
using CommonSpec=std::array<Byte,96>;
enum class StageOracleMode { Rows, Empty, Nested, Foreign };
StageOracleMode stageOracleMode;
void* stageOracleOwner;
void* stageForeignOwner;
int* stageOracleLine;
void* stageOracleSpec;
CommonSpec childCommonSpec{};
int commonOracleCalls,descriptionOracleCalls,splitOracleCalls,stageEmptyAdvance=3;
constexpr std::uintptr_t DescriptionResult=0xfedcba9876543210ULL;
constexpr std::int64_t DescriptionSplitResult=0x6fedcba987654321LL;
std::array<Byte,16> splitFont{},splitOutput{},splitLengths{};
constexpr wchar_t splitText[]=L"native description split input";
float splitExpectedWidth;

std::int64_t __fastcall DescriptionSplitOracle(void* font,const wchar_t* text,float width,
                                               void* output,float unused,void* lengths) {
    ++splitOracleCalls;
    Check(font==splitFont.data()&&text==splitText&&width==splitExpectedWidth&&
          output==splitOutput.data()&&unused==7.25f&&lengths==splitLengths.data(),
          "description split preserves all six ABI arguments including fifth float and optional lengths");
    Field<int>(output,0)=73;Field<int>(lengths,0)=91;
    return DescriptionSplitResult;
}
CommonSpec MakeCommonSpec(void* owner,int phase,std::uintptr_t record) {
    CommonSpec spec{};Field<std::uintptr_t>(spec.data(),0)=record;
    Field<int>(spec.data(),44)=phase;Field<void*>(spec.data(),88)=owner;
    return spec;
}
void __fastcall CommonStageOracle(int* line,void* spec) {
    ++commonOracleCalls;
    if(stageOracleMode==StageOracleMode::Foreign) {
        Check(line==stageOracleLine&&spec==stageOracleSpec&&!Active()&&!context.capture&&context.events.empty(),
              "foreign or null-spec Common forwards the exact ABI with equipment capture suspended");
        if(spec)Check(Field<int>(Field<void*>(spec,88),2232)==9,
                      "foreign Common leaves native owner indentation intact");
        *line+=2;return;
    }
    const int phase=Field<int>(spec,44);
    Check(line==stageOracleLine&&spec==(phase==0?childCommonSpec.data():stageOracleSpec)&&
          Field<void*>(spec,88)==stageOracleOwner&&Active(stageOracleOwner),
          "Common forwards exact line pointer and spec+88 owner");
    Check(context.capture&&context.capture->record==Field<std::uintptr_t>(spec,0)&&
          context.capture->stage==(phase==1?tooltip90::Stage::Common1:phase==2?tooltip90::Stage::Common2:
                                   phase==3?tooltip90::Stage::Common3:tooltip90::Stage::Ability)&&
          context.capture->nativePhase==phase,
          "actual Common phase and script record select capture without synthesizing phase2");
    if(phase>=1&&phase<=3)Check(context.section==Section::Attributes&&Field<int>(stageOracleOwner,2232)==0,
                              "ordinary Common group uses Attributes and temporary zero indentation");
    else Check(context.section==Section::Effects||context.section==Section::Description,
               "phase0 retains its real enclosing semantic section");
    if(stageOracleMode==StageOracleMode::Empty){*line+=stageEmptyAdvance;return;}
    Plain(stageOracleOwner,(*line)++,L"actual Common row",nullptr,tooltip90::White,0,0);
    if(stageOracleMode==StageOracleMode::Nested&&phase==1) {
        const auto parentContext=context;
        const auto savedLine=stageOracleLine;const auto savedSpec=stageOracleSpec;
        int foreignCursor=77;stageOracleLine=&foreignCursor;
        auto foreignSpec=MakeCommonSpec(stageForeignOwner,1,0x12345678);
        stageOracleSpec=foreignSpec.data();stageOracleMode=StageOracleMode::Foreign;
        Common(&foreignCursor,foreignSpec.data());RestoredEquipment(parentContext);
        Check(Description(stageForeignOwner,&foreignCursor)==DescriptionResult,
              "foreign Description nested inside Common preserves full original return");
        RestoredEquipment(parentContext);
        stageOracleSpec=nullptr;Common(&foreignCursor,nullptr);RestoredEquipment(parentContext);
        Check(foreignCursor==85&&context.capture==parentContext.capture&&context.events.size()==1,
              "foreign and null-spec stages cannot finish, append, or steal the live parent capture event");
        stageOracleMode=StageOracleMode::Nested;stageOracleLine=savedLine;stageOracleSpec=savedSpec;
        Check(Description(stageOracleOwner,line)==DescriptionResult,
              "nested actual Description preserves complete native RAX result");
        Check(context.capture&&context.capture->stage==tooltip90::Stage::Common1&&context.section==Section::Attributes,
              "Description return resumes parent Common scope");
        Plain(stageOracleOwner,(*line)++,L"resumed Common row",nullptr,tooltip90::White,0,0);
    }
}
std::uintptr_t __fastcall DescriptionStageOracle(void* owner,int* line) {
    ++descriptionOracleCalls;
    if(stageOracleMode==StageOracleMode::Foreign) {
        Check(owner==stageForeignOwner&&line==stageOracleLine&&!Active()&&!context.capture,
              "foreign Description forwards exact owner/cursor with capture suspended");
        *line+=4;return DescriptionResult;
    }
    Check(owner==stageOracleOwner&&line==stageOracleLine&&Active(owner)&&context.section==Section::Description&&
          context.capture&&context.capture->stage==tooltip90::Stage::Description,
          "AEE50 wrapper forwards complete native producer under actual Description stage");
    splitExpectedWidth=230.0f;
    Check(SplitDescriptionFrom(splitFont.data(),splitText,180.0f,splitOutput.data(),7.25f,
                              splitLengths.data(),image+0x30af052)==DescriptionSplitResult,
          "AEE50 actual AF052 caller adapts pre-split width and preserves full RAX");
    if(stageOracleMode==StageOracleMode::Empty){*line+=4;return DescriptionResult;}
    Plain(owner,(*line)++,L"actual description row",nullptr,tooltip90::White,0,0);
    if(stageOracleMode==StageOracleMode::Nested) {
        Common(line,childCommonSpec.data());
        Check(context.capture&&context.capture->stage==tooltip90::Stage::Description&&context.section==Section::Description,
              "nested Common0 return resumes its Description parent without stealing child output");
        Plain(owner,(*line)++,L"resumed description row",nullptr,tooltip90::White,0,0);
    }
    return DescriptionResult;
}
template<Section Role> std::uintptr_t __fastcall StageRoleOracle(void* owner,int* line) {
    Check(Active(owner)&&context.section==Role,"actual native producer role is determined by its reader, not text prefix");
    Plain(owner,(*line)++,L"附魔 [X]",nullptr,tooltip90::White,0,0);
    return DescriptionResult;
}
void StageWrapperCases() {
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,true);
    std::array<GeometryRow,64> rows{};
    const auto savedCommon=common;const auto savedDescription=description;const auto savedSplit=splitDescription;
    const auto savedRequirement=producers[7];const auto savedMenu=producers[13];
    common=CommonStageOracle;description=DescriptionStageOracle;splitDescription=DescriptionSplitOracle;
    producers[7]=StageRoleOracle<Section::Requirement>;producers[13]=StageRoleOracle<Section::Menu>;
    plain=FakePlain;getText=FakeText;recordRows=true;
    stageOracleOwner=owner.data();stageForeignOwner=foreign.data();
    commonOracleCalls=descriptionOracleCalls=splitOracleCalls=0;
    ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
    SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
    Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
    Field<int>(owner.data(),2232)=7;Field<int>(foreign.data(),2232)=9;
    context.section=Section::Effects;context.stringId=30231;context.baseCandidate=true;
    int line=10;stageOracleLine=&line;
    auto parent=MakeCommonSpec(owner.data(),1,0x1122334455667788ULL);
    stageOracleSpec=parent.data();
    childCommonSpec=MakeCommonSpec(owner.data(),0,0x8877665544332211ULL);
    const auto specBefore=parent;
    stageOracleMode=StageOracleMode::Nested;Common(&line,parent.data());
    Check(line==15&&RowCount(owner.data())==5&&parent==specBefore&&commonOracleCalls==4&&descriptionOracleCalls==2,
          "real nested Common/Description/Common0 invoke each original once and retain native cursor/spec");
    Check(context.events.size()==5&&context.eventIds==std::vector<unsigned>{1,2,3,4,5}&&!context.capture,
          "each nested/resumed producer segment exclusively owns its emitted rows");
    const tooltip90::Stage expectedStages[]{tooltip90::Stage::Common1,tooltip90::Stage::Description,
        tooltip90::Stage::Ability,tooltip90::Stage::Description,tooltip90::Stage::Common1};
    const unsigned expectedProducers[]{0x30b3370,0x30aee50,0x30b3370,0x30aee50,0x30b3370};
    const std::uintptr_t expectedRecords[]{0x1122334455667788ULL,0,0x8877665544332211ULL,0,0x1122334455667788ULL};
    for(std::size_t i=0;i<5;++i) {
        const auto& event=context.events[i];
        Check(event.stage==expectedStages[i]&&event.producer==expectedProducers[i]&&event.sourceRecord==expectedRecords[i]&&
              event.cursorOwned&&event.nativeStart==10+static_cast<int>(i)&&event.nativeEnd==11+static_cast<int>(i)&&
              event.rowBegin==i&&event.rowEnd==i+1,
              "nested capture samples exact entry/exit cursor and disjoint row ranges, including parent resumes");
    }
    const auto parentGroup=context.events[0].captureGroup;
    Check(parentGroup!=0&&context.events[4].captureGroup==parentGroup&&
          context.events[1].captureGroup!=parentGroup&&context.events[2].captureGroup!=parentGroup&&
          context.events[3].captureGroup==context.events[1].captureGroup,
          "nested calls get their own groups while each suspended parent resumes in its original group");
    Check(context.events[0].nativePhase==1&&context.events[4].nativePhase==1&&
          context.events[2].nativePhase==0&&context.events[0].enclosingProducer==0&&
          context.events[1].enclosingProducer==0x30b3370&&context.events[2].enclosingProducer==0x30aee50&&
          context.events[4].enclosingProducer==0,
          "Common records its actual phase and each capture's immediate producer parent");
    Check(Field<int>(owner.data(),2232)==7&&context.section==Section::Effects&&context.stringId==30231&&context.baseCandidate,
          "nested wrappers restore enclosing indentation, section and pending Base inputs");
    stageOracleMode=StageOracleMode::Empty;
    auto phase3=MakeCommonSpec(owner.data(),3,0x1029384756abcdefULL);
    stageOracleSpec=phase3.data();
    Common(&line,phase3.data());
    Check(line==18&&RowCount(owner.data())==5&&context.events.back().stage==tooltip90::Stage::Common3&&
          context.events.back().nativeStart==15&&context.events.back().nativeEnd==18&&
          context.events.back().rowBegin==5&&context.events.back().rowEnd==5&&Field<int>(owner.data(),2232)==7,
          "no-output Common3 retains real three-line advancement and restores indentation without fabricated rows");
    Check(Description(owner.data(),&line)==DescriptionResult&&line==22&&RowCount(owner.data())==5&&
          context.events.back().stage==tooltip90::Stage::Description&&context.events.back().nativeStart==18&&
          context.events.back().nativeEnd==22&&context.events.back().rowBegin==5&&context.events.back().rowEnd==5,
          "no-output Description retains native four-line advance and full return in an empty capture event");
    const auto sameRecord=0x1029384756abcdefULL;
    const auto beforeIndependent=context.events.size();
    stageEmptyAdvance=0;
    auto phase2a=MakeCommonSpec(owner.data(),2,sameRecord);
    stageOracleSpec=phase2a.data();Common(&line,phase2a.data());
    auto phase2b=MakeCommonSpec(owner.data(),2,sameRecord);
    stageOracleSpec=phase2b.data();Common(&line,phase2b.data());
    Check(context.events.size()==beforeIndependent+2&&
          context.events[beforeIndependent].stage==tooltip90::Stage::Common2&&
          context.events[beforeIndependent+1].stage==tooltip90::Stage::Common2&&
          context.events[beforeIndependent].nativePhase==2&&context.events[beforeIndependent+1].nativePhase==2&&
          context.events[beforeIndependent].sourceRecord==sameRecord&&context.events[beforeIndependent+1].sourceRecord==sameRecord&&
          context.events[beforeIndependent].captureGroup!=context.events[beforeIndependent+1].captureGroup,
          "independent Common phase-2 invocations retain phase and use distinct groups even for the same source record");
    stageEmptyAdvance=3;
    stageOracleMode=StageOracleMode::Rows;Common(&line,childCommonSpec.data());
    Check(line==23&&context.events.back().stage==tooltip90::Stage::Ability&&Field<int>(owner.data(),2232)==7,
          "standalone Common0 records Ability and preserves native indentation without replaying Common2");
    Check(Produce<7>(owner.data(),&line)==DescriptionResult&&context.sections.back()==Section::Requirement&&
          context.events.back().stage==tooltip90::Stage::Requirement&&context.events.back().producer==0x6881240&&
          context.events.back().cursorOwned,
          "881240 is the original Requirement reader and is never labelled Mastery");
    Check(Produce<13>(owner.data(),&line)==DescriptionResult&&context.sections.back()==Section::Menu&&
          context.events.back().stage==tooltip90::Stage::Native&&context.events.back().producer==0x30c3ad0&&
          context.events.back().cursorOwned,
          "C3AD0 menu remains Menu even when its emitted label begins with enchantment text");
    const auto before=context;const auto foreignBefore=foreign;
    stageOracleMode=StageOracleMode::Foreign;
    auto foreignSpec=MakeCommonSpec(foreign.data(),1,0x76543210);
    stageOracleSpec=foreignSpec.data();Common(&line,foreignSpec.data());RestoredEquipment(before);
    Check(Description(foreign.data(),&line)==DescriptionResult,"foreign Description keeps full native return");
    RestoredEquipment(before);
    stageOracleSpec=nullptr;Common(&line,nullptr);RestoredEquipment(before);
    Check(line==33&&foreign==foreignBefore,"foreign and null-spec wrappers advance only native cursor without changing owner bytes");
    stageOracleMode=StageOracleMode::Rows;stageEmptyAdvance=3;
    const auto splitCallsBefore=splitOracleCalls;
    for(const auto caller:{image+0x30af052,image+0x30af053}) {
        splitExpectedWidth=caller==image+0x30af052?230.0f:180.0f;
        SectionScope descriptionScope(Section::Description);
        Check(SplitDescriptionFrom(splitFont.data(),splitText,180.0f,splitOutput.data(),7.25f,splitLengths.data(),caller)==DescriptionSplitResult,
              "split width adapts only verified AF052 return site while preserving six parameters and 64-bit return");
    }
    splitExpectedWidth=177.0f;
    {SectionScope descriptionScope(Section::Description);
     Check(SplitDescriptionFrom(splitFont.data(),splitText,177.0f,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052)==DescriptionSplitResult,
           "special native description width remains untouched");}
    splitExpectedWidth=180.0f;
    Check(SplitDescriptionFrom(splitFont.data(),splitText,180.0f,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052)==DescriptionSplitResult,
          "AF052 outside Description keeps native width");
    {OwnerScope foreignScope(foreign.data());SectionScope descriptionScope(Section::Description);
     Check(SplitDescriptionFrom(splitFont.data(),splitText,180.0f,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052)==DescriptionSplitResult,
           "foreign Description split cannot inherit equipment adaptation");}
    Check(SplitDescription(splitFont.data(),splitText,180.0f,splitOutput.data(),7.25f,splitLengths.data())==DescriptionSplitResult,
          "actual six-argument SplitDescription ABI forwards unrelated native caller and full RAX");
    Check(splitOracleCalls==splitCallsBefore+6&&Field<int>(splitOutput.data(),0)==73&&Field<int>(splitLengths.data(),0)==91,
          "split calls retain original output and optional-length writes");
    RestoredEquipment(before);
    common=savedCommon;description=savedDescription;splitDescription=savedSplit;
    producers[7]=savedRequirement;producers[13]=savedMenu;recordRows=false;
    stageOracleOwner=stageForeignOwner=stageOracleSpec=nullptr;stageOracleLine=nullptr;
}

std::wstring arrangedDescription;
void* arrangedFont;
float __fastcall DescriptionMeasure(void*,const wchar_t* text,int length,void*){
    float width{};for(int i=0;i<length;++i)width+=text[i]<128?6.0f:12.0f;return width;
}
std::int64_t __fastcall ArrangedDescriptionSplit(void* font,const wchar_t* text,float width,void* output,float unused,void* lengths){
    Check(width==230.0f&&unused==7.25f,"semantic wrap retains native width and fifth argument");
    arrangedFont=font;arrangedDescription=text;Field<int>(output,0)=73;Field<int>(lengths,0)=91;return DescriptionSplitResult;
}
void DescriptionReadingCases(){
    Control control{};auto owner=MakeWindow(control,true);
    const auto savedSplit=splitDescription;const auto savedMeasure=equipmentFontWidthOriginal;
    const std::wstring source=L"攻击时，有20%的几率附加35%的火属性伤害。\n攻击时，有10%的几率发动魂殇的觉醒，效果持续15秒。\n（冷却时间30秒；解除装备后效果消失）\n[冰刃 · 波动剑]攻击力 +5%";
    splitDescription=ArrangedDescriptionSplit;equipmentFontWidthOriginal=DescriptionMeasure;
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);SectionScope role(Section::Description);
        Check(SplitDescriptionFrom(splitFont.data(),source.c_str(),180,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052)==DescriptionSplitResult,
              "actual description adapter forwards native full RAX after arranging phrases");
    }
    auto flatten=[](std::wstring value){value.erase(std::remove(value.begin(),value.end(),L'\n'),value.end());return value;};
    Check(flatten(arrangedDescription)==flatten(source),"all authored text, numbers and punctuation survive semantic wrapping");
    Check(arrangedDescription.find(L"伤\n害")==std::wstring::npos&&arrangedDescription.find(L"冷却时\n间")==std::wstring::npos&&
          arrangedDescription.find(L"30\n秒")==std::wstring::npos&&arrangedDescription.find(L"[冰刃 · 波动剑]")!=std::wstring::npos,
          "damage phrases, cooldown words, number units and fitting skill names remain readable");
    for(std::size_t a=0;a<arrangedDescription.size();){const auto b=arrangedDescription.find(L'\n',a);const auto n=(b==std::wstring::npos?arrangedDescription.size():b)-a;
        Check(DescriptionMeasure(nullptr,arrangedDescription.data()+a,static_cast<int>(n),nullptr)<=230,"arranged rows fit measured font width");if(b==std::wstring::npos)break;a=b+1;}
    Check(Field<int>(splitOutput.data(),0)==73&&Field<int>(splitLengths.data(),0)==91,"native splitter retains output and optional length ownership");
    const std::wstring spider=L"攻击时， 有30%的几率使敌人进入灼伤状态3秒； 灼伤状态下的敌人， 每0.5秒受到8000点伤害。(若敌人高于Lv91， 则减少进入异常状态的几率和效果； 反之， 则增加几率和效果)\n攻击灼伤状态的敌人时， 使敌人减少36000点防御力， 效果持续20秒。(最多重叠1次； 冷却时间8秒； 防御力减少效果与千蛛碎影之毒牙胸甲、 千蛛碎影之蛛网护腿、 千蛛碎影之蛛丝肩甲、 千蛛碎影之蛛刺腰带、 千蛛碎影之利齿战靴共享； 解除装备后效果消失)";
    {
        ContextScope scope(owner.data());Reset(owner.data(),nullptr);SectionScope role(Section::Description);
        SplitDescriptionFrom(splitFont.data(),spider.c_str(),180,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052);
    }
    Check(flatten(arrangedDescription)==flatten(spider),"screenshot spider belt retains every authored condition, number and shared-item name");
    for(const auto name:{L"千蛛碎影之毒牙胸甲",L"千蛛碎影之蛛网护腿",L"千蛛碎影之蛛丝肩甲",L"千蛛碎影之蛛刺腰带",L"千蛛碎影之利齿战靴"})
        Check(arrangedDescription.find(name)!=std::wstring::npos,"fitting enumerated equipment names stay on one row");
    Check(arrangedDescription.find(L"；\n")!=std::wstring::npos&&arrangedDescription.find(L"\n(最多重叠1次")!=std::wstring::npos&&
          arrangedDescription.find(L"\n\n攻击灼伤")!=std::wstring::npos&&arrangedDescription.find(L"攻击时，\n")==std::wstring::npos,
          "separate trigger groups, effects and limitations without isolating a short trigger label");
    Check(arrangedDescription.find(L"\n3秒；")==std::wstring::npos&&arrangedDescription.find(L"8000点\n伤害")==std::wstring::npos,
          "duration and damage noun do not become short isolated final rows");
    for(std::size_t a=0;a<arrangedDescription.size();){const auto b=arrangedDescription.find(L'\n',a);const auto n=(b==std::wstring::npos?arrangedDescription.size():b)-a;
        Check(DescriptionMeasure(nullptr,arrangedDescription.data()+a,static_cast<int>(n),nullptr)<=230,"screenshot rows fit the actual adapted description budget");if(b==std::wstring::npos)break;a=b+1;}
    {
        ContextScope scope(owner.data());Reset(owner.data(),nullptr);SectionScope role(Section::Description);
        SplitDescriptionFrom(splitFont.data(),source.c_str(),180,splitOutput.data(),7.25f,splitLengths.data(),image+0x30af052);
        Check(arrangedFont==splitFont.data(),"native description pre-split retains the actual producer font");
    }
    splitDescription=savedSplit;equipmentFontWidthOriginal=savedMeasure;
}

void* callbackOwner;
int* callbackExternalCursor;
int* callbackLocalCursor;
int callbackLocalEnd,callbackTailRemove,callbackCopyCalls,callbackDestroyCalls;
bool callbackUnownedBody;
std::array<int,3> callbackCalls{};
constexpr std::uintptr_t CallbackFullResult=0xf123456789abcdefULL;
CommonSpec callbackCommonSpec{};
void* __fastcall CallbackCopy(void* destination,const void* source) {
    ++callbackCopyCalls;std::memcpy(destination,source,248);return destination;
}
void __fastcall CallbackDestroy(void*) {++callbackDestroyCalls;}
void __fastcall CallbackCommonOracle(int* line,void* spec) {
    Check(line==callbackLocalCursor&&spec==callbackCommonSpec.data()&&context.capture&&
          context.capture->stage==tooltip90::Stage::Common1&&context.section==Section::Attributes,
          "real callback Common receives the actual local cursor and real phase1 spec");
    Plain(callbackOwner,(*line)++,L"callback Common data",nullptr,tooltip90::White,0,0);
}
std::uintptr_t __fastcall CallbackSpeedOracle(void* owner,int* line) {
    Check(owner==callbackOwner&&line==callbackLocalCursor&&context.capture&&
          context.capture->stage==tooltip90::Stage::Speed&&context.section==Section::Effects,
          "real callback Weapon uses local cursor under captured Speed stage");
    Plain(owner,(*line)++,L"callback native speed data",nullptr,tooltip90::Cyan,0,0);
    return CallbackFullResult;
}
bool __fastcall CallbackSpeedNotAllowed(void* equipment) {
    Check(equipment==Field<void*>(callbackOwner,1504)&&Field<int>(equipment,8)==12,
          "callback type12 reaches the real native speed qualification gate before modern producer");
    return false;
}
template<std::size_t Index> std::uintptr_t __fastcall CallbackOracle(void* owner,int* line) {
    ++callbackCalls[Index-20];
    Check(owner==callbackOwner&&line==callbackLocalCursor&&context.capture&&
          context.capture->stage==tooltip90::Stage::Native&&context.capture->cursorOwned&&
          context.capture->producer==ProducerRvas[Index]&&context.section==Section::Other,
          "CC430/CB250/CB270 originals receive exact local cursor and own actual Native callback intervals");
    Plain(owner,(*line)++,L"native callback extension",nullptr,tooltip90::White,0,0);
    if constexpr(Index==20) {
        Common(line,callbackCommonSpec.data());
        Check(Weapon(owner,line)==CallbackFullResult,"callback nested Speed preserves all 64 bits of original RAX");
        Check(context.capture&&context.capture->producer==0x30cc430&&context.section==Section::Other,
              "nested stage exit resumes actual CC430 callback rather than outer CC4D0 cursor");
        Plain(owner,(*line)++,L"resumed native callback",nullptr,tooltip90::White,0,0);
    } else if constexpr(Index==22) {
        Plain(owner,(*line)++,L"native callback trailing row",nullptr,tooltip90::White,0,0);
    }
    return CallbackFullResult;
}
char __fastcall CallbackPipelineOracle(void* owner,int* external) {
    Check(owner==callbackOwner&&external==callbackExternalCursor&&*external==0&&context.capture&&
          context.capture->producer==0x30cc4d0&&!context.capture->cursorOwned,
          "CC4D0 outer argument is external zero and is explicitly not the callback source cursor");
    int local=10;callbackLocalCursor=&local;
    if(callbackUnownedBody) {
        Plain(owner,local++,L"uncaptured outer body",nullptr,tooltip90::White,0,0);
    } else {
        Check(Produce<20>(owner,&local)==CallbackFullResult&&local==14,
              "actual CC430 wrapper preserves complete native return and nested local cursor end14");
        Check(Produce<21>(owner,&local)==CallbackFullResult&&local==15,
              "actual CB250 wrapper preserves complete native return and native local cursor end15");
        Check(Produce<22>(owner,&local)==CallbackFullResult&&local==17,
              "actual CB270 wrapper preserves complete native return and native local cursor end17");
        // 881D80 deletes only flagged native trailing rows and updates local
        // cursor to min(cursor,row.line+row.span-1) before publishing to a2.
        auto* last=Field<Byte*>(owner,1640);
        for(int i=0;i<callbackTailRemove;++i)Field<unsigned char>(last-(i+1)*248,56)=1;
        while(Field<Byte*>(owner,1640)!=Field<Byte*>(owner,1632)) {
            auto* row=Field<Byte*>(owner,1640)-248;
            if(!Field<unsigned char>(row,56))break;
            local=std::min(local,Field<int>(row,0)+Field<int>(row,216)-1);
            Field<Byte*>(owner,1640)-=248;
        }
    }
    callbackLocalEnd=local;callbackLocalCursor=nullptr;
    Check(*external==0,"native callback local cursor advancement does not modify outer CC4D0 parameter");
    *external=local; // Actual CC4D0 final write after 881D80 tail trimming.
    return 39;
}
void ActualCallbackCaptureCases() {
    const auto savedPipeline=pipeline;const auto savedCommon=common;const auto savedWeapon=weapon;
    const auto savedSpeedGate=weaponSpeedAllowed;
    const auto savedCopy=nativeRowCopy;const auto savedDestroy=nativeRowDestroy;const auto savedImage=image;
    const auto saved20=producers[20],saved21=producers[21],saved22=producers[22];
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "callback composition fixture commits only the native theme global page");
    pipeline=CallbackPipelineOracle;common=CallbackCommonOracle;weapon=CallbackSpeedOracle;
    weaponSpeedAllowed=CallbackSpeedNotAllowed;
    producers[20]=CallbackOracle<20>;producers[21]=CallbackOracle<21>;producers[22]=CallbackOracle<22>;
    nativeRowCopy=CallbackCopy;nativeRowDestroy=CallbackDestroy;plain=FakePlain;recordRows=true;
    for(const int removed:{0,1,2}) {
        Control control{};auto owner=MakeWindow(control,true);
        std::array<GeometryRow,16> rows{};
        std::array<Byte,16> equipment{};std::array<std::uintptr_t,131> vtable{};
        vtable[1040/8]=reinterpret_cast<std::uintptr_t>(FakeType);
        Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();Field<int>(equipment.data(),8)=12;
        Field<void*>(owner.data(),1504)=equipment.data();
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        callbackOwner=owner.data();callbackCommonSpec=MakeCommonSpec(owner.data(),1,0x8877665544332211ULL);
        int external=0;callbackExternalCursor=&external;callbackTailRemove=removed;callbackUnownedBody=false;
        callbackCalls={};callbackCopyCalls=callbackDestroyCalls=0;
        image=0; // Capture first; postpone actual production Compose until its source events are observed.
        Check(Pipeline(owner.data(),&external)==39&&external==17-removed&&callbackLocalEnd==17-removed&&
              callbackCalls==std::array<int,3>{1,1,1}&&RowCount(owner.data())==static_cast<std::size_t>(7-removed),
              "real Pipeline keeps external zero during callbacks and publishes actual local cursor after native tail trimming");
        Check(context.events.size()==11&&!context.capture&&!context.composed,
              "outer Pipeline suspension and callback resume create the eleven actual exclusive segments");
        const auto& outer=context.events[0];const auto& first=context.events[1];const auto& commonEvent=context.events[2];
        const auto& speedEvent=context.events[4];const auto& resumed=context.events[5];
        Check(outer.nativeStart==0&&outer.nativeEnd==0&&!outer.cursorOwned&&outer.rowBegin==0&&outer.rowEnd==0&&
              first.nativeStart==10&&first.nativeEnd==11&&first.cursorOwned&&first.rowBegin==0&&first.rowEnd==1&&
              commonEvent.nativeStart==11&&commonEvent.nativeEnd==12&&speedEvent.nativeStart==12&&speedEvent.nativeEnd==13&&
              resumed.nativeStart==13&&resumed.nativeEnd==14&&resumed.rowBegin==3&&resumed.rowEnd==4,
              "source event starts at local10 and resumes at true stage exits; external0 creates no ten-line body hole");
        Check(context.eventIds[0]==2&&context.eventIds[1]==3&&context.eventIds[2]==5&&context.eventIds[3]==6&&
              context.eventIds[4]==8&&context.events[9].nativeStart==15&&context.events[9].nativeEnd==17&&
              context.events[9].rowBegin==5&&context.events[9].rowEnd==7,
              "actual callbacks own their source rows independently of later native tail deletion");
        image=reinterpret_cast<std::uintptr_t>(allocation);
        const auto failures=layoutContractFailures;
        Compose(owner.data(),&external);
        const auto count=static_cast<std::size_t>(7-removed);
        Check(context.composed&&layoutContractFailures==failures&&RowCount(owner.data())==count&&
              callbackCopyCalls==static_cast<int>(count)&&callbackDestroyCalls==static_cast<int>(count),
              "production Compose intersects events with surviving native rows and composes only the retained objects");
        for(const auto& event:context.events)
            Check(event.rowBegin<=event.rowEnd&&event.rowEnd<=count,
                  "every real capture range is clamped to the native vector's retained prefix before strict planning");
        Check(context.events[9].rowBegin==5&&context.events[9].rowEnd==count&&
              context.events[9].nativeStart==15&&context.events[9].nativeEnd==17-removed&&context.eventIds.size()==count,
              "tail pruning intersects ownership range and callback end with actual CC4D0 published local cursor");
        int prior=-1;
        for(std::size_t i=0;i<count;++i) {
            const auto line=Field<int>(rows[i].data(),0);
            Check(line>=0&&line<=10&&line>=prior,"actual callback composition remains compact without an external-zero cursor hole");
            prior=line;
        }
        Check(external>0&&external<=11,"composed published cursor reflects compact actual body rather than fabricated Pipeline duration");
    }
    {
        Control control{};auto owner=MakeWindow(control,true);std::array<GeometryRow,4> rows{};
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        callbackOwner=owner.data();int external=0;callbackExternalCursor=&external;
        callbackUnownedBody=true;callbackCopyCalls=callbackDestroyCalls=0;
        const auto failures=layoutContractFailures;
        Check(Pipeline(owner.data(),&external)==39&&!context.composed&&external==11&&RowCount(owner.data())==1&&
              Field<int>(rows[0].data(),0)==10&&context.events.size()==1&&!context.events[0].cursorOwned&&
              layoutContractFailures==failures+1&&callbackCopyCalls==0&&callbackDestroyCalls==0,
              "body emitted only under unowned outer Pipeline event fails strict stage contract and retains native layout");
    }
    image=savedImage;pipeline=savedPipeline;common=savedCommon;weapon=savedWeapon;
    weaponSpeedAllowed=savedSpeedGate;
    nativeRowCopy=savedCopy;nativeRowDestroy=savedDestroy;
    producers[20]=saved20;producers[21]=saved21;producers[22]=saved22;
    callbackOwner=nullptr;callbackExternalCursor=callbackLocalCursor=nullptr;recordRows=false;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"callback composition theme page released");
}

unsigned legacySourceSerial;
std::size_t legacySourceCount;
int legacyNativeEnd,legacyDirectCalls;
void __fastcall LegacyIdentityPlain(void* owner,int line,const wchar_t* text,void* desc,
                                    std::uint32_t color,char flag,int special) {
    FakePlain(owner,line,text,desc,color,flag,special);
    Field<unsigned>(Field<Byte*>(owner,1640)-248,228)=legacySourceSerial++;
}
void LegacyDirectEmission(std::size_t index,void* owner,int* line) {
    ++legacyDirectCalls;
    Check(owner==callbackOwner&&line==callbackExternalCursor&&context.capture&&
          context.capture->producer==ProducerRvas[index]&&context.capture->stage==tooltip90::Stage::Native&&
          context.capture->cursorOwned&&context.section==ProducerSections[index]&&!context.composed&&
          callbackCopyCalls==0&&callbackDestroyCalls==0,
          "actual post-Pipeline Legacy producer owns its native cursor while original row vector remains uncomposed");
    Plain(owner,(*line)++,L"actual Legacy extension",nullptr,tooltip90::White,0,0);
    if(index==24) {
        GetText(1053);Plain(owner,(*line)++,L"actual Legacy mastery",nullptr,tooltip90::White,0,0);
        Check(context.sections[legacySourceSerial-2]==Section::Job&&context.sections.back()==Section::Mastery&&
              context.eventIds[legacySourceSerial-2]==context.eventIds.back(),
              "actual 867C20 Job and its emitted1053 Mastery share one real producer capture");
    }
}
template<std::size_t Index> std::uintptr_t __fastcall LegacyDirectOracle(void* owner,int* line) {
    LegacyDirectEmission(Index,owner,line);return CallbackFullResult;
}
void __fastcall LegacyVoidOracle(void* owner,int* line) {LegacyDirectEmission(25,owner,line);}
char __fastcall NestedLegacyOracle(void* owner,int* line) {
    Check(owner==callbackOwner&&line==callbackExternalCursor&&*line==0&&context.capture&&
          context.capture->producer==0x6894f60&&!context.capture->cursorOwned,
          "actual modern Legacy begins under outer generation capture and passes original cursor into Pipeline");
    Check(Pipeline(owner,line)==39&&*line==17&&RowCount(owner)==7&&!context.composed&&
          callbackCopyCalls==0&&callbackDestroyCalls==0&&context.capture&&context.capture->producer==0x6894f60,
          "nested Pipeline returns its native end17 and defers Compose until modern Legacy completes its append chain");
    auto* first=Field<Byte*>(owner,1632);
    for(std::size_t i=0;i<7;++i)
        Check(Field<int>(first+i*248,0)==10+static_cast<int>(i)&&Field<int>(first+i*248,216)==1&&
              Field<float>(first+i*248,124)==0.0f&&Field<unsigned>(first+i*248,228)==i,
              "inner Pipeline leaves native line, span, order and geometry-cache state intact for subsequent Legacy consumers");
    Check(Produce<24>(owner,line)==CallbackFullResult,"post-Pipeline 867C20 preserves complete original RAX");
    Check(Produce<25>(owner,line)==0,"actual void 866E60 wrapper forwards emission and supplies defined zero adapter return");
    Check(Produce<26>(owner,line)==CallbackFullResult,"post-Pipeline 84F2B0 preserves complete original RAX");
    Check(Produce<27>(owner,line)==CallbackFullResult,"post-Pipeline 866FC0 preserves complete original RAX");
    legacySourceCount=RowCount(owner);legacyNativeEnd=*line;
    Check(legacyDirectCalls==4&&!context.composed&&callbackCopyCalls==0&&callbackDestroyCalls==0&&
          context.capture&&context.capture->producer==0x6894f60,
          "all four real Legacy append readers finish before any composition or native vector replacement");
    for(std::size_t i=0;i<legacySourceCount;++i) {
        const auto eventID=context.eventIds[i];
        Check(eventID&&eventID<=context.events.size()&&context.events[eventID-1].cursorOwned&&
              context.events[eventID-1].producer!=0x6894f60&&context.events[eventID-1].producer!=0x30cc4d0,
              "each actual source row has its producer capture rather than an unowned outer Legacy or Pipeline event");
    }
    return 61;
}
void NestedLegacyPipelineCases() {
    const auto savedLegacy=legacy;const auto savedPipeline=pipeline;const auto savedCommon=common;const auto savedWeapon=weapon;
    const auto savedSpeedGate=weaponSpeedAllowed;const auto savedPlain=plain;
    const auto savedCopy=nativeRowCopy;const auto savedDestroy=nativeRowDestroy;const auto savedImage=image;
    const auto saved20=producers[20],saved21=producers[21],saved22=producers[22];
    const auto saved24=producers[24],saved25=producers[25],saved26=producers[26],saved27=producers[27];
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "nested Legacy fixture commits only required native theme global page");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    legacy=NestedLegacyOracle;pipeline=CallbackPipelineOracle;common=CallbackCommonOracle;weapon=CallbackSpeedOracle;
    weaponSpeedAllowed=CallbackSpeedNotAllowed;plain=LegacyIdentityPlain;
    producers[20]=CallbackOracle<20>;producers[21]=CallbackOracle<21>;producers[22]=CallbackOracle<22>;
    producers[24]=LegacyDirectOracle<24>;producers[25]=reinterpret_cast<ProduceFn>(LegacyVoidOracle);
    producers[26]=LegacyDirectOracle<26>;producers[27]=LegacyDirectOracle<27>;
    nativeRowCopy=CallbackCopy;nativeRowDestroy=CallbackDestroy;recordRows=true;
    Control control{};auto owner=MakeWindow(control,true);std::array<GeometryRow,24> rows{};
    std::array<Byte,16> equipment{};std::array<std::uintptr_t,131> vtable{};
    vtable[1040/8]=reinterpret_cast<std::uintptr_t>(FakeType);
    Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();Field<int>(equipment.data(),8)=12;
    Field<void*>(owner.data(),1504)=equipment.data();
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);
        Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        callbackOwner=owner.data();callbackCommonSpec=MakeCommonSpec(owner.data(),1,0x8877665544332211ULL);
        int line=0;callbackExternalCursor=&line;callbackTailRemove=0;callbackUnownedBody=false;
        callbackCalls={};callbackCopyCalls=callbackDestroyCalls=0;
        legacySourceSerial=0;legacySourceCount=0;legacyDirectCalls=0;legacyNativeEnd=0;
        const auto failures=layoutContractFailures;
        Check(Legacy(owner.data(),&line)==61&&context.composed&&!context.capture&&layoutContractFailures==failures&&
              legacySourceCount==legacySourceSerial&&RowCount(owner.data())==legacySourceCount&&
              callbackCopyCalls==static_cast<int>(legacySourceCount)&&callbackDestroyCalls==static_cast<int>(legacySourceCount),
              "outermost actual Legacy composes exactly once after all native append output without losing source rows");
        std::vector<bool> seen(legacySourceCount,false);
        for(std::size_t i=0;i<RowCount(owner.data());++i) {
            const auto identity=Field<unsigned>(rows[i].data(),228);
            Check(identity<seen.size()&&!seen[identity],"outer composition preserves every actual source identity once despite metadata reordering");
            seen[identity]=true;
            const auto eventID=context.eventIds[i];
            Check(eventID&&eventID<=context.events.size()&&context.events[eventID-1].cursorOwned,
                  "all final Legacy rows retain actual producer event ownership after composition");
            Check(Field<float>(rows[i].data(),124)==-1.0f,"geometry caches are invalidated only after complete outer generation finishes");
        }
        Check(std::all_of(seen.begin(),seen.end(),[](bool value){return value;})&&line>0&&line<legacyNativeEnd,
              "complete modern Legacy result publishes compact final end while retaining all registered source rows");
    }
    image=savedImage;legacy=savedLegacy;pipeline=savedPipeline;common=savedCommon;weapon=savedWeapon;
    weaponSpeedAllowed=savedSpeedGate;plain=savedPlain;nativeRowCopy=savedCopy;nativeRowDestroy=savedDestroy;
    producers[20]=saved20;producers[21]=saved21;producers[22]=saved22;
    producers[24]=saved24;producers[25]=saved25;producers[26]=saved26;producers[27]=saved27;
    callbackOwner=nullptr;callbackExternalCursor=callbackLocalCursor=nullptr;recordRows=false;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"nested Legacy theme global page released");
}

enum class TypeExtraMode { Extra, NativeEmpty, Early21088, Foreign };
TypeExtraMode typeExtraMode;
void* typeExtraOwner;void* typeForeignOwner;int* typeExtraLine;
void* typeExpectedDescriptor;Section typeExpectedSection;
std::array<Byte,64> typeExtraPayload{};
int typeExtraWrapCalls;
std::uintptr_t __fastcall TypeExtraRichWrapOracle(void* owner,int* line,void* payload,void* desc) {
    ++typeExtraWrapCalls;
    Check(owner==typeExtraOwner&&line==typeExtraLine&&payload==typeExtraPayload.data()&&desc==typeExpectedDescriptor&&
          context.section==typeExpectedSection,
          "C1280 RichWrap original receives identical payload/cursor and correct role/descriptor before native pre-split");
    if(Active(owner))Check(context.emissionDepth==1&&Field<float>(desc,4)==230.0f&&
                          Field<unsigned char>(desc,10)==(typeExpectedSection==Section::Type||typeExpectedSection==Section::Effects?2:0),
                          "native pre-split sees persistent left230 for Job/Requirement and original right alignment for unrelated rows");
    else Check(!context.originalTypeProducer&&!context.capture&&desc==reinterpret_cast<void*>(image+DescriptorRvas[1])&&
               Field<float>(desc,4)==180.0f,"foreign native RichWrap does not inherit type scope, capture or descriptor adaptation");
    Plain(owner,(*line)++,L"native extra fragment",desc,0xff123456,0,0);
    Plain(owner,(*line)++,L"native extra continuation",desc,0xff123456,0,0);
    return CallbackFullResult;
}
std::uintptr_t __fastcall TypeExtraProducerOracle(void* owner,int* line) {
    Check(owner==typeExtraOwner&&line==typeExtraLine,"C1280 original producer receives exact original owner and line pointer");
    auto* left=reinterpret_cast<void*>(image+DescriptorRvas[0]);
    auto* right=reinterpret_cast<void*>(image+DescriptorRvas[1]);
    if(typeExtraMode==TypeExtraMode::Foreign) {
        Check(!Active()&&!context.originalTypeProducer,"foreign C1280 original cannot acquire native type scope");
        typeExpectedSection=Section::Other;typeExpectedDescriptor=right;
        Check(RichWrapFrom(owner,line,typeExtraPayload.data(),right,image+0x30c2276)==CallbackFullResult,
              "foreign exact C1280 return site preserves original RichWrap result");
        return CallbackFullResult;
    }
    Check(Active(owner)&&context.originalTypeProducer&&context.section==Section::Type&&context.capture&&
          context.capture->producer==0x30c1280,"only actual Produce2 original path arms native type scope");
    Check(!context.typeLabelEmitted,"original Type scope clears inherited label evidence before its actual native call");
    if(typeExtraMode==TypeExtraMode::NativeEmpty) {
        auto* record=QualificationRecord(Field<void*>(owner,1504));
        Check(Field<unsigned char>(record,7354)!=0,"native record7354 branch returns the record without any label output");
        return reinterpret_cast<std::uintptr_t>(record);
    }
    if(typeExtraMode==TypeExtraMode::Early21088) {
        auto* record=QualificationRecord(Field<void*>(owner,1504));
        Check(!Field<unsigned char>(record,7354)&&Field<int>(record,2000)>0,
              "early21088 models the native mode gate only after valid record and modern extra eligibility");
        const auto originalLine=*line;const auto eventID=context.capture->eventId;
        GetText(21088);
        Check(EmittedSection()==Section::Requirement,"C1280 exact early21088 native consumer classifies its real Requirement row");
        Plain(owner,*line,L"native early requirement",left,0xff123456,3,19);
        Check(seenDescriptor==equipmentDescriptors[0].data()&&seenColor==0xff123456&&seenFlag==3&&seenSpecial==19&&
              seenLine==originalLine&&*line==originalLine&&context.sections.back()==Section::Requirement&&context.typeLabelEmitted&&
              context.capture->eventId==eventID&&context.capture->stage==tooltip90::Stage::Native,
              "Plain21088 emits the original line first, retains parameters, and marks its real parent without a nested event");
        ++*line;
        return CallbackFullResult;
    }
    auto* parent=context.capture;const auto firstEvent=parent->eventId;
    typeExpectedSection=Section::Job;typeExpectedDescriptor=equipmentDescriptors[0].data();
    for(const auto caller:{image+0x30c2276,image+0x30c241f}) {
        Check(RichWrapFrom(owner,line,typeExtraPayload.data(),right,caller)==CallbackFullResult&&
              context.capture==parent&&parent->eventId==firstEvent&&context.section==Section::Type,
              "both exact C1280 Job callers preserve full return and remain owned by their actual parent event");
    }
    typeExpectedSection=Section::Requirement;
    Check(RichWrapFrom(owner,line,typeExtraPayload.data(),right,image+0x30c2795)==CallbackFullResult&&
          context.capture==parent&&parent->eventId!=firstEvent&&context.section==Section::Type,
          "exact C1280 Requirement caller owns actual wrapping cursor and then resumes its Type parent");
    typeExpectedSection=Section::Type;typeExpectedDescriptor=equipmentDescriptors[1].data();
    Check(RichWrapFrom(owner,line,typeExtraPayload.data(),right,image+0x30c2277)==CallbackFullResult,
          "adjacent unrelated C1280 return site retains original Type role and right descriptor");
    const auto before=context;int foreignLine=100;
    typeExtraOwner=typeForeignOwner;typeExtraLine=&foreignLine;
    typeExpectedSection=Section::Other;typeExpectedDescriptor=right;
    Check(RichWrapFrom(typeForeignOwner,&foreignLine,typeExtraPayload.data(),right,image+0x30c2276)==CallbackFullResult&&foreignLine==102,
          "foreign exact caller nested inside original Type preserves its own cursor and full native return");
    RestoredEquipment(before);
    Check(context.originalTypeProducer&&context.capture==parent&&*line==18,
          "foreign native split restores live original Type gate and parent capture without claiming parent output");
    typeExtraOwner=owner;typeExtraLine=line;typeExpectedSection=Section::Type;typeExpectedDescriptor=equipmentDescriptors[1].data();
    return CallbackFullResult;
}
float typeWidthNative;
int typeWidthCalls,typeWidthLogs;
void* typeWidthFont;const wchar_t* typeWidthText;int typeWidthLength;void* typeWidthDesc;
std::array<char,700> typeWidthLog{};
float __fastcall TypeWidthOracle(void* font,const wchar_t* text,int length,void* desc) {
    ++typeWidthCalls;
    Check(font==typeWidthFont&&text==typeWidthText&&length==typeWidthLength&&desc==typeWidthDesc,
          "real width adapter forwards every native measurement argument exactly once");
    return typeWidthNative;
}
void NativeTypeWidthCases(void* owner,void* foreign,Byte* allocation) {
    const auto savedOriginal=equipmentFontWidthOriginal;
    const auto before=context;
    auto* shared=allocation+DescriptorRvas[1];std::array<Byte,120> originalShared{};
    std::memcpy(originalShared.data(),shared,120);
    std::array<Byte,8> font{},otherFont{},desc{};
    Field<void*>(shared,16)=font.data();
    equipmentFontWidthOriginal=TypeWidthOracle;
    const wchar_t* const text=L"native type width";
    typeWidthCalls=0;context.originalTypeProducer=true;
    auto measure=[&](float width,void* nativeFont,int length,void* nativeDesc,std::uintptr_t caller) {
        typeWidthNative=width;typeWidthFont=nativeFont;typeWidthText=text;typeWidthLength=length;typeWidthDesc=nativeDesc;
        std::array<Byte,120> sharedBefore{};std::memcpy(sharedBefore.data(),shared,120);
        const auto calls=typeWidthCalls;
        const float result=EquipmentFontWidthFrom(nativeFont,text,length,nativeDesc,caller);
        Check(typeWidthCalls==calls+1, "adapter performs one source measurement");
        Check(std::memcmp(sharedBefore.data(),shared,120)==0,
              "local width comparison preserves every shared descriptor byte including threshold and borrowed font");
        return result;
    };
    for(const float threshold:{177.0f,180.0f}) {
        Field<float>(shared,4)=threshold;
        for(const float width:{0.0f,176.0f,177.0f,178.0f,229.0f,230.0f,231.0f}) {
            const float result=measure(width,font.data(),-1,nullptr,image+0x30c21e9);
            Check(result==width-(230.0f-threshold)&&(result>threshold)==(width>230.0f),
                  "exact C1280 preflush compare is equivalent to W>230 across both native thresholds and boundary widths");
            if(width==0.0f)Check(result<0.0f,"local comparison translation does not clamp a small native width");
        }
    }
    const auto unadapted=[&](void* nativeFont,int length,void* nativeDesc,std::uintptr_t caller) {
        Check(measure(231.0f,nativeFont,length,nativeDesc,caller)==231.0f,
              "unmatched adapter eligibility forwards the complete original measurement unchanged");
    };
    context.originalTypeProducer=false;unadapted(font.data(),-1,nullptr,image+0x30c21e9);
    context.originalTypeProducer=true;context.equipment=false;unadapted(font.data(),-1,nullptr,image+0x30c21e9);
    context.equipment=before.equipment;
    {
        OwnerScope foreignScope(foreign);unadapted(font.data(),-1,nullptr,image+0x30c21e9);
    }
    Check(context.originalTypeProducer&&Active(owner),"foreign width measurement restores the live original Type scope");
    unadapted(font.data(),-1,nullptr,image+0x30c21e8);
    unadapted(font.data(),-1,nullptr,image+0x30c21ea);
    unadapted(otherFont.data(),-1,nullptr,image+0x30c21e9);
    unadapted(font.data(),0,nullptr,image+0x30c21e9);
    unadapted(font.data(),16,nullptr,image+0x30c21e9);
    unadapted(font.data(),-1,desc.data(),image+0x30c21e9);
    for(const float threshold:{176.0f,178.0f,230.0f}) {
        Field<float>(shared,4)=threshold;unadapted(font.data(),-1,nullptr,image+0x30c21e9);
    }
    Field<float>(shared,4)=180.0f;
    for(const float width:{std::numeric_limits<float>::infinity(),-std::numeric_limits<float>::infinity(),
                           std::numeric_limits<float>::quiet_NaN()}) {
        const float result=measure(width,font.data(),-1,nullptr,image+0x30c21e9);
        Check((std::isnan(width)&&std::isnan(result)) || result==width,
              "nonfinite native measurement remains unchanged and is traced without comparison arithmetic");
    }
    context=before;std::memcpy(shared,originalShared.data(),120);RestoredEquipment(before);
    equipmentFontWidthOriginal=savedOriginal;
}
void NativeTypeExtraCases() {
    const auto savedImage=image;const auto savedProducer=producers[2];const auto savedRichWrap=richWrap;
    const auto savedPlain=plain;const auto savedText=getText;
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xf1c1000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xf1c0000,0x1000,MEM_COMMIT,PAGE_READWRITE)&&
          VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE),
          "C1280 fixture commits only native theme and descriptor pages");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    for(std::size_t i=0;i<3;++i) {
        auto* desc=allocation+DescriptorRvas[i];Field<float>(desc,4)=180;
        Field<unsigned char>(desc,10)=i==1?2:i==2?1:0;
    }
    std::array<Byte,120> leftBefore{},rightBefore{};
    std::memcpy(leftBefore.data(),allocation+DescriptorRvas[0],120);std::memcpy(rightBefore.data(),allocation+DescriptorRvas[1],120);
    typeExtraPayload={};std::memcpy(typeExtraPayload.data(),L"native",7*sizeof(wchar_t));
    Field<std::uint64_t>(typeExtraPayload.data(),16)=6;Field<std::uint64_t>(typeExtraPayload.data(),24)=7;
    const auto payloadBefore=typeExtraPayload;
    producers[2]=TypeExtraProducerOracle;richWrap=TypeExtraRichWrapOracle;plain=FakePlain;getText=FakeText;recordRows=true;
    Control control{},foreignControl{};auto owner=MakeWindow(control,true),foreign=MakeWindow(foreignControl,true);
    typeForeignOwner=foreign.data();
    std::array<GeometryRow,32> rows{},foreignRows{};
    std::array<Byte,16> equipment{};std::array<std::uintptr_t,127> vtable{};std::array<Byte,8000> record{};
    vtable[1008/8]=reinterpret_cast<std::uintptr_t>(QualificationRecord);
    Field<std::uintptr_t*>(equipment.data(),0)=vtable.data();Field<Byte*>(equipment.data(),8)=record.data();
    Field<void*>(owner.data(),1504)=equipment.data();
    SetGeometryVector(foreign.data()+1632,foreignRows.front().data(),0,248);
    Field<Byte*>(foreign.data(),1648)=foreignRows.front().data()+sizeof(foreignRows);
    {
        ContextScope scope(owner.data());reset=FakeReset;Reset(owner.data(),nullptr);
        SetGeometryVector(owner.data()+1632,rows.front().data(),0,248);Field<Byte*>(owner.data(),1648)=rows.front().data()+sizeof(rows);
        context.section=Section::Effects;context.stringId=30231;context.baseCandidate=true;context.typeLabelEmitted=true;
        typeExtraOwner=owner.data();int line=10;typeExtraLine=&line;typeExtraWrapCalls=0;
        // Real modern-extra eligibility enters the original producer; no made-up fallback or direct scope is needed.
        Field<int>(record.data(),2000)=1;typeExtraMode=TypeExtraMode::Extra;
        Check(Produce<2>(owner.data(),&line)==CallbackFullResult&&line==18&&typeExtraWrapCalls==5&&RowCount(owner.data())==8,
              "real C1280 extra qualification calls original once and retains all native wrapped fragments");
        Check(context.sections==std::vector<Section>{Section::Job,Section::Job,Section::Job,Section::Job,
              Section::Requirement,Section::Requirement,Section::Type,Section::Type}&&
              context.eventIds==std::vector<unsigned>{1,1,1,1,2,2,3,3}&&context.events.size()==3,
              "actual Plain MarkAdded receives pre-split role and exclusive parent/Requirement/resumed-parent ownership");
        Check(context.events[0].nativeStart==10&&context.events[0].nativeEnd==14&&context.events[0].rowBegin==0&&context.events[0].rowEnd==4&&
              context.events[1].stage==tooltip90::Stage::Requirement&&context.events[1].producer==0x30c1280&&
              context.events[1].nativeStart==14&&context.events[1].nativeEnd==16&&context.events[1].rowBegin==4&&context.events[1].rowEnd==6&&
              context.events[2].nativeStart==16&&context.events[2].nativeEnd==18&&context.events[2].rowBegin==6&&context.events[2].rowEnd==8,
              "Requirement uses real two-line wrapping cursor and does not claim any Job or subsequent native Type row");
        Check(!context.originalTypeProducer&&context.typeLabelEmitted&&!context.capture&&context.section==Section::Effects&&context.stringId==30231&&context.baseCandidate,
              "Produce2 restores enclosing original-type gate, section and pending Base state");
        const auto eventCount=context.events.size();typeExpectedSection=Section::Effects;typeExpectedDescriptor=equipmentDescriptors[1].data();
        Check(RichWrapFrom(owner.data(),&line,typeExtraPayload.data(),allocation+DescriptorRvas[1],image+0x30c2795)==CallbackFullResult&&
              context.events.size()==eventCount&&context.sections.back()==Section::Effects,
              "exact Requirement caller outside original Type scope cannot misclassify an ordinary equipment producer");
        const auto before=context;typeExtraMode=TypeExtraMode::Foreign;typeExtraOwner=foreign.data();
        Check(Produce<2>(foreign.data(),&line)==CallbackFullResult,"foreign original C1280 preserves complete native return");
        RestoredEquipment(before);typeExtraOwner=owner.data();
        Field<unsigned char>(record.data(),7354)=1;typeExtraMode=TypeExtraMode::NativeEmpty;
        const auto emptyRows=RowCount(owner.data());const auto emptyCursor=line;const auto emptyEvents=context.events.size();
        Check(Produce<2>(owner.data(),&line)==reinterpret_cast<std::uintptr_t>(record.data())&&
              RowCount(owner.data())==emptyRows&&line==emptyCursor&&context.events.size()==emptyEvents+1&&
              context.events.back().rowBegin==emptyRows&&context.events.back().rowEnd==emptyRows&&
              context.events.back().nativeStart==emptyCursor&&context.events.back().nativeEnd==emptyCursor&&
              context.events.back().stage==tooltip90::Stage::Native&&context.typeLabelEmitted&&!context.originalTypeProducer,
              "real record7354 early return emits no rows or cursor advance and restores inherited label evidence");
        Field<unsigned char>(record.data(),7354)=0;typeExtraMode=TypeExtraMode::Early21088;
        for(const bool inheritedLabel:{false,true}) {
            context.typeLabelEmitted=inheritedLabel;
            const auto earlyRows=RowCount(owner.data());const auto earlyCursor=line;const auto earlyEvents=context.events.size();
            Check(Produce<2>(owner.data(),&line)==CallbackFullResult&&RowCount(owner.data())==earlyRows+1&&line==earlyCursor+1&&
                  context.events.size()==earlyEvents+1&&context.sections.back()==Section::Requirement&&
                  !context.originalTypeProducer&&context.typeLabelEmitted==inheritedLabel&&!context.capture,
                  "mode-gated native21088 emits one real row and restores both previous original Type and label flags");
            const auto eventID=context.eventIds.back();const auto& event=context.events.at(eventID-1);
            tooltip90::RowSpec rowSpec{context.sections.back(),Field<int>(rows[earlyRows].data(),0),
                Field<int>(rows[earlyRows].data(),216),false,0,0,context.events.at(eventID-1).stage,eventID};
            Check(eventID==earlyEvents+1&&event.stage==tooltip90::Stage::Requirement&&event.producer==0x30c1280&&event.cursorOwned&&
                  event.rowBegin==earlyRows&&event.rowEnd==earlyRows+1&&event.nativeStart==earlyCursor&&event.nativeEnd==earlyCursor+1&&
                  rowSpec.nativeLine==earlyCursor&&rowSpec.actualStage==tooltip90::Stage::Requirement,
                  "21088 retags its complete parent event after native ++, and Compose RowSpec derives actual Requirement stage from it");
        }
        {
            SectionScope ordinaryType(Section::Type);GetText(21088);
            Check(EmittedSection()==Section::Type,"same21088 ID outside original C1280 remains native Type");
            Plain(owner.data(),line++,L"other producer21088",allocation+DescriptorRvas[0],0xff123456,3,19);
            Check(context.sections.back()==Section::Type&&context.typeLabelEmitted,
                  "actual other-producer Plain21088 remains Type and cannot alter enclosing label evidence");
        }
        context.onlySpeed=true;const auto wraps=typeExtraWrapCalls;const auto cursor=line;const auto count=RowCount(owner.data());
        Check(RichWrapFrom(owner.data(),&line,typeExtraPayload.data(),allocation+DescriptorRvas[1],image+0x30c2795)==0&&
              typeExtraWrapCalls==wraps&&line==cursor&&RowCount(owner.data())==count,
              "native speed-only gate suppresses RichWrap before caller classification without advancing cursor");
        context.onlySpeed=false;
        NativeTypeWidthCases(owner.data(),foreign.data(),allocation);
    }
    Check(typeExtraPayload==payloadBefore&&std::memcmp(leftBefore.data(),allocation+DescriptorRvas[0],120)==0&&
          std::memcmp(rightBefore.data(),allocation+DescriptorRvas[1],120)==0,
          "C1280 adaptations retain payload contents and every original shared descriptor byte");
    image=savedImage;producers[2]=savedProducer;richWrap=savedRichWrap;plain=savedPlain;getText=savedText;recordRows=false;
    typeExtraOwner=typeForeignOwner=nullptr;typeExtraLine=nullptr;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"native Type fixture pages released");
}
}
int main() {
    reset = FakeReset; mask = FakeMask; palette = FakePalette;
    pipeline = FakeGenerator; ordinary = FakeGenerator; legacy = FakeGenerator;
    plain = FakePlain; wrap = FakeWrap; rich = FakeRich; richWrap = FakeRichWrap;
    commit = FakeCommit; fame = FakeFame;
    Control ordinaryControl{}, equipmentControl{};
    auto ordinaryWindow = MakeWindow(ordinaryControl, false);
    auto equipmentWindow = MakeWindow(equipmentControl, true);
    std::array<Byte, 120> desc{};
    Field<float>(desc.data(), 4) = 312;
    Field<void*>(desc.data(), 48) = reinterpret_cast<void*>(0xabcdef);
    const auto originalDescriptor = desc;
    int line = 27;
    {
        ContextScope scope(ordinaryWindow.data());
        Check(Reset(ordinaryWindow.data(), nullptr) == 37 && resetCalls == 1, "ordinary reset return preserved");
        Check(!Active() && Field<float>(ordinaryWindow.data(), 1436) == 98, "ordinary item does not enter policy");
        const auto before = ordinaryWindow;
        Check(Palette(0) == 0xff2468ac && Mask(1) == 17 && Mask(2) == 17,
              "ordinary palette and native mask preserved");
        Check(Pipeline(ordinaryWindow.data(), &line) == 39 && line == 27 && seenLinePointer == &line,
              "ordinary generator keeps original line pointer/value and return");
        Normalize(ordinaryWindow.data());
        Check(ordinaryWindow == before, "ordinary window bytes preserved by normalization");
        Fame(ordinaryWindow.data(), nullptr);
        Check(fameCalls == 1, "ordinary fame producer is forwarded");
    }
    Check(!Active(), "ordinary context restores previous inactive context");
    {
        ContextScope scope(equipmentWindow.data());
        Check(!Active(), "new scope waits for actual reset-derived equipment classification");
        Reset(equipmentWindow.data(), nullptr);
        Check(Active(equipmentWindow.data()) && !Active(ordinaryWindow.data()), "policy belongs to current equipment window");
        Check(Field<float>(equipmentWindow.data(), 1436) == tooltip90::Pitch, "equipment pitch applied");
        const int masksBefore = maskCalls;
        Check(Mask(1) == 0 && Mask(2) == 0 && maskCalls == masksBefore, "equipment mask skips only two closed filters");
        Check(Mask(0xffff) == 43 && maskCalls == masksBefore + 1, "full modern callback mask preserved");
        Check(Palette(0) == tooltip90::White && Palette(5)==tooltip90::Green && Palette(42) == 0xff2468ac, "equipment closed role palette only");
        Check(Mask(0x12340001) == 17 && seenMask == 0x12340001,
              "mask retains high word and does not mistake high-word flags for bit1 filter");
        Plain(equipmentWindow.data(), line, L"left", desc.data(), 0xff102030, 6, 48);
        Check(seenLine == 27 && wcscmp(seenText, L"left") == 0 && seenFlag == 6 && seenSpecial == 48,
              "plain text, line, flag and special height passed unchanged");
        Check(seenColor == 0xff102030 && seenDescriptor == desc.data() && desc == originalDescriptor,
              "plain native color, descriptor address/font/width/alignment/ownership preserved");
        Plain(equipmentWindow.data(), line, L"compare", desc.data(), 0xff405060, 7, 30);
        Check(seenLine == 27 && line == 27 && seenColor == 0xff405060, "comparison shares native line, no inserted renumbering");
        Wrap(equipmentWindow.data(), &line, L"wrapped", desc.data(), 0xff708090);
        Check(seenLinePointer == &line && line == 27 && seenColor == 0xff708090, "wrapped producer retains native line pointer and color");
        std::array<Byte, 248> row{};
        Field<std::uint64_t>(row.data(), 40) = 3;
        Check(Rich(equipmentWindow.data(), line, row.data(), desc.data()) == richResult && seenLine == 27,
              "rich comparison same line and original return retained");
        Check(RichWrap(equipmentWindow.data(), &line, row.data(), desc.data()) == richResult && seenLinePointer == &line,
              "rich wrap pointer and return retained");
        Check(desc == originalDescriptor && seenDescriptor == desc.data(), "all producer descriptor bytes remain native");
        const int plainBefore = plainCalls, wrapBefore = wrapCalls, richBefore = richCalls, richWrapBefore = richWrapCalls;
        const wchar_t* fameText = L"冒险家名望：123";
        Plain(equipmentWindow.data(), line, fameText, desc.data(), 1, 0, 0);
        Wrap(equipmentWindow.data(), &line, fameText, desc.data(), 1);
        Field<const wchar_t*>(row.data(), 24) = fameText;
        Field<std::uint64_t>(row.data(), 48) = 32;
        Check(Rich(equipmentWindow.data(), line, row.data(), desc.data()) == 0,
              "active rich fame field removed with native suppression return");
        std::array<Byte, 32> payload{};
        Field<const wchar_t*>(payload.data(), 0) = fameText;
        Field<std::uint64_t>(payload.data(), 24) = 32;
        Check(RichWrap(equipmentWindow.data(), &line, payload.data(), desc.data()) == 0,
              "active rich-wrapped fame field removed with native suppression return");
        Check(plainCalls == plainBefore && wrapCalls == wrapBefore && richCalls == richBefore && richWrapCalls == richWrapBefore
              && line == 27, "fame filter never calls producers or advances native shared line");
        Plain(equipmentWindow.data(), line, L"冒险家名望之戒", desc.data(), 1, 0, 0);
        Plain(equipmentWindow.data(), line, L"说明提到冒险家名望123", desc.data(), 1, 0, 0);
        Check(plainCalls == plainBefore + 2, "equipment names and prose mentioning fame reach native producer");
        Plain(ordinaryWindow.data(), line, fameText, desc.data(), 1, 0, 0);
        Wrap(ordinaryWindow.data(), &line, fameText, desc.data(), 1);
        Check(Rich(ordinaryWindow.data(), line, row.data(), desc.data()) == richResult
              && RichWrap(ordinaryWindow.data(), &line, payload.data(), desc.data()) == richResult,
              "foreign owner rich fame lines bypass current equipment policy");
        Check(plainCalls == plainBefore + 3 && wrapCalls == wrapBefore + 1,
              "foreign owner plain/wrapped fame lines bypass current equipment policy");
        context.title = true; context.titleEmitted = false;
        Plain(equipmentWindow.data(), line, L"", desc.data(), 1, 0, 0);
        Check(seenIndent == 3 && !context.titleEmitted, "empty title row does not consume indentation");
        Plain(equipmentWindow.data(), line, L"name", desc.data(), 1, 0, 0);
        Check(seenIndent == 7 && context.titleEmitted && Field<int>(equipmentWindow.data(), 2232) == 3,
              "first actual title line indents temporarily and restores owner");
        Plain(equipmentWindow.data(), line, L"rarity", desc.data(), 1, 0, 0);
        Check(seenIndent == 3, "title indentation applies once");
        Fame(equipmentWindow.data(), nullptr);
        Check(fameCalls == 1, "equipment fame producer omitted only in active policy");
        Fame(ordinaryWindow.data(), nullptr);
        Check(fameCalls == 2, "foreign owner fame producer retains native behavior");
        {
            ContextScope nested(ordinaryWindow.data());
            Reset(ordinaryWindow.data(), nullptr);
            Check(!Active(), "nested ordinary item does not inherit equipment policy");
        }
        Check(Active(equipmentWindow.data()), "nested scope restores enclosing equipment context");
    }
    Check(!Active(), "equipment scope restores inactive context");
    SemanticEmissionCases();
    ClassicMetadataTextCases();
    TitlePixelConsumerCases();
    HeaderSeparatorConsumerCases();
    WeaponCases();
    ForeignNestedGlobalCases();
    ParserControlFlowCases();
    GeometryControlFlowCases();
    StackedAndTreeGeometryCases();
    TotalWidthControlFlowCases();
    ModernQualityAndQualificationCases();
    HeaderNoticeCallbackCases();
    LegacyJobAlignmentConsumerCases();
    JobPlainNativeWrapCases();
    LevelPlainNativeWrapCases();
    StageWrapperCases();
    DescriptionReadingCases();
    ActualCallbackCaptureCases();
    NestedLegacyPipelineCases();
    NativeTypeExtraCases();
    std::printf("PASS context: %d checks, real native wrappers with synthetic producers; no DFO execution\n", checks);
}
