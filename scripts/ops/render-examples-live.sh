#!/usr/bin/env bash
# Deploy one of Render's own render-examples Blueprints unchanged into a bex
# workspace — or, with --guide, create a single service from a no-Blueprint
# Render guide's settings through POST /v1/services (w6/m718) — check it the
# way its README or Render guide says, print one result line, and delete
# everything the run created (w6/m644).
#
#   BEX_API_URL=https://api.bex.co BEX_API_TOKEN=<API key> \
#     bash scripts/ops/render-examples-live.sh [--guide] [--keep] [--timeout MINUTES] \
#       [--values FILE] [--value <service>:<KEY>=<value>]... <repo>
#
# <repo> is a github.com/render-examples repository name (or its URL). Without
# --guide, the Blueprint is created from the repository, as Render's Deploy to
# Render button does (POST /v1/blueprints with source.repo, then approve the
# planned sync), and named render-examples-live-<repo>. With --guide, a single
# service is created from the guide table (or RENDER_EXAMPLES_LIVE_GUIDE_SPEC)
# using Render's POST /v1/services schema, provisioning and cleaning up any
# companion Postgres or Key Value store the guide asks for. BEX_OWNER_ID picks
# the workspace when the key can reach more than one. Results and the template
# list live in docs/render-artifacts/render-examples-live.md.
#
# A template's `sync: false` variables are asked for as Render's Deploy to
# Render form asks for them (w6/m654): the plan lists them in
# requiredManualEnvVars, and the approval answers each one in manualEnvVars.
# --value gives one, named by the service the file declares it on; --values
# reads lines of the same form from FILE (blank and # lines skipped), which
# keeps a real secret out of argv. A later value for the same service and key
# wins. A value the plan does not ask for is not sent, and a run that leaves
# one unanswered stops at stage plan naming it, before anything is approved.
# No value is ever printed: every value of four or more characters is masked
# as [value] in the output, even in an app's own log line.
#
# Output is one line, `<repo> <outcome> <stage> <detail>`:
#   outcome  live | failed | timeout
#   stage    validate | plan | apply | build | pre-deploy | deploy | provision |
#            check (failed or timed out there), or - when live
#   detail   the first error line, passed through scripts/ops/lib/public_log.py so
#            ids and onbex.co hostnames are hashed
# then cleanup lines. Exit 0 when live, 1 when failed or timed out, 2 for usage
# or credential problems, 3 when cleanup left a resource behind.
#
# The plan must create every resource it names: a plan that would adopt or
# change an existing resource is refused before approval, so the run can never
# delete something it did not create. Cleanup runs on every exit (trap) and
# deletes the Blueprint's resources, any project it created, and the Blueprint,
# then confirms each is gone. --keep leaves a failed run's resources up for
# triage and prints the ids to delete by hand. Nothing is written but stdout.
set -euo pipefail

usage() {
  sed -n '2,/^set -euo pipefail/{ /^set -euo pipefail/d; s/^# \{0,1\}//; p; }' "$0" >&2
  exit 2
}

keep=0
guide=0
timeout_min="${RENDER_EXAMPLES_LIVE_TIMEOUT_MIN:-60}"
repo=""
value_sources=() # "value <spec>" and "values <file>", in the order given
while [ $# -gt 0 ]; do
  case "$1" in
    --guide) guide=1 ;;
    --keep) keep=1 ;;
    --timeout)
      [ $# -ge 2 ] && [[ "$2" =~ ^[1-9][0-9]*$ ]] || usage
      timeout_min="$2"
      shift
      ;;
    --value | --values)
      [ $# -ge 2 ] || usage
      value_sources+=("${1#--} $2")
      shift
      ;;
    -h | --help) usage ;;
    -*) usage ;;
    *)
      [ -z "$repo" ] || usage
      repo="$1"
      ;;
  esac
  shift
done
[ -n "$repo" ] || usage
repo="${repo%.git}"
repo="${repo%/}"
repo="${repo##*/}"
[[ "$repo" =~ ^[A-Za-z0-9._-]+$ ]] || usage
: "${BEX_API_URL:?set BEX_API_URL to the bex-api base URL, e.g. https://api.bex.co}"
: "${BEX_API_TOKEN:?set BEX_API_TOKEN to an API key for the workspace}"

api_url="${BEX_API_URL%/}"
poll="${RENDER_EXAMPLES_LIVE_POLL_SECONDS:-15}"
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
name="render-examples-live-$repo"

# --- API helpers -----------------------------------------------------------
# api METHOD PATH [BODY]: the answer's body goes to $tmp/body and its HTTP code
# to $status (000 when the request failed). The key reaches curl on stdin, never
# in argv. A BODY of @FILE is read from FILE, which keeps values out of argv.
#
# A bearer lives 15 minutes (Hydra's access-token TTL), and a run can last an
# hour (w22/m1225). Given the API key it was exchanged from
# (BEX_CANARY_API_KEY, <key-id>:<key-secret>, which the weekly runner passes
# on), a request answered 401 mints a new bearer through lib/canary-api.sh and
# is sent once more. A run given only BEX_API_TOKEN cannot renew it. $refused
# is the code of a request the API still refused (401 or 403), else empty, and
# $was_refused the last such code until it is reset.
status=000
refused=""
was_refused=""
send() {
  local args=(--silent --show-error --max-time 60 -X "$1" -o "$tmp/body" -w '%{http_code}' -K -)
  [ $# -lt 3 ] || args+=(-H 'Content-Type: application/json' --data "$3")
  : >"$tmp/body"
  status="$(printf 'header = "Authorization: Bearer %s"\nheader = "User-Agent: render-examples-live"\n' "$BEX_API_TOKEN" |
    curl "${args[@]}" "$api_url$2" 2>"$tmp/curl.err")" || status=000
}
renewable=1
renew_bearer() {
  local key="${BEX_CANARY_API_KEY:-}"
  [ "$renewable" = 1 ] && [ "${key#*:}" != "$key" ] || return 1
  # shellcheck source=scripts/ops/lib/canary-api.sh
  . "$here/lib/canary-api.sh"
  mkdir -p "$tmp/auth"
  # A key that no longer exchanges is not tried again.
  canary_login "$tmp/auth" || {
    renewable=0
    return 1
  }
  BEX_API_TOKEN="$(canary_bearer)"
  rm -f -- "$CANARY_HDR_FILE"
}
api() {
  send "$@"
  if [ "$status" = 401 ] && renew_bearer; then
    send "$@"
    # A bearer refused as soon as it was issued is not the bearer's age.
    [ "$status" != 401 ] || renewable=0
  fi
  case "$status" in 401 | 403) refused="$status" was_refused="$status" ;; *) refused="" ;; esac
}
# refusal [CODE]: what a refused request is reported as, never a deploy's state.
refusal() { echo "the API refused the bearer (HTTP ${1:-$refused})"; }
# body FILTER: an answer that is not JSON (an edge's error page) reads as empty,
# so the caller's status logic decides instead of jq's exit ending the run.
body() { jq -r "$@" "$tmp/body" 2>/dev/null || true; }
# error_text: the API's message, or the start of the body.
error_text() { body '.message // .error // empty' | head -n1 | grep . || head -c 200 "$tmp/body"; }
q() { jq -rn --arg v "$1" '$v|@uri'; }

has_values=0
mask_values() {
  # Every given value of four or more characters becomes [value], longest first.
  if [ "$has_values" = 1 ]; then
    jq -Rr --slurpfile v "$tmp/values.json" \
      'reduce ([$v[0][].value | select(length >= 4)] | unique | sort_by(-length) | .[]) as $x (.; split($x) | join("[value]"))'
  else
    cat
  fi
}

redact() {
  # One line, no ANSI escapes, no given value, ids and tenant hostnames hashed.
  local line
  line="$(printf '%s' "$1" | mask_values | sed $'s/\x1b\\[[0-9;]*[A-Za-z]//g' | tr '\r\n\t' '   ' | sed 's/  */ /g; s/^ //; s/ $//' | cut -c1-240)"
  if [ -f "$here/lib/public_log.py" ]; then
    printf '%s\n' "$line" | python3 "$here/lib/public_log.py" 2>/dev/null || printf '%s\n' "$line"
  else
    printf '%s\n' "$line"
  fi
}

outcome=""
result() {
  # result OUTCOME STAGE DETAIL: print the one result line, once.
  [ -z "$outcome" ] || return 0
  outcome="$1"
  printf '%s %s %s %s\n' "$repo" "$1" "$2" "$(redact "${3:--}")"
}
fail() { result failed "$@"; exit 1; }

now() { date +%s; }
# RENDER_EXAMPLES_LIVE_TIMEOUT_SECONDS overrides --timeout (the self-test uses it).
timeout_s="${RENDER_EXAMPLES_LIVE_TIMEOUT_SECONDS:-$((timeout_min * 60))}"
deadline=$(($(now) + timeout_s))

# --- cleanup ---------------------------------------------------------------
bp_id=""
peer_id=""      # the peer worker this run created for its peer checks
resources=()    # "<id> <type> <name>" lines from the Blueprint
projects_before=""
projects=()     # project ids this run created

refresh_resources() {
  [ -n "$bp_id" ] || return 0
  api GET "/v1/blueprints/$bp_id?ownerId=$owner"
  [ "$status" = 200 ] || return 0
  local line
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    case " ${resources[*]-} " in *" ${line%% *} "*) continue ;; esac
    resources+=("$line")
  done < <(body '.resources[]? | "\(.id) \(.type) \(.name)"')
}

resource_path() {
  case "$1" in
    srv-* | crn-*) echo "/v1/services/$1" ;;
    dpg-*) echo "/v1/postgres/$1" ;;
    red-*) echo "/v1/key-value/$1" ;;
    evg-*) echo "/v1/env-groups/$1" ;;
    prj-*) echo "/v1/projects/$1" ;;
    *) return 1 ;;
  esac
}

cleanup() {
  local rc=$? id path left=() line deadline_gone
  trap - EXIT
  set +e
  if [ "$outcome" = usage ]; then
    rm -rf "$tmp"
    exit 2
  fi
  [ -n "$outcome" ] || result failed "${stage:-validate}" "the run stopped before a result (exit $rc)"
  was_refused=""
  refresh_resources
  local ids=()
  for line in "${resources[@]-}"; do [ -n "$line" ] && ids+=("${line%% *}"); done
  [ -z "$peer_id" ] || ids+=("$peer_id")
  if [ "$keep" = 1 ] && [ "$outcome" != live ] && { [ -n "$bp_id" ] || [ ${#ids[@]} -gt 0 ]; }; then
    echo "cleanup: kept for triage, delete by hand: ${bp_id:+Blueprint $bp_id }${ids[*]-}${projects[0]:+ ${projects[*]}}"
    rm -rf "$tmp"
    exit 1
  fi
  for id in "${ids[@]-}"; do
    [ -n "$id" ] || continue
    path="$(resource_path "$id")" || continue
    api DELETE "$path"
  done
  if [ -n "$bp_id" ]; then
    api DELETE "/v1/blueprints/$bp_id?ownerId=$owner"
  fi
  # A project can be deleted once its resources are gone.
  for id in "${projects[@]-}"; do [ -n "$id" ] && api DELETE "/v1/projects/$id"; done
  deadline_gone=$(($(now) + ${RENDER_EXAMPLES_LIVE_CLEANUP_SECONDS:-600}))
  for id in "${ids[@]-}" "${projects[@]-}"; do
    [ -n "$id" ] || continue
    path="$(resource_path "$id")" || continue
    while :; do
      api GET "$path"
      [ "$status" = 404 ] && break
      if [ -n "$refused" ]; then
        left+=("$id")
        break
      fi
      if [ "$(now)" -ge "$deadline_gone" ]; then
        left+=("$id")
        break
      fi
      # A project refuses deletion while it still holds a resource; ask again.
      case "$id" in prj-*) api DELETE "$path" ;; esac
      sleep "$poll"
    done
  done
  if [ -n "$bp_id" ]; then
    api GET "/v1/blueprints/$bp_id?ownerId=$owner"
    [ "$status" = 404 ] || left+=("$bp_id")
  fi
  rm -rf "$tmp"
  if [ ${#left[@]} -gt 0 ]; then
    echo "cleanup: LEFT ${left[*]} — ${was_refused:+$(refusal "$was_refused"); }delete by hand"
    exit 3
  fi
  if [ -n "$bp_id" ]; then
    echo "cleanup: ok, deleted the Blueprint and ${#ids[@]} resource(s)${projects[0]:+ and ${#projects[@]} project(s)}"
  elif [ ${#ids[@]} -gt 0 ]; then
    echo "cleanup: ok, deleted ${#ids[@]} resource(s)"
  fi
  [ "$outcome" = live ] && exit 0
  exit 1
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# --- the values the plan may ask for ---------------------------------------
# Each value is written to $tmp/values.json as {service, key, value}. printf is
# a builtin, so a value never reaches any command's argv, and an error names
# where the bad entry is, never what it holds.
usage_err() {
  outcome=usage
  echo "error: $*" >&2
  exit 2
}
add_value() {
  # add_value SPEC WHERE
  local left
  [[ "$1" == *=* ]] || usage_err "$2 is not <service>:<KEY>=<value>"
  left="${1%%=*}"
  [[ "$left" == ?*:* && "${left##*:}" =~ ^[A-Za-z_][A-Za-z0-9_.-]*$ ]] || usage_err "$2 is not <service>:<KEY>=<value>"
  printf '%s\0%s\0%s\0' "${left%:*}" "${left##*:}" "${1#*=}" >>"$tmp/values.raw"
}
if [ "$guide" = 1 ] && [ ${#value_sources[@]} -gt 0 ]; then
  usage_err "--guide cannot be combined with --value or --values"
fi
for source in "${value_sources[@]-}"; do
  case "$source" in
    "value "*) add_value "${source#value }" "a --value" ;;
    "values "*)
      file="${source#values }"
      [ -f "$file" ] && [ -r "$file" ] || usage_err "cannot read --values $file"
      n=0
      while IFS= read -r spec || [ -n "$spec" ]; do
        n=$((n + 1))
        spec="${spec%$'\r'}"
        [[ "$spec" =~ ^[[:space:]]*(#|$) ]] || add_value "$spec" "line $n of $file"
      done <"$file"
      ;;
  esac
done
if [ -s "$tmp/values.raw" ]; then
  jq -Rs 'split("\u0000") | [range(0; length - 1; 3) as $i | {service: .[$i], key: .[$i + 1], value: .[$i + 2]}]' \
    "$tmp/values.raw" >"$tmp/values.json"
  has_values=1
else
  echo '[]' >"$tmp/values.json"
fi

# --- guide rows (w6/m718) --------------------------------------------------
# Settings taken verbatim from each no-Blueprint repository's Render guide or
# README (docs/render-artifacts/render-examples-live.md). Each entry is a JSON
# object validated before any API call and turned into a pure Render
# POST /v1/services body (no bex-only fields). RENDER_EXAMPLES_LIVE_GUIDE_SPEC
# replaces the table's entry (the self-test uses it).
guide_for() {
  local phx_secret='bex-placeholder-not-a-secret-key-base-repeated-to-64-bytes-00000'
  local laravel_key='base64:YmV4LXBsYWNlaG9sZGVyLWtleS1ub3QtYS1zZWNyZXQ='
  case "$1" in
    actix_todo)
      echo '{"type":"web_service","branch":"main","runtime":"rust","buildCommand":"./build.sh","startCommand":"cargo run --release","plan":"starter","companion":{"kind":"postgres","wire":"DATABASE_URL"}}'
      ;;
    rocket-rust-hello-world)
      echo '{"type":"web_service","branch":"main","runtime":"rust","buildCommand":"cargo build --release","startCommand":"cargo run --release","plan":"starter"}'
      ;;
    rust-graphql)
      echo '{"type":"web_service","branch":"master","runtime":"rust","buildCommand":"cargo build --release","startCommand":"cargo run --release","plan":"starter"}'
      ;;
    elixir_cluster)
      printf '{"type":"web_service","branch":"main","runtime":"elixir","buildCommand":"./build.sh","startCommand":"_build/prod/rel/elixir_cluster_demo/bin/elixir_cluster_demo start","plan":"starter","envVars":[{"key":"SECRET_KEY_BASE","value":"%s"}]}\n' "$phx_secret"
      ;;
    phoenix_hello)
      printf '{"type":"web_service","branch":"master","runtime":"elixir","buildCommand":"./build.sh","startCommand":"_build/prod/rel/phoenix_hello/bin/server","plan":"starter","envVars":[{"key":"SECRET_KEY_BASE","value":"%s"}]}\n' "$phx_secret"
      ;;
    phoenix-distillery)
      printf '{"type":"web_service","branch":"master","runtime":"elixir","buildCommand":"./build.sh","startCommand":"./_render/bin/phoenix_distillery foreground","plan":"starter","envVars":[{"key":"SECRET_KEY_BASE","value":"%s"}],"companion":{"kind":"postgres","wire":"DATABASE_URL"}}\n' "$phx_secret"
      ;;
    beego-WebIM)
      echo '{"type":"web_service","branch":"master","runtime":"go","buildCommand":"go build -o app","startCommand":"./app","plan":"starter"}'
      ;;
    go-gin-web-server)
      echo '{"type":"web_service","branch":"main","runtime":"go","buildCommand":"go build -tags netgo -ldflags '\''-s -w'\'' -o app","startCommand":"./app","plan":"starter"}'
      ;;
    express-hello-world-typescript)
      echo '{"type":"web_service","branch":"master","runtime":"node","buildCommand":"yarn; yarn build","startCommand":"yarn start","plan":"starter"}'
      ;;
    hapi-quick-start)
      echo '{"type":"web_service","branch":"master","runtime":"node","buildCommand":"npm install","startCommand":"node server.js","plan":"starter"}'
      ;;
    remix)
      echo '{"type":"web_service","branch":"main","runtime":"node","buildCommand":"npm ci --production=false && npm run build && npm prune --production","startCommand":"npm start","plan":"free"}'
      ;;
    rendertron)
      echo '{"type":"web_service","branch":"main","runtime":"node","buildCommand":"npm install && npm run build","startCommand":"npm run start","plan":"starter"}'
      ;;
    flask-hello-world)
      echo '{"type":"web_service","branch":"main","runtime":"python","buildCommand":"pip install -r requirements.txt","startCommand":"gunicorn app:app","plan":"starter"}'
      ;;
    deno)
      echo '{"type":"web_service","branch":"main","runtime":"docker","plan":"free"}'
      ;;
    fastai-v3)
      echo '{"type":"web_service","branch":"main","runtime":"docker","plan":"starter"}'
      ;;
    fathom-analytics)
      echo '{"type":"web_service","branch":"master","runtime":"docker","plan":"starter","companion":{"kind":"postgres","databaseName":"fathom","databaseUser":"fathom","wire":"fathom.env"}}'
      ;;
    gotify-server)
      echo '{"type":"web_service","branch":"master","runtime":"docker","plan":"starter","companion":{"kind":"postgres","databaseName":"gotify","databaseUser":"gotify","wire":"GOTIFY_DATABASE_CONNECTION"}}'
      ;;
    php-laravel-docker)
      printf '{"type":"web_service","branch":"main","runtime":"docker","plan":"starter","envVars":[{"key":"DB_CONNECTION","value":"pgsql"},{"key":"APP_KEY","value":"%s"}],"companion":{"kind":"postgres","wire":"DATABASE_URL"}}\n' "$laravel_key"
      ;;
    vapor)
      echo '{"type":"web_service","branch":"main","runtime":"docker","plan":"starter"}'
      ;;
    webdis)
      echo '{"type":"web_service","branch":"master","runtime":"docker","plan":"starter","companion":{"kind":"key_value","wire":"REDIS_HOST_PORT"}}'
      ;;
    create-react-app)
      echo '{"type":"static_site","branch":"master","buildCommand":"yarn; yarn build","publishPath":"build"}'
      ;;
    docusaurus)
      echo '{"type":"static_site","branch":"master","buildCommand":"npm install && npm run build","publishPath":"./build"}'
      ;;
    gatsby-starter-default)
      echo '{"type":"static_site","branch":"master","buildCommand":"gatsby build","publishPath":"public"}'
      ;;
    hugo-quick-start)
      echo '{"type":"static_site","branch":"main","buildCommand":"hugo --gc --minify","publishPath":"public"}'
      ;;
    jekyll)
      echo '{"type":"static_site","branch":"master","buildCommand":"bundle exec jekyll build","publishPath":"_site"}'
      ;;
    pagecrypt)
      echo '{"type":"static_site","branch":"main","buildCommand":"yarn && yarn run build","publishPath":"dist","envVars":[{"key":"PASSWORD","value":"bex-placeholder-pw"}]}'
      ;;
    vue-hello-world)
      echo '{"type":"static_site","branch":"main","buildCommand":"yarn; yarn build","publishPath":"dist"}'
      ;;
    ruby-cron-job)
      echo '{"type":"cron_job","branch":"master","runtime":"ruby","buildCommand":"bundle install","startCommand":"bundle exec ruby main.rb","schedule":"*/5 * * * *","plan":"starter"}'
      ;;
  esac
}

guide_checks_for() {
  case "$1" in
    actix_todo) echo "http $name / Actix Todo Example" ;;
    rocket-rust-hello-world) printf '%s\n' "http $name / Hi!" "http $name /hello/world Hello, world!" ;;
    rust-graphql)
      printf '%s\n' "http $name / GraphQL Playground" \
        "post $name /graphql {\"query\":\"{human(id:\\\"1002\\\"){name}}\"} Han Solo"
      ;;
    elixir_cluster) echo "http $name / Distributed Elixir Cluster with libcluster" ;;
    phoenix_hello) echo "http $name / Phoenix Framework" ;;
    phoenix-distillery) echo "http $name / Welcome to Phoenix!" ;;
    beego-WebIM) echo "http $name / Welcome to chat" ;;
    go-gin-web-server) echo "http $name /room/hn Server-Sent Events. Room \"hn\"" ;;
    express-hello-world-typescript) echo "http $name / Hello from Render!" ;;
    hapi-quick-start) echo "http $name / Hello, world!" ;;
    remix) echo "http $name / Welcome to Remix" ;;
    rendertron) printf '%s\n' "http $name /_ah/health OK" "http $name / <title>Rendertron</title>" ;;
    flask-hello-world) echo "http $name / Hello, World!" ;;
    deno) echo "http $name / Hello from Deno!" ;;
    fastai-v3) echo "http $name / Classify Bear Images" ;;
    fathom-analytics) echo "http $name / Fathom" ;;
    gotify-server) echo "http $name /health \"health\":\"green\"" ;;
    php-laravel-docker) echo "http $name / <title>Laravel</title>" ;;
    vapor) echo "http $name /ping 123" ;;
    webdis) printf '%s\n' "http $name /SET/hello/world OK" "http $name /GET/hello \"world\"" ;;
    create-react-app) echo "http $name / <title>React App</title>" ;;
    docusaurus) echo "http $name / Docusaurus Example" ;;
    gatsby-starter-default) echo "http $name / Hi people" ;;
    hugo-quick-start) echo "http $name / Deploy Hugo on Render" ;;
    jekyll) echo "http $name / Jekyll on Render" ;;
    pagecrypt) echo "http $name / password" ;;
    vue-hello-world) echo "http $name / <title>vue-hello-world</title>" ;;
    ruby-cron-job) printf '%s\n' "cron $name" "log $name Hello World from Render!" ;;
  esac
}

# validate_guide_spec JSON: checks required settings for the row's service type
# before any API request is made.
validate_guide_spec() {
  local err
  err="$(printf '%s' "$1" | jq -r '
    def ne: (. // "") | type == "string" and length > 0;
    if type != "object" then "guide spec must be a JSON object"
    elif ((.type // "") as $t | ["web_service","private_service","background_worker","cron_job","static_site"] | index($t)) == null then
      "guide row missing or invalid type"
    elif .type == "static_site" then
      if (.publishPath | ne) | not then "static_site guide row requires publishPath"
      elif (.runtime | ne) or (.plan | ne) or (.startCommand | ne) or (.schedule | ne) then
        "static_site guide row cannot set runtime, plan, startCommand, or schedule"
      else "" end
    else
      if (.runtime | ne) | not then "\(.type) guide row requires runtime"
      elif (.plan | ne) | not then "\(.type) guide row requires plan"
      elif .type == "cron_job" and ((.schedule | ne) | not) then "cron_job guide row requires schedule"
      elif (.runtime != "docker" and .runtime != "image") and (((.buildCommand | ne) | not) or ((.startCommand | ne) | not)) then
        "native \(.type) guide row requires buildCommand and startCommand"
      else "" end
    end
  ' 2>/dev/null)" || usage_err "invalid guide spec JSON for $repo"
  [ -z "$err" ] || usage_err "$repo: $err"
}

# build_guide_body SPEC EXTRA_ENV_JSON EXTRA_SECRET_FILES_JSON: emits a pure
# Render POST /v1/services request body with no bex-only fields.
build_guide_body() {
  # shellcheck disable=SC2016 # jq variables
  printf '%s' "$1" | jq -c \
    --arg name "$name" \
    --arg owner "$owner" \
    --arg repo "https://github.com/render-examples/$repo" \
    --argjson extra_env "$2" \
    --argjson extra_secrets "$3" '
    def ne: (. // "") | type == "string" and length > 0;
    ((.envVars // []) + $extra_env) as $env
    | ((.secretFiles // []) + $extra_secrets) as $secrets
    | (
        if .type == "static_site" then
          {publishPath: .publishPath}
          + (if (.buildCommand | ne) then {buildCommand: .buildCommand} else {} end)
        else
          {runtime: .runtime, plan: .plan}
          + (if .type == "cron_job" then {schedule: .schedule} else {} end)
          + (if (.buildCommand | ne) or (.startCommand | ne) then
              {envSpecificDetails: (
                (if (.buildCommand | ne) then {buildCommand: .buildCommand} else {} end)
                + (if (.startCommand | ne) then {startCommand: .startCommand} else {} end)
              )}
            else {} end)
        end
      ) as $details
    | {type: .type, name: $name, ownerId: $owner, repo: $repo, autoDeploy: "no", serviceDetails: $details}
      + (if (.branch | ne) then {branch: .branch} else {} end)
      + (if (.rootDir | ne) then {rootDir: .rootDir} else {} end)
      + (if ($env | length) > 0 then {envVars: $env} else {} end)
      + (if ($secrets | length) > 0 then {secretFiles: $secrets} else {} end)
  '
}

guide_spec=""
if [ "$guide" = 1 ]; then
  guide_spec="${RENDER_EXAMPLES_LIVE_GUIDE_SPEC:-$(guide_for "$repo")}"
  [ -n "$guide_spec" ] || usage_err "no guide settings recorded for $repo"
  validate_guide_spec "$guide_spec"
fi

# --- the workspace ---------------------------------------------------------
owner="${BEX_OWNER_ID:-}"
if [ -z "$owner" ]; then
  api GET "/v1/owners?limit=100"
  [ "$status" = 200 ] || usage_err "GET /v1/owners answered $status: $(error_text)"
  [ "$(body 'length')" = 1 ] || usage_err "the key reaches $(body 'length') workspaces; set BEX_OWNER_ID"
  owner="$(body '.[0].owner.id')"
fi

# --- checks ----------------------------------------------------------------
# What each template's README or Render guide says to look for, one per line:
#   http <service> <path> [text]   GET https://<service URL><path> answers 2xx
#                                  and its body contains text
#   post <service> <path> <json> <text>
#                                  the same for a POST with a JSON body
#   status <service> <path> <code> [text]
#                                  GET answers exactly code and its body
#                                  contains text: a refusal the README
#                                  promises, such as 401 without a token
#   header <service> <path> <name> <text>
#                                  GET answers 2xx and its <name> header (any
#                                  case) contains text: a render.yaml headers
#                                  rule took effect
#   log <service> <text>           the service's app log shows text
#   cron <service>                 a triggered run ends successful
#   ran <service> <text>           a triggered run ends, successful or not,
#                                  and the service's app log shows text: a
#                                  cron job whose run needs the third-party
#                                  credential a placeholder stands in for, so
#                                  the check is that it started and read its
#                                  values
#   peer <service> [<protocol>:]<port>[/<path>] [text]
#                                  a peer in the same workspace connects to the
#                                  private service's internal host on port, and
#                                  its answer contains text (any answer when
#                                  there is none). The peer is one background
#                                  worker for the run's peer checks,
#                                  render-examples-live-peer-<repo> (busybox),
#                                  deleted with the rest. It sends, by
#                                  protocol: mysql nothing (MySQL greets
#                                  first), postgres an SSLRequest, redis PING,
#                                  mongodb isMaster, http GET <path> HTTP/1.0,
#                                  and logs the answer's printable bytes. The
#                                  protocol defaults by port: 3306 mysql, 5432
#                                  postgres, 6379 redis, 27017 mongodb, any
#                                  other http
#   addr <service> <port>          the private service's internal address
#                                  names the port its first deploy detected:
#                                  only for a port whose protocol the peer
#                                  cannot open in one command
# A template not listed gets the default: every web service answers 2xx on /.
# RENDER_EXAMPLES_LIVE_CHECKS (lines in the same form) replaces the table's
# entry, to try a template with checks of your own. A line of any other kind
# fails the run at stage check, so a misspelt check never passes unread.
checks_for() {
  case "$1" in
    express-hello-world) echo 'http express-hello-world / Hello from Render!' ;;
    fastapi) echo 'http fastapi-example / {"message":"Hello World"}' ;;
    go-web-server) echo 'http go / Hello from Render!' ;;
    django) echo 'http mysite / Hello Django on Render!' ;;
    rails-7) echo 'http myrailssite / Hello Rails on Render!' ;;
    sidekiq) printf '%s\n' 'http sinatra-web / Sinatra + Sidekiq Example' 'log sidekiq-worker Starting processing' ;;
    celery) printf '%s\n' 'http app / Asynchronous addition using Celery!' 'http flower / Flower' 'log celery-worker ready.' ;;
    ioredis) echo 'log ioredis-worker Result for key animal: cat' ;;
    webhook-playground) printf '%s\n' 'http webhook-playground / Webhook Playground' 'cron webhook-playground-cleanup' ;;
    clickhouse) echo 'peer clickhouse 8123 Ok.' ;;
    pg_pinecone_render) echo 'peer pg-pinecone 5432' ;;
    n8n) echo 'http n8n-service /healthz ok' ;;
    umami) printf '%s\n' 'http umami /api/heartbeat' 'post umami /api/auth/login {"username":"admin","password":"umami"} token' ;;
    bun-docker) echo 'http bun / Welcome to Bun!' ;;
    strapi-sqlite) echo 'http strapi /_health' ;;
    redwoodjs) printf '%s\n' 'http redwoodjs-web /' 'http redwoodjs-api /graphql/health' ;;
    vuepress) echo 'http vuepress-example / Hello Vuepress' ;;
    postgrest) echo 'http postgrest / swagger' ;;
    minio) printf '%s\n' 'http minio-server /minio/health/live' 'http minio-console / MinIO' ;;
    wordpress) echo 'http wordpress /wp-admin/install.php WordPress' ;;
    ackee) printf '%s\n' 'http ackee / <title>Ackee</title>' 'peer ackee-mongodb 27017 ismaster' ;;
    adminer) echo 'http adminer / Login - Adminer' ;;
    astro-ssr) printf '%s\n' 'http astro-ssr / It works.' 'http astro-ssr /api/hello?name=Astro Hello, Astro!' ;;
    blitzjs) echo 'http blitzapp / Your app is ready, including user sign-up and log-in.' ;;
    crawl4ai-url-to-markdown)
      printf '%s\n' 'http url-to-markdown /health "status":"healthy"' 'http url-to-markdown / <title>URL to Markdown</title>' \
        'post url-to-markdown /crawl {"url":"https://example.com"} Example Domain'
      ;;
    elasticsearch) echo 'peer elasticsearch 9200 You Know, for Search' ;;
    elysiajs-hello-world) echo 'http elysiajs-hello-world / Hello Elysia' ;;
    fastapi-uv) printf '%s\n' 'http fastapi-uv / {"message":"Hello World"}' 'http fastapi-uv /?name=Render {"message":"Hello Render"}' ;;
    fastify-hello-world) echo 'http fastify-hello-world-example / Hello from Render using Fastify!' ;;
    ghost) printf '%s\n' 'http ghost / <meta name="generator" content="Ghost 5.14"' 'peer mysql 3306 8.0.24' ;;
    gitpod-openvscode-server) echo 'http gitpod-openvscode-server-example / vscode-workbench-web-configuration' ;;
    hasura-graphql-metadata-db-only) printf '%s\n' 'http hasura /healthz OK' 'http hasura /v1/version v2.0.2' ;;
    hasura-graphql) echo 'http hasura /healthz OK' ;;
    langfuse4-template)
      printf '%s\n' 'http langfuse /api/public/health "status":"OK"' 'http langfuse-minio /minio/health/live' \
        'log langfuse-worker Listening: http://' 'peer langfuse-clickhouse 8123/ping Ok.'
      ;;
    matomo) printf '%s\n' 'http matomo / Matomo is libre software' 'peer mysql-matomo 3306 mysql_native_password' ;;
    mattermost) printf '%s\n' 'http mattermost /api/v4/system/ping "status":"OK"' 'peer mattermost-minio 9000/minio/health/live HTTP/1.1 200 OK' ;;
    mcp-server-python | mcp-server-typescript) echo 'http my-mcp-server /health {"status":"ok"}' ;;
    metabase) echo 'http metabase /api/health {"status":"ok"}' ;;
    mongodb) echo 'peer mongodb 27017 maxWireVersion' ;;
    multi-environments-blueprint)
      printf '%s\n' 'http portal-web-env-demo / "environment":"production"' 'http portal-web-env-demo-staging / "environment":"staging"' \
        'cron nightly-jobs' 'log nightly-jobs Nightly tasks completed successfully'
      ;;
    mysql) echo 'peer mysql 3306 mysql_native_password' ;;
    nextjs-hello-world) printf '%s\n' 'http next-js / Hello World.' 'http next-js /about About' ;;
    nuxtjs-hello-world) echo 'http nuxt-js / Welcome!' ;;
    paradedb) echo 'peer paradedb 5432 N' ;;
    patient-api) echo 'http patient-api / {"status":"ok"}' ;;
    pocketbase) printf '%s\n' 'http pocketbase /api/health API is healthy.' 'log pocketbase /_/#/pbinstall/' ;;
    # postgresql-missing-trigger-index declares only a database: available is its check.
    prometheus)
      printf '%s\n' 'http prometheus /graph Prometheus Time Series Collection and Processing Server' \
        'http prometheus /-/healthy Prometheus Server is Healthy.' \
        'http prometheus /api/v1/query?query=prometheus_http_requests_total "job":"prometheus"'
      ;;
    python-memray-profiling) echo 'http render-memray-example / "service":"render-memray-example"' ;;
    python-poetry) echo 'http flask-poetry / Hello, World!' ;;
    questdb) printf '%s\n' 'http questdb /index.html QuestDB · Console' 'http questdb /exec?query=SELECT%201 "dataset":[' ;;
    rabbitmq) echo 'http rabbitmq / RabbitMQ Management' ;;
    rails-6) echo 'http myrailssite / Hello Rails on Render!' ;;
    redash)
      # redash/redash:latest is still Redash 8, whose entrypoint starts Celery.
      printf '%s\n' 'http redash /ping PONG.' 'log redash-scheduler Starting scheduler and 1 workers for queues: celery' \
        'log redash-worker Starting 2 workers for queues: queries,scheduled_queries,schemas' 'peer redash-redis redis:10000 PONG'
      ;;
    redis) echo 'peer redis redis:10000 PONG' ;;
    remix-postgres) printf '%s\n' 'http remix /healthcheck OK' 'http remix / Indie Stack' ;;
    render-tanstack-demo) printf '%s\n' 'http tanstack-playground / TanStack Playground' 'http tanstack-playground /deep/link TanStack Playground' ;;
    retool) echo 'http retool /api/checkHealth "version"' ;;
    shynet) echo 'http shynet /healthz/?format=json "DatabaseBackend": "working"' ;;
    strapi-postgres) printf '%s\n' 'http strapi / The server is running successfully.' 'http strapi /_health' ;;
    svelte) printf '%s\n' 'http svelte-static / Svelte app' 'http svelte-static /build/bundle.js' ;;
    sveltekit-static) printf '%s\n' 'http sveltekit-static / id="svelte"' 'http sveltekit-static /about' ;;
    sveltekit) printf '%s\n' 'http sveltekit / SvelteKit app' 'http sveltekit /sverdle Sverdle' ;;
    tanstack-start)
      printf '%s\n' 'http tanstack-start /health {"status":"ok"}' 'http tanstack-start / TanStack Start on Render' \
        'http tanstack-start /about How it works'
      ;;
    temporal)
      # The frontend speaks gRPC, which the peer cannot open in one command.
      # shellcheck disable=SC2016 # the log line's dollar sign is literal
      printf '%s\n' 'http app-workflow-trigger / OK!' 'peer temporal-ui 8088 200 OK' \
        'peer temporal-elasticsearch 9200 missing authentication credentials' 'addr temporal-frontend 7233' \
        'http app-workflow-trigger /trigger-workflow is processing.' 'log app-worker Depositing $54.990002 into account 002-002'
      ;;
    vibe-code-demo-apps)
      printf '%s\n' 'http vibe-anurag-marin-silent-retreat-web / Stillwood' \
        'http vibe-anurag-peninsula-interiors-web / Coastal-Modern Interiors' \
        'http vibe-demo-user-aussie-shepherd-guide-web / Australian Shepherd Guide' \
        'http vibe-demo-user-bark-brigade-web / Bark Brigade Volunteer K9 Fire Corps' \
        'http vibe-demo-user-el-fuego-tacos-web / El Fuego Tacos' \
        'http vibe-demo-user-gloomy-tails-web / Gloomy Tails Wellness Center' \
        'http vibe-demo-user-ironridge-meatpacking-web / Ironridge Meat Packing Co.' \
        'http vibe-demo-user-ironvale-meats-web / Ironvale Meats' \
        'http vibe-demo-user-masa-fuego-tacos-web / Masa Fuego' \
        'http vibe-demo-user-mendocino-silent-yoga-web / Still Grove' \
        'http vibe-demo-user-synthwave-collective-web / Synthwave Collective'
      ;;
    wikijs) echo 'http wikijs / Wiki.js Setup' ;;
    wrapped-for-linkedin)
      # The demo file must win over the /* rewrite; the CSP is the README's
      # promise that the analytics file never leaves the browser.
      printf '%s\n' 'http wrappedforlinkedin / Wrapped for LinkedIn' 'http wrappedforlinkedin /deep/link Wrapped for LinkedIn' \
        'http wrappedforlinkedin /demo-data/linkedin-demo.xlsx [Content_Types].xml' \
        "header wrappedforlinkedin / Content-Security-Policy connect-src 'self'"
      ;;
    # --- templates that ask for values (w6/m654) ---------------------------
    goatcounter) printf '%s\n' 'http goatcounter /status uptime' 'log goatcounter Serving site...' ;;
    openclaw-render) printf '%s\n' 'http openclaw / OpenClaw on Render' 'http openclaw /health "gateway":true' ;;
    strapi-postgres-cloudinary) printf '%s\n' 'http strapi /_health' 'http strapi /admin Strapi Admin' ;;
    webhook-receiver)
      printf '%s\n' 'http webhook-receiver / Render Webhook Receiver is listening!' 'log webhook-receiver Example app listening on port'
      ;;
    webhook-discord-bot) echo 'log webhook-discord-bot Example app listening on port' ;;
    datadog-agent) echo 'peer datadog-agent 8126/info endpoints' ;;
    pgadmin) printf '%s\n' 'http pgAdmin /misc/ping PING' 'http pgAdmin /login pgAdmin 4' ;;
    scalekit-render) printf '%s\n' 'http render-pr-summarizer /health {"status":"ok"}' 'http render-pr-summarizer / GitHub PR Summarizer' ;;
    flue) printf '%s\n' 'http flue-agents /health "status":"ok"' 'http flue-agents /agents translate' ;;
    gpt-researcher) printf '%s\n' 'http gpt-researcher / GPT Researcher' 'log gpt-researcher GPT Researcher API ready' ;;
    blog-thumbnails-workflows)
      printf '%s\n' 'http blog-thumb-frontend / Blog Thumbnail Generator' 'http blog-thumb-api-ts /health "status":"ok"' \
        'http minio-server /minio/health/live'
      ;;
    movie-context-provider)
      printf '%s\n' 'http movie-mcp-server /health "database":"connected"' 'http movie-mcp-widget /harness.html Widget Harness'
      ;;
    mastodon) echo 'http mastodon-web /health OK' ;;
    gha-runner) echo 'log gha-runner Listening for Jobs' ;;
    full-stack-fastapi-template)
      printf '%s\n' 'http fastapi-backend /api/v1/utils/health-check/ true' 'http fastapi-frontend / Full Stack FastAPI Project'
      ;;
    create-context-graph)
      printf '%s\n' 'peer ccg-demo-neo4j 7474/ neo4j_version' 'http ccg-demo-backend /health "neo4j":true' \
        'http ccg-demo-frontend / Healthcare Context Graph' 'cron ccg-demo-seed'
      ;;
    tailscale) echo 'log render-subnet-router Tailscale is up at IP' ;;
    together-render-chat-python)
      printf '%s\n' 'http together-chat-python /health "ok":true' 'http together-chat-python / Together chat API'
      ;;
    cronjob-scaler) echo 'cron cron-scaler-9am-weekdays' ;;
    descope-render) echo 'http descope-render /health "status":"ok"' ;;
    # --- no-value templates the first rule left out (w22/m961) -------------
    blinko) echo 'http blinko /health {"status":"ok"}' ;;
    dify-render-template)
      # The install page reads /console/api/setup, which answers once migrations ran.
      printf '%s\n' 'http dify-api /health "status": "ok"' 'http dify-api /console/api/setup not_started' \
        'http dify-web /install Dify' 'log dify-worker ready.'
      ;;
    evolution-api)
      printf '%s\n' 'http evolution-api / Welcome to the Evolution API, it is working!' \
        'http evolution-api / "clientName":"evolution_render"' 'http evolution-api /manager/ <title>Evolution Manager</title>'
      ;;
    flowise-render-template | flowise-render-template-postgres)
      printf '%s\n' 'http flowise /api/v1/ping pong' 'http flowise / <title>Flowise'
      ;;
    fusion) printf '%s\n' 'http fusion /api/oidc/enabled {"data":{"enabled":false}}' 'http fusion / <title>Fusion</title>' ;;
    imessage-codex-agent-render-template)
      # A fresh deploy answers /readyz 503 until the dashboard's setup is done.
      printf '%s\n' 'http imessage-codex-agent /healthz {"status":"ok"}' \
        'http imessage-codex-agent /agent/dashboard <title>iMessage Agent</title>' 'status imessage-codex-agent /readyz 503 "ready":false'
      ;;
    infisical) printf '%s\n' 'http infisical /api/status "message":"Ok"' 'http infisical / Infisical</title>' ;;
    langflow) printf '%s\n' 'http langflow /health_check "db":"ok"' 'http langflow / <title>Langflow</title>' ;;
    # nginx in nofx-web proxies /api/ to the private service at http://nofx:8080.
    nofx-render-template) printf '%s\n' 'http nofx-web /health OK' 'http nofx-web /api/health "status":"ok"' ;;
    # Every request but a bearer-token one is refused, as the README says.
    playwright-mcp-render)
      printf '%s\n' 'log playwright-mcp Bearer-token gate listening on 0.0.0.0:10000' 'status playwright-mcp /mcp 401'
      ;;
    pocket-id) printf '%s\n' 'http pocket-id /healthz' 'http pocket-id /.well-known/openid-configuration "issuer":"https://' ;;
    rss-bridge) echo 'status rss-bridge / 401 Authentication with token required' ;;
    vane) echo 'http vane / Vane - Direct your curiosity' ;;
    web-check-render-template)
      # web-check 2.1.10 redirects / to /check.
      printf '%s\n' 'http web-check /check <title>Web Check</title>' 'log web-check Web-Check is up and running'
      ;;
    forem)
      printf '%s\n' 'http forem / Forem on Render' 'peer redis redis:10000 PONG' 'peer elasticsearch 9200 You Know, for Search'
      ;;
    # --- no-value templates the weekly run met as changed (w22/112) --------
    # SearXNG's limiter answers 429 to a curl User-Agent on every path but
    # /healthz. It is on only once the app reached its Key Value at boot, so the
    # 429 is the template working: without the Key Value, / answers 200.
    searxng-render) printf '%s\n' 'http searxng /healthz OK' 'status searxng / 429 Too Many Requests' ;;
    # Open Notebook redirects / to /notebooks. /api/auth/status is the health
    # check, its API asks for the generated password (README), and it migrates
    # SurrealDB at start, so the log line shows it reached surrealdb (w22/m1225).
    open-notebook-render)
      printf '%s\n' 'http open-notebook /api/auth/status "auth_enabled":true' 'status open-notebook /api/notebooks 401' \
        'log open-notebook Migrations completed successfully'
      ;;
    # --- asked-for-values templates the weekly run met as changed ---------
    # Caddy asks for the password on every path but /healthz, which reaches
    # the backend's status page.
    screenshot-to-code-render)
      printf '%s\n' 'http screenshot-to-code /healthz Your backend is running correctly' 'status screenshot-to-code / 401'
      ;;
    # Both runs call api.render.com with the placeholder RENDER_API_KEY, which
    # it refuses, so the check is the line each logs once it read its values.
    render-maintenance-scheduler) echo 'ran maintenance-scheduler mode: notify' ;;
    render-ecr-oidc) echo 'ran ecr-token-refresh [ecr-refresh] FAILED while' ;;
    # --- asked-for-values templates that opt out of previews, and older ones (w22/m962)
    9router-render-template)
      # Remote API calls without a dashboard key are refused (README).
      printf '%s\n' 'http 9router /api/health {"ok":true}' 'status 9router /v1/models 401 API key required' \
        'http 9router /login <title>9Router - AI Infrastructure Management</title>'
      ;;
    # The README's check is the backup itself, which needs real AWS keys.
    postgres-s3-backups) echo 'cron backup-db' ;;
    # haproxy.cfg has no mode, so HAProxy proxies TCP: its start line is the check.
    haproxy-example) echo 'log haproxy-example Loading success.' ;;
    # A connector that authenticated reads Online; a refused token loops Authentication, Error.
    twingate) echo 'log twingate-connector State: Online' ;;
    chatgpt-retrieval-plugin)
      printf '%s\n' 'http retrieval-plugin-server /.well-known/ai-plugin.json "name_for_model": "retrieval"' \
        'log retrieval-plugin-server OpenAIDocument' 'peer weaviate 8080/v1/meta 1.18.3'
      ;;
    webhook-github-action)
      printf '%s\n' 'http webhook-github-action / Render Webhook GitHub Action is listening!' \
        'log webhook-github-action Example app listening on port'
      ;;
    # oauth2-proxy answers its ping and asks a visitor without a session to sign in.
    openvscode-with-oauth) printf '%s\n' 'http oauth2-proxy /ping OK' 'status oauth2-proxy / 403 <title>Sign In</title>' ;;
    # gitnexus-web proxies /api/ to the private gitnexus-server.
    GitNexus-Render)
      printf '%s\n' 'http gitnexus-web / <title>GitNexus</title>' 'http gitnexus-web /api/health {"status":"ok"}' \
        'http gitnexus-web /api/info "demo":false'
      ;;
    # AUTH_TOKEN gates the API; setup-complete reads the SQLite file on the disk.
    anything-llm-render-template)
      printf '%s\n' 'http anythingllm /api/ping {"online":true}' 'status anythingllm /api/system/check-token 401 No auth token found.' \
        'http anythingllm /api/setup-complete "RequiresAuth":true'
      ;;
    # Zoom's URL validation answers the HMAC of plainToken keyed with ZOOM_WEBHOOK_TOKEN.
    arlo-render-template)
      printf '%s\n' 'http backend /health "status":"ok"' 'http backend / <title>Arlo</title>' \
        'post backend /api/rtms/webhook {"event":"endpoint.url_validation","payload":{"plainToken":"bexcheck"}} c4e121be16ef903bb149ed3e506833bcd80590c401527045f52e30a8434c7212'
      ;;
    # first-run reads false once USER_EMAIL and the generated password made the admin.
    beszel)
      printf '%s\n' 'http beszel /api/health API is healthy.' 'http beszel /api/beszel/first-run {"firstRun":false}' \
        'http beszel / <title>Beszel</title>'
      ;;
    firecrawl)
      printf '%s\n' 'http firecrawl-api /health/liveness {"status":"ok"}' \
        'post firecrawl-api /v2/scrape {"url":"https://example.com"} "success":true' 'peer firecrawl-playwright 3000/health "status":"healthy"'
      ;;
    graphiti-render)
      printf '%s\n' 'http graphiti-api /healthcheck {"status":"healthy"}' 'status graphiti-api /episodes/demo?last_n=5 401 Invalid' \
        'peer graphiti-falkordb redis:6379 PONG'
      ;;
    karakeep-render-template)
      printf '%s\n' 'http karakeep /api/health "status":"ok"' 'http karakeep /signin <title>Karakeep</title>' \
        'peer meilisearch 7700/health "status":"available"'
      ;;
    litellm-render-template)
      printf '%s\n' "http litellm /health/liveliness I'm alive!" 'http litellm /health/readiness "db":"connected"' \
        'status litellm /v1/models 401 Authentication Error'
      ;;
    # The entrypoint migrates the database before it starts the server.
    morphic) printf '%s\n' 'http morphic / <title>Morphic' 'log morphic Migrations completed' ;;
    # baseHasAdmin turns true once NC_ADMIN_EMAIL's super-admin is in Postgres.
    nocodb) printf '%s\n' 'http nocodb /api/v1/health "message":"OK"' 'http nocodb /api/v2/meta/nocodb/info "baseHasAdmin":true' ;;
    odysseus-render)
      printf '%s\n' 'http odysseus /api/health "status":"healthy"' 'status odysseus /api/ready 401 Not authenticated' \
        'peer odysseus-chromadb 8000/api/v2/heartbeat nanosecond heartbeat'
      ;;
    # OPENCODE_SERVER_PASSWORD gates the server; the web manifest is public.
    opencode-on-render) printf '%s\n' 'status opencode /global/health 401' 'http opencode /site.webmanifest OpenCode' ;;
    openmuse)
      printf '%s\n' 'http openmuse-api /api/health "agentConfigured":true,"browserConfigured":true' \
        'peer openmuse-browser 8790/health "status":"ok"' 'http openmuse-web / <title>OpenFuse'
      ;;
    # rich wraps the first-run warning at 80 columns, so its log line ends at "Created".
    otari-render-template)
      printf '%s\n' 'http otari /health/readiness "database":"connected"' 'status otari /v1/models 401 Missing' \
        'log otari No API keys found. Created'
      ;;
    # A miss reads 404 only once the pre-deploy migrations made the sessions columns.
    ravendr)
      printf '%s\n' 'http ravendr-web /health "service":"ravendr-web"' \
        'status ravendr-web /api/sessions/00000000-0000-0000-0000-000000000000 404 NOT_FOUND'
      ;;
    # / starts a session in Postgres and redirects to it.
    render-workflows-llamaindex)
      printf '%s\n' 'http render-workflows-llamaindex /health {"status":"ok"}' 'log render-workflows-llamaindex Database initialized' \
        'status render-workflows-llamaindex / 302'
      ;;
    render-workflows-mastra)
      printf '%s\n' 'http render-workflows-mastra /health {"status":"ok"}' 'http render-workflows-mastra / Mastra Editorial Pipeline'
      ;;
    # The realtime server listens only once Redis and the migrated database answer.
    sim-on-render)
      printf '%s\n' 'http simstudio /api/health "status":"ok"' 'http simstudio-realtime /health {"status":"ok"}' \
        'http simstudio /login Log In | Sim'
      ;;
    slink) printf '%s\n' 'http slink /api/health OK' 'http slink /explore Explore Gallery | Slink' ;;
    # Not an unknown bot's page: the viewer answered one 200 and later 404, from two different pages.
    typebot)
      printf '%s\n' 'http typebot-viewer / Welcome to Typebot' 'http typebot-viewer /healthz {"status":"ok"}' \
        'http typebot-builder /api/auth/providers "id":"nodemailer"'
      ;;
    # The entrypoint migrates the database once zulip-postgresql answers.
    zulip) printf '%s\n' 'log zulip Database migrations completed.' 'http zulip /login/ Zulip' ;;
    # / is a 404 with DEBUG off; the GraphQL endpoint is the app.
    saleor) printf '%s\n' 'http saleor /graphql/ GraphQL Playground' 'post saleor /graphql/ {"query":"{shop{name}}"} "shop"' ;;
    # Strapi's health answers 204 with its header; the public role reads no tips.
    strapiconf2022-workshop-strapi)
      printf '%s\n' 'header productivity-tips-api /_health strapi You are so French!' \
        'status productivity-tips-api /api/tips 403 ForbiddenError' 'http productivity-tips-web / Productivity Tips'
      ;;
    # --- the other asked-for-values templates from 2025-12 on (w22/m963) ---
    # The build migrates the database and nothing seeds it, so the dashboard shows its empty state.
    AEO-analytics)
      printf '%s\n' 'http aeo-analytics-web / <title>AEO Analytics</title>' \
        'http aeo-analytics-web / Configure your brand in Settings to see insights.' 'http aeo-analytics-web /api/providers []'
      ;;
    # The UI listens on 3782 and proxies /api/ to FastAPI on 8001.
    DeepTutor-on-Render)
      printf '%s\n' 'http deeptutor / <title>DeepTutor</title>' 'http deeptutor /api/v1/book/health {"status":"healthy","service":"book"}' \
        'log deeptutor Starting DeepTutor'
      ;;
    # LIGHTRAG_API_KEY is set, so an API route without X-API-Key is refused.
    LightRAG)
      printf '%s\n' 'http lightrag /health "status":"healthy"' 'http lightrag /webui/ <title>Lightrag</title>' \
        'status lightrag /documents/pipeline_status 403 API Key required' 'log lightrag Application startup complete.'
      ;;
    RAG-chatbot-template)
      printf '%s\n' 'http rag-chatbot-backend /api/health "message":"RAG Chatbot API is running"' \
        'http rag-chatbot-backend /api/chat/stats "embeddingDimension":1536' 'http rag-chatbot-frontend / <title>RAG Chatbot</title>' \
        'log rag-chatbot-backend All migrations completed successfully!'
      ;;
    # /status answers 200 with the three values set even when api.render.com refuses the key.
    SEO-audit-workflows)
      printf '%s\n' 'http seo-audit-api /health {"status":"healthy"}' 'http seo-audit-api / "service":"seo-audit-api"' \
        'http seo-audit-api /status "workflow_configured":true' 'http seo-audit-frontend / <title>SEO Audit'
      ;;
    # /language-models/status lists the providers with a key, so it reads LLM_PROVIDER and LLM_API_KEY.
    ai-hedge-fund-on-render)
      printf '%s\n' 'http ai-hedge-fund-api / {"message":"Welcome to AI Hedge Fund API"}' \
        'http ai-hedge-fund-api /language-models/status "configured_providers":["OpenAI"' \
        'http ai-hedge-fund-web / <title>AI Hedge Fund</title>' 'http ai-hedge-fund-web /settings <title>AI Hedge Fund</title>' \
        'log ai-hedge-fund-api Running upgrade'
      ;;
    # Next.js escapes the title's "&", so the check reads its start.
    ai-note-taker-template)
      printf '%s\n' 'http note-taker-backend /health {"status":"healthy"}' \
        'status note-taker-backend /api/transcription/bex-missing 404 Transcription not found' \
        'http note-taker-frontend / <title>Note Taker AI | Transcribe' 'log note-taker-backend Starting gunicorn'
      ;;
    # /api/demo reads the migrated database, which holds no corpus yet.
    answer-arena)
      printf '%s\n' 'http ragtime-web /healthz {"ok":true}' 'http ragtime-web / <title>Answer Arena</title>' \
        'http ragtime-web /api/config "maxTrialsPerRun":324' 'http ragtime-web /api/demo "ready":false' 'log ragtime-web Server listening at'
      ;;
    # APP_AUTH_TOKEN is set, so /mcp without x-app-token answers 401 (README troubleshooting).
    basic-chatgpt-app)
      printf '%s\n' 'http starter-chatgpt-app-backend /health "ok":true' 'status starter-chatgpt-app-backend /mcp 401 Unauthorized' \
        'http starter-chatgpt-app-frontend / <title>Starter ChatGPT Widget</title>' \
        'header starter-chatgpt-app-frontend / Access-Control-Allow-Origin *' 'log starter-chatgpt-app-backend starter backend listening'
      ;;
    # The startup handler finds the Chromium the Dockerfile's playwright install put in /ms-playwright.
    browser-use)
      printf '%s\n' 'http browser-use-api /health {"status":"ok"}' 'http browser-use-api /docs <title>Browser Use API - Swagger UI</title>' \
        'log browser-use-api Found Chromium at: /ms-playwright/chromium-'
      ;;
    # README step 6; the webhook URL is built from TRIGGER_HOST and CURSOR_WEBHOOK_SECRET.
    cursor-self-hosted-agent)
      printf '%s\n' 'http cursor-trigger-api /healthz {"ok":true,"targetRepository":"https://github.com/render-examples/cursor-self-hosted-agent"' \
        'http cursor-trigger-api /healthz "cursorWebhookConfigured":true,"slackConfigured":true,"linearConfigured":true' \
        'log cursor-trigger-api Trigger API listening on port'
      ;;
    # /api/status runs SELECT 1 on the database the pre-deploy migrate.py seeded.
    data-analyst-template)
      printf '%s\n' 'http icp-analysis-api / {"status":"healthy","service":"ICP Analysis Agent API","version":"1.0.0"}' \
        'http icp-analysis-api /api/status "database_connected":true' 'http icp-analysis-frontend / <title>Data Analyst Agent</title>'
      ;;
    data-processor-workflow)
      printf '%s\n' 'http customer-merge-api-python /health {"status":"healthy","service":"customer-merge-api-python"}' \
        'http customer-merge-frontend / <title>Customer Data Merge | Render Workflows Demo</title>'
      ;;
    # /health runs SELECT 1 over the pool the lifespan opened after making its tables.
    deepagents-on-render-py)
      printf '%s\n' 'http deepagents-api /health {"status":"ok","database":"ok"}' 'status deepagents-api /reports 401 Invalid or missing API key.'
      ;;
    deepagents-on-render-ts)
      printf '%s\n' 'http deepagents-web /healthz {"ok":true}' 'http deepagents-web / "service":"deepagents-on-render-ts","dispatchMode":"render"' \
        'log deepagents-web [checkpointer] PostgresSaver ready'
      ;;
    # The front end rewrites /api/ to the backend's RENDER_EXTERNAL_URL, a fromService envVarKey.
    docs-api-agent-template)
      printf '%s\n' 'http docs-agent-backend /health "database":"connected"' 'http docs-agent-backend /health/detailed "pgvector":{"status":"ok"}' \
        'http docs-agent-frontend / <title>Docs Agent - AI Documentation Assistant</title>' 'http docs-agent-frontend /api/health "database":"connected"'
      ;;
    flue-postgres)
      printf '%s\n' 'http flue-agents /health {"status":"ok"}' 'http flue-agents /agents "name":"assistant"' \
        'log flue-agents [flue] Available agents: assistant, translate'
      ;;
    # A fresh disk has no config.yaml, so the boot patcher writes one.
    hermes-render)
      printf '%s\n' 'http hermes /api/status "hermes_home":"/opt/data"' 'http hermes / <title>Hermes Agent - Dashboard</title>' \
        'log hermes [render-tools] patched /opt/data/config.yaml'
      ;;
    # /ready answers 200 once one tool loaded: the ticket provider's, which needs no network.
    mcp-toolshed)
      printf '%s\n' 'http mcp-toolshed /ready "status":"ok"' 'status mcp-toolshed /health 401 "message":"Unauthorized"' \
        'log mcp-toolshed provider custom: loaded 1 approved tool(s)' 'cron mcp-toolshed-audit-cleanup'
      ;;
    nanobot-render)
      printf '%s\n' 'http nanobot / <title>nanobot</title>' 'status nanobot /webui/bootstrap 401 Unauthorized' \
        'log nanobot [entrypoint] normal mode'
      ;;
    # AlphaClaw's /health answers "starting" until onboarding starts the gateway.
    openclaw-gbrain)
      printf '%s\n' 'http openclaw-gbrain /health "gateway":"' 'http openclaw-gbrain /api/auth/status {"authEnabled":true}' \
        'log openclaw-gbrain [entrypoint] Starting AlphaClaw...'
      ;;
    # / redirects to /login.html; SETUP_PASSWORD signs in to the setup UI.
    openclaw-render-template)
      printf '%s\n' 'http AlphaClaw /health "gateway":"' 'http AlphaClaw /login.html <title>alphaclaw</title>' \
        'post AlphaClaw /api/auth/login {"password":"bex-placeholder-pw"} {"ok":true}' \
        'status AlphaClaw /api/env 401 {"error":"Unauthorized"}' 'log AlphaClaw [alphaclaw] Awaiting onboarding via Setup UI'
      ;;
    pr-summarizer-agent-scalekit)
      printf '%s\n' 'http render-pr-summarizer /health {"status":"ok"}' \
        'http render-pr-summarizer / <title>Multi-User GitHub PR Summarizer Agent</title>' \
        'status render-pr-summarizer /user/verify 400 Missing auth_request_id or state' 'log render-pr-summarizer [WEB] Server listening on'
      ;;
    # llama.cpp's /health is public with --api-key and answers 503 until the model loads.
    rag-engine)
      printf '%s\n' 'http rag-mcp /health {"status":"ok"}' 'status rag-mcp /mcp 401 {"error":"unauthorized"}' \
        'log rag-mcp Application startup complete.' 'peer rag-embeddings 10000/health {"status":"ok"}'
      ;;
    # The run calls api.render.com with the placeholder key, which refuses it:
    # its start line shows it read WORKFLOW_TASK_SLUG first.
    render-postgres-etl) echo 'ran api-sync-trigger starting task=api-sync/run_sync' ;;
    render-ops-agent-ts)
      printf '%s\n' 'http ops-agent /healthz {"ok":true}' 'log ops-agent [ops-agent] listening on' \
        'http ops-target / "service":"ops-target"' 'http ops-target /work?delayMs=0 completed controlled work' \
        'status ops-target /fail-on-purpose 500 controlled target failure'
      ;;
    # Every /api route wants the generated API_TOKEN, checked before the session.
    sandbox-data-analyst)
      printf '%s\n' 'http sandbox-data-analyst /healthz {"ok":true}' \
        'status sandbox-data-analyst /api/sessions/bex/files/bex.png 401 Missing or wrong bearer token.'
      ;;
    # / reads the database the pre-deploy migration made; /diagram/ is the Vite build.
    sf-pulse-python | sf-pulse-python-workshop)
      printf '%s\n' 'http sf-pulse-python /api/healthz {"ok":true}' 'http sf-pulse-python / <title>SF Pulse</title>' \
        'http sf-pulse-python /diagram/ Daily Refresh Workflow</title>' 'log sf-pulse-python [realtime] Redis pub/sub ready'
      ;;
    # Together refuses the placeholder on /v1/models, so /ui/models falls back to the default model.
    together-render-chat-ts)
      printf '%s\n' 'http together-chat-ts /health {"ok":true,"model":"Qwen/Qwen3.5-9B"}' \
        'http together-chat-ts / <title>Together chat API (TypeScript)</title>' 'http together-chat-ts /ui/models {"default":"Qwen/Qwen3.5-9B"'
      ;;
    # / answers 500 until the README's manual bin/db_setup.sh makes the schema;
    # the API route reaches Postgres and fails on the same missing table.
    trender)
      printf '%s\n' 'header trender-dashboard /images/trend.png content-type image/png' \
        'status trender-dashboard /api/workflow-status 500 Failed to fetch workflow status'
      ;;
    # /api/token signs a LiveKit JWT locally from the key and secret, without calling LiveKit.
    voice-agent-template)
      printf '%s\n' 'http voice-agent-app / AI Voice Assistant | Powered by LiveKit' \
        'http voice-agent-app /api/token?roomName=bex&participantName=bex {"token":"eyJ' 'log voice-agent-worker starting worker'
      ;;
    # /api/scrape validates and echoes the URL; the crawl runs later over the WebSocket.
    web-research-agent-template)
      printf '%s\n' 'http browser-research-agent-backend /health {"status":"ok"' \
        'post browser-research-agent-backend /api/scrape {"url":"https://example.com"} "status":"started"' \
        'log browser-research-agent-backend Web Research Agent Backend Started!' \
        'http browser-research-agent-frontend / Web Research Agent - AI-Powered Website Analysis'
      ;;
    webhook-workflow)
      printf '%s\n' 'http webhook-receiver /health {"status":"healthy"}' \
        'http webhook-receiver / <title>Webhook Demo with Render Workflows</title>' 'log webhook-receiver Webhook service started'
      ;;
  esac
}

# --- 1. create the service (--guide) or the Blueprint (default) ------------
wait_available() {
  # wait_available PATH NAME: poll a datastore until status is available.
  local st
  while :; do
    api GET "$1"
    st="$(body '.status // empty')"
    [ "$st" = available ] && return 0
    if [ "$(now)" -ge "$deadline" ]; then
      result timeout provision "after ${timeout_s}s: $2 ${st:-unknown}"
      exit 1
    fi
    sleep "$poll"
  done
}

answered=0
if [ "$guide" = 1 ]; then
  extra_env='[]'
  extra_secrets='[]'
  companion_kind="$(printf '%s' "$guide_spec" | jq -r '.companion.kind // empty')"
  if [ -n "$companion_kind" ]; then
    stage=provision
    companion_wire="$(printf '%s' "$guide_spec" | jq -r '.companion.wire // empty')"
    case "$companion_kind" in
      postgres)
        db_name="render-examples-live-db-$repo"
        db_body="$(printf '%s' "$guide_spec" | jq -c --arg name "$db_name" --arg owner "$owner" '
          {name: $name, ownerId: $owner, plan: "basic_256mb", version: "16"}
          + (if (.companion.databaseName // "") != "" then {databaseName: .companion.databaseName} else {} end)
          + (if (.companion.databaseUser // "") != "" then {databaseUser: .companion.databaseUser} else {} end)')"
        api POST /v1/postgres "$db_body"
        case "$status" in
          200 | 201) ;;
          *) fail provision "POST /v1/postgres answered $status: $(error_text)" ;;
        esac
        db_id="$(body '.id // empty')"
        [ -n "$db_id" ] || fail provision "POST /v1/postgres returned no id"
        resources+=("$db_id postgres $db_name")
        wait_available "/v1/postgres/$db_id" "$db_name"
        api GET "/v1/postgres/$db_id/connection-info"
        [ "$status" = 200 ] || fail provision "GET /v1/postgres/$db_id/connection-info answered $status: $(error_text)"
        db_url="$(body '.internalConnectionString // empty')"
        db_pass="$(body '.password // empty')"
        [ -n "$db_url" ] || fail provision "postgres connection-info returned no internalConnectionString"
        # Mask the database URL and password in any subsequent output.
        jq -c --arg u "$db_url" --arg p "$db_pass" \
          '. + [{service:"companion",key:"DATABASE_URL",value:$u}] + (if $p != "" then [{service:"companion",key:"DB_PASSWORD",value:$p}] else [] end)' \
          "$tmp/values.json" >"$tmp/values.next" && mv "$tmp/values.next" "$tmp/values.json"
        has_values=1
        read -r db_host db_port db_user db_dbname <<<"$(python3 -c '
import sys
from urllib.parse import urlsplit, unquote
u = urlsplit(sys.argv[1])
print(u.hostname or "", u.port or 5432, unquote(u.username or ""), (u.path or "").lstrip("/"))
' "$db_url")"
        case "$companion_wire" in
          DATABASE_URL)
            extra_env="$(jq -nc --arg v "$db_url" '[{key: "DATABASE_URL", value: $v}]')"
            ;;
          GOTIFY_DATABASE_CONNECTION)
            extra_env="$(jq -nc --arg v "host=$db_host port=$db_port user=$db_user dbname=$db_dbname password=$db_pass" \
              '[{key: "GOTIFY_DATABASE_CONNECTION", value: $v}]')"
            ;;
          fathom.env)
            fathom_cfg="$(printf 'FATHOM_GZIP=true\nFATHOM_DEBUG=false\nFATHOM_DATABASE_DRIVER="postgres"\nFATHOM_DATABASE_NAME="%s"\nFATHOM_DATABASE_USER="%s"\nFATHOM_DATABASE_PASSWORD="%s"\nFATHOM_DATABASE_HOST="%s"\nFATHOM_SECRET="bex-placeholder-fathom-secret"\n' \
              "$db_dbname" "$db_user" "$db_pass" "$db_host")"
            extra_secrets="$(jq -nc --arg c "$fathom_cfg" '[{name: "fathom.env", content: $c}]')"
            ;;
          *) fail provision "unknown postgres wiring $companion_wire" ;;
        esac
        ;;
      key_value)
        kv_name="render-examples-live-kv-$repo"
        kv_body="$(jq -nc --arg name "$kv_name" --arg owner "$owner" \
          '{name: $name, ownerId: $owner, plan: "starter"}')"
        api POST /v1/key-value "$kv_body"
        case "$status" in
          200 | 201) ;;
          *) fail provision "POST /v1/key-value answered $status: $(error_text)" ;;
        esac
        kv_id="$(body '.id // empty')"
        [ -n "$kv_id" ] || fail provision "POST /v1/key-value returned no id"
        resources+=("$kv_id key_value $kv_name")
        wait_available "/v1/key-value/$kv_id" "$kv_name"
        api GET "/v1/key-value/$kv_id/connection-info"
        [ "$status" = 200 ] || fail provision "GET /v1/key-value/$kv_id/connection-info answered $status: $(error_text)"
        kv_url="$(body '.internalConnectionString // empty')"
        [ -n "$kv_url" ] || fail provision "key-value connection-info returned no internalConnectionString"
        read -r kv_host kv_port <<<"$(python3 -c '
import sys
from urllib.parse import urlsplit
u = urlsplit(sys.argv[1])
print(u.hostname or "", u.port or 6379)
' "$kv_url")"
        extra_env="$(jq -nc --arg h "$kv_host" --arg p "$kv_port" \
          '[{key: "REDIS_HOST", value: $h}, {key: "REDIS_PORT", value: $p}]')"
        ;;
      *) fail provision "unknown companion kind $companion_kind" ;;
    esac
  fi

  stage=validate
  build_guide_body "$guide_spec" "$extra_env" "$extra_secrets" >"$tmp/service-create.json"
  api POST /v1/services "@$tmp/service-create.json"
  rm -f "$tmp/service-create.json"
  case "$status" in
    200 | 201) ;;
    *) fail validate "POST /v1/services answered $status: $(error_text)" ;;
  esac
  svc_id="$(body '.service.id // empty')"
  svc_type="$(printf '%s' "$guide_spec" | jq -r '.type')"
  [ -n "$svc_id" ] || fail validate "POST /v1/services returned no service id"
  resources+=("$svc_id $svc_type $name")
else
  stage=validate
  create_body="$(jq -nc --arg name "$name" --arg owner "$owner" --arg repo "https://github.com/render-examples/$repo" \
    '{name: $name, ownerId: $owner, source: {repo: $repo}, autoSync: false}')"
  api GET "/v1/projects?ownerId=$owner&limit=100"
  projects_before="$(body '.[]?.project.id' | tr '\n' ' ')"
  api POST /v1/blueprints "$create_body"
  case "$status" in
    200 | 201) ;;
    *) fail validate "POST /v1/blueprints answered $status: $(error_text)" ;;
  esac
  bp_id="$(body '.blueprint.id // empty')"
  sync_id="$(body '.sync.id // empty')"
  stage=plan
  if [ "$(body '.planningOutcome')" != planned ] || [ -z "$sync_id" ]; then
    fail plan "$(body '[.notices[]? | select(.severity == "error") | .message][0] // "planning outcome \(.planningOutcome)"')"
  fi
  not_create="$(body '[.sync.rawPlan.actions[]? | select(.operation != "create") | "\(.operation) \(.kind) \(.name)"] | join(", ")')"
  [ -z "$not_create" ] || fail plan "the plan would change existing resources, so it was not approved: $not_create"
  # The approval answers every requiredManualEnvVars entry from the values given,
  # and sends nothing else; the last value given for a service and key wins.
  # shellcheck disable=SC2016 # $v and $s are jq's variables
  jq -c --slurpfile v "$tmp/values.json" --arg s "$sync_id" '
    (reduce $v[0][] as $x ({}; .[$x.service + "\u0000" + $x.key] = $x.value)) as $given
    | [.sync.requiredManualEnvVars[]? | . + {value: $given[.serviceName + "\u0000" + .key]}] as $asked
    | {missing: [$asked[] | select(.value == null) | "\(.serviceName):\(.key)"],
       approve: {syncId: $s, manualEnvVars: [$asked[] | select(.value != null) | {serviceType, serviceName, key, value}]}}' \
    "$tmp/body" >"$tmp/answers.json"
  missing="$(jq -r '.missing | join(", ")' "$tmp/answers.json")"
  [ -z "$missing" ] || fail plan "the plan asks for values (sync: false) that were not given: $missing"
  jq -c '.approve' "$tmp/answers.json" >"$tmp/approve.json"
  answered="$(jq '.approve.manualEnvVars | length' "$tmp/answers.json")"
  rm -f "$tmp/answers.json"

  # --- 2. approve the plan -------------------------------------------------
  stage=apply
  api POST "/v1/blueprints/$bp_id/approve?ownerId=$owner" "@$tmp/approve.json"
  rm -f "$tmp/approve.json"
  apply_status="$status"
  apply_error="$(error_text)"
  apply_state="$(body '.state // empty')"
  refresh_resources
  api GET "/v1/projects?ownerId=$owner&limit=100"
  for id in $(body '.[]?.project.id'); do
    case " $projects_before " in *" $id "*) continue ;; esac
    # A new project is this run's only when it holds one of the run's resources.
    api GET "/v1/environments?projectId=$id&limit=100"
    held="$(body '[.[]?.environment | (.serviceIds // []) + (.databasesIds // []) + (.redisIds // []) + (.envGroupIds // [])] | flatten | join(" ")')"
    for line in "${resources[@]-}"; do
      case " $held " in *" ${line%% *} "*) projects+=("$id") && break ;; esac
    done
  done
  if [ "$apply_status" != 200 ] || [ "$apply_state" != success ]; then
    fail apply "approve answered $apply_status${apply_state:+ ($apply_state)}: $apply_error"
  fi
  [ ${#resources[@]} -gt 0 ] || fail apply "the approved sync created no resources"
fi

# --- 3. wait for every first deploy ----------------------------------------
first_error_line() {
  # first_error_line ID TYPE: the first line of the resource's log that reads
  # like an error, else the failure reason of its last deploy event, else the
  # log's last line.
  local line last
  api GET "/v1/logs?ownerId=$owner&resource=$1&type=$2&limit=200&direction=backward"
  line="$(body '[.logs[]? | .message] | reverse | map(select(test("error|err!|failed|fatal|panic|exception|not found|exited"; "i")))[0] // empty')"
  last="$(body '.logs[0]?.message // empty')"
  if [ -z "$line" ]; then
    api GET "/v1/services/$1/events?limit=20"
    line="$(body '[.[]?.event.details | (.failureReason // .reason) | strings][0] // empty')"
  fi
  printf '%s\n' "${line:-$last}"
}

stage=deploy
finished=" "
pending=1
while [ "$pending" = 1 ]; do
  pending=0
  for line in "${resources[@]}"; do
    read -r id type rname <<<"$line"
    case "$finished" in *" $id "*) continue ;; esac
    case "$id" in
      srv-* | crn-*)
        api GET "/v1/services/$id/deploys?limit=1"
        [ -z "$refused" ] || fail deploy "$rname: $(refusal) reading its deploys"
        st="$(body '.[0].deploy.status // empty')"
        case "$st" in
          live) finished+="$id " ;;
          build_failed) fail build "$rname: $(first_error_line "$id" build)" ;;
          pre_deploy_failed) fail pre-deploy "$rname: $(first_error_line "$id" app)" ;;
          update_failed | canceled | deactivated) fail deploy "$rname ($st): $(first_error_line "$id" app)" ;;
          *) pending=1 stage_hint="$rname ${st:-no deploy yet}" ;;
        esac
        ;;
      dpg-* | red-*)
        api GET "$(resource_path "$id")"
        [ -z "$refused" ] || fail provision "$rname: $(refusal) reading its status"
        st="$(body '.status // empty')"
        if [ "$st" = available ]; then finished+="$id "; else pending=1 stage_hint="$rname ${st:-unknown}"; fi
        ;;
      *) finished+="$id " ;;
    esac
  done
  if [ "$pending" = 1 ]; then
    if [ "$(now)" -ge "$deadline" ]; then
      case "$stage_hint" in
        *build*) stage=build ;;
        *pre_deploy*) stage=pre-deploy ;;
        *creating* | *unknown*) stage=provision ;;
        *) stage=deploy ;;
      esac
      result timeout "$stage" "after ${timeout_s}s: $stage_hint"
      exit 1
    fi
    sleep "$poll"
  fi
done

# --- 4. run the template's checks ------------------------------------------
stage=check
service_id() {
  # The service of that name: a database may share it (rails-7's myrailssite).
  # The Blueprint lists a name longer than 30 characters by its shortened
  # resource slug (w6/190), so the service's own name is asked for too.
  local line id type rname
  for line in "${resources[@]}"; do
    read -r id type rname <<<"$line"
    case "$id" in srv-* | crn-*) [ "$rname" = "$1" ] && echo "$id" && return 0 ;; esac
  done
  for line in "${resources[@]}"; do
    id="${line%% *}"
    case "$id" in srv-* | crn-*) ;; *) continue ;; esac
    api GET "/v1/services/$id"
    [ "$(body '.name // empty')" = "$1" ] && echo "$id" && return 0
  done
  return 1
}

# retry SECONDS CMD...: run CMD until it succeeds or SECONDS pass. Fresh
# deploys can take a moment to answer through the edge.
retry() {
  local until=$(($(now) + $1))
  shift
  while ! "$@"; do
    [ "$(now)" -lt "$until" ] || return 1
    sleep "$poll"
  done
}

check_detail=""
http_check() {
  # http_check METHOD URL BODY TEXT [CODE]: the answer is 2xx, or exactly CODE
  # when one is given, and its body contains TEXT.
  local code want="${5:-2*}" args=(--silent --show-error --max-time 30 -X "$1" -o "$tmp/check" -D "$tmp/headers" -w '%{http_code}')
  [ -z "$3" ] || args+=(-H 'Content-Type: application/json' --data "$3")
  code="$(curl "${args[@]}" "$2" 2>"$tmp/curl.err")" || code=000
  # shellcheck disable=SC2053 # $want is a pattern: any 2xx unless a code is named
  if [[ "$code" != $want ]]; then
    check_detail="$1 $2 answered $code: $(head -c 160 "$tmp/check" 2>/dev/null)$(cat "$tmp/curl.err")"
    return 1
  fi
  if [ -n "$4" ] && ! grep -qF -- "$4" "$tmp/check"; then
    check_detail="$1 $2 answered $code without \"$4\""
    return 1
  fi
}

header_check() {
  # header_check URL NAME TEXT: GET URL answers 2xx with a NAME header, in any
  # case, whose value contains TEXT.
  local got
  http_check GET "$1" "" "" || return 1
  got="$(tr -d '\r' <"$tmp/headers" | awk -v n="$2" '
    { i = index($0, ":") }
    i > 1 && tolower(substr($0, 1, i - 1)) == tolower(n) { v = substr($0, i + 1); sub(/^[ \t]+/, "", v); print v }')"
  if ! grep -qF -- "$3" <<<"$got"; then
    check_detail="GET $1 answered ${2}: ${got:-(no such header)}, without \"$3\""
    return 1
  fi
}

log_check() {
  # log_check ID TEXT
  api GET "/v1/logs?ownerId=$owner&resource=$1&type=app&text=$(q "$2")&limit=20&direction=backward&startTime=$(q "$started")"
  # shellcheck disable=SC2016 # $t is jq's variable
  [ "$status" = 200 ] && body --arg t "$2" '[.logs[]? | .message | select(contains($t))] | length > 0' | grep -qx true && return 0
  check_detail="the app log never showed \"$2\""
  return 1
}

peer_target() {
  # peer_target [PROTOCOL:]PORT[/PATH]: sets peer_proto, peer_port and
  # peer_path, or fails when the peer's shell could misread them.
  local target="$1"
  peer_proto=""
  case "$target" in *:*) peer_proto="${target%%:*}" target="${target#*:}" ;; esac
  peer_port="${target%%/*}"
  peer_path="${target#"$peer_port"}"
  if [ -z "$peer_proto" ]; then
    case "$peer_port" in
      3306) peer_proto=mysql ;;
      5432) peer_proto=postgres ;;
      6379) peer_proto=redis ;;
      27017) peer_proto=mongodb ;;
      *) peer_proto=http ;;
    esac
  fi
  [[ "$peer_proto" =~ ^(http|mysql|postgres|redis|mongodb)$ && "$peer_port" =~ ^[0-9]+$ &&
    "$peer_path" =~ ^(/[A-Za-z0-9._~/?=\&-]*)?$ ]]
}

peer_call() {
  # peer_call HOST: the peer script's probe of HOST at peer_target's target.
  # The probe is a printf format, with octal escapes for binary protocols.
  local probe
  case "$peer_proto" in
    mysql) probe='' ;;
    postgres) probe='\000\000\000\010\004\322\026\057' ;;
    redis) probe='PING\r\n' ;;
    mongodb) probe='\072\000\000\000\001\000\000\000\000\000\000\000\324\007\000\000\000\000\000\000admin.\044cmd\000\000\000\000\000\377\377\377\377\023\000\000\000\020isMaster\000\001\000\000\000\000' ;;
    http) probe="GET ${peer_path:-/} HTTP/1.0\\r\\nHost: $1\\r\\n\\r\\n" ;;
  esac
  printf 'p %s %s "%s" "%s"; ' "$1" "$peer_port" "$probe" "$peer_path"
}

peer_check() {
  # peer_check TARGET TEXT: the peer logged an answer from TARGET (host:port
  # and path) that contains TEXT.
  api GET "/v1/logs?ownerId=$owner&resource=$peer_id&type=app&text=$(q "peer $1 ")&limit=20&direction=backward&startTime=$(q "$started")"
  # shellcheck disable=SC2016 # $m and $t are jq's variables
  [ "$status" = 200 ] && body --arg m "peer $1 answered: " --arg t "$2" \
    '[.logs[]? | .message | select(startswith($m) and contains($t))] | length > 0' | grep -qx true && return 0
  check_detail="the peer never read ${2:+\"$2\" in }an answer from $1; its last line: $(body '.logs[0]?.message // "none"' | head -c 160)"
  return 1
}

run_until_done() {
  # run_until_done GET-PATH OK-STATUS: poll a cron run to a terminal state.
  # OK-STATUS `ended` accepts a run that finished, successful or not.
  local st
  while :; do
    api GET "$1"
    st="$(body '.status // empty')"
    if [ "$2" = ended ]; then
      case "$st" in successful | unsuccessful | failed) return 0 ;; esac
    fi
    case "$st" in
      "$2") return 0 ;;
      unsuccessful | failed | canceled)
        check_detail="$1 ended $st"
        return 1
        ;;
    esac
    if [ "$(now)" -ge "$deadline" ]; then
      check_detail="$1 still ${st:-unknown} at the deadline"
      return 1
    fi
    sleep "$poll"
  done
}

started="$(date -u +%Y-%m-%dT%H:%M:%SZ -d "@$(($(now) - 3600))" 2>/dev/null || date -u -r "$(($(now) - 3600))" +%Y-%m-%dT%H:%M:%SZ)"
# A fresh deploy can take a few minutes to answer through the edge or to log.
check_window="${RENDER_EXAMPLES_LIVE_CHECK_SECONDS:-300}"
if [ "$guide" = 1 ]; then
  checks="${RENDER_EXAMPLES_LIVE_CHECKS:-$(guide_checks_for "$repo")}"
else
  checks="${RENDER_EXAMPLES_LIVE_CHECKS:-$(checks_for "$repo")}"
fi
if [ -z "$checks" ]; then
  for line in "${resources[@]}"; do
    read -r id type rname <<<"$line"
    case "$type" in
      web_service | static_site) checks+="http $rname /"$'\n' ;;
      cron_job) checks+="cron $rname"$'\n' ;;
    esac
  done
fi

# One peer probes every private service the checks name, every 10 seconds, and
# logs each answer as `peer <host>:<port><path> answered: <printable bytes>`.
# It joins the first one's environment and region, which network isolation
# (w4/m712) may close to services outside them, as a user would place a client.
peer_calls=""
peer_env=""
peer_region=""
while IFS= read -r check; do
  read -r kind svc rest <<<"$check"
  [ "$kind" = peer ] || continue
  id="$(service_id "$svc")" || fail check "the Blueprint created no resource named $svc"
  api GET "/v1/services/$id"
  url="$(body '.serviceDetails.url // empty')"
  read -r target _ <<<"$rest"
  if ! peer_target "$target" || ! [[ "$url" =~ ^[a-z0-9.-]+:[0-9]+$ ]]; then
    fail check "$svc: cannot probe ${url:-an empty internal address} on $target"
  fi
  peer_calls+="$(peer_call "${url%:*}")"
  [ -n "$peer_env" ] || peer_env="$(body '.environmentId // empty')"
  [ -n "$peer_region" ] || peer_region="$(body '.serviceDetails.region // empty')"
done <<<"$checks"
if [ -n "$peer_calls" ]; then
  # Keep stdin open briefly after sending the probe: busybox nc sends TCP FIN
  # on stdin EOF, which makes Node/Koa servers (allowHalfOpen: false, e.g.
  # temporal-ui) drop the socket before replying.
  # shellcheck disable=SC2016 # the peer's shell expands these
  peer_cmd='sh -c '\''trap "exit 0" TERM; p() { a="$({ printf "$3"; sleep 2; } | nc -w 10 "$1" "$2" | tr -c " -~" " " | head -c 2000)"; if [ -n "$a" ]; then echo "peer $1:$2$4 answered: $a"; else echo "peer $1:$2$4 got no answer"; fi; }; while :; do '"$peer_calls"'sleep 10; done'\'
  api POST /v1/services "$(jq -nc --arg name "render-examples-live-peer-$repo" --arg owner "$owner" --arg cmd "$peer_cmd" \
    --arg image "${RENDER_EXAMPLES_LIVE_PEER_IMAGE:-docker.io/library/busybox:1.37}" --arg env "$peer_env" --arg region "$peer_region" \
    '{type: "background_worker", name: $name, ownerId: $owner, image: {ownerId: $owner, imagePath: $image},
      serviceDetails: ({runtime: "image", plan: "starter", envSpecificDetails: {dockerCommand: $cmd}}
        + if $region == "" then {} else {region: $region} end)}
      + if $env == "" then {} else {environmentId: $env} end')"
  peer_id="$(body '.service.id // empty')"
  [[ "$status" == 2* && -n "$peer_id" ]] || fail check "creating the peer answered $status: $(error_text)"
fi

while IFS= read -r check; do
  [ -n "$check" ] || continue
  read -r kind svc rest <<<"$check"
  if ! id="$(service_id "$svc")"; then
    fail check "the Blueprint created no resource named $svc"
  fi
  api GET "/v1/services/$id"
  url="$(body '.serviceDetails.url // empty')"
  case "$kind" in
    http)
      read -r path text <<<"$rest"
      retry "$check_window" http_check GET "$url$path" "" "${text-}" || fail check "$svc: $check_detail"
      ;;
    post)
      read -r path json text <<<"$rest"
      retry "$check_window" http_check POST "$url$path" "$json" "$text" || fail check "$svc: $check_detail"
      ;;
    status)
      read -r path code text <<<"$rest"
      [[ "$code" =~ ^[1-5][0-9][0-9]$ ]] || fail check "$svc: a status check needs a code, not \"$code\""
      retry "$check_window" http_check GET "$url$path" "" "$text" "$code" || fail check "$svc: $check_detail"
      ;;
    header)
      read -r path hname text <<<"$rest"
      retry "$check_window" header_check "$url$path" "$hname" "$text" || fail check "$svc: $check_detail"
      ;;
    log)
      retry "$check_window" log_check "$id" "$rest" || fail check "$svc: $check_detail"
      ;;
    cron)
      api POST "/v1/cron-jobs/$id/runs"
      run_id="$(body '.id // empty')"
      if [[ "$status" != 2* ]] || [ -z "$run_id" ]; then
        fail check "$svc: triggering a run answered $status: $(error_text)"
      fi
      run_until_done "/v1/cron-jobs/$id/runs/$run_id" successful || fail check "$svc: $check_detail"
      ;;
    ran)
      api POST "/v1/cron-jobs/$id/runs"
      run_id="$(body '.id // empty')"
      if [[ "$status" != 2* ]] || [ -z "$run_id" ]; then
        fail check "$svc: triggering a run answered $status: $(error_text)"
      fi
      run_until_done "/v1/cron-jobs/$id/runs/$run_id" ended || fail check "$svc: $check_detail"
      retry "$check_window" log_check "$id" "$rest" || fail check "$svc: $check_detail"
      ;;
    peer)
      read -r target text <<<"$rest"
      peer_target "$target"
      retry "$check_window" peer_check "${url%:*}:$peer_port$peer_path" "${text-}" || fail check "$svc: $check_detail"
      ;;
    addr)
      # shellcheck disable=SC2016 # $p is jq's variable
      if [ "${url##*:}" != "$rest" ] &&
        ! body --arg p "$rest" 'any(.serviceDetails.openPorts[]?; (.port | tostring) == $p)' | grep -qx true; then
        fail check "$svc: its internal address is ${url:-empty}, not on port $rest"
      fi
      ;;
    *) fail check "$svc: no check is called \"$kind\"" ;;
  esac
done <<<"$checks"

given=""
[ "$answered" = 0 ] || given=" with $answered asked-for value(s) given,"
result live - "${#resources[@]} resource(s) up$given and every check passed"
