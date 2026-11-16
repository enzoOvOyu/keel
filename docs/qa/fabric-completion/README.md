# Fabric stateful acceptance — 2026-11-16

This folder contains explicit Docker fixture evidence, not hardware UAT or production telemetry. Project: `6273789a-1f92-48db-9b45-10402741c46a`.

| Taskbook area | Actual evidence |
| --- | --- |
| F0–F4 fixed Network Input / stable CI / native Flows | setup.json, discovery.json; prior accepted baseline commits |
| F5 Cumulus on an already-installed supported NOS | ztp-eight.json; real DHCP DISCOVER/REQUEST/ACK239, download, state-changing script, callback and canonical association |
| F6 baseline/ports | baseline-result.json (8), port-result.json (8); native SSH device changes and actual reads, formal typed facts |
| F6 routing/BFD | routing-result.json (6 applicable targets); explicit peers/ASNs/BFD profile, not inferred neighbors or asserted convergence |
| F7 RoCE | roce-result.json (6); actual preset/PFC/ECN/TC/pools, not ASIC performance acceptance |
| F8 qualified scope / immutable actual snapshot | delivery.json; explicit completion for 8, exact lifecycle queries, revision-bound pages, idempotent replay, unchanged Planning |
| F8 actual observation / old actual history | operational-readback.json; 16 exact fixture LLDP observations, a down interface, older snapshot remains unchanged; adjacency is not Cable |
| F9 per-device failure | faults.json; connection refusal, command timeout/error and NOS mismatch; normal peer still succeeds |
| F9 browser | browser.json and 1440/1920 PNGs; configuration, per-device readback, actual facts, refresh and original Planning return |

The deliberately retained earlier failed executions show the fixed port-evidence variable shadowing and unlimited-buffer optional size issue. Result recovery reuses execution `cefe77b4-da2e-4c77-9f9d-0ec697019fbc`; it does not rerun the device commands. Later immutable snapshots/records do not rewrite prior evidence.

Focused database tests additionally cover endpoint ownership, typed temporal children, trusted field authority, repeated/out-of-order input, exact artifact parameters, independent approval, partial scope completion and wrong delivery rejection. Empty PostgreSQL migrations through 68, generation/client compilation/drift, TS/ESLint/build and API lint were run. API lint has 124 warnings and no errors; existing Flows build warnings remain. No benchmark here asserts a production SLO.

Conditional capabilities not proved or delivered by this fixture: ONIE/image installation or NOS upgrade, MLAG/other NOS/ASIC adapters, IP-dependent publication from Kickoff/IPAM, physical ASIC/lossless/field-cabling UAT. Existing Cumulus devices do not need those operations merely to pass this path. Hardware targets/credentials are still required for real hardware UAT. Provision and independent Acceptance are outside the task. Read the current contract baseline rather than treating a fixture as universal support.
