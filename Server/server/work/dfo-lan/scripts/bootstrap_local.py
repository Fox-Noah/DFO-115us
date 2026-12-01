"""Explicitly create an empty SQLite save; normal startup applies its schema."""
import argparse
import json
import pathlib
import sqlite3


def initialize(path):
    path = pathlib.Path(path).resolve()
    config_path = pathlib.Path(__file__).resolve().parent.parent / 'runtime/storage/local.json'
    config = json.loads(config_path.read_text(encoding='utf-8-sig'))
    if config.get('driver') != 'sqlite':
        raise RuntimeError('当前配置不是 SQLite；旧 PostgreSQL 存档应迁移，不能初始化替代。')
    configured = pathlib.Path(config['sqlite_path'])
    if not configured.is_absolute():
        configured = config_path.parent / configured
    if configured.resolve() != path:
        raise RuntimeError('初始化路径与当前正式配置不一致。')
    for item in (path, pathlib.Path(str(path) + '-wal'), pathlib.Path(str(path) + '-shm'), config_path.parent / 'pgdata'):
        if item.exists():
            raise RuntimeError('已有存档或数据库状态，拒绝重新初始化：' + str(item))
    path.parent.mkdir(parents=True, exist_ok=True)
    # Exclusive creation prevents another start/init from being overwritten.
    with path.open('xb'):
        pass
    with sqlite3.connect(path) as connection:
        connection.execute('PRAGMA user_version=0')
    print('SQLITE_CREATED ' + str(path))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--driver', choices=['sqlite'], required=True)
    parser.add_argument('--sqlite-path', required=True)
    args = parser.parse_args()
    initialize(args.sqlite_path)
