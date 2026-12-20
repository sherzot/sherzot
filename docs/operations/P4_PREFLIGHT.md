# P4-A — Dry-run & Preflight

Baseline `0c05ba536f9496a14fc80e605bacf31b30f53e41`, tree
`594b9137056a3e4ea13ec57da36f9fb30d985098`.
Exact scope: nine new paths and `cmd/profile-sync/main.go` help/dispatch
only; 115 baseline files unchanged. No generated files tracked.

## Contract

```text
profile-sync preflight --repo ABSOLUTE_PATH --base 40_HEX --tree 40_HEX --enrichment ABSOLUTE_PATH --stage ABSOLUTE_PATH
```

All five flags required exactly once, separate tokens, in any order.
Identity labels must be lowercase nonzero SHA-1. Root, input and stage
must be absolute, canonical, non-symlink and disjoint. This offline
command does not read Git metadata, run subprocesses, use credentials,
call HTTP or write files. Trusted orchestration verifies the actual
Git SHA/tree and remote main. Existing version 0.3.0 and P1–P3 commands,
schemas and goldens remain unchanged.

- Initial state: README SHA-256
  `f050b7cfb5783d9c0e475d92f6287d26d01991c7026281fcca7d7311ed5cb971`;
  both generated publication paths absent. Partial pair fails.
- Existing state: all three baseline files regular mode 0644, no
  hardlinks or symlink components, bounded; canonical v2 prior snapshot
  must rerender to exact baseline bytes, including README and SVG.
  No fallback to obsolete/invalid prior data.
- Current candidate: P3 codec and renderer, validated four-file private
  stage (README, featured SVG, v2 snapshot, preview manifest), strict
  ownership/modes, exact rederived bytes, no extra files. Re-read
  baseline and input identities/bytes before emitting success.
- Compare stable repository IDs; missing previous ID returns
  REDACTION_REVIEW_REQUIRED and no report. Same-ID rename or addition
  is a proposed change only. Never reveal removed ID or metadata in
  diagnostic. Owner redaction review is separate.

Report: canonical JSON with schema_version=1, preview_only=true,
baseline_commit, baseline_tree, candidate_manifest_sha256, status,
and exactly three entries sorted by path (README.md,
assets/profile-sync/featured.svg, data/profile-sync/snapshot.json).
Each entry contains path, operation (add/modify/unchanged),
before_sha256 (null only if absent), after_sha256. Digest lowercase
hex of exact bytes. status is no_change iff all unchanged; otherwise
changes_proposed. Manifest is never a publication path. No timestamps,
raw evidence, source claims or execution metadata. Limits: README/SVG
512 KiB each, v2 4 MiB, manifest 16 KiB, report 4096 bytes; 10s context
deadline, local target 5s on bounded fixtures. Read-only OS calls are
bounded by size; context checks do not claim preempting stalled OS I/O.
Exit 0 report, 2 invalid usage/input, 1 validation/runtime/redaction;
generic stderr only. Construct full output before write; failed output
writer returns 1 (a partial underlying I/O write cannot be retracted).

## Read-only workflow

Profile Engine Preview is workflow_dispatch only with no inputs.
Guard repository sherzot/sherzot, refs/heads/main, event workflow_dispatch,
nonzero exact SHA before checkout. ubuntu-24.04, 15 minutes, concurrency
profile-engine-preview without cancel-in-progress. Only contents:read;
pinned checkout and setup-go as in CI, cache/credential persistence off,
Go 1.27.5 standard library and frozen module digest. Clean checkout and
exact remote main before/after; no remote write. Private ephemeral
RUNNER_TEMP workdir, unset GITHUB_TOKEN/GH_TOKEN before P3 enrich; 55
requests/120s/15s and existing anonymous visibility/fallback rules.
Generate and validate four-file stage, run preflight, print only bounded
report following final Git checks. No upload, secret, cache, live
publication, source repo change, or raw snapshot in logs.

## Acceptance gates (P4A-AC01–AC28)

| ID | Verification contract |
|---|---|
| 01 | Before edits and commit/PR exact baseline/tree and branch absence. |
| 02 | Exact allowlist 9 A/1 M, 115 unchanged, no D/R/mode changes, README and 9 SVG byte/mode identical. |
| 03 | Go 1.27.5 and stdlib/module checksum; no dependency fetch. |
| 04 | ADR-012, CLI compatibility, F01–F06, historical P3/CAC/CI gates. |
| 05 | Strict flags, SHA and end-to-end dispatcher tests. |
| 06 | Fixed paths, safe file types/modes, exact first README, pair absence/mismatch. |
| 07 | Existing canonical prior, rerender, same-byte replacement and drift rejection. |
| 08 | P3 credential/marker/codec and exact private stage validation, negative tamper. |
| 09 | Three ordered fixed digest paths; add/modify/no change only. |
| 10 | Stable ID loss redaction, additions/rename; no private identifiers in output. |
| 11 | Deterministic serialized report. |
| 12 | First-run add/modify, no-op, single/multi-change tests. |
| 13 | Read-only/no token/no network/no subprocess preflight; existing goldens. |
| 14 | Size and deadline bounds, at least 20 negative cases. |
| 15 | Sanitized errors and bad/short writer behavior. |
| 16 | Manual-only workflow, guarded exact HEAD/tree and remote main. |
| 17 | Read-only token, no persisted credentials/upload/cache/write. |
| 18 | Private stage/clean checkout and digest-only output. |
| 19 | Independently verified action pins, actionlint 1.7.12, Bash syntax. |
| 20 | Static negative workflow policy and fixture-driven isolated workflow blocks. |
| 21 | Existing P3 constraints and regression, no network credential escalation. |
| 22 | Full tests, race, vet, build and >=90% weighted coverage, no skips. |
| 23 | Metrics 7/7, gofmt and staged/unstaged diff check. |
| 24 | Local gates PASS, one commit exact parent, one review PR. |
| 25 | Nonempty exact-HEAD PR CI SUCCESS; no zero-CI. |
| 26 | Separate formal review and owner squash approval. |
| 27 | Separate squash/sole-parent/tree/main push CI then separately authorized exact-main preview run. |
| 28 | No live App, settings, secrets, permissions, dispatch or publish; P4-B/C separately gated. |

Validation fixture strategy: canonical P3 golden input and initial README
in isolated temporary paths, synthetic metadata edits, checked actual
renderer/codec/staging, no new committed fixtures. Workflow fixture
harness substitutes only anonymous network collection and public remote
ref lookup; it is not a real GitHub workflow run. Independent local
tests/race/vet/build/coverage and PR CI recorded in verification report.

## Governance and release sequence

F01 main protection/bypass, F02 visibility/redaction, F03 AI deferred,
F04 publisher credential, F05 stable IDs/categories, F06 exact CI and
review evidence remain. P3 historical CAC19/20 gap not retroactively
waived. Main observed unprotected; detailed authenticated settings
not verified. P4-B must separately configure/verify required checks,
protection, non-bypass and scoped App; legacy metrics/snake security
review and output preservation. P4-C separate exact scope and owner
approval for publisher, source dispatch, schedule, fresh verification
at exact merge HEAD, stale-candidate and ref lifecycle policy. No
deletion/force push/direct main push/auto-merge. P4-A review, merge and
one actual manual preview execution each separately authorized; no
live dry-run claimed by local fixture success.
