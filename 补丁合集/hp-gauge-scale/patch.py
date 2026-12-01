"""Apply/check/restore the guarded default monster HP-gauge scale patch."""
import argparse
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=('check', 'apply', 'restore'))
    parser.add_argument('--manifest', type=Path, default=ROOT / 'default-gauge.patch.json')
    parser.add_argument('--report', type=Path)
    args = parser.parse_args()
    plan = json.loads(args.manifest.read_text(encoding='utf-8-sig'))
    source = Path(plan['source'])
    restore = args.action == 'restore'
    expected_hash = plan['after_sha256' if restore else 'before_sha256'].lower()
    target_hash = plan['before_sha256' if restore else 'after_sha256'].lower()
    edits = plan['inverse_patches' if restore else 'patches']
    with source.open('rb' if args.action == 'check' else 'r+b') as stream:
        data = stream.read()
        actual_hash = hashlib.sha256(data).hexdigest()
        if actual_hash == target_hash:
            status = 'already-restored' if restore else 'already-installed'
        else:
            if actual_hash != expected_hash:
                raise RuntimeError('EXE differs from the guarded source; rederive the patch from current bytes')
            candidate = bytearray(data)
            for edit in edits:
                offset = edit['foa']
                before, after = bytes.fromhex(edit['before']), bytes.fromhex(edit['after'])
                if len(before) != len(after) or candidate[offset:offset + len(before)] != before:
                    raise RuntimeError('Guarded bytes differ: ' + edit['name'])
                candidate[offset:offset + len(after)] = after
            if hashlib.sha256(candidate).hexdigest() != target_hash:
                raise RuntimeError('Candidate differs from the verified patch')
            if args.action == 'check':
                status = 'ready'
            else:
                for edit in edits:
                    stream.seek(edit['foa'])
                    stream.write(bytes.fromhex(edit['after']))
                stream.flush()
                stream.seek(0)
                if hashlib.sha256(stream.read()).hexdigest() != target_hash:
                    raise RuntimeError('Written EXE differs from the verified patch')
                status = 'restored' if restore else 'installed'
    result = dict(status=status, source=str(source), action=args.action, before_sha256=actual_hash,
                  after_sha256=target_hash if status != 'ready' else actual_hash,
                  patches=len(edits), declared_bytes=sum(len(bytes.fromhex(e['after'])) for e in edits))
    if args.report:
        args.report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    main()
