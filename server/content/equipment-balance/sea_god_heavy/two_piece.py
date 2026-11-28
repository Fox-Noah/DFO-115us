"""Replace only the approved two-piece effect while retaining its native stats."""
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
RELATIVE = 'equipment/character/partset2/set_item_12404.equ'


def tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(value) + '\n' for value in values)


def block(condition, action):
    return '[if]\n' + condition + '[/if]\n[then]\n' + action + '[/then]\n'


def author(source):
    text = source.replace('\r\n', '\n')
    pattern = r'(?ms)(^\[piece set ability\]\n\s*2\s*\n)(.*?)(^\[/piece set ability\]\n)'
    matches = list(re.finditer(pattern, text))
    if len(matches) != 1:
        raise ValueError('Unexpected two-piece set section')
    match = matches[0]
    body = match[2]
    for field, value in (('physical attack', 560), ('magical attack', 560),
                         ('physical defense', 70), ('magical defense', 70)):
        if not re.search(r'(?m)^\[' + field + r'\]\n\s*' + str(value) + r'\s*$', body):
            raise ValueError('Original two-piece panel value changed: ' + field)
    previous = list(re.finditer(r'(?ms)^\[if\]\n.*?^\[/then\]\n', body))
    enchant = block(tag('time', '500\t1\t0'), tag('target', 'myself', -1) +
                    tag('duration', 1000) + tag('elemental weapon', 'water'))
    curse = block(tag('attack success', 1), tag('target', 'enemy', -1) +
                  tag('probability', 100) + tag('duration', 5000) +
                  tag('active status', 'curse', '150\t50\t50\t50\t50'))
    if len(previous) == 1 and '[consume item]\n\t3296\t1\n' in previous[0][0]:
        body = body[:previous[0].start()] + enchant + curse + body[previous[0].end():]
    elif not (len(previous) == 2 and previous[0][0] == enchant and previous[1][0] == curse):
        raise ValueError('Unexpected existing two-piece effect')
    explanation = '赋予武器冰属性攻击\\n攻击时，使敌人进入诅咒状态5秒'
    for name in ('parameter basic explain', 'parameter detail explain'):
        field = r'(?m)^\[' + name + r'\]\n[ \t]*`[^`]*`\n'
        body, count = re.subn(field, lambda _: '[' + name + ']\n\t`' + explanation + '`\n', body, count=1)
        if count != 1:
            raise ValueError('Two-piece explanation missing: ' + name)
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
    print('Applied the two-piece native weapon enchantment and per-target curse.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
