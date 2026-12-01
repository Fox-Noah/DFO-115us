"""Exactly one original save backup. No history, result copies or JSON files."""
from contextlib import closing
import json
from pathlib import Path
import re
import sqlite3

TOOL_VERSION = '2026-11-06-11'


def storage_path(root):
    settings = root / 'Server/server/work/dfo-lan/runtime/storage/local.json'
    config = json.loads(settings.read_text(encoding='utf-8-sig'))
    driver = str(config.get('driver') or ('sqlite' if config.get('sqlite_path') else '')).lower()
    if driver != 'sqlite' or not config.get('sqlite_path'):
        raise ValueError('没有可处理的 SQLite 存档。')
    path = Path(config['sqlite_path'])
    if path.drive and not path.is_absolute():
        raise ValueError('存储路径不能使用盘符相对路径。')
    if not path.is_absolute():
        path = settings.parent / path
    path = path.resolve()
    if not path.is_file():
        raise ValueError('未找到现有存档；没有创建替代库。')
    return path


def connect(path, writable=False):
    suffix = '?mode=rw' if writable else '?mode=ro'
    if not writable and path.name == '原始存档.sqlite3':
        suffix += '&immutable=1'
    return sqlite3.connect(path.resolve().as_uri() + suffix, uri=True, timeout=0)


def check_sqlite(path, foreign_keys=True):
    with closing(connect(path)) as database:
        # Historical CHECK failures are data issues for individual registered
        # updates, not evidence that SQLite cannot make a consistent snapshot.
        database.execute('PRAGMA ignore_check_constraints=ON')
        integrity = [row[0] for row in database.execute('PRAGMA integrity_check')]
        if integrity != ['ok']:
            raise ValueError('存档完整性检查失败：' + '; '.join(integrity[:4]))
        foreign = database.execute('PRAGMA foreign_key_check').fetchall() if foreign_keys else []
        if foreign:
            raise ValueError('存档有未解决的外键引用：%d 项。' % len(foreign))
        tables = {row[0] for row in database.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        if not {'accounts', 'characters'} & tables:
            raise ValueError('不是当前游戏的角色存档。')
        return {'integrity': 'ok', 'foreign_keys': not foreign if foreign_keys else None,
                'application_id': database.execute('PRAGMA application_id').fetchone()[0],
                'characters': database.execute('SELECT count(*) FROM characters').fetchone()[0] if 'characters' in tables else 0}


def original_backup(root, source=None):
    """Keep the first original only; adopt the oldest file from the old tool."""
    folder = root / '存档备份'
    if source is None and not folder.exists():
        return None
    folder.mkdir(parents=True, exist_ok=True)
    target = folder / '原始存档.sqlite3'
    old = sorted(path for path in folder.glob('*.sqlite3') if re.fullmatch(r'\d{8}T\d{6}_[0-9a-f]{12}\.sqlite3', path.name))
    if not target.exists():
        if old:
            first = old[0]
            wal = Path(str(first) + '-wal')
            if wal.is_file() and wal.stat().st_size:
                with closing(connect(first)) as previous:
                    create_original(previous, target)
            else:
                first.rename(target)
        elif source is not None:
            create_original(source, target)
    if target.is_file():
        # Only this tool's former timestamp files are retired. No second copy.
        for path in folder.iterdir():
            if path.is_file() and re.fullmatch(r'\d{8}T\d{6}_[0-9a-f]{12}(?:\.report)?\.json|\d{8}T\d{6}_[0-9a-f]{12}\.sqlite3(?:-wal|-shm)?', path.name):
                path.unlink()
        return target
    return None


def create_original(source, path):
    # The first backup includes committed WAL pages. Later runs never open it
    # for writing. DELETE journal mode avoids persistent WAL/SHM sidecars.
    with path.open('xb'):
        pass
    try:
        with closing(sqlite3.connect(path)) as destination:
            source.backup(destination, pages=256, progress=backup_progress, sleep=0.05)
            destination.execute('PRAGMA journal_mode=DELETE')
    except Exception:
        path.unlink(missing_ok=True)
        raise


def list_original(root):
    return [{'id': 'original'}] if original_backup(root) is not None else []


def read_original(root):
    path = original_backup(root)
    if path is None:
        raise ValueError('没有原始存档备份。')
    return path


def backup_progress(status, remaining, total):
    if status in (sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED):
        raise RuntimeError('存档正在被其他程序占用，复制未完成。')


def activate(snapshot, database_path):
    # SQLite owns the destination write transaction and WAL handling. The
    # package-wide lease prevents the gateway/GM tools from opening a writer.
    source = connect(snapshot)
    destination = connect(database_path, writable=True)
    try:
        source.backup(destination, pages=256, progress=backup_progress, sleep=0.05)
    finally:
        destination.close()
        source.close()
