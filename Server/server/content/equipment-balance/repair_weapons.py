"""Repair conflicting native growth blocks and retain weapon-defining effects."""
from pathlib import Path
from collections import defaultdict
import argparse,json,re,statistics,zipfile
from pvf_text import units,payload,numbers
from nominal import proposal

ROOT=Path(__file__).resolve().parents[4]
DESIGN=json.loads((Path(__file__).parent/'weapon-design.json').read_text('utf8'))
ATTACK=('equipment physical attack','equipment magical attack','separate attack')

def growth(text):
    blocks=[(u,a,b) for k,u,a,b in units(text) if k=='level linear ability']
    if len(blocks)<2:return text,[]
    fields=[]
    for u,a,b in blocks:
        children={k:v for k,v,c,d in units(u[u.find('\n')+1:u.rfind('[/level linear ability]')])}
        fields.append(children)
    # The normalization's first block is already the 1..100 panel. Retain its
    # values; fill omitted axes from the native complete block, once only.
    merged={};order=[]
    for children in fields:
        for k,v in children.items():
            if k not in merged:merged[k]=v;order.append(k)
    assert all(k in merged for k in ATTACK), 'no native complete weapon panel'
    result='[level linear ability]\n\t1\t100\n'+''.join(merged[k] for k in order)+'[/level linear ability]\n'
    for u,a,b in reversed(blocks[1:]):text=text[:a]+text[b:]
    u,a,b=blocks[0];text=text[:a]+result+text[b:]
    return text,[k for k in order if k not in fields[0]]

def elemental(text,value):
    matches=list(re.finditer(r'(\[add absolute damage\]\s*`(?:fire|water|light|dark)`\s*`%`\s*)(\d+(?:\.\d+)?)',text))
    assert len(matches)==4 and text.count('[compare target stat]')>=4
    original={float(m[2]) for m in matches};assert len(original)==1
    old=original.pop()
    text=re.sub(r'(\[add absolute damage\]\s*`(?:fire|water|light|dark)`\s*`%`\s*)\d+(?:\.\d+)?',lambda m:m[1]+str(value),text)
    text=text.replace(f'附加{old:g}%%的属性伤害',f'附加{value}%%的属性伤害')
    text,accounting=proposal(text,True,4)
    return text,dict(elemental_before=old,elemental_after=value,**accounting)

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True);ap.add_argument('--apply',action='store_true');args=ap.parse_args()
    rows=json.loads((args.work.parent/'equipment.json').read_text('utf8'))
    policy=json.loads((args.work.parent/'policy.json').read_text('utf8'));eligible={g['id'] for g in policy['equipment'] if g['global']}
    targets={r['id']:r['elemental_extra'] for r in DESIGN['weapons']};pending=[];changes=[]
    descriptions={r['id']:r for r in DESIGN.get('descriptions',[])}
    # Comparable native panels provide an existing type/rarity scale for the
    # malformed 10,000-independent growth outliers, never a universal weapon.
    references=defaultdict(list)
    sources={}
    for row in rows:
        if row['kind']!='[weapon]' or row['id'] not in eligible:continue
        raw=(ROOT/'script'/row['path']).read_bytes();text=raw.decode('utf-8-sig');sources[row['id']]=(raw,text)
        blocks=[u for k,u,a,b in units(text) if k=='level linear ability']
        if len(blocks)!=1:continue
        for k,u,a,b in units(blocks[0][blocks[0].find('\n')+1:blocks[0].rfind('[/level linear ability]')]):
            n=numbers(payload(u))
            if k in ATTACK and len(n)==4 and 100<=max(n[-2:])<=2000:
                references[(str(Path(row['path']).parent),row['rarity'],k)].append(n)
    for row in rows:
        if row['id'] not in sources:continue
        raw,text=sources[row['id']];before=text;info={}
        text,added=growth(text)
        if text!=before:
            info['growth_fields_restored']=added
            # Apply only to this proven structural-defect set.
            for k,u,a,b in reversed(units(text)):
                if k!='level linear ability':continue
                changes_in_block=[];base=u.find('\n')+1
                for tag,v,c,d in units(u[base:u.rfind('[/level linear ability]')]):
                    if tag not in ATTACK:continue
                    vals=numbers(payload(v));refs=references[(str(Path(row['path']).parent),row['rarity'],tag)]
                    assert len(vals)==4 and refs,(row['id'],tag)
                    median=[round(statistics.median(x[i] for x in refs)) for i in range(4)]
                    if max(vals[-2:])>2*max(median[-2:]):
                        replacement='['+tag+']\n\t'+'\t'.join(str(n) for n in median)+'\n'
                        changes_in_block.append((a+base+c,a+base+d,replacement));info.setdefault('base_outlier_axes',[]).append(tag)
                for c,d,replacement in reversed(changes_in_block):text=text[:c]+replacement+text[d:]
        if row['id'] in targets:text,detail=elemental(text,targets[row['id']]);info['elemental']=detail
        if row['id'] in descriptions:
            for tag in ('basic explain','detail explain'):
                value=descriptions[row['id']][tag]
                text,count=re.subn(r'(?m)(^\['+tag+r'\]\s*\n\s*)`[^`]*`',lambda m:m[1]+'`'+value+'`',text)
                assert count==1,(row['id'],tag)
            info['prose']='Native effect description and existing cooldowns'
        if text!=before:
            pending.append((row['path'],raw,(b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'')+text.encode('utf8')))
            changes.append(dict(id=row['id'],name=row['name'],path=row['path'],**info))
    if args.apply:
        with zipfile.ZipFile(args.work/'weapon-before.zip','x',zipfile.ZIP_DEFLATED) as z:
            for path,raw,new in pending:z.writestr(path,raw)
        for path,raw,new in pending:
            p=ROOT/'script'/path;assert p.read_bytes()==raw;p.write_bytes(new)
    (args.work/'weapon-changes.json').write_text(json.dumps(changes,ensure_ascii=False,indent=2),'utf8')
    (args.work/'weapon-paths.txt').write_text('\n'.join(p for p,_,_ in pending)+'\n','utf8')
    print(json.dumps(dict(paths=len(pending),growth=sum('growth_fields_restored' in r for r in changes),elemental=sum('elemental' in r for r in changes),base_outliers=sum(len(r.get('base_outlier_axes',[])) for r in changes),applied=args.apply)))

if __name__=='__main__':main()
