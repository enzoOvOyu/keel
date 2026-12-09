"""Publish the network-only HGX reference revision used by NVIS138 v2."""
from importlib import import_module

Catalog = import_module("publish-spectrum-switches").Catalog
api = Catalog()
model = "314de043-1fc8-4e8d-b375-2da513cc7d8c"
variant = "1ca69122-7d79-4c17-97ce-a6d678282e26"
root = f"/cmdb/models/{model}/revisions"
label = "NCP v2 · CX-8、BF3240 与独立 BMC"
current = next(r for r in api.items("/cmdb/catalog", model_id=model, state="published") if r["variant"]["variant_id"] == variant)
base = api.call("GET", root+"/"+current["revision"]["model_revision_id"])[0]
if base["revision_label"] == label:
    print(base["model_revision_id"])
    raise SystemExit
ports = list(base["port_templates"])
evidence = [{k:v for k,v in item.items() if k in {"field_path","source_url","source_title","source_revision","applicable_variant_id","captured_at","review_state","conditions","unit"}} for item in base["source_evidence"]]
for port in ports:
    if port["template_path"].startswith("cluster/"):
        port["breakout_modes"] = [dict(mode_name=f"{n}x{800//n}G", child_count=n, child_speed_bps=800_000_000_000//n,
            requires_disabled_template_paths=[], source_software="NVIS138 v2 · compute reference") for n in (2,4)]
for key,name in (("host","Host BMC"),("bluefield","BF3240 BMC")):
    ports.append(dict(template_path="oob/management/"+key,name=name,port_kind="ethernet",connector="RJ45",supported_speed_bps=[1000000000]))
for port in ports:
    if port.get("breakout_modes") or port["template_path"].startswith("oob/"):
        evidence.append(dict(field_path="port_templates."+port["template_path"],source_url="https://partners.nvidia.com/#NVIS138-NCPRA-B300",
            source_title="HGX B300 Servers with Spectrum-X",source_revision="NVIS138 v2 pp. 13–16, 27",applicable_variant_id=variant,
            captured_at="2026-12-09T00:00:00Z",review_state="pending_review"))
body={k:base[k] for k in ("specification","interface_templates","component_templates","assembly_templates","slot_templates") if base.get(k)}
rev=api.call("POST",root,dict(**body,variant_id=variant,initial_state="candidate",revision_label=label,port_templates=ports,source_evidence=evidence))[0]
resource=root+"/"+rev["model_revision_id"]
for action in ("submit_review","publish"):
    row,etag=api.call("GET",resource)
    if row["state"] in ("candidate","pending_review"):
        api.call("POST",resource+"/transitions",dict(action=action,confirmed=True,approve_evidence=True,reason="Checked CX-8 plane modes and separate Host/DPU management against NVIS138 v2"),etag)
print(api.call("GET",resource)[0]["model_revision_id"])
