# P4 automated publishing — operating contract

## Status and prerequisites

Code delivery is not live activation. PROFILE_ENGINE_PUBLISH_ENABLED is absent
or false by default. No live AI provider; P0–P3 and F01–F06 remain mandatory.
Owner must authenticate and record the following before merging/activating:

1. Exact profile repository sherzot/sherzot (ID 1483667098), public. Verify
   current baseline, candidate branch, diff, all tests and exact-HEAD CI.
2. Main: active PR rule with owner-approved solo-owner policy: zero
   mandatory independent approvals, last-push approval disabled, stale
   approvals dismissed, squash-only merge. Strict required check named
   validate from GitHub Actions app ID 15368, no deletion/non-fast-forward.
   Restrict updates to the authorized human owner (separate update-only
   rule so PR/CI rules are never bypassed). No App or workflow-token bypass
   of main review rules. The owner must personally review and authorize
   each exact HEAD before squash merging; no self-approval or automatic
   merge. This replaces enforced independent review with manual owner
   review, not an independent security review.
3. Separate rulesets protect all non-automation branches and tags against
   unauthorized create/update/delete/force. Scope patterns must cover slash
   branches as well as top-level refs; test representative and nested refs.
   Automation prefix has a separate create/update restriction bypassed only by the profile App (never legacy App); prevent deletion and non-fast-forward there too. The built-in GitHub Actions actor is not selectable in the authenticated ruleset UI. Use a distinct legacy App, bypassing create/update rules only for existing metrics/output branches, never main or automation refs. Global integrity rule has no bypass. Owner must
   verify actual actor IDs and bypass modes; effective branch-rule API alone
   cannot prove wildcard/bypass coverage. If plan or repository policy
   cannot enforce the boundary, do not activate.
4. Configure a GitHub App with only repository metadata read, contents
   write and pull requests write; install only on sherzot/sherzot. No
   administration, checks, statuses, workflow or source repo permission.
   Store the private key only in profile-engine-publisher environment under
   PROFILE_ENGINE_APP_PRIVATE_KEY; set PROFILE_ENGINE_APP_CLIENT_ID there.
   Restrict environment deployment to trusted main. Never put credentials
   in logs, repo, issue, PR, chat or artifacts. Verify exact app installation
   and token revoke behavior; use owner-controlled recovery. Provision a second private legacy App (metadata read, contents write only), installed on this one repo; use protected main-only environment profile-engine-legacy-publisher, variable PROFILE_ENGINE_LEGACY_APP_CLIENT_ID and secret PROFILE_ENGINE_LEGACY_APP_PRIVATE_KEY. Keep PROFILE_ENGINE_LEGACY_ENABLED false until the legacy App and rules are verified; enable at the controlled cutover so existing analytics remain operational. No publisher or legacy credentials to collection.
5. Keep automatic merge and automatic branch deletion disabled. Require
   squash merges and exact-HEAD review. Verify legacy jobs retain existing
   assets and can update only their own branches. Review workflow source
   at exact main after merge; keep activation false.
6. Run the existing manual read-only P4-A preflight on exact main; verify
   actual SUCCESS and digest-only output. No local/offline test substitutes
   for this live gate. Then enable repository variable
   PROFILE_ENGINE_PUBLISH_ENABLED=true only after authenticated proof.
   First manual live run must be reviewed; verify exact candidate branch,
   sole parent, three-path diff, no main mutation and automatic PR CI.
   If any gate fails, disable activation and stop; no force/reset/delete.

## Event and publication policy

Schedule: 13 minutes after every sixth UTC hour; manual dispatch;
repository_dispatch type profile-source-changed. Source repo event emitters
are not installed; the schedule covers changes without emitter setup.
Dispatcher payload does not choose repositories, paths, credentials or commands.
Each run independently rediscovers the entire public scope twice, checks
exact main before/after, and requires equal preflight hashes. Only the digest
crosses jobs. Both collectors and the manual preview must use
`enrich --publication` (including the existing prior snapshot if present).
Ordinary P3 `enrich` remains anonymous with its original fallback behavior.
The owner-approved quota correction uses only the existing per-job read-only
Actions token in both independent collection steps and manual preview.
No PAT, new secret or App scope expansion. Strict mode:

- Require PROFILE_ENGINE_READ_TOKEN in trusted workflows; pass it only to
  the strict enrichment process and unset it before other subprocesses.
  The fixed HTTPS GET transport injects the token after URL/method/header
  checks; it denies non-public/unknown names, repo content before matching
  public metadata, and evidence reads from the issuing profile repository.
  Only the public user inventory endpoint is used for discovery. No proxy,
  redirects, writes or fallback to anonymous on auth failure. The workflow
  token has repository-limited permissions and expires after the job.
  Ordinary P3 collection never consumes this variable.

- A successful discovery takes one attempt per page, with the existing
  final-discovery reserve and 55-request/13-request limits. The local
  remaining request budget determines eligible evidence collection; the
  response rate-limit header only constrains transport and can stop the run.
  If sufficient local capacity remains but external capacity does not,
  abort the entire collection; never emit a quota-dependent candidate.
- Transport failures, rate limiting, uncertain responses and immutable-object
  integrity errors stop publication before token minting. Missing default
  refs (404/409) must be observed twice with public metadata rechecked;
  an absent release tag, ineligible projects, deterministic local budget,
  bounded optional commit/tree/release responses or verified unsupported
  content retain conservative evidence fallback. The final public
  inventory/ref checks and the full digest comparison remain mandatory.
- Each job logs only the bounded canonical preflight report (baseline IDs,
  three fixed artifact paths, operations and per-artifact SHA-256 hashes)
  plus its full report digest. Failed collections report only fixed reason
  codes, distinguishing local_budget_exhausted from remote_rate_limit. No raw source payload, artifacts, tokens, or report bytes are
  transferred between jobs. Compare artifact hashes on mismatch; do not
  weaken the gate or re-use a stale preview. Actual source drift and runner
  rate-limit failures can still block the run safely.

A no-op creates neither branch nor PR. Existing exact automation
PR is reused (`existing_pr`). A single verified older publisher PR returns
`awaiting_owner_review` with its branch and PR number, without any writes.
The publisher verifies the PR's bot/repository identity, deterministic ref,
sole parent, original main ancestry, complete tree and reconstructed artifact
manifest. For an existing automation PR, GitHub may report the original
branch baseline in `base.sha` even after `main` advances, or the live tip.
Only those two exact SHAs are accepted; the original baseline must match
the sole candidate parent and be proven ancestral to current main, whose
ref/tree are rechecked. New PR creation still requires the current main
SHA exactly. This status means review is pending, not that stale evidence
is approved or that publication occurred. Malformed, duplicate, foreign or
integrity-invalid automation PRs still fail closed. The no-change, created,
existing and awaiting-review results are JSON; blocked diagnostics use a
fixed reason code, with redaction review kept distinct. The App creates a
review PR, never merges. Verify exact HEAD CI and run a fresh independent
public source collection before owner approval/merge; compare current
evidence/candidate with the proposed bytes. If drift or disappearance is
observed, do not merge; redaction is separate owner-reviewed action.
No GitHub cross-repository atomic freshness or immutable external data is
claimed; historical Git objects may persist. Manual owner intervention
required for stale or partially created refs; never reset or delete them
automatically.

## Validation and preservation

Run Go 1.27.5 stdlib-only full tests, race, vet, build, >=90% aggregate
coverage, golden/adversarial tests, existing metrics tests, legacy publisher
tests, actionlint and git diff check. Verify README and the nine original SVGs
byte/mode identical for this code delivery. Tests use synthetic transport and
do not mint credentials or write remote refs. Runtime uses bounded fixed-host
API calls without redirects, raw response logging or write retries.

Required operational evidence: authenticated ruleset and bypass review;
installation, environment and variable configuration; preview live run; first
live App-created PR and exact CI; owner fresh-source/merge decision. These
are not inferred from local tests. Disable the variable on failure; rollback
code only via reviewed PR, not destructive history changes.
