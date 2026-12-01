#pragma once
#include <algorithm>
#include <cstddef>
#include <vector>
#include "stage_types.h"

namespace tooltip90 {

enum class Section {
    Header, Quality, Rarity, Type, Restriction, Level, Job, Mastery, Base,
    Attributes, Enchantment, Effects, Flavor, Footer, Weight, Durability,
    Price, Other, Tail, HeaderNotice, Requirement, Description, Menu, NativePanel, MagicSeal
};

struct RowSpec {
    Section section;
    int nativeLine;
    int span;
    bool blank;
    unsigned align;
    unsigned paragraph{};
    Stage actualStage{Stage::Native};
    unsigned eventID{};
    bool divider{}; // native empty row with the actual separator flag
};

struct PlannedRow {
    std::size_t source;
    int line;
    unsigned align;
};
// Cursor positions include real no-output advances; a row vector alone cannot
// recover the metadata tail or the saved Job anchor used by CAB0's body.
struct MetadataCursor {
    int jobEnd{};
    int end{};
};

// Only source indices, line positions and alignment are planned. The caller
// retains text, comparison IDs and attachments. blank means the caller has
// established that this native separator carries no content or attachment.
inline std::vector<PlannedRow> Plan(const std::vector<RowSpec>& rows,int nativeHeaderEnd=-1,
                                  MetadataCursor* metadataCursor=nullptr) {
    constexpr unsigned Left = 0;
    constexpr unsigned Right = 2;
    std::vector<PlannedRow> result;
    using Sources = std::vector<std::size_t>;
    const auto select = [&](auto predicate) {
        Sources indices;
        for (std::size_t i = 0; i < rows.size(); ++i)
            if (!rows[i].blank && predicate(rows[i].section)) indices.push_back(i);
        return indices;
    };
    const auto section = [&](Section wanted) {
        return select([&](Section value) { return value == wanted; });
    };
    // Preserve overlapping line/span clusters, but close holes left when other
    // roles were extracted. The title/icon group alone keeps native spacing.
    const auto append = [&](const Sources& indices, int start, int forcedAlign = -1,
                            bool nativeSpacing = false) {
        int end = start;
        if (indices.empty()) return end;
        Sources ordered = indices;
        std::stable_sort(ordered.begin(), ordered.end(), [&](auto a, auto b) {
            return rows[a].nativeLine < rows[b].nativeLine;
        });
        const int origin = rows[ordered.front()].nativeLine;
        std::vector<int> positions(rows.size());
        int clusterOrigin = origin;
        int clusterEnd = origin;
        int clusterStart = start;
        for (auto i : ordered) {
            const auto& row = rows[i];
            if (!nativeSpacing && row.nativeLine > clusterEnd) {
                clusterStart += clusterEnd - clusterOrigin;
                clusterOrigin = row.nativeLine;
            }
            positions[i] = nativeSpacing ? start + row.nativeLine - origin
                                        : clusterStart + row.nativeLine - clusterOrigin;
            clusterEnd = std::max(clusterEnd, row.nativeLine + std::max(1, row.span));
        }
        for (auto i : indices) {
            const int line = positions[i];
            result.push_back({i, line, forcedAlign < 0 ? rows[i].align : static_cast<unsigned>(forcedAlign)});
            end = std::max(end, line + std::max(1, rows[i].span));
        }
        return end;
    };

    const auto header = select([](Section value) {
        return value == Section::Header || value == Section::HeaderNotice || value == Section::Quality;
    });
    int end = append(header, 0, -1, true);
    if(nativeHeaderEnd>=0 && !header.empty()) {
        int origin=rows[header.front()].nativeLine;
        for(auto i:header)origin=std::min(origin,rows[i].nativeLine);
        end=std::max(end,nativeHeaderEnd-origin);
    }
    int rarityStart = end;
    for (const auto& planned : result) {
        if (rows[planned.source].section == Section::Quality) {
            rarityStart = planned.line;
            break;
        }
    }
    end = std::max(end, append(section(Section::Rarity), rarityStart, Right));

    const int basicStart = end;
    const int baseEnd = append(section(Section::Base), basicStart, Left);
    int rightEnd = basicStart;
    // Modern producers emit these roles in a different order. Keep each
    // role's native fragments together, then stack the 90CN column order.
    for (auto role : {Section::Type, Section::Restriction})
        rightEnd = append(section(role), rightEnd, Right);
    // CAB0 advances past EB540's last restriction row, which does not advance
    // itself. If that producer emits nothing, the advance is a real blank.
    if(!section(Section::Type).empty() && section(Section::Restriction).empty())++rightEnd;
    rightEnd=append(section(Section::Level),rightEnd,Right);
    end = std::max(baseEnd, rightEnd);
    // 90's 3101E40 measures with the caller descriptor but emits through
    // the left descriptor. Eligibility sentences occupy the full body width.
    end = append(section(Section::Job), end, Left);
    if(metadataCursor)metadataCursor->jobEnd=end;
    const auto mastery=section(Section::Mastery);
    // CAB0 first emits its Job trailing blank; valid F3750 then advances once
    // more before emitting the mastery requirement.
    if(!mastery.empty())end = append(mastery, end + 2, Left);
    if(metadataCursor)metadataCursor->end=end;

    const auto body = select([](Section value) {
        return value == Section::Attributes || value == Section::Enchantment ||
               value == Section::Effects || value == Section::Flavor || value == Section::NativePanel || value == Section::MagicSeal;
    });
    for (std::size_t first = 0; first < body.size();) {
        auto last = first + 1;
        const auto paragraph=rows[body[first]].paragraph;
        while (last < body.size() && (paragraph
            ? rows[body[last]].paragraph==paragraph
            : !rows[body[last]].paragraph && rows[body[last]].section==rows[body[first]].section)) ++last;
        Sources group(body.begin() + first, body.begin() + last);
        // Real producer paragraphs can contain several semantic roles and
        // deliberate blank lines. Keep their native relative positions;
        // metadata extraction must not compact authored paragraph spacing.
        const int leading=result.empty()?0:
            (first==0 && mastery.empty() && rows[body[first]].section==Section::Attributes?2:1);
        // With no mastery, CAB0's Job blank and group1's own advance both
        // precede ordinary attributes. Other producers keep their own gap.
        end = append(group, end + leading, -1, paragraph!=0);
        first = last;
    }

    auto unknown = section(Section::Other);
    std::stable_sort(unknown.begin(), unknown.end(), [&](auto a, auto b) {
        return rows[a].nativeLine < rows[b].nativeLine;
    });
    if (!unknown.empty()) end = append(unknown, end + (result.empty() ? 0 : 1));
    const auto footer = section(Section::Footer);
    if (!footer.empty()) end = append(footer, end + (result.empty() ? 0 : 1));

    // 312CAB0 emits a native blank after interaction hints before weight.
    const int weightStart = end + (footer.empty() ? 0 : 1);
    const int weightEnd = append(section(Section::Weight), weightStart, Left);
    const int durabilityEnd = append(section(Section::Durability), weightStart, Right);
    end = std::max(weightEnd, durabilityEnd);
    end=append(section(Section::Price), end, Right);
    const auto tail=section(Section::Tail);
    if(!tail.empty())append(tail,end);
    return result;
}

} // namespace tooltip90
