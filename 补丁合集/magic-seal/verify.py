from pathlib import Path
import argparse
import gzip
import json
import os
import subprocess
import time
from generate import ROOT, TASK, SCRIPT, canonical_cells, read
from script_cells import archive_cells


def verify(mode, work=None):
    task = Path(work) if work is not None else TASK
    field = 'before' if mode=='before' else 'after'
    pathlist = task/(mode+'_paths.txt')
    with gzip.open(task/'before.jsonl.gz','rt',encoding='utf-8') as src,pathlist.open('w',encoding='utf-8') as dst:
        for raw in src:
            r=json.loads(raw)
            if r[field] is not None: dst.write(r['path']+'\n')
    def expected():
        with gzip.open(task/'before.jsonl.gz','rt',encoding='utf-8') as src:
            for raw in src:
                r=json.loads(raw)
                if r[field] is not None: yield r
    env=dict(os.environ,PVF_PATH=str(ROOT/'Script.pvf'),PVF_SKDAT=str(ROOT/'sk.dat'),PVF_CLIENT_EXE=str(ROOT/'DFO.exe'))
    n=cells=0;diff=[];start=time.monotonic()
    with (task/(mode+'_reader.log')).open('w',encoding='utf-8') as log:
        proc=subprocess.Popen([str(ROOT/'Server/server/work/dfo-lan/bin/pvf-sync.exe'),'batch-json-records',str(pathlist)],cwd=ROOT,env=env,stdout=subprocess.PIPE,stderr=log,text=True,encoding='utf-8')
        wanted=expected()
        for raw in proc.stdout:
            actual=json.loads(raw);r=next(wanted)
            assert r['path']==actual['path']
            a=list(archive_cells(actual));b=list(canonical_cells(r[field]))
            if a!=b:
                first=next((i for i,(x,y) in enumerate(zip(a,b)) if x!=y),min(len(a),len(b)))
                diff.append(dict(path=r['path'],actual_count=len(a),expected_count=len(b),first=first,actual=a[first:first+3],expected=b[first:first+3]))
            if mode=='after': assert read(SCRIPT/r['path'])==r['after'],r['path']
            n+=1;cells+=len(a)
            if n%10000==0: print(json.dumps(dict(files=n,cells=cells,mismatches=len(diff))),flush=True)
        assert proc.wait()==0
        assert next(wanted,None) is None
    result=dict(files=n,cells=cells,mismatches=diff,seconds=round(time.monotonic()-start,3),game_started=False)
    (task/(mode+'_readback.json')).write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps({**result,'mismatches':len(diff)}),flush=True)
    assert not diff, 'Archive/source differences; inspect exact report before proceeding.'


if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('mode',choices=['before','after']);p.add_argument('--work',type=Path)
    args=p.parse_args();verify(args.mode,args.work)
