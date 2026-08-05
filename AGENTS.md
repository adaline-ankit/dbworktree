# Agent contribution contract

The canonical product and engineering contract is `docs/plans/agent-database-worktrees-prd.md`.

Before changing code:

1. Read the PRD's Goal Capsule, Verification Contract, Definition of Done, and the active implementation unit only.
2. Read `spikes/results/decision.md` before selecting work. U9 recorded a bounded `narrow` outcome, so only the precisely scoped U1 foundation in that record is authorized. U2 and later units remain gated by the PRD dependencies and milestone evidence.
3. Treat U9 spike code as disposable. Carry forward validated contracts and fixtures into production packages; do not promote the spike layout by default.
4. Use proof-first tests for behavior-bearing work. Capture the expected failing contract before implementation.
5. Never put credentials, DSNs, SQL values, prompts, or sensitive tool arguments in logs, fixtures, traces, evidence, issues, or pull requests.
6. Preserve the honest same-user security boundary. Do not describe the spike as production-safe.
7. Prefer official SDKs and external provider adapters over reimplementing protocol or storage engines.
8. Keep Git commits scoped and conventional. Report exact tests, live checks, commits, pull requests, and remaining gaps.

## Required verification

Run these credential-free checks before opening or updating a pull request:

```text
go mod verify
go vet ./...
go test ./...
go test -race ./...
git diff --check
```

Live provider tests are separate evidence. They require an isolated `PGSANDBOX_HOME`, the exact pinned PGSandbox binary, and a compatible `psql`. Never describe skipped live tests as passing.

## Pull request boundaries

- Link the PRD unit and requirement IDs the change implements.
- State whether behavior changed and which tests prove it.
- Separate fixture/contract results from live-provider results.
- Keep unresolved security or evidence gaps visible; do not weaken a gate to make CI green.
- Do not begin public-alpha packaging, release automation, or production claims before the U7/U8 evidence gates authorize them.

Relevant upstream code breadcrumbs are maintained in the PRD appendix.
