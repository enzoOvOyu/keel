"""Publish the Supermicro B200 Gold Series SKU for the documented RA-11859 NIC build."""
from copy import deepcopy
from importlib import import_module

catalog = import_module("publish-spectrum-switches")
api = catalog.Catalog()
name = "NVIDIA HGX B200 NVL8"
sku = "SYS-A22GA-NBRT-G1"
model = next(m for m in api.items("/cmdb/models", q=name) if m["model_name"] == name)
root = "/cmdb/models/" + model["model_id"]
variants = list(api.items(root + "/variants"))
variant = next((v for v in variants if v["configuration_key"] == sku.lower()), None)
if variant is None:
    variant, _ = api.call("POST", root + "/variants", dict(
        name=f"Supermicro {sku} · 8 × B3140H + B3220",
        configuration_key=sku.lower(), entity_scope="server_system",
    ))
variant_id = variant["variant_id"]
label = "Supermicro Gold Series · 10U · 最大 13.4 kW · Spectrum-X"
existing = next((r for r in api.items(root + "/revisions")
                 if r["variant_id"] == variant_id and r["revision_label"] == label), None)
if existing is None:
    reference_id = next(v["variant_id"] for v in variants if v["configuration_key"] == "ra11859-v3-b3140h-b3220")
    entry = next(e for e in api.items("/cmdb/catalog", state="published", model_id=model["model_id"])
                 if e["variant"]["variant_id"] == reference_id)
    old_id = entry["revision"]["model_revision_id"]
    old, _ = api.call("GET", f"{root}/revisions/{old_id}")
    spec = deepcopy(old["specification"])
    spec.update(u_height=10, width_mm=438.8, height_mm=449, depth_mm=843.28)
    spec["infrastructure"].update(maximum_power_w=13400, power_condition=f"{sku} · Node Max Power Draw (Full Load)")
    hardware = "https://www.supermicro.com/support/manuals/product/system/sys-a22ga-nbrt/Content/introduction/overview-sys-a22ga-nbrt.htm"
    build = "https://www.supermicro.com/datasheet/Datasheet_Supermicro_NVIDIA_AI_Factories_HGX.pdf"
    nics = "https://networking-docs.nvidia.com/bf3dpu/specifications"
    evidence = []

    def cite(field, url, section):
        evidence.append(dict(field_path=field, source_url=url, source_title="Supermicro HGX B200 Gold Series and NVIDIA BlueField-3",
                             source_revision=section, applicable_variant_id=variant_id,
                             captured_at="2026-12-10T00:00:00Z", review_state="pending_review"))

    for field in ("u_height", "width_mm", "height_mm", "depth_mm"):
        cite(f"specification.{field}", hardware, "SYS-A22GA-NBRT · System Features / Form Factor")
    for field in ("maximum_power_w", "power_condition", "category", "compute_platform"):
        cite(f"specification.infrastructure.{field}", build, "SYS-A22GA-NBRT-G1 · NVIDIA-Certified Systems")
    ports = deepcopy(old["port_templates"])
    for port in ports:
        path = port["template_path"]
        cite("port_templates." + path, hardware if path.startswith("oob/") else nics,
             "System Features / I/O Ports" if path.startswith("oob/") else
             "BlueField-3 specifications: B3140H and B3220; exact adapters specified in Gold Series build")
    existing, _ = api.call("POST", root + "/revisions", dict(
        variant_id=variant_id, based_on_revision_id=old_id, revision_label=label, initial_state="candidate",
        specification=spec, port_templates=ports, source_evidence=evidence,
    ))

revision_id = existing["model_revision_id"]
url = f"{root}/revisions/{revision_id}"
for state, action in (("candidate", "submit_review"), ("pending_review", "publish")):
    current, etag = api.call("GET", url)
    if current["state"] == state:
        api.call("POST", url + "/transitions", dict(
            action=action, confirmed=True, approve_evidence=True, reason=f"Publish exact {sku} planning configuration",
        ), etag)
actual, _ = api.call("GET", url)
assert actual["state"] == "published"
print(variant_id, revision_id)
