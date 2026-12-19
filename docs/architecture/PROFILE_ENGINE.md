# Dynamic GitHub Profile Engine

## Approved architecture
Go CLI, standard-library-first, JSON configuration, GitHub Models with deterministic fallback, categorized display, all public repositories, PR-only publication. No database or persistent service. Pin a supported stable Go version in P1 after compatibility verification.

## Boundaries
cmd/profile-sync composes application use cases and infrastructure adapters. Domain owns Repository, Project, Evidence, Snapshot and Policy; it imports only the standard library. Application imports domain and defines RepositorySource, EvidenceSource, SummaryProvider, SnapshotStore and Renderer ports. Infrastructure implements ports using net/http, encoding/json, crypto/sha256, log/slog and templates. CLI never pushes or merges. Publisher is a separate Actions job.

## Pipeline
Discover all public repositories with pagination and stable IDs; verify visibility before collecting and before publishing. Collect bounded metadata, README, releases and approved public manifests at pinned source revisions. Treat evidence as untrusted. Classify deterministically: owner-selected Featured, original Standard, Archived, Forked, Infrastructure and owner-managed Concept. Preserve framework and Sophia descriptions without inventing links or deployment claims. Profile repository is infrastructure, not a product.

Fingerprint normalized evidence, model/prompt/schema and generator versions; exclude volatile timestamps. Reuse validated summaries on unchanged evidence. GitHub Models returns bounded structured JSON with evidence references; reject unsupported claims, planned-as-live claims and unknown fields. On provider failure retain a still-valid summary or use verified metadata fallback; never retain stale private evidence. Render deterministic Markdown and escaped SVG into isolated staging directory. Validate before publishing.

## Contracts
All ports accept context and return typed results/errors. RepositorySource lists public repositories; EvidenceSource collects pinned evidence; SummaryProvider summarizes evidence; SnapshotStore loads prior versioned JSON; Renderer returns path/content artifacts. CLI commands: discover, plan, generate, validate, sync. Default remote access is read-only. Snapshot schema includes stable repository ID, visibility, category, source revision, fingerprint, summary, evidence references and schema version.

README mutation is restricted to exactly one ordered PROFILE_SYNC:PROJECTS:START / END marker pair. Initial marker insertion requires P2 review. Preserve bytes outside markers, existing hero, multilingual About, technology, engineering mindset, analytics and snake. Missing/duplicate markers fail closed. Existing metrics and snake scripts/workflows remain intact unless separately approved.

## Operational model
Schedule every six hours, repository_dispatch and workflow_dispatch. Events are hints, not trusted evidence. Re-fetch authoritative data. Stable automation branch, concurrency lock, no-change no-op, no force push, no auto merge. Owner reviews exact HEAD and scope before merge. No file deletion without separate approval. Visibility loss requires urgent owner-reviewed redaction; history/cache cannot be guaranteed erased.
