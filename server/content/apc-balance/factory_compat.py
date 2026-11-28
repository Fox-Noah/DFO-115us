"""Frozen native AIC ID-domain compatibility and the one HP wire bound fix."""
from pathlib import Path
import argparse,json,re,zipfile
import skill_compat as skills
ROOT=Path(__file__).resolve().parents[4];HERE=Path(__file__).resolve().parent
AI=re.compile(r'\[ai character\](.*?)\[/ai character\]',re.I|re.S)
# The previous entry's trailing rank flags may share this physical line;
# the final four integers are template, X, Y, Z.
LINE=re.compile(r'(?m)^[ \t]*(?:-?\d+[ \t]+)*(-?\d+)[ \t]+(-?\d+)[ \t]+(-?\d+)[ \t]+(-?\d+)[ \t]*\r?$')
TRIGGER=re.compile(r'\[TRIGGER\](.*?)\[/TRIGGER\]',re.I|re.S)
WHICH_CHARACTER=re.compile(r'\[WHICH\]\s*\[(AI CHARACTER|CHARACTER)\]\s*\[/WHICH\]',re.I)
IS_INDEX=re.compile(r'\[IS INDEX\](.*?)\[/IS INDEX\]',re.I|re.S)
BASIC_ACTION=re.compile(r'^\[basic action\]\s*([^\r\n]+)',re.I|re.M)

def slots(text,kind):
    result={}
    if kind=='registry':
        rows=list(re.finditer(r'(?m)^[ \t]*(\d+)[ \t]*\r?\n[ \t]*([^\r\n]+\.aic)[ \t]*\r?$',text,re.I))
        for i,row in enumerate(rows):result[str(i)]=(skills.canonical(row[2]),row.span(1),int(row[1]))
    elif kind=='map':
        for i,block in enumerate(AI.finditer(text)):
            for j,row in enumerate(LINE.finditer(block[1])):
                a,b=row.span(1);result[f'{i}:{j}']=(list(map(int,row.group(2,3,4))),
                    (block.start(1)+a,block.start(1)+b),int(row[1]))
    elif kind=='action-character-index':
        for i,trigger in enumerate(TRIGGER.finditer(text)):
            which=WHICH_CHARACTER.search(trigger[1])
            if which is None:continue
            for j,condition in enumerate(IS_INDEX.finditer(trigger[1])):
                start=trigger.start(1)+condition.start(1)
                for k,value in enumerate(re.finditer(r'(?m)(?<!\S)-?\d+(?!\S)',condition[1])):
                    a,b=value.span();result[f'{i}:{j}:{k}']=(which[1].lower(),
                        (start+a,start+b),int(value[0]))
    elif kind=='hp-bound':
        for tag,ordinal,_,_,tokens in skills.blocks(text):
            if tag=='character status rate' and ordinal==0:result['hp']=(35012,tokens[0].span(),int(tokens[0][0]))
    return result

def project(text,row,restore=False):
    found=slots(text,row['kind']);changes=[]
    for key,identity,before,after in row['edits']:
        actual,span,value=found[key]
        if actual!=identity:raise ValueError(f'{row["path"]}: target identity changed')
        source,target=(after,before)if restore else(before,after)
        if value==target:continue
        if value!=source:raise ValueError(f'{row["path"]}: target {key} has unexpected {value}')
        changes.append((*span,str(target)))
    for a,b,value in sorted(changes,reverse=True):text=text[:a]+value+text[b:]
    return text

def mask(text,row):
    found=slots(text,row['kind'])
    for a,b in sorted([found[key][1]for key,*_ in row['edits']],reverse=True):text=text[:a]+'<APC_COMPAT_CELL>'+text[b:]
    return text

def prepare(script,evidence):
    clones=json.loads(evidence.read_text('utf-8'))['clones'];ids={r['id']:r for r in clones};mapping={r['id']:r['candidate_id']for r in clones}
    files=[];path='list/aicharacter.lst';text=(script/path).read_text('utf-8-sig');edits=[]
    for key,(identity,_,value)in slots(text,'registry').items():
        if value in ids:
            assert identity==ids[value]['path'];edits.append([key,identity,value,mapping[value]])
    assert len(edits)==31;files.append({'path':path,'kind':'registry','edits':edits})
    maps=sorted({x['map']for r in clones for x in r['map_references']});count=0;actions=set()
    for path in maps:
        text=(script/path).read_text('utf-8-sig');edits=[]
        for action in BASIC_ACTION.finditer(text):
            actions.add(skills.canonical((Path(path).parent/action[1].strip().strip('`')).as_posix()))
        for key,(identity,_,value)in slots(text,'map').items():
            if value in ids:edits.append([key,identity,value,mapping[value]]);count+=1
        files.append({'path':path,'kind':'map','edits':edits})
    assert count==55
    for path in sorted(actions):
        text=(script/path).read_text('utf-8-sig')
        edits=[[key,identity,value,mapping[value]]for key,(identity,_,value)in slots(text,'action-character-index').items()if value in ids]
        if edits:files.append({'path':path,'kind':'action-character-index','edits':edits})
    files.append({'path':'aicharacter/atfighter/grandmaster/grandmaster.aic','kind':'hp-bound','edits':[['hp',35012,500000,50000]]})
    return {'schema':1,'reason':'31 clone IDs move into their original native job domains, including map and action identity references; one authored HP rate compensates the corrected wire unit to retain existing HP and avoid DWORD overflow',
            'ids':[{'before':r['id'],'after':r['candidate_id'],'job':r['job'],'aic':r['path']}for r in clones],'files':files}

def apply(script,plan,restore=False,before_zip=None):
    changes=[]
    for row in plan['files']:
        original=(script/row['path']).read_bytes();text=original.decode('utf-8');after=project(text,row,restore)
        assert mask(text,row)==mask(after,row)
        if after!=text:changes.append((row['path'],original,after.encode('utf-8')))
    if changes and before_zip and not before_zip.exists():
        with zipfile.ZipFile(before_zip,'w',zipfile.ZIP_DEFLATED)as z:
            for path,original,_ in changes:z.writestr(path,original)
    for path,_,after in changes:(script/path).write_bytes(after)
    for row in plan['files']:
        text=(script/row['path']).read_bytes().decode('utf-8');assert project(text,row,restore)==text
    return {'files_modified':len(changes),'modified_paths':[path for path,_,_ in changes],
            'files_managed':len(plan['files']),'registered_ids':len(plan['ids']),
            'map_template_cells':sum(len(r['edits'])for r in plan['files']if r['kind']=='map'),
            'action_character_index_cells':sum(len(r['edits'])for r in plan['files']if r['kind']=='action-character-index'),
            'hp_wire_bound_cells':1,'all_other_bytes_preserved':True,'source_readback':True}

def main():
    p=argparse.ArgumentParser();p.add_argument('action',choices=('prepare','apply','restore'));p.add_argument('--script',type=Path,default=ROOT/'script');p.add_argument('--plan',type=Path,default=HERE/'factory_changes.json');p.add_argument('--evidence',type=Path);p.add_argument('--before-zip',type=Path);p.add_argument('--paths',type=Path);p.add_argument('--receipt',type=Path);a=p.parse_args()
    if a.action=='prepare':
        if a.plan.exists():raise ValueError('Do not replace the frozen factory identity migration')
        plan=prepare(a.script,a.evidence);a.plan.write_text(json.dumps(plan,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf-8');print(json.dumps({'files':len(plan['files']),'IDs':len(plan['ids'])}));return
    plan=json.loads(a.plan.read_text('utf-8'));receipt=apply(a.script,plan,a.action=='restore',a.before_zip)
    if a.paths:a.paths.write_text('\n'.join(receipt['modified_paths'])+'\n',encoding='utf-8')
    if a.receipt:a.receipt.write_text(json.dumps(receipt,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(receipt))
if __name__=='__main__':main()
