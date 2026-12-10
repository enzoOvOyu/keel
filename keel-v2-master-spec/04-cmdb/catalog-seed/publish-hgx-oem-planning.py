"""Publish verified Supermicro chassis configurations for the HGX NCP network profiles."""
from copy import deepcopy
from importlib import import_module
from pathlib import Path
import hashlib
import json

catalog = import_module("publish-spectrum-switches")
CERTIFIED = "https://docs.nvidia.com/certification-technology/certified-systems/nvidia-certified-systems"
B300_MANUAL = ("https://www.supermicro.com/en/support/manuals/product/system/sys-422gs-nb3rt-lcc/"
               "Content/appendix/system-specifications-sys-422gs-nb3rt-lcc.htm")
HOPPER_SPEC = "https://www.supermicro.com/en/products/system/GPU/8U/SYS-821GE-TNHR"
TEMPLATE_EVIDENCE_FIELDS = {
    "field_path", "source_url", "source_title", "source_revision", "captured_at", "review_state", "unit", "conditions"
}


def publish(api, schemas, power_schema, gpu, sku, reference_key, rack_units, budget_w, calculation, hardware, adapters):
    name = f"NVIDIA HGX {gpu} NVL8"
    model = next(m for m in api.items("/cmdb/models", q=name, catalog_scope="global") if m["model_name"] == name)
    root = "/cmdb/models/" + model["model_id"]
    variants = {v["configuration_key"]: v for v in api.items(root + "/variants")}
    variant = variants.get(sku.lower())
    if variant is None:
        variant, _ = api.call("POST", root + "/variants", dict(
            name=f"Supermicro {sku} · {adapters}", configuration_key=sku.lower(), entity_scope="server_system"))
    variant_id = variant["variant_id"]
    budget_kw = f"{budget_w / 1000:g}"
    label = f"Supermicro {sku} · {rack_units}U · 规划功耗 {budget_kw} kW"
    current = next((r for r in api.items(root + "/revisions")
                    if r["variant_id"] == variant_id and r["revision_label"] == label), None)
    if current is None:
        reference_id = variants[reference_key]["variant_id"]
        entry = next(e for e in api.items("/cmdb/catalog", model_id=model["model_id"], state="published")
                     if e["variant"]["variant_id"] == reference_id)
        reference_id = entry["revision"]["model_revision_id"]
        base, _ = api.call("GET", f"{root}/revisions/{reference_id}")
        spec = deepcopy(base["specification"])
        definition = deepcopy(schemas[spec["extension_schema_id"]]["definition"]) if spec.get("extension_schema_id") else {
            "type": "object", "additionalProperties": False, "properties": {},
        }
        definition["properties"].update(
            manufacturer_part_number={"type": "string", "minLength": 1}, power_profiles=power_schema)
        schema = next((s for s in schemas.values() if s["catalog_scope"] == "global" and s["definition"] == definition), None)
        if schema is None:
            version = hashlib.sha256(json.dumps(definition, sort_keys=True).encode()).hexdigest()[:12]
            schema, _ = api.call("POST", "/cmdb/model-extension-schemas", dict(
                name="HGX OEM planning configuration", version=f"2026.12.{version}",
                catalog_scope="global", definition=definition, source_ref=CERTIFIED))
            schemas[schema["schema_id"]] = schema
        spec.update(u_height=rack_units, extension_schema_id=schema["schema_id"])
        spec.setdefault("extensions", {}).update(
            manufacturer_part_number=sku,
            power_profiles=[dict(basis="approximate", power_w=budget_w, condition=calculation)])
        if gpu == "B300":
            spec.update(width_mm=448, height_mm=174, depth_mm=982)
        evidence = [
            {**{k: v for k, v in row.items() if k in TEMPLATE_EVIDENCE_FIELDS}, "applicable_variant_id": variant_id}
            for row in base.get("source_evidence", [])
        ]

        def cite(field, url, section):
            evidence.append(dict(
                field_path=f"specification.{field}", source_url=url, source_title=f"Supermicro {sku}",
                source_revision=section, applicable_variant_id=variant_id,
                captured_at="2026-12-10T00:00:00Z", review_state="pending_review"))

        cite("u_height", hardware, "System specifications / Form factor")
        if gpu == "B300":
            for field in ("width_mm", "height_mm", "depth_mm"):
                cite(field, hardware, "System specifications / Chassis Dimensions")
        cite("extensions.manufacturer_part_number", CERTIFIED, "NVIDIA-Certified Systems / HGX exact adapter configuration")
        cite("extensions.power_profiles", hardware, "Power supply ratings, redundancy and conversion efficiency")
        current, _ = api.call("POST", root + "/revisions", dict(
            **{k: base[k] for k in catalog.TEMPLATES if base.get(k)}, variant_id=variant_id,
            based_on_revision_id=reference_id, revision_label=label, initial_state="candidate",
            specification=spec, source_evidence=evidence))

    path = f"{root}/revisions/{current['model_revision_id']}"
    for state, action in (("candidate", "submit_review"), ("pending_review", "publish")):
        current, etag = api.call("GET", path)
        if current["state"] == state:
            api.call("POST", path + "/transitions", dict(
                action=action, confirmed=True, approve_evidence=True, reason=f"Publish exact {sku} planning configuration"), etag)
    actual, _ = api.call("GET", path)
    assert actual["state"] == "published"
    print(gpu, variant_id, actual["model_revision_id"], flush=True)


def main():
    api = catalog.Catalog()
    schemas = {s["schema_id"]: s for s in api.items("/cmdb/model-extension-schemas")}
    extensions = json.loads(Path(__file__).with_name("catalog-component-extensions.json").read_text())
    power_schema = next(row["definition"]["properties"]["power_profiles"] for row in extensions
                        if "power_profiles" in row["definition"]["properties"])
    for gpu in ("H100", "H200"):
        publish(api, schemas, power_schema, gpu, "SYS-821GE-TNHR", "ra11859-v3-b3140h-b3220", 8, 12500,
                "工程供电预算：4 个承载电源 × 3000 W ÷ 96%；原厂未公布该配置整机最大输入功率。",
                HOPPER_SPEC, "8 × B3140H + B3220")
    publish(api, schemas, power_schema, "B300", "SYS-422GS-NB3RT-LCC", "nvis138-hgx-b300-ncp-spx-v2", 4, 13750,
            "工程供电预算：239–240 V 档，2 个承载电源 × 6600 W ÷ 96%；原厂未公布该配置整机最大输入功率。",
            B300_MANUAL, "8 × CX-8 + BF3240")


if __name__ == "__main__":
    main()
