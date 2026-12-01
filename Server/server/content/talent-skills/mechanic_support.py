"""Author the reviewed Tempester, light enchant and Sparrow VP changes."""
from pathlib import Path
import argparse
import json
import re
import zipfile

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / 'script'
COPY = Path(__file__).with_name('mechanic-support-copy.json')


def field(text, name, value):
    pattern = re.compile(r'(?m)(^\[' + re.escape(name) + r'\]\n)[^\[]*?(?=^\[|\Z)')
    matches = list(pattern.finditer(text))
    if not matches:
        raise ValueError('Missing field ' + name)
    hit = matches[0]
    return text[:hit.start()] + hit[1] + '\t' + value + '\n' + text[hit.end():]


def body(text, name, value):
    pattern = re.compile(r'(?ms)(^\[' + re.escape(name) + r'\]\n).*?(^\[/' + re.escape(name) + r'\]\n)')
    text, count = pattern.subn(lambda m: m[1] + '\t' + value + '\n' + m[2], text, count=1)
    if count != 1:
        raise ValueError('Missing block ' + name)
    return text


def remove(text, name):
    return re.sub(r'(?ms)^\[' + re.escape(name) + r'\]\n.*?^\[/' + re.escape(name) + r'\]\n', '', text)


def apply(work):
    work = Path(work)
    work.mkdir(parents=True, exist_ok=True)
    copy = json.loads(COPY.read_text('utf-8'))
    pending = {}
    for rel, edits in copy['files'].items():
        path = ROOT / rel
        raw = path.read_bytes()
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf-8'
        text = raw.decode(encoding).replace('\r\n', '\n')
        for edit in edits:
            before = edit['before'].replace('\\\\n', '\\n')
            after = edit['after'].replace('\\\\n', '\\n')
            if before and before in text:
                if text.count(before) != 1:
                    raise ValueError('Ambiguous copy: ' + rel + ' ' + edit['field'])
                text = text.replace(before, after, 1)
            elif after and after in text or not after and before not in text:
                continue
            else:
                raise ValueError('Copy source differs: ' + rel + ' ' + edit['field'])
        text = remove(text, 'pvp')
        text = remove(text, 'pvp purchase cost')
        pending[rel.removeprefix('script/')] = (raw, text, encoding)

    for rel in ['skill/atgunner/solarmodulesystem.skl', 'clientonly/skilltree/atgunner_sp.co']:
        raw = (SCRIPT / rel).read_bytes()
        encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf-8'
        pending[rel] = (raw, raw.decode(encoding).replace('\r\n', '\n'), encoding)
    for rel, (raw, text, encoding) in list(pending.items()):
        if rel == 'skill/atgunner/robottempester.skl':
            text = field(text, 'seal enable', '0')
        elif rel == 'skill/atgunner/transformation.skl':
            text = remove(text, 'increase appoint skill damage')
            text = body(text, 'level info', '3\t0\t0\t0')
            text = field(text, 'maximum level', '1')
            text = field(text, 'growtype maximum level', '0\t0\t0\t1\t0\t0')
        elif rel == 'skill/atgunner/solarmodulesystem.skl':
            # The retained definition is data for factory VP2, never a learned passive.
            text = field(text, 'maximum level', '0')
            text = field(text, 'growtype maximum level', '0\t0\t0\t0\t0\t0')
        elif rel == 'skill/atgunner/sparrowfactory.skl':
            text = remove(text, 'variation skill')
            # Original col17 enables the post-shot protective field. Keep it zero;
            # the new col27 independently selects the one-shot native solar form.
            option = re.search(r'(?ms)^\[option2\].*?(?=^\[/variation point\])', text)
            if not option:
                raise ValueError('Missing factory VP2')
            updated, count = re.subn(r'(83\s+\[static\]\s+)17(\s+\+\s+1)', r'\g<1>27\2', option[0])
            if not count and not re.search(r'83\s+\[static\]\s+27\s+\+\s+1', option[0]):
                raise ValueError('Factory VP2 marker differs')
            text = text[:option.start()] + updated + text[option.end():]
            match = re.search(r'(?ms)^\[static data\]\n(.*?)^\[/static data\]', text)
            values = match[1].split()
            if len(values) == 27:
                values.append('0')
            elif len(values) != 28:
                raise ValueError('Factory static width differs')
            text = body(text, 'static data', '\t'.join(values))
        elif rel == 'clientonly/skilltree/atgunner_sp.co':
            text = re.sub(r'(?ms)^\[skill info\]\n\[index\]\n\s*263\n.*?^\[/skill info\]\n', '', text)
            text = re.sub(r'(?m)^\[next skill\]\n\s*263\n', '', text)
        pending[rel] = (raw, text, encoding)
    changes = {}
    for rel, (raw, text, encoding) in pending.items():
        ending = '\r\n' if b'\r\n' in raw else '\n'
        after = text.replace('\n', ending).encode(encoding)
        if after != raw:
            changes[rel] = (raw, after)
    before = work / 'before-scripts.zip'
    with zipfile.ZipFile(before, 'a' if before.exists() else 'w', zipfile.ZIP_DEFLATED) as archive:
        saved = set(archive.namelist())
        for rel, (raw, _) in changes.items():
            if rel not in saved:
                archive.writestr(rel, raw)
    for rel, (raw, after) in changes.items():
        path = SCRIPT / rel
        if path.read_bytes() != raw:
            raise RuntimeError('Concurrent source change: ' + rel)
        path.write_bytes(after)
    (work / 'paths.txt').write_text('\n'.join(changes) + '\n', 'utf-8')
    print(json.dumps({'modified_scripts': len(changes)}, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    apply(parser.parse_args().work)
