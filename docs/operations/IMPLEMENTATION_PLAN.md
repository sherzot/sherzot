# Delivery plan

Every batch requires separate owner authorization, exact baseline, allowlisted diff, validation evidence, review PR and separate merge approval. Stop on baseline drift or scope violation. Never delete files/branches without approval.

| Batch | Scope | Exit gate |
|---|---|---|
| P0 | Six architecture/governance Markdown files only | Existing 14 blobs unchanged; six additions; no settings changes |
| P1 | Go module, CLI foundation, domain/application ports, GitHub read adapter, config and tests | Stable Go pin; pagination, visibility, stable IDs, bounded HTTP verified |
| P2 | Deterministic renderer, snapshot, templates, controlled README markers and approved SVG paths | Golden tests, unchanged protected bytes, valid SVG, idempotency |
| P3 | GitHub Models adapter, evidence collection, fingerprint/cache, fallback | Model ID/quota/auth verified; schema, claim and injection tests |
| P4 | CI and sync workflows, isolated publisher, dispatch integration | Protection enforced; scoped credentials; PR CI trigger behavior verified |
| P5 | Security and regression verification | Race tests, secret scan, coverage target, existing metrics/snake checks |
| P6 | End-to-end acceptance, operations docs and controlled activation | Owner acceptance, rollback rehearsal, no unresolved high risks |

P1–P6 exact file allowlists must be approved before each batch. Event dispatch across repositories needs separately approved source workflows or GitHub App integration; schedule covers missing events. Cron target four runs/day at six-hour intervals; Actions timing is best effort. No-change run creates no commit or PR. Publisher may update only its authorized branch with lease; never merge. Verify GitHub token-created PR CI behavior and use approved scoped App if required. Preserve previous valid output on failure except privacy loss, which requires urgent redaction. Rollback via owner-approved corrective PR, not destructive reset.
