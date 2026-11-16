# Fabric bootstrap acceptance — 2026-11-16

This is the delivered fixed-input / initial plane-role intent / AI-assistance slice. It is not full Fabric implementation or hardware UAT.

- Explicit QA project: `9c8f7d93-6ba7-47c4-836c-7f9d071a5496` (`Fabric Bootstrap QA 20261116`). Six test planning device instances and one test intent revision are retained. No switch connection, hardware discovery or configuration command was executed.
- `api-setup.json`: fixture membership and actual captured CMDB revision.
- `api-result.json`: actual Network Release/workspace/intent, generated OpenAPI payload validation for eight response schemas and sample latency/response bytes. Empty ports/interfaces/connections/models are genuinely empty in this small fixture; nonempty production content is not claimed verified by those empty responses.
- `browser.json`: actual request trace and 1440×900 / 1920×1080 acceptance, no page errors or unexpected API errors. Expected initial workspace404 is the deliberate empty state.
- `ai-result.json`: one real configured AI Provider call, including fixed revision/Knowledge Pack/model references. This is advisory output, never a CMDB or implementation result. Batch knowledge retrieval was subsequently consolidated to one database query and separately checked against the real approved pack (six referenced chunks); no repeat model invocation was needed.
- Screenshots: empty state, registered devices, saved network intent, advice Sheet, 1920 desktop and English. Final wording/style checks were read-only and performed no additional AI calls or business writes.

Focused verification actually performed:

1. Isolated empty PostgreSQL goose migration to61. Development database additive migration61 also passed.
2. `INTEGRATION=1 go test ./internal/fabric ./internal/kickoff -run 'TestNetworkInputWorkspaceAndAdvice|TestTopologySnapshotReleaseLookup' -v`: new HTTP/DB chain and existing Topology publish/read compatibility passed.
3. Affected Fabric, CMDB, Kickoff, Flows, Knowledge and Gateway package tests; Go server build passed. Environment-dependent unrelated tests were not all run.
4. Generated Go/TS contracts and sqlc models, generation drift, canonical contract layout, Fabric OpenAPI lint passed.
5. Frontend TypeScript, targeted ESLint and Vite production build passed; existing Flows dynamic-import / bundle-size notices remain.
6. Real local HTTP payloads validated against the generated OpenAPI. Real approved Knowledge Pack batched retrieval and unknown-pack isolation passed; read-only test.

`tests/fabric-bootstrap.cjs` is the initial browser workflow for a newly seeded explicit QA project. Supply a private temporary auth-file through `KEEL_FABRIC_AUTH_FILE`; session credentials are never part of these artifacts. It publishes and accepts input, saves an explicit test intent and invokes the real Provider once. Do not repeatedly run it against an existing project expecting the initial empty state. This is not a production-load benchmark.

Remaining implementation, query-section gaps and exact next development boundary are maintained in `contracts/FABRIC-API-BASELINE.md` and HANDOFF. Device discovery/writeback/progress, real failed-task diagnosis, full configuration/batching and actual Topology lifecycle are not claimed complete.
