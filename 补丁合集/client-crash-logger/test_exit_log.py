"""Technical fixture checks; does not launch or load the game."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

path = Path(__file__).resolve().parents[2] / 'Server/server/work/dfo_probe_tools/client_crash_log.py'
spec = importlib.util.spec_from_file_location('client_crash_log', path)
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ExitLogTest(unittest.TestCase):
    def test_repeated_sessions_append_same_log_and_keep_unknown_separate(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            for i, code in enumerate(['0xC0000005', '0x00000000', None]):
                session = root / f'session-{i}'
                session.mkdir()
                trace = '123 ROOT_PID 456\n'
                if code:
                    trace += f'124 SUMMARY exit={code} normal_run=1\n'
                (session / 'client.log').write_text(trace, encoding='utf-8')
                module.record_client_exit(root, session, 0)
            rows = [json.loads(row) for row in (root / '日志/客户端闪退.jsonl').read_text(encoding='utf-8').splitlines()]
            self.assertEqual(len(rows), 3)
            self.assertEqual(rows[0]['exit_code'], '0xc0000005')
            self.assertTrue(rows[0]['abnormal_exit'])
            self.assertFalse(rows[1]['abnormal_exit'])
            self.assertEqual(rows[2]['kind'], 'observer_exit')
            self.assertNotIn('exit_code', rows[2])
            self.assertTrue(all(row['pid'] == 456 for row in rows))


if __name__ == '__main__':
    unittest.main()
