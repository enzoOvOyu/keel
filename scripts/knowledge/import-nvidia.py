#!/usr/bin/env python3
"""Upload the curated originals using an authenticated admin session.
Set KEEL_SESSION and KEEL_CSRF in the environment; never pass secrets on argv.
Only upload + ingest are issued. Approval and pack activation remain human actions.
"""
import argparse
import hashlib
import json
import os
import uuid
from pathlib import Path
from urllib.request import Request, urlopen
root = Path(__file__).resolve().parents[2]
base = os.environ.get("KEEL_API_URL", "http://localhost:8082/api/v1").rstrip("/")
cookie, csrf = os.environ["KEEL_SESSION"], os.environ["KEEL_CSRF"]
catalog = json.loads((root / "docs/knowledge/nvidia-source-manifest.json").read_text())
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--source", action="append", choices=[source["key"] for source in catalog["sources"]],
                    help="Upload only the selected curated source key. Repeat for more than one.")
args = parser.parse_args()
for source in catalog["sources"]:
    if args.source and source["key"] not in args.source:
        continue
    if source["state"] == "excluded_deprecated_notice":
        continue
    source_path = root / source["local_path"]
    suffix = source_path.suffix.lower()
    mime = {".pdf": "application/pdf", ".md": "text/markdown", ".txt": "text/plain"}.get(suffix)
    if mime is None:
        raise ValueError("Unsupported retained source format: " + source_path.name)
    data = source_path.read_bytes()
    if hashlib.sha256(data).hexdigest() != source["checksum"]:
        raise ValueError("Original checksum mismatch: " + source["key"])
    boundary = "keel-" + uuid.uuid4().hex
    parts = []
    for key in ("title", "publisher", "canonical_url", "document_version", "applicability", "domain_tags", "license_note"):
        value = json.dumps(source[key]) if key == "domain_tags" else source[key]
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{source["key"]}{suffix}"\r\nContent-Type: {mime}\r\n\r\n'.encode() + data + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    headers = {"Cookie": "keel_session=" + cookie, "X-CSRF-Token": csrf,
               "Idempotency-Key": "nvidia-acquisition-" + source["checksum"],
               "Content-Type": "multipart/form-data; boundary=" + boundary}
    with urlopen(Request(base + "/admin/ai/knowledge-sources", b"".join(parts), headers), timeout=180) as response:
        uploaded = json.load(response)
    if uploaded["state"] in ("uploaded", "scan_failed", "extraction_failed"):
        headers.update({"Content-Type": "application/json", "Idempotency-Key": "nvidia-scan-" + uploaded["source_id"] + "-" + str(uploaded["revision"])})
        body = json.dumps({"expected_revision": uploaded["revision"], "reason": "Explicit NVIDIA reference acquisition; scan and extract for human review."}).encode()
        with urlopen(Request(base + "/admin/ai/knowledge-sources/" + uploaded["source_id"] + "/ingest", body, headers), timeout=30) as response:
            uploaded = json.load(response)
    print(source["key"], uploaded["state"])
