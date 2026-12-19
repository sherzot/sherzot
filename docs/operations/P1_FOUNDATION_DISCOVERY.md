# P1 — Go Foundation & Discovery

Owner-approved baseline: `3ce13b6067509b12ec3a0ec7d13fa1333dbf9289`. P1 introduces read-only Go discovery; it does not activate automation, update README/assets, implement AI, publish, or alter workflows.

## Runtime and contracts

- Go 1.27.5; standard library only; module `github.com/sherzot/sherzot`.
- Public REST API version 2026-03-10; GET only, fixed HTTPS origin and path, no redirects.
- Domain holds canonical repository metadata and category policy. Application defines a read-only source port and discovery use case. Infrastructure implements bounded, paginated REST discovery. CLI handles JSON configuration and emits canonical JSON to stdout.
- Explicit public visibility and private=false are required. Private/internal entries and transferred repositories are excluded; ambiguous visibility, conflicting identity, malformed data and incomplete pagination fail closed. No private data is persisted.
- Stable repository IDs: NEXORA 1409425295; AI Business Concierge 1149606151; profile infrastructure 1483667098; owner 102805587. Verified against repository metadata at implementation time. Renames retain ID; transfers out are excluded.
- Classification precedence: reject invalid/non-public; disabled or infrastructure ID; archived; fork; featured ID; otherwise standard. Output order: Featured, Standard, Archived, Forked, Infrastructure; within groups case-insensitive full name then numeric ID. Topics sorted and deduplicated. No execution timestamp.
- Concepts remain separately owner-managed; existing framework and Sophia text unchanged. No README or release requests in P1, including repositories lacking either.

## Run locally

```sh
export GOTOOLCHAIN=local
test "$(go env GOVERSION)" = go1.27.5
go mod verify
go list -m all
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go test -covermode=atomic -coverprofile=/tmp/profile-engine-p1.cover ./...
go tool cover -func=/tmp/profile-engine-p1.cover
go build -trimpath -o /tmp/profile-sync ./cmd/profile-sync
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p 'test_metrics.py'
/tmp/profile-sync --help
/tmp/profile-sync version
/tmp/profile-sync discover --config config/profile.json --projects config/projects.json
```

Optional `GITHUB_TOKEN` environment variable must use least-privilege read-only credentials. Do not pass tokens on the command line. CLI returns 0 on success, 2 on usage/configuration error, and 1 on runtime error; failures do not emit an inventory. Untrusted description text is metadata only, not executable instructions.

Bounds: 100 repositories/page, 100 pages, 10,000 raw entries, 8 MiB per response, 15-second request timeout, 120-second discovery timeout, at most three attempts. Only 429, rate-limited 403 and 5xx responses are retried; 401/404 and ordinary 403 are terminal. Honor valid bounded Retry-After or primary reset; abort when delay exceeds 15 seconds or remaining discovery deadline. Network errors and redirect responses fail closed. Error messages deliberately omit raw bodies, token values and URLs. Pagination must maintain exact origin, path, query parameters and consecutive page number; a repeated, skipped or foreign next link aborts before dispatch.

## F05/F06 acceptance matrix

| AC | Gate | Evidence |
|---|---|---|
| 01 | Exact Go 1.27.5 | Toolchain version |
| 02 | Zero external modules | Module list and verification |
| 03 | Empty inventory | Repository and application tests |
| 04 | Single page, complete | Repository tests |
| 05 | Multi-page 205/205 | Test205Repositories |
| 06 | Identical duplicate dedup | Application and repository tests |
| 07 | Conflicting duplicate rejected | Application and repository tests |
| 08 | Private/internal excluded | Fixture and repository tests |
| 09 | Missing/contradictory visibility rejected, no partial output | Repository tests |
| 10 | Owner mismatch excluded | Application and repository tests |
| 11 | Rename retains stable ID/category | TestDiscoveryCanonical |
| 12 | Transfer excluded | Application and repository tests |
| 13 | Category precedence | TestClassificationPrecedence |
| 14 | Foreign pagination rejected before request | Pagination failure tests |
| 15 | Pagination cycle rejected | Pagination failure tests |
| 16 | Page ceiling | Pagination failure tests |
| 17 | 401/404 never retried | TestRetryAndRedirect |
| 18 | Rate-limit retry bounded | Retry tests |
| 19 | 5xx capped at three attempts | TestRetryAndRedirect |
| 20 | Cancellation | Client/application cancellation tests |
| 21 | Oversized/malformed JSON rejected | Response/repository tests |
| 22 | Invalid configuration | Config and CLI tests |
| 23 | Shuffled input yields identical JSON | TestDiscoveryCanonical |
| 24 | Token redaction | Client and CLI error tests |
| 25 | Missing README/release irrelevant | Metadata-only fixtures; exact request path |
| 26 | Zero HTTP writes | TestHeadersAndNoWrites; fixture method checks |
| 27 | All 20 baseline files remain byte/mode identical | Git diff and tree verification |
| 28 | Exact 26 new files; no modifications/deletions | Git diff allowlist verification |
| 29 | Aggregate statement coverage >=90% | Coverage profile and total |
| 30 | Race detector and vet pass | Command exit codes |

All gates must pass before creating the review PR; P0 zero-CI exception does not carry into P1. Record actual command output, scope and exact HEAD in PR evidence; no merge or main push authorized.

## Mandatory findings carried forward

Formal review: [P0 review 6420872737](https://github.com/sherzot/sherzot/pull/9#pullrequestreview-6420872737).

- **F01 (P4 blocker):** main protection/ruleset and publisher bypass prevention must be verified.
- **F02 (P4 blocker):** P1 filters discovery visibility; still require fresh visibility checks tied to exact merge HEAD, stale candidate invalidation and urgent redaction procedure.
- **F03 (P3):** claim-level evidence, planned/implemented separation, adversarial validation and current evidence fallback.
- **F04 (P4):** isolated trusted publisher, stable branch lifecycle, no force push, stale PR/base drift handling, exact HEAD approval and CI trigger verification.
- **F05 (P1/P2):** classification/identity/missing metadata and canonical discovery tested in P1; deterministic renderer and snapshot ordering remain P2 gates.
- **F06 (P1):** measurable AC01–AC30 and mandatory local test evidence. P0 documentation-only CI exception is not permission to waive P1 checks.

No production readiness is claimed. Visibility can change after discovery; publication remains out of scope.
