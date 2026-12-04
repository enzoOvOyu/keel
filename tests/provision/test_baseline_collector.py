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
    def test_data_volume_discovery_excludes_system_remote_and_unidentified_media(self):
        base = {"type": "disk", "name": "/dev/disk-fixture", "tran": "sata", "size": 8000000000,
                "rota": False, "uuid": "aaaa-bbbb", "fstype": "xfs", "mountpoints": [None]}
        disks = [base, dict(base, mountpoints=["/"]), dict(base, children=[{"mountpoints": ["/boot"]}]),
                 dict(base, rm=True), dict(base, ro=True), dict(base, tran="iscsi"), dict(base, tran="nvme")]
        with patch.object(collector, "command", return_value=json.dumps({"blockdevices": disks})), patch.object(collector, "read", return_value="tcp"):
            self.assertEqual(collector.discovered_data_volumes(), [
                {"source": "UUID=aaaa-bbbb", "capacity_bytes": 8000000000, "media": "ssd", "filesystem": "xfs", "mount_point": ""}
            ])
        with patch.object(collector, "command", return_value=json.dumps({"blockdevices": [base, dict(base, rota=None)]})):
            self.assertIsNone(collector.discovered_data_volumes())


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

    def test_first_pxe_rail_persists_permanent_mac_and_survives_rename(self):
        import yaml
        mac = "02:80:00:00:00:10"
        net = {"version": 2, "ethernets": {"pxe": {"match": {"name": "eno*"}, "dhcp4": True}}}
        addr = {"local": "192.0.2.8", "prefixlen": 31}
        item = {"name": "rail0", "value": json.dumps({"members": [{"port_id": "p-1", "mac": mac}],
                "policy": {"addresses": [{"cidr": "192.0.2.8/31"}]}, "planned_bond": False, "expected_members": 1})}
        def probe(argv):
            if argv == ["netplan", "get"]:
                return json.dumps({"network": net}), ""
            return json.dumps([{"addr_info": [addr]}]), ""
        with patch.object(collector, "physical_interface", side_effect=["enp7s0", "renamed0"]), patch.object(collector, "probe", side_effect=probe), patch.object(collector, "network_configuration", return_value={}):
            first = []
            self.assertEqual(collector.align_network(item, False, first)["status"], "drift")
            written = yaml.safe_load(first[0][1])["network"]["ethernets"]
            self.assertEqual(len(written), 1)
            entry = next(iter(written.values()))
            self.assertEqual(entry, {"match": {"macaddress": mac}, "addresses": ["192.0.2.8/31"]})
            net["ethernets"].update(written)
            second = []
            self.assertEqual(collector.align_network(item, False, second)["status"], "aligned")
            self.assertEqual(second[0][1], first[0][1])
        self.assertEqual(net["ethernets"]["pxe"], {"match": {"name": "eno*"}, "dhcp4": True})
        # 使用真正的 netplan 生成临时根目录配置，不改变本机网络。
        import shutil
        if shutil.which("netplan"):
            with tempfile.TemporaryDirectory() as folder:
                file = Path(folder) / "etc/netplan/99-keel-rail.yaml"
                file.parent.mkdir(parents=True)
                file.write_text(first[0][1])
                file.chmod(0o600)
                subprocess.run(["netplan", "generate", "--root-dir", folder], check=True, capture_output=True)

    def test_netplan_unrelated_interfaces_and_shared_match(self):
        mac = "02:80:00:00:00:10"
        def resolve(mapping):
            return collector.netplan_physical_definition({"ethernets": mapping}, "enp5s0", mac)
        for broad in [{"name": "enp*"}, {}]:
            with self.subTest(broad=broad), self.assertRaisesRegex(ValueError, "多张网卡"):
                resolve({"default": {"match": broad}, "exact": {"match": {"macaddress": mac}}})
        with self.assertRaisesRegex(ValueError, "多个 Netplan"):
            resolve({"enp5s0": {}, "exact": {"match": {"macaddress": mac}}})
        with self.assertRaisesRegex(ValueError, "已被占用"):
            resolve({"kp-028000000010": {"match": {"macaddress": "02:80:00:00:00:99"}}})
        self.assertEqual(resolve({"exact": {"match": {"name": "enp5s0"}}}), ("exact", {}))

    def test_rail_ip_requires_live_address_gateway_and_source_rule(self):
        binding = {"cidr":"192.0.2.51/24","route_table":151,"rule_priority":101,"gateway":"192.0.2.1"}
        policy = {"addresses":[binding]}
        item = {"kind":"host_network","name":"rail","value":json.dumps({"policy":policy,
                "members":[{"port_id":"p1","mac":"02:00:00:00:00:01"}],"expected_members":1,"planned_bond":False,
                "route_probes":[{"source":"192.0.2.51","destination":"198.51.100.40"}]})}
        network = {"version":2,"ethernets":{"eth1":{}}}
        runtime = {"addr_info":[{"local":"192.0.2.51","prefixlen":24}]}
        rules = [{"table":151,"priority":101,"src":"192.0.2.51"}]
        routes = [{"dst":"default","dev":"eth1","gateway":"192.0.2.1"}, {"dst":"192.0.2.0/24","dev":"eth1"}]
        selected = {"dev": "eth1", "table": "151"}
        remote = {"dev": "eth1", "table": "151", "gateway": "192.0.2.1"}
        def probe(args):
            if args == ["netplan","get"]: return json.dumps({"network":network}),""
            if "address" in args:return json.dumps([runtime]),""
            if "fibmatch" in args:return json.dumps([remote if "198.51.100.40" in args else selected]),""
            if "route" in args:return json.dumps(routes),""
            return json.dumps(rules),""
        import yaml
        with patch.object(collector,"physical_interface",return_value="eth1"), patch.object(collector,"probe",side_effect=probe), patch.object(collector,"network_configuration",return_value={}):
            preview=collector.align_network(item,False)
            self.assertEqual(preview["status"],"drift")
            network.update(yaml.safe_load(preview["command"].split("\n",1)[1].rsplit("\nnetplan",1)[0])["network"])
            self.assertEqual(collector.align_network(item,False)["status"],"aligned")
            remote["dev"] = "mgmt"
            drift = collector.align_network(item, False)
            self.assertEqual(drift["status"], "drift")
            evidence = json.loads(drift["after"])["source_routes"]
            self.assertEqual([(row["destination"], row["matches"]) for row in evidence],
                             [("192.0.2.1", True), ("198.51.100.40", False)])
            remote["dev"] = "eth1"
            remote["gateway"] = "192.0.2.2"
            self.assertEqual(collector.align_network(item,False)["status"],"drift")
            remote["gateway"] = "192.0.2.1"
            selected["table"] = "254"
            self.assertEqual(collector.align_network(item,False)["status"],"drift")
            selected["table"] = "151"
            direct = routes.pop()
            self.assertEqual(collector.align_network(item,False)["status"],"drift")
            routes.append(direct)
            rules.clear()
            self.assertEqual(collector.align_network(item,False)["status"],"drift")

    def test_connected_compute_source_cannot_fall_through_to_management(self):
        item = {"name": "rail", "value": json.dumps({
            "members": [{"port_id": "p1", "mac": "02:00:00:00:00:01"}],
            "expected_members": 1, "planned_bond": False, "roce_compute": True,
            "policy": {"addresses": [{"cidr": "192.0.2.51/24", "route_table": 1101, "rule_priority": 1101}]},
        })}
        network = {"version": 2, "ethernets": {"eth1": {}}}
        routes = [{"dst": "192.0.2.0/24", "dev": "eth1", "table": "1101"}]

        def probe(args):
            if args == ["netplan", "get"]:
                return json.dumps({"network": network}), ""
            if "address" in args:
                return json.dumps([{"addr_info": [{"local": "192.0.2.51", "prefixlen": 24}]}]), ""
            if "rule" in args:
                return json.dumps([{"table": 1101, "priority": 1101, "src": "192.0.2.51"}]), ""
            if "fibmatch" in args:
                return json.dumps(routes[:1]), ""
            return json.dumps(routes), ""

        import yaml
        with patch.object(collector, "physical_interface", return_value="eth1"), patch.object(collector, "probe", side_effect=probe):
            artifact = []
            collector.align_network(item, False, artifacts=artifact)
            network.update(yaml.safe_load(artifact[0][1])["network"])
            self.assertIn({"to": "0.0.0.0/0", "table": 1101, "type": "unreachable"}, network["ethernets"]["eth1"]["routes"])
            self.assertEqual(collector.align_network(item, False)["status"], "drift")
            routes.append({"dst": "default", "type": "unreachable", "table": "1101"})
            self.assertEqual(collector.align_network(item, False)["status"], "aligned")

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

    @unittest.skipUnless(os.getenv("KEEL_B300_EVIDENCE"), "optional B300 field package")
    def test_field_rail_addresses_and_policy_compile_with_netplan(self):
        import ipaddress
        import shutil
        import yaml
        if not shutil.which("netplan"):
            self.skipTest("netplan is unavailable")
        with tarfile.open(os.environ["KEEL_B300_EVIDENCE"]) as archive:
            def load(name):
                member=next(m for m in archive.getmembers() if m.name.endswith("/network/"+name))
                return json.load(archive.extractfile(member))
            routes=load("ipv4_routes.out")
            # The archive records routes, but does not include ip rule. Exercise the
            # Keel-generated /32 policy with the actual source IP, port and gateway.
            devices={d["ifname"]:d for d in load("addresses.out")}
        with tempfile.TemporaryDirectory() as folder:
            config=Path(folder)/"etc/netplan/90-rails.yaml"
            config.parent.mkdir(parents=True)
            generated={}
            for route in routes:
                name=route.get("dev","")
                if route.get("dst")!="default" or not name.startswith("eth_p"):
                    continue
                table=int(route["table"])
                device=devices[name]
                address=next(a for a in device["addr_info"] if a["family"]=="inet")
                cidr=f"{address['local']}/{address['prefixlen']}"
                binding={"cidr":cidr,"source_cidr":f"{address['local']}/32","route_table":table,
                         "gateway":route["gateway"],"rule_priority":10000+table}
                self.assertIn(ipaddress.ip_interface(cidr).ip,ipaddress.ip_network(binding["source_cidr"]))
                item={"name":name,"value":json.dumps({"policy":{"addresses":[binding]},"expected_members":1,
                      "planned_bond":False,"members":[{"port_id":name,"mac":device["address"]}]})}
                net={"network":{"version":2,"ethernets":{name:{}}}}
                def probe(args):
                    if args==["netplan","get"]:return json.dumps(net),""
                    if "address" in args:return json.dumps([device]),""
                    if "fibmatch" in args:return json.dumps([{"dev": name, "table": table}]),""
                    if "route" in args:return json.dumps([r for r in routes if str(r.get("table"))==str(table)]),""
                    return json.dumps([{"table":table,"src":address["local"],"priority":binding["rule_priority"]}]),""
                with patch.object(collector,"probe",side_effect=probe),patch.object(collector,"physical_interface",return_value=name),patch.object(collector,"network_configuration",return_value={}):
                    preview=collector.align_network(item,False)
                    net=yaml.safe_load(preview["command"].split("\n",1)[1].rsplit("\nnetplan",1)[0])
                    self.assertEqual(collector.align_network(item,False)["status"],"aligned")
                    generated.update(net["network"]["ethernets"])
            self.assertEqual(len(generated),16)
            config.write_text(yaml.safe_dump({"network":{"version":2,"ethernets":generated}}))
            config.chmod(0o600)
            subprocess.run(["netplan","generate","--root-dir",folder],capture_output=True,check=True)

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
            self.assertEqual(path.name, "3")
            values[path.parts[-3]]=value
        with patch.object(collector,"physical_interface",return_value="ens7"), patch.object(collector,"probe",side_effect=probe), patch.object(collector,"read",side_effect=lambda p:values[p.parts[-3]]), patch.object(Path,"write_text",write):
            self.assertEqual(collector.align_roce(desired,False)["status"],"drift")
            self.assertEqual(values["pfc"],"off")
            result = collector.align_roce(desired, True)
            self.assertEqual(result["status"], "aligned")
            self.assertEqual(json.loads(result["after"])["pfc"], "on")
            self.assertEqual(values,{"pfc":"on","roce_np":"1","roce_rp":"1"})

    def test_host_qos_changes_only_declared_pfc_levels_and_independent_ecn_level(self):
        item = {"kind": "host_roce", "name": "port", "value": json.dumps({
            "mac": "02:00:00:00:00:01", "priorities": [2, 4, 6], "ecn": True, "ecn_priority": 0,
        })}
        pfc = {2: "off", 3: "on", 4: "on", 6: "off", 7: "off"}
        ecn = {"roce_np": "0", "roce_rp": "1"}
        commands = []
        writes = []

        def probe(args):
            if args == ["dcb", "pfc", "show", "dev", "eth1", "prio-pfc"]:
                return "prio-pfc " + " ".join(f"{p}:{v}" for p, v in pfc.items()), ""
            self.assertEqual(args, ["dcb", "pfc", "set", "dev", "eth1", "prio-pfc", "2:on", "6:on"])
            commands.append(args)
            pfc.update({2: "on", 6: "on"})
            return "", ""

        def read(path):
            self.assertEqual(path.name, "0")
            return ecn[path.parts[-3]]

        def write(path, value):
            self.assertEqual(path.name, "0")
            writes.append((path.parts[-3], value))
            ecn[path.parts[-3]] = value

        with patch.object(collector, "physical_interface", return_value="eth1"), \
                patch.object(collector, "probe", side_effect=probe), patch.object(collector, "read", side_effect=read), \
                patch.object(Path, "write_text", write):
            preview = collector.align_roce(item, False)
            self.assertEqual(preview["status"], "drift")
            self.assertEqual(json.loads(preview["before"])["pfc"], {"2": "off", "4": "on", "6": "off"})
            self.assertEqual((commands, writes), ([], []))
            result = collector.align_roce(item, True)
            self.assertEqual(result["status"], "aligned")
            self.assertEqual(json.loads(result["after"])["pfc"], {"2": "on", "4": "on", "6": "on"})
            self.assertEqual(pfc, {2: "on", 3: "on", 4: "on", 6: "on", 7: "off"})
            self.assertEqual(collector.align_roce(item, True)["command"], "")
            self.assertEqual(len(commands), 1)
            self.assertEqual(writes, [("roce_np", "1")])

    def test_host_qos_ecn_can_be_disabled_without_a_pfc_policy(self):
        item = {"kind": "host_roce", "name": "port", "value": json.dumps({
            "mac": "02:00:00:00:00:01", "ecn": False, "ecn_priority": 4,
        })}
        values = {"roce_np": "1", "roce_rp": "0"}

        def write(path, value):
            self.assertEqual(path.name, "4")
            values[path.parts[-3]] = value

        with patch.object(collector, "physical_interface", return_value="eth1"), \
                patch.object(collector, "probe") as probe, patch.object(Path, "write_text", write), \
                patch.object(collector, "read", side_effect=lambda p: values[p.parts[-3]]):
            result = collector.align_roce(item, True)
            self.assertEqual(result["status"], "aligned")
            self.assertEqual(json.loads(result["after"]), {"roce_np": "0", "roce_rp": "0"})
            probe.assert_not_called()

    def test_host_qos_reports_ecn_without_an_explicit_priority(self):
        with patch.object(collector, "physical_interface", return_value="eth1"), \
                patch.object(collector, "probe") as probe, patch.object(collector, "read") as read, \
                patch.object(Path, "write_text") as write:
            for pfc in ({"priorities": [3, 5]}, {"priorities": [3, 5], "priority": 3}, {}):
                item = {"kind": "host_roce", "name": "port", "value": json.dumps({
                    "mac": "02:00:00:00:00:01", "ecn": False, **pfc,
                })}
                with self.subTest(pfc=pfc):
                    self.assertEqual(collector.align_roce(item, False)["status"], "unavailable")
                    result = collector.align_roce(item, True)
                    self.assertEqual(result["status"], "failed")
                    self.assertIn("ECN", result["detail"])
            probe.assert_not_called()
            read.assert_not_called()
            write.assert_not_called()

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
