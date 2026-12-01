"""Apply/check/restore only the exact scoped default-gauge patch bytes."""
import argparse
import json
from pathlib import Path


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('action', choices=('check', 'apply', 'restore'))
    p.add_argument('--manifest', type=Path, default=Path(__file__).with_name('default_gauge.patch.json'))
    a = p.parse_args()
    plan = json.loads(a.manifest.read_text('utf-8'))
    path = Path(plan['source'])
    patches = plan['patches']
    forward = a.action != 'restore'
    with path.open('rb' if a.action == 'check' else 'r+b') as f:
        for guard in plan['guards']:
            f.seek(guard['foa'])
            assert f.read(len(bytes.fromhex(guard['bytes']))) == bytes.fromhex(guard['bytes']), hex(guard['va'])
        states = []
        for edit in patches:
            f.seek(edit['foa'])
            current = f.read(len(bytes.fromhex(edit['before'])))
            states.append('before' if current == bytes.fromhex(edit['before']) else 'after' if current == bytes.fromhex(edit['after']) else 'unknown')
        assert len(set(states)) == 1 and states[0] != 'unknown', states
        wanted = 'after' if forward else 'before'
        if a.action == 'check' or states[0] == wanted:
            print(json.dumps({'action': a.action, 'state': states[0], 'source': str(path)}))
            return
        for edit in patches:
            f.seek(edit['foa'])
            f.write(bytes.fromhex(edit[wanted]))
        f.flush()
        for edit in patches:
            f.seek(edit['foa'])
            assert f.read(len(bytes.fromhex(edit[wanted]))) == bytes.fromhex(edit[wanted])
    print(json.dumps({'action': a.action, 'state': wanted, 'source': str(path), 'ranges': len(patches)}))


if __name__ == '__main__':
    main()
