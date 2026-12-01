#pragma once
#include <array>
#include <cstdint>
#include <vector>
#include <string>
#include <cstring>
#include <cmath>
namespace dnflua {
struct PatchField {const char* name; double initial,minimum,maximum; bool integer,startup;};
inline constexpr PatchField PatchFields[]{
    {"basic_attack_scale",0.5,0.01,4,false,true},
    {"running_collision_scale",0.5,0.01,4,false,true},
    {"default_hp_gauge_numerator",20,1,100,true,true},
    {"default_hp_gauge_denominator",9,1,100,true,true},
    {"death_default_tier",1,0,2,true,true},
    {"death_particle_min",10,1,127,true,true},
    {"death_particle_max",30,1,127,true,true},
    {"finite_revive_count",1,0,1,true,true},
    {"auto_quest_popup",0,0,1,true,true},
    {"hide_fame",1,0,1,true,true},
    {"tooltip_line_pitch",13,10,30,false,false},
    {"tooltip_color_white",4294967295,0,4294967295,true,false},
    {"tooltip_color_green",4280221590,0,4294967295,true,false},
    {"tooltip_color_red",4281479935,0,4294967295,true,false},
    {"tooltip_color_gray",4289374890,0,4294967295,true,false},
    {"tooltip_color_yellow",4278255615,0,4294967295,true,false},
    {"tooltip_color_cyan",4293776744,0,4294967295,true,false},
    {"story_party_limit",4,1,4,true,true},
    {"story_party_whitelist",1,0,1,true,true},
    {"story_party_ui_whitelist",1,0,1,true,true},
};
constexpr size_t PatchFieldCount=sizeof(PatchFields)/sizeof(PatchFields[0]);
inline constexpr size_t StoryPartyLimitField=17;
inline constexpr size_t StoryPartyWhitelistField=18;
inline constexpr size_t StoryPartyUIWhitelistField=19;
using PatchValues=std::array<double,PatchFieldCount>;
inline PatchValues DefaultPatchValues(){PatchValues v{};for(size_t i=0;i<v.size();++i)v[i]=PatchFields[i].initial;return v;}
enum class PatchEncoding {Float,Byte,Dword,HalfDenominator,MinMinusMax,ReviveMode,QuestCall,Fame,StoryWhitelist};
struct PatchSite {const char* name;uint32_t rva;const char* before;PatchEncoding encoding;size_t field;uint32_t guardRva;const char* guard;const char* alternate;};
// Existing current patch consumers only. Derived from the basic/collision,
// HP gauge, death, revive, quest and fame manifests; no arbitrary Lua address.
inline constexpr PatchSite PatchSites[]{
    {"basic-scale",0x91857e8,"0000003f",PatchEncoding::Float,0,0x91857e0,"0000c3000000c8420000003f0000000000000000",""},
    {"basic-scale",0x9185b60,"0000003f",PatchEncoding::Float,0,0x9185b58,"c30000000000c8420000003f0000000000000000",""},
    {"running-scale",0x9185c80,"0000003f",PatchEncoding::Float,1,0x9185c78,"c30000000000c8420000003f0000000000000000",""},
    {"gauge-numerator",0x9185d3d,"14",PatchEncoding::Byte,2,0x9185d35,"4863442468486bc0144885c078064883c0",""},
    {"gauge-denominator",0x9185d4e,"09000000",PatchEncoding::Dword,3,0x9185d46,"04eb044883e804b909000000489948f7f9894424",""},
    {"gauge-rounding",0x9185d46,"04",PatchEncoding::HalfDenominator,3,0x9185d3e,"4885c078064883c004eb044883e804b909",""},
    {"gauge-rounding",0x9185d4c,"04",PatchEncoding::HalfDenominator,3,0x9185d44,"83c004eb044883e804b909000000489948",""},
    {"death-tier",0x4ecf756,"01",PatchEncoding::Byte,4,0x4ecf74e,"0066c747080100ba01000000488d4f0ae8",""},
    {"death-max",0x6614fa4,"1e000000",PatchEncoding::Dword,6,0x6614f9c,"4181e830750000ba1e0000008d4aec41b9e02202",""},
    {"death-min-offset",0x6614faa,"ec",PatchEncoding::MinMinusMax,5,0x6614fa2,"00ba1e0000008d4aec41b9e0220200e89a",""},
    {"death-max",0x6615e30,"1e000000",PatchEncoding::Dword,6,0x6615e28,"4181e830750000ba1e0000008d4aec41b9e02202",""},
    {"death-min-offset",0x6615e36,"ec",PatchEncoding::MinMinusMax,5,0x6615e2e,"00ba1e0000008d4aec41b9e0220200e80e",""},
    {"death-max",0x6616213,"1e000000",PatchEncoding::Dword,6,0x661620b,"4181e830750000ba1e0000008d4aec41b9e02202",""},
    {"death-min-offset",0x6616219,"ec",PatchEncoding::MinMinusMax,5,0x6616211,"00ba1e0000008d4aec41b9e0220200e82b",""},
    {"death-max",0x661695d,"1e000000",PatchEncoding::Dword,6,0x6616955,"4181e830750000ba1e0000008d4aec41b9e02202",""},
    {"death-min-offset",0x6616963,"ec",PatchEncoding::MinMinusMax,5,0x661695b,"00ba1e0000008d4aec41b9e0220200e8e1",""},
    {"death-max",0x6616a4c,"1e000000",PatchEncoding::Dword,6,0x6616a44,"4181e830750000ba1e0000008d4aec41b9e02202",""},
    {"death-min-offset",0x6616a52,"ec",PatchEncoding::MinMinusMax,5,0x6616a4a,"00ba1e0000008d4aec41b9e0220200e8f2",""},
    {"finite-revive",0x55968bd,"01",PatchEncoding::ReviveMode,7,0x55968b5,"0000e8f4eaffffbb0100000083f8ff410f",""},
    {"finite-revive",0x55969eb,"01",PatchEncoding::ReviveMode,7,0x55969e3,"da090084c0750abb01000000e905010000",""},
    {"automatic-quest",0x4f59b70,"9090909090",PatchEncoding::QuestCall,8,0x4f59b68,"00488b0d08a17209909090909041c6851007000000","e8ab297301"},
    {"fame-row",0x3c9958c,"31ff9090909090",PatchEncoding::Fame,9,0x3c99584,"21000f848a00000031ff909090909085ff747fb93d9d00","418bbe78080000"},
    {"fame-row",0x30a0f81,"e95009000090",PatchEncoding::Fame,9,0x30a0f79,"6bff8944245485c0e95009000090c645a901e8909317","0f8e4f090000"},
    {"fame-row",0x68629ac,"e9e900000090",PatchEncoding::Fame,9,0x68629a4,"c7c3ffffffff85ffe9e900000090b957ee0000e8b497","0f8ee8000000"},
    {"fame-row",0x68b4f48,"e99f06000090",PatchEncoding::Fame,9,0x68b4f40,"38418bfe2bfe85ffe99f060000908b1d48b89008488d","0f8e9e060000"},
    {"fame-row",0x68b50ee,"e9f904000090",PatchEncoding::Fame,9,0x68b50e6,"38418bfe2bfe85ffe9f9040000908b1da2b69008488d","0f8ef8040000"},
    {"fame-row",0x68b5292,"e95503000090",PatchEncoding::Fame,9,0x68b528a,"38418bfe2bfe85ffe955030000908b1dfeb49008488d","0f8e54030000"},
    {"fame-row",0x68b539c,"e94e02000090",PatchEncoding::Fame,9,0x68b5394,"38418bfe2bfe85ffe94e020000908b1df4b39008488d","0f8e4d020000"},
    {"fame-row",0x68b558a,"eb60",PatchEncoding::Fame,9,0x68b5582,"38418bfe2bfe85ffeb608b1d0ab29008488d","7e60"},
    {"fame-row",0x68b58ad,"e9e8000000",PatchEncoding::Fame,9,0x68b58a5,"74bb18ec0000eb6de9e8000000c78424b000000006","bb5bee0000"},
};
// The story-dungeon party check still has intact guard bytes in the current
// DFO.exe. Several legacy sites above have drifted; keeping this site in the
// all-or-nothing transaction would silently suppress the party-limit fix.
// It is committed in its own guarded transaction and logged independently.
inline constexpr PatchSite IndependentPatchSites[]{
    // 守卫放在 0x6d38e8c，避开下面两个站点自己改写的 0x6d38e80..0x6d38e8b。
    {"story-party-limit",0x6d38e88,"01",PatchEncoding::Byte,StoryPartyLimitField,0x6d38e8c,"0f44d9488b0d8aad940733d2e843ad1dff3bc37e36",""},
    // 原检查先查一张「允许组队的副本」表；不在表里就把上限压成 1，
    // 于是 PVF 里已改成 4 人的剧情副本仍被 UI 判为无法组队、入场检查也只看回退值。
    // 强制把这次查表结果当成命中，让原生直接使用 PVF 副本资料里的上限。
    {"story-party-whitelist",0x6d38e80,"e80be2dffe",PatchEncoding::StoryWhitelist,StoryPartyWhitelistField,0x6d38e8c,"0f44d9488b0d8aad940733d2e843ad1dff3bc37e36","b001909090"},
    // 选图卡片上「推荐队伍：无法组队」是同一张允许组队表在多个 UI/逻辑函数里各查一次拼出来的
    // （call 0x145b37090 + test al,al；失败追加 dstr 100088108/100088109）。
    // 入场检查放行后实际能进本，但这些 UI 点不补丁就仍显示无法组队，界面与行为不一致。
    // 全 6 处是同构检查，统一放行；守卫放在 call 之后的 test/分支字节上，避开站点自身改写的 5 字节。
    {"story-party-ui-whitelist",0x46661a9,"e8e20e4d01",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x46661ae,"84c00f8598010000","b001909090"},
    {"story-party-ui-whitelist",0x2980757,"e834691b03",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x298075c,"84c00f8562020000","b001909090"},
    {"story-party-ui-whitelist",0x2d4117d,"e80e5fdf02",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x2d41182,"84c00f8587030000","b001909090"},
    {"story-party-ui-whitelist",0x35bd98b,"e800975702",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x35bd990,"84c00f85b3010000","b001909090"},
    {"story-party-ui-whitelist",0x40bd5ef,"e89c9aa701",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x40bd5f4,"84c00f85ba000000","b001909090"},
    {"story-party-ui-whitelist",0x410acc2,"e8c9c3a201",PatchEncoding::StoryWhitelist,StoryPartyUIWhitelistField,0x410acc7,"84c00f8505010000","b001909090"},
};
struct PatchLeaf {uint32_t rva;const char* before;};
inline constexpr PatchLeaf PatchLeaves[]{
    {0x9185790,"0f28c8488bcb448b97f00000004181f25c022a1f4183ea044181eae10100004183fa0577144183f800740f4183f8017508f30f590d1f000000c3f30f580d12000000f30f590d0e000000f30f5c0d02000000c3000000c8420000003f0000000000000000"},
    {0x9185ad0,"0f28ce488bcb4c8b5c24404c8d15503142f74d39d374254c8d15013542f74d39d374194c8d153fdf08fd4d39d3740d4c8d155fe508fd4d39d37401c3458b97f00000004181f25c022a1f4183ea044181eae10100004183fa0577144183f800740f4183f8017508f30f590d21000000c3f30f580d14000000f30f590d10000000f30f5c0d04000000c30000000000c8420000003f"},
    {0x9185b80,"4c8b9c24600000004c8d152962bbfc4d39d30f847f0000004c8d1533ac90f94d39d30f84350000004c8d159f429afa4d39d30f84250000004c8d15af931cfd4d39d30f84320000004c8d15430227fd4d39d30f8405000000e9940000004c8b9c24900000004c8d15cc61bbfc4d39d30f8422000000e9770000004c8b9c24a00000004c8d15af61bbfc4d39d30f8405000000e95a000000448b97480a00004181f25c022a1f4183ea04f3410f2ac2f30f580546000000f30f590542000000f30f5c0536000000f3440f2cd04589d34183c2044181f25c022a1f448997480a00004181c3c40000004501d344899f4c0a000083be7002000004c30000000000c8420000003f"},
    {0x9185d00,"83bfd808000000755583bfa800000003774c488b8fa00000004885c974408b912c01000081e21102000081fa11020000752c4989c34863442468486bc0144885c078064883c004eb044883e804b909000000489948f7f9894424684c89d841bd01000000c3"},
};
inline std::vector<unsigned char> Decode(const char* text){
    std::vector<unsigned char> out;for(;*text;text+=2){auto n=[](char c){return c<='9'?c-'0':c-'a'+10;};out.push_back(static_cast<unsigned char>((n(text[0])<<4)|n(text[1])));}return out;
}
inline bool ValidPatchValues(const PatchValues& values){
    for(size_t i=0;i<values.size();++i){const auto& f=PatchFields[i];auto v=values[i];if(!std::isfinite(v)||v<f.minimum||v>f.maximum||(f.integer&&v!=std::floor(v)))return false;}
    return values[5]<=values[6];
}
inline std::vector<unsigned char> PatchBytes(const PatchSite& site,const PatchValues& values){
    auto out=Decode(site.before);double value=values[site.field];
    switch(site.encoding){
    case PatchEncoding::Float:{float v=static_cast<float>(value);std::memcpy(out.data(),&v,4);break;}
    case PatchEncoding::Dword:{uint32_t v=static_cast<uint32_t>(value);std::memcpy(out.data(),&v,4);break;}
    case PatchEncoding::Byte:out[0]=static_cast<unsigned char>(value);break;
    case PatchEncoding::HalfDenominator:out[0]=static_cast<unsigned char>(static_cast<unsigned>(value)/2);break;
    case PatchEncoding::MinMinusMax:out[0]=static_cast<unsigned char>(static_cast<int>(value-values[6]));break;
    case PatchEncoding::ReviveMode:out[0]=value?1:4;break;
    case PatchEncoding::QuestCall:if(value)out=Decode(site.alternate);break;
    case PatchEncoding::Fame:if(!value)out=Decode(site.alternate);break;
    // mov al,1 + 3×nop 取代 5 字节 call；test al,al 因而必定不命中 cmove。
    case PatchEncoding::StoryWhitelist:out=Decode(value?site.alternate:site.before);break;
    }
    return out;
}
inline bool SameStartup(const PatchValues& a,const PatchValues& b){for(size_t i=0;i<a.size();++i)if(PatchFields[i].startup&&a[i]!=b[i])return false;return true;}
} // namespace dnflua
