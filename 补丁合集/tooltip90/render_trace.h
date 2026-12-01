#pragma once
#include <array>
#include <cstdint>
#include <cstddef>
#include <cstdio>
#include <cstring>
#include <intrin.h>
#include "font_clarity.h"

// The host owns binding, guards, hook installation and logging.
// No extra native measurement, renderer calls, text mutation or forced fields.
namespace tooltip90_render_trace {
using Byte = unsigned char;
template<class T> inline T& At(void* p, std::size_t n) {
    return *reinterpret_cast<T*>(static_cast<Byte*>(p)+n);
}
using LogFn = void(*)(const char*, const char*);
using TaggedFn = bool(*)(void* descriptor);
using RowFn = std::uintptr_t(__fastcall*)(void*,void*,float,float,void*);
using FinalFn = std::uintptr_t(__fastcall*)(void*,void*,void*,const wchar_t*,float*,float*);
using RootFn = float(__fastcall*)(void*);
using AlignFn = float(__fastcall*)(void*,const wchar_t*);
using ManagedAlignFn = float(__fastcall*)(void*,void*,const wchar_t*);
using FontMeasureFn = float(__fastcall*)(void*,const wchar_t*,int,void*);
using GlyphMeasureFn = float(__fastcall*)(void*,void*,std::uintptr_t,int,const wchar_t*,unsigned char);
inline std::uintptr_t image{};
inline LogFn log{};
inline TaggedFn tagged{};
inline RowFn rowOriginal{};
inline FinalFn finalOriginal{};
inline RootFn rootOriginal{};
inline AlignFn alignOriginal{};
inline ManagedAlignFn managedAlignOriginal{};
inline std::array<FontMeasureFn,8> fontOriginal{};
inline std::array<GlyphMeasureFn,8> glyphOriginal{};

struct TraceState {
    bool drawing{};
    bool selected{};
    void* owner{};
    void* root{};
    void* row{};
    void* desc{};
    unsigned sequence{};
    unsigned selectedRows{};
    unsigned events{};
    int mainOffset{};
    int line{};
    float rootX{};
    bool rootKnown{};
    unsigned nativeA5{};
    unsigned phase{}; // 1 whole align, 2 glyph align, 3 final transform
    std::uint64_t layoutSignature{};
    unsigned layoutGroup{};
};
inline thread_local TraceState state{};
inline constexpr unsigned LayoutLimit=8; // Each distinct layout gets at most 8 rows / 160 events.
struct LayoutKey { void* owner{}; std::uint64_t signature{}; };
inline thread_local std::array<LayoutKey,LayoutLimit> sampledLayouts{};
inline thread_local unsigned sessionGroups{};
inline void ResetSampling() { sampledLayouts={};sessionGroups=0; }

inline bool Tagged(void* desc) { return tagged && tagged(desc); }
inline void Emit(const char* event, const char* detail) {
    if(log && state.selected && state.events++<160)log(event,detail);
}
struct TextId { std::size_t length; std::uint64_t hash; };
inline TextId Identify(const wchar_t* p) {
    TextId id{0,1469598103934665603ull};
    if(p)for(;*p;++p) {++id.length;id.hash^=static_cast<unsigned short>(*p);id.hash*=1099511628211ull;}
    return id;
}
inline std::size_t Count(void* p,std::size_t begin,std::size_t end,std::size_t stride) {
    return (reinterpret_cast<std::uintptr_t>(At<void*>(p,end))-
        reinterpret_cast<std::uintptr_t>(At<void*>(p,begin)))/stride;
}
inline void HashBytes(std::uint64_t& hash,const void* data,std::size_t size) {
    const auto* bytes=static_cast<const Byte*>(data);
    for(std::size_t i=0;i<size;++i){hash^=bytes[i];hash*=1099511628211ull;}
}
template<class T> inline void HashField(std::uint64_t& hash,void* object,std::size_t offset) {
    HashBytes(hash,static_cast<Byte*>(object)+offset,sizeof(T));
}
// Hash semantic native contents, not vector allocation addresses or the Y cache
// that native Draw updates. No measurement, text construction or game calls.
inline std::uint64_t LayoutSignature(Byte* first,Byte* last,int offset) {
    std::uint64_t hash=1469598103934665603ull;
    HashBytes(hash,&offset,sizeof offset);
    const auto count=static_cast<std::size_t>((last-first)/248);
    HashBytes(hash,&count,sizeof count);
    for(auto* row=first;row<last;row+=248) {
        HashField<int>(hash,row,0);HashField<std::uint32_t>(hash,row,16);
        HashField<int>(hash,row,64);HashField<int>(hash,row,216);
        HashField<int>(hash,row,220);HashField<float>(hash,row,224);
        const auto length=At<std::uint64_t>(row,40);
        HashBytes(hash,&length,sizeof length);
        const auto* text=At<std::uint64_t>(row,48)<8
            ? reinterpret_cast<const wchar_t*>(row+24):At<const wchar_t*>(row,24);
        if(text && length)HashBytes(hash,text,static_cast<std::size_t>(length>4096?4096:length)*sizeof(wchar_t));
        const auto richCount=Count(row,96,104,28),attachments=Count(row,136,144,72);
        HashBytes(hash,&richCount,sizeof richCount);HashBytes(hash,&attachments,sizeof attachments);
        // Draw consumes span start/length/color/font at +0/+4/+8/+12.
        // Avoid hashing unknown tail bytes or padding as a layout change.
        if(richCount && richCount<=8192) {
            auto* spans=At<Byte*>(row,96);
            for(std::size_t i=0;i<richCount;++i)HashBytes(hash,spans+i*28,16);
        }
        auto* desc=At<void*>(row,8);HashBytes(hash,&desc,sizeof desc);
        if(desc) {
            HashField<float>(hash,desc,0);HashField<float>(hash,desc,4);
            HashField<unsigned char>(hash,desc,10);HashField<void*>(hash,desc,16);
            HashField<float>(hash,desc,60);HashField<int>(hash,desc,68);
            HashField<int>(hash,desc,72);HashField<float>(hash,desc,116);
        }
    }
    return hash;
}
inline void Common(char* dst,std::size_t size) {
    std::snprintf(dst,size,"owner=%p root=%p row=%p seq=%u line=%d main-offset=%d root-known=%u root-x=%.3f desc=%p a5=%u phase=%u layout=%016llx layout-group=%u",
        state.owner,state.root,state.row,state.sequence,state.line,state.mainOffset,
        state.rootKnown?1u:0u,double(state.rootX),state.desc,state.nativeA5,state.phase,
        static_cast<unsigned long long>(state.layoutSignature),state.layoutGroup);
}

// Enter AFTER the host has adapted main/comparison offset and BEFORE native Draw.
// A nested foreign Draw deactivates tracing and restores the outer state on exit.
struct DrawScope {
    TraceState previous;
    DrawScope(void* owner,int offset,void* rows):previous(state) {
        state={};
        bool owns=false;
        if(!rows || sessionGroups>=LayoutLimit)return;
        auto* first=At<Byte*>(rows,0);auto* last=At<Byte*>(rows,8);
        if(!first || last<first || (last-first)%248 || last-first>248*8192)return;
        for(auto* p=first;p<last;p+=248)if(Tagged(At<void*>(p,8))){owns=true;break;}
        if(owns) {
            const auto signature=LayoutSignature(first,last,offset);
            for(unsigned i=0;i<sessionGroups;++i)
                if(sampledLayouts[i].owner==owner && sampledLayouts[i].signature==signature)return;
            sampledLayouts[sessionGroups++]={owner,signature};
            state.drawing=true;state.owner=owner;state.mainOffset=offset;
            state.layoutSignature=signature;state.layoutGroup=sessionGroups;
        }
    }
    ~DrawScope(){state=previous;}
};
struct RowScope {
    TraceState previous;
    RowScope(void* row,float x,float y,void* a5):previous(state) {
        state.selected=false;
        if(state.drawing && Tagged(At<void*>(row,8)) && state.selectedRows<8
            && At<unsigned char>(At<void*>(row,8),10)==2) {
            ++state.selectedRows;state.selected=true;state.row=row;state.desc=At<void*>(row,8);
            state.sequence=state.selectedRows;state.line=At<int>(row,0);state.nativeA5=At<unsigned char>(a5,0);
            char common[320]{},detail[700]{};Common(common,sizeof common);
            std::snprintf(detail,sizeof detail,"%s input-x=%.3f input-y=%.3f row64=%d rich-count=%llu attachment-count=%llu row-extra-x=%.3f desc60=%.3f desc68=%d desc72=%d align=%u width=%.3f scale116=%.3f font=%p",
                common,double(x),double(y),At<int>(row,64),
                static_cast<unsigned long long>(Count(row,96,104,28)),
                static_cast<unsigned long long>(Count(row,136,144,72)),
                double(At<float>(row,224)),double(At<float>(state.desc,60)),
                At<int>(state.desc,68),At<int>(state.desc,72),At<unsigned char>(state.desc,10),
                double(At<float>(state.desc,4)),double(At<float>(state.desc,116)),At<void*>(state.desc,16));
            Emit("render_row",detail);
        }
    }
    ~RowScope(){auto n=state.selectedRows;auto e=state.events;state=previous;state.selectedRows=n;state.events=e;}
};
struct PhaseScope {
    unsigned previous;
    explicit PhaseScope(unsigned n):previous(state.phase){state.phase=n;}
    ~PhaseScope(){state.phase=previous;}
};

inline float __fastcall RootX(void* root) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress());
    const float result=rootOriginal(root);
    // The exact native E40 return site is supplied in the integration note.
    if(state.drawing && caller==image+0x6839f60) {
        state.root=root;state.rootX=result;state.rootKnown=true;
    }
    return result;
}
inline std::uintptr_t __fastcall Row(void* renderer,void* row,float x,float y,void* a5) {
    dnf_font_clarity::RowScope glyphScope(row,Tagged(At<void*>(row,8)));
    RowScope scope(row,x,y,a5);
    return rowOriginal(renderer,row,x,y,a5);
}
inline void AlignmentLog(const char* event,void* desc,const wchar_t* text,float width,unsigned align,float result) {
    if(!state.selected || desc!=state.desc)return;
    const auto id=Identify(text);char common[320]{},detail[650]{};Common(common,sizeof common);
    std::snprintf(detail,sizeof detail,"%s align-before=%u width-before=%.3f width-after=%.3f scale116=%.3f font=%p text-length=%llu text-hash=%016llx alignment-return=%.6f",
        common,align,double(width),double(At<float>(desc,4)),double(At<float>(desc,116)),At<void*>(desc,16),
        static_cast<unsigned long long>(id.length),static_cast<unsigned long long>(id.hash),double(result));
    Emit(event,detail);
}
inline float __fastcall Align(void* desc,const wchar_t* text) {
    PhaseScope phase(1);
    // The native target early-outs on null desc/text/font (146ea08b8..cf); a
    // real caller passes desc=0 through the null arm at 146ea082e. Mirror it or
    // this probe derefs a null descriptor before the original gets a chance.
    if(!desc || !text || !At<void*>(desc,16))return alignOriginal(desc,text);
    const float width=At<float>(desc,4);const auto a=At<unsigned char>(desc,10);
    const float result=alignOriginal(desc,text);AlignmentLog("render_whole_align",desc,text,width,a,result);return result;
}
inline float __fastcall ManagedAlign(void* manager,void* desc,const wchar_t* text) {
    PhaseScope phase(2);
    // Native 14700b6d8..e6 early-outs on null text and desc->font.
    if(!desc || !text || !At<void*>(desc,16))return managedAlignOriginal(manager,desc,text);
    const float width=At<float>(desc,4);const auto a=At<unsigned char>(desc,10);
    const float result=managedAlignOriginal(manager,desc,text);AlignmentLog("render_glyph_align",desc,text,width,a,result);return result;
}
inline std::uintptr_t __fastcall Final(void* renderer,void* desc,void* font,const wchar_t* text,float* x,float* y) {
    PhaseScope phase(3);const float beforeX=*x,beforeY=*y;
    const auto result=finalOriginal(renderer,desc,font,text,x,y);
    if(state.selected && desc==state.desc) {
        const auto id=Identify(text);char common[320]{},detail[720]{};Common(common,sizeof common);
        std::snprintf(detail,sizeof detail,"%s font=%p text-length=%llu text-hash=%016llx pre-final-x=%.6f pre-final-y=%.6f post-final-x=%.6f post-final-y=%.6f desc60=%.6f desc68=%d desc72=%d submitted-x=%.6f submitted-y=%.6f rax=%016llx",
            common,font,static_cast<unsigned long long>(id.length),static_cast<unsigned long long>(id.hash),
            double(beforeX),double(beforeY),double(*x),double(*y),double(At<float>(desc,60)),At<int>(desc,68),At<int>(desc,72),
            double(*x+At<int>(desc,68)),double(*y+At<int>(desc,72)),static_cast<unsigned long long>(result));
        Emit("render_final",detail);
    }
    return result;
}
inline void MeasurementLog(const char* event,void* font,const wchar_t* text,float value,std::uintptr_t caller) {
    if(!state.selected)return;
    const auto id=Identify(text);char common[320]{},detail[620]{};Common(common,sizeof common);
    std::snprintf(detail,sizeof detail,"%s native-object=%p caller-rva=%llx text-length=%llu text-hash=%016llx measurement-w=%.6f",
        common,font,static_cast<unsigned long long>(caller-image),static_cast<unsigned long long>(id.length),
        static_cast<unsigned long long>(id.hash),double(value));Emit(event,detail);
}
// Optional method hooks. Bind ONLY after verifying the actual native target ABI.
// These capture its existing return; neither issues an additional measurement.
template<std::size_t N> inline float FontWidthFrom(void* font,const wchar_t* text,int length,void* desc,std::uintptr_t caller) {
    const float result=fontOriginal[N](font,text,length,desc);
    MeasurementLog("render_font_measure",font,text,result,caller);return result;
}
template<std::size_t N> inline float __fastcall FontWidth(void* font,const wchar_t* text,int length,void* desc) {
    return FontWidthFrom<N>(font,text,length,desc,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
template<std::size_t N> inline float __fastcall GlyphWidth(void* manager,void* glyph,std::uintptr_t zero,int length,const wchar_t* text,unsigned char flag) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress());
    const float result=glyphOriginal[N](manager,glyph,zero,length,text,flag);
    MeasurementLog("render_glyph_measure",glyph,text,result,caller);return result;
}
} // namespace tooltip90_render_trace
