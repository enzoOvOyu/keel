"""Publish project-adopted RA-11859 Ethernet reference configurations."""
from copy import deepcopy
from importlib import import_module
import hashlib
import json
from pathlib import Path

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
    spec = previous["specification"]
    ext = spec.setdefault("extensions", {})
    shell = [dict(template_paths=[p["template_path"] for p in data_ports], cooling_shell="finned_top")]
    add_shell = ext.get("port_module_requirements") != shell
    hardware_breakout = "https://networking-docs.nvidia.com/sn5000hw/Cable-Installation"
    available_paths = {p["template_path"] for p in data_ports}
    modes_by_path = {}
    for p in data_ports:
        path = p["template_path"]
        supported_modes = {m["mode_name"] for m in p.get("breakout_modes", [])}
        modes = [
            ("2x400G", 2, 400_000_000_000, []),
            ("4x200G", 4, 200_000_000_000, []),
        ]
        prefix, _, cage = path.rpartition("/")
        if cage.isdecimal() and int(cage) % 2 == 1:
            neighbor = f"{prefix}/{int(cage) + 1}"
            if neighbor in available_paths:
                modes.append(("8x100G", 8, 100_000_000_000, [neighbor]))
        modes_by_path[path] = [dict(mode_name=name, child_count=count, child_speed_bps=rate,
                                    requires_disabled_template_paths=disabled, source_software="NVIDIA Cumulus Linux")
                               for name, count, rate, disabled in modes if name not in supported_modes]
    add_breakout = any(modes_by_path.values())
    if not add_management and not add_breakout and not add_shell:
        continue
    allowed = {"field_path","source_url","source_title","source_revision","applicable_variant_id","captured_at","review_state","unit","conditions"}
    evidence = [{k:v for k,v in e.items() if k in allowed} for e in previous["source_evidence"]]
    for p in data_ports:
        modes = modes_by_path[p["template_path"]]
        if not modes:
            continue
        p.setdefault("breakout_modes", []).extend(modes)
        evidence.append(dict(
            field_path="port_templates." + p["template_path"] + ".breakout_modes", source_url=hardware_breakout,
            source_title="NVIDIA SN5000 Hardware User Manual · SN5600/5600D/5610 splitting options",
            source_revision="Splitter (Breakout) Cables and Adapters", applicable_variant_id=previous["variant_id"],
            captured_at="2026-12-10T00:00:00Z", review_state="pending_review"))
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
    if add_shell:
        schemas = list(api.items("/cmdb/model-extension-schemas"))
        old_schema = next(s for s in schemas if s["schema_id"] == spec["extension_schema_id"])
        definition = deepcopy(old_schema["definition"])
        definitions = json.loads(Path(__file__).with_name("catalog-component-extensions.json").read_text())
        requirement = next(row["definition"]["properties"]["port_module_requirements"]
                           for row in definitions if "port_module_requirements" in row["definition"]["properties"])
        definition["properties"]["port_module_requirements"] = requirement
        schema = next((s for s in schemas if s["definition"] == definition and s["catalog_scope"] == "global"), None)
        if schema is None:
            version = hashlib.sha256(json.dumps(definition, sort_keys=True).encode()).hexdigest()[:12]
            schema, _ = api.call("POST", "/cmdb/model-extension-schemas", dict(
                name="Spectrum switch optical cage requirements", version="2026.12." + version,
                catalog_scope="global", definition=definition, source_ref=source))
        spec["extension_schema_id"] = schema["schema_id"]
        ext["port_module_requirements"] = shell
        evidence.append(dict(field_path="specification.extensions.port_module_requirements", source_url=source,
                             source_title="RA-11859 Spectrum-X switching optics", source_revision="RA-11859-001 V3 · Table 1",
                             applicable_variant_id=previous["variant_id"], captured_at="2026-12-10T00:00:00Z",
                             review_state="pending_review"))
    content = {k:previous[k] for k in import_module("publish-spectrum-switches").TEMPLATES if previous.get(k)}
    rev,_ = api.call("POST",root+"/revisions",dict(**content,specification=previous["specification"],source_evidence=evidence,variant_id=previous["variant_id"],based_on_revision_id=previous["model_revision_id"],revision_label="Spectrum-X · 2×400G / 4×200G / 8×100G · RJ45 管理口",initial_state="candidate"))
    path=root+"/revisions/"+rev["model_revision_id"]
    for action in ("submit_review","publish"):
        _,etag=api.call("GET",path)
        api.call("POST",path+"/transitions",dict(action=action,confirmed=True,approve_evidence=True,reason="RA-11859-001 V3 计算网交换机模式"),etag)
