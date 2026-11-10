# NVIDIA reference acquisition — Kickoff step 3

`nvidia-source-manifest.json` records the explicitly downloaded official source URL, resolved PDF URL, SHA-256, size, applicability, publication/version evidence and scan status. Original PDFs are in `var/knowledge-sources/nvidia/` (ignored by Git). This is an acquisition inventory, **not an activated Knowledge Pack**.

Current acquisition: 11 usable PDFs covering DGX B300/B200, DGX H100/H200, GB200/GB300 rack systems, Spectrum-4 SN5000/SN5610, ConnectX-7, Quantum-2/3, MIG, H100 data-center design and the H200 SXM/NVL datasheet. All downloaded bytes passed the development ClamAV scan. Publication dates were read from original title pages where present; unconfirmed document versions remain explicitly unverified. The 2023 H100 guide and Nov24 H200 datasheet retain their historical/preliminary applicability; they are not asserted to certify newer platforms.

The downloaded LinkX 400G guide is now a **deprecation notice**. It is retained in the acquisition inventory with `excluded_deprecated_notice`, excluded by the upload helper, and linked to NVIDIA's current interconnect catalog. Do not approve it as a hardware specification.

- `scripts/knowledge/fetch-nvidia.py`: verify local originals or fetch only the explicit curated URLs. Changed bytes get a new hash/path and require a fresh scan/version review. No website traversal.
- `scripts/knowledge/import-nvidia.py`: authenticated upload and scan/extraction enqueue through the real Admin API. Supply `KEEL_SESSION` and `KEEL_CSRF` via environment, never arguments or Git. `KEEL_API_URL` defaults to the existing development backend. Stable checksum-based command keys allow retry. No approval or activation is performed.
- UI: `/admin/ai/providers?tab=knowledge`. Upload → scan → text/page preview → applicability/license review → approve/reject. New revisions preserve originals and link to the revision they replace.
- Select approved references → build immutable pack → inspect labeled retrieval results → activate. Previous approved/superseded references remain readable through their pinned historical pack; withdrawal stops retrieval and deactivates an affected active pack. New imports pin the active revision; historical imports never silently move.

**Current acquisition state:** originals downloaded and scanned locally, not uploaded into the development Admin library and not approved. No development admin credentials were changed or synthesized to impersonate a reviewer. Use an authenticated admin session for the upload helper or the shared UI.

**Coverage boundaries:** no claim of complete NVIDIA coverage, validated document extraction accuracy, or approved hardware compatibility. DCGM's current official documentation is HTML; it has not been passed off as an uploaded PDF. Broader document families need curated sources and labeled regression cases. Regression probes test reference retrieval, not engineering certification or LLM precision/recall.

## Runtime boundaries

External AI remains disabled in the server composition. The real OpenAI-compatible text gateway is implemented and tested against a local synthetic provider; it checks tenant policy, project/import scope, provider/model capabilities and exact tested provider revision, data-processing approval, budgets and concurrency. Provider/model/tenant enablement and real capability acceptance remain gates; synthetic tests do not certify a real model.

SkillRunner's initial import adapter handles uncertain asset-document sections with closed fields, exact evidence references, bounded context, credential redaction, one schema repair and server-stamped versions. Unknown model applicability stays manual rather than mixing hardware generations. It writes only staging candidates requiring deterministic resolution/human review. Cross-file/model/provision task workflows and formal CMDB Resolver/Validator integration continue with the relevant subsequent implementation steps.

Protocol reference used for the V1 adapter: [official OpenAI structured output documentation](https://developers.openai.com/api/docs/guides/structured-outputs?api-mode=chat). JSON text fallback is capability-tested with synthetic input; every result is locally schema-validated. No tools, browsing or provider file upload are exposed to the model.
