"""Repair confirmed top-level HP/MP tag-value confusion in the combat catalog.

TAB is semantic in the production PVF compiler. Do not deindent enum payloads.
This utility edits only registered, selected combat gear and saves target sources.
"""
from pathlib import Path
import argparse,json,re,zipfile
from collect import ROOT

def repairs(text):
    paired=set(re.findall(r'(?m)^\s*\[/([^\]\r\n]+)\]\s*$',text))
    stack=[];quoted=False;out=[];changes=[]
    for number,line in enumerate(text.splitlines(keepends=True),1):
        m=re.fullmatch(r'([ \t]*)\[([^\]]+)\]([ \t]*\r?\n|[ \t]*)',line)
        if m and not quoted:
            indent,tag,tail=m.groups()
            if tag.startswith('/'):
                key=tag[1:]
                if key in stack:stack=stack[:len(stack)-1-stack[::-1].index(key)]
            else:
                if not stack and tag.lower() in ('hp max','mp max'):
                    replacement='['+tag.upper()+']'+tail
                    if replacement!=line:
                        changes.append(dict(line=number,before=line.rstrip(),after=replacement.rstrip()))
                        line=replacement
                if tag in paired:stack.append(tag)
        if line.count('`')%2:quoted=not quoted
        out.append(line)
    return ''.join(out),changes

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--work',type=Path,required=True);parser.add_argument('--apply',action='store_true');args=parser.parse_args()
    items=json.loads((args.work.parent/'equipment.json').read_text('utf8'));changes=[];pending=[]
    for item in items:
        path=ROOT/'script'/item['path'];raw=path.read_bytes();text=raw.decode('utf-8-sig');after,fields=repairs(text)
        if fields:
            pending.append((item['path'],raw,(b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'')+after.encode('utf8')))
            changes.append(dict(id=item['id'],path=item['path'],name=item['name'],fields=fields))
    if args.apply and pending:
        with zipfile.ZipFile(args.work/'fields-before.zip','x',zipfile.ZIP_DEFLATED) as saved:
            for path,before,after in pending:saved.writestr(path,before)
        for path,before,after in pending:
            target=ROOT/'script'/path
            assert target.read_bytes()==before,path
            target.write_bytes(after)
        (args.work/'field-paths.txt').write_text('\n'.join(p for p,_,_ in pending)+'\n','utf8')
    (args.work/'field-repairs.json').write_text(json.dumps(changes,ensure_ascii=False,indent=2),'utf8')
    print(json.dumps(dict(files=len(pending),fields=sum(len(r['fields']) for r in changes),applied=args.apply)))
if __name__=='__main__':main()
