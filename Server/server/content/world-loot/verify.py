"""Check scope preservation and independently compare the native preview fixture."""
from pathlib import Path
import argparse,json,re,zipfile
ROOT=Path(__file__).resolve().parents[4]
from generate_browse import rarity_blocks

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--work',type=Path,required=True)
    work=parser.parse_args().work
    policy=json.loads((work/'policy.json').read_text('utf8'))
    scope=json.loads((work/'scope.json').read_text('utf8'))
    pairtags=r'increase exp rate|ALL|NORMAL|CHAMPION|NAMED|BOSS'
    rowpattern=rf'(?m)(^\[(?:{pairtags})\][ \t]*\n)([ \t]*-?\d+(?:[ \t]+-?\d+)*[ \t]*\n)'
    def remainder(text):
        text=re.sub(r'(?ms)^\[difficulty dropitem group list\].*?^\[/difficulty dropitem group list\]','',text)
        text=re.sub(r'(?m)^\[(?:difficulty level|designate dungeon difficulty)\]\s*\n[ \t]*[\d \t]+\n','',text)
        def story(m):
            b=re.sub(r'(?m)^\[difficulty size\]\s*\n[ \t]*\d+\n','',m[0])
            return re.sub(rowpattern,'',b)
        text=re.sub(r'(?ms)^\[story mode\].*?^\[/story mode\]',story,text)
        return text.split()
    stories=0;rows=0
    with zipfile.ZipFile(work/'before-sources.zip') as z:
        for d in scope['dungeons']:
            path=d['path'];text=(ROOT/'script'/path).read_text('utf-8-sig').replace('\r\n','\n')
            before=z.read(path).decode('utf-8-sig').replace('\r\n','\n')
            assert '[invisible dungeon in select dungeon module]' not in text,path
            assert '[disable drop item]' not in text,path
            assert remainder(text)==remainder(before),('outside intended fields changed',path)
            assert re.search(r'(?m)^\[difficulty level\]\s*\n\s*1\s+1\s+1\s+1\s+1',text),path
            assert '[designate dungeon difficulty]' not in text,path
            groups=re.search(r'(?ms)^\[difficulty dropitem group list\].*?^\[/difficulty dropitem group list\]',text)[0]
            assert groups==rarity_blocks(policy),path
            for block in re.findall(r'(?ms)^\[story mode\].*?^\[/story mode\]',text):
                stories+=1
                assert re.search(r'\[difficulty size\]\s+5\b',block),path
                for m in re.finditer(rowpattern,block):
                    assert len(re.findall(r'-?\d+',m[2]))==10,(path,m[0])
                    rows+=1
            # Extending a difficulty preserves all prior rank/stat pairs.
            oldblocks=re.findall(r'(?ms)^\[story mode\].*?^\[/story mode\]',before)
            newblocks=re.findall(r'(?ms)^\[story mode\].*?^\[/story mode\]',text)
            for old,new in zip(oldblocks,newblocks):
                oldrows=list(re.finditer(rowpattern,old));newrows=list(re.finditer(rowpattern,new))
                assert len(oldrows)==len(newrows),path
                for a,b in zip(oldrows,newrows):
                    an=re.findall(r'-?\d+',a[2]);bn=re.findall(r'-?\d+',b[2])
                    assert bn[:len(an)]==an and bn==an+an[-2:]*((10-len(an))//2),path
    # Lorien's old IDs 1/2 are registered archive residue, not current nodes.
    assert not {1,2}&{d['id'] for d in policy['dungeons']}
    pages={p['id']:p for p in json.loads((work/'worldmap-current-audit.json').read_text('utf8'))}
    for row in scope['dungeons']:
        page=pages[row['worldmap']]
        assert any(e['inbound'] for e in page['entrances']),row['id']
        assert row['id'] in {n['id'] for n in page['nodes']},row['id']
        if page['ui']:assert row['id'] in page['ui_ids'],row['id']
    d=policy['dungeons'][0]
    region=next(r for r in policy['regions'] if r['id']==d['region'])
    def affinity(g):
        if g['common']:return 1
        b=policy['affinity_bonus'];w=1
        if g['kind'] in policy['continents'][d['continent']]:w+=b[0]
        if g['themes']&region['theme'] or g['kind'] in region['kinds']:w+=b[1]
        if g['themes']&d['theme'] or g['kind']==d['focus']:w+=b[2]
        return w
    cases=0
    for line in (work/'client-preview.tsv').read_text('utf8').splitlines():
        level,diff,count,total,weighted,*rarities=map(int,line.split('\t'))
        allowed=set(policy['difficulty_rarities'][diff-1]);quality=policy['weights'][level-1]
        assigned=set(d['items'])
        gear=[g for g in policy['equipment'] if g['global'] and g['level']<=level and (g['rarity']<=1 or (g['rarity'] in allowed and quality[g['rarity']]>0))]
        assert len(gear)==count and sum(g['id'] for g in gear)==total and sum(g['id']*affinity(g) for g in gear)==weighted,(level,diff)
        assert [sum(g['rarity']==r for g in gear) for r in range(9)]==rarities,(level,diff)
        cases+=1
    report=dict(dungeons=len(scope['dungeons']),story_blocks=stories,difficulty_rows=rows,preview_cases=cases,equipment=len(policy['equipment']),regions=len(policy['regions']),outside_scope_preserved=True)
    (work/'source-audit.json').write_text(json.dumps(report,indent=2)+'\n',encoding='utf8')
    print(json.dumps(report))

if __name__=='__main__':main()
