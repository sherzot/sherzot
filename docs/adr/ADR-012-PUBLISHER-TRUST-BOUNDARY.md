# ADR-012 — Separate dry-run and publisher trust boundaries

- Status: accepted for P4-A only by owner implementation approval, 2026-12-20.
- Baseline: 0c05ba536f9496a14fc80e605bacf31b30f53e41.
- Related: ADR-008/009, ADR-011, threat model, P3 evidence engine and CI remediation.

## Context and drivers

Profile changes must reflect fresh, public, pinned project evidence, preserve
protected README context and existing assets, and be reviewable as an exact
Git diff. Source files, events and staged candidate data are not authority.
The main branch was observed unprotected; detailed authenticated protection
and Actions settings were not accessible. Existing metrics and snake
publication workflows require a separately approved security review.

## Decision

Split P4 into three independently approved batches:

1. P4-A: use P3 anonymous collection, canonical v2, deterministic renderer,
   isolated four-file stage and offline digest-only preflight. Add a manual
   read-only workflow, guarded to exact main, with no PR/branch creation,
   remote writes, custom credentials, uploads or live activation.
2. P4-B: verify/configure governance and harden legacy publisher isolation;
   separately provision and verify a scoped GitHub App only for the profile
   repository. No App credentials, rulesets or settings changes in P4-A.
3. P4-C: only after P4-B gates, introduce isolated App-backed publisher
   and owner-reviewed PR, scheduled/event/manual generation, provenance
   and freshness revalidation. No direct main writes or auto-merge.

Offline identity labels are not Git authenticity or source freshness proof.
The trusted orchestrator checks exact Git checkout/tree and remote main
before/after generation. The planner checks current and prior canonical
snapshots, rederives rendered artifacts, validates the private stage,
compares three allowlisted paths and signals no-change or proposed change.
Missing previous repository ID blocks normal publication and requires a
separate urgent owner-reviewed redaction; do not disclose the removed
identity in the diagnostic. Public historical data may persist. No
universal secret detection, OS/network sandbox or atomic cross-repository
transaction is claimed.

App installation tokens are short-lived and repository scoped; contents
write is not automatically branch scoped. Required checks, restricted
ref writes, protected main, no bypass, owner approval and exact-HEAD fresh
source verification are required before live activation. The App does not
receive administration, workflows, check/status write or other repo
permissions. The private key is isolated from generation. Actual permission
and PR CI trigger behavior are verified after separate provisioning.

## Alternatives and trade-offs

Direct push or publication from the generator was rejected: mixes trust
zones and bypasses review. The built-in workflow token can require
additional approval for workflow-created PR runs; a scoped App is the
owner's future preference, not installed by this batch. PATs have wider
lifetime/exposure and are rejected. Dry-run creates more delivery steps
but proves deterministic behavior without publication credentials. P3's
anonymous quota can delay/diminish evidence; fail closed on uncertainty
rather than bypassing resource limits.

The P0 stable automation branch policy is not changed by P4-A. Repeated
squash merges can make the existing bot tip diverge from main; a permanent
branch cannot simply be reset because force push/deletion are prohibited.
P4-C requires a separate ADR/owner decision: prefer deterministic per-base
and candidate refs with at most one open automation PR, or an explicitly
reviewed fast-forward/merge reconciliation policy. No branch or PR lifecycle
automation is implemented here.

## Consequences and rollback

Preflight success never authorizes a publication or a merge. Preview
report contains fixed paths and hashes only, not source text. Legacy
README/SVGs, CI, Go dependencies, existing goldens and workflows remain
unchanged. Disable future activation by not approving P4-B/C; any code
rollback is an owner-reviewed corrective PR, not a destructive reset.
F01–F06 and P3 historical CAC19/20 gaps remain. No zero-CI exception.
