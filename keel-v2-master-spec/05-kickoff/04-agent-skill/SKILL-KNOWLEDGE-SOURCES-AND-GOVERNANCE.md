# Engineering Skill — Domain Knowledge Sources & Governance

**Authority:** Knowledge origin, source ingestion, retrieval, scope and Knowledge Pack versioning. No separate Knowledge Center product.

## 1. Three context classes
1. **Keel contracts/rules (code-owned):** canonical schemas, field dictionary, identity/relationship rules, fact states, IPAM contract, asset/model rules and scenario validators. Loaded by exact application/schema/rule revision.
2. **Platform Knowledge Pack (global, approved):** official NVIDIA/OEM/DMTF/OCP/Kubernetes/switch-NOS documents. Only Platform Admin-approved sources enter it.
3. **Project evidence (tenant/project scoped):** user BOMs, cabling, IP plans, rack/power plans and project instructions. These stay in the active ImportJob and are never promoted to the global Knowledge Pack. Human corrections remain scoped mapping profiles/CMDB provenance.

The Knowledge Pack is a text-reference retrieval corpus, not the CMDB Model Catalog. It never creates or updates a Global/Tenant Model Revision. Model candidates derived from documents must go through CMDB Model Catalog review and user confirmation.

## 2. Authority and conflicts
- Canonical schemas/rules govern Keel data structure and validation.
- Official documents govern only facts within their stated product/version applicability.
- Project documents are evidence for that project's planned values, subject to review.
- Reviewed human decisions override prior project-scoped candidates only within their scope; they cannot redefine global schema/vendor facts.
- Conflicts preserve all candidates and locators; never resolve by document order or LLM confidence alone.

## 3. Source registry and lifecycle
The registry is a tab inside `/admin/ai/providers`; no separate Knowledge Center/editor.

A source revision stores source/publisher/title/canonical URL, original S3 object reference, SHA-256, MIME, document version, applicability (vendor/model/software version), domain tags, trust/license notes, reviewer/time/status and superseded revision.

Source states: `uploaded -> scan_pending -> scanned -> extracting -> extracted -> pending_review -> approved -> superseded/withdrawn`; failure states: `quarantined`, `scan_failed`, `extraction_failed`, `rejected`. Failed sources cannot enter a Knowledge Pack.

V1 acquisition is explicit Platform Admin upload of PDF, Markdown or TXT. HTML vendor pages must be exported to PDF/Markdown/TXT. Canonical URL is citation metadata only; no crawler/arbitrary URL fetch. Existing source-register files provide metadata/URLs, not document bytes. Platform Admin must upload actual official documents before they can be retrieved.

## 4. Source ingestion
1. Admin uploads document and records publisher, canonical URL, version, applicability, tags and license note.
2. Store original in S3 and scan with ClamAV; no parsing before scan passes.
3. Extract text/page locators using shared parser. V1 supports text PDF, Markdown and TXT; scanned/image-only PDF is unsupported, no OCR.
4. Normalize/chunk text while preserving source revision, page/section locator, content hash and applicability.
5. Admin reviews extracted preview and applicability, then approves/rejects source revision.
6. Approved revisions may be included in an immutable Knowledge Pack Revision.

Project files use the same scanner/parser but remain ImportJob evidence; never global sources.

## 5. Knowledge Pack revision
Each immutable revision contains exact approved source revisions/content hashes, canonical schema version, deterministic rule/mapping revisions, chunk-index/retrieval configuration and regression result.

Workflow: create draft -> build index -> run labeled retrieval regression -> Platform Admin activates. Pack build/regression uses the bounded PostgreSQL-backed worker, not Kestra. Failed regression cannot activate. Rollback activates a previous immutable revision; active packs are never edited in place.

Every ImportJob pins its active Knowledge Pack revision at creation. Updates never change in-progress/historical imports.

## 6. V1 retrieval
- Source metadata/chunks in PostgreSQL; original files in S3/MinIO.
- PostgreSQL full-text search for English and `pg_trgm` similarity for CJK/Chinese, combined with exact vendor/model/version/domain filters.
- Each retrieved chunk receives a server-issued `knowledge_evidence_ref` resolving to source revision/chunk/page/section.
- Retrieve a small ranked set within task token budget; never send whole manuals/full pack.
- No pgvector/vector DB, crawler or separate RAG service in V1.

## 7. Initial coverage
Current Kickoff scenarios only:
- H200 SXM vs NVL, HGX vs DGX, B200/B300 and GB200/GB300 rack-scale component hierarchy;
- server components CPU/GPU/DIMM/PCIe/NIC/HCA/DPU/storage/PSU/BMC/chassis/tray;
- switch/interface/port identity, breakout, MAC, IB GUID, Ethernet/InfiniBand, cable endpoints and LLDP semantics;
- IP/prefix/address-domain/VRF and interface binding;
- rack/U placement and power relationships when project docs supply them;
- GPU UUID/DCGM/MIG/Redfish identity semantics.

Use `PUBLIC-MODEL-CATALOG-SOURCES.md`, `GPU-CMDB-SOURCE-NOTES.md` and `INDUSTRY-OFFICIAL-SOURCE-REGISTER.md` as metadata seed references. A topic is not covered until the actual official document is uploaded, scanned, extracted and approved. NCCL/runtime scheduling/deep troubleshooting are not Kickoff sources in V1.

## 8. Evidence contract
- Parser creates a server-issued `project_evidence_ref` for each project slice; it resolves to workbook/sheet/cell/range, CSV row/column, PDF page/region or JSON/YAML path.
- Retrieval creates a server-issued `knowledge_evidence_ref` for each approved chunk.
- Model may only echo refs in its bounded context. Backend validates pinned job/pack scope and hydrates exact locator/raw value. Fabricated, stale or cross-tenant refs are rejected.
- Deterministic-rule/human-decision evidence is appended by backend, never model-generated.
- Unsupported/unknown remains unresolved; a citation does not prove a customer device matches a reference configuration.

## 9. Security and scope
- Platform Admin manages global sources and pack publication.
- Tenant Admin opts their tenant into external AI; default off.
- Global official sources may be retrieved by opted-in tenants. Project evidence/human decisions are tenant/project scoped and never shared.
- Source updates create a new revision and regression-tested pack revision.
- Store structured candidates, evidence refs, concise rationale and validation results only; no hidden chain-of-thought.
