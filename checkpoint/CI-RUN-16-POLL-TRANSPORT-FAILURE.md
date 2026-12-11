# CI Run #16 — Poll Transport Failure Test Investigation

**Date:** 2026-12-11  
**Repository:** `tikannihc/tunnel-client`  
**CI run:** `48790410913`  
**Base commit:** `43e0542bb7bf35035ff66d11b6a1fc5989d77a58`  
**Review branch checked out by CI:** `work/http-protocol-observation-v0.0.22`  
**Related branch:** `fix/poll-transport-failure-recovery-test`  
**Documentation branch:** `docs/reliability-checkpoint-r0.1`

## Observed CI result

- Go version: `1.27.4`.
- Full test job failed in `pkg/controlplane/internal`.
- Race test job failed at the same test and assertion.
- Failure location: `pkg/controlplane/internal/routing_test.go:1063`.
- Assertion: an error was expected, but the test received `nil`.
- `go vet` was skipped after the full test job failed.

Failing test: `TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands`.

## Confirmed mechanism

The failure is explained by Go's standard `net/http.Transport` retry behavior, not by a retry loop in `Poll`.

Relevant Go documentation: [net/http Transport](https://pkg.go.dev/net/http#Transport).

The documented conditions are met by this fixture:

1. The production client transport is created from `http.DefaultTransport` via `CloneDefault()`; the clone retains default connection pooling/keep-alive behavior.
2. `Poll` sends an idempotent `GET` request with no body.
3. The first test request returns a complete HTTP 409 routing-correction response. `pollStatusError` reads the small response body, allowing the successful connection to be reused.
4. The second request is therefore eligible to use a previously successful connection. The handler hijacks and closes it after receiving the request but before response headers.
5. Go's `http.Transport` may transparently retry an idempotent request after a network error on a previously used connection. The third handler then returns a successful Poll response, so the single `Poll` call returns nil error.

This explains why the assertion at line 1063 receives nil. The third server handler is the successful retry path. This is expected standard-library transport behavior under the documented conditions, not evidence of a production defect.

## Minimal test-only correction candidate

To preserve the test's intended assertion that Poll surfaces a post-write transport failure, prevent the second request from using a previously successful keep-alive connection. The narrowest fixture adjustment is to set `Connection: close` on the first 409 routing-correction response. The second Poll then uses a fresh connection; the server closes that connection after receiving the request, so the automatic retry condition is not met. The subsequent explicit Poll call can exercise the third handler and recover the command.

Alternative: configure only this test client's underlying transport with `DisableKeepAlives: true`. Prefer the response-scoped `Connection: close` adjustment if it proves sufficient and keeps the production client configuration untouched.

This is a proposed test-only adjustment, not yet implemented or authorized. Do not change production retry behavior.

## Current status

Investigation only. No production source change, test fix, new source commit, PR, or merge was performed as part of this checkpoint. The test file is `pkg/controlplane/internal/routing_test.go`.

CI run #16 checked out `work/http-protocol-observation-v0.0.22` at commit `43e0542bb7bf35035ff66d11b6a1fc5989d77a58`. Do not describe this CI run as testing the feature branch merely because `fix/poll-transport-failure-recovery-test` exists.

## Next steps

1. Obtain approval for the minimal test-only fixture adjustment.
2. Apply `Connection: close` to the first 409 fixture response, without changing production source or transport defaults.
3. Run the focused test and confirm the second Poll returns a `pollingTransportError`, with exactly two server requests at that point.
4. Run the explicit third Poll and confirm command recovery.
5. Re-run the full suite, `go vet`, and race test.

## Governance

Continue the existing read-only reliability review boundary. No source/runtime/configuration changes, PR, merge, or architecture change is authorized by this checkpoint.


## Implementation status — test fixture correction

**Approved:** 2026-12-11.  
**Branch:** `fix/poll-transport-failure-recovery-test`  
**Commit:** `8c479e3179e88d7f26664cc16d49b759e8098bfc`

Applied the approved test-only change in `pkg/controlplane/internal/routing_test.go`: added `w.Header().Set("Connection", "close")` to the first HTTP 409 routing-correction response. No production source, transport defaults, or runtime configuration were changed.

The updated fixture was read back from GitHub and the exact header was confirmed in the first-response handler.

**Focused test status: NOT RUN.** The connected Termux MCP endpoint was unavailable (ngrok endpoint returned HTTP 404), so no local test command could be executed. The repository's HTTP protocol workflow triggers on pull requests targeting `work/http-protocol-observation-v0.0.22`, pushes to `work/**`, or manual workflow dispatch. This fix branch is `fix/**`, so its push did not trigger that workflow; GitHub reports no push workflow run for the commit.

Next: restore a reachable test runtime or use an authorized CI path, then run:
`go test ./pkg/controlplane/internal -run '^TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands$' -count=1 -v`

Expected focused-test behavior: first Poll receives the 409 correction; second Poll returns `pollingTransportError` after the server has handled exactly two requests; third explicit Poll receives the recovery command. Do not claim the test passed until its actual output is captured.

After focused PASS, run the full package tests, `go vet`, and race test as separately recorded checks. No PR or merge has been created.


## Focused test result — PASS (2026-12-11)

Executed in the isolated local worktree `$HOME/projects/tunnel-client-poll-test` at detached HEAD `8c479e3`:

```text
=== RUN   TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands
=== PAUSE TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands
=== CONT  TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands
--- PASS: TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands (0.00s)
PASS
ok      github.com/openai/tunnel-client/pkg/controlplane/internal       0.031s
```

This is a real focused-test PASS, not a “no tests to run” result. The test was found and executed. The original observation worktree `tunnel-client-observation-verify` was not checked out or overwritten; its four modified files remain outside this test worktree.

**Superseding verification status (2026-12-11):** focused test PASS; full test suite FAILS in this Android/arm64 Termux environment because Unix-socket tests attempt to create sockets under `/tmp`, which is not writable by the Termux app UID; `go vet ./...` completed with no diagnostics; race testing is NOT SUPPORTED by the Android/arm64 Go toolchain (`-race is not supported on android/arm64`). No PR or merge.


## Android/Termux verification checkpoint — 2026-12-11

**Runtime:** Android/arm64, Termux; isolated worktree `$HOME/projects/tunnel-client-poll-test`, detached HEAD `8c479e3`.

### Results

- **Focused test:** PASS. The exact test `TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands` ran and passed (package result: `ok .../pkg/controlplane/internal 0.031s`).
- **Full suite:** FAIL in this Termux environment. Failures observed in `pkg/mcpclient`, `pkg/oauth`, `pkg/runtimehealth`, `pkg/transport`, and `pkg/localproxy`.
- **Localproxy detail:** failed tests include `TestStartRejectsOccupiedUnixIngressPath`, `TestLocalServerStopClosesActiveRequestsWithUnixIngress`, `TestLocalServerStopClosesActiveRequestsWithUnixControlPlane`, and `TestStartFrontsHTTPMCPServerOverUnixIngress`. The captured errors are attempts to open `/tmp/tc-mcp-*.sock` with `permission denied`.
- **Environment evidence:** Termux identity is UID/GID `10375` (`u0_a375`); `TMPDIR=/data/data/com.termux/files/usr/tmp`; `/tmp` is owned by `shell:shell` with mode `771`; a direct `touch /tmp/tunnel-client-permission-check` failed with `Permission denied`. This confirms the test environment cannot create files under `/tmp`.
- **go vet:** `go vet ./...` completed and returned to the shell prompt without diagnostics.
- **Race test:** NOT SUPPORTED on this runtime. Go returned `-race is not supported on android/arm64`.

### Interpretation and boundary

The focused test and vet check passed. The full suite is not a PASS; the observed failures are environmental Unix-socket path permission failures, not evidence of a production defect. The race detector could not run, so no race-test result is claimed. Do not change `/tmp` permissions or production code to work around this Termux limitation.

The test-only fixture correction remains commit `8c479e3179e88d7f26664cc16d49b759e8098bfc` on `fix/poll-transport-failure-recovery-test`. No production source change, PR, or merge was made. The original observation worktree and its four pre-existing modifications remain untouched.

### Next verification

Use the already selected Linux/Codespaces review runtime to run `go test ./...` and `go test -race ./...` (and capture exact output). Keep the current test-only scope; do not alter production transport behavior or Termux system permissions.


## P1 production-service contract review — 2026-12-11

Review scope: read-only inspection of the client protocol document, OpenAPI contract, client implementation, and test mock on `work/http-protocol-observation-v0.0.22`. No production-service source or runtime was changed.

### FR-RSP-01 — Ambiguous Response Delivery and Server-side Idempotency

**Client-side behavior confirmed:**

- `PostResponse` constructs the response using the original command `request_id` in the JSON body and original `shard_token` in `X-Tunnel-Shard-Token`.
- The request body and correlation headers are preserved across retries. Default response retry attempts: 3.
- Terminal JSON-RPC response POSTs retry transport failures and HTTP 408, 429, 502, 503, and 504. Other 4xx statuses are not retried. 429/503 may use `Retry-After`.
- Notification POSTs have a narrower rule: after the request has been written, a transport failure is ambiguous and is not retried.
- HTTP 200 is accepted. HTTP 404 returns nil to the caller and is recorded as `already_fulfilled_or_unknown`; the client does not replay MCP execution.

**Published contract evidence:**

- `docs/protocol.md` says 404 may mean the request was already fulfilled or is no longer pending, and says not to replay the MCP operation.
- `docs/openapi.json` defines response POST 404 as `pending_request_not_found`. Its error-code description groups already processed, expired, and never-existing requests under that code.
- The successful response body is an acknowledgement with `status: "ok"`.

**Unresolved production semantics:**

The published client contract does not specify whether a repeated identical response POST after an accepted-but-unacknowledged first POST returns the original acknowledgement, returns 404, or can cause duplicate response delivery. It does not establish server-side deduplication or exactly-once behavior. No authoritative tunnel-service handler/implementation or server integration test was available in the accessible evidence for this review.

**Status: OPEN.** Client retry behavior is understood; production idempotency/deduplication is not verified. Do not change retry logic or claim exactly-once behavior.

### FR-POLL-01 — Ambiguous Command Delivery on Truncated Poll Response

**Client-side behavior confirmed:**

- For HTTP 200, `Poll` calls `decodeCommands`.
- `decodeCommands` reads the complete body with `io.ReadAll` before JSON unmarshalling. A read failure returns `nil` commands and an error; partial bytes are not decoded or enqueued.
- EOF, unexpected EOF, and network read failures are treated as failed route observations. The caller receives no commands from that failed body.
- OpenAPI says a 200 response contains every command the client must process and 204 means no commands.

**Mock limitation:**

The test mock marks a scripted command as delivered before writing its poll envelope. Once marked delivered, the mock waits for its response and does not redeliver that command on another poll. This is mock behavior only and is not evidence of production queue semantics.

**Unresolved production semantics:**

Neither the inspected OpenAPI contract nor `docs/protocol.md` defines durable redelivery, visibility timeout, or acknowledgment behavior when the client loses the connection or receives a truncated 200 body after the service has begun delivering commands. The client correctly avoids partial enqueue, but the contract does not establish whether the command remains available for a later poll.

**Status: OPEN.** Production redelivery/acknowledgment semantics remain unverified. Do not claim at-least-once delivery or durable redelivery from the mock.

### Evidence references

- [Client response and poll implementation](https://github.com/tikannihc/tunnel-client/blob/work/http-protocol-observation-v0.0.22/pkg/controlplane/internal/tunnel_service_client.go#L612-L770)
- [Client Poll and full-body decode](https://github.com/tikannihc/tunnel-client/blob/work/http-protocol-observation-v0.0.22/pkg/controlplane/internal/tunnel_service_client.go#L854-L1159)
- [Protocol contract: response posting and retry rules](https://github.com/tikannihc/tunnel-client/blob/work/http-protocol-observation-v0.0.22/docs/protocol.md#L489-L762)
- [OpenAPI poll and response operations](https://github.com/tikannihc/tunnel-client/blob/work/http-protocol-observation-v0.0.22/docs/openapi.json#L800-L1400)
- [Mock poll/response delivery behavior](https://github.com/tikannihc/tunnel-client/blob/work/http-protocol-observation-v0.0.22/testsupport/mocktunnelservice/mock_tunnel_service.go#L939-L1030)

### Next evidence required

Obtain an authoritative tunnel-service implementation reference or service-owner contract clarification for:
1. duplicate response POSTs with the same tunnel, request ID, shard token, and payload after the first POST may have committed;
2. the state transition and acknowledgement behavior for a response whose request is already processed, expired, or unknown;
3. command retention/redelivery after a poll response is truncated or the client disconnects before receiving the complete body.

No source change, PR, merge, production request, or service mutation was performed.


## P2 test-coverage audit — 2026-12-11

Read-only inspection of test source on `work/http-protocol-observation-v0.0.22`. This is a source-coverage inventory, not a new test execution. No source or test files were modified.

### Existing coverage confirmed

**Response POST:**

- `TestPostResponseRetriesTransportFailureWithSameRequest` verifies a transport retry preserves the exact request body, headers, and caller deadline.
- `TestTunnelServiceClientPostResponseRetriesAfterAcceptedConnectionDrop` reads the first POST body, closes the connection, then returns 200 on the retry; it verifies two attempts and identical body.
- `TestPostResponseRetryAfterAndMalformedFallback`, `TestPostResponseDoesNotRetryNonRetryable4xx`, `TestPostResponsePreservesNotFoundTerminalSuccess`, and `TestRetryableResponseStatuses` cover retry delay, non-retryable 4xx, terminal 404, and the retryable status set.
- `TestPostResponseDoesNotRetryJSONRPCNotificationAfterAmbiguousFailure` covers the no-retry rule after a notification request has been written.
- `TestPostResponseRetriesJSONRPCNotificationBeforeCommit` and `TestPostResponseRetriesJSONRPCNotificationBeforeWriteWithRawHTTPLogging` cover safe pre-commit/pre-write notification retries.

**Poll response:**

- `TestTunnelServiceClientPollRejectsTruncatedHTTPBodyWithoutPartialCommands` verifies an HTTP body truncated after a complete command object but before the enclosing JSON envelope is complete returns an error and nil commands.
- `TestTunnelServiceClientDecodeCommandsRejectsTruncatedBodyWithoutPartialCommands` independently verifies the decoder does not expose partial commands.
- `TestPollRoutingTransportFailureAfterRequestWritePreservesRouteAndReturnsNoCommands` covers the separate post-write Poll transport-failure/routing recovery scenario. Its focused test was previously executed and passed.

### Remaining P2 gaps

1. **Accepted-then-dropped commit ambiguity:** the existing accepted-connection-drop test reads the first request body and closes the connection, but does not persist/commit a server-side response before closing. The second attempt returns 200. It therefore tests client retry and payload preservation, not a committed-first-attempt duplicate.
2. **Duplicate response behavior:** the existing 404 tests are single-request tests. They do not model a stateful service that commits the first response, loses the acknowledgement, then receives the identical retry and returns 404 (or the original acknowledgement). They also do not assert a single committed side effect.
3. **Production semantics remain outside client tests:** even a stateful test handler would only model a possible service behavior. It cannot prove production tunnel-service deduplication or queue semantics without authoritative service implementation or service-owned integration evidence.

### Coverage classification

- Accepted connection drop/client retry: **COVERED**, with no server commit modeled.
- Duplicate response after a possibly committed first POST: **GAP**.
- Notification ambiguity after write: **COVERED**.
- Notification retry before write/commit: **COVERED**.
- Truncated Poll body/no partial enqueue: **COVERED**.
- Production Poll redelivery after truncation: **UNVERIFIED**, not established by client tests.

### Next step and authorization boundary

The next useful test-only candidate is a stateful test handler that records one committed response, drops the first acknowledgement, then returns the documented duplicate/terminal outcome on the repeated identical POST. It should assert the exact request ID, shard-token header, payload equality, retry count, and single commit. This would improve client-side compatibility coverage but must not be described as production proof.

No new test, source change, PR, merge, Codespace creation/configuration, billing change, Support contact, or external contact was performed. Any test implementation requires separate explicit authorization. Actual test execution remains distinct from this source-coverage inspection.


## 16. Reliability Review Closure Handoff R0.1 — 2026-12-11

**Client review status: COMPLETE WITH OPEN DEPENDENCIES — CLOSURE RECOMMENDED.**  
**Production Service Contract Review: OPEN.**

### Client-side review ready for closure

The following review areas are complete based on the inspected client source, existing test coverage, and recorded test results:

- Client HTTP response retry behavior and request preservation.
- Poll response parsing and rejection of truncated bodies without partial command delivery.
- Notification retry safety boundaries.
- Poll routing transport-failure recovery fixture correction.
- P2 client test-coverage audit.

### Findings and disposition

- **FR-TEST-01 — Poll Recovery Fixture:** CLOSED. The minimal test-only fixture correction is committed as `8c479e3179e88d7f26664cc16d49b759e8098bfc`; the focused test ran and passed.
- **FR-TEST-02 — Truncated Poll Parsing:** COVERED. Existing tests verify truncated bodies return an error and no partial commands.
- **FR-TEST-03 — Response Retry Preservation:** COVERED. Existing tests verify retry request body/header preservation and notification retry boundaries.
- **FR-ENV-01 — Termux Unix Socket Limitation:** DOCUMENTED. Full `go test ./...` is not a PASS on this Termux environment because tests attempting to create Unix sockets under `/tmp` receive permission denied.
- **FR-ENV-02 — Android/arm64 Race Detector:** DOCUMENTED. The Go race detector is unsupported on this runtime; no race-test PASS is claimed.
- **FR-RSP-01 — Server-side Response Idempotency:** OPEN. Production duplicate-response and deduplication semantics remain unverified.
- **FR-POLL-01 — Production Command Redelivery:** OPEN. Durable redelivery/acknowledgment semantics after a truncated Poll response remain unverified.

### Closure boundary

The client-side reliability review can be treated as complete with the two production-service dependencies explicitly carried forward. This does not establish end-to-end delivery guarantees. Do not claim exactly-once response delivery, at-least-once command delivery, or durable redelivery without authoritative production-service evidence.

No production source changes, new test changes beyond the already approved fixture correction, PR, merge, Codespace creation, billing change, Support contact, or external contact are authorized or implied by this handoff.

### Remaining dependency

Obtain authoritative tunnel-service implementation evidence or service-owner contract clarification for:
1. Duplicate response POST behavior after the first POST may have committed but its acknowledgement was lost.
2. Command retention/redelivery and acknowledgment behavior after a Poll 200 response is truncated or the client disconnects before receiving the complete body.

Until that evidence is available, keep FR-RSP-01 and FR-POLL-01 OPEN.

### Next action

Close the client-side review record with the above limitations preserved. Keep the Production Service Contract Review as a separate OPEN workstream; reopen only when authoritative service evidence becomes available.
