/* Shared schema-1 reader: no discovery, no recursive paths, fail closed. */
#ifndef HOST_CONFIG_H
#define HOST_CONFIG_H
#include <windows.h>
#include <stdio.h>
#include <string.h>
typedef struct { int hostEnabled, pluginEnabled, havePlugin; char name[128]; } HostConfig;
static const char* hc_ws(const char* p) { while (*p==' '||*p=='\r'||*p=='\n'||*p=='\t') ++p; return p; }
static int hc_take(const char** p, char c) { *p=hc_ws(*p); if (**p!=c) return 0; ++*p; return 1; }
static int hc_string(const char** p, char* out, size_t cap) {
    size_t n=0; if (!hc_take(p,'"')) return 0;
    while (**p && **p!='"') {
        unsigned char c=(unsigned char)*(*p)++;
        if (c<32) return 0;
        if (c=='\\') {
            c=(unsigned char)*(*p)++;
            if (c=='u') {
                unsigned cp=0; int i;
                for (i=0;i<4;i++) { unsigned char d=(unsigned char)**p; unsigned v;
                    if(d>='0'&&d<='9')v=d-'0'; else if(d>='a'&&d<='f')v=d-'a'+10; else if(d>='A'&&d<='F')v=d-'A'+10; else return 0;
                    ++*p; cp=cp*16+v;
                }
                if (!cp || (cp>=0xd800&&cp<=0xdfff) || n+3>=cap) return 0;
                if(cp<0x80)out[n++]=(char)cp;
                else if(cp<0x800){out[n++]=(char)(0xc0|(cp>>6));out[n++]=(char)(0x80|(cp&63));}
                else{out[n++]=(char)(0xe0|(cp>>12));out[n++]=(char)(0x80|((cp>>6)&63));out[n++]=(char)(0x80|(cp&63));}
                continue;
            }
            if(c!='"'&&c!='\\'&&c!='/')return 0;
        }
        if(n+1>=cap)return 0;out[n++]=(char)c;
    }
    if(!hc_take(p,'"'))return 0;out[n]=0;return 1;
}
static int hc_bool(const char** p,int* out) {
    *p=hc_ws(*p);if(strncmp(*p,"true",4)==0){*p+=4;*out=1;return 1;}
    if(strncmp(*p,"false",5)==0){*p+=5;*out=0;return 1;}return 0;
}
static int hc_plugin(const char** p,HostConfig* c) {
    unsigned fields=0; char key[32],path[64]; int entry=0;
    if(!hc_take(p,'{'))return 0;
    for(;;){unsigned bit=0;
        if(!hc_string(p,key,sizeof(key))||!hc_take(p,':'))return 0;
        if(!strcmp(key,"name")){bit=1;if(!hc_string(p,c->name,sizeof(c->name))||strcmp(c->name,"\xe4\xb8\xad\xe6\x96\x87\xe8\xbe\x93\xe5\x85\xa5\xe6\x94\xaf\xe6\x8c\x81"))return 0;}
        else if(!strcmp(key,"path")){bit=2;if(!hc_string(p,path,sizeof(path))||strcmp(path,"ChineseInputProbe.dll"))return 0;}
        else if(!strcmp(key,"enabled")){bit=4;if(!hc_bool(p,&c->pluginEnabled))return 0;}
        else if(!strcmp(key,"entrypoint")){bit=8;if(!hc_bool(p,&entry)||!entry)return 0;}
        else return 0;
        if(fields&bit)return 0;fields|=bit;*p=hc_ws(*p);
        if(**p=='}'){++*p;break;}if(!hc_take(p,','))return 0;
    }
    c->havePlugin=1;return fields==15;
}
static int hc_parse(const char* p,HostConfig* c) {
    unsigned fields=0; char key[32]; int b;
    memset(c,0,sizeof(*c));
    if(!hc_take(&p,'{'))return 0;
    for(;;){unsigned bit=0;
        if(!hc_string(&p,key,sizeof(key))||!hc_take(&p,':'))return 0;
        if(!strcmp(key,"schema")){bit=1;p=hc_ws(p);if(*p!='1')return 0;++p;}
        else if(!strcmp(key,"hostEnabled")){bit=2;if(!hc_bool(&p,&c->hostEnabled))return 0;}
        else if(!strcmp(key,"recurse")){bit=4;if(!hc_bool(&p,&b)||b)return 0;}
        else if(!strcmp(key,"autoDiscover")){bit=8;if(!hc_bool(&p,&b)||b)return 0;}
        else if(!strcmp(key,"plugins")){bit=16;if(!hc_take(&p,'['))return 0;
            if(!hc_plugin(&p,c))return 0;
            if(!hc_take(&p,']'))return 0;
        }else return 0;
        if(fields&bit)return 0;fields|=bit;p=hc_ws(p);
        if(*p=='}'){++p;break;}if(!hc_take(&p,','))return 0;
    }
    return fields==31 && (!c->pluginEnabled || c->hostEnabled) && !*hc_ws(p);
}
static int hc_read(const wchar_t* dir,HostConfig* c) {
    wchar_t path[MAX_PATH]; char buf[8193]; size_t n; FILE* f;
    memset(c,0,sizeof(*c));
    if(swprintf_s(path,MAX_PATH,L"%s\\.115us-mods\\plugins.json",dir)<0)return 0;
    if(_wfopen_s(&f,path,L"rb") || !f)return 0;
    n=fread(buf,1,sizeof(buf)-1,f);if(ferror(f)||!feof(f)){fclose(f);return 0;}fclose(f);
    if(memchr(buf,0,n))return 0;buf[n]=0;
    if(!MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,buf,(int)n,NULL,0))return 0;
    if(!hc_parse(buf,c)){memset(c,0,sizeof(*c));return 0;}return 1;
}
#endif
