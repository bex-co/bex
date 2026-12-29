#!/usr/bin/env bash
# Check, but never update, that every page in Render's docs index has a row in
# docs/render-artifacts/docs-pages.md, and that no page changed since its row
# was written (w4/m688).
#
# The changelog (render-changelog-drift.sh) sees what Render announces and the
# dashboard bundle (render-dashboard-ops.sh) what its dashboard can do. Neither
# sees Render rewriting a docs page, which is where it states its limits,
# defaults and behaviours: it moved runtime defaults on its version pages six
# times between 2026-09-09 and 11-20 without a changelog entry, and a
# brainstorm's reading of three uncited pages found two unrecorded gaps (the
# Cloudflare headers, w4/m687; the plan-fee waiver, w4/m689). So this job reads
# every page llms.txt lists and fails, naming the page and its row's pointer,
# when one is new, gone or rewritten.
#
#   render-docs-drift.sh [check]          compare every page with its row
#   render-docs-drift.sh hashes [page…]   print "<page><TAB><hash>" per page
#   render-docs-drift.sh validate         check the ledger's rows, offline
#   render-docs-drift.sh restore <dir>    download the newest main artifact into <dir>
#
# RENDER_DOCS_CACHE names a directory that keeps each page's normalized text
# under its hash; with it, a changed page's failure quotes the paragraphs that
# changed since the fetch its row recorded. A file there counts only when its
# text has the hash it is named by. In CI, `restore` fetches the newest
# non-expired `render-docs` workflow artifact from `main` (90-day retention, no
# cache-size eviction; w3/184), and the job uploads the updated directory back
# as an artifact. The page text never enters git: the ledger holds a hash per
# page. The parsing, hashing and comparison live in scripts/lib/render_docs_pages.py.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
lib="$repo_root/scripts/lib/render_docs_pages.py"
docs_url="${RENDER_DOCS_URL:-https://render.com/docs}"
ledger="${RENDER_DOCS_LEDGER:-$repo_root/docs/render-artifacts/docs-pages.md}"

mode="${1:-check}"
if [[ "$mode" == check || "$mode" == validate ]] && [[ ! -f "$ledger" ]]; then
  echo "::error title=Render docs ledger missing::$ledger does not exist" >&2
  exit 1
fi
case "$mode" in
  check)
    exec python3 -I "$lib" check "$docs_url" "$ledger" ${RENDER_DOCS_CACHE:+"$RENDER_DOCS_CACHE"}
    ;;
  validate)
    exec python3 -I "$lib" validate "$ledger"
    ;;
  hashes)
    shift
    exec python3 -I "$lib" hashes "$docs_url" "$@"
    ;;
  restore)
    if [[ $# -ne 2 || -z "$2" ]]; then
      echo "usage: $0 restore <cache dir>" >&2
      exit 2
    fi
    if [[ -z "${GITHUB_REPOSITORY:-}" ]]; then
      echo "error: GITHUB_REPOSITORY is required for restore" >&2
      exit 2
    fi
    dest="$2"
    artifact_name="${RENDER_DOCS_ARTIFACT:-render-docs}"
    branch="${RENDER_DOCS_BRANCH:-main}"
    current_run_id="${GITHUB_RUN_ID:-}"
    mkdir -p "$dest"

    if ! payload="$(gh api "repos/${GITHUB_REPOSITORY}/actions/artifacts?name=${artifact_name}&per_page=100")"; then
      echo "::warning title=Render docs artifact restore failed::could not list '${artifact_name}' artifacts for ${GITHUB_REPOSITORY}; continuing with an empty cache" >&2
      exit 1
    fi

    if ! run_id="$(printf '%s' "$payload" | python3 -I "$lib" pick-artifact "$artifact_name" "$branch" ${current_run_id:+"$current_run_id"})"; then
      echo "::warning title=Render docs artifact restore failed::could not parse '${artifact_name}' artifacts response for ${GITHUB_REPOSITORY}; continuing with an empty cache" >&2
      exit 1
    fi

    if [[ -z "$run_id" ]]; then
      echo "Render docs restore: no non-expired '${artifact_name}' artifact on ${branch}; starting with an empty cache"
      exit 0
    fi

    staging="$(mktemp -d "${TMPDIR:-/tmp}/render-docs-restore.XXXXXX")"
    trap 'rm -rf -- "$staging"' EXIT
    if ! gh run download "$run_id" --repo "$GITHUB_REPOSITORY" --name "$artifact_name" --dir "$staging"; then
      echo "::warning title=Render docs artifact restore failed::could not download '${artifact_name}' from run ${run_id}; continuing with an empty cache" >&2
      exit 1
    fi

    shopt -s nullglob
    restored_files=("$staging"/*.md)
    if [[ ${#restored_files[@]} -eq 0 ]]; then
      echo "::warning title=Render docs artifact restore failed::artifact '${artifact_name}' from run ${run_id} contained no .md files; continuing with an empty cache" >&2
      exit 1
    fi
    cp -- "${restored_files[@]}" "$dest/"
    echo "Render docs restore: restored ${#restored_files[@]} page(s) from ${branch} run ${run_id} (artifact '${artifact_name}')"
    exit 0
    ;;
  *)
    echo "usage: $0 [check | hashes [page…] | validate | restore <cache dir>]" >&2
    exit 2
    ;;
esac
