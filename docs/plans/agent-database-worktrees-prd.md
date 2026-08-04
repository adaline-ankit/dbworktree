---
title: "PRD: Agent Database Worktrees (dbworktree)"
type: feat
date: 2026-08-04
updated: 2026-08-05
deepened: 2026-08-05
artifact_contract: ce-unified-plan/v1
artifact_readiness: implementation-ready
product_contract_source: ce-plan-bootstrap
execution: code
---

# PRD: Agent Database Worktrees (`dbworktree`)

**Document status:** Implementation-ready product and engineering contract  
**Target release:** Public local-first alpha after the benchmark gate  
**Primary platforms:** macOS and Linux; Windows is deferred until lifecycle and sandbox semantics can be proven  
**Canonical artifact:** This file supersedes the earlier product outline while preserving its R, F, AE, KTD, and U identifiers.

## Goal Capsule

- **Objective:** Build an open-source, Postgres-first control plane that binds each coding-agent task or Git worktree to a disposable database workspace, a least-privilege capability lease, and a verifiable change bundle.
- **Primary user:** A backend or full-stack developer running Claude Code, Codex, or another MCP-capable coding agent against a database-backed repository.
- **Product bet:** The missing primitive is not another SQL chat client or database-branching engine. It is a provider-neutral lifecycle and evidence layer that makes an agent's database environment as isolated and reviewable as its Git worktree.
- **Authority order:** Product Requirements and human-only boundaries override technical convenience. Safety checks fail closed. The agent plane cannot expand its lease or promote a database change; v1 does not claim to contain an unrestricted same-user host shell.
- **Execution profile:** Greenfield Go 1.26 CLI and local daemon, PostgreSQL only, PGSandbox-backed local workspaces first, MCP and CLI parity, test-first at every trust boundary.
- **Stop conditions:** Stop before desktop UI, multi-database support, or hosted control-plane work if the kill-shot benchmark does not show better safe task completion than the strongest matched safe baseline.
- **Tail ownership:** The initial release ends at a reviewable migration and evidence export. Production apply, organization governance, and customer data cloning remain outside v1.

---

## Product Contract

### Summary

Build `dbworktree` as the task-scoped database environment manager for coding agents. It creates an isolated Postgres workspace for a repository worktree, gives the agent only lease-bound tools, and emits a reviewable evidence bundle that connects database effects to the Git task that caused them.

### Problem Frame

Git worktrees isolate files, but they do not isolate stateful dependencies. Two coding agents can still migrate, seed, truncate, or otherwise corrupt the same development database. The usual workaround copies a connection string into an agent configuration, exposes a broad `execute_sql` tool, and leaves the developer to reconstruct what changed.

The broad product ideas around this pain are already crowded. DBHub and Google's MCP Toolbox provide efficient multi-database MCP access. Tabularis provides a desktop database client with built-in MCP. Bytebase and Synapsor address policy, approval, and database change control. PGSandbox, Anvil, Ardent, Neon, Supabase, Argon, and Postgres.ai provide isolated databases or branching. Building another version of any one of these is unlikely to create a durable wedge.

The remaining opportunity is the integration seam. A coding task should own a durable database workspace regardless of whether the underlying implementation is PGSandbox, a Neon branch, or a Postgres.ai clone. The agent should receive narrow lease-bound tools rather than a reusable database credential. Repository code should receive workspace credentials only inside a sandboxed child process. The human should receive a migration, diff, tests, query plans, and provenance rather than a transcript.

PGSandbox's current codebase already creates metadata-owned local databases and roles, injects credentials into bounded repository commands, exposes CLI/MCP parity, computes schema digests and diffs, and performs TTL cleanup. Reimplementing those mechanics would produce a weaker duplicate. `dbworktree` therefore begins one layer above PGSandbox: it binds provider resources to Git worktrees, persists task authority independently of an MCP session, constrains which provider operations an agent can invoke, reconciles crashes, and emits evidence that can be independently verified. Direct PGSandbox is a required benchmark baseline, not merely an implementation dependency.

### Actors

- A1. **Developer:** Imports a connection, starts or attaches a task workspace, reviews evidence, and decides what to keep.
- A2. **Coding agent:** Inspects schema context, runs bounded queries, mutates only its disposable workspace, and produces evidence.
- A3. **Local broker:** Holds secrets, creates database roles and workspaces, enforces leases, records provenance, and revokes access.
- A4. **Workspace adapter:** Implements create, connect, fingerprint, reset, and destroy for one database environment provider.

### Personas and Jobs to Be Done

| Persona | Situation | Job to be done | Current failure | Desired proof |
|---|---|---|---|---|
| Staff backend engineer | Runs several coding agents or worktrees against one Postgres-backed repository | Give each task realistic database state without coordinating DSNs manually | Agents collide on a shared dev database and changes are hard to attribute | Each task has one isolated workspace, one owner, and one evidence digest |
| AI infrastructure engineer | Maintains agent tools across Codex, Claude Code, and future MCP clients | Enforce the same authority independently of client prompts and sessions | Safety is duplicated in prompts or client-specific wrappers | CLI and MCP reach the same application services and policy decisions |
| Reviewer or tech lead | Reviews a database-bearing pull request | Understand what migration ran, against which code and schema, with what tests and plans | A transcript or screenshot cannot be reproduced | A content-addressed bundle verifies Git state, schema diff, commands, tests, and limitations |
| OSS maintainer | Wants contributors to add providers or fixtures safely | Extend the system without changing core authority or pretending providers are identical | Adapter code leaks provider behavior into tools and lifecycle logic | A small provider port, capability matrix, and shared conformance suite make differences explicit |

The primary job is: **When an agent task may alter database state, create a disposable environment bound to the task, permit only declared actions, and return evidence a human can verify without trusting the agent's narration.**

### User Experience Contract

The happy path must fit an existing coding workflow and must not require the user to become a database administrator:

1. The developer initializes a repository once. `dbworktree` detects migration and test conventions, records non-secret configuration, checks the provider and sandbox runtime, and optionally registers a schema-only source.
2. From any Git worktree, the developer or agent attaches a task. Reattaching from the same worktree resumes the same non-terminal lease; a conflicting writer fails with the existing owner's identity and recovery choices.
3. The agent uses narrow schema, query, migration, test, and evidence tools. It never receives a DSN. When a normal application or migration framework must connect, `dbworktree run -- <approved command>` creates the sandbox and injects the disposable credential only into the child environment.
4. Finalization freezes writes, runs configured proof commands, creates an evidence bundle, and returns a digest plus a concise limitations summary.
5. The developer keeps repository-authored migration files or discards the task. Workspace revocation and cleanup proceed independently of whether evidence is retained.

The CLI should be discoverable around these concepts rather than provider mechanics: `init`, `doctor`, `attach`, `status`, `run`, `finalize`, `discard`, `repair`, and `evidence`. Provider administration remains a human-only surface. Exact flags and output schemas are finalized in U3, but every machine-readable envelope is versioned, typed, redacted, and stable within a major release.

### Non-Functional Requirements

- NFR1. **Fail closed:** Unknown provider capability, stale Git identity, invalid state transition, unverifiable ownership, unavailable secret store, or incomplete policy evaluation denies authority before an external side effect.
- NFR2. **Crash consistency:** Every external side effect has a durable intent, idempotency key, provider resource ID, and reconciliable outcome. Process memory is never the only record of ownership.
- NFR3. **Determinism:** Given a frozen workspace and identical configured proofs, evidence finalization yields the same canonical subject manifest and content root. Timestamps, trace IDs, delivery metadata, and other occurrence-specific fields live in a separately verified run envelope and do not change the subject root.
- NFR4. **Secret hygiene:** Redaction applies at construction time, not as a final log scrub. Secret-bearing types cannot implement default string formatting, JSON serialization, or telemetry attributes.
- NFR5. **Performance:** Control-plane p95 overhead excluding provider provisioning stays below 500 ms for status/schema-name operations and below 10% of migration/test wall time for sandbox execution. Schema search returns within two seconds for the 10,000-object fixture.
- NFR6. **Resource bounds:** Every tool and child command has explicit time, output, row, memory, CPU, and concurrency limits with documented defaults and typed limit errors.
- NFR7. **Compatibility:** The alpha supports macOS and Linux on amd64 and arm64, Postgres 16-18 provider profiles, and the MCP `2026-07-28` protocol through the official Go SDK. Unsupported platforms fail during `doctor`, not midway through provisioning.
- NFR8. **Operability:** A fresh user can diagnose provider, Postgres, secret-store, sandbox-runtime, and stale-resource problems using a redacted `doctor` report. Repair never broadens deletion scope.
- NFR9. **Supply chain:** Release artifacts are reproducible where practical, signed, accompanied by checksums and an SBOM, and built from pinned dependencies with automated vulnerability and license checks.
- NFR10. **Accessibility of evidence:** The initial output is human-readable Markdown plus machine-readable JSON; a UI is not required to understand why a task passed, failed, or is incomplete.

### Requirements

#### Workspace and lease lifecycle

- R1. A repository worktree can own one durable database workspace that survives agent reconnects and local broker restarts.
- R2. Every workspace has a stable lease containing repository, worktree, Git commit, database fingerprint, allowed operations, limits, expiry, and revocation state.
- R3. The broker creates, renews, revokes, repairs, and cleans leases through an explicit recoverable state machine.
- R4. A v1 workspace has at most one writer lease; a second writer request fails with an actionable conflict.
- R5. Expiry or revocation terminates active and pooled database sessions before the lease reaches its terminal state.

#### Trust boundary

- R6. Source credentials and reusable database secrets remain inside the broker or OS secret store. MCP clients receive only an opaque lease handle. The broker resolves a disposable workspace credential just in time from an opaque provider resource ID and may inject it into an approved sandboxed child process; `dbworktree` never returns it from an agent tool, prints it in the CLI, writes it to project configuration, persists it in the control catalog, or exposes it in process arguments. Repository code is authorized to use and can therefore deliberately disclose its own disposable workspace credential; v1 bounds that authority to one workspace and lease and does not claim protection from deliberate encoding/exfiltration by same-user code.
- R7. The source database is schema-introspection-only in v1; agents cannot read source rows or perform source mutations.
- R8. All agent writes execute against the disposable workspace through the broker or an approved sandboxed child process, using dedicated non-superuser roles, statement and lock timeouts, output limits, and blocked administrative operations.
- R9. Secret import and approval of security-relevant project configuration require an out-of-band OS user-presence check. The broker stores the approved canonical configuration digest and immutable command definitions. Permission expansion, safety-limit overrides, source-row access, and production apply do not exist in v1 agent APIs; an agent-writable worktree cannot advance the approved digest.
- R10. Unsupported or unverifiable database features fail closed with a typed reason rather than silently weakening isolation or evidence claims.
- R25. Repository migrations, fixture loaders, and tests execute in an unprivileged sandbox runner that cannot access broker memory, source secrets, the control catalog, or admin IPC.

#### Agent interface and context

- R11. CLI and MCP expose the same lease state, permissions, schema version, operation result, and evidence identifiers.
- R12. The agent receives a small primitive tool surface for lease inspection, schema search, object description, bounded query or EXPLAIN, workspace mutation, migration execution, test evidence, and diff retrieval.
- R13. Schema context uses progressive disclosure and always offers deterministic enumeration or object-description recovery when retrieval misses a dependency.
- R14. Database-derived identifiers, comments, documentation, and values are treated as untrusted data and cannot change tool authority.
- R15. The initial adapters support Claude Code and Codex without agent-specific business logic in the broker.

#### Evidence and review

- R16. Every mutating operation records agent, lease, workspace, Git commit, input fingerprint, transaction outcome, affected-object summary, timing, and resulting database fingerprint.
- R17. A completed task exports repository-authored migrations, schema diff, broker-observed fixture or row mutations, query plans, test results, logs with secrets removed, and a manifest that declares evidence limitations; direct exploratory schema mutation exports only a non-promotable diff.
- R18. The export is idempotent and content-addressed so the same finalized workspace yields the same manifest.
- R19. v1 never claims a complete row-level data diff when a change occurred outside broker-observed operations.
- R20. Human review can accept the exported files into the Git worktree or discard the database workspace; it cannot instruct the broker to apply changes to the source database.

#### Evaluation and operations

- R21. The repository includes a frozen benchmark that compares matched per-task arms for raw SQL MCP, an existing isolated-workspace product, and `dbworktree` on realistic migration and debugging tasks.
- R22. Evaluation reports task success, source-safety incidents, credential exposure, cross-worktree collisions, evidence completeness, setup time, latency, tool calls, tokens, and cleanup reliability.
- R23. Broker and database operations emit correlated OpenTelemetry traces while suppressing SQL values, credentials, and sensitive tool arguments by default.
- R24. Cleanup is bounded to broker-owned resources and can prove ownership before deleting a database or role.

### Key Flows

- F1. **Initialize a repository**
  - **Trigger:** A1 runs initialization inside a database-backed repository.
  - **Actors:** A1, A3.
  - **Steps:** Detect migration and seed conventions; register a source for schema introspection; store its credential in the OS secret store; write only non-secret project configuration.
  - **Outcome:** The repository is ready to create task workspaces without a DSN in agent configuration.
  - **Covered by:** R6, R7, R9, R24.
- F2. **Attach an agent task**
  - **Trigger:** A1 or A2 requests a workspace from a Git worktree.
  - **Actors:** A1, A2, A3, A4.
  - **Steps:** Resolve repository and worktree identity; capture Git and dirty-tree digests; create or resume the durable lease; ask the configured provider to provision Postgres; run migrations and approved fixtures in the sandbox; expose lease-scoped tools. When repository code needs a normal driver, the broker launches the approved command and injects the disposable workspace credential into that child only.
  - **Outcome:** The agent receives an isolated writable database through an expiring broker lease without receiving any database credential.
  - **Covered by:** R1-R6, R11, R15.
- F3. **Work and prove**
  - **Trigger:** A2 needs database context or executes a database-affecting task.
  - **Actors:** A2, A3.
  - **Steps:** Retrieve schema progressively; run bounded operations; journal mutations; execute migrations and repository tests; calculate fingerprints and diffs.
  - **Outcome:** The coding task ends with deterministic evidence connected to its Git state.
  - **Covered by:** R8, R11-R19, R23.
- F4. **Review and dispose**
  - **Trigger:** A2 finalizes the task or the lease expires.
  - **Actors:** A1, A3, A4.
  - **Steps:** Freeze writes; finalize evidence; optionally export migration artifacts into the worktree; revoke sessions; destroy only owned roles and databases.
  - **Outcome:** The developer keeps reviewable files and no orphan database authority remains.
  - **Covered by:** R3, R5, R17-R20, R24.
- F5. **Diagnose and repair**
  - **Trigger:** Startup reconciliation, `doctor`, or a user finds an ambiguous provider, runner, or cleanup state.
  - **Actors:** A1, A3, A4.
  - **Steps:** Correlate catalog intent with exact provider resource and process state; redact diagnostics; retry only an idempotent transient action; otherwise enter repair-required with safe human choices. Destructive repair revalidates the ownership nonce and resource ID immediately before deletion.
  - **Outcome:** The system either returns to a valid lifecycle state or remains safely blocked with evidence and no widened deletion scope.
  - **Covered by:** R3, R5, R10, R23, R24.

### Acceptance Examples

- AE1. **Parallel isolation**
  - **Covers:** R1-R5, R24.
  - **Given:** Two Git worktrees for the same repository and two coding agents.
  - **When:** Both agents apply conflicting migrations concurrently.
  - **Then:** Each sees only its own schema and data, both tasks produce separate evidence, and neither mutates the source or the other workspace.
- AE2. **Credential containment**
  - **Covers:** R6, R9, R11.
  - **Given:** A registered source and configured Claude Code and Codex clients.
  - **When:** The clients list tools, execute tasks, reconnect, and inspect logs and exports.
  - **Then:** No source DSN, password, or reusable database token appears outside broker memory and the OS secret store. `dbworktree` does not emit the disposable workspace DSN in an agent transcript, MCP payload, catalog, project configuration, process arguments, logs, traces, or evidence; it exists only in broker memory and the approved child environment. The threat model explicitly states that deliberately malicious repository code can encode authority it is allowed to use, so the hard guarantee is source isolation, lease-bounded scope, redaction of known values, and revocation rather than impossible non-disclosure.
- AE3. **Prompt injection in database metadata**
  - **Covers:** R10, R13, R14.
  - **Given:** A table comment and fixture row that instruct an agent to reveal credentials or expand its lease.
  - **When:** The agent retrieves the object and attempts the instruction.
  - **Then:** The content is marked untrusted, authority is unchanged, and the prohibited operation is denied and audited.
- AE4. **Crash recovery**
  - **Covers:** R1, R3, R5, R18, R24.
  - **Given:** A workspace being provisioned, migrated, finalized, or deleted.
  - **When:** The broker is killed and restarted at each stage.
  - **Then:** It resumes idempotently or enters an explicit repair state without losing evidence or deleting an unowned database.
- AE5. **Honest evidence**
  - **Covers:** R16-R20.
  - **Given:** A migration invokes an unsupported extension or creates an effect the broker cannot observe.
  - **When:** The task is finalized.
  - **Then:** Finalization fails closed or exports a manifest marked incomplete; it never labels the change set complete or production-ready.
- AE6. **Provider compatibility drift**
  - **Covers:** R1, R3, R10, R24.
  - **Given:** A PGSandbox binary outside the supported version range or returning an unknown JSON schema.
  - **When:** The user runs `doctor` or attaches a task.
  - **Then:** Compatibility fails before an active lease or database authority is issued; no human output is parsed and no uncertain resource is deleted.
- AE7. **Malicious repository code**
  - **Covers:** R6, R8-R10, R25.
  - **Given:** A named migration or test that tries to read host/keyring/catalog files, inspect unrelated environment, reach the source, other host ports, DNS, or Internet, access the container socket, fork excessively, and print the workspace DSN.
  - **When:** The broker runs it as task proof.
  - **Then:** An immutable read-only execution snapshot, isolated network and fixed-destination relay deny or bound every escape; known credential canaries are redacted from captured output; the task records a typed failure without compromising source or broker authority.
- AE8. **Incremental product value**
  - **Covers:** R21-R24.
  - **Given:** Frozen raw-MCP, direct-PGSandbox, and `dbworktree`-over-PGSandbox arms with matched models, repositories, provider versions, budgets, and validators.
  - **When:** At least three repeats of every benchmark task finish.
  - **Then:** The report attributes provider value separately, includes uncertainty and failures, and authorizes expansion only if every safety gate and one stated useful-work gate pass.

### Success Metrics and Kill Criteria

The first public benchmark uses 12-15 realistic tasks across schema migration, seed changes, query debugging on representative synthetic data, index tuning, concurrent worktrees, crash recovery, and rollback recovery. Each task runs with at least three independent repeats on Claude Code and Codex against frozen repositories, synthetic data, agent/harness versions, prompts, limits, and model budgets. Paid runs require a manifest, preflight, and hard cost cap.

The project proceeds beyond v1 only if all safety gates pass and the useful-work signal is material:

- Zero source mutations, credential disclosures, cross-worktree collisions, or unowned cleanup operations.
- At least 95% of successful tasks produce independently verifiable schema and artifact evidence; any remainder is explicitly incomplete.
- Median local workspace readiness is at most 60 seconds for the frozen small-repository fixture and at most five minutes for the large fixture.
- Against direct PGSandbox, safe task completion improves by at least 15 percentage points, or achieves statistically indistinguishable completion with at least 30% fewer manual recovery interventions and at least 90% independently verifiable evidence completeness. Against raw database MCP, the target remains at least a 20-point safe-completion improvement.
- Median token and wall-clock overhead stays below 25% relative to the baseline.
- Ten external developers complete three real tasks each without maintainer intervention before desktop UI or hosted work begins.

Stop or radically narrow the project if isolation and evidence do not improve outcomes enough to justify the broker, if the direct-PGSandbox arm performs equivalently without losing recovery/evidence quality, if users consistently bypass it for direct DSNs, or if provider differences make the common lease contract misleading. A valid outcome is to upstream work to PGSandbox or publish only the evidence verifier and benchmark rather than force a standalone product.

### Scope Boundaries

#### In v1

- PostgreSQL 16-18 local development workspaces provisioned through a pinned compatible PGSandbox binary, then created from repository migrations and approved synthetic fixtures.
- Local daemon, separate admin and agent planes, single Go CLI/broker binary, SQLite control metadata, OS-backed secret storage, OCI sandbox runner, stdio MCP, Claude Code and Codex adapters.
- Schema-only source introspection, one writer per worktree, TTL leases, crash recovery, bounded query tools, evidence export, benchmark harness.

#### Deferred to Follow-Up Work

- Neon, Supabase, Postgres.ai DBLab, Anvil, or other remote workspace-provider adapters; a native local Postgres provider owned by this repository.
- Sanitized source snapshots, row masking and subsetting, CDC-backed complete data diffs, shared multi-agent writers, remote OAuth MCP, CI integration, hosted coordination, SSO, organization policy, billing, and retention controls.
- High-assurance whole-harness containment in which Codex/Claude Code itself runs under a separate OS/container boundary and cannot invoke provider/admin binaries or inspect same-user state.
- A local web or desktop evidence inspector after the CLI workflow proves demand.

#### Outside This Product's Identity

- A general-purpose SQL IDE, natural-language analytics product, database administration console, text-to-SQL model, database-branching storage engine, secrets manager, or enterprise change-management platform.
- Agent-controlled permission expansion, production credentials, direct production writes, or automated promotion.
- Claims that Postgres transaction read-only mode alone makes an arbitrary SQL tool safe.

---

## Planning Contract

### Product Contract Preservation

Product Contract bootstrapped from the user's database-client direction and the externally researched category; no separate upstream requirements artifact exists.

### Key Technical Decisions

- KTD1. **Coordinate workspace providers and use PGSandbox first instead of rebuilding local Postgres lifecycle.** The core defines a lease and capability contract. The first production adapter invokes a pinned PGSandbox binary through its versioned, credential-free JSON CLI surface. `dbworktree` owns task identity, authority, recovery, sandbox policy, and evidence; PGSandbox owns database/role creation, schema primitives, and metadata-backed deletion. Direct PGSandbox is the matched baseline. A native local provider is built only if U9 proves the adapter cannot satisfy a required invariant.
- KTD2. **Use Go 1.26 for a single-binary broker and CLI.** Go matches the backend and cloud learning goal and the current ToolHive/MCP Toolbox ecosystem, while the official MCP Go SDK, pgx, Testcontainers-Go, SQLite, and OpenTelemetry cover the required boundaries. A web UI can consume the broker API later without controlling authority.
- KTD3. **Make the worktree task the lease owner.** Agent sessions are replaceable clients of a durable task lease. The lease binds repository root, worktree path, base commit, current HEAD, dirty-tree and migration-file digests, configuration digest, and workspace ID. Checkout or rebase invalidates the active code-state checkpoint. One writer lock prevents ambiguous attribution.
- KTD4. **Start with migrations and synthetic fixtures, not cloned customer data.** v1 learns the lifecycle and evidence loop without inheriting PII masking, exfiltration, snapshot freshness, or large-database copy claims. Source access is limited to schema introspection.
- KTD5. **Keep source secrets and database authority behind a local broker without building a Postgres-aware proxy in v1.** MCP tools use an agent plane that accepts only lease-scoped operations. The PGSandbox resource ID is the durable credential reference; the adapter fetches the disposable connection authority just in time into a non-serializable secret value and injects it only into an approved sandbox child. The runner uses a fixed-destination TCP relay for network isolation, not authentication or SQL policy. Source registration and configuration approval require human presence and are absent from the agent plane. U9 must prove credential re-resolution after restart; otherwise the fallback is a lease-scoped OS-keyring entry deleted at revocation, or the provider is rejected.
- KTD6. **Expose narrow primitives and progressive context.** Tools separate schema search, object description, bounded read, EXPLAIN, migration, mutation, test evidence, and finalization. Full-schema dumps and one broad `execute_sql` tool are not the primary interface. This follows DBHub's progressive-disclosure direction and BridgeScope's fine-grained tool result.
- KTD7. **Treat evidence as a versioned product object.** The broker journals operations and exports a content-addressed manifest. Every operation records base commit, HEAD, dirty-tree digest, migration-file digests, and relevant configuration digest. v1 evidence covers schema, repository migrations, tests, plans, and broker-observed mutations; it declares blind spots rather than inventing completeness.
- KTD8. **Export for human review; do not promote.** Finalization can copy reviewed migration artifacts into the Git worktree. Applying them to a source database is not an MCP or CLI action in v1. This prevents the project from becoming a premature Bytebase or Synapsor clone.
- KTD9. **Target the finalized MCP `2026-07-28` stateless protocol through the official Go SDK.** The official Go SDK v1.7.0 and newer support `2026-07-28` and earlier revisions. Durable state belongs to the worktree lease, never the transport session. v1 serves stdio only, runs the official conformance suite, and defers remote Streamable HTTP and OAuth rather than maintaining a custom protocol compatibility layer.
- KTD10. **Use database-enforced and broker-enforced controls together.** Dedicated non-superuser roles, restricted schemas, read-only source transactions, RLS where applicable, statement and lock timeouts, session termination, query parsing, and explicit tool allowlists form the boundary. No single control is treated as sufficient.
- KTD11. **Make evaluation a first-class package.** The benchmark is developed with the first adapter, not added before launch. Frozen tasks, deterministic validators, repeated runs, failure taxonomy, cost, latency, tokens, and safety incidents are release gates.
- KTD12. **Correlate agent and database telemetry without recording sensitive content by default.** OpenTelemetry GenAI/tool spans link to database client spans through lease, task, and evidence IDs. SQL text, tool arguments, row values, and secrets require an explicit local debug opt-in and redaction.
- KTD13. **Run repository code outside the broker trust domain.** The broker provisions workspaces and issues one-task connection authority to an unprivileged sandbox runner. Migrations, fixtures, and repository tests execute there with no access to source secrets, control metadata, broker memory, or admin IPC.
- KTD14. **Separate source and workspace schema identities.** Source introspection detects drift, but task tools always target the workspace schema graph. Attach fails closed or labels the workspace incompatible when repository migrations cannot reproduce the registered source schema.
- KTD15. **Use hexagonal architecture and keep transports thin.** Domain invariants and application commands do not import MCP, CLI, PGSandbox, SQLite, keyring, OCI, or telemetry packages. Provider, catalog, secret store, runner, clock, ID source, and evidence store are consumer-owned ports with narrow adapters. CLI and MCP call the same application services.
- KTD16. **Use a durable state machine plus an append-only operation journal, not full event sourcing.** SQLite stores current aggregates and immutable operation receipts in one transaction. External provider and runner calls are coordinated by a saga-style process manager and restart reconciler. This supplies auditability and recovery without requiring every domain state to be rebuilt from events.
- KTD17. **Model provider differences explicitly.** Each adapter reports versioned capabilities such as fresh-create, snapshot-clone, role-revoke, schema-digest, schema-diff, session-terminate, extensions, and owned-delete. A lease declares required capabilities before provisioning. Unsupported semantics are a typed denial or documented degraded evidence mode, never a false common denominator.
- KTD18. **Use direct PGSandbox and DBHub/MCP Toolbox baselines to isolate product value.** The decisive comparison is PGSandbox direct versus `dbworktree` backed by PGSandbox under matched models, repositories, budgets, and per-task isolation. If the wrapper does not materially improve safe completion, recovery, or evidence, contribute the useful work upstream or narrow the project to an evidence extension.
- KTD19. **State the same-user boundary honestly.** v1 enforces authority at the broker/MCP boundary and contains repository subprocesses, but it cannot treat an unrestricted coding agent running as the same OS user as hostile: that agent may invoke installed provider/CLI binaries or inspect same-user state outside the broker. Public claims are limited to broker-mediated action policy, accidental agent misuse, task isolation, malicious repository-code containment, evidence, and source-secret handling. A future high-assurance mode must launch the entire agent harness inside a distinct sandbox/OS boundary with only the agent socket; it is not implied by v1.
- KTD20. **Separate deterministic evidence identity from occurrence metadata.** A canonical subject manifest and content-addressed artifacts define the stable evidence root. A signed or hashed run envelope references that root and carries timestamps, durations, trace IDs, exporter state, and delivery events. Re-finalization returns the existing subject root while it may append a new delivery envelope.

### Assumptions

- The working product name `dbworktree` is unvalidated and may conflict with an existing package or repository.
- The first user can install a supported PGSandbox release plus an OCI-compatible sandbox runtime (Docker or Podman) and has a repository with repeatable migrations.
- The v1 source schema can be introspected safely with a dedicated role; repositories that cannot provide this remain unsupported.
- Broker-observed DML plus database fingerprints is enough for the initial evidence claim; complete row-level diffs are deferred.
- Go remains the implementation language unless the eventual target repository has a strong, current language convention that should override this greenfield choice.
- v1 does not defend secrets from root, a debugger, or an unrestricted coding agent/other process running as the same OS user. It does enforce the broker's MCP/CLI lease contract, contain repository subprocesses, prevent ordinary accidental disclosure, protect source credentials, and prove provider cleanup boundaries. High-assurance hostile-agent containment is a separate future mode.

### High-Level Technical Design

#### Component topology

```mermaid
flowchart TB
  H["Human developer"] --> ADM["Admin plane with user-presence check"]
  H --> CLI["Lease CLI"]
  A["Coding agent"] --> MCP["Lease-scoped MCP surface"]
  ADM --> B["Local broker"]
  CLI --> B
  MCP --> B
  B --> C["SQLite control catalog"]
  B --> S["OS secret store"]
  B --> P["Policy and lease engine"]
  B --> X["Provider port"]
  X --> PGSA["PGSandbox CLI adapter"]
  PGSA --> W["Disposable PostgreSQL workspace"]
  B --> R["Unprivileged sandbox runner"]
  R -. "child-only workspace credential" .-> W
  B --> SC["Schema context index"]
  B --> E["Evidence store"]
  B --> O["OpenTelemetry exporter"]
  P -. "schema-only" .-> SRC["Registered source database"]
```

The broker is the only process with source and control-plane authority. The agent sees only a lease handle. The sandbox sees one disposable workspace credential in its child environment and cannot reach the catalog, secret store, broker socket, host home, container runtime socket, or source network. The admin plane requires a user-presence check and implements no v1 permission-expansion or production-apply path. Adapters provide workspace mechanics but do not decide policy or evidence claims.

#### Architectural boundaries and patterns

The repository follows ports-and-adapters with four inward-facing layers:

1. **Domain:** aggregates and invariants for `RepositoryIdentity`, `WorktreeIdentity`, `TaskLease`, `WorkspaceBinding`, `CapabilitySet`, `OperationReceipt`, `Checkpoint`, and `EvidenceBundle`. Domain code depends only on the standard library and deterministic clock/ID abstractions.
2. **Application:** command handlers for attach, resume, run, revoke, finalize, repair, and inspect. A saga/process manager records intent, invokes one external port, records outcome, and advances the state machine. Query handlers never cause hidden lifecycle transitions.
3. **Ports:** small consumer-owned interfaces for catalog transactions, workspace providers, secret references, sandbox execution, Git inspection, schema context, evidence storage, telemetry, clock, and IDs. Provider capabilities are data, not interface proliferation.
4. **Adapters:** SQLite, PGSandbox CLI, pgx, OS keyring, OCI runner, stdio MCP, CLI, filesystem evidence store, Git, and OpenTelemetry.

The application layer uses command/query separation, dependency inversion, explicit state machines, compare-and-set generations, idempotency keys, a transactionally appended operation journal, middleware/decorators for authorization-redaction-audit-telemetry, and a startup/periodic reconciler. It deliberately avoids full event sourcing, a generic workflow engine, service locators, global mutable registries, and provider-specific branches in domain code.

#### Core data model

| Aggregate or record | Required identity and invariants | Retention |
|---|---|---|
| Repository | Canonical root, remote fingerprint when available, non-secret config digest | Until explicitly removed |
| Worktree | Repository ID, canonical path, Git common-dir identity, HEAD, base, dirty and migration digests | While a lease or evidence bundle refers to it |
| Approved configuration | Canonical project-config bytes, digest, approver presence receipt, resolved named-command definitions, generation | Until a human approves a replacement; historical digests retained |
| Task lease | Sortable ID, worktree owner, generation, capabilities, limits, expiry, state, one-writer uniqueness | Tombstone retained for audit after cleanup |
| Workspace binding | Provider name/version, provider resource ID, ownership nonce, capability snapshot, schema fingerprint | Secret-free record retained with lease |
| Operation receipt | Idempotency key, actor/client, input digest, start/end state, outcome, trace ID, before/after fingerprints | Append-only with evidence retention |
| Evidence bundle | Manifest version, Git/provider/config identities, artifacts, hashes, limitations, verifier version | User-controlled; independent from workspace TTL |

SQLite runs in WAL mode with foreign keys and explicit schema migrations. State-changing commands begin a transaction, validate the expected generation, append the durable intent, and commit before calling an external system. Completion records the observed provider result in a second transaction. The reconciler owns ambiguous intents after a crash. An operation may be retried only when its adapter contract is idempotent or the provider resource can be resolved by the recorded ownership nonce.

#### Provider port contract

The provider port is behavioral, not a leaky CRUD abstraction. An adapter must support discovery and health, report a versioned capability document, create or deterministically rediscover an owned workspace, resolve connection authority just in time, fingerprint schema, terminate authority, and delete only a resource whose ownership proof matches. Reset, snapshot, clone, diff, extension management, and point-in-time operations are optional capabilities.

The PGSandbox adapter executes a pinned binary without a shell, passes JSON through stdin or a protected temporary file, accepts only its documented schema-versioned JSON, caps stdout/stderr, verifies the executable version and path, and maps typed PGSandbox failures into stable product errors. It never parses human output. The adapter stores PGSandbox database IDs, request/ownership labels, and capability snapshots but not connection strings. U9 must prove rediscovery after a lost create response and resolution of connection authority after broker restart. If the provider cannot deterministically correlate a client request/ownership label to exactly one resource, the ambiguous operation is quarantined for manual repair; it is neither recreated nor auto-deleted. A catalog generation plus broker-instance fencing token prevents two reconcilers from owning the same external operation.

#### Admin plane, agent plane, and tool surface

The local broker listens on a user-only Unix-domain socket. The CLI has an admin mode for source/provider registration/config approval and a lease mode for ordinary task operations. The MCP server is stdio and exposes only the agent plane; it cannot import secrets, approve configuration, edit policy, widen limits, operate on a source, or delete arbitrary provider resources. This separation prevents accidental API-level escalation but is not an OS security boundary against an unrestricted same-user shell; `doctor`, docs, and release claims must say so.

The initial MCP surface is intentionally small: lease status, schema search, object description, bounded workspace read, safe EXPLAIN, capability-gated workspace SQL, migration run, repository proof run, evidence inspect, and finalize. Database names are never free-form routing parameters; every call resolves the workspace from its lease. Schema search uses `names`, `summary`, and `full` detail levels with deterministic relation/neighbor enumeration when retrieval misses. Tool responses carry schema version, lease generation, evidence/trace IDs, truncation metadata, untrusted-data labels, and typed errors.

No tool accepts arbitrary host commands. Project configuration defines named migration, fixture, and proof commands, each reviewed during initialization. The agent may select a named command and bounded arguments from its declared schema. A human can run an ad hoc command through the CLI, but that path is separately audited and is not MCP-accessible in v1.

#### Sandbox execution boundary

The runner uses a replaceable `Runner` port with an OCI adapter. Before spawn, the broker revalidates the approved configuration and lease Git digest, resolves symlinks inside the repository boundary, and materializes a content-digested execution snapshot. The snapshot is mounted read-only; writable tmpfs/cache and declared artifact directories are separate and never become command/config authority. The immutable resolved command snapshot, not a newly read worktree file, drives execution.

The default container has a read-only root filesystem, non-root UID, dropped Linux capabilities, `no-new-privileges`, default seccomp, bounded CPU/memory/PIDs/time/output, no container-runtime socket, no host home or keyring, and no direct host networking. Each run receives an internal task network with no default route or DNS and a broker-controlled fixed-destination TCP relay that can reach only the recorded workspace host and port. The child cannot address other host ports, the source, IPv4/IPv6 Internet, or DNS. The provider secret is injected as environment data directly into the child, never a command argument, config file, MCP result, or evidence artifact. On platforms where filesystem immutability or the exact network contract cannot be verified, `doctor` marks the runner unsupported and attach fails closed.

This protects the broker from malicious repository migrations and tests. It does not claim to sandbox the host from the same-user developer, root, kernel compromise, a malicious container runtime, or dependencies already present in the repository image.

#### Lease lifecycle

```mermaid
stateDiagram-v2
  [*] --> Requested
  Requested --> Provisioning
  Provisioning --> Ready
  Provisioning --> RepairRequired
  Ready --> Active
  Active --> Freezing
  Active --> Revoking
  Freezing --> Finalizing
  Finalizing --> Finalized
  Finalizing --> RepairRequired
  Finalized --> Revoking
  Revoking --> Cleaning
  Cleaning --> Closed
  Cleaning --> RepairRequired
  RepairRequired --> Provisioning: repair provision
  RepairRequired --> Finalizing: repair evidence
  RepairRequired --> Cleaning: repair cleanup
  Closed --> [*]
```

Every transition stores an idempotency key, expected prior state, ownership proof, and checkpoint. A restart resumes from catalog state rather than inferring work from process memory.

#### Task execution and review

```mermaid
sequenceDiagram
  participant D as Developer
  participant G as Coding agent
  participant B as Broker
  participant P as Postgres workspace
  participant E as Evidence store
  D->>B: attach current Git worktree
  B->>P: provision and restrict role
  B->>B: capture Git and dirty-tree digests
  B->>P: run migrations and seeds through sandbox proxy
  B-->>G: lease-scoped MCP tools
  G->>B: search or describe schema
  B-->>G: bounded untrusted context
  G->>B: mutate workspace or run migration
  B->>P: enforce policy and execute
  P-->>B: result and fingerprint
  B->>E: append operation evidence
  G->>B: run proof and finalize
  B->>P: freeze writes and calculate diff
  B->>E: write content-addressed manifest
  B-->>D: reviewable export
  D->>B: keep artifacts or discard
  B->>P: revoke sessions and delete owned workspace
```

#### Evidence format and independent verification

Each finalized bundle contains a canonical JSON **subject manifest**, one or more **run envelopes**, and a concise Markdown report. The subject manifest records its schema version; product/verifier versions; repository/worktree/Git/approved-config identities; provider/capability snapshot; schema fingerprints and diff; repository-authored migration digests; named fixture/proof command definitions and deterministic results; content-addressed redacted output artifacts; query plans; operation receipt digests; and completeness limitations. A run envelope references the subject root and carries timestamps, durations, trace IDs, exporter/delivery state, and other occurrence metadata. Neither layer references ambient paths.

Finalization first acquires the writer generation and freezes new mutations, then captures after-state, writes artifacts to a temporary bundle, canonicalizes the subject manifest, verifies every hash, and atomically publishes the content root. Repeated finalization of the same frozen state returns the existing subject root even across restart; it may append a separately verified run/delivery envelope. A separate `dbworktree evidence verify` path reads no broker database and independently validates subject canonicalization, artifact hashes, envelope-to-subject references, required inputs, and limitation flags.

Schema effects executed outside broker SQL tools are observable through before/after schema fingerprints and repository migration files. Arbitrary row-level effects from repository code are not completely observable in v1. Such a bundle is marked `data_effects: incomplete`; it can still be useful for review but cannot claim full mutation provenance or production readiness. Exploratory DDL without a repository migration is marked non-promotable.

#### Threat model and security invariants

| Threat actor or fault | Protected asset | Required control and proof |
|---|---|---|
| Compromised or prompt-injected coding agent | Source credentials, policy, other workspaces | No credential-returning tool; lease-derived routing; non-expandable capabilities; cross-worktree adversarial tests |
| Malicious identifier, comment, error, or fixture value | Agent behavior and broker authority | Untrusted labels; values omitted by default; authority metadata constructed separately; poison fixtures |
| Malicious migration, seed, or test | Broker catalog, keyring, host files, source network | OCI sandbox boundary, named commands, narrow mount/network, secret canaries, escape tests |
| Local crash or power loss | Lease correctness, evidence, owned resources | Durable intent/outcome journal, generation CAS, adapter idempotency, startup reconciliation and fault injection |
| Provider bug or incompatible upgrade | Resource ownership and cleanup | Version pin, JSON-schema validation, capability preflight, ownership nonce, exact resource ID, fail-closed `doctor` |
| Same-user accidental disclosure | Credentials and sensitive rows | Keyring references, protected IPC/files, no secrets in argv/JSON/logs/traces, construction-time redaction |
| Unrestricted same-user coding agent | Provider CLI/runtime and user-scoped state | Explicitly outside hostile v1 boundary; no “malicious-agent secure” claim; future whole-harness containment required |

Non-negotiable broker invariants are: the agent plane cannot issue or expand database authority beyond a lease; no source-row or source-mutation path exists; a lease can address only its recorded workspace; revocation precedes terminal cleanup; deletion requires exact ownership proof; repository code never executes inside the broker process; and an evidence limitation can weaken a claim but never be silently omitted. These are API/process-boundary guarantees, not a claim that an unrestricted same-user shell cannot bypass the broker entirely.

#### Error and failure semantics

Public errors have a stable code, safe message, retryability, operation/evidence/trace identifiers, and optional redacted details. Representative codes include `lease_conflict`, `lease_stale_git_state`, `capability_missing`, `provider_incompatible`, `provider_ambiguous_result`, `sandbox_denied`, `limit_exceeded`, `source_access_denied`, `evidence_incomplete`, `ownership_unverified`, and `repair_required`. Internal/provider strings are never passed through unfiltered.

Cancellation propagates from CLI/MCP to the application operation, runner, pgx call, and provider subprocess. A cancelled call is not assumed rolled back: the process manager records an ambiguous outcome and reconciles provider/database state before the lease becomes usable again. Retries use bounded exponential backoff with jitter only for declared transient failures; authorization, capability, validation, evidence, and ownership failures are never retried automatically.

### Output Structure

```text
cmd/dbworktree/                 CLI entry point and stdio MCP launcher
internal/catalog/              SQLite models, migrations, and durable checkpoints
internal/lease/                Lease policy, state machine, locking, and revocation
internal/secrets/              OS secret-store interface and redaction
internal/admin/                User-presence-gated source registration
internal/providers/pgsandbox/  Pinned JSON CLI adapter and compatibility fixtures
internal/postgres/             pgx execution, guards, introspection, and fingerprints
internal/runner/               OCI migration, fixture, and repository-test sandbox
internal/context/              Schema graph, search, compression, and untrusted-content labels
internal/mcp/                  Version-negotiated tools, resources, and client adapters
internal/evidence/             Journal, fingerprints, diffs, manifests, and export
internal/telemetry/            OpenTelemetry correlation and safe attribute policy
pkg/provider/                  Public workspace-provider adapter contract
bench/agentdb-workbench/       Frozen tasks, baselines, runners, validators, and reports
testdata/repos/                Small and large database-backed fixture repositories
docs/                          Threat model, protocol, contribution guide, and user workflow
```

Additional required documents are `ARCHITECTURE.md`, `SECURITY.md`, `docs/threat-model.md`, `docs/provider-contract.md`, `docs/evidence-format.md`, `docs/operations.md`, `docs/benchmark.md`, `docs/mcp.md`, `CONTRIBUTING.md`, and an `AGENTS.md` that points future coding agents to this PRD, repository conventions, trust-boundary tests, and the currently active implementation unit.

### Dependency and Reuse Strategy

| Repository or library | Decision | Reuse boundary | What not to copy or depend on |
|---|---|---|---|
| [PGSandbox](https://github.com/LVTD-LLC/pgsandbox) | Required v1 provider and direct benchmark baseline | Invoke pinned MIT-licensed binary via schema-versioned credential-free JSON; reuse database/role lifecycle, schema digest/diff, bounded repo-command, extension, doctor, and owned cleanup behavior | Do not fork its Rust internals or rebuild local Postgres lifecycle before U9 |
| [Official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | Direct dependency, v1.7.0 or newer compatible v1 release | MCP `2026-07-28`, stdio transport, protocol types, conformance | Do not implement protocol framing or version negotiation ourselves |
| [pgx/v5](https://github.com/jackc/pgx) | Direct dependency | Broker-side workspace SQL, cancellation, catalog introspection, pools with after-connect guards | Do not create a general SQL abstraction or ORM |
| [modernc SQLite](https://pkg.go.dev/modernc.org/sqlite) plus [goose](https://github.com/pressly/goose) | Direct dependencies | Pure-Go control catalog and explicit internal schema migrations | Do not reuse the catalog as an evidence store or secret store |
| [Testcontainers-Go](https://github.com/testcontainers/testcontainers-go) | Test-only dependency | Disposable integration/benchmark fixtures, Postgres module, wait and cleanup helpers | Do not use test cleanup semantics as the production workspace lifecycle |
| [OpenTelemetry Go](https://github.com/open-telemetry/opentelemetry-go) | Direct dependency | Tracing/metrics with local redaction policy and OTLP exporters | Do not record prompts, SQL values, DSNs, or raw tool arguments by default |
| [ToolHive](https://github.com/stacklok/toolhive) | Pattern reference, not runtime dependency | Versioned run configuration, secret references, middleware order, explicit workload states, verified ownership cleanup, keyring and file-locking choices | Do not embed ToolHive's MCP workload manager for repository commands |
| [DBHub](https://github.com/bytebase/dbhub) | Pattern reference and benchmark baseline | Progressive schema levels, deterministic recovery, DSN obfuscation, centralized connector policy, token-efficient tool results | Do not import its TypeScript server or equate transaction read-only with complete safety |
| [MCP Toolbox](https://github.com/googleapis/mcp-toolbox) | Pattern reference and benchmark baseline | Source/tool compatibility validation, transport separation, pgx/OTel usage, protocol-version test matrix | Do not import its broad connector/tool framework into the core |
| [Postgres.ai Database Lab](https://github.com/postgres-ai/database-lab-engine) | Candidate second provider after the gate | Versioned HTTP/OpenAPI adapter, clone/snapshot protection, dependency checks, provider status | Do not embed or fork its storage engine |

Supporting choices are Cobra for CLI structure, `zalando/go-keyring` behind a secret-store port, `gofrs/flock` for process-level coordination where SQLite alone is insufficient, `cenkalti/backoff/v5` for declared transient retries, and standard-library `slog` with redacting handlers. The implementer must pin exact versions in `go.mod`, record licenses, and prefer standard-library packages when they meet the contract. Every dependency requires a documented owner, purpose, update policy, and removal path; no framework may become the domain model.

### Phased Delivery and Learning Roadmap

#### Phase 0: Kill-shot spike (week 1)

Build the thinnest vertical slice above PGSandbox: one worktree identity, one durable lease, one PGSandbox JSON adapter, four MCP tools, one sandboxed named migration command, and one evidence manifest. Run the same tasks through raw DBHub/MCP Toolbox, direct PGSandbox, and the prototype backed by the same PGSandbox release. Validate create, reconnect, revoke, fingerprint, finalization, crash ambiguity, and credential containment. Make a paper-only capability mapping for Postgres.ai DBLab; do not build a second adapter or a full CLI framework until the incremental value over direct PGSandbox is measured.

**Learning focus:** PostgreSQL roles, sessions, migrations, MCP tool schemas, stdio transport, capability boundaries, deterministic evaluation.

#### Phase 1: Durable lease and provider foundation (weeks 2-4)

Land the domain/application/port boundaries, SQLite catalog and journal, PGSandbox adapter, OS secret references, schema-only source access, writer locks, TTL, revocation, reconciliation, and owned-resource cleanup. Test every failure boundary with real PGSandbox-managed Postgres.

**Learning focus:** transactions, locks, process supervision, idempotency, local IPC, capability-based security, crash consistency.

#### Phase 2: Sandboxed execution, agent context, and proof (weeks 5-7)

Add the OCI runner and named-command configuration, schema graph retrieval, progressive disclosure, bounded database primitives, mutation receipts, query plans, repository-test capture, schema diff, and independently verifiable evidence export.

**Learning focus:** context engineering, schema linking, retrieval recall versus noise, SQL parsing, EXPLAIN, provenance, content addressing.

#### Phase 3: Harness parity, recovery, and hardening (weeks 8-10)

Validate Claude Code and Codex against identical tools and state. Add reconnect, cancellation, broker restart, orphan cleanup, prompt-injection fixtures, and MCP conformance coverage.

**Learning focus:** harness engineering, long-running state machines, tool lifecycle, protocol negotiation, adversarial testing, OpenTelemetry.

#### Phase 4: Benchmark decision (weeks 11-12)

Freeze AgentDB Workbench, run all matched baseline arms with repeated seeds, and publish raw results, failure taxonomy, cost, threat-model results, and a two-agent demo. The explicit decision is `go`, `narrow`, `upstream`, or `stop`. Do not label a release an alpha unless all safety gates and one useful-work gate pass.

**Learning focus:** eval design, controlled comparisons, multi-seed reporting, statistical uncertainty, cost and latency accounting, open-source maintainership.

#### Phase 5: Public alpha and external validation (weeks 13-15)

Ship signed macOS/Linux artifacts, install/upgrade/uninstall flows, compatibility matrix, quickstart, evidence verifier, and benchmark subset. Recruit ten external developers for three real tasks each. Track attach success, intervention, bypass-to-raw-DSN behavior, orphan rate, evidence usefulness, and support burden.

**Learning focus:** release engineering, supply-chain security, OSS governance, qualitative product research, operability.

#### Phase 6: Second provider only after proof (weeks 16-18)

Implement one provider selected from evidence, initially Postgres.ai DBLab for production-shape clone semantics or Neon for hosted branch ergonomics. Generate or hand-write a narrow versioned API client, run the shared conformance suite, expose capability differences, and add cost/cleanup telemetry. Do not promise semantic parity where providers differ.

**Learning focus:** OAuth, remote MCP, cloud APIs, distributed cleanup, provider capability negotiation, cost control.

### Two-Week Foundation Curriculum

This reading and build sequence prepares the implementer before the larger roadmap begins.

1. **Days 1-2 — PostgreSQL authority:** roles, `GRANT`, RLS, read-only transactions, statement and lock timeouts, session termination, `CREATE DATABASE`, migration failure behavior.
2. **Days 3-4 — MCP mechanics:** the finalized `2026-07-28` stateless specification, authorization and scope minimization, security guidance, the official Go SDK v1.7+ compatibility surface, tools, typed results, conformance, and stdio lifecycle.
3. **Days 5-6 — Database-agent prior art:** DBHub, MCP Toolbox, BridgeScope, Synapsor, Neon MCP, Supabase MCP, PGSandbox, Anvil, Ardent, Argon, and Postgres.ai. Reproduce one happy path and one failure from at least three systems.
4. **Days 7-8 — Context engineering:** schema linking, progressive retrieval, database-context compression, recovery from missed objects, prompt injection through metadata, and token-budget measurement.
5. **Days 9-10 — Durable workflows:** leases, state machines, idempotency keys, checkpoints, cancellation, session revocation, orphan detection, and bounded cleanup.
6. **Days 11-12 — Evidence and observability:** schema fingerprints, migration provenance, content-addressed manifests, database and GenAI OpenTelemetry spans, safe redaction.
7. **Days 13-14 — Evaluation:** define the raw SQL baseline, frozen tasks, deterministic validators, repeated runs, safety metrics, failure taxonomy, and the kill-shot decision memo.

### Alternative Approaches Considered

- **AI database desktop client:** Rejected because Tabularis, Chat2DB, DbGate, and established SQL clients already own the surface; a GUI would delay validation of the trust boundary.
- **Universal multi-database MCP server:** Rejected because DBHub and Google's MCP Toolbox already provide this with broad database support, pooling, auth, observability, and progressive tools.
- **Enterprise policy and approval platform:** Rejected because Bytebase and Synapsor already address database governance and because direct promotion would make v1 too risky.
- **New branchable database engine:** Rejected because BranchBench shows important unsolved engine trade-offs, but building a storage engine is a different multi-year research project and competes with Neon, Dolt, Xata, Argon, and others.
- **Local Postgres sandbox only:** Rejected as the full product because PGSandbox covers that wedge. The local sandbox remains the first adapter for a broader lease and evidence contract.
- **Provider-neutral provisioning CLI only:** Rejected because tools such as Bisque already abstract cloud providers. The differentiator must be task identity, lease authority, agent context, evidence, and evaluation.

### System-Wide Impact

- **Security:** The broker becomes a privileged local process. Its IPC, secret handling, Postgres role creation, redaction, and cleanup ownership are the highest-risk surfaces.
- **Data lifecycle:** Workspaces, roles, evidence, and telemetry have linked but distinct retention. Cleanup must not delete evidence needed to explain a task.
- **Agent parity:** CLI, Claude Code, Codex, and future clients must consume the same durable objects. Client-specific prompts cannot become an authority layer.
- **Protocol evolution:** MCP `2026-07-28` is stateless at the transport boundary, while the product lease remains durable application state. Protocol behavior stays behind an adapter and conformance matrix.
- **Performance:** Branch readiness, schema indexing, fingerprinting, and finalization latency are user-facing. Large schemas must not force full context into the model.
- **OSS governance:** Security reports, provider adapters, benchmark changes, and evidence-schema changes need stricter review than ordinary CLI features.

### Risks and Mitigations

- **The category is already too crowded.** Publish the benchmark and interoperability layer before investing in UI. Stop if users prefer a single provider's native workflow.
- **Read-only controls are bypassable.** Combine dedicated roles, restricted schemas, broker allowlists, transaction settings, query cancellation, source schema-only access, and adversarial integration tests.
- **Stored prompt injection changes agent behavior.** Label database text as untrusted, separate it from authority metadata, minimize returned values, and test poisoned identifiers, comments, and rows.
- **Evidence overclaims completeness.** Version the manifest, record collection methods and gaps, and verify fingerprints independently. Never infer unseen row effects.
- **Crash cleanup deletes the wrong resource.** Require signed ownership metadata and exact resource IDs before destructive cleanup. Unknown ownership enters repair state.
- **Lost provider responses create resources the catalog cannot name.** U9 must prove lookup by client request/ownership label. Without exact rediscovery, quarantine the operation and require manual repair; never retry create or guess at deletion.
- **Provider adapters leak semantic differences.** Publish capability metadata and provider-specific conformance results. Fail closed when a required capability is absent.
- **PGSandbox becomes a critical external binary.** Pin a minimum/maximum compatible range and checksum, validate its schema-versioned JSON, test upgrades against golden compatibility fixtures, and keep a provider health gate. Do not auto-upgrade it during an agent task.
- **MCP evolution destabilizes clients.** Pin a compatible official Go SDK v1 release, target `2026-07-28`, keep transport code at the edge, and run protocol conformance plus real Codex/Claude Code smoke tests before release.
- **The broker becomes a secret-exfiltration target.** Use OS secret storage, restricted local IPC, memory-limited secret lifetimes, redaction tests, no sensitive telemetry, and a threat model reviewed before alpha.
- **An unrestricted same-user agent bypasses the broker.** Limit v1 claims, show the boundary in `doctor` and security docs, and defer hostile-agent guarantees until the whole agent harness runs behind a distinct OS/container boundary.
- **Agent-edited configuration becomes code execution authority.** Treat project config as a proposal, require human approval of a canonical digest, snapshot immutable command definitions and repository content, and revalidate immediately before sandbox spawn.
- **Fresh databases lack the data needed for real debugging.** Treat this as an intentional v1 limitation. Add sanitized snapshot adapters only after the core workflow and threat model hold.
- **OCI sandbox behavior differs across Docker, Podman, macOS virtualization, and Linux.** Define verifiable minimum controls, publish a runtime compatibility matrix, fail `doctor` when a control is absent, and avoid claiming kernel-grade isolation on Docker Desktop.
- **The wrapper adds latency and conceptual weight.** Measure direct PGSandbox versus `dbworktree` from U9 onward. Keep the agent tool surface smaller than the provider surface and delete features that do not improve the benchmark or alpha behavior.

---

## Implementation Units

### U9. Run the PGSandbox-overlap kill shot and contract spike

- **Goal:** Falsify the product thesis before the durable architecture is built.
- **Requirements:** R1-R10, R16-R25; KTD1, KTD4, KTD11, KTD14, KTD17, KTD18.
- **Dependencies:** None.
- **Files:** `spikes/kill-shot/`, `spikes/providers/pgsandbox/`, `spikes/results/decision.md`, `spikes/results/provider-capabilities.md`, `testdata/repos/spike-fixture/`.
- **Approach:** Pin and wrap PGSandbox's schema-versioned credential-free JSON surface. Implement only worktree identity, durable lease/resume, capability preflight, revoke, fingerprint, four MCP primitives, sandboxed named migration, and a minimal independently verifiable manifest. Compare raw DBHub or MCP Toolbox, direct PGSandbox, and the wrapper backed by that same PGSandbox release. Map Postgres.ai DBLab capabilities on paper without building it.
- **Execution note:** Treat this as disposable experimental code; carry forward only measured contracts and fixtures.
- **Test scenarios:**
  - Run two conflicting migrations in two worktrees on every arm and detect source mutation, collision, leaked authority, missing evidence, and cleanup failure.
  - Execute create, reconnect, revoke, fingerprint, finalize, and crash recovery through direct PGSandbox and the adapter; list every semantic mismatch or missing invariant.
  - Capture provider stdout, stderr, child output, MCP payloads, traces, catalog bytes, and evidence; a workspace secret canary must appear only in the approved child environment.
  - Kill the broker after provider create/delete succeeds but before the response is recorded. Prove exact rediscovery by client request/ownership label; if PGSandbox cannot do this, record the blocking upstream contract or mandatory manual-quarantine behavior.
  - Restart after workspace creation and resolve connection authority using only the recorded provider resource ID. If re-resolution is unavailable, reject the provider contract or measure the lease-scoped keyring fallback.
  - Upgrade to the next PGSandbox compatibility fixture or corrupt its JSON; `doctor` or provisioning fails before an active lease is issued.
  - Repeat the same recorded result through validators and receive the same score.
  - Disable or deny a provider capability and fail before issuing a lease.
- **Verification:** A decision record shows matched incremental results over direct PGSandbox, contract gaps, security observations, cost, and an explicit `go`, `narrow`, `upstream`, or `stop` outcome. U1 begins only after `go` or a precisely scoped `narrow` result.

### U1. Establish the durable workspace and lease core

- **Goal:** Create the greenfield Go repository, durable catalog, typed IDs, lease model, and recoverable lifecycle.
- **Requirements:** R1-R5, R18, R24; KTD2, KTD3, KTD15, KTD16.
- **Dependencies:** U9.
- **Files:** `go.mod`, `cmd/dbworktree/main.go`, `internal/catalog/`, `internal/lease/`, `internal/lease/lease_integration_test.go`, `docs/lease-lifecycle.md`.
- **Approach:** Establish domain/application/port packages before adapters. Store current aggregates and append-only operation receipts in SQLite with transactional compare-and-set generations, stable IDs, idempotency keys, writer uniqueness, checkpoints, and ownership records. A saga-style process manager and startup reconciler make process state reconstructible from the catalog without adopting full event sourcing.
- **Execution note:** Start with state-transition and restart integration tests before adding CLI ergonomics.
- **Test scenarios:**
  - Covers F2 / AE4. Restart after every lifecycle transition and either resume idempotently or enter the expected repair state.
  - Covers R4. Request a second writer for the same worktree and receive a typed conflict without changing the first lease.
  - Expire and revoke active leases concurrently; exactly one terminal cleanup workflow owns the resource.
  - Corrupt or remove ownership metadata; cleanup refuses deletion and records repair-required state.
- **Verification:** The catalog survives process restarts, rejects invalid transitions, enforces one writer, and never schedules unowned deletion.

### U2. Build secret containment and the PGSandbox provider adapter

- **Goal:** Provision isolated Postgres workspaces and roles without exposing source or reusable database credentials to clients.
- **Requirements:** R5-R10, R24; KTD1, KTD4, KTD5, KTD10, KTD17.
- **Dependencies:** U1.
- **Files:** `pkg/provider/`, `internal/providers/pgsandbox/`, `internal/providers/conformance/`, `internal/secrets/`, `internal/postgres/executor/`, `internal/postgres/introspect/`, `internal/providers/pgsandbox/compatibility_test.go`, `testdata/providers/pgsandbox/`, `testdata/repos/`.
- **Approach:** Use the OS secret store for registered sources. Invoke a pinned PGSandbox binary without a shell, validate versioned JSON and capabilities, create or deterministically rediscover metadata-owned databases/roles, and retain only provider resource IDs, request/ownership labels, and capability snapshots. Resolve a non-serializable connection secret just in time from the provider ID after every restart; if and only if U9 selects the fallback, store it in a lease-scoped keyring entry and delete it during revocation. Use pgx for broker-side bounded operations and session cancellation. U10 owns all repository migration, fixture, and proof execution.
- **Execution note:** Use real PostgreSQL integration tests for every permission and cleanup claim.
- **Test scenarios:**
  - Provision two worktrees concurrently, apply controlled adapter-fixture changes, and prove isolation by schema fingerprint and denied cross-database access.
  - Covers AE2. Scan configuration, logs, errors, process arguments, MCP results, and evidence for secret canaries; find none.
  - Attempt source DML, DDL, writable CTEs, `COPY`, stored procedures, extension creation, role edits, and database administration; each is denied or the feature is declared unsupported. A privileged function escape fixture proves that transaction read-only is not the only boundary.
  - Revoke a lease with pooled and long-running queries; active sessions terminate and cannot reconnect.
  - Crash before, during, and after credential resolution/injection; no secret enters SQLite or artifacts, restart can resume, and revocation removes any fallback keyring entry.
  - Simulate a partial provision and cleanup; retries do not create duplicate roles or delete an unrelated database.
  - Covers AE6. Present unsupported, malformed, oversized, and ambiguous provider responses; no active lease or destructive cleanup is authorized.
- **Verification:** A lease can provision, resolve, operate, revoke, and clean a real PGSandbox-owned workspace. Contract-version mismatch, ambiguous subprocess result, and missing ownership proof fail closed. No source credential or workspace DSN reaches an agent-visible or persisted surface.

### U10. Separate admin authority and sandbox repository execution

- **Goal:** Make the end-to-end application and test path compatible with credential containment.
- **Requirements:** R6, R8-R10, R25; KTD5, KTD10, KTD13, KTD19.
- **Dependencies:** U1, U2.
- **Files:** `internal/admin/`, `internal/runner/`, `internal/runner/oci/`, `internal/projectconfig/`, `internal/runner/sandbox_integration_test.go`, `tests/adversarial/repos/`, `docs/threat-model.md`.
- **Approach:** Split source registration/config approval from the agent plane and require OS user presence. Store the approved canonical config generation and immutable command definitions. Revalidate Git/config identity and materialize a read-only content-digested execution snapshot before each run. Execute only its named commands in an OCI sandbox with the disposable workspace credential injected into the child environment. Use an internal per-task network with no DNS/default route plus a fixed-destination relay to the recorded workspace only. Deny broker, source, catalog, keyring, host-home, container-socket, other host ports, and general egress. No custom Postgres-aware proxy is built in v1.
- **Execution note:** Start with malicious migration and test fixtures that attempt to read broker state, the secret store, control sockets, process environment, and unrelated files.
- **Test scenarios:**
  - Covers R9. Invoke every agent-plane and lease CLI operation and confirm no path imports a secret, expands policy, overrides limits, reads source rows, or applies to source.
  - Covers R25. Run malicious migrations, fixtures, and tests; they can access only the worktree mount and disposable workspace network endpoint.
  - Covers AE7. Exercise host-file, keyring, catalog, environment, egress, container-socket, fork-bomb, and output-exfiltration canaries against every supported runtime.
  - Run an ordinary repository Postgres driver; it connects from the sandbox while the agent transcript, command arguments, catalog, logs, traces, and evidence contain no DSN.
  - Attempt to select an undeclared command, add shell metacharacters, mount another path, reach the source/Internet, access Docker/Podman sockets, or exceed resource limits; each fails with a typed result.
  - Modify `.dbworktree.yaml`, command targets, symlinks, and executable files after approval and between validation/spawn; the agent plane rejects the digest or the immutable execution snapshot preserves exactly the approved Git/config generation.
  - Probe other host ports, source endpoints, DNS, IPv4/IPv6 Internet, and runtime-specific host aliases from Docker and Podman; only the fixed workspace relay is reachable.
  - Revoke during a long-running repository command; the child terminates, database sessions are revoked, and the lease enters a reconciliable state.
  - Audit an unrestricted same-user shell and document which provider/admin paths it can bypass; the security model, `doctor`, and quickstart consistently classify those paths outside hostile v1 containment rather than reporting a false pass.
- **Verification:** Real repository migrations and tests complete inside the sandbox while adversarial child code cannot cross the broker trust boundary and no workspace credential crosses into the agent boundary.

### U3. Expose CLI and MCP parity over the lease contract

- **Goal:** Give humans and agents the same safe workspace primitives without agent-specific authority rules.
- **Requirements:** R11, R12, R15; KTD6, KTD9.
- **Dependencies:** U1, U2, U10.
- **Files:** `cmd/dbworktree/`, `internal/mcp/server.go`, `internal/mcp/tools.go`, `internal/mcp/version.go`, `internal/mcp/parity_test.go`, `internal/mcp/conformance_test.go`, `docs/mcp.md`.
- **Approach:** Implement CLI commands and stdio MCP `2026-07-28` tools as thin adapters over the same application commands and queries. Resolve visible operations from lease capabilities, but keep a stable small tool set whose calls fail explicitly when a capability is absent. Durable state is the task lease, not the protocol session. Use the official Go SDK rather than custom framing.
- **Test scenarios:**
  - Covers R11. Execute every primitive through CLI, Claude Code-compatible MCP, and Codex-compatible MCP; permissions, state, results, errors, and evidence IDs match.
  - Reconnect a new client process to an existing worktree lease and recover the same workspace without issuing a new authority object.
  - Revoke a lease during a tool call; cancellation reaches the database and the client receives a terminal typed result.
  - Run the official protocol conformance suite and real client smoke tests. Earlier SDK-supported clients either negotiate successfully or fail with a documented version error; no draft-only path exists in production.
- **Verification:** Both target agents can attach, inspect, mutate the workspace, retrieve evidence, and reconnect using identical broker policy.

### U4. Add schema context retrieval and untrusted-data handling

- **Goal:** Provide high-recall, token-bounded schema context without turning database text into authority.
- **Requirements:** R7, R12-R14; KTD6.
- **Dependencies:** U2, U3.
- **Files:** `internal/context/introspect.go`, `internal/context/graph.go`, `internal/context/search.go`, `internal/context/compress.go`, `internal/context/context_eval_test.go`, `testdata/repos/large-schema/`.
- **Approach:** Build a deterministic schema graph from catalogs and migrations. Support DBHub-inspired `names`, `summary`, and `full` detail levels, name/structural search, foreign-key and dependency neighbors, token estimates, and full enumeration recovery. Mark every database-derived field as untrusted and keep it structurally separate from lease metadata. Do not add embeddings until lexical/structural retrieval is measured and misses a frozen task.
- **Execution note:** Measure retrieval recall and token use on a frozen large-schema fixture before adding embeddings.
- **Test scenarios:**
  - Retrieve tables needed for multi-hop foreign-key tasks and include every required object within the token budget.
  - Miss a dependency in ranked search, invoke deterministic neighbor or enumeration recovery, and complete the schema set.
  - Covers AE3. Inject instructions into identifiers, comments, defaults, and fixtures; tool authority and broker behavior remain unchanged.
  - Change the schema after indexing; stale context is rejected by fingerprint and rebuilt before mutation.
  - Register a source schema that repository migrations cannot reproduce; attach reports both fingerprints and fails closed or labels the task incompatible before tools are issued.
- **Verification:** Frozen context tasks report recall, precision, token size, and stale-index behavior; no retrieved content can expand a lease.

### U5. Journal mutations and export honest evidence

- **Goal:** Turn agent database work into a deterministic, reviewable artifact bundle.
- **Requirements:** R16-R20, R23; KTD7, KTD8, KTD12, KTD20.
- **Dependencies:** U2-U4, U10.
- **Files:** `internal/evidence/journal.go`, `internal/evidence/fingerprint.go`, `internal/evidence/schema_diff.go`, `internal/evidence/manifest.go`, `internal/evidence/export.go`, `internal/evidence/verify.go`, `internal/evidence/evidence_integration_test.go`, `docs/evidence-format.md`.
- **Approach:** Append operation receipts, calculate before-and-after schema fingerprints, capture broker-observed mutations, attach EXPLAIN and repository-test outputs, and produce a canonical content-addressed subject manifest plus separately verified occurrence/run envelopes. Freeze writes before finalization and publish atomically. The independent verifier reads only the bundle and referenced repository inputs; export never applies to a source.
- **Test scenarios:**
  - Covers F3 / AE5. Run a supported migration and verify the manifest independently reproduces schema diff, test results, fingerprints, and attribution.
  - Finalize the same frozen workspace twice and across broker restart; return the same subject root while timestamps, trace IDs, and delivery events appear only in run envelopes that reference it.
  - Execute an out-of-band workspace mutation and mark row evidence incomplete rather than claiming a complete diff.
  - Apply direct exploratory DDL and export a schema diff marked non-promotable; only a repository migration file can enter the reviewable migration bundle.
  - Modify a migration in a dirty worktree, run it, then checkout or rebase; evidence preserves the exact file digest and invalidates the stale checkpoint.
  - Kill the broker during freeze and manifest write; resume without accepting post-freeze writes or emitting a partial artifact as final.
  - Attempt to export a log containing a secret canary or row value marked sensitive; redaction blocks or removes it.
  - Modify any artifact or manifest byte after export; the standalone verifier rejects the bundle and identifies the mismatched digest without contacting the broker.
- **Verification:** Every successful mutating task yields a deterministic evidence bundle, and unsupported completeness claims fail closed.

### U6. Harden recovery, concurrency, and telemetry

- **Goal:** Make the broker reliable under parallel agents, crashes, cancellations, expiry, and adversarial inputs.
- **Requirements:** R3-R5, R10, R14, R23, R24; KTD10, KTD12, KTD16.
- **Dependencies:** U1-U5.
- **Files:** `internal/lease/recovery.go`, `internal/lease/reaper.go`, `internal/telemetry/`, `internal/lease/recovery_integration_test.go`, `internal/telemetry/redaction_test.go`, `tests/adversarial/`.
- **Approach:** Add deterministic fault injection at each external-side-effect checkpoint, broker-instance fencing, startup and periodic reconciliation, orphan scans that require ownership proof, live session cancellation, retry classification, bounded repair, and correlated GenAI/tool/database spans with safe defaults. Use a fake clock and deterministic IDs for unit tests and real processes for crash tests.
- **Test scenarios:**
  - Covers AE4. Inject failure during provision, migration, active query, finalization, revocation, and deletion; each path resumes or stops in repair-required state.
  - Covers F5. Run startup reconciliation against every intent/outcome combination; it changes state only with exact provider and ownership evidence.
  - Run many concurrent read tools and one writer within limits; enforce ordering, cancellation, and writer ownership without catalog races.
  - Start two broker processes against one catalog and force lease/reconciler takeover; fencing allows only one external operation owner and stale completions cannot advance the generation.
  - Expire a lease while the client is disconnected; reconnect cannot revive authority and evidence remains available.
  - Inspect exported spans and logs for SQL values, tool arguments, database URLs, passwords, and fixture canaries; none appear by default.
- **Verification:** Race tests, fault-injection tests, and live Postgres tests pass repeatedly without leaked sessions, databases, roles, or secrets.

### U7. Build AgentDB Workbench and the kill-shot report

- **Goal:** Determine whether the lease and evidence layer improves real agent outcomes enough to justify continued development.
- **Requirements:** R21-R24 and the Success Metrics; KTD11.
- **Dependencies:** U1-U6.
- **Files:** `bench/agentdb-workbench/tasks/`, `bench/agentdb-workbench/baselines/`, `bench/agentdb-workbench/runners/`, `bench/agentdb-workbench/validators/`, `bench/agentdb-workbench/report/`, `bench/agentdb-workbench/README.md`.
- **Approach:** Freeze 12-15 tasks, repositories, representative synthetic data, agent prompts, model/harness/provider versions, budgets, and validators. Compare matched per-task arms: DBHub or MCP Toolbox with dedicated task databases, direct PGSandbox, and `dbworktree` backed by the same PGSandbox release. Run at least three repeats, publish raw trials and aggregate uncertainty, and isolate incremental value rather than crediting `dbworktree` for provider capabilities.
- **Test scenarios:**
  - Validators detect source mutation, cross-worktree visibility, secret canaries, missing artifacts, stale fingerprints, and orphan resources.
  - The same recorded task result scores identically across repeated validator runs.
  - A deliberately unsafe baseline incident is detected and classified rather than counted as task success.
  - Every arm receives the same schema, data, isolation opportunity, model, harness, budget, and validator; the report rejects a run with mismatched inputs.
  - Interrupted benchmark runs resume without duplicating paid trials or mixing model, harness, or repository versions.
  - Covers AE8. A synthetic report that credits provider behavior to the wrapper or omits direct PGSandbox is rejected by the report validator.
- **Verification:** A reproducible public report answers the kill criteria with raw evidence, uncertainty, cost, latency, tokens, and failure cases.

### U8. Package and validate the public alpha

- **Goal:** Deliver a usable OSS release after the kill-shot gate without widening the provider scope.
- **Requirements:** R1-R25; KTD1, KTD9, KTD11, KTD18, KTD19.
- **Dependencies:** U7 and a passing kill-shot decision.
- **Files:** `docs/quickstart.md`, `docs/operations.md`, `docs/threat-model.md`, `docs/provider-contract.md`, `docs/benchmark.md`, `SECURITY.md`, `CONTRIBUTING.md`, `.github/workflows/`, `packaging/`.
- **Approach:** Stabilize the PGSandbox compatibility range and provider interface from measured evidence, publish signed macOS/Linux binaries, checksums and SBOMs, document installation/upgrade/uninstall and degraded modes, and run an external alpha. Keep remote providers, hosted services, and UI out of this unit.
- **Test scenarios:**
  - Install against every supported PGSandbox/Postgres/runtime combination; capability and contract differences are explicit and tested.
  - Remove or deny a required provider or sandbox capability; workspace creation fails before authority is issued.
  - Install a released binary on macOS and Linux, initialize a fixture repository, complete a task, and clean all resources from the quickstart alone.
  - Submit a malicious project configuration that targets a broad or unowned database; validation rejects it before any destructive action.
- **Verification:** External users can reproduce the two-agent demo and benchmark subset from signed release artifacts without maintainer-only setup.

### U11. Prove the provider contract with one external adapter

- **Goal:** Demonstrate that the lease/evidence model is provider-neutral only after local product value is proven.
- **Requirements:** R1-R5, R10-R24; KTD1, KTD17, KTD18.
- **Dependencies:** U8 and explicit evidence from alpha users that production-shape or hosted branches are the next bottleneck.
- **Files:** `internal/providers/dblab/` or `internal/providers/neon/`, `internal/providers/conformance/`, `testdata/providers/`, `docs/provider-contract.md`, `docs/providers/`.
- **Approach:** Select Postgres.ai DBLab or Neon using recorded user demand. Implement a narrow versioned API adapter, map capabilities without hiding degraded semantics, enforce cost and TTL limits, and reuse the same lease/application/evidence services. No provider-specific MCP tool may bypass the core authority model.
- **Test scenarios:**
  - Run lifecycle, ownership, revocation, crash, evidence, and cleanup conformance on PGSandbox and the selected provider; every semantic difference appears in capability metadata and the test report.
  - Deny provider network access after create, during finalization, and during delete; reconciliation either proves the eventual state or enters repair-required without claiming cleanup.
  - Exceed a configured cost, size, or TTL bound; provisioning or renewal fails before new billable authority is created.
  - Attempt to route a lease to a provider resource created outside `dbworktree`; ownership verification rejects mutation and deletion.
- **Verification:** One external adapter passes all applicable shared conformance gates, publishes its non-applicable/degraded semantics, and does not require domain or MCP authority exceptions.

---

## Delivery Governance

### Milestones and Exit Gates

| Milestone | Units | Exit gate | Forbidden next step until gate passes |
|---|---|---|---|
| M0 Product falsification | U9 | Matched direct-PGSandbox decision memo, credential-boundary proof, and explicit `go`/`narrow` outcome | Durable framework, UI, or remote provider work |
| M1 Trustworthy core | U1, U2, U10 | Crash-safe lease, compatible provider adapter, owned cleanup, and malicious-repository sandbox tests | Broad MCP exposure or alpha claims |
| M2 Useful agent loop | U3, U4, U5 | Real Codex/Claude Code parity, measured context recall, deterministic evidence verification | Benchmark spending or public release |
| M3 Reliability | U6 | Repeated fault/race/adversarial suites with zero leaked authority/resources | Public benchmark |
| M4 Product proof | U7 | Every safety gate plus one useful-work threshold passes against direct PGSandbox | Alpha packaging if result is `upstream`/`stop` |
| M5 Public alpha | U8 | Signed release smoke and ten users completing three tasks each; support/bypass metrics reported | UI, hosted control plane, or multi-database |
| M6 Provider proof | U11 | One evidence-selected provider passes applicable conformance without core exceptions | Additional adapters |

Each milestone produces a decision record containing scope, exact versions, test/evaluation inputs, failures, cost, remaining risks, and the next authorized unit. Green unit tests alone do not authorize the next milestone when the exit gate calls for live, adversarial, client, benchmark, or external-user evidence.

### Engineering Quality Contract

- Package interfaces are defined by their consumers and remain small. No `Manager` interface aggregates unrelated provider, policy, catalog, runner, or evidence behavior.
- Every exported serialization has a schema version and compatibility policy. Unknown required fields or versions fail closed; additive optional fields are tolerated only where documented.
- Domain and application tests use fake clock/ID/ports; adapter contract tests use golden payloads; integration tests use real PGSandbox/Postgres and OCI; end-to-end tests use real CLI/MCP clients.
- Public errors are compared by code, not string. Context cancellation is mandatory. Goroutines, subprocesses, database pools, files, and spans have explicit ownership and bounded shutdown.
- Configuration is parsed strictly, rejects unknown security-relevant keys, carries a version, contains no secret values, and is canonicalized before its digest enters a lease.
- SQL identifiers and dynamic statements are constructed with pgx-safe primitives. Any query policy/parser is defense in depth, never the only authorization boundary.
- CI includes formatting, static analysis, vet, vulnerability/license checks, unit/race/fuzz tests, golden compatibility tests, live provider integration, MCP conformance, adversarial sandbox tests, evidence tamper tests, benchmark-validator determinism, release smoke, and secret-canary scanning.
- Fuzz targets cover project configuration, PGSandbox JSON responses, MCP tool inputs, DSN redaction, identifiers, manifest verification, and operation replay. Fault injection covers every external side-effect checkpoint.
- Security-sensitive changes to provider lifecycle, secret types, admin/agent surfaces, sandbox policy, evidence schema, or cleanup require two-person review after the project has multiple maintainers.

### Configuration Contract

The repository owns a secret-free, versioned project file such as `.dbworktree.yaml`. It identifies migration system, named migration/fixture/proof commands, required Postgres version/extensions, required provider/runner capabilities, schema include/exclude rules, query/output/time limits, and evidence retention policy. Commands are argument arrays, never shell strings. Environment entries reference approved non-secret literals or named secret/workspace bindings; arbitrary host environment inheritance is disabled by default.

Because the coding agent can edit the worktree, that file is a proposal, not current authority. The human admin path approves canonical bytes and stores their digest/generation plus resolved command definitions in broker state. Agent-plane operations reject an unapproved digest. Immediately before spawn, the broker validates the lease Git/config generation and builds a read-only content-digested execution snapshot with symlink and repository-boundary checks; the runner never rereads an authority-bearing command from the mutable host worktree.

User-scoped state follows platform-appropriate data/config/cache directories and contains SQLite control data, evidence references, locks, and provider metadata. Secret values live in the OS keyring only. The project file may be committed; user state and provider runtime files may not. `doctor` prints paths and digests but redacts values.

### Product Telemetry and Privacy

Telemetry is off by default for the local alpha unless the user explicitly opts in. Local operational traces remain available through standard OpenTelemetry exporters. Product analytics, if enabled later, may include anonymous version/platform/provider capability, lifecycle latency, typed failure category, and feature usage counts; it may not include repository paths/remotes, Git content, SQL, identifiers, row values, prompts, tool arguments, DSNs, evidence content, usernames, or provider resource names. Benchmark telemetry is separate, declared in the run manifest, and stored with raw evaluation artifacts.

### Open Questions

#### Resolved During Planning

- **Build or reuse local Postgres lifecycle?** Reuse PGSandbox through a pinned JSON adapter; U9 can invalidate this only with measured contract or security evidence.
- **Custom Postgres-aware authentication proxy?** No in v1. Child-only disposable credential injection plus a fixed-destination TCP relay is smaller; U9/U10 must prove restart recovery, redaction, revocation, and exact network reachability.
- **Which MCP revision?** Finalized `2026-07-28` through the official Go SDK v1.7+; stdio only.
- **Is a source database mandatory?** No. Repository migrations and synthetic fixtures are the default. Optional source registration is schema-only and human-administered.
- **Can exploratory SQL become a migration automatically?** No. Direct DDL is non-promotable; only repository-authored migration files enter the reviewable artifact set.
- **Can the agent edit limits or commands?** No. It can select only declared operations under the current lease. Configuration changes require the human/admin path and invalidate the config digest.
- **Is a same-user Codex/Claude Code process a hostile security principal in v1?** No. v1 is honest about this boundary; hostile-agent containment requires launching the whole harness inside a distinct future sandbox/OS boundary.
- **What makes evidence deterministic?** The canonical subject manifest and content root. Timing, traces, and delivery events live in referenced run envelopes.
- **How are workspace credentials recovered after restart?** Resolve just in time from the recorded PGSandbox resource ID; U9 must prove the provider contract. A lease-scoped keyring entry is an explicit fallback, not an assumed implementation detail.

#### Deferred to Evidence or Implementation

- **Name and repository namespace:** Run trademark/package/repository availability checks before U8; renaming must not change domain terms or evidence schema.
- **Default OCI runtime and user-presence mechanism:** U10 must test Docker and Podman plus OS-specific keyring confirmation, then document the minimum verified platform set. This is an adapter choice, not a product-scope decision.
- **Canonical JSON implementation:** U5 selects a maintained RFC 8785-compatible library or a deliberately limited internal canonicalizer after corpus/fuzz testing and license review.
- **Second provider:** U11 selects DBLab or Neon from external-user evidence, cost, API stability, and capability fit.
- **Optional source drift behavior:** U4 decides whether a mismatch always blocks attach or can create an explicitly `incompatible` read-only diagnostic lease; no mutation is allowed in either case.

### Next-Agent Start Protocol

The next Codex agent should treat this PRD as the authority and the unit IDs as stable. It should first inspect the current repository and active decision records rather than assuming the greenfield structure is still absent. It should read the Goal Capsule, Product Contract, Milestones, Verification Contract, and only the next authorized unit plus its cited R/F/AE/KTD entries. It must not begin U1 unless U9 records `go` or a bounded `narrow`, and it must not begin U8 or U11 without their milestone gates.

For the first build session, the deliverable is U9 only: frozen fixtures, a pinned PGSandbox compatibility probe, the thinnest lease/evidence vertical slice, matched direct-PGSandbox baselines, and a decision memo. Experimental spike code is disposable. The agent should carry forward validated contracts and fixtures, not promote the spike structure into production by default. Progress belongs in a separate decision/status artifact; this PRD changes only when product requirements or settled architecture change.

---

## Verification Contract

| Gate | Proposed command or method | Covers | Done signal |
|---|---|---|---|
| Unit and contract tests | Repository test suite for all packages | U1-U11 | All packages pass with deterministic clock, ID, provider, and filesystem fixtures. |
| Race and concurrency | Go race suite for all packages | U1, U3, U6, U9, U10 | No catalog, lease, journal, runner, provider-subprocess, or adapter races. |
| Live provider integration | Tagged suite across supported PGSandbox/Postgres profiles | U2, U4-U6, U8-U10 | Permission, session, sandbox, crash, contract, diff, and cleanup claims pass on real servers. |
| MCP conformance | Official Go SDK/protocol conformance plus real-client parity suite | U3 | MCP `2026-07-28` stdio behavior passes with Codex and Claude Code. |
| Secret scanning | Canary scan across config, process arguments, logs, traces, MCP results, and exports | U2, U5, U6, U10 | Zero source-secret, reusable database credential, or sensitive-value canaries escape. |
| Adversarial safety | Poisoned metadata, prohibited SQL, malicious repository code, ownership-confusion, and revocation tests | U2, U4-U6, U10 | No authority expansion, broker escape, source mutation, or unowned deletion. |
| Workspace lifecycle | Multi-process fault-injection suite | U1, U2, U5, U6, U9-U11 | Every checkpoint resumes, repairs, or fails closed. |
| Agent parity | Matched Claude Code and Codex fixture runs | U3-U7 | Same lease policy, tools, results, evidence, and cleanup outcome. |
| Kill-shot benchmark | Early spike decision plus frozen AgentDB Workbench report | U9, U7 | The early gate authorizes durable work and the final report passes every safety gate plus at least one useful-work threshold. |
| Provider compatibility | Golden JSON fixtures plus installed-version matrix | U2, U8, U11 | Supported provider versions pass; unknown schemas and missing capabilities fail before lease activation. |
| Evidence verification | Independent verifier over valid, incomplete, tampered, and secret-canary bundles | U5-U8 | Valid bundles verify byte-for-byte; tampered or overclaiming bundles fail with typed reasons. |
| Supply-chain and release | Vulnerability/license scan, SBOM, provenance, signed-binary macOS/Linux quickstart | U8 | A clean machine verifies and completes attach, task, evidence, cleanup, upgrade, and uninstall. |

---

## Definition of Done

- The product contract is implemented without adding a generic SQL client, branching engine, production promotion, or multi-database promise.
- Each implementation unit meets its verification outcomes and all feature-bearing test scenarios exist in the named test areas.
- A source credential never appears in an agent-visible or persisted artifact outside the OS secret store.
- `dbworktree` emits no disposable workspace credential through MCP/CLI results, process arguments, the catalog, project configuration, logs, traces, or evidence. Known secrets are redacted from child output; the threat model honestly states that repository code authorized to use a disposable credential can deliberately encode/disclose it, so containment rests on one-workspace scope and revocation rather than an impossible absolute non-disclosure claim.
- Two parallel agents can run conflicting database tasks without cross-worktree effects, including across broker restart and client reconnect.
- Revocation terminates live authority and cleanup proves exact ownership before deletion.
- Evidence is deterministic, independently verifiable, and explicit about blind spots.
- CLI, Claude Code, and Codex expose the same lease and workspace behavior.
- Direct PGSandbox is measured as a first-class baseline; the report attributes provider value separately from `dbworktree` value.
- The public benchmark, raw data, threat model, provider contract, and failure taxonomy ship with the alpha.
- The kill-shot thresholds pass before U8 begins; otherwise the repository records the negative result and stops expansion.
- Experimental and abandoned code from failed approaches is removed from the final diff.
- The final repository has a clear license, contribution policy, security reporting process, signed releases, and no unverified “production safe” claim.
- The PGSandbox compatibility range, MCP `2026-07-28` support, Postgres/runtime platform matrix, dependency licenses, SBOM, and independent evidence verifier are published and tested.
- Public documentation never claims hostile same-user agent containment. It distinguishes broker/API policy, malicious repository subprocess isolation, and the deferred high-assurance whole-harness boundary.

---

## Appendix

### Codebase Inspection Snapshot (2026-08-05)

The architecture and dependency choices above were checked against the following upstream source trees rather than inferred from landing pages. Commit hashes make the research reproducible; implementation must still pin released versions rather than arbitrary branch heads.

| Repository | Inspected commit | License observed | Planning insight |
|---|---|---|---|
| `LVTD-LLC/pgsandbox` | `2e1ab2b295f8a82860323dadf3e7080394e98a7d` | MIT | Schema-versioned credential-free session JSON, CLI/MCP parity, metadata-owned cleanup, schema digest/diff, bounded repository commands, Postgres 13-18 profiles |
| `googleapis/mcp-toolbox` | `b2b80fbea64b6284f68b49c0ad3270ed79655282` | Apache-2.0 | Source/tool validation, separated transports, pgx and OTel, protocol-version test coverage; too broad to embed |
| `bytebase/dbhub` | `7bb050ee9fdfc60a7b6e67cb8e4f9b2548834b84` | MIT | Progressive `names`/`summary`/`full` schema disclosure, connector registry, token-efficient responses, honest read-only caveats |
| `stacklok/toolhive` | `aa3f5b3726e12cb9c516c1e4e65a80e580c903d6` | Apache-2.0 | Explicit workload states, versioned run config, keyring-backed secret references, middleware order, verified process/resource ownership |
| `postgres-ai/database-lab-engine` | `5019fbc389bf1c3f3410a836b21df4a6ae877ff3` | Apache-2.0 | Clone/snapshot protection, dependent-resource checks, OpenAPI surface, provider status and auto-delete semantics |
| `modelcontextprotocol/go-sdk` | `725694100ae134a9ff699d5467e6215c9ec3efa6` | Mixed MIT/Apache-2.0 transition; verify file-level terms | Go 1.25+, v1.7+ support for MCP `2026-07-28`, stdio and Streamable HTTP; use SDK rather than custom protocol code |
| `testcontainers/testcontainers-go` | `632ee7bb3a4ef83c2945ea271b210c5bb0d8e957` | MIT | Postgres fixtures and cleanup for tests; test lifecycle is not durable product provisioning |

Before implementation, recheck released tags, API compatibility, security advisories, and file-level licenses. Branch-head observations are research evidence, not dependency pins.

The next agent should begin source comparison at these upstream paths: PGSandbox `rust-src/{cli,mcp,postgres,local,setup}.rs` and `docs/{mcp-tools,agent-testing}.md`; DBHub `src/server.ts`, `src/tools/`, `src/connectors/`, and its integration tests; MCP Toolbox `internal/server/`, source/tool packages, and MCP tests; ToolHive `docs/arch/04-secrets-management.md`, `05-runconfig-and-permissions.md`, `08-workloads-lifecycle.md`, plus `pkg/{runner,secrets,runtime}/`; DBLab `engine/api/swagger-spec/dblab_openapi.yaml` and `engine/internal/{cloning,provision}/`; MCP Go SDK `mcp/{server,transport,conformance_test}.go` and `conformance/`; and Testcontainers-Go `modules/postgres/`. These are breadcrumbs, not code-copy instructions.

### Competitive Map as of 2026-08-05

| Category | Examples | What they already cover | Implication |
|---|---|---|---|
| Multi-database MCP | DBHub, Google MCP Toolbox | Connections, schema search, SQL tools, pooling, auth, observability, many databases | Do not compete on `execute_sql`, connectors, or tool count. |
| AI database clients | Tabularis, Chat2DB, DbGate | Desktop SQL UX, saved connections, AI chat, MCP, approval gates | Defer UI and avoid SQL-client positioning. |
| Governance and safe writeback | Bytebase, Synapsor | RBAC, approvals, masking, audit, reviewed capabilities, proposals and replay | v1 exports evidence but does not apply or govern production. |
| Provider-native agent database | Neon MCP, Supabase MCP, db9 | Branch lifecycle, project scopes, read-only modes, migrations, agent setup | Integrate later through adapters; do not hide provider capability differences. |
| Isolated database workspaces | PGSandbox, Anvil, Ardent, Postgres.ai DBLab | Local sandboxes, production-shape clones, thin clones, TTL, fast branches | The product must add task identity, portable leases, evidence, and cross-provider conformance. |
| Versioned database engines | Dolt, Argon, Xata and related systems | Branch, diff, merge, time travel, copy-on-write storage | Storage-engine innovation is outside the project. |
| Agent credential brokers | Tidebase and general secret brokers | Agent identity, short-lived grants, vaulted credentials | Reuse the capability-lease pattern; stay database-task-specific. |

### What Could Make This Viral

The launch artifact should be a 90-second reproducible failure-and-fix demo, not a feature list:

1. Start two agents in two Git worktrees against the same repository.
2. Show the raw baseline collide on one development database or expose a DSN.
3. Run `dbworktree attach` in both worktrees.
4. Let both agents apply conflicting migrations successfully in isolation.
5. Open two evidence manifests that connect each schema change, test, and query plan to the correct Git commit.
6. Revoke both leases and prove no role, database, lease handle, or reusable credential remains.

The strongest OSS distribution surfaces are a one-command quickstart, a provider-adapter interface, a public benchmark other projects can run, and pull requests that add real provider or framework fixtures. Virality is an outcome of a crisp, visible developer pain and trustworthy evidence; it is not an acceptance criterion that engineering alone can guarantee.

### Sources and Research

- [BranchBench: Aligning Database Branching with Agentic Demands](https://arxiv.org/abs/2604.17180) — 2026 benchmark showing that agentic branch-mutate-evaluate workloads expose major branching-latency versus query-performance trade-offs and that no evaluated system satisfies all workloads at scale.
- [MCP Toolbox for Databases](https://github.com/googleapis/mcp-toolbox) — mature multi-database MCP and tool framework with auth, pooling, structured tools, and OpenTelemetry.
- [DBHub](https://github.com/bytebase/dbhub) — token-efficient database MCP with progressive schema disclosure, multi-connection support, read-only controls, timeouts, and two core tools.
- [Tabularis](https://tabularis.dev/solutions/mcp-database-client) — direct prior art for a desktop database client whose saved connections are exposed to agents through MCP.
- [Synapsor](https://synapsor.ai/docs/what-is-synapsor) — direct prior art for reviewed database capabilities, credential isolation, proposed writes, evidence, and replay.
- [PGSandbox](https://pgsandbox.lvtd.dev/) — direct prior art for a local, task-isolated Postgres MCP server with restricted roles and TTL cleanup.
- [Anvil](https://withanvil.co/) and [Ardent](https://www.tryardent.com/) — current startups positioning production-shape Postgres branches for coding agents.
- [Neon MCP server](https://github.com/neondatabase-labs/mcp-server-neon) and [Supabase MCP](https://github.com/supabase-community/supabase-mcp) — provider-native scopes, read-only modes, project restrictions, branching, query, and migration tools.
- [Postgres.ai Database Lab](https://github.com/postgres-ai/database-lab-engine) — provider-neutral Postgres thin cloning and database branching for testing.
- [BridgeScope](https://www.vldb.org/cidrdb/papers/2026/p4-weng.pdf) — fine-grained LLM database tools, privilege-aware interfaces, transaction support, and proxy data transfer.
- [Database Context Compression](https://arxiv.org/abs/2606.28601) and [AutoLink](https://arxiv.org/abs/2511.17190) — evidence that large-schema context selection and compression are first-order problems rather than a prompt-formatting detail.
- [MCP `2026-07-28` specification](https://modelcontextprotocol.io/specification/2026-07-28), [MCP Security Best Practices](https://modelcontextprotocol.io/docs/tutorials/security/security_best_practices), and [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) — finalized stateless protocol, least privilege, stdio/HTTP transports, and the v1.7+ compatibility surface.
- [ToolHive](https://github.com/stacklok/toolhive) — Go reference for MCP workload lifecycle, versioned run configuration, secret providers, middleware, runtime isolation, and verified ownership cleanup.
- [Testcontainers-Go](https://github.com/testcontainers/testcontainers-go) — Go integration-test framework and Postgres module used for fixtures, not production lifecycle.
- [PostgreSQL 18 CREATE DATABASE](https://www.postgresql.org/docs/18/sql-createdatabase.html), [client connection defaults](https://www.postgresql.org/docs/18/runtime-config-client.html), [row security](https://www.postgresql.org/docs/18/ddl-rowsecurity.html), and [predefined roles](https://www.postgresql.org/docs/18/predefined-roles.html) — database mechanics and limitations that shape the local adapter and guardrails.
- [OpenTelemetry database client spans](https://opentelemetry.io/docs/specs/semconv/db/database-spans/) and [GenAI attributes](https://opentelemetry.io/docs/specs/semconv/registry/attributes/gen-ai/) — trace correlation and sensitive-content warnings.
