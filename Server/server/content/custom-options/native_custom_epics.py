"""Six random options only for the explicitly registered native custom epics."""
from pathlib import Path
import argparse,json,re,zipfile

HERE=Path(__file__).resolve().parent
ROOT=HERE.parents[3]
SCRIPT=ROOT/'script'
DESIGN=HERE/'native-custom-epics.json'

def design():return json.loads(DESIGN.read_text('utf8'))
def policy_rows():
    doc=design()
    return ''.join('[equipment option count]\n\t%d\t%d\n[/equipment option count]\n' % (r['id'],doc['slots']) for r in doc['equipment'])

def metadata(data,doc):
    targets={r['id'] for r in doc['equipment']}
    for row in data['roots']:
        if row['root_id'] not in targets:continue
        row['native_custom_epic_revision']=dict(source='../custom-options/native-custom-epics.json',slots=6)
        payload=row.get('current_payload')
        if isinstance(payload,dict):payload['random_options']='six create random option slots; no added intrinsic payload'

def encode(text,raw):
    newline='\r\n' if b'\r\n' in raw else '\n'
    encoded=text.replace('\n',newline).encode('utf8')
    return b'\xef\xbb\xbf'+encoded if raw.startswith(b'\xef\xbb\xbf') else encoded

def apply(work):
    doc=design();plans=[]
    pattern=re.compile(r'(?m)^\[create random option\]\n\t(\d+)\t(\d+)\t-1\n')
    for row in doc['equipment']:
        path=SCRIPT/row['path'];raw=path.read_bytes();text=raw.decode('utf-8-sig').replace('\r\n','\n')
        slots=list(pattern.finditer(text))
        if [int(m[1]) for m in slots] not in (list(range(1,5)),list(range(1,7))):
            raise ValueError('unexpected random slots: '+row['path'])
        if len({m[2] for m in slots})!=1:raise ValueError('mixed random groups: '+row['path'])
        if len(slots)==6:continue
        last=slots[-1]
        added=''.join('[create random option]\n\t%d\t%s\t-1\n'%(n,last[2]) for n in (5,6))
        after=text[:last.end()]+added+text[last.end():]
        encoded=encode(after,raw)
        plans.append((path,raw,encoded))

    path=SCRIPT/'etc/newrandomoption/localcustomoptions.cos'
    raw=path.read_bytes();text=raw.decode('utf-8-sig').replace('\r\n','\n')
    text=re.sub(r'(?ms)^\[equipment option count\]\n.*?^\[/equipment option count\]\n','',text)
    after=text.replace('#PVF_File\n','#PVF_File\n'+policy_rows(),1)
    encoded=encode(after,raw)
    if encoded!=raw:plans.append((path,raw,encoded))

    # Existing lock prices stay intact. Four/five locked options use the
    # existing highest price, rather than silently increasing it for six slots.
    path=SCRIPT/'etc/newrandomoption/lotteryfornewrandomoption.cos'
    raw=path.read_bytes();encoding='utf-16le' if raw[:2]==b'[\x00' else 'utf-8-sig'
    text=raw.decode(encoding)
    pattern=re.compile(r'(?s)(\[option random change required materials\])(.*?)(\[/option random change required materials\])')
    match=pattern.search(text)
    if not match:raise ValueError('missing reroll costs')
    rows=[line.split() for line in match[2].splitlines() if line.strip()]
    existing={(int(row[0]),int(row[1])) for row in rows}
    additions=[]
    for row in rows:
        if row[1]!='3':continue
        for locked in (4,5):
            if (int(row[0]),locked) not in existing:
                additions.append(' '.join([row[0],str(locked),*row[2:]]))
    if additions:
        newline='\r\n' if '\r\n' in text else '\n'
        after=text[:match.end(2)]+newline.join(additions)+newline+text[match.end(2):]
        plans.append((path,raw,after.encode(encoding)))

    projected=[]
    for category in ('armor','shoes','jewelry','special'):
        path=HERE.parent/'equipment-balance'/('epic-design-'+category+'.json')
        raw=path.read_bytes();data=json.loads(raw.decode('utf-8-sig'))
        metadata(data,doc)
        encoded=encode(json.dumps(data,ensure_ascii=False,indent=2)+'\n',raw)
        if encoded!=raw:projected.append((path,raw,encoded))
    work.mkdir(parents=True,exist_ok=True)
    for path,raw,_ in [*plans,*projected]:
        if path.read_bytes()!=raw:raise ValueError('source changed: '+str(path))
    with zipfile.ZipFile(work/'six-slots-before.zip','a',zipfile.ZIP_DEFLATED) as archive:
        recorded=set(archive.namelist())
        for path,raw,_ in plans:
            rel=str(path.relative_to(SCRIPT)).replace('\\','/')
            if rel not in recorded:archive.writestr(rel,raw)
    for path,_,after in [*plans,*projected]:path.write_bytes(after)
    paths=[r['path'] for r in doc['equipment']]+['etc/newrandomoption/localcustomoptions.cos','etc/newrandomoption/lotteryfornewrandomoption.cos']
    (work/'six-slot-paths.txt').write_text(''.join(p+'\n' for p in paths),'utf8')
    print(json.dumps(dict(definitions=len(doc['equipment']),slots=doc['slots'],changed=len(plans)),ensure_ascii=False))

if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--work',type=Path,required=True)
    args=parser.parse_args();apply(args.work)
