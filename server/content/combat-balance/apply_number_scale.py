"""Apply the current global damage divisor and the associated HP/G-series authors."""
from pathlib import Path
import argparse
import json
import re
import subprocess
import sys
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    work = args.work.resolve()
    work.mkdir(parents=True, exist_ok=True)
    cfg = json.loads((HERE / 'number-scale.json').read_text('utf-8'))
    path = ROOT / 'script' / cfg['path']
    before = path.read_bytes()
    text = before.decode(cfg['encoding'])
    match = re.search(r'(\[compress character damage\]\s*)(\d+)', text)
    target = cfg['character_divisor']
    if not match or int(match[2]) not in (target['before'], target['after']):
        raise ValueError('Current character divisor changed outside this author')
    text = text[:match.start(2)] + str(target['after']) + text[match.end(2):]
    after = text.encode(cfg['encoding'])
    if before != after:
        with zipfile.ZipFile(work / 'before-compression.zip', 'x', zipfile.ZIP_DEFLATED) as saved:
            saved.writestr('script/' + cfg['path'], before)
        if path.read_bytes() != before:
            raise ValueError('Compression source changed before write')
        path.write_bytes(after)
    stages = [(HERE / cfg['hp_author'], 'hp')]
    if cfg.get('g_series_author'):
        stages.append((HERE / cfg['g_series_author'], 'g-series'))
    for entry, stage in stages:
        command = [sys.executable, '-X', 'utf8', '-B', str(entry), '--work', str(work / stage)]
        if stage == 'hp':
            command.append('--apply')
        subprocess.run(command, cwd=ROOT, check=True)
    paths = {cfg['path']}
    for _, stage in stages:
        paths.update((work / stage / 'paths.txt').read_text('utf-8').splitlines())
    (work / 'paths.txt').write_text('\n'.join(sorted(paths)) + '\n', 'utf-8')
    print(json.dumps({'revision': cfg['revision'], 'paths': len(paths),
                      'character_divisor': target['after'], 'runtime_started': False}))


if __name__ == '__main__':
    main()
