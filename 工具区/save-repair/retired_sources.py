"""Retire exact previous repair-only source files after an overlay update."""
import hashlib
import json
from pathlib import Path


def retire_sources(client):
    author = Path(__file__).with_name('retired-sources.json')
    spec = json.loads(author.read_text(encoding='utf-8'))
    removed, pending = [], []
    for row in spec['files']:
        path = client / row['path']
        try:
            if not path.exists():
                continue
            if not path.resolve().is_relative_to(client.resolve()) or path.is_symlink():
                raise ValueError('路径为链接或超出当前游戏目录，保留。')
            with path.open('rb') as stream:
                before = hashlib.file_digest(stream, 'sha256').hexdigest()
            if before not in row['sha256']:
                raise ValueError('旧制作源已被另行修改，保留并报告。')
            with path.open('rb') as stream:
                if hashlib.file_digest(stream, 'sha256').hexdigest() != before:
                    raise RuntimeError('旧修复源码前值已变化，保留。')
            path.unlink()
            removed.append({'path': row['path'], 'before_sha256': before})
        except Exception as error:
            pending.append({'path': row['path'], 'reason': str(error)})
    return {'removed': removed, 'pending': pending}
