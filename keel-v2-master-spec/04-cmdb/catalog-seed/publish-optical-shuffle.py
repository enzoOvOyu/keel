"""Publish the vendor's fixed Type 2 and Type 4 optical shuffle panel profiles."""
from importlib import import_module

catalog = import_module("publish-spectrum-switches")
DATASHEET = "https://resource.naddod.com/files/2026-06-11/mpo-shuffle-fiber-enclosure-datasheet-016533.pdf"
POLARITY = "https://resource.naddod.com/files/2026-10-09/fiber-optic-polarity-guide-018819.pdf"
LINE_RATE = 200_000_000_000


def panel_channels(width, groups):
    ports, mappings = [], []
    for block in range(1, groups + 1):
        for side in ("in", "out"):
            for connector in range(1, width + 1):
                path = f"group/{block}/{side}/{connector}"
                ports.append(dict(template_path=path, component_template_ref=None, name=path,
                                  port_kind="physical", connector="MPO-12/APC",
                                  supported_speed_bps=[LINE_RATE, width * LINE_RATE]))
        # Type 2 exchanges two-fiber-pair groups. Type 4 exchanges individual
        # fiber pairs. In both cases ingress and egress indices transpose.
        for ingress in range(1, width + 1):
            for egress in range(1, width + 1):
                mappings.append(dict(
                    ingress=dict(port_template_path=f"group/{block}/in/{ingress}", channel=egress),
                    egress=dict(port_template_path=f"group/{block}/out/{egress}", channel=ingress)))
    return ports, mappings


def publish(api, manufacturer, schema, sku, width, groups, grade):
    url = "/cmdb/models"
    model = next((x for x in api.items(url, q=sku, catalog_scope="global")
                  if x["model_name"] == sku and x["manufacturer_id"] == manufacturer), None)
    if model is None:
        model, _ = api.call("POST", url, dict(
            manufacturer_id=manufacturer, model_type="patch_panel", model_name=sku,
            catalog_scope="global", product_family="NADDOD MPO Shuffle Fiber Enclosure"))
    root = f"{url}/{model['model_id']}"
    key = sku.lower()
    label = f"1U · {grade} · {width}×{width} Shuffle · {2 * width * groups} MPO"
    variant = next((v for v in api.items(root + "/variants") if v["configuration_key"] == key), None)
    if variant is None:
        variant, _ = api.call("POST", root + "/variants", dict(name=label, configuration_key=key, entity_scope="patch_panel"))
    vid = variant["variant_id"]
    revision = next((r for r in api.items(root + "/revisions") if r["variant_id"] == vid and r["revision_label"] == label), None)
    ports, mappings = panel_channels(width, groups)
    if revision is None:
        extensions = dict(product_kind="patch_panel", manufacturer_part_number=sku,
                          fiber_mode="single_mode" if grade == "OS2" else "multimode", fiber_grade=grade,
                          optical_connector="MPO-12/APC", polarity=f"Shuffle Type {width}")
        evidence = [
            dict(field_path=path, source_url=source, source_title=f"NADDOD {sku}",
                 source_revision=section, applicable_variant_id=vid, captured_at="2026-12-10T00:00:00Z",
                 review_state="pending_review")
            for path, source, section in [
                ("specification.u_height", DATASHEET, "Optical Properties and Ordering Information"),
                *[(f"specification.extensions.{k}", DATASHEET, "Optical Properties and Ordering Information") for k in extensions],
                *[(f"port_templates.{p['template_path']}", DATASHEET, "MPO APC pinned / Technical Drawing") for p in ports],
                ("specification.optical_shuffle", POLARITY, f"Shuffle Polarity: {width}x{width} ingress/egress; indexed by repeating block"),
            ]
        ]
        revision, _ = api.call("POST", root + "/revisions", dict(
            variant_id=vid, revision_label=label, initial_state="candidate", source_evidence=evidence, port_templates=ports,
            specification=dict(u_height=1, extension_schema_id=schema,
                               optical_shuffle=dict(line_rate_bps=LINE_RATE, mappings=mappings), extensions=extensions)))
    path = f"{root}/revisions/{revision['model_revision_id']}"
    for state, action in (("candidate", "submit_review"), ("pending_review", "publish")):
        revision, tag = api.call("GET", path)
        if revision["state"] == state:
            api.call("POST", path + "/transitions", dict(
                action=action, confirmed=True, approve_evidence=True, reason="Publish documented NADDOD shuffle panel"), tag)
    actual, _ = api.call("GET", path)
    assert actual["state"] == "published"
    assert actual["specification"]["optical_shuffle"]["mappings"] == mappings
    print(sku, actual["model_revision_id"], len(ports), len(mappings), flush=True)


def main():
    api = catalog.Catalog()
    manufacturer = next(m["manufacturer_id"] for m in api.items("/cmdb/manufacturers") if m["name"] == "NADDOD")
    schema = next(s["schema_id"] for s in api.items("/cmdb/model-extension-schemas")
                  if s["catalog_scope"] == "global" and s["name"] == "Keel reviewed model planning facts" and s["version"] == "1.2.0")
    for sku, width, groups, grade in (
        ("FEN-1US2MPO32x8M2", 2, 8, "OS2"), ("FEN-1UM4MPO32x8M2", 2, 8, "OM4"),
        ("FEN-1US2MPO48x8M4", 4, 6, "OS2"), ("FEN-1UM4MPO48x8M4", 4, 6, "OM4"),
    ):
        publish(api, manufacturer, schema, sku, width, groups, grade)


if __name__ == "__main__":
    main()
