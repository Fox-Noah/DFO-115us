#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <intrin.h>
#include <MinHook.h>
#ifndef TOOLTIP90_SYNTHETIC
#include "custom_option_access.h"
#endif
#include <array>
#include <atomic>
#include <cstdint>
#include <cstdio>
#include <cwchar>
#include <algorithm>
#include <cmath>
#include <limits>
#include <vector>
#include <deque>
#include <string>
#include "native_hooks.h"
#include "style_rules.h"
#include "layout_rules.h"
#include "stage_layout.h"
#include "panel_layout.h"
#include "description_wrap.h"
#include "background90.h"
#include "guards.h"
#include "quest_dialogue_escape.h"
#include "../worldmap90/worldmap90.h"
#include "option_growth.h"
#include "custom_option_text_data.h"
#include "option_visual.h"
#include "option_percent.h"
#include "gbf_rules.h"
#include "../spatial-fields/runtime.h"
#include "../equipment-conditions/runtime.h"
#include "talent_rules.h"
#include "sp_anchor_rules.h"
#include "epic_snowwolf_object.h"
#include "../world-loot/implementation.h"
#include "../pet-overhaul/equipment_hooks.h"
#include "../monster-companions/tooltip.h"
#include "../ime-focus/ime_focus.h"

namespace {
using Byte = unsigned char;
using tooltip90::Field;
std::uintptr_t image;
using Section = tooltip90::Section;
struct ParseFrame;
struct StageCapture;
struct ExplainState {
    bool active{}, divider{}, richActive{}, emptySegment{}, target{};
    unsigned richCalls{}, segment{}, splitCalls{}, splitRows{};
    std::uintptr_t caller{};
};
struct Context {
    void* window{}; bool equipment{}; bool title{}; bool titleEmitted{};
    Section section{Section::Other}; unsigned stringId{}; bool composed{};
    bool baseCandidate{}; unsigned emissionDepth{};
    int headerEnd{-1};
    std::wstring enchantLabel;
    std::wstring nativeEnchantHeading;
    std::vector<int> baseLines;
    bool onlySpeed{}; bool weaponFormat{}; bool originalTypeProducer{}; bool typeLabelEmitted{};
    bool petSkillTooltip{}; bool petChargeRow{}; bool petUsageHint{};
    bool legacyJobProducer{};
    bool nativePanel{};
    bool magicSeal{};
    bool customOptions{};
    bool newRandomOptions{};
    int pendingOptionHeader{-1};
    bool attributeColors{};
    std::uint32_t attributeNormalColor{};
    int jobWrappedEnd{-1};
    bool jobPlainWrap{};
    int* levelCursor{};
    int* effectWrapCursor{};
    ExplainState explain;
    ParseFrame* parseFrame{};
    std::vector<Section> sections;
    unsigned paragraph{}, nextParagraph{};
    std::vector<unsigned> paragraphs;
    StageCapture* capture{};
    unsigned nextCaptureGroup{};
    std::vector<tooltip90::StageEvent> events;
    std::vector<unsigned> eventIds;
    bool compactSkillSummary{};
    std::vector<std::size_t> skillEnumerationRows;
};
thread_local Context context;
struct ContextScope {
    Context previous;
    explicit ContextScope(void* window): previous(std::move(context)) { context = {}; context.window = window; }
    ~ContextScope() { context = std::move(previous); }
};
struct LevelCursorScope {
    int* previous;
    explicit LevelCursorScope(int* cursor):previous(context.levelCursor) { context.levelCursor=cursor; }
    ~LevelCursorScope() { context.levelCursor=previous; }
};
// Native owner methods may call global palette/text/mask helpers internally.
// A foreign owner must suspend the complete equipment policy for that call.
struct OwnerScope {
    Context previous;
    bool suspended{};
    explicit OwnerScope(void* owner) {
        if (context.equipment && context.window != owner) {
            previous=std::move(context);
            context={};
            suspended=true;
        }
    }
    ~OwnerScope() { if(suspended)context=std::move(previous); }
};

bool IsEquipment(void* window) {
    auto* control = Field<Byte*>(window, 1496);
    return control && Field<int>(control, 8) != 0 && Field<void*>(window, 1504);
}
bool Active(void* window = nullptr) {
    return context.equipment && (!window || context.window == window);
}
bool ClassicStyle(void* window = nullptr) { return Active(window) && !context.nativePanel; }

std::wstring OptionDisplayText(const wchar_t* text) {
    return sp_anchor_native::RewriteText(text);
}

// Native descriptors are 120-byte scalar records with a borrowed font at +16.
// Persistent local records also remain valid after the native row cache copies
// their pointers. Shared native descriptors and the native font stay unchanged.
std::array<std::array<Byte,120>,3> equipmentDescriptors{};
// A native panel keeps its own width, palette and font, but the copied row
// needs a process-lifetime identity after generation TLS has gone away.
std::array<std::array<Byte,120>,3> panelDescriptors{};
std::array<Byte,120> petUsageDescriptor{};
// A1920 temporarily changes the source width (180 -> 175). Each cached row
// must retain the descriptor used for measurement, including after its scope.
std::deque<std::array<Byte,120>> optionDescriptors;
constexpr std::array<std::uint32_t,3> DescriptorRvas={0xef55690,0xef55730,0xef557b0};
bool EquipmentDescriptor(void* desc) {
    for(auto& value:equipmentDescriptors)if(desc==value.data())return true;
    return false;
}
bool OptionDescriptor(void* desc) {
    for(auto& value:optionDescriptors)if(desc==value.data())return true;
    return false;
}
bool PanelDescriptor(void* desc) {
    for(auto& value:panelDescriptors)if(desc==value.data())return true;
    return OptionDescriptor(desc);
}
void* Descriptor(void* owner,void* desc) {
    if(!Active(owner) || !image || !desc)return desc;
    // Magic seals use the same classic descriptor/font/size as ordinary
    // attributes, including rows cached after the producer scope ends.
    if(context.magicSeal || context.customOptions) {
        const auto align=Field<unsigned char>(desc,10);
        desc=reinterpret_cast<void*>(image+DescriptorRvas[align==2?1:align==1?2:0]);
    }
    if(PanelDescriptor(desc))return desc;
    if(context.nativePanel) {
        for(std::size_t i=0;i<DescriptorRvas.size();++i) {
            if(desc!=reinterpret_cast<void*>(image+DescriptorRvas[i]) && desc!=equipmentDescriptors[i].data())continue;
            if(context.newRandomOptions) {
                std::array<Byte,120> adapted{};
                std::memcpy(adapted.data(),reinterpret_cast<void*>(image+DescriptorRvas[i]),120);
                Field<float>(adapted.data(),4)=tooltip90::BodyWidth;
                // Select the hooked Font::Split entry. SplitEffectText fits
                // Chinese at character boundaries; the stock +144 route is
                // also word-based and is not suitable for these sentences.
                Field<Byte>(adapted.data(),112)=0;
                for(auto& value:optionDescriptors)if(value==adapted)return value.data();
                optionDescriptors.push_back(adapted);
                return optionDescriptors.back().data();
            }
            std::memcpy(panelDescriptors[i].data(),reinterpret_cast<void*>(image+DescriptorRvas[i]),120);
            return panelDescriptors[i].data();
        }
        return desc;
    }
    if(EquipmentDescriptor(desc))return desc;
    for(std::size_t i=0;i<DescriptorRvas.size();++i) {
        if(desc!=reinterpret_cast<void*>(image+DescriptorRvas[i]))continue;
        const auto width=Field<float>(desc,4);
        if(width!=180.0f && width!=177.0f)return desc; // native special modes
        std::memcpy(equipmentDescriptors[i].data(),desc,120);
        Field<float>(equipmentDescriptors[i].data(),4)=tooltip90::BodyWidth;
        return equipmentDescriptors[i].data();
    }
    return desc;
}
bool HasEquipmentRows(void* rows) {
    if(!rows)return false;
    auto* first=Field<Byte*>(rows,0);
    auto* last=Field<Byte*>(rows,8);
    if(!first || last<first || (last-first)%248 || last-first>248*8192)return false;
    for(auto* row=first;row<last;row+=248)
        if(EquipmentDescriptor(Field<void*>(row,8)))return true;
    return false;
}
bool HasPanelRows(void* rows,bool exclusive=false) {
    if(!rows)return false;
    auto* first=Field<Byte*>(rows,0);auto* last=Field<Byte*>(rows,8);
    if(!first || last<first || (last-first)%248 || last-first>248*8192)return false;
    for(auto* row=first;row<last;row+=248)
        if(PanelDescriptor(Field<void*>(row,8)) && (!exclusive || !OptionDescriptor(Field<void*>(row,8))))return true;
    return false;
}
bool HasOptionRows(void* rows) {
    if(!rows)return false;
    auto* first=Field<Byte*>(rows,0);auto* last=Field<Byte*>(rows,8);
    if(!first || last<first || (last-first)%248 || last-first>248*8192)return false;
    for(auto* row=first;row<last;row+=248)
        if(OptionDescriptor(Field<void*>(row,8)))return true;
    return false;
}
bool HasManagedRows(void* rows) { return HasEquipmentRows(rows) || HasPanelRows(rows); }
const wchar_t* RowText(void* row) {
    return Field<std::uint64_t>(row, 48) < 8
        ? reinterpret_cast<const wchar_t*>(static_cast<Byte*>(row) + 24)
        : Field<const wchar_t*>(row, 24);
}
const wchar_t* PayloadText(void* payload) {
    return Field<std::uint64_t>(payload, 24) < 8
        ? reinterpret_cast<const wchar_t*>(payload) : Field<const wchar_t*>(payload, 0);
}

void Normalize(void* window) {
    if (!Active(window)) return;
    Field<float>(window, 1436) = tooltip90::LinePitch();
    auto* first = Field<Byte*>(window, 1632);
    auto* last = Field<Byte*>(window, 1640);
    if (!first || last < first || (last - first) % 248 || last - first > 248 * 8192) return;
    for (auto* row = first; row != last; row += 248) {
        const auto index=static_cast<std::size_t>((row-first)/248);
        if(!PanelDescriptor(Field<void*>(row,8))
            && (index>=context.sections.size() || context.sections[index]!=Section::NativePanel))
            tooltip90::NormalizeRow(row);
    }
}

using RebuildFn = char(__fastcall*)(void*, void*);
using GeneratorFn = char(__fastcall*)(void*, int*);
using MaskFn = char(__fastcall*)(std::uint32_t);
using PaletteFn = std::uint64_t(__fastcall*)(int);
using PlainFn = void(__fastcall*)(void*, int, const wchar_t*, void*, std::uint32_t, char, int);
using WrapFn = void(__fastcall*)(void*, int*, const wchar_t*, void*, std::uint32_t);
using RichFn = std::uintptr_t(__fastcall*)(void*, int, void*, void*);
using RichWrapFn = std::uintptr_t(__fastcall*)(void*, int*, void*, void*);
using HeaderFn = std::uintptr_t(__fastcall*)(void*, int*);
using CommitFn = void(__fastcall*)(void*, void*);
using FameFn = void(__fastcall*)(void*, void*);
using ProduceFn = std::uintptr_t(__fastcall*)(void*, int*);
using Produce3Fn = std::uintptr_t(__fastcall*)(void*, int*, int);
using ResolveFn = std::uint32_t(__fastcall*)(std::uint32_t, int);
using TextFn = const wchar_t*(__fastcall*)(unsigned);
using AppendFn = std::uintptr_t(__fastcall*)(void*, const wchar_t*, std::uint32_t, int);
using HeightFn = std::uintptr_t(__fastcall*)(void*,void*);
using ParseFn = std::uintptr_t(__fastcall*)(void*);
using PageFn = bool(__fastcall*)();
using TreePageFn = bool(__fastcall*)(void*);
using VectorFn = void*(__fastcall*)();
using FrameFn = std::uintptr_t(__fastcall*)(void*);
using SizeFn = std::uintptr_t(__fastcall*)(void*,float,float);
using DrawFn = std::uintptr_t(__fastcall*)(void*,int,void*);
using PageRowsFn = __m128(__fastcall*)(void*,void*);
using TotalWidthFn = __m128(__fastcall*)();
using TitleWrapFn=std::uintptr_t(__fastcall*)(void*,int*,const wchar_t*,void*,float,std::uint32_t);
using HintFn=void(__fastcall*)(void*,unsigned*,unsigned,int);
using RowCopyFn=void*(__fastcall*)(void*,const void*);
using RowDestroyFn=void(__fastcall*)(void*);
using BackgroundFn=std::uintptr_t(__fastcall*)(void*,void*);
using RootSizeFn=void*(__fastcall*)(void*,void*);
using UiSuppressedFn=bool(*)();
template<class Fn> Fn Native(std::uint32_t rva);
bool NativeUiSuppressed() {
    using OwnerFn=void*(__fastcall*)(void*);
    using FlagFn=unsigned char(__fastcall*)(void*,int);
    auto* state=Native<OwnerFn>(0x29bdde0)(Field<void*>(reinterpret_cast<void*>(image),0xe683c78));
    return Native<FlagFn>(0x5519420)(state,19)!=0;
}
UiSuppressedFn uiSuppressed=NativeUiSuppressed;
RebuildFn rebuild, reset;
GeneratorFn pipeline, ordinary, legacy;
MaskFn mask;
PaletteFn palette;
PlainFn plain;
WrapFn wrap;
RichFn rich;
RichWrapFn richWrap;
HeaderFn header;
HeaderFn separator;
CommitFn commit;
FameFn fame;
ResolveFn resolve;
TextFn getText;
AppendFn append;
HeightFn height;
HeightFn frameLines;
ParseFn parse;
PageFn pages, stackedPages;
TreePageFn treePages;
VectorFn pageVector;
FrameFn frame;
SizeFn frameSize;
DrawFn draw;
PageRowsFn pageRows;
TotalWidthFn totalWidth;
struct PageGeometry { void* vector{}; Byte* first{}; Byte* last{}; float extra{}; };
thread_local PageGeometry pageGeometry;
thread_local bool sizingEquipment{};
TitleWrapFn titleWrap;
HintFn hint;
RowCopyFn nativeRowCopy;
RowDestroyFn nativeRowDestroy;
BackgroundFn frameCallback, background, classicPaint, modernPaint;
RootSizeFn rootSize;
RootSizeFn effectiveRootSize;
using BackgroundStyleFn=int(__fastcall*)(void*);
BackgroundStyleFn backgroundStyle;
tooltip90_background::Api background90Api;
tooltip90_background::Body background90Body;
bool background90Attempted{};
bool background90Ready{};
struct BackgroundContext { void* frame{}; void* root{}; };
thread_local BackgroundContext backgroundContext;

bool EquipmentFrame(void* owner) {
    // 683A7E0 receives owner+24 and draws the copied page rows at 1784/1816.
    // A6790 also serves smaller popup base classes. Check the two frame
    // constructors' shared interface vtable before reading their large tail.
    return owner && image && Field<std::uintptr_t>(owner,24)==image+0xb0e4df8
        && (HasManagedRows(static_cast<Byte*>(owner)+1784)
        || HasManagedRows(static_cast<Byte*>(owner)+1816));
}
std::uintptr_t __fastcall Background(void* interior,void* rootReference);
std::uintptr_t __fastcall FrameCallback(void* interior,void* rootReference) {
    auto* owner=interior?static_cast<Byte*>(interior)-24:nullptr;
    if(EquipmentFrame(owner)) {
        // A7E0 only sends the main root to native body paint when style0 and
        // metadata flag1 both hold. Classic rows clear flag1; style7 survives.
        // Restore that body call before attachments/text, while retaining
        // the callback's global UI19, first-skip and first-ready gates.
        if(rootReference && Field<void*>(rootReference,0)==Field<void*>(owner,208)
            && Field<unsigned char>(owner,1904) && !Field<unsigned char>(owner,1808)
            && Field<std::uint32_t>(owner,1600)==0 && !uiSuppressed())
            Background(interior,rootReference);
    }
    return frameCallback(interior,rootReference);
}
std::uintptr_t __fastcall Background(void* interior,void* rootReference) {
    auto* owner=interior?static_cast<Byte*>(interior)-24:nullptr;
    const auto previous=backgroundContext;
    backgroundContext=EquipmentFrame(owner)?BackgroundContext{owner,Field<void*>(owner,208)}:BackgroundContext{};
    struct Restore { BackgroundContext previous; ~Restore(){backgroundContext=previous;} } restore{previous};
    return background(interior,rootReference);
}
bool Paint90Body(void* root,void* bundle,bool ordinaryComparison=false) {
    if(!root || !bundle || !background90Api.draw || !rootSize || !effectiveRootSize || !backgroundStyle
        || !Field<void*>(bundle,0))return false;
    auto* cfg=Field<void*>(bundle,32);
    // The ordinary comparison body uses style11. Actual specialized content
    // is excluded by its captured panel rows before entering this branch.
    if(!cfg || !Field<unsigned char>(cfg,53))return false;
    const auto style=backgroundStyle(cfg);
    if(ordinaryComparison ? style!=11 : style!=7)return false;
    float raw[2]{},effective[2]{};
    rootSize(root,raw);effectiveRootSize(root,effective);
    // 90 ordinary vslot76 supplies N=16*pages and M=logicalRows. Its root
    // dimensions are 12*N+12 and 13*M+13; BC00 tiles cover 13*M+12.
    // Only the source-closed, unscaled integer geometry is migrated here.
    if(raw[0]!=effective[0] || raw[1]!=effective[1] || !std::isfinite(raw[0]) || !std::isfinite(raw[1]))return false;
    // The classic ordinary page supplies N=16 whole horizontal tiles. Other
    // widths need a proven page/controller contract before replacing them.
    if(raw[0]!=tooltip90::FrameWidth)return false;
    const float columns=(raw[0]-12.0f)/12.0f,rows=(raw[1]-13.0f)/13.0f;
    if(columns<0 || rows<0 || columns>4096 || rows>4096 || std::trunc(columns)!=columns || std::trunc(rows)!=rows)return false;
    auto* vbtable=Field<Byte*>(root,56);
    if(!vbtable)return false;
    auto* drawContext=static_cast<Byte*>(root)+56+Field<std::int32_t>(vbtable,4);
    if(!background90Attempted) {
        background90Attempted=true;
        background90Ready=background90Body.Open(background90Api,
            Field<void*>(reinterpret_cast<void*>(image),0xf1c39c8),L"Interface/Tooltip90/body.img");
        Tooltip90Log("background90_resource",background90Ready?"loaded=1;private-nine-frames;source-alpha217;repeat12x13":"loaded=0;native-body-preserved");
    }
    if(!background90Ready)return false;
    const tooltip90_background::Grid grid{Field<float>(root,168),Field<float>(root,172),
        static_cast<int>(columns),static_cast<int>(rows),Field<unsigned char>(cfg,28)};
    const bool submitted=background90Body.Submit(drawContext,grid);
    return submitted;
}
std::uintptr_t __fastcall ClassicPaint(void* root,void* bundle) {
    if(backgroundContext.frame && backgroundContext.root==root) {
        if(Paint90Body(root,bundle))return 0;
    }
    return classicPaint(root,bundle);
}
std::uintptr_t __fastcall ModernPaint(void* root,void* bundle) {
    if(backgroundContext.frame && backgroundContext.root==root) {
        auto* owner=static_cast<Byte*>(backgroundContext.frame);
        // Style11 is also the ordinary "currently equipped" frame, as the
        // user's live capture confirms. Native panel rows distinguish actual
        // specialized skins from that generic comparison body.
        const bool ordinaryBody=HasEquipmentRows(owner+1784) || HasEquipmentRows(owner+1816)
            || HasOptionRows(owner+1784) || HasOptionRows(owner+1816);
        const bool specialized=HasPanelRows(owner+1784,true) || HasPanelRows(owner+1816,true);
        if(ordinaryBody && !specialized && Paint90Body(root,bundle,true))return 0;
    }
    return modernPaint(root,bundle);
}

std::size_t RowCount(void* owner) {
    const auto* first = Field<Byte*>(owner, 1632);
    const auto* last = Field<Byte*>(owner, 1640);
    return first && last >= first && (last-first)%248 == 0 && last-first <= 248*8192
        ? static_cast<std::size_t>((last-first)/248) : 0;
}
// Retain complete native measurements until final composition. A source-authored
// whole-skill summary can then replace its redundant SP-range enumeration;
// the effect container and every native skill eligibility check stay intact.
bool SkillEnumeration(const wchar_t* text) {
    if(!text || context.explain.active || context.magicSeal || context.customOptions
        || context.newRandomOptions || context.nativePanel)return false;
    auto rewritten=sp_anchor_native::RewriteText(text);
    const std::wstring value=rewritten.empty()?text:rewritten;
    if(value.find(L"SP的非觉醒技能")==std::wstring::npos)return false;
    static const std::wregex pattern(
        LR"(^[^\r\n]*消耗[1-5](?:[～~／/—\-][1-5])*SP的非觉醒技能\s*等级\s*\+\s*1\s*(?:[（(]\s*特性技能除外\s*[）)])?\s*$)");
    return std::regex_match(value,pattern);
}
void CaptureSkillEnumeration(void* owner,std::size_t before) {
    for(auto at=before;at<RowCount(owner);++at)context.skillEnumerationRows.push_back(at);
}
struct SectionScope {
    Section before; unsigned id; bool candidate;
    explicit SectionScope(Section value): before(context.section), id(context.stringId), candidate(context.baseCandidate) {
        context.section = value; context.stringId = 0; context.baseCandidate=false;
    }
    ~SectionScope() { context.section = before; context.stringId = id; context.baseCandidate=candidate; }
};
struct NativePanelScope {
    bool before;
    NativePanelScope():before(context.nativePanel){context.nativePanel=true;}
    ~NativePanelScope(){context.nativePanel=before;}
};
struct OriginalTypeScope {
    bool before, labelBefore;
    OriginalTypeScope():before(context.originalTypeProducer),labelBefore(context.typeLabelEmitted) {
        context.originalTypeProducer=true; context.typeLabelEmitted=false;
    }
    ~OriginalTypeScope() { context.originalTypeProducer=before; context.typeLabelEmitted=labelBefore; }
};
struct LegacyJobScope {
    bool before;
    LegacyJobScope():before(context.legacyJobProducer) { context.legacyJobProducer=true; }
    ~LegacyJobScope() { context.legacyJobProducer=before; }
};
struct ParagraphScope {
    unsigned previous;
    ParagraphScope():previous(context.paragraph){context.paragraph=++context.nextParagraph;}
    ~ParagraphScope(){context.paragraph=previous;}
};
// Capture exclusive row ownership and the real cursor, including no-output
// advances. A nested producer pauses its parent's segment; resuming it starts
// at the actual returned cursor and never creates a synthetic paragraph gap.
struct StageCapture {
    StageCapture* previous{};
    void* owner{};
    int* line{};
    tooltip90::Stage stage{tooltip90::Stage::Native};
    std::uintptr_t record{};
    unsigned producer{}, eventId{};
    int nativePhase{-1};
    unsigned captureGroup{}, enclosingProducer{};
    bool cursorOwned{};
    StageCapture(void* window,int* cursor,tooltip90::Stage value,unsigned source,std::uintptr_t sourceRecord=0,bool owned=true,int phase=-1)
        :owner(Active(window)?window:nullptr),line(cursor),stage(value),record(sourceRecord),producer(source),nativePhase(phase),cursorOwned(owned) {
        if(!owner || !line)return;
        captureGroup=++context.nextCaptureGroup;
        previous=context.capture;
        enclosingProducer=previous?previous->producer:0;
        if(previous)previous->Finish();
        Begin();
        context.capture=this;
    }
    void Begin() {
        if(context.composed)return;
        const auto row=RowCount(owner);
        context.events.push_back({stage,*line,*line,record,producer,row,row,cursorOwned,nativePhase,captureGroup,enclosingProducer});
        eventId=static_cast<unsigned>(context.events.size());
    }
    void Finish() {
        if(context.composed || !eventId)return;
        auto& event=context.events[eventId-1];
        event.nativeEnd=*line;
        event.rowEnd=RowCount(owner);
    }
    ~StageCapture() {
        if(!owner || !line)return;
        Finish();
        context.capture=previous;
        if(previous)previous->Begin();
    }
};
bool BaseId(unsigned id) {
    switch(id) {
    case 30231: case 30232: case 30233: case 30234: case 30235:
    case 1066: case 1067: case 1068: case 1069: case 60569: case 60570: case 60951:
    case 35071: return true;
    default: return false;
    }
}
Section EmittedSection(const wchar_t* text=nullptr,int line=-1,void* descriptor=nullptr) {
    if(context.nativePanel)return Section::NativePanel;
    if(context.magicSeal)return Section::MagicSeal;
    // C1280's 2F2AD50 mode gate immediately emits GetText(21088) through
    // PlainLeft, advances once and returns. Its source-limited special label
    // is not one of the independent Type payloads sent through RichRight.
    if(context.originalTypeProducer && context.section==Section::Type && context.stringId==21088)
        return Section::Requirement;
    // AD7E0 emits quality through the left descriptor, then native-gated
    // rarity through the right descriptor. Keep that generator's full gates.
    if(context.section==Section::Quality && descriptor
        && (descriptor==reinterpret_cast<void*>(image+DescriptorRvas[1])
            || descriptor==equipmentDescriptors[1].data()))return Section::Rarity;
    if(text)while(*text==L' ' || *text==L'\t')++text;
    if (context.section == Section::Job && context.stringId == 1053) return Section::Mastery;
    if (context.section == Section::Attributes) {
        if (context.baseCandidate || (line>=0 && std::find(context.baseLines.begin(),context.baseLines.end(),line)!=context.baseLines.end()))
            return Section::Base;
    }
    return context.section;
}
void MarkAdded(std::size_t before, Section section) {
    const auto after = RowCount(context.window);
    context.sections.resize(after, Section::Other);
    context.paragraphs.resize(after,0);
    context.eventIds.resize(after,0);
    const auto* first=Field<Byte*>(context.window,1632);
    for (auto i=before; i<after; ++i) {
        context.sections[i] = section;
        context.paragraphs[i] = context.paragraph;
        context.eventIds[i] = context.capture?context.capture->eventId:0;
        if(section==Section::Base && first) {
            auto* row=const_cast<Byte*>(first)+i*248;
            for(int span=0;span<std::max(1,Field<int>(row,216));++span)
                context.baseLines.push_back(Field<int>(row,0)+span);
        }
    }
    context.composed = false;
}
std::uint32_t SemanticColor(std::uint32_t value, Section section) {
    if (!ClassicStyle() || section==Section::NativePanel) return value;
    if(section==Section::Base) {
        if(value==tooltip90::White)return tooltip90::BaseWhite;
        if(value==tooltip90::Gray || value==tooltip90::BaseDisabled)return tooltip90::BaseWhite;
        if(value==tooltip90::Red)return tooltip90::CompareRed;
    }
    if(section==Section::Enchantment && value==tooltip90::Yellow) return tooltip90::EnchantGreen;
    if(section==Section::Enchantment && image
        && (value==Field<std::uint32_t>((void*)image,0xf1c07c4)
            || value==Field<std::uint32_t>((void*)image,0xf1c0734)))
        return tooltip90::EnchantGreen; // AF130's native heading124/body4 defaults
    // These are runtime initialized native theme colors. Compare, rarity and
    // explicit rich-text colors are not flattened into the default color.
    const std::uint32_t defaults[] = {image?Field<std::uint32_t>((void*)image,0xf1c0880):0,
        image?Field<std::uint32_t>((void*)image,0xf1c0730):0, image?Field<std::uint32_t>((void*)image,0xf1c0738):0};
    const bool themeDefault = std::find(std::begin(defaults),std::end(defaults),value)!=std::end(defaults)
        || (section==Section::Footer && value==0xfffab65e);
    if (!themeDefault) return value;
    switch(section) {
    case Section::Base:return tooltip90::BaseWhite;
    case Section::Type: case Section::Level: case Section::Job:
    case Section::Mastery: case Section::Requirement: case Section::Weight: case Section::Durability: case Section::Price:
        return tooltip90::White;
    case Section::Attributes: return tooltip90::White;
    case Section::Effects: return tooltip90::Cyan;
    case Section::MagicSeal: return tooltip90::Cyan;
    case Section::Enchantment: return tooltip90::EnchantGreen;
    case Section::Flavor: return tooltip90::Gray;
    case Section::Footer: case Section::Menu: return tooltip90::DetailGreen;
    default: return value;
    }
}
std::uint32_t RoleColor(int role,std::uint32_t native) {
    // Native role10/119 are also used by profession/skill eligibility. Keep
    // those roles intact; numeric-stat masks have their own source boundary.
    return tooltip90::Palette(role,native);
}
std::uint32_t DisplayRoleColor(int role,std::uint32_t native) {
    return ClassicStyle()?SemanticColor(RoleColor(role,native),context.section):native;
}
std::uint32_t NumericAttributeColor(std::uint32_t color,std::uintptr_t caller) {
    // B3370's STR/INT/VIT/SPR blocks ask role3 for a separate 28-byte rich
    // span after the default color is set. Palette10/default-row changes do
    // not reach that span. These four direct call returns are numeric stat
    // masks; profession/skill filtering uses other calls to the same helper.
    const bool numeric=caller==image+0x30b5fd0 || caller==image+0x30b63f1 ||
                       caller==image+0x30b6828 || caller==image+0x30b6c67;
    if(Active() && context.attributeColors && numeric) {
        color=context.attributeNormalColor;
        if(ClassicStyle()) {
            switch(EmittedSection()) {
            case Section::Base:color=tooltip90::BaseWhite;break;
            case Section::Attributes:color=tooltip90::White;break;
            case Section::Effects:case Section::MagicSeal:color=tooltip90::Cyan;break;
            case Section::Enchantment:color=tooltip90::EnchantGreen;break;
            default:color=SemanticColor(color,context.section);break;
            }
        }
    }
    return color;
}
std::uint32_t __fastcall Resolve(std::uint32_t value, int role) {
    const auto result = resolve(value,role);
    return DisplayRoleColor(role,result);
}
const wchar_t* __fastcall GetText(unsigned id) {
    const auto* result = getText(id);
#ifndef TOOLTIP90_SYNTHETIC
    if(id==100088436 && reinterpret_cast<std::uintptr_t>(_ReturnAddress())==image+0x203950a &&
        custom_option_access::lastPairUnlimited)
        return L"<tstColor::COLOR_POPUP_BASIC>属性变更次数不限。<tstColor::COLOR_POPUP_LOW>确定变更吗？";
#endif
    if (Active()) {
        context.stringId = id;
        const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image;
        // The two native skill producers each format charge in two branches.
        if ((id==2218 && (caller==0x685d815 || caller==0x685da2f))
            || (id==2247 && (caller==0x685b7b9 || caller==0x685b998))) {
            context.petSkillTooltip=true;
            context.petChargeRow=true;
        }
        if(id==60916 && result)context.enchantLabel=result;
        // AF130 formats this saved text through native blob14967FD60 "<%s>".
        // Later GetText calls change stringId before the heading is emitted.
        if(context.section==Section::Enchantment && id==44131 && result)
            context.nativeEnchantHeading=std::wstring(L"<")+result+L">";
        if(context.section==Section::Attributes && BaseId(id))context.baseCandidate=true;
    }
    // 90CN dstr.dat FILE102, native GetStr31011; the formatter still supplies
    // the actual configured hotkey. See tooltip-v2/90-native-text.json.
    if (Active() && context.section==Section::Footer && id==60938) return L"查看详细说明(%s)";
    // 857630 supplies the same native job list to 46229 (Class: %s) and
    // 22333 (%s Unusable). Retain its list and availability color, while the
    // equipment tooltip uses the classic positive eligibility sentence.
    if(ClassicStyle() && (context.section==Section::Job || context.originalTypeProducer)
        && (id==46229 || id==22333))return L"%s可以使用";
    if(Active() && context.weaponFormat && (id==60952 || id==60953))
        return getText(id==60952?2109:2110);
    return result;
}
struct ParseFrame {
    void* payload;
    std::uint32_t before;
    ParseFrame* previous;
    bool output{};
    explicit ParseFrame(void* value):payload(value),before(Field<std::uint32_t>(value,32)),previous(context.parseFrame) {
        auto mapped=SemanticColor(before,EmittedSection(PayloadText(value)));
        // 8695E0 passes this exact native default-format color as well.
        // Change the parser's default before parsing, never an explicit span
        // that merely happens to have the same packed color afterwards.
        if(image && before==Field<std::uint32_t>((void*)image,0xf1c079c)) {
            switch(EmittedSection(PayloadText(value))) {
            case Section::Base:mapped=tooltip90::BaseWhite;break;
            case Section::Attributes:mapped=tooltip90::White;break;
            case Section::Effects:mapped=tooltip90::Cyan;break;
            case Section::Enchantment:mapped=tooltip90::EnchantGreen;break;
            case Section::Flavor:mapped=tooltip90::Gray;break;
            default:break;
            }
        }
        Field<std::uint32_t>(value,32)=mapped;
        context.parseFrame=this;
    }
    ~ParseFrame() {
        // Native clear resets the default to F1C0880 only when parsing
        // produced results. Empty parsing leaves the input untouched.
        if(!output)Field<std::uint32_t>(payload,32)=before;
        context.parseFrame=previous;
    }
};
std::uintptr_t AppendFrom(void* payload,const wchar_t* text,std::uint32_t color,int flag,std::uintptr_t caller) {
    color=NumericAttributeColor(color,caller);
    // AD7E0 emits the quality name first, then this dedicated percentage
    // span. Role100 also colors normal effects, so change only this caller.
    if(ClassicStyle() && context.section==Section::Quality && caller==image+0x30adb14)
        color=tooltip90::Gray;
    if(Active() && context.parseFrame) {
        if(context.parseFrame->payload==payload && caller==image+0x3c8ecd0)
            context.parseFrame->output=true;
        return append(payload,text,color,flag);
    }
    return append(payload,text,Active()?SemanticColor(color,EmittedSection(text)):color,flag);
}
std::uintptr_t __fastcall Append(void* payload,const wchar_t* text,std::uint32_t color,int flag) {
    return AppendFrom(payload,text,color,flag,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
std::uintptr_t __fastcall Parse(void* payload) {
    if(!ClassicStyle() || !payload)return parse(payload);
    ParseFrame parsedFrame(payload);
    return parse(payload);
}
void Compose(void* owner, int* line);

char __fastcall Rebuild(void* window, void* item) {
    ContextScope scope(window);
    const char result = rebuild(window, item);
    return result;
}
char __fastcall Reset(void* window, void* item) {
    OwnerScope ownerScope(window);
    const char result = reset(window, item);
    if (context.window == window) {
        context.equipment = IsEquipment(window);
        if (context.equipment) Field<float>(window, 1436) = tooltip90::LinePitch();
    }
    return result;
}
char __fastcall Mask(std::uint32_t flags) {
    // FFFF selects the full modern callback set and must retain native behavior.
    // Bit1 is theme color remapping; bit2 filters empty section lines.
    if (ClassicStyle() && (flags == 1 || flags == 2)) return 0;
    return mask(flags);
}
std::uint64_t __fastcall Palette(int role) {
    const auto native = static_cast<std::uint32_t>(palette(role));
    return DisplayRoleColor(role,native);
}
char __fastcall Pipeline(void* window, int* line) {
    OwnerScope ownerScope(window);
    if (Active(window)) Field<float>(window, 1436) = tooltip90::LinePitch();
    char result;
    { StageCapture capture(window,line,tooltip90::Stage::Native,0x30cc4d0,0,false);
      result = pipeline(window, line); }
    // Legacy calls this pipeline and continues adding rows afterwards. Its
    // live parent capture owns that unfinished construction; changing the
    // vector here would invalidate its native cursors and exclusive ranges.
    if (Active(window) && !context.capture) Compose(window,line);
    Normalize(window);
    return result;
}
char __fastcall Ordinary(void* window, int* line) {
    OwnerScope ownerScope(window);
    const char result = ordinary(window, line);
    Normalize(window);
    return result;
}
char __fastcall Legacy(void* window, int* line) {
    OwnerScope ownerScope(window);
    char result;
    { StageCapture capture(window,line,tooltip90::Stage::Native,0x6894f60,0,false);
      result = legacy(window, line); }
    if (Active(window) && !context.capture) Compose(window,line);
    Normalize(window);
    return result;
}

struct IndentScope {
    void* window{}; int previous{};
    IndentScope(void* owner, bool nonempty) {
        if (Active(owner) && context.title && !context.titleEmitted && nonempty) {
            context.titleEmitted = true;
            window = owner;
            previous = Field<int>(window, 2232);
            if (previous < 7) Field<int>(window, 2232) = 7;
        }
    }
    ~IndentScope() { if (window) Field<int>(window, 2232) = previous; }
};
struct TitlePixelScope {
    void* window{}; float previous{};
    explicit TitlePixelScope(void* owner,const wchar_t* text) {
        if(Active(owner) && (context.title
            || (context.section==Section::Enchantment && Field<float>(owner,2236)==15.0f
                && text && !context.nativeEnchantHeading.empty()
                && std::wcscmp(text,context.nativeEnchantHeading.c_str())==0))) {
            window=owner;
            previous=Field<float>(window,2236);
            // AC030 sets title pixel indent35; 90 already reserves its icon
            // with seven U+0020. AF130 sets heading indent15 around its two
            // Plain calls; 90's ordinary enchant heading has zero pixel X.
            // Nested enchant property indentation remains native spaces.
            Field<float>(window,2236)=0.0f;
        }
    }
    ~TitlePixelScope(){if(window)Field<float>(window,2236)=previous;}
};
void __fastcall Wrap(void* window, int* line, const wchar_t* text, void* desc, std::uint32_t color);
void __fastcall Plain(void* window, int line, const wchar_t* text, void* desc,
                      std::uint32_t color, char flag, int special) {
    OwnerScope ownerScope(window);
    if (Active(window) && context.petChargeRow && desc==reinterpret_cast<void*>(image+DescriptorRvas[1])) {
        context.petChargeRow=false;
        const auto first=RowCount(window);
        const float indent=Field<float>(window,2236);
        Field<float>(window,2236)=0.0f;
        // Charge already has its own line. Give it the same left inset as the
        // skill title so the old right-hand indent cannot push it off-frame.
        plain(window,line,text,Descriptor(window,reinterpret_cast<void*>(image+DescriptorRvas[0])),color,flag,special);
        Field<float>(window,2236)=indent;
        MarkAdded(first,Section::Other);
        context.stringId=0;
        return;
    }
    std::wstring spText=Active(window)?OptionDisplayText(text):std::wstring{};
    if(!spText.empty())text=spText.c_str();
    if(Active(window) && context.onlySpeed) {
        if(context.stringId!=1033 && context.stringId!=1034)return;
        color=tooltip90::Cyan;
    }
    if (Active(window) && tooltip90::IsFameValueLine(text)) return;
    // CBBA0's 6860DF0 leaf formats DSTR101034697 ("%s not equippable"),
    // sends one Plain, then increments this very cursor at 68610C3. Suppress
    // only that display line and cancel its pending increment. The actual
    // class/weapon eligibility and CBBA0's other requirements remain native.
    if(ClassicStyle(window) && context.stringId==101034697 && context.capture
        && context.capture->producer==0x30cbba0 && context.capture->line
        && *context.capture->line==line) {
        --*context.capture->line;
        context.stringId=0;
        return;
    }
    // ADFF0 and its ordinary 857020 replacement each emit one Level PlainRight
    // without measurement. FC50 measures/splits with the actual font, then
    // emits each fragment through the same PlainRight, flag0/special0. Retain
    // the real producer cursor: ADFF0 increments before Plain, 857020 after it.
    // Add only N-1 immediately, so both native increment orders remain valid.
    // F870 calls F8A0 internally; its return site is not the producer's caller.
    if(Active(window) && context.levelCursor && context.section==Section::Level
        && !context.emissionDepth && flag==0 && special==0 && text && *text
        && Descriptor(window,desc)==equipmentDescriptors[1].data()
        && Field<float>(equipmentDescriptors[1].data(),4)==tooltip90::BodyWidth) {
        int end=line;
        Wrap(window,&end,text,equipmentDescriptors[1].data(),color);
        const int extra=std::max(0,end-line-1);
        *context.levelCursor+=extra;
        return;
    }
    // 684E150 emits one eligibility sentence through vfunc336. Its F870
    // thunk sets special=0 before F8A0, regardless of the caller's seventh
    // argument. Only this producer scope converts it to native measured Wrap.
    if (Active(window) && context.jobPlainWrap && !context.emissionDepth
        && special==0 && text && *text && EmittedSection(text,line,desc)==Section::Job) {
        int end=line;
        Wrap(window,&end,text,reinterpret_cast<void*>(image+DescriptorRvas[0]),color);
        context.jobWrappedEnd=std::max(context.jobWrappedEnd,end);
        return;
    }
    // Authored effect/description sentences also have native one-line Plain
    // producers. A descriptor width alone cannot wrap them. Use the native
    // measured emitter and its real producer cursor, as for the Level path.
    // Do not touch the two-column metadata, rich spans or dedicated panels.
    const auto bodyRole=EmittedSection(text,line,desc);
    if(ClassicStyle(window) && !context.onlySpeed && context.capture && context.capture->cursorOwned
        && context.capture->line && !context.emissionDepth && flag==0 && special==0
        && text && *text && (bodyRole==Section::Effects || bodyRole==Section::Description || bodyRole==Section::Flavor)
        && Descriptor(window,desc)==equipmentDescriptors[0].data()) {
        int end=line;
        Wrap(window,&end,text,equipmentDescriptors[0].data(),color);
        *context.capture->line+=std::max(0,end-line-1);
        return;
    }
    IndentScope indent(window, text && *text);
    TitlePixelScope titlePixels(window,text);
    const auto before = Active(window)?RowCount(window):0;
    const auto section = EmittedSection(text,line,desc);
    const bool typeLabel=Active(window) && context.originalTypeProducer
        && context.section==Section::Type && context.stringId==21088;
    const bool skillEnumeration=Active(window) && !context.emissionDepth && SkillEnumeration(text);
    plain(window, line, text, Descriptor(window,desc), Active(window)?SemanticColor(color,section):color, flag, special);
    if(skillEnumeration)CaptureSkillEnumeration(window,before);
    if (Active(window)) {
        MarkAdded(before,section);
        if(typeLabel && RowCount(window)>before)context.typeLabelEmitted=true;
    }
    if (Active(window) && !context.emissionDepth){context.baseCandidate=false;context.stringId=0;}
}
void WrapFrom(void* window, int* line, const wchar_t* text, void* desc, std::uint32_t color,std::uintptr_t caller) {
    OwnerScope ownerScope(window);
    std::wstring spText=Active(window)?OptionDisplayText(text):std::wstring{};
    if(!spText.empty())text=spText.c_str();
    if(Active(window) && context.onlySpeed)return;
    if (Active(window) && tooltip90::IsFameValueLine(text)) return;
    // The normal C1280 replacement uses 857630, whose ordinary Job sentence
    // chooses Right before vslot344 performs native measurement/splitting.
    // 90's corresponding sentence is measured/emitted with Left. Changing
    // only the completed row alignment cannot join pre-split fragments.
    const auto section=EmittedSection(text,-1,desc);
    if(Active(window) && context.legacyJobProducer && section==Section::Job && caller==image+0x685889b
        && (desc==reinterpret_cast<void*>(image+DescriptorRvas[1])
            || desc==equipmentDescriptors[1].data()))
        desc=reinterpret_cast<void*>(image+DescriptorRvas[0]);
    auto* adapted=Descriptor(window,desc);
    const bool petUsage=ClassicStyle(window) && context.petUsageHint && context.stringId==101038800
        && caller==image+0x68727ed && adapted;
    if (petUsage) {
        std::memcpy(petUsageDescriptor.data(),adapted,petUsageDescriptor.size());
        Field<float>(petUsageDescriptor.data(),4)=176.0f;
        adapted=petUsageDescriptor.data();
    }
    const bool effect=ClassicStyle(window) && !context.magicSeal && !context.customOptions
        && (petUsage || section==Section::Effects || section==Section::Description || section==Section::Flavor)
        && adapted && text && tooltip90_description::Chinese(text);
    const auto priorCursor=context.effectWrapCursor;
    const bool skillEnumeration=Active(window) && !context.emissionDepth && SkillEnumeration(text);
    const auto skillRowBegin=skillEnumeration?RowCount(window):0;
    const auto priorMode=effect?Field<Byte>(adapted,112):Byte{};
    if(effect){context.effectWrapCursor=line;Field<Byte>(adapted,112)=0;}
    if(Active(window))++context.emissionDepth;
    wrap(window, line, text, adapted, Active(window)?SemanticColor(color,section):color);
    if(skillEnumeration)CaptureSkillEnumeration(window,skillRowBegin);
    if(effect){Field<Byte>(adapted,112)=priorMode;context.effectWrapCursor=priorCursor;}
    if(Active(window)){--context.emissionDepth;context.baseCandidate=false;context.stringId=0;}
}
void __fastcall Wrap(void* window, int* line, const wchar_t* text, void* desc, std::uint32_t color) {
    WrapFrom(window,line,text,desc,color,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
std::uintptr_t __fastcall Rich(void* window, int line, void* row, void* desc) {
    OwnerScope ownerScope(window);
    if(Active(window) && context.onlySpeed)return 0;
    if (Active(window) && tooltip90::IsFameValueLine(RowText(row))) return 0;
    IndentScope indent(window, Field<std::uint64_t>(row, 40) != 0);
    TitlePixelScope titlePixels(window,RowText(row));
    const auto before = Active(window)?RowCount(window):0;
    const bool skillEnumeration=Active(window) && !context.emissionDepth && SkillEnumeration(RowText(row));
    const auto result = rich(window, line, row, Descriptor(window,desc));
    if(skillEnumeration)CaptureSkillEnumeration(window,before);
    if (Active(window)) MarkAdded(before,EmittedSection(RowText(row),line,desc));
    if (Active(window) && !context.emissionDepth){context.baseCandidate=false;context.stringId=0;}
    return result;
}
std::uintptr_t RichWrapFrom(void* window, int* line, void* payload, void* desc, std::uintptr_t caller) {
    OwnerScope ownerScope(window);
    if(Active(window) && context.onlySpeed)return 0;
    if (Active(window) && tooltip90::IsFameValueLine(PayloadText(payload))) return 0;
    if(Active(window) && context.explain.active && PayloadText(payload)
        && std::wcsstr(PayloadText(payload),L"所有非觉醒技能等级 +1"))
        context.compactSkillSummary=true;
    const bool skillEnumeration=Active(window) && !context.emissionDepth && SkillEnumeration(PayloadText(payload));
    const bool optionHeader=Active(window)&&context.newRandomOptions&&context.pendingOptionHeader>=0;
    if(optionHeader)context.pendingOptionHeader=-1;
    const auto emit=[&](void* actualDescriptor) {
        struct HeaderInset {
            void* owner{};int characters{};float pixels{};
            HeaderInset(void* window,bool header):owner(header?window:nullptr) {
                if(owner){characters=Field<int>(owner,2232);pixels=Field<float>(owner,2236);
                    Field<int>(owner,2232)=0;Field<float>(owner,2236)=pixels+option_visual::IconColumn;}
            }
            ~HeaderInset(){if(owner){Field<int>(owner,2232)=characters;Field<float>(owner,2236)=pixels;}}
        } inset(window,optionHeader);
        const auto before=(optionHeader||skillEnumeration)?RowCount(window):0;
        auto* adapted=Descriptor(window,actualDescriptor);
        const bool equipmentExplain=context.explain.active && PayloadText(payload) && *PayloadText(payload);
        const auto oldMode=equipmentExplain?Field<Byte>(adapted,112):Byte{};
        if(equipmentExplain) {
            auto& source=context.explain;
            source.target|=std::wcsstr(PayloadText(payload),L"受身蹲伏")!=nullptr;
            source.caller=caller;
            if(!source.divider) {
                const auto count=RowCount(window);
                auto* last=count?Field<Byte*>(window,1632)+(count-1)*248:nullptr;
                const bool existing=last && !Field<std::uint64_t>(last,40)
                    && Field<Byte>(last,56) && Field<int>(last,0)+1==*line;
                if(!existing) {
                    Plain(window,*line,L"",adapted,
                        Field<std::uint32_t>(reinterpret_cast<void*>(image),0xf1c0880),1,0);
                    ++*line;
                }
                source.divider=true;
            } else if(source.richCalls) {
                const auto count=RowCount(window);
                auto* last=count?Field<Byte*>(window,1632)+(count-1)*248:nullptr;
                if(last && Field<std::uint64_t>(last,40)
                    && Field<int>(last,0)+std::max(1,Field<int>(last,216))==*line)++*line;
            }
            ++source.richCalls;
            source.richActive=true;source.segment=0;source.emptySegment=false;
            Field<Byte>(adapted,112)=0;
        }
        if(Active(window))++context.emissionDepth;
        const auto result=richWrap(window,line,payload,adapted);
        if(skillEnumeration)CaptureSkillEnumeration(window,before);
        if(equipmentExplain) {
            Field<Byte>(adapted,112)=oldMode;
            context.explain.richActive=false;
        }
        if(Active(window)){--context.emissionDepth;context.baseCandidate=false;context.stringId=0;}
        if(optionHeader&&RowCount(window)>before)
            option_visual::Attach(Field<Byte*>(window,1632)+before*248,inset.pixels);
        return result;
    };
    if(Active(window) && context.originalTypeProducer) {
        // C1280 clears its Type payload before these dedicated extra rows.
        // The common "(%s)" formatter cannot identify a row's business role.
        if(caller==image+0x30c2276 || caller==image+0x30c241f) {
            SectionScope job(Section::Job);
            return emit(reinterpret_cast<void*>(image+DescriptorRvas[0]));
        }
        if(caller==image+0x30c2795) {
            // Modern output/support/helper eligibility has no 90 equivalent.
            // Retain its gates/content; adapt it as a full-width requirement
            // with the actual wrapping cursor, before ordinary body stages.
            SectionScope requirement(Section::Requirement);
            StageCapture capture(window,line,tooltip90::Stage::Requirement,0x30c1280);
            return emit(reinterpret_cast<void*>(image+DescriptorRvas[0]));
        }
    }
    return emit(desc);
}
std::uintptr_t __fastcall RichWrap(void* window, int* line, void* payload, void* desc) {
    return RichWrapFrom(window,line,payload,desc,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
std::uintptr_t __fastcall CustomOptionHeading(void* output,void* record,int slot) {
    const bool enabled=Active()&&context.newRandomOptions;
    const auto result=custom_growth::Heading(output,record,slot,enabled);
    if(enabled&&slot>=0&&slot<6&&custom_growth::Find(Field<std::uint16_t>(record,239+slot*2)))
        context.pendingOptionHeader=slot;
    return result;
}
using CustomOptionBodyFn=bool(__fastcall*)(void*,int*,void*);
CustomOptionBodyFn customOptionBody;
bool __fastcall CustomOptionBody(void* window,int* line,void* producer) {
    OwnerScope ownerScope(window);
    if(!Active(window)||!context.newRandomOptions)return customOptionBody(window,line,producer);
    // A1920's per-option context holds its actual slot at +84 and emits
    // separate ordinary/buff stages at +81. Use the owned instance ID, so
    // title text, translations and another option's last heading are irrelevant.
    const auto slot=Field<int>(producer,84);
    if(slot<0||slot>=6)return customOptionBody(window,line,producer);
    auto* item=Field<void*>(window,1504);
    using RecordGetter=void*(__fastcall*)(void*);
    auto* record=item?Field<RecordGetter>(Field<void*>(item,0),1080)(item):nullptr;
    const auto id=record?Field<std::uint16_t>(record,239+slot*2):0;
    const auto* authored=custom_option_text::Find(id);
    if(!authored)return customOptionBody(window,line,producer);
    if(Field<Byte>(producer,81)!=0)return false;
    // Use the same body palette role as the native 1430A3200 producer.
    struct NativePayload {
        alignas(8) Byte data[64]{};
        NativePayload() { reinterpret_cast<void*(__fastcall*)(void*)>(image+0x5a40060)(data); }
        ~NativePayload() { reinterpret_cast<void(__fastcall*)(void*)>(image+0x573860)(data); }
    } payload;
    const auto color=Resolve(Field<std::uint32_t>(reinterpret_cast<void*>(image),0xf1c079c),102);
    Field<std::uint32_t>(payload.data,32)=color;
    Append(payload.data,authored->text,color,0);
    RichWrap(window,line,payload.data,reinterpret_cast<void*>(image+DescriptorRvas[0]));
    return true;
}
std::uintptr_t __fastcall Header(void* window, int* line) {
    OwnerScope ownerScope(window);
    SectionScope section(Section::Header);
    const bool oldTitle = context.title;
    const bool oldEmitted = context.titleEmitted;
    const int oldIndent=Active(window)?Field<int>(window,2232):0;
    if (Active(window)) { context.title = true; context.titleEmitted = false; }
    // 90's main producer sets indent7 around the complete title producer,
    // so all wrapped name fragments share the icon column indentation.
    if(Active(window) && oldIndent<7)Field<int>(window,2232)=7;
    const auto result = header(window, line);
    if(Active(window)){context.headerEnd=*line;Field<int>(window,2232)=oldIndent;}
    context.title = oldTitle;
    context.titleEmitted = oldEmitted;
    return result;
}
std::uintptr_t __fastcall Separator(void* window,int* lines) {
    OwnerScope ownerScope(window);
    // A8ED0 receives a line counter followed by its boundary vector. Its
    // first empty row reserves title/icon height (row+220=30 or 48), and is
    // produced after AC030 has left the Header scope. Retain that boundary
    // in the header; subsequent callback separators retain their own role.
    if(Active(window) && lines && context.headerEnd>=0 && *lines==context.headerEnd) {
        SectionScope scope(Section::Header);
        return separator(window,lines);
    }
    return separator(window,lines);
}
std::uintptr_t __fastcall TitleWrap(void* window,int* line,const wchar_t* text,void* desc,float width,std::uint32_t color) {
    OwnerScope ownerScope(window);
    // 90's title is measured before Plain adapts the descriptor to 194:
    // 312E260 starts with 183, and 312B220 reserves 35 for the icon.
    // AC030's ordinary title passes 180-45 to this measured wrap entry.
    auto* adapted=Descriptor(window,desc);
    if(Active(window) && context.title && width==135.0f)
        width=tooltip90::TitleWidth;
    return titleWrap(window,line,text,adapted,width,color);
}
void __fastcall Hint(void* window,unsigned* line,unsigned id,int color) {
    OwnerScope ownerScope(window);
    if(!Active(window) || id!=101038800){hint(window,line,id,color);return;}
    SectionScope scope(Section::Footer);
    const bool previous=context.petUsageHint;
    context.petUsageHint=context.petSkillTooltip;
    hint(window,line,id,static_cast<int>(tooltip90::DetailGreen));
    context.petUsageHint=previous;
}
void __fastcall Commit(void* window, void* metadata) {
    OwnerScope ownerScope(window);
    if (Active(window)) {
        Normalize(window);
        Field<float>(metadata, 92) = tooltip90::LinePitch();
    }
    commit(window, metadata);
}
// The two native classic height consumers read only the last row. A sorted
// vector can finish in a shorter comparison fragment inside an earlier span.
std::uintptr_t ClassicExtent(void* rows,void* metadata,std::uintptr_t nativeResult) {
    if(!HasManagedRows(rows) || (Field<std::uint32_t>(metadata,88)&16))return nativeResult;
    auto* first=Field<Byte*>(rows,0);
    auto* last=Field<Byte*>(rows,8);
    int end=Field<int>(first,0);
    for(auto* row=first;row<last;row+=248)
        end=std::max(end,Field<int>(row,0)+std::max(1,Field<int>(row,216)));
    return static_cast<unsigned>(end-Field<int>(first,0));
}
std::uintptr_t __fastcall Height(void* rows,void* metadata) {
    OwnerScope ownerScope(rows?reinterpret_cast<void*>(reinterpret_cast<std::uintptr_t>(rows)-1632):nullptr);
    if(Active() && rows==static_cast<Byte*>(context.window)+1632)
        Compose(context.window,nullptr);
    return ClassicExtent(rows,metadata,height(rows,metadata));
}
std::uintptr_t __fastcall FrameLines(void* rows,void* metadata) {
    // B6380 separately sizes frames from the copied page vector. Keep the
    // same maximum end as the B6410 producer/cache measurement above.
    return ClassicExtent(rows,metadata,frameLines(rows,metadata));
}
__m128 __fastcall PageRows(void* rows,void* metadata) {
    if(HasEquipmentRows(rows)) {
        auto* first=Field<Byte*>(rows,0);
        auto* last=Field<Byte*>(rows,8);
        int origin=Field<int>(first,0);
        for(auto* row=first;row<last;row+=248) {
            const auto position=Field<int>(row,0);
            const bool newPage=row==first || position-origin>=41;
            Field<unsigned char>(row,128)=newPage?1:0;
            if(newPage)origin=position;
        }
    }
    return pageRows(rows,metadata);
}
bool StartsStackedColumn(void* page) {
    // Both native stacked producers compute Y=(stackLine-originLine)*pitch.
    // Recover the zero stack line from copied metadata; X also includes native
    // object gaps and extra widths, so dividing X by 194 would be incorrect.
    const auto y=Field<float>(page,4);
    const auto origin=static_cast<float>(Field<int>(page,112))*Field<float>(page,148);
    const auto error=std::numeric_limits<float>::epsilon()*(std::abs(y)+std::abs(origin)+1.0f);
    return std::isfinite(y) && std::isfinite(origin) && std::abs(y+origin)<=error;
}
void AdaptPages(bool stacked) {
    pageGeometry={};
    auto* output=pageVector();
    auto* first=output?Field<Byte*>(output,0):nullptr;
    auto* last=output?Field<Byte*>(output,8):nullptr;
    if(!first || last<first || (last-first)%168 || last-first>168*8192)return;
    float delta=0;
    for(auto* column=first;column<last;) {
        auto* end=column+168;
        if(stacked)while(end<last && !StartsStackedColumn(end))end+=168;
        float extra=0;
        for(auto* page=column;page<end;page+=168) {
            Field<float>(page,0)+=delta;
            if(HasEquipmentRows(page+16))extra=std::max(extra,tooltip90::ColumnExpansion*Field<float>(page,8));
        }
        // Native B7330 advances once per page; B7BA0/B83B0 advance once per
        // horizontal column. Keep every native gap8 and extra-position term.
        delta+=extra;
        column=end;
    }
    pageGeometry={output,first,last,delta};
}
bool __fastcall Pages() {
    const auto result=pages();
    AdaptPages(false);
    return result;
}
bool __fastcall StackedPages() {
    const auto result=stackedPages();
    AdaptPages(true);
    return result;
}
bool __fastcall TreePages(void* tree) {
    const auto result=treePages(tree);
    AdaptPages(true);
    return result;
}
__m128 TotalWidthFrom(std::uintptr_t caller) {
    auto result=totalWidth();
    // B7170 passes XMM0 width directly to B8BE0's screen-edge placement.
    // Its B7000 result is independent of page.X. Consume this pass's column
    // expansion once at that exact callsite, preserving all other XMM lanes.
    if(caller!=image+0x68b72b7)return result;
    const auto geometry=pageGeometry;
    pageGeometry={};
    if(!geometry.extra)return result;
    auto* output=pageVector();
    if(output==geometry.vector && output
        && Field<Byte*>(output,0)==geometry.first && Field<Byte*>(output,8)==geometry.last)
        result=_mm_add_ss(result,_mm_set_ss(geometry.extra));
    return result;
}
__m128 __fastcall TotalWidth() {
    return TotalWidthFrom(reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
std::uintptr_t __fastcall Frame(void* page) {
    const auto before=sizingEquipment;
    sizingEquipment=HasEquipmentRows(static_cast<Byte*>(page)+16);
    struct Restore { bool before; ~Restore(){sizingEquipment=before;} } restore{before};
    return frame(page);
}
std::uintptr_t FrameSizeFrom(void* owner,float width,float heightValue,std::uintptr_t caller) {
    // PE confirms width in XMM1, height in XMM2. Keep native special branch
    // margins (+24/+12) while coupling the ordinary 192 frame to FrameWidth.
    const bool frameCall=caller==image+0x68bb8d0 || caller==image+0x68bb98d || caller==image+0x68bbcc0;
    if(sizingEquipment && frameCall && (width==192.0f || width==216.0f || width==204.0f))width+=tooltip90::FrameExpansion;
    return frameSize(owner,width,heightValue);
}
std::uintptr_t __fastcall FrameSize(void* owner,float width,float heightValue) {
    return FrameSizeFrom(owner,width,heightValue,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
thread_local std::array<void*,3> rightAlignmentDescriptors{};
thread_local bool rightAlignmentActive{};
struct RightEdgeScope {
    std::array<void*,3> previous;
    explicit RightEdgeScope(void* rows):previous(rightAlignmentDescriptors) {
        rightAlignmentDescriptors={};
        auto* first=Field<Byte*>(rows,0);
        auto* last=Field<Byte*>(rows,8);
        for(auto* row=first;row<last;row+=248)
            for(std::size_t i=0;i<equipmentDescriptors.size();++i) {
                auto* desc=equipmentDescriptors[i].data();
                if(Field<void*>(row,8)==desc
                    && Field<unsigned char>(desc,10)==2 && Field<float>(desc,116)==1.0f
                    && Field<float>(desc,4)==tooltip90::BodyWidth) {
                    rightAlignmentDescriptors[i]=desc;
                }
            }
    }
    ~RightEdgeScope(){rightAlignmentDescriptors=previous;}
};
struct AlignmentWidthScope {
    void* descriptor{};float previous{};
    explicit AlignmentWidthScope(void* desc) {
        if(desc && !rightAlignmentActive
            && std::find(rightAlignmentDescriptors.begin(),rightAlignmentDescriptors.end(),desc)!=rightAlignmentDescriptors.end()
            && Field<unsigned char>(desc,10)==2 && Field<float>(desc,116)==1.0f
            && Field<float>(desc,4)>=0.0f) {
            descriptor=desc;previous=Field<float>(desc,4);
            // 90 Right max(0,width-W); these two modern alignment helpers
            // subtract1. Limit the compensation to alignment calculation:
            // FACB50's separate truncation/wrap budget must remain194.
            rightAlignmentActive=true;
            Field<float>(desc,4)=previous+1.0f;
        }
    }
    ~AlignmentWidthScope(){if(descriptor){Field<float>(descriptor,4)=previous;rightAlignmentActive=false;}}
};
using AlignFn=float(__fastcall*)(void*,const wchar_t*);
using ManagedAlignFn=float(__fastcall*)(void*,void*,const wchar_t*);
using DrawOptionRowFn=std::uintptr_t(__fastcall*)(void*,void*,float,float,void*);
using EquipmentFontWidthFn=float(__fastcall*)(void*,const wchar_t*,int,void*);
DrawOptionRowFn drawOptionRowOriginal;
EquipmentFontWidthFn equipmentFontWidthOriginal;
AlignFn alignText;
ManagedAlignFn managedAlignText;
float __fastcall AlignText(void* desc,const wchar_t* text) {
    AlignmentWidthScope scope(desc);
    return alignText(desc,text);
}
float __fastcall ManagedAlignText(void* manager,void* desc,const wchar_t* text) {
    AlignmentWidthScope scope(desc);
    return managedAlignText(manager,desc,text);
}
std::uintptr_t __fastcall DrawOptionRow(void* renderer,void* row,float x,float y,void* a5) {
    option_percent::RowScope literal(OptionDescriptor(Field<void*>(row,8)));
    return drawOptionRowOriginal(renderer,row,x,y,a5);
}
std::uintptr_t __fastcall Draw(void* owner,int offset,void* rows) {
    const bool equipmentRows=HasEquipmentRows(rows);
    if(equipmentRows) {
        if(offset==180)offset=static_cast<int>(tooltip90::BodyWidth); // native comparison-vector body offset
        offset-=2; // native X inset9 becomes the source90 inset7
    }
    if(equipmentRows) {
        // E40 applies one X offset to a whole copied page. Mixed pages use
        // the classic inset7 for ordinary rows; native panel rows keep their
        // own inset9 after that common -2 translation. This is local to this
        // draw and never changes the cached/native producer indentation.
        struct PanelInsetScope {
            std::vector<std::pair<Byte*,float>> saved;
            explicit PanelInsetScope(void* vector) {
                auto* first=Field<Byte*>(vector,0);auto* last=Field<Byte*>(vector,8);
                for(auto* row=first;row<last;row+=248)
                    if(PanelDescriptor(Field<void*>(row,8)))saved.emplace_back(row,Field<float>(row,224));
                for(const auto& entry:saved)Field<float>(entry.first,224)=entry.second+2.0f;
            }
            ~PanelInsetScope(){for(const auto& entry:saved)Field<float>(entry.first,224)=entry.second;}
        } nativeInsets(rows);
        RightEdgeScope rightEdge(rows);
        return draw(owner,offset,rows);
    }
    return draw(owner,offset,rows);
}
void __fastcall Fame(void* window, void* text) {
    OwnerScope ownerScope(window);
    // This producer contains only main fame/forge fame/comparison fame.
    if (!Active(window) || !tooltip90::HideFame()) fame(window, text);
}

// Hook boundaries are native producers, not localized words in item prose.
constexpr std::array<std::uint32_t,29> ProducerRvas = {
    0x30ad7e0,0x30adff0,0x30c1280,0x30ae590,0x6863640,0x30b2f00,0x30abb00,0x6881240,
    0x30cb570,0x30cbd30,0x30cc260,0x30cc3d0,0x30c7a90,0x30c3ad0,0x30cbba0,0x30cb2a0,
    0x685f750,0x686ae00,0x684e150,0x30af130,0x30cc430,0x30cb250,0x30cb270,0x30cb3f0,
    0x6867c20,0x6866e60,0x684f2b0,0x6866fc0,0x30cb370
};
constexpr std::array<Section,29> ProducerSections = {
    Section::Quality,Section::Level,Section::Type,Section::Weight,Section::Restriction,
    Section::Durability,Section::Price,Section::Requirement,Section::Attributes,Section::Effects,
    Section::Effects,Section::Effects,Section::Footer,Section::Menu,Section::Effects,Section::Effects,
    Section::HeaderNotice,Section::Restriction,Section::Job,Section::Enchantment,
    Section::Other,Section::Other,Section::Other,Section::HeaderNotice,
    Section::Job,Section::Other,Section::Other,Section::Other,Section::HeaderNotice
};
std::array<ProduceFn,29> producers{};
Produce3Fn auction;
ProduceFn weapon;
Produce3Fn nativeWeaponSpeed;
using SpeedGateFn=bool(__fastcall*)(void*);
SpeedGateFn weaponSpeedAllowed;
template<class Fn> Fn Native(std::uint32_t rva) { return reinterpret_cast<Fn>(image+rva); }
template<class Result> Result Virtual(void* object,std::size_t offset) {
    return reinterpret_cast<Result(__fastcall*)(void*)>(Field<std::uintptr_t*>(object,0)[offset/8])(object);
}
bool __fastcall NativeWeaponSpeedAllowed(void* equip) {
    auto* player=Native<void*(__fastcall*)()>(0x2eea7f0)();
    return !Native<unsigned char(__fastcall*)(void*,void*)>(0x2f2ad50)(player,equip);
}
template<std::size_t Index> std::uintptr_t __fastcall Produce(void* owner,int* line) {
    OwnerScope ownerScope(owner);
    if (!Active(owner)) {
        if constexpr (Index==25) {
            reinterpret_cast<void(__fastcall*)(void*,int*)>(producers[Index])(owner,line);
            return 0;
        } else if constexpr (Index==28) {
            return reinterpret_cast<unsigned char(__fastcall*)(void*,int*)>(producers[Index])(owner,line);
        } else return producers[Index](owner,line);
    }
    SectionScope scope(ProducerSections[Index]);
    constexpr auto stage=Index==7?tooltip90::Stage::Requirement:
        Index==19?tooltip90::Stage::Ability:tooltip90::Stage::Native;
    // These boundaries receive the actual callback cursor. CC4D0's outer
    // argument is not that cursor: it passes a local v10 to its callbacks.
    StageCapture capture(owner,line,stage,ProducerRvas[Index]);
    if constexpr (Index==28) {
        // D590 conditionally registers CB370 before the title callback.
        // It emits GetText100086283 centered at the old line, advances once,
        // and returns AL. CC4D0 owns the following separator; do not add it here.
        return reinterpret_cast<unsigned char(__fastcall*)(void*,int*)>(producers[Index])(owner,line);
    }
    if constexpr (Index==25) {
        // 6866E60's original has a void return; its actual owner/cursor ABI
        // still matches the callback arguments. Do not consume an undefined RAX.
        reinterpret_cast<void(__fastcall*)(void*,int*)>(producers[Index])(owner,line);
        return 0;
    }
    if constexpr (Index==1) {
        LevelCursorScope level(line);
        auto* equip=Field<void*>(owner,1504);
        if (equip && !Virtual<unsigned char>(equip,816))
            return Native<ProduceFn>(0x6857020)(owner,line);
        return producers[Index](owner,line);
    } else if constexpr (Index==2) {
        const auto original=[&]() {
            OriginalTypeScope type;
            const auto result=producers[Index](owner,line);
            // The source-limited 21088 branch emits only PlainLeft, then
            // advances the original cursor once. Keep that complete native
            // interval in Requirement; a Plain-local capture would miss ++.
            if(context.typeLabelEmitted && capture.eventId) {
                capture.stage=tooltip90::Stage::Requirement;
                context.events[capture.eventId-1].stage=tooltip90::Stage::Requirement;
            }
            return result;
        };
        auto* equip=Field<void*>(owner,1504);
        auto* record=equip?Virtual<Byte*>(equip,1008):nullptr;
        if (!record || Field<unsigned char>(record,7354)) return original();
        // Modern-only qualification text is retained on the native path.
        bool extra=Field<int>(record,2000)>0;
        if (Field<std::uint64_t>(record,1752)) {
            auto* item=Field<void*>(owner,1472);
            using TestFn=unsigned char(__fastcall*)(void*,int);
            if (!item || !reinterpret_cast<TestFn>(Field<std::uintptr_t*>(item,0)[160/8])(item,1)
                || Virtual<void*>(item,1032)!=record) extra=true;
        }
        if (!extra) {
            // Strong reference assignment is native; never memcpy a smart ptr.
            Native<void*(__fastcall*)(void*,void*)>(0x4cfad0)(static_cast<Byte*>(owner)+2048,static_cast<Byte*>(owner)+1488);
            Field<void*>(owner,2064)=equip;
            Native<ProduceFn>(0x6867ab0)(owner,line);
            SectionScope job(Section::Job);
            LegacyJobScope legacyJob;
            return Native<ProduceFn>(0x6857630)(owner,line);
        }
        return original();
    }
    if constexpr (Index==18) {
        const int previous=context.jobWrappedEnd;
        const bool previousWrap=context.jobPlainWrap;
        context.jobWrappedEnd=-1;
        context.jobPlainWrap=true;
        const auto result=producers[Index](owner,line);
        *line=std::max(*line,context.jobWrappedEnd);
        context.jobWrappedEnd=previous;
        context.jobPlainWrap=previousWrap;
        return result;
    }
    return producers[Index](owner,line);
}
std::uintptr_t __fastcall Auction(void* owner,int* line,int mode) {
    OwnerScope ownerScope(owner);
    if (!Active(owner)) return auction(owner,line,mode);
    // GetText 101034375..378/416/417/424 are auction prices/status.
    // This helper is not the operation/transaction lock hint producer.
    SectionScope scope(Section::Tail);
    StageCapture capture(owner,line,tooltip90::Stage::Native,0x684a760);
    return auction(owner,line,mode);
}
std::uintptr_t __fastcall Weapon(void* owner,int* line) {
    OwnerScope ownerScope(owner);
    if(!Active(owner))return weapon(owner,line);
    SectionScope scope(Section::Effects);
    auto* equip=Field<void*>(owner,1504);
    auto* type=equip?Virtual<int*>(equip,1040):nullptr;
    const bool weaponCategory=type && *type==12;
    StageCapture capture(owner,line,weaponCategory?tooltip90::Stage::Speed:tooltip90::Stage::Native,
        0x30c2d80,0,weaponCategory);
    if(type && *type==12 && weaponSpeedAllowed && weaponSpeedAllowed(equip)) {
        const auto before=RowCount(owner);
        const bool previous=context.onlySpeed;
        context.onlySpeed=true;
        int speedLine=*line;
        // Retain only this helper's 1033/1034 native speed row. Its old MP
        // rows are omitted; the full modern function below owns those data
        // and its additional ID69 eligibility/hidden-state gate.
        nativeWeaponSpeed(owner,&speedLine,5);
        context.onlySpeed=previous;
        auto* first=Field<Byte*>(owner,1632);
        for(auto i=before;i<RowCount(owner);++i) {
            auto* row=first+i*248;
            *line=std::max(*line,Field<int>(row,0)+std::max(1,Field<int>(row,216)));
        }
    }
    const bool previous=context.weaponFormat;
    context.weaponFormat=true;
    const auto result=weapon(owner,line);
    context.weaponFormat=previous;
    return result;
}

using CommonFn=void(__fastcall*)(int*,void*);
using SplitFn=std::int64_t(__fastcall*)(void*,const wchar_t*,float,void*,float,void*);
CommonFn common;
ProduceFn description;
using ExplainFn=void(__fastcall*)(void*,int*);
ExplainFn equipmentExplain;
SplitFn splitDescription;
// These are equipment-extension creators, not rarity/item-name checks. Each
// has the observed (owner, int* cursor) ABI in CC260 or its legacy counterpart.
constexpr std::array<std::uint32_t,16> PanelProducerRvas={
    0x68671a0,0x30c9940,0x309ffa0,0x30a1920,0x309c7f0,0x309c080,0x30afb00,
    0x6848e30,0x686b330,0x6849e10,0x309b7c0,0x30a78d0,0x30c8280,0x68716a0,
    0x6864540,0x6874710
};
std::array<ProduceFn,PanelProducerRvas.size()> panelProducers{};
template<std::size_t Index> std::uintptr_t __fastcall ProducePanel(void* owner,int* line) {
    OwnerScope ownerScope(owner);
    if(!Active(owner))return panelProducers[Index](owner,line);
    if constexpr(Index==0) {
        // 68671A0 is the random/magic-seal option creator, not a modern
        // mythic/fusion panel. Keep its data/eligibility and actual cursor.
        const bool previous=context.magicSeal;
        context.magicSeal=true;
        struct Restore { bool before; ~Restore(){context.magicSeal=before;} } restore{previous};
        SectionScope section(Section::MagicSeal);
        StageCapture capture(owner,line,tooltip90::Stage::MagicSeal,PanelProducerRvas[Index]);
        return panelProducers[Index](owner,line);
    }
    if constexpr(Index==14) {
        // Legacy custom-option creator; its Common phase0 records are
        // ordinary effects. Modern new-random options use A1920 below.
        const bool previous=context.customOptions;
        context.customOptions=true;
        struct Restore { bool before; ~Restore(){context.customOptions=before;} } restore{previous};
        SectionScope section(Section::Effects);
        StageCapture capture(owner,line,tooltip90::Stage::Ability,PanelProducerRvas[Index]);
        return panelProducers[Index](owner,line);
    }
    NativePanelScope native;
	if constexpr(Index==3) {
	    auto* item=Field<void*>(owner,1504);
	    using HasOptions=bool(__fastcall*)(void*);
	    if(world_loot_native::IsPreviewItem(item)
	        && reinterpret_cast<HasOptions>(image+0x5a88860)(item)
	        && reinterpret_cast<HasOptions>(image+0x5a86190)(item)) {
	        SectionScope section(Section::NativePanel);
	        StageCapture capture(owner,line,tooltip90::Stage::Ability,PanelProducerRvas[Index]);
	        using Emit=void(__fastcall*)(void*,int*,const wchar_t*,void*,std::uint32_t);
	        const auto emit=reinterpret_cast<Emit>(Field<std::uintptr_t>(Field<void*>(owner,0),0x158));
	        emit(owner,line,L"随机词条预览，具体以获得的装备为准。",reinterpret_cast<void*>(image+0xef55690),0xffdddddd);
	        return 0;
	    }
	}
    const bool previous=context.newRandomOptions;
    const int previousHeader=context.pendingOptionHeader;
    if constexpr(Index==3)context.newRandomOptions=true;
    if constexpr(Index==3)context.pendingOptionHeader=-1;
    struct RestoreOptions { bool before;int header; ~RestoreOptions(){context.newRandomOptions=before;context.pendingOptionHeader=header;} } restoreOptions{previous,previousHeader};
    SectionScope section(Section::NativePanel);
    StageCapture capture(owner,line,tooltip90::Stage::Ability,PanelProducerRvas[Index]);
    return panelProducers[Index](owner,line);
}
// Legacy status decoration consumes R8B as a real argument. Keep a distinct
// three-argument wrapper; a two-argument trampoline would corrupt that gate.
constexpr std::uint32_t StatusPanelProducerRva=0x6855820;
Produce3Fn statusPanelProducer;
std::uintptr_t __fastcall StatusPanel(void* owner,int* line,int mode) {
    OwnerScope ownerScope(owner);
    if(!Active(owner))return statusPanelProducer(owner,line,mode);
    NativePanelScope native;
    SectionScope section(Section::NativePanel);
    StageCapture capture(owner,line,tooltip90::Stage::Ability,StatusPanelProducerRva);
    return statusPanelProducer(owner,line,mode);
}
struct CommonIndentScope {
    void* owner{}; int before{}; float pixels{}; bool clearPixels{};
    CommonIndentScope(void* window,bool ordinaryGroup):owner(ordinaryGroup && ClassicStyle(window)?window:nullptr) {
        if(owner){
            before=Field<int>(owner,2232);Field<int>(owner,2232)=0;
            clearPixels=context.customOptions;
            if(clearPixels){pixels=Field<float>(owner,2236);Field<float>(owner,2236)=0.0f;}
        }
    }
    ~CommonIndentScope(){if(owner){Field<int>(owner,2232)=before;if(clearPixels)Field<float>(owner,2236)=pixels;}}
};
struct AttributeColorScope {
    bool before{context.attributeColors};
    std::uint32_t colorBefore{context.attributeNormalColor};
    explicit AttributeColorScope(std::uint32_t color) {
        context.attributeColors=true;context.attributeNormalColor=color;
    }
    ~AttributeColorScope(){context.attributeColors=before;context.attributeNormalColor=colorBefore;}
};
void __fastcall Common(int* line,void* spec) {
    auto* owner=spec?Field<void*>(spec,88):nullptr;
    OwnerScope ownerScope(owner);
    if(!Active(owner) || !spec){common(line,spec);return;}
    const int phase=Field<int>(spec,44);
    const auto stage=context.magicSeal?tooltip90::Stage::MagicSeal:context.nativePanel?tooltip90::Stage::Ability:phase==1?tooltip90::Stage::Common1:phase==2?tooltip90::Stage::Common2:
        phase==3?tooltip90::Stage::Common3:tooltip90::Stage::Ability;
    // +0 is the actual script record; +44 selects native data eligibility.
    // Never replay this formatter with a made-up phase2.
    StageCapture capture(owner,line,stage,0x30b3370,Field<std::uintptr_t>(spec,0),true,phase);
    CommonIndentScope indent(owner,context.magicSeal || context.customOptions || (phase>=1 && phase<=3));
    // Preserve the source normal color for the four numeric rich-span masks.
    // Do not globally replace role10/119: skill eligibility also uses them.
    const auto generate=[&](){AttributeColorScope colors(Field<std::uint32_t>(spec,8));common(line,spec);};
    if(phase>=1 && phase<=3){SectionScope section(Section::Attributes);generate();}
    else generate();
}
std::uintptr_t __fastcall Description(void* owner,int* line) {
    OwnerScope ownerScope(owner);
    if(!Active(owner))return description(owner,line);
    SectionScope section(Section::Description);
    StageCapture capture(owner,line,tooltip90::Stage::Description,0x30aee50);
    return description(owner,line);
}
void __fastcall EquipmentExplain(void* owner,int* line) {
    OwnerScope ownerScope(owner);
    if(!ClassicStyle(owner)){equipmentExplain(owner,line);return;}
    const auto previous=context.explain;
    context.explain={};context.explain.active=true;
    {
        // AA2A0 emits basic/detail explain as rich text inside CBD30. Keep
        // that position before modern options, separate from tag attributes.
        SectionScope section(Section::Description);
        StageCapture capture(owner,line,tooltip90::Stage::Native,0x30aa2a0);
        equipmentExplain(owner,line);
    }
    context.explain=previous;
}

// The native word wrapper (700B910) splits at U+0020 before considering glyph
// fit. Use its own renderer's character-fitting operation instead, retaining
// native font metrics, native strings/vectors and the original row emitter.
std::int64_t SplitEffectText(void* font,const wchar_t* text,float width,void* output,
                            void* optionalLengths,int* cursor,bool sourceParagraph,
                            bool richSegment=false,bool paragraphGap=false) {
    using FontHandle=void*(__fastcall*)(void*,void*);
    using RendererSystem=void*(__fastcall*)();
    using Renderer=void*(__fastcall*)(void*);
    using FitCharacters=int(__fastcall*)(void*,void*,const wchar_t*,float);
    using CopyString=void*(__fastcall*)(void*,const void*);
    using InsertString=void*(__fastcall*)(void*,void*,const void*);
    using InsertLength=void*(__fastcall*)(void*,void*,const int*);
    const auto fontDescriptor=Field<void*>(Field<void*>(reinterpret_cast<void*>(image),0xf1c0ca0),328);
    auto* handle=Field<FontHandle>(Field<void*>(font,0),0x118)(font,fontDescriptor);
    auto* system=Native<RendererSystem>(0x870b230)();
    auto* renderer=Field<Renderer>(Field<void*>(system,0),104)(system);
    const auto fit=Field<FitCharacters>(Field<void*>(renderer,0),16);
    const auto appendRow=[&](std::wstring_view value) {
        struct String {
            alignas(8) Byte data[32]{};
            String(){Field<std::size_t>(data,24)=7;}
            ~String(){custom_growth::destroy(data);}
        } native;
        custom_growth::assign(native.data,value.data(),value.size());
        auto* end=Field<Byte*>(output,8);
        if(end==Field<Byte*>(output,16))Native<InsertString>(0x15f050)(output,end,native.data);
        else {Native<CopyString>(0x14c810)(end,native.data);Field<Byte*>(output,8)=end+32;}
    };
    const auto paragraphs=richSegment?std::vector<std::wstring_view>{text}:tooltip90_description::Paragraphs(text);
    if(paragraphGap)appendRow(L"");
    if(sourceParagraph && cursor && tooltip90_description::Prose(text)) {
        const auto count=RowCount(context.window);
        if(count) {
            auto* row=Field<Byte*>(context.window,1632)+(count-1)*248;
            if(Field<std::uint64_t>(row,40) && Field<int>(row,0)+std::max(1,Field<int>(row,216))==*cursor)
                appendRow(L"");
        }
    }
    for(std::size_t p=0;p<paragraphs.size();++p) {
        if(p)appendRow(L"");
        std::wstring remainder(paragraphs[p]);
        while(!remainder.empty()) {
            const auto count=std::min(remainder.size(),static_cast<std::size_t>(std::max(1,fit(renderer,handle,remainder.c_str(),width))));
            appendRow(std::wstring_view(remainder).substr(0,count));
            remainder.erase(0,count);
            while(!remainder.empty() && (remainder.front()==L' ' || remainder.front()==L'\t'))remainder.erase(0,1);
        }
    }
    auto* first=Field<Byte*>(output,0);
    auto* last=Field<Byte*>(output,8);
    if(optionalLengths)for(auto* row=first;row<last;row+=32) {
        const auto length=static_cast<int>(Field<std::size_t>(row,16));
        auto* end=Field<Byte*>(optionalLengths,8);
        if(end==Field<Byte*>(optionalLengths,16))Native<InsertLength>(0x154010)(optionalLengths,end,&length);
        else {Field<int>(end,0)=length;Field<Byte*>(optionalLengths,8)=end+4;}
    }
    return (last-first)/32;
}
std::int64_t SplitDescriptionFrom(void* font,const wchar_t* text,float width,void* output,
                                 float unused,void* optionalLengths,std::uintptr_t caller) {
    std::wstring spText=Active()?OptionDisplayText(text):std::wstring{};
    if(!spText.empty())text=spText.c_str();
    // Do not rewrite escape sequences inside a native rich payload: its
    // span offsets still refer to the original text. Fit/copy exact slices
    // for both the option heading and body, retaining those span indices.
    if(Active() && context.newRandomOptions && text && *text)
        return SplitEffectText(font,text,width,output,optionalLengths,nullptr,false,true);
    // AEE50 pre-splits with its own 180px scalar before creating rows. This
    // input is distinct from the persistent 194px drawing descriptor.
    if(Active() && context.section==Section::Description && caller==image+0x30af052 && width==180.0f){
        width=tooltip90::BodyWidth;
    }
    const bool descriptionSource=caller==image+0x30af052 && context.section==Section::Description;
    const bool effectSource=caller==image+0x687fd0d && context.effectWrapCursor;
    const bool richSource=caller==image+0x68893db && context.explain.richActive;
    if(richSource) {
        auto& source=context.explain;
        if(!text || !*text)source.emptySegment=true;
        else {
            const bool gap=source.segment++>0 && !source.emptySegment;
            source.emptySegment=false;
            const auto result=SplitEffectText(font,text,width,output,optionalLengths,
                nullptr,false,true,gap);
            ++source.splitCalls;source.splitRows+=static_cast<unsigned>(result);
            return result;
        }
    }
    if(ClassicStyle() && !context.magicSeal && !context.customOptions && text
        && tooltip90_description::Chinese(text) && (descriptionSource || effectSource))
        return SplitEffectText(font,text,width,output,optionalLengths,
            descriptionSource && context.capture?context.capture->line:context.effectWrapCursor,
            descriptionSource || context.section!=Section::Description);
    return splitDescription(font,text,width,output,unused,optionalLengths);
}
std::int64_t __fastcall SplitDescription(void* font,const wchar_t* text,float width,void* output,
                                       float unused,void* optionalLengths) {
    return SplitDescriptionFrom(font,text,width,output,unused,optionalLengths,
        reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}

float EquipmentFontWidthFrom(void* font,const wchar_t* text,int length,void* desc,std::uintptr_t caller) {
    const float measured=equipmentFontWidthOriginal(font,text,length,desc);
    if(!Active() || !context.originalTypeProducer || caller!=image+0x30c21e9 || length!=-1 || desc || !std::isfinite(measured)
        || font!=Field<void*>(reinterpret_cast<void*>(image),0xef55740))return measured;
    const auto threshold=Field<float>(reinterpret_cast<void*>(image),0xef55734);
    if(threshold!=177.0f && threshold!=180.0f)return measured;
    // C1280 stores this result only in XMM6 for its single early-flush cmp.
    // Translate that comparison's ruler to230; actual font measurement,
    // shared descriptors, payload contents and subsequent split stay intact.
    const float comparison=measured-(tooltip90::BodyWidth-threshold);
    return comparison;
}
float __fastcall EquipmentFontWidth(void* font,const wchar_t* text,int length,void* desc) {
    return EquipmentFontWidthFrom(font,text,length,desc,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}

void Compose(void* owner,int* line) {
    if (!Active(owner) || context.composed || context.capture || !image || !nativeRowCopy || !nativeRowDestroy) return;
    const auto count=RowCount(owner);
    if (!count) return;
    auto* first=Field<Byte*>(owner,1632);
    context.sections.resize(count,Section::Other);
    context.paragraphs.resize(count,0);
    context.eventIds.resize(count,0);
    // CC4D0 trims trailing native rows before committing its local cursor.
    // Retain only live vector ownership; a destroyed tail cannot add space.
    if(!line && std::any_of(context.events.begin(),context.events.end(),[count](const auto& event){return event.rowBegin>count || event.rowEnd>count;})) {
        Tooltip90Log("layout_contract_failed","trimmed native tail lacks final cursor");return;
    }
    tooltip90::TrimCapturedRows(context.events,count,line?*line:0);
    std::vector<tooltip90::RowSpec> specs;
    specs.reserve(count);
    for (std::size_t i=0;i<count;++i) {
        auto* row=first+i*248;
        const bool blank=Field<std::uint64_t>(row,40)==0 && Field<int>(row,216)==1
            && Field<int>(row,220)<=0 && !Field<void*>(row,200)
            && Field<std::uint64_t>(row,184)==0
            && Field<void*>(row,96)==Field<void*>(row,104)
            && Field<void*>(row,136)==Field<void*>(row,144)
            && Field<void*>(row,72)==Field<void*>(row,80);
        auto* desc=Field<Byte*>(row,8);
        const auto eventID=context.eventIds[i];
        specs.push_back({context.sections[i],Field<int>(row,0),Field<int>(row,216),blank,
            desc?Field<unsigned char>(desc,10):0U,context.paragraphs[i],
            eventID && eventID<=context.events.size()?context.events[eventID-1].stage:tooltip90::Stage::Native,eventID,
            blank && Field<unsigned char>(row,56)!=0});
    }
    std::vector<tooltip90::PlannedRow> plan;
    try { plan=tooltip90::RestoreDividers(specs,tooltip90::PlanStages(specs,context.events,context.headerEnd)); }
    catch(const std::exception& failure) {
        char message[384]{};
        sprintf_s(message,"revision=18 owner=%p native-rows=%zu final-cursor=%d reason=%s",owner,count,
            line?*line:-1,failure.what());
        Tooltip90Log("layout_contract_failed",message);
        return;
    }
    if(context.compactSkillSummary && !context.skillEnumerationRows.empty()) {
        std::vector<bool> removed(count,false);
        for(const auto source:context.skillEnumerationRows)if(source<count)removed[source]=true;
        std::vector<std::pair<int,int>> intervals;
        for(const auto& row:plan)if(removed[row.source])
            intervals.emplace_back(row.line,row.line+std::max(1,specs[row.source].span));
        std::sort(intervals.begin(),intervals.end());
        std::vector<std::pair<int,int>> merged;
        for(const auto& range:intervals) {
            if(!merged.empty() && range.first<=merged.back().second)
                merged.back().second=std::max(merged.back().second,range.second);
            else merged.push_back(range);
        }
        plan.erase(std::remove_if(plan.begin(),plan.end(),[&](const auto& row) {
            return removed[row.source];
        }),plan.end());
        for(auto& row:plan) {
            int shift{};
            for(const auto& range:merged)if(range.second<=row.line)shift+=range.second-range.first;
            row.line-=shift;
        }
    }
    // Separate the description block from preceding attributes once. Effect
    // gaps already come from the authored source before native wrapping;
    // wrapped fragments must never be classified as new trigger paragraphs.
    int priorEnd=-1;
    Section priorSection=Section::Other;
    for(std::size_t i=0;i<plan.size();++i) {
        auto& p=plan[i];const auto& spec=specs[p.source];
        if(spec.blank)continue;
        if(spec.section==Section::Description && priorSection!=Section::Description && priorEnd==p.line) {
            const int boundary=p.line;
            for(auto& later:plan)if(later.line>=boundary)++later.line;
        }
        priorEnd=p.line+std::max(1,spec.span);
        priorSection=spec.section;
    }
    // Native layout walks rows in line order, and derives page/Y from that
    // order. Stable ties preserve compare spans and attachment ordering.
    std::stable_sort(plan.begin(),plan.end(),[](const auto& a,const auto& b){return a.line<b.line;});
    if (plan.empty() || plan.size()>count) return;
    // The native panel producer records independent 24-byte skin/marker
    // ranges in metadata+64 (owner+1408). They must follow the same source
    // rows before Height takes its metadata snapshot and the cache copies it.
    auto* nativePanels=Field<Byte*>(owner,1408);
    auto* nativePanelsEnd=Field<Byte*>(owner,1416);
    std::vector<tooltip90::PanelInterval> panelPlan;
    if(nativePanels) {
        if(nativePanelsEnd<nativePanels || (nativePanelsEnd-nativePanels)%24
            || nativePanelsEnd-nativePanels>24*8192) {
            Tooltip90Log("layout_contract_failed","invalid native panel range vector");return;
        }
        for(auto* range=nativePanels;range<nativePanelsEnd;range+=24) {
            try {
                panelPlan.push_back(tooltip90::TranslatePanel(
                    {Field<std::uint16_t>(range,16),Field<std::uint16_t>(range,18)},specs,plan));
            } catch(const std::invalid_argument& failure) {
                Tooltip90Log("layout_contract_failed",failure.what());return;
            }
        }
    }
    const auto copy=nativeRowCopy;
    const auto destroy=nativeRowDestroy;
    // Native copy ctor deep-copies all 3 vectors and both SSO strings and
    // retains the attachment shared_ptr. No field contains a self pointer.
    struct Copies {
        std::vector<std::array<Byte,248>> rows;
        RowDestroyFn destroy; std::size_t constructed{};
        ~Copies(){for(std::size_t i=0;i<constructed;++i)destroy(rows[i].data());}
    } copies{std::vector<std::array<Byte,248>>(plan.size()),destroy};
    int end=0;
    for (std::size_t i=0;i<plan.size();++i) {
        const auto& p=plan[i];
        auto* row=copies.rows[i].data();
        copy(row,first+p.source*248); ++copies.constructed;
        Field<int>(row,0)=p.line;
        Field<float>(row,124)=-1.0f;
        Field<unsigned char>(row,128)=0;
        if(specs[p.source].section!=Section::NativePanel)Field<int>(row,132)=0;
        if (p.align!=specs[p.source].align)
            Field<void*>(row,8)=Descriptor(owner,reinterpret_cast<void*>(image+(p.align==2?0xef55730:p.align==1?0xef557b0:0xef55690)));
        Field<std::uint32_t>(row,16)=SemanticColor(Field<std::uint32_t>(row,16),specs[p.source].section);
        auto* spans=Field<Byte*>(row,96); auto* spansEnd=Field<Byte*>(row,104);
        // General rich spans were already produced with their native role.
        // Never infer a custom/rich color's meaning by DWORD equality here.
        // The closed base role has the separate 90 available/compare palette.
        if(specs[p.source].section==Section::Base)
            for(auto* s=spans;s && s<spansEnd;s+=28) {
                auto& value=Field<std::uint32_t>(s,8);
                if(value==tooltip90::White)value=tooltip90::BaseWhite;
                else if(value==tooltip90::Gray || value==tooltip90::BaseDisabled)value=tooltip90::BaseWhite;
                else if(value==tooltip90::Red)value=tooltip90::CompareRed;
            }
        if(specs[p.source].section!=Section::NativePanel)tooltip90::NormalizeRow(row);
        end=std::max(end,p.line+std::max(1,Field<int>(row,216)));
    }
    // Transfer fully constructed native objects into existing vector storage.
    // All throwing allocations/copies finish before the old contents change.
    for(std::size_t i=0;i<count;++i)destroy(first+i*248);
    for(std::size_t i=0;i<plan.size();++i)std::memcpy(first+i*248,copies.rows[i].data(),248);
    copies.constructed=0; // their ownership now belongs to the native vector
    Field<Byte*>(owner,1640)=first+plan.size()*248;
    for(std::size_t i=0;i<panelPlan.size();++i) {
        Field<std::uint16_t>(nativePanels+i*24,16)=static_cast<std::uint16_t>(panelPlan[i].first);
        Field<std::uint16_t>(nativePanels+i*24,18)=static_cast<std::uint16_t>(panelPlan[i].last);
    }
    Field<std::uint32_t>(owner,1432)=0; // native classic frame/line layout
    Field<float>(owner,1436)=tooltip90::LinePitch();
    context.sections.clear();
    context.paragraphs.clear();
    context.eventIds.clear();
    for(const auto& p:plan){
        context.sections.push_back(specs[p.source].section);
        context.paragraphs.push_back(specs[p.source].paragraph);
        context.eventIds.push_back(specs[p.source].eventID);
    }
    context.composed=true;
    if(line)*line=end;
    Field<int>(owner,2104)=std::max(0,(end-1)/41);

}

bool Host(HMODULE exe) {
    wchar_t executable[32768]{}, module[32768]{};
    const auto a = GetModuleFileNameW(exe, executable, 32768);
    HMODULE own{};
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
            reinterpret_cast<LPCWSTR>(&InstallTooltip90), &own)) return false;
    const auto b = GetModuleFileNameW(own, module, 32768);
    if (!a || !b || a >= 32768 || b >= 32768) return false;
    auto* end = wcsrchr(executable, L'\\');
    auto* ownEnd = wcsrchr(module, L'\\');
    if (!end || !ownEnd || _wcsicmp(end + 1, L"DFO.exe")) return false;
    *end = 0; *ownEnd = 0;
    if (_wcsicmp(executable, module)) return false;
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(exe);
    if (dos->e_magic != IMAGE_DOS_SIGNATURE || dos->e_lfanew <= 0) return false;
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(reinterpret_cast<const Byte*>(exe) + dos->e_lfanew);
    return pe->Signature == IMAGE_NT_SIGNATURE && pe->FileHeader.Machine == IMAGE_FILE_MACHINE_AMD64
        && pe->OptionalHeader.Magic == IMAGE_NT_OPTIONAL_HDR64_MAGIC
        && (pe->OptionalHeader.SizeOfImage == ExpectedImageSize
            || pe->OptionalHeader.SizeOfImage == UnpackedImageSize);
}

struct Hook { std::uint32_t rva; void* replacement; void** original; };
}

double LuaPatchNumber(const char* key,double fallback){
    using Query=double(WINAPI*)(const char*,double);
    static std::atomic<Query> cached{};
    auto query=cached.load();
    if(!query){
        const auto module=GetModuleHandleW(L"DNFLua.dll");
        query=module?reinterpret_cast<Query>(GetProcAddress(module,"DNFLuaPatchNumber")):nullptr;
        if(query)cached.store(query);
    }
    return query?query(key,fallback):fallback;
}
namespace {
bool __fastcall SuppressEquipmentUpgradeArrow() { return false; }

using SetEquipmentArrowFn = void(__fastcall*)(void*, int, bool);
SetEquipmentArrowFn setEquipmentArrowOriginal{};
void __fastcall HideEquipmentArrow(void* inventory, int slot, bool) {
    setEquipmentArrowOriginal(inventory, slot, false);
}

using SkipNpcDialogueFn = void(__fastcall*)(void*, bool);
using AdvanceNpcDialogueFn = void(__fastcall*)(void*);
SkipNpcDialogueFn skipNpcDialogueOriginal{};
AdvanceNpcDialogueFn advanceNpcDialogueOriginal{};
AdvanceNpcDialogueFn closeNpcDialogueOriginal{};
quest_dialogue_escape::Native NpcDialogueNative() {
    return {skipNpcDialogueOriginal, advanceNpcDialogueOriginal, closeNpcDialogueOriginal};
}

void __fastcall SkipNpcDialogue(void* dialogue, bool finish) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    quest_dialogue_escape::Skip(dialogue, finish, caller, NpcDialogueNative());
}

void __fastcall AdvanceNpcDialogue(void* dialogue) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    quest_dialogue_escape::Advance(dialogue, caller, NpcDialogueNative());
}

void __fastcall CloseNpcDialogue(void* dialogue) {
    quest_dialogue_escape::Close(dialogue, NpcDialogueNative());
}

std::vector<Hook> TooltipHookPlan() {
    std::vector<Hook> hooks = {
        {0x5a66b10, reinterpret_cast<void*>(&SuppressEquipmentUpgradeArrow), nullptr},
        {0x1f9c7b0, reinterpret_cast<void*>(&HideEquipmentArrow), reinterpret_cast<void**>(&setEquipmentArrowOriginal)},
        {0x6975990, reinterpret_cast<void*>(&SkipNpcDialogue), reinterpret_cast<void**>(&skipNpcDialogueOriginal)},
        {0x696ed00, reinterpret_cast<void*>(&AdvanceNpcDialogue), reinterpret_cast<void**>(&advanceNpcDialogueOriginal)},
        {0x6949860, reinterpret_cast<void*>(&CloseNpcDialogue), reinterpret_cast<void**>(&closeNpcDialogueOriginal)},
        {0x68953b0, reinterpret_cast<void*>(&Rebuild), reinterpret_cast<void**>(&rebuild)},
        {0x6893500, reinterpret_cast<void*>(&Reset), reinterpret_cast<void**>(&reset)},
        {0x30aa210, reinterpret_cast<void*>(&Mask), reinterpret_cast<void**>(&mask)},
        {0x688b8a0, reinterpret_cast<void*>(&Palette), reinterpret_cast<void**>(&palette)},
        {0x30cc4d0, reinterpret_cast<void*>(&Pipeline), reinterpret_cast<void**>(&pipeline)},
        {0x68949a0, reinterpret_cast<void*>(&Ordinary), reinterpret_cast<void**>(&ordinary)},
        {0x6894f60, reinterpret_cast<void*>(&Legacy), reinterpret_cast<void**>(&legacy)},
        {0x687f8a0, reinterpret_cast<void*>(&Plain), reinterpret_cast<void**>(&plain)},
        {0x687fc50, reinterpret_cast<void*>(&Wrap), reinterpret_cast<void**>(&wrap)},
        {0x684eaa0, reinterpret_cast<void*>(&Rich), reinterpret_cast<void**>(&rich)},
        {0x684ec40, reinterpret_cast<void*>(&RichWrap), reinterpret_cast<void**>(&richWrap)},
        {0x2746b20, reinterpret_cast<void*>(&CustomOptionHeading), reinterpret_cast<void**>(&custom_growth::headerOriginal)},
        {0x30a3200, reinterpret_cast<void*>(&CustomOptionBody), reinterpret_cast<void**>(&customOptionBody)},
        {0x576fc20, reinterpret_cast<void*>(&custom_growth::Aggregate), reinterpret_cast<void**>(&custom_growth::experienceOriginal)},
        {0x30ac030, reinterpret_cast<void*>(&Header), reinterpret_cast<void**>(&header)},
        {0x30a8ed0, reinterpret_cast<void*>(&Separator), reinterpret_cast<void**>(&separator)},
        {0x68bc350, reinterpret_cast<void*>(&Commit), reinterpret_cast<void**>(&commit)},
        {0x30a0eb0, reinterpret_cast<void*>(&Fame), reinterpret_cast<void**>(&fame)},
        {0x6889cd0, reinterpret_cast<void*>(&Resolve), reinterpret_cast<void**>(&resolve)},
        {0x723c170, reinterpret_cast<void*>(&GetText), reinterpret_cast<void**>(&getText)},
        {0x5a40450, reinterpret_cast<void*>(&Append), reinterpret_cast<void**>(&append)},
        {0x684a760, reinterpret_cast<void*>(&Auction), reinterpret_cast<void**>(&auction)},
        {0x68b6410, reinterpret_cast<void*>(&Height), reinterpret_cast<void**>(&height)},
        {0x68b6380, reinterpret_cast<void*>(&FrameLines), reinterpret_cast<void**>(&frameLines)},
        {0x687fe00, reinterpret_cast<void*>(&TitleWrap), reinterpret_cast<void**>(&titleWrap)},
        {0x6872650, reinterpret_cast<void*>(&Hint), reinterpret_cast<void**>(&hint)},
        {0x30c2d80, reinterpret_cast<void*>(&Weapon), reinterpret_cast<void**>(&weapon)},
        {0x3c8ebc0, reinterpret_cast<void*>(&Parse), reinterpret_cast<void**>(&parse)},
        {0x68b91d0, reinterpret_cast<void*>(&PageRows), reinterpret_cast<void**>(&pageRows)},
        {0x68b7330, reinterpret_cast<void*>(&Pages), reinterpret_cast<void**>(&pages)},
        {0x68b7ba0, reinterpret_cast<void*>(&StackedPages), reinterpret_cast<void**>(&stackedPages)},
        {0x68b83b0, reinterpret_cast<void*>(&TreePages), reinterpret_cast<void**>(&treePages)},
        {0x68b7000, reinterpret_cast<void*>(&TotalWidth), reinterpret_cast<void**>(&totalWidth)},
        {0x68bb6b0, reinterpret_cast<void*>(&Frame), reinterpret_cast<void**>(&frame)},
        {0x67ab870, reinterpret_cast<void*>(&FrameSize), reinterpret_cast<void**>(&frameSize)},
        {0x6839e40, reinterpret_cast<void*>(&Draw), reinterpret_cast<void**>(&draw)},
        {0x683a7e0, reinterpret_cast<void*>(&FrameCallback), reinterpret_cast<void**>(&frameCallback)},
        {0x67a6790, reinterpret_cast<void*>(&Background), reinterpret_cast<void**>(&background)},
        {0x4a89d70, reinterpret_cast<void*>(&ClassicPaint), reinterpret_cast<void**>(&classicPaint)},
        {0x4a8a920, reinterpret_cast<void*>(&ModernPaint), reinterpret_cast<void**>(&modernPaint)},
        {0x6ea08a0, reinterpret_cast<void*>(&AlignText), reinterpret_cast<void**>(&alignText)},
        {0x700b6c0, reinterpret_cast<void*>(&ManagedAlignText), reinterpret_cast<void**>(&managedAlignText)},
        {0x30b3370, reinterpret_cast<void*>(&Common), reinterpret_cast<void**>(&common)},
        {0x30aee50, reinterpret_cast<void*>(&Description), reinterpret_cast<void**>(&description)},
        {0x30aa2a0, reinterpret_cast<void*>(&EquipmentExplain), reinterpret_cast<void**>(&equipmentExplain)},
        {0x6ec0120, reinterpret_cast<void*>(&SplitDescription), reinterpret_cast<void**>(&splitDescription)},
        {0x6839110, reinterpret_cast<void*>(&DrawOptionRow), reinterpret_cast<void**>(&drawOptionRowOriginal)},
        {0x7044c90, reinterpret_cast<void*>(&EquipmentFontWidth), reinterpret_cast<void**>(&equipmentFontWidthOriginal)},
    };
    const std::array<void*,29> producerHooks={
        reinterpret_cast<void*>(&Produce<0>),reinterpret_cast<void*>(&Produce<1>),reinterpret_cast<void*>(&Produce<2>),
        reinterpret_cast<void*>(&Produce<3>),reinterpret_cast<void*>(&Produce<4>),reinterpret_cast<void*>(&Produce<5>),
        reinterpret_cast<void*>(&Produce<6>),reinterpret_cast<void*>(&Produce<7>),reinterpret_cast<void*>(&Produce<8>),
        reinterpret_cast<void*>(&Produce<9>),reinterpret_cast<void*>(&Produce<10>),reinterpret_cast<void*>(&Produce<11>),
        reinterpret_cast<void*>(&Produce<12>),reinterpret_cast<void*>(&Produce<13>),reinterpret_cast<void*>(&Produce<14>),
        reinterpret_cast<void*>(&Produce<15>),reinterpret_cast<void*>(&Produce<16>),
        reinterpret_cast<void*>(&Produce<17>),reinterpret_cast<void*>(&Produce<18>),reinterpret_cast<void*>(&Produce<19>),
        reinterpret_cast<void*>(&Produce<20>),reinterpret_cast<void*>(&Produce<21>),reinterpret_cast<void*>(&Produce<22>),
        reinterpret_cast<void*>(&Produce<23>),reinterpret_cast<void*>(&Produce<24>),
        reinterpret_cast<void*>(&Produce<25>),reinterpret_cast<void*>(&Produce<26>),
        reinterpret_cast<void*>(&Produce<27>),reinterpret_cast<void*>(&Produce<28>)};
    for(std::size_t i=0;i<ProducerRvas.size();++i)
        hooks.push_back({ProducerRvas[i],producerHooks[i],reinterpret_cast<void**>(&producers[i])});
    const std::array<void*,PanelProducerRvas.size()> panelHooks={
        reinterpret_cast<void*>(&ProducePanel<0>),reinterpret_cast<void*>(&ProducePanel<1>),
        reinterpret_cast<void*>(&ProducePanel<2>),reinterpret_cast<void*>(&ProducePanel<3>),
        reinterpret_cast<void*>(&ProducePanel<4>),reinterpret_cast<void*>(&ProducePanel<5>),
        reinterpret_cast<void*>(&ProducePanel<6>),reinterpret_cast<void*>(&ProducePanel<7>),
        reinterpret_cast<void*>(&ProducePanel<8>),reinterpret_cast<void*>(&ProducePanel<9>),
        reinterpret_cast<void*>(&ProducePanel<10>),reinterpret_cast<void*>(&ProducePanel<11>),
        reinterpret_cast<void*>(&ProducePanel<12>),reinterpret_cast<void*>(&ProducePanel<13>),
        reinterpret_cast<void*>(&ProducePanel<14>),reinterpret_cast<void*>(&ProducePanel<15>)};
    for(std::size_t i=0;i<PanelProducerRvas.size();++i)
        hooks.push_back({PanelProducerRvas[i],panelHooks[i],reinterpret_cast<void**>(&panelProducers[i])});
    hooks.push_back({StatusPanelProducerRva,reinterpret_cast<void*>(&StatusPanel),reinterpret_cast<void**>(&statusPanelProducer)});
    hooks.push_back({epic_snowwolf_object::FactoryRVA,reinterpret_cast<void*>(&epic_snowwolf_object::Create),
                     reinterpret_cast<void**>(&epic_snowwolf_object::factoryOriginal)});
    return hooks;
}
bool InstallHookPlan(const std::vector<Hook>& hooks) {
    const auto init = MH_Initialize();
    if (init != MH_OK && init != MH_ERROR_ALREADY_INITIALIZED) {
        Tooltip90Log("install_failed", "minhook-init"); return false;
    }
    std::size_t made = 0;
    for (const auto& hook : hooks) {
        const auto status=MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.replacement, hook.original);
        if (status != MH_OK) {
            for (std::size_t i = 0; i < made; ++i) MH_RemoveHook(reinterpret_cast<void*>(image + hooks[i].rva));
            char detail[160]{};
            sprintf_s(detail,"minhook-create rva=%08x status=%s",hook.rva,MH_StatusToString(status));
            Tooltip90Log("install_failed",detail); return false;
        }
        ++made;
    }
    for (const auto& hook : hooks) {
        if (MH_QueueEnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) {
            for (const auto& madeHook : hooks) MH_RemoveHook(reinterpret_cast<void*>(image + madeHook.rva));
            Tooltip90Log("install_failed", "minhook-queue"); return false;
        }
    }
    if (MH_ApplyQueued() != MH_OK) {
        for (const auto& hook : hooks) MH_RemoveHook(reinterpret_cast<void*>(image + hook.rva));
        Tooltip90Log("install_failed", "minhook-enable"); return false;
    }
    Tooltip90Log("installed", "revision=21;body194;native-explain-divider;rich-explain-character-fit;effect-paragraph-gaps;native-option-arrow;positive-affixes;per-option-native-level-exp;15-level-effects;native-custom-options-character-wrap;classic-option-comparison;numeric-stat-colors;native-special-panels");
    return true;
}
}

static bool InstallWeaponSkinMaterialNotice(std::uintptr_t imageBase) {
    // The shortage branch used to register a cash-shop callback. Route it
    // to the dialog's ordinary text-only notice with the same string ID.
    auto* branch = reinterpret_cast<unsigned char*>(imageBase + 0x407c0ea);
    constexpr unsigned char original[]{0x41,0xb9,0x0f,0xfd,0xf5,0x05,0x4c,0x8d,0x44,0x24,0x78};
    constexpr unsigned char notice[]{0xb9,0x0f,0xfd,0xf5,0x05,0xe9,0xd4,0x04,0x00,0x00,0x90};
    if (std::memcmp(branch, original, sizeof original) != 0) return false;
    DWORD previous{};
    if (!VirtualProtect(branch, sizeof notice, PAGE_EXECUTE_READWRITE, &previous)) return false;
    std::memcpy(branch, notice, sizeof notice);
    FlushInstructionCache(GetCurrentProcess(), branch, sizeof notice);
    DWORD ignored{};
    VirtualProtect(branch, sizeof notice, previous, &ignored);
    return true;
}

bool InstallTooltip90(HMODULE exe) {
    tooltip90::PolicyNumber=LuaPatchNumber;
    if (!Host(exe)) { Tooltip90Log("guard_failed", "host-path-or-pe"); return false; }
    image = reinterpret_cast<std::uintptr_t>(exe);
    if(!epic_snowwolf_object::Guard(image)) {
        Tooltip90Log("guard_failed","epic-snowwolf-factory");return false;
    }
    epic_snowwolf_object::image=image;
    for (const auto& guard : Guards) {
        if (std::memcmp(reinterpret_cast<const void*>(image + guard.rva), guard.bytes.data(), guard.bytes.size())) {
            char detail[64]{}; sprintf_s(detail, "native-bytes-rva-%08x", guard.rva);
            Tooltip90Log("guard_failed", detail); return false;
        }
    }
    if (Field<float>(reinterpret_cast<void*>(image), 0x91cef20) != 9.0f
        || Field<float>(reinterpret_cast<void*>(image), 0x91cef0c) != 4.0f) {
        Tooltip90Log("guard_failed", "native-blank-pitch"); return false;
    }
    if(Field<int>(reinterpret_cast<void*>(image),0xb0e7350)!=180
        || Field<std::uintptr_t>(reinterpret_cast<void*>(image),0xb1f8498+144)!=image+0x6ec0120
        || Field<std::uintptr_t>(reinterpret_cast<void*>(image),0xb1f8498+88)!=image+0x7044c90) {
        Tooltip90Log("guard_failed","description-font-dispatch");return false;
    }
    nativeRowCopy=Native<RowCopyFn>(0x5729c0);
    custom_growth::format=Native<custom_growth::Format>(0x1fab570);
    custom_growth::assign=Native<custom_growth::Assign>(0x14c8d0);
    custom_growth::destroy=Native<custom_growth::Destroy>(0x14c710);
    option_visual::create=Native<option_visual::Create>(0x5a40310);
    option_visual::append=Native<option_visual::Append>(0x5a405a0);
    option_visual::destroy=Native<option_visual::Destroy>(0x14c710);
    nativeRowDestroy=Native<RowDestroyFn>(0x488870);
    nativeWeaponSpeed=Native<Produce3Fn>(0x68682b0);
    weaponSpeedAllowed=&NativeWeaponSpeedAllowed;
    pageVector=Native<VectorFn>(0x68bab70);
    rootSize=Native<RootSizeFn>(0x6ec9eb0);
    effectiveRootSize=Native<RootSizeFn>(0x6ec9e20);
    backgroundStyle=Native<BackgroundStyleFn>(0x10a71a0);
    background90Api={tooltip90_background::NativeLoad,tooltip90_background::NativeFrame,
        tooltip90_background::NativeRelease,Native<tooltip90_background::Draw>(0x6ebba60)};
    if(!InstallHookPlan(TooltipHookPlan()))return false;
    if(!option_percent::Install(image)) {
        Tooltip90Log("install_failed","modern option literal-percent draw calls");return false;
    }
    ime_focus::Install(exe,Tooltip90Log);
    if(!gbf_native::Install(exe))return false;
    if(!area_growth::Install(exe,Tooltip90Log))return false;
    if(!equipment_conditions::Install(exe,Tooltip90Log))return false;
    if(!talent_native::Install(exe))return false;
    if(!sp_anchor_native::Install(exe))return false;
    if(!InstallWorldmap90(exe,Tooltip90Log))return false;
    if (!world_loot_native::Install(exe,Tooltip90Log)) return false;
    if (!InstallWeaponSkinMaterialNotice(image))
        Tooltip90Log("install_failed", "weapon skin shortage notice");
    pet_equipment_native::Install(exe,Tooltip90Log);
    monster_companion_native::Install(exe,Tooltip90Log);
    monster_companion_native::tooltip::Install(Tooltip90Log);
    return true;
}
