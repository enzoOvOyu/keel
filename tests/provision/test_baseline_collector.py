import csv
import io
import json
import os
import tarfile
import tempfile
import importlib.util
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

path = Path(__file__).resolve().parents[2] / "services/api/internal/provision/baseline_collector.py"
spec = importlib.util.spec_from_file_location("baseline_collector", path)
collector = importlib.util.module_from_spec(spec)
spec.loader.exec_module(collector)


class BaselineCollectorTest(unittest.TestCase):
    def test_roce_version_requires_usable_gid_and_default_readback(self):
        item = {"kind": "host_roce_version", "name": "port", "value": json.dumps({"mac": "00:00:00:00:00:01", "version": 2})}
        with tempfile.TemporaryDirectory() as folder, patch.object(collector, "physical_interface", return_value="eth5"):
            root = Path(folder)
            port = root / "rdma/mlx5_0/ports/1"
            mode = root / "cm/mlx5_0/ports/1/default_roce_mode"
            mode.parent.mkdir(parents=True)
            mode.write_text("RoCE v1")
            for name, value in {"link_layer": "Ethernet", "gid_attrs/types/3": "RoCE v2", "gid_attrs/ndevs/3": "eth5", "gids/3": "::ffff:10.1.0.1"}.items():
                path = port / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(value)
            def check(apply):
                return collector.align_roce_version(item, apply, root / "rdma", root / "cm")
            self.assertEqual(check(False)["status"], "drift")
            def set_mode(args):
                self.assertEqual(args, ["cma_roce_mode", "-d", "mlx5_0", "-p", "1", "-m", "2"])
                mode.write_text("RoCE v2")
                return "", ""
            with patch.object(collector, "probe", side_effect=set_mode):
                self.assertEqual(check(True)["status"], "aligned")
            (port / "gid_attrs/types/3").write_text("IB/RoCE v1")
            self.assertEqual(check(False)["status"], "unavailable")

    def test_gpu_empty_requires_successful_probe(self):
        with patch.object(collector.subprocess, "check_output", side_effect=FileNotFoundError):
            self.assertEqual(collector.gpu_inventory({}, {})[2], "not_collected")
        with patch.object(collector.subprocess, "check_output", side_effect=subprocess.CalledProcessError(9, "nvidia-smi")):
            self.assertEqual(collector.gpu_inventory({}, {})[2], "not_collected")
        with patch.object(collector.subprocess, "check_output", return_value=""):
            self.assertEqual(collector.gpu_inventory({}, {})[2], "empty")

    def test_gpu_source_keeps_model_and_observed_slot(self):
        line = "GPU-11111111-2222-3333-4444-555555555555, 00000000:03:00.0, NVIDIA H100, 555.1"
        with patch.object(collector.subprocess, "check_output", return_value=line):
            gpus, drivers, state = collector.gpu_inventory({}, {"0000:03:00": "PCIe4"})
        self.assertEqual(state, "observed")
        self.assertEqual(drivers, {"555.1"})
        self.assertEqual(gpus[0]["name"], "NVIDIA H100")
        self.assertEqual(gpus[0]["pci_bdf"], "0000:03:00.0")
        self.assertEqual(gpus[0]["slot"], "PCIe4")

    @unittest.skipUnless(os.getenv("KEEL_B300_EVIDENCE"), "optional B300 field package")
    def test_b300_field_replay(self):
        with tarfile.open(os.environ["KEEL_B300_EVIDENCE"]) as archive:
            files = {m.name.rsplit("/", 1)[-1]: m for m in archive if m.isfile()}
            def load(name):
                return archive.extractfile(files[name]).read().decode()
            manifest = json.loads(load("manifest.json"))
            checks = {v["id"]: v["status"] for v in manifest["checks"]}
            self.assertEqual(checks["dcgm_discovery"], "failed")
            cli = io.StringIO()
            for raw in csv.DictReader(io.StringIO(load("gpu_identity.out")), skipinitialspace=True):
                csv.writer(cli).writerow([raw[k] for k in ("uuid","pci.bus_id","name","driver_version")])
            with patch.object(collector.subprocess,"check_output",return_value=cli.getvalue()):
                gpus, drivers, state = collector.gpu_inventory({}, {})
            self.assertEqual((len(gpus), drivers, state), (8, {"595.112.07"}, "observed"))
            ports = [json.loads(load(name)) for name in files if name.startswith("eth_p") and name.endswith("_sysfs.out")]
            self.assertEqual(len(ports), 16)
            self.assertTrue(all(p["speed"]["value"]=="400000" and p["operstate"]["value"]=="up" for p in ports))
            bond = json.loads(load("bond0_sysfs.out"))
            self.assertEqual(bond["bonding/slaves"]["value"],"eth0 eth1")
            self.assertEqual(bond["bonding/mode"]["value"].split()[0],"active-backup")
            self.assertIn("bond0.3310_sysfs.out", files)

    def test_host_qos_respects_planned_port_priority_and_rechecks(self):
        desired = {"kind":"host_roce","name":"port-1","value":json.dumps({"priority":3,"mac":"02:00:00:00:00:01","ecn":True})}
        values = {"pfc":"off","roce_np":"0","roce_rp":"1"}
        def probe(args):
            if "show" in args:
                return "prio-pfc 0:off 3:"+values["pfc"]+" 7:on",""
            self.assertEqual(args,["dcb","pfc","set","dev","ens7","prio-pfc","3:on"])
            values["pfc"]="on"
            return "",""
        def write(path, value):
            values[path.parts[-3]]=value
        with patch.object(collector,"physical_interface",return_value="ens7"), patch.object(collector,"probe",side_effect=probe), patch.object(collector,"read",side_effect=lambda p:values[p.parts[-3]]), patch.object(Path,"write_text",write):
            self.assertEqual(collector.align_roce(desired,False)["status"],"drift")
            self.assertEqual(values["pfc"],"off")
            self.assertEqual(collector.align_roce(desired,True)["status"],"aligned")
            self.assertEqual(values,{"pfc":"on","roce_np":"1","roce_rp":"1"})

    def test_dimm_capacity_and_placeholders(self):
        with patch.object(collector, "dmi_entries", return_value=[
            {"Size": "32 GB", "Manufacturer": "Fixture", "Serial Number": "00000000", "Part Number": "X3", "Locator": "DIMM A1"},
            {"Size": "No Module Installed", "Locator": "DIMM B1"},
        ]):
            dimms = list(collector.dimm_inventory())
        self.assertEqual(len(dimms), 1)
        self.assertEqual(dimms[0]["capacity_bytes"], 32 * 1024**3)
        self.assertEqual(dimms[0]["slot"], "DIMM A1")
        self.assertNotIn("serial", dimms[0])


if __name__ == "__main__":
    unittest.main()

class TrafficMarkingTest(unittest.TestCase):
    def test_dscp_mapping_preview_apply_and_readback(self):
        table = {"24": 1, "32": 4}
        def run(args):
            if "show" in args:
                return "dscp-prio " + " ".join(f"{k}:{v}" for k, v in table.items()), ""
            if "replace" in args:
                key, priority = args[-1].split(":")
                table[key] = int(priority)
                return "", ""
            self.fail(args)
        item = {"kind": "host_roce", "name": "planned-port", "value": json.dumps({
            "mac": "02:00:00:00:00:01", "traffic_mark": {"field": "dscp", "value": 24, "priority": 3}
        })}
        with patch.object(collector, "physical_interface", return_value="eth1"), patch.object(collector, "probe", side_effect=run):
            self.assertEqual(collector.align_roce(item, False)["status"], "drift")
            self.assertEqual(table["24"], 1)
            self.assertEqual(collector.align_roce(item, True)["status"], "aligned")
            self.assertEqual(table, {"24": 3, "32": 4})
