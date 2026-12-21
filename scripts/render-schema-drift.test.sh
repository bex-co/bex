#!/usr/bin/env bash
# Unit tests for render-schema-drift.sh's failure modes (w1/m165 t004/t007).
# Network-free: Render's two published documents are served from file:// URLs,
# so what is under test is the script's own logic — integrity checking, the
# comparison, and whether each failure names its fault, its file and the action.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/render-schema-drift.sh"
pinned="$repo_root/lego/backend/internal/apps/schema/render.yaml.json"
fixture="$repo_root/docs/render-artifacts/fixtures/render-webhook-vocabulary-2026-12-10.json"
pinned_openapi="$repo_root/lego/backend/internal/api/openapi/render-public-api-1.json"
omissions="$repo_root/lego/backend/internal/api/render_operation_coverage_test.go"
cli_pin="$repo_root/lego/cli/UPSTREAM_RENDER_CLI.md"
client_ops="$repo_root/docs/render-artifacts/render-client-operations.md"
client_vocabulary="$repo_root/docs/render-artifacts/render-client-vocabulary.md"
vocabulary_reader="$repo_root/scripts/lib/render_client_vocabulary.py"
render_openapi_go="$repo_root/lego/backend/internal/api/render_openapi.go"
sdk_pin="$repo_root/scripts/render-sdk-compat.sh"
terraform_pin="$repo_root/scripts/terraform-provider-verify.sh"

failures=0
check() {
  local name="$1" expected_exit="$2" expected_text="$3" actual_exit=0 output
  shift 3
  output="$("$@" 2>&1)" || actual_exit=$?
  if [[ "$actual_exit" != "$expected_exit" ]]; then
    echo "FAIL: $name — exit $actual_exit, want $expected_exit" >&2
    echo "$output" | head -5 >&2
    failures=$((failures + 1))
    return
  fi
  if [[ -n "$expected_text" ]] && ! grep -qF -- "$expected_text" <<<"$output"; then
    echo "FAIL: $name — output missing '$expected_text'" >&2
    echo "$output" | head -5 >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok: $name"
}

sandbox="$(mktemp -d -t bex-schema-drift-test.XXXXXX)"
trap 'rm -rf "$sandbox"' EXIT

# The "upstream" OpenAPI: Render's pinned spec with the event type enum set to
# exactly the fixture's values, so only a deliberate mutation below differs.
jq --slurpfile fx "$fixture" \
  '.paths["/events/{eventId}"].get.responses["200"].content["application/json"].schema.properties.type.enum = $fx[0].renderOpenAPI' \
  "$pinned_openapi" >"$sandbox/openapi.json"

# The "upstream" CLI release: one older than any pin, unless a case says otherwise.
jq -n '{tag_name: "v0.0.1"}' >"$sandbox/cli-latest.json"
jq -n '{tag_name: "v99.0.0"}' >"$sandbox/cli-newer.json"

# Render's generated clients (w22/027): oapi-codegen's client_gen.go reduced
# to the lines the script reads, one request function per operation.
fake_client() { # METHOD path lines on stdin
  awk '{ n++; path = $2; args = ""; i = 0
    printf "// NewOp%dRequest constructs an http.Request for the Op%d method\nfunc NewOp%dRequest(server string) (*http.Request, error) {\n\tvar err error\n", n, n, n
    while (match(path, /\{[^}]+\}/)) {
      name = substr(path, RSTART + 1, RLENGTH - 2)
      printf "\n\tvar pathParam%d string\n\n\tpathParam%d, err = runtime.StyleParamWithOptions(\"simple\", false, \"%s\", %s, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationPath, Type: \"string\", Format: \"\"})\n", i, i, name, name
      path = substr(path, 1, RSTART - 1) "%s" substr(path, RSTART + RLENGTH); args = args ", pathParam" i; i++
    }
    printf "\n\toperationPath := fmt.Sprintf(\"%s\"%s)\n", path, args
    printf "\treq, err := http.NewRequest(http.Method%s, queryURL.String(), nil)\n\treturn req, nil\n}\n\n", substr($1, 1, 1) tolower(substr($1, 2))
  }'
}
jq -r '.paths | to_entries[] | .key as $path | .value | keys[]
  | select(IN("get", "post", "put", "patch", "delete")) | ascii_upcase + " " + $path' "$sandbox/openapi.json" | sort -u >"$sandbox/spec-operations"
sed -nE 's/^\| *`((GET|POST|PUT|PATCH|DELETE) [^`]+)` *\|.*/\1/p' "$client_ops" | sort -u >"$sandbox/ledger-operations"
[[ -s "$sandbox/ledger-operations" ]] || { echo "FAIL: no operation rows in $client_ops" >&2; exit 1; }
# The CLI's client sends one of its operations in oapi-codegen's own words
# (verbatim from render-oss/cli v2.44.0, 63b32e5557), so the parser is held to
# the real shape: two path parameters and a query. It must stay a client-only
# row, as the sandbox ports operation it replaced did until the pinned OpenAPI
# published it.
real_shape_operation="GET /objects/{ownerId}/{region}"
grep -qxF "$real_shape_operation" "$sandbox/ledger-operations" || { echo "FAIL: $real_shape_operation has no row in $client_ops; pick another verbatim function" >&2; exit 1; }
{
  sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | grep -vxF "$real_shape_operation" | fake_client
  cat <<'GO'
// NewListObjectsRequest constructs an http.Request for the ListObjects method
func NewListObjectsRequest(server string, ownerId OwnerIdPathParam, region RegionPathParam, params *ListObjectsParams) (*http.Request, error) {
	var err error

	var pathParam0 string

	pathParam0, err = runtime.StyleParamWithOptions("simple", false, "ownerId", ownerId, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationPath, Type: "string", Format: ""})
	if err != nil {
		return nil, err
	}

	var pathParam1 string

	pathParam1, err = runtime.StyleParamWithOptions("simple", false, "region", region, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationPath, Type: "string", Format: ""})
	if err != nil {
		return nil, err
	}

	serverURL, err := url.Parse(server)
	if err != nil {
		return nil, err
	}

	operationPath := fmt.Sprintf("/objects/%s/%s", pathParam0, pathParam1)
	if operationPath[0] == '/' {
		operationPath = "." + operationPath
	}

	queryURL, err := serverURL.Parse(operationPath)
	if err != nil {
		return nil, err
	}

	if params != nil {
		// queryValues collects non-styled parameters (passthrough, JSON)
		// that are safe to round-trip through url.Values.Encode().
		queryValues := queryURL.Query()
		// rawQueryFragments collects pre-encoded query fragments from
		// styled parameters, preserving literal commas as delimiters
		// per the OpenAPI spec (e.g. "color=blue,black,brown").
		var rawQueryFragments []string

		if params.Cursor != nil {

			if queryFrag, err := runtime.StyleParamWithOptions("form", true, "cursor", *params.Cursor, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationQuery, Type: "string", Format: ""}); err != nil {
				return nil, err
			} else {
				for _, qp := range strings.Split(queryFrag, "&") {
					rawQueryFragments = append(rawQueryFragments, qp)
				}
			}

		}

		if params.Limit != nil {

			if queryFrag, err := runtime.StyleParamWithOptions("form", true, "limit", *params.Limit, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationQuery, Type: "integer", Format: ""}); err != nil {
				return nil, err
			} else {
				for _, qp := range strings.Split(queryFrag, "&") {
					rawQueryFragments = append(rawQueryFragments, qp)
				}
			}

		}

		if encoded := queryValues.Encode(); encoded != "" {
			rawQueryFragments = append(rawQueryFragments, encoded)
		}
		queryURL.RawQuery = strings.Join(rawQueryFragments, "&")
	}

	req, err := http.NewRequest(http.MethodGet, queryURL.String(), nil)
	if err != nil {
		return nil, err
	}

	return req, nil
}
GO
} >"$sandbox/cli-client.go"
sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | fake_client >"$sandbox/sdk-client.go"
pinned_cli_version="$(sed -nE 's/^- \*\*Render release:\*\* `(v[0-9][0-9.]*)`.*/\1/p' "$cli_pin" | head -1)"

# The types of Render's generated clients (w22/m904): for one served
# operation, retrieve-sandbox-execution, the shapes oapi-codegen writes, split
# across the root package and a sandboxes package as Render's clients are. Each
# value and field below is in the pinned OpenAPI; a case adds one that is not.
mkdir -p "$sandbox/vocabulary/sandboxes"
cat >"$sandbox/vocabulary/vocabulary_gen.go" <<'GO'
package client

import (
	externalRef16 "github.com/render-oss/sdk/go/pkg/render/internal/client/sandboxes"
)

// RetrieveSandboxExecutionParams defines parameters for RetrieveSandboxExecution.
type RetrieveSandboxExecutionParams struct {
	// OwnerId The ID of the workspace the sandbox belongs to.
	OwnerId *externalRef16.OwnerId `form:"ownerId,omitempty" json:"ownerId,omitempty"`
}

type RetrieveSandboxExecutionResponse struct {
	Body         []byte
	HTTPResponse *http.Response
	// JSON200 the response for an HTTP 200 `application/json` response
	JSON200 *externalRef16.Execution
}

// NewRetrieveSandboxExecutionRequest generates requests for RetrieveSandboxExecution
func NewRetrieveSandboxExecutionRequest(server string, sandboxId externalRef16.SandboxId, execId externalRef16.ExecId, params *RetrieveSandboxExecutionParams) (*http.Request, error) {
	operationPath := fmt.Sprintf("/sandboxes/%s/execs/%s", pathParam0, pathParam1)
	req, err := http.NewRequest(http.MethodGet, queryURL.String(), nil)
	return req, nil
}
GO
cat >"$sandbox/vocabulary/sandboxes/sandboxes_gen.go" <<'GO'
package client

// Defines values for ExecutionOperation.
const (
	Download ExecutionOperation = "download"
	Stream   ExecutionOperation = "stream"
	Sync     ExecutionOperation = "sync"
	Upload   ExecutionOperation = "upload"
)

// Defines values for ExecutionType.
const (
	Files ExecutionType = "files"
	Runs  ExecutionType = "runs"
)

// Execution A command run or file transfer in a sandbox.
type Execution struct {
	// Command The command run in the sandbox.
	Command   *string            `json:"command,omitempty"`
	ExitCode  *int               `json:"exitCode,omitempty"`
	Id        ExecutionId        `json:"id"`
	Operation ExecutionOperation `json:"operation"`
	SandboxId SandboxId          `json:"sandboxId"`
	StartedAt time.Time          `json:"startedAt"`
	StoppedAt *time.Time         `json:"stoppedAt,omitempty"`
	Type      ExecutionType      `json:"type"`
	UserId    string             `json:"userId"`
}

// ExecutionOperation The operation authorized by the connect token.
type ExecutionOperation string

// ExecutionType Whether the execution is a command run or a file transfer.
type ExecutionType string

// ExecutionId defines model for executionId.
type ExecutionId = string

// SandboxId defines model for sandboxId.
type SandboxId = string

// OwnerId defines model for ownerId.
type OwnerId = string

// ExecId defines model for execId.
type ExecId = ExecutionId
GO
# The committed ledger's rows name values today's clients know, which the
# fixture clients do not, so the cases start from its table with no rows.
grep -vE '^\| `(enum|field|parameter) ' "$client_vocabulary" >"$sandbox/vocabulary-ledger.md"

# Render's releases bex pins (w22/m904): the SDK's two languages at the
# harness's pins, TypeScript on the newer commit, beside a newer prerelease and
# an older release that must not count; the Terraform provider's latest release
# and GitHub's compare of it with the pinned commit, at the URL the script
# builds from both, so a swapped order reads no file.
pinned_python_sdk="$(sed -nE 's/^python_sdk_version=([0-9][0-9.]*)$/\1/p' "$sdk_pin")"
pinned_typescript_sdk="$(sed -nE 's/^typescript_sdk_version=([0-9][0-9.]*)$/\1/p' "$sdk_pin")"
[[ -n "$pinned_python_sdk" && -n "$pinned_typescript_sdk" ]] || { echo "FAIL: no SDK pins in $sdk_pin" >&2; exit 1; }
sdk_releases() { # sdk_releases <python version> <typescript version>
  jq -n --arg python "$1" --arg typescript "$2" '[
    {tag_name: "python/v99.0.0", created_at: "2026-12-10T00:00:00Z", draft: false, prerelease: true},
    {tag_name: ("typescript/v" + $typescript), created_at: "2026-12-09T03:25:26Z", draft: false, prerelease: false},
    {tag_name: ("python/v" + $python), created_at: "2026-12-09T03:25:22Z", draft: false, prerelease: false},
    {tag_name: "typescript/v0.1.0", created_at: "2026-01-01T00:00:00Z", draft: false, prerelease: false}]'
}
sdk_releases "$pinned_python_sdk" "$pinned_typescript_sdk" >"$sandbox/sdk-releases.json"
sdk_tag="typescript/v$pinned_typescript_sdk"
pinned_provider="$(sed -nE 's/^provider_commit=([0-9a-f]{40}).*/\1/p' "$terraform_pin")"
[[ -n "$pinned_provider" ]] || { echo "FAIL: no provider_commit in $terraform_pin" >&2; exit 1; }
jq -n '{tag_name: "v1.9.2"}' >"$sandbox/terraform-latest.json"
for status in ahead identical behind diverged; do
  mkdir -p "$sandbox/compare-$status"
  jq -n --arg status "$status" '{status: $status}' >"$sandbox/compare-$status/v1.9.2...$pinned_provider"
done

pack_client() { # pack_client <client_gen.go> <types directory> <package directory> <tarball>: shaped as GitHub's archives
  rm -rf "$sandbox/pack"
  mkdir -p "$sandbox/pack/render-oss-client-0123abc/$3"
  cp "$1" "$sandbox/pack/render-oss-client-0123abc/$3/client_gen.go"
  cp -R "$2/." "$sandbox/pack/render-oss-client-0123abc/$3/"
  tar -czf "$4" -C "$sandbox/pack" render-oss-client-0123abc
}

root="$sandbox/repo"
run_with() { # run_with <upstream-schema-file> <upstream-openapi-file> [upstream-cli-release-file]
  # A case swaps one input with cli_client, sdk_client, cli_types, sdk_types,
  # cli_source, ledger, vocabulary_ledger, omissions_go, pinned_spec,
  # sdk_releases, terraform_latest or terraform_compare.
  rm -rf "$root"
  mkdir -p "$root/scripts/lib" "$root/lego/backend/internal/apps/schema" "$root/lego/backend/internal/api/openapi" "$root/docs/render-artifacts/fixtures" "$root/lego/cli"
  cp "$script" "$sdk_pin" "$terraform_pin" "$root/scripts/"
  cp "$vocabulary_reader" "$root/scripts/lib/"
  cp "$pinned" "$root/lego/backend/internal/apps/schema/render.yaml.json"
  # The pinned OpenAPI is the same baseline the matching upstream serves, so
  # only a case's deliberate mutation differs.
  cp "${pinned_spec:-$sandbox/openapi.json}" "$root/lego/backend/internal/api/openapi/render-public-api-1.json"
  cp "${omissions_go:-$omissions}" "$root/lego/backend/internal/api/render_operation_coverage_test.go"
  cp "$render_openapi_go" "$root/lego/backend/internal/api/"
  cp "$cli_pin" "$root/lego/cli/"
  cp "$fixture" "$root/docs/render-artifacts/fixtures/"
  cp "${ledger:-$client_ops}" "$root/docs/render-artifacts/render-client-operations.md"
  cp "${vocabulary_ledger:-$sandbox/vocabulary-ledger.md}" "$root/docs/render-artifacts/render-client-vocabulary.md"
  pack_client "${cli_client:-$sandbox/cli-client.go}" "${cli_types:-$sandbox/vocabulary}" pkg/client "$sandbox/cli.tar.gz"
  pack_client "${sdk_client:-$sandbox/sdk-client.go}" "${sdk_types:-$sandbox/vocabulary}" go/pkg/render/internal/client "$sandbox/sdk.tar.gz"
  RENDER_BLUEPRINT_SCHEMA_URL="file://$1" RENDER_OPENAPI_URL="file://$2" RENDER_CLI_LATEST_URL="file://${3:-$sandbox/cli-latest.json}" \
    RENDER_CLI_SOURCE_URL="file://${cli_source:-$sandbox/cli.tar.gz}" RENDER_SDK_SOURCE_URL="file://$sandbox/sdk.tar.gz" \
    RENDER_SDK_RELEASES_URL="file://${sdk_releases:-$sandbox/sdk-releases.json}" \
    RENDER_TERRAFORM_LATEST_URL="file://${terraform_latest:-$sandbox/terraform-latest.json}" \
    RENDER_TERRAFORM_COMPARE_URL="file://${terraform_compare:-$sandbox/compare-ahead}" "$root/scripts/render-schema-drift.sh"
}

check "matching upstream passes" 0 "Render Blueprint schema matches pinned" \
  run_with "$pinned" "$sandbox/openapi.json"

# Blueprint drift: a new top-level field and a new definition, the shape of the
# real buildSources drift the repaired job found on its first run (re-pinned by
# w1/m170, so the synthetic names below must never exist upstream).
jq '.allOf[1].properties.bexDriftProbe = {"type": "array"} | .definitions.bexDriftProbeDefinition = {"type": "object"}' \
  "$pinned" >"$sandbox/schema-added.json"
check "Blueprint drift fails" 1 "::error title=Render Blueprint schema drift::" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi.json"
check "Blueprint drift names the added property" 1 "property allOf.1.properties.bexDriftProbe" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi.json"
check "Blueprint drift names the added definition" 1 "definition bexDriftProbeDefinition" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi.json"
check "Blueprint drift names the ADR049 decision" 1 "reject it with a named error (unsupported)" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi.json"
check "Blueprint drift names every digest to move" 1 "RenderBlueprintSchemaSHA256" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi.json"

first_definition="$(jq -r '.definitions | keys[0]' "$pinned")"
jq --arg d "$first_definition" 'del(.definitions[$d])' "$pinned" >"$sandbox/schema-removed.json"
check "Blueprint drift names a removed definition" 1 "definition $first_definition" \
  run_with "$sandbox/schema-removed.json" "$sandbox/openapi.json"

# Webhook vocabulary drift: upstream adds an event type the fixture lacks.
jq '.paths["/events/{eventId}"].get.responses["200"].content["application/json"].schema.properties.type.enum += ["brand_new_event"]' \
  "$sandbox/openapi.json" >"$sandbox/openapi-drift.json"
check "webhook enum drift fails and names the fixture" 1 "$(basename "$fixture")" \
  run_with "$pinned" "$sandbox/openapi-drift.json"
check "webhook enum drift shows the new value" 1 "+brand_new_event" \
  run_with "$pinned" "$sandbox/openapi-drift.json"
check "webhook enum drift names the action" 1 "capture a new dated webhook vocabulary fixture" \
  run_with "$pinned" "$sandbox/openapi-drift.json"

jq 'del(.paths["/events/{eventId}"])' "$sandbox/openapi.json" >"$sandbox/openapi-moved.json"
check "moved webhook enum says the fixture is not at fault" 1 "is not at fault" \
  run_with "$pinned" "$sandbox/openapi-moved.json"

# REST operation drift: upstream adds an operation and removes another.
jq '.paths["/bex-drift-probe"] = {"get": {"operationId": "bex-drift-probe"}} | del(.paths["/services/{serviceId}/suspend"])' \
  "$sandbox/openapi.json" >"$sandbox/openapi-ops.json"
check "matching operations pass" 0 "Render REST operations match the pinned" \
  run_with "$pinned" "$sandbox/openapi.json"
check "operation drift fails" 1 "::error title=Render REST operation drift::" \
  run_with "$pinned" "$sandbox/openapi-ops.json"
check "operation drift names the added operation" 1 "GET /bex-drift-probe" \
  run_with "$pinned" "$sandbox/openapi-ops.json"
check "operation drift names the removed operation" 1 "POST /services/{serviceId}/suspend" \
  run_with "$pinned" "$sandbox/openapi-ops.json"
check "operation drift names the action" 1 "renderOperationOmissions" \
  run_with "$pinned" "$sandbox/openapi-ops.json"

# In-operation drift (w3/m303): a served operation's response schema changes
# under an unchanged method+path; an omitted operation's change is not bex's.
jq '.paths["/services/{serviceId}/suspend"].post.responses["202"].description = "bex drift probe"' \
  "$sandbox/openapi.json" >"$sandbox/openapi-op-schema.json"
# cancelFlowRun is a Render Workflows operation, a recorded omission.
grep -q '"cancelFlowRun":' "$omissions" || { echo "FAIL: cancelFlowRun is no longer in renderOperationOmissions; pick another omitted operation" >&2; exit 1; }
jq '(.paths[][] | objects | select(.operationId? == "cancelFlowRun") | .description) = "bex drift probe"' \
  "$sandbox/openapi.json" >"$sandbox/openapi-omitted-schema.json"
cmp -s "$sandbox/openapi.json" "$sandbox/openapi-omitted-schema.json" && { echo "FAIL: the omitted-operation mutation changed nothing" >&2; exit 1; }
# A shared component change shows on every served operation that reaches it.
jq '.components.schemas.serviceRuntime.description = "bex drift probe"' \
  "$sandbox/openapi.json" >"$sandbox/openapi-component.json"
cmp -s "$sandbox/openapi.json" "$sandbox/openapi-component.json" && { echo "FAIL: the component mutation changed nothing" >&2; exit 1; }
check "matching operation schemas pass" 0 "Render REST operation schemas match the pinned contract" \
  run_with "$pinned" "$sandbox/openapi.json"
check "a served operation's schema drift fails" 1 "::error title=Render REST operation schema drift::" \
  run_with "$pinned" "$sandbox/openapi-op-schema.json"
check "schema drift names the changed operation" 1 "POST /services/{serviceId}/suspend" \
  run_with "$pinned" "$sandbox/openapi-op-schema.json"
check "an omitted operation's schema drift is not bex's" 0 "Render REST operation schemas match the pinned contract" \
  run_with "$pinned" "$sandbox/openapi-omitted-schema.json"
check "a shared component's drift fails on the operations reaching it" 1 "GET /services" \
  run_with "$pinned" "$sandbox/openapi-component.json"
# Render also shares a schema by pointing into another operation's response,
# whose status is a numeric key (w41/m1: round 15's sandbox plans and build
# source serviceLinks moved on reads that reach POST's 201 this way).
grep -qF '"#/paths/~1build-sources/post/responses/201/content/application~1json/schema"' "$pinned_openapi" ||
  { echo "FAIL: nothing reaches POST /build-sources' 201 schema any more; pick another shared response" >&2; exit 1; }
jq '.paths["/build-sources"].post.responses["201"].content["application/json"].schema.description = "bex drift probe"' \
  "$sandbox/openapi.json" >"$sandbox/openapi-response-ref.json"
check "a change reached through another operation's response fails on the operations reaching it" 1 "GET /build-sources/{buildSourceId}" \
  run_with "$pinned" "$sandbox/openapi-response-ref.json"

with_clients() { # with_clients: matching upstream, with one of run_with's inputs swapped
  run_with "$pinned" "$sandbox/openapi.json"
}

# Render CLI release drift (w3/m303).
check "an older upstream CLI release passes" 0 "is the latest upstream release" \
  run_with "$pinned" "$sandbox/openapi.json"
check "a newer CLI release fails" 1 "::error title=Render CLI release drift::render-oss/cli v99.0.0 is newer than bex's pin" \
  run_with "$pinned" "$sandbox/openapi.json" "$sandbox/cli-newer.json"

# Render SDK releases (w22/m904): each language against its own pin in
# render-sdk-compat.sh; a prerelease and an older release never count.
check "SDK releases at the pins pass" 0 "Render typescript SDK pin $pinned_typescript_sdk is the latest upstream release" with_clients
check "a newer prerelease does not count" 0 "Render python SDK pin $pinned_python_sdk is the latest upstream release" with_clients
sdk_releases 99.0.0 "$pinned_typescript_sdk" >"$sandbox/sdk-python-newer.json"
sdk_releases "$pinned_python_sdk" 99.0.0 >"$sandbox/sdk-typescript-newer.json"
sdk_releases "$pinned_python_sdk" 0.0.1 >"$sandbox/sdk-older.json"
jq '[.[] | select(.tag_name | startswith("typescript/") | not)]' "$sandbox/sdk-releases.json" >"$sandbox/sdk-no-typescript.json"
python_newer() { sdk_releases="$sandbox/sdk-python-newer.json" with_clients; }
typescript_newer() { sdk_releases="$sandbox/sdk-typescript-newer.json" with_clients; }
sdk_older() { sdk_releases="$sandbox/sdk-older.json" with_clients; }
sdk_no_typescript() { sdk_releases="$sandbox/sdk-no-typescript.json" with_clients; }
sdk_unreadable() { sdk_releases="$sandbox/nonexistent.json" with_clients; }
check "a newer Python SDK release fails" 1 "::error title=Render SDK pin trails::render-oss/sdk python/v99.0.0 is newer than bex's pin python_sdk_version=$pinned_python_sdk" python_newer
check "the SDK failure names the pin file" 1 "python_sdk_version=$pinned_python_sdk ($root/scripts/render-sdk-compat.sh)" python_newer
check "a newer TypeScript SDK release fails" 1 "::error title=Render SDK pin trails::render-oss/sdk typescript/v99.0.0 is newer than bex's pin typescript_sdk_version=$pinned_typescript_sdk" typescript_newer
check "an SDK pin ahead of the latest release passes" 0 "Render typescript SDK pin $pinned_typescript_sdk is the latest upstream release" sdk_older
check "a language with no release fails" 1 "::error title=Render SDK release unreadable::pinned typescript SDK='$pinned_typescript_sdk'" sdk_no_typescript
check "an unreadable SDK release list fails" 1 "::error title=Render SDK release unreadable::pinned python SDK='$pinned_python_sdk'" sdk_unreadable

# Render Terraform provider releases (w22/m904): the pin is a commit, which
# must contain the latest release.
check "a provider pin ahead of the latest release passes" 0 "Render Terraform provider pin ${pinned_provider:0:12} contains the latest release v1.9.2" with_clients
provider_identical() { terraform_compare="$sandbox/compare-identical" with_clients; }
provider_behind() { terraform_compare="$sandbox/compare-behind" with_clients; }
provider_diverged() { terraform_compare="$sandbox/compare-diverged" with_clients; }
jq -n '{tag_name: "v1.9.3"}' >"$sandbox/terraform-newer.json"
provider_uncompared() { terraform_latest="$sandbox/terraform-newer.json" with_clients; }
provider_unreadable() { terraform_latest="$sandbox/nonexistent.json" with_clients; }
check "a provider pin at the latest release passes" 0 "contains the latest release v1.9.2" provider_identical
check "a provider pin behind the latest release fails" 1 "::error title=Render Terraform provider pin trails::render-oss/terraform-provider-render v1.9.2 is not in bex's pin provider_commit=$pinned_provider" provider_behind
check "the provider failure names the pin file" 1 "($root/scripts/terraform-provider-verify.sh; compare: behind)" provider_behind
check "a provider pin beside the latest release fails" 1 "compare: diverged)" provider_diverged
check "a release the compare cannot read fails" 1 "::error title=Render Terraform provider release unreadable::pinned='$pinned_provider' (from $root/scripts/terraform-provider-verify.sh) latest='v1.9.3'" provider_uncompared
check "an unreadable provider release fails" 1 "::error title=Render Terraform provider release unreadable::pinned='$pinned_provider'" provider_unreadable

# Render's generated clients (w22/027): every operation a client sends outside
# the pinned OpenAPI has a row, and renderCLIOperationsOutsideSpec follows the
# pinned CLI's client.
check "matching clients pass and list each client-only operation" 0 "  served    POST /blueprints  (render-oss/cli $pinned_cli_version" with_clients
check "the run log names an omitted operation and its clients" 0 "  omitted   POST /hosted-repos/{hostedRepoId}/git-credentials  (render-oss/cli $pinned_cli_version, render-oss/sdk $sdk_tag)" with_clients
check "the verbatim oapi-codegen function is read" 0 "  served    $real_shape_operation  (render-oss/cli $pinned_cli_version, render-oss/sdk $sdk_tag)" with_clients

# An operation a client sends that is in neither the OpenAPI nor the ledger,
# the way Hosted Git reached SDK v1.10.0: the failure names the client.
{ cat "$sandbox/sdk-client.go"; echo "POST /bex-client-probe/{probeId}" | fake_client; } >"$sandbox/sdk-unknown.go"
{ cat "$sandbox/cli-client.go"; echo "GET /bex-client-probe" | fake_client; } >"$sandbox/cli-unknown.go"
sdk_unknown() { sdk_client="$sandbox/sdk-unknown.go" with_clients; }
cli_unknown() { cli_client="$sandbox/cli-unknown.go" with_clients; }
check "an operation only the SDK's client sends fails" 1 "::error title=Render client-only operation::POST /bex-client-probe/{probeId} is sent by render-oss/sdk $sdk_tag's client" sdk_unknown
check "an operation only the CLI's client sends fails" 1 "::error title=Render client-only operation::GET /bex-client-probe is sent by render-oss/cli $pinned_cli_version's client" cli_unknown
check "an unknown operation names the ledger to amend" 1 "give each operation above a row in" sdk_unknown

# Parameters are compared by position: a client naming a public operation's
# parameter differently still sends that public operation.
sed 's/"simple", false, "serviceId"/"simple", false, "renamedServiceId"/' "$sandbox/sdk-client.go" >"$sandbox/sdk-renamed.go"
cmp -s "$sandbox/sdk-client.go" "$sandbox/sdk-renamed.go" && { echo "FAIL: the parameter rename changed nothing" >&2; exit 1; }
sdk_renamed() { sdk_client="$sandbox/sdk-renamed.go" with_clients; }
check "a renamed path parameter is the same operation" 0 "not in the pinned OpenAPI) match" sdk_renamed

# renderCLIOperationsOutsideSpec is checked against the pinned CLI's client:
# an entry the client no longer sends fails, even while the SDK still sends it.
grep -q '"POST /v1/cli-telemetry-events":' "$render_openapi_go" || { echo "FAIL: POST /v1/cli-telemetry-events is no longer in renderCLIOperationsOutsideSpec; pick another entry" >&2; exit 1; }
sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | grep -vxF "POST /cli-telemetry-events" | fake_client >"$sandbox/cli-dropped.go"
cli_dropped() { cli_client="$sandbox/cli-dropped.go" with_clients; }
check "an outside-spec entry the pinned CLI no longer sends fails" 1 "::error title=Render CLI operation gone::POST /cli-telemetry-events in renderCLIOperationsOutsideSpec" cli_dropped

# A row no client sends any more, and a row the pinned OpenAPI now has.
sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | grep -vxF "GET /hosted-repos" | fake_client >"$sandbox/client-without-row.go"
row_gone() { cli_client="$sandbox/client-without-row.go" sdk_client="$sandbox/client-without-row.go" with_clients; }
check "a row no client sends fails" 1 "::error title=Render client operation gone::GET /hosted-repos is no longer sent" row_gone
jq '.paths["/hosted-repos"].get = {"operationId": "listHostedRepos"}' "$sandbox/openapi.json" >"$sandbox/openapi-published.json"
row_published() { pinned_spec="$sandbox/openapi-published.json" run_with "$pinned" "$sandbox/openapi-published.json"; }
check "a row the pinned OpenAPI now has fails" 1 "::error title=Render client operation published::GET /hosted-repos is in the pinned OpenAPI now" row_published

# A served row must be in renderCLIOperationsOutsideSpec, and each entry's row
# must be served.
grep -qE '^\| `GET /hosted-repos` \| omitted \|' "$client_ops" || { echo "FAIL: GET /hosted-repos is no longer an omitted row; pick another" >&2; exit 1; }
grep -qE '^\| `POST /blueprints` \| served \|' "$client_ops" || { echo "FAIL: POST /blueprints is no longer a served row; pick another" >&2; exit 1; }
sed -E 's/^(\| `GET \/hosted-repos` \|) omitted \|/\1 served |/' "$client_ops" >"$sandbox/ledger-served.md"
sed -E 's/^(\| `POST \/blueprints` \|) served \|/\1 omitted |/' "$client_ops" >"$sandbox/ledger-omitted.md"
sed -E 's/^(\| `GET \/hosted-repos` \|) omitted \|/\1 ignored |/' "$client_ops" >"$sandbox/ledger-malformed.md"
ledger_served() { ledger="$sandbox/ledger-served.md" with_clients; }
ledger_omitted() { ledger="$sandbox/ledger-omitted.md" with_clients; }
ledger_malformed() { ledger="$sandbox/ledger-malformed.md" with_clients; }
check "a served row outside renderCLIOperationsOutsideSpec fails" 1 "::error title=Render client operation not served::GET /hosted-repos is served" ledger_served
check "an outside-spec entry whose row is not served fails" 1 "::error title=Render client operation not served::POST /blueprints is in renderCLIOperationsOutsideSpec" ledger_omitted
check "a row with an unknown disposition fails" 1 "::error title=Render client operation row malformed::GET /hosted-repos" ledger_malformed

# A client the script cannot read fails rather than passing on nothing.
: >"$sandbox/client-empty.go"
client_empty() { sdk_client="$sandbox/client-empty.go" with_clients; }
check "an unreadable client fails" 1 "::error title=Render client unreadable::render-oss/sdk $sdk_tag's client" client_empty
client_missing() { cli_source="$sandbox/nonexistent.tar.gz" with_clients; }
check "a client that cannot be downloaded fails" 1 "::error title=Render client unreadable::could not read render-oss/cli $pinned_cli_version's generated client pkg/client/client_gen.go" client_missing
tar -czf "$sandbox/no-client.tar.gz" -C "$sandbox" vocabulary
client_elsewhere() { cli_source="$sandbox/no-client.tar.gz" with_clients; }
check "an archive without the client package fails" 1 "::error title=Render client unreadable::could not read render-oss/cli" client_elsewhere

# The vocabulary inside the operations bex serves (w22/m904): each enum value,
# field and parameter a client knows outside the pinned OpenAPI has a row.
vocabulary_with() { # vocabulary_with <name> <file> <text of the line to add after> <line>: the types with one line added
  rm -rf "$sandbox/${1:?}"
  cp -R "$sandbox/vocabulary" "$sandbox/$1"
  awk -v after="$3" -v line="$4" '{ print } !done && index($0, after) { print line; done = 1 }' "$sandbox/vocabulary/$2" >"$sandbox/$1/$2"
  cmp -s "$sandbox/vocabulary/$2" "$sandbox/$1/$2" && { echo "FAIL: the $1 edit changed nothing" >&2; exit 1; }
  return 0
}
tab=$'\t'
vocabulary_with types-operation-probe sandboxes/sandboxes_gen.go 'ExecutionOperation = "upload"' "${tab}BexProbeOperation ExecutionOperation = \"bexDriftProbe\""
vocabulary_with types-field sandboxes/sandboxes_gen.go 'json:"userId"' "${tab}BexProbe *BexProbe \`json:\"bexProbe,omitempty\"\`"
# The type a new field holds is new as a whole: only the field is reported,
# though BexProbe shares half its fields with the execution.
printf 'type BexProbe struct {\n\tId string `json:"id"`\n\tInner string `json:"inner"`\n}\n' >>"$sandbox/types-field/sandboxes/sandboxes_gen.go"
vocabulary_with types-parameter vocabulary_gen.go 'form:"ownerId' "${tab}BexProbe *string \`form:\"bexProbe,omitempty\" json:\"bexProbe,omitempty\"\`"
types_operation_probe() { sdk_types="$sandbox/types-operation-probe" with_clients; }
types_field() { cli_types="$sandbox/types-field" with_clients; }
types_parameter() { sdk_types="$sandbox/types-parameter" with_clients; }
check "a vocabulary the pinned OpenAPI has passes" 0 "Render client vocabulary (what render-oss/cli $pinned_cli_version's or render-oss/sdk $sdk_tag's client knows on the operations bex serves, outside the pinned OpenAPI) matches" with_clients
check "a new enum value fails, naming the client, its release, the type and the value" 1 "::error title=Render client vocabulary::render-oss/sdk $sdk_tag's client knows \`enum ExecutionOperation bexDriftProbe\` on GET /sandboxes/{sandboxId}/execs/{execId}" types_operation_probe
check "a new field fails" 1 "::error title=Render client vocabulary::render-oss/cli $pinned_cli_version's client knows \`field Execution bexProbe\`" types_field
check "a new parameter fails" 1 "::error title=Render client vocabulary::render-oss/sdk $sdk_tag's client knows \`parameter RetrieveSandboxExecutionParams bexProbe\`" types_parameter
check "a new value names the ledger to amend" 1 "give each value above a row in" types_operation_probe
inside_new_struct() {
  local output
  output="$(types_field 2>&1)" || true
  grep -qF '`field Execution bexProbe`' <<<"$output" && ! grep -qF 'BexProbe inner' <<<"$output"
}
check "nothing inside a struct new as a whole is reported" 0 "" inside_new_struct
# A struct is paired only with a spec object holding at least half of its
# fields: one sharing only `id` with the execution is not the execution.
mkdir -p "$sandbox/types-detail"
cp -R "$sandbox/vocabulary/." "$sandbox/types-detail/"
sed 's/Command   \*string /Command   *CommandDetail /' "$sandbox/vocabulary/sandboxes/sandboxes_gen.go" >"$sandbox/types-detail/sandboxes/sandboxes_gen.go"
printf 'type CommandDetail struct {\n\tArgv []string `json:"argv"`\n\tCwd string `json:"cwd"`\n\tEnv map[string]string `json:"env"`\n\tId string `json:"id"`\n}\n' >>"$sandbox/types-detail/sandboxes/sandboxes_gen.go"
grep -q 'Command   \*CommandDetail' "$sandbox/types-detail/sandboxes/sandboxes_gen.go" || { echo "FAIL: the CommandDetail edit changed nothing" >&2; exit 1; }
types_detail() { sdk_types="$sandbox/types-detail" with_clients; }
check "a struct sharing under half its fields with every spec object is not paired" 0 "Render client vocabulary (what" types_detail

# Acknowledged values pass and are listed with their dispositions and clients.
{
  cat "$sandbox/vocabulary-ledger.md"
  echo '| `enum ExecutionOperation bexDriftProbe` | omitted | a bex drift probe |'
  echo '| `field Execution bexProbe` | omitted | a bex drift probe |'
  echo '| `parameter RetrieveSandboxExecutionParams bexProbe` | non-goal | a bex drift probe |'
} >"$sandbox/vocabulary-acknowledged.md"
mkdir -p "$sandbox/types-all"
cp -R "$sandbox/types-field/." "$sandbox/types-all/"
# A second const block in another file adds to the same enum, as in a client
# split across files.
printf 'package client\n\nconst (\n\tBexProbeOperation ExecutionOperation = "bexDriftProbe"\n)\n' >"$sandbox/types-all/sandboxes/operation_probe_gen.go"
cp "$sandbox/types-parameter/vocabulary_gen.go" "$sandbox/types-all/vocabulary_gen.go"
acknowledged() { vocabulary_ledger="$sandbox/vocabulary-acknowledged.md" sdk_types="$sandbox/types-all" with_clients; }
check "an acknowledged enum value passes and is listed" 0 "  omitted   enum ExecutionOperation bexDriftProbe on GET /sandboxes/{sandboxId}/execs/{execId}  (render-oss/sdk $sdk_tag)" acknowledged
check "an acknowledged field passes and is listed" 0 "  omitted   field Execution bexProbe on GET /sandboxes/{sandboxId}/execs/{execId}  (render-oss/sdk $sdk_tag)" acknowledged
check "an acknowledged parameter passes and is listed" 0 "  non-goal  parameter RetrieveSandboxExecutionParams bexProbe on GET /sandboxes/{sandboxId}/execs/{execId}  (render-oss/sdk $sdk_tag)" acknowledged
both_know() { vocabulary_ledger="$sandbox/vocabulary-acknowledged.md" cli_types="$sandbox/types-all" sdk_types="$sandbox/types-all" with_clients; }
check "a value both clients know names both" 0 "  omitted   enum ExecutionOperation bexDriftProbe on GET /sandboxes/{sandboxId}/execs/{execId}  (render-oss/cli $pinned_cli_version, render-oss/sdk $sdk_tag)" both_know

# The comparison is with the pinned OpenAPI, on the operations bex serves.
jq '(.paths["/sandboxes/{sandboxId}/execs/{execId}"].get.responses["200"].content["application/json"].schema.properties.operation.enum) += ["bexDriftProbe"]' \
  "$sandbox/openapi.json" >"$sandbox/openapi-operation-probe.json"
cmp -s "$sandbox/openapi.json" "$sandbox/openapi-operation-probe.json" && { echo "FAIL: the enum probe mutation changed nothing" >&2; exit 1; }
operation_probe_pinned() { pinned_spec="$sandbox/openapi-operation-probe.json" sdk_types="$sandbox/types-operation-probe" run_with "$pinned" "$sandbox/openapi-operation-probe.json"; }
check "a value the pinned OpenAPI has needs no row" 0 "Render client vocabulary (what" operation_probe_pinned
grep -q '^var renderOperationOmissions = map\[string\]string{$' "$omissions" || { echo "FAIL: renderOperationOmissions moved; update this test" >&2; exit 1; }
awk '{ print } /^var renderOperationOmissions = map\[string\]string\{$/ { print "\t\"retrieve-sandbox-execution\": \"bex drift probe\"," }' "$omissions" >"$sandbox/omissions-execution.go"
operation_probe_omitted() { omissions_go="$sandbox/omissions-execution.go" sdk_types="$sandbox/types-operation-probe" with_clients; }
check "a value only an operation bex omits reaches is not bex's" 0 "Render client vocabulary (what" operation_probe_omitted

# Rows: one the pinned OpenAPI now has, one no client knows, one malformed.
{ cat "$sandbox/vocabulary-ledger.md"; echo '| `enum ExecutionOperation upload` | served | a bex drift probe |'; } >"$sandbox/vocabulary-published.md"
{ cat "$sandbox/vocabulary-ledger.md"; echo '| `enum ExecutionOperation bexgone` | omitted | a bex drift probe |'; } >"$sandbox/vocabulary-gone.md"
{ cat "$sandbox/vocabulary-ledger.md"; echo '| `enum ExecutionOperation bexDriftProbe` | ignored | a bex drift probe |'; } >"$sandbox/vocabulary-malformed.md"
{ cat "$sandbox/vocabulary-ledger.md"; echo '| `enum ExecutionOperation bexDriftProbe` | omitted |  |'; } >"$sandbox/vocabulary-no-pointer.md"
vocabulary_row_published() { vocabulary_ledger="$sandbox/vocabulary-published.md" with_clients; }
vocabulary_row_gone() { vocabulary_ledger="$sandbox/vocabulary-gone.md" with_clients; }
vocabulary_row_malformed() { vocabulary_ledger="$sandbox/vocabulary-malformed.md" sdk_types="$sandbox/types-operation-probe" with_clients; }
vocabulary_row_no_pointer() { vocabulary_ledger="$sandbox/vocabulary-no-pointer.md" sdk_types="$sandbox/types-operation-probe" with_clients; }
check "a vocabulary row the pinned OpenAPI now has fails" 1 "::error title=Render client vocabulary published::\`enum ExecutionOperation upload\` is in the pinned OpenAPI now" vocabulary_row_published
check "a vocabulary row no client knows fails" 1 "::error title=Render client vocabulary gone::\`enum ExecutionOperation bexgone\` is no longer known" vocabulary_row_gone
check "a vocabulary row with an unknown disposition fails" 1 "::error title=Render client vocabulary row malformed::\`enum ExecutionOperation bexDriftProbe\`" vocabulary_row_malformed
check "a vocabulary row without a pointer fails" 1 "::error title=Render client vocabulary row malformed::\`enum ExecutionOperation bexDriftProbe\`" vocabulary_row_no_pointer

# Types the reader cannot parse fail rather than passing on nothing.
mkdir -p "$sandbox/types-broken"
cp -R "$sandbox/vocabulary/." "$sandbox/types-broken/"
printf 'type Broken struct {\n\tField string `json:"field"`\n' >>"$sandbox/types-broken/sandboxes/sandboxes_gen.go"
types_broken() { sdk_types="$sandbox/types-broken" with_clients; }
check "types the reader cannot parse fail" 1 "::error title=Render client unreadable::could not read the enum values, fields and parameters of render-oss/sdk $sdk_tag's client" types_broken

# The committed ledger's rows have the shape the script reads.
committed_rows() {
  local rows
  rows="$(grep -E '^\| `(enum|field|parameter) ' "$client_vocabulary")" || true
  [[ -z "$rows" ]] || ! grep -vE '^\| `(enum|field|parameter) [A-Za-z0-9_.]+ [^ `]+` \| (served|omitted|non-goal) \| [^|]*[^ |][^|]* \|$' <<<"$rows"
}
check "the committed vocabulary rows are well formed" 0 "" committed_rows

check "Blueprint and webhook drift are both reported" 1 "Render webhook OpenAPI drift" \
  run_with "$sandbox/schema-added.json" "$sandbox/openapi-drift.json"

# Check, never update: a drifting run leaves the pin and fixture byte-identical.
pins_untouched() {
  run_with "$sandbox/schema-added.json" "$sandbox/openapi-drift.json" >/dev/null 2>&1 || true
  cmp -s "$pinned" "$root/lego/backend/internal/apps/schema/render.yaml.json" &&
    cmp -s "$fixture" "$root/docs/render-artifacts/fixtures/$(basename "$fixture")"
}
check "a drifting run leaves pin and fixture untouched" 0 "" pins_untouched

# A hand-edited pin fails on integrity, before any download, naming the action.
edited_pin() {
  rm -rf "$root"
  mkdir -p "$root/scripts" "$root/lego/backend/internal/apps/schema" "$root/lego/backend/internal/api/openapi" "$root/docs/render-artifacts/fixtures"
  cp "$script" "$root/scripts/render-schema-drift.sh"
  cp "$pinned_openapi" "$root/lego/backend/internal/api/openapi/render-public-api-1.json"
  jq '.title = "tampered"' "$pinned" >"$root/lego/backend/internal/apps/schema/render.yaml.json"
  cp "$fixture" "$root/docs/render-artifacts/fixtures/"
  RENDER_BLUEPRINT_SCHEMA_URL="file:///nonexistent" RENDER_OPENAPI_URL="file:///nonexistent" \
    "$root/scripts/render-schema-drift.sh"
}
check "hand-edited pin fails integrity" 1 "Render Blueprint pin integrity" edited_pin
check "hand-edited pin names the Go constant" 1 "RenderBlueprintSchemaSHA256" edited_pin

if ((failures > 0)); then
  echo "$failures test(s) failed" >&2
  exit 1
fi
echo "all render-schema-drift.sh tests passed"
