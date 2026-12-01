#pragma once
// Exact PID25632 v8 failed planner inputs from tooltip-v9/v8比较失败捕获.json.
// Keep the original Other caption and non-owning outer capture, including its failure.
// Only logged planner fields are retained; no text or inferred classification.
#include "../stage_layout.h"
namespace v8_comparison_snapshot {
namespace weapon {
// Captured 2026-10-11T03:26:26Z; all 42 source rows have exactly one exclusive event owner.
inline constexpr int FinalCursor=41;
inline constexpr std::size_t NativeRowCount=42, NonblankRowCount=35;
inline std::vector<tooltip90::StageEvent> Events() { return {
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,0,2,false,-1,1,0x00000000}, // event1
    {static_cast<tooltip90::Stage>(0),2,5,0x0000000000000000ULL,0x030cb3f0,2,4,true,-1,2,0x030cc4d0}, // event2
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,4,5,false,-1,1,0x00000000}, // event3
    {static_cast<tooltip90::Stage>(0),5,5,0x0000000000000000ULL,0x0685f750,5,5,true,-1,3,0x030cc4d0}, // event4
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,5,5,false,-1,1,0x00000000}, // event5
    {static_cast<tooltip90::Stage>(0),5,6,0x0000000000000000ULL,0x030ad7e0,5,7,true,-1,4,0x030cc4d0}, // event6
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,7,7,false,-1,1,0x00000000}, // event7
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x030ae590,7,8,true,-1,5,0x030cc4d0}, // event8
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event9
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x030adff0,8,8,true,-1,6,0x030cc4d0}, // event10
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event11
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x06863640,8,8,true,-1,7,0x030cc4d0}, // event12
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event13
    {static_cast<tooltip90::Stage>(0),7,7,0x0000000000000000ULL,0x0686ae00,8,8,true,-1,8,0x030cc4d0}, // event14
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event15
    {static_cast<tooltip90::Stage>(0),7,11,0x0000000000000000ULL,0x030c1280,8,12,true,-1,9,0x030cc4d0}, // event16
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event17
    {static_cast<tooltip90::Stage>(0),11,11,0x0000000000000000ULL,0x0684e150,12,12,true,-1,10,0x030cc4d0}, // event18
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event19
    {static_cast<tooltip90::Stage>(0),11,11,0x0000000000000000ULL,0x030b2f00,12,13,true,-1,11,0x030cc4d0}, // event20
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,13,13,false,-1,1,0x00000000}, // event21
    {static_cast<tooltip90::Stage>(0),11,11,0x0000000000000000ULL,0x030abb00,13,14,true,-1,12,0x030cc4d0}, // event22
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,14,14,false,-1,1,0x00000000}, // event23
    {static_cast<tooltip90::Stage>(7),12,12,0x0000000000000000ULL,0x06881240,14,14,true,-1,13,0x030cc4d0}, // event24
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,14,15,false,-1,1,0x00000000}, // event25
    {static_cast<tooltip90::Stage>(0),13,13,0x0000000000000000ULL,0x030cb2a0,15,15,true,-1,14,0x030cc4d0}, // event26
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,15,15,false,-1,1,0x00000000}, // event27
    {static_cast<tooltip90::Stage>(0),13,13,0x0000000000000000ULL,0x030cb570,15,15,true,-1,15,0x030cc4d0}, // event28
    {static_cast<tooltip90::Stage>(1),13,17,0x000000017080C9B8ULL,0x030b3370,15,19,true,1,16,0x030cb570}, // event29
    {static_cast<tooltip90::Stage>(0),17,17,0x0000000000000000ULL,0x030cb570,19,19,true,-1,15,0x030cc4d0}, // event30
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,19,20,false,-1,1,0x00000000}, // event31
    {static_cast<tooltip90::Stage>(0),18,18,0x0000000000000000ULL,0x030cbba0,20,20,true,-1,17,0x030cc4d0}, // event32
    {static_cast<tooltip90::Stage>(0),18,18,0x0000000000000000ULL,0x06867c20,20,20,true,-1,18,0x030cbba0}, // event33
    {static_cast<tooltip90::Stage>(0),18,18,0x0000000000000000ULL,0x030cbba0,20,20,true,-1,17,0x030cc4d0}, // event34
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,20,20,false,-1,1,0x00000000}, // event35
    {static_cast<tooltip90::Stage>(0),18,18,0x0000000000000000ULL,0x030cbd30,20,20,true,-1,19,0x030cc4d0}, // event36
    {static_cast<tooltip90::Stage>(3),18,23,0x0000000000000000ULL,0x030c2d80,20,25,true,-1,20,0x030cbd30}, // event37
    {static_cast<tooltip90::Stage>(0),23,23,0x0000000000000000ULL,0x030cbd30,25,25,true,-1,19,0x030cc4d0}, // event38
    {static_cast<tooltip90::Stage>(4),23,31,0x000000017080C9B8ULL,0x030b3370,25,31,true,3,21,0x030cbd30}, // event39
    {static_cast<tooltip90::Stage>(0),31,31,0x0000000000000000ULL,0x030cbd30,31,32,true,-1,19,0x030cc4d0}, // event40
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,32,33,false,-1,1,0x00000000}, // event41
    {static_cast<tooltip90::Stage>(0),32,32,0x0000000000000000ULL,0x030cc260,33,34,true,-1,22,0x030cc4d0}, // event42
    {static_cast<tooltip90::Stage>(5),32,33,0x00000001B56A2080ULL,0x030b3370,34,35,true,0,23,0x030cc260}, // event43
    {static_cast<tooltip90::Stage>(0),33,34,0x0000000000000000ULL,0x030cc260,35,36,true,-1,22,0x030cc4d0}, // event44
    {static_cast<tooltip90::Stage>(5),34,36,0x0000000000000000ULL,0x030af130,36,38,true,-1,24,0x030cc260}, // event45
    {static_cast<tooltip90::Stage>(0),36,37,0x0000000000000000ULL,0x030cc260,38,39,true,-1,22,0x030cc4d0}, // event46
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,39,39,false,-1,1,0x00000000}, // event47
    {static_cast<tooltip90::Stage>(0),37,37,0x0000000000000000ULL,0x030cc3d0,39,39,true,-1,25,0x030cc4d0}, // event48
    {static_cast<tooltip90::Stage>(6),37,37,0x0000000000000000ULL,0x030aee50,39,39,true,-1,26,0x030cc3d0}, // event49
    {static_cast<tooltip90::Stage>(0),37,37,0x0000000000000000ULL,0x030cc3d0,39,39,true,-1,25,0x030cc4d0}, // event50
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,39,39,false,-1,1,0x00000000}, // event51
    {static_cast<tooltip90::Stage>(0),37,37,0x0000000000000000ULL,0x030cc430,39,39,true,-1,27,0x030cc4d0}, // event52
    {static_cast<tooltip90::Stage>(0),37,37,0x0000000000000000ULL,0x06866e60,39,39,true,-1,28,0x030cc430}, // event53
    {static_cast<tooltip90::Stage>(0),37,37,0x0000000000000000ULL,0x030cc430,39,39,true,-1,27,0x030cc4d0}, // event54
    {static_cast<tooltip90::Stage>(0),37,41,0x0000000000000000ULL,0x030c7a90,39,42,true,-1,29,0x030cc430}, // event55
    {static_cast<tooltip90::Stage>(0),41,41,0x0000000000000000ULL,0x030cc430,42,42,true,-1,27,0x030cc4d0}, // event56
    {static_cast<tooltip90::Stage>(0),41,41,0x0000000000000000ULL,0x030c3ad0,42,42,true,-1,30,0x030cc430}, // event57
    {static_cast<tooltip90::Stage>(0),41,41,0x0000000000000000ULL,0x030cc430,42,42,true,-1,27,0x030cc4d0}, // event58
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,42,42,false,-1,1,0x00000000}, // event59
    {static_cast<tooltip90::Stage>(0),42,42,0x0000000000000000ULL,0x030cb250,42,42,true,-1,31,0x030cc4d0}, // event60
    {static_cast<tooltip90::Stage>(0),42,42,0x0000000000000000ULL,0x06866fc0,42,42,true,-1,32,0x030cb250}, // event61
    {static_cast<tooltip90::Stage>(0),42,42,0x0000000000000000ULL,0x030cb250,42,42,true,-1,31,0x030cc4d0}, // event62
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,42,42,false,-1,1,0x00000000}, // event63
    {static_cast<tooltip90::Stage>(0),42,42,0x0000000000000000ULL,0x030cb270,42,42,true,-1,33,0x030cc4d0}, // event64
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,42,42,false,-1,1,0x00000000}, // event65
    {static_cast<tooltip90::Stage>(0),42,42,0x0000000000000000ULL,0x0684a760,42,42,true,-1,34,0x030cc4d0}, // event66
    {static_cast<tooltip90::Stage>(0),0,41,0x0000000000000000ULL,0x030cc4d0,42,42,false,-1,1,0x00000000}, // event67
}; }
inline std::vector<tooltip90::RowSpec> Rows() {
    const auto events=Events();return {
    {static_cast<tooltip90::Section>(17),0,1,false,1,0,events[0].stage,1}, // source0
    {static_cast<tooltip90::Section>(17),1,1,true,0,0,events[0].stage,1}, // source1
    {static_cast<tooltip90::Section>(0),2,1,false,0,0,events[1].stage,2}, // source2
    {static_cast<tooltip90::Section>(0),3,1,false,0,0,events[1].stage,2}, // source3
    {static_cast<tooltip90::Section>(0),4,1,false,0,0,events[2].stage,3}, // source4
    {static_cast<tooltip90::Section>(1),5,1,false,0,0,events[5].stage,6}, // source5
    {static_cast<tooltip90::Section>(2),5,1,false,2,0,events[5].stage,6}, // source6
    {static_cast<tooltip90::Section>(14),6,1,false,0,0,events[7].stage,8}, // source7
    {static_cast<tooltip90::Section>(3),7,1,false,2,0,events[15].stage,16}, // source8
    {static_cast<tooltip90::Section>(3),8,1,false,2,0,events[15].stage,16}, // source9
    {static_cast<tooltip90::Section>(6),9,1,false,0,0,events[15].stage,16}, // source10
    {static_cast<tooltip90::Section>(6),10,1,false,0,0,events[15].stage,16}, // source11
    {static_cast<tooltip90::Section>(15),11,1,false,0,0,events[19].stage,20}, // source12
    {static_cast<tooltip90::Section>(16),11,1,false,2,0,events[21].stage,22}, // source13
    {static_cast<tooltip90::Section>(17),12,1,true,0,0,events[24].stage,25}, // source14
    {static_cast<tooltip90::Section>(8),13,1,false,0,0,events[28].stage,29}, // source15
    {static_cast<tooltip90::Section>(8),14,1,false,0,0,events[28].stage,29}, // source16
    {static_cast<tooltip90::Section>(8),15,1,false,0,0,events[28].stage,29}, // source17
    {static_cast<tooltip90::Section>(9),16,1,false,0,0,events[28].stage,29}, // source18
    {static_cast<tooltip90::Section>(17),17,1,true,0,0,events[30].stage,31}, // source19
    {static_cast<tooltip90::Section>(11),18,1,false,0,0,events[36].stage,37}, // source20
    {static_cast<tooltip90::Section>(11),19,1,false,0,0,events[36].stage,37}, // source21
    {static_cast<tooltip90::Section>(11),20,1,false,0,0,events[36].stage,37}, // source22
    {static_cast<tooltip90::Section>(11),21,1,false,0,0,events[36].stage,37}, // source23
    {static_cast<tooltip90::Section>(11),22,1,false,0,0,events[36].stage,37}, // source24
    {static_cast<tooltip90::Section>(9),23,1,false,0,0,events[38].stage,39}, // source25
    {static_cast<tooltip90::Section>(9),24,1,false,0,0,events[38].stage,39}, // source26
    {static_cast<tooltip90::Section>(9),25,1,false,0,0,events[38].stage,39}, // source27
    {static_cast<tooltip90::Section>(9),26,1,false,0,0,events[38].stage,39}, // source28
    {static_cast<tooltip90::Section>(9),28,1,false,0,0,events[38].stage,39}, // source29
    {static_cast<tooltip90::Section>(9),29,1,false,0,0,events[38].stage,39}, // source30
    {static_cast<tooltip90::Section>(11),30,1,false,0,0,events[39].stage,40}, // source31
    {static_cast<tooltip90::Section>(17),31,1,true,0,0,events[40].stage,41}, // source32
    {static_cast<tooltip90::Section>(11),32,1,true,0,0,events[41].stage,42}, // source33
    {static_cast<tooltip90::Section>(11),32,1,false,0,0,events[42].stage,43}, // source34
    {static_cast<tooltip90::Section>(11),33,1,true,0,0,events[43].stage,44}, // source35
    {static_cast<tooltip90::Section>(10),34,1,false,0,0,events[44].stage,45}, // source36
    {static_cast<tooltip90::Section>(10),35,1,false,0,0,events[44].stage,45}, // source37
    {static_cast<tooltip90::Section>(11),36,1,true,0,0,events[45].stage,46}, // source38
    {static_cast<tooltip90::Section>(13),38,1,false,1,0,events[54].stage,55}, // source39
    {static_cast<tooltip90::Section>(13),39,1,false,1,0,events[54].stage,55}, // source40
    {static_cast<tooltip90::Section>(13),40,1,false,1,0,events[54].stage,55}, // source41
}; }
} // namespace weapon
namespace equipment {
// Captured 2026-10-11T03:30:33Z; all 12 source rows have exactly one exclusive event owner.
inline constexpr int FinalCursor=13;
inline constexpr std::size_t NativeRowCount=12, NonblankRowCount=10;
inline std::vector<tooltip90::StageEvent> Events() { return {
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,0,2,false,-1,1,0x00000000}, // event1
    {static_cast<tooltip90::Stage>(0),2,5,0x0000000000000000ULL,0x030cb3f0,2,3,true,-1,2,0x030cc4d0}, // event2
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,3,4,false,-1,1,0x00000000}, // event3
    {static_cast<tooltip90::Stage>(0),5,5,0x0000000000000000ULL,0x0685f750,4,4,true,-1,3,0x030cc4d0}, // event4
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,4,4,false,-1,1,0x00000000}, // event5
    {static_cast<tooltip90::Stage>(0),5,6,0x0000000000000000ULL,0x030ad7e0,4,6,true,-1,4,0x030cc4d0}, // event6
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false,-1,1,0x00000000}, // event7
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x030ae590,6,6,true,-1,5,0x030cc4d0}, // event8
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false,-1,1,0x00000000}, // event9
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x030adff0,6,6,true,-1,6,0x030cc4d0}, // event10
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,6,6,false,-1,1,0x00000000}, // event11
    {static_cast<tooltip90::Stage>(0),6,6,0x0000000000000000ULL,0x06863640,6,7,true,-1,7,0x030cc4d0}, // event12
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,7,7,false,-1,1,0x00000000}, // event13
    {static_cast<tooltip90::Stage>(0),7,7,0x0000000000000000ULL,0x0686ae00,7,7,true,-1,8,0x030cc4d0}, // event14
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,7,7,false,-1,1,0x00000000}, // event15
    {static_cast<tooltip90::Stage>(0),7,8,0x0000000000000000ULL,0x030c1280,7,8,true,-1,9,0x030cc4d0}, // event16
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event17
    {static_cast<tooltip90::Stage>(0),8,8,0x0000000000000000ULL,0x0684e150,8,8,true,-1,10,0x030cc4d0}, // event18
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event19
    {static_cast<tooltip90::Stage>(0),8,8,0x0000000000000000ULL,0x030b2f00,8,8,true,-1,11,0x030cc4d0}, // event20
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event21
    {static_cast<tooltip90::Stage>(0),8,8,0x0000000000000000ULL,0x030abb00,8,8,true,-1,12,0x030cc4d0}, // event22
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,8,false,-1,1,0x00000000}, // event23
    {static_cast<tooltip90::Stage>(7),9,9,0x0000000000000000ULL,0x06881240,8,8,true,-1,13,0x030cc4d0}, // event24
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,8,9,false,-1,1,0x00000000}, // event25
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cb2a0,9,9,true,-1,14,0x030cc4d0}, // event26
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event27
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cb570,9,9,true,-1,15,0x030cc4d0}, // event28
    {static_cast<tooltip90::Stage>(1),9,9,0x0000000199E389B8ULL,0x030b3370,9,9,true,1,16,0x030cb570}, // event29
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cb570,9,9,true,-1,15,0x030cc4d0}, // event30
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event31
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cbba0,9,9,true,-1,17,0x030cc4d0}, // event32
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x06867c20,9,9,true,-1,18,0x030cbba0}, // event33
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cbba0,9,9,true,-1,17,0x030cc4d0}, // event34
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event35
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cbd30,9,9,true,-1,19,0x030cc4d0}, // event36
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030c2d80,9,9,false,-1,20,0x030cbd30}, // event37
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cbd30,9,9,true,-1,19,0x030cc4d0}, // event38
    {static_cast<tooltip90::Stage>(4),9,9,0x0000000199E389B8ULL,0x030b3370,9,9,true,3,21,0x030cbd30}, // event39
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cbd30,9,9,true,-1,19,0x030cc4d0}, // event40
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event41
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc260,9,9,true,-1,22,0x030cc4d0}, // event42
    {static_cast<tooltip90::Stage>(5),9,9,0x0000000000000000ULL,0x030af130,9,9,true,-1,23,0x030cc260}, // event43
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc260,9,9,true,-1,22,0x030cc4d0}, // event44
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event45
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc3d0,9,9,true,-1,24,0x030cc4d0}, // event46
    {static_cast<tooltip90::Stage>(6),9,9,0x0000000000000000ULL,0x030aee50,9,9,true,-1,25,0x030cc3d0}, // event47
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc3d0,9,9,true,-1,24,0x030cc4d0}, // event48
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,9,9,false,-1,1,0x00000000}, // event49
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc430,9,9,true,-1,26,0x030cc4d0}, // event50
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x06866e60,9,9,true,-1,27,0x030cc430}, // event51
    {static_cast<tooltip90::Stage>(0),9,9,0x0000000000000000ULL,0x030cc430,9,9,true,-1,26,0x030cc4d0}, // event52
    {static_cast<tooltip90::Stage>(0),9,13,0x0000000000000000ULL,0x030c7a90,9,12,true,-1,28,0x030cc430}, // event53
    {static_cast<tooltip90::Stage>(0),13,13,0x0000000000000000ULL,0x030cc430,12,12,true,-1,26,0x030cc4d0}, // event54
    {static_cast<tooltip90::Stage>(0),13,13,0x0000000000000000ULL,0x030c3ad0,12,12,true,-1,29,0x030cc430}, // event55
    {static_cast<tooltip90::Stage>(0),13,13,0x0000000000000000ULL,0x030cc430,12,12,true,-1,26,0x030cc4d0}, // event56
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event57
    {static_cast<tooltip90::Stage>(0),14,14,0x0000000000000000ULL,0x030cb250,12,12,true,-1,30,0x030cc4d0}, // event58
    {static_cast<tooltip90::Stage>(0),14,14,0x0000000000000000ULL,0x06866fc0,12,12,true,-1,31,0x030cb250}, // event59
    {static_cast<tooltip90::Stage>(0),14,14,0x0000000000000000ULL,0x030cb250,12,12,true,-1,30,0x030cc4d0}, // event60
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event61
    {static_cast<tooltip90::Stage>(0),14,14,0x0000000000000000ULL,0x030cb270,12,12,true,-1,32,0x030cc4d0}, // event62
    {static_cast<tooltip90::Stage>(0),0,0,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event63
    {static_cast<tooltip90::Stage>(0),14,14,0x0000000000000000ULL,0x0684a760,12,12,true,-1,33,0x030cc4d0}, // event64
    {static_cast<tooltip90::Stage>(0),0,13,0x0000000000000000ULL,0x030cc4d0,12,12,false,-1,1,0x00000000}, // event65
}; }
inline std::vector<tooltip90::RowSpec> Rows() {
    const auto events=Events();return {
    {static_cast<tooltip90::Section>(17),0,1,false,1,0,events[0].stage,1}, // source0
    {static_cast<tooltip90::Section>(17),1,1,true,0,0,events[0].stage,1}, // source1
    {static_cast<tooltip90::Section>(0),2,1,false,0,0,events[1].stage,2}, // source2
    {static_cast<tooltip90::Section>(0),4,1,false,0,0,events[2].stage,3}, // source3
    {static_cast<tooltip90::Section>(1),5,1,false,0,0,events[5].stage,6}, // source4
    {static_cast<tooltip90::Section>(2),5,1,false,2,0,events[5].stage,6}, // source5
    {static_cast<tooltip90::Section>(4),6,1,false,2,0,events[11].stage,12}, // source6
    {static_cast<tooltip90::Section>(6),7,1,false,0,0,events[15].stage,16}, // source7
    {static_cast<tooltip90::Section>(17),8,1,true,0,0,events[24].stage,25}, // source8
    {static_cast<tooltip90::Section>(13),10,1,false,1,0,events[52].stage,53}, // source9
    {static_cast<tooltip90::Section>(13),11,1,false,1,0,events[52].stage,53}, // source10
    {static_cast<tooltip90::Section>(13),12,1,false,1,0,events[52].stage,53}, // source11
}; }
} // namespace equipment
} // namespace v8_comparison_snapshot
