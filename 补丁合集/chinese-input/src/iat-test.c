/* Isolated named-IAT test: does not call ModStart or install system hooks. */
#include "chinese-input-probe.c"
static UINT WINAPI original_name_a(HKL hkl,LPSTR buf,UINT cap) {
    (void)hkl;if(buf&&cap>=11){memcpy(buf,"modern.ime",11);return 10;}return 0;
}
int main(void) {
    char ansi[128];PFN_ImmGetIMEFileNameA volatile wrapper=h_ImmGetIMEFileNameA;
    r_ImmGetIMEFileNameA=original_name_a;g_mainModule=GetModuleHandleW(NULL);
    if(wrapper((HKL)0x08040804,ansi,sizeof(ansi))!=12||strcmp(ansi,"CINTLGNT.IME"))return 7;
    g_mainModule=NULL;
    if(wrapper((HKL)0x08040804,ansi,sizeof(ansi))!=10||strcmp(ansi,"modern.ime"))return 8;
    BYTE* image=(BYTE*)VirtualAlloc(NULL,8192,MEM_COMMIT|MEM_RESERVE,PAGE_READWRITE);
    if(!image)return 2;
    IMAGE_DOS_HEADER* dos=(IMAGE_DOS_HEADER*)image;dos->e_magic=IMAGE_DOS_SIGNATURE;dos->e_lfanew=0x100;
    IMAGE_NT_HEADERS64* nt=(IMAGE_NT_HEADERS64*)(image+0x100);nt->Signature=IMAGE_NT_SIGNATURE;nt->OptionalHeader.Magic=IMAGE_NT_OPTIONAL_HDR64_MAGIC;
    nt->OptionalHeader.DataDirectory[IMAGE_DIRECTORY_ENTRY_IMPORT].VirtualAddress=0x400;
    nt->OptionalHeader.DataDirectory[IMAGE_DIRECTORY_ENTRY_IMPORT].Size=40;
    IMAGE_IMPORT_DESCRIPTOR* desc=(IMAGE_IMPORT_DESCRIPTOR*)(image+0x400);desc->Name=0x500;desc->OriginalFirstThunk=0x600;desc->FirstThunk=0x700;
    strcpy_s((char*)image+0x500,32,"imm32.dll");
    *(ULONGLONG*)(image+0x600)=0x800;*(ULONGLONG*)(image+0x608)=0x840;
    strcpy_s((char*)image+0x802,32,"ImmGetContext");strcpy_s((char*)image+0x842,32,"UnrelatedAPI");
    *(void**)(image+0x700)=(void*)0x12345678;*(void**)(image+0x708)=(void*)0x12345678;
    HookSpec spec={"ImmGetContext",(void*)0x23456789,(void*)0x12345678};g_exeImageSize=8192;
    if(fixup_import_slots((HMODULE)image,&spec,1)!=1||*(void**)(image+0x700)!=spec.hook||*(void**)(image+0x708)!=spec.orig)return 3;
    if(fixup_import_slots((HMODULE)image,&spec,1)!=0)return 4;
    *(void**)(image+0x700)=(void*)0x34567890;
    if(fixup_import_slots((HMODULE)image,&spec,1)!=0||*(void**)(image+0x700)!=(void*)0x34567890)return 5;
    desc->FirstThunk=8191;if(fixup_import_slots((HMODULE)image,&spec,1)!=0)return 6;
    printf("current-PE named IAT: match + unrelated unchanged + idempotent + wrong pointer rejected + bounds; ANSI gate main/system behavior: PASS\n");
    VirtualFree(image,0,MEM_RELEASE);return 0;
}
