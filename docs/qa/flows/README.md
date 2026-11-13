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
