# U9 conflicting-worktree fixture

The two worktrees intentionally define incompatible `accounts` tables. The
live kill-shot test applies them to separate PGSandbox resources and requires
different schema digests, proving that neither task observed or mutated the
other task's database.
