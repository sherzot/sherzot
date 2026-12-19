# Architecture decisions

Owner approved P0 architecture proposal on 2026-12-19. Decisions are accepted for design, not proof of implementation.

| ADR | Decision | Rationale / trade-off |
|---|---|---|
| 001 | Go CLI | Single executable; preserve existing Python metrics |
| 002 | Lightweight Clean Architecture | Testable ports without distributed complexity |
| 003 | GitHub Models + deterministic fallback | Integrated AI; quota/model availability must be verified |
| 004 | Public-only discovery | All public repositories; pagination and visibility recheck |
| 005 | Categorized rendering | Owner controls featured and maturity; metadata controls archive/fork |
| 006 | Evidence-based summaries | Bounded pinned evidence, schema and claim validation; no invented capability |
| 007 | Versioned JSON snapshot | Auditable cache; avoid DB; never persist private data |
| 008 | PR-only publication | Exact HEAD owner approval; no direct main writes or auto merge |
| 009 | Least privilege | Read-only generation; isolated publisher and scoped credentials |
| 010 | Idempotency and recovery | Stable ordering/fingerprints, safe fallback, fail closed on invalid data |

Alternatives rejected: Python/Node for new runtime (owner selected Go); full microservices/database (unnecessary operational cost); AI-only rendering (nondeterminism); scheduled-only sync (event latency); direct main commits (violates governance). Changes require a new owner-approved ADR. Exact Go version, model ID and credential setup remain deferred verification decisions.
