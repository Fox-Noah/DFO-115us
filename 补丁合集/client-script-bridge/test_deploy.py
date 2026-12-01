"""Small-file deployment transactions; no client or full client copies."""
import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

SPEC = importlib.util.spec_from_file_location('lua_deploy', Path(__file__).with_name('deploy_bridge.py'))
deploy = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(deploy)


class Deployment(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        root = Path(self.temp.name)
        self.root = root
        source = root/'component'
        source.mkdir()
        (source/'dist').mkdir()
        (root/'lua115').mkdir()
        for name, data in [('DFO.exe', b'original exe'), ('DNFUI.dll', b'ui'),
                           ('DNFLog.dll', b'logger'), ('DNFLua.dll', b'legacy'),
                           ('lua115/init.lua', b'custom user script'),
                           ('component/dist/DNFLua.dll', b'candidate')]:
            (root/name).write_bytes(data)
        dependencies = [root/'ui-receipt.json', root/'logger-receipt.json']
        for p, module in zip(dependencies, [root/'DNFUI.dll', root/'DNFLog.dll']):
            deploy.save(p, dict(module_sha256=deploy.sha(module), bridge_sha256=deploy.sha(root/'DNFLua.dll')))
        values = dict(SOURCE=source, ROOT=root, EXE=root/'DFO.exe', MODULE=root/'DNFLua.dll',
                      BUILT=source/'dist/DNFLua.dll', RECEIPT=source/'deployment.json', DEPENDENCIES=dependencies)
        self.patcher = patch.multiple(deploy, **values)
        self.patcher.start()
        self.addCleanup(self.patcher.stop)
        for name, value in [('exports', lambda *a, **k: None), ('logger_export', lambda *a: None),
                            ('directinput_layout', lambda *a: (16, b'DNFUI.dll\0\0\0')),
                            ('stopped', lambda: None)]:
            p = patch.object(deploy, name, value)
            p.start()
            self.addCleanup(p.stop)

    def update(self):
        with patch('sys.argv', ['deploy', 'update', '--expect-module-sha256', deploy.sha(deploy.BUILT)]), contextlib.redirect_stdout(io.StringIO()):
            deploy.main()

    def test_preserve_chain_script_and_exact_recovery(self):
        self.update()
        self.assertEqual(deploy.MODULE.read_bytes(), b'candidate')
        self.assertEqual((deploy.SOURCE/'deploy-state/previous-DNFLua.dll').read_bytes(), b'legacy')
        for name, data in [('DFO.exe', b'original exe'), ('DNFUI.dll', b'ui'), ('DNFLog.dll', b'logger'), ('lua115/init.lua', b'custom user script')]:
            self.assertEqual((self.root/name).read_bytes(), data)
        for p in deploy.DEPENDENCIES:
            self.assertEqual(json.loads(p.read_text())['bridge_sha256'], deploy.sha(deploy.MODULE))
        self.assertEqual(json.loads(deploy.RECEIPT.read_text())['state'], 'installed')
        self.update()  # idempotent, preserves original recovery

    def test_foreign_module_rejected_before_write(self):
        deploy.MODULE.write_bytes(b'foreign')
        with self.assertRaises(RuntimeError):
            self.update()
        self.assertEqual(deploy.MODULE.read_bytes(), b'foreign')
        self.assertFalse(deploy.RECEIPT.exists())

    def test_chain_drift_after_staging_rejected(self):
        calls = 0
        def changed():
            nonlocal calls
            calls += 1
            if calls == 2:
                (self.root/'DNFUI.dll').write_bytes(b'parallel update')
        with patch.object(deploy, 'stopped', changed), self.assertRaises(RuntimeError):
            self.update()
        self.assertEqual(deploy.MODULE.read_bytes(), b'legacy')
        self.assertFalse(deploy.RECEIPT.exists())

    def test_occupied_stage_preserved(self):
        slot = self.root/'.DNFLua-update.dll'
        slot.write_bytes(b'unrelated')
        with self.assertRaises(RuntimeError):
            self.update()
        self.assertEqual(slot.read_bytes(), b'unrelated')
        self.assertEqual(deploy.MODULE.read_bytes(), b'legacy')


if __name__ == '__main__':
    unittest.main()
