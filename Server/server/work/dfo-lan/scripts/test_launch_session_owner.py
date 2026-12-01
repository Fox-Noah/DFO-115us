"""The startup helper must hand ownership to its persistent caller."""
import pathlib
import tempfile
import unittest
from unittest import mock

import launch_local as launch


class LaunchSessionOwnerTests(unittest.TestCase):
    def test_native_session_belongs_to_caller_not_temporary_helper(self):
        with tempfile.TemporaryDirectory() as directory:
            module = pathlib.Path(directory)
            out = module / 'runtime' / launch.SESSION_TAG
            out.mkdir(parents=True)

            def start(argv, **kwargs):
                self.assertEqual(argv[-2:], ['--owner-pid', '1234'])
                (out / 'run.json').write_text('{}', encoding='utf-8')
                return mock.Mock()

            expected = (out, {'server_pid': 999})
            with mock.patch.object(launch, 'MODULE', module), \
                 mock.patch.object(launch, '_existing_server', side_effect=[None, expected]), \
                 mock.patch.object(launch, '_clear_dead_lease'), \
                 mock.patch.object(launch.os, 'getppid', return_value=1234), \
                 mock.patch.object(launch.subprocess, 'Popen', side_effect=start):
                self.assertEqual(launch._start_server(), expected)


if __name__ == '__main__':
    unittest.main()
