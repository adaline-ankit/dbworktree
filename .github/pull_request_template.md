## Scope

- PRD unit and requirement IDs:
- Decision record or issue:
- Behavior changed:

## Evidence

- [ ] `go mod verify`
- [ ] `go vet ./...`
- [ ] `go test ./...`
- [ ] `go test -race ./...`
- [ ] `git diff --check`
- [ ] Live provider checks run, or explicitly marked not run

Live-provider evidence:

## Security and claims

- [ ] No credentials, DSNs, SQL values, prompts, or sensitive tool arguments appear in the diff or captured evidence.
- [ ] Provider authority and subprocess boundaries remain fail closed.
- [ ] The PR does not make an alpha, containment, reliability, or benchmark claim beyond observed evidence.

## Remaining gaps

<!-- List known gaps. Write "None" only when every in-scope gate is observed. -->
