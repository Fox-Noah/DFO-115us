"""Apply the approved three-piece curse and low-HP recovery baseline.

Run resistance.py after this baseline to add the native curse-conditioned
enemy resistance effect; five_piece.py maintains the five-piece effects.
"""
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
RELATIVE = 'equipment/character/partset2/set_item_12404.equ'


def author(source):
    text = source.replace('\r\n', '\n')
    pattern = r'(?ms)(^\[piece set ability\]\n\s*3\s*\n)(.*?)(^\[/piece set ability\]\n)'
    matches = list(re.finditer(pattern, text))
    if len(matches) != 1:
        raise ValueError('Unexpected three-piece set section')
    match = matches[0]
    body = match[2]
    for field, value in (('HP MAX', 250), ('MP MAX', 250), ('attack speed', 30),
                         ('cast speed', 30), ('move speed', 20)):
        if not re.search(r'(?m)^\[' + field + r'\]\n\s*' + str(value) + r'\s*$', body):
            raise ValueError('Original three-piece panel value changed: ' + field)
    blocks = list(re.finditer(r'(?ms)^\[if\]\n.*?^\[/then\]\n', body))
    old = [block for block in blocks if '[add absolute damage buff]\n' in block[0]]
    if len(old) > 1:
        raise ValueError('Unexpected previous three-piece damage blocks')
    if old:
        block = old[0]
        body = body[:block.start()] + body[block.end():]
    old_threshold = '[stat change]\n\thp\n\t<\n\t%\n\t8\n'
    new_threshold = '[stat change]\n\thp\n\t<\n\t%\n\t15\n'
    if old_threshold in body:
        body = body.replace(old_threshold, new_threshold, 1)
    elif new_threshold not in body:
        raise ValueError('Unexpected three-piece recovery threshold')
    old_curse = '[active status]\n\tcurse\n\t83\t50\t50\t50\t50\n'
    new_curse = '[active status]\n\tcurse\n\t150\t50\t50\t50\t50\n'
    if body.count(old_curse) + body.count(new_curse) != 2:
        raise ValueError('Unexpected three-piece curse effects')
    body = body.replace(old_curse, new_curse)
    required = ('[time]\n\t10000\t1\t5000\n', '[target]\n\tenemy near\n\t500\n',
                '[consume item]\n\t3304\t1\n', '[cooltime]\n\t60000\n',
                '[restore]\n\thp\n\t%\n\t100\t0\n', '[restore]\n\thp\n\t%\n\t-84\t7000\n',
                '[target]\n\tall enemy\n\t-1\n')
    if any(token not in body for token in required):
        raise ValueError('Existing native curse or recovery chain changed')
    explanation = ('每10秒使500px范围内最近的1个敌人进入诅咒状态5秒\\n'
                   '生命值低于15%%时被攻击，消耗1个恶灵的密语恢复100%%的生命值；'
                   '之后7秒内每秒消耗12%%的最大生命值，并使所有敌人进入诅咒状态（冷却时间60秒）')
    for name in ('parameter basic explain', 'parameter detail explain'):
        field = r'(?m)^\[' + name + r'\]\n[ \t]*`[^`]*`\n'
        body, count = re.subn(field, lambda _: '[' + name + ']\n\t`' + explanation + '`\n', body, count=1)
        if count != 1:
            raise ValueError('Three-piece explanation missing: ' + name)
    return text[:match.start()] + match[1] + body + match[3] + text[match.end():]


def apply(root, work):
    target = root / 'script' / RELATIVE
    before = target.read_bytes()
    text = author(before.decode('utf-8-sig'))
    if b'\r\n' in before:
        text = text.replace('\n', '\r\n')
    after = (b'\xef\xbb\xbf' if before.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8')
    work.mkdir(parents=True, exist_ok=True)
    if before != after:
        with zipfile.ZipFile(work / 'set-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
            archive.writestr(RELATIVE, before)
        if target.read_bytes() != before:
            raise ValueError('Concurrent set author change')
        target.write_bytes(after)
    (work / 'paths.txt').write_text(RELATIVE + '\n' if before != after else '', encoding='utf8')
    print('Applied the native three-piece curse and recovery baseline; run resistance.py next.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
