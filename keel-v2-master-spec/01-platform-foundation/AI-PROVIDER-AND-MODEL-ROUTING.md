# AI Provider & Model Routing — Platform Foundation Contract

**Authority:** Provider configuration, task routing, user/project authorization and AIGateway. See the accepted account/project ADR for the superseding AI authorization decision. AI is an optional semantic enhancement for Kickoff, not a prerequisite for deterministic import.

## 1. Boundary
- Admin configures provider connections, models, capability tests and task routing.
- A Go `AIGateway` is the only provider integration used by domain services.
- Kickoff calls the gateway only through `EngineeringSkillRunner`; no provider SDK is called from UI or module-specific code.
- No browser-facing inference endpoint, chat workspace, prompt playground, autonomous agent framework or model-controlled tool loop.
- Deterministic parsing, matching, validation, commit and release work without AI.

## 2. V1 provider protocol and capabilities
V1 supports **OpenAI-compatible Chat Completions** with configurable HTTPS base URL, API key SecretStore reference and model identifier. No native Anthropic/Google/Azure adapters in V1; a new protocol requires an ADR and capability tests.

Required model capabilities:
- `text_input`
- `structured_json_output`

Not required or used in V1: vision, provider file upload, tool/function calling, autonomous browsing. Keel parses files first and sends only bounded text/data slices. The Go Skill Runner invokes internal services; the model never invokes tools.

A model must pass synthetic tests for connection/auth, text input, valid JSON under the configured output schema and timeout/token limits. If provider JSON mode is unavailable, request JSON text and validate locally. Schema validation is mandatory.

## 3. Provider/model records
Provider fields: `provider_id`, `display_name`, `protocol`, `base_url`, `enabled`, `api_key_secret_ref`, optional policy metadata (not a separate tenant admission workflow), connection status, last test, timeout/concurrency/rate limits and revision.

Model fields: `model_id`, `provider_id`, `provider_model_name`, tested capabilities, context/output limits, test status, enabled state and revision.

Provider/model changes are versioned and audited. Secret values are write-only and never returned.

## 4. Task profiles
V1 code-seeded profiles:
- `kickoff.document_semantics` — unknown sheet/header/table and network/IP column semantics (`requires_knowledge_pack=true` for vendor-specific interpretation).
- `kickoff.cross_file_resolution` — ambiguous device aliases, ports and cross-file relationships (`requires_knowledge_pack=false`; project evidence + canonical rules).
- `kickoff.model_variant_disambiguation` — ambiguous GPU/server/platform variants (`requires_knowledge_pack=true`).
- `kickoff.provision_profile_recommendation` — candidate profile suggestion using approved evidence (`requires_knowledge_pack=true`); never certify compatibility.
- `kickoff.explain_validation` — explain deterministic rule output (`requires_knowledge_pack=false`).

Each task profile defines primary/fallback model, required capabilities, `requires_knowledge_pack`, prompt/skill/output-schema version, allowed source classes, token/time/retry limits, per-import budget and concurrency policy. Fallback must satisfy the same project authorization and configured source classes. Do not configure model tools or `allowed_tools`.

## 5. User and project authorization

The account/project ADR supersedes tenant AI opt-in. Existing users with the required project import permission use the platform-configured model; no tenant chooser, `iam.ai_policy` row or provider tenant allowlist is required. Tenant identifiers retained internally serve ownership and audit only.

Selecting a tested model for a task activates its provider. Deployment AI enablement, selected model capability and project authorization are checked; task profiles define source classes and per-import budgets. An unavailable model leaves deterministic/manual work available without claiming AI recognition occurred.

Document semantics uses scoped project evidence and does not require an official Knowledge Pack. Official vendor capability/recommendation tasks continue to require approved pinned knowledge. Project files never become global knowledge automatically.

## 6. AIGateway interface
Internal Go interface:
- `GenerateStructured(ctx, task_profile, output_schema, bounded_context) -> structured_result + usage + provider_trace`
- `TestProvider(provider_id)`
- `TestModel(provider_id, model_id, required_capabilities)`
- `ResolveTaskProfile(task_profile, tenant_id)`

Gateway performs user/project authorization and configured model/source-class checks, routing, provider call, JSON parsing/schema validation, bounded repair and usage accounting. It does not implement retrieval, business rules or tools. For Kickoff the raw model schema is `#/$defs/model_output` in `extraction-candidate.schema.json`; EngineeringSkillRunner hydrates and validates the persisted envelope afterward.

Before each model call, EngineeringSkillRunner composes the base output schema with the exact canonical field subset, allowed entity types and relationship types. Candidate attributes set `additionalProperties=false`; unknown fields/relations are rejected. The composed schema object is passed to the gateway and reused for local validation.

## 7. Admin UI/API
Single route: `/admin/ai/providers`, with tabs:
1. Providers & Models (Phase 1): endpoint, SecretStore reference state, data-policy review, allowed tenants, capability test, usage summary, health and enable/disable.
2. Task Routing (Phase 1): task profile, primary/fallback model, limits, source classes and `requires_knowledge_pack`.
3. Knowledge Sources (Phase 4): upload/review official documents, publish Knowledge Pack revision and show retrieval regression.

This is one Admin page, not a separate Knowledge Center. Admin operations are listed in `ACTIVE-MODULE-API-INVENTORY.md` and `contracts/openapi/platform.yaml`. Inference is internal only.

Permissions: `platform.ai.providers.read/manage`, `platform.ai.models.read/manage`, `platform.ai.routing.read/manage`, `platform.ai.knowledge.read/manage/publish`, `platform.ai.usage.read`.

## 8. Secrets and egress
Provider keys use platform SecretStore. Custom base URLs are Platform-Admin-only. Reject loopback, link-local and cloud metadata endpoints; private/internal endpoints are allowed only when explicitly trusted in deployment config. Backend requires outbound HTTPS/DNS to the configured provider. Tenant users and project files cannot specify provider URLs.

## 9. Failure and cost control
- Missing provider, failed capability test or missing project permission => no model call; deterministic/manual path continues.
- A task requiring Knowledge Pack with no active pack => only that task is skipped; no pretrained-knowledge substitution for vendor facts.
- Bounded timeout/retry/repair; never hold DB transaction during provider calls.
- Enforce per-call, per-import and per-tenant token/concurrency budgets.
- Record provider/model/task profile, tokens, latency, estimated cost, status, Skill/Prompt/Schema/Knowledge Pack versions and correlation ID. Never log raw source text or hidden reasoning.

## 10. Phase ownership
- Phase 0: SecretStore encryption foundation and deployment master-key injection.
- Phase 1: SecretStore integration, Admin Providers/Models/Task Routing and AIGateway.
- Phase 4: Knowledge Sources tab/API, source ingestion/approval, Knowledge Pack and Go EngineeringSkillRunner.

## Implementation update — 2026-11-11

The user-authorized protocol addition supports `openai_chat_completions` and `openai_responses` through the same Gateway; Responses uses typed text output, local schema validation and no model tools. Both adapters have synthetic protocol and scoped PostgreSQL/SecretStore integration coverage. This extends the protocol statement in §2; the remaining policy and module boundaries still apply.

Provider creation accepts optional `initial_model` (API model identifier, configured context budget and output limit), atomically creating the existing Model entity with the Provider. The Provider detail page manages its models and binds tested/enabled models to the existing Kickoff task profiles. Connection probing (`/models`) and synthetic model inference are separate actions; neither approves project data processing. Changes to model identity/budgets invalidate capability results. Activation checks the exact tested Provider revision. Selecting a tested model activates the provider; the deployment AI switch remains an environment setting. No tenant AI enrollment is required.


## Flows authoring extension — 2026-11-14

User-authorized `flows.authoring` extends the original Kickoff-only task routing with a bounded Flow authoring consumer. The AI Provider model page exposes Flows as a separate module integration, with its own primary/fallback models and limits. `POST /flows/assistant` uses the same Go Gateway, protocols, SecretStore, capability checks, egress and usage accounting. It requires project `flows.manage`, not Kickoff import permission; usage records carry project/operation scope and no fake import. The source workbench sends the user's instruction/current YAML, receives explanation/candidate YAML and native validation, and opens the candidate in the editor. AI cannot save, launch tasks, choose provider URLs, execute tools or change domain facts. This replaces the blanket no-browser-inference statement only for this explicit authoring operation, not for generic chat. Provider calls are deliberate server-side AI operations; the workbench itself uses local resources and no vendor telemetry/external jumps.
