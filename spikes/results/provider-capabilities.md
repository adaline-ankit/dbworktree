# U9 provider-capability record

**Status:** Measured spike evidence, 2026-08-05  
**Provider under test:** PGSandbox `0.5.0` (`540cb5653460b345c3382d26465de54a8670666f`)  
**Release archive SHA-256:** `0980ceab655ca7033ed95c75790c39bcfd006698e778e797b6196129e4e8333f`

This record distinguishes behavior observed against a real provider from code-contract tests and paper-only mappings. It contains no database connection string, password, or reusable credential.

## Capability matrix

| Capability | Direct PGSandbox 0.5.0 | U9 adapter | Result |
| --- | --- | --- | --- |
| Exact binary preflight | `pgsandbox --version` returns `0.5.0` | Requires exactly `0.5.0` | Pass |
| Fresh isolated Postgres 18 workspace | `create_database` creates an owned database and role | Strict typed create result | Pass, live |
| Client correlation | `owner` plus arbitrary labels are returned by `list_databases` | Exact match on `owner`, `clientRequestId`, and `ownershipNonce` | Pass, live/manual and fixture |
| Provider-side idempotency | Labels are accepted but not unique | Never assumes uniqueness | Not available upstream |
| Lost create response | One exact label match can be rediscovered; duplicate labels are possible | One match resumes; zero/multiple/truncated/failing list quarantines | Pass with mandatory quarantine |
| Credential re-resolution | `get_connection_string` resolves from `databaseId` after a fresh CLI process | Returns a non-serializable authority value scoped to an approved consumer | Pass, live |
| Schema fingerprint | `schema_digest` returns digest version 3 and checksum | Strict typed credential-free result | Pass, live |
| Owned deletion | `delete_database` accepts the opaque resource ID | No free-form database name; exact ID only | Pass, live |
| Conflicting worktree isolation | Two incompatible `accounts` migrations produced distinct resource IDs and schema digests | Named migration is path-bound and receives authority only through child environment | Pass, live |
| Tool response schema version | Tool envelopes contain `ok`, `summary`, `result`, `warnings`, `errors`, and `detailHandles`, but no `schemaVersion` | Exact binary pin plus strict golden result schemas | Compatibility gap |
| Empty optional fields | Successful `list_databases` omits empty `failures` | Treats an omitted `failures` field as zero; unknown fields still fail closed | Pass, discovered live |
| One-shot command envelope | `with-database --result-format json` emitted `schemaVersion: 1` and cleanup outcome | Not used as the durable provider contract | Available direct only |
| Session termination distinct from delete | No adapter proof in U9 | Not advertised | Missing invariant |
| Provider-enforced unique request key | Duplicate correlation labels were accepted | Multiple matches quarantine; never guess or auto-delete | Missing invariant |

The upstream tool-envelope version gap is material. A future PGSandbox release must be treated as incompatible until its golden contract and live conformance tests pass. The adapter must not broaden its accepted JSON merely to make an upgrade succeed.

## MCP baseline comparison

The raw database baseline used [`@bytebase/dbhub` 1.2.0](https://github.com/bytebase/dbhub). A real stdio session requested MCP `2026-07-28`; DBHub negotiated `2025-11-25`. It exposed two tools:

- `search_objects`, with progressive name/summary/full schema discovery;
- `execute_sql`, a broad SQL execution surface.

DBHub successfully described the live `accounts` table. It did not supply a durable worktree lease, exact writer ownership, provider crash reconciliation, or a deterministic evidence subject. Its progressive disclosure is worth reusing; its broad SQL tool is not the U9 agent boundary.

The wrapper MCP boundary uses the [official Go SDK 1.7.0](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.7.0), negotiated `2026-07-28` in the in-memory stdio-equivalent test, and exposes exactly four tools:

1. `workspace_attach`
2. `lease_status`
3. `migration_run`
4. `evidence_finalize`

The current MCP test is contract-level with a fake application service. The live PGSandbox lifecycle and live conflicting-worktree migration run use the same adapter/core packages, but U9 does not yet contain a runnable broker that composes the live provider behind MCP. That is a deliberate, documented gap rather than a completed-product claim.

## Postgres.ai DBLab paper mapping

No second adapter was built. The [DBLab OpenAPI](https://postgres.ai/swagger-ui/dblab/) documents instance status, snapshot listing, clone create/read/update/delete/reset, and observation sessions/artifacts.

| dbworktree need | DBLab paper capability | U9 conclusion |
| --- | --- | --- |
| Fresh or production-shaped workspace | Create clone from a managed snapshot | Strong candidate for a later `snapshot-clone` capability |
| Opaque durable resource identity | Clone ID | Plausible binding; requires ownership/idempotency study |
| Reset | Reset clone | Provider-specific capability, not universal lease behavior |
| Cleanup | Delete clone | Requires exact ownership proof and live conformance |
| Schema fingerprint/diff | Not established from the inspected OpenAPI surface | Keep outside common capability until proven |
| Session terminate/revoke | Not established from the inspected OpenAPI surface | Do not claim parity |
| Evidence | Observation start/stop/summary/artifact endpoints | Potential evidence input, not a substitute for the subject manifest |

## Reproduction environment

- Host: Darwin `25.3.0`, arm64
- Go: `1.26.0`
- PostgreSQL client/server line: Homebrew PostgreSQL `18.4`; PGSandbox profile `local-pg18` on port `65432`
- Official MCP Go SDK: `1.7.0`
- Raw MCP baseline: DBHub `1.2.0`
- Node/npm used for baseline: `26.4.0` / `11.17.0`
- Repository commits exercised: `5d47dcd` and `c5e320e`

## Cleanup proof

Every resource created by the automated live tests was registered for exact-ID cleanup. The two earlier manual conflicting-worktree resources were explicitly deleted by ID. A final owner-filtered `list_databases` returned an empty `databases` array with `truncated: false`.
