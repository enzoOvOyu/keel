# Script Studio acceptance — 2026-11-17

Scope: the user's latest instruction limits this slice to script authoring with a canvas wrapper. General workflow product expansion, new triggers/subflows, toolbars, dry-run semantics and Fabric/Provision features are not part of this change.

Authority: `keel-v2-master-spec/KEEL-FLOWS-Kestra.md` §5.1–5.5, the current user scope, the global Design System/Component Stack, and existing `contracts/openapi/flows.yaml`. Kestra remains the definition/execution authority; the canvas changes the same YAML document and uses existing graph/validate/save operations.

| Requirement | Delivered interaction | Verification |
|---|---|---|
| Script-first | Visible Add script → Shell/Bash or Python → selected script editor and installed-plugin configuration | Real browser creation/editing; native validation |
| Reliable YAML | Local AST patches preserve collection boundaries and unrelated root fields | Last-task deletion/re-add, nested branch and root metadata regression tests |
| Source-backed script canvas | Hide internal routing only for script-only containers; every visible link retains native edge member IDs | Projection tests; real native graph and browser node selection |
| Real dependency editing | Explicitly convert a sequence into Kestra Dag while preserving order; connect/remove dependencies; reject cycles and cross-group links | AST tests; browser drag/removal followed by persisted source inspection |
| Lifecycle | Existing Diff/CAS save; selected script/mode preserved after first save; reload retrieves real engine Revision | Real Kestra validation/save/read-back and browser refresh |
| Safe scope | Separate worktree/preview frontend; only explicit QA namespace definitions changed | No execution launched; main frontend/API health 200 |

`result.json` records the QA project and retained demo Flow. `extra-result.json` covers last-task deletion with following inputs/triggers, Shell re-add, malformed complex-field JSON, native validation and English Python creation. Screenshot files are actual 1440/1920 browser captures.

No Flows HTTP API, generated DTO/client, migration or backend changes. The current contract stays unchanged; only its existing source/graph/validate/save operations are consumed. No generic dry-run capability is claimed. Runtime execution and other consumer modules are outside this acceptance.

Reproduce in an authorized QA project:

```sh
KEEL_SESSION_TOKEN=<session> KEEL_PROJECT_ID=<qa-project> KEEL_WEB_URL=http://127.0.0.1:5185 node tests/flows/script_studio_browser.cjs
node --experimental-strip-types --test tests/flows-document.test.ts tests/flows-script-graph.test.ts
```

The browser harness creates one `qa_script_canvas_*` Flow and retains it for review. It does not execute scripts or access devices. No credentials are saved in artifacts. Preview setup is in `infra/dev/flows-studio-preview/README.md`.

Known boundaries: complex non-script control flows retain the native graph rather than pretending that all Kestra constructs have a script-only editor. Advanced plugin parameters still use their declared JSON shape. Existing general save/run controls are retained under the latest narrowed scope. The dependency graph is a live source projection, not a separate persisted workflow model.
