"""Publish the rack and tray heights shown on the NCP 1151654 sample elevation."""
from importlib import import_module
import json
from pathlib import Path

catalog = import_module("publish-spectrum-switches")
api = catalog.Catalog()
receipt_path = Path(__file__).with_name("spectrum6-rubin-publication.json")
receipt = json.loads(receipt_path.read_text())
configurations = {
    row["key"]: row for row in receipt["ncp_reference"]["configurations"]
}
evidence_fields = {
    "field_path", "source_url", "source_title", "source_revision",
    "applicable_variant_id", "captured_at", "review_state", "unit", "conditions",
}

def publish(key, label, field, height, members=None):
    row = configurations[key]
    model_id, variant_id = row["model_id"], row["variant_id"]
    path = "/cmdb/models/" + model_id
    entry = next(e for e in api.items("/cmdb/catalog", state="published", model_id=model_id)
                 if e["variant"]["variant_id"] == variant_id)
    old_id = entry["revision"]["model_revision_id"]
    old, _ = api.call("GET", f"{path}/revisions/{old_id}")
    specification = old["specification"]
    target = specification["infrastructure"] if field == "rack_height_u" else specification
    templates = {name: old[name] for name in catalog.TEMPLATES if old.get(name)}
    updated_members = []
    for member in templates.get("assembly_templates", []):
        updated = (members or {}).get(member["template_path"])
        if updated and member.get("model_revision_id") != updated:
            member["model_revision_id"] = updated
            updated_members.append(member["template_path"])
    if target.get(field) == height and not updated_members:
        return old_id
    target[field] = height
    source_path = f"specification.infrastructure.{field}" if field == "rack_height_u" else f"specification.{field}"
    evidence = [{k: v for k, v in item.items() if k in evidence_fields} for item in old["source_evidence"]]
    evidence.append(dict(
        field_path=source_path,
        source_url="https://partners.nvidia.com/DocumentDetails?DocID=1151654",
        source_title="Vera Rubin NVL72 NCP Reference Design · Sample Rack Elevations",
        source_revision="1151654 / 2026-08-12 / p. 38",
        applicable_variant_id=variant_id, captured_at="2026-12-10T00:00:00Z",
        review_state="pending_review", unit="U",
    ))
    rev, _ = api.call("POST", path + "/revisions", dict(
        **templates, specification=specification, source_evidence=evidence,
        variant_id=variant_id, based_on_revision_id=old_id,
        revision_label=label, initial_state="candidate",
    ))
    revision_id = rev["model_revision_id"]
    url = f"{path}/revisions/{revision_id}"
    for state, action in (("candidate", "submit_review"), ("pending_review", "publish")):
        current, etag = api.call("GET", url)
        if current["state"] == state:
            api.call("POST", url + "/transitions", dict(
                action=action, confirmed=True, approve_evidence=True,
                reason="NCP 1151654 p. 38 rack and tray height"),
                etag)
    row["elevation_based_on_revision_id"] = old_id
    row["model_revision_id"] = revision_id
    row["rack_elevation_source"] = "1151654 / 2026-08-12 / p. 38"
    print(key, revision_id, height)
    return revision_id

compute = publish("vera-rubin-nvl72-ncp-octal-compute-tray", "NCP 1151654 · 1U 计算托盘", "u_height", 1)
switch = publish("vera-rubin-nvl72-ncp-nvlink-switch-tray", "NCP 1151654 · 1U NVLink 交换托盘", "u_height", 1)
publish("vera-rubin-nvl72-ncp-octal-rack", "NCP 1151654 · 48U 参考整柜", "rack_height_u", 48,
        {"compute-trays": compute, "nvlink-switch-trays": switch})
receipt_path.write_text(json.dumps(receipt, ensure_ascii=False, indent=2) + "\n")
