"""Run the pinned Fabric CLI and read back only the requested device facts."""
import base64
import datetime
import gzip
import ipaddress
import json
import os
import re
import subprocess
import sys

request = json.loads(os.environ["KEEL_TARGET_INPUT"])
if "fabric_input_gzip" in request:
    request = json.loads(gzip.decompress(base64.b64decode(request["fabric_input_gzip"])))
ssh = json.loads(os.environ["KEEL_CLI_SSH"])
nxos = request["adapter"] == "cisco-nxos-10.4.v1"
expected = request["expected_configuration"]
result = {"asset_id": request["asset_id"], "status": "failed", "nos_version": "", "configuration": {}}


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def cli(command=None, lines=None):
    argv = ssh.copy()
    if lines is not None:
        argv[1] = "-tt"
    else:
        argv.append(command)
    run = subprocess.run(argv, input=None if lines is None else "\n".join(lines) + "\n",
                         text=True, capture_output=True, timeout=45)
    output = re.sub(r"\x1b\[[0-?]*[ -/]*[@-~]", "", run.stdout)
    if run.returncode or re.search(
        r"(?im)^\s*(?:%\s*(?:invalid|error|incomplete|ambiguous|authorization|permission)|"
        r"error:|invalid command|unknown command|unrecognized command|command not found|configuration failed)",
        output,
    ):
        raise RuntimeError("Switch CLI rejected the operation or the SSH connection failed")
    return output


def json_response(output):
    start = output.find("{")
    if start < 0:
        raise ValueError("NX-OS did not return JSON")
    return json.JSONDecoder().raw_decode(output[start:])[0]


def value(text, label):
    match = re.search(r"(?im)^\s*" + re.escape(label) + r"\s*:\s*(\S+)", text)
    return match.group(1) if match else None


def discover():
    if nxos:
        data = json_response(cli("show version | json"))
        return data.get("nxos_ver_str"), data.get("proc_board_id"), data.get("host_name"), "Cisco"
    data = cli("show version")
    if (value(data, "Product name") or "").lower() != "mlnx-os":
        return None, None, None, "NVIDIA"
    hostname = None
    if expected.get("baseline", {}).get("hostname"):
        hostname = value(cli("show hosts"), "Hostname")
    return value(data, "Product release"), value(data, "System serial num"), hostname, "NVIDIA"


def address_facts():
    text = cli("show interface mgmt0" if nxos else "show interfaces mgmt0")
    mac = re.search(r"(?im)^.*?(?:HW addr(?:ess)?|Hardware address|Hardware:.*?,\s*address)\s*[: ]*([0-9a-f:.]{12,17})\b", text)
    management_mac = re.sub(r"[^0-9a-f]", "", mac.group(1).lower()) if mac else ""
    if len(management_mac) == 12:
        management_mac = ":".join(management_mac[i:i + 2] for i in range(0, 12, 2))
    else:
        management_mac = None
    vrf = re.search(r"(?im)^\s*(?:VRF(?: (?:name|member))?\s*:|IP address configured in VRF|Bonding master\s*:\s*vrf_)\s*[\"']?([\w.-]+)", text)
    addresses = set()
    for ipv4, prefix in re.findall(r"(?im)^\s*(?:Internet Address is|IP address\s*:)\s*([0-9.]+)(?:\s*/\s*([0-9]+))?", text):
        if not prefix:
            mask = value(text, "Netmask")
            if not mask:
                continue
            prefix = mask
        try:
            addresses.add(str(ipaddress.IPv4Interface(ipv4 + "/" + prefix)))
        except ValueError:
            continue
    return [{"purpose": wanted["purpose"], "interface_name": wanted["interface_name"],
             "addresses": sorted(addresses), **({"vrf": vrf.group(1)} if vrf else {})}
            for wanted in expected.get("addressing", []) if addresses], management_mac


def port_facts():
    ports, checked, up = [], 0, 0
    for wanted in expected.get("ports", []):
        name = request["port_names"].get(wanted["port_id"])
        if not name:
            continue
        if nxos:
            if not re.fullmatch(r"(?:Ethernet\d+/\d+(?:/\d+)?|mgmt0)", name, re.I):
                continue
            text = cli("show interface " + name)
            admin = value(text, "admin state is")
            if not admin:
                match = re.search(r"(?im)^\s*admin state is (up|down)\b", text)
                admin = match.group(1) if match else None
            oper = re.search(r"(?im)^\s*" + re.escape(name) + r" is (up|down)\b", text)
            link_up = oper.group(1).lower() == "up" if oper else None
        else:
            port = re.fullmatch(r"(?:ib ?)?(\d+/\d+(?:/\d+)?)", name, re.I)
            if not port:
                continue
            text = cli("show interfaces ib " + port.group(1))
            oper = (value(text, "Logical port state") or "").lower()
            link_up = oper == "active" if oper else None
            admin = "up" if link_up else value(text, "Admin state")
        if admin and admin.lower() in ("up", "down"):
            ports.append({"port_id": wanted["port_id"], "admin_state": admin.lower()})
        if wanted.get("admin_state") == "up" and link_up is not None:
            checked += 1
            up += int(link_up)
    return ports, checked, up


def ib_rate_check(targets):
    # MLNX-OS reports negotiated line rate and logical state in one switch-wide read.
    rows = {}
    try:
        output = cli("show interfaces ib status")
    except (RuntimeError, subprocess.TimeoutExpired) as error:
        return {"code": "ib_line_rate", "checked": len(targets), "passed": 0,
                "status": "not_collected", "detail": str(error)}
    for line in output.splitlines():
        port = re.match(r"^\s*IB(\d+/\d+(?:/\d+)?)\s+", line, re.I)
        if port:
            rate = re.search(r"\s(\d+(?:\.\d+)?)\s*Gbps\s+(\w+)\s+\S+\s*$", line, re.I)
            if rate:
                rows[port.group(1)] = (round(float(rate.group(1)) * 1e9), rate.group(2).lower())
            else:
                inactive = re.search(r"\s(Down|Init|Initializing|Armed)\s+\S+\s*$", line, re.I)
                if inactive:
                    rows[port.group(1)] = (None, inactive.group(1).lower())
    passed, mismatches, missing = 0, [], 0
    for port_id, target in targets.items():
        name = request["port_names"].get(port_id, "")
        path = re.fullmatch(r"(?:ib ?)?(\d+/\d+(?:/\d+)?)", name, re.I)
        actual = rows.get(path.group(1)) if path else None
        if actual is None:
            missing += 1
        elif actual == (target["line_rate_bps"], "active"):
            passed += 1
        else:
            observed = "—" if actual[0] is None else f"{actual[0]/1e9:g}"
            mismatches.append(f"{name} · Rail {target.get('rail') or '—'} · {observed}/{target['line_rate_bps']/1e9:g} Gbps · {actual[1]}")
    return {"code": "ib_line_rate", "checked": len(targets), "passed": passed,
            "status": "attention" if mismatches else "not_collected" if missing else "pass",
            "detail": "; ".join(mismatches)[:1000]}


try:
    version, serial, hostname, manufacturer = discover()
    prefix = request["nos_version_prefix"]
    if not version or not re.match(r"^" + re.escape(prefix) + (r"(?:$|[.(])" if nxos else r"(?:$|\.)"), version):
        result.update(status="unsupported", error="Collected NOS does not match the pinned adapter")
    elif not serial:
        raise RuntimeError("Switch did not report a chassis serial number")
    elif request.get("expected_serial") and request["expected_serial"] != serial:
        raise RuntimeError("IDENTITY_CONFLICT: collected serial differs from the approved original CI")
    else:
        addresses, management_mac = ([], None)
        if expected.get("addressing") or request.get("expected_management_mac"):
            addresses, management_mac = address_facts()
        if request.get("expected_management_mac") and request["expected_management_mac"].lower() != management_mac:
            raise RuntimeError("IDENTITY_CONFLICT: management MAC differs from the approved original CI")
        if not read_only:
            if not request.get("expected_serial"):
                raise RuntimeError("Execution must be bound to a discovered chassis serial number")
            start = now()
            try:
                lines = ["terminal length 0", "terminal dont-ask"] if nxos else ["enable", "terminal length 0"]
                lines += ["configure terminal", *[" ".join(c) for c in request["commands"]]]
                if nxos:
                    lines += ["end", "copy running-config startup-config"]
                else:
                    lines += ["configuration write", "exit"]
                print(cli(lines=lines + ["exit"]), end="")
                result["command_execution"] = {"status": "success", "started_at": start,
                                               "ended_at": now(), "exit_code": 0}
            except (RuntimeError, subprocess.TimeoutExpired) as error:
                result["command_execution"] = {"status": "failed", "started_at": start,
                                               "ended_at": now(), "error": str(error)}
                raise
            _, _, hostname, _ = discover()
            if expected.get("addressing"):
                addresses, management_mac = address_facts()
        actual = {}
        if hostname and expected.get("baseline") is not None:
            actual["baseline"] = {"hostname": hostname}
        if addresses:
            actual["addressing"] = addresses
        ports, checked, up = port_facts()
        if ports:
            actual["ports"] = ports
        checks = []
        wanted_up = sum(w.get("admin_state") == "up" for w in expected.get("ports", []))
        if wanted_up:
            status = "attention" if checked > up else "not_collected" if checked < wanted_up else "pass"
            checks.append({"code": "port_link", "status": status, "checked": wanted_up, "passed": up})
        if not nxos and request.get("ib_port_expectations"):
            checks.append(ib_rate_check(request["ib_port_expectations"]))
        result.update(status="success", nos_version=version, serial_number=serial, manufacturer=manufacturer,
                      configuration=actual, operational_checks=checks)
        if management_mac:
            result["management_mac"] = management_mac
except (RuntimeError, ValueError, subprocess.TimeoutExpired) as error:
    result["error"] = str(error)
result["observed_at"] = now()
print("KEEL_RESULT_JSON=" + json.dumps({"schema_version": "fabric.configuration.output.v1", "data": result}))
if result["status"] != "success":
    print(result["error"], file=sys.stderr)
    sys.exit(1)
