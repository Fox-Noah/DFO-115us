// Compile the production Compose implementation into this isolated process.
// Native copy/destruction are replaced by an independent ownership oracle;
// InstallTooltip90 and all DFO native functions are never called.
#include "../native_hooks.cpp"
#include <cstdlib>
#include <stdexcept>
#include <string>
#include <unordered_set>

void Tooltip90Log(const char*, const char*) {}

namespace {
using RawRow = std::array<Byte,248>;
int checks, copyCalls, failCopyAt, oldDestroyed, heightCalls, commitCalls;
Byte* oldBegin;
Byte* oldEnd;
std::unordered_set<void*> textHeaps, spanHeaps;
struct Attachment { int references{1}; unsigned identity{0x76543210}; };

void Check(bool condition,const char* message) {
    ++checks;
    if(!condition){std::printf("FAIL composition: %s\n",message);std::exit(1);}
}
void SetText(void* row,std::size_t offset,const std::wstring& value) {
    Field<std::uint64_t>(row,offset+16)=value.size();
    if(value.size()<8) {
        Field<std::uint64_t>(row,offset+24)=7;
        std::memcpy(static_cast<Byte*>(row)+offset,value.c_str(),(value.size()+1)*sizeof(wchar_t));
    } else {
        auto* text=new wchar_t[value.size()+1];
        std::memcpy(text,value.c_str(),(value.size()+1)*sizeof(wchar_t));
        Field<wchar_t*>(row,offset)=text;
        Field<std::uint64_t>(row,offset+24)=value.size();
        textHeaps.insert(text);
    }
}
std::wstring ReadText(void* row,std::size_t offset) {
    const auto length=Field<std::uint64_t>(row,offset+16);
    const auto* text=Field<std::uint64_t>(row,offset+24)<8
        ? reinterpret_cast<const wchar_t*>(static_cast<Byte*>(row)+offset)
        : Field<const wchar_t*>(row,offset);
    return std::wstring(text,static_cast<std::size_t>(length));
}
void FreeText(void* row,std::size_t offset) {
    if(Field<std::uint64_t>(row,offset+24)>=8) {
        auto* text=Field<wchar_t*>(row,offset);
        Check(textHeaps.erase(text)==1,"text freed twice or outside oracle ownership");
        delete[] text;
    }
}
void SetSpans(void* row,const std::vector<std::uint32_t>& colors) {
    if(colors.empty()) return;
    auto* spans=new Byte[28*colors.size()]{};
    for(std::size_t i=0;i<colors.size();++i) {
        Field<unsigned>(spans+i*28,0)=static_cast<unsigned>(i*3);
        Field<unsigned>(spans+i*28,4)=3;
        Field<std::uint32_t>(spans+i*28,8)=colors[i];
        Field<std::uint64_t>(spans+i*28,12)=0x1234567800000000ULL+i;
        Field<unsigned>(spans+i*28,20)=colors[i];
        Field<unsigned>(spans+i*28,24)=0xface0000+static_cast<unsigned>(i);
    }
    Field<Byte*>(row,96)=spans;
    Field<Byte*>(row,104)=spans+28*colors.size();
    Field<Byte*>(row,112)=spans+28*colors.size();
    spanHeaps.insert(spans);
}
void* __fastcall OracleCopy(void* destination,const void* source) {
    if(++copyCalls==failCopyAt) throw std::runtime_error("injected native copy failure");
    auto* original=const_cast<void*>(source);
    std::memcpy(destination,source,248);
    SetText(destination,24,ReadText(original,24));
    SetText(destination,168,ReadText(original,168));
    auto* first=Field<Byte*>(original,96);
    auto* last=Field<Byte*>(original,104);
    if(first) {
        auto* copy=new Byte[last-first];
        std::memcpy(copy,first,static_cast<std::size_t>(last-first));
        Field<Byte*>(destination,96)=copy;
        Field<Byte*>(destination,104)=copy+(last-first);
        Field<Byte*>(destination,112)=copy+(last-first);
        spanHeaps.insert(copy);
    }
    if(auto* attachment=Field<Attachment*>(original,208)) ++attachment->references;
    return destination;
}
void __fastcall OracleDestroy(void* row) {
    const auto address=reinterpret_cast<std::uintptr_t>(row);
    if(address>=reinterpret_cast<std::uintptr_t>(oldBegin) &&
       address<reinterpret_cast<std::uintptr_t>(oldEnd)) ++oldDestroyed;
    FreeText(row,24); FreeText(row,168);
    if(auto* first=Field<Byte*>(row,96)) {
        Check(spanHeaps.erase(first)==1,"span vector freed twice or outside oracle ownership");
        delete[] first;
    }
    if(auto* attachment=Field<Attachment*>(row,208)) {
        Check(attachment->references>0,"attachment reference underflow");
        --attachment->references;
    }
}

struct Scene {
    std::array<Byte,2400> owner{};
    std::vector<RawRow> rows{13};
    Attachment attachment;
    std::vector<Section> sections{Section::Quality,Section::Rarity,Section::Base,Section::Base,
        Section::Type,Section::Job,Section::Weight,Section::Durability,Section::Price,
        Section::Footer,Section::Attributes,Section::Other,Section::Other};
    Scene() {
        const int lines[]{0,1,10,10,4,20,60,61,62,50,30,31,32};
        for(std::size_t i=0;i<rows.size();++i) {
            auto* row=rows[i].data();
            Field<int>(row,0)=lines[i];
            Field<void*>(row,8)=reinterpret_cast<void*>(image+0xef55690);
            Field<std::uint32_t>(row,16)=0xff13579b;
            SetText(row,24,i<10?L"primary-native-content-"+std::to_wstring(i):L"");
            SetText(row,168,i==11?L"secondary-native-content-only":L"");
            Field<unsigned char>(row,56)=i==10?1:0;
            Field<unsigned>(row,60)=40000+static_cast<unsigned>(i); // comparison identity, not logical line
            Field<float>(row,124)=123.0f;
            Field<unsigned char>(row,128)=1;
            Field<unsigned char>(row,129)=0x6a;
            Field<unsigned char>(row,130)=0x6b;
            Field<unsigned char>(row,131)=0x6c;
            Field<int>(row,132)=19;
            Field<int>(row,216)=(i==2||i==9)?2:1;
            Field<unsigned>(row,224)=0xbeef0000+static_cast<unsigned>(i);
            Field<unsigned>(row,228)=static_cast<unsigned>(i);
            Field<unsigned>(row,236)=0xcafe0000+static_cast<unsigned>(i);
            Field<unsigned char>(row,240)=0x5d;
        }
        SetSpans(rows[2].data(),{0xff2468ac,0xff3579bd});
        SetSpans(rows[3].data(),{0xffabcdef,0xff123456});
        SetSpans(rows[12].data(),{0xff654321});
        Field<Attachment*>(rows[3].data(),200)=&attachment;
        Field<Attachment*>(rows[3].data(),208)=&attachment;
        Field<Byte*>(owner.data(),1632)=rows.front().data();
        Field<Byte*>(owner.data(),1640)=rows.front().data()+rows.size()*248;
        Field<Byte*>(owner.data(),1648)=rows.front().data()+rows.size()*248;
        Field<std::uint32_t>(owner.data(),1432)=0xffff;
        Field<float>(owner.data(),1436)=14;
    }
    void Activate() {
        context={}; context.window=owner.data(); context.equipment=true; context.sections=sections;
        // Native producers already store the persistent borrowed-font descriptor
        // returned by the real Descriptor wrapper before composition runs.
        for(auto& row:rows)Field<void*>(row.data(),8)=Descriptor(owner.data(),Field<void*>(row.data(),8));
        oldBegin=rows.front().data(); oldEnd=oldBegin+rows.size()*248;
        copyCalls=0; failCopyAt=0; oldDestroyed=0;
    }
    ~Scene() {
        const auto count=RowCount(owner.data());
        oldBegin=nullptr; oldEnd=nullptr;
        for(std::size_t i=0;i<count;++i) OracleDestroy(rows[i].data());
        Check(attachment.references==0,"attachment ownership not released at final destruction");
        context={};
    }
};

std::uintptr_t __fastcall HeightOracle(void* rows,void* metadata) {
    ++heightCalls;
    Check(rows==static_cast<Byte*>(context.window)+1632,"height vector argument changed");
    Check(Field<std::uint32_t>(metadata,88)==0,"height saw old modern flags");
    Check(Field<float>(metadata,92)==13.0f,"height saw old pitch");
    Check(context.composed,"height ran before actual composition");
    return 0x3344;
}
void __fastcall CommitOracle(void*,void* metadata) {
    ++commitCalls;
    Check(Field<std::uint32_t>(metadata,88)==0,"cache metadata lost classic flags");
    Check(Field<float>(metadata,92)==13.0f,"cache metadata lost composed pitch");
}
unsigned OracleMaxLineEnd(void* vector) {
    auto* first=Field<Byte*>(vector,0);auto* last=Field<Byte*>(vector,8);
    int end=Field<int>(first,0);
    for(auto* row=first;row<last;row+=248)
        end=std::max(end,Field<int>(row,0)+std::max(1,Field<int>(row,216)));
    return static_cast<unsigned>(end-Field<int>(first,0));
}

void SuccessAndSafeBlank() {
    Scene scene; scene.Activate();
    const auto cap=Field<Byte*>(scene.owner.data(),1648);
    std::vector<std::wstring> texts,secondary;
    std::vector<void*> originalHeap;
    for(auto& raw:scene.rows) {
        texts.push_back(ReadText(raw.data(),24)); secondary.push_back(ReadText(raw.data(),168));
        originalHeap.push_back(Field<void*>(raw.data(),24));
    }
    int line=99;
    Compose(scene.owner.data(),&line);
    const auto count=RowCount(scene.owner.data());
    Check(count==13,"flagged empty native divider must survive with the full content");
    Check(oldDestroyed==13,"old native objects were not all destroyed");
    Check(scene.attachment.references==1,"transferred attachment lost its live reference");
    Check(Field<Byte*>(scene.owner.data(),1648)==cap,"outer vector allocator header changed");
    Check(Field<std::uint32_t>(scene.owner.data(),1432)==0,"classic flags not published");
    Check(Field<float>(scene.owner.data(),1436)==13.0f,"classic pitch not published");
    std::array<int,13> plannedLines; plannedLines.fill(-1);
    std::array<bool,13> seen{};
    int previous=-1;
    for(std::size_t i=0;i<count;++i) {
        auto* row=scene.rows[i].data();
        const auto source=Field<unsigned>(row,228);
        Check(source<13&&!seen[source],"native content duplicated or identity corrupted"); seen[source]=true;
        plannedLines[source]=Field<int>(row,0);
        Check(plannedLines[source]>=previous,"native rows not sorted by shared logical line"); previous=plannedLines[source];
        Check(ReadText(row,24)==texts[source]&&ReadText(row,168)==secondary[source],"full native text changed");
        auto* adapted=Field<Byte*>(row,8);
        const auto alignment=Field<unsigned char>(adapted,10);
        const auto descriptorIndex=alignment==2?1:alignment==1?2:0;
        Check(EquipmentDescriptor(adapted)&&Field<float>(adapted,4)==230.0f&&
              Field<void*>(adapted,16)==Field<void*>(reinterpret_cast<void*>(image+DescriptorRvas[descriptorIndex]),16),
              "actual Compose must retain persistent width230 alignment descriptor and borrowed native font");
        if(Field<std::uint64_t>(row,48)>=8)
            Check(Field<void*>(row,24)!=originalHeap[source]&&textHeaps.count(Field<void*>(row,24)),"text was not deep copied");
        Check(Field<unsigned>(row,60)==40000+source,"comparison identity changed");
        Check(Field<unsigned>(row,224)==0xbeef0000+source&&Field<unsigned>(row,236)==0xcafe0000+source,
            "opaque native fields changed");
        Check(Field<unsigned char>(row,129)==0x6a&&Field<unsigned char>(row,130)==0x6b&&
              Field<unsigned char>(row,131)==0x6c&&Field<unsigned char>(row,240)==0x5d,"opaque native flags changed");
        Check(Field<float>(row,124)==-1.0f&&Field<unsigned char>(row,128)==0&&Field<int>(row,132)==(source==10?9:0),
            "native cached position not reset");
        if(source==2||source==3||source==12) {
            auto* spans=Field<Byte*>(row,96);
            const auto spanCount=(Field<Byte*>(row,104)-spans)/28;
            Check(spanHeaps.count(spans)&&spanCount==(source==12?1:2),"rich span ownership/content lost");
            const std::uint32_t expected2[]{0xff2468ac,0xff3579bd};
            const std::uint32_t expected3[]{0xffabcdef,0xff123456};
            for(std::ptrdiff_t s=0;s<spanCount;++s) {
                const auto expected=source==2?expected2[s]:source==3?expected3[s]:0xff654321;
                Check(Field<std::uint32_t>(spans+s*28,8)==expected&&Field<std::uint32_t>(spans+s*28,20)==expected,
                    "explicit multi-span comparison colors changed");
                Check(Field<unsigned>(spans+s*28,24)==0xface0000+static_cast<unsigned>(s),"opaque rich span changed");
            }
        }
    }
    Check(seen[10]&&seen[11]&&seen[12],"divider, secondary text or rich-only empty text was deleted");
    Check(plannedLines[0]==plannedLines[1],"quality and rarity do not share line");
    Check(plannedLines[2]==plannedLines[3]&&plannedLines[2]==plannedLines[4],"base/type/comparison shared line lost");
    Check(plannedLines[6]==plannedLines[7]&&plannedLines[8]>plannedLines[7],"weight/durability/price tail lost");
    Check(line>plannedLines[8],"composed end line not published");
    const auto calls=copyCalls;
    height=HeightOracle; commit=CommitOracle;
    Check(Height(scene.owner.data()+1632,scene.owner.data()+1344)==OracleMaxLineEnd(scene.owner.data()+1632),
          "classic equipment height must publish complete composed line extent");
    Commit(scene.owner.data(),scene.owner.data()+1344);
    Check(copyCalls==calls&&heightCalls==1&&commitCalls==1,"height/cache re-composed an already composed vector");
}

void CopyFailureBeforeMutation(int failingCopy) {
    Scene scene; scene.Activate();
    const auto ownerBefore=scene.owner; const auto rowsBefore=scene.rows;
    const auto textCount=textHeaps.size(),spanCount=spanHeaps.size();
    failCopyAt=failingCopy;
    int line=99;
    bool failed=false;
    try { Compose(scene.owner.data(),&line); }
    catch(const std::runtime_error&) { failed=true; }
    Check(failed,"copy failure was not exercised");
    Check(scene.owner==ownerBefore&&scene.rows==rowsBefore,"copy failure changed native source/vector headers");
    Check(oldDestroyed==0&&scene.attachment.references==1,"copy failure released old native ownership");
    Check(textHeaps.size()==textCount&&spanHeaps.size()==spanCount,"constructed prefix ownership leaked after failure");
    Check(!context.composed&&line==99,"failed composition was published");
    failCopyAt=0;
}
void UnflaggedBlankStillDrops() {
    Scene scene;scene.Activate();Field<unsigned char>(scene.rows[10].data(),56)=0;
    Compose(scene.owner.data(),nullptr);
    Check(context.composed&&RowCount(scene.owner.data())==12,"unflagged padding still drops without inventing a divider");
    for(std::size_t i=0;i<RowCount(scene.owner.data());++i)
        Check(Field<unsigned>(scene.rows[i].data(),228)!=10,"empty unflagged padding must not enter the final cache");
}

void HeightComposesBeforeMetadataCopy() {
    Scene scene; scene.Activate();
    heightCalls=0; commitCalls=0;
    height=HeightOracle; commit=CommitOracle;
    const auto measured=Height(scene.owner.data()+1632,scene.owner.data()+1344);
    Check(measured==OracleMaxLineEnd(scene.owner.data()+1632),
        "first height invocation did not publish complete line extent after composing");
    Check(copyCalls==13&&oldDestroyed==13,"height did not compose the complete current vector including divider first");
    // Emulate the metadata snapshot made after the native height invocation.
    // Commit sees this separate value, not the mutable window's metadata.
    std::array<Byte,112> metadata;
    std::memcpy(metadata.data(),scene.owner.data()+1344,metadata.size());
    const auto before=scene.rows;
    const auto copies=copyCalls;
    Commit(scene.owner.data(),metadata.data());
    Check(copyCalls==copies&&scene.rows==before,"cache commit mutated the already snapshotted native rows");
    Check(heightCalls==1&&commitCalls==1,"height or cache forwarding failed");
}

void HeaderReservedBoundaryAndAuctionTail() {
    Scene scene;
    scene.sections[0]=Section::Header; // no quality row is emitted by this native item
    scene.sections[12]=Section::Tail; // native auction payload, including its rich span
    scene.Activate();context.headerEnd=4;
    Compose(scene.owner.data(),nullptr);
    int baseLine=-1,priceLine=-1,auctionLine=-1;
    for(std::size_t i=0;i<RowCount(scene.owner.data());++i) {
        auto* row=scene.rows[i].data();
        const auto source=Field<unsigned>(row,228);
        if(source==2)baseLine=Field<int>(row,0);
        if(source==8)priceLine=Field<int>(row,0);
        if(source==12)auctionLine=Field<int>(row,0);
    }
    Check(baseLine>=5,"header's native reserved tail was lost without a quality producer");
    Check(priceLine>=0&&auctionLine>priceLine,"native auction payload was not retained after normal price");
}
void BaseClosedPaletteOnly() {
    Scene scene;
    auto* base=scene.rows[2].data();
    auto* previous=Field<Byte*>(base,96);
    Check(spanHeaps.erase(previous)==1,"base palette setup lost previous span ownership");
    delete[] previous;
    Field<Byte*>(base,96)=nullptr;Field<Byte*>(base,104)=nullptr;Field<Byte*>(base,112)=nullptr;
    SetSpans(base,{tooltip90::White,tooltip90::Gray,tooltip90::Red,tooltip90::Cyan,0xff456789});
    Field<std::uint32_t>(base,16)=tooltip90::White;
    Field<std::uint32_t>(scene.rows[4].data(),16)=tooltip90::White; // Type is not a Base row
    scene.Activate();Compose(scene.owner.data(),nullptr);
    bool found=false;
    const std::uint32_t expected[]{0xffe6e6e6,0xffe6e6e6,0xff001adc,tooltip90::Cyan,0xff456789};
    for(std::size_t i=0;i<RowCount(scene.owner.data());++i) {
        auto* row=scene.rows[i].data();
        const auto source=Field<unsigned>(row,228);
        if(source==2) {
            found=true;
            Check(Field<std::uint32_t>(row,16)==0xffe6e6e6,"actual Base row main native white not mapped to 90 source");
            auto* spans=Field<Byte*>(row,96);
            Check((Field<Byte*>(row,104)-spans)/28==5,"closed Base palette changed span count");
            for(std::size_t s=0;s<5;++s) {
                if(Field<std::uint32_t>(spans+s*28,8)!=expected[s]||Field<std::uint32_t>(spans+s*28,20)!=expected[s])
                    std::printf("Base span %zu: color=%08x expected=%08x opaque20=%08x expected=%08x\n",s,
                        Field<std::uint32_t>(spans+s*28,8),expected[s],Field<std::uint32_t>(spans+s*28,20),expected[s]);
                Check(Field<std::uint32_t>(spans+s*28,8)==expected[s]&&Field<std::uint32_t>(spans+s*28,20)==expected[s],
                    "Compose failed closed Base palette or recolored explicit cyan/shared native color");
            }
        }
        if(source==4)
            Check(Field<std::uint32_t>(row,16)==tooltip90::White,"Compose repainted non-Base native row");
    }
    Check(found,"Base palette fixture row disappeared");
}
void NativeHeaderNoticeCenterSurvivesComposition() {
    Scene scene;scene.sections[0]=Section::Header;scene.sections[1]=Section::HeaderNotice;
    Field<void*>(scene.rows[1].data(),8)=reinterpret_cast<void*>(image+DescriptorRvas[2]);
    const auto noticeText=ReadText(scene.rows[1].data(),24);
    scene.Activate();context.headerEnd=2;Compose(scene.owner.data(),nullptr);
    Check(Field<unsigned>(scene.rows[0].data(),228)==0&&Field<unsigned>(scene.rows[1].data(),228)==1,
          "Compose moved native header notice away from its original header ordering");
    auto* notice=scene.rows[1].data();auto* descriptor=Field<Byte*>(notice,8);
    Check(Field<int>(notice,0)==1&&ReadText(notice,24)==noticeText&&
          EquipmentDescriptor(descriptor)&&Field<unsigned char>(descriptor,10)==1&&Field<float>(descriptor,4)==230.0f,
          "Compose must retain full native HeaderNotice text, relative line and persistent centered descriptor");
}

void* extentExpectedRows;
void* extentExpectedMetadata;
int extentNativeCalls;
bool extentNativeLastSpan;
constexpr std::uintptr_t ExtentNativeSentinel=0xfedc123456789abcULL;
std::uintptr_t __fastcall NativeExtentOracle(void* rows,void* metadata) {
    ++extentNativeCalls;
    Check(rows==extentExpectedRows&&metadata==extentExpectedMetadata,
          "height wrapper changed native vector or metadata identity");
    if(!extentNativeLastSpan)return ExtentNativeSentinel;
    auto* first=Field<Byte*>(rows,0);auto* last=Field<Byte*>(rows,8);
    Check(first&&last>first,"native last-span oracle requires nonempty rows");
    return static_cast<unsigned>(Field<int>(last-248,0)+Field<int>(last-248,216)-Field<int>(first,0));
}
void DescriptionTriggerSpacing() {
    for(const bool authoredGap:{false,true}) {
        std::array<Byte,2400> owner{};std::array<RawRow,3> rows{};
        const wchar_t* texts[]{L"攻击时，有4%的几率施放[血影爆发]。",L"出血状态持续8秒。",L"攻击时，有2%的几率使敌人眩晕。"};
        for(std::size_t i=0;i<rows.size();++i) {
            auto* row=rows[i].data();SetText(row,24,texts[i]);SetText(row,168,L"");
            Field<int>(row,0)=10+static_cast<int>(i)+(i==2&&authoredGap?1:0);
            Field<int>(row,216)=1;Field<void*>(row,8)=equipmentDescriptors[0].data();
        }
        Field<Byte*>(owner.data(),1632)=rows[0].data();Field<Byte*>(owner.data(),1640)=rows[0].data()+sizeof(rows);
        Field<Byte*>(owner.data(),1648)=rows[0].data()+sizeof(rows);
        ContextScope scope(owner.data());context.equipment=true;context.headerEnd=0;
        context.sections.assign(3,Section::Description);
        context.eventIds.assign(3,1);
        tooltip90::StageEvent event;event.stage=tooltip90::Stage::Description;event.nativeStart=10;
        event.nativeEnd=authoredGap?14:13;event.rowEnd=3;event.producer=0x30aee50;context.events.push_back(event);
        oldBegin=rows[0].data();oldEnd=oldBegin+sizeof(rows);copyCalls=oldDestroyed=failCopyAt=0;
        int line=event.nativeEnd;Compose(owner.data(),&line);
        Check(context.composed&&RowCount(owner.data())==3,"readable paragraphs keep all actual native row ownership");
        Check(Field<int>(rows[2].data(),0)-Field<int>(rows[1].data(),0)==2,
              "trigger paragraph gets one blank line, including when source already had that gap");
        for(std::size_t i=0;i<rows.size();++i){Check(ReadText(rows[i].data(),24)==texts[i],"paragraph spacing never rewrites native text");OracleDestroy(rows[i].data());}
    }
}
void ClassicHeightExtentCounterexamples() {
    // No Compose is involved here: these are already cached native page rows.
    // Both B6410 and B6380 must correct the same native tail-only contract.
    std::array<Byte,2400> owner{};std::array<RawRow,2> rows{};std::array<Byte,112> metadata{};
    auto* vector=owner.data()+1632;
    Field<Byte*>(vector,0)=rows.front().data();Field<Byte*>(vector,8)=rows.front().data()+sizeof(rows);
    extentExpectedRows=vector;extentExpectedMetadata=metadata.data();context={};
    const auto previousHeight=height,previousFrameLines=frameLines;
    height=NativeExtentOracle;frameLines=NativeExtentOracle;
    for(const auto wrapper:{Height,FrameLines}) {
        for(auto& row:rows)Field<void*>(row.data(),8)=equipmentDescriptors[0].data();
        Field<int>(rows[0].data(),0)=10;Field<int>(rows[0].data(),216)=4;
        Field<int>(rows[1].data(),0)=10;Field<int>(rows[1].data(),216)=1;
        Field<std::uint32_t>(metadata.data(),88)=0;extentNativeLastSpan=true;extentNativeCalls=0;
        Check(NativeExtentOracle(vector,metadata.data())==1,"native last comparison fragment counterexample not exercised");
        Check(wrapper(vector,metadata.data())==4&&extentNativeCalls==2,
              "same-line short tail must not truncate preceding native span4; original still called once");
        Field<int>(rows[1].data(),0)=12;
        Check(NativeExtentOracle(vector,metadata.data())==3,"native overlapping long-span counterexample not exercised");
        const auto calls=extentNativeCalls;
        Check(wrapper(vector,metadata.data())==4&&extentNativeCalls==calls+1,
              "earlier long span covering last row must define complete native cached extent");
        extentNativeLastSpan=false;Field<std::uint32_t>(metadata.data(),88)=16;
        Check(wrapper(vector,metadata.data())==ExtentNativeSentinel,
              "modern flag16 retains full native return without classic correction");
        Field<std::uint32_t>(metadata.data(),88)=0;
        for(auto& row:rows)Field<void*>(row.data(),8)=reinterpret_cast<void*>(image+DescriptorRvas[0]);
        Check(wrapper(vector,metadata.data())==ExtentNativeSentinel,
              "ordinary unmarked rows retain full native return even with classic flag0");
        Field<Byte*>(vector,8)=rows.front().data();
        Check(wrapper(vector,metadata.data())==ExtentNativeSentinel,"empty native vector retains original return");
        Field<Byte*>(vector,8)=rows.front().data()+sizeof(rows);
    }
    height=previousHeight;frameLines=previousFrameLines;context={};
}
}

int main() {
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0x10486000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation!=nullptr,"synthetic image reserve failed");
    Check(VirtualAlloc(allocation+0xf1c0000,0x2000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"native color pages commit failed");
    Check(VirtualAlloc(allocation+0xef55000,0x1000,MEM_COMMIT,PAGE_READWRITE)!=nullptr,"descriptor page commit failed");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    Field<std::uint32_t>(allocation,0xf1c072c)=0xff456789;
    Field<unsigned char>(allocation+0xef55690,10)=0;
    Field<unsigned char>(allocation+0xef55730,10)=2;
    Field<unsigned char>(allocation+0xef557b0,10)=1;
    for(const auto rva:DescriptorRvas) {
        Field<float>(allocation+rva,4)=180.0f;
        Field<void*>(allocation+rva,16)=reinterpret_cast<void*>(std::uintptr_t{0x12340000}+rva);
    }
    nativeRowCopy=OracleCopy; nativeRowDestroy=OracleDestroy;
    context.equipment=true;
    Check(SemanticColor(0xff456789,Section::Base)==0xff456789,
        "shared native072C role was incorrectly treated as a generic theme default");
    Check(SemanticColor(tooltip90::Cyan,Section::Base)==tooltip90::Cyan,
        "explicit cyan was incorrectly flattened as a generic base theme color");
    context={};
    SuccessAndSafeBlank();
    UnflaggedBlankStillDrops();
    Check(textHeaps.empty()&&spanHeaps.empty(),"success fixture retained native heaps");
    CopyFailureBeforeMutation(3);
    CopyFailureBeforeMutation(6); // constructed prefix includes rich spans and attachment retain
    HeightComposesBeforeMetadataCopy();
    HeaderReservedBoundaryAndAuctionTail();
    BaseClosedPaletteOnly();
    NativeHeaderNoticeCenterSurvivesComposition();
    DescriptionTriggerSpacing();
    ClassicHeightExtentCounterexamples();
    Check(textHeaps.empty()&&spanHeaps.empty(),"failure fixture retained native heaps");
    image=0; nativeRowCopy=nullptr; nativeRowDestroy=nullptr;
    Check(VirtualFree(allocation,0,MEM_RELEASE)!=0,"synthetic image release failed");
    std::printf("PASS composition: %d checks; actual Compose, deep ownership, shared lines, safe blanks, failure before mutation\n",checks);
    return 0;
}
