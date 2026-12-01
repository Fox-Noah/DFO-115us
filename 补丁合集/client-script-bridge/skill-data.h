// Load-time skill data overlays. Lua remains owned by the configuration worker;
// client threads consume immutable rules and use the client's record allocator.
#include <bcrypt.h>
#include <memory>
#include <vector>
#include <set>
#include <cstdint>
#include <algorithm>
#include <limits>
#pragma comment(lib,"bcrypt.lib")

struct NativeRecord {uint64_t cursor;unsigned char* begin;unsigned char* end;unsigned char* capacity;};
static_assert(sizeof(NativeRecord)==32,"verified client record layout");
using ResizeCells=void(__fastcall*)(void*,size_t);
using ReleaseRecord=void(__fastcall*)(NativeRecord*);
static ResizeCells resizeCells;
static ReleaseRecord releaseRecord;
struct NumericEdit {size_t at;unsigned char type;int32_t before,after;};
struct SkillModify {std::wstring path;std::string expected;std::vector<NumericEdit> edits;};
struct SkillAppend {std::wstring index,manifest,path;std::string expected,manifestExpected,definitionExpected;int id;};
struct SkillConfig {unsigned generation=0;std::vector<SkillModify> modify;std::vector<SkillAppend> append;};
static std::shared_ptr<const SkillConfig> activeSkills=std::make_shared<SkillConfig>();
static std::atomic<unsigned> skillApplied{0},skillRejected{0};

static std::string dataSha(const unsigned char* data,size_t size) {
    if(size>1024*1024)return {};
    BCRYPT_ALG_HANDLE alg=nullptr;BCRYPT_HASH_HANDLE hash=nullptr;
    DWORD bytes=0,length=0;unsigned char digest[32];std::vector<unsigned char> object;
    bool ok=BCryptOpenAlgorithmProvider(&alg,BCRYPT_SHA256_ALGORITHM,nullptr,0)>=0;
    if(ok)ok=BCryptGetProperty(alg,BCRYPT_OBJECT_LENGTH,reinterpret_cast<PUCHAR>(&length),sizeof(length),&bytes,0)>=0;
    if(ok){object.resize(length);ok=BCryptCreateHash(alg,&hash,object.data(),length,nullptr,0,0)>=0;}
    if(ok)ok=BCryptHashData(hash,const_cast<PUCHAR>(data),static_cast<ULONG>(size),0)>=0 && BCryptFinishHash(hash,digest,sizeof(digest),0)>=0;
    if(hash)BCryptDestroyHash(hash);if(alg)BCryptCloseAlgorithmProvider(alg,0);
    if(!ok)return {};
    char text[65];for(int i=0;i<32;++i)std::snprintf(text+i*2,3,"%02x",digest[i]);return text;
}
// These selected code windows have no PE base relocations. Unlike a short
// prologue guard, the body hash also protects their internal resource/queue calls.
static bool nativeBodyMatches(unsigned char* image,size_t rva,size_t size,const char* expected){return dataSha(image+rva,size)==expected;}
static bool span(const NativeRecord* r,size_t& size) {
    if(reinterpret_cast<uintptr_t>(r)<65536 || !r->begin)return false;
    auto first=reinterpret_cast<uintptr_t>(r->begin),last=reinterpret_cast<uintptr_t>(r->end),cap=reinterpret_cast<uintptr_t>(r->capacity);
    if(last<first || cap<last || cap-first>1024*1024 || (last-first)%5 || (cap-first)%5)return false;
    size=last-first;return true;
}
static std::wstring canonical(const wchar_t* prefix,const wchar_t* name) {
    if(!name)return {};
    std::wstring result=prefix?prefix:L"";
    if(!result.empty() && result.back()!=L'/' && result.back()!=L'\\')result+=L'/';
    result+=name;
    if(result.size()>240)return {};
    for(auto& c:result){if(c==L'\\')c=L'/';else if(c>=L'A' && c<=L'Z')c+=L'a'-L'A';}
    return result;
}
static std::wstring asciiPath(const char* text) {
    std::wstring path;
    for(const unsigned char* p=reinterpret_cast<const unsigned char*>(text);*p;++p){
        if(*p<32 || *p>126)return {};path+=static_cast<wchar_t>(*p);
    }
    path=canonical(L"",path.c_str());
    if(path.empty() || path.front()==L'/' || path.find(L"..")!=std::wstring::npos || path.find(L':')!=std::wstring::npos)return {};
    return path;
}
static bool suffix(const std::wstring& path,const wchar_t* ending) {size_t n=std::wcslen(ending);return path.size()>=n && path.compare(path.size()-n,n,ending)==0;}
static bool skillPath(const std::wstring& p){return p.rfind(L"skill/",0)==0 && suffix(p,L".skl");}
static bool skillIndex(const std::wstring& p){return p.rfind(L"skill/",0)==0 && p.find(L'/',6)==std::wstring::npos && suffix(p,L"skill.lst");}
static int32_t valueAt(const unsigned char* p){int32_t value;std::memcpy(&value,p+1,4);return value;}
static void putValue(unsigned char* p,int32_t value){std::memcpy(p+1,&value,4);}
static bool indexShape(const unsigned char* data,size_t size) {
    if(!size || size%10)return false;
    std::set<int32_t> ids;
    for(size_t i=0;i<size;i+=10)if(data[i]!=0 || data[i+5]!=6 || valueAt(data+i)<0 || !ids.insert(valueAt(data+i)).second)return false;
    return true;
}
static void skillNotice(const std::wstring& path,const char* status,unsigned count,unsigned gen,bool synthetic=false,bool probe=false) {
    char name[241];for(size_t i=0;i<path.size();++i)name[i]=path[i]<128?static_cast<char>(path[i]):'?';name[path.size()]=0;
    char line[460];std::snprintf(line,sizeof(line),"skill_data=%s path=%s count=%u generation=%u synthetic=%d origin=%s",status,name,count,gen,synthetic,synthetic?"host_fixture":probe?"native_record_probe":"consumer");logLine(line);
}
// This function never stores a client pointer or calls Lua. Original records are
// untouched until every precondition for the whole file has passed.
static bool applySkillRecord(NativeRecord* record,const std::wstring& path,bool synthetic=false,bool probe=false) {
    auto config=std::atomic_load(&activeSkills);
    const SkillModify* modification=nullptr;
    std::vector<const SkillAppend*> additions;
    for(auto& rule:config->modify)if(rule.path==path)modification=&rule;
    for(auto& rule:config->append)if(rule.index==path)additions.push_back(&rule);
    if(!modification && additions.empty())return false;
    const char* failure=nullptr;size_t size=0;
    if(!span(record,size))failure="invalid_record";
    std::string before;if(!failure)before=dataSha(record->begin,size);
    if(!failure && (before.empty() || (modification && before!=modification->expected)))failure="body_changed";
    for(auto rule:additions)if(!failure && before!=rule->expected)failure="index_changed";
    std::vector<unsigned char> next;
    if(!failure)next.assign(record->begin,record->end);
    if(!failure && modification)for(auto& edit:modification->edits){
        if(edit.at>=size/5 || next[edit.at*5]!=edit.type || valueAt(next.data()+edit.at*5)!=edit.before){failure="edit_guard_failed";break;}
        putValue(next.data()+edit.at*5,edit.after);
    }
    if(!failure && !additions.empty() && !indexShape(next.data(),next.size()))failure="invalid_index";
    for(auto rule:additions){
        if(failure)break;
        for(size_t i=0;i<next.size();i+=10)if(valueAt(next.data()+i)==rule->id){failure="id_collision";break;}
        if(failure)break;
        if(!originalRead || !releaseRecord || !resizeCells){failure="native_record_api_unavailable";break;}
        // Manifest and actual file are read by the original PVF consumer. Their
        // string offsets belong to the live client pool, never a foreign PVF.
        NativeRecord* manifest=nullptr;size_t manifestSize=0;
        bool found=originalRead(reinterpret_cast<void**>(&manifest),L"",rule->manifest.c_str(),false);
        unsigned char pair[10];bool selected=false;
        if(!found || !span(manifest,manifestSize) || dataSha(manifest->begin,manifestSize)!=rule->manifestExpected || !indexShape(manifest->begin,manifestSize))failure="manifest_changed_or_missing";
        if(!failure)for(size_t i=0;i<manifestSize;i+=10)if(valueAt(manifest->begin+i)==rule->id){std::memcpy(pair,manifest->begin+i,10);selected=true;break;}
        if(manifest)releaseRecord(manifest);
        if(!failure && !selected)failure="manifest_id_missing";
        NativeRecord* definition=nullptr;size_t definitionSize=0;
        if(!failure){
            found=originalRead(reinterpret_cast<void**>(&definition),L"",rule->path.c_str(),false);
            if(!found || !span(definition,definitionSize) || !definitionSize || dataSha(definition->begin,definitionSize)!=rule->definitionExpected)failure="definition_changed_or_missing";
        }
        if(definition)releaseRecord(definition);
        if(!failure)next.insert(next.end(),pair,pair+10);
    }
    if(!failure && next.size()>1024*1024)failure="record_limit";
    if(!failure && next.size()!=size){
        if(!resizeCells)failure="native_resize_unavailable";
        else {resizeCells(&record->begin,next.size()/5);size_t actual=0;if(!span(record,actual) || actual!=next.size())failure="native_resize_failed";}
    }
    if(failure){++skillRejected;skillNotice(path,failure,0,config->generation,synthetic,probe);return false;}
    std::memcpy(record->begin,next.data(),next.size());++skillApplied;
    skillNotice(path,additions.empty()?"modified":"appended",static_cast<unsigned>(modification?modification->edits.size():additions.size()),config->generation,synthetic,probe);
    std::string after=dataSha(record->begin,next.size());char line[200];std::snprintf(line,sizeof(line),"skill_record_hash before=%s after=%s",before.c_str(),after.c_str());logLine(line);
    return true;
}

// Optional diagnostic requested by the configuration. Runs once on the genuine
// successful index-loading thread, after PVF initialization. These temporary
// records are released, never installed as player objects; this is not a cast.
static std::atomic<bool> skillProbeRequested{false},skillProbeDone{false};
static void probeNativeSkillRecords() {
    if(!skillProbeRequested.load() || !originalRead || !resizeCells || !releaseRecord || skillProbeDone.exchange(true))return;
    auto config=std::atomic_load(&activeSkills);std::set<std::wstring> paths;
    for(auto& rule:config->modify)paths.insert(rule.path);
    for(auto& rule:config->append)paths.insert(rule.index);
    char line[160];std::snprintf(line,sizeof(line),"skill_probe=start records=%zu thread=%lu gameplay=0",paths.size(),GetCurrentThreadId());logLine(line);
    for(auto& path:paths){
        NativeRecord* record=nullptr;
        try {
            bool loaded=originalRead(reinterpret_cast<void**>(&record),L"",path.c_str(),false);
            if(loaded && record)applySkillRecord(record,path,false,true);
            else skillNotice(path,"probe_file_missing",0,config->generation,false,true);
        } catch(...){logLine("skill_probe=native_exception");}
        if(record)releaseRecord(record);
    }
    logLine("skill_probe=finished records_released=1 gameplay=0");
}

static bool installSkillRecordAPI(unsigned char* image) {
    const unsigned char resizeGuard[]={0x48,0x89,0x5c,0x24,0x10,0x57,0x48,0x83,0xec,0x20,0x4c,0x8b,0x59,0x08,0x4c,0x8b,0xd2};
    const unsigned char releaseGuard[]={0x48,0x85,0xc9,0x74,0x7c,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0xd9,0x48,0x8b,0x49,0x08};
    const unsigned char loaderGuard[]={0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x6c,0x24,0x10,0x48,0x89,0x74,0x24,0x18,0x57,0x48,0x83,0xec,0x30};
    if(std::memcmp(image+0x7ccf1f0,resizeGuard,sizeof(resizeGuard)) || std::memcmp(image+0x708cb50,releaseGuard,sizeof(releaseGuard)) || std::memcmp(image+0x7ccf2b0,loaderGuard,sizeof(loaderGuard))){logLine("skill_record_api=guard_rejected");return false;}
    resizeCells=reinterpret_cast<ResizeCells>(image+0x7ccf1f0);releaseRecord=reinterpret_cast<ReleaseRecord>(image+0x708cb50);
    logLine("skill_record_api=installed load_time_only cursor_preserved=1");return true;
}
