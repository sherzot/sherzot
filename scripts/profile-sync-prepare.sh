#!/usr/bin/env bash
# Trusted main only; no publisher credentials in this process.
set -euo pipefail
umask 077
test "${EVENT_REPO:?}" = sherzot/sherzot
test "${EVENT_REF:?}" = refs/heads/main
case "${EVENT_NAME:?}" in schedule|workflow_dispatch|repository_dispatch) ;; *) exit 1;; esac
[[ "${EXPECTED_SHA:?}" =~ ^[0-9a-f]{40}$ ]]
test "$EXPECTED_SHA" != 0000000000000000000000000000000000000000
repo="$(pwd -P)"
tree="$(git rev-parse 'HEAD^{tree}')"
check() {
  test "$(git rev-parse HEAD)" = "$EXPECTED_SHA"
  test "$(git rev-parse 'HEAD^{tree}')" = "$tree"
  test -z "$(git status --porcelain=v1 --untracked-files=all --ignored=matching)"
  git diff --check
  git diff --cached --check
  local line expected
  line="$(git -C "$RUNNER_TEMP" -c credential.helper= ls-remote --exit-code https://github.com/sherzot/sherzot.git refs/heads/main)"
  printf -v expected '%s\trefs/heads/main' "$EXPECTED_SHA"
  test "$line" = "$expected"
}
read_token="${PROFILE_ENGINE_READ_TOKEN:?read-only Actions token required}"
export -n read_token
unset PROFILE_ENGINE_READ_TOKEN GITHUB_TOKEN GH_TOKEN PROFILE_ENGINE_APP_TOKEN
export GIT_TERMINAL_PROMPT=0 GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ASKPASS=/bin/false
check
test "$(go env GOVERSION)" = go1.27.5
test "$(go env GOOS)" = linux
test "$(go env GOARCH)" = amd64
printf '%s  go.mod\n' bc5c2f2a0c90fb117e33bcd9fb2d221f7fcf4f80797c519db313d1bfb2803423 | sha256sum --check --status
test "$(go list -m all)" = github.com/sherzot/sherzot
python3 - <<'PY'
import subprocess
for path in filter(None, subprocess.check_output(["git", "ls-files", "-z"]).split(b"\0")):
    if path == b"go.mod":
        continue
    parts = path.split(b"/")
    if parts[-1] in (b"go.mod", b"go.sum", b"go.work", b"go.work.sum") or b"vendor" in parts:
        raise SystemExit("Unexpected tracked dependency path")
PY
work="$(mktemp -d "$RUNNER_TEMP/profile-engine-publish.XXXXXXXX")"
test "$(stat -c %a "$work")" = 700
test "$(realpath "$work")" = "$work"
case "$work/" in "$repo/"*) exit 1;; esac
go build -o "$work/profile-sync" ./cmd/profile-sync
prior=()
if test -e data/profile-sync/snapshot.json; then
  prior=(--prior data/profile-sync/snapshot.json)
fi
PROFILE_ENGINE_READ_TOKEN="$read_token" "$work/profile-sync" enrich --publication "${prior[@]}" > "$work/enrichment.json"
unset read_token
"$work/profile-sync" generate-evidence --enrichment "$work/enrichment.json" --readme "$repo/README.md" --out "$work/stage" > "$work/generate.manifest"
"$work/profile-sync" preflight --repo "$repo" --base "$EXPECTED_SHA" --tree "$tree" --enrichment "$work/enrichment.json" --stage "$work/stage" > "$work/report.json"
test "$(wc -c < "$work/report.json")" -le 4096
check
digest="$(sha256sum "$work/report.json" | cut -d ' ' -f 1)"
[[ "$digest" =~ ^[0-9a-f]{64}$ ]]
printf 'work=%s\ntree=%s\ndigest=%s\n' "$work" "$tree" "$digest" >> "${GITHUB_OUTPUT:?}"
printf 'Verified preflight report SHA256: %s\n' "$digest"
# Canonical preflight contains only fixed paths, operations and digests, no
# source payload or artifact bytes. Log it locally; only digest crosses jobs.
cat "$work/report.json"
