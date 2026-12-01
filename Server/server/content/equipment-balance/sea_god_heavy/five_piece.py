"""Add the approved five-piece explanation for the elemental damage rule.

The actual hit consumer is the data-driven elemental-damage module in DNFUI;
this set section intentionally does not create another damage event.
"""
from pathlib import Path
import argparse
import re
import zipfile

ROOT = Path(__file__).resolve().parents[5]
RELATIVE = 'equipment/character/partset2/set_item_12404.equ'
SECTION = ('[piece set ability]\n\t5\n'
           '[parameter basic explain]\n\t`攻击诅咒状态的敌人时，冰属性伤害+15%%`\n'
           '[parameter detail explain]\n\t`攻击诅咒状态的敌人时，冰属性伤害+15%%`\n'
           '[/piece set ability]\n')


def author(source):
    text = source.replace('\r\n', '\n')
    pattern = r'(?ms)^\[piece set ability\]\n\s*5\s*\n.*?^\[/piece set ability\]\n'
    found = list(re.finditer(pattern, text))
    if len(found) > 1:
        raise ValueError('Unexpected duplicate five-piece set sections')
    if found:
        if found[0][0] != SECTION:
            raise ValueError('The existing five-piece effect differs from the approved author')
        return text
    return text.rstrip('\n') + '\n' + SECTION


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
            raise ValueError('The shared set author changed concurrently')
        target.write_bytes(after)
    (work / 'paths.txt').write_text(RELATIVE + '\n' if before != after else '', encoding='utf-8')
    print('Applied the five-piece explanation; the elemental damage consumer is in DNFUI.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
