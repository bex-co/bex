#!/usr/bin/env bash
# Unit tests for render-dashboard-ops.sh (w1/m645, w3/m704, w8-routine/m995).
# Network-free: the dashboard page is a file:// URL to a synthetic bundle shaped
# like Render's (scripts/fixtures/render-dashboard-ops/), so what is under test
# is the script's own logic: the crawl through the page's import map, the
# operation, fragment, enum, flag and URL parsers, the ledgers' rules, and that
# a bundle it cannot read fails with a message instead of passing. The last
# checks run the committed ledgers through the same rules.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/render-dashboard-ops.sh"
fixtures="$repo_root/scripts/fixtures/render-dashboard-ops"
committed_ledger="$repo_root/docs/render-artifacts/dashboard-operations.md"
committed_routes="$repo_root/docs/render-artifacts/dashboard-routes.md"

failures=0
check() { # check <name> <expected exit> <expected text> <command...>
  local name="$1" expected_exit="$2" expected_text="$3" actual_exit=0 output
  shift 3
  output="$("$@" 2>&1)" || actual_exit=$?
  if [[ "$actual_exit" != "$expected_exit" ]]; then
    echo "FAIL: $name — exit $actual_exit, want $expected_exit" >&2
    echo "$output" | head -8 >&2
    failures=$((failures + 1))
    return
  fi
  if [[ -n "$expected_text" ]] && ! grep -qF -- "$expected_text" <<<"$output"; then
    echo "FAIL: $name — output missing '$expected_text'" >&2
    echo "$output" | head -8 >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok: $name"
}

tmp="${TMPDIR:-/tmp}"
sandbox="$(mktemp -d "${tmp%/}/bex-dashboard-ops-test.XXXXXX")"
trap 'rm -rf "$sandbox"' EXIT

# bundle_with <name> <file> <sed expression>: a copy of the fixture bundle with
# one file edited; prints the copy's page path.
bundle_with() {
  cp -R "$fixtures" "$sandbox/$1"
  if [[ -n "$2" ]]; then
    sed -e "$3" "$fixtures/$2" >"$sandbox/$1/$2"
  fi
  echo "$sandbox/$1/index.html"
}

# ledger_with <name> <sed expression>: the fixture ledger with one edit.
ledger_with() {
  sed -e "$2" "$fixtures/ledger.md" >"$sandbox/$1.md"
  echo "$sandbox/$1.md"
}

# routes_with <name> <sed expression>: the fixture URL ledger with one edit.
routes_with() {
  sed -e "$2" "$fixtures/routes-ledger.md" >"$sandbox/$1.md"
  echo "$sandbox/$1.md"
}

run() { # run <page> <ledger> [mode] [URL ledger]
  RENDER_DASHBOARD_URL="file://$1" RENDER_DASHBOARD_OPS_LEDGER="$2" \
    RENDER_DASHBOARD_ROUTES_LEDGER="${4:-$fixtures/routes-ledger.md}" "$script" "${3:-check}"
}

page="$fixtures/index.html"
ledger="$fixtures/ledger.md"

check "the fixture bundle matches its ledgers" 0 \
  "the 3 fragments and 4 enums bex mirrors match: 8 operations, 6 flags, 16 URLs, 4 fragments and 5 enums in 10 chunks (entry index-Ent1y-_A.js)" \
  run "$page" "$ledger"

# The crawl: a chunk reached only through two dynamic imports (entry ->
# Settings -> Rollback) and one named only in a preload list (Billing).
# A list that fails leaves these checks to fail rather than ending the run.
inventory="$(run "$page" "$ledger" list 2>&1)" || true
check "a chunk two dynamic imports deep is crawled" 0 '"name": "rollbackComparison"' echo "$inventory"
check "a chunk named only in a preload list is crawled" 0 '"name": "addPromotion"' echo "$inventory"
# Render's page maps the names its chunks import by to the files it serves
# (w1/256): the fixture's import map renames Rollback, git and the entry, which
# Billing imports by its mapped name, and the other chunks are fetched by the
# name they are imported by. The first check's "10 chunks (entry
# index-Ent1y-_A.js)" is the entry read once and reported by the file the page
# loads, and the rollbackComparison check above is a renamed chunk crawled.
check "a page without its import map fails on the first renamed chunk" 1 \
  "could not fetch file://$sandbox/no-map/assets/git-G1tEnum0.js" \
  run "$(bundle_with no-map index.html '/<script type="importmap">/,/<\/script>/d')" "$ledger"
check "an import map with no imports object fails closed" 1 "is not JSON with an imports object" \
  run "$(bundle_with bad-map index.html 's#"imports"#"scopes"#')" "$ledger"
# Root fields: an alias names its field, a fragment spread and the arguments'
# braces are skipped, an inline fragment's fields count, and a selection built
# at run time is marked.
fields() { python3 -I -c 'import json,sys; print([o["fields"] for o in json.load(sys.stdin)["operations"] if o["name"]==sys.argv[1]][0])' "$1" <<<"$inventory"; }
check "an aliased root field is read by its field name" 0 "['deploy', 'updateServerV2']" fields updateServer
check "an inline fragment's root fields count" 0 "['currentLiveDeploy', 'deploy', 'serverPlans']" fields rollbackComparison
check "root fields chosen at run time are marked" 0 "['\${...}', '__typename']" fields statusQuery

# Fragments and enums (w8-routine/m995). The deploy chunk holds Render's
# sandbox event fragments as gql literals, each interpolating what it spreads
# after its closing brace; the git chunk holds codegen's enums, whose keys equal
# their values and whose type names minification dropped.
fragment() { python3 -I -c 'import json,sys; print([(f["type"], " ".join(f["paths"]), f["families"]) for f in json.load(sys.stdin)["fragments"] if f["name"]==sys.argv[1]])' "$1" <<<"${2:-$inventory}"; }
selection() { python3 -I -c 'import json,sys; print([f["selection"] for f in json.load(sys.stdin)["fragments"] if f["name"]==sys.argv[1]])' "$1" <<<"$inventory"; }
enums() { python3 -I -c 'import json,sys; print([(" ".join(e["values"]), e["families"]) for e in json.load(sys.stdin)["enums"]])' <<<"$inventory"; }
check "a fragment's nested fields are read as paths" 0 \
  "[('SandboxLifecycleEvent', 'lifecycleType trigger source user user.id user.email user.avatarDownload user.avatarDownload.url', ['deploy'])]" \
  fragment sandboxLifecycleEventFields
check "a fragment's spreads are read, and the fragments interpolated after it are not" 0 \
  "[('SandboxEvent', '...sandboxEventFields ...sandboxLifecycleEventFields', ['deploy'])]" fragment allSandboxEvents
check "a fragment's selection is printed on one line, as a ledger row holds it" 0 \
  "['{ lifecycleType trigger source user { id email avatarDownload { url } } }']" selection sandboxLifecycleEventFields
check "a fragment in a string inside an interpolation is read" 0 "[('Server', 'id', ['hooks'])]" fragment serverFields
check "each enum's values are read, sorted" 0 "('API CLI DASHBOARD SDK SSH', ['git'])" enums
check "an enum the URL builders read is listed too" 0 "('cron static web', ['git'])" enums
# A selection's aliases, arguments and directives read as the field they are
# on; an inline fragment's fields sit under it.
deploy=assets/deploy-D3pl0yEv.js
check "an aliased, argument-bearing or directed field is the field it names" 0 \
  "[('SandboxLifecycleEvent', 'lifecycleType trigger source user user.id user.email user.avatarDownload user.avatarDownload.url', ['deploy'])]" \
  fragment sandboxLifecycleEventFields "$(run "$(bundle_with selection-forms "$deploy" 's#^    trigger$#    cause: trigger @include(if: true)#; s#avatarDownload {#avatarDownload(size: 64) {#')" "$ledger" list)"
check "an inline fragment's fields sit under it" 0 \
  "user user.id user.... on Member user.... on Member.email user.avatarDownload" \
  fragment sandboxLifecycleEventFields "$(run "$(bundle_with inline-fragment "$deploy" 's#^      email$#      ... on Member { email }#')" "$ledger" list)"
check "the same fragment in two chunks, reordered, is one fragment" 0 "['Billing', 'deploy']" \
  fragment sandboxEventFields "$(run "$(bundle_with same-twice assets/Billing-B1ll-ng0.js 's#^export{A};#var F=V`fragment sandboxEventFields on SandboxEvent { label, outcome timestamp id __typename }`;export{A};#')" "$ledger" list)"

# The four drift failures the job exists for.
check "a new operation fails and is named" 1 "no row: mutation brandNewThing (root fields thing; in Billing)" \
  run "$(bundle_with new-op assets/Billing-B1ll-ng0.js 's#^export{A};#var B=new Qe(V`mutation brandNewThing { thing }`);export{A,B};#')" "$ledger"
check "a removed operation fails and is named" 1 "subscription serviceEvents is no longer in Render's dashboard bundle" \
  run "$(bundle_with removed-op assets/index-Ent1y-_A.js 's#subscription serviceEvents#fragment serviceEvents on Service#')" "$ledger"
check "a new flag gate fails and is named" 1 "no row: flag brand-new-experiment (called from Settings)" \
  run "$(bundle_with new-flag assets/Settings-SeTT1ngs.js 's#Zq9(`okta-app-available`)#Zq9(`okta-app-available`)\&\&Zq9(`brand-new-experiment`)#')" "$ledger"
check "a removed flag gate fails and names the item to reopen" 1 \
  "flag gate postgres-parameter-overrides is gone from Render's dashboard bundle: Render made the feature GA or dropped it; reopen Reopen \`w2/066\` D2=A" \
  run "$(bundle_with removed-flag assets/index-Ent1y-_A.js 's#jx(`postgres-parameter-overrides`)#!0#')" "$ledger"

# The mirrored shapes' drift (w8-routine/m995): a listed fragment that gains or
# loses a field path or leaves, and a listed enum whose values no enum in the
# bundle has exactly. Each failure quotes its row's line and pointer.
row_line() { grep -n "^| \`$1\` |" "$ledger" | cut -d: -f1; }
lifecycle_row="$ledger:$(row_line sandboxLifecycleEventFields)"
check "a listed fragment that gains a field fails, naming its row and pointer" 1 \
  "$lifecycle_row: fragment sandboxLifecycleEventFields changed in deploy: gained apiKeyName; lost none; now \`{ lifecycleType trigger source apiKeyName user { id email avatarDownload { url } } }\`; reopen Trigger and source (\`w8-routine/m992\`)" \
  run "$(bundle_with fragment-gained "$deploy" 's#^    source$#    source\n    apiKeyName#')" "$ledger"
check "a listed fragment that loses a nested field fails" 1 \
  "$lifecycle_row: fragment sandboxLifecycleEventFields changed in deploy: gained none; lost user.avatarDownload, user.avatarDownload.url;" \
  run "$(bundle_with fragment-lost "$deploy" '/^      avatarDownload {$/,/^      }$/d')" "$ledger"
check "a listed fragment that leaves the bundle fails" 1 \
  "$ledger:$(row_line sandboxEventFields): fragment sandboxEventFields is no longer in Render's dashboard bundle; reopen The Events tab (\`w1/m658\`)" \
  run "$(bundle_with fragment-gone "$deploy" 's#fragment sandboxEventFields on#fragment sandboxEventFieldsV2 on#')" "$ledger"
check "a listed fragment's reordered, reformatted selection is no change" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with fragment-reordered "$deploy" '/^    trigger$/{N;s|\(.*\)\n\(.*\)|\2, # comment\n\1|;}; s#^      id$#      id,#')" "$ledger"
check "a fragment or an enum the ledger does not list is no change" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with unlisted "$deploy" 's#^export{J};#var Z=e`fragment brandNewFields on Thing { a b { c } }`,Y=function(e){return e.NEW=`NEW`,e}({});export{J};#')" "$ledger"
source_row="$ledger:$(row_line sandboxLifecycleEventFields.source)"
check "a listed enum that gains a value fails, naming the closest enum as a hint" 1 \
  "$source_row: enum sandboxLifecycleEventFields.source: no enum in Render's dashboard bundle has exactly API CLI DASHBOARD SDK SSH; the closest, in git, is API CLI DASHBOARD MCP SDK SSH: gained MCP, lost none (a hint only); reopen Trigger and source (\`w8-routine/m992\`)" \
  run "$(bundle_with enum-gained assets/git-Hq7mZ3cV.js 's#e.SSH=`SSH`,#e.SSH=`SSH`,e.MCP=`MCP`,#')" "$ledger"
check "a listed enum that loses a value fails" 1 \
  "$source_row: enum sandboxLifecycleEventFields.source: no enum in Render's dashboard bundle has exactly API CLI DASHBOARD SDK SSH; the closest, in git, is API CLI DASHBOARD SDK: gained none, lost SSH (a hint only)" \
  run "$(bundle_with enum-lost assets/git-Hq7mZ3cV.js 's#e.SSH=`SSH`,##')" "$ledger"
check "a listed enum that shares no value with any enum says so" 1 \
  "enum sandboxEventFields.outcome: no enum in Render's dashboard bundle has exactly ERROR IN_PROGRESS SUCCESS; no enum shares a value with it" \
  run "$(bundle_with enum-unshared assets/git-Hq7mZ3cV.js 's#e.ERROR=`ERROR`,e.IN_PROGRESS=`IN_PROGRESS`,e.SUCCESS=`SUCCESS`#e.FAILED=`FAILED`#')" "$ledger"
check "a listed enum's reordered members are no change" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with enum-reordered assets/git-Hq7mZ3cV.js 's#e.API=`API`,e.CLI=`CLI`,#e.CLI=`CLI`,e.API=`API`,#')" "$ledger"

# The change that motivated w8-routine/m995, replayed: the 2026-11-26 rows
# (no source, the old trigger enum) against a bundle shaped like 2026-12-24's.
# The trigger row fails on its own values although the source enum shares four
# of them and today's trigger enum two: a row holds only on an exact match.
replay_ledger="$(ledger_with replay-2026-11-26 's#trigger source user#trigger user#; /sandboxLifecycleEventFields.source/d; s#`CONNECTION GROUP_SUSPENDED IDLE_TIMEOUT MANUAL SYSTEM WORKSPACE_SUSPENDED`#`API CLI DASHBOARD IDLE_TIMEOUT SDK SYSTEM`#')"
replay="$(run "$page" "$replay_ledger" 2>&1)" && replay_exit=0 || replay_exit=$?
check "the 2026-11-26 ledger fails on today's bundle" 0 "exit 1" echo "exit $replay_exit"
check "the 2026-11-26 ledger fails on the gained source field" 0 \
  "fragment sandboxLifecycleEventFields changed in deploy: gained source; lost none;" echo "$replay"
check "the 2026-11-26 ledger fails on the trigger enum, the source enum only a hint" 0 \
  "enum sandboxLifecycleEventFields.trigger: no enum in Render's dashboard bundle has exactly API CLI DASHBOARD IDLE_TIMEOUT SDK SYSTEM; the closest, in git, is API CLI DASHBOARD SDK SSH: gained SSH, lost IDLE_TIMEOUT SYSTEM (a hint only)" \
  echo "$replay"
check "the 2026-11-26 ledger has exactly those two failures" 0 "0 without a row, 0 gone from the bundle, 2 mirrored fragments or enums changed, 0 malformed rows" \
  echo "$replay"

# A flag whose call sites moved to another chunk family is a notice, not a
# failure: Rollup re-splits chunks between Render deploys.
moved="$(bundle_with moved-flag assets/index-Ent1y-_A.js 's#kx(`skip-banner`)#!0#')"
sed -e 's#Zq9(`okta-app-available`)#Zq9(`okta-app-available`)\&\&Zq9(`skip-banner`)#' \
  "$fixtures/assets/Settings-SeTT1ngs.js" >"$sandbox/moved-flag/assets/Settings-SeTT1ngs.js"
check "a flag that moved to another chunk family passes with a notice" 0 \
  "flag skip-banner is now called from Settings (recorded: index)" run "$moved" "$ledger"

# Render's second flag mechanism: hooks from the frontendFlag chunk, whose
# values Render's server evaluates (allFrontendFlags). Each flag records which
# chunk's hooks read it; a route loader's flag counts like a hook call (w1/148).
hooks() { python3 -I -c 'import json,sys; print([f["hooks"] for f in json.load(sys.stdin)["flags"] if f["name"]==sys.argv[1]][0])' "$1" <<<"$inventory"; }
check "a frontend flag is read through the frontendFlag chunk" 0 "['frontendFlag']" hooks oauth_proxy
check "a frontend flag on a route loader is found" 0 "['frontendFlag']" hooks sandbox_shell
check "a featureflags flag is read through the featureflags chunk" 0 "['featureflags']" hooks okta-app-available
check "a new frontend flag gate fails and is named" 1 "no row: flag brand_new_flag (called from Settings)" \
  run "$(bundle_with new-frontend-flag assets/Settings-SeTT1ngs.js 's#So(`oauth_proxy`)#So(`oauth_proxy`)\&\&So(`brand_new_flag`)#')" "$ledger"
check "a removed frontend flag gate fails and names the item to reopen" 1 \
  "flag gate sandbox_shell is gone from Render's dashboard bundle: Render made the feature GA or dropped it; reopen A frontend flag on a route loader: compare \`w1/152\`" \
  run "$(bundle_with removed-frontend-flag assets/index-Ent1y-_A.js 's#Co(`sandbox_shell`)#null#')" "$ledger"

# A hook called with no argument answers every flag at once: the map of loaded
# flags or the list of those on. Render reads dashboard_repaint that way
# (w22/113). A literal read from the answer is a gate, chained or through the
# local bound to it in that local's block, and never outside the block.
map_hook='s#import{o as So}from#import{o as So,l as Lm,i as Ls}from#'
check "a flag read from the map of loaded flags is found" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with map-read assets/Settings-SeTT1ngs.js "$map_hook"'; s#So(`oauth_proxy`)#(()=>{let e=Lm();return e===void 0?!1:e.get(`oauth_proxy`)===!0})()#')" "$ledger"
check "a flag read chained to the map hook's call is found" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with map-chained assets/Settings-SeTT1ngs.js "$map_hook"'; s#So(`oauth_proxy`)#Lm()?.get(`oauth_proxy`)#')" "$ledger"
check "a flag read from the list of flags on is found" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with list-read assets/Settings-SeTT1ngs.js "$map_hook"'; s#So(`oauth_proxy`)#(()=>{let a=Ls(),o=a.includes(`oauth_proxy`);return o})()#')" "$ledger"
check "a read through the map hook's local outside its block is no gate" 1 \
  "flag gate oauth_proxy is gone from Render's dashboard bundle" \
  run "$(bundle_with map-out-of-scope assets/Settings-SeTT1ngs.js "$map_hook"'; s#So(`oauth_proxy`)#(()=>{let e=Lm();return e})()\&\&(e=>e.get(`oauth_proxy`))(new Map)#')" "$ledger"

# Flag calls are found under whatever local name the caller imports a hook as.
check "a flag call under another local import name is found" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with renamed-local assets/Settings-SeTT1ngs.js 's#Zq9#$q_0#g')" "$ledger"
check "a flag call through a namespace import is found" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with namespace assets/Settings-SeTT1ngs.js 's#import{r as Zq9}from#import*as FF from#; s#Zq9(#FF.r(#')" "$ledger"

# What the parser no longer recognizes fails with a message naming it.
check "a page with no entry script fails" 1 "no <script src=…assets/index-*.js>" \
  run "$(bundle_with no-entry index.html 's#assets/index-Ent1y-_A.js#assets/main.js#')" "$ledger"
check "an entry script that cannot be fetched fails" 1 "could not fetch file://$sandbox/missing-entry/assets/index-Ent1y-_A.js" \
  run "$(bundle_with missing-entry '' '' && rm "$sandbox/missing-entry/assets/index-Ent1y-_A.js")" "$ledger"
check "an unreachable page fails" 1 "could not fetch file://$sandbox/absent.html" run "$sandbox/absent.html" "$ledger"
check "a renamed featureflags chunk fails closed" 1 "want one featureflags-*.js chunk in the import graph, found none" \
  run "$(cp -R "$fixtures" "$sandbox/renamed-chunk" && cd "$sandbox/renamed-chunk/assets" &&
    mv featureflags-F1agsAbC.js flaghooks-F1agsAbC.js && sed -i.bak 's#featureflags-F1agsAbC#flaghooks-F1agsAbC#g' ./*.js &&
    echo "$sandbox/renamed-chunk/index.html")" "$ledger"
check "a featureflags export shape this parser cannot read fails closed" 1 "its export shape changed" \
  run "$(bundle_with export-shape assets/featureflags-F1agsAbC.js 's#export{g as a,p as i,h as n,d as o,f as r,m as t};#export default {g,p,h,d,f,m};#')" "$ledger"
check "a renamed frontendFlag chunk fails closed" 1 "want one frontendFlag-*.js chunk in the import graph, found none" \
  run "$(cp -R "$fixtures" "$sandbox/renamed-frontend" && cd "$sandbox/renamed-frontend/assets" &&
    mv frontendFlag-Fr0ntF1g.js uiFlags-Fr0ntF1g.js && sed -i.bak 's#frontendFlag-Fr0ntF1g#uiFlags-Fr0ntF1g#g' ./*.js &&
    echo "$sandbox/renamed-frontend/index.html")" "$ledger"
check "a frontendFlag chunk that no longer reads allFrontendFlags fails closed" 1 \
  "frontendFlag has no export{…} clause over allFrontendFlags" \
  run "$(bundle_with frontend-marker assets/frontendFlag-Fr0ntF1g.js 's#allFrontendFlags#frontendSettings#g')" "$ledger"
check "no frontend flag call fails closed" 1 "no chunk calls a frontendFlag hook with a flag name" \
  run "$(cp -R "$fixtures" "$sandbox/no-frontend-calls" && sed -E -i.bak 's#(So|Co)\(`[a-z_]*`#\1(e#g' "$sandbox"/no-frontend-calls/assets/*.js &&
    echo "$sandbox/no-frontend-calls/index.html")" "$ledger"
check "no flag call at all fails closed" 1 "no chunk calls a featureflags hook with a flag name" \
  run "$(cp -R "$fixtures" "$sandbox/no-calls" && sed -E -i.bak 's#(jx|Mx|kx|Zq9)\(`[a-z-]*`#\1(e#g' "$sandbox"/no-calls/assets/*.js &&
    echo "$sandbox/no-calls/index.html")" "$ledger"
check "an anonymous operation fails and names its chunk" 1 "anonymous query in Billing" \
  run "$(bundle_with anonymous-op assets/Billing-B1ll-ng0.js 's#^export{A};#var B=new Qe(V`query { anonThing }`);export{A,B};#')" "$ledger"
check "an anonymous operation with variables fails" 1 "anonymous subscription in index" \
  run "$(bundle_with anonymous-sub assets/index-Ent1y-_A.js 's#query server#subscription($x: String!) { anonSub } query server#')" "$ledger"
check "an anonymous operation with directives fails" 1 "anonymous query in Billing" \
  run "$(bundle_with anonymous-dir assets/Billing-B1ll-ng0.js 's#^export{A};#var B=new Qe(V`query @client { anonDir }`);export{A,B};#')" "$ledger"
check "a nested subscription field is not an anonymous operation" 1 "no row: query nestedOp" \
  run "$(bundle_with nested-sub assets/Billing-B1ll-ng0.js 's#^export{A};#var B=new Qe(V`query nestedOp { subscription { x } }`);export{A,B};#')" "$ledger"
check "a fragment holding a subscription field is not an anonymous operation" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with frag-sub assets/Billing-B1ll-ng0.js 's#^export{A};#var F=V`fragment AccountSub on Account { subscription { id } }`;export{A};#')" "$ledger"
check "a JS call shaped like an operation is not one" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with js-call assets/Billing-B1ll-ng0.js 's#^export{A};#var q=query({a:1});export{A};#')" "$ledger"
check "a JS method named query or mutation is not an anonymous operation" 0 "every operation, flag and URL has a row" \
  run "$(bundle_with js-method assets/Billing-B1ll-ng0.js 's#^export{A};#class X{query(){return}mutation(x){foo}}export{A};#')" "$ledger"
check "no fragment at all fails closed" 1 "found no named GraphQL fragment in 10 chunks" \
  run "$(cp -R "$fixtures" "$sandbox/no-fragments" && sed -E -i.bak 's#fragment ([A-Za-z])#fragmnt \1#g' "$sandbox"/no-fragments/assets/*.js &&
    echo "$sandbox/no-fragments/index.html")" "$ledger"
check "no enum at all fails closed" 1 "found no TypeScript string enum in 10 chunks" \
  run "$(bundle_with no-enums assets/git-Hq7mZ3cV.js 's#{return e\.#{return(e).#g')" "$ledger"
check "a fragment name with two shapes fails, naming both chunks" 1 \
  "fragment sandboxEventFields is \`on SandboxEvent { id }\` in Billing and \`on SandboxEvent { id timestamp outcome label __typename }\` in deploy; the ledger rows fragments by name" \
  run "$(bundle_with two-shapes assets/Billing-B1ll-ng0.js 's#^export{A};#var F=V`fragment sandboxEventFields on SandboxEvent { id }`;export{A};#')" "$ledger"
check "a fragment whose selection does not parse fails" 1 "fragment sandboxEventFields in deploy: an empty selection set" \
  run "$(bundle_with bad-fragment "$deploy" '/^  fragment sandboxEventFields/,/^  }$/{/^    /d;}')" "$ledger"
check "an operation whose selection set does not parse fails" 1 "query server in index: no selection set" \
  run "$(bundle_with bad-op assets/index-Ent1y-_A.js 's#query server($id: String!) {#query server($id: String!) [#')" "$ledger"
check "a selection set that ends early fails" 1 "query server in index: unexpected" \
  run "$(bundle_with open-op assets/index-Ent1y-_A.js 's#^    server(id: $id) {#    server(id: $id) {{#')" "$ledger"

# The ledger's rules.
check "a gap row with no board item fails" 1 "gap row names no board item" \
  run "$page" "$(ledger_with gap-unowned 's#| gap | `w1/m646` |#| gap | nobody yet |#')"
check "a placeholder pointer fails" 1 "matched row has no pointer" \
  run "$page" "$(ledger_with placeholder 's#| `server` | query | matched | .* |#| `server` | query | matched | TBD |#')"
check "a non-goal row must cite DO_NOT_DO or ADR018" 1 "non-goal row cites neither" \
  run "$page" "$(ledger_with non-goal 's#DO_NOT_DO: ADR071 tenant billing credits#we decided#')"
check "a partial row must name what owns the rest" 1 "partial row names neither" \
  run "$page" "$(ledger_with partial 's#| `addPromotion` | mutation | non-goal | .* |#| `addPromotion` | mutation | partial | some of it |#')"
check "a flagged operation row must name a flag from the Flag table" 1 "flagged row names no flag from the Flag table" \
  run "$page" "$(ledger_with flagged-op 's#| `rollbackComparison` | query | gap | `w1/m646` |#| `rollbackComparison` | query | flagged | `some-other-flag` |#')"
check "a flag row that is not flagged fails" 1 "flag skip-banner has disposition 'matched', want flagged" \
  run "$page" "$(ledger_with flag-matched 's#| `skip-banner` | `index` | flagged |#| `skip-banner` | `index` | matched |#')"
check "a flag row must name what to reopen" 1 "flag skip-banner names no board item or ADR018 row to reopen" \
  run "$page" "$(ledger_with flag-pointer "s#Compare bex's banner (ADR018 § Billing \& invoicing: Unpaid invoice, suspension and recovery)#compare the banner#")"
check "an unknown disposition fails" 1 "disposition 'done' is not one of" \
  run "$page" "$(ledger_with done-word 's#| `server` | query | matched |#| `server` | query | done |#')"
check "a wrong kind fails" 1 "want \`name\` | query, mutation or subscription" \
  run "$page" "$(ledger_with kind 's#| `server` | query |#| `server` | mutations |#')"
check "a duplicate row fails" 1 "second row for query server" \
  run "$page" "$(ledger_with duplicate 's#^| `statusQuery` |#| `server` | query | matched | ADR018 § Services \& lifecycle: Get service |\
| `statusQuery` |#')"
check "a row with a missing cell fails" 1 "3 cells, want 4" \
  run "$page" "$(ledger_with short-row 's#| `server` | query | matched |#| `server` | matched |#')"
check "a ledger with no Flag table fails" 1 "found no Operation or no Flag rows" \
  run "$page" "$(grep -v '^| `[a-z0-9_-]*` | `' "$ledger" >"$sandbox/no-flags.md"; echo "$sandbox/no-flags.md")"
check "a row outside any table fails" 1 "a row outside an Operation, Flag, Fragment or Enum table" \
  run "$page" "$(ledger_with stray-row '/^## Operations$/i\
| `stray` | `{ x }` | `w1/m658` |
')"
# The Fragment and Enum tables' rules (w8-routine/m995).
check "a fragment row whose key is no fragment name fails" 1 "fragment 'sandbox-event-fields' is not a fragment name" \
  run "$page" "$(ledger_with fragment-key 's#^| `sandboxEventFields` |#| `sandbox-event-fields` |#')"
check "a fragment row whose selection does not parse fails" 1 \
  "fragment sandboxEventFields's selection \`{ id timestamp outcome label __typename\` is not a \`{ … }\` selection set" \
  run "$page" "$(ledger_with fragment-unparsed 's#`{ id timestamp outcome label __typename }`#`{ id timestamp outcome label __typename`#')"
check "a fragment row with text after its selection fails" 1 "('id' after it)" \
  run "$page" "$(ledger_with fragment-trailing 's#`{ id timestamp outcome label __typename }`#`{ id timestamp outcome label __typename } id`#')"
check "a fragment row whose selection is not code fails" 1 "is not a \`{ … }\` selection set" \
  run "$page" "$(ledger_with fragment-ticks 's#`{ id timestamp outcome label __typename }`#{ id timestamp outcome label __typename }#')"
check "a second row for a fragment fails" 1 "second row for fragment sandboxEventFields (first at line" \
  run "$page" "$(ledger_with fragment-twice 's#^| `sandboxEventFields` |\(.*\)$#| `sandboxEventFields` |\1\
| `sandboxEventFields` |\1#')"
check "a fragment row with a placeholder pointer fails" 1 \
  "fragment row names no board item (wN/mN or wN/NNN) or ADR018 row that mirrors it" \
  run "$page" "$(ledger_with fragment-tbd 's#^\(| `sandboxEventFields` | `[^`]*`\) | .* |$#\1 | TBD |#')"
check "a fragment row with a missing cell fails" 1 "2 cells, want 3" \
  run "$page" "$(ledger_with fragment-short 's#^| `sandboxEventFields` | `[^`]*` |#| `sandboxEventFields` |#')"
check "an enum row whose key names no field fails" 1 "enum 'sandboxEventFields' is not \`fragment.field\`" \
  run "$page" "$(ledger_with enum-key 's#^| `sandboxEventFields.outcome` |#| `sandboxEventFields` |#')"
check "an enum row naming no listed fragment's field fails" 1 \
  "enum sandboxEventFields.result reads no field of a fragment in the Fragment table" \
  run "$page" "$(ledger_with enum-field 's#^| `sandboxEventFields.outcome` |#| `sandboxEventFields.result` |#')"
check "an enum row naming an unlisted fragment fails" 1 \
  "enum serverFields.id reads no field of a fragment in the Fragment table" \
  run "$page" "$(ledger_with enum-fragment 's#^| `sandboxEventFields.outcome` |#| `serverFields.id` |#')"
check "an enum row with no values fails" 1 "enum sandboxEventFields.outcome has no values" \
  run "$page" "$(ledger_with enum-empty 's#| `ERROR IN_PROGRESS SUCCESS` |#|  |#')"
check "a second row for an enum fails" 1 "second row for enum sandboxLifecycleEventFields.source (first at line" \
  run "$page" "$(ledger_with enum-twice 's#^| `sandboxLifecycleEventFields.source` |\(.*\)$#| `sandboxLifecycleEventFields.source` |\1\
| `sandboxLifecycleEventFields.source` |\1#')"
check "an enum row with a placeholder pointer fails" 1 "enum row names no board item (wN/mN or wN/NNN) or ADR018 row that mirrors it" \
  run "$page" "$(ledger_with enum-tbd 's#^\(| `sandboxLifecycleEventFields.source` | `[^`]*`\) | .* |$#\1 | unknown |#')"
RENDER_DASHBOARD_OPS_LEDGER="$sandbox/absent.md" check "a missing ledger fails" 1 "does not exist" "$script"

# Dashboard URLs (w3/m704). Each source: the urls chunk's builders (a
# constant, an arrow, a builder calling a builder, an enum imported from another
# chunk), the route tables (a child joined to its parent, children named by a
# constant, a path that is an imported or a local constant), a create menu's
# path, and side navigation's hrefPatterns in a function body.
url() { python3 -I -c 'import json,sys; print([(u["sources"], u["query"]) for u in json.load(sys.stdin)["urls"] if u["pattern"]==sys.argv[1]])' "$1" <<<"$inventory"; }
urls_matching() { python3 -I -c 'import json,re,sys; print([u["pattern"] for u in json.load(sys.stdin)["urls"] if re.search(sys.argv[1], u["pattern"])])' "$1" <<<"$inventory"; }
check "a builder calling a builder keeps the hash in the pattern" 0 "[(['builder'], [])]" url '/w/:param/settings#team-members'
check "an enum imported from another chunk fills a segment" 0 "[(['builder', 'route'], [])]" url '/web/:param/*'
check "a query is split off and its names kept" 0 "[(['builder'], ['plan'])]" url /billing/update-plan
check "segments known only at run time become :param" 0 "[(['builder'], [])]" url '/:param/:param/deploys/:param'
check "a router's :name becomes :param and a child joins its parent without the splat" 0 "[(['route'], [])]" \
  url '/web/:param/metrics/:param'
check "route children named by a constant are read" 0 "[(['route'], [])]" url '/web/:param/events'
check "a create menu's path is a link" 0 "[(['link'], [])]" url /web/new
check "hrefPatterns in a function body are read" 0 "[(['nav'], [])]" url '/w/:param/settings/*'
check "one URL from two chunks is one pattern" 0 "[(['builder', 'nav'], [])]" url '/w/:param/settings'
check "an asset, an API path, an external URL and a bare segment are not URLs" 0 "[]" \
  urls_matching 'assets|graphql|render\.com|rollback|^[^/]'
unread() { python3 -I -c 'import json,sys; print([(u["source"], u["expression"], u["missing"]) for u in json.load(sys.stdin)["unresolved_urls"]])' <<<"$inventory"; }
check "a local route path is reported by name, never dropped" 0 "[('route', 't', 'the local variable t')]" unread
check "an unread route path is a notice that does not fail the check" 0 \
  "::notice title=Render dashboard URL not read::route in index: t (the local variable t)" run "$page" "$ledger"

# The URL drift the job exists for.
check "a new URL fails and is named" 1 "no row: URL /brand-new-page (from builder in urls)" \
  run "$(bundle_with new-url assets/urls-Ur1s_bCd.js 's#,j=`/env-groups`;#,j=`/env-groups`,z=`/brand-new-page`;#; s#p as O}#p as O,z as P}#')" "$ledger"
check "a removed URL fails and is named" 1 \
  "URL /w/:param/billing/update-plan-preview is no longer in Render's dashboard bundle (pointer: \`w3/m708\`)" \
  run "$(bundle_with removed-url assets/index-Ent1y-_A.js 's#{path:`/w/:ownerId/billing/update-plan-preview`,Component:Ap},##')" "$ledger"
check "a route path that is a local constant is resolved" 1 "no row: URL /env-groups-v2 (from route in index)" \
  run "$(bundle_with local-constant assets/index-Ent1y-_A.js 's#Kr=`/env-groups`#Kr=`/env-groups-v2`#')" "$ledger"
check "a route path that is a constant imported from the urls chunk is resolved" 1 \
  "no row: URL /billing-v2 (from builder, route in index, urls)" \
  run "$(bundle_with imported-constant assets/urls-Ur1s_bCd.js 's#o=`/billing`#o=`/billing-v2`#')" "$ledger"

# What the URL parser no longer recognizes fails with a message naming it.
check "a bundle with no urls chunk fails closed" 1 "want one urls-*.js chunk in the import graph, found none" \
  run "$(cp -R "$fixtures" "$sandbox/no-urls" && cd "$sandbox/no-urls/assets" &&
    mv urls-Ur1s_bCd.js links-Ur1s_bCd.js && sed -i.bak 's#urls-Ur1s_bCd#links-Ur1s_bCd#g' ./*.js &&
    echo "$sandbox/no-urls/index.html")" "$ledger"
check "a urls chunk with no export clause fails closed" 1 "urls has no export{…} clause" \
  run "$(bundle_with no-url-exports assets/urls-Ur1s_bCd.js 's#^export{.*};$#window.urls={};#')" "$ledger"
check "a bundle with no route object fails closed" 1 "found no route object" \
  run "$(bundle_with no-routes assets/index-Ent1y-_A.js 's#Component:#Comp:#g; s#element:#elem:#g; s#loader:#load:#g; s#children:#kids:#g')" "$ledger"
check "a chunk whose brackets do not balance fails closed" 1 "index: an unmatched } at offset" \
  run "$(bundle_with unbalanced assets/index-Ent1y-_A.js 's#^function Inner#}function Inner#')" "$ledger"

# The URL ledger's rules.
check "a URL row with a query is malformed" 1 "\`/billing/update-plan?plan=professional\` is not a \`/path\` pattern" \
  run "$page" "$ledger" check "$(routes_with query 's#| `/billing/update-plan` |#| `/billing/update-plan?plan=professional` |#')"
check "a URL row with a router's :name is malformed" 1 "\`/env-group/:id\` is not a \`/path\` pattern" \
  run "$page" "$ledger" check "$(routes_with param-name 's#| `/env-group/:param` |#| `/env-group/:id` |#')"
check "a URL row without backticks is malformed" 1 "/env-groups is not a \`/path\` pattern" \
  run "$page" "$ledger" check "$(routes_with no-ticks 's#| `/env-groups` |#| /env-groups |#')"
check "a second row for a URL fails" 1 "second row for URL /env-groups" \
  run "$page" "$ledger" check "$(routes_with duplicate-url 's#^| `/env-groups` |\(.*\)$#| `/env-groups` |\1\
| `/env-groups` |\1#')"
check "a URL gap row with no board item fails" 1 "gap row names no board item" \
  run "$page" "$ledger" check "$(routes_with url-gap 's#| gap | `w3/m705` |#| gap | later |#')"
check "a matched URL row must name the bex route" 1 "matched row for URL /env-groups names no bex route" \
  run "$page" "$ledger" check "$(routes_with no-route 's#| `/env-groups` | `/env-groups` | matched |#| `/env-groups` | — | matched |#')"
check "a flagged URL row must name a flag from the Flag table" 1 "flagged row names no flag from the Flag table" \
  run "$page" "$ledger" check "$(routes_with url-flag 's#| flagged | `sandbox_shell` |#| flagged | a flag |#')"
check "a URL row with a missing cell fails" 1 "3 cells, want 4" \
  run "$page" "$ledger" check "$(routes_with url-short 's#| `/env-groups` | `/env-groups` |#| `/env-groups` |#')"
check "a URL table whose header drifts is not read, so its URLs have no row" 1 "found no Render URL rows" \
  run "$page" "$ledger" check "$(routes_with url-header 's#^| Render URL | bex | Disposition | Pointer |$#| Render URL | bex | Disposition | Note |#')"
check "a file with no URL table fails" 1 "found no Render URL rows" run "$page" "$ledger" check "$ledger"
RENDER_DASHBOARD_ROUTES_LEDGER="$sandbox/absent-routes.md" check "a missing URL ledger fails" 1 "absent-routes.md does not exist" "$script"

# The committed ledgers themselves, offline: every row is well formed, and a
# bundle built from their rows (each operation in the entry chunk, each flag
# called there through both flag chunks' hooks, each fragment and enum bex
# mirrors as its row has it, each URL a builder of the urls chunk) reads back
# as all dispositioned and matching. The live comparison is the weekly job's;
# this catches a bad row on the push that adds it.
committed="$sandbox/committed"
mkdir -p "$committed/assets"
cp "$fixtures/index.html" "$committed/index.html"
cp "$fixtures/assets/hooks-HooK5x9Q.js" "$fixtures/assets/featureflags-F1agsAbC.js" "$fixtures/assets/frontendFlag-Fr0ntF1g.js" \
  "$committed/assets/"
# The URL table's patterns, each a builder of the urls chunk, and the first one
# also a route.
awk '/^\| Render URL \| bex \| Disposition \| Pointer \|$/ { table = 1; next } !/^\|/ { table = 0 }
  table && /^\| `\// { split($0, cell, "|"); gsub(/[` ]/, "", cell[2]); print cell[2] }' "$committed_routes" >"$sandbox/committed-urls.txt"
{
  awk '{ printf "%su%d=`%s`", (NR > 1 ? "," : "var "), NR, $0 } END { print ";" }' "$sandbox/committed-urls.txt"
  awk '{ printf "%su%d", (NR > 1 ? "," : "export{"), NR } END { print "};" }' "$sandbox/committed-urls.txt"
} >"$committed/assets/urls-Ur1s_bCd.js"
{
  echo 'import{n as Qe,y as V}from"./hooks-HooK5x9Q.js";import{t as Mx}from"./featureflags-F1agsAbC.js";import{o as So}from"./frontendFlag-Fr0ntF1g.js";import{u1 as Ux}from"./urls-Ur1s_bCd.js";'
  echo "var Rt0={app:Ux,routes:[{path:\`$(head -1 "$sandbox/committed-urls.txt")\`,Component:Ux}]};"
  # Each row by the table its header names: an operation selecting a field, a
  # flag read through both flag chunks' hooks, a fragment with its row's
  # selection, and an enum with its row's values.
  awk -F'|' '!/^\|/ { table = ""; next } /^\|[ :|-]+\|$/ { next }
    { key = $2; gsub(/[` ]/, "", key) }
    key ~ /^(Operation|Flag|Fragment|Enum)$/ { table = key; next }
    table == "Operation" { kind = $3; gsub(/ /, "", kind); printf "new Qe(V`\n  %s %s {\n    x\n  }\n`);\n", kind, key }
    table == "Flag" { printf "Mx(`%s`,e);So(`%s`);\n", key, key }
    table == "Fragment" { selection = $3; gsub(/^ *`|` *$/, "", selection); printf "V`\n  fragment %s on Mirrored %s\n`;\n", key, selection }
    table == "Enum" {
      count = split($3, values, /[` ]+/); printf "var e%d=function(e){return ", NR
      for (i = 1; i <= count; i++) if (values[i] != "") printf "e.v%d=`%s`,", i, values[i]
      print "e}({});"
    }' "$committed_ledger"
} >"$committed/assets/index-Ent1y-_A.js"
check "the committed ledgers are well formed" 0 \
  "every operation, flag and URL has a row, and the $(grep -c '^| `[A-Za-z_][A-Za-z0-9_]*` | `{' "$committed_ledger") fragments and" \
  run "$committed/index.html" "$committed_ledger" check "$committed_routes"

if [[ "$failures" -gt 0 ]]; then
  echo "$failures render-dashboard-ops test(s) failed" >&2
  exit 1
fi
echo "all render-dashboard-ops tests passed"
