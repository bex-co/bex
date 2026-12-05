#!/usr/bin/env bash
# Unit tests for render-schema-drift.sh's failure modes (w1/m165 t004/t007).
# Network-free: Render's two published documents are served from file:// URLs,
# so what is under test is the script's own logic — integrity checking, the
# comparison, and whether each failure names its fault, its file and the action.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/render-schema-drift.sh"
pinned="$repo_root/lego/backend/internal/apps/schema/render.yaml.json"
fixture="$repo_root/docs/render-artifacts/fixtures/render-webhook-vocabulary-2026-11-02.json"
pinned_openapi="$repo_root/lego/backend/internal/api/openapi/render-public-api-1.json"
omissions="$repo_root/lego/backend/internal/api/render_operation_coverage_test.go"
cli_pin="$repo_root/lego/cli/UPSTREAM_RENDER_CLI.md"
client_ops="$repo_root/docs/render-artifacts/render-client-operations.md"
render_openapi_go="$repo_root/lego/backend/internal/api/render_openapi.go"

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
# (verbatim from render-oss/cli v2.40.0), so the parser is held to the real shape.
real_shape_operation="DELETE /sandboxes/{sandboxId}/ports/{port}"
grep -qxF "$real_shape_operation" "$sandbox/ledger-operations" || { echo "FAIL: $real_shape_operation has no row in $client_ops; pick another verbatim function" >&2; exit 1; }
{
  sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | grep -vxF "$real_shape_operation" | fake_client
  cat <<'GO'
// NewHideSandboxPortRequest constructs an http.Request for the HideSandboxPort method
func NewHideSandboxPortRequest(server string, sandboxId externalRef17.SandboxId, port int, params *HideSandboxPortParams) (*http.Request, error) {
	var err error

	var pathParam0 string

	pathParam0, err = runtime.StyleParamWithOptions("simple", false, "sandboxId", sandboxId, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationPath, Type: "string", Format: ""})
	if err != nil {
		return nil, err
	}

	var pathParam1 string

	pathParam1, err = runtime.StyleParamWithOptions("simple", false, "port", port, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationPath, Type: "integer", Format: ""})
	if err != nil {
		return nil, err
	}

	serverURL, err := url.Parse(server)
	if err != nil {
		return nil, err
	}

	operationPath := fmt.Sprintf("/sandboxes/%s/ports/%s", pathParam0, pathParam1)
	if operationPath[0] == '/' {
		operationPath = "." + operationPath
	}

	queryURL, err := serverURL.Parse(operationPath)
	if err != nil {
		return nil, err
	}

	if params != nil {
		queryValues := queryURL.Query()
		var rawQueryFragments []string

		if params.OwnerId != nil {

			if queryFrag, err := runtime.StyleParamWithOptions("form", true, "ownerId", *params.OwnerId, runtime.StyleParamOptions{ParamLocation: runtime.ParamLocationQuery, Type: "string", Format: ""}); err != nil {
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

	req, err := http.NewRequest(http.MethodDelete, queryURL.String(), nil)
	if err != nil {
		return nil, err
	}

	return req, nil
}
GO
} >"$sandbox/cli-client.go"
sort -u "$sandbox/spec-operations" "$sandbox/ledger-operations" | fake_client >"$sandbox/sdk-client.go"
jq -n '{tag_name: "python/v9.9.9"}' >"$sandbox/sdk-latest.json"
pinned_cli_version="$(sed -nE 's/^- \*\*Render release:\*\* `(v[0-9][0-9.]*)`.*/\1/p' "$cli_pin" | head -1)"

root="$sandbox/repo"
run_with() { # run_with <upstream-schema-file> <upstream-openapi-file> [upstream-cli-release-file]
  # A case swaps one input with cli_client, sdk_client, ledger or pinned_spec.
  rm -rf "$root"
  mkdir -p "$root/scripts" "$root/lego/backend/internal/apps/schema" "$root/lego/backend/internal/api/openapi" "$root/docs/render-artifacts/fixtures" "$root/lego/cli"
  cp "$script" "$root/scripts/render-schema-drift.sh"
  cp "$pinned" "$root/lego/backend/internal/apps/schema/render.yaml.json"
  # The pinned OpenAPI is the same baseline the matching upstream serves, so
  # only a case's deliberate mutation differs.
  cp "${pinned_spec:-$sandbox/openapi.json}" "$root/lego/backend/internal/api/openapi/render-public-api-1.json"
  cp "$omissions" "$render_openapi_go" "$root/lego/backend/internal/api/"
  cp "$cli_pin" "$root/lego/cli/"
  cp "$fixture" "$root/docs/render-artifacts/fixtures/"
  cp "${ledger:-$client_ops}" "$root/docs/render-artifacts/render-client-operations.md"
  RENDER_BLUEPRINT_SCHEMA_URL="file://$1" RENDER_OPENAPI_URL="file://$2" RENDER_CLI_LATEST_URL="file://${3:-$sandbox/cli-latest.json}" \
    RENDER_CLI_CLIENT_URL="file://${cli_client:-$sandbox/cli-client.go}" RENDER_SDK_CLIENT_URL="file://${sdk_client:-$sandbox/sdk-client.go}" \
    RENDER_SDK_LATEST_URL="file://$sandbox/sdk-latest.json" "$root/scripts/render-schema-drift.sh"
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
check "webhook enum drift fails and names the fixture" 1 "render-webhook-vocabulary-2026-11-02.json" \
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

# Render CLI release drift (w3/m303).
check "an older upstream CLI release passes" 0 "is the latest upstream release" \
  run_with "$pinned" "$sandbox/openapi.json"
check "a newer CLI release fails" 1 "::error title=Render CLI release drift::render-oss/cli v99.0.0 is newer than bex's pin" \
  run_with "$pinned" "$sandbox/openapi.json" "$sandbox/cli-newer.json"

# Render's generated clients (w22/027): every operation a client sends outside
# the pinned OpenAPI has a row, and renderCLIOperationsOutsideSpec follows the
# pinned CLI's client.
with_clients() { # with_clients: matching pins, with any of cli_client, sdk_client, ledger or pinned_spec swapped
  run_with "$pinned" "$sandbox/openapi.json"
}
check "matching clients pass and list each client-only operation" 0 "  served    POST /blueprints  (render-oss/cli $pinned_cli_version" with_clients
check "the run log names an omitted operation and its clients" 0 "  omitted   POST /hosted-repos/{hostedRepoId}/git-credentials  (render-oss/cli $pinned_cli_version, render-oss/sdk python/v9.9.9)" with_clients
check "the verbatim oapi-codegen function is read" 0 "  omitted   $real_shape_operation  (render-oss/cli $pinned_cli_version, render-oss/sdk python/v9.9.9)" with_clients

# An operation a client sends that is in neither the OpenAPI nor the ledger,
# the way Hosted Git reached SDK v1.10.0: the failure names the client.
{ cat "$sandbox/sdk-client.go"; echo "POST /bex-client-probe/{probeId}" | fake_client; } >"$sandbox/sdk-unknown.go"
{ cat "$sandbox/cli-client.go"; echo "GET /bex-client-probe" | fake_client; } >"$sandbox/cli-unknown.go"
sdk_unknown() { sdk_client="$sandbox/sdk-unknown.go" with_clients; }
cli_unknown() { cli_client="$sandbox/cli-unknown.go" with_clients; }
check "an operation only the SDK's client sends fails" 1 "::error title=Render client-only operation::POST /bex-client-probe/{probeId} is sent by render-oss/sdk python/v9.9.9's client" sdk_unknown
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
check "an unreadable client fails" 1 "::error title=Render client unreadable::render-oss/sdk python/v9.9.9's client" client_empty
client_missing() { cli_client="$sandbox/nonexistent.go" with_clients; }
check "a client that cannot be downloaded fails" 1 "::error title=Render client unreadable::could not download render-oss/cli" client_missing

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
