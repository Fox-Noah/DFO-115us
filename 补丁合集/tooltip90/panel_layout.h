#pragma once
#include "layout_rules.h"
#include <cstdlib>
#include <limits>
#include <stdexcept>

namespace tooltip90 {
struct PanelInterval { int first{},last{}; };

// Native range records use inclusive logical-line endpoints. Preserve their
// authored empty margins as well as multi-line rows when ordinary metadata is
// moved into the 90CN columns. A range is not a row index or a pixel rectangle.
inline PanelInterval TranslatePanel(const PanelInterval& native,
                                    const std::vector<RowSpec>& rows,
                                    const std::vector<PlannedRow>& plan) {
    if(native.first<0 || native.last<native.first)
        throw std::invalid_argument("invalid native panel interval");
    int nativeFirst=std::numeric_limits<int>::max(),nativeLast=-1;
    int mappedFirst=std::numeric_limits<int>::max(),mappedLast=-1;
    for(const auto& p:plan) {
        const auto& row=rows.at(p.source);
        const int end=row.nativeLine+std::max(1,row.span)-1;
        const int begin=std::max(native.first,row.nativeLine);
        const int finish=std::min(native.last,end);
        if(begin>finish)continue;
        nativeFirst=std::min(nativeFirst,begin);nativeLast=std::max(nativeLast,finish);
        mappedFirst=std::min(mappedFirst,p.line+begin-row.nativeLine);
        mappedLast=std::max(mappedLast,p.line+finish-row.nativeLine);
    }
    if(nativeLast<0) {
        // Some native point markers target an intentional empty line. Carry
        // that point relative to its nearest surviving row instead of leaving
        // the old coordinate behind after metadata compression.
        const PlannedRow* nearest=nullptr;
        int distance=std::numeric_limits<int>::max();
        for(const auto& p:plan) {
            const auto& row=rows.at(p.source);
            const int d=std::abs(row.nativeLine-native.first);
            if(d<distance){distance=d;nearest=&p;}
        }
        if(!nearest)return native;
        const int delta=nearest->line-rows.at(nearest->source).nativeLine;
        mappedFirst=native.first+delta;mappedLast=native.last+delta;
    } else {
        mappedFirst-=nativeFirst-native.first;
        mappedLast+=native.last-nativeLast;
    }
    if(mappedFirst<0 || mappedLast<mappedFirst || mappedLast>65535)
        throw std::invalid_argument("panel interval cannot follow composed rows");
    return {mappedFirst,mappedLast};
}
}
