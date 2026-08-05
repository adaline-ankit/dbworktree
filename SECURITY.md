# Security policy

## Supported versions

dbworktree has no supported production release. The current repository is an experimental spike and must not be used with production credentials or databases.

## Reporting a vulnerability

Use [GitHub private vulnerability reporting](https://github.com/adaline-ankit/dbworktree/security/advisories/new). Do not open a public issue containing credentials, DSNs, SQL values, prompts, private schemas, database contents, or exploitable details.

Include the affected commit, exact dependency and provider versions, a synthetic reproduction, the authority gained, and whether the issue crosses the documented same-user boundary. The maintainer aims to acknowledge reports within seven days. No bounty or disclosure timeline is currently promised.

## Current boundary

The intended boundary is broker-mediated, lease-scoped disposable database authority plus containment of authorized repository subprocesses. The U9 spike does not contain an unrestricted coding agent running as the same operating-system user, does not prove OCI isolation, and does not make source or production mutation safe.
