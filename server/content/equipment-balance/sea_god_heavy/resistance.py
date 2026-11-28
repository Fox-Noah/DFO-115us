"""Apply the native curse-conditioned enemy resistance effect for the set.

Run after three_piece.py. Five-piece damage is maintained separately in
elemental_damage/rules.json and the existing client damage bridge.
"""
from pathlib import Path
import argparse
import re
import zipfile

from equipment import register, status

ROOT = Path(__file__).resolve().parents[5]
SET = 'equipment/character/partset2/set_item_12404.equ'
LIST = 'list/appendage.lst'
APD_ID = 963284
APD = f'appendage/equipment/local_sea_god_heavy/{APD_ID}.apd'


def authored_set(source):
    text = source.replace('\r\n', '\n')
    pattern = r'(?ms)(^\[piece set ability\]\n\s*3\s*\n)(.*?)(^\[/piece set ability\]\n)'
    matches = list(re.finditer(pattern, text))
    if len(matches) != 1:
        raise ValueError('Unexpected three-piece set section')
    match = matches[0]
    body = match[2]
    apply = (f'[if]\n[time]\n\t100\t1\t0\n[/if]\n[then]\n'
             f'[target]\n\tall enemy\n\t-1\n[target has activestatus on]\n\t1\n\tcurse\n'
             f'[equipment duration]\n\t500\n[appendage]\n\t{APD_ID}\n[/then]\n')
    remove = (f'[if]\n[time]\n\t100\t1\t0\n[/if]\n[then]\n'
              f'[target]\n\tall enemy\n\t-1\n[target hasn\'t activestatus on]\n\t1\n\tcurse\n'
              f'[remove appendage by append me]\n\t{APD_ID}\n[/then]\n')
    if str(APD_ID) in body:
        if apply not in body or remove not in body:
            raise ValueError('The existing resistance effect differs')
    else:
        marker = '[parameter basic explain]\n'
        if body.count(marker) != 1:
            raise ValueError('Three-piece explanation marker missing')
        body = body.replace(marker, apply + remove + marker, 1)
    prefix = '处于诅咒状态的敌人冰属性抗性-25\\n'
    for name in ('parameter basic explain', 'parameter detail explain'):
        field = r'(?m)^\[' + name + r'\]\n[ \t]*`([^`]*)`\n'
        def explain(found):
            value = found[1]
            return '[' + name + ']\n\t`' + (value if value.startswith(prefix) else prefix + value) + '`\n'
        body, count = re.subn(field, explain, body, count=1)
        if count != 1:
            raise ValueError('Three-piece explanation missing: ' + name)
    return text[:match.start()] + match[1] + body + match[3] + text[match.end():]


def apply(root, work):
    script = root / 'script'
    list_path = script / LIST
    payload = status(('water resistance',), (-25,), (0,), 500)
    payload = payload.replace('[buff]\n\t1\n', '[buff]\n\t0\n', 1)
    desired = {
        SET: authored_set((script / SET).read_text(encoding='utf-8-sig')),
        LIST: register(list_path.read_bytes(), [(APD_ID, APD)]),
        APD: payload,
    }
    pending = []
    for relative, value in sorted(desired.items()):
        target = script / relative
        before = target.read_bytes() if target.exists() else None
        if before and b'\r\n' in before:
            value = value.replace('\n', '\r\n')
        after = (b'\xef\xbb\xbf' if before and before.startswith(b'\xef\xbb\xbf') else b'') + value.encode('utf8')
        if relative == APD and before is not None and before != after:
            raise ValueError('The private resistance appendage already differs')
        if before != after:
            pending.append((relative, target, before, after))
    work.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(work / 'script-before.zip', 'x', zipfile.ZIP_DEFLATED) as archive:
        for relative, _, before, _ in pending:
            if before is not None:
                archive.writestr(relative, before)
    for relative, target, before, _ in pending:
        if (target.read_bytes() if target.exists() else None) != before:
            raise ValueError('Concurrent script change: ' + relative)
    for _, target, _, after in pending:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(row[0] + '\n' for row in pending), encoding='utf8')
    print(f'Applied the native curse-conditioned resistance effect to {len(pending)} script entries; five-piece uses the separately maintained elemental rule.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
