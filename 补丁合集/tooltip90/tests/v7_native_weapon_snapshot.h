#pragma once
// Exact planner inputs from 日志/装备说明.jsonl, PID23972, 2026-10-11T02:21:33Z.
// Original failure: event40 CBD30 cursor29->29 owns source29 at28.
// Text, hashes, pointers to rows and rendering fields are intentionally omitted.
// v7 did not log phase/group/enclosing producer; retain their unknown defaults.
#include "../stage_layout.h"
namespace v7_native_weapon_snapshot {
inline std::vector<tooltip90::StageEvent> Events() { return {
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,0,0,false}, // event1
    {static_cast<tooltip90::Stage>(0),0,3,0x0000000000000000ULL,0x030cb3f0,0,2,true}, // event2
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,2,3,false}, // event3
    {static_cast<tooltip90::Stage>(0),3,3,0x0000000000000000ULL,0x0685f750,3,3,true}, // event4
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,3,3,false}, // event5
    {static_cast<tooltip90::Stage>(0),3,4,0x0000000000000000ULL,0x030ad7e0,3,5,true}, // event6
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,5,5,false}, // event7
    {static_cast<tooltip90::Stage>(0),4,4,0x0000000000000000ULL,0x030ae590,5,6,true}, // event8
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false}, // event9
    {static_cast<tooltip90::Stage>(0),4,4,0x0000000000000000ULL,0x030adff0,6,6,true}, // event10
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false}, // event11
    {static_cast<tooltip90::Stage>(0),4,4,0x0000000000000000ULL,0x06863640,6,6,true}, // event12
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false}, // event13
    {static_cast<tooltip90::Stage>(0),5,5,0x0000000000000000ULL,0x0686ae00,6,6,true}, // event14
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false}, // event15
    {static_cast<tooltip90::Stage>(0),5,9,0x0000000000000000ULL,0x030c1280,6,10,true}, // event16
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,10,10,false}, // event17
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x0684e150,10,10,true}, // event18
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,10,10,false}, // event19
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030b2f00,10,11,true}, // event20
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,11,11,false}, // event21
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030abb00,11,12,true}, // event22
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false}, // event23
    {static_cast<tooltip90::Stage>(7),10,10,0x0000000000000000ULL,0x06881240,12,12,true}, // event24
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,13,false}, // event25
    {static_cast<tooltip90::Stage>(0),11,11,0x0000000000000000ULL,0x030cb2a0,13,13,true}, // event26
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,13,13,false}, // event27
    {static_cast<tooltip90::Stage>(0),11,11,0x0000000000000000ULL,0x030cb570,13,13,true}, // event28
    {static_cast<tooltip90::Stage>(1),11,15,0x0000000176066978ULL,0x030b3370,13,17,true}, // event29
    {static_cast<tooltip90::Stage>(0),15,15,0x0000000000000000ULL,0x030cb570,17,17,true}, // event30
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,17,18,false}, // event31
    {static_cast<tooltip90::Stage>(0),16,16,0x0000000000000000ULL,0x030cbba0,18,18,true}, // event32
    {static_cast<tooltip90::Stage>(0),16,16,0x0000000000000000ULL,0x06867c20,18,18,true}, // event33
    {static_cast<tooltip90::Stage>(0),16,16,0x0000000000000000ULL,0x030cbba0,18,18,true}, // event34
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,18,18,false}, // event35
    {static_cast<tooltip90::Stage>(0),16,16,0x0000000000000000ULL,0x030cbd30,18,18,true}, // event36
    {static_cast<tooltip90::Stage>(3),16,21,0x0000000000000000ULL,0x030c2d80,18,23,true}, // event37
    {static_cast<tooltip90::Stage>(0),21,21,0x0000000000000000ULL,0x030cbd30,23,23,true}, // event38
    {static_cast<tooltip90::Stage>(4),21,29,0x0000000176066978ULL,0x030b3370,23,29,true}, // event39
    {static_cast<tooltip90::Stage>(0),29,29,0x0000000000000000ULL,0x030cbd30,29,30,true}, // event40
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,30,31,false}, // event41
    {static_cast<tooltip90::Stage>(0),30,30,0x0000000000000000ULL,0x030cc260,31,32,true}, // event42
    {static_cast<tooltip90::Stage>(5),30,31,0x00000001B755D0C0ULL,0x030b3370,32,33,true}, // event43
    {static_cast<tooltip90::Stage>(0),31,32,0x0000000000000000ULL,0x030cc260,33,34,true}, // event44
    {static_cast<tooltip90::Stage>(5),32,34,0x0000000000000000ULL,0x030af130,34,36,true}, // event45
    {static_cast<tooltip90::Stage>(0),34,35,0x0000000000000000ULL,0x030cc260,36,37,true}, // event46
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,37,37,false}, // event47
    {static_cast<tooltip90::Stage>(0),35,35,0x0000000000000000ULL,0x030cc3d0,37,37,true}, // event48
    {static_cast<tooltip90::Stage>(6),35,35,0x0000000000000000ULL,0x030aee50,37,37,true}, // event49
    {static_cast<tooltip90::Stage>(0),35,35,0x0000000000000000ULL,0x030cc3d0,37,37,true}, // event50
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,37,37,false}, // event51
    {static_cast<tooltip90::Stage>(0),35,35,0x0000000000000000ULL,0x030cc430,37,37,true}, // event52
    {static_cast<tooltip90::Stage>(0),35,35,0x0000000000000000ULL,0x06866e60,37,37,true}, // event53
    {static_cast<tooltip90::Stage>(0),35,35,0x0000000000000000ULL,0x030cc430,37,37,true}, // event54
    {static_cast<tooltip90::Stage>(0),35,39,0x0000000000000000ULL,0x030c7a90,37,40,true}, // event55
    {static_cast<tooltip90::Stage>(0),39,39,0x0000000000000000ULL,0x030cc430,40,40,true}, // event56
    {static_cast<tooltip90::Stage>(0),39,39,0x0000000000000000ULL,0x030c3ad0,40,40,true}, // event57
    {static_cast<tooltip90::Stage>(0),39,39,0x0000000000000000ULL,0x030cc430,40,40,true}, // event58
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,40,40,false}, // event59
    {static_cast<tooltip90::Stage>(0),40,40,0x0000000000000000ULL,0x030cb250,40,40,true}, // event60
    {static_cast<tooltip90::Stage>(0),40,40,0x0000000000000000ULL,0x06866fc0,40,40,true}, // event61
    {static_cast<tooltip90::Stage>(0),40,40,0x0000000000000000ULL,0x030cb250,40,40,true}, // event62
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,40,40,false}, // event63
    {static_cast<tooltip90::Stage>(0),40,40,0x0000000000000000ULL,0x030cb270,40,40,true}, // event64
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,40,40,false}, // event65
    {static_cast<tooltip90::Stage>(0),40,40,0x0000000000000000ULL,0x0684a760,40,40,true}, // event66
    {static_cast<tooltip90::Stage>(0),0,39,0x0000000000000000ULL,0x030cc4d0,40,40,false}, // event67
}; }
inline std::vector<tooltip90::RowSpec> Rows() {
    const auto events=Events();return {
    {static_cast<tooltip90::Section>(0),0,1,false,0,0,events[1].stage,2}, // source0
    {static_cast<tooltip90::Section>(0),1,1,false,0,0,events[1].stage,2}, // source1
    {static_cast<tooltip90::Section>(0),2,1,false,0,0,events[2].stage,3}, // source2
    {static_cast<tooltip90::Section>(1),3,1,false,0,0,events[5].stage,6}, // source3
    {static_cast<tooltip90::Section>(2),3,1,false,2,0,events[5].stage,6}, // source4
    {static_cast<tooltip90::Section>(14),4,1,false,0,0,events[7].stage,8}, // source5
    {static_cast<tooltip90::Section>(3),5,1,false,2,0,events[15].stage,16}, // source6
    {static_cast<tooltip90::Section>(3),6,1,false,2,0,events[15].stage,16}, // source7
    {static_cast<tooltip90::Section>(6),7,1,false,2,0,events[15].stage,16}, // source8
    {static_cast<tooltip90::Section>(6),8,1,false,2,0,events[15].stage,16}, // source9
    {static_cast<tooltip90::Section>(15),9,1,false,0,0,events[19].stage,20}, // source10
    {static_cast<tooltip90::Section>(16),9,1,false,2,0,events[21].stage,22}, // source11
    {static_cast<tooltip90::Section>(17),10,1,true,0,0,events[24].stage,25}, // source12
    {static_cast<tooltip90::Section>(8),11,1,false,0,0,events[28].stage,29}, // source13
    {static_cast<tooltip90::Section>(8),12,1,false,0,0,events[28].stage,29}, // source14
    {static_cast<tooltip90::Section>(8),13,1,false,0,0,events[28].stage,29}, // source15
    {static_cast<tooltip90::Section>(9),14,1,false,0,0,events[28].stage,29}, // source16
    {static_cast<tooltip90::Section>(17),15,1,true,0,0,events[30].stage,31}, // source17
    {static_cast<tooltip90::Section>(11),16,1,false,0,0,events[36].stage,37}, // source18
    {static_cast<tooltip90::Section>(11),17,1,false,0,0,events[36].stage,37}, // source19
    {static_cast<tooltip90::Section>(11),18,1,false,0,0,events[36].stage,37}, // source20
    {static_cast<tooltip90::Section>(11),19,1,false,0,0,events[36].stage,37}, // source21
    {static_cast<tooltip90::Section>(11),20,1,false,0,0,events[36].stage,37}, // source22
    {static_cast<tooltip90::Section>(9),21,1,false,0,0,events[38].stage,39}, // source23
    {static_cast<tooltip90::Section>(9),22,1,false,0,0,events[38].stage,39}, // source24
    {static_cast<tooltip90::Section>(9),23,1,false,0,0,events[38].stage,39}, // source25
    {static_cast<tooltip90::Section>(9),24,1,false,0,0,events[38].stage,39}, // source26
    {static_cast<tooltip90::Section>(9),26,1,false,0,0,events[38].stage,39}, // source27
    {static_cast<tooltip90::Section>(9),27,1,false,0,0,events[38].stage,39}, // source28
    {static_cast<tooltip90::Section>(11),28,1,false,0,0,events[39].stage,40}, // source29
    {static_cast<tooltip90::Section>(17),29,1,true,0,0,events[40].stage,41}, // source30
    {static_cast<tooltip90::Section>(11),30,1,true,0,0,events[41].stage,42}, // source31
    {static_cast<tooltip90::Section>(11),30,1,false,0,0,events[42].stage,43}, // source32
    {static_cast<tooltip90::Section>(11),31,1,true,0,0,events[43].stage,44}, // source33
    {static_cast<tooltip90::Section>(10),32,1,false,0,0,events[44].stage,45}, // source34
    {static_cast<tooltip90::Section>(10),33,1,false,0,0,events[44].stage,45}, // source35
    {static_cast<tooltip90::Section>(11),34,1,true,0,0,events[45].stage,46}, // source36
    {static_cast<tooltip90::Section>(13),36,1,false,1,0,events[54].stage,55}, // source37
    {static_cast<tooltip90::Section>(13),37,1,false,1,0,events[54].stage,55}, // source38
    {static_cast<tooltip90::Section>(13),38,1,false,1,0,events[54].stage,55}, // source39
}; }
} // namespace v7_native_weapon_snapshot
