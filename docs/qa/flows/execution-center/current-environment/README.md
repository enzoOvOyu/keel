# Current environment acceptance — 2026-11-17

User-authorized merge **f1867af** into main preserves Fabric0.14.0 and its workbench/navigation changes. Frontend **http://localhost:5174**, API **http://127.0.0.1:8082**; frontend uses existing HMR, only Keel API restarted. No port changes, new migration, Kestra/DB/MinIO restart or new execution/device command.

Flows HTTP **2.5.0**, original OpenAPI and `contracts/FLOWS-API-BASELINE.md` §8/API inventory retain the field, authorization and native time-filter semantics. The aggregate Go/TS artifacts were regenerated from the merged current contracts; Flows generated-drift checks, affected Go packages/build, TS/Vite, ESLint and 21 Node tests passed. Existing chunk/Library and contract warnings remain. Applied design/requirement mapping and capability boundaries are in the parent README.

- `api-result.json`: eight schema-validated actual main-runtime responses; submission metadata, disjoint paged results, start-time interval (including an execution ending after its upper bound), invalid/inverted times and cursor/filter isolation.
- `browser-result.json` and screenshots: actual main 5174 history, original target scope and reported results, default scope/time view, no default graph request, deep-link refresh, Chinese/English, 1440/1920/1280 and local-trial exit code. Zero page/API errors. These are new screenshots, not copied worktree evidence.
- `health.json`: main frontend/API readiness200 and exact temporary QA session deletion.

All business requests in this acceptance are GETs against existing authorized history. No approvals, script submission, replay, hardware command, delivery transition or CMDB fact writes. Read-time execution synchronization follows the existing API behavior. Unknown device acknowledgement/anchor/timing information remains unknown; engine success does not establish business completion. Unrelated user/Codex pending changes, including the shared API inventory cleanup, remain unstaged and were not included in Flows commits.
