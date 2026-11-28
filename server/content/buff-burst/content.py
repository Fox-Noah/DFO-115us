"""Apply bounded burst-window table and text rules to the one script/ source."""
from pathlib import Path
from collections import Counter
import argparse,json,re

TAG=re.compile(r'`(?:\\.|[^`\\])*`|(?m:^\[([^\]\r\n]+)\][ \t]*\r?$)')
NUM=re.compile(r'(?<![\w.])-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?')

def tables(text):
    tags=[m for m in TAG.finditer(text)if m[1]is not None];scope='shared';counts=Counter();out={}
    for i,m in enumerate(tags):
        tag=m[1]
        if tag in ('dungeon','pvp'):scope=tag
        if tag in ('level info','static data','cool time'):
            key=(tag,scope,counts[(tag,scope)]);counts[(tag,scope)]+=1
            stop=tags[i+1].start()if i+1<len(tags)else len(text)
            out[key]=(m.end(),stop,list(NUM.finditer(text[m.end():stop])))
        if tag in ('/dungeon','/pvp'):scope='shared'
    return out

def apply_tables(text,rules):
    for rule in rules:
        key=(rule['tag'],rule['scope'],rule['ordinal']);all_tables=tables(text)
        if key not in all_tables:raise ValueError('Missing table '+str(key))
        start,stop,tokens=all_tables[key];values=[t[0]for t in tokens];edits=[]
        if rule['kind']=='level_columns':
            width=int(values[0]);assert (len(values)-1)%width==0
            expand_from = rule.get('expand_from', [])
            if isinstance(expand_from, int):
                expand_from = [expand_from]
            if width in expand_from and width < rule['width']:
                target_width = rule['width']
                rows = [values[i:i+width] + ['0']*(target_width-width)
                        for i in range(1, len(values), width)]
                text = (text[:start] + '\n\t' + '\t'.join([str(target_width)] +
                        [cell for row in rows for cell in row]) + '\n' + text[stop:])
                start,stop,tokens=tables(text)[key]
                values=[t[0]for t in tokens]
                width=target_width
            assert width==rule['width']
            rows=(len(values)-1)//width
            for col,targets in rule['columns'].items():
                assert len(targets)in (1,rows)
                edits.extend((1+i*width+int(col),targets[0]if len(targets)==1 else targets[i])for i in range(rows))
        elif rule['kind']=='static_cells':edits=[(int(i),v)for i,v in rule['cells'].items()]
        elif rule['kind']=='values':
            assert len(values)==len(rule['values'])
            edits=list(enumerate(rule['values']))
        else:raise ValueError('Unknown table operation '+rule['kind'])
        for i,value in sorted(edits,reverse=True):
            t=tokens[i];text=text[:start+t.start()]+str(value)+text[start+t.end():]
    return text

def occurrence(text,left,body,right):
    needle=left+body+right;at=text.find(needle)
    if at<0:return None
    if text.find(needle,at+1)>=0:raise ValueError('Ambiguous text anchor')
    return at+len(left)

def apply_text(text,rules):
    edits=[]
    for rule in rules:
        at=occurrence(text,rule['left_after'],rule['after'],rule['right_after'])
        if at is not None:continue
        at=occurrence(text,rule['left_before'],rule['before'],rule['right_before'])
        if at is not None:edits.append((at,at+len(rule['before']),rule['after']));continue
        raise ValueError('Text rule no longer matches original or final context')
    for start,stop,value in sorted(edits,reverse=True):text=text[:start]+value+text[stop:]
    return text

def validate_source(text):
    # Reject bare empty records, without treating a quoted string's contents
    # or an intentional TAB-only S06 string as formatting whitespace.
    quoted=[(m.start(),m.end())for m in re.finditer(r'`(?:\\.|[^`\\])*`',text)]
    lines=text.split('\n')
    if lines and lines[-1]=='':lines.pop()
    offset=0
    for number,line in enumerate(lines,1):
        in_string=any(start<offset<end for start,end in quoted)
        if line.removesuffix('\r')==''and not in_string:
            raise ValueError(f'Blank source line {number} would emit an empty PVF string cell')
        offset+=len(line)+1

def transform(text,rule):
    validate_source(text)
    updated=apply_text(apply_tables(text,rule['tables']),rule['text'])
    validate_source(updated)
    return updated

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode',choices=['check','apply'])
    parser.add_argument('--script-root',type=Path,required=True)
    parser.add_argument('--output',type=Path,required=True,help='Small reports and explicit modified-path list directory')
    parser.add_argument('--rules',type=Path,default=Path(__file__).with_name('rules.json'))
    args=parser.parse_args();root=args.script_root.resolve();rules=json.loads(args.rules.read_text('utf8'))
    pending=[];report=[]
    # Validate every rule before any write; do not partly apply a stale rule set.
    for rule in rules['files']:
        path=(root/rule['path']).resolve()
        if not path.is_relative_to(root):raise ValueError('Rule escapes script root')
        raw=path.read_bytes();encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
        original=raw.decode(encoding);newline='\r\n'if'\r\n'in original else'\n'
        try:updated=transform(original.replace('\r\n','\n'),rule).replace('\n',newline).encode(encoding)
        except (ValueError,AssertionError)as error:raise ValueError(rule['path']+': '+str(error))from error
        changed=updated!=raw;report.append(dict(path=rule['path'],changed=changed,table_rules=len(rule['tables']),text_rules=len(rule['text'])))
        if changed:pending.append((path,raw,updated,rule['path']))
    if args.mode=='apply':
        for path,before,after,rel in pending:
            if path.read_bytes()!=before:raise ValueError('Concurrent source edit: '+rel)
        for path,before,after,rel in pending:path.write_bytes(after)
    args.output.mkdir(parents=True,exist_ok=True)
    (args.output/'changed_paths.txt').write_text(''.join(rel+'\n'for p,b,a,rel in pending),encoding='utf8')
    (args.output/'verification.json').write_text(json.dumps(dict(mode=args.mode,files=len(report),changed=len(pending),rows=report),ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps(dict(mode=args.mode,files=len(report),changed=len(pending),script_root=str(root),pvf_packaging='not performed; use changed_paths.txt with explicit pvf-sync')))

if __name__=='__main__':main()
