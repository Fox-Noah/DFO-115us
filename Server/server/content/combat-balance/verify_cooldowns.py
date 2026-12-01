"""Check only the current authored control cooldown fields."""
import argparse
import json
from pathlib import Path
import re

HERE=Path(__file__).resolve().parent
ROOT=HERE.parents[3]
TAG=re.compile(r'`(?:\\.|[^`\\])*`|(?m:^\[([^\]\r\n]+)\][ \t]*\r?$)')
NUM=re.compile(r'-?\d+(?:\.\d+)?')


def cooldowns(text):
    tags=[m for m in TAG.finditer(text) if m[1] is not None]
    out=[];mode='base'
    for i,tag in enumerate(tags):
        name=tag[1]
        if name in ('dungeon','pvp'):mode=name
        if name in ('/dungeon','/pvp'):mode='base'
        if name=='cool time':
            end=tags[i+1].start() if i+1<len(tags) else len(text)
            out.append((mode,[float(v) for v in NUM.findall(text[tag.end():end])]))
    return out


def main():
    parser=argparse.ArgumentParser();parser.add_argument('--output',type=Path);args=parser.parse_args()
    design=json.loads((HERE/'design.json').read_text('utf-8'));checks=0
    for row in design['controls']:
        fields=cooldowns((ROOT/'script'/row['path']).read_text('utf-8-sig'))
        for edit in row['edits']:
            mode,values=fields[edit['ordinal']]
            assert mode==edit['mode'] and mode!='pvp',(row['path'],'mode')
            assert values==edit['after'],(row['path'],values,edit['after'])
            checks+=2
    for row in design['control_exclusions']:
        fields=cooldowns((ROOT/'script'/row['path']).read_text('utf-8-sig'))
        for edit in row['edits']:
            mode,values=fields[edit['ordinal']]
            assert mode==edit['mode'] and mode!='pvp',(row['path'],'mode')
            assert values==edit['values'],(row['path'],values,edit['values'])
            checks+=2
    result={'pass':True,'checks':checks,'strong_control_skills':len(design['controls']),
            'restored_noncontrol_skills':len(design['control_exclusions']),
            'scope':'Current selected cooldown fields; no historical whole-SKL or HP fingerprint gate'}
    if args.output:args.output.write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    print(json.dumps(result,ensure_ascii=False))


if __name__=='__main__':main()
