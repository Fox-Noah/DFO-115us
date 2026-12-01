"""Revise installed display text while retaining stable option definitions."""
from copy import deepcopy
from pathlib import Path
import json
import re
import sys
from skill_catalog import ROOT, SCRIPT, TASK, read
from presentation import revise, value, quoted

HERE = Path(__file__).parent
WORK = TASK / '文字排版与游戏文案整治'


def run(apply=False):
    design = json.loads(read(HERE / 'design.json'))
    if design.get('growth'):
        from growth import run as revise_growth
        return revise_growth(apply)
    changes = {}
    edited = []
    for option in design['definitions']:
        original = deepcopy(option)
        revise(option)
        assert {k:v for k,v in option.items() if k not in ('name','description')} == {
            k:v for k,v in original.items() if k not in ('name','description')}
        assert revise(deepcopy(option)) == option
        assert not re.search(r'\\+[nr]|传统|原生|实现|兼容|参数|脚本|映射|满足条件时刷新|可与|同类增益取最高',
                             option['name'] + option['description']), option['id']
        path = f'etc/newrandomoption/local/option_{option["id"]}.etc'
        before = read(SCRIPT / path)
        text = quoted(value(option))
        after, count = re.subn(r'(\[(?:basic|detail) explain\]\s+)(?:`(?:\\.|[^`\\])*`|\{S08\}<[^>]+>)',
                               lambda m: m[1] + text, before)
        assert count == 2, (path, count)
        # Removing the two display cells must leave the whole effect body,
        # registry identity, growth declaration and other content identical.
        pattern = r'(\[(?:basic|detail) explain\]\s+)(?:`(?:\\.|[^`\\])*`|\{S08\}<[^>]+>)'
        assert re.sub(pattern, r'\1', before) == re.sub(pattern, r'\1', after)
        if before != after: changes[path] = after.encode('utf-8-sig')
        if original != option:
            edited.append(dict(id=option['id'],before_name=original['name'],after_name=option['name'],
                               before=original['description'],after=option['description']))
    path = 'string/newrandomoption.uv.str'
    before = (SCRIPT / path).read_bytes().decode('utf-16le')
    replacements = {'local_custom_' + str(d['id']): value(d).replace('\n','\\n')
                    for d in design['definitions']}
    lines = []
    for line in before.splitlines(keepends=True):
        key = line.split('>',1)[0]
        if key in replacements:
            line = key + '>' + replacements.pop(key) + '\r\n'
        lines.append(line)
    assert not replacements
    after = ''.join(lines)
    if after != before: changes[path] = after.encode('utf-16le')
    WORK.mkdir(exist_ok=True)
    report = dict(options=len(design['definitions']),edited=len(edited),paths=len(changes),
                  mechanics_unchanged=True,applied=apply,edits=edited)
    (WORK/'prose.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    (WORK/'prose-paths.txt').write_text('\n'.join(changes)+'\n',encoding='utf8')
    if apply:
        for path, data in changes.items(): (SCRIPT/path).write_bytes(data)
        (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf8')
    print(f'options={len(design["definitions"])} edited={len(edited)} paths={len(changes)} apply={apply}; mechanics retained')


if __name__ == '__main__':
    run('--apply' in sys.argv)
