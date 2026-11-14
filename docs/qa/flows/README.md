# Flows / Kestra integration acceptance — 2026-11-13

Runtime: Kestra OSS 2.0.7, Keel backend 8082, frontend 5174. Authorized test-b300 project; diagnostic tasks only, no hardware configuration or CMDB fact writes. Credentials are excluded.

| Requirement / original design | Actual evidence |
| --- | --- |
| Kestra integration §3–7, §11: common request, independent schemas, fixed binding, authorization, no duplicate dispatch | api-evidence.json, rbac-evidence.json |
| Runtime status, valid result, native paged logs, real cancellation; success is not business acceptance | api-evidence.json, cancellation-evidence.json |
| Original §10–11: upstream native authoring/canvas/execution; no second designer or iframe | native-evidence.json, native-editor-evidence.json, native-upload-evidence.json, native-*.png |
| Global Design System / Component Stack: shared Shell, project navigation, forms, tables and interaction states | keel-ui-evidence.json, jobs-1440.png, jobs-1920-en.png, executions-1440.png, execution-1440.png |

`tests/flows/kestra_e2e.py` reproduces diagnostic API acceptance using an authorized session supplied through environment variables. It creates diagnostic Flows and updates their two project bindings; use an approved test project. `TestGeneratedClientLiveContract` exercises the generated Go HTTP client when its documented test environment variables are supplied.

Build, targeted lint, Go tests, client generation drift and all 49 migrations on a fresh disposable database passed. Screenshots were captured in a real browser at 1440×900 and 1920×1080. Native Kestra retains upstream language support; Keel-owned surfaces support Chinese/English. Docker task runners, future Fabric/Provision business operations, unavailable owner Release/artifact consumers and production SLOs are outside this acceptance.


## Source-customized delivery — 2026-11-14

The current source build supersedes the original vendor-asset rewriting host. Source pin/build/license are in `integrations/kestra-workbench/`; HTTP contract is Flows 1.1.0, migration 00050. Runtime and UI telemetry flags were read back as false after deploying configuration.

- `source-navigation-evidence.json`: same-document Job/workbench/log navigation and return, zero external requests, zero browser/API errors. The measured return includes real visible Flow rows, not just a loading shell. Timings are local desktop diagnostics; initial Keel/Vite load and native editor initialization remain separate from a production SLO.
- `source-ai-evidence.json`: actual configured Gateway/model output and native YAML validation.
- `source-ai-ui-evidence.json`, `source-ai-draft-1920.png`: real frontend submission → generated draft → native-valid result → editor handoff. No automatic save or execution.
- Updated native canvas/execution/log evidence: actual Flow creation, saving and execution on the source-built UI, with no device operations.
- `source-workbench-1440.png`, `source-ai-1440.png`, `source-nocode-1920.png`: source workspace, contextual assistant and retained No-code editor.

The source bridge snapshots all computed native tokens before writing root variables; the former read/write interleaving forced repeated document-wide style calculation. Statistics, labels and technical namespace columns remain available in the column chooser, with a lighter default. Ordinary/editor/markdown links and media no longer initiate external navigation. Installed plugin docs and bundled local help are available; community blueprints are read from the pinned local source catalog. Explicitly executing a template may still require the external systems described by that template. Provider inference is a deliberate server-side request through Keel's configured Gateway, never a browser vendor call.

Clean pinned-source build, scoped Go tests, generated-client drift, OpenAPI lint, frontend build/targeted lint and all 50 migrations on a disposable database passed. Existing upstream bundle/Sass warnings remain; no production SLO or future Fabric/Provision business readiness is claimed.
