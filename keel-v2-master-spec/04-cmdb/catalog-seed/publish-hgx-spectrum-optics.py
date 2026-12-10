"""Publish NVIDIA Ethernet optics and the ordered cable lengths used by HGX planning."""
from importlib import import_module

catalog = import_module("publish-spectrum-switches")
NVIDIA_DOCS = "https://networking-docs.nvidia.com"
SUPERPOD = "https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/components.html"
GIGABIT = 10**9
MPO = "MPO-12/APC"
NS_T = "https://docs.nvidia.com/networking/display/mms4x00-ns-t-800gbps-twin-port-osfp-2x400gb-s-single-mode-100m.pdf"


def publish(api, vendor, schemas, kind, name, label, specs, sources, family="NVIDIA LinkX", configuration_key=None):
    model = next((m for m in api.items("/cmdb/models", q=name, catalog_scope="global")
                  if m["model_name"] == name and m["manufacturer_id"] == vendor and m["model_type"] == kind), None)
    if model is None:
        model, _ = api.call("POST", "/cmdb/models", dict(
            manufacturer_id=vendor, model_name=name, model_type=kind, catalog_scope="global", product_family=family))
    root = f"/cmdb/models/{model['model_id']}"
    key = configuration_key or name.lower()
    variants = list(api.items(root + "/variants"))
    variant = next((v for v in variants if v["configuration_key"] == key), None)
    if variant is None and len(variants) == 1 and name.startswith("MFP7E10-"):
        variant = variants[0]
    if variant is None:
        variant, _ = api.call("POST", root + "/variants", dict(name=label, configuration_key=key, entity_scope=kind))
    vid = variant["variant_id"]
    revisions = [r for r in api.items(root + "/revisions") if r["variant_id"] == vid]
    revision = next((r for r in revisions if r["revision_label"] == label), None)
    if revision is None:
        extensions = dict(product_kind=kind, **specs)
        schema = next(s for s in schemas if extensions.keys() <= s["definition"].get("properties", {}).keys())
        evidence = [
            dict(field_path=f"specification.extensions.{key}", source_url=src, source_title=f"{family} · {name}",
                 source_revision=f"{family} product specification and ordering", applicable_variant_id=vid,
                 captured_at="2026-12-10T00:00:00Z", review_state="pending_review")
            for key in extensions for src in sources
        ]
        basis = next((e["revision"] for e in api.items("/cmdb/catalog", model_id=model["model_id"], state="published")
                      if e["variant"]["variant_id"] == vid), None)
        revision, _ = api.call("POST", root + "/revisions", dict(
            **({"based_on_revision_id": basis["model_revision_id"]} if basis else {}),
            variant_id=vid, revision_label=label, initial_state="candidate",
            specification=dict(extension_schema_id=schema["schema_id"], extensions=extensions), source_evidence=evidence))
    path = f"{root}/revisions/{revision['model_revision_id']}"
    for state, action in (("candidate", "submit_review"), ("pending_review", "publish")):
        current, etag = api.call("GET", path)
        if current["state"] == state:
            api.call("POST", path + "/transitions", dict(
                action=action, confirmed=True, approve_evidence=True, reason="HGX Spectrum-X · reviewed vendor specification"), etag)
    actual, _ = api.call("GET", path)
    assert actual["state"] == "published"
    print(name, actual["model_revision_id"], flush=True)
    return actual["model_revision_id"]


def main():
    api = catalog.Catalog()
    vendor = next(m["manufacturer_id"] for m in api.items("/cmdb/manufacturers") if m["name"] == "NVIDIA")
    schemas = sorted((s for s in api.items("/cmdb/model-extension-schemas") if s["catalog_scope"] == "global"),
                     key=lambda s: len(s["definition"].get("properties", {})), reverse=True)
    optics = [
        ("MMA4Z00-NS-T", "980-9I510-F4NS00", "800gmma4z00nst", "OSFP", 2, "finned_top", "multimode", 850, 50, "400GBASE-SR4"),
        ("MMA1Z00-NS400-T", "980-9I693-F4NS00", "mma1z00ns400t", "QSFP112", 1, "flat_top", "multimode", 850, 50, "400GBASE-SR4"),
        ("MMS4X00-NS-T", "980-9I30H-F4NM00", "", "OSFP", 2, "finned_top", "single_mode", 1310, 100, "400GBASE-DR4"),
    ]
    ids = {}
    for name, part, route, cage, channels, shell, mode, nm, reach, standard in optics:
        specs = dict(manufacturer_part_number=part, legacy_opn=name, electrical_connector=cage,
                     optical_connector=f"2x {MPO}" if channels == 2 else MPO,
                     aggregate_speed_bps=400 * GIGABIT * channels, optical_port_count=channels,
                     per_optical_port_speed_bps=400 * GIGABIT, cooling_shell=shell, fiber_mode=mode,
                     wavelength_nm=nm, reach_m=reach, standard=standard, active_fiber_count=8, protocols=["Ethernet"])
        ids[name] = publish(api, vendor, schemas, "optic", name, f"{cage} · {channels}×400GbE · {standard} · {reach} m" + (" · finned" if not route else ""), specs,
                            [f"{NVIDIA_DOCS}/{route}" if route else NS_T, SUPERPOD])
    for length in (3, 5, 7, 10, 15, 20, 25, 30, 35, 40):
        grade = "OM3" if length <= 30 else "OM4"
        name = f"MFP7E10-N{length:03}"
        specs = dict(manufacturer_part_number=name, cable_topology="point_to_point", cable_construction="passive_fiber",
                     connector_a=MPO, connector_b=MPO, fiber_mode="multimode", fiber_grade=grade,
                     length_m=length, fiber_count=8, active_fiber_count=8, polarity="Type-B crossover")
        publish(api, vendor, schemas, "cable", name, f"{grade} · MPO12/APC Type-B · {length} m", specs,
                [f"{NVIDIA_DOCS}/mfp7e10nxxx/ordering-information", f"{NVIDIA_DOCS}/mfp7e10nxxx/specifications"])
    for length in (3, 5, 7, 10, 15, 20, 30, 50):
        grade = "OM3" if length <= 30 else "OM4"
        name = f"MFP7E20-N{length:03}"
        specs = dict(manufacturer_part_number=name, cable_topology="splitter", cable_construction="passive_fiber",
                     connector_a=MPO, connector_b=f"2x {MPO}", fiber_mode="multimode", fiber_grade=grade,
                     length_m=length, fiber_count=8, active_fiber_count=8, polarity="Type-B crossover",
                     fanout_location="source", fanout_offset_m=0.2, branch_count=2, branch_speed_bps=200 * GIGABIT, qualified_compatibility=[dict(
                         device_family="MMA4Z00-NS-T / MMA1Z00-NS400-T",
                         software_context="400GbE MPO output to two 200GbE electrical ports",
                         restriction="两端按 200GbE PAM4 模式运行，线缆使用原厂 APC 交叉芯序。",
                         source_url=f"{NVIDIA_DOCS}/mma1z00ns400t/overview")],
                     optical_splitter_profile=dict(
                         source_optic_revision_id=ids["MMA4Z00-NS-T"], branch_optic_revision_id=ids["MMA1Z00-NS400-T"],
                         max_reach_m=30 if grade == "OM3" else 50))
        publish(api, vendor, schemas, "cable", name, f"{grade} · 400G 到 2×200G · {length} m", specs,
                [f"{NVIDIA_DOCS}/mfp7e20nxxx/ordering-information", f"{NVIDIA_DOCS}/mfp7e20nxxx/specifications", f"{NVIDIA_DOCS}/mma1z00ns400t/overview"])


if __name__ == "__main__":
    main()
