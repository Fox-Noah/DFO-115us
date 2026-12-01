// Native heading -> rich emitter -> IMAGE_INFO ownership, with offline oracles.
#include "../native_hooks.cpp"
#include <cstdlib>
#include <memory>
void Tooltip90Log(const char*,const char*) {}
namespace {
int checks,created,released,attached;
bool expectingHeader;
std::vector<std::unique_ptr<std::array<Byte,72>>> images;
void Check(bool ok,const char* text){++checks;if(!ok){std::printf("FAIL option visual: %s\n",text);std::exit(1);}}
std::uintptr_t __fastcall Heading(void* out,void*,int slot){*static_cast<std::wstring*>(out)=L"属性"+std::to_wstring(slot+1);return 0xfedcba9876543210ULL;}
void* __fastcall Format(void*,void* out,int,int slot){new(out)std::wstring(L"属性"+std::to_wstring(slot+1)+L"－Lv1（EXP 0.00%）");return out;}
void* __fastcall Assign(void* out,const wchar_t* text,std::size_t size){static_cast<std::wstring*>(out)->assign(text,size);return out;}
void __fastcall Destroy(void* data){++released;reinterpret_cast<std::wstring*>(data)->~basic_string();}
void* __fastcall Create(void* data,const wchar_t* path,int frame){
    ++created;new(data)std::wstring(path);Field<int>(data,32)=frame;return data;
}
std::uintptr_t __fastcall AppendImage(void* row,void* info){
    ++attached;auto copy=std::make_unique<std::array<Byte,72>>();
    new(copy->data())std::wstring(*reinterpret_cast<std::wstring*>(info));
    std::memcpy(copy->data()+32,static_cast<Byte*>(info)+32,40);
    auto* p=copy->data();images.push_back(std::move(copy));
    Field<Byte*>(row,136)=p;Field<Byte*>(row,144)=p+72;Field<Byte*>(row,152)=p+72;
    return 0x123456789abcdef0ULL;
}
std::uintptr_t __fastcall Rich(void* owner,int* line,void*,void* descriptor){
    Check(OptionDescriptor(descriptor),"title and effects use the persistent local native descriptor");
    Check(Field<int>(owner,2232)==(expectingHeader?0:3),"only the heading replaces character padding with an icon column");
    Check(Field<float>(owner,2236)==(expectingHeader?20.0f:2.0f),"native wrapping sees the actual reserved pixel width");
    for(int i=0;i<(expectingHeader?2:1);++i){
        auto* row=Field<Byte*>(owner,1640);std::memset(row,0,248);
        Field<int>(row,0)=(*line)++;Field<void*>(row,8)=descriptor;
        Field<wchar_t>(row,24)=L'x';Field<std::uint64_t>(row,40)=1;Field<std::uint64_t>(row,48)=7;
        Field<float>(row,224)=Field<float>(owner,2236);Field<int>(row,216)=1;
        Field<Byte*>(owner,1640)=row+248;
    }
    return 0x987654321abcdef0ULL;
}
}
int main(){
    auto* allocation=static_cast<Byte*>(VirtualAlloc(nullptr,0xef57000,MEM_RESERVE,PAGE_NOACCESS));
    Check(allocation&&VirtualAlloc(allocation+0xef55000,0x2000,MEM_COMMIT,PAGE_READWRITE),"isolated native descriptor page");
    image=reinterpret_cast<std::uintptr_t>(allocation);
    auto* native=allocation+DescriptorRvas[0];Field<float>(native,4)=180;
    Field<Byte>(native,112)=1;
    custom_growth::headerOriginal=Heading;custom_growth::format=Format;custom_growth::assign=Assign;custom_growth::destroy=Destroy;
    option_visual::create=Create;option_visual::append=AppendImage;option_visual::destroy=Destroy;richWrap=Rich;
    for(int ownerIndex=0;ownerIndex<2;++ownerIndex)for(int slot=0;slot<4;++slot){
        std::array<Byte,2600> owner{};std::array<std::array<Byte,248>,8> rows{};std::array<Byte,300> record{};
        Field<Byte*>(owner.data(),1632)=rows[0].data();Field<Byte*>(owner.data(),1640)=rows[0].data();Field<Byte*>(owner.data(),1648)=rows[0].data()+sizeof(rows);
        Field<int>(owner.data(),2232)=3;Field<float>(owner.data(),2236)=2;
        Field<std::uint16_t>(record.data(),239+slot*2)=custom_growth::Options.front().id;
        ContextScope scope(owner.data());context.equipment=true;context.nativePanel=true;context.newRandomOptions=true;
        std::wstring title;
        Check(CustomOptionHeading(&title,record.data(),slot)==0xfedcba9876543210ULL&&context.pendingOptionHeader==slot,"actual named heading arms only its own slot");
        std::array<Byte,64> payload{};int line=7;expectingHeader=true;
        Check(RichWrapFrom(owner.data(),&line,payload.data(),native,image+0x30a0000)==0x987654321abcdef0ULL&&line==9,"complete native return and multi-line cursor survive");
        auto* icon=Field<Byte*>(rows[0].data(),136);
        Check(icon&&Field<Byte*>(rows[0].data(),144)==icon+72,"first header fragment owns one native image record");
        Check(*reinterpret_cast<std::wstring*>(icon)==L"Interface2/ToolTipEquipment/ToolTip_Icon.img"&&Field<int>(icon,32)==14,"native gold crossed-arrow resource and frame");
        Check(Field<int>(icon,52)==2&&Field<float>(icon,56)==18&&Field<float>(icon,36)==2,"mode2 decoration preserves native X and reserves eighteen pixels");
        Check(!Field<void*>(rows[1].data(),136)&&Field<float>(rows[0].data(),224)==20&&Field<float>(rows[1].data(),224)==20,"wrapped headings align together and do not duplicate icons");
        Check(context.pendingOptionHeader==-1&&Field<int>(owner.data(),2232)==3&&Field<float>(owner.data(),2236)==2,"heading state and original insets restore before effects");
        expectingHeader=false;RichWrapFrom(owner.data(),&line,payload.data(),native,image+0x30a3cf0);
        Check(!Field<void*>(rows[2].data(),136)&&Field<float>(rows[2].data(),224)==2,"effect rows retain their own native layout without title icons");
        Check(Field<float>(native,4)==180&&Field<Byte>(native,112)==1,"shared descriptor remains unchanged");
        Field<std::uint16_t>(record.data(),239+slot*2)=1;CustomOptionHeading(&title,record.data(),slot);
        Check(context.pendingOptionHeader==-1,"unmanaged native options retain their existing decoration policy");
    }
    Check(created==8&&attached==8&&released==16,"each native image temporary and formatted title is released once");
    for(auto& info:images)reinterpret_cast<std::wstring*>(info->data())->~basic_string();
    images.clear();VirtualFree(allocation,0,MEM_RELEASE);
    std::printf("option visual fixture: %d checks; two owners, four slots, native image copies, wrapped heading column and effect isolation\n",checks);
}
