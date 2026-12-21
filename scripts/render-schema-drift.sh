#!/usr/bin/env bash
# Check, but never update, Render's pinned Blueprint schema, webhook-event
# fixture, REST operations and their schemas, the upstream CLI, SDK and
# Terraform provider releases bex pins, and the operations, enum values, fields
# and parameters Render's generated CLI and SDK clients know outside its OpenAPI.
# The repository bytes remain the runtime contract; temporary downloads are
# removed even when Render has changed upstream.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pinned="$repo_root/lego/backend/internal/apps/schema/render.yaml.json"
expected_sha256="cd87c5fb74d74772a590c0c540acf9d5d80f541c676d945b876bed61e92a25dc"
schema_url="${RENDER_BLUEPRINT_SCHEMA_URL:-https://render.com/schema/render.yaml.json}"
openapi_url="${RENDER_OPENAPI_URL:-https://api-docs.render.com/openapi/render-public-api-1.json}"
webhook_fixture="$repo_root/docs/render-artifacts/fixtures/render-webhook-vocabulary-2026-12-10.json"
pinned_openapi="$repo_root/lego/backend/internal/api/openapi/render-public-api-1.json"
omissions_file="$repo_root/lego/backend/internal/api/render_operation_coverage_test.go"
cli_pin_file="$repo_root/lego/cli/UPSTREAM_RENDER_CLI.md"
cli_latest_url="${RENDER_CLI_LATEST_URL:-https://api.github.com/repos/render-oss/cli/releases/latest}"
sdk_releases_url="${RENDER_SDK_RELEASES_URL:-https://api.github.com/repos/render-oss/sdk/releases?per_page=100}"
sdk_pin_file="$repo_root/scripts/render-sdk-compat.sh"
terraform_pin_file="$repo_root/scripts/terraform-provider-verify.sh"
terraform_latest_url="${RENDER_TERRAFORM_LATEST_URL:-https://api.github.com/repos/render-oss/terraform-provider-render/releases/latest}"
terraform_compare_url="${RENDER_TERRAFORM_COMPARE_URL:-https://api.github.com/repos/render-oss/terraform-provider-render/compare}"
client_ops_file="$repo_root/docs/render-artifacts/render-client-operations.md"
client_vocabulary_file="$repo_root/docs/render-artifacts/render-client-vocabulary.md"
vocabulary_reader="$repo_root/scripts/lib/render_client_vocabulary.py"
render_openapi_go="$repo_root/lego/backend/internal/api/render_openapi.go"

if [[ ! -f "$pinned" ]]; then
  echo "pinned Render Blueprint schema is missing: $pinned" >&2
  exit 1
fi
if [[ ! -f "$pinned_openapi" ]]; then
  echo "pinned Render OpenAPI is missing: $pinned_openapi" >&2
  exit 1
fi
if [[ ! -f "$webhook_fixture" ]]; then
  echo "pinned Render webhook vocabulary is missing: $webhook_fixture" >&2
  exit 1
fi

# The fixture's INTERNAL consistency is not checked here, deliberately (w1/m165
# t001). It is owned by lego/backend/internal/webhooks/vocabulary_test.go, which
# asserts strictly more, by value rather than by count:
#
#   TestRenderDashboardAndAPIVocabulariesStayDistinct  — capturedAt, the dated
#     dated Render counts, and both set differences against .apiOnly/.dashboardOnly
#   TestBexWebhookVocabularyHasOneTruthfulDispositionPerValue — .bexSupported ==
#     bex's real EventTypes, every non-OpenAPI value dispositioned, and the
#     unsupported ledger exactly covering Render's union
#
# A jq block here used to duplicate those clauses as hardcoded literals, and that
# is precisely why this job had never once passed: bex's advertised vocabulary grew
# 35 -> 42 -> 53 as w3/m82 and its siblings shipped, the fixture and the Go test
# tracked it, and the literal `(.bexSupported | length) == 35` did not. Six of its
# seven clauses still agreed; that one aborted the script before any network call,
# so the REST drift comparison below — the only thing this script uniquely does —
# never ran for five weeks. Bumping the literal to 53 would only restart the same
# clock, so the duplicate is gone instead. The Go test runs on every
# `go test ./...`, which gates deploys, making it the stronger of the two.
#
# What remains below is this script's actual job, which no Go test can do: compare
# the pinned repository bytes against what Render publishes upstream, right now.

sha256() {
  shasum -a 256 "$1" | awk '{print $1}'
}

pinned_sha256="$(sha256 "$pinned")"
if [[ "$pinned_sha256" != "$expected_sha256" ]]; then
  echo "::error title=Render Blueprint pin integrity::$pinned has sha256 $pinned_sha256, want $expected_sha256" >&2
  cat >&2 <<MSG
The reviewed pin was changed without re-review. Restore it from git, or — if the
change IS a deliberate re-pin — set the new digest in BOTH expected_sha256 (this
script) and RenderBlueprintSchemaSHA256 (lego/backend/internal/apps/blueprint_schema.go).
MSG
  exit 1
fi

# schema_surface lists a Blueprint schema's contractual names — every
# definition and every declared property path — so a drift report can say WHICH
# fields moved instead of only that two digests differ.
schema_surface() {
  jq -r '(.definitions // {} | keys[] | "definition " + .),
    (paths | select(length >= 2 and .[-2] == "properties") | map(tostring) | "property " + join("."))' "$1" | sort -u
}

temporary_schema="$(mktemp -t bex-render-schema.XXXXXX)"
temporary_openapi="$(mktemp -t bex-render-openapi.XXXXXX)"
trap 'rm -f "$temporary_schema" "$temporary_openapi"' EXIT
curl --fail --location --retry 2 --silent --show-error "$schema_url" --output "$temporary_schema"
curl --fail --location --retry 2 --silent --show-error "$openapi_url" --output "$temporary_openapi"

upstream_sha256="$(sha256 "$temporary_schema")"
failed=0
if [[ "$upstream_sha256" == "$pinned_sha256" ]]; then
  echo "Render Blueprint schema matches pinned $pinned_sha256"
else
  added="$(comm -13 <(schema_surface "$pinned") <(schema_surface "$temporary_schema"))"
  removed="$(comm -23 <(schema_surface "$pinned") <(schema_surface "$temporary_schema"))"
  echo "::error title=Render Blueprint schema drift::$schema_url no longer matches the pin $pinned (pinned=$pinned_sha256 upstream=$upstream_sha256)" >&2
  {
    echo
    echo "Added upstream (${schema_url}):"
    echo "${added:-  (none — the change is inside existing definitions; see the diff below)}" | sed 's/^/  /'
    echo "Removed upstream:"
    echo "${removed:-  (none)}" | sed 's/^/  /'
    cat <<MSG

Action: re-review, do not just re-pin. bex's Blueprint compiler is fail-closed on
unknown fields (docs/ADR049-render-yaml-parity.md), so every added field and
enum value above needs a decision — implement it (equivalent/translated) or
reject it with a named error (unsupported); ADR049 has no "ignored" state —
recorded in lego/backend/internal/apps/schema/capabilities.json. Then replace
the pin with the upstream bytes and set the new digest in expected_sha256 (this
script), RenderBlueprintSchemaSHA256 (lego/backend/internal/apps/blueprint_schema.go)
and capabilities.json's schema.sha256.
MSG
  } >&2
  diff -u "$pinned" "$temporary_schema" || true
  failed=1
fi

if ! jq -e '.paths["/events/{eventId}"].get.responses["200"].content["application/json"].schema.properties.type.enum | type == "array"' "$temporary_openapi" >/dev/null; then
  echo "::error title=Render webhook schema moved::could not locate GET /events/{eventId} response type enum in $openapi_url" >&2
  echo "Action: find where Render's OpenAPI now declares the event type enum and update this script's jq path; the fixture $webhook_fixture is not at fault." >&2
  failed=1
elif diff -u \
  <(jq -r '.renderOpenAPI[]' "$webhook_fixture") \
  <(jq -r '.paths["/events/{eventId}"].get.responses["200"].content["application/json"].schema.properties.type.enum[]' "$temporary_openapi"); then
  echo "Render webhook OpenAPI enum matches the pinned $(jq '.renderOpenAPI | length' "$webhook_fixture")-value fixture"
else
  echo "::error title=Render webhook OpenAPI drift::$openapi_url's event type enum no longer matches .renderOpenAPI in $webhook_fixture (diff above: - pinned, + upstream)" >&2
  echo "Action: capture a new dated webhook vocabulary fixture, re-disposition every added value in lego/backend/internal/webhooks/vocabulary_test.go, and re-audit the authenticated dashboard picker separately." >&2
  failed=1
fi

# REST operation surface (w2/m251): the Blueprint schema and webhook enum alone
# missed 44 new operations. A method+path list says WHICH operations moved;
# their schemas are re-reviewed at re-pin.
operation_surface() {
  jq -r '.paths | to_entries[] | .key as $path | .value | keys[]
    | select(IN("get", "post", "put", "patch", "delete")) | ascii_upcase + " " + $path' "$1" | sort -u
}
pinned_operations="$(operation_surface "$pinned_openapi")"
upstream_operations="$(operation_surface "$temporary_openapi")"
added_operations="$(comm -13 <(echo "$pinned_operations") <(echo "$upstream_operations"))"
removed_operations="$(comm -23 <(echo "$pinned_operations") <(echo "$upstream_operations"))"
if [[ -z "$added_operations" && -z "$removed_operations" ]]; then
  echo "Render REST operations match the pinned $(wc -l <<<"$pinned_operations" | tr -d ' ')-operation contract"
else
  echo "::error title=Render REST operation drift::$openapi_url's operations no longer match $pinned_openapi" >&2
  {
    echo "Added upstream:"
    echo "${added_operations:-(none)}" | sed 's/^/  /'
    echo "Removed upstream:"
    echo "${removed_operations:-(none)}" | sed 's/^/  /'
    cat <<MSG

Action: run a drift round (recorded newest first in
docs/ADR018/surface-pins-and-corrections.md): re-pin the OpenAPI with
renderOpenAPISHA256 (lego/backend/internal/api/render_openapi.go), then mount,
refuse by name or document every added operation in renderOperationOmissions
with an owner.
MSG
  } >&2
  failed=1
fi

# In-operation drift (w3/m303): an unchanged method+path can still change its
# parameters, bodies or responses, and the operation list above cannot see it.
# Every operation bex serves (each pinned operation except
# renderOperationOmissions, whose drift bex does not answer) is compared with
# its upstream copy together with every component it reaches through $ref,
# transitively, so a changed shared schema shows on the operations that use it.
omitted_operations() {
  awk '/^var renderOperationOmissions = map\[string\]string\{/ { inside = 1; next }
    inside && /^\}/ { inside = 0 }
    inside && match($0, /^[[:space:]]*"[^"]+"/) { name = substr($0, RSTART, RLENGTH); gsub(/[[:space:]"]/, "", name); print name }' \
    "$omissions_file"
}
operation_bodies() { # operationId<TAB>METHOD path<TAB>operation JSON<TAB>reached components, for served operations
  jq -r --arg omitted "$omitted" '
    def segments: split("/") | map(gsub("~1"; "/") | gsub("~0"; "~"));
    def refs: [.. | objects | .["$ref"]? | strings | select(startswith("#/"))] | unique;
    # A numeric segment indexes an array but names an object key such as a
    # response status ("#/paths/~1sandboxes/post/responses/201/…"), so it
    # becomes a number only where it meets an array (w41/m1).
    def target($doc; $ref): try (reduce ($ref[2:] | segments)[] as $s ($doc; if type == "array" then .[$s | tonumber] else .[$s] end)) catch null;
    def reached($doc): {seen: [], todo: refs}
      | until(.todo == []; (.seen + .todo | unique) as $seen
        | {seen: $seen, todo: (([.todo[] as $ref | target($doc; $ref) | refs[]] | unique) - $seen)})
      | .seen;
    ($omitted | split("\n")) as $omit
    | . as $doc | .paths | to_entries[] | .key as $path | .value | to_entries[]
    | select(.key | IN("get", "post", "put", "patch", "delete"))
    | select(.value.operationId as $id | $omit | index($id) | not)
    | "\(.value.operationId)\t\(.key | ascii_upcase) \($path)\t\(.value | tojson)\t\([.value | reached($doc)[] as $ref | {($ref): target($doc; $ref)}] | tojson)"' "$1" | sort
}
omitted="$(omitted_operations)"
if [[ -z "$omitted" ]]; then
  echo "::error title=Render operation omissions unreadable::found no renderOperationOmissions entries in $omissions_file" >&2
  echo "Action: the map moved or changed shape; update omitted_operations in this script." >&2
  failed=1
else
  pinned_bodies="$(operation_bodies "$pinned_openapi")"
  upstream_bodies="$(operation_bodies "$temporary_openapi")"
  changed_operations="$(comm -12 \
    <(comm -23 <(echo "$pinned_bodies") <(echo "$upstream_bodies") | cut -f2 | sort -u) \
    <(comm -13 <(echo "$pinned_bodies") <(echo "$upstream_bodies") | cut -f2 | sort -u))"
  if [[ -z "$changed_operations" ]]; then
    echo "Render REST operation schemas match the pinned contract for the $(wc -l <<<"$pinned_bodies" | tr -d ' ') operations bex serves"
  else
    echo "::error title=Render REST operation schema drift::operations bex serves changed inside their schemas upstream at $openapi_url" >&2
    {
      echo "Changed upstream:"
      echo "$changed_operations" | sed 's/^/  /'
      cat <<MSG

Action: run a drift round (docs/ADR018/surface-pins-and-corrections.md): diff
each operation above against the pin, decide how bex answers every changed
parameter, body or response field, then re-pin the OpenAPI with renderOpenAPISHA256
(lego/backend/internal/api/render_openapi.go).
MSG
    } >&2
    failed=1
  fi
fi

# Render's releases bex pins (w3/m303, w22/m904). bex's launcher imports the
# CLI at a reviewed release, render-sdk-compat.sh installs one Python and one
# TypeScript SDK release, and terraform-provider-verify.sh builds the provider
# at one commit. Each fails here once Render releases past it: a newer CLI went
# unreported for days before this check, and SDK v1.14.0/v1.15.0 and provider
# v1.9.2 for a week, because it read only the CLI.
github_auth=()
if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  github_auth=(-H "Authorization: Bearer $GITHUB_TOKEN")
fi
github_json() { # github_json <url>: the token only lifts the anonymous rate limit
  # ${a[@]+...}: an empty array under set -u is an unbound variable on bash 3.2.
  curl --fail --location --retry 2 --silent --show-error ${github_auth[@]+"${github_auth[@]}"} "$1"
}
newer() { # newer <a> <b>: version a sorts after version b
  [[ "$1" != "$2" && "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -1)" == "$1" ]]
}

pinned_cli="$(sed -nE 's/^- \*\*Render release:\*\* `(v[0-9][0-9.]*)`.*/\1/p' "$cli_pin_file" | head -1)"
latest_cli="$(github_json "$cli_latest_url" | jq -r '.tag_name // empty')" || latest_cli=""
if [[ -z "$pinned_cli" || -z "$latest_cli" ]]; then
  echo "::error title=Render CLI release unreadable::pinned='$pinned_cli' (from $cli_pin_file) latest='$latest_cli' (from $cli_latest_url)" >&2
  failed=1
elif newer "$latest_cli" "$pinned_cli"; then
  echo "::error title=Render CLI release drift::render-oss/cli $latest_cli is newer than bex's pin $pinned_cli ($cli_pin_file)" >&2
  echo "Action: bump the pin per \"Updating the pin\" in $cli_pin_file and walk docs/cli-compatibility-checklist.md with the new binary." >&2
  failed=1
else
  echo "Render CLI pin $pinned_cli is the latest upstream release"
fi

# render-oss/sdk tags each language's releases on their own (python/v1.14.0
# and typescript/v1.15.0 came out together), and the harness pins each.
sdk_releases="$(github_json "$sdk_releases_url" | jq -c '[.[] | select((.draft or .prerelease) | not)]')" || sdk_releases="[]"
for language in python typescript; do
  pinned_sdk="$(sed -nE "s/^${language}_sdk_version=([0-9][0-9.]*)\$/\\1/p" "$sdk_pin_file" | head -1)"
  latest_sdk="$(jq -r --arg prefix "$language/v" '.[].tag_name | select(startswith($prefix)) | ltrimstr($prefix)' <<<"$sdk_releases" | sort -V | tail -1)"
  if [[ -z "$pinned_sdk" || -z "$latest_sdk" ]]; then
    echo "::error title=Render SDK release unreadable::pinned $language SDK='$pinned_sdk' (from $sdk_pin_file) latest='$latest_sdk' (from $sdk_releases_url)" >&2
    failed=1
  elif newer "$latest_sdk" "$pinned_sdk"; then
    echo "::error title=Render SDK pin trails::render-oss/sdk $language/v$latest_sdk is newer than bex's pin ${language}_sdk_version=$pinned_sdk ($sdk_pin_file)" >&2
    echo "Action: move the pin, run $sdk_pin_file against production and grade it in docs/cli-compatibility-checklist.md § Render SDK (sandboxes), re-reading lego/backend/internal/sandbox/testdata/sdk-v*-contract.json when the release changes a sandbox call." >&2
    failed=1
  else
    echo "Render $language SDK pin $pinned_sdk is the latest upstream release"
  fi
done

# The provider pin is a commit, not a tag. GitHub's compare of
# <release>...<pin> answers ahead or identical exactly when the pin contains
# the release.
pinned_provider="$(sed -nE 's/^provider_commit=([0-9a-f]{40}).*/\1/p' "$terraform_pin_file" | head -1)"
latest_provider="$(github_json "$terraform_latest_url" | jq -r '.tag_name // empty')" || latest_provider=""
provider_status=""
if [[ -n "$pinned_provider" && -n "$latest_provider" ]]; then
  provider_status="$(github_json "$terraform_compare_url/$latest_provider...$pinned_provider" | jq -r '.status // empty')" || provider_status=""
fi
case "$provider_status" in
  ahead | identical)
    echo "Render Terraform provider pin ${pinned_provider:0:12} contains the latest release $latest_provider"
    ;;
  behind | diverged)
    echo "::error title=Render Terraform provider pin trails::render-oss/terraform-provider-render $latest_provider is not in bex's pin provider_commit=$pinned_provider ($terraform_pin_file; compare: $provider_status)" >&2
    echo "Action: move provider_commit to a commit that contains $latest_provider, run $terraform_pin_file and grade the run in docs/terraform-compatibility-checklist.md." >&2
    failed=1
    ;;
  *)
    echo "::error title=Render Terraform provider release unreadable::pinned='$pinned_provider' (from $terraform_pin_file) latest='$latest_provider' (from $terraform_latest_url) compare='$provider_status' (from $terraform_compare_url)" >&2
    failed=1
    ;;
esac

# Render's generated clients (w22/027). Render's CLI and SDK are generated from
# a spec that runs ahead of the public one: SDK v1.10.0 sent Render Hosted Git
# (/hosted-repos) while neither the public OpenAPI nor Render's docs had it, so
# the operation drift above never saw it. Every operation the pinned CLI's
# client or the latest SDK release's client sends that the pinned OpenAPI lacks
# needs a row in $client_ops_file, and renderCLIOperationsOutsideSpec (the
# CLI operations bex serves outside the spec) is checked against the pinned
# CLI's client instead of by hand.
client_operations() { # METHOD path, with Render's parameter names, from an oapi-codegen client_gen.go
  awk '/^func / { split("", names); path = "" }
    match($0, /pathParam[0-9]+, err = runtime\.StyleParamWithOptions\("simple", (true|false), "[^"]+"/) {
      s = substr($0, RSTART, RLENGTH); n = s; sub(/^pathParam/, "", n); sub(/,.*/, "", n)
      name = s; sub(/^.*, "/, "", name); sub(/"$/, "", name); names[n] = name
    }
    match($0, /operationPath := fmt\.Sprintf\("[^"]*"/) {
      rest = substr($0, RSTART, RLENGTH); sub(/^operationPath := fmt\.Sprintf\("/, "", rest); sub(/"$/, "", rest)
      path = ""; i = 0
      while (match(rest, /%s/)) { path = path substr(rest, 1, RSTART - 1) "{" names[i] "}"; rest = substr(rest, RSTART + RLENGTH); i++ }
      path = path rest
    }
    match($0, /http\.NewRequest\(http\.Method[A-Za-z]+/) && path != "" {
      method = substr($0, RSTART, RLENGTH); sub(/^http\.NewRequest\(http\.Method/, "", method); print toupper(method) " " path
    }' "$1" | sort -u
}
by_position() { # an operation's path parameters compared by position, not by name
  sed -E 's/\{[^}]*\}/{}/g'
}
ledger_rows() { # ledger_rows <ledger> <first words>: cell<TAB>disposition<TAB>pointer for each table row keyed by a `<first word> ...` code span
  awk -F'|' -v pattern='^ *`('"$2"') [^`]+` *$' '/^\|/ && $2 ~ pattern {
      cell = $2; disposition = $3; pointer = $4
      gsub(/^[[:space:]]*`|`[[:space:]]*$/, "", cell); gsub(/^[[:space:]]+|[[:space:]]+$/, "", disposition); gsub(/^[[:space:]]+|[[:space:]]+$/, "", pointer)
      print cell "\t" disposition "\t" pointer
    }' "$1"
}
outside_spec_routes() { # renderCLIOperationsOutsideSpec's keys, as Render's paths (no /v1)
  awk '/^var renderCLIOperationsOutsideSpec = map\[string\]bool\{/ { inside = 1; next }
    inside && /^\}/ { inside = 0 }
    inside && match($0, /^[[:space:]]*"[^"]+"/) { name = substr($0, RSTART, RLENGTH); gsub(/^[[:space:]]*"|"$/, "", name); sub(/ \/v1\//, " /", name); print name }' \
    "$render_openapi_go"
}

pinned_cli_commit="$(sed -nE 's/^- \*\*Upstream commit:\*\* `([0-9a-f]{40})`.*/\1/p' "$cli_pin_file" | head -1)"
# The SDK client is read at the release with the newest commit, whichever
# language it is.
sdk_latest="$(jq -r 'max_by(.created_at) | .tag_name // empty' <<<"$sdk_releases")"
cli_source_url="${RENDER_CLI_SOURCE_URL:-https://codeload.github.com/render-oss/cli/tar.gz/$pinned_cli_commit}"
sdk_source_url="${RENDER_SDK_SOURCE_URL:-https://codeload.github.com/render-oss/sdk/tar.gz/refs/tags/$sdk_latest}"
temporary_clients="$(mktemp -d -t bex-render-clients.XXXXXX)"
trap 'rm -f "$temporary_schema" "$temporary_openapi"; rm -rf "$temporary_clients"' EXIT

clients_read=1
spec_by_position="$(by_position <<<"$pinned_operations" | sort -u)"
: >"$temporary_clients/operations"
: >"$temporary_clients/vocabulary"
printf '%s\n' "$omitted" >"$temporary_clients/omitted"
read_client() { # read_client <cli|sdk> <label> <source tarball URL> <client package directory in it>
  local name="$1" label="$2" url="$3" client="$temporary_clients/$1/$4" operations shared
  mkdir -p "$temporary_clients/$name"
  if ! curl --fail --location --retry 2 --silent --show-error "$url" --output "$temporary_clients/$name.tar.gz" ||
    ! tar -xzf "$temporary_clients/$name.tar.gz" -C "$temporary_clients/$name" --strip-components=1 ||
    [[ ! -f "$client/client_gen.go" ]]; then
    echo "::error title=Render client unreadable::could not read $label's generated client $4/client_gen.go from $url" >&2
    clients_read=0
    return
  fi
  operations="$(client_operations "$client/client_gen.go")"
  # A client generated from Render's spec sends nearly every public operation;
  # one sharing under half of them is a generator change this parser misreads.
  shared="$(comm -12 <(by_position <<<"$operations" | sort -u) <(echo "$spec_by_position") | grep -c . || true)"
  if ((shared * 2 < $(grep -c . <<<"$spec_by_position"))); then
    echo "::error title=Render client unreadable::$label's client at $url yields $(grep -c . <<<"$operations") operations, $shared of them in the pinned OpenAPI" >&2
    echo "Action: the oapi-codegen output changed shape; update client_operations in this script." >&2
    clients_read=0
    return
  fi
  awk -v label="$label" '{ print $0 "\t" label }' <<<"$operations" >>"$temporary_clients/operations"
  if [[ "$name" == cli ]]; then
    echo "$operations" >"$temporary_clients/cli-operations"
  fi
  if ! python3 -I "$vocabulary_reader" "$pinned_openapi" "$temporary_clients/omitted" "$client" >"$temporary_clients/$name.vocabulary"; then
    echo "::error title=Render client unreadable::could not read the enum values, fields and parameters of $label's client from $url" >&2
    clients_read=0
    return
  fi
  awk -v label="$label" '{ print $0 "\t" label }' "$temporary_clients/$name.vocabulary" >>"$temporary_clients/vocabulary"
}
if [[ -z "$pinned_cli_commit" || -z "$sdk_latest" ]]; then
  echo "::error title=Render client unreadable::pinned CLI commit='$pinned_cli_commit' (from $cli_pin_file) latest SDK release='$sdk_latest' (from $sdk_releases_url)" >&2
  clients_read=0
else
  read_client cli "render-oss/cli $pinned_cli" "$cli_source_url" pkg/client
  read_client sdk "render-oss/sdk $sdk_latest" "$sdk_source_url" go/pkg/render/internal/client
fi

if ((clients_read == 0)); then
  failed=1
elif [[ ! -f "$client_ops_file" ]]; then
  echo "::error title=Render client operations ledger missing::$client_ops_file" >&2
  failed=1
else
  # Each operation a client sends outside the pinned OpenAPI, with the clients
  # that send it: METHOD path<TAB>by-position key<TAB>clients.
  client_only="$(awk -F'\t' 'NR == FNR { spec[$0] = 1; next }
    { key = $1; gsub(/\{[^}]*\}/, "{}", key) }
    key in spec { next }
    !(key in clients) { operation[key] = $1; clients[key] = $2; next }
    { clients[key] = clients[key] ", " $2 }
    END { for (key in clients) print operation[key] "\t" key "\t" clients[key] }' \
    <(echo "$spec_by_position") "$temporary_clients/operations" | sort)"
  rows="$(ledger_rows "$client_ops_file" 'GET|POST|PUT|PATCH|DELETE' | awk -F'\t' '{ key = $1; gsub(/\{[^}]*\}/, "{}", key); print key "\t" $0 }')"
  served_row_keys="$(awk -F'\t' '$3 == "served" { print $1 }' <<<"$rows")"
  served_routes="$(outside_spec_routes | by_position | sort -u)"
  client_failed=0
  if [[ -z "$served_routes" ]]; then
    echo "::error title=renderCLIOperationsOutsideSpec unreadable::found no entries in $render_openapi_go" >&2
    echo "Action: the map moved or changed shape; update outside_spec_routes in this script." >&2
    client_failed=1
  fi
  listing=""
  while IFS=$'\t' read -r operation key clients; do
    [[ -n "$operation" ]] || continue
    row="$(awk -F'\t' -v key="$key" '$1 == key { print; exit }' <<<"$rows")"
    if [[ -z "$row" ]]; then
      echo "::error title=Render client-only operation::$operation is sent by $clients's client but is neither in the pinned OpenAPI nor in $client_ops_file" >&2
      client_failed=1
      continue
    fi
    disposition="$(cut -f3 <<<"$row")"
    listing+="$(printf '  %-9s %s  (%s)' "$disposition" "$operation" "$clients")"$'\n'
  done <<<"$client_only"
  client_keys="$(cut -f2 <<<"$client_only" | sort -u)"
  while IFS=$'\t' read -r key operation disposition pointer; do
    [[ -n "$operation" ]] || continue
    if [[ ! "$disposition" =~ ^(served|omitted|non-goal)$ || -z "$pointer" ]]; then
      echo "::error title=Render client operation row malformed::$operation in $client_ops_file has disposition '$disposition' and pointer '$pointer'; want served, omitted or non-goal, and a pointer" >&2
      client_failed=1
    fi
    if grep -qxF -- "$key" <<<"$spec_by_position"; then
      echo "::error title=Render client operation published::$operation is in the pinned OpenAPI now; remove its row from $client_ops_file" >&2
      client_failed=1
    elif ! grep -qxF -- "$key" <<<"$client_keys"; then
      echo "::error title=Render client operation gone::$operation is no longer sent by the pinned CLI's client or the latest SDK's; remove its row from $client_ops_file" >&2
      client_failed=1
    fi
    if [[ "$disposition" == served ]] && ! grep -qxF -- "$key" <<<"$served_routes"; then
      echo "::error title=Render client operation not served::$operation is served in $client_ops_file but not in renderCLIOperationsOutsideSpec ($render_openapi_go)" >&2
      client_failed=1
    fi
  done <<<"$rows"
  # w32/100 checked renderCLIOperationsOutsideSpec against the pinned CLI's
  # client by hand; a pin bump that drops one of its operations fails here.
  cli_keys="$(by_position <"$temporary_clients/cli-operations" | sort -u)"
  while IFS= read -r route; do
    [[ -n "$route" ]] || continue
    key="$(by_position <<<"$route")"
    if ! grep -qxF -- "$key" <<<"$cli_keys"; then
      echo "::error title=Render CLI operation gone::$route in renderCLIOperationsOutsideSpec ($render_openapi_go) is no longer sent by render-oss/cli $pinned_cli's client" >&2
      client_failed=1
    elif ! grep -qxF -- "$key" <<<"$served_row_keys"; then
      echo "::error title=Render client operation not served::$route is in renderCLIOperationsOutsideSpec but its row in $client_ops_file is not served" >&2
      client_failed=1
    fi
  done < <(outside_spec_routes)
  if ((client_failed == 0)); then
    echo "Render client-only operations (sent by render-oss/cli $pinned_cli's or render-oss/sdk $sdk_latest's client, not in the pinned OpenAPI) match $client_ops_file:"
    printf '%s' "$listing"
  else
    cat >&2 <<MSG

Action: give each operation above a row in $client_ops_file. Served means
bex-api serves it and it is in renderCLIOperationsOutsideSpec ($render_openapi_go);
omitted points at the ADR018 row that says why; non-goal cites the DO_NOT_DO.md
line. An operation Render has not announced is omitted with an ADR018 row of its
own, and becomes a parity decision when Render publishes it.
MSG
    failed=1
  fi
fi

# The vocabulary inside those operations (w22/m904). The operation check
# compares operations only, so SDK v1.14.0's `session` execution operation and
# its four sandbox credential audit events, inside operations bex serves, went
# unnoticed for a week. render_client_vocabulary.py reads each client's types
# and lists, for every operation bex serves, each enum value, field and query
# or header parameter the client knows and whether the pinned OpenAPI has it.
# Each one the pinned OpenAPI lacks needs a row in $client_vocabulary_file.
if ((clients_read == 1)); then
  if [[ ! -f "$client_vocabulary_file" ]]; then
    echo "::error title=Render client vocabulary ledger missing::$client_vocabulary_file" >&2
    failed=1
  else
    # kind Type value<TAB>new or pinned<TAB>operation<TAB>clients that know it
    # outside the pinned OpenAPI. A value one client knows outside it is new.
    vocabulary="$(awk -F'\t' '$1 == "new" && !($2 in clients) { operation[$2] = $3; clients[$2] = $4; next }
      $1 == "new" { clients[$2] = clients[$2] ", " $4; next }
      { pinned[$2] = $3 }
      END {
        for (value in clients) print value "\tnew\t" operation[value] "\t" clients[value]
        for (value in pinned) if (!(value in clients)) print value "\tpinned\t" pinned[value] "\t"
      }' "$temporary_clients/vocabulary" | sort)"
    vocabulary_rows="$(ledger_rows "$client_vocabulary_file" 'enum|field|parameter')"
    vocabulary_failed=0
    vocabulary_listing=""
    while IFS=$'\t' read -r value state operation clients; do
      [[ "$state" == new ]] || continue
      row="$(awk -F'\t' -v value="$value" '$1 == value { print; exit }' <<<"$vocabulary_rows")"
      if [[ -z "$row" ]]; then
        echo "::error title=Render client vocabulary::$clients's client knows \`$value\` on $operation, but neither the pinned OpenAPI nor $client_vocabulary_file has it" >&2
        vocabulary_failed=1
        continue
      fi
      vocabulary_listing+="$(printf '  %-9s %s on %s  (%s)' "$(cut -f2 <<<"$row")" "$value" "$operation" "$clients")"$'\n'
    done <<<"$vocabulary"
    while IFS=$'\t' read -r value disposition pointer; do
      [[ -n "$value" ]] || continue
      if [[ ! "$disposition" =~ ^(served|omitted|non-goal)$ || -z "$pointer" ]]; then
        echo "::error title=Render client vocabulary row malformed::\`$value\` in $client_vocabulary_file has disposition '$disposition' and pointer '$pointer'; want served, omitted or non-goal, and a pointer" >&2
        vocabulary_failed=1
      fi
      case "$(awk -F'\t' -v value="$value" '$1 == value { print $2; exit }' <<<"$vocabulary")" in
        pinned)
          echo "::error title=Render client vocabulary published::\`$value\` is in the pinned OpenAPI now; remove its row from $client_vocabulary_file" >&2
          vocabulary_failed=1
          ;;
        "")
          echo "::error title=Render client vocabulary gone::\`$value\` is no longer known to the pinned CLI's client or the latest SDK's on an operation bex serves; remove its row from $client_vocabulary_file" >&2
          vocabulary_failed=1
          ;;
      esac
    done <<<"$vocabulary_rows"
    if ((vocabulary_failed == 0)); then
      echo "Render client vocabulary (what render-oss/cli $pinned_cli's or render-oss/sdk $sdk_latest's client knows on the operations bex serves, outside the pinned OpenAPI) matches $client_vocabulary_file:"
      printf '%s' "$vocabulary_listing"
    else
      cat >&2 <<MSG

Action: give each value above a row in $client_vocabulary_file. Served points at
the code that answers it; omitted at the board item or ADR018 row that owns it;
non-goal at the DO_NOT_DO.md line. A row whose value the pinned OpenAPI now has,
or that no client knows any more, is removed.
MSG
      failed=1
    fi
  fi
fi

exit "$failed"
