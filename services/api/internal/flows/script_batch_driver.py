"""One target, native Kestra Docker Runner + existing OpenSSH. No task scheduler."""
import base64
import datetime
import json
import os
import pathlib
import shlex
import subprocess
import sys
import tempfile
import threading

batch = json.loads(pathlib.Path("keel_batch.json").read_text(encoding="utf-8"))
target = json.loads(base64.b64decode(os.environ.pop("KEEL_TARGET_B64")))
private_key = os.environ.pop("SSH_PRIVATE_KEY")
started = datetime.datetime.now(datetime.timezone.utc).isoformat()
result_version = batch.get("result_schema_version")
result_prefix = b"KEEL_RESULT_JSON="
script_output = None
result_error = None


def decode_output(line):
    payload = line.rstrip(b"\r\n")[len(result_prefix):]
    if len(payload) > 65536:
        raise ValueError("result exceeds 65536 bytes")
    value = json.loads(payload)
    if (not isinstance(value, dict) or set(value) != {"schema_version", "data"}
            or value["schema_version"] != result_version or not isinstance(value["data"], dict)):
        raise ValueError("result must contain the requested schema_version and a data object")
    json.dumps(value, allow_nan=False)
    return value


with tempfile.TemporaryDirectory(prefix="keel-ssh-") as directory:
    key = pathlib.Path(directory, "key")
    hosts = pathlib.Path(directory, "known_hosts")
    key.write_text(private_key + "\n")
    key.chmod(0o600)
    hosts.write_text(batch["known_hosts"] + "\n")
    private_key = ""
    parameters = dict(batch["parameters"])
    parameters["KEEL_TARGET_ID"] = target["asset_id"]
    parameters["KEEL_BATCH_ID"] = batch["batch_id"]
    host_key = (target.get("input") or {}).get("provision_host_key") if batch.get("provision_host") else None
    extra_options = []
    if host_key:
        # Enrolled over the scoped first-boot channel and verified by a real SSH login.
        kind, blob, *_ = host_key.split()
        if kind != "ssh-ed25519" or not base64.b64decode(blob, validate=True):
            raise ValueError("Invalid enrolled SSH host key")
        alias = "keel-" + target["asset_id"]
        hosts.write_text(alias + " " + kind + " " + blob + "\n")
        extra_options = ["-o", "HostKeyAlias=" + alias]
    if "input" in target:
        parameters["KEEL_TARGET_INPUT"] = json.dumps(target["input"], ensure_ascii=False, separators=(",", ":"))
    interpreter = ["bash", "-s", "--"] if batch["language"] == "shell" else ["python3", "-u", "-"]
    remote = shlex.join(["env"] + [k + "=" + v for k, v in parameters.items()] + interpreter + batch["arguments"])
    if host_key and target["username"] != "root":
        remote = 'sudo -n -- env SSH_CONNECTION="$SSH_CONNECTION" ' + remote
    command = ["ssh", *extra_options, "-T", "-i", str(key), "-p", str(target["port"]),
               "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
               "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile=" + str(hosts),
               "-o", "GlobalKnownHostsFile=/dev/null", "-o", "ConnectTimeout=10",
               target["username"] + "@" + target["host"], remote]
    process_env = None
    if batch.get("fabric_native_cli"):
        process_env = dict(os.environ, **parameters)
        process_env["KEEL_CLI_SSH"] = json.dumps(command[:-1])
        command = [sys.executable, "-u", "-"]
    process = subprocess.Popen(command, env=process_env, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    def capture(source, filename, destination, parse_result=False):
        global script_output, result_error
        with open(filename, "wb") as output:
            for chunk in iter(source.readline, b""):
                if parse_result and chunk.startswith(result_prefix):
                    if script_output is not None or result_error is not None:
                        result_error = "multiple structured result lines"
                    else:
                        try:
                            script_output = decode_output(chunk)
                        except (ValueError, RecursionError):
                            result_error = "invalid structured result or schema version"
                    continue
                output.write(chunk)
                output.flush()
                line = chunk.decode("utf-8", errors="replace")
                # Only the runner can emit Kestra output control messages.
                destination.write("[remote] " + line if line.lstrip().startswith("::") else line)
                destination.flush()
    threads = [threading.Thread(target=capture, args=(process.stdout, "stdout.txt", sys.stdout, bool(result_version))),
               threading.Thread(target=capture, args=(process.stderr, "stderr.txt", sys.stderr))]
    for thread in threads:
        thread.start()
    try:
        process.stdin.write(base64.b64decode(batch["script_base64"]))
        process.stdin.close()
    except BrokenPipeError:
        pass
    code = process.wait()
    for thread in threads:
        thread.join()
result = {"schema_version": "keel.script-result.v1", "target_id": target["asset_id"],
          "status": "success" if code == 0 else "failed", "exit_code": code,
          "started_at": started, "ended_at": datetime.datetime.now(datetime.timezone.utc).isoformat()}
# Keep previews bounded. Complete output remains available in the execution files.
for channel in ("stdout", "stderr"):
    with pathlib.Path(channel + ".txt").open("rb") as output:
        preview = output.read(4097)
    result[channel + "_preview"] = preview[:4096].decode("utf-8", errors="replace")
    result[channel + "_truncated"] = len(preview) > 4096
if code:
    result["error"] = pathlib.Path("stderr.txt").read_text(errors="replace")[-1000:] or "Script exited with code " + str(code)
elif result_version and (script_output is None or result_error is not None):
    result["status"] = "failed"
    result["error"] = result_error or "Script did not emit a structured result"
if script_output is not None and result_error is None:
    result["script_output"] = script_output
pathlib.Path("result.json").write_text(json.dumps(result))
print("\n::" + json.dumps({"outputs": {"keel_script_result": result}}) + "::", flush=True)
if not code and result["status"] == "failed":
    sys.exit(1)
sys.exit(code if code >= 0 else 128 - code)
