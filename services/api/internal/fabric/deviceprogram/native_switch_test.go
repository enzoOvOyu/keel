package deviceprogram

import (
	"os/exec"
	"testing"
)

func TestNativeCommandsReadDeviceFacts(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python is required to run the device program fixture")
	}
	const fixture = `
import contextlib,io,json,os,subprocess,types

def call(argv, **kwargs):
    assert argv[:-1] == ["ssh","-T","switch"]
    output = replies[argv[-1]]
    return types.SimpleNamespace(returncode=0, stdout=output)

subprocess.run = call
os.environ["KEEL_CLI_SSH"] = json.dumps(["ssh","-T","switch"])
for adapter, train, replies, port in [
    ("cisco-nxos-10.4.v1", "10.4", {
        "show version | json": '{"nxos_ver_str":"10.4(3)F","proc_board_id":"LAB-1","host_name":"lab"}',
        "show interface mgmt0": "Hardware: Ethernet, address: 0011.2233.4455\nInternet Address is 192.0.2.2/24",
        "show interface Ethernet1/1": "Ethernet1/1 is down\n  admin state is up",
    }, "Ethernet1/1"),
    ("nvidia-mlnxos-3.12.v1", "3.12", {
        "show version": "Product name: MLNX-OS\nProduct release: 3.12.5000\nSystem serial num: LAB-1",
        "show interfaces ib status": "IB1/1  infiniband-default ndr 200.0 Gbps Active LinkUp",
        "show hosts": "Hostname: lab",
        "show interfaces mgmt0": "HW address: 00:11:22:33:44:55\nIP address: 192.0.2.2\nNetmask: 255.255.255.0\nBonding master: vrf_vrf-default",
        "show interfaces ib 1/1": "Logical port state: Down\nAdmin state: up",
    }, "IB1/1"),
]:
    data = dict(asset_id="fixture", adapter=adapter, nos_version_prefix=train, expected_serial="LAB-1",
                expected_management_mac="00:11:22:33:44:55", port_names={"stable": port}, expected_configuration={
        "baseline": {"hostname":"lab"},
        "addressing": [{"purpose":"management","interface_name":"mgmt0","addresses":["192.0.2.2/24"],"vrf":"management"}],
        "ports": [{"port_id":"stable","admin_state":"up"}],
    })
    if adapter.startswith("nvidia-"):
        data["ib_port_expectations"] = {"stable":{"line_rate_bps":400000000000,"rail":"3"}}
    os.environ["KEEL_TARGET_INPUT"] = json.dumps(data)
    with contextlib.redirect_stdout(io.StringIO()) as output:
        exec(os.environ["KEEL_FIXTURE_PROGRAM"], {})
    captured = json.loads(output.getvalue().removeprefix("KEEL_RESULT_JSON="))["data"]
    assert captured["serial_number"] == "LAB-1", captured
    assert captured["management_mac"] == "00:11:22:33:44:55", captured
    address = captured["configuration"]["addressing"][0]
    assert address["addresses"] == ["192.0.2.2/24"], captured
    assert address.get("vrf") == ("vrf-default" if adapter.startswith("nvidia-") else None), captured
    assert captured["configuration"]["ports"] == [{"port_id":"stable","admin_state":"up"}], captured
    if adapter.startswith("nvidia-"):
        check = captured["operational_checks"][1]
        assert check["status"] == "attention" and "Rail 3" in check["detail"] and "200/400" in check["detail"], check
    assert captured["operational_checks"][0]["status"] == "attention", captured
`
	cmd := exec.Command(python, "-c", fixture)
	cmd.Env = append(cmd.Environ(), "KEEL_FIXTURE_PROGRAM="+NativeCommands(true))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture failed: %s (%v)", out, err)
	}
}
