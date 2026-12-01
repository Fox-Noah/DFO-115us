"""Build the authored explanation for every local custom-option identity."""
from pathlib import Path
import argparse
import json
import re
import zipfile
from skill_catalog import ROOT, SCRIPT, text_cell

HERE=Path(__file__).parent


def generate(work=None):
    design=json.loads((HERE/'design.json').read_text(encoding='utf8'))
    rows=[]
    families=[]
    for family,spec in design['growth']['families'].items():
        # Native effect-object prose is incomplete for authored APDs, direct
        # stats and status damage too. Every owned ID already has its complete
        # explanation in its ETC; keep one display path for all local families.
        families.append(family)
        for ident in spec['ids']:
            source=(SCRIPT/f'etc/newrandomoption/local/option_{ident}.etc').read_text(encoding='utf-8-sig')
            cell=re.search(r'\[basic explain\]\s*(`(?:\\.|[^`\\])*`)',source)
            if not cell:raise ValueError(f'authored explanation missing: {ident}')
            # Source-format escapes are decoded once, before constructing
            # the native payload/spans. Never shorten an existing payload
            # again in its low-level split/measure callbacks.
            text=text_cell(cell[1],{},12).replace('%%','%')
            rows.append((ident,text))
    header=['#pragma once','#include <array>','#include <algorithm>','#include <cstdint>',
            'namespace custom_option_text {','struct Entry { std::uint16_t id; const wchar_t* text; };',
            f'inline constexpr std::array<Entry,{len(rows)}> Entries={{{{']
    header += ['{'+str(ident)+',L'+json.dumps(text,ensure_ascii=False)+'},' for ident,text in sorted(rows)]
    header += ['}};','inline const Entry* Find(unsigned id) {',
               'auto at=std::lower_bound(Entries.begin(),Entries.end(),id,[](const Entry& row,unsigned key){return row.id<key;});',
               'return at!=Entries.end()&&at->id==id?&*at:nullptr;','}','}']
    target=ROOT/'补丁合集/tooltip90/custom_option_text_data.h'
    before=target.read_bytes() if target.exists() else None
    after=('\n'.join(header)+'\n').encode('utf8')
    if work:
        work=Path(work);work.mkdir(parents=True,exist_ok=True)
        (work/'families.json').write_text(json.dumps(families,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
        if before:
            with zipfile.ZipFile(work/'before-text-header.zip','x',zipfile.ZIP_DEFLATED) as saved:saved.writestr(target.name,before)
    if before!=after:target.write_bytes(after)
    print(json.dumps({'authored_text_families':len(families),'identities':len(rows),'header':str(target)},ensure_ascii=False))


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--work')
    generate(parser.parse_args().work)
