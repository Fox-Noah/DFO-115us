#include "../font_clarity.h"
#include <cassert>
#include <string>
#include <vector>
#include <cstring>

namespace fc=dnf_font_clarity;
std::array<unsigned char,64> cache{},info{},glyph{};
std::array<unsigned char,0x1b0> manager{};
std::array<unsigned char,81> policies{};
std::array<unsigned char,120> descriptor{};
std::array<unsigned char,248> row{};
std::vector<std::pair<std::string,std::string>> logs;
unsigned calls{};
void* result=glyph.data();
template<class T>void Set(void* object,std::size_t offset,T value){
    std::memcpy(static_cast<unsigned char*>(object)+offset,&value,sizeof value);
}
void Log(const char* event,const char* detail){logs.emplace_back(event,detail);}
void* __fastcall NativeGlyph(void* actualCache,std::uint16_t,fc::Byte){
    assert(actualCache==cache.data());++calls;return result;
}
bool Has(const char* event,const char* text){
    for(const auto& entry:logs)if(entry.first==event&&entry.second.find(text)!=std::string::npos)return true;
    return false;
}
int main(){
    int owner{};fc::glyphOriginal=NativeGlyph;fc::log=Log;
    Set(cache.data(),0,info.data());Set(cache.data(),8,manager.data());
    Set(cache.data(),0x24,12);Set(cache.data(),0x34,1);Set(cache.data(),0x38,3);
    Set(info.data(),0x10,0);Set(info.data(),0x20,4);
    Set(manager.data(),0x1a0,policies.data());policies[0]=0;policies[1]=1;policies[2]=14;
    Set(glyph.data(),0x34,fc::Byte(2));Set(glyph.data(),0x18,12.0f);
    Set(glyph.data(),0x20,1.0f);Set(glyph.data(),0x24,2.0f);
    Set(glyph.data(),0x28,11.0f);Set(glyph.data(),0x2c,12.0f);
    Set(row.data(),8,descriptor.data());Set(row.data(),0,17);
    Set(descriptor.data(),16,reinterpret_cast<void*>(0x12345000));
    const auto cacheBefore=cache,infoBefore=info,glyphBefore=glyph;
    // Startup ASCII and unrelated CJK cannot consume either diagnostics budget.
    for(int i=0;i<100;++i)assert(fc::Glyph(cache.data(),L'A',0)==result);
    assert(fc::Glyph(cache.data(),L'装',0)==result&&logs.empty());
    assert(fc::probeCount==0&&fc::emitted==0);
    {
        fc::DrawScope draw(&owner);
        // Generation/measurement outside an actual owned row is not sampled.
        assert(fc::Glyph(cache.data(),L'装',0)==result&&logs.empty());
        {
            fc::RowScope foreign(row.data(),false);
            assert(fc::Glyph(cache.data(),L'装',0)==result&&logs.empty());
        }
        {
            fc::RowScope owned(row.data(),true);
            assert(fc::Glyph(cache.data(),L'A',0)==result&&logs.empty());
            assert(fc::Glyph(cache.data(),L'装',0)==result);
            assert(Has("font_glyph_probe","scope=equipment-row"));
            assert(Has("font_native_glyph","line=17"));
            assert(Has("font_native_glyph","font=0;requested=12;policy-known=1;raster=12"));
            assert(Has("font_native_glyph","fixed=0,1,14;scale=1.000000;pixelmode=2"));
            assert(Has("font_native_glyph","spacingPermille=7;char=88c5;alternate=0"));
            const auto before=logs.size();
            {
                fc::DrawScope foreignDraw(nullptr);
                fc::RowScope taggedButForeign(row.data(),true);
                assert(fc::Glyph(cache.data(),L'装',0)==result&&logs.size()==before);
            }
            assert(fc::equipmentSample.row==row.data()&&fc::equipmentSample.owner==&owner);
            // A real different font/alternate reports glyph facts without
            // indexing an unproven font-policy table.
            Set(info.data(),0x10,14);Set(cache.data(),8,static_cast<void*>(nullptr));
            assert(fc::Glyph(cache.data(),L'备',1)==result);
            assert(Has("font_native_glyph","font=14;requested=12;policy-known=0;raster=-1"));
            assert(Has("font_native_glyph","char=5907;alternate=1"));
            Set(info.data(),0x10,0);Set(cache.data(),8,manager.data());
            for(int i=0;i<100;++i)assert(fc::Glyph(cache.data(),L'装',0)==result);
        }
        assert(fc::equipmentSample.owner==&owner&&!fc::equipmentSample.row);
    }
    assert(!fc::equipmentSample.owner&&!fc::equipmentSample.row);
    assert(fc::probeCount==102&&fc::emitted==2);
    std::size_t probes{},details{};
    for(const auto& entry:logs){probes+=entry.first=="font_glyph_probe";details+=entry.first=="font_native_glyph";}
    assert(probes==8&&details==2&&calls==207);
    assert(cache==cacheBefore&&info==infoBefore&&glyph==glyphBefore);
    std::puts("font_clarity_fixture passed: equipment-row CJK ownership, nested exclusion, bounded native facts, exact forwarding");
}
