// Independent source-derived cursor fixtures in the official build target.
#include "../stage_layout.h"
#include "v7_native_weapon_snapshot.h"
#include "v8_comparison_snapshot.h"
#include <cstdio>
#include <cstdlib>
#include <cstring>

namespace {
using namespace tooltip90;


RowSpec Row(Section section,int line,Stage stage,unsigned eventID,
            bool blank=false,int span=1,unsigned align=0,unsigned paragraph=0) {
    return {section,line,span,blank,align,paragraph,stage,eventID};
}
StageEvent Event(Stage stage,int first,int last,std::uintptr_t record,unsigned producer,
                 std::size_t rowBegin,std::size_t rowEnd,bool cursorOwned=true) {
    return {stage,first,last,record,producer,rowBegin,rowEnd,cursorOwned};
}
int At(const PlannedRows& plan,std::size_t source) {
    for (const auto& row:plan) if (row.source==source) return row.line;
    return -1;
}
void CheckLine(const char* fixture,const PlannedRows& plan,std::size_t source,int expected) {
    const int actual=At(plan,source);
    if (actual==expected) return;
    std::fprintf(stderr,"%s: source[%zu] expected line %d, actual %d\n",
                 fixture,source,expected,actual);
    std::exit(1);
}
void CheckSize(const char* fixture,const PlannedRows& plan,std::size_t expected) {
    if (plan.size()==expected) return;
    std::fprintf(stderr,"%s: expected %zu planned rows, actual %zu\n",
                 fixture,expected,plan.size());
    std::exit(1);
}
void Check(bool valid,const char* label) {
    if(valid)return;
    std::fprintf(stderr,"stage fixture: %s\n",label);std::exit(1);
}
unsigned AlignAt(const PlannedRows& plan,std::size_t source) {
    for(const auto& row:plan)if(row.source==source)return row.align;
    std::fprintf(stderr,"stage fixture: missing source[%zu]\n",source);std::exit(1);
}
void Reject(const char* fixture,const std::vector<RowSpec>& rows,const std::vector<StageEvent>& events) {
    try { (void)PlanStages(rows,events); }
    catch(const std::invalid_argument&) { return; }
    std::fprintf(stderr,"%s: expected rejected capture contract\n",fixture);std::exit(1);
}
PlannedRows PlanChecked(const char* fixture,const std::vector<RowSpec>& rows,
                        const std::vector<StageEvent>& events) {
    for (std::size_t e=0;e<events.size();++e) {
        const auto& event=events[e];
        for (std::size_t i=event.rowBegin;i<event.rowEnd;++i) {
            if (rows[i].nativeLine>=event.nativeStart && rows[i].nativeLine<event.nativeEnd) continue;
            std::fprintf(stderr,
                "%s: source[%zu] native line %d outside captured event[%zu] [%d,%d)\n",
                fixture,i,rows[i].nativeLine,e,event.nativeStart,event.nativeEnd);
            std::exit(1);
        }
    }
    return PlanStages(rows,events);
}

void ParentResumeDoesNotAddASecondPhaseEntry() {
    // Native traversal: Common1 parent row -> child Native row -> resumed
    // Common1 parent row. The resumed event shares the parent's source record
    // and producer but owns a new exclusive row interval.
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,100,Stage::Common1,1),
        Row(Section::Effects,101,Stage::Native,2),
        Row(Section::Attributes,102,Stage::Common1,3)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,100,101,0xA1,0x30B3370,0,1),
        Event(Stage::Native,101,102,0xC2,0x30B3370,1,2),
        Event(Stage::Common1,102,103,0xA1,0x30B3370,2,3)
    };
    const auto plan=PlanChecked("parent resume",rows,events);
    CheckLine("parent resume",plan,0,2);
    CheckLine("parent resume",plan,1,3);
    CheckLine("parent resume",plan,2,4);
}

void Common1BaseRowsDoNotReopenTheLeftColumnAsBodyWhitespace() {
    // The formatter emits Base and ordinary attributes in one Common1 event.
    // Base's occupied line is already planned in the left metadata column;
    // its line is removed from relative body offsets. Real following spacing
    // remains, and a shared line would not be compressed.
    const std::vector<RowSpec> rows={
        Row(Section::Base,10,Stage::Common1,1),
        Row(Section::Attributes,11,Stage::Common1,1),
        Row(Section::Attributes,12,Stage::Common1,1)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,10,13,0xB0,0x30B3370,0,3)
    };
    const auto plan=PlanChecked("Base compression",rows,events);
    CheckLine("Base compression",plan,0,0);
    CheckLine("Base compression",plan,1,3);
    CheckLine("Base compression",plan,2,4);
}

void SharedBaseLinesAndExplicitBlankLinesAreNotCompressed() {
    const std::vector<RowSpec> rows={
        Row(Section::Base,10,Stage::Common1,1),
        Row(Section::Attributes,11,Stage::Common1,1),
        Row(Section::Base,12,Stage::Common1,1),
        Row(Section::Effects,12,Stage::Common1,1), // shares Base's native line
        Row(Section::Other,13,Stage::Common1,1,true), // explicit separator
        Row(Section::Attributes,14,Stage::Common1,1)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,10,15,0xB1,0x30B3370,0,6)
    };
    const auto plan=PlanChecked("shared Base lines",rows,events);
    CheckLine("shared Base lines",plan,0,0);
    CheckLine("shared Base lines",plan,2,1);
    CheckLine("shared Base lines",plan,1,4);
    CheckLine("shared Base lines",plan,3,5);
    CheckLine("shared Base lines",plan,5,7);
}

void JobSeparatorAndPhaseOneProduceTheObservedJPlusTwoPosition() {
    const std::vector<RowSpec> rows={
        Row(Section::Job,0,Stage::Native,1),
        Row(Section::Attributes,30,Stage::Common1,2)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Native,0,1,0xA0,0x312CAB0,0,1),
        Event(Stage::Common1,30,31,0xB1,0x30B3370,1,2)
    };
    const auto plan=PlanChecked("Job J+2",rows,events);
    CheckLine("Job J+2",plan,0,0);
    CheckLine("Job J+2",plan,1,3);
}

void MasteryDoesNotMoveTheSavedSpeedAnchor() {
    const std::vector<RowSpec> rows={
        Row(Section::Job,0,Stage::Native,1),
        Row(Section::Mastery,3,Stage::Native,2),
        Row(Section::Attributes,4,Stage::Common3,5)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Native,0,1,0xA0,0x312CAB0,0,1),
        Event(Stage::Native,3,4,0x1053,0x1053,1,2),
        Event(Stage::Common1,4,4,0xB1,0x30B3370,2,2),
        Event(Stage::Speed,4,4,0xC2,0xC2D80,2,2),
        Event(Stage::Common3,4,5,0xB3,0x30B3370,2,3)
    };
    const auto plan=PlanChecked("Mastery speed anchor",rows,events);
    CheckLine("Mastery speed anchor",plan,0,0);
    CheckLine("Mastery speed anchor",plan,1,3);
    CheckLine("Mastery speed anchor",plan,2,6);
}

void SpeedUsesTheSavedCab0AnchorAndCommon3AddsNoSecondGap() {
    // CAB0 saves v114 at J+1, before Common1/2. Common1/2 output does not
    // replace it. With an empty metadata prefix, the derived oracle is:
    // pre-speed blank at cursor 4 because 1+1<4; C2D80 occupies lines 5-6;
    // post-speed blank advances to 8; Common3 begins there without a second
    // generic phase-3 leading blank.
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,20,Stage::Common1,1),
        Row(Section::Attributes,21,Stage::Common2,2),
        Row(Section::Attributes,22,Stage::Speed,3),
        Row(Section::Attributes,23,Stage::Speed,3),
        Row(Section::Attributes,24,Stage::Common3,4)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,20,21,0xB1,0x30B3370,0,1),
        Event(Stage::Common2,21,22,0xB2,0x30B3370,1,2),
        Event(Stage::Speed,22,24,0xC2,0xC2D80,2,4),
        Event(Stage::Common3,24,25,0xB3,0x30B3370,4,5)
    };
    const auto plan=PlanChecked("CAB0 speed",rows,events);
    CheckLine("CAB0 speed",plan,0,2);
    CheckLine("CAB0 speed",plan,1,3);
    CheckLine("CAB0 speed",plan,2,5);
    CheckLine("CAB0 speed",plan,3,6);
    CheckLine("CAB0 speed",plan,4,8);
}

void OwnedEmptyNativeProgressCountsButOuterFrameDoesNot() {
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,30,Stage::Common1,1),
        Row(Section::Attributes,33,Stage::Common1,4)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,30,31,0xC1,0x30B3370,0,1),
        Event(Stage::Native,31,33,0xF0,0xC3AD0,1,1,false),
        Event(Stage::Native,31,33,0xF1,0xC3AD0,1,1,true),
        Event(Stage::Common1,33,34,0xC1,0x30B3370,1,2)
    };
    // The unowned outer frame is omitted; the source-closed native interval
    // counts once. Empty row ranges remain in the vector so event IDs retain
    // their 1-based capture identity.
    const auto plan=PlanChecked("owned Native progress",rows,events);
    CheckLine("owned Native progress",plan,0,2);
    CheckLine("owned Native progress",plan,1,5);
}

void QualificationIsNotTheMasteryTwoLineRule() {
    const std::vector<RowSpec> rows={
        Row(Section::Mastery,40,Stage::Native,1),
        Row(Section::Requirement,50,Stage::Requirement,2)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Native,40,41,0x1053,0x1053,0,1),
        Event(Stage::Requirement,50,51,0x881240,0x881240,1,2)
    };
    const auto plan=PlanChecked("Mastery versus Requirement",rows,events);
    CheckLine("Mastery versus Requirement",plan,0,2);
    CheckLine("Mastery versus Requirement",plan,1,3);
}

void NoFooterStillKeepsCab0sUnconditionalTailAdvance() {
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,60,Stage::Common1,1),
        Row(Section::Weight,70,Stage::Native,0),
        Row(Section::Durability,70,Stage::Native,0),
        Row(Section::Price,71,Stage::Native,0)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,60,61,0xD1,0x30B3370,0,1)
    };
    const auto plan=PlanChecked("tail without Footer",rows,events);
    CheckLine("tail without Footer",plan,0,2);
    CheckLine("tail without Footer",plan,1,4);
    CheckLine("tail without Footer",plan,2,4);
    CheckLine("tail without Footer",plan,3,5);
}

void CommonCleanupRunsBeforeFooterRows() {
    const std::vector<RowSpec> rows={
        Row(Section::Job,0,Stage::Native,1),
        Row(Section::Footer,90,Stage::Native,3),
        Row(Section::Weight,100,Stage::Native,0)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Native,0,1,0xA0,0x312CAB0,0,1),
        Event(Stage::Common1,1,1,0xA0,0x30B3370,1,1),
        Event(Stage::Native,90,91,0xF1,0xC3AD0,1,2)
    };
    const auto plan=PlanChecked("cleanup before Footer",rows,events);
    CheckLine("cleanup before Footer",plan,0,0);
    CheckLine("cleanup before Footer",plan,1,2);
    CheckLine("cleanup before Footer",plan,2,4);
}

void ParagraphMetadataDoesNotInventCommon2() {
    const std::vector<RowSpec> rows={
        Row(Section::Effects,80,Stage::Common1,1,false,1,0,0)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,80,81,0xE1,0x30B3370,0,1)
    };
    const auto plan=PlanChecked("paragraph metadata",rows,events);
    CheckSize("paragraph metadata",plan,1);
    CheckLine("paragraph metadata",plan,0,2);
}

void StaleOuterCursorCannotOwnRuntimeBody() {
    const std::vector<RowSpec> rows={Row(Section::Other,10,Stage::Native,1)};
    const std::vector<StageEvent> events={Event(Stage::Native,0,11,0,0x30cc4d0,0,1,false)};
    try { (void)PlanStages(rows,events); }
    catch(const std::invalid_argument&) { return; }
    std::fprintf(stderr,"stale outer cursor: expected rejected capture contract\n");
    std::exit(1);
}

void DestroyedNativeTailDoesNotAddWhitespace() {
    const std::vector<RowSpec> rows={Row(Section::Other,10,Stage::Native,1)};
    std::vector<StageEvent> events={Event(Stage::Native,10,13,0,0x30cc430,0,3)};
    TrimCapturedRows(events,rows.size(),11);
    const auto plan=PlanChecked("destroyed tail",rows,events);
    CheckSize("destroyed tail",plan,1);
    CheckLine("destroyed tail",plan,0,1);
    if(events[0].nativeEnd!=11) {
        std::fprintf(stderr,"destroyed tail: cursor duration not trimmed\n");std::exit(1);
    }
}

void FooterBackstepConsumesOnlyTranslatedWhitespace() {
    const std::vector<RowSpec> rows={
        Row(Section::Description,10,Stage::Description,1),
        Row(Section::Footer,11,Stage::Native,2),
        Row(Section::Footer,12,Stage::Native,2),
        Row(Section::Weight,20,Stage::Native,0)
    };
    // The source row covers [10,11] for the inclusive native predicate.
    // Entry12 is uncovered after a no-row cursor advance, so C7A90 emits
    // at11. This plan has no retained event for that source-only advance.
    std::vector<StageEvent> events={
        Event(Stage::Description,10,11,0,0x30aee50,0,1),
        Event(Stage::Native,12,13,0,0x30c7a90,1,3)
    };
    const auto plan=PlanStages(rows,events);
    CheckLine("Footer occupied backstep",plan,0,1);
    CheckLine("Footer occupied backstep",plan,1,2);
    CheckLine("Footer occupied backstep",plan,2,3);
    CheckLine("Footer occupied backstep",plan,3,5);
    // If Description itself owns a trailing blank, reuse it once.
    events[0].nativeEnd=12;
    const auto withBlank=PlanStages(rows,events);
    CheckLine("Footer blank backstep",withBlank,0,1);
    CheckLine("Footer blank backstep",withBlank,1,2);
    CheckLine("Footer blank backstep",withBlank,2,3);
    CheckLine("Footer blank backstep",withBlank,3,5);
    events[1].producer=0x30c3ad0;
    try { (void)PlanStages(rows,events); }
    catch(const std::invalid_argument&) { return; }
    std::fprintf(stderr,"Footer backstep: unrelated producer must retain range rejection\n");std::exit(1);
}

void FailedV7WeaponReplaysWithoutLosingRowsOrColumns() {
    const auto rows=v7_native_weapon_snapshot::Rows();const auto events=v7_native_weapon_snapshot::Events();
    Check(rows.size()==40&&events.size()==67,"replay preserves all 40 source rows and 67 source events");
    Check(events[39].producer==0x30cbd30&&events[39].nativeStart==29&&events[39].nativeEnd==29&&
          events[39].rowBegin==29&&events[39].rowEnd==30&&rows[29].nativeLine==28&&
          rows[29].section==Section::Effects,"replay retains the actual first v7 failure instead of sanitizing its negative offset");
    // v7 did not capture native phase/group/parent. Do not manufacture those
    // newer facts just to make this older snapshot exercise phase0 adaptation.
    const auto plan=PlanStages(rows,events);
    std::vector<unsigned> occurrences(rows.size(),0);
    for(const auto& item:plan) {
        Check(item.source<rows.size()&&item.line>=0,"every translated row has a real source and nonnegative line");
        ++occurrences[item.source];
    }
    std::size_t nonblank=0;
    for(std::size_t i=0;i<rows.size();++i) {
        nonblank+=!rows[i].blank;
        Check(occurrences[i]==(rows[i].blank?0u:1u),"replay keeps each live nonblank source exactly once and omits only actual blank rows");
    }
    Check(nonblank==34&&plan.size()==34,"snapshot has 34 nonblank rows and six actual separators, not 40 text rows");
    Check(AlignAt(plan,8)==0&&AlignAt(plan,9)==0&&At(plan,9)==At(plan,8)+1,
          "native Right Job fragments become consecutive full-width Left rows after successful composition");
    Check(At(plan,13)==At(plan,6)&&At(plan,14)==At(plan,7)&&
          AlignAt(plan,13)==0&&AlignAt(plan,14)==0&&AlignAt(plan,15)==0&&
          AlignAt(plan,6)==2&&AlignAt(plan,7)==2&&At(plan,15)==At(plan,14)+1,
          "Base remains the left metadata column alongside Type's right column");
    Check(At(plan,29)==At(plan,28)+1&&At(plan,29)<At(plan,32),
          "actual CBD30 tail fills the one vacant line after Common3 and stays before subsequent Ability output");
    int bodyEnd=0;
    for(const auto& item:plan)if(IsBody(rows[item.source].section))
        bodyEnd=std::max(bodyEnd,item.line+rows[item.source].span);
    Check(At(plan,37)>=bodyEnd&&At(plan,38)==At(plan,37)+1&&At(plan,39)==At(plan,38)+1&&
          AlignAt(plan,37)==1&&AlignAt(plan,38)==1&&AlignAt(plan,39)==1,
          "three real Footer rows follow all body output and retain centered consecutive lines");
    Check(At(plan,5)==At(plan,10)&&At(plan,5)==At(plan,39)+2&&At(plan,11)==At(plan,5)+1&&
          AlignAt(plan,5)==0&&AlignAt(plan,10)==2&&AlignAt(plan,11)==2,
          "weight/durability share their intended columns after Footer's unconditional blank, then price follows");
    for(std::size_t a=0;a<plan.size();++a)for(std::size_t b=a+1;b<plan.size();++b) {
        if(plan[a].line!=plan[b].line)continue;
        const auto x=rows[plan[a].source].section,y=rows[plan[b].source].section;
        const auto pair=[&](Section left,Section right) {
            return (x==left&&y==right&&plan[a].align==0&&plan[b].align==2) ||
                   (y==left&&x==right&&plan[b].align==0&&plan[a].align==2);
        };
        Check(pair(Section::Quality,Section::Rarity)||pair(Section::Base,Section::Type)||
              pair(Section::Weight,Section::Durability),"same-line rows share only source-defined left/right metadata or tail columns");
    }
    auto invalidEvents=events;invalidEvents[39].producer=0x30cbd31;
    Reject("snapshot wrong tail producer",rows,invalidEvents);
}

void Cbd30BackstepKeepsTheCompleteEffectsTail() {
    // A native helper checks whether its predecessor covered the entry line.
    // With a trailing vacancy the first effect consumes it; with a translated
    // occupied predecessor, both effect fragments shift together instead.
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,100,Stage::Common3,1),
        Row(Section::Effects,101,Stage::Native,2),
        Row(Section::Effects,102,Stage::Native,2),
        Row(Section::Description,103,Stage::Description,3)
    };
    std::vector<StageEvent> events={
        Event(Stage::Common3,100,102,1,0x30b3370,0,1),
        Event(Stage::Native,102,103,0,0x30cbd30,1,3),
        Event(Stage::Description,103,104,0,0x30aee50,3,4)
    };
    const auto vacancy=PlanStages(rows,events);
    CheckLine("CBD30 vacant predecessor",vacancy,0,1);
    CheckLine("CBD30 vacant predecessor",vacancy,1,2);
    CheckLine("CBD30 vacant predecessor",vacancy,2,3);
    CheckLine("CBD30 vacant predecessor",vacancy,3,4);
    events[0].nativeEnd=101;
    const auto occupied=PlanStages(rows,events);
    CheckLine("CBD30 occupied predecessor",occupied,0,1);
    CheckLine("CBD30 occupied predecessor",occupied,1,2);
    CheckLine("CBD30 occupied predecessor",occupied,2,3);
    CheckLine("CBD30 occupied predecessor",occupied,3,4);
    auto rejectedEvents=events;rejectedEvents[1].producer=0x30cbd31;
    Reject("CBD30 wrong source",rows,rejectedEvents);
    rejectedEvents=events;rejectedEvents[1].cursorOwned=false;
    Reject("CBD30 unowned body",rows,rejectedEvents);
    auto rejectedRows=rows;rejectedRows[1].section=Section::Attributes;
    Reject("CBD30 wrong borrowed role",rejectedRows,events);
    rejectedRows=rows;rejectedRows[1].nativeLine=100;
    Reject("CBD30 minus two",rejectedRows,events);
    rejectedEvents=events;rejectedEvents[1].stage=Stage::Ability;
    rejectedRows=rows;rejectedRows[1].actualStage=rejectedRows[2].actualStage=Stage::Ability;
    Reject("CBD30 wrong captured stage",rejectedRows,rejectedEvents);
}

void EmptyCbd30BackstepReclaimsOnlyAnUnusedLine() {
    const std::vector<RowSpec> rows={
        Row(Section::Attributes,100,Stage::Common3,1),
        Row(Section::Description,101,Stage::Description,3)
    };
    std::vector<StageEvent> events={
        Event(Stage::Common3,100,102,1,0x30b3370,0,1),
        Event(Stage::Native,102,101,0,0x30cbd30,1,1),
        Event(Stage::Description,101,102,0,0x30aee50,1,2)
    };
    const auto vacancy=PlanStages(rows,events);
    CheckLine("empty CBD30 vacancy",vacancy,0,1);
    CheckLine("empty CBD30 vacancy",vacancy,1,2);
    auto noBackstep=events;noBackstep[1].nativeEnd=102;
    CheckLine("empty CBD30 preserved vacant cursor control",PlanStages(rows,noBackstep),1,3);
    events[0].nativeEnd=101;
    CheckLine("empty CBD30 occupied predecessor",PlanStages(rows,events),1,2);
    noBackstep=events;noBackstep[1].nativeEnd=102;
    CheckLine("empty CBD30 occupied cursor control",PlanStages(rows,noBackstep),1,2);
    auto rejected=events;rejected[1].producer=0x30cbd31;
    Reject("empty CBD30 wrong source",rows,rejected);
    rejected=events;rejected[1].cursorOwned=false;
    Reject("empty CBD30 unowned",rows,rejected);
    rejected=events;rejected[1].nativeEnd=100;
    Reject("empty CBD30 minus two",rows,rejected);
    rejected=events;rejected[1].stage=Stage::Common3;
    Reject("empty CBD30 wrong stage",rows,rejected);
}

void EmptyRestrictionAdvanceSurvivesMetadataPlanning() {
    // Successful bracelet source: Type occupies4/5; EB540 emits no
    // restriction, but CAB0 still ++ to7. Neither Level nor Job/Mastery
    // supplies a later nonempty row from which that blank can be recovered.
    const std::vector<RowSpec> rows={
        Row(Section::Header,0,Stage::Native,1),Row(Section::Header,1,Stage::Native,1),
        Row(Section::Header,2,Stage::Native,1),Row(Section::Quality,3,Stage::Native,1),
        Row(Section::Type,4,Stage::Native,2,false,1,2),Row(Section::Type,5,Stage::Native,2,false,1,2),
        Row(Section::Base,10,Stage::Common1,3),Row(Section::Attributes,11,Stage::Common3,4)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Native,0,4,0,0x30cb3f0,0,4),Event(Stage::Native,4,6,0,0x30c1280,4,6),
        Event(Stage::Common1,10,11,1,0x30b3370,6,7),Event(Stage::Common3,11,12,1,0x30b3370,7,8)
    };
    const auto plan=PlanStages(rows,events);
    CheckLine("no-output Restriction",plan,4,4);CheckLine("no-output Restriction",plan,5,5);
    CheckLine("no-output Restriction",plan,6,4);CheckLine("no-output Restriction",plan,7,9);
    Check(AlignAt(plan,6)==0&&AlignAt(plan,4)==2&&AlignAt(plan,5)==2,
          "empty metadata advance does not change the intended Base and Type columns");
}

void BorrowedEffectsPreventReclaimingAnOccupiedCommonEntry() {
    const std::vector<RowSpec> rows={
        Row(Section::Effects,99,Stage::Native,2),
        Row(Section::Description,100,Stage::Description,3)
    };
    const std::vector<StageEvent> events={
        Event(Stage::Common1,100,100,1,0x30b3370,0,0),
        Event(Stage::Native,100,100,0,0x30cbd30,0,1),
        Event(Stage::Description,100,101,0,0x30aee50,1,2)
    };
    const auto plan=PlanStages(rows,events);
    CheckLine("borrowed common entry",plan,0,1);
    CheckLine("borrowed common entry",plan,1,2);
}

void PhaseZeroEntryNeedsACompleteKnownSingleLeaf() {
    std::vector<RowSpec> rows={Row(Section::Effects,100,Stage::Ability,1)};
    std::vector<StageEvent> events={Event(Stage::Ability,100,101,0x1234,0x30b3370,0,1)};
    events[0].nativePhase=0;events[0].captureGroup=7;events[0].enclosingProducer=0x30cc260;
    CheckLine("known simple phase0",PlanStages(rows,events),0,2);
    const auto original=events[0];
    for(int gate=0;gate<7;++gate) {
        events[0]=original;
        switch(gate) {
        case 0:events[0].producer=0x30b3371;break;
        case 1:events[0].enclosingProducer=0x30cc261;break;
        case 2:events[0].enclosingProducer=0;break;
        case 3:events[0].nativePhase=3;break;
        case 4:events[0].nativePhase=-1;break;
        case 5:events[0].sourceRecord=0;break;
        case 6:events[0].captureGroup=0;break;
        }
        CheckLine("unknown or unrelated phase0",PlanStages(rows,events),0,1);
    }
    events[0]=original;events[0].cursorOwned=false;
    Reject("phase0 unowned body",rows,events);
    events[0]=original;events[0].stage=Stage::Native;auto otherStageRows=rows;
    otherStageRows[0].actualStage=Stage::Native;
    CheckLine("phase0 unrelated Native stage",PlanStages(otherStageRows,events),0,1);
    events[0]=original;events[0].nativeEnd=102;
    CheckLine("phase0 native gap retained",PlanStages(rows,events),0,1);
    events[0]=original;auto changedRows=rows;changedRows[0].nativeLine=101;
    events[0].nativeEnd=102;
    CheckLine("phase0 authored leading gap",PlanStages(changedRows,events),0,2);
    events[0]=original;changedRows=rows;changedRows[0].section=Section::Attributes;
    CheckLine("phase0 other semantic role",PlanStages(changedRows,events),0,1);
    changedRows=rows;changedRows[0].span=2;events[0].nativeEnd=102;
    CheckLine("phase0 multi-span",PlanStages(changedRows,events),0,1);
    changedRows=rows;changedRows.push_back(Row(Section::Effects,101,Stage::Ability,1));
    events[0]=original;events[0].rowEnd=2;events[0].nativeEnd=102;
    const auto multi=PlanStages(changedRows,events);
    CheckLine("phase0 multiple rows",multi,0,1);CheckLine("phase0 multiple rows",multi,1,2);
    changedRows=rows;changedRows.push_back(Row(Section::Effects,101,Stage::Ability,2));
    events[0]=original;events.push_back(Event(Stage::Ability,101,102,0x1234,0x30b3370,1,2));
    events[1].nativePhase=0;events[1].captureGroup=7;events[1].enclosingProducer=0x30cc260;
    const auto resumed=PlanStages(changedRows,events);
    CheckLine("phase0 captured group resumes",resumed,0,1);CheckLine("phase0 captured group resumes",resumed,1,2);
    events.resize(1);events[0]=original;events[0].rowEnd=0;events[0].nativeEnd=100;
    changedRows={Row(Section::Description,101,Stage::Description,2)};
    events.push_back(Event(Stage::Description,101,102,0,0x30aee50,0,1));
    CheckLine("phase0 empty invocation",PlanStages(changedRows,events),0,1);
    changedRows={Row(Section::Effects,100,Stage::Ability,1,true),Row(Section::Description,101,Stage::Description,2)};
    events[0]=original;events[1]=Event(Stage::Description,101,102,0,0x30aee50,1,2);
    CheckLine("phase0 only blank output",PlanStages(changedRows,events),1,2);
}

void CheckComparisonCaptionClassification(const char* fixture,const std::vector<RowSpec>& originalRows,
                                          const std::vector<StageEvent>& events,std::size_t nonblank) {
    Check(originalRows.size()>2&&originalRows[0].section==Section::Other&&!originalRows[0].blank&&
          originalRows[0].nativeLine==0&&originalRows[0].align==1&&originalRows[0].eventID==1&&
          events[0].producer==0x30cc4d0&&!events[0].cursorOwned&&events[0].rowBegin==0&&events[0].rowEnd==2,
          "v8 raw caption retains its actual Other role and non-owning outer event");
    bool rawRejected=false;
    try { (void)PlanStages(originalRows,events); }
    catch(const std::invalid_argument& error) {
        rawRejected=true;
        Check(std::strcmp(error.what(),"runtime body row lacks its actual producer cursor")==0,
              "raw comparison failure remains the captured non-owning body contract, not an unrelated planner error");
    }
    Check(rawRejected,"raw comparison caption must fail before its source role is corrected");
    for(const auto wrongRole:{Section::Other,Section::Effects,Section::Attributes,Section::Description}) {
        auto unrelatedPrefix=originalRows;unrelatedPrefix[0].section=wrongRole;
        Reject("unclassified non-owning prefix remains invalid body",unrelatedPrefix,events);
    }
    auto rows=originalRows;
    // Reference source closes CB370 as a centered HeaderNotice before title.
    // This is ONLY a local classification simulation over v8 captured rows.
    // v8 lacked the CB370 hook, so its old event1 remains unowned/unchanged;
    // the actual new Produce28 capture belongs to the wrapper fixture.
    rows[0].section=Section::HeaderNotice;
    int structuralHeaderEnd=0;std::size_t firstTitle=rows.size();
    for(std::size_t i=0;i<rows.size();++i)if(rows[i].section==Section::Header&&!rows[i].blank) {
        firstTitle=std::min(firstTitle,i);
        structuralHeaderEnd=std::max(structuralHeaderEnd,rows[i].nativeLine+std::max(1,rows[i].span));
    }
    // The log does not contain Context.headerEnd. Supply the observed Header
    // structural extent5, which both layouts retain; do not infer it from the
    // outer event's stale0 or guess the native title's internal/pixel state.
    Check(structuralHeaderEnd==5&&firstTitle==2&&rows[1].blank&&rows[1].nativeLine==1,
          "logged title structural extent is five and public separator occupies native line one after caption");
    const auto plan=PlanStages(rows,events,structuralHeaderEnd);
    CheckLine(fixture,plan,0,0);CheckLine(fixture,plan,firstTitle,2);
    for(std::size_t i=firstTitle;i<rows.size();++i)if(rows[i].section==Section::Header&&!rows[i].blank)
        CheckLine(fixture,plan,i,rows[i].nativeLine);
    Check(AlignAt(plan,0)==1&&At(plan,1)==-1,
          "caption remains Center at zero and its actual one-line public blank keeps title at two without a caption extra advance");
    std::vector<unsigned> occurrences(rows.size(),0);
    for(const auto& item:plan) {
        Check(item.source<rows.size()&&item.line>=0,"comparison plan uses real source indices and nonnegative lines");
        ++occurrences[item.source];
    }
    std::size_t actualNonblank=0;
    for(std::size_t i=0;i<rows.size();++i) {
        actualNonblank+=!rows[i].blank;
        Check(occurrences[i]==(rows[i].blank?0u:1u),"comparison prefix classification keeps every nonblank row once and removes only captured blank rows");
        if(i>0)Check(rows[i].section==originalRows[i].section,
                     "classification simulation modifies only the independently identified first caption role");
    }
    Check(actualNonblank==nonblank&&plan.size()==nonblank,"comparison classification preserves the actual captured nonblank count");
    std::vector<std::size_t> types,bases,footers,jobs;
    int contentEnd=0;
    for(const auto& item:plan) {
        const auto role=rows[item.source].section;
        if(role==Section::Type)types.push_back(item.source);
        if(role==Section::Base)bases.push_back(item.source);
        if(role==Section::Footer)footers.push_back(item.source);
        if(role==Section::Job)jobs.push_back(item.source);
        if(!IsFooter(role)&&!IsTail(role))contentEnd=std::max(contentEnd,item.line+rows[item.source].span);
        if(role==Section::Base||role==Section::Job)Check(item.align==0,"Base and full-width Job retain Left alignment");
        if(role==Section::Type||role==Section::Restriction)Check(item.align==2,"Type/Restriction retain the right metadata column");
    }
    if(!types.empty()&&!bases.empty()) {
        Check(At(plan,types.front())==At(plan,bases.front()),"weapon Type and Base share the start of their distinct columns");
        for(std::size_t i=1;i<types.size();++i)Check(At(plan,types[i])==At(plan,types[i-1])+1,"Type fragments retain consecutive metadata rows");
        for(std::size_t i=1;i<bases.size();++i)Check(At(plan,bases[i])==At(plan,bases[i-1])+1,"Base fragments retain consecutive metadata rows");
    }
    for(std::size_t i=1;i<jobs.size();++i)Check(At(plan,jobs[i])==At(plan,jobs[i-1])+1,"Job fragments remain complete and consecutive");
    Check(footers.size()==3&&At(plan,footers.front())>=contentEnd,
          "all three captured Footer rows remain after metadata and body output");
    for(std::size_t i=0;i<footers.size();++i) {
        Check(AlignAt(plan,footers[i])==1,"each Footer keeps its original centered alignment");
        if(i)Check(At(plan,footers[i])==At(plan,footers[i-1])+1,"Footer row order and spacing remain intact");
    }
    for(const auto& item:plan)if(IsTail(rows[item.source].section))
        Check(item.line>=At(plan,footers.back())+2,"tail follows the complete Footer and its unconditional native blank");
    for(std::size_t a=0;a<plan.size();++a)for(std::size_t b=a+1;b<plan.size();++b) {
        const auto& left=plan[a];const auto& right=plan[b];
        if(left.line+rows[left.source].span<=right.line || right.line+rows[right.source].span<=left.line)continue;
        const auto x=rows[left.source].section,y=rows[right.source].section;
        const auto pair=[&](Section l,Section r) {
            return (x==l&&y==r&&left.align==0&&right.align==2)||
                   (x==r&&y==l&&left.align==2&&right.align==0);
        };
        Check(left.line==right.line&&(pair(Section::Quality,Section::Rarity)||pair(Section::Base,Section::Type)||
              pair(Section::Base,Section::Restriction)||pair(Section::Base,Section::Level)||pair(Section::Weight,Section::Durability)),
              "comparison rows overlap only in intended Left/Right columns, never across distinct lines or full-width content");
    }
}

void V8ComparisonCaptionsNeedSourceClassificationWithoutWeakeningOwnership() {
    CheckComparisonCaptionClassification("v8 weapon prefix classification",v8_comparison_snapshot::weapon::Rows(),
        v8_comparison_snapshot::weapon::Events(),v8_comparison_snapshot::weapon::NonblankRowCount);
    CheckComparisonCaptionClassification("v8 equipment prefix classification",v8_comparison_snapshot::equipment::Rows(),
        v8_comparison_snapshot::equipment::Events(),v8_comparison_snapshot::equipment::NonblankRowCount);
}

void WrappedLevelFragmentsAdvanceOnlyTheRightMetadataExtent() {
    // Synthetic planner inputs for the source-closed Level PlainRight ->
    // NativeWrapRight path. Actual measurement and producer cursor forwarding
    // belong to the native wrapper fixture; this does not model glyph pixels,
    // localized text widths or claim coverage of every equipment family.
    for(const bool restrictionPresent:{false,true}) {
        int baselineJob=-1,baselineBody=-1,baselineFooter=-1,baselineWeight=-1,baselinePrice=-1;
        for(int fragments=1;fragments<=3;++fragments) {
            std::vector<RowSpec> rows;std::vector<StageEvent> events;
            const auto group=[&](Section role,Stage stage,unsigned producer,int first,int count,int end,unsigned align) {
                const auto begin=rows.size();const auto eventID=static_cast<unsigned>(events.size()+1);
                for(int i=0;i<count;++i)rows.push_back(Row(role,first+i,stage,eventID,false,1,align));
                events.push_back(Event(stage,first,end,0,producer,begin,rows.size()));
                return begin;
            };
            group(Section::Header,Stage::Native,0x30cb3f0,0,3,3,0);
            group(Section::Quality,Stage::Native,0x30ad7e0,3,1,4,0);
            const auto type=group(Section::Type,Stage::Native,0x30c1280,4,2,6,2);
            const auto restriction=group(Section::Restriction,Stage::Native,0x6863640,6,
                                         restrictionPresent?1:0,6,2);
            // Restriction emits at6 without owning the caller's subsequent ++.
            // If it is empty, that real caller advance still leaves line6 blank.
            const auto level=group(Section::Level,Stage::Native,0x30adff0,7,fragments,7+fragments,2);
            const auto levelEvent=rows[level].eventID;
            const auto job=group(Section::Job,Stage::Native,0x6867c20,7+fragments,1,8+fragments,0);
            const auto base=group(Section::Base,Stage::Common1,0x30b3370,8+fragments,3,11+fragments,0);
            const auto body=group(Section::Attributes,Stage::Common3,0x30b3370,11+fragments,1,12+fragments,0);
            const auto footer=group(Section::Footer,Stage::Native,0x30c7a90,12+fragments,3,15+fragments,1);
            const auto weight=rows.size();rows.push_back(Row(Section::Weight,16+fragments,Stage::Native,0));
            const auto durability=rows.size();rows.push_back(Row(Section::Durability,16+fragments,Stage::Native,0,false,1,2));
            const auto price=rows.size();rows.push_back(Row(Section::Price,17+fragments,Stage::Native,0,false,1,2));
            const auto plan=PlanStages(rows,events,3);
            CheckSize("wrapped Level nonblank conservation",plan,rows.size());
            for(std::size_t source=0;source<rows.size();++source)
                Check(std::count_if(plan.begin(),plan.end(),[&](const auto& p){return p.source==source;})==1,
                      "Level fragment count changes preserve every source row exactly once");
            for(int i=0;i<fragments;++i) {
                Check(rows[level+i].eventID==levelEvent&&rows[level+i].actualStage==Stage::Native&&AlignAt(plan,level+i)==2,
                      "all Level fragments stay right-aligned under their single original producer event");
                CheckLine("wrapped Level right column",plan,level+i,7+i);
            }
            Check(events[levelEvent-1].producer==0x30adff0&&events[levelEvent-1].nativeEnd-events[levelEvent-1].nativeStart==fragments&&
                  events[levelEvent-1].rowEnd-events[levelEvent-1].rowBegin==static_cast<std::size_t>(fragments),
                  "Level original event reflects N native rows and N cursor slots, including the caller's one existing increment");
            for(int i=0;i<3;++i) {
                CheckLine("wrapped Level Base stable",plan,base+i,4+i);
                Check(AlignAt(plan,base+i)==0,"three Base rows retain their left column");
            }
            CheckLine("wrapped Level Type stable",plan,type,4);CheckLine("wrapped Level Type stable",plan,type+1,5);
            Check(AlignAt(plan,type)==2&&AlignAt(plan,type+1)==2,"two Type fragments retain their original right column");
            if(restrictionPresent)CheckLine("wrapped Level actual Restriction",plan,restriction,6);
            else Check(std::none_of(plan.begin(),plan.end(),[&](const auto& p){
                    return p.line==6&&p.align==2;
                }),"empty Restriction leaves the caller's right-column blank instead of moving Level up");
            const int leftEnd=At(plan,base+2)+1,rightEnd=At(plan,level+fragments-1)+1;
            Check(At(plan,job)==std::max(leftEnd,rightEnd)&&AlignAt(plan,job)==0,
                  "full-width Job starts after both left Base extent and wrapped right Level extent");
            Check(At(plan,body)>At(plan,job)&&At(plan,footer)>At(plan,body)&&
                  At(plan,weight)==At(plan,durability)&&At(plan,weight)==At(plan,footer+2)+2&&At(plan,price)==At(plan,weight)+1,
                  "body, complete Footer and shared weight/durability then price follow metadata without collision");
            for(int i=0;i<3;++i)Check(At(plan,footer+i)==At(plan,footer)+i&&AlignAt(plan,footer+i)==1,
                                      "all Footer fragments keep centered consecutive positions");
            if(fragments==1) {
                CheckLine("single Level original order",plan,job,8);
                baselineJob=At(plan,job);baselineBody=At(plan,body);baselineFooter=At(plan,footer);
                baselineWeight=At(plan,weight);baselinePrice=At(plan,price);
            } else Check(At(plan,job)==baselineJob+fragments-1&&At(plan,body)==baselineBody+fragments-1&&
                         At(plan,footer)==baselineFooter+fragments-1&&At(plan,weight)==baselineWeight+fragments-1&&
                         At(plan,price)==baselinePrice+fragments-1,
                         "two/three Level fragments shift subsequent complete content by exactly N minus one");
            for(const auto source:{job,body,footer,footer+1,footer+2,weight,durability,price})
                Check(At(plan,source)>=std::max(leftEnd,rightEnd),
                      "later full-width and tail rows never cross the same item's Base/Type/Level metadata area");
        }
    }
}

} // namespace

int main() {
    ParentResumeDoesNotAddASecondPhaseEntry();
    Common1BaseRowsDoNotReopenTheLeftColumnAsBodyWhitespace();
    SharedBaseLinesAndExplicitBlankLinesAreNotCompressed();
    JobSeparatorAndPhaseOneProduceTheObservedJPlusTwoPosition();
    MasteryDoesNotMoveTheSavedSpeedAnchor();
    SpeedUsesTheSavedCab0AnchorAndCommon3AddsNoSecondGap();
    OwnedEmptyNativeProgressCountsButOuterFrameDoesNot();
    QualificationIsNotTheMasteryTwoLineRule();
    NoFooterStillKeepsCab0sUnconditionalTailAdvance();
    CommonCleanupRunsBeforeFooterRows();
    ParagraphMetadataDoesNotInventCommon2();
    StaleOuterCursorCannotOwnRuntimeBody();
    DestroyedNativeTailDoesNotAddWhitespace();
    FooterBackstepConsumesOnlyTranslatedWhitespace();
    FailedV7WeaponReplaysWithoutLosingRowsOrColumns();
    Cbd30BackstepKeepsTheCompleteEffectsTail();
    EmptyCbd30BackstepReclaimsOnlyAnUnusedLine();
    EmptyRestrictionAdvanceSurvivesMetadataPlanning();
    BorrowedEffectsPreventReclaimingAnOccupiedCommonEntry();
    PhaseZeroEntryNeedsACompleteKnownSingleLeaf();
    V8ComparisonCaptionsNeedSourceClassificationWithoutWeakeningOwnership();
    WrappedLevelFragmentsAdvanceOnlyTheRightMetadataExtent();
}
