"""Stateful Redfish test endpoint. It models device behavior without hardware access."""

import base64
import hmac
import json
import os
import re
import secrets
import socket
import ssl
import threading
import time
from datetime import datetime, timezone
from email import policy
from email.parser import BytesParser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

ROOT = "/redfish/v1"
SYSTEMS = ROOT + "/Systems"
MANAGERS = ROOT + "/Managers"
CHASSIS = ROOT + "/Chassis"
REGISTRIES = ROOT + "/Registries"
REGISTRY = "KeelSimBios.v1_0_0"
ACCOUNTS = ROOT + "/AccountService/Accounts"
SESSIONS = ROOT + "/SessionService/Sessions"
FIRMWARE = ROOT + "/UpdateService/FirmwareInventory"
TASKS = ROOT + "/TaskService/Tasks"
HOSTS = tuple(f"host-{number}" for number in range(1, 4))
RESETS = ("On", "GracefulShutdown", "ForceOff", "GracefulRestart", "ForceRestart", "PowerCycle")
BOOT_TARGETS = ("None", "Pxe", "Hdd", "UefiHttp")
BOOT_MODES = ("Disabled", "Once", "Continuous")
FAULTS = ("deny", "disconnect", "lost_response", "slow", "fail", "no_effect", "missing_task", "unhealthy", "restarting", "unknown_component", "bad_link", "expired_session")
OPERATIONS = ("power", "boot", "bios", "firmware", "credential_rotate", "inventory")
ATTRIBUTES = {
    "ProcVirtualization": {"Type": "Enumeration", "Value": ["Enabled", "Disabled"], "ResetRequired": True},
    "PowerProfile": {"Type": "Enumeration", "Value": ["Balanced", "Performance"], "ResetRequired": True},
    "NumLock": {"Type": "Boolean", "ResetRequired": True},
    "AssetTag": {"Type": "String", "ReadOnly": True},
}
DEPENDS_ON_PROFILE = {"Type": "Map", "DependencyFor": "NumLock", "Dependency": {
    "MapFrom": [{"MapFromAttribute": "PowerProfile", "MapFromCondition": "EQU", "MapFromProperty": "CurrentValue", "MapFromValue": "Performance"}],
    "MapToAttribute": "NumLock", "MapToProperty": "ReadOnly", "MapToValue": True,
}}
STATE_FILE = Path(os.environ.get("SIM_STATE", "/state/redfish.json"))
CONTROL = os.environ["SIM_CONTROL_TOKEN"]
LOCK = threading.RLock()
LIVE_SESSIONS = {}


def link(uri):
    return {"@odata.id": uri}


def collection(uri, uris):
    return {**link(uri), "Members": [link(child) for child in uris], "Members@odata.count": len(uris)}


def manager(host):
    return "dedicated-bmc" if host == "host-3" else "shared-bmc"


def initial_state():
    devices = {}
    for number, host in enumerate(HOSTS, 1):
        devices[host] = {
            "power": "On",
            "boot": {"BootSourceOverrideTarget": "None", "BootSourceOverrideEnabled": "Disabled"},
            "password": os.environ[f"SIM_PASSWORD_{number}"],
            "bios": {"ProcVirtualization": "Enabled", "PowerProfile": "Balanced", "NumLock": False, "AssetTag": str(number)},
            "pending": {},
            "bios_revision": 1,
            "firmware": "1.0.0",
            "firmware_health": "OK",
            "last_reset": "",
            "down_until": 0,
            "faults": {},
            "writes": {},
        }
    return {"devices": devices, "tasks": {}}


def save():
    staging = STATE_FILE.with_suffix(".tmp")
    staging.write_text(json.dumps(STATE), encoding="utf-8")
    staging.replace(STATE_FILE)


STATE = json.loads(STATE_FILE.read_text()) if STATE_FILE.exists() else initial_state()


def apply_task(task):
    if task["state"] != "Running" or time.time() < task["completes"]:
        return
    target = STATE["devices"][task["host"]]
    failure = task["fault"] == "fail"
    task["state"] = "Exception" if failure else "Completed"
    if not failure and task["fault"] != "no_effect":
        target["firmware"] = task["version"]
        target["firmware_health"] = "Critical" if task["fault"] == "unhealthy" else "OK"
    save()


class SimHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def setup(self):
        self.request.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        super().setup()

    def log_message(self, _format, *_args):
        # Request bodies, credential headers and external data stay out of SIM logs.
        return

    def reply(self, status, body=None, **headers):
        data = json.dumps(body, separators=(",", ":")).encode() if body is not None else b""
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for key, value in headers.items():
            self.send_header(key.replace("_", "-"), value)
        self.end_headers()
        if data:
            self.wfile.write(data)

    def error(self, status, message_id):
        self.reply(status, {"error": {"code": message_id, "@Message.ExtendedInfo": [{"MessageId": message_id}]}})

    def read_body(self, max_bytes=1024 * 1024):
        size = int(self.headers.get("Content-Length", "0"))
        if size < 0 or size > max_bytes:
            raise ValueError("body length")
        raw = self.rfile.read(size)
        if len(raw) != size:
            raise ValueError("incomplete body")
        return raw

    def credentials(self):
        data = self.headers.get("Authorization", "")
        if not data.startswith("Basic "):
            return ""
        try:
            user, password = base64.b64decode(data[6:], validate=True).decode().split(":", 1)
        except (ValueError, UnicodeError):
            return ""
        return self.verify(user, password)

    @staticmethod
    def verify(user, password):
        for n, host in enumerate(HOSTS, 1):
            if user == f"keel-sim-{n}" and hmac.compare_digest(password, STATE["devices"][host]["password"]):
                return host
        return ""

    def actor(self):
        token = self.headers.get("X-Auth-Token", "")
        if not token:
            return self.credentials()
        item = LIVE_SESSIONS.get(token)
        if not item or item["expires"] < time.time():
            LIVE_SESSIONS.pop(token, None)
            return ""
        state = STATE["devices"][item["actor"]]
        if state["faults"].get("inventory") == "expired_session" and self.command != "DELETE":
            LIVE_SESSIONS.pop(token, None)
            return ""
        return item["actor"]

    def disconnect(self):
        self.close_connection = True
        self.connection.shutdown(socket.SHUT_RDWR)

    def do_GET(self):
        self.handle_redfish()

    def do_POST(self):
        self.handle_redfish()

    def do_PATCH(self):
        self.handle_redfish()

    def do_DELETE(self):
        self.handle_redfish()

    def handle_redfish(self):
        route = urlsplit(self.path).path.rstrip("/")
        try:
            # Read any request body outside the lock so a slow client cannot
            # block other hosts from making progress.
            raw = self.read_body() if self.command in ("POST", "PATCH") else b""
            with LOCK:
                if route.startswith("/__sim/"):
                    self.control(route, raw)
                elif route == ROOT and self.command == "GET":
                    self.reply(200, {"RedfishVersion": "1.17.0", "UUID": "7c000000-0000-4000-8000-000000000001",
                                     **{name: link(ROOT + "/" + name) for name in ("Systems", "Managers", "Chassis", "SessionService", "AccountService", "UpdateService", "TaskService", "Registries")}})
                elif route == SESSIONS and self.command == "POST":
                    self.create_session(raw)
                elif not (actor := self.actor()):
                    self.error(401, "Base.1.0.NoValidSession")
                elif self.command == "GET":
                    self.get_resource(route)
                elif self.command == "DELETE" and route.startswith(SESSIONS + "/"):
                    LIVE_SESSIONS.pop(self.headers.get("X-Auth-Token"), None)
                    self.reply(204)
                else:
                    self.mutate(route, actor, raw)
        except ValueError:
            self.error(400, "Base.1.0.PropertyValueFormatError")
        except (BrokenPipeError, ConnectionResetError, ssl.SSLError):
            self.close_connection = True

    def create_session(self, raw):
        body = json.loads(raw)
        actor = self.verify(body.get("UserName", ""), body.get("Password", ""))
        if not actor:
            return self.error(401, "Base.1.0.NoValidSession")
        token = secrets.token_urlsafe(24)
        session_id = secrets.token_hex(12)
        LIVE_SESSIONS[token] = {"actor": actor, "expires": time.time() + 120}
        location = f"{SESSIONS}/{session_id}"
        self.reply(201, link(location), Location=location, X_Auth_Token=token)

    def get_resource(self, route):
        for task in STATE["tasks"].values():
            apply_task(task)
        resources = {
            SYSTEMS: collection(SYSTEMS, [SYSTEMS + "/" + host for host in HOSTS]),
            MANAGERS: collection(MANAGERS, [MANAGERS + "/" + item for item in ("shared-bmc", "dedicated-bmc")]),
            CHASSIS: collection(CHASSIS, [CHASSIS + "/" + host for host in HOSTS]),
            ROOT + "/SessionService": {"ServiceEnabled": True, "Sessions": link(SESSIONS)},
            ROOT + "/AccountService": {"ServiceEnabled": True, "Accounts": link(ACCOUNTS)},
            ACCOUNTS: collection(ACCOUNTS, [ACCOUNTS + "/" + host for host in HOSTS]),
            ROOT + "/UpdateService": {"ServiceEnabled": True, "MultipartHttpPushUri": ROOT + "/UpdateService/upload", "FirmwareInventory": link(FIRMWARE)},
            FIRMWARE: collection(FIRMWARE, [FIRMWARE + "/" + host + "-bios" for host in HOSTS if STATE["devices"][host]["faults"].get("inventory") != "unknown_component"]),
            ROOT + "/TaskService": {"ServiceEnabled": True, "Tasks": link(TASKS)},
            TASKS: collection(TASKS, [TASKS + "/" + ref for ref in STATE["tasks"]]),
            REGISTRIES: collection(REGISTRIES, [REGISTRIES + "/" + REGISTRY]),
            REGISTRIES + "/" + REGISTRY: {"Id": REGISTRY, "Registry": REGISTRY, "Location": [{"Language": "en", "Uri": REGISTRIES + "/attributes.json"}]},
            REGISTRIES + "/attributes.json": {"RegistryEntries": {"Attributes": [self.registry_entry(key, value) for key, value in ATTRIBUTES.items()], "Dependencies": [DEPENDS_ON_PROFILE]}},
        }
        if route in resources:
            return self.reply(200, resources[route])
        if route in (MANAGERS + "/shared-bmc", MANAGERS + "/dedicated-bmc"):
            key = route.split("/")[-1]
            return self.reply(200, {"Id": key, "UUID": f"7b000000-0000-4000-8000-00000000000{1 if key == 'shared-bmc' else 2}", "Model": "Keel SIM BMC", "Manufacturer": "Keel Laboratory", "FirmwareVersion": "1.0.0"})
        if route.startswith(TASKS + "/"):
            return self.task(route.split("/")[-1])
        for host in HOSTS:
            device = STATE["devices"][host]
            number = int(host[-1])
            ref = f"{SYSTEMS}/{host}"
            if route == ref:
                if device["down_until"] > time.time():
                    return self.error(503, "Base.1.0.ServiceTemporarilyUnavailable")
                bios = link(ref + "/Bios")
                if device["faults"].get("inventory") == "bad_link":
                    bios = link("https://untrusted.invalid/redfish/v1/Bios")
                return self.reply(200, {
                    "Id": host, "UUID": f"7a000000-0000-4000-8000-00000000000{number}", "SerialNumber": f"KEEL-SIM-{number:03}",
                    "Model": "Keel SIM Server", "Manufacturer": "Keel Laboratory", "HardwareRevision": "A1", "BiosVersion": device["firmware"],
                    "PowerState": device["power"], "LastResetTime": device["last_reset"], "Status": {"Health": "OK"}, "Bios": bios,
                    "Boot": {**device["boot"], "BootSourceOverrideTarget@Redfish.AllowableValues": BOOT_TARGETS, "BootSourceOverrideEnabled@Redfish.AllowableValues": BOOT_MODES},
                    "Links": {"ManagedBy": [link(MANAGERS + "/" + manager(host))], "Chassis": [link(CHASSIS + "/" + host)]},
                    "Actions": {"#ComputerSystem.Reset": {"target": ref + "/Actions/ComputerSystem.Reset", "ResetType@Redfish.AllowableValues": RESETS}},
                })
            if route == ref + "/Bios":
                return self.reply(200, {"Attributes": device["bios"], "AttributeRegistry": REGISTRY, "@Redfish.Settings": {"SettingsObject": link(ref + "/Bios/Settings")}})
            if route == ref + "/Bios/Settings":
                return self.reply(200, {"Attributes": device["pending"]}, ETag=self.etag(device))
            if route == ACCOUNTS + "/" + host:
                return self.reply(200, {"Id": host, "UserName": f"keel-sim-{number}", "Enabled": True})
            if route == CHASSIS + "/" + host:
                return self.reply(200, {"Id": host, "SerialNumber": f"KEEL-SIM-CHASSIS-{number:03}", "Model": "Keel SIM Chassis"})
            if route == FIRMWARE + "/" + host + "-bios" and device["faults"].get("inventory") != "unknown_component":
                return self.reply(200, {"Id": host + "-bios", "Name": "System BIOS", "SoftwareId": "SIM-BIOS", "Version": device["firmware"],
                                        "Updateable": True, "Status": {"Health": device["firmware_health"]}, "RelatedItem": [link(ref)]})
        self.error(404, "Base.1.0.ResourceMissingAtURI")

    @staticmethod
    def registry_entry(key, value):
        entry = {"AttributeName": key, **value}
        if "Value" in value:
            entry["Value"] = [{"ValueName": enum} for enum in value["Value"]]
        return entry

    @staticmethod
    def etag(device):
        return f'W/"{device["bios_revision"]}"'

    def task(self, ref):
        task = STATE["tasks"].get(ref)
        if not task or task["fault"] == "missing_task":
            return self.error(404, "Base.1.0.ResourceMissingAtURI")
        running = task["state"] == "Running"
        failure = task["state"] == "Exception"
        self.reply(202 if running else 200, {**link(f"{TASKS}/{ref}"), "Id": ref, "TaskState": task["state"],
                   "TaskStatus": "Critical" if failure else "OK", "PercentComplete": 35 if running else 100,
                   "Messages": [{"MessageId": "Update.1.0.UpdateFailed"}] if failure else []})

    def mutate(self, route, actor, raw):
        if route == ROOT + "/UpdateService/upload" and self.command == "POST":
            return self.upload(raw)
        for host in HOSTS:
            system = f"{SYSTEMS}/{host}"
            mapping = {
                ("POST", system + "/Actions/ComputerSystem.Reset"): "power",
                ("PATCH", system): "boot",
                ("PATCH", system + "/Bios/Settings"): "bios",
                ("PATCH", ACCOUNTS + "/" + host): "credential_rotate",
            }
            if action := mapping.get((self.command, route)):
                return self.change(host, actor, action, json.loads(raw))
        self.error(404, "Base.1.0.ResourceMissingAtURI")

    def block_fault(self, fault):
        if fault == "disconnect":
            self.disconnect()
        elif fault == "deny":
            self.error(403, "Base.1.0.InsufficientPrivilege")
        else:
            return False
        return True

    def change(self, host, actor, action, body):
        device = STATE["devices"][host]
        fault = device["faults"].get(action)
        if self.block_fault(fault):
            return
        if action == "power":
            reset = body.get("ResetType")
            if reset not in RESETS:
                return self.error(400, "Base.1.0.ActionParameterNotSupported")
            if fault != "no_effect":
                device["power"] = "Off" if reset in ("GracefulShutdown", "ForceOff") else "On"
                if device["power"] == "On":
                    device["last_reset"] = datetime.now(timezone.utc).isoformat()
                    device["bios"].update(device["pending"])
                    device["pending"] = {}
                    device["bios_revision"] += 1
                    if device["boot"]["BootSourceOverrideEnabled"] == "Once":
                        device["boot"] = {"BootSourceOverrideTarget": "None", "BootSourceOverrideEnabled": "Disabled"}
                if fault == "restarting":
                    device["down_until"] = time.time() + 3
        elif action == "boot":
            boot = body.get("Boot", {})
            if boot.get("BootSourceOverrideTarget") not in BOOT_TARGETS or boot.get("BootSourceOverrideEnabled") not in BOOT_MODES:
                return self.error(400, "Base.1.0.PropertyValueNotInList")
            if fault != "no_effect":
                device["boot"] = boot
        elif action == "bios":
            if self.headers.get("If-Match") not in (None, self.etag(device)):
                return self.error(412, "Base.1.0.PreconditionFailed")
            values = body.get("Attributes", {})
            if not values or any(key not in ATTRIBUTES or ATTRIBUTES[key].get("ReadOnly") for key in values):
                return self.error(400, "Base.1.0.PropertyNotWritable")
            profile = values.get("PowerProfile", device["pending"].get("PowerProfile", device["bios"]["PowerProfile"]))
            if "NumLock" in values and profile == "Performance":
                return self.error(400, "Base.1.0.PropertyValueConflict")
            if fault != "no_effect":
                for key, value in values.items():
                    if ATTRIBUTES[key].get("ResetRequired"):
                        device["pending"][key] = value
                    else:
                        device["bios"][key] = value
                device["bios_revision"] += 1
        else:
            if actor != host:
                return self.error(403, "Base.1.0.InsufficientPrivilege")
            password = body.get("Password", "")
            if len(password) < 12:
                return self.error(400, "Base.1.0.PasswordChangeRequired")
            if fault != "no_effect":
                device["password"] = password
        self.record_write(device, action)
        if fault == "lost_response":
            return self.disconnect()
        self.reply(204)

    def upload(self, raw):
        # Real multipart structure with harmless synthetic firmware contents.
        content_type = self.headers.get("Content-Type", "")
        envelope = BytesParser(policy=policy.default).parsebytes(f"Content-Type: {content_type}\r\n\r\n".encode() + raw)
        if not envelope.is_multipart():
            return self.error(400, "Update.1.0.InvalidImage")
        items = {part.get_param("name", header="Content-Disposition"): part.get_payload(decode=True) for part in envelope.iter_parts()}
        params = json.loads(items.get("UpdateParameters", b"null"))
        image = json.loads(items.get("UpdateFile", b"null"))
        if not isinstance(params, dict) or not isinstance(image, dict) or not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", image.get("version", "")):
            return self.error(400, "Update.1.0.InvalidImage")
        targets = params.get("Targets", [])
        host = next((host for host in HOSTS if targets == [f"{FIRMWARE}/{host}-bios"]), None)
        if not host:
            return self.error(400, "Update.1.0.InvalidTarget")
        device = STATE["devices"][host]
        fault = device["faults"].get("firmware")
        if self.block_fault(fault):
            return
        ref = secrets.token_hex(10)
        STATE["tasks"][ref] = {"host": host, "fault": fault, "state": "Running", "version": image["version"], "completes": time.time() + (8 if fault == "slow" else 1)}
        self.record_write(device, "firmware")
        if fault == "lost_response":
            return self.disconnect()
        self.reply(202, {**link(f"{TASKS}/{ref}"), "TaskState": "Running"}, Location=f"{TASKS}/{ref}", Retry_After=1)

    @staticmethod
    def record_write(device, operation):
        device["writes"][operation] = device["writes"].get(operation, 0) + 1
        save()

    def control(self, route, raw):
        if not hmac.compare_digest(self.headers.get("X-Sim-Control", ""), CONTROL):
            return self.error(404, "Base.1.0.ResourceMissingAtURI")
        host = route.removeprefix("/__sim/")
        if host not in HOSTS:
            return self.error(404, "Base.1.0.ResourceMissingAtURI")
        device = STATE["devices"][host]
        if self.command == "GET":
            return self.reply(200, {"faults": device["faults"], "writes": device["writes"], "power": device["power"], "firmware": device["firmware"]})
        body = json.loads(raw)
        operation, mode = body.get("operation"), body.get("mode")
        if self.command != "POST" or operation not in OPERATIONS or (mode not in FAULTS and mode != "clear"):
            return self.error(400, "Base.1.0.PropertyValueNotInList")
        if mode == "clear":
            device["faults"].pop(operation, None)
        else:
            device["faults"][operation] = mode
        save()
        self.reply(204)


if __name__ == "__main__":
    os.umask(0o077)
    server = ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("SIM_PORT", "8443"))), SimHandler)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    context.load_cert_chain(os.environ.get("SIM_TLS_CERT", "/tls/server.pem"), os.environ.get("SIM_TLS_KEY", "/tls/server.key"))
    server.socket = context.wrap_socket(server.socket, server_side=True)
    server.serve_forever()
