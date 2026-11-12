# NVIDIA reference acquisition — Kickoff step 3

`nvidia-source-manifest.json` records the explicitly downloaded official source URL, resolved PDF URL, SHA-256, size, applicability, publication/version evidence and scan status. Original PDFs are in `var/knowledge-sources/nvidia/` (ignored by Git). The inventory now also records exact approved library revisions and the active publication in `active_publication`.

Current publication (2026-11-12): 15 official source revisions are scanned, extracted, reviewed, approved and included in active pack `01a1ce28-d5ef-744e-b004-4467510f2ec0`. They cover DGX H100/H200/B200/B300, GB200/GB300 rack systems, SN5000/SN5610, ConnectX-7, MIG, historical H100 data-center design, preliminary H200 SXM/NVL, HGX implementation architecture, SuperPOD deployment, Cumulus Linux 5.18 RoCE, DGX OS 7, CUDA 13.0 Linux installation and BCM 10 OFED installation. Two earlier uploads with inaccurate or unreviewed version metadata were rejected and replaced after PDF title-page review; the linked SuperPOD PDF is V15 (2024-09-26), despite its landing page advertising V16. Optional Quantum-2/3 originals remain acquired but are not included in this pack.

The downloaded LinkX 400G guide is now a **deprecation notice**. It is retained in the acquisition inventory with `excluded_deprecated_notice`, excluded by the upload helper, and linked to NVIDIA's current interconnect catalog. Do not approve it as a hardware specification.

- `scripts/knowledge/fetch-nvidia.py`: verify local originals or fetch only the explicit curated URLs. Changed bytes get a new hash/path and require a fresh scan/version review. No website traversal.
- `scripts/knowledge/import-nvidia.py`: authenticated upload and scan/extraction enqueue through the real Admin API. Supply `KEEL_SESSION` and `KEEL_CSRF` via environment, never arguments or Git. `KEEL_API_URL` defaults to the existing development backend. Stable checksum-based command keys allow retry. No approval or activation is performed.
- UI: `/admin/ai/providers?tab=knowledge`. Upload → scan → text/page preview → applicability/license review → approve/reject. New revisions preserve originals and link to the revision they replace.
- Select approved references → build immutable pack → inspect labeled retrieval results → activate. Previous approved/superseded references remain readable through their pinned historical pack; withdrawal stops retrieval and deactivates an affected active pack. New imports pin the active revision; historical imports never silently move.

**Current library state:** 15 approved revisions; exact source IDs, hashes, review reasons, versions and chunk counts are in the manifest. The activated immutable pack passed its build: 8 sources passed labeled retrieval probes, and 7 passed extracted-content readiness with `semantic_probe_covered=false`. This does not certify hardware compatibility or complete semantic regression coverage. Project documents are never members of this global pack.

**Coverage boundaries:** no claim of complete NVIDIA coverage, validated document extraction accuracy, or approved hardware compatibility. DCGM's current official documentation is HTML; it has not been passed off as an uploaded PDF. Broader document families need curated sources and labeled regression cases. Regression probes test reference retrieval, not engineering certification or LLM precision/recall.

## Runtime boundaries

External AI is enabled in the development server and the configured `test` model is selected for document semantics and cross-file interpretation. User/project authorization, tested provider/model capabilities, request/import budgets and concurrency remain enforced. Document interpretation does not require a Knowledge Pack; vendor-knowledge tasks retain their source requirements. New imports pin the active pack, while historical imports preserve their earlier exact version.

SkillRunner's initial import adapter handles uncertain asset-document sections with closed fields, exact evidence references, bounded context, credential redaction, one schema repair and server-stamped versions. Unknown model applicability stays manual rather than mixing hardware generations. It writes only staging candidates requiring deterministic resolution/human review. Cross-file/model/provision task workflows and formal CMDB Resolver/Validator integration continue with the relevant subsequent implementation steps.

Protocol reference used for the V1 adapter: [official OpenAI structured output documentation](https://developers.openai.com/api/docs/guides/structured-outputs?api-mode=chat). JSON text fallback is capability-tested with synthetic input; every result is locally schema-validated. No tools, browsing or provider file upload are exposed to the model.
