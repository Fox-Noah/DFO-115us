// Native region-map action controls. Keep their owners and event bindings;
// remove the retired hell-party actions after every native visibility writer.
using MapRefresh=void(__fastcall*)(void*,unsigned char,void*);
using HellMode=std::uintptr_t(__fastcall*)(void*,char);
using ActionVisible=std::uintptr_t(__fastcall*)(void*,unsigned,unsigned char);
using FindAction=Ref*(__fastcall*)(void*,Ref*,const wchar_t*);
inline MapRefresh mapRefreshOriginal{};
inline HellMode hellModeOriginal{};
inline ActionVisible actionVisibleOriginal{};
inline FindAction findMapButton{},findMapImage{};
inline void HideHellActions(void* owner){
 auto root=At<void*>(owner,2304);if(!root)return;
 for(auto name:{L"IDC_WORLDMAP_HELLPARTY_BUTTON",L"IDC_WORLDMAP_HELLPARTY_EVENT_BUTTON"}){Ref ref{};findMapButton(root,&ref,name);Visible(ref.object,false);Release(ref);}
 Ref ref{};findMapImage(root,&ref,L"IDC_WORLDMAP_HELLPARTY_PCBANG_BENEFIT");Visible(ref.object,false);Release(ref);
}
inline void __fastcall RefreshMapActions(void* owner,unsigned char visible,void* selection){mapRefreshOriginal(owner,visible,selection);HideHellActions(owner);}
inline std::uintptr_t __fastcall RefreshHellMode(void* owner,char mode){const auto result=hellModeOriginal(owner,mode);HideHellActions(owner);return result;}
inline std::uintptr_t __fastcall ShowMapAction(void* owner,unsigned action,unsigned char visible){return actionVisibleOriginal(owner,action,action==1?0:visible);}
