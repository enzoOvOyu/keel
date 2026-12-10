"""Publish RA-11859 table 1 optics and separately orderable OM4 cable lengths."""
from importlib import import_module

Catalog = import_module("publish-spectrum-switches").Catalog
optic_source = "https://docs.nvidia.com/networking/display/400g100gpam4ovdev/nvidia-quantum%2C-spectrum%2C-and-linkx-product-lines"
fiber_source = "https://docs.nvidia.com/networking/display/nvidia-mma1z00-ns400-400gb-s-single-port-qsfp112-multimode-sr4-transceivers-product-specifications.pdf"
schemas = {"optic": "d09aa3ce-c046-4b5d-9788-1bf7d83ffa2e", "cable": "a06424ca-375f-4216-8d5b-bd54fc7adae7"}


def configurations():
    port = "MPO-12/APC"
    common = dict(fiber_mode="multimode", polarity="Type-B crossover", active_fiber_count=8)
    for sku, part, connector, count, shell in [
        ("MMA1Z00-NS400", "980-9I693-00NS00", "QSFP112", 1, "flat_top"),
        ("MMA4Z00-NS", "980-9I510-00NS00", "OSFP", 2, "finned_top"),
    ]:
        fields = dict(common, manufacturer_part_number=part, electrical_connector=connector,
                      optical_connector=port if count == 1 else "2x "+port, optical_port_count=count,
                      aggregate_speed_bps=count*400_000_000_000, per_optical_port_speed_bps=400_000_000_000,
                      cooling_shell=shell, reach_m=50, wavelength_nm=850, standard="400GBASE-SR4",
                      protocols=["Ethernet", "InfiniBand"])
        yield "optic", sku, f"{count}×400G SR4 · {connector} · OM4", fields, optic_source
    for length in [3, 5, 7, 10, 15, 20, 30, 50]:
        sku = f"MFP7E10-N{length:03d}"
        fields = dict(common, cable_construction="passive_fiber", cable_topology="point_to_point",
                      connector_a=port, connector_b=port, length_m=length)
        yield "cable", sku, f"OM4 · MPO-12/APC · {length} m", fields, fiber_source


def main():
    api = Catalog()
    vendor = next(m["manufacturer_id"] for m in api.items("/cmdb/manufacturers") if m["name"] == "NVIDIA")
    for kind, sku, label, fields, source in configurations():
        model = next((m for m in api.items("/cmdb/models", q=sku, catalog_scope="global")
                      if m["model_name"] == sku and m["manufacturer_id"] == vendor), None)
        if not model:
            model, _ = api.call("POST", "/cmdb/models", dict(manufacturer_id=vendor, model_name=sku, model_type=kind, catalog_scope="global"))
        root = "/cmdb/models/" + model["model_id"]
        variant = next((v for v in api.items(root+"/variants") if v["configuration_key"] == sku.lower()), None)
        if not variant:
            variant, _ = api.call("POST", root+"/variants", dict(configuration_key=sku.lower(), name=label, entity_scope=kind))
        vid = variant["variant_id"]
        revision = next((r for r in api.items(root+"/revisions") if r["variant_id"] == vid and r["specification"].get("extensions") == fields), None)
        if not revision:
            evidence = [dict(field_path="specification.extensions."+k, source_url=source,
                             source_title=sku+" · NVIDIA LinkX product specifications", source_revision="RA-11859-001 V3 / Table 1",
                             applicable_variant_id=vid, captured_at="2026-12-10T00:00:00Z", review_state="pending_review") for k in fields]
            revision, _ = api.call("POST", root+"/revisions", dict(variant_id=vid, revision_label=label+" · MMF", initial_state="candidate",
                                   specification=dict(extension_schema_id=schemas[kind], extensions=fields), source_evidence=evidence))
        path = root+"/revisions/"+revision["model_revision_id"]
        for state, action in [("candidate","submit_review"), ("pending_review","publish")]:
            current, etag = api.call("GET", path)
            if current["state"] == state:
                api.call("POST", path+"/transitions", dict(action=action, confirmed=True, approve_evidence=True, reason="RA-11859 V3 表 1 与 LinkX 产品规格"), etag)
        print(sku, api.call("GET", path)[0]["state"])


if __name__ == "__main__":
    main()
