# CMDB Global Model Catalog & Template Governance

## 1. Purpose

CMDB model templates are global engineering configuration data. They are not created autonomously by an Agent. The catalog supports official public model data, tenant-specific vendor documents and user-confirmed templates extracted by Kickoff.

## 2. Catalog scopes

### Global Catalog
- Platform-owned.
- Contains manufacturer/model/variant/revision and evidence-backed specifications.
- Read-only to tenants.
- Updates are versioned and source-attributed.
- Can be promoted to a new global revision after review.

### Tenant Catalog
- Tenant-owned custom models and variants.
- Used when OEM/private hardware details are not publicly available.
- Can be created manually or from Kickoff extraction candidates after human confirmation.
- Does not overwrite Global Catalog.

### Project binding
Project/Deployment assets bind to a specific Global or Tenant Model Revision. The binding is immutable per revision; upgrading requires an explicit model revision change and impact recalculation.

## 3. Public data import

Import only exact data supported by public official sources:
- NVIDIA official product datasheets and hardware guides.
- OEM official product specifications and service manuals.
- DMTF Redfish schemas as a discovery mapping reference, not as a source of exact SKU BOM.
- OCP specifications where the specific hardware is compliant and identified.

For each imported model field store:
`field_path, value, unit, source_url, source_title, source_revision/date, applicable_variant, captured_at, review_status`.

Do not infer an OEM server's exact GPU count, NIC count, slot map, power, dimensions or cabling from a GPU product datasheet.

### Initial public model templates
- H200 SXM and H200 NVL GPU product variants, with official form factor/spec distinctions.
- HGX H200 4-GPU/8-GPU system variants only where exact platform source supports the composition.
- H200 NVL partner/certified system variants only where exact OEM source exists.
- B200/B300 HGX baseboard/platform templates from official platform documentation.
- GB200/GB300 NVL72 Rack Scale reference composition: rack, compute trays, NVLink switch trays, power shelves, management TOR and documented interconnect domains.
- Public Redfish resource mappings for ComputerSystem, Chassis, Processor, Memory, PCIeDevice, NetworkAdapter, EthernetInterface, NetworkPort, Port, Drive, PowerSupply, Manager and related resources.

Templates must state scope:
- `component_template_scope`: GPU product / baseboard / server system / rack-scale assembly.
- `applies_to_variant`.
- `source_evidence`.
- `review_status`.
Do not mix a GPU chip specification with a complete server model.

## 4. Ordinary/private server templates

For ordinary storage, management, control-plane, login and utility servers, public exact BOM data may not exist. Support two paths:

### Manual template creation/import
- Select manufacturer or generic manufacturer.
- Enter model/part number and variant.
- Import OEM CSV/XLSX/PDF or fill a concise form.
- Map fields to Canonical Model fields.
- Define optional component/slot/interface templates.
- Preview generated expected structure.
- Confirm and publish a Tenant Model Revision.

### Kickoff extraction candidate
- Kickoff recognizes a server/model candidate and extracts fields from source documents.
- It produces a candidate with source-cell/page evidence and confidence.
- User reviews and confirms the field mapping and model identity.
- Only after confirmation can the catalog service create a Tenant Model Revision.
- The Agent does not recognize or generate the authoritative model template by itself; it only extracts information from documents and suggests mappings.

## 5. Model template states

### Variant API prerequisite

`GET /api/v1/cmdb/models/{modelId}/variants` returns a cursor-paginated variant list;
`POST` on the same path creates a variant with `name`, `entity_scope`, optional
`form_factor` and `configuration_key`. Ownership is inherited from the parent Model,
never supplied by the caller. Global writes require `platform.cmdb.models.manage`;
Tenant writes require `cmdb.models.manage` in an authorized tenant/project context.
The returned `variant_id` is the input to Revision creation. Duplicate name/configuration
within a Model conflicts; idempotent retries return the original Variant. Template scope
must describe the exact product/assembly and does not imply a complete server BOM.
Executable definitions remain in `contracts/openapi/cmdb.yaml`.

### Revision lifecycle

The executable catalog operations are:

- `GET /api/v1/cmdb/models/{modelId}/revisions`: cursor-paginated exact revisions, optionally filtered by Variant and state.
- `GET /api/v1/cmdb/models/{modelId}/revisions/{revisionId}`: exact specifications, typed templates and evidence; returns an opaque ETag. It never silently reads the latest revision.
- `POST .../{revisionId}/transitions`: explicit confirmation with If-Match and Idempotency-Key. `submit_review` moves draft/candidate to pending_review; `return_to_draft` moves pending_review to draft. `publish` moves draft/candidate/pending_review to published and requires `confirmed=true`, `approve_evidence=true`, applicable source coverage and available component-model references. `deprecate` changes published availability only. These are catalog lifecycle commands, not a new approval workflow engine.
- `GET .../{revisionId}/preview`: paginated Expected templates without writes. An optional `asset_id` requests binding impact and requires asset update authorization. Return the exact model ETag and asset revision; cursors reject changed source/scope. Templates under a component multiply by its quantity. The same expansion/diff implementation must be used by binding.

Evidence `field_path` uses `specification.<field>` for populated specifications and
`component_templates.<template_path>`, `slot_templates.<template_path>`,
`interface_templates.<template_path>` or `port_templates.<template_path>` for a complete
template record. No blanket source approves unrelated fields. Publication records the
confirming user/time and cannot approve rejected evidence. Unknown specifications stay absent.
Published engineering content and evidence stay immutable; deprecation preserves existing
bindings and historical consumer facts. A new specification requires a new Revision.

The preview reports `create/update/retain/remove` for Expected records only. It must never
delete observed hardware, rewrite verified facts or allocate physical CI IDs. The existing
binding command uses the preview's asset revision as If-Match and a specific published
model_revision_id; concurrent asset changes require a new preview.

- draft
- candidate
- pending_review
- published
- deprecated

Published revisions are immutable. A change creates a new revision. Assets bound to an older revision remain stable until explicitly upgraded.

## 6. Template expansion
Binding a Model Revision to an Asset may generate:
- expected components;
- expected slots;
- expected interfaces/ports;
- physical profile;
- capability references;
- compatibility/source references.

Generated records have `fact_state=expected`, source Model Revision and template path. They must not be represented as observed hardware.

## 7. User experience
- Global Catalog browsing and search.
- Tenant Catalog tab.
- Create manually / import OEM file / confirm Kickoff candidate.
- Model detail with specifications, components, slots, ports, sources and revision history.
- Preview expected structure before publish.
- No visual rule editor or Agent chat workspace.

## 8. Acceptance
- Official public data imports with field-level source citations.
- Unsupported fields remain unknown.
- H200 SXM and H200 NVL are separate variants.
- GB200/GB300 rack composition is scoped to exact reference configuration.
- Ordinary server can be created without public data.
- Kickoff candidate cannot become published template without user confirmation.
- Tenant cannot modify Global Catalog.


## 9. Initial seed workflow
The initial Global Catalog seed is a controlled engineering data task:
1. Collect exact public product documents.
2. Import only fields directly supported by those documents.
3. Split GPU SKU, baseboard/system, server and rack-scale scopes.
4. Attach source URL and applicability to every imported field group.
5. Review and publish the initial revision.
6. Keep unsupported dimensions blank until an OEM document, factory inventory or actual discovery supplies them.

The seed dataset is not a universal BOM. It is a starting catalog of verified public facts and model templates.


## 10. Initial public seed records
A source-backed draft seed is provided at `04-cmdb/catalog-seed/public-model-catalog-seed.json`. It includes H200 SXM/NVL GPU component variants, GB200/GB300 NVL72 reference rack compositions and HGX B300 baseboard facts.

These are scoped seed records, not universal OEM server templates. Review and publish through Global Catalog governance. Do not fill omitted chassis, CPU, DIMM, NIC, port mapping, firmware, power/cooling or OEM details unless the exact source supports them.

## 11. Project-driven infrastructure models — first CMDB delivery

This is part of the current CMDB delivery, not a post-Kickoff patch. Model Candidate is an unpublished ModelRevision (`initial_state=candidate`), not a separate product or competing identity. Existing draft/candidate → pending_review → publication commands provide validation, explicit human evidence approval and an immutable exact revision. A candidate must pass pending_review before publication. Corrections create a new revision and may record `based_on_revision_id`; the old candidate and review history remain available. `origin_project_id` is an authorized provenance reference for tenant candidates, not model ownership: the published tenant model remains reusable in that tenant. Project documents must never be promoted into Global Catalog implicitly. Agents have no publication bypass.

`specification.infrastructure` is a versioned, closed typed profile. Category-specific fields describe switch capacity/ASIC, rack geometry and PDU/UPS electrical ratings; physical dimensions remain common specifications. Unknown values are omitted. No measured device state, configured VLAN/IP/breakout, rack position, project topology role or desired software is accepted in a model profile. Profile evidence uses `specification.infrastructure.<field>`; port evidence covers the complete port capability record, including conditional breakout alternatives.

A switch PortTemplate describes a physical cage, connector, supported speeds and zero or more breakout capability modes. Each mode records child count/speed, applicable software evidence and any required disabled peer template paths. Binding creates the physical Expected ports only; selecting a mode and expanding active logical lanes is Fabric's responsibility. Do not instantiate every mutually exclusive mode together. Expected ports retain an exact source Revision and template path.

A rack Geometry Profile contains usable rack U capacity separately from external dimensions, mounting width, usable depth, rail range and static/dynamic load where evidence exists. A generic 52U example establishes only 52 usable U; neither 600/800mm width, depth, load nor 19-inch mounting is inferred without confirmation. Geometry is read from the asset's pinned model revision, never copied from catalog latest or mistaken for actual placement.

NVIDIA SN5610 is a switch modeling example, not a mandatory global seed. Use official SN5000 hardware documentation and versioned Cumulus port capability documentation; preserve per-field sources and software conditions. Standard GPU/server Global seeds remain on their controlled review route. Switch/rack/PDU/UPS tenant revisions use the same domain services and exact-revision consumer schemas. Kickoff may later submit candidates; CMDB does not implement Agent execution or Kickoff UI here.

### Governed extension schemas

The core profile is not the limit of model data. `GET/POST /cmdb/model-extension-schemas` lists/registers immutable Global or Tenant JSON Schema versions using the existing catalog read/manage permissions. Each schema has a stable ID, name, version, scope and source reference. `specification.extension_schema_id` pins the schema; `extensions` contains only values validated against that closed object schema. Schema changes create new IDs/versions; existing revisions remain readable against their original definition. Local JSON Schema references are allowed; the service performs no remote/file schema retrieval. This is low-frequency model data, not a replacement for CI identity, observations, project intent or high-frequency telemetry. Source coverage is required per `specification.extensions.<field>`. The editor offers schema registration/selection and an advanced JSON value field, not a generic form-builder product.

Rack profile `rack_height_u` follows the existing domain terminology and maps to the rack capacity field for future instantiation. It must never map to equipment `u_height` or imply external cabinet height.

## Type-first configuration workflow (2026-11-09 correction)

- ProductModel owns required `model_type`: server, switch, rack, gpu, baseboard, rack_scale_system, pdu, ups, other. Manufacturer remains identity metadata, not classification. Configuration `entity_scope` inherits this category, with server→server_system, gpu→gpu_component and switch→switch_system. Model type is immutable once created; configurations/profiles cannot switch categories. Existing initial records are classified from explicit entity_scope, never by name substrings.
- UI task: an authorized catalog editor selects type, enters model/manufacturer, then names a configuration and immediately continues to its specifications/expected structure. “新增配置” replaces “新增变体”; successful creation selects the configuration instead of silently closing. Type is read-only thereafter. Official examples are available only for the selected type. GPU memory/form-factor/MIG fields describe a GPU component; system totals use typed, versioned extension specifications.
- Draft/candidate configuration content can be edited with `PUT /cmdb/models/{modelId}/revisions/{revisionId}`, a full typed replacement requiring exact If-Match and idempotency. Variant identity cannot change. Pending-review content must return to draft. Published/deprecated content requires a new revision; existing asset bindings remain pinned. Concurrent edits fail visibly without replacing another editor's changes.
- Read-only Global Catalog explicitly explains permission boundaries. Authorized Tenant editors may copy a selected global configuration into tenant scope with original revision/source references and fresh draft evidence review, then edit locally. Requests use existing model/variant/revision commands with stable retry keys; CMDB ownership and server authorization remain authoritative.
- Details show applicable typed facts and readable extension fields, not a generic JSON dump. Missing values say “待补充”. Review summaries show actual blocking/count totals; detailed field issues expand on demand rather than pushing specifications below a wall of warnings. All actions retain shared tokens/components, bilingual states and responsive layout.
- Official enrichment source artifact: `catalog-seed/official-model-configurations.json`. Initial references include H200 SXM/NVL, HGX H200/B200/B300, DGX H200/B200/B300, B300 GPU, GB200/GB300 NVL72 and SN5610. GPU, HGX baseboard, DGX complete system, bare rack and rack-scale system remain separate categories. GB→bytes uses decimal units. Curated source_revision hashes identify the recorded fact payload, not a downloaded webpage checksum.
- Official reference revisions are populated candidates, not silently approved releases. Editing never overwrites older seed or published revisions. DGX B300 reference explicitly describes AC PSU hardware; DC busbar weight/power components are not mixed in. Unsupported physical slot mapping, PCIe/NUMA wiring, OEM chassis dimensions and unspecified geometry remain absent. The 52U generic rack example specifies capacity only.
- Acceptance: type-first creation→automatic configuration editor; category mismatch rejected by API/database; draft edit retains revision ID with ETag/replay protection; published content immutable; official B300 data visible; global-to-tenant reuse; switch/rack template review/publish/binding regression; mobile and actual browser checks.

### Exact model reuse during Kickoff review

For an unaccepted, uncommitted device candidate without an explicitly selected Revision, exact model matching considers the most recently published visible Revision **per Variant**. Historical revisions of the same Variant are not separate hardware choices. Different Variants or product identities remain separate choices; matching must not choose one merely because it was published later. Explicit Revision selections, existing asset bindings, frozen adoption snapshots and consumer Releases retain their exact Revision. A match proposes expected configuration enrichment only; it does not adopt a candidate or write a CMDB fact.

### Optical compatibility specification enrichment (2026-11-15)

The existing governed extension schema `Keel reviewed model planning facts` 1.2.0 is an additive catalog specification version, registered with the existing `POST /cmdb/model-extension-schemas`. It does not add a parallel API, change CMDB core identity/relationships or installed facts, or modify an earlier immutable schema/Revision. Its seed definition is appended in `catalog-seed/catalog-component-extensions.json`.

- `port_module_requirements[]` belongs to a **device ModelRevision**: each entry has exact parent `template_paths[]` and `cooling_shell` (`flat_top` or `finned_top`). Paths refer to that Revision's existing PortTemplates, including the parent of a transient planning-mode channel. A connector or hostname cannot establish this requirement. Absence is unknown, not a rejected device.
- Optic `cooling_shell`, electrical connector, protocol, aggregate/channel rates, optical connector, optical standard, fiber mode, wavelength and reach describe native model capabilities. `active_fiber_count` on an optic is **per optical connector**, not the sum across twin optical ports. Cable `active_fiber_count` describes used fibers in that cable; APC and UPC, insufficient active fibers and incompatible recorded polarities remain distinct.
- `fiber_grade` on a fiber cable and `fiber_reach_profiles[]` (`fiber_grade`, `reach_m`) on an optic preserve OM-dependent reach. With no registered fiber grade, planning uses the shortest declared supported profile, never silently grants OM4 reach to OM3. A specifically unsupported grade is not matched.
- `planning_reach_limit_m` is an explicitly sourced conservative planning cap, not the manufacturer's universal maximum. It allows useful planning below a documented conflicting reach range without fabricating `reach_m`. The original `reach_condition`, source evidence and scoped `qualified_compatibility` remain visible. The MMS1X00-NS400 ordering page lists100m while its specifications list500m; the current catalog keeps the conflict and plans within100m, retaining BlueField/DOCA-scoped qualification separately.
- Endpoint matching must use both exact device Revisions, parent port capabilities/modes and each endpoint's cooling requirement. An assembly cache may not reuse a server's flat-top choice for a switch merely because both cages are OSFP. A single fiber SKU can support multiple module pairs; choose endpoint-compatible pairs before deduplicating fibers. Module quantities are unique physical cage requirements, not logical channel counts.
- `catalog_sku` means compatible with recorded model/port specifications. It is **not** vendor certification for arbitrary firmware, installed optics, or acceptance. Unknown endpoint requirements or unassessed scoped qualification remain `conditional_sku`; they do not block generation of known connections or require the user to re-enter existing catalog data. Existing module IDs and the separate A/B module Revision references are preserved in planning engineering metadata; that metadata does not instantiate Physical Components.

Official-data completion and actual API publication references are recorded in `docs/qa/kickoff-planning-generation/optical-catalog-completion.json`. New B300/SN5610 requirements and seven optic configurations are new published Revisions; current project bindings and earlier planning snapshots remain pinned until explicitly reselected. The existing HTTP contract and generated clients do not change for these governed extension values.
