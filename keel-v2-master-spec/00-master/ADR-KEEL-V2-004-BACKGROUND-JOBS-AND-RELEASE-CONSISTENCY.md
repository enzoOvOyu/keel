
# ADR-KEEL-V2-004 — Background Jobs, Release Consistency and Project Projection

Status: Accepted

## Decision 1: two execution categories
- Kickoff file parsing, normalization, reconciliation, projection refresh and other short platform background work use a bounded PostgreSQL-backed job table/worker. It supports lease, checkpoint, retry, idempotency and cancellation only at safe boundaries.
- Infrastructure execution (switch config, ZTP, OS install, firmware and other long-running device operations) uses Kestra through the Keel adapter in later phases.
- Do not build a generic workflow engine in Go. Do not send every read-only API call through Kestra.

## Decision 2: immutable handoff
- Kickoff scenario release is immutable and references exact source revisions and CMDB snapshot.
- Fabric/Provision plans pin the release they consumed.
- Upstream changes mark dependent plans/snapshots stale; they do not rewrite approved plans or active execution.
- ConsumerReceipt distinguishes release published from release consumed/accepted.

## Decision 3: Project overview
- Project Overview is a read projection over module-owned states.
- It does not own a global state machine, schedule tasks or change module lifecycle.
- Unknown source, not started, stale, blocked, ready and completed are distinct.

## Consequences
The first engineering phases need only PostgreSQL and MinIO. Kestra is introduced at the approved post-Topology phase. This avoids duplicating execution infrastructure while keeping large Kickoff imports reliable.

