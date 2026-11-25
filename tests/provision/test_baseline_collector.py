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
