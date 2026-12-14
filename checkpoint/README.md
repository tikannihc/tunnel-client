# tunnel-client Reliability Review Checkpoint

**Checkpoint ID:** `TCL-REL-CP-20261211-R0.1`  
**Status:** ACTIVE — READ-ONLY RELIABILITY REVIEW  
**Repository:** `tikannihc/tunnel-client`  
**Review branch:** `work/http-protocol-observation-v0.0.22`  
**Documentation branch:** `docs/reliability-checkpoint-r0.1`

## Canonical locations

- **Notion index:** [tunnel-client Reliability Review Checkpoint](https://app.notion.com/p/4334d9727ee3816694aced551df56b10)
- **Notion end-to-end runtime/gate map:** [Termux MCP End-to-End Runtime & Gate Map](https://app.notion.com/p/4354d9727ee381e3b292ea07578c6576)
- **Notion cross-chat operating rules:** [Agent Operating Guide](https://app.notion.com/p/4174d9727ee381b99c3cd16ca39c3bc0)
- **Dropbox checkpoint / handoff folder:** [05_Session_Bridges/tunnel-client](https://www.dropbox.com/home/Hybrid-Workspace/05_Session_Bridges/tunnel-client)
- **Dropbox review evidence folder:** [04_Reviews/tunnel-client](https://www.dropbox.com/home/Hybrid-Workspace/04_Reviews/tunnel-client)
- **Dropbox CURRENT checkpoint:** [CURRENT — tunnel-client Reliability Review Checkpoint R0.1](https://www.dropbox.com/scl/fi/19ieb4j0qt2e15a321mfx/CURRENT-tunnel-client-Reliability-Review-Checkpoint-R0.1.paper?rlkey=ayusjbdxjj0wv7geklbqznblu&dl=0)
- **Dropbox checkpoint folder README:** [README — tunnel-client Checkpoint Folder](https://www.dropbox.com/scl/fi/g40csfb01jy0t9bdix4un/README-tunnel-client-Checkpoint-Folder.paper?rlkey=hn3roh3oflud0fx20fgjl8zxs&dl=0)
- **Dropbox review evidence README:** [README — tunnel-client Review Evidence](https://www.dropbox.com/scl/fi/vttcjx71kcjmj8twlueka/README-tunnel-client-Review-Evidence.paper?rlkey=jshlu6a3lokms730eryibrutr&dl=0)
- **CI Run #16 poll transport investigation:** [CI-RUN-16-POLL-TRANSPORT-FAILURE.md](CI-RUN-16-POLL-TRANSPORT-FAILURE.md)

## Current review state

The review is read-only. Source inspection has covered health-listener cleanup, client certificate lifecycle, dispatcher failure/retry behavior, Control Plane response posting, polling behavior, ambiguous delivery, Health/Readiness aggregation, Proxy Health, Metrics coverage, and Failure Detection/Recovery. No application source changes were made as part of this checkpoint.

### Open findings

- **FR-RSP-01 — Ambiguous Response Delivery and Server-side Idempotency:** OPEN; production service contract verification required. Do not change retry behavior or claim exactly-once semantics until server-side idempotency/deduplication is verified.
- **FR-POLL-01 — Ambiguous Command Delivery on Truncated Poll Response:** OPEN; production service contract verification required. The client does not enqueue partial response bodies; durable server redelivery after truncation remains unspecified by the inspected contract.
- **FR-METRIC-01 — Queue Backpressure Status:** VERIFIED BEHAVIOR; Queue Health reports StatusOK while state is backpressured. Monitoring that checks only Status may miss saturation. Whether this is a defect depends on intended Status semantics.
- **FR-METRIC-02 — Dispatcher Failure Metrics Coverage:** PARTIAL COVERAGE; Snapshot includes failures/timeouts while the inspected dispatcher Metrics file exposes latency and unsupported-channel count only. Wider metric registration/use not exhaustively verified.
- **FR-METRIC-03 — Delivery Metrics Coverage:** PARTIAL COVERAGE; Delivery Snapshot contains retry/terminal-failure details, but a dedicated OTel metric set was not found in inspected files.
- **FR-METRIC-04 — MCP Observation Metrics Coverage:** NEEDS WIDER SEARCH; passive protocol observations exist in Health Snapshot, but dedicated OTel metrics were not found in inspected files.
- **FR-METRIC-05 — Proxy Stale Observation:** REVIEW CANDIDATE; last-check/success timestamps exist, but inspected Checker/metrics code does not mark old observations Unknown/Stale.
- **FR-REC-01 — Dispatcher Failure Recovery after Dequeue:** VERIFIED DESIGN LIMITATION; Worker Pool Submit failure has inline fallback, but a subsequent processor failure is not locally requeued and no durable local recovery record was found in the inspected path.
- **FR-REC-02 — STDIO Child Restart Readiness:** REVIEW CANDIDATE; current child loss/restart is represented in MCP Protocol Observation, but inspected readiness wiring does not gate on current STDIO child state.
- **FR-REC-03 — Health Listener Failure Visibility:** REVIEW CANDIDATE; unexpected Serve termination is logged, but the inspected path does not update readiness or expose a dedicated listener-health component.

### Other observations

- Health listener close/remove race: unconfirmed hardening candidate.
- Client certificate material is loaded at configuration construction; restart is required after replacement.
- Response post failure after MCP execution can leave caller uncertainty; response POST retry is not MCP operation replay.
- Notification acknowledgment confirms successful write, not completed MCP processing.
- STDIO restart uses 100ms initial backoff, 5s maximum, and resets after 30s stable runtime. Exit policy requests parent shutdown.
- Proxy health checks recover on a later successful periodic check; the default interval is 60s.

## Health, Metrics, and Recovery review notes

- `/health` exposes passive diagnostic component snapshots; `/healthz` reports liveness; `/readyz` and the OTel readiness gauge use ReadinessGates, OAuth discovery, and MCP startup probe state. Diagnostic component status is not automatically aggregated into readiness.
- Poller retries with bounded exponential backoff (default 200ms–10s) and honors Retry-After. Queue saturation causes it to wait for capacity.
- QueueListener uses inline fallback when Worker Pool Submit fails. No local durable replay was found after a subsequent processor failure.
- STDIO child loss is detected through process exit and pipe failures. Restart policy replaces the child with a new generation and resets protocol/session evidence. Current STDIO child state is not a Readiness Gate in the inspected wiring.
- Proxy checks run immediately and periodically (default 60s), with unhealthy-to-healthy recovery on a later successful check.
- Unexpected Health Listener Serve errors are logged; no readiness update or dedicated listener-health component was found in the inspected path.

## Evidence and limitations

Inspected source paths and detailed findings are recorded in the Notion checkpoint and Dropbox CURRENT document. “Not found” means not found in inspected files, not proof of absence across all packages, exporters, or external monitoring. No production alert rules, production service internals, or fault-injection runtime tests were verified.

## Prioritized pending work

### P0 — Unblock the review runtime
1. Verify current GitHub Codespaces free quota, pricing, and account billing guardrails. Target spend: **$0**; stop if free-only use cannot be guaranteed.
2. Verify a reproducible Go 1.27.4 toolchain and prepare Dev Container configuration on the isolated setup branch.
3. Confirm a safe Codespaces provisioning path. If connected GitHub tools cannot create one, provide user-operated UI steps.

### P1 — Resolve delivery uncertainties
4. **FR-RSP-01:** Verify production Control Plane response POST idempotency/deduplication, duplicate request handling, and HTTP 404 semantics.
5. **FR-POLL-01:** Verify production command durability/redelivery when a Poll 200 response is truncated or the client crashes before processing.
6. In Codespaces, rerun relevant tests and vet on Linux; capture exact commands, outputs, Go version, and environment.

### P2 — Close test-coverage gaps
7. Add or propose focused tests for accepted-then-dropped Response POST, duplicate response/request ID behavior, notification write ambiguity, and truncated Poll response/no-partial-enqueue/redelivery. Confirm server contract before encoding expected production behavior.

### P3 — Failure Detection and Recovery Coverage
8. Review Poller failure/stall, prolonged queue backpressure, dispatcher worker failure, response delivery failure after MCP execution, MCP child restart/session reset, proxy failure/recovery, and health listener failure while runtime remains active. **Source review completed; findings FR-REC-01 through FR-REC-03 recorded.**

### P4 — Lower-confidence hardening candidate
9. Reassess the Doctor health-listener close/remove socket race after higher-priority items. Keep it unconfirmed unless reproducible evidence demonstrates impact.

## Approved boundaries

- Continue the review in GitHub Codespaces as primary runtime; Termux reliability testing is paused.
- Target Codespaces spend is **$0**. Do not enable paid billing or incur paid usage without separate explicit approval.
- Keep the reliability review read-only until a specific implementation scope is separately approved.
- Preserve the four pre-existing modifications in the verify worktree. Do not reset, stash, checkout, rebase, or overwrite them.
- No application source changes, new PRs, merges, runtime changes, or architecture changes are authorized by this checkpoint.

## Next actions

1. Verify official GitHub Codespaces free quota/pricing and account billing guardrails.
2. Verify a reproducible Go 1.27.4 toolchain before preparing Dev Container configuration.
3. Confirm whether a connected GitHub action can provision a Codespace safely; otherwise provide user-operated UI steps.
4. Verify production service semantics for response idempotency and command redelivery after truncated Poll responses.
5. Update findings only from authoritative evidence.

## Governance

Notion is the long-term knowledge/governance layer, Dropbox stores handoffs and review evidence, and GitHub stores repository-adjacent documentation and code. None of these knowledge artifacts is a runtime source of truth.

## Cross-chat reading protocol — Tunnel MCP and connectivity work

This section is the entry path for a new ChatGPT conversation or agent working on Tunnel MCP, Termux MCP, the ChatGPT MCP connector, Secure MCP Tunnel, tunnel-client, SSE/session behavior, polling, response delivery, or connectivity. It is an index and reading order, not a replacement for the linked canonical records.

### Required reading order

1. **Working agreement and Agent Operations:** Read the [Notion Agent Operating Guide](https://app.notion.com/p/4174d9727ee381b99c3cd16ca39c3bc0), especially Sections 3.2 (Cross-Chat and Workstream Initialization), 3.4 (Tool & Knowledge Map), 3.10 (Cross-Chat Continuity), and 3.13 (Cross-Project Agent Operations & Session Handoff). Section 3.13 is a user-agreed design direction; it is not implementation authorization.
2. **End-to-end topology and gates:** Read the [Termux MCP End-to-End Runtime & Gate Map](https://app.notion.com/p/4354d9727ee381e3b292ea07578c6576). Start with its executive status and system map; then inspect the relevant gate and evidence sections. Sections 25–27 record cross-source reconciliation, review-branch freshness, and Control Plane delivery semantics as of 2026-12-14.
3. **Tunnel-client reliability findings:** Read the [Notion Reliability Review Checkpoint](https://app.notion.com/p/4334d9727ee3816694aced551df56b10) for detailed findings, evidence, limitations, and open production dependencies. The client-side review is complete with open production dependencies; FR-RSP-01 and FR-POLL-01 remain OPEN.
4. **Repository source and tests:** Use the review branch `work/http-protocol-observation-v0.0.22` for current source review and the documentation branch `docs/reliability-checkpoint-r0.1` for this README. Verify the live branch tip and exact file revision before making claims or edits. The README is not a substitute for inspecting implementation or tests when the task depends on them.
5. **Task-specific Notion records:** For local Termux MCP or connector-path behavior, consult the [Termux Native MCP Public Tunnel Connectivity Test Record](https://app.notion.com/p/4324d9727ee381f5931cfb63d51edb41). For the connector SSE 429 incident, consult the [MCP Tunnel Connector SSE Probe 429 Incident Handoff](https://app.notion.com/p/4344d9727ee3816085bff0cebf545abc). Read MCP Service Hub security, compatibility, or integration records only when the task actually concerns that separate service.

### Mandatory reconciliation rules

- Distinguish the OpenAI Secure MCP Tunnel path from historical public-ngrok tests; evidence from one path does not establish the behavior of the other.
- Distinguish local Termux MCP session expiry, downstream MCP Streamable HTTP/SSE behavior, tunnel-client Poll/Response delivery, and hosted Control Plane behavior. They are separate boundaries.
- SSE stream reconnection/resumption is not equivalent to creating a new MCP session with `initialize`; Poll/Response retry is not MCP operation replay.
- Treat Notion as the durable knowledge and governance layer, GitHub as repository source/history, Dropbox as designated evidence/handoff storage, and the live runtime plus live tool catalog as the source for current process/tool state.
- Reconcile conflicting claims against the exact source revision, timestamps, and evidence. Preserve UNKNOWN or OPEN where the authoritative source is unavailable.
- Follow the existing approval boundary. Do not restart or terminate processes, delete MCP sessions, change credentials/configuration/permissions/tunnels, deploy, commit, create PRs, or merge unless the exact action is separately authorized. Never expose raw credentials or session headers.

### Current cross-source findings — 2026-12-14

- Current review-branch tip: `43e0542bb7bf35035ff66d11b6a1fc5989d77a58`.
- The client reads the complete Poll 200 body before decoding; a truncated body does not yield a partial command list for enqueue. Hosted durable redelivery remains unverified.
- Response POST 200 is accepted; 404 is classified by the client as already fulfilled or unknown and is not retried. Retryable statuses are 408, 429, 502, 503, and 504.
- An ambiguous notification transport failure after write is not retried to avoid duplicate delivery.
- These control-plane delivery rules do not create a replacement downstream MCP `initialize` and do not replay a failed MCP operation.
- **Gate status remains:** G12 OPEN; FR-RSP-01 OPEN; FR-POLL-01 OPEN.
