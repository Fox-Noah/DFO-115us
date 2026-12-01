#include "../render_trace.h"
#include <cassert>
#include <cstring>
#include <string>
#include <vector>

namespace rt=tooltip90_render_trace;
alignas(16) std::array<unsigned char,120> rightDesc{},foreignDesc{};
alignas(16) std::array<unsigned char,248> mainRow{},nestedRow{},foreignRow{};
std::array<unsigned char,56> spans{};
std::array<unsigned char,216> attachments{};
std::array<unsigned char,40> nativeA5{};
std::array<void*,3> mainRows{},nestedRows{},foreignRows{};
std::vector<std::pair<std::string,std::string>> logs;
int rowCalls{},finalCalls{},alignCalls{},managedCalls{},fontCalls{},glyphCalls{},rootCalls{};
int budgetCalls{};
int renderer{},nativeFont{},nativeManager{},nativeGlyph{},ownerMain{},ownerNested{},ownerForeign{};
const wchar_t text[]=L"Native right span";
constexpr std::uintptr_t rowRax=0xFEDCBA9876543210ull;
constexpr std::uintptr_t finalRax=0x89ABCDEF01234567ull;
constexpr std::uintptr_t foreignRax=0xAC1234567890EF01ull;
std::uint32_t fontBits=0x41A40000; // 20.5; later negative zero.
float FromBits(std::uint32_t value){float r;std::memcpy(&r,&value,4);return r;}
std::uint32_t Bits(float value){std::uint32_t r;std::memcpy(&r,&value,4);return r;}
bool Tagged(void* p){return p==rightDesc.data();}
void Log(const char* event,const char* detail){logs.emplace_back(event,detail);}
float __fastcall NativeRoot(void* root){assert(root==&ownerMain);++rootCalls;return -31.875f;}
float __fastcall NativeAlign(void* desc,const wchar_t* t){
    assert(desc==rightDesc.data() && t==text);++alignCalls;return 27.375f;
}
float __fastcall NativeManaged(void* manager,void* desc,const wchar_t* t){
    assert(manager==&nativeManager && desc==rightDesc.data() && t==text);++managedCalls;return 39.625f;
}
float __fastcall NativeFont(void* font,const wchar_t* t,int count,void* desc){
    assert(font==&nativeFont && t==text && count==-7 && desc==rightDesc.data());
    ++fontCalls;return FromBits(fontBits);
}
float __fastcall NativeGlyph(void* manager,void* glyph,std::uintptr_t value,int count,const wchar_t* t,unsigned char flag){
    assert(manager==&nativeManager && glyph==&nativeGlyph && value==0xF0123456789ABCDEull);
    assert(count==-91 && t==text && flag==0xF3);++glyphCalls;return -13.125f;
}
std::uintptr_t __fastcall NativeFinal(void* r,void* desc,void* font,const wchar_t* t,float* x,float* y){
    assert(r==&renderer && font==&nativeFont && t==text && x && y);
    assert(desc==rightDesc.data() || desc==foreignDesc.data());
    ++finalCalls;*x+=42.125f;*y-=5.25f;return finalRax;
}
void ForwardLeafCases(void* desc){
    float x=-12.25f,y=88.875f;
    assert(rt::Final(&renderer,desc,&nativeFont,text,&x,&y)==finalRax);
    assert(Bits(x)==Bits(29.875f) && Bits(y)==Bits(83.625f));
}
std::uintptr_t __fastcall NativeRow(void* r,void* row,float x,float y,void* a5){
    assert(r==&renderer && a5==nativeA5.data());++rowCalls;
    if(row==foreignRow.data()){
        assert(!rt::state.selected);const auto before=logs.size();
        ForwardLeafCases(foreignDesc.data());assert(logs.size()==before);return foreignRax;
    }
    assert(row==mainRow.data() || row==nestedRow.data());
    assert(Bits(x)==Bits(-12.25f) && Bits(y)==Bits(88.875f));
    assert(rt::state.selected && rt::state.row==row);
    assert(rt::Align(rightDesc.data(),text)==27.375f);
    assert(rt::ManagedAlign(&nativeManager,rightDesc.data(),text)==39.625f);
    assert(Bits(rt::FontWidth<0>(&nativeFont,text,-7,rightDesc.data()))==fontBits);
    assert(rt::GlyphWidth<0>(&nativeManager,&nativeGlyph,0xF0123456789ABCDEull,-91,text,0xF3)==-13.125f);
    ForwardLeafCases(rightDesc.data());
    if(row==mainRow.data()){
        const auto saved=rt::state;
        // Foreign row inside an owned Draw restores the active outer row.
        const auto before=logs.size();
        assert(rt::Row(&renderer,foreignRow.data(),2.5f,-3.5f,nativeA5.data())==foreignRax);
        assert(logs.size()==before && rt::state.selected && rt::state.row==saved.row);
        assert(rt::state.owner==saved.owner && rt::state.rootX==saved.rootX);
        // A foreign nested Draw deactivates tracing for its entire call.
        {
            rt::DrawScope foreign(&ownerForeign,44,foreignRows.data());
            assert(!rt::state.drawing && !rt::state.selected);
            assert(rt::Row(&renderer,foreignRow.data(),2.5f,-3.5f,nativeA5.data())==foreignRax);
            assert(logs.size()==before);
        }
        assert(rt::state.selected && rt::state.row==saved.row && rt::state.owner==saved.owner);
        // An owned nested Draw gets its own context, then restores outer context.
        {
            rt::DrawScope nested(&ownerNested,192,nestedRows.data());
            assert(rt::state.drawing && rt::state.owner==&ownerNested);
            rt::state.rootKnown=true;rt::state.root=&ownerNested;rt::state.rootX=456.25f;
            assert(rt::Row(&renderer,nestedRow.data(),x,y,a5)==rowRax);
        }
        assert(rt::state.selected && rt::state.row==saved.row && rt::state.owner==saved.owner);
        assert(rt::state.rootKnown==saved.rootKnown && rt::state.rootX==saved.rootX);
    }
    return rowRax;
}
bool Has(const char* event,const char* needle){
    for(const auto& entry:logs)if(entry.first==event && entry.second.find(needle)!=std::string::npos)return true;
    return false;
}
void SetupRow(void* row,void* desc,int line){
    rt::At<void*>(row,8)=desc;rt::At<int>(row,0)=line;rt::At<int>(row,64)=7;
    rt::At<void*>(row,96)=spans.data();rt::At<void*>(row,104)=spans.data()+spans.size();
    rt::At<void*>(row,136)=attachments.data();rt::At<void*>(row,144)=attachments.data()+attachments.size();
}
void SetupRows(std::array<void*,3>& rows,std::array<unsigned char,248>& row){
    rows[0]=row.data();rows[1]=row.data()+row.size();rows[2]=rows[1];
}
std::uintptr_t __fastcall BudgetRow(void* r,void* row,float x,float y,void* a5){
    assert(r==&renderer && a5==nativeA5.data() && row);
    assert(Bits(x)==Bits(-12.25f) && Bits(y)==Bits(88.875f));
    ++budgetCalls;return rowRax;
}
std::uintptr_t __fastcall GlyphScopedRow(void*,void* row,float,float,void*){
    const bool owned=Tagged(rt::At<void*>(row,8));
    assert(!rt::state.selected); // Glyph ownership is independent of render-trace budget.
    assert(dnf_font_clarity::equipmentSample.row==(owned?row:nullptr));
    if(owned)assert(dnf_font_clarity::equipmentSample.font==&nativeFont);
    return rowRax;
}
void GlyphRowOwnershipCases(){
    const auto saved=rt::rowOriginal;rt::rowOriginal=GlyphScopedRow;
    {
        dnf_font_clarity::DrawScope draw(&ownerMain);
        assert(rt::Row(&renderer,mainRow.data(),0,0,nativeA5.data())==rowRax);
        assert(!dnf_font_clarity::equipmentSample.row);
        assert(rt::Row(&renderer,foreignRow.data(),0,0,nativeA5.data())==rowRax);
        assert(!dnf_font_clarity::equipmentSample.row);
    }
    assert(!dnf_font_clarity::equipmentSample.owner);
    rt::rowOriginal=saved;
}
void DistinctLayoutBudget(){
    rt::ResetSampling();logs.clear();rt::rowOriginal=BudgetRow;
    auto row=mainRow;
    rt::At<std::uint64_t>(row.data(),40)=1;
    rt::At<std::uint64_t>(row.data(),48)=7;
    rt::At<wchar_t>(row.data(),24)=L'A';rt::At<wchar_t>(row.data(),26)=0;
    std::array<void*,3> rows{};SetupRows(rows,row);
    const auto draw=[&](bool selected){
        const auto before=logs.size();
        rt::DrawScope scope(&ownerMain,-2,rows.data());
        assert(rt::state.drawing==selected);
        assert(rt::Row(&renderer,rows[0],-12.25f,88.875f,nativeA5.data())==rowRax);
        assert((logs.size()>before)==selected);
    };
    draw(true);assert(rt::sessionGroups==1);
    // The same fallback can repaint indefinitely, even with a fresh allocation
    // and native cached-Y changes. It must not consume later layout samples.
    auto relocated=row;SetupRows(rows,relocated);draw(false);SetupRows(rows,row);
    for(int i=0;i<100;++i){rt::At<float>(row.data(),124)=float(i);draw(false);}
    assert(rt::sessionGroups==1);
    // Four distinct later layouts for the same owner are still observed.
    for(int i=0;i<4;++i){rt::At<int>(row.data(),0)=10+i;draw(true);draw(false);}
    assert(rt::sessionGroups==5);
    // Same-length text edits, extra X and a descriptor scalar are real changes.
    rt::At<wchar_t>(row.data(),24)=L'B';draw(true);
    rt::At<float>(row.data(),224)=4.0f;draw(true);
    const int previous=rt::At<int>(rightDesc.data(),68);
    rt::At<int>(rightDesc.data(),68)=previous+1;draw(true);
    assert(rt::sessionGroups==rt::LayoutLimit);
    rt::At<int>(row.data(),0)=99;draw(false); // Total diagnostics remain bounded.
    assert(budgetCalls==114); // All native calls, including unselected repeats.
    std::size_t selectedRows=0;
    for(const auto& entry:logs)if(entry.first=="render_row")++selectedRows;
    assert(selectedRows==rt::LayoutLimit);
    assert(Has("render_row","layout-group=5") && Has("render_row","layout="));
    rt::At<int>(rightDesc.data(),68)=previous;rt::rowOriginal=NativeRow;
    rt::ResetSampling();
}
int main(){
    rt::tagged=Tagged;rt::log=Log;rt::rowOriginal=NativeRow;rt::finalOriginal=NativeFinal;
    rt::rootOriginal=NativeRoot;rt::alignOriginal=NativeAlign;rt::managedAlignOriginal=NativeManaged;
    rt::fontOriginal[0]=NativeFont;rt::glyphOriginal[0]=NativeGlyph;
    rt::At<float>(rightDesc.data(),4)=194;rt::At<unsigned char>(rightDesc.data(),10)=2;
    rt::At<float>(rightDesc.data(),116)=1;rt::At<float>(rightDesc.data(),60)=15.5f;
    rt::At<int>(rightDesc.data(),68)=4;rt::At<int>(rightDesc.data(),72)=-8;
    rt::At<void*>(rightDesc.data(),16)=&nativeFont;
    SetupRow(mainRow.data(),rightDesc.data(),3);SetupRow(nestedRow.data(),rightDesc.data(),9);
    SetupRow(foreignRow.data(),foreignDesc.data(),17);
    SetupRows(mainRows,mainRow);SetupRows(nestedRows,nestedRow);SetupRows(foreignRows,foreignRow);
    rt::At<unsigned char>(nativeA5.data(),0)=0;
    assert(Bits(rt::RootX(&ownerMain))==Bits(-31.875f) && rootCalls==1);
    assert(!rt::state.rootKnown); // Synthetic return site is not native E40.
    {
        rt::DrawScope draw(&ownerMain,-2,mainRows.data());
        assert(rt::state.drawing);
        rt::state.rootKnown=true;rt::state.root=&ownerMain;rt::state.rootX=123.5f;
        assert(rt::Row(&renderer,mainRow.data(),-12.25f,88.875f,nativeA5.data())==rowRax);
        assert(!rt::state.selected && rt::state.owner==&ownerMain);
    }
    assert(!rt::state.drawing && !rt::state.selected);
    assert(rowCalls==4 && finalCalls==4 && alignCalls==2 && managedCalls==2 && fontCalls==2 && glyphCalls==2);
    assert(Has("render_row","main-offset=-2") && Has("render_row","root-x=123.500"));
    assert(Has("render_row","a5=0") && Has("render_row","row64=7 rich-count=2 attachment-count=3"));
    assert(Has("render_row","main-offset=192") && Has("render_row","root-x=456.250"));
    assert(Has("render_final","pre-final-x=-12.250000") && Has("render_final","post-final-x=29.875000"));
    assert(Has("render_final","desc60=15.500000 desc68=4 desc72=-8 submitted-x=33.875000 submitted-y=75.625000"));
    assert(Has("render_whole_align","alignment-return=27.375000") && Has("render_glyph_align","alignment-return=39.625000"));
    assert(Has("render_font_measure","measurement-w=20.500000") && Has("render_glyph_measure","measurement-w=-13.125000"));
    // Float return payload is preserved even when logger formats another copy.
    fontBits=0x80000000;assert(Bits(rt::FontWidth<0>(&nativeFont,text,-7,rightDesc.data()))==fontBits);
    assert(fontCalls==3);
    assert(rt::At<float>(rightDesc.data(),4)==194 && rt::At<unsigned char>(rightDesc.data(),10)==2);
    assert(rt::At<float>(rightDesc.data(),60)==15.5f && rt::At<int>(rightDesc.data(),68)==4 && rt::At<int>(rightDesc.data(),72)==-8);
    DistinctLayoutBudget();
    GlyphRowOwnershipCases();
    std::puts("render_trace_fixture passed: native forward, nested scopes, original XY, distinct layout budget");
}
