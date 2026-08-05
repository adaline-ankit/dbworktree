# Contributing to dbworktree

dbworktree is evidence-gated research software. Contributions should reduce a documented agent-database failure without expanding authority or making claims beyond observed tests.

## Start with the contract

Read `AGENTS.md`, the PRD Goal Capsule and Verification Contract, `spikes/results/decision.md`, and the active implementation unit. Open an issue before work that changes a security boundary, evidence format, provider contract, or milestone scope.

## Local verification

Use Go 1.26 or the version declared in `go.mod`, then run:

```text
go mod download
go mod verify
go vet ./...
go test ./...
go test -race ./...
git diff --check
```

The default suite is credential-free. Live PGSandbox tests require an isolated provider home and exact executable paths; follow `spikes/results/decision.md`. Record whether each live test executed or skipped.

## Pull requests

Keep changes aligned to one authorized PRD unit. Include the direct baseline, proof for changed behavior, live-provider status, security impact, and remaining gaps. Use synthetic fixtures and redact sensitive values before they reach Git, CI, logs, issues, or review comments.

Do not weaken a check, broaden an agent tool, or add raw SQL/credential access merely to simplify an implementation. Unknown provider schemas, ambiguous ownership, missing capabilities, and incomplete evidence must fail closed.
