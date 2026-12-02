from pathlib import Path
from runpy import run_path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

probe = run_path(str(Path(__file__).resolve().parents[2] / "services/api/internal/provision/pxe_nics.py"))


class FirstBootNICInventory(unittest.TestCase):
    def test_ubuntu_networkd_neighbor_keeps_port_description(self):
        fmt = "{:<11} {:<19} {:<18} {:<12} {:<12} {}"
        listing = "\n".join([fmt.format("LINK","CHASSIS-ID","SYSTEM-NAME","CAPS","PORT-ID","PORT-DESCRIPTION"),
            fmt.format("enp74s0","02:11:22:33:44:55","leaf-a","..b........","swp7","front rack port 7"),
            "", "1 neighbors listed."])
        fn = probe["nic_neighbors"]
        with patch.dict(fn.__globals__, {"nic_command": lambda args: listing if "networkctl" in args else ""}):
            self.assertEqual(fn(), {"enp74s0": [{"system":"leaf-a","port":"swp7","description":"front rack port 7"}]})

    def test_down_and_bonded_ports_keep_physical_identities(self):
        with TemporaryDirectory() as root:
            sys = Path(root)
            for name, bdf, current, assigned in [
                ("eno1","0000:10:00.0","02:00:01:00:00:01","0"),
                ("ens9f0","0000:4a:00.0","02:00:01:00:00:01","3"),
            ]:
                path = sys/"class/net"/name
                path.mkdir(parents=True)
                dev = sys/"devices"/bdf
                dev.mkdir(parents=True)
                (path/"device").symlink_to(dev)
                for f, value in {"type":"1","address":current,"addr_assign_type":assigned,"operstate":"down"}.items():
                    (path/f).write_text(value)
            hca=sys/"class/infiniband/mlx5_4/ports/1/gid_attrs/ndevs"
            hca.mkdir(parents=True)
            (hca/"0").write_text("ens9f0")
            virtual=sys/"class/net/bond0"
            virtual.mkdir()
            (virtual/"type").write_text("1")
            links=[{"ifname":"ens9f0","permaddr":"02:00:02:00:00:02"}]
            lldp={"lldp":{"interface":[{"ens9f0":{"chassis":{"leaf":{"name":"Leaf-A"}},"port":{"id":{"value":"swp17"}}}}]}}
            ports=probe["physical_nic_inventory"](sys,links,probe["lldp_ports"](lldp))
            self.assertEqual([p["name"] for p in ports],["eno1","ens9f0"])
            self.assertEqual(ports[1]["rdma_device"],"mlx5_4")
            self.assertEqual(ports[1]["pci_bdf"],"0000:4a:00.0")
            self.assertEqual(ports[1]["permanent_mac"],"02:00:02:00:00:02")
            self.assertNotEqual(ports[1]["mac_address"],ports[1]["permanent_mac"])
            self.assertEqual(ports[1]["neighbors"],[{"system":"Leaf-A","port":"swp17"}])
