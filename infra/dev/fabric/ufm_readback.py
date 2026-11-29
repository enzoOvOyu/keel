#!/usr/bin/env python3
"""Collect one confirmed InfiniBand system through UFM's read-only REST API."""

import base64
from datetime import datetime, timezone
import http.client
import json
import os
import re
import ssl
import sys
from urllib.parse import quote, urlencode, urlsplit
from uuid import UUID


def guid(value):
    if isinstance(value, str):
        value = value.lower().removeprefix("0x").replace(":", "")
        if re.fullmatch(r"[0-9a-f]{16}", value) and int(value, 16) not in (0, 2**64 - 1):
            return value
    return None


def project_record(values, fields):
    return {key: values[key] for key in fields if key in values and values[key] != "N/A"}


def collect(get, system_guid, system_name):
    version = get("/ufmRest/app/ufm_version")
    if not isinstance(version, dict) or not version.get("ufm_release_version"):
        raise ValueError("UFM version was not returned")
    path = "/ufmRest/resources/systems/" + quote(system_name, safe="")
    systems = get(path)
    if (not isinstance(systems, list) or len(systems) != 1 or not isinstance(systems[0], dict)
            or guid(systems[0].get("system_guid")) != system_guid or not systems[0].get("name")):
        raise ValueError("UFM did not return the selected system GUID")
    system = systems[0]
    ports = get("/ufmRest/resources/ports?" + urlencode({"system": system["name"]}))
    if not isinstance(ports, list):
        raise ValueError("UFM did not return a port collection")
    selected_ports = {}
    system_ids = {system_guid} | ({name_guid} if (name_guid := guid(system["name"])) else set())
    for port in ports:
        if (not isinstance(port, dict) or guid(port.get("systemID")) not in system_ids
                or not port.get("name") or port["name"] in selected_ports):
            raise ValueError("UFM returned an unscoped or duplicate port")
        selected_ports[port["name"]] = project_record(port, (
            "name", "dname", "number", "guid", "physical_state", "logical_state",
            "active_speed", "active_width", "peer", "peer_node_guid", "peer_guid", "mtu",
        ))
    return {
        "source": "nvidia_ufm", "observed_at": datetime.now(timezone.utc).isoformat(),
        "version": project_record(version, ("ufm_release_version", "opensm")),
        "system": project_record(system, ("system_name", "system_guid", "state", "sm_mode", "server_operation_mode", "model")),
        "ports": list(selected_ports.values()),
    }


def main():
    endpoint = urlsplit(os.environ["KEEL_UFM_ENDPOINT"])
    if (endpoint.scheme != "https" or not endpoint.hostname or endpoint.username or endpoint.password
            or endpoint.path not in ("", "/") or endpoint.query or endpoint.fragment):
        raise ValueError("KEEL_UFM_ENDPOINT must be an HTTPS origin")
    system_guid = guid(os.environ["KEEL_UFM_SYSTEM_GUID"])
    if system_guid is None:
        raise ValueError("a confirmed UFM system GUID is required")
    asset = UUID(os.environ["KEEL_TARGET_ID"])
    password = os.environ["KEEL_UFM_PASSWORD"]
    credential = base64.b64encode(f'{os.environ["KEEL_UFM_USERNAME"]}:{password}'.encode()).decode()
    tls = ssl.create_default_context(cafile=os.environ.get("KEEL_UFM_CA_FILE"))
    client = http.client.HTTPSConnection(endpoint.hostname, endpoint.port or 443, timeout=12, context=tls)
    try:
        def get(path):
            client.request("GET", path, headers={"Authorization": f"Basic {credential}", "Accept": "application/json"})
            with client.getresponse() as response:
                if response.status != 200:
                    raise ValueError(f"UFM read failed with HTTP {response.status}")
                limit = 2 << 20
                data = response.read(limit + 1)
                if len(data) > limit:
                    raise ValueError("UFM response exceeds the per-system read limit")
            return json.loads(data)

        data = collect(get, system_guid, os.environ.get("KEEL_UFM_SYSTEM_NAME", system_guid))
        data["asset_id"] = str(asset)
        envelope = json.dumps({"schema_version": "fabric.ufm.readback.v1", "data": data}, separators=(",", ":"))
        if len(envelope.encode()) > 64 << 10:
            raise ValueError("UFM port result exceeds the Flows structured output limit")
        print("KEEL_RESULT_JSON=" + envelope)
    finally:
        client.close()


if __name__ == "__main__":
    try:
        main()
    except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError) as exc:
        message = exc.args[0] if type(exc) is ValueError else type(exc).__name__
        sys.exit(f"UFM readback failed: {message}")
