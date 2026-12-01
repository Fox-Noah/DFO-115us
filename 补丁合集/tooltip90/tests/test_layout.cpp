#include "../layout_rules.h"
#include <cstdlib>
#include <iostream>
#include <stdexcept>
#include <string>

using tooltip90::Plan;
using tooltip90::PlannedRow;
using tooltip90::RowSpec;
using tooltip90::Section;
using Rows = std::vector<RowSpec>;
using Planned = std::vector<PlannedRow>;

static void Check(bool condition, const char* message) {
    if (!condition) throw std::runtime_error(message);
}
static const PlannedRow& At(const Planned& plan, std::size_t source) {
    for (const auto& row : plan) if (row.source == source) return row;
    throw std::runtime_error("source row missing");
}
static void Position(const Planned& plan, std::size_t source, int line, unsigned align) {
    const auto& row = At(plan, source);
    Check(row.line == line, "unexpected line");
    Check(row.align == align, "unexpected alignment");
}
static void Preserved(const Rows& rows, const Planned& plan) {
    std::vector<unsigned> seen(rows.size());
    for (const auto& row : plan) {
        Check(row.source < rows.size(), "source out of range");
        Check(!rows[row.source].blank, "safe blank not removed");
        Check(++seen[row.source] == 1, "source emitted twice");
        Check(row.line >= 0, "negative line");
    }
    for (std::size_t i = 0; i < rows.size(); ++i)
        Check(seen[i] == (rows[i].blank ? 0u : 1u), "source preservation mismatch");
}

static void Empty() {
    Check(Plan({}).empty(), "empty input emitted content");
    Check(Plan({{Section::Other, 9, 1, true, 0}}).empty(), "blank input emitted content");
}
static void HeaderQualityRarity() {
    Rows rows{{Section::Header, 5, 1, false, 1}, {Section::Quality, 6, 2, false, 0},
              {Section::Rarity, 90, 1, false, 0}, {Section::Base, 100, 1, false, 2}};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 1); Position(plan, 1, 1, 0);
    Position(plan, 2, 1, 2); Position(plan, 3, 3, 0);
    Check(plan[0].source == 0 && plan[1].source == 1, "header order changed");
    Preserved(rows, plan);
}
static void RarityWithoutQuality() {
    Rows rows{{Section::Header, 20, 2, false, 0}, {Section::Rarity, 99, 3, false, 0},
              {Section::Level, 100, 1, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 1, 2, 2); Position(plan, 2, 5, 2);
    Preserved(rows, plan);
}
static void FirstQualityOnly() {
    Rows rows{{Section::Quality, 10, 1, false, 0}, {Section::Quality, 12, 1, false, 0},
              {Section::Rarity, 90, 5, false, 0}, {Section::Base, 100, 1, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 2, 0, 2); Position(plan, 3, 5, 0);
    Preserved(rows, plan);
}
static void CrossedColumnsAndJob() {
    Rows rows{{Section::Level, 11, 2, false, 0}, {Section::Base, 100, 2, false, 2},
              {Section::Type, 10, 1, false, 0}, {Section::Restriction, 11, 1, false, 0},
              {Section::Job, 30, 3, false, 0}, {Section::Mastery, 40, 1, false, 2}};
    const auto plan = Plan(rows);
    Position(plan, 1, 0, 0); Position(plan, 2, 0, 2);
    Position(plan, 0, 2, 2); Position(plan, 3, 1, 2);
    Position(plan, 4, 4, 0); Position(plan, 5, 9, 0);
    Preserved(rows, plan);
}
static void SharedNativeLinesAndSpans() {
    Rows rows{{Section::Base, 30, 4, false, 0}, {Section::Base, 30, 1, false, 2},
              {Section::Base, 34, 2, false, 0}, {Section::Type, 10, 1, false, 0},
              {Section::Level, 10, 2, false, 0}, {Section::Job, 90, 1, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 0); Position(plan, 1, 0, 0); Position(plan, 2, 4, 0);
    Position(plan, 3, 0, 2); Position(plan, 4, 2, 2); Position(plan, 5, 6, 0);
    Preserved(rows, plan);
}
static void BodyGroupsInOriginalOrder() {
    Rows rows{{Section::Enchantment, 100, 1, false, 1}, {Section::Effects, 200, 2, false, 0},
              {Section::Attributes, 300, 1, false, 2}, {Section::Flavor, 400, 3, false, 1}};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 1); Position(plan, 1, 2, 0);
    Position(plan, 2, 5, 2); Position(plan, 3, 7, 1);
    for (std::size_t i = 0; i < plan.size(); ++i) Check(plan[i].source == i, "body groups reordered");
    Preserved(rows, plan);
}
static void ModernRightOrderCounterexample() {
    Rows rows{{Section::Level, 10, 1, false, 0}, {Section::Restriction, 12, 1, false, 0},
              {Section::Type, 50, 2, false, 0}, {Section::Type, 50, 1, false, 0},
              {Section::Restriction, 12, 2, false, 0}, {Section::Level, 11, 2, false, 0},
              {Section::Footer, 60, 1, false, 0}, {Section::Footer, 60, 3, false, 2}};
    const auto plan = Plan(rows);
    Position(plan, 2, 0, 2); Position(plan, 3, 0, 2);
    Position(plan, 1, 2, 2); Position(plan, 4, 2, 2);
    Position(plan, 0, 4, 2); Position(plan, 5, 5, 2);
    Position(plan, 6, 8, 0); Position(plan, 7, 8, 2);
    Check(plan[0].source == 2 && plan[1].source == 3 && plan[2].source == 1 &&
          plan[3].source == 4 && plan[4].source == 0 && plan[5].source == 5,
          "modern right-column order survived");
    Preserved(rows, plan);
}
static void NativeMetadataGaps() {
    Rows withoutRestriction{{Section::Type, 10, 2, false, 0},
                            {Section::Level, 20, 1, false, 0}};
    const auto noRestrictionPlan=Plan(withoutRestriction);
    Position(noRestrictionPlan,0,0,2);Position(noRestrictionPlan,1,3,2);
    Preserved(withoutRestriction,noRestrictionPlan);

    Rows withRestriction{{Section::Type, 10, 2, false, 0},
                         {Section::Restriction, 20, 1, false, 0},
                         {Section::Level, 30, 1, false, 0}};
    const auto restrictionPlan=Plan(withRestriction);
    Position(restrictionPlan,0,0,2);Position(restrictionPlan,1,2,2);
    Position(restrictionPlan,2,3,2);
    Preserved(withRestriction,restrictionPlan);
}
static void OrdinaryAttributesLeadingGap() {
    Rows noMastery{{Section::Job,10,1,false,0},{Section::Attributes,20,1,false,0}};
    const auto noMasteryPlan=Plan(noMastery);
    Position(noMasteryPlan,0,0,0);Position(noMasteryPlan,1,3,0);
    Preserved(noMastery,noMasteryPlan);

    Rows withMastery{{Section::Job,10,1,false,0},{Section::Mastery,11,1,false,0},
                     {Section::Attributes,20,1,false,0}};
    const auto masteryPlan=Plan(withMastery);
    Position(masteryPlan,0,0,0);Position(masteryPlan,1,3,0);Position(masteryPlan,2,5,0);
    Preserved(withMastery,masteryPlan);
}
static void RepeatedSemanticGroups() {
    Rows rows{{Section::Attributes, 20, 2, false, 0}, {Section::Effects, 30, 1, false, 0},
              {Section::Attributes, 40, 1, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 0); Position(plan, 1, 3, 0); Position(plan, 2, 5, 0);
    Preserved(rows, plan);
}
static void EmptyGroupsAndAttachedBlank() {
    Rows rows{{Section::Attributes, 10, 1, true, 0}, {Section::Effects, 20, 1, false, 0},
              {Section::Enchantment, 30, 1, true, 0}, {Section::Flavor, 40, 2, false, 1}};
    const auto plan = Plan(rows);
    Check(plan.size() == 2, "empty group left a row");
    Position(plan, 1, 0, 0); Position(plan, 3, 2, 1);
    // An empty-text attachment has blank=false and must remain a source row.
    Rows attached{{Section::Other, 10, 2, false, 1}};
    Preserved(attached, Plan(attached));
    Preserved(rows, plan);
}
static void UnknownBeforeFooterStableNativeOrder() {
    Rows rows{{Section::Other, 30, 1, false, 1}, {Section::Footer, 40, 1, false, 0},
              {Section::Other, 10, 2, false, 2}, {Section::Effects, 90, 1, false, 0},
              {Section::Other, 10, 1, false, 0}};
    const auto plan = Plan(rows);
    Check(plan[0].source == 3 && plan[1].source == 2 && plan[2].source == 4 &&
          plan[3].source == 0 && plan[4].source == 1, "unknown placement/order changed");
    Position(plan, 2, 2, 2); Position(plan, 4, 2, 0); Position(plan, 0, 4, 1);
    Position(plan, 1, 6, 0);
    Preserved(rows, plan);
}
static void FooterWeightDurabilityPrice() {
    Rows rows{{Section::Price, 99, 1, false, 0}, {Section::Durability, 50, 1, false, 0},
              {Section::Footer, 40, 2, false, 1}, {Section::Weight, 60, 1, false, 2},
              {Section::Effects, 10, 2, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 4, 0, 0); Position(plan, 2, 3, 1);
    Position(plan, 3, 6, 0); Position(plan, 1, 6, 2); Position(plan, 0, 7, 2);
    Preserved(rows, plan);
}
static void MissingTailFields() {
    Rows rows{{Section::Price, 100, 1, false, 0}};
    Position(Plan(rows), 0, 0, 2);
    rows = {{Section::Durability, 100, 3, false, 0}, {Section::Price, 200, 1, false, 0}};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 2); Position(plan, 1, 3, 2);
    Preserved(rows, plan);
}
static void HeaderReservedTailAndAuctionAfterPrice() {
    Rows rows{{Section::Tail,120,2,false,0}, {Section::Header,5,1,false,1},
              {Section::Price,110,1,false,0}, {Section::Type,100,1,false,0},
              {Section::Tail,120,1,false,2}, {Section::Tail,121,1,false,0}};
    const auto plan=Plan(rows,8);
    Position(plan,1,0,1);Position(plan,3,3,2);Position(plan,2,5,2);
    Position(plan,0,6,0);Position(plan,4,6,2);Position(plan,5,7,0);
    Check(plan[plan.size()-3].source==0&&plan[plan.size()-2].source==4&&plan.back().source==5,
          "auction native tail was moved into footer or before normal price");
    Preserved(rows,plan);
    Rows noHeader{{Section::Type,10,1,false,0}};
    Position(Plan(noHeader,100),0,0,2);
}
static void LongTextRelativeSpanAndComparisonIdentity() {
    Rows rows{{Section::Effects, 100, 5, false, 0}, {Section::Effects, 100, 1, false, 2},
              {Section::Effects, 105, 3, false, 0}, {Section::Flavor, 200, 2, false, 1}};
    const Rows before = rows;
    const std::vector<unsigned> comparisonIDs{40001, 40009, 40015, 40050};
    const auto plan = Plan(rows);
    Position(plan, 0, 0, 0); Position(plan, 1, 0, 2);
    Position(plan, 2, 5, 0); Position(plan, 3, 9, 1);
    std::vector<unsigned> plannedComparisonIDs;
    for (const auto& planned : plan) {
        plannedComparisonIDs.push_back(comparisonIDs.at(planned.source));
        Check(rows[planned.source].nativeLine == before[planned.source].nativeLine, "input line mutated");
        Check(rows[planned.source].span == before[planned.source].span, "input span mutated");
    }
    Check(plannedComparisonIDs == comparisonIDs, "comparison fragments were reordered or renumbered");
    Preserved(rows, plan);
}
static void HeaderNoticeRetainsNativeOrderAndCenter() {
    Rows rows{{Section::Header,5,1,false,0},{Section::HeaderNotice,6,2,false,1},
              {Section::HeaderNotice,6,1,false,2},{Section::Quality,8,1,false,0},
              {Section::Rarity,9,1,false,2},{Section::Type,100,1,false,0}};
    const auto plan=Plan(rows,10);
    Position(plan,0,0,0);Position(plan,1,1,1);Position(plan,2,1,2);Position(plan,3,3,0);
    Position(plan,4,3,2);Position(plan,5,5,2);
    Check(plan[0].source==0&&plan[1].source==1&&plan[2].source==2&&plan[3].source==3,
          "native header/notice/quality producer order must remain intact");
    Preserved(rows,plan);
    Rows noticeOnly{{Section::HeaderNotice,20,2,false,1},{Section::Type,80,1,false,0}};
    const auto only=Plan(noticeOnly);Position(only,0,0,1);Position(only,1,2,2);Preserved(noticeOnly,only);
}

static void ExtractedBaseClosesNativeHoles() {
    Rows rows{{Section::Base,10,1,false,0},{Section::Base,11,1,false,0},
              {Section::Effects,12,8,false,0},{Section::Base,20,1,false,0}};
    const auto plan=Plan(rows);
    Position(plan,0,0,0);Position(plan,1,1,0);Position(plan,3,2,0);
    Position(plan,2,4,0);
    Preserved(rows,plan);
}
static void OverlappingWrappedClustersStayIntact() {
    // Unsorted source order, same-line comparison, and a transitive overlap:
    // [10,14), [12,16), [15,17). Only the gap before line 30 is removed.
    Rows rows{{Section::Base,15,2,false,0},{Section::Base,10,4,false,0},
              {Section::Base,10,1,false,2},{Section::Base,12,4,false,0},
              {Section::Base,30,3,false,0},{Section::Base,31,1,false,2},
              {Section::Job,60,2,false,0}};
    const auto plan=Plan(rows);
    Position(plan,0,5,0);Position(plan,1,0,0);Position(plan,2,0,0);
    Position(plan,3,2,0);Position(plan,4,7,0);Position(plan,5,8,0);
    Position(plan,6,10,0);
    for(std::size_t i=0;i<6;++i)Check(plan[i].source==i,"cluster planning changed source order");
    Preserved(rows,plan);
}
static void HeaderNativeGapsAndReserveSurviveCompaction() {
    Rows rows{{Section::Header,5,1,false,1},{Section::Header,6,1,true,0},
              {Section::Quality,10,1,false,0},{Section::Rarity,12,1,false,2},
              {Section::Base,50,1,false,0},{Section::Base,90,1,false,0}};
    const auto plan=Plan(rows,13);
    Position(plan,0,0,1);Position(plan,2,5,0);Position(plan,3,5,2);
    Position(plan,4,8,0);Position(plan,5,9,0);
    Preserved(rows,plan);
}
static void RepeatedBodyGroupsCompactIndependently() {
    Rows rows{{Section::Attributes,10,2,false,0},{Section::Attributes,40,1,false,2},
              {Section::Effects,41,1,false,0},{Section::Attributes,50,1,false,0},
              {Section::Attributes,80,2,false,0}};
    const auto plan=Plan(rows);
    Position(plan,0,0,0);Position(plan,1,2,2);Position(plan,2,4,0);
    Position(plan,3,6,0);Position(plan,4,7,0);
    for(std::size_t i=0;i<plan.size();++i)Check(plan[i].source==i,"repeated body groups were merged");
    Preserved(rows,plan);
}
static void ProducerParagraphKeepsCrossRoleAuthoredGap() {
    // A single native producer can emit effect and enchantment rows around an
    // authored blank. The wrapper tags them with one producer paragraph.
    Rows rows{{Section::Effects,100,1,false,0,7},
              {Section::Enchantment,102,1,false,1,7},
              {Section::Effects,103,2,false,2,7}};
    const auto plan=Plan(rows);
    Position(plan,0,0,0);Position(plan,1,2,1);Position(plan,2,3,2);
    Preserved(rows,plan);
}
static void SameRoleFromSeparateProducersKeepsParagraphBoundary() {
    // Two Effects callbacks stay distinct even though their semantic role is
    // the same; the second producer begins after its native blank separator.
    Rows rows{{Section::Effects,10,1,false,0,11},
              {Section::Effects,14,1,false,0,12},
              {Section::Effects,15,2,false,2,12}};
    const auto plan=Plan(rows);
    Position(plan,0,0,0);Position(plan,1,2,0);Position(plan,2,3,2);
    Preserved(rows,plan);
}

int main() {
    const std::vector<void(*)()> tests{Empty, HeaderQualityRarity, RarityWithoutQuality,
        FirstQualityOnly, CrossedColumnsAndJob, SharedNativeLinesAndSpans,
        BodyGroupsInOriginalOrder, ModernRightOrderCounterexample,NativeMetadataGaps,
        OrdinaryAttributesLeadingGap,
        RepeatedSemanticGroups, EmptyGroupsAndAttachedBlank,
        UnknownBeforeFooterStableNativeOrder, FooterWeightDurabilityPrice,
        MissingTailFields, HeaderReservedTailAndAuctionAfterPrice,
        LongTextRelativeSpanAndComparisonIdentity,HeaderNoticeRetainsNativeOrderAndCenter,
        ExtractedBaseClosesNativeHoles,OverlappingWrappedClustersStayIntact,
        HeaderNativeGapsAndReserveSurviveCompaction,RepeatedBodyGroupsCompactIndependently,
        ProducerParagraphKeepsCrossRoleAuthoredGap,SameRoleFromSeparateProducersKeepsParagraphBoundary};
    try {
        for (auto test : tests) test();
    } catch (const std::exception& error) {
        std::cerr << "FAIL layout: " << error.what() << '\n';
        return EXIT_FAILURE;
    }
    std::cout << "PASS layout: " << tests.size() << " cases; source identity, columns, spans, groups and tail\n";
    return EXIT_SUCCESS;
}
