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

batch = json.loads(base64.b64decode(os.environ.pop("KEEL_BATCH_B64")))
target = json.loads(base64.b64decode(os.environ.pop("KEEL_TARGET_B64")))
private_key = os.environ.pop("SSH_PRIVATE_KEY")
started = datetime.datetime.now(datetime.timezone.utc).isoformat()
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
    interpreter = ["bash", "-s", "--"] if batch["language"] == "shell" else ["python3", "-u", "-"]
    remote = shlex.join(["env"] + [k + "=" + v for k, v in parameters.items()] + interpreter + batch["arguments"])
    command = ["ssh", "-T", "-i", str(key), "-p", str(target["port"]),
               "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
               "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile=" + str(hosts),
               "-o", "GlobalKnownHostsFile=/dev/null", "-o", "ConnectTimeout=10",
               target["username"] + "@" + target["host"], remote]
    process = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    def capture(source, filename, destination):
        with open(filename, "wb") as output:
            for chunk in iter(source.readline, b""):
                output.write(chunk)
                output.flush()
                destination.write(chunk.decode("utf-8", errors="replace"))
                destination.flush()
    threads = [threading.Thread(target=capture, args=(process.stdout, "stdout.txt", sys.stdout)),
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
if code:
    result["error"] = pathlib.Path("stderr.txt").read_text(errors="replace")[-1000:] or "Script exited with code " + str(code)
pathlib.Path("result.json").write_text(json.dumps(result))
print("\n::" + json.dumps({"outputs": {"keel_script_result": result}}) + "::", flush=True)
sys.exit(code if code >= 0 else 128 - code)
