"""Guarded current-rank attack scaling and global five difficulty factors.

The recipe owns target cells rather than stale whole files. Reapplying cannot
restore old HP, defense, AI or story-Lotus moves. Source operations need no PVF.
"""
from pathlib import Path
import argparse, json, os, re, subprocess, sys, time, zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
TASK = ROOT/'知识区/归档/任务区必要原证/怪物攻击与MP回复修订_20261024/怪物攻击'
sys.path.insert(0, str(HERE.parent/'mp-stamina/tools'))
from script_cells import canonical_cells, archive_cells

NUM = re.compile(r'(?<!\S)[+-]?\d+(?:\.\d+)?(?!\S)')
RANKS = ('common', 'named', 'boss')
COLUMNS = (7, 9)  # Zero based native equipment PATK/MATK, not STR/INT.
DIFFICULTY = ('1.0', '1.1', '1.3', '1.4', '1.5')
GLOBAL = 'monster/monsterapcdifficultybonus.tbl'

def read(path):
    return path.read_bytes().decode('utf-8')

def cells(text):
    return list(canonical_cells(text.lstrip('\ufeff')))

def round_attack(value):
    assert isinstance(value, int) and value >= 0
    return (value*4+2)//5

def target_tokens(text, kind):
    if kind == 'rank_attack':
        typed=cells(text)
        assert len(typed)==5000 and all(t==0 for t,_ in typed)
        assert all(typed[row*25][1]==row+1 for row in range(200))
        tokens=list(NUM.finditer(text));assert len(tokens)==5000
        return [tokens[row*25+col] for row in range(200) for col in COLUMNS]
    assert kind=='global_difficulty_attack'
    # Untagged vector: 46 groups of five + four tail cells. Native group8
    # is shared PATK/MATK, indices40..44. Group9 is defense, not attack.
    end=re.search(r'(?m)^\[',text)
    head=text[:end.start()] if end else text
    tokens=list(NUM.finditer(head));assert len(tokens)==234
    assert all(t==2 for t,_ in cells(head))
    return tokens[40:45]

def apply_record(text, record):
    tokens=target_tokens(text,record['kind'])
    assert len(tokens)==len(record['before'])==len(record['after'])
    actual=[m[0] for m in tokens]
    assert actual in (record['before'],record['after']), 'attack targets changed: '+record['path']
    for token,value in reversed(list(zip(tokens,record['after']))):
        text=text[:token.start()]+value+text[token.end():]
    return text

def prepare(root=ROOT,work=TASK,recipe_path=HERE/'changes.json'):
    # Migrate schema1 without replaying it. A current recipe cannot be
    # re-prepared; doing so would accidentally scale already changed attacks.
    if recipe_path.exists():
        assert json.loads(read(recipe_path))['schema']==1, 'Use saved recipe; do not rescale.'
    work.mkdir(parents=True,exist_ok=True)
    assert not (work/'before-scripts.zip').exists(), 'Recovery inputs already exist'
    records=[];originals={};examples={}
    for rank in RANKS:
        path=f'monster/{rank}monsterbaseparameter.tbl'
        raw=(root/'script'/path).read_bytes();text=raw.decode('utf8')
        before=[m[0] for m in target_tokens(text,'rank_attack')]
        after=[str(round_attack(int(value))) for value in before]
        records.append(dict(path=path,kind='rank_attack',before=before,after=after))
        originals[path]=raw
        examples[rank]=dict(level=19,physical_before=int(before[36]),physical_after=int(after[36]),
                            magical_before=int(before[37]),magical_after=int(after[37]))
    raw=(root/'script'/GLOBAL).read_bytes();text=raw.decode('utf8')
    before=[m[0] for m in target_tokens(text,'global_difficulty_attack')]
    records.append(dict(path=GLOBAL,kind='global_difficulty_attack',before=before,after=list(DIFFICULTY)))
    originals[GLOBAL]=raw
    recipe=dict(schema=2,revision='2026-10-24',basis='Each current rank physical/magical cell independently times 0.8',
        levels=[1,200],columns_zero_based=list(COLUMNS),integer_rounding='nearest; positive half up',
        difficulty_group_zero_based=8,difficulty=list(DIFFICULTY),examples=examples,records=records)
    with zipfile.ZipFile(work/'before-scripts.zip','x',zipfile.ZIP_DEFLATED) as archive:
        for path,raw in originals.items():archive.writestr(path,raw)
    if recipe_path.exists():
        with zipfile.ZipFile(work/'previous-recipe.zip','x',zipfile.ZIP_DEFLATED) as archive:
            archive.writestr('changes.json',recipe_path.read_bytes())
    recipe_path.write_text(json.dumps(recipe,ensure_ascii=False,indent=2)+'\n','utf8')
    (work/'paths.txt').write_text(''.join(r['path']+'\n' for r in records),'utf8')
    print(json.dumps(dict(prepared=len(records),examples=examples),ensure_ascii=False));return recipe

def verify_source(recipe,root=ROOT,work=TASK):
    with zipfile.ZipFile(work/'before-scripts.zip') as archive:
        total=changed=0
        for record in recipe['records']:
            before=archive.read(record['path']).decode('utf8')
            actual=read(root/'script'/record['path'])
            assert actual==apply_record(before,record),record['path']
            old,new=cells(before),cells(actual);assert len(old)==len(new)
            allowed={row*25+col for row in range(200) for col in COLUMNS} if record['kind']=='rank_attack' else set(range(40,45))
            assert all(a==b for i,(a,b) in enumerate(zip(old,new)) if i not in allowed)
            assert all(a[0]==b[0] for a,b in zip(old,new))
            changed+=sum(a!=b for a,b in zip(old,new));total+=len(new)
            assert apply_record(actual,record)==actual
    result=dict(files=len(recipe['records']),typed_cells=total,changed_cells=changed,
        rank_attack_cells=1200,global_difficulty_attack_targets=5,
        outside_target_or_type_difference=0,idempotent=True,examples=recipe['examples'],
        pvf_opened=False,game_started=False)
    (work/'source-verification.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n','utf8')
    print(json.dumps(result,ensure_ascii=False));return result

def verify_archive(recipe,root=ROOT,work=TASK):
    # Explicit archive readback is for the deployment owner after packing.
    env=dict(os.environ,PVF_PATH=str(root/'Script.pvf'),PVF_SKDAT=str(root/'sk.dat'),PVF_CLIENT_EXE=str(root/'DFO.exe'))
    start=time.monotonic()
    with (work/'archive-readback.log').open('w',encoding='utf8') as log:
        proc=subprocess.Popen([str(root/'Server/server/work/dfo-lan/bin/pvf-sync.exe'),
            'batch-json-records',str(work/'paths.txt')],cwd=root,env=env,stdout=subprocess.PIPE,
            stderr=log,text=True,encoding='utf8')
        actual=[json.loads(line) for line in proc.stdout];assert proc.wait()==0
    assert len(actual)==len(recipe['records']);count=0
    for record,output in zip(recipe['records'],actual):
        assert record['path']==output['path']
        expected=cells(read(root/'script'/record['path']))
        assert expected==list(archive_cells(output)),record['path'];count+=len(expected)
    result=dict(files=len(actual),typed_cells=count,mismatches=0,seconds=round(time.monotonic()-start,3),game_started=False)
    (work/'archive-readback.json').write_text(json.dumps(result,indent=2)+'\n','utf8');print(json.dumps(result))

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode',choices=['prepare','apply','verify-source','verify'])
    parser.add_argument('--root',type=Path,default=ROOT)
    parser.add_argument('--work',type=Path,default=TASK)
    args=parser.parse_args()
    if args.mode=='prepare':prepare(args.root,args.work);return
    recipe=json.loads(read(HERE/'changes.json'))
    assert recipe['schema']==2,'Legacy whole-file recipes cannot be applied'
    if args.mode=='apply':
        pending=[]
        for record in recipe['records']:
            file=args.root/'script'/record['path'];raw=file.read_bytes()
            pending.append((file,raw,apply_record(raw.decode('utf8'),record).encode('utf8')))
        for file,before,after in pending:
            assert file.read_bytes()==before,'concurrent source change: '+str(file)
            if after!=before:file.write_bytes(after)
        for file,_,after in pending:assert file.read_bytes()==after
        print(json.dumps(dict(files=len(pending),modified=sum(a!=b for _,a,b in pending),
            target_cells=1205,game_started=False)))
    elif args.mode=='verify-source':verify_source(recipe,args.root,args.work)
    else:verify_archive(recipe,args.root,args.work)

if __name__=='__main__':main()
