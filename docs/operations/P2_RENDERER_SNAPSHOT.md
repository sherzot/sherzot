# P2 — Deterministic Renderer & Snapshot

Owner-approved baseline: `6bfcc27c3ebd5d43e5dd8e970b94ca2c61802cc7`; tree `295f8e1e8648bd96197d3efafee6b4427c56a91d`. Go 1.27.5, standard library only. P2 is a local candidate preview, not a publisher. No AI, source revision collection, workflow changes or activation.

## Contracts

- `discover` remains the P1 read-only REST 2026-03-10 command. `plan`, `generate`, `validate` accept its explicit JSON output and do not access network or credentials. Local JSON is not fresh authenticated visibility evidence. The application independently checks public visibility, owner, category, identity, complete group set and duplicate IDs/names.
- Snapshot version 1, generator 0.2.0, evidence mode repository_metadata_preview. Stable numeric identity. Canonical category order Featured, Standard, Archived, Forked, Infrastructure, then case-insensitive full name and numeric ID. Concepts sorted by key; preserve Engineering Framework and Sophia without public link/deployment claims.
- Per-project SHA-256 covers canonical JSON of schema, generator version, owner ID and the normalized metadata projection with fingerprint empty. Source revision remains null; evidence reference is repository metadata description, not pinned source or semantic proof. Normalized description is attributed to GitHub metadata, not asserted as implemented functionality. No prior snapshot is used as a data source, so removal of a repo removes its entry in the next candidate.
- Config project schema 1 supports typed owner-managed concepts and the P1 empty array. Strict discovery JSON keys, no unknown/duplicate/null values, bounded depth. Snapshot decode accepts only exact canonical bytes with validated fingerprints.
- README initial edit is exactly 73 additional bytes, marker lines only. Candidate replaces only managed body between a unique exact pair of LF marker lines within Featured work and preceding Technology; protected prefix/suffix byte identical. All nine existing SVG files remain preserved. Existing framework image is referenced for owner-managed framework; Sophia remains explicitly an architecture concept.
- The embedded Markdown/SVG templates only receive normalized values. Metadata descriptions are escaped plain text; links are canonical GitHub URLs. Generated SVG has a strict XML vocabulary, no scripts, event handlers, external references, DTDs, or arbitrary attributes. Old featured assets are not overwritten. Candidate overlay uses a new featured SVG and categorized links for all entries, including empty-category indicators.
- Manifest records the three candidate artifact paths, byte counts and SHA-256; preview_only=true. Manifest itself is the fourth artifact and is written last. Plan has no file writes; generate requires a clean absolute fresh directory, existing real parent outside any Git checkout, exclusive creation, private mode, root-confined filesystem operations. Never overwrite or delete. Incomplete stage remains invalid for inspection. Validate re-renders and compares every byte, rejects unexpected entries, symlinks, incomplete or tampered stages; it writes nothing. Stage is an overlay, not a standalone clone; existing relative README assets come from the baseline.
- Bounds: discovery and snapshot 16 MiB, README/SVG 512 KiB each, manifest 16 KiB, 10,000 repositories, 20 featured cards, description max 4,096 bytes, display max 240 runes, JSON depth 32. Local inputs and output parent must be real paths (resolve OS symlink aliases first); failure produces no publishable candidate. Same-user mount or namespace manipulation is outside this local preview trust model.

## Local operation

```sh
profile-sync discover --config config/profile.json --projects config/projects.json > /tmp/discovery.json
profile-sync plan --discovery /tmp/discovery.json --readme README.md --projects config/projects.json
profile-sync generate --discovery /tmp/discovery.json --readme README.md --projects config/projects.json --out /tmp/profile-engine-p2-stage
profile-sync validate --discovery /tmp/discovery.json --readme README.md --projects config/projects.json --out /tmp/profile-engine-p2-stage
```

Exit codes unchanged: 0 success, 2 invalid input/usage/config, 1 runtime/validation/staging failure. Error messages do not print raw input, path, or credentials. The four stage paths are README.md, assets/profile-sync/featured.svg, data/profile-sync/snapshot.json, manifest.json. No publish action exists.

## P2 acceptance matrix

| ID | Gate | Verification |
|---|---|---|
| P2-AC01 | Approved main baseline | Git remote baseline before commit/PR |
| P2-AC02 | Exact Go 1.27.5 and zero external modules | Toolchain/module verification |
| P2-AC03 | Snapshot schema version 1 | Domain and snapshot tests |
| P2-AC04 | Canonical ordering | Snapshot/application tests |
| P2-AC05 | Shuffled input identical artifacts | Golden manifest/reorder tests |
| P2-AC06 | Deterministic SHA-256 fingerprint | Snapshot tests |
| P2-AC07 | Identical input identical manifest | CLI two-stage and golden tests |
| P2-AC08 | Metadata change alters projection/output | Domain and render tests |
| P2-AC09 | Rename retains ID | Application tests |
| P2-AC10 | Removed/transfer/visibility loss not reused | Application tests; no prior snapshot source |
| P2-AC11 | Nonpublic/uncertain visibility rejected | Application tests |
| P2-AC12 | Owner mismatch rejected | Application tests |
| P2-AC13 | P1 category precedence enforced | Existing policy and application tests |
| P2-AC14 | Duplicate/conflicting ID rejected | Application/domain tests |
| P2-AC15 | Missing evidence never fabricated | Metadata-only fixture, null source_revision |
| P2-AC16 | Framework and Sophia preserved | Config and golden tests |
| P2-AC17 | Unique marker pair | Marker tests |
| P2-AC18 | Malformed/reversed/nested/duplicate markers rejected | Marker tests |
| P2-AC19 | Protected README unchanged | Marker test and initial diff verification |
| P2-AC20 | Initial README +73 marker bytes | Git blob/byte verification |
| P2-AC21 | All 9 existing SVG byte/mode identical | Git tree verification |
| P2-AC22 | SVG valid XML and allowlist | SVG and golden tests |
| P2-AC23 | Markdown/XML injection safely escaped or rejected | Render tests |
| P2-AC24 | Unsafe URLs and markers rejected | Domain/application/marker tests |
| P2-AC25 | Traversal/symlink rejected | Staging tests |
| P2-AC26 | No overwrite | Staging and CLI tests |
| P2-AC27 | Resource bounds | Domain, decoder, artifact, staging tests |
| P2-AC28 | Plan no writes | CLI test |
| P2-AC29 | Exactly four staging files | Staging validation, manifest |
| P2-AC30 | Tampering/unexpected files rejected | Staging/CLI tests |
| P2-AC31 | Existing discovery compatibility | P1 tests and CLI tests |
| P2-AC32 | Golden artifacts exact byte match | Golden preview test |
| P2-AC33 | Build, test, race, vet | Actual command results |
| P2-AC34 | >=90% aggregate statement coverage | Atomic coverage |
| P2-AC35 | Existing metrics tests 7/7; snake/workflow unchanged | Metrics tests, tree diff |
| P2-AC36 | 31 additions, 7 modifications, 39 unchanged, zero deletes | Exact file allowlist and remote tree |

All local gates pass before review PR. Actual command results and exact tree/HEAD recorded in PR. P0 zero-CI exception does not carry forward; check actual PR CI separately. No merge authorization.

## Findings carried forward

Formal review: https://github.com/sherzot/sherzot/pull/9#pullrequestreview-6420872737.

- F01 (P4 blocker) main protection and publisher bypass prevention remain unresolved.
- F02 (P4 blocker) preview rejects nonpublic input and does not reuse dropped entries; fresh merge-time verification tied to exact HEAD, invalidation and urgent redaction remain mandatory.
- F03 (P3) claim-level pinned evidence, planned/implemented distinction, adversarial validation and current-evidence fallback.
- F04 (P4) isolated trusted publisher, stable branch lifecycle, no force push, stale PR/base drift handling, exact HEAD approval, CI trigger verification.
- F05 (P1/P2) stable IDs/classification retained; metadata-only deterministic renderer and canonical snapshot tested. P3 fresh AI generation is not intrinsically deterministic.
- F06 measurable P1 and P2 acceptance metrics; local tests are not a substitute for claimed GitHub CI success. P1 owner merged manually with no recorded CI or formal review; no new exception inferred.

P2 does not activate profile updates. Existing workflow settings and secrets are not altered.
