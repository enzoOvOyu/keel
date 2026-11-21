#!/usr/bin/env python3
"""Publish explicitly approved originals through the RAGFlow 1.0 REST API."""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path

import requests

DOMAINS = {
    "gpu-platform": "manual",
    "network-infrastructure": "manual",
    "device-specifications": "manual",
    "engineering-standards": "manual",
    "engineering-cases": "table",
}


def publish(args):
    manifest = args.manifest.resolve()
    entries = json.loads(manifest.read_text())
    session = requests.Session()
    session.headers["Authorization"] = "Bearer " + os.environ["KEEL_RAGFLOW_API_KEY"]
    base = os.environ["KEEL_RAGFLOW_URL"].rstrip("/") + "/api/v1"

    def call(method, path, **kwargs):
        response = session.request(method, base + path, timeout=(5, 90), allow_redirects=False, **kwargs)
        response.raise_for_status()
        message = response.json()
        if message["code"] != 0:
            raise RuntimeError(f"{method} {path}: RAGFlow code {message['code']}")
        return message.get("data")

    datasets = {}
    seen = set()
    for entry in entries:
        domain = entry["domain"]
        metadata = entry["metadata"]
        path = (manifest.parent / entry["file"]).resolve()
        if domain not in DOMAINS or metadata.get("approval_status") != "approved" or not path.is_relative_to(manifest.parent):
            raise ValueError("manifest must contain approved originals in supported domains")
        with path.open("rb") as source:
            digest = hashlib.file_digest(source, "sha256").hexdigest()
        if digest != entry["sha256"]:
            raise ValueError(f"checksum mismatch: {path.name}")
        key = (domain, digest)
        if key in seen:
            continue
        seen.add(key)

        if domain not in datasets:
            matches = call("GET", "/datasets", params={"name": domain})
            matches = [item for item in matches if item["name"] == domain]
            if len(matches) > 1:
                raise ValueError(f"dataset name is ambiguous: {domain}")
            if matches:
                dataset = matches[0]
                if dataset.get("embedding_model") and dataset["embedding_model"] != args.embedding:
                    raise ValueError(f"embedding model differs for {domain}")
            else:
                dataset = call("POST", "/datasets", json={
                    "name": domain, "embedding_model": args.embedding, "parse_type": 1,
                    "parser_id": DOMAINS[domain], "permission": "me",
                })
            datasets[domain] = dataset["id"]
        endpoint = "/datasets/" + datasets[domain]
        # Version and full content hash preserve idempotency and published history.
        version_key = hashlib.sha256(args.version.encode()).hexdigest()[:12]
        title = re.sub(r"[^\w .-]+", "_", metadata.get("title", "Reference"))[:64].strip(" .")
        indexed_name = f"{title or 'Reference'}--{digest}-{version_key}{path.suffix}"
        # In RAGFlow 1.0, `name` means an exact existing document and
        # produces an ownership error before the first upload.
        documents = call("GET", endpoint + "/documents", params={"keywords": indexed_name})["docs"]
        documents = [item for item in documents if item["name"] == indexed_name]
        if len(documents) > 1:
            raise ValueError(f"document name is ambiguous: {indexed_name}")
        if documents:
            document = documents[0]
        else:
            with path.open("rb") as source:
                [document] = call("POST", endpoint + "/documents", params={"type": "local"},
                                  files={"file": (indexed_name, source)})
        document_id = document["id"]
        desired_metadata = {**metadata, "effective_version": args.version,
                            "content_hash": digest, "keel_source_revision_id": entry["source_revision_id"]}
        current_metadata = document.get("meta_fields") or {}
        if any(current_metadata.get(field) != value for field, value in desired_metadata.items()):
            call("PATCH", endpoint + "/documents/" + document_id,
                 json={"meta_fields": {**current_metadata, **desired_metadata}})
        state = str(document.get("ingestion_status") or document.get("run") or "UNSTART").upper()
        if state in {"UNSTART", "0", "FAIL", "FAILED", "4", "STOPPED", "CANCEL", "CANCELLED", "2"}:
            call("POST", endpoint + "/chunks", json={"document_ids": [document_id]})
        print(json.dumps({"domain": domain, "dataset_id": datasets[domain], "document_id": document_id,
                          "previous_parse_state": state, "source_revision_id": entry["source_revision_id"]}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("manifest", type=Path)
    parser.add_argument("--version", required=True)
    parser.add_argument("--embedding", required=True)
    publish(parser.parse_args())
