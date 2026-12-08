"""Execute one authorized host round, or recover its checkpoint after reconnecting."""
import base64
import fcntl
import hashlib
import json
import os
import subprocess
import sys
import zlib
from datetime import datetime, timezone
from pathlib import Path
from uuid import UUID


CHECKPOINT_ROOT = Path("/var/lib/keel/provision/implementation")
BOOT_ID = Path("/proc/sys/kernel/random/boot_id")


def round_now():
    return datetime.now(timezone.utc).isoformat()


def round_serial():
    for path in ("/sys/class/dmi/id/product_serial", "/proc/device-tree/serial-number"):
        if Path(path).is_file():
            value = Path(path).read_text().rstrip("\x00").strip()
            if value:
                return value
    raise RuntimeError("Cannot determine the server's hardware serial")


def persist_checkpoint(path, record):
    # fsync the replacement and its directory before queuing a reboot.
    temporary = path.with_suffix(".tmp")
    with temporary.open("w") as stream:
        json.dump(record, stream, separators=(",", ":"))
        stream.flush()
        os.fsync(stream.fileno())
    temporary.replace(path)
    descriptor = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(descriptor)
    finally:
        os.close(descriptor)


def round_subject(step):
    return str(step.get("step_id") or (step.get("readback") or [step["kind"]])[0])[:256]


def step_digest(steps):
    return hashlib.sha256(json.dumps(steps, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def stage_actions(plan, record, journal, apply):
    steps = plan.get("steps", [])
    signature = step_digest(steps)
    if record.get("artifact", signature) != signature:
        raise RuntimeError("The local checkpoint belongs to different approved commands")
    record["artifact"] = signature
    record["command_set"] = plan.get("command_set")
    changed = record.get("changed", False) if apply else False
    reboot_required = record.get("reboot_required", False) if apply else False
    previous = {item["subject"]: item for item in record.get("steps", [])}
    outcomes = []
    for step in steps:
        subject = round_subject(step)
        outcome = dict(kind=step["kind"], subject=subject, started_at=round_now())
        outcomes.append(outcome)
        try:
            if apply and reboot_required and plan.get("stage") == "os" and step["kind"] in ("runtime_version", "gpu_inventory"):
                outcome.update(status="pending_reboot", ended_at=round_now())
                record.update(steps=outcomes, changed=True)
                persist_checkpoint(journal, record)
                continue
            actual = implementation_action(step, False)
            status = actual["status"]
            if status == "drift" and apply:
                if (previous.get(subject, {}).get("status") == "applying"
                        and step["kind"] == "volume"
                        and json.loads(step["arguments"][0]).get("mode") == "create"
                        and actual.get("initialization_pending", False)):
                    raise RuntimeError("Previous volume operation was interrupted; inspect the volume before creating it again")
                changed = True
                outcome["status"] = "applying"
                record.update(state="running", steps=outcomes, changed=True)
                persist_checkpoint(journal, record)
                mutation = dict(step, network_trial=journal.with_suffix(".network-trial.json")) if step["kind"] == "host_network_batch" else step
                actual = implementation_action(mutation, True)
                status = actual["status"]
                if status == "cutover_pending":
                    outcome.update(status=status, readback=actual["readback"], ended_at=round_now())
                    record.update(state=status, candidate=actual["candidate"], steps=outcomes)
                    persist_checkpoint(journal, record)
                    return record
                reboot_required = reboot_required or bool(actual.get("reboot_required"))
            reboot_required = reboot_required or status == "reboot_required"
            if plan["stage"] == "os":
                record["reboot_required"] = reboot_required
            if status == "reboot_required" and apply:
                changed = True
                outcome["status"] = "pending_reboot"
            elif status == "aligned":
                outcome["status"] = "verified"
            else:
                raise RuntimeError(str(actual.get("detail") or actual.get("readback") or status))
            outcome["readback"] = str(actual.get("readback") or actual.get("after") or status)
        except Exception as exc:
            outcome.update(status="failed", error=str(exc)[:1200], ended_at=round_now())
            record.update(state="failed", changed=changed, message=outcome["error"], steps=outcomes)
            if apply:
                persist_checkpoint(journal, record)
            return record
        outcome["ended_at"] = round_now()
        if apply:
            record.update(steps=outcomes, changed=changed)
            persist_checkpoint(journal, record)
    record.update(state="verified", changed=changed, steps=outcomes, message="")
    if plan["stage"] == "os":
        record["reboot_required"] = reboot_required
    if apply:
        persist_checkpoint(journal, record)
    return record


def round_result(plan):
    boot = str(UUID(BOOT_ID.read_text().strip()))
    rid, target = str(UUID(plan["run_id"])), str(UUID(plan["target_id"]))
    stage, number = plan["stage"], int(plan["round"])
    if stage not in ("os", "network", "disk", "post") or number < 1:
        raise ValueError("Invalid host stage")
    if round_serial().casefold() != plan["serial"].strip().casefold():
        raise RuntimeError("SSH destination serial differs from the installed host")
    directory = CHECKPOINT_ROOT / rid / target
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    journal = directory / f"{stage}-{number}.json"
    record = json.loads(journal.read_text()) if journal.exists() else {}
    phase = plan["phase"]
    if phase == "apply":
        trial_file = journal.with_suffix(".network-trial.json")
        if stage == "network" and trial_file.exists():
            trial = json.loads(trial_file.read_text())
            if Path(trial["rolled_back"]).exists():
                record = {}
        # A lost receipt can be recovered without repeating an already completed command.
        if record.get("artifact") and record["artifact"] != step_digest(plan["steps"]):
            raise RuntimeError("The local checkpoint belongs to different approved commands")
        if record.get("state") not in {"verified", "cutover_pending"}:
            record.setdefault("boot_id", boot)
            record = stage_actions(plan, record, journal, apply=True)
    elif phase == "cutover":
        trial = json.loads(journal.with_suffix(".network-trial.json").read_text())
        if Path(trial["rolled_back"]).exists():
            return dict(state="failed", boot_id=boot, message="Management trial already rolled back")
        peer = os.environ.get("SSH_CONNECTION", "").split()
        if len(peer) != 4 or peer[2] != record.get("candidate") or boot != record.get("boot_id"):
            raise RuntimeError("Management trial must be verified through the new address on the same boot")
        network = implementation_action(plan["steps"][0], False)
        if network["status"] != "aligned":
            return dict(state="waiting", boot_id=boot, message="Waiting for configured management path")
        checked = stage_actions(plan, dict(record), journal, apply=True)
        if checked["state"] != "verified":
            return checked
        Path(trial["confirmed"]).touch()
        subprocess.run(["systemctl", "stop", trial["unit"] + "-rollback.timer"], check=False, timeout=15)
        checked.update(changed=True)
        persist_checkpoint(journal, checked)
        return checked
    elif phase == "cutover_rollback":
        trial = json.loads(journal.with_suffix(".network-trial.json").read_text())
        if not Path(trial["rolled_back"]).exists():
            return dict(state="waiting", boot_id=boot, message="Waiting for timed network rollback")
        return dict(state="failed", boot_id=boot, message="Management trial rolled back; original SSH path verified")
    elif phase == "recover":
        if not record or record.get("state") not in {"verified", "failed", "cutover_pending"}:
            return dict(state="failed", message="未找到完整的变更回执，请核对本机状态后重试该轮", boot_id=boot,
                        steps=record.get("steps", []))
    elif phase == "reboot":
        if not record or record.get("state") != "verified" or not record.get("reboot_required", record.get("changed")):
            raise RuntimeError("A completed change checkpoint is required before reboot")
        if record["boot_id"] != plan["boot_id"]:
            raise RuntimeError("Reboot request does not match the approved boot checkpoint")
        if boot == plan["boot_id"] and not record.get("reboot_queued"):
            # systemd owns the timer independently of the current SSH connection.
            unit = f"keel-provision-{rid[:8]}-{target[:8]}-{stage}-{number}"
            active = subprocess.run(["systemctl", "is-active", "--quiet", unit + ".timer"], check=False)
            if active.returncode:
                subprocess.run(["systemd-run", "--unit", unit, "--on-active=10s",
                                "--timer-property=AccuracySec=1s", "systemctl", "reboot"], check=True, timeout=20)
            record["reboot_queued"] = True
            persist_checkpoint(journal, record)
        return dict(state="verified", boot_id=boot, changed=False)
    elif phase == "verify":
        if boot == plan["boot_id"]:
            return dict(state="waiting", message="等待 boot ID 更新", boot_id=boot)
        if not record or record.get("boot_id") != plan["boot_id"]:
            raise RuntimeError("Missing pre-reboot checkpoint for this server and round")
        record = stage_actions(plan, dict(record), journal, apply=False)
        record["boot_id"] = boot
        if record["state"] == "verified":
            persist_checkpoint(journal.with_suffix(".verified.json"), record)
    else:
        raise ValueError("Unsupported implementation phase")
    return record


def publish_round(plan, result):
    result = dict(result, run_id=plan["run_id"], dispatch_id=plan["dispatch_id"], target_id=plan["target_id"])
    # Full step values remain in the checkpoint and the execution log. Keep the
    # structured transport within Flows' per-target result budget.
    for step in result.get("steps", []):
        print(json.dumps(step, ensure_ascii=False), flush=True)
    result["verified_count"] = sum(step.get("status") in {"verified", "pending_reboot"} for step in result.get("steps", []))
    envelope = dict(schema_version="provision.implementation.v2", data=result)
    blob = json.dumps(envelope, ensure_ascii=False, separators=(",", ":"))
    if len(blob.encode()) > 64512:
        for step in result.get("steps", []):
            for key in ("readback","error"):
                if key in step:
                    step[key] = step[key][:120]
        blob = json.dumps(envelope, ensure_ascii=False, separators=(",", ":"))
        if len(blob.encode()) > 64512:
            result["message"] = (result.get("message", "") + " · 完整步骤见本轮 Flows 日志").strip(" ·")
            result.pop("steps", None)
            blob = json.dumps(envelope, ensure_ascii=False, separators=(",", ":"))
    print("KEEL_RESULT_JSON=" + blob, flush=True)


def restore_step_arguments(steps):
    # Frozen host adapters take JSON text. Flows carries the reviewed structured values.
    for step in steps:
        args = step["arguments"]
        if step["kind"] == "host_network_batch" and isinstance(args[0], list):
            for setting in args[0]:
                if isinstance(setting.get("value"), dict):
                    setting["value"] = json.dumps(setting["value"], separators=(",", ":"))
        step["arguments"] = [
            json.dumps(arg, separators=(",", ":")) if isinstance(arg, (list, dict)) else arg
            for arg in args
        ]


def main():
    plan = json.loads(os.environ["KEEL_TARGET_INPUT"])
    if "packed" in plan:
        plan = json.loads(zlib.decompress(base64.b64decode(plan["packed"], validate=True)))
    try:
        restore_step_arguments(plan.get("steps", []))
        with open("/run/lock/keel-provision-implementation.lock", "a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            result = round_result(plan)
    except Exception as exc:
        result = dict(state="failed", message=str(exc)[:1200])
    publish_round(plan, result)
    return 1 if result["state"] == "failed" else 0


if __name__ == "__main__":
    sys.exit(main())
