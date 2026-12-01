"""Remove stale 105 level prefixes from registered artifact selection names only."""
from pathlib import Path
import argparse,json,re,sys,zipfile
HERE=Path(__file__).resolve().parent;ROOT=HERE.parents[3];S=ROOT/'script'
sys.path.insert(0,str(HERE.parent/'custom-options'))
from skill_catalog import registry,field,strings

def main():
    ap=argparse.ArgumentParser(description=__doc__);ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true')
    args=ap.parse_args();args.work.mkdir(parents=True,exist_ok=True)
    index=dict(registry(S/'list/stackable.lst','stk'))
    original=strings(S/'string/stackable.uv.str')
    candidates={int(k[5:]) for k,v in original.items() if k.startswith('name_') and re.search(r'105\s*级.*神器.*自选',v)}
    # The imported string table locates native names; current registered source
    # names also cover locally authored additions and changed text bindings.
    for ident,rel in index.items():
        with (S/rel).open('rb') as stream:head=stream.read(4096)
        text=head.decode('utf-8-sig',errors='ignore').replace('\r\n','\n')
        if re.search(r'105\s*级.*神器.*自选',field(text,'name')):candidates.add(ident)
    changes=[]
    for ident in sorted(candidates):
        rel=index.get(ident)
        if not rel:continue
        path=S/rel;raw=path.read_bytes();text=path.read_text('utf-8-sig');name=field(text,'name')
        if not re.search(r'105\s*级.*神器.*自选',name):continue
        after=re.sub(r'105\s*级\s*(?=神器)', '',name)
        old='[name]\n\t`'+name+'`';new='[name]\n\t`'+after+'`'
        if text.count(old)!=1:raise ValueError('Unexpected name field '+rel)
        updated=text.replace(old,new,1)
        if updated.replace(new,old,1)!=text:raise ValueError('Non-name change '+rel)
        changes.append(dict(id=ident,path=rel,before=name,after=after,raw=raw,text=updated))
    if args.apply:
        with zipfile.ZipFile(args.work/'before.zip','a',zipfile.ZIP_DEFLATED) as z:
            saved=set(z.namelist())
            for r in changes:
                if (S/r['path']).read_bytes()!=r['raw']:raise ValueError('Source drift '+r['path'])
            for r in changes:
                if r['path'] not in saved:z.writestr(r['path'],r['raw'])
                data=r['text'].replace('\n','\r\n' if b'\r\n' in r['raw'] else '\n').encode('utf8')
                if r['raw'].startswith(b'\xef\xbb\xbf'):data=b'\xef\xbb\xbf'+data
                (S/r['path']).write_bytes(data)
    (args.work/'changes.json').write_text(json.dumps([{k:v for k,v in r.items() if k not in ('raw','text')} for r in changes],ensure_ascii=False,indent=2),encoding='utf8')
    (args.work/'paths.txt').write_text(''.join(r['path']+'\n'for r in changes),encoding='utf8')
    print(json.dumps(dict(candidates=len(candidates),renamed=len(changes),name_only=True,applied=args.apply),ensure_ascii=False))

if __name__=='__main__':main()
