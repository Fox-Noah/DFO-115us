"""Editable execution source for the native save-upgrade GUI.

All live-save backup, cumulative updates, activation and recovery decisions live here.
The native companion uses current game consumers against an owned staging DB.
"""
import argparse
from contextlib import closing, ExitStack
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / 'Server/server/work/dfo_probe_tools'))
from client_defaults import apply_common_file, load_defaults
from backups import (TOOL_VERSION, activate, check_sqlite, connect,
                     list_original, original_backup, read_original, storage_path)
from report import change_counts, load_copy, write_report
from lease import repair_lease
from legacy_repairs import apply_sqlite_defaults, recipient_config_paths
from normalize import repair_missing_attributes, requests
from retired_sources import retire_sources
from sqlite_repairs import consolidate_female_g_series, refund_female_mechanic_starters
from mythic_ranks import repair_mythic_ranks
from runtime_stop import stop_runtime


def emit(kind, **data):
    print(json.dumps({'event': kind, **data}, ensure_ascii=False), flush=True)


class NativeRules:
    def __init__(self, root, stage):
        self.root, self.stage = root, stage
        self.binary = HERE / 'native-stage.exe'

    def call(self, *arguments):
        environment = os.environ.copy()
        environment['DFO_SAVE_REPAIR_ROOT'] = str(self.root)
        environment['DFO_SAVE_REPAIR_STAGE'] = str(self.stage.resolve())
        result = subprocess.run([str(self.binary), '--root', str(self.root), *arguments],
                                env=environment, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                encoding='utf-8', errors='replace', creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
        if result.returncode:
            raise RuntimeError(result.stderr.strip() or '原生规则处理未完成。')
        return json.loads(result.stdout)

    def metadata(self):
        return json.loads(subprocess.check_output([str(self.binary), '--metadata'], encoding='utf-8', creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0)))

    def reference(self, connection):
        request = self.stage.parent / 'reference-request.json'
        request.write_text(json.dumps(requests(connection), ensure_ascii=False), encoding='utf-8')
        return self.call('--reference', str(request))

    def repair(self):
        return self.call('--apply', '--stage', str(self.stage))


def data_version(connection):
    return connection.execute('PRAGMA data_version').fetchone()[0]


def assert_unchanged(source, version):
    if data_version(source) != version:
        raise RuntimeError('处理期间原存档已变化，请重新校正。')


def _upgrade(root, native_factory=NativeRules, notify=emit, settings=True):
    database = storage_path(root)
    copy = load_copy()
    workflow = copy['workflow']
    labels = copy['step_labels']

    def line(key, **values):
        notify('line', line=workflow[key].format(**values))

    def outcome(counts, issues, changed=False, staged=True):
        if counts:
            for key, count in counts.items():
                if count:
                    details = copy['report_copy']['count'].format(step=labels.get(key, key), count=count)
                    line('staged' if staged else 'applied', details=details)
        elif changed:
            line('staged_unlisted')
        if issues:
            line('pending', count=issues)

    notify('progress', phase='inspecting')
    report = {'tool_version': TOOL_VERSION, 'status': 'not_applied', 'warnings': [], 'pending': []}
    try:
        stop_runtime(root, notify)
    except RuntimeError as error:
        report['warnings'].append(str(error))
        return report
    check_sqlite(database, foreign_keys=False)
    with closing(connect(database)) as original:
        version = data_version(original)
        needs_backup = not (root / '存档备份/原始存档.sqlite3').is_file()
        if needs_backup:
            notify('progress', phase='backing_up')
        backup = original_backup(root, original)
        report['backup_created'] = needs_backup and backup is not None
        work = root / '存档备份/.work'
        work.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix='upgrade-', dir=work) as temporary, ExitStack() as connections:
            stage = Path(temporary) / 'working.sqlite3'
            line('copying')
            with closing(sqlite3.connect(stage)) as copied:
                original.backup(copied)
                # The native worker opens in WAL mode. Set it before observing commits.
                copied.execute('PRAGMA journal_mode=WAL')
            observer = connections.enter_context(closing(connect(stage)))
            stage_version = data_version(observer)
            native = native_factory(root, stage)

            def run(name, action):
                try:
                    value = action()
                    report[name] = value
                    if isinstance(value, dict):
                        report['pending'].extend(value.get('pending') or [])
                    return value
                except Exception as error:
                    report['pending'].append({'repair': name, 'reason': str(error)})
                    return {}

            def check(name, action, staged=True):
                line('checking', step=labels[name])
                before = data_version(observer)
                pending = len(report['pending'])
                value = run(name, action)
                outcome(change_counts({name: value}), len(report['pending']) - pending,
                        changed=data_version(observer) != before, staged=staged)
                return value

            notify('progress', phase='upgrading')
            line('loading_rules')
            metadata = run('metadata', native.metadata)
            defaults = run('defaults', load_defaults)
            # The registered Python increments do not depend on PVF/native work.
            check('legacy', lambda: apply_sqlite_defaults(root, defaults, lambda value: None,
                metadata.get('save_identity'), database_override=stage))
            def attributes():
                with closing(connect(stage, writable=True)) as connection:
                    reference = native.reference(connection) if requests(connection)['roles'] else {'roles': {}}
                    return repair_missing_attributes(connection, reference)
            check('attributes', attributes)
            # The helper is leased against the disposable stage, never the live DB.
            def rules():
                with repair_lease(root, database_override=stage):
                    return native.repair()
            native_result = check('native', rules)
            def g_series():
                with closing(connect(stage, writable=True)) as connection:
                    starters = refund_female_mechanic_starters(
                        connection, native_result.get('female_mechanic_unspent', {}))
                    result = consolidate_female_g_series(connection)
                    connection.commit()
                    result['changes'][:0] = starters['changes']
                    result['pending'][:0] = starters['pending']
                    return result
            check('g_series', g_series)
            def mythic_ranks():
                with closing(connect(stage, writable=True)) as connection:
                    result = repair_mythic_ranks(connection)
                    connection.commit()
                    return result
            check('mythic_ranks', mythic_ranks)
            shared_settings_available = False
            try:
                has_changes = data_version(observer) != stage_version
                if settings or has_changes:
                    shared_settings_available = stop_runtime(root, notify)
                if has_changes:
                    line('writing')
                    with repair_lease(root):
                        assert_unchanged(original, version)
                        activate(stage, database)
                    report['status'] = 'updated'
                    line('written')
                else:
                    assert_unchanged(original, version)
                    report['status'] = 'verified'
            except Exception as error:
                report['warnings'].append(str(error))
            # Independent file settings and source retirement do not veto output.
            check('retired_sources', lambda: retire_sources(root), staged=False)
            if settings and report['status'] in ('updated', 'verified'):
                if not shared_settings_available:
                    report['warnings'].append(copy['messages']['shared_settings_in_use'])
                else:
                    line('checking', step=labels['client-settings'])
                    warnings = len(report['warnings'])
                    report['settings'] = []
                    try:
                        for path in recipient_config_paths(root):
                            try:
                                report['settings'].append(apply_common_file(path, defaults['common'], lambda value: None))
                            except Exception as error:
                                report['warnings'].append(str(error))
                    except Exception as error:
                        report['warnings'].append(str(error))
                    outcome(change_counts({'settings': report['settings']}), len(report['warnings']) - warnings, staged=False)
            if report['pending']:
                report['warnings'].append('%d 项未能处理，已保留对应原值；详见处理记录。' % len(report['pending']))
            return report


def upgrade(root, native_factory=NativeRules, notify=emit, settings=True):
    try:
        report = _upgrade(root, native_factory, notify, settings)
        try:
            report['report_path'] = str(write_report(root, report))
        except Exception as error:
            report['warnings'].append('处理记录未能保存：' + str(error))
        return report
    finally:
        work = root / '存档备份/.work'
        if work.is_dir() and not any(work.iterdir()):
            work.rmdir()


def restore(root, notify=emit):
    database = storage_path(root)
    selected = read_original(root)
    stop_runtime(root, notify)
    with repair_lease(root):
        notify('progress', phase='restoring')
        activate(selected, database)
    result = {'status': 'restored', 'warnings': []}
    result['report_path'] = str(write_report(root, result))
    return result


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('operation', choices=['correct', 'restore', 'list'])
    parser.add_argument('--root', required=True)
    parser.add_argument('--no-settings', action='store_true', help='只处理所选游戏目录的数据库，不修改 Windows 客户端设置')
    args = parser.parse_args()
    root = Path(args.root).resolve()
    if not (root / 'DFO.exe').is_file():
        raise ValueError('未找到有效游戏目录。')
    if args.operation == 'list':
        emit('backups', backups=list_original(root))
        return 0
    result = upgrade(root, settings=not args.no_settings) if args.operation == 'correct' else restore(root)
    emit('result', **{key: result[key] for key in ('status', 'report_path', 'warnings') if key in result})
    return 0 if result['status'] in ('updated', 'verified', 'not_applied', 'restored') else 3


if __name__ == '__main__':
    try:
        sys.exit(main())
    except Exception as error:
        if '--root' in sys.argv:
            try:
                root = Path(sys.argv[sys.argv.index('--root') + 1]).resolve()
                if (root / 'DFO.exe').is_file():
                    write_report(root, {'status': 'failed', 'warnings': [str(error)]})
            except Exception:
                pass
        emit('error', message=str(error))
        sys.exit(1)
