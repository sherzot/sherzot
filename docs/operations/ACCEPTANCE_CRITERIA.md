# Acceptance criteria

## P0
- Exact approved main baseline verified before writes and PR.
- Exactly six approved Markdown additions; zero existing modifications/deletions.
- All 14 baseline file blobs preserved; no settings/secrets/permissions changes.
- Architecture, ADRs, threat model, roadmap and acceptance gates documented.
- Review PR on feat/profile-engine-p0-architecture; exact HEAD and diff evidence reported.
- No merge without separate owner approval.

## Engine acceptance (future batches)
- Discover every public repository with complete pagination; classify archive/fork/infrastructure separately; owner controls featured and maturity.
- New public repo produces candidate PR; NEXORA evidence changes update card; unchanged evidence does not call AI.
- Six-hour schedule, dispatch and manual trigger verified; no-change run is no-op.
- Deterministic rendering, stable ordering and identical output for identical input.
- README outside marker boundaries byte-identical; invalid markers fail closed.
- SVG XML valid and sanitized; unsafe URLs, path traversal and unexpected output rejected.
- Private or uncertain visibility blocks publication; visibility loss triggers redaction review.
- AI schema and evidence validation, prompt injection isolation, bounded input and safe fallback verified.
- API timeout/rate-limit and incomplete pagination tests; no partial unsafe publication.
- Existing metrics and snake workflows remain functional.
- Go tests, race detector, vet, golden tests and security-critical scenarios pass; target >=90% coverage for new engine, with exclusions documented.
- Publisher cannot directly write main or auto merge; branch protection and credential scope verified before activation.
- Exact PR HEAD, baseline, allowlisted diff, CI results and owner approval required before each merge.

P0 is documentation-only: runtime tests and production acceptance are not claimed as executed.
