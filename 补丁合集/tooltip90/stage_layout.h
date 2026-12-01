#pragma once

// Source-derived stage scheduling over native cursor and row ownership.
#include "layout_rules.h"
#include <algorithm>
#include <map>
#include <stdexcept>
#include <tuple>

namespace tooltip90 {

using tooltip90::RowSpec;
using tooltip90::Stage;
using tooltip90::StageEvent;
using PlannedRow = tooltip90::PlannedRow;
using PlannedRows = std::vector<PlannedRow>;

inline bool IsMetadata(Section s) {
    switch (s) {
    case Section::Header: case Section::HeaderNotice: case Section::Quality:
    case Section::Rarity: case Section::Type: case Section::Restriction:
    case Section::Level: case Section::Base: case Section::Job: case Section::Mastery:
        return true;
    default: return false;
    }
}
inline bool IsTail(Section s) {
    return s==Section::Weight || s==Section::Durability || s==Section::Price || s==Section::Tail;
}
inline bool IsFooter(Section s) { return s==Section::Footer || s==Section::Menu; }
inline bool IsBody(Section s) { return !IsMetadata(s) && !IsTail(s) && !IsFooter(s); }

inline PlannedRows PlanLegacySubset(const std::vector<RowSpec>& rows,
                                   const std::vector<std::size_t>& selected,
                                   int startLine, int nativeHeaderEnd=-1,
                                   MetadataCursor* metadataCursor=nullptr) {
    std::vector<tooltip90::RowSpec> subset;
    subset.reserve(selected.size());
    for (const auto i:selected) {
        const auto& row=rows.at(i);
        subset.push_back({row.section,row.nativeLine,row.span,row.blank,row.align,row.paragraph});
    }
    const auto plan=tooltip90::Plan(subset,nativeHeaderEnd,metadataCursor);
    if(metadataCursor){metadataCursor->jobEnd+=startLine;metadataCursor->end+=startLine;}
    PlannedRows result;
    result.reserve(plan.size());
    for (const auto& item:plan)
        result.push_back({selected.at(item.source),item.line+startLine,item.align});
    return result;
}

inline int PlannedEnd(const std::vector<RowSpec>& rows,const PlannedRows& plan,int fallback) {
    int end=fallback;
    for (const auto& item:plan)
        end=std::max(end,item.line+std::max(1,rows.at(item.source).span));
    return end;
}

inline bool PlannedOccupiesLine(const std::vector<RowSpec>& rows,const PlannedRows& plan,int line) {
    return line<0 || std::any_of(plan.begin(),plan.end(),[&](const auto& item){
        return item.line<=line && line<item.line+std::max(1,rows[item.source].span);
    });
}

inline int StageRank(Stage stage) {
    switch (stage) {
    case Stage::Requirement: return 0;
    case Stage::Common1: return 1;
    case Stage::Common2: return 2;
    case Stage::Speed: return 3;
    case Stage::Common3: return 4;
    case Stage::Ability: return 5;
    case Stage::Description: return 6;
    case Stage::MagicSeal: return 7;
    case Stage::Native: return -1;
    }
    return -1;
}

struct ScheduledEvent { std::size_t id; int rank; };

// CBD30's post-Common3 869120 may reclaim an uncovered line even when its
// remaining helpers emit no text. That exact empty -1 interval is a legal
// cursor return, not an arbitrary decreasing producer range.
inline bool EmptyEffectsBackstep(const StageEvent& event) {
    return event.producer==0x30cbd30 && event.cursorOwned && event.stage==Stage::Native
        && event.rowBegin==event.rowEnd && event.nativeEnd==event.nativeStart-1;
}

inline bool SimplePhase0Entry(const std::vector<RowSpec>& rows,
                             const std::vector<StageEvent>& events,
                             const StageEvent& event) {
    // 90's Common phase0 enters one line before the record's text, then
    // reclaims only an unused mutable anchor. The corresponding simple
    // CC260 leaf has no modern internal gap/child/resume to confuse with
    // that anchor. Preserve all more complex/unknown invocations verbatim.
    if(event.producer!=0x30b3370 || event.enclosingProducer!=0x30cc260 ||
       event.stage!=Stage::Ability || event.nativePhase!=0 || !event.cursorOwned ||
       !event.sourceRecord || !event.captureGroup || event.rowEnd-event.rowBegin!=1 ||
       event.nativeEnd!=event.nativeStart+1) return false;
    const auto& row=rows[event.rowBegin];
    if(row.blank || row.section!=Section::Effects || row.span!=1 ||
       row.nativeLine!=event.nativeStart) return false;
    return std::count_if(events.begin(),events.end(),[&](const auto& candidate){
        return candidate.captureGroup==event.captureGroup;
    })==1;
}

inline void TrimCapturedRows(std::vector<StageEvent>& events,std::size_t liveCount,int finalCursor) {
    for(auto& event:events) {
        if(event.rowBegin<=liveCount && event.rowEnd<=liveCount) continue;
        event.rowBegin=std::min(event.rowBegin,liveCount);
        event.rowEnd=std::min(event.rowEnd,liveCount);
        event.nativeEnd=std::max(event.nativeStart,std::min(event.nativeEnd,finalCursor));
    }
}

// A Common1 formatter also produces Base rows, whose columns are laid out in
// the metadata pass. Remove only cursor slots occupied exclusively by those
// actual Base rows. Co-located rows, explicit blank rows, and gaps have a
// different owner and keep their native spacing.
inline std::map<int,bool> BaseExclusiveLines(const std::vector<RowSpec>& rows,
                                            const StageEvent& event) {
    std::map<int,bool> candidate;
    std::map<int,bool> conflict;
    for (std::size_t i=event.rowBegin;i<event.rowEnd;++i) {
        const auto& row=rows[i];
        const int span=std::max(1,row.span);
        for (int line=row.nativeLine;line<row.nativeLine+span;++line) {
            if (row.section==Section::Base && !row.blank) candidate[line]=true;
            else conflict[line]=true;
        }
    }
    for (const auto& [line,unused]:conflict) candidate.erase(line);
    return candidate;
}

inline PlannedRows PlanStages(const std::vector<RowSpec>& rows,
                              const std::vector<StageEvent>& events,
                              int nativeHeaderEnd=-1) {
    // Legacy section-only fixtures have no capture protocol. Captured runtime
    // data never falls back to the old paragraph grouping.
    if (events.empty()) {
        std::vector<tooltip90::RowSpec> legacy;
        legacy.reserve(rows.size());
        for (const auto& row:rows)
            legacy.push_back({row.section,row.nativeLine,row.span,row.blank,row.align,row.paragraph});
        return tooltip90::Plan(legacy,nativeHeaderEnd);
    }

    std::vector<unsigned char> ownerCount(rows.size(),0);
    for (std::size_t e=0;e<events.size();++e) {
        const auto& event=events[e];
        if ((event.nativeEnd<event.nativeStart && !EmptyEffectsBackstep(event)) ||
            event.rowBegin>event.rowEnd || event.rowEnd>rows.size())
            throw std::invalid_argument("invalid StageEvent range");
        for (std::size_t i=event.rowBegin;i<event.rowEnd;++i) {
            if (ownerCount[i]++) throw std::invalid_argument("row has multiple native event owners");
            if (rows[i].eventID!=e+1 || rows[i].actualStage!=event.stage)
                throw std::invalid_argument("row capture metadata disagrees with StageEvent");
            if (!event.cursorOwned && !rows[i].blank && IsBody(rows[i].section))
                throw std::invalid_argument("runtime body row lacks its actual producer cursor");
        }
    }
    for (std::size_t i=0;i<rows.size();++i) {
        if (rows[i].eventID && ownerCount[i]!=1)
            throw std::invalid_argument("captured row is outside its exclusive event range");
        if (!rows[i].blank && !IsMetadata(rows[i].section) && !IsTail(rows[i].section) &&
            !IsFooter(rows[i].section) && rows[i].eventID==0)
            throw std::invalid_argument("runtime body row lacks a captured stage event");
    }

    PlannedRows result;
    std::vector<std::size_t> metadata;
    for (std::size_t i=0;i<rows.size();++i)
        if (IsMetadata(rows[i].section)) metadata.push_back(i);
    MetadataCursor metadataCursor;
    const auto metadataPlan=PlanLegacySubset(rows,metadata,0,nativeHeaderEnd,&metadataCursor);
    result.insert(result.end(),metadataPlan.begin(),metadataPlan.end());
    // CAB0 emits the Job separator at J, increments and saves v114=J+1,
    // then F3750 may place Mastery at J+2. Therefore the body starts after
    // both metadata and the saved blank, while speed always compares to the
    // pre-Mastery Job anchor rather than MasteryEnd.
    int speedAnchor=metadataCursor.jobEnd+1;
    int cursor=std::max(metadataCursor.end,speedAnchor);

    std::vector<ScheduledEvent> schedule;
    for (std::size_t e=0;e<events.size();++e) {
        const auto& event=events[e];
        bool hasBody=false, hasFooter=false;
        for (std::size_t i=event.rowBegin;i<event.rowEnd;++i) {
            hasBody|=!rows[i].blank && IsBody(rows[i].section);
            hasFooter|=!rows[i].blank && IsFooter(rows[i].section);
        }
        const bool phaseEvent=event.stage!=Stage::Native && event.cursorOwned;
        const bool ownedEmptyProgress=event.stage==Stage::Native && event.rowBegin==event.rowEnd &&
                                      event.cursorOwned && event.nativeEnd>event.nativeStart;
        if (!hasBody && !hasFooter && !phaseEvent && !ownedEmptyProgress && !EmptyEffectsBackstep(event)) continue;
        int rank=StageRank(event.stage);
        if (hasFooter) rank=8;
        if (event.stage==Stage::Native && !hasFooter) {
            // Keep unknown extension rows by their neighboring captured stage.
            // Empty Native events are retained only when capture marks their
            // cursor interval as producer-owned; outer Pipeline/Legacy frames
            // set cursorOwned=false and cannot add structural separators.
            rank=-1;
            for (std::size_t p=e;p>0;--p) {
                const auto prior=StageRank(events[p-1].stage);
                if (prior>=0) { rank=prior; break; }
            }
            if (rank<0) for (std::size_t n=e+1;n<events.size();++n) {
                const auto next=StageRank(events[n].stage);
                if (next>=0) { rank=next; break; }
            }
            if (rank<0) rank=1;
        }
        schedule.push_back({e,rank});
    }
    std::stable_sort(schedule.begin(),schedule.end(),[](const auto& a,const auto& b) {
        return std::tie(a.rank,a.id)<std::tie(b.rank,b.id);
    });

    int commonBegin=cursor;
    bool sawCommon=false,cleanedCommon=false,enteredCommon1=false;
    bool processedSpeed=false;
    const auto placeEvent=[&](const StageEvent& event,int& at) {
        const auto occupied=[&](int target){return PlannedOccupiesLine(rows,result,target);};
        if(EmptyEffectsBackstep(event)) {
            if(!occupied(at-1)) --at;
            return;
        }
        int base=at;
        // C7A90 uses the native uncovered-line predicate to step back once
        // before its first centered prompt. Outer separators are not copied
        // into this plan, so consume only a blank in the translated layout.
        const bool footerBackstep=event.producer==0x30c7a90 &&
            std::any_of(rows.begin()+event.rowBegin,rows.begin()+event.rowEnd,[&](const auto& row){
                return !row.blank && row.section==Section::Footer && row.nativeLine==event.nativeStart-1;
            });
        // CBD30 resumes after Common3. Its 869120 helper tests vslot376
        // (88E190) and decrements once when the previous native row ends
        // before the cursor; subsequent effect text consumes that vacancy.
        // Preserve this source-closed tail borrow, not a general negative
        // relative-row allowance. A translated occupied line is not reusable.
        const bool effectsBackstep=event.producer==0x30cbd30 && event.cursorOwned
            && event.stage==Stage::Native &&
            std::any_of(rows.begin()+event.rowBegin,rows.begin()+event.rowEnd,[&](const auto& row){
                return !row.blank && row.section==Section::Effects && row.nativeLine==event.nativeStart-1;
            });
        if(footerBackstep || effectsBackstep) {
            if(occupied(at-1)) ++base;
        }
        const auto baseLines=event.stage==Stage::Common1 ? BaseExclusiveLines(rows,event)
                                                        : std::map<int,bool>{};
        const auto removedBefore=[&](int nativeLine) {
            int count=0;
            for (const auto& [line,unused]:baseLines)
                if (line<nativeLine) ++count;
            return count;
        };
        const auto removedInRange=[&](int first,int last) {
            int count=0;
            for (const auto& [line,unused]:baseLines)
                if (line>=first && line<last) ++count;
            return count;
        };
        for (std::size_t i=event.rowBegin;i<event.rowEnd;++i) {
            const auto& row=rows[i];
            if ((!IsBody(row.section) && !IsFooter(row.section)) || row.blank) continue;
            const int relative=row.nativeLine-event.nativeStart;
            const bool allowedBorrow=relative==-1 &&
                ((footerBackstep && row.section==Section::Footer)
                    || (effectsBackstep && row.section==Section::Effects));
            if (relative<0 && !allowedBorrow)
                throw std::invalid_argument("event row precedes producer entry");
            if (baseLines.count(row.nativeLine)) continue; // emitted in metadata columns
            const int translated=relative-removedBefore(row.nativeLine);
            result.push_back({i,base+translated,row.align});
        }
        const int duration=event.nativeEnd-event.nativeStart;
        const int logicalDuration=duration-removedInRange(event.nativeStart,event.nativeEnd);
        if (logicalDuration<0) throw std::invalid_argument("Base cursor compression exceeds event range");
        at=std::max(base+logicalDuration,PlannedEnd(rows,result,base));
    };

    int currentRank=-1;
    for (const auto& scheduled:schedule) {
        const auto& event=events[scheduled.id];
        if (scheduled.rank==8) {
            if (!cleanedCommon && enteredCommon1 && sawCommon && cursor==commonBegin+1 &&
                !PlannedOccupiesLine(rows,result,commonBegin)) {
                --cursor;
                cleanedCommon=true;
            }
            placeEvent(event,cursor);
            continue;
        }
        if (currentRank!=scheduled.rank) {
            if (currentRank>=0 && currentRank<=4 && scheduled.rank>4 && !cleanedCommon) {
                // CAB0 reclaims its phase1 entry at v109+1. A modern CBD30
                // borrow may have filled that mapped entry, so equality
                // alone cannot establish that the translated slot is empty.
                if (enteredCommon1 && sawCommon && cursor==commonBegin+1 &&
                    !PlannedOccupiesLine(rows,result,commonBegin)) --cursor;
                cleanedCommon=true;
            }
            currentRank=scheduled.rank;
        }
        if (event.stage==Stage::Common1 && !enteredCommon1) {
            commonBegin=cursor;
            sawCommon=true;
            ++cursor; // 90 phase-1 entry advance, once across nested resumes
            enteredCommon1=true;
        }
        if (event.stage==Stage::Speed) {
            if (!processedSpeed) {
                if (speedAnchor+1<cursor) {
                    ++cursor; // CAB0 pre-C2D80 separator, anchored at saved v114
                    speedAnchor=cursor;
                }
                placeEvent(event,cursor);
                if (speedAnchor<cursor) ++cursor; // CAB0 post-C2D80 separator
                processedSpeed=true;
            } else placeEvent(event,cursor);
            continue;
        }
        if(SimplePhase0Entry(rows,events,event)) ++cursor;
        placeEvent(event,cursor);
        sawCommon|=event.stage==Stage::Common1 || event.stage==Stage::Common2 ||
                   event.stage==Stage::Common3;
    }
    if (!cleanedCommon && enteredCommon1 && sawCommon && cursor==commonBegin+1 &&
        !PlannedOccupiesLine(rows,result,commonBegin)) --cursor;

    // CAB0 always advances once after Footer/Menu, even when neither emits a
    // row. Weight and durability share the next line; price follows them.
    ++cursor;
    std::vector<std::size_t> weightDurability,price,tail;
    for (std::size_t i=0;i<rows.size();++i) {
        if (rows[i].section==Section::Weight || rows[i].section==Section::Durability)
            weightDurability.push_back(i);
        else if (rows[i].section==Section::Price) price.push_back(i);
        else if (rows[i].section==Section::Tail) tail.push_back(i);
    }
    const auto weightPlan=PlanLegacySubset(rows,weightDurability,cursor);
    result.insert(result.end(),weightPlan.begin(),weightPlan.end());
    const int priceStart=std::max(cursor+1,PlannedEnd(rows,weightPlan,cursor));
    const auto pricePlan=PlanLegacySubset(rows,price,priceStart);
    result.insert(result.end(),pricePlan.begin(),pricePlan.end());
    const int tailStart=price.empty()?priceStart:PlannedEnd(rows,pricePlan,priceStart);
    const auto tailPlan=PlanLegacySubset(rows,tail,tailStart);
    result.insert(result.end(),tailPlan.begin(),tailPlan.end());

    std::stable_sort(result.begin(),result.end(),[](const auto& a,const auto& b) {
        return a.line<b.line;
    });
    return result;
}

// A native divider is an empty, flagged drawable row, not disposable padding.
// Attach it to the next surviving source block, then follow that block through
// the classic reorder (in particular magic seals moving below enchantments).
// Reuse the already-owned row: its native line painter and resources survive.
inline PlannedRows RestoreDividers(const std::vector<RowSpec>& rows,PlannedRows plan) {
    struct Boundary { std::size_t source,anchor; int line; };
    std::vector<Boundary> boundaries;
    for(std::size_t i=0;i<rows.size();++i) {
        if(!rows[i].blank || !rows[i].divider)continue;
        for(std::size_t next=i+1;next<rows.size();++next) {
            if(rows[next].blank)continue;
            // Caption/title geometry already retains its native structural
            // rows. It must not acquire a second separator during this pass.
            if(IsMetadata(rows[next].section) || IsTail(rows[next].section))break;
            const auto anchor=std::find_if(plan.begin(),plan.end(),[&](const auto& p){return p.source==next;});
            if(anchor!=plan.end() && std::none_of(boundaries.begin(),boundaries.end(),[&](const auto& b){return b.line==anchor->line;}))
                boundaries.push_back({i,next,anchor->line});
            break;
        }
    }
    std::stable_sort(boundaries.begin(),boundaries.end(),[](const auto& a,const auto& b){return a.line<b.line;});
    for(const auto& boundary:boundaries) {
        auto anchor=std::find_if(plan.begin(),plan.end(),[&](const auto& p){return p.source==boundary.anchor;});
        if(anchor==plan.end() || anchor->line<=0)continue;
        int at=anchor->line;
        if(PlannedOccupiesLine(rows,plan,at-1)) {
            for(auto& p:plan)if(p.line>=at)++p.line;
        } else --at;
        plan.push_back({boundary.source,at,rows[boundary.source].align});
    }
    std::stable_sort(plan.begin(),plan.end(),[](const auto& a,const auto& b){return a.line<b.line;});
    return plan;
}

} // namespace tooltip90
