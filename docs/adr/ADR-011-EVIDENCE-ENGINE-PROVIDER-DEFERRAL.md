# ADR-011 — Pinned evidence engine and provider deferral

Status: accepted by owner for P3, 2026-12-19. Supersedes only the provider
selection in historical ADR-003. GitHub Models retired on 2026-07-30;
the inference API is not a viable dependency. The owner approved P3 evidence
collection and deterministic fallback, with live AI deferred to a separate
approved batch.

## Decision

Keep Go 1.27.5 and standard-library-only. Preserve P2 snapshot v1 and its
renderer. Add a separate schema v2 for pinned evidence and offline preview.
Use an anonymous fixed-origin GitHub REST adapter, typed provenance, bounded
claim IDs and a deterministic selection policy. No model endpoint, prompt,
secret, billing, tool execution, or publish capability. A future selection
port is exercised only with synthetic fixtures; runtime calls no provider.
Offline integrity hashes do not prove source truth or freshness.

## Alternatives and consequences

- Replacing GitHub Models immediately would require a new provider decision,
  data-processing and cost approval, and new adversarial/live-model gates.
- README-only assertions would confuse documented/planned work with runtime
  implementation. Structural manifests and matching tags only support
  artifact-presence/release-at-revision claims, never deployment.
- Fresh anonymous discovery with a 55-request ceiling protects privacy and
  limits work, but some projects will remain metadata-only. Failure to
  verify final inventory aborts the candidate rather than reusing stale data.

F03's live-model selection, injection containment, structured output and
failure handling remain gates for the future provider batch. F01/F02/F04
remain mandatory publication blockers for P4. F05/F06 and P0–P2 invariants
remain applicable. No workflow, settings, credential or permission change.
