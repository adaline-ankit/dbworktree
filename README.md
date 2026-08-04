# dbworktree

Task-scoped PostgreSQL workspaces, capability leases, and verifiable evidence for coding agents.

> [!WARNING]
> This repository is in the U9 falsification spike. It is experimental, not production-safe, and does not yet make a security or reliability claim.

## The bet

Git worktrees isolate code, but coding agents still collide on shared development databases. `dbworktree` explores a control plane that binds a Git worktree to a disposable PostgreSQL workspace, exposes only lease-scoped operations, and emits evidence a reviewer can verify independently.

The project does **not** build another database branching engine or general SQL client. The first provider is [PGSandbox](https://github.com/LVTD-LLC/pgsandbox); the first decision is whether `dbworktree` adds enough task identity, recovery, capability, and evidence value over direct PGSandbox to justify existing as a separate project.

## Current milestone: U9

The only authorized implementation unit is the PGSandbox-overlap kill shot:

- pin and probe PGSandbox's machine-readable contract;
- model one durable worktree lease;
- prove exact provider-resource rediscovery after ambiguous outcomes;
- prove credential re-resolution after broker restart;
- expose the thinnest agent-facing operations;
- produce a minimal deterministic evidence subject;
- compare raw database MCP, direct PGSandbox, and `dbworktree` over the same provider.

The result must be an explicit `go`, `narrow`, `upstream`, or `stop` decision. Durable product architecture does not begin before that gate.

The measured U9 outcome is **NARROW**: continue only with the durable worktree-lease and verifiable-evidence wedge above PGSandbox. Read the [decision record](spikes/results/decision.md) and [provider-capability record](spikes/results/provider-capabilities.md).

## Security boundary

The intended v1 boundary is broker-mediated authority and containment of repository subprocesses. It does not claim to contain an unrestricted coding agent running as the same operating-system user. Source credentials and production mutation remain out of scope.

Read the complete [product and engineering PRD](docs/plans/agent-database-worktrees-prd.md) before contributing.

## License

MIT
