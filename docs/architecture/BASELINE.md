# P0 baseline

Verified 2026-12-19 via GitHub read-only API.
- Repository: sherzot/sherzot
- Main commit: a82c2e770481cdbb66f1b321488b16c17fd6d91b
- Tree: ab6bb51e763a48c82a81a46e251d799d31910a05
- Recursive tree not truncated; 14 existing files.
- Open PRs at audit: zero.
- Main protected=false; protection.enabled=false; rulesets empty.
- Detailed protection endpoint returned HTTP 403; workflow collection endpoint unavailable. Do not infer detailed settings.
- README blob: 4db565581c9ee3b636f7b19164c4990449dd2185 (prior audit).

## Existing files
- .github/workflows/metrics.yml
- .github/workflows/snake.yml
- README.md
- assets/activity-header.svg
- assets/concierge-card.svg
- assets/contribution-header.svg
- assets/engineering-mindset.svg
- assets/framework-card.svg
- assets/more-projects.svg
- assets/nexora-card.svg
- assets/profile-hero.svg
- assets/tech-stack.svg
- scripts/generate_metrics.py
- scripts/test_metrics.py

Metrics publishes to metrics branch; snake publishes to output branch. Preserve both. Prior public discovery returned 13 repositories including profile infrastructure; this is not a permanent inventory. No Go module existed. P0 adds exactly six approved docs, modifies/deletes no existing file. Recheck main before commit and PR. Branch protection is a production activation blocker, not authorization to change settings.
