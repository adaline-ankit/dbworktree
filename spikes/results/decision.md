# U9 decision: NARROW

**Decision date:** 2026-08-05  
**Decision owner:** Initial maintainer  
**Unit:** U9, PGSandbox-overlap kill shot and contract spike

## Decision

Proceed only with the narrow product wedge: **a durable Git-worktree lease and independently verifiable evidence layer above PGSandbox**.

Do not build a new local Postgres lifecycle engine, a universal database MCP server, a SQL chat client, a desktop UI, or a second provider adapter. Do not call the project an alpha yet.

This is `narrow`, not `go`, because U9 proved required mechanisms and exposed real contract gaps but did not run repeated, matched coding-agent tasks. There is no evidence yet that the wrapper improves safe task completion by the PRD threshold versus direct PGSandbox.

## What was proven

| Question | Evidence | Result |
| --- | --- | --- |
| Can PGSandbox be pinned and parsed without human output? | Strict `0.5.0` adapter, golden fixtures, live create/list/connect/digest/delete | Yes, with an unversioned-envelope compatibility gap |
| Can a lost create response be recovered safely? | Exact owner/request/nonce rediscovery; duplicate-label experiment; zero/multiple tests | Yes only for exactly one match; otherwise quarantine |
| Can authority be recovered after restart from an opaque ID? | Fresh CLI connection resolution using only `databaseId`; non-serializable authority type | Yes |
| Can two incompatible worktrees avoid collision? | Live Postgres 18 migrations into two owned resources; different IDs and schema digests | Yes |
| Can a lease survive process restart without persisting a DSN? | Atomic secret-free catalog reopen/resume/revoke tests | Yes for the U9 lease model |
| Can evidence identity be deterministic? | Stable subject root across artifact ordering and occurrence metadata; tamper test | Yes |
| Can the agent surface stay small? | Official MCP Go SDK `1.7.0`, protocol `2026-07-28`, exactly four tools | Yes at contract level |
| Does the wrapper beat direct PGSandbox? | No repeated matched agent benchmark yet | Unknown |

## Incremental value over direct PGSandbox

Direct PGSandbox already owns the hard local database mechanics: database/role lifecycle, TTL, credential injection, schema digest, and exact owned cleanup. Rebuilding these would make this repository weaker.

The wrapper demonstrated three additions that are not merely alternative syntax:

1. A lease is owned by an exact Git worktree/code state and resumes independently of an MCP session.
2. Agent calls route through an opaque lease and never choose a database or receive connection authority.
3. Finalization separates a deterministic evidence subject root from occurrence metadata and verifies artifacts independently.

These additions remain product hypotheses until a matched agent benchmark shows that they improve recovery, evidence completeness, or safe completion enough to justify another layer.

## Precisely scoped next unit

U1 may begin only in this narrowed form:

- productionize the lease state machine and secret-free catalog around a pinned PGSandbox adapter;
- add durable provisioning intent/outcome journaling and broker fencing before claiming crash safety;
- independently publish and verify the evidence bundle format;
- compose the four MCP tools through the real application service and run official conformance;
- retain PGSandbox for lifecycle, schema digest/diff, and owned deletion;
- build the matched benchmark beside the implementation, not after it.

The next unit must not include a native local provider, arbitrary SQL tool, provider-neutral semantics not supported by conformance, hosted control plane, or GUI.

## Gates before any alpha claim

1. Run frozen raw-DBHub, direct-PGSandbox, and wrapper arms with identical model, tasks, repositories, token/tool budgets, provider version, and deterministic validators.
2. Repeat enough seeds to report variance and all failures, not only successful demos.
3. Meet at least one PRD useful-work threshold against direct PGSandbox: +15 percentage points safe task completion, or statistically indistinguishable completion with 30% fewer manual recovery interventions and at least 90% independently verifiable evidence completeness.
4. Demonstrate durable intent reconciliation by killing the broker after external create and delete side effects, not only by simulating a lost runner response.
5. Replace the U9 host child runner with the verified OCI isolation contract before calling migrations sandboxed. Docker was installed on the test host but its daemon was unavailable, so U9 proved path binding, environment-only authority, bounded output, and known-secret redaction—not OCI containment.
6. Connect the real provider-backed application service through MCP and pass protocol conformance plus real Codex/Claude Code smoke tests.
7. Prove revocation terminates active sessions rather than equating deletion with revocation.

## Stop or upstream triggers

- Stop the standalone product if direct PGSandbox reaches the same safe completion and evidence/recovery quality without materially more intervention.
- Upstream the strict adapter/recovery changes if PGSandbox accepts client-enforced uniqueness or a versioned tool envelope.
- Publish only the evidence verifier/benchmark if users bypass the lease for raw DSNs or the broker adds friction without measured safety value.

## Security observations

- PGSandbox tool envelopes are not versioned. Exact binary pinning and golden/live compatibility tests are mandatory.
- Correlation labels are not provider-unique. Multiple exact matches are ambiguous and must never trigger guessed deletion.
- The catalog and MCP payload tests contain no connection string. Connection authority exists only in a non-serializable value and the approved child environment.
- The U9 boundary does not defend against an unrestricted same-user host agent invoking provider binaries directly.
- Repository code authorized to use the disposable database can deliberately encode its authority. Known values are redacted from captured output, but the honest guarantee is scoped authority and cleanup, not impossible non-disclosure.

## Verification commands

Credential-free default suite:

```text
go test ./...
go test -race ./...
go vet ./...
git diff --check
```

Opt-in live tests require an isolated `PGSANDBOX_HOME`, the pinned PGSandbox binary, and PostgreSQL 18 `psql`:

```text
DBWORKTREE_TEST_PGSANDBOX_BIN=<pinned-path> go test -count=1 -run TestLiveLifecycle -v ./spikes/providers/pgsandbox
DBWORKTREE_TEST_PGSANDBOX_BIN=<pinned-path> DBWORKTREE_TEST_PSQL_BIN=<psql-path> go test -count=1 -run TestLiveConflictingWorktrees -v ./spikes/kill-shot
```

The test code never prints resolved authority. Live tests delete their exact owned resources in cleanup handlers.
