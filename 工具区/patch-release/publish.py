"""Publish the cumulative 115US files to the GAF directory."""
from pathlib import Path
import argparse
import datetime
import json
import shutil
import time

PROJECT = Path(__file__).resolve().parents[2]
HERE = Path(__file__).resolve().parent
REGISTRY = HERE / 'cumulative-files.json'
META = '补丁文件清单.json'


def key(path):
    return path.replace('\\', '/').casefold()


def write_json(path, data):
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, default=PROJECT.parent / 'GAF')
    parser.add_argument('--plan', action='store_true')
    parser.add_argument('--retain-unlisted', action='store_true')
    parser.add_argument('--no-readback', action='store_true')
    parser.add_argument('--preserve-existing', action='append', default=[])
    args = parser.parse_args()

    recipe = json.loads((HERE / 'manifest.json').read_text(encoding='utf-8'))
    registry = json.loads(REGISTRY.read_text(encoding='utf-8'))
    files = {key(row['path']): row for row in registry['files']}
    retired = recipe.get('retire_paths', [])
    for path in retired:
        files.pop(key(path), None)
    for row in recipe['files']:
        files[key(row['path'])] = row
    cumulative = sorted(files.values(), key=lambda row: key(row['path']))
    if args.plan:
        print(json.dumps({'mode': 'plan', 'files': len(cumulative), 'output': str(args.output)}, ensure_ascii=False))
        return

    output = args.output
    output.mkdir(parents=True, exist_ok=True)
    metadata = output / META
    prior = json.loads(metadata.read_text(encoding='utf-8')) if args.retain_unlisted and metadata.exists() else {'files': []}
    retained = {key(row['path']): row for row in prior['files']}
    updated = {key(row['path']) for row in recipe['files']}
    started = time.monotonic()
    delivered = []
    for row in cumulative:
        name = row['path'].replace('\\', '/')
        identity = key(name)
        if args.retain_unlisted and identity not in updated and identity in retained:
            delivered.append(retained[identity])
            continue
        source = PROJECT / row.get('source', name)
        target = output / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
        delivered.append({'path': name, 'kind': row.get('kind', 'runtime'),
                          'bytes': source.stat().st_size, 'sha256': None, 'purpose': row['purpose']})

    removed = []
    for name in retired:
        path = output / name
        if path.is_file():
            path.unlink()
            removed.append(name)
    published_at = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=8))).isoformat(timespec='seconds')
    runtime = [row for row in delivered if row['kind'] == 'runtime']
    sources = [row for row in delivered if row['kind'] == 'source']
    total = sum(row['bytes'] for row in delivered)
    result = {
        'format': '115us-runtime-patch-v1', 'published_at': published_at,
        'baseline': registry['baseline'], 'baseline_id': registry['baseline_id'], 'cumulative': True,
        'release_id': recipe['release_id'], 'release_title': recipe['release_title'],
        'changes': recipe['changes'], 'runtime_started': False, 'files': delivered,
        'removed_obsolete_files': removed, 'preserved_existing_files': args.preserve_existing,
        'runtime_files': len(runtime), 'runtime_bytes': sum(row['bytes'] for row in runtime),
        'source_files': len(sources), 'source_bytes': sum(row['bytes'] for row in sources),
        'payload_files': len(delivered), 'payload_bytes': total,
        'elapsed_seconds': round(time.monotonic() - started, 2),
    }
    log_path = HERE / 'changelog.txt'
    history = log_path.read_text(encoding='utf-8')
    marker = '[' + recipe['release_id'] + ']'
    if not any(line == marker or line.startswith(marker + ' ') for line in history.splitlines()):
        history += '\n' + marker + ' ' + recipe['release_title'] + '\n发布时间：' + published_at + '\n'
        history += ''.join('- ' + change + '\n' for change in recipe['changes'])
        history += f'本版交付：{len(runtime)}个运行文件、{len(sources)}个源码／输入文件，共{total}字节。\n'
        log_path.write_text(history, encoding='utf-8')
    shutil.copyfile(HERE / 'notes.txt', output / '补丁说明.txt')
    (output / '更新日志.txt').write_text(history, encoding='utf-8')
    write_json(metadata, result)
    registry.update(files=cumulative, updated_at=published_at)
    registry.pop('pending_release_id', None)
    registry.pop('pending_retire_paths', None)
    write_json(REGISTRY, registry)
    print(json.dumps({key: result[key] for key in ('published_at', 'runtime_files', 'runtime_bytes',
          'source_files', 'source_bytes', 'payload_files', 'payload_bytes', 'elapsed_seconds', 'runtime_started')},
          ensure_ascii=False), flush=True)


if __name__ == '__main__':
    main()
