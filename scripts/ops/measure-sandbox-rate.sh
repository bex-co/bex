#!/usr/bin/env bash
# Production proof leg for w22/m443, at the table Render raised on 2026-12-21
# (w41/010): sandbox API calls are rate limited per user and per operation at
# Render's documented rates (render.com/docs/sandboxes-limits), not by
# bex-api's general budget.
#
#   1. 600 execs inside a minute, spread over three sandboxes of the one user,
#      through the public path the Render CLI and SDK use (mint a run connect
#      token, redeem it): none is rate limited, and the ssh-gateway refuses
#      none. Before w22/m443 the mints shared the general 500 a minute and the
#      redeems an IP budget of 60 a minute; before w22/m623 the gateway held
#      one user to 5 concurrent streams a replica. Both bounds are per user,
#      so three sandboxes test them as one would, without one sandbox's own
#      CPU deciding the time (see exec_sandboxes below).
#   2. A burst of 200 creates inside a few seconds, alternating between two
#      API keys of one user: none is rate limited, as Render's 6,000 a minute
#      admits them all (Render's 100 a minute before 2026-12-21 refused about
#      half), and each create the rate limiter admits reports the create
#      class's bucket of 6,000 in RateLimit-Limit. Each bex-api replica's own
#      count of POST /v1/sandboxes counts the creates it admitted (one its rate
#      limiter refuses never reaches the route), so the leg reads it before
#      and after the burst to show that every replica admitted its share.
#   3. The user's one bucket refuses on both keys, whichever replica answers.
#      Refusing a create would take more than 6,000 inside a minute, which the
#      leg does not send production, so it uses the one class Render kept
#      small: 40 captures of a sandbox that does not exist, alternating between
#      the two keys. The capture class (10 a minute) is charged before the
#      sandbox is looked up, so a capture it admits answers the handler's own
#      4xx and captures nothing. The first 10 are admitted, captures past the
#      user's bucket are refused with the rate limiter's 429
#      (`id: rate_limited`, with Retry-After) on both keys, and no more are
#      admitted than one bucket of 10 and its refill over the seconds the
#      burst took, though at least two replicas admitted some: every replica
#      takes from one bucket kept in control-plane Postgres (w8/m579, w22/021),
#      where buckets kept per replica would admit up to 10 each.
#
# The creates start no sandbox: the group is first held at a concurrencyLimit
# of 1 by the leg's running sandboxes, so every create the rate limiter
# admits is refused by the group with its own 429 (its message names the group's
# concurrency limit; REST carries only Render's codes, w8/411). The rate limit
# is charged before that check, which is what makes the two 429s
# distinguishable here.
#
# Run by sandbox-measure.yml (leg `rate`) through
# scripts/ops/verify-sandbox-isolation-live.sh with BEX_VERIFY_SHARED_USER_KEYS=1,
# which makes workspace A's owner one user with two API keys. Three sandboxes,
# everything printed as `MEASURE <name> <json>`.

cd "$(dirname "$0")/../.."
# shellcheck source=lib/sandbox-measure.sh
. scripts/ops/lib/sandbox-measure.sh

: "${BEX_WS_A_OWNER_SECOND_TOKEN:?set BEX_WS_A_OWNER_SECOND_TOKEN (run the live wrapper with BEX_VERIFY_SHARED_USER_KEYS=1)}"
printf 'header = "Authorization: Bearer %s"\n' "$BEX_WS_A_OWNER_SECOND_TOKEN" >"$fixture_dir/owner2.curl"

execs="${BEX_MEASURE_RATE_EXECS:-600}"
# How many execs the client keeps in flight, as an agent running commands in
# parallel does, and over how many sandboxes. In one sandbox, waves of 20 sent
# 600 in 88 s (run 45408380111) and 40 in flight 600 in 70 s (run 45410280739),
# every exec answered both times: an exec of `true` costs a gVisor sandbox about
# 0.12 s of its own CPU, and the sandbox sat at its 1 CPU limit for the whole
# burst, so one sandbox runs about 520 a minute however many are in flight.
# Most of that CPU is bex's exec wrapper, which starts about 14 processes in
# the sandbox for one command, not `runsc exec`, which runs in containerd's
# cgroup (w22/040); the leg prints it as `MEASURE execCpu`.
exec_parallel="${BEX_MEASURE_RATE_EXEC_PARALLEL:-40}"
exec_sandboxes="${BEX_MEASURE_RATE_EXEC_SANDBOXES:-3}"
[[ "$exec_sandboxes" =~ ^[1-9][0-9]?$ ]] || fail "BEX_MEASURE_RATE_EXEC_SANDBOXES must be a whole number from 1 to 99"
creates="${BEX_MEASURE_RATE_CREATES:-200}"
create_parallel="${BEX_MEASURE_RATE_CREATE_PARALLEL:-30}"
captures="${BEX_MEASURE_RATE_CAPTURES:-40}"
capture_parallel="${BEX_MEASURE_RATE_CAPTURE_PARALLEL:-20}"

# rate_limited <status> <body file>: true when the answer is the rate limiter's
# 429, which carries `id: rate_limited` and no domain code.
rate_limited() {
  [ "$1" = 429 ] && [ "$(jq -r '.id // empty' "$2" 2>/dev/null)" = rate_limited ]
}

# count <burst> <verdict>: how many of a create or capture burst's results have
# that verdict; statuses <burst>: the tally of its results' first two fields.
count() { cat "$fixture_dir/$1"/*.result | awk -v v="$2" '$2 == v' | wc -l | tr -d ' '; }
statuses() { cat "$fixture_dir/$1"/*.result | awk '{print $1 "/" $2}' | sort | uniq -c | awk '{printf "%s x%s ", $2, $1}'; }

echo "==> $exec_sandboxes running sandboxes in one group"
sandbox_ids=("$(create_sandbox "$fixture_dir/sandbox-1.json" '{"type":"deny-all"}')")
group_id="$(jq -er '.sandboxGroupId' "$fixture_dir/sandbox-1.json")"
for i in $(seq 2 "$exec_sandboxes"); do
  sandbox_ids+=("$(create_sandbox "$fixture_dir/sandbox-$i.json" '{"type":"deny-all"}' "\"sandboxGroupId\":\"$group_id\"")")
done
# create_sandbox registers each for termination in the subshell that $(…) runs
# it in, which the parent never sees: register them here.
measure_ids+=("${sandbox_ids[@]}")
for sandbox_id in "${sandbox_ids[@]}"; do
  wait_status "$sandbox_id" running 300
  sandbox_exec "$sandbox_id" true "$fixture_dir/warm-$sandbox_id.txt" || fail "the first exec in sandbox $sandbox_id did not complete: $(head -c 300 "$fixture_dir/warm-$sandbox_id.txt.sse" 2>/dev/null)"
done
# What the burst costs the sandboxes themselves (w22/040): each pod cgroup's CPU
# counter, the one billed as sandbox_pod_cpu_usage_seconds_total, before and after.
exec_pods=() exec_nodes=() cpu_before=()
for sandbox_id in "${sandbox_ids[@]}"; do
  read -r pod node _ <<<"$(find_pod "$sandbox_id")"
  exec_pods+=("$pod") exec_nodes+=("$node") cpu_before+=("$(pod_cpu_new "$pod" "$node")")
done

echo "==> $execs execs inside a minute, $exec_parallel in flight over $exec_sandboxes sandboxes"
mkdir "$fixture_dir/exec"
# one_exec <n>: mint and redeem one `true` in sandbox n mod $exec_sandboxes, and
# write "<mint status> <redeem status> <limited|ok|failed>" to exec/<n>.result.
one_exec() {
  trap - ERR # a failed request is a recorded result here, not an error to report
  local out="$fixture_dir/exec/$1" sandbox_id="${sandbox_ids[$(($1 % exec_sandboxes))]}" mint redeem=000 verdict=failed
  mint="$(curl --config "$fixture_dir/owner.curl" --silent --show-error --max-time 60 --request POST \
    --header 'Content-Type: application/json' --data '{"command":"true"}' \
    --output "$out.mint" --write-out '%{http_code}' \
    "$api_url/v1/sandboxes/$sandbox_id/runs/stream/token?ownerId=$BEX_WORKSPACE_A" 2>/dev/null)" || mint=000
  if rate_limited "$mint" "$out.mint"; then
    verdict=limited
  elif [ "$mint" = 201 ]; then
    printf 'header = "Authorization: Bearer %s"\n' "$(jq -r '.token' "$out.mint")" >"$out.curl"
    redeem="$(curl --config "$out.curl" --silent --show-error --max-time 60 --request POST \
      --header 'Accept: text/event-stream' --header 'Content-Type: application/json' --data '{"command":"true"}' \
      --output "$out.sse" --write-out '%{http_code}' "$(jq -r '.uri' "$out.mint")" 2>/dev/null)" || redeem=000
    if rate_limited "$redeem" "$out.sse"; then
      verdict=limited
    elif [ "$redeem" = 200 ] && grep -q '"exit_code":0' "$out.sse"; then
      verdict=ok
    fi
  fi
  printf '%s %s %s\n' "$mint" "$redeem" "$verdict" >"$out.result"
}
exec_started="$SECONDS"
in_flight "$execs" "$exec_parallel" one_exec
exec_seconds=$((SECONDS - exec_started))
exec_ok="$(cat "$fixture_dir"/exec/*.result | grep -c ' ok$' || true)"
exec_limited="$(cat "$fixture_dir"/exec/*.result | grep -c ' limited$' || true)"
measure execs "$(jq -cn --argjson sent "$execs" --argjson ok "$exec_ok" --argjson limited "$exec_limited" --argjson s "$exec_seconds" \
  --argjson sandboxes "$exec_sandboxes" --argjson inFlight "$exec_parallel" \
  --arg statuses "$(statuses exec)" \
  '{sent: $sent, sandboxes: $sandboxes, inFlight: $inFlight, completed: $ok, rateLimited: $limited, seconds: $s, mintAndRedeemStatuses: $statuses}')"
# One sandbox measures what its own CPU carries, which then decides the time
# (w22/040): the rate limits are shown by spreading the execs over several.
if [ "$exec_sandboxes" -ge 2 ]; then
  check "the $execs execs were sent inside a minute" "$([ "$exec_seconds" -le 60 ] && echo true || echo false)" "they took $exec_seconds s; raise BEX_MEASURE_RATE_EXEC_PARALLEL"
fi
check "none of the $execs execs was rate limited" "$([ "$exec_limited" = 0 ] && echo true || echo false)" "$exec_limited were"
check "at least 95% of the execs completed with exit code 0" "$([ "$exec_ok" -ge $((execs * 95 / 100)) ] && echo true || echo false)" "$exec_ok of $execs"

# The node's cAdvisor refreshes a pod's row about every 15 s: two refreshes
# later the reading holds the whole burst. An idle sandbox adds about 0.004 s a
# second (ADR104 D8), which the per-exec figure carries.
sleep "${BEX_MEASURE_RATE_CPU_SETTLE:-30}"
cpu_used=()
for i in "${!exec_pods[@]}"; do
  cpu_used+=("$(awk -v a="${cpu_before[$i]}" -v b="$(pod_cpu_new "${exec_pods[$i]}" "${exec_nodes[$i]}")" \
    'BEGIN { if (a == "" || b == "") print "null"; else printf "%.3f", b - a }')")
done
measure execCpu "$(jq -cn --argjson used "[$(IFS=,; echo "${cpu_used[*]}")]" --argjson completed "$exec_ok" --argjson s "$exec_seconds" '
  {podCpuSeconds: $used, completed: $completed, seconds: $s}
  + if any($used[]; . == null) or $completed == 0 then {perExecCpuSeconds: null}
    else ($used | add) as $total | {perExecCpuSeconds: ($total / $completed * 10000 | round / 10000),
      coresDuringBurst: ($total / ([$s, 1] | max) * 100 | round / 100)} end')"

read -r -a api_pods <<<"$(kubectl -n "${BEX_API_NAMESPACE:-bex-system}" get pods -l app.kubernetes.io/name=bex-api \
  --field-selector=status.phase=Running -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || true)"
echo "==> hold the group at one slot, then $creates creates across the user's two API keys (${#api_pods[@]} bex-api replicas)"
expect_status 200 PATCH "/v1/sandbox-groups/$group_id" "$fixture_dir/group.json" \
  --header 'Content-Type: application/json' --data '{"concurrencyLimit":1}'
mkdir "$fixture_dir/create"
# one_create <n>: one create with the first key (odd n) or the second (even n);
# writes "<status> <limited|group|created|other>" to create/<n>.result.
one_create() {
  trap - ERR
  local out="$fixture_dir/create/$1" auth="$fixture_dir/owner.curl" status verdict=other
  [ $(($1 % 2)) = 0 ] && auth="$fixture_dir/owner2.curl"
  status="$(curl --config "$auth" --silent --show-error --max-time 60 --request POST \
    --header 'Content-Type: application/json' \
    --data "{\"ownerId\":\"$BEX_WORKSPACE_A\",\"networkPolicy\":{\"type\":\"deny-all\"},\"sandboxGroupId\":\"$group_id\"}" \
    --dump-header "$out.headers" --output "$out.json" --write-out '%{http_code}' "$api_url/v1/sandboxes" 2>/dev/null)" || status=000
  if rate_limited "$status" "$out.json"; then
    verdict=limited
  elif [ "$status" = 429 ] && jq -e '.message | test("^sandbox group \".*\" is at its concurrency limit")' "$out.json" >/dev/null 2>&1; then
    verdict=group
  elif [ "$status" = 201 ]; then
    verdict=created
  fi
  printf '%s %s %s\n' "$status" "$verdict" "$(($1 % 2))" >"$out.result"
}
routed_before=()
for pod in "${api_pods[@]}"; do routed_before+=("$(api_pod_requests "$pod" 'POST /v1/sandboxes')"); done
create_started="$(date +%s.%N)"
in_flight "$creates" "$create_parallel" one_create
create_seconds="$(awk -v a="$create_started" -v b="$(date +%s.%N)" 'BEGIN { printf "%.1f", b - a }')"
# What each replica admitted of the burst: its counter's rise, or null when a
# read failed. Another caller's creates in those seconds count too, which only adds.
admitted_by_replica=()
for i in "${!api_pods[@]}"; do
  after="$(api_pod_requests "${api_pods[$i]}" 'POST /v1/sandboxes')"
  if [ -n "${routed_before[$i]}" ] && [ -n "$after" ]; then admitted_by_replica+=("$((after - routed_before[i]))"); else admitted_by_replica+=(null); fi
done
# A create the group admitted after all started a sandbox: end it on exit.
for created in "$fixture_dir"/create/*.json; do
  [ "$(awk '{print $2}' "${created%.json}.result")" = created ] && measure_ids+=("$(jq -r '.id' "$created")")
done
limited="$(count create limited)"
# Admitted by the rate limiter: refused by the group's limit afterwards, or created.
admitted=$(($(count create group) + $(count create created)))
# What each admitted create reported as its class's bucket.
create_limits="$(for result in "$fixture_dir"/create/*.result; do
  case "$(awk '{print $2}' "$result")" in
    group | created) tr -d '\r' <"${result%.result}.headers" | awk 'tolower($1) == "ratelimit-limit:" {print $2}' | head -1 ;;
  esac
done | sort | uniq -c | awk '{printf "%s x%s ", $2, $1}')"
# At least half an even share each: round robin gives each about the whole share.
spread=false share=$((admitted / (2 * (${#api_pods[@]} > 2 ? ${#api_pods[@]} : 2))))
if [ "${#api_pods[@]}" -ge 2 ]; then
  spread=true
  for n in "${admitted_by_replica[@]}"; do
    { [ "$n" != null ] && [ "$n" -ge "$share" ]; } || spread=false
  done
fi
measure creates "$(jq -cn --argjson sent "$creates" --argjson limited "$limited" --argjson group "$(count create group)" --argjson created "$(count create created)" \
  --argjson other "$(count create other)" --arg s "$create_seconds" --arg limits "$create_limits" \
  --argjson replicas "${#api_pods[@]}" --argjson byReplica "[$(IFS=,; echo "${admitted_by_replica[*]}")]" --arg statuses "$(statuses create)" \
  '{sent: $sent, rateLimited: $limited, refusedByGroupLimit: $group, created: $created, other: $other,
    seconds: ($s | tonumber), apiReplicas: $replicas, admittedByReplica: $byReplica, rateLimitLimit: $limits, statuses: $statuses}')"
check "none of the $creates creates was rate limited, as Render's 6,000 a minute admits them" "$([ "$limited" = 0 ] && echo true || echo false)" "$limited of $creates were: the create class is not Render's 6,000"
check "every create the rate limiter admitted reported the create class's 6,000 in RateLimit-Limit" "$([ "$create_limits" = "6000 x$admitted " ] && echo true || echo false)" "RateLimit-Limit on the $admitted admitted: ${create_limits:-none}"
check "at least two bex-api replicas admitted creates, each at least $share of the $admitted" "$spread" "admitted by replica: $(IFS=' '; echo "${admitted_by_replica[*]:-none}") of ${#api_pods[@]} running pods; one replica alone does not show that every replica admits Render's 6,000"
check "every create was answered by the rate limiter, the group limit or a 201" "$([ "$(count create other)" = 0 ] && echo true || echo false)" "$(count create other) other answers"

# A sandbox id no sandbox has: the capture class is charged before the lookup.
missing_sandbox="sbx-00000000000000000000"
capture_route='POST /v1/sandboxes/{id}/snapshots'
echo "==> $captures captures of a sandbox that does not exist, across the user's two API keys"
mkdir "$fixture_dir/capture"
# one_capture <n>: one capture with the first key (odd n) or the second (even n);
# writes "<status> <limited|admitted|other> <n mod 2>" to capture/<n>.result.
one_capture() {
  trap - ERR
  local out="$fixture_dir/capture/$1" auth="$fixture_dir/owner.curl" status verdict=other
  [ $(($1 % 2)) = 0 ] && auth="$fixture_dir/owner2.curl"
  status="$(curl --config "$auth" --silent --show-error --max-time 60 --request POST \
    --header 'Content-Type: application/json' --data '{"kind":"filesystem"}' \
    --dump-header "$out.headers" --output "$out.json" --write-out '%{http_code}' \
    "$api_url/v1/sandboxes/$missing_sandbox/snapshots?ownerId=$BEX_WORKSPACE_A" 2>/dev/null)" || status=000
  if rate_limited "$status" "$out.json"; then
    verdict=limited
  elif [ "$status" -ge 400 ] 2>/dev/null && [ "$status" -lt 500 ] && [ "$status" != 429 ]; then
    verdict=admitted
  fi
  printf '%s %s %s\n' "$status" "$verdict" "$(($1 % 2))" >"$out.result"
}
routed_before=()
for pod in "${api_pods[@]}"; do routed_before+=("$(api_pod_requests "$pod" "$capture_route")"); done
capture_started="$(date +%s.%N)"
in_flight "$captures" "$capture_parallel" one_capture
capture_seconds="$(awk -v a="$capture_started" -v b="$(date +%s.%N)" 'BEGIN { printf "%.1f", b - a }')"
captured_by_replica=()
for i in "${!api_pods[@]}"; do
  after="$(api_pod_requests "${api_pods[$i]}" "$capture_route")"
  if [ -n "${routed_before[$i]}" ] && [ -n "$after" ]; then captured_by_replica+=("$((after - routed_before[i]))"); else captured_by_replica+=(null); fi
done
capture_limited="$(count capture limited)"
capture_admitted="$(count capture admitted)"
capture_spread=false
if [ "${#api_pods[@]}" -ge 2 ]; then
  replicas_admitting=0
  for n in "${captured_by_replica[@]}"; do
    { [ "$n" != null ] && [ "$n" -ge 1 ]; } && replicas_admitting=$((replicas_admitting + 1))
  done
  [ "$replicas_admitting" -ge 2 ] && capture_spread=true
fi
limited_first_key="$(cat "$fixture_dir"/capture/*.result | awk '$2 == "limited" && $3 == 1' | wc -l | tr -d ' ')"
limited_second_key="$(cat "$fixture_dir"/capture/*.result | awk '$2 == "limited" && $3 == 0' | wc -l | tr -d ' ')"
# What one bucket of 10, refilling at 10 a minute, can admit in that long.
ceiling="$(awk -v s="$capture_seconds" 'BEGIN { printf "%d", 10 + s * 10 / 60 + 2 }')"
retry_after=""
for result in "$fixture_dir"/capture/*.result; do
  if [ "$(awk '{print $2}' "$result")" = limited ]; then
    retry_after="$(tr -d '\r' <"${result%.result}.headers" | awk 'tolower($1) == "retry-after:" {print $2}' | head -1)"
    break
  fi
done
measure captures "$(jq -cn --argjson sent "$captures" --argjson limited "$capture_limited" --argjson admitted "$capture_admitted" \
  --argjson other "$(count capture other)" --arg s "$capture_seconds" --argjson ceiling "$ceiling" --argjson k1 "$limited_first_key" --argjson k2 "$limited_second_key" \
  --argjson replicas "${#api_pods[@]}" --argjson byReplica "[$(IFS=,; echo "${captured_by_replica[*]}")]" --arg retry "$retry_after" --arg statuses "$(statuses capture)" \
  '{sent: $sent, rateLimited: $limited, rateLimitedByKey: [$k1, $k2], admitted: $admitted, other: $other,
    seconds: ($s | tonumber), apiReplicas: $replicas, admittedByReplica: $byReplica, admittedCeiling: $ceiling, retryAfter: $retry, statuses: $statuses}')"
check "the first 10 captures were not rate limited" "$([ "$capture_admitted" -ge 10 ] && echo true || echo false)" "only $capture_admitted of $captures were admitted by the rate limiter"
check "captures past the user's bucket were refused with the rate limiter's 429" "$([ "$capture_limited" -ge 1 ] && echo true || echo false)" "none of $captures captures in $capture_seconds s was rate limited: the capture class is not Render's 10"
check "at least two bex-api replicas admitted captures" "$capture_spread" "admitted by replica: $(IFS=' '; echo "${captured_by_replica[*]:-none}") of ${#api_pods[@]} running pods; one replica alone cannot show the bucket is shared"
check "no more captures were admitted than the user's one bucket of 10 holds over $capture_seconds s, whichever replica admitted them" "$([ "$capture_admitted" -le "$ceiling" ] && echo true || echo false)" "$capture_admitted admitted, ceiling $ceiling: each replica keeps a bucket of its own"
check "both API keys were refused by the one bucket" "$([ "$limited_first_key" -ge 1 ] && [ "$limited_second_key" -ge 1 ] && echo true || echo false)" "rate limited: first key $limited_first_key, second key $limited_second_key"
check "the rate limiter's 429 carries Retry-After" "$([ -n "$retry_after" ] && [ "$retry_after" -ge 1 ] 2>/dev/null && echo true || echo false)" "Retry-After '$retry_after'"
check "every capture was answered by the rate limiter or the handler's 4xx" "$([ "$(count capture other)" = 0 ] && echo true || echo false)" "$(count capture other) other answers"

echo "==> the leg leaves no sandbox behind"
expect_status 200 GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&limit=100" "$fixture_dir/list.json"
listed="$(jq -c --arg keep " ${sandbox_ids[*]} " '[.[].sandbox | select(.id as $id | $keep | contains(" \($id) ") | not) | {id, status}]' "$fixture_dir/list.json")"
unregistered=0
for id in $(jq -r '.[].id' <<<"$listed"); do
  case " ${measure_ids[*]} " in *" $id "*) ;; *) unregistered=$((unregistered + 1)) ;; esac
done
measure leftovers "$(jq -cn --argjson l "$listed" --argjson u "$unregistered" '{otherSandboxes: $l, notRegisteredForCleanup: $u}')"
check "every sandbox the leg started is registered for termination on exit" "$([ "$unregistered" = 0 ] && echo true || echo false)" "$unregistered are not"

[ "$failures" = 0 ] || fail "$failures rate-limit check(s) failed (see the lines above)"
pass "rate leg: $execs execs in $exec_seconds s with none rate limited; of $creates creates in $create_seconds s, $admitted were admitted and $limited refused by the rate limiter; of $captures captures in $capture_seconds s, $capture_admitted were admitted and $capture_limited refused"
