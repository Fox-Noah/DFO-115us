"""Transactional cleanup of retired seal bytes in live item containers."""
from pathlib import Path
import argparse,base64,json,sqlite3
from functools import lru_cache
from skill_catalog import SCRIPT,registry,ROOT,read,field
from retire_magic_seal import WORK

CONTAINERS={'characters':'state','character_vaults':'items','character_secondary_vaults':'items',
            'account_vaults':'items','character_mail':'assets'}


def clean(node,eligible,changes,path='$'):
    if isinstance(node,list):
        for i,value in enumerate(node):clean(value,eligible,changes,path+f'[{i}]')
    elif isinstance(node,dict):
        value=node.get('record');template=node.get('template')
        if isinstance(template,int) and isinstance(value,(str,list)) and eligible(template):
            raw=base64.b64decode(value,validate=True) if isinstance(value,str) else bytes(value)
            if len(raw)==181 and any(raw[60:76]):
                fixed=raw[:60]+bytes(16)+raw[76:]
                changes.append({'path':path+'.record','before':base64.b64encode(raw).decode('ascii'),
                                'after':base64.b64encode(fixed).decode('ascii')})
                node['record']=base64.b64encode(fixed).decode('ascii') if isinstance(value,str) else list(fixed)
        for key,value in node.items():
            if key!='record':clean(value,eligible,changes,path+'.'+key)


def run(apply=False):
    config=ROOT/'Server/server/work/dfo-lan/runtime/storage/local.json'
    settings=json.loads(config.read_text('utf-8-sig'));db=Path(settings['sqlite_path'])
    if not db.is_absolute():db=config.parent/db
    templates=dict(registry(SCRIPT/'list/equipment.lst','equ'))
    kinds={'[weapon]','[coat]','[pants]','[shoulder]','[waist]','[shoes]','[wrist]','[amulet]',
           '[ring]','[support]','[magic stone]','[earring]'}
    @lru_cache(maxsize=None)
    def eligible(template):
        path=templates.get(template)
        if not path:return False
        source=read(SCRIPT/path)
        return field(source,'equipment type') in kinds and field(source,'random option')!='1'
    connection=sqlite3.connect(db.resolve().as_uri()+('' if apply else '?mode=ro'),uri=True)
    changes=[];counts={}
    try:
        if apply:connection.execute('BEGIN IMMEDIATE')
        for table,column in CONTAINERS.items():
            scanned=changed=items=0
            for rowid,raw in connection.execute(f'SELECT rowid,"{column}" FROM "{table}"').fetchall():
                if raw is None:continue
                scanned+=1;obj=json.loads(raw);entries=[];clean(obj,eligible,entries)
                if not entries:continue
                changed+=1;items+=len(entries)
                changes.append({'table':table,'column':column,'rowid':rowid,'records':entries})
                if apply:
                    after=json.dumps(obj,ensure_ascii=False,separators=(',',':')).encode('utf-8')
                    if isinstance(raw,str):after=after.decode('utf-8')
                    result=connection.execute(f'UPDATE "{table}" SET "{column}"=? WHERE rowid=? AND "{column}"=?',
                                              (after,rowid,raw))
                    if result.rowcount!=1:raise RuntimeError('live item container changed during cleanup')
            counts[table]={'rows':scanned,'changed_rows':changed,'equipment':items}
        if apply:
            if changes:
                baseline=WORK/'state-before-records.json'
                previous=json.loads(baseline.read_text('utf-8')) if baseline.exists() else []
                baseline.write_text(json.dumps(previous+changes,indent=2)+'\n',encoding='utf-8')
            connection.commit()
            connection.execute('PRAGMA wal_checkpoint(TRUNCATE)')
    except Exception:
        if apply:connection.rollback()
        raise
    finally:connection.close()
    report={'apply':apply,'registered_templates':len(templates),'containers':counts,
            'equipment_changed':sum(r['equipment'] for r in counts.values()),
            'preserved':['trade_binding_byte_13','custom_options_127_138','custom_experience','enhancement','durability'],
            'historical_event_receipts':'unchanged'}
    (WORK/('state-cleanup.json' if apply else 'state-cleanup-plan.json')).write_text(json.dumps(report,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(report))


if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--apply',action='store_true')
    run(parser.parse_args().apply)
