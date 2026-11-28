"""Remove confirmed retired-name labels; retain identities, effects and true names.

Candidates come from a bounded text search. The audit freezes actual [name] /
[name2] values, so references are changed only for names proven in that audit.
No broad substitution of the Chinese character for 'old' is performed.
"""
from pathlib import Path
import argparse, collections, hashlib, json, re, zipfile

ROOT = Path(__file__).resolve().parents[4]
S = ROOT / 'script'
LABEL = re.compile(r'^\s*(?:[（(\[【]\s*(?:旧|舊|old)\s*[）)\]】]\s*|旧版\s*[:：·]?\s*)', re.I)
NAME = re.compile(r'(?m)^\[(name|name2)\]\s*\n\s*`([^`]*)`')


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--audit', type=Path, required=True)
    ap.add_argument('--candidates', type=Path, nargs='+', required=True)
    ap.add_argument('--out', type=Path, required=True)
    ap.add_argument('--apply', action='store_true')
    a = ap.parse_args()
    a.out.mkdir(parents=True, exist_ok=True)
    audit = json.loads(a.audit.read_text('utf8'))
    names = {r['before']: r['after'] for r in audit['explicit']}
    assert all(before != after and after and LABEL.sub('', before) == after for before, after in names.items())
    references = re.compile('|'.join(re.escape(n) for n in sorted(names, key=len, reverse=True)))
    paths = {r['path'] for r in audit['explicit']}
    for candidate in a.candidates:
        for line in candidate.read_text('utf-8-sig').splitlines():
            if not line.strip():
                continue
            p = Path(line)
            if not p.is_absolute():
                p = ROOT / p
            paths.add(p.resolve().relative_to(S).as_posix())
    changes = {}
    report = []
    for rel in sorted(paths):
        p = S / rel
        raw = p.read_bytes()
        text = raw.decode('utf8')  # preserve the original BOM and line endings
        count = 0
        def string(m):
            nonlocal count
            value, n = references.subn(lambda match: names[match[0]], m[1])
            count += n
            return '`' + value + '`'
        result = re.sub(r'`([^`]*)`', string, text)
        if result == text:
            continue
        changed_names = [(m[1], m[2], LABEL.sub('', m[2])) for m in NAME.finditer(text) if LABEL.sub('', m[2]) != m[2]]
        # Text-only changes must leave every non-string token byte-identical.
        strip = lambda t: re.sub(r'`[^`]*`', '`STRING`', t)
        assert strip(result) == strip(text), rel
        out = result.encode('utf8')
        changes[rel] = out
        report.append(dict(path=rel, named_fields=len(changed_names), references=count,
                           before_sha256=hashlib.sha256(raw).hexdigest(), after_sha256=hashlib.sha256(out).hexdigest()))
    if a.apply:
        with zipfile.ZipFile(a.out / 'before-text.zip', 'a', zipfile.ZIP_DEFLATED) as z:
            saved = set(z.namelist())
            for rel, data in changes.items():
                p = S / rel
                if rel not in saved:
                    z.writestr(rel, p.read_bytes())
                p.write_bytes(data)
        (a.out / 'paths.txt').write_text('\n'.join(changes) + '\n', 'utf8')
    payload = dict(candidate_files=len(paths), changed_files=len(changes),
                   renamed_fields=sum(r['named_fields'] for r in report),
                   references=sum(r['references'] for r in report),
                   groups=dict(collections.Counter(r['path'].split('/')[0] for r in report)), files=report)
    (a.out / ('applied.json' if a.apply else 'plan.json')).write_text(json.dumps(payload, ensure_ascii=False, indent=2), 'utf8')
    print(json.dumps({k: v for k, v in payload.items() if k != 'files'}, ensure_ascii=False))


if __name__ == '__main__':
    main()
