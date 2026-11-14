# Historical source-customized workbench

**Superseded by the Flows V2.4 React workbench (2026-11-14).** The current application does not mount this Vue host or load its generated UI bundle. Its source and upstream license remain for audit/history. Do not rebuild it to deploy the current workbench.

The current template catalog is built independently with `scripts/build-flows-resources.sh` into ignored `apps/web/public/flows-resources/`; package these resources alongside the frontend and configure backend `KEEL_FLOWS_RESOURCES` to that directory. This resource build archives pinned official templates and never builds or mounts the old Vue UI.

The remainder documents the superseded implementation:

# Keel source-customized Kestra workbench

Upstream is pinned in `upstream.json` (Apache 2.0; LICENSE retained). Keel changes are reviewable source transformations in `apply.py`, host entry and Vue component sources in `src/`, and build configuration in `vite.config.mjs`. No runtime modification of compressed upstream assets. No second workflow engine or editor.

Build after generating API contracts:

```sh
# Node 24+ and npm 11.7+, Python 3 + requirements-build.txt, Git.
# Install build-only Python dependencies in your build environment; downloads occur at build time only.
./integrations/kestra-workbench/build.sh
npm run build
```

The generated `/flows-workbench/` static directory is intentionally ignored. Package it with the frontend's public assets (`vite build` copies it to dist). A deployment must run the source build before building the frontend; missing assets are an explicit error. The backend needs the same generated `offline/` template catalog at `KEEL_FLOWS_RESOURCES` (development default relative to services/api). Templates are pinned source resources, not CMDB facts. Their actions may require credentials or network access when explicitly executed; browsing templates performs no external calls.

Keel owns the shell, project routing, session/CSRF and AI Provider. Vue exposes mount/navigate/unmount; requests use a dedicated SDK interceptor rather than patching browser fetch/XHR. Styling is scoped at build time; native tokens map to Keel semantic tokens. YAML, No-code, topology canvas, revisions, Flow management and execution graphs/task status/logs stay upstream-owned. Marketing, telemetry, PWA installation and external navigation are removed. AI drafts use `POST /flows/assistant` and `flows.authoring` through the existing Gateway; no model tools, automatic saving or execution.
