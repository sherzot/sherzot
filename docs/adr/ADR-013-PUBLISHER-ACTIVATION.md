# ADR-013 — Review-only publisher and isolated legacy ref writers

Status: proposed for consolidated P4 review; activation blocked until all
operational gates in [P4 publishing](../operations/P4_PUBLISHING.md) pass.
Supersedes ADR-010's stable bot ref assumption; preserves ADR-008/009/011/012.

## Decision

- Collect anonymously twice, independently, at exact trusted main; compare
  canonical preflight-report SHA-256. No source payload, credentials, staged
  files, cache or artifacts cross the new publisher's job boundary.
  Both independent collectors and the manual preview use explicit
  `enrich --publication`: select eligible projects by the local 55-request
  ceiling and 13-request per-repository reserve, not by live anonymous quota.
  A lower actual quota is still enforced; insufficient capacity or uncertain
  upstream input aborts, rather than producing a different metadata-only
  candidate. A strict discovery has one attempt per page. Verified absence
  and deterministic content-policy exclusions may still fall back. Ordinary
  P3 enrichment is unchanged. Log the existing bounded canonical preflight
  report (fixed paths, operations and hashes only) in each job; still pass
  only the complete report digest between jobs.
- A separate main-only protected environment issues a short-lived GitHub App
  installation token restricted to the public profile repository. It never
  enters source collection. No PAT, AI inference, workflow-write,
  administration, check/status permissions, direct main push or auto-merge.
- Publish canonical in-memory bytes for only README.md,
  assets/profile-sync/featured.svg and data/profile-sync/snapshot.json.
  Verify every Git object, the full leaf tree, a sole baseline parent,
  current main and returned ref/PR identities. Never replace or delete refs.
- Use automation/profile-sync/<base>-<manifest SHA-256> refs, one open
  automation PR at most; exact matching PR reuse is idempotent. A stale
  candidate/foreign PR/manual conflict blocks the publisher. Owner closes
  or resolves stale candidates without branch deletion or forced updates.
- Keep a separate existing legacy metrics/output path. Only fixed SVGs,
  digest-verified artifacts, trusted main, separate generation and publication
  jobs, pinned actions, a separate scoped legacy App and non-force fast-forward updates to existing refs. GitHub Actions is not offered as a ruleset bypass actor in the repository UI; do not grant the profile App legacy bypass. The legacy App is contents-write only, with a separate environment and bypass limited to metrics/output; neither App can bypass the other's namespace or main review.
  No new ref creation by the legacy script.
- A six-hour schedule plus manual and repository_dispatch receiver meet
  eventual sync and event reception. Authorized source-side event emitters
  are not configured by this change. Payload is intentionally ignored.
- Activation is disabled by default. Runtime checks are necessary, not
  sufficient: authenticated ruleset/bypass/installation proof, actual dry-run,
  exact candidate CI and owner fresh-source verification remain mandatory.

## Consequences

Nonatomic cross-repository updates can race. No universal freshness
guarantee, universal secret detector or independent enforcement of all
ruleset bypass actors by the scoped App is claimed. If evidence disappears,
preflight blocks with redaction-required before minting a token. Historical
public Git data or stale branches cannot be silently removed. Rate limits,
main drift, malformed data, unapproved governance or partial failures block
the workflow instead of weakening policy. There is no automatic cleanup.
