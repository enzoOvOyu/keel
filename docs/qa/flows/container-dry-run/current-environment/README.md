# Current environment merge acceptance — 2026-11-17

Merge commit `54d6010` contains the control-restoration and container-trial stages, while retaining current Fabric HTTP0.13.0. User explicitly authorized this merge. Frontend **http://localhost:5174**, API **http://127.0.0.1:8082**. Only Keel API restarted; frontend uses existing HMR. No migrations or other service restarts.

The original Flows OpenAPI is **2.4.0**. API changes are recorded in `contracts/FLOWS-API-BASELINE.md` §7 and `contracts/governance/ACTIVE-MODULE-API-INVENTORY.md`: verified environment catalog GET and script-trial POST, existing permissions/project/CSRF, idempotency and native execution outputs. Go/TS were regenerated against the merged source and drift checks passed, preserving newer Fabric fields. No duplicate API or executor.

Applied authority/requirement mapping remains in the parent README; this acceptance verifies deployment and real consumers in the main environment. Existing user/Codex changes were preserved, including unrelated pending edits in the shared API inventory; none were included in the Flows commits.

- `runtime.json`: actual API2.4.0 / Kestra2.0.7 and two verified immutable images.
- `api-result.json`: real NVUE hostname/diff exit1, invalid command rejection and Python exit3, stdout/stderr; same key returns same execution, changed payload409, missing environment422, missing CSRF403. **87** responses validated against current OpenAPI.
- `browser-result.json`: unsaved Shell draft inputs/local file/output file, actual exit7 vs expected0/7, rerun gets a new execution, original Flow not saved, internal definitions excluded, NVUE diff verified and English UI. **0 page errors, 0 API errors**.
- `environment-1440.png`, `parameters-1440.png`, `exit-mismatch-1440.png`, `matches-1920.png`, `nvue-1280.png`, `english-1920.png`: real main-environment screenshots, not reused preview images.

Checks passed: merged generated-contract lint/bundle/Go/TS drift check plus affected Go packages; 17 document/graph/config tests; TypeScript/Vite build; affected ESLint; actual main-container Go build (`-buildvcs=false` because host worktree Git metadata is unavailable inside the development container). Existing large-chunk/Library mixed-import and contract style warnings remain.

Boundaries remain unchanged: local containers validate scripts and demonstrated native NVUE commands, not a complete VX/ASIC/port/forwarding/RoCE/GPU hardware environment. No real device commands, approvals, business delivery transitions or CMDB fact writes were triggered. The temporary QA session was removed after acceptance; no credentials are recorded here.
