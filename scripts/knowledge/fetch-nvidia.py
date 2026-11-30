#!/usr/bin/env python3
"""Fetch only the explicitly curated official NVIDIA URLs; no link traversal.
Original bytes remain outside Git. A changed upstream file becomes a new hash/path
and loses any prior scan/version confirmation. This never approves a source.
"""
import argparse
import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urlparse
from urllib.request import Request, urlopen

root = Path(__file__).resolve().parents[2]
manifest = root / "docs/knowledge/nvidia-source-manifest.json"
catalog = json.loads(manifest.read_text())
allowed = {"docs.nvidia.com", "networking-docs.nvidia.com", "www.nvidia.com", "dam-cdn.nvd.orangelogic.com"}
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--check-updates", action="store_true", help="Compare current official documents without replacing reviewed originals")
parser.add_argument("--source", action="append", choices=[s["key"] for s in catalog["sources"]],
                    help="Limit to a curated source key. Repeat for more than one.")
args = parser.parse_args()
changed = False
for source in catalog["sources"]:
    if args.source and source["key"] not in args.source:
        continue
    if source["state"] == "excluded_deprecated_notice":
        continue
    existing = root / source["local_path"]
    if not args.check_updates and existing.exists() and hashlib.sha256(existing.read_bytes()).hexdigest() == source["checksum"]:
        print(source["key"], "verified local original")
        continue
    html = bool(source.get("original_checksum"))
    if html and not args.check_updates:
        print(source["key"], "HTML acquisition uses export-reference-pages.cjs")
        continue
    url = source.get("resolved_url", source["canonical_url"])
    if urlparse(url).scheme != "https" or urlparse(url).hostname not in allowed:
        raise ValueError("Not a curated NVIDIA source")
    with urlopen(Request(url, headers={"User-Agent": "Keel-Reference-Acquisition/1.0"}), timeout=120) as response:
        if urlparse(response.url).scheme != "https" or urlparse(response.url).hostname not in allowed:
            raise ValueError("Unexpected download host")
        media_type = response.headers.get_content_type()
        data = response.read((64 << 20) + 1)
    if len(data) > 64 << 20:
        raise ValueError("Expected a document no larger than 64 MB")
    if (html and media_type != "text/html") or (not html and not data.startswith(b"%PDF-")):
        raise ValueError(f"Unexpected document type for {source['key']}: {media_type}")
    digest = hashlib.sha256(data).hexdigest()
    if args.check_updates:
        differs = digest != (source["original_checksum"] if html else source["checksum"])
        changed |= differs
        print(source["key"], "upstream changed; review required" if differs else "unchanged", digest)
        continue
    destination = root / "var/knowledge-sources/nvidia" / f"{source['key']}-{digest[:12]}.pdf"
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_bytes(data)
    if digest != source["checksum"]:
        source["document_version"] = "unverified: upstream revision changed; review original"
        source.pop("version_evidence", None)
    for key in ("scanned_at", "scan_engine"):
        source.pop(key, None)
    source.update(local_path=str(destination.relative_to(root)), checksum=digest,
                  size_bytes=len(data), state="downloaded_unscanned", approval_state="not_reviewed",
                  acquired_at=datetime.now(timezone.utc).isoformat())
    manifest.write_text(json.dumps(catalog, ensure_ascii=False, indent=2) + "\n")
    print(source["key"], "downloaded; scan and human review required")

if changed:
    raise SystemExit(2)
