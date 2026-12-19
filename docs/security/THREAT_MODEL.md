# Threat model

## Assets and trust boundaries
Public profile integrity, approved summaries, GitHub credentials, main branch, source evidence and generated artifacts. Repository content, event payloads and model output are untrusted. Generation and publication are separate trust zones.

| Threat | Control | Verification |
|---|---|---|
| Prompt injection | Treat evidence as data; no tools or secrets in AI context | Malicious README fixtures |
| Private data leakage | Public-only discovery and recheck; fail closed on uncertain visibility | Visibility transition tests |
| Fabricated capability | Evidence references and deterministic claim checks; owner review | Unsupported claim fixtures |
| SVG/Markdown injection | Escape XML and Markdown, reject scripts, external resources and unsafe URLs | Malicious output fixtures |
| Path traversal | Fixed output allowlist, reject symlinks and escaping paths | Traversal fixtures |
| Credential abuse | Separate read/model/publisher permissions, scoped GitHub App, no secrets in logs | Permission audit |
| Supply-chain compromise | Pin Actions by immutable SHA; review dependencies | CI policy checks |
| Unauthorized main update | Platform protection, PR-only, no bypass or auto merge | Ruleset verification |
| Duplicate/stale PR | Concurrency, stable branch, baseline lease, exact HEAD review | Race tests |
| API/model outage | Bounded timeout/retry, rate-limit backoff, safe fallback | HTTP fixtures |
| Resource exhaustion | Bound pages, input bytes, requests and runtime; fail closed on incomplete discovery | Limit tests |

P0-F001: main is unprotected and rulesets empty. Detailed settings inaccessible (403). Before P4 activation require owner-approved protection configuration and verify bot cannot bypass it. A solo-owner workflow must not rely on impossible self-approval; choose enforceable review/merge policy with owner. Do not change settings in P0. GitHub Models permissions and quota unverified. Redact public data on visibility loss through urgent PR; previous history and caches may persist. No automatic file deletion.
