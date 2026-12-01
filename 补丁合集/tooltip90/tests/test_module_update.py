"""Exercise the real CLI update using isolated bytes, never installed DLLs/DFO."""
import contextlib
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

source = Path(__file__).resolve().parents[1] / 'deploy.py'
spec = importlib.util.spec_from_file_location('tooltip90_update_deploy', source)
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)
process_guard = deploy.user_client_stopped


class ModuleUpdateFixture(unittest.TestCase):
    def setUp(self):
        self.folder = tempfile.TemporaryDirectory(prefix='tooltip90-update-fixture-')
        self.addCleanup(self.folder.cleanup)
        self.root = Path(self.folder.name)
        self.exe = self.root / 'DFO.exe'
        self.module = self.root / 'DNFUI.dll'
        self.built = self.root / 'build' / 'DNFUI.dll'
        self.receipt = self.root / 'deployment.json'
        logger_receipt = self.root / 'logger.json'
        logger_receipt.write_text('{}', encoding='utf-8')
        prefix = b'non-import-and-fame-before-span!!'
        self.offset = len(prefix)
        self.exe.write_bytes(prefix + deploy.AFTER + b'non-import-and-fame-after-span')
        self.module.write_bytes(b'old-owned-ui')
        self.built.parent.mkdir()
        self.built.write_bytes(b'new-formal-ui')
        (self.root / 'DNFLog.dll').write_bytes(b'owned-logger')
        (self.root / 'DNFLua.dll').write_bytes(b'owned-bridge')
        self.owner = {
            'schema_version': 1, 'state': 'applied', 'exe': str(self.exe), 'offset': self.offset,
            'before_hex': deploy.BEFORE.hex(), 'after_hex': deploy.AFTER.hex(),
            'module_sha256': deploy.sha(self.module), 'logger_sha256': deploy.sha(self.root / 'DNFLog.dll'),
            'bridge_sha256': deploy.sha(self.root / 'DNFLua.dll'),
            'exe_after_sha256': deploy.sha(self.exe), 'client_started_by_ai': False,
        }
        self.write_owner()
        self.initial = {p: p.read_bytes() for p in (self.exe, self.module, self.receipt,
                                                   self.root / 'DNFLog.dll', self.root / 'DNFLua.dll')}
        def read_span(path=None, offset=None):
            path = self.exe if path is None else path
            offset = self.offset if offset is None else offset
            return path.read_bytes()[offset:offset + 12]
        def normalized():
            data = self.exe.read_bytes()
            import hashlib
            return hashlib.sha256(data[:self.offset] + deploy.BEFORE + data[self.offset + 12:]).hexdigest()
        patcher = mock.patch.multiple(deploy, ROOT=self.root, EXE=self.exe, MODULE=self.module,
                                      BUILT=self.built, RECEIPT=self.receipt, OFFSET=self.offset,
                                      LOGGER_RECEIPT=logger_receipt,
                                      logger_export=mock.Mock(return_value='dinput8.DirectInput8Create'),
                                      span=mock.Mock(side_effect=read_span),
                                      layout=mock.Mock(side_effect=read_span),
                                      canonical_sha=mock.Mock(side_effect=normalized),
                                      export=mock.Mock(), user_client_stopped=mock.Mock())
        patcher.start()
        self.addCleanup(patcher.stop)

    def write_owner(self):
        self.receipt.write_text(json.dumps(self.owner), encoding='utf-8')

    def run_cli(self, mode='update', expected=None):
        args = ['deploy.py', mode]
        if mode != 'check':
            args.extend(['--expect-exe-sha256', expected or deploy.sha(self.exe)])
        with mock.patch.object(sys, 'argv', args), contextlib.redirect_stdout(io.StringIO()):
            deploy.main()

    def assert_unchanged(self):
        for path, before in self.initial.items():
            self.assertEqual(path.read_bytes(), before, str(path))
        self.assertEqual(list(self.root.glob('.DNFUI-update-*')), [])

    def test_update_preserves_exe_chain_and_receipt_contract(self):
        self.run_cli()
        self.assertEqual(self.module.read_bytes(), self.built.read_bytes())
        expected = dict(self.owner, module_sha256=deploy.sha(self.built))
        self.assertEqual(json.loads(self.receipt.read_text()), expected)
        for path in (self.exe, self.root / 'DNFLog.dll', self.root / 'DNFLua.dll'):
            self.assertEqual(path.read_bytes(), self.initial[path])
        self.assertEqual(deploy.user_client_stopped.call_count, 2)
        self.assertEqual(deploy.export.call_args_list,
                         [mock.call(self.module, b'DNFLog.DirectInput8Create'),
                          mock.call(self.built, b'DNFLog.DirectInput8Create')])
        self.assertEqual(list(self.root.glob('.DNFUI-update-*')), [])

    def test_matching_build_is_noop(self):
        self.built.write_bytes(self.module.read_bytes())
        self.run_cli()
        self.assert_unchanged()

    def test_owned_running_client_rejected_before_any_write(self):
        deploy.user_client_stopped.side_effect = RuntimeError('Owned DFO.exe is running')
        with self.assertRaisesRegex(RuntimeError, 'running'):
            self.run_cli()
        self.assert_unchanged()

    def test_process_guard_rejects_owned_client_and_query_failure(self):
        for code in (7, 1):
            with self.subTest(returncode=code), mock.patch.object(deploy.subprocess, 'run') as observe:
                observe.return_value.returncode = code
                with self.assertRaisesRegex(RuntimeError, 'running or process query failed'):
                    process_guard()
                command = observe.call_args.args[0][-1]
                self.assertIn("$ErrorActionPreference='Stop'", command)
                self.assertIn(str(self.exe), command)
                self.assertIn("Name='DFO.exe'", command)
                self.assertNotIn('Stop-Process', command)
        self.assert_unchanged()

    def test_client_started_during_staging_rejected(self):
        deploy.user_client_stopped.side_effect = [None, RuntimeError('Owned DFO.exe is running')]
        with self.assertRaisesRegex(RuntimeError, 'running'):
            self.run_cli()
        self.assert_unchanged()

    def test_foreign_and_unapplied_receipts_rejected(self):
        for field, value in (('state', 'prepared'), ('schema_version', 2),
                             ('exe', str(self.root / 'other.exe')), ('offset', 40),
                             ('before_hex', 'foreign'), ('after_hex', 'foreign'),
                             ('module_sha256', 'foreign'), ('logger_sha256', 'foreign'),
                             ('bridge_sha256', 'foreign')):
            with self.subTest(field=field):
                prior = self.receipt.read_bytes()
                owner = dict(self.owner, **{field: value})
                self.receipt.write_text(json.dumps(owner), encoding='utf-8')
                with self.assertRaises(RuntimeError):
                    self.run_cli()
                self.assertEqual(self.module.read_bytes(), self.initial[self.module])
                self.assertEqual(self.exe.read_bytes(), self.initial[self.exe])
                self.assertEqual(json.loads(self.receipt.read_text()), owner)
                self.receipt.write_bytes(prior)

    def test_absent_receipt_rejected(self):
        self.receipt.unlink()
        with self.assertRaisesRegex(RuntimeError, 'owned'):
            self.run_cli()
        self.assertFalse(self.receipt.exists())
        self.assertEqual(self.module.read_bytes(), self.initial[self.module])

    def test_import_not_installed_rejected(self):
        data = self.exe.read_bytes()
        self.exe.write_bytes(data[:self.offset] + deploy.BEFORE + data[self.offset + 12:])
        with self.assertRaisesRegex(RuntimeError, 'applied owned'):
            self.run_cli()
        self.assertEqual(self.module.read_bytes(), self.initial[self.module])
        self.assertEqual(self.receipt.read_bytes(), self.initial[self.receipt])

    def test_current_sha_and_forward_contract_rejected(self):
        with self.assertRaisesRegex(RuntimeError, 'current'):
            self.run_cli(expected='foreign')
        self.assert_unchanged()
        for failure in ('DirectInput forward contract changed', 'Synthetic test DLL cannot be deployed'):
            deploy.export.side_effect = RuntimeError(failure)
            with self.assertRaisesRegex(RuntimeError, failure):
                self.run_cli()
            self.assert_unchanged()

    def test_check_apply_idempotence_and_revert_after_update(self):
        self.run_cli('check')
        self.assertEqual(deploy.user_client_stopped.call_count, 0)
        self.assert_unchanged()
        self.run_cli()
        self.run_cli('apply')
        self.run_cli('revert')
        self.assertFalse(self.module.exists())
        data = self.initial[self.exe]
        self.assertEqual(self.exe.read_bytes(), data[:self.offset] + deploy.BEFORE + data[self.offset + 12:])
        self.assertEqual(json.loads(self.receipt.read_text())['state'], 'reverted')
        self.assertEqual((self.root / 'DNFLog.dll').read_bytes(), self.initial[self.root / 'DNFLog.dll'])
        self.assertEqual((self.root / 'DNFLua.dll').read_bytes(), self.initial[self.root / 'DNFLua.dll'])


if __name__ == '__main__':
    unittest.main()
