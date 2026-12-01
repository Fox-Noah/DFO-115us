"""Compile SP-selected index effects and concise player text from one policy."""
from pathlib import Path
from functools import lru_cache
import argparse,base64,hashlib,json,re,subprocess,zipfile
import content as c
import sp_anchor
from apply_sp_anchor import catalog

RANGE_TAGS={'skill attack data rate':'skill index attack data rate',
            'skill cooltime reduce rate':'skill index cooltime reduce rate'}
MARKER=re.compile(r'(?ms)^// sp-anchor-index (\{[^\n]+\})\n(.*?)^// /sp-anchor-index\n?')
PROSE=re.compile(r'(?:Lv\.?\s*)?(\d{1,3})\s*(?:[~～—\-]\s*(?:Lv\.?\s*)?(\d{1,3})\s*)?级\s*((?:全部|所有|主动|被动|增益|的)*)\s*技能',re.I)
PROSE_LIST=re.compile(r'((?:(?:Lv\.?\s*)?\d{1,3}\s*[、,，]\s*)+(?:Lv\.?\s*)?\d{1,3})\s*级\s*((?:全部|所有|主动|被动|增益|的)*)\s*技能',re.I)
QUOTED=re.compile(r'`(?:\\.|[^`\\])*`')
OLD_TEXT_MARKER=re.compile(r'\n// sp-anchor-text ([A-Za-z0-9+/=]+)\n(`(?:\\.|[^`\\])*`)')
TEXT_MARKER=re.compile(r'(?m)^[ \t]*// sp-anchor-prose ([A-Za-z0-9+/=]+)\n([ \t]*)(`(?:\\.|[^`\\])*`)')
RECIPES=sp_anchor.HERE/'sp-anchor-effects.json'

def digest(text):return hashlib.sha256(text.encode('utf8')).hexdigest()

def blocks(text,wanted):
    tags=[m for m in c.TAG.finditer(text)if m[1]is not None];out=[];indices={}
    for i,m in enumerate(tags):
        tag=m[1]
        if tag not in wanted:continue
        close=tags[i+1]if i+1<len(tags)else None
        if close is None or close[1]!='/'+tag:raise ValueError('Unexpected indexed effect layout '+tag)
        stop=close.end()+(text[close.end():close.end()+1]=='\n')
        index=indices.get(tag,0);indices[tag]=index+1
        out.append((tag,index,m.start(),stop))
    return out

@lru_cache(maxsize=1)
def default_engine():return Engine()

class Engine:
    def __init__(self,config=None):
        self.config=config if config is not None else sp_anchor.load()
        self.recipes=json.loads(RECIPES.read_text('utf8'))if RECIPES.exists()else{}
        design=c.load_design();self.rows=catalog(design,self.config)
        self.legacy=[];known={(r['job'],r['id'])for r in self.rows}
        for job in design['jobs']:
            token=c.label(c.meta(c.read(c.SCRIPT/job['path'])),'job').strip('[]')
            stem=Path(job['path']).stem;lst=c.SCRIPT/'skill'/(stem+'skill.lst')
            if not lst.exists():lst=c.SCRIPT/'skill'/(stem+'.lst')
            for ident,rel in c.registry(lst,'skl'):
                if (job['job'],ident)in known:continue
                fields=c.meta(c.read(c.SCRIPT/'skill'/rel));levels=c.ints(fields,'required level')
                if levels:self.legacy.append(dict(job=job['job'],id=ident,token=token,level=levels[0]))

    @lru_cache(maxsize=None)
    def members(self,lo,hi):
        selector=sp_anchor.legacy_selector(lo,hi,self.config)
        out=[r for r in self.rows if sp_anchor.matches(r,selector)]
        out += [r for r in self.legacy if lo<=r['level']<=hi]
        return sorted(out,key=lambda r:(r['job'],r['id']))

    def description(self,text):
        def sequence(m):
            values=list(map(int,re.findall(r'\d+',m[1])))
            if any(v>115 for v in values):return m[0]
            labels=list(dict.fromkeys(sp_anchor.legacy_selector(v,v,self.config)['label']for v in values))
            kind=next((t for t in ('主动','被动','增益')if t in m[2]),'')
            if kind:labels=[v.replace('非觉醒技能','非觉醒'+kind+'技能')if kind not in v else v for v in labels]
            if all('SP'not in v and v.endswith('技能')for v in labels):return '、'.join(v[:-2]for v in labels)+'技能'
            return '、'.join(labels)
        text=PROSE_LIST.sub(sequence,text)
        def replace(m):
            lo=int(m[1]);hi=int(m[2])if m[2]else lo
            if lo>115 or hi>115:return m[0]
            label=sp_anchor.legacy_selector(lo,hi,self.config)['label']
            kind=next((t for t in ('主动','被动','增益') if t in m[3]),'')
            if kind and kind not in label:label=label.replace('非觉醒技能','非觉醒'+kind+'技能')
            return label
        return PROSE.sub(replace,text)

    def index_block(self,tag,rows):
        target=RANGE_TAGS[tag];out=[]
        for lo,hi,amount in rows:
            out.append('['+target+']\n')
            for skill in self.members(int(lo),int(hi)):
                out.append('\t'+skill['token']+'\n\t'+str(skill['id'])+'\t'+str(amount)+'\n')
            out.append('[/'+target+']\n')
        metadata=json.dumps(dict(tag=tag,rows=rows),separators=(',',':'))
        return '// sp-anchor-index '+metadata+'\n'+''.join(out)+'// /sp-anchor-index\n'

    def effects(self,text,record=None):
        # Markers preserve only original selector/value tuples for later
        # configuration regeneration, never a second complete script tree.
        text=MARKER.sub(lambda m:self.index_block(**json.loads(m[1])),text)
        masked=MARKER.sub(lambda m:' '*(len(m[0])-1)+'\n',text)
        tags=[m for m in c.TAG.finditer(masked)if m[1]is not None];edits=[]
        for i,m in enumerate(tags):
            tag=m[1]
            if tag not in RANGE_TAGS:continue
            close=tags[i+1]if i+1<len(tags)else None
            if close is None or close[1]!='/'+tag:raise ValueError('Unexpected range effect layout '+tag)
            values=c.NUM.findall(text[m.end():close.start()])
            if len(values)%3:raise ValueError('Unexpected range effect width '+tag)
            rows=[values[j:j+3]for j in range(0,len(values),3)]
            if not rows or all((int(float(lo))<=1 and int(float(hi))>=100)or(float(lo)<0 and float(hi)<0)
                               for lo,hi,_ in rows):continue
            # A mixed all/partial block retains universal rows separately.
            pieces=[]
            for lo,hi,amount in rows:
                if (int(float(lo))<=1 and int(float(hi))>=100)or(float(lo)<0 and float(hi)<0):
                    pieces.append('['+tag+']\n\t'+'\t'.join((lo,hi,amount))+'\n[/'+tag+']\n')
                else:pieces.append(self.index_block(tag,[[lo,hi,amount]]))
            stop=close.end()
            if text[stop:stop+1]=='\n':stop+=1
            edits.append((m.start(),stop,''.join(pieces)))
        for start,stop,value in sorted(edits,reverse=True):text=text[:start]+value+text[stop:]
        if record is not None:
            indexed=blocks(text,set(RANGE_TAGS.values()))
            for marker in MARKER.finditer(text):
                original=json.loads(marker[1]);target=RANGE_TAGS[original['tag']]
                selected=[b for b in indexed if b[0]==target and marker.start()<=b[2]<marker.end()]
                if len(selected)!=len(original['rows']):raise ValueError('SP recipe block count')
                for row,(tag,index,start,stop)in zip(original['rows'],selected):
                    record['effects'].append(dict(tag=original['tag'],rows=[row],index=index,
                                                  rendered_sha256=digest(text[start:stop])))
        return MARKER.sub(lambda m:m[2],text)

    def restore(self,text,record):
        indexed={(tag,index):(start,stop)for tag,index,start,stop in blocks(text,set(RANGE_TAGS.values()))}
        edits=[]
        for entry in record.get('effects',[]):
            span=indexed.get((RANGE_TAGS[entry['tag']],entry['index']))
            if span is None:continue
            start,stop=span
            if digest(text[start:stop])!=entry['rendered_sha256']:continue
            original='['+entry['tag']+']\n'+''.join('\t'+'\t'.join(row)+'\n'for row in entry['rows'])+'[/'+entry['tag']+']\n'
            edits.append((start,stop,original))
        for start,stop,value in sorted(edits,reverse=True):text=text[:start]+value+text[stop:]
        quoted=list(QUOTED.finditer(text));edits=[]
        for entry in record.get('texts',[]):
            if entry['index']>=len(quoted):continue
            m=quoted[entry['index']]
            if m[0]==entry['rendered']:edits.append((m.start(),m.end(),entry['source']))
        for start,stop,value in sorted(edits,reverse=True):text=text[:start]+value+text[stop:]
        return text

    def source(self,text,path=None):
        text=OLD_TEXT_MARKER.sub(lambda m:base64.b64decode(m[1]).decode('utf8'),text)
        text=TEXT_MARKER.sub(lambda m:m[2]+base64.b64decode(m[1]).decode('utf8'),text)
        if path:text=self.restore(text,self.recipes.get(path,{}))
        record=dict(effects=[],texts=[])
        text=self.effects(text,record)
        edits=[]
        for index,m in enumerate(QUOTED.finditer(text)):
            rendered='`'+self.description(m[0][1:-1])+'`'
            if rendered==m[0]:continue
            record['texts'].append(dict(index=index,source=m[0],rendered=rendered))
            edits.append((m.start(),m.end(),rendered))
        for start,stop,value in reversed(edits):text=text[:start]+value+text[stop:]
        if path:
            if any(record.values()):self.recipes[path]=record
            else:self.recipes.pop(path,None)
        return text

    def save_recipes(self):
        RECIPES.write_text(json.dumps(self.recipes,ensure_ascii=False,separators=(',',':'))+'\n',encoding='utf8')

    def title(self,name,lo,hi):
        if lo<=1 and hi>=100:return name.split('·',1)[0]+'·全技能'
        selector=sp_anchor.legacy_selector(lo,hi,self.config);values=selector['sp']
        fees=(str(values[0])if len(values)==1 else str(values[0])+'～'+str(values[-1])
              if values==list(range(values[0],values[-1]+1))else'／'.join(map(str,values)))
        result=name.split('·',1)[0]+'·'+fees+'SP'
        if selector.get('awakening_stages'):result+='·'+'／'.join(self.config['labels']['awakening'][v-1]for v in selector['awakening_stages'])
        return result

    def custom_metadata(self,work):
        path=c.ROOT/'Server/server/content/custom-options/design.json';raw=path.read_bytes()
        design=json.loads(raw);renames={}
        for family,spec in design['growth']['families'].items():
            if family.startswith(('skill_levels_','quick_cooldown_')):
                lo,hi=map(int,family.rsplit('_',2)[-2:]);old=spec['name'];new=self.title(old,lo,hi)
                if old!=new:renames[old]=new;spec['name']=new
            for row in spec.get('levels',[]):self.metadata_description(row)
        for row in design['definitions']:
            self.metadata_description(row)
        header=c.ROOT/'补丁合集/tooltip90/custom_option_data.h';before_header=header.read_bytes()
        text=before_header.decode('utf8').replace('\r\n','\n').replace('\r','')
        for before,after in renames.items():
            text=text.replace('L'+json.dumps(before,ensure_ascii=False)+',','L'+json.dumps(after,ensure_ascii=False)+',')
        with zipfile.ZipFile(work/'before-sp-custom.zip','a'if(work/'before-sp-custom.zip').exists()else'w',zipfile.ZIP_DEFLATED)as z:
            known=set(z.namelist())
            if 'design.json'not in known:z.writestr('design.json',raw)
            if 'custom_option_data.h'not in known:z.writestr('custom_option_data.h',before_header)
        path.write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
        header.write_bytes(text.encode('utf8'))
        names=work/'custom-names.json';prior=json.loads(names.read_text('utf8'))if names.exists()else{}
        prior={k:renames.get(v,v)for k,v in prior.items()};prior.update(renames)
        names.write_text(json.dumps(prior,ensure_ascii=False,indent=2)+'\n',encoding='utf8')

    def metadata_description(self,row):
        source=row.get('description_source',row['description'])
        rendered=self.description(source)
        if rendered!=source:row['description_source']=source
        row['description']=rendered

def apply(work):
    work=Path(work);work.mkdir(parents=True,exist_ok=True)
    engine=Engine();manifest=work/'selector-paths.txt'
    if not manifest.exists():
        query=r'^\[(all skill item container|skill attack data rate|skill cooltime reduce rate|skill level up rate)\]$|^// sp-anchor-index '
        result=subprocess.run(['rg','-l',query,*(str(c.SCRIPT/p)for p in ('equipment','appendage','etc'))],capture_output=True,text=True,encoding='utf8')
        paths=[str(Path(p).relative_to(c.SCRIPT)).replace('\\','/')for p in result.stdout.splitlines()]
        manifest.write_text('\n'.join(sorted(paths))+'\n',encoding='utf8')
    paths=sorted(set(manifest.read_text('utf8').splitlines())|set(engine.recipes));changes={};records=[]
    for rel in paths:
        path=c.SCRIPT/rel;raw=path.read_bytes();encoding='utf-8-sig'if raw.startswith(b'\xef\xbb\xbf')else'utf8'
        source=raw.decode(encoding).replace('\r\n','\n');after=engine.source(source,rel)
        ending='\r\n'if b'\r\n'in raw else'\n';encoded=after.replace('\n',ending).encode(encoding)
        if encoded!=raw:
            changes[rel]=(raw,encoded)
            records.append(dict(path=rel,before_bytes=len(raw),after_bytes=len(encoded),index_effects=after.count('// sp-anchor-index ')))
    with zipfile.ZipFile(work/'before-sp-effects.zip','a'if(work/'before-sp-effects.zip').exists()else'w',zipfile.ZIP_DEFLATED)as z:
        known=set(z.namelist())
        for rel,(raw,_)in changes.items():
            if rel not in known:z.writestr(rel,raw)
    for rel,(raw,encoded)in changes.items():
        path=c.SCRIPT/rel;assert path.read_bytes()==raw;path.write_bytes(encoded)
    engine.custom_metadata(work)
    engine.save_recipes()
    p=work/'effect-paths.txt';prior=set(p.read_text('utf8').splitlines())if p.exists()else set()
    p.write_text('\n'.join(sorted(prior|set(changes)))+'\n',encoding='utf8')
    report=dict(scanned=len(paths),modified=len(changes),added_bytes=sum(len(a)-len(b)for b,a in changes.values()),rows=records)
    (work/'effect-result.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(json.dumps({k:v for k,v in report.items()if k!='rows'}))
    return report

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--work',type=Path,required=True)
    apply(ap.parse_args().work)

if __name__=='__main__':main()
