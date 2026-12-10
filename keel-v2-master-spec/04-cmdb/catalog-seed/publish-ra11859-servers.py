"""Publish project-adopted RA-11859 Ethernet reference configurations."""
from importlib import import_module
import json

api = import_module("publish-spectrum-switches").Catalog()
vendor = next(x["manufacturer_id"] for x in api.items("/cmdb/manufacturers") if x["name"] == "NVIDIA")
source = "https://partners.nvidia.com/#RA-11859-001"
bindings = {}
for gpu in ("H100", "H200", "B200"):
    name = f"NVIDIA HGX {gpu} NVL8"
    model = next((m for m in api.items("/cmdb/models", q=name) if m["model_name"] == name), None)
    if not model:
        model, _ = api.call("POST", "/cmdb/models", dict(manufacturer_id=vendor, model_name=name, model_type="server", catalog_scope="global", product_family=f"HGX {gpu}", description="Keel 项目采用的网络参考配置；OEM 机箱、电力与现场装配由实际 SKU 确定。"))
    root = "/cmdb/models/" + model["model_id"]
    key = "ra11859-v3-b3140h-b3220"
    variant = next((v for v in api.items(root+"/variants") if v["configuration_key"] == key), None)
    if not variant:
        variant, _ = api.call("POST",root+"/variants",dict(name="8 × B3140H + B3220",entity_scope="server_system",configuration_key=key))
    variant_id = variant["variant_id"]
    label = "Spectrum-X · 8×400G + 2×200G · RA-11859 V3 网络配置"
    revision = next((r for r in api.items(root+"/revisions") if r["variant_id"]==variant_id and r["revision_label"]==label),None)
    if not revision:
        def port(path, name, connector, speed):
            return dict(template_path=path,name=name,port_kind="ethernet",connector=connector,supported_speed_bps=[speed*10**9])
        ports = [port(f"cluster/QSFP112-{i}",f"B3140H {i} P1","QSFP112",400) for i in range(1,9)]
        ports += [port(f"storage-inband/BF3-P{i}",f"B3220 P{i}","QSFP112",200) for i in (1,2)]
        ports += [port("oob/management/"+k,n,"RJ45",1) for k,n in (("host","Host BMC"),("bluefield","B3220 BMC"))]
        evidence = [dict(field_path=field, source_url=source,source_title="RA-11859-001 V3 · Keel adopted Ethernet node profile",source_revision="V3 · PDF 7, 9–11",applicable_variant_id=variant_id,captured_at="2026-12-10T00:00:00Z",review_state="pending_review") for field in ["specification.infrastructure.category","specification.infrastructure.compute_platform"]+["port_templates."+p["template_path"] for p in ports]]
        revision,_=api.call("POST",root+"/revisions",dict(variant_id=variant_id,revision_label=label,initial_state="candidate",specification=dict(infrastructure=dict(schema_version="cmdb.infrastructure.v1",category="server",compute_platform=gpu.lower())),port_templates=ports,source_evidence=evidence))
    path=root+"/revisions/"+revision["model_revision_id"]
    for state, action in (("candidate","submit_review"),("pending_review","publish")):
        current,etag=api.call("GET",path)
        if current["state"]==state:
            api.call("POST",path+"/transitions",dict(action=action,confirmed=True,approve_evidence=True,reason="发布项目采用的 Spectrum-X 网络配置"),etag)
    bindings[gpu.lower()]=[model["model_id"],variant_id,revision["model_revision_id"]]
print(json.dumps(bindings))

# Table 1 uses both 400G channels of each SN5600 data cage.
switch = next(m for m in api.items("/cmdb/models", q="SN5600") if m["model_name"] == "NVIDIA SN5600")
root = "/cmdb/models/" + switch["model_id"]
for entry in api.items("/cmdb/catalog", state="published", model_id=switch["model_id"]):
    previous = api.call("GET", root+"/revisions/"+entry["revision"]["model_revision_id"])[0]
    data_ports = [p for p in previous["port_templates"] if p.get("connector") == "OSFP"]
    if len(data_ports) != 64:
        continue
    management_path = "oob/management/mgt"
    add_management = not any(p["template_path"] == management_path for p in previous["port_templates"])
    add_breakout = any(not any(m["mode_name"] == "2x400G" for m in p.get("breakout_modes", [])) for p in data_ports)
    if not add_management and not add_breakout:
        continue
    allowed = {"field_path","source_url","source_title","source_revision","applicable_variant_id","captured_at","review_state","unit","conditions"}
    evidence = [{k:v for k,v in e.items() if k in allowed} for e in previous["source_evidence"]]
    for p in data_ports:
        if not any(m["mode_name"]=="2x400G" for m in p.get("breakout_modes",[])):
            p.setdefault("breakout_modes",[]).append(dict(mode_name="2x400G",child_count=2,child_speed_bps=400000000000,requires_disabled_template_paths=[],source_software="RA-11859-001 V3"))
            evidence.append(dict(field_path="port_templates."+p["template_path"]+".breakout_modes",source_url=source,source_title="Compute fabric SN5600 operating mode",source_revision="RA-11859-001 V3 · Table 1",applicable_variant_id=previous["variant_id"],captured_at="2026-12-10T00:00:00Z",review_state="pending_review"))
    if add_management:
        previous["port_templates"].append(dict(
            template_path=management_path, name="MGT", port_kind="ethernet",
            connector="RJ45", supported_speed_bps=[10_000_000, 100_000_000, 1_000_000_000]))
        evidence.append(dict(
            field_path="port_templates." + management_path,
            source_url="https://docs.nvidia.com/nvidia-spectrum-4-sn5000-2u-switch-systems-hardware-user-manual.pdf",
            source_title="NVIDIA Spectrum-4 SN5000 hardware manual · Ethernet management interface",
            source_revision="Interfaces · Management (Ethernet)",
            applicable_variant_id=previous["variant_id"], captured_at="2026-12-10T00:00:00Z",
            review_state="pending_review"))
    content = {k:previous[k] for k in import_module("publish-spectrum-switches").TEMPLATES if previous.get(k)}
    rev,_ = api.call("POST",root+"/revisions",dict(**content,specification=previous["specification"],source_evidence=evidence,variant_id=previous["variant_id"],based_on_revision_id=previous["model_revision_id"],revision_label="Spectrum-X · 64×800G / 128×400G · RJ45 管理口",initial_state="candidate"))
    path=root+"/revisions/"+rev["model_revision_id"]
    for action in ("submit_review","publish"):
        _,etag=api.call("GET",path)
        api.call("POST",path+"/transitions",dict(action=action,confirmed=True,approve_evidence=True,reason="RA-11859-001 V3 计算网交换机模式"),etag)
