"""Publish the documented 40 m OS2 MPO trunk for intermediate tray routes."""
from importlib import import_module

publisher = import_module("publish-hgx-spectrum-optics")
api = publisher.catalog.Catalog()
manufacturer = next(m for m in api.items("/cmdb/manufacturers") if m["name"] == "NVIDIA")
schemas = [s for s in api.items("/cmdb/model-extension-schemas") if s["catalog_scope"] == "global"]
publisher.publish(api, manufacturer["manufacturer_id"], schemas, "cable", "MFP7E30-N040",
                  "40 m · 单模 MPO-12/APC · 直通跳纤（Type-B）",
                  dict(legacy_opn="MFP7E30-N040", length_m=40, cable_construction="passive_fiber",
                       cable_topology="point_to_point", connector_a="MPO-12/APC", connector_b="MPO-12/APC",
                       fiber_mode="single_mode", polarity="Type-B crossover", active_fiber_count=8),
                  ["https://networking-docs.nvidia.com/connectx7fwrn/28434100lts/validated-and-supported-cables-and-switches",
                   "https://docs.nvidia.com/networking/display/400g100gpam4ovdev/nvidia-supplied-single-mode-and-multimode-crossover-fiber-cables"])

def published_optic(name):
    return next(e["revision"]["model_revision_id"]
                for e in api.items("/cmdb/catalog", q=name, state="published")
                if e["model"]["model_name"] == name and e["model"]["manufacturer_id"] == manufacturer["manufacturer_id"])


naddod = next(m for m in api.items("/cmdb/manufacturers") if m["name"] == "NADDOD")
source_optic, branch_optic = published_optic("MMS4X00-NS-T"), published_optic("MMS1V70-CM")
for length, sku in [(15, "34360"), (20, "34361"), (25, "34362"), (30, "34363")]:
    source = f"https://www.naddod.com/products/{sku}.html"
    publisher.publish(api, naddod["manufacturer_id"], schemas, "cable", "S2MPOALCU8FB",
                      f"{length} m · DR4 至 4×DR1 · #{sku}", dict(
                          manufacturer_part_number=sku, length_m=length, cable_construction="passive_fiber",
                          cable_topology="splitter", connector_a="MPO-12/APC", connector_b="4x LC",
                          fiber_mode="single_mode", fiber_grade="OS2", polarity="Type-B crossover",
                          active_fiber_count=8, fiber_count=8, branch_count=4, branch_speed_bps=100_000_000_000,
                          optical_splitter_profile=dict(source_optic_revision_id=source_optic,
                                                        branch_optic_revision_id=branch_optic, max_reach_m=100),
                          qualified_compatibility=[dict(device_family="400GBASE-DR4 / 100GBASE-DR1",
                              software_context="8-fiber MPO/APC female to 4 duplex LC/UPC",
                              restriction="按接口标准匹配；随设备核对第三方线束支持。", source_url=source)]),
                      [source], family="NADDOD MPO harness", configuration_key=sku)
