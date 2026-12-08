import importlib.util
import json
import os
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

    def test_os_module_applies_without_requesting_another_reboot(self):
        def module(_step, apply):
            return {"status": "aligned" if apply else "drift", "readback": "mlx5_ib"}

        step = dict(kind="module", step_id="rdma-module", arguments=["mlx5_ib"], readback=[])
        with patch.object(runner, "implementation_action", side_effect=module, create=True):
            result = runner.round_result(self.plan | dict(round=3, steps=[step]))
        self.assertTrue(result["changed"])
        self.assertFalse(result["reboot_required"])
        self.assertEqual(result["steps"][0]["status"], "verified")

    def test_driver_install_requests_reboot_before_runtime_verification(self):
        def action(step, apply):
            if step["kind"] == "apt_packages":
                return {"status": "aligned", "reboot_required": True} if apply else {"status": "drift"}
            raise AssertionError("runtime probe ran before the driver reboot")

        steps = [
            dict(kind="apt_packages", step_id="driver-packages", arguments=[], readback=[]),
            dict(kind="gpu_inventory", step_id="gpu-readback", arguments=[], readback=[]),
        ]
        with patch.object(runner, "implementation_action", side_effect=action, create=True):
            result = runner.round_result(self.plan | dict(round=2, steps=steps))
        self.assertTrue(result["reboot_required"])
        self.assertEqual(result["steps"][1]["status"], "pending_reboot")

    def test_network_trial_arms_rollback_before_apply_and_restores_original(self):
        action = path.with_name("implementation_actions.py")
        def mock_netplan(args, timeout=None):
            self.assertEqual(args[0], "netplan")
        attempts = []
        context = {"json": json, "Path": Path, "os": os}
        exec(action.read_text(), context)
        context["atomic_config"] = lambda file, body, mode: file.write_text(body)
        context["execute_argv"] = lambda cmd, timeout: attempts.append(cmd)
        trial = self.path / "trial.json"
        original = self.path / "netplan.yaml"
        original.write_text("original")
        result = context["schedule_network_trial"](trial, "192.0.2.5", [(original, "candidate", [])])
        self.assertEqual(result["status"], "cutover_pending")
        self.assertEqual([cmd[-1] for cmd in attempts], ["prior", "next"])
        self.assertEqual(original.read_text(), "original")
        for call in reversed(attempts):
            with patch("sys.argv", ["trial", str(trial), call[-1]]), patch("subprocess.run", side_effect=lambda args, **kw: mock_netplan(args)):
                exec(call[-3], {})
            self.assertEqual(original.read_text(), "candidate" if call[-1] == "next" else "original")

    def test_network_trial_uses_new_ssh_address_to_confirm(self):
        self.plan.update(stage="network", steps=[dict(kind="host_network_batch", step_id="network", arguments=[], readback=[])])
        def action(_step, apply):
            if apply:
                return {"status": "cutover_pending", "candidate": "192.0.2.5", "readback": "timer armed"}
            return {"status": "aligned" if confirmed else "drift", "readback": "addresses"}
        confirmed = False
        with patch.object(runner, "implementation_action", side_effect=action, create=True):
            self.assertEqual(runner.round_result(self.plan)["state"], "cutover_pending")
            directory = runner.CHECKPOINT_ROOT / self.plan["run_id"] / self.plan["target_id"]
            marker = self.path / "confirmed"
            (directory / "network-1.network-trial.json").write_text(json.dumps({
                "confirmed": str(marker), "rolled_back": str(self.path / "rollback"), "unit": "trial",
            }))
            confirmed = True
            cutover = self.plan | dict(phase="cutover")
            with patch.dict(os.environ, {"SSH_CONNECTION": "192.0.2.1 1234 192.0.2.4 22"}):
                with self.assertRaisesRegex(RuntimeError, "new address"):
                    runner.round_result(cutover)
            with patch.dict(os.environ, {"SSH_CONNECTION": "192.0.2.1 1234 192.0.2.5 22"}), patch.object(runner.subprocess, "run"):
                self.assertEqual(runner.round_result(cutover)["state"], "verified")
            self.assertTrue(marker.exists())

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
