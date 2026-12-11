# CI Run #16 — Poll Transport Failure Test Investigation

**Date:** 2026-12-11  
**Repository:** `tikannihc/tunnel-client`  
**CI run:** `48790410913`  
**Base commit:** `43e0542bb7bf35035ff66d11b6a1fc5989d77a58`  
**Review branch:** `work/http-protocol-observation-v0.0.22`  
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

## Evidence and interpretation

The test server's second request handler hijacks and closes the connection without sending response headers. Its third request handler returns a successful Poll response containing a command. The test invokes `Poll` once for the second request and receives `nil` error, contrary to the expected transport failure.

This strongly suggests an automatic retry below the `Poll` call, potentially by Go `net/http` Transport for an idempotent GET on a reused connection. The exact retry layer and conditions are not yet confirmed. This is a test-level observation, not proof of a production defect.

Do not change production retry behavior until the transport behavior and intended contract are verified.

## Current status

Investigation only. No production source change, test fix, new source commit, PR, or merge was performed as part of this checkpoint. The test file is `pkg/controlplane/internal/routing_test.go`.

CI run #16 checked out `work/http-protocol-observation-v0.0.22` at commit `43e0542bb7bf35035ff66d11b6a1fc5989d77a58`. Do not describe this CI run as testing the feature branch merely because `fix/poll-transport-failure-recovery-test` exists.

## Next steps

1. Inspect `newHTTPTestServer` and the actual HTTP client/Transport configuration.
2. Confirm whether the successful third request is caused by `net/http` automatic retry or another internal retry layer.
3. Make failure injection deterministic without allowing a transparent retry to satisfy the `Poll` call.
4. Re-run the focused test, full suite, `go vet`, and race test.
5. Change production code only if evidence demonstrates a production behavior defect.

## Governance

Continue the existing read-only reliability review boundary. No source/runtime/configuration changes, PR, merge, or architecture change is authorized by this checkpoint.
