# NVIDIA reference acquisition — Kickoff step 3

[硬件参考与方案识别矩阵](HARDWARE-REFERENCE-MATRIX.md) 对应 NVL72、HGX NVL8、Other，记录现有知识覆盖、补齐来源及生成器匹配边界。

## Current planning knowledge correction — 2026-11-16

Active immutable Pack: `01a1e325-8cc6-76a7-9634-df276b8f9a64`, **48 source revisions**. Eighteen article-only official pages replace four combined/noisy exports in this new pack and add DGX H200/B200 InfiniBand references. The original software chapter is retained as a separate clean source to preserve other Skill knowledge coverage. Original HTML bytes/hashes remain retained; article exports preserve headings and table cells, omit navigation/marketing and do not interpret figures. Exact publication, hashes and limitations: `../qa/kickoff-planning-knowledge/publication.json`. Previous pack contents and existing import/plan bindings are unchanged.

Interactive planning now retrieves within the approved reference-document family and task topic, with chapter preference and one batched search. Each chosen reference retains its own supplied source support. Reference catalog version `2026-11-16.1` / prompt `interactive-plan-v5`; deterministic placement/cable computation and CMDB/Topology contracts are unchanged. Raw vendor text is still reference evidence, not proof of installed state or OEM compatibility. Six-platform retrieval and one real H200 IB proposal are recorded in the same QA folder.


`nvidia-source-manifest.json` records the explicitly downloaded official source URL, resolved PDF URL, SHA-256, size, applicability, publication/version evidence and scan status. Original PDF/text artifacts are in `var/knowledge-sources/nvidia/` (ignored by Git). The inventory now also records exact approved library revisions and the active publication in `active_publication`.

Historical publication (2026-11-12): **32 official source revisions** are scanned, extracted, reviewed, approved and active in pack `01a1ce65-be97-7748-bcfb-a6db61f86195`. The six-platform coverage map is `implementation-coverage.json`; exact source IDs, versions, SHA-256 values, extraction counts and reviewer decisions are in the manifest. Coverage includes H100/H200/B200/B300 hardware and HGX/DGX implementation references, scoped GB200/GB300 rack references, H100/H200 BasePOD deployment, B200/B300 deployment and network guides, Mission Control 2.3 installation/support matrix, Spectrum SN5000 and SN2201 hardware, Quantum-2/3, selected LinkX modules/cables, and the earlier OS/CUDA/OFED/MIG references. The previous15-source pack remains in publication history; historical imports retain their pinned version.

The companion model expansion is published through the catalog review APIs: **25 configurations** (21 new configurations, three existing DGX H200/B200/B300 revisions, and one explicitly scoped DGX GB300 NVL72 configuration). The publication record in `../../keel-v2-master-spec/04-cmdb/catalog-seed/implementation-model-publication.json` contains the exact model/revision IDs and retained limitations. Existing published facts and asset bindings were preserved.

The downloaded LinkX 400G guide is now a **deprecation notice**. It is retained in the acquisition inventory with `excluded_deprecated_notice`, excluded by the upload helper, and linked to NVIDIA's current interconnect catalog. Do not approve it as a hardware specification.

- `scripts/knowledge/fetch-nvidia.py`: verify existing local artifacts or fetch explicitly curated PDF URLs. Text exports retain their exact source URLs/material hashes in the manifest and require an explicit reviewed export refresh. Changed bytes get a new hash/path and require a fresh scan/version review. No website traversal.
- `scripts/knowledge/import-nvidia.py`: authenticated upload and scan/extraction enqueue through the real Admin API. Supply `KEEL_SESSION` and `KEEL_CSRF` via environment, never arguments or Git. `KEEL_API_URL` defaults to the existing development backend. Stable checksum-based command keys allow retry. No approval or activation is performed.
- UI: `/admin/ai/providers?tab=knowledge`. Upload → scan → text/page preview → applicability/license review → approve/reject. New revisions preserve originals and link to the revision they replace.
- Select approved references → build immutable pack → inspect labeled retrieval results → activate. Previous approved/superseded references remain readable through their pinned historical pack; withdrawal stops retrieval and deactivates an affected active pack. New imports pin the active revision; historical imports never silently move.

**2026-11-12 library state:** 32 approved revisions. The activated immutable pack passed10 labeled source-specific retrieval probes and22 extracted-content readiness checks with `semantic_probe_covered=false`. This is not a claim of complete semantic regression coverage, model accuracy or hardware compatibility. Two inaccurate initial metadata uploads remain rejected in audit history. The linked legacy SuperPOD PDF isV15 (2024-09-26) despite its landing page advertisingV16; the H100/H200 BasePOD PDF isJun16,2025 despite a different landing-page date. Document originals, not landing-page labels, determine recorded versions.

**Coverage boundaries:** no claim of complete NVIDIA coverage, validated document extraction accuracy, or approved hardware compatibility. DCGM's current official documentation is HTML; it has not been passed off as an uploaded PDF. Broader document families need curated sources and labeled regression cases. Regression probes test reference retrieval, not engineering certification or LLM precision/recall.

## CPU 与存储组网证据

当前本地知识包 `01a256a0-359e-73b6-82f4-162c20fbc963` 保留 NVIDIA DGX B300、BasePOD 和 Rubin 资料，并补充 DDN AI400X3 通用产品资料及 VAST DASE 组网资料。两份新增资料已在 RAGFlow 按知识包来源修订绑定。B300 项目可以引用 AI400X3 通用产品资料，GB200 专项参考仅用于相应项目网络组。VAST 区分客户端接入、内部 NVMe 网络、集群管理和 IPMI。实际传输、线速、接口和线缆沿型号库及本期 BOM 核算。 [DDN 工程证据](DDN-AI400X3-NETWORK-EVIDENCE.md) · [VAST 工程证据](VAST-DASE-NETWORK-EVIDENCE.md)

- GPU 集群的独立存储、带内、带外职责与端点。[NVIDIA DGX B300 Network Fabrics](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html)
- 控制节点、管理与存储共享接入的工程参考。[NVIDIA DGX BasePOD Networking](https://docs.nvidia.com/dgx-basepod/deployment-guide-dgx-basepod/latest/network-overview.html)
- DDN AI400X3 专项来源的已发布修订。[审核登记](ddn-ai400x3-publication.json)

## Runtime boundaries

External AI is enabled in the development server and the configured `test` model is selected for document semantics and cross-file interpretation. User/project authorization, tested provider/model capabilities, request/import budgets and concurrency remain enforced. Document interpretation does not require a Knowledge Pack; vendor-knowledge tasks retain their source requirements. New imports pin the active pack, while historical imports preserve their earlier exact version.

The Go EngineeringSkillRunner interprets document structure, then performs bounded bulk extraction and cross-table relationship/role analysis. Go owns canonical field mapping, source locators, deterministic resolution and validation; model output remains candidate JSON. Optional `equipment_profiles` provide family hints for reference retrieval without restricting mixed-project evidence or proving a device is DGX. Reference context uses the import’s pinned Knowledge Pack; explicit project facts take priority. Separate reviewed matching, adoption freeze and CMDB commit preserve planned facts and evidence; unmatched models do not block otherwise-known information. Provision compatibility and installed hardware behavior still require their own validated evidence.

Protocol reference used for the V1 adapter: [official OpenAI structured output documentation](https://developers.openai.com/api/docs/guides/structured-outputs?api-mode=chat). JSON text fallback is capability-tested with synthetic input; every result is locally schema-validated. No tools, browsing or provider file upload are exposed to the model.
