import importlib.util
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from uuid import uuid4


path = Path(__file__).resolve().parents[2] / 'services/api/internal/provision/implementation_runner.py'
spec = importlib.util.spec_from_file_location('implementation_runner', path)
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class ImplementationRoundTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.path = Path(temporary.name)
        self.boot = self.path / 'boot-id'
        self.before, self.after = str(uuid4()), str(uuid4())
        self.boot.write_text(self.before)
        for change in (
            patch.object(runner, 'CHECKPOINT_ROOT', self.path / 'journal'),
            patch.object(runner, 'BOOT_ID', self.boot),
            patch.object(runner, 'round_serial', return_value='known-serial'),
        ):
            change.start()
            self.addCleanup(change.stop)
        self.plan = dict(target_id=str(uuid4()), run_id=str(uuid4()), dispatch_id=str(uuid4()),
                         stage='os', round=1, phase='apply', serial='known-serial',
                         steps=[dict(kind='kernel_release', step_id='approved-kernel', arguments=[], readback=[])])
        self.writes = 0

    def kernel(self, _step, apply):
        if apply:
            self.writes += 1
            return {'status': 'reboot_required', 'readback': 'kernel staged'}
        return {'status': 'aligned' if self.boot.read_text() == self.after else 'drift', 'readback': self.boot.read_text()}

    def test_replay_and_reboot_reconnect_require_new_boot_and_real_readback(self):
        with patch.object(runner, 'implementation_action', side_effect=self.kernel, create=True):
            self.assertTrue(runner.round_result(self.plan)['changed'])
            self.assertTrue(runner.round_result(self.plan)['changed'])
            self.assertEqual(self.writes, 1)
            request = self.plan | dict(phase='reboot', boot_id=self.before)
            with patch.object(runner.subprocess, 'run') as proc:
                proc.return_value.returncode = 3
                runner.round_result(request)
                runner.round_result(request)
                self.assertEqual(sum(c.args[0][0] == 'systemd-run' for c in proc.call_args_list), 1)
            verify = request | dict(phase='verify')
            self.assertEqual(runner.round_result(verify)['state'], 'waiting')
            self.boot.write_text(self.after)
            self.assertEqual(runner.round_result(verify)['state'], 'verified')
            with patch.object(runner, 'implementation_action', return_value={'status': 'drift'}):
                self.assertEqual(runner.round_result(verify)['state'], 'failed')

    def test_identity_and_artifact_bound_checkpoint(self):
        with self.assertRaisesRegex(RuntimeError, 'serial'):
            runner.round_result(self.plan | {'serial': 'wrong-server'})
        with patch.object(runner, 'implementation_action', side_effect=self.kernel, create=True):
            runner.round_result(self.plan)
            record = runner.round_result(self.plan | {'phase': 'recover'})
            self.assertEqual(record['boot_id'], self.before)
            self.assertTrue(record['changed'])
            with self.assertRaisesRegex(RuntimeError, 'different approved commands'):
                runner.round_result(self.plan | {'steps': []})

    def test_absent_journal_does_not_reissue_a_change(self):
        self.assertEqual(runner.round_result(self.plan | {'phase': 'recover'})['state'], 'failed')
        self.assertFalse(list(self.path.rglob('*.json')))


if __name__ == '__main__':
    unittest.main()
