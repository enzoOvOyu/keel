# Flows local container dry-run — 2026-11-17

User-authorized scope: explicit execution image, real local Docker script validation, Ubuntu tools and minimal genuine Cumulus/NVUE commands. The latest instruction removes any need for a full VX VM/KVM. Native Kestra OSS 2.0.7 remains the executor. Worktree `feat/flows-container-dry-run`, based on the prior control-restoration stage `207ba14`; no merge into main is performed.

Authority: current user directives, Flows taskbook §5.1–5.4, `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`, `COMPONENT-STACK-AND-REUSE.md`, `contracts/governance/API-CONTRACT-GOVERNANCE.md`, original `contracts/openapi/flows.yaml` 2.4.0 and `contracts/FLOWS-API-BASELINE.md` §7. No extra Shell, login, project selector, execution engine or log workbench.

| Requirement | Implementation / actual evidence |
|---|---|
| Image explicit, default verified environment | Studio/TaskFields + ExecutionEnvironment; immutable ID/tag/tool scope shown; `environment-1440.png` |
| Run an unsaved selected script | ScriptTrial → new typed API → isolated project Flow → Kestra Docker Runner; original Flow unsaved |
| Inputs, local files, real results | `parameters-1440.png`, `api-result.json`: Pebble input/environment substitution, local file content, stdout/stderr, user output file |
| Script failure distinct from collector success | Shell exit7 vs expected0 (`exit-mismatch-1440.png`); expected7 matches (`matches-1920.png`); Python exit3 in `api-result.json` |
| Minimal genuine switch CLI, no KVM | `nvue-image-validation.json`: native help/set/diff and invalid command; `api-result.json` confirms same commands through Kestra |
| Empty stderr is valid | NVUE result has empty stderr and real exit1; browser NVUE success covers the zero-byte artifact fix |
| Idempotency / uncertain response | Same key returns same execution; changed body409; `reconciliation.json` simulates loss on one QA receipt and restores the exact original execution using native labels, no new launch |
| Project and runtime isolation | Existing scope/RBAC/CSRF reused; Go tests reject another namespace and unsafe paths; missing CSRF403; no inherited triggers/hooks/credentials/mounts/Runner |
| API authority / generated consumers | OpenAPI lint/bundle/drift check, compiled generated Go/TS, live generated Go client catalog/rejection checks and 78 schema-validated real API responses |
| Shared UI / accessibility / language | Existing Dialog, Field, Select, Tabs; browser 1440/1920 and NVUE1280, Chinese/English; screenshots and `browser-result.json` |

Reproducible checks:

```bash
bash scripts/check-flows-generated.sh
node --experimental-strip-types --test tests/flows-document.test.ts tests/flows-script-graph.test.ts tests/flows-studio-config.test.ts
npm run build -w @keel/web
```

Focused ESLint and `go test ./internal/flows` passed. Three new Go builder tests cover isolation/pinning/verified entrypoint, missing context/explicit overrides and invalid paths/project/task type. `TestGeneratedScriptTrialClientLiveContract` is opt-in with `KEEL_FLOWS_BASE_URL`, `KEEL_FLOWS_PROJECT_ID`, `KEEL_FLOWS_SESSION_TOKEN`, `KEEL_FLOWS_CSRF_TOKEN`. Live browser/API scripts are `tests/flows/container_trial_browser.cjs` and `container_trial_e2e.py`; credentials come only from environment and are not written to evidence. Existing 17 document/graph/config regression tests pass.

OpenAPI lint retains 12 existing style warnings; aggregate generation retains pre-existing OIDC success-response/unused Fabric-component warnings. Web build retains existing Monaco/ELK large chunks and Library mixed-import warnings. No new package dependencies, lockfile changes or migrations.

Runtime limits: 1CPU/1GB, network none, no privileged or host/device mounts, PT2M. Actual GPU drivers/hardware, ASICs, full NOS boot, forwarding and RoCE performance are not validated. NVUE is the original package from the 5.18.3 repository, **not a full VX appliance**; only demonstrated commands are claimed. Missing native platform services return actual errors. Stop uses the existing native kill action; this increment does not claim a new cancellation reliability acceptance. No hardware/production SLO acceptance is implied.

Preview: http://localhost:5188; own API127.0.0.1:8087. Backend background workers/bootstrap disabled in development preview, no migrations; ordinary main frontend5174/backend8082 and shared Kestra are not restarted by this stage. All tests use the existing dedicated QA project; test definitions/executions remain engine history and are excluded from ordinary Flow catalog queries before pagination. Temporary QA authentication is removed after acceptance.
