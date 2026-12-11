# tunnel-client Reliability Review Checkpoint

**Checkpoint ID:** `TCL-REL-CP-20261211-R0.1`  
**Status:** ACTIVE — READ-ONLY RELIABILITY REVIEW  
**Repository:** `tikannihc/tunnel-client`  
**Review branch:** `work/http-protocol-observation-v0.0.22`  
**Documentation branch:** `docs/reliability-checkpoint-r0.1`

## Canonical locations

- **Notion index:** [tunnel-client Reliability Review Checkpoint](https://app.notion.com/p/4334d9727ee3816694aced551df56b10)
- **Dropbox checkpoint / handoff folder:** [05_Session_Bridges/tunnel-client](https://www.dropbox.com/home/Hybrid-Workspace/05_Session_Bridges/tunnel-client)
- **Dropbox review evidence folder:** [04_Reviews/tunnel-client](https://www.dropbox.com/home/Hybrid-Workspace/04_Reviews/tunnel-client)
- **Dropbox CURRENT checkpoint:** [CURRENT — tunnel-client Reliability Review Checkpoint R0.1](https://www.dropbox.com/scl/fi/19ieb4j0qt2e15a321mfx/CURRENT-tunnel-client-Reliability-Review-Checkpoint-R0.1.paper?rlkey=ayusjbdxjj0wv7geklbqznblu&dl=0)
- **Dropbox checkpoint folder README:** [README — tunnel-client Checkpoint Folder](https://www.dropbox.com/scl/fi/g40csfb01jy0t9bdix4un/README-tunnel-client-Checkpoint-Folder.paper?rlkey=hn3roh3oflud0fx20fgjl8zxs&dl=0)
- **Dropbox review evidence README:** [README — tunnel-client Review Evidence](https://www.dropbox.com/scl/fi/vttcjx71kcjmj8twlueka/README-tunnel-client-Review-Evidence.paper?rlkey=jshlu6a3lokms730eryibrutr&dl=0)

## Current review state

The review is read-only. Source inspection has covered health-listener cleanup, client certificate lifecycle, dispatcher failure/retry behavior, Control Plane response posting, polling behavior, and ambiguous delivery scenarios. No source changes were made as part of this checkpoint.

### Open findings

- **FR-RSP-01 — Ambiguous Response Delivery and Server-side Idempotency:** OPEN; production service contract verification required. Do not change retry behavior or claim exactly-once semantics until server-side idempotency/deduplication is verified.
- **FR-POLL-01 — Ambiguous Command Delivery on Truncated Poll Response:** OPEN; production service contract verification required. The client does not enqueue partial response bodies; durable server redelivery after truncation remains unspecified by the inspected contract.
- **Health listener socket cleanup race:** unconfirmed hardening candidate.
- **Client certificate lifecycle:** certificate material is loaded at configuration construction; restart is required after replacement.

### Completed repository work

- PR #1: real Streamable HTTP observation integration test merged.
- PR #2: HTTP session lifecycle reset merged.
- PR #3: mTLS client certificate observability merged; focused tests/vet and Linux CI passed.
- PR #4: Linux CI pull request checks, full vet, and race tests merged.

## Approved boundaries

- Continue the review in GitHub Codespaces as primary runtime; Termux reliability testing is paused.
- Target Codespaces spend is **$0**. Do not enable paid billing or incur paid usage without separate explicit approval.
- Keep the reliability review read-only until a specific implementation scope is separately approved.
- Preserve the four pre-existing modifications in the verify worktree. Do not reset, stash, checkout, rebase, or overwrite them.
- This documentation branch contains checkpoint/navigation material only. It does not modify application source or the review branch.

## Next actions

1. Verify current official Codespaces quota/pricing and account billing guardrails.
2. Verify a reproducible Go 1.27.4 toolchain before preparing Dev Container configuration.
3. Confirm whether a connected GitHub action can provision a Codespace safely; otherwise provide user-operated UI steps.
4. Rerun relevant tests in Codespaces and capture exact evidence.
5. Verify production service semantics for response idempotency and command redelivery after truncated Poll responses.
6. Update FR-RSP-01 and FR-POLL-01 only from authoritative evidence.

## Governance

Notion is the long-term knowledge/governance layer, Dropbox stores handoffs and review evidence, and GitHub stores repository-adjacent documentation and code. None of these knowledge artifacts is a runtime source of truth.