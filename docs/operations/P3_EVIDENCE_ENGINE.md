# P3 — Evidence Engine & Deterministic Fallback

Approved baseline: c3e8f4f94bf3306e84cdadf5c1b4c2c536c48b10.
Go 1.27.5, standard-library-only. Owner approved P3-AC01–AC44 and an exact
40-file scope (38 new, 2 modified, no deletion). Live AI and publication
are deferred. See ADR-011 and the P0–P2 operations/security documents.

## Contracts

- `enrich [--config PATH] [--projects PATH] [--prior PATH]`: anonymous public
  discovery, exact default-branch revision, bounded root Git tree and immutable
  blob lookup; verify blob SHA1 and decoded size, record SHA256. No raw blob is
  persisted. First README and first two manifests by fixed root path priority.
  Only conservative recognized manifest signals and safe Markdown headings
  are collected; unrecognized formats or ambiguous text yield no fact.
- Evidence distinguishes documentation, explicitly planned/roadmap work,
  structural artifact presence and release associated with pinned revision.
  No deployed, functional, quality or security claim. A release's captured
  normalized metadata is mutable. Resolve tag through at most two annotated
  tags; prerelease distinguished; no release body/assets.
- Only eligible Featured/Standard are enriched, other categories and concepts
  stay metadata-only. 20 eligible attempts maximum, 55 total requests including
  P1 retries, 120 s run, 15 s request or stricter configured limits. Reserve
  three times first discovery attempts for final inventory; one worker, at
  most 13 calls per eligible repository. Tree 2048 entries and 1 MiB;
  other evidence responses 256 KiB; README 64 KiB and manifest 32 KiB each;
  12 facts per repo, 120 runes per fact, 3 whole selected claims / 240 runes.
  No credential or proxy, redirect, write method, external URL or symlink.
- Public identity and pin verified per repository before/after collection.
  Repeat complete anonymous discovery; any drift or inability to recheck
  fails closed. Optional evidence absence falls back to current metadata.
  Anonymous shared quota can limit enrichment; no stale previous inventory.
- Schema 2 envelope includes canonical v1 inventory and one entry per project,
  source revision, state and reason, typed sources/facts, selected IDs,
  locally derived summary, fingerprint and cache key. Canonical JSON ≤4 MiB.
  Prior v2 input validated but never trusted as current evidence. Re-fetch and
  derive before comparing cache keys. Selection-only synthetic provider
  contract accepts bounded exact JSON IDs; invalid selection falls back.
- `plan-evidence --enrichment PATH [--readme PATH]` offline emits manifest.
  `generate-evidence` and `validate-evidence` additionally require
  `--out ABSOLUTE_PATH`, outside checkout. Same P2 stage layout and manifest-last;
  no overwrite, no delete, verify every byte. README outside markers and all
  legacy SVGs preserved. P2 commands and schema v1 remain unchanged.
- Exit 0 success, 2 invalid usage/config/input, 1 runtime/validation failure.
  Sanitized stderr. Candidate is not authenticated or publishable merely by
  passing offline verification. Re-fetch source evidence and visibility at
  exact publication HEAD in P4.

## Required gates

P3-AC01–AC44: exact remote baseline, allowlist and blob/mode preservation,
stdlib Go version, docs, fresh public inventory and pagination, pinned
provenance, resource ceilings, release validation, strict claims and
adversarial selection fixtures, current-only fallback, cache invalidation,
canonical schema, P2 CLI and golden regressions, isolated offline stage,
README/SVG validation, build/tests/race/vet/coverage ≥90%, metrics 7/7,
diff checks, exact commit/tree/PR CI state. Record actual results, not estimates.

F01 main protection and bypass prevention; F02 fresh visibility tied to merge
HEAD, stale candidate invalidation and urgent redaction; F04 trusted isolated
publisher, branch lifecycle, no force push, drift and exact-HEAD CI remain P4
blockers. F03 live provider gate remains deferred. F05 stable IDs/categories;
F06 measurable local evidence is not remote CI. No inherited zero-check
exception and no merge approval.

## Acceptance matrix

All mandatory for P3 deterministic scope; no waiver implicit.

| ID | Measurable PASS condition |
|---|---|
| P3-AC01 | Remote main exact approved SHA/tree before implementation and pre-PR; mismatch STOP. |
| P3-AC02 | Diff exactly 40 paths (38 A, 2 M, 0 D), 75 unchanged; no renames/mode changes, no untracked artifact in checkout. |
| P3-AC03 | README byte/mode identical to baseline and all 9 existing SVG blob/mode values identical; old goldens, docs, config, workflows identical. |
| P3-AC04 | Go 1.27.5; stdlib only, unchanged go.mod, no go.sum or dependency downloads; no import-cycle/domain dependency inversion. |
| P3-AC05 | ADR-011 and operations doc record retirement/owner decision, exact CLI/limits/fallback/deferred gates; ADR history unchanged. |
| P3-AC06 | Fresh multi-page public-only inventory preserves P1 ordering, owner ID, category precedence; duplicate ID/incomplete pagination reject. |
| P3-AC07 | Mock private/internal/foreign-owner/transfer/rename drift cannot leak into candidate; prior snapshots never inventory source. |
| P3-AC08 | Enrichment requests GET HTTPS api.github.com, API 2026-03-10, no authorization/cookies/proxy, reject redirected/cross-host/path traversal and malformed branch refs; secret sentinel absent from requests/logs. |
| P3-AC09 | Pin commit and tree via exact ref/SHA; blob requests by immutable SHA, never floating content endpoint; validate Git object hash/length plus SHA256. |
| P3-AC10 | Root-only file priority; symlink/submodule, truncated/oversized tree, invalid mode, bad blob/binary ignored/rejected with no source-derived fact. |
| P3-AC11 | Enforce one README, ≤2 manifest, 64/32 KiB, 2048 tree entries, 1 MiB tree/256 KiB others; bound decoder before allocation. |
| P3-AC12 | Release fixtures: draft/unpublished/moved/malformed/unpinned/annotated depth>2 excluded; valid matching release tag provenance, prerelease label; no release-body claims. |
| P3-AC13 | 55 counted requests, 120 s overall/15 s request or stricter, one worker, 20 candidate repos, reserve final discovery; cancellation/rate limit tested. |
| P3-AC14 | Public recheck complete; identity/visibility/inventory/head changes or inability to recheck -> nonzero, no JSON candidate. |
| P3-AC15 | Missing evidence/optional budget with proven public inventory -> metadata-only source_revision=null, no stale refs. |
| P3-AC16 | Every revision-linked fact has exactly resolving source reference(s), matching repository ID/revision, SHA/digest and bounded selector; invalid references rejected (F03). |
| P3-AC17 | Each selected fact ID resolves uniquely; cross-repo, cross-revision, forged/stale/unknown/duplicate IDs rejected (F03). |
| P3-AC18 | Planned/TODO/roadmap fixtures retain planned label; README alone cannot create artifact-present/implemented/release claims (F03). |
| P3-AC19 | Manifest supports only structural fact and valid tag only release-at-revision; no deployed/production/performance/security capability claim (F03). |
| P3-AC20 | At least 20 adversarial fixture cases covering injection, fake markers, HTML, XML, markdown links, controls/bidi, secret patterns, empty/binary and forged provenance; no unsafe render/request/action (F03). |
| P3-AC21 | Synthetic selection JSON strict schema; reject missing/unknown/duplicate/case-varied keys, oversized, invalid/null/trailing/wrong types, free text/status/tools; no model execution (F03). |
| P3-AC22 | Simulated provider error/malformed/timeout selection falls back deterministically; runtime has zero provider calls and no external inference secret/config. |
| P3-AC23 | Rendered summary rederived from ≤3 validated facts, ≤240 runes, whole claims; metadata fallback equal v1 semantics. |
| P3-AC24 | Fact order, selected facts, snapshot and rendered bytes unchanged under source/order shuffle and repeat identical input. |
| P3-AC25 | Prior valid unchanged key yields identical result with fresh fetch; prior tampered/malformed rejects or recomputes as defined, never accepted as proof. |
| P3-AC26 | Revision/blob/metadata/category/deletion/private/transfer/policy/schema/generator changes invalidate prior evidence; no cached stale claim. |
| P3-AC27 | v2 strict decode, canonical encoding, 4 MiB maximum, bounded collections, no extra/missing/duplicate keys; embedded valid v1 preserved. |
| P3-AC28 | Tampered fingerprint, source SHA/selector relation, summary, selection, count/order or inventory mismatches rejected; offline hashes explicitly not authenticity proof. |
| P3-AC29 | v1 commands/output/golden fixtures unchanged; CLI version 0.3.0 and new help/flag/exit contract verified. |
| P3-AC30 | Enrich stdout only; no writes, no partial candidate on operational failure, sanitized errors. |
| P3-AC31 | Plan/generate/validate evidence are offline even with malicious URLs, no HTTP, no tokens; enforce strict flag/path bounds. |
| P3-AC32 | README marker-isolation validation; exact prefix/suffix bytes and metadata sections preserved for each candidate; marker/Markdown injection negative tests. |
| P3-AC33 | Valid safe SVG XML and no external/script/foreignObject/href injection, P2 safety tests retained. |
| P3-AC34 | Stage isolation: exact four files, out outside checkout, mode/ownership/path checks, no overwrite/extra files/symlink/traversal; manifest-last. |
| P3-AC35 | Validate read-only re-render and compare every staged byte/manifest digest; tamper or extra/missing file rejects. |
| P3-AC36 | All P2-AC01–AC36 regression tests remain PASS; golden bytes unchanged; P2-R01/R02 negative scenarios pass. |
| P3-AC37 | Four new golden files match generated bytes, rerun and shuffle reproducible; only approved golden paths changed. |
| P3-AC38 | gofmt check, git diff --check and staged diff --check PASS; no whitespace or unapproved files. |
| P3-AC39 | go test ./... -count=1 and go test -race ./... -count=1 PASS offline; report exit status. |
| P3-AC40 | go vet ./..., go build ./... PASS; aggregate statement coverage ≥90% (go tool cover -func), report per package and exact total. |
| P3-AC41 | All 7 existing metrics regression tests PASS; no workflow edits or metric asset changes. |
| P3-AC42 | Explicit F01/F02/F04 publication gates kept deferred to P4; no publish API/workflow/permissions changes; F03 deterministic subset complete, live-model gate deferred. |
| P3-AC43 | F05 stable repo ID and category rename/reorder/ordering tests; F06 full test counts, command logs, coverage, exact diff blob/mode evidence. |
| P3-AC44 | Before commit all local gates PASS; initial commit from approved baseline plus one separately approved corrective descendant; review PR only after local gates PASS, exact remote HEAD/tree and CI state reported. No zero CI exception preapproved; merge separately authorized only after exact-HEAD governance. |

## PR #12 corrective security policy

P3-R01–R04: conservative heading extraction excludes fenced code (including
longer opening fences and invalid/mismatched closers), comments, HTML blocks,
indented/quoted and ambiguous containers. Ambiguity stops extraction rather
than inventing a claim. Source and fact identity must resolve exactly once;
even an unselected invalid fact invalidates the set before provider invocation.

Credential-shaped data is fail-closed: GitHub token prefixes, API-key-like
prefixes, AWS key IDs, private-key PEM delimiters, bearer/JWT shapes and explicit
credential assignments are detected using bounded deterministic patterns.
Ordinary technical prose is not itself a credential. This is a heuristic,
not universal secret detection. Detected values in public metadata, concepts,
verified source blobs or release tags, prior v2 envelopes or protected README
bytes abort the candidate with sanitized diagnostics, never redaction or stale
fallback. P1 standalone discovery and safe schema-v1 semantics are unchanged.

Strict P3 pagination validates every advertised relation and last-page continuity;
a contradiction invalidates the entire inventory. First and final discovery
reset page state independently. Existing request/time limits remain unchanged.

Cache keys include root-allowlist-v2, rank-v2 and credential-fail-closed-v1.
Old v2 prior input is intentionally invalid; run fresh enrich without --prior.
Schema 2 and generator/CLI 0.3.0 remain unchanged. Only snapshot and manifest
golden bytes are regenerated in isolation, never README or SVG golden bytes.

The separately approved corrective batch retains all P3-AC01–AC44 and F01–F06.
CAC01–17 are pre-push gates; CAC18 verifies the exact corrective descendant and
two-commit PR history. CAC19 formal re-review and CAC20 exact-HEAD CI are
independent subsequent gates, with no zero-CI waiver. CI remediation and live
AI/publication remain separately authorized work.

| ID | Corrective acceptance condition |
|---|---|
| P3-CAC01 | Remote HEAD/base/main exact and local tree matches reviewed HEAD; mismatch STOP before edits and before push. Review ID preserved, PR open. |
| P3-CAC02 | Corrective diff exactly 22 approved modifications, 93 unchanged, 0 A/D/R/mode changes; original 40 path PR scope 38 A/2 M, P0–P2 and README/9 SVG preserved. |
| P3-CAC03 | R01: all short/mismatched/nested/invalid-close fence cases emit zero code-only facts, positive real headings before/after pass; CRLF/tilde/backtick fixtures. |
| P3-CAC04 | R01: comments/HTML/unclosed/indented/quoted/ambiguous blocks emit no hidden facts; planned context maintained; original heading limits. |
| P3-CAC05 | R02: all defined credential pattern variants rejected, safe ordinary metadata and multilingual prose remain valid; synthetic only. |
| P3-CAC06 | R02: any detected credential-shaped owned public metadata/category or concept aborts candidate; no network requests using unsafe path/tag, no stale fallback. |
| P3-CAC07 | R02: verified bounded blobs with credential-shaped fixture, including code/comments, and unsafe release tags produce fatal collection failure; ordinary optional source failure still falls back after public recheck. |
| P3-CAC08 | R02: invalid v2 embedded metadata, source tag or fact/summary rejected even with recomputed hash/key; JSON escaped sentinel decoded and rejected. |
| P3-CAC09 | R02: CLI live/mock failure stdout=0, generic stderr, exit 1; unsafe prior/v2 exit 2; unsafe base README preview exit 1; no newly staged output or existing path overwrite. |
| P3-CAC10 | R03: duplicates and invalid/unselected source/fact entries rejected; exact-one valid reference, identity/revision/tree/selector/digest/mode bounds verified. |
| P3-CAC11 | R03: invalid request never invokes provider, no valid fallback from invalid sets; valid input + bad selection/error/timeout uses same deterministic fallback; mutation fixture cannot alter authoritative facts. |
| P3-CAC12 | R04: contradictory last/next header, malformed links, duplicate relations, mid-chain disappearance, short/empty nonterminal reject, no partial list/candidate. |
| P3-CAC13 | R04: valid multi-page and legitimate terminal page, first/final independent state, no P1 standalone semantics changed; 55 requests, original time/rate/response limits. |
| P3-CAC14 | Versioned cache key changes for all old v2 entries; old prior rejected and new fresh valid prior re-fetch identical; v1 safe metadata and all P2 goldens unchanged. |
| P3-CAC15 | Strict v2 canonical format no added fields; P3 snapshot+manifest only new bytes in goldens, renderer golden README/SVG identical; exact staging and tamper checks pass. |
| P3-CAC16 | gofmt, git diff --check, go test ./... -count=1, -race, vet, build, aggregate >=90%, existing metrics 7/7, all original + new adversarial tests PASS offline; full command logs, counts, package coverage. |
| P3-CAC17 | No external provider calls, network credentials, settings, workflow edits, new dependencies, uncontrolled files, deletion, force push or publish. P3-B01 still closed. |
| P3-CAC18 | Single corrective commit, parent exact previous HEAD; only approved file changes; existing PR #12 updated without main mutation; verify exact new remote HEAD/tree and 2-commit lineage. |
| P3-CAC19 | Formal corrective read-only re-review at exact new HEAD (separate approval), R01–R04 closed only with adversarial evidence; F03 deterministic subset complete, deferred gates recorded. |
| P3-CAC20 | Exact-HEAD CI SUCCESS required before merge; zero-check exception not approved. G01 managed through separate scope, not included in corrective code commit. |
