# CMDB executable fact contract

`contracts/openapi/cmdb-facts.yaml` owns the CMDB HTTP contract and version. `./scripts/generate.sh` derives both reference-only CMDB entry files from it, including the former design-package location. The platform OpenAPI root references those operations. `Cmdb*` schema and `cmdb*` operation names avoid collisions with IAM/AI. [Current module versions](../README.md#1-正式-http-契约)

The acceptance objective is that **Topology, Fabric and Provision continuously share the same engineering facts**, not merely that five CMDB screens have endpoints.

- CMDB owns CI identity, model revisions, expectations/physical components, endpoints, connections, placement, observations, immutable fact revisions and IPAM.
- Kickoff owns scenario readiness, immutable Release and ConsumerReceipt. `contracts/schemas/cmdb-consumer-release.schema.json` freezes the shared handoff; CMDB does not create Releases.
- Three consumer APIs require published Release + exact CMDB revision + one typed section. Their section DTOs reuse the same canonical records, use bounded cursor pages and never fall back to current data. Get the revision manifest independently through `/cmdb/revisions/{revisionId}`.
- Topology owns stage aggregation/layout/trace; Fabric owns Blueprint/Intent/configuration; Provision owns execution and consumes Kickoff target profiles. These fields do not belong in CMDB projections.
- Observation writes require authenticated source/collector, evidence, policy revision and typed field groups. Read `/cmdb/authority-policy` to discover the applicable immutable policy. Verified/locked values require controlled authority resolution. Planning, IPAM, target configuration and scheduler writes cannot be smuggled into arbitrary JSON.
- Large IP plans are assembled through bounded upserts into one draft. Commit is atomic for the full draft and records exact IP/CMDB revisions. Publication failure retries Kickoff publication, not allocation; a committed unpublished plan is not Fabric-consumable.
- GPU UUID, DCGM, PCI BDF and MIG keys use explicit scope/epoch and valid/recorded time. Conditional wire validators and database constraint definitions in database contract §12 are complementary; generating a client does not implement SQL constraints.

Run from repository root:

```sh
npm run api:lint
./scripts/generate.sh
./scripts/check-generated.sh
(cd services/api && go test ./internal/cmdbcontract ./internal/cmdbclient ./internal/platform/httpapi)
./node_modules/.bin/tsc -p apps/web/tsconfig.json --noEmit
```

Generated outputs: `packages/contracts/openapi.json`, `packages/contracts/cmdb.json`, root TypeScript types, Go server types/interfaces and `services/api/internal/cmdbclient/generated.go` HTTP client. TypeScript uses the existing openapi-fetch client. Contract cases and representative payloads live in `contracts/examples/`; tests validate Draft 2020-12 source/identity/IP/Release rejection cases as well as valid shared facts.

The contract is not a declaration that CMDB handlers, migrations, hardware adapters or future consumer services are implemented. Their acceptance must test the frozen transaction/authorization/historical-read invariants against PostgreSQL and real APIs.
