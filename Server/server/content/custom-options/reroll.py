"""Publish Kiri's native option-change menu and its shared client/server cost."""
from pathlib import Path
import argparse, json, re, subprocess, zipfile
from functools import lru_cache
from skill_catalog import ROOT, SCRIPT, registry, field

PATHS = ('npc/kiri.npc', 'etc/popupmenu.etc', 'etc/newrandomoption/lotteryfornewrandomoption.cos')
KINDS = {'[weapon]', '[coat]', '[pants]', '[shoulder]', '[waist]', '[shoes]', '[wrist]', '[amulet]', '[ring]', '[support]', '[magic stone]', '[earring]'}

def main():
    parser=argparse.ArgumentParser(); parser.add_argument('--work', type=Path, required=True)
    args=parser.parse_args(); args.work.mkdir(parents=True, exist_ok=True)
    registrations=dict(registry(SCRIPT/'list/equipment.lst', 'equ'))
    by_path={v:k for k,v in registrations.items()}
    result=subprocess.run(['rg','-l',r'^\[(create random option|import ability script|import script)\]',str(SCRIPT/'equipment'),'-g','*.equ'],capture_output=True,text=True,encoding='utf8',check=True)
    candidates={str(Path(v).relative_to(SCRIPT)).replace('\\','/').lower() for v in result.stdout.splitlines()}
    @lru_cache(maxsize=None)
    def source(ident):
        p=registrations.get(ident)
        return (SCRIPT/p).read_text('utf-8-sig') if p and (SCRIPT/p).exists() else ''
    @lru_cache(maxsize=None)
    def inherited(ident, tag, trail=()):
        if ident in trail:return ''
        text=source(ident); value=field(text,tag)
        if value:return value
        parent=field(text,'import ability script')
        if parent.isdigit():
            value=inherited(int(parent),tag,trail+(ident,))
            if value:return value
        # Match EquipmentCatalog.definitionResolved: import script fills only
        # these missing fields, using the registered numeric filename as ID.
        if tag in {'rarity','equipment type','create random option'}:
            imported=field(text,'import script').replace('\\','/').rsplit('/',1)[-1]
            match=re.fullmatch(r'(\d+)\.equ',imported,re.I)
            if match:return inherited(int(match[1]),tag,trail+(ident,))
        return ''
    eligible=[]
    for p in sorted(candidates):
        ident=by_path.get(p)
        if ident is None:continue
        if inherited(ident,'rarity') not in {'2','3','4','6'} or inherited(ident,'equipment type') not in KINDS:continue
        if inherited(ident,'is not NewRandomOption'):continue
        if inherited(ident,'create random option'):eligible.append(ident)
    raw={p:(SCRIPT/p).read_bytes() for p in PATHS}
    texts={p:b.decode('utf-16le' if b[:2]==b'[\x00' else 'utf-8-sig') for p,b in raw.items()}
    kiri=texts[PATHS[0]]
    if '[new random option change]' not in kiri:
        kiri=kiri.replace('[/role]', '\t[new random option change]\r\n\t0\r\n[/role]',1)
    popup=texts[PATHS[1]]
    match=re.search(r'(\[npc index\]\s*17\s*\[sort\]\s*)([^\[]+)(\[/sort\])',popup)
    if not match:raise RuntimeError('Kiri menu sort not found')
    if '715' not in match[2].split():
        values=match[2].rstrip()+'\t715\r\n'
        popup=popup[:match.start(2)]+values+popup[match.end(2):]
    lottery=texts[PATHS[2]]
    limit='[option random change limit]\r\n0 -1\r\n1 -1\r\n2 -1\r\n[/option random change limit]'
    lottery,n=re.subn(r'\[option random change limit\].*?\[/option random change limit\]',lambda _:limit,lottery,flags=re.S)
    if n!=1:raise RuntimeError('option limit section not found')
    # Groups 100..103 are used only by the Kiri cost readers, never item group.
    costs={0:10158124,2:10158124,100:10099773,101:10099774,102:10099775,103:10158124}
    amounts=(1,5,15,50,50,50)
    cost='[option random change required materials]\r\n'+''.join(f'{group} {locked} 1 {item} {amounts[locked] if group >= 100 else 1}\r\n' for group,item in costs.items() for locked in range(6))+'[/option random change required materials]'
    lottery,n=re.subn(r'\[option random change required materials\].*?\[/option random change required materials\]',lambda _:cost,lottery,flags=re.S)
    if n!=1:raise RuntimeError('option cost section not found')
    match=re.search(r'\[item group\](.*?)\[/item group\]',lottery,re.S)
    if not match:raise RuntimeError('item group not found')
    groups={int(a):(int(b),int(c)) for a,b,c in re.findall(r'(?m)^\s*(\d+)\s+(\d+)\s+(\d+)\s*$',match[1])}
    for ident in eligible:groups[ident]=(0,2)
    block='[item group]\r\n'+''.join(f'{ident} {a} {b}\r\n' for ident,(a,b) in sorted(groups.items()))+'[/item group]'
    lottery=lottery[:match.start()]+block+lottery[match.end():]
    after={PATHS[0]:kiri, PATHS[1]:popup, PATHS[2]:lottery}
    changes=[]
    prior_paths=set((args.work/'paths.txt').read_text('utf8').splitlines()) if (args.work/'paths.txt').exists() else set()
    with zipfile.ZipFile(args.work/'before.zip','a',zipfile.ZIP_DEFLATED) as z:
        recorded=set(z.namelist())
        for p,text in after.items():
            encoding='utf-16le' if raw[p][:2]==b'[\x00' else 'utf-8-sig' if raw[p].startswith(b'\xef\xbb\xbf') else 'utf8'
            encoded=text.encode(encoding)
            if encoded==raw[p]:continue
            if (SCRIPT/p).read_bytes()!=raw[p]:raise RuntimeError('source changed: '+p)
            if p not in recorded:z.writestr(p,raw[p])
            (SCRIPT/p).write_bytes(encoded);changes.append(p)
    (args.work/'paths.txt').write_text(''.join(p+'\n' for p in sorted(prior_paths|set(changes))),encoding='utf8')
    (args.work/'report.json').write_text(json.dumps({'eligible_equipment':len(eligible),'registered_item_groups':len(groups),'modified':changes,'material_groups':costs,'rarity_group_amounts_by_locked':amounts,'base_group_amount':1},ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps({'eligible_equipment':len(eligible),'registered_item_groups':len(groups),'modified':len(changes)}))

if __name__=='__main__':main()
