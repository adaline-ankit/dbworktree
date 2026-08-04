# Agent contribution contract

The canonical product and engineering contract is `docs/plans/agent-database-worktrees-prd.md`.

Before changing code:

1. Read the PRD's Goal Capsule, Verification Contract, Definition of Done, and the active implementation unit only.
2. The active unit is U9. Do not implement U1 or later units until `spikes/results/decision.md` records `go` or a precisely bounded `narrow` outcome backed by measured evidence.
3. Treat spike code as disposable. Carry forward validated contracts and fixtures, not accidental structure.
4. Use proof-first tests for behavior-bearing work. Capture the expected failing contract before implementation.
5. Never put credentials, DSNs, SQL values, prompts, or sensitive tool arguments in logs, fixtures, traces, evidence, issues, or pull requests.
6. Preserve the honest same-user security boundary. Do not describe the spike as production-safe.
7. Prefer official SDKs and external provider adapters over reimplementing protocol or storage engines.
8. Keep Git commits scoped and conventional. Report exact tests, live checks, commits, pull requests, and remaining gaps.

Relevant upstream code breadcrumbs are maintained in the PRD appendix.
