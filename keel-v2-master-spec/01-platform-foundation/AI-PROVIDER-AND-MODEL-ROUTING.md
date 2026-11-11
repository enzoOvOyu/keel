# AI Provider & Model Routing — Platform Foundation Contract

**Authority:** Provider configuration, task routing, tenant AI policy and AIGateway. AI is an optional semantic enhancement for Kickoff, not a prerequisite for deterministic import.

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
Provider fields: `provider_id`, `display_name`, `protocol`, `base_url`, `enabled`, `api_key_secret_ref`, explicit allowed tenant scope, data-policy review status, region, retention/training terms evidence, connection status, last test, timeout/concurrency/rate limits and revision.

Model fields: `model_id`, `provider_id`, `provider_model_name`, tested capabilities, context/output limits, test status, enabled state and revision.

Provider/model changes are versioned and audited. Secret values are write-only and never returned.

## 4. Task profiles
V1 code-seeded profiles:
- `kickoff.document_semantics` — unknown sheet/header/table and network/IP column semantics (`requires_knowledge_pack=true` for vendor-specific interpretation).
- `kickoff.cross_file_resolution` — ambiguous device aliases, ports and cross-file relationships (`requires_knowledge_pack=false`; project evidence + canonical rules).
- `kickoff.model_variant_disambiguation` — ambiguous GPU/server/platform variants (`requires_knowledge_pack=true`).
- `kickoff.provision_profile_recommendation` — candidate profile suggestion using approved evidence (`requires_knowledge_pack=true`); never certify compatibility.
- `kickoff.explain_validation` — explain deterministic rule output (`requires_knowledge_pack=false`).

Each task profile defines primary/fallback model, required capabilities, `requires_knowledge_pack`, prompt/skill/output-schema version, allowed source classes, token/time/retry limits, per-import budget and concurrency policy. Fallback must satisfy the same tenant/data policy. Do not configure model tools or `allowed_tools`.

## 5. Tenant AI processing policy
Provider configuration is platform-global. A provider is not eligible for project data until Platform Admin records a reviewed data-processing policy (region, retention/training terms and evidence).

Each Tenant has `ai_processing_enabled`, default `false`, allowed data classes and per-import budget. Tenant Admin may opt in only when Platform Admin has allowed an approved provider for that tenant. Platform Admin may disable AI for any tenant. The gateway checks policy on every call.
- No cross-tenant retrieval/context mixing.
- Send only minimum required text slices.
- Redact secrets, credentials, private keys and configured sensitive fields.
- Project files remain ImportJob-scoped and never enter global Knowledge Pack.
- If provider or tenant policy is unavailable, skip AI and continue deterministic/manual processing.
- If a task requires a Knowledge Pack and none is active, skip only that task; profiles using canonical rules and project evidence may still run.

## 6. AIGateway interface
Internal Go interface:
- `GenerateStructured(ctx, task_profile, output_schema, bounded_context) -> structured_result + usage + provider_trace`
- `TestProvider(provider_id)`
- `TestModel(provider_id, model_id, required_capabilities)`
- `ResolveTaskProfile(task_profile, tenant_id)`

Gateway performs provider/tenant data-policy checks, routing, provider call, JSON parsing/schema validation, bounded repair and usage accounting. It does not implement retrieval, business rules or tools. For Kickoff the raw model schema is `#/$defs/model_output` in `extraction-candidate.schema.json`; EngineeringSkillRunner hydrates and validates the persisted envelope afterward.

Before each model call, EngineeringSkillRunner composes the base output schema with the exact canonical field subset, allowed entity types and relationship types. Candidate attributes set `additionalProperties=false`; unknown fields/relations are rejected. The composed schema object is passed to the gateway and reused for local validation.

## 7. Admin UI/API
Single route: `/admin/ai/providers`, with tabs:
1. Providers & Models (Phase 1): endpoint, SecretStore reference state, data-policy review, allowed tenants, capability test, usage summary, health and enable/disable.
2. Task Routing (Phase 1): task profile, primary/fallback model, limits, source classes and `requires_knowledge_pack`.
3. Knowledge Sources (Phase 4): upload/review official documents, publish Knowledge Pack revision and show retrieval regression.

This is one Admin page, not a separate Knowledge Center. Admin operations are listed in `ACTIVE-MODULE-API-INVENTORY.md` and `contracts/openapi/platform.yaml`. Inference is internal only.

Permissions: `platform.ai.providers.read/manage`, `platform.ai.models.read/manage`, `platform.ai.routing.read/manage`, `platform.ai.knowledge.read/manage/publish`, `platform.ai.usage.read`, `tenant.ai.policy.read/manage`.

## 8. Secrets and egress
Provider keys use platform SecretStore. Custom base URLs are Platform-Admin-only. Reject loopback, link-local and cloud metadata endpoints; private/internal endpoints are allowed only when explicitly trusted in deployment config. Backend requires outbound HTTPS/DNS to the configured provider. Tenant users and project files cannot specify provider URLs.

## 9. Failure and cost control
- Missing provider, failed capability test, tenant opt-out or incompatible provider policy => no model call; deterministic/manual path continues.
- A task requiring Knowledge Pack with no active pack => only that task is skipped; no pretrained-knowledge substitution for vendor facts.
- Bounded timeout/retry/repair; never hold DB transaction during provider calls.
- Enforce per-call, per-import and per-tenant token/concurrency budgets.
- Record provider/model/task profile, tokens, latency, estimated cost, status, Skill/Prompt/Schema/Knowledge Pack versions and correlation ID. Never log raw source text or hidden reasoning.

## 10. Phase ownership
- Phase 0: SecretStore encryption foundation and deployment master-key injection.
- Phase 1: SecretStore integration, Admin Providers/Models/Task Routing, tenant AI policy and AIGateway.
- Phase 4: Knowledge Sources tab/API, source ingestion/approval, Knowledge Pack and Go EngineeringSkillRunner.

## Implementation update — 2026-11-11

The user-authorized protocol addition supports `openai_chat_completions` and `openai_responses` through the same Gateway; Responses uses typed text output, local schema validation and no model tools. Both adapters have synthetic protocol and scoped PostgreSQL/SecretStore integration coverage. This extends the protocol statement in §2; the remaining policy and module boundaries still apply.

Provider creation accepts optional `initial_model` (API model identifier, configured context budget and output limit), atomically creating the existing Model entity with the Provider. The Provider detail page manages its models and binds tested/enabled models to the existing Kickoff task profiles. Connection probing (`/models`) and synthetic model inference are separate actions; neither approves project data processing. Changes to model identity/budgets invalidate capability results. Activation checks the exact tested Provider revision. Model configuration does not enable the external AI process switch or tenant data policy.
