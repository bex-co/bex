#!/usr/bin/env bash
# scripts/static-s3-credentials.sh's minter of workspace publishing keys
# (docs/ADR029-static-sites.md, Workspace publishing keys). Offline: docker is a
# Wasabi that holds users, keys, policies and objects and judges each request by
# the policies it was given, as AWS documents their evaluation, and kubectl keeps
# one Secret. So taking a limit out of a policy fails a check here, as it would
# there.
set -euo pipefail
cd "$(dirname "$0")/.."

failures=0
pass() { echo "PASS  $1"; }
fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }

WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
mkdir -p "$WORK/repo/scripts/ops" "$WORK/repo/infra" "$WORK/bin"
cp scripts/static-s3-credentials.sh "$WORK/repo/scripts/"
cp -R scripts/ops/lib "$WORK/repo/scripts/ops/"
cp -R scripts/lib "$WORK/repo/scripts/"
SCRIPT="$WORK/repo/scripts/static-s3-credentials.sh"
WORKSPACE_POLICY="$WORK/repo/infra/wasabi/static-publish-workspace-policy.json"
MINTER_POLICY="$WORK/repo/infra/wasabi/static-publish-minter-policy.json"

cat >"$WORK/bin/docker" <<'EOF_WASABI'
#!/usr/bin/env python3
import json, os, re, sys
from urllib.parse import quote

ACCOUNT = "123456789012"
path = os.environ["FAKE_STATE"]
state = json.load(open(path))
args = sys.argv[1:]
with open(os.environ["FAKE_ARGV"], "a") as log:
    log.write("docker " + " ".join(args) + "\n")
mounts = [args[i + 1].split(":") for i, a in enumerate(args) if a == "-v"]
args = args[next(i for i, a in enumerate(args) if "@sha256:" in a) + 1:]
if args[0] == "--endpoint-url":
    args = args[2:]
service, operation, rest = args[0], args[1], args[2:]
option = lambda name: rest[rest.index(name) + 1] if name in rest else None


def refuse(code):
    print(f"An error occurred ({code}) when calling the {operation} operation", file=sys.stderr)
    sys.exit(254)


key = os.environ["AWS_ACCESS_KEY_ID"]
caller = next((n for n, u in state["users"].items() if u["keys"].get(key) == os.environ["AWS_SECRET_ACCESS_KEY"]), None)
if caller is None:
    refuse("InvalidAccessKeyId")
# A new key is not known at once.
if state["unknown"].get(key, 0) > 0:
    state["unknown"][key] -= 1
    json.dump(state, open(path, "w"))
    refuse("InvalidAccessKeyId")


def matches(pattern, value):
    pattern = pattern.replace("${aws:username}", caller)
    return re.fullmatch(re.escape(pattern).replace(r"\*", ".*").replace(r"\?", "."), value) is not None


listed = lambda value: value if isinstance(value, list) else [value]


def stored(value):
    """A policy as Wasabi returns it: a list of one item is the item itself."""
    if isinstance(value, dict):
        return {k: stored(v) for k, v in value.items()}
    if isinstance(value, list):
        return stored(value[0]) if len(value) == 1 else [stored(v) for v in value]
    return value


def need(action, resource, **context):
    user, allowed = state["users"][caller], False
    documents = list(user["inline"].values()) + [state["policies"][arn] for arn in user["attached"] if arn in state["policies"]]
    for statement in (s for d in documents for s in listed(d["Statement"])):
        if not any(matches(a, action) for a in listed(statement["Action"])) or not any(matches(r, resource) for r in listed(statement["Resource"])):
            continue
        if not all(
            any(matches(v, context.get(name.split(":")[1].replace("-", "_"), "\0")) for v in listed(values))
            for condition in statement.get("Condition", {}).values()
            for name, values in condition.items()
        ):
            continue
        if statement["Effect"] == "Deny":
            refuse("AccessDenied")
        allowed = True
    if not allowed:
        refuse("AccessDenied")


def answer(value):
    json.dump(state, open(path, "w"))
    if value is not None:
        print(json.dumps(value) if not isinstance(value, str) else value)
    sys.exit(0)


def iam():
    action = "iam:" + "".join(w.capitalize() for w in operation.split("-"))
    name, arn = option("--user-name"), f"arn:aws:iam::{ACCOUNT}:"
    if operation == "list-policies":
        need(action, arn + "policy/")
        answer({"Policies": [{"PolicyName": a.split("/")[-1], "Arn": a, "DefaultVersionId": "v1"} for a in state["policies"]]})
    if operation == "create-policy":
        arn += "policy/" + option("--policy-name")
        need(action, arn)
        state["policies"][arn] = document(option("--policy-document"))
        answer({"Policy": {"Arn": arn}})
    if operation == "get-policy-version":
        need(action, option("--policy-arn"))
        answer({"PolicyVersion": {"Document": quote(json.dumps(stored(state["policies"][option("--policy-arn")])))}})
    if operation == "list-users":
        need(action, arn + "user/")
        answer({"Users": [{"UserName": n} for n in state["users"]]})
    if operation == "create-user":
        under = option("--path") or "/"
        if under != "/" and os.environ.get("FAKE_NO_PATHS"):
            refuse("ValidationError")
        need(action, arn + "user" + under + name)
        state["users"][name] = {"path": under, "keys": {}, "inline": {}, "attached": []}
        answer({"User": {"UserName": name}})
    user = state["users"].get(name)
    need(action, arn + "user" + (user["path"] if user else "/") + name, PolicyArn=option("--policy-arn") or "\0")
    if user is None:
        refuse("NoSuchEntity")
    if operation == "get-user":
        answer({"User": {"UserName": name}})
    if operation == "put-user-policy":
        user["inline"][option("--policy-name")] = document(option("--policy-document"))
        answer(None)
    if operation == "list-user-policies":
        answer({"PolicyNames": list(user["inline"])})
    if operation == "list-attached-user-policies":
        answer({"AttachedPolicies": [{"PolicyArn": a} for a in user["attached"]]})
    if operation == "list-groups-for-user":
        answer({"Groups": []})
    if operation == "attach-user-policy":
        user["attached"].append(option("--policy-arn"))
        answer(None)
    if operation == "detach-user-policy":
        if option("--policy-arn") not in user["attached"]:
            refuse("NoSuchEntity")
        user["attached"].remove(option("--policy-arn"))
        answer(None)
    if operation == "create-access-key":
        state["made"] += 1
        new = f"KEY{state['made']}"
        user["keys"][new] = f"secret-value-{state['made']}"
        state["unknown"][new] = 2
        answer({"AccessKey": {"AccessKeyId": new, "SecretAccessKey": user["keys"][new]}})
    if operation == "list-access-keys":
        answer({"AccessKeyMetadata": [{"AccessKeyId": k, "Status": "Active"} for k in user["keys"]]})
    if operation == "delete-access-key":
        del user["keys"][option("--access-key-id")]
        answer(None)
    if operation == "delete-user":
        if user["keys"] or user["attached"]:
            refuse("DeleteConflict")
        del state["users"][name]
        answer(None)


def document(value):
    if value.startswith("file://"):
        value = value[len("file://"):]
        for host, inside, *_ in mounts:
            value = value.replace(inside, host, 1)
        value = open(value).read()
    return json.loads(value)


objects = state["objects"]
get = lambda name: (need("s3:GetObject", "arn:aws:s3:::" + name), objects[name] if name in objects else refuse("NoSuchKey"))[1]


def store(name, body):
    need("s3:PutObject", "arn:aws:s3:::" + name)
    objects[name] = body


def remove(name):
    need("s3:DeleteObject", "arn:aws:s3:::" + name)
    objects.pop(name, None)


def under(bucket, prefix):
    need("s3:ListBucket", "arn:aws:s3:::" + bucket, prefix="\0" if prefix is None else prefix)
    return [n for n in objects if n.startswith(bucket + "/" + (prefix or ""))]


if service == "iam":
    iam()
elif (service, operation) == ("s3", "cp") and rest[0] == "-":
    body = sys.stdin.read()
    store(rest[1].removeprefix("s3://"), body)
    answer(None)
elif (service, operation) == ("s3", "cp"):
    answer(get(rest[0].removeprefix("s3://")))
elif (service, operation) == ("s3", "rm"):
    for name in under(*rest[0].removeprefix("s3://").split("/", 1)):
        remove(name)
    answer(None)
elif (service, operation) == ("s3api", "list-objects-v2"):
    answer({"Contents": under(option("--bucket"), option("--prefix"))})
elif (service, operation) == ("s3api", "copy-object"):
    store(option("--bucket") + "/" + option("--key"), get(option("--copy-source")))
    answer({})
elif (service, operation) == ("s3api", "delete-object"):
    remove(option("--bucket") + "/" + option("--key"))
    answer({})
elif (service, operation) == ("s3api", "list-buckets"):
    need("s3:ListAllMyBuckets", "*")
print(f"fake Wasabi: unexpected request: {args}", file=sys.stderr)
sys.exit(99)
EOF_WASABI
cat >"$WORK/bin/kubectl" <<'EOF_KUBECTL'
#!/usr/bin/env bash
echo "kubectl $*" >>"$FAKE_ARGV"
[ -z "${FAKE_NO_CLUSTER:-}" ] || { echo 'The connection to the server was refused' >&2; exit 1; }
case "$*" in
  *" get secret bex-static-publish-minter --ignore-not-found -o name") [ ! -s "$FAKE_SECRET" ] || echo secret/bex-static-publish-minter ;;
  *" get secret bex-static-publish-minter --ignore-not-found -o json") [ ! -s "$FAKE_SECRET" ] || jq -c '{data: (.stringData | map_values(@base64))}' "$FAKE_SECRET" ;;
  "create -f -" | *" patch secret bex-static-publish-minter --type=merge --patch-file=/dev/stdin") cat >"$FAKE_SECRET.new"; mv "$FAKE_SECRET.new" "$FAKE_SECRET" ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
EOF_KUBECTL
chmod +x "$WORK"/bin/*

# The temporary administrator has the policy the runbook tells a person to make,
# which has to allow exactly the calls the script's header lists: one that both
# leave out is refused here.
administrator="$(python3 -I - "$SCRIPT" docs/runbooks/static-site-s3-rotation.md <<'EOF_POLICY'
import json, re, sys

header = open(sys.argv[1]).read().split("It makes these IAM calls", 1)[1].split("\nset -", 1)[0]
header = re.sub(r"[\s#]+", " ", header)
listed = {(call, on) for calls, on in re.findall(r"((?:\w+, )*[A-Z]\w+) on (\*|policy/\S+|user/\S+)", header) for call in calls.split(", ")}
account = "arn:aws:iam::<account>:"
policy = json.loads(re.search(r"```json\n(.*?)```", open(sys.argv[2]).read(), re.S)[1])
allowed = {
    (action.removeprefix("iam:"), s["Resource"].removeprefix(account))
    for s in policy["Statement"]
    for action in ([s["Action"]] if isinstance(s["Action"], str) else s["Action"])
}
if listed != allowed:
    sys.exit(f"the script's header and the runbook's policy differ in {sorted(listed ^ allowed)}")
print(json.dumps(policy).replace("<account>", "123456789012"))
EOF_POLICY
)"

# fresh starts an account with the administrator alone, and the reviewed policies.
fresh() {
  jq -cn --argjson policy "$administrator" '{made: 0, unknown: {}, policies: {}, objects: {"bex-tfstate/state": "x"},
    users: {"temporary-administrator": {path: "/", keys: {ADMIN: "admin-secret-value"}, inline: {only: $policy}, attached: []}}}' >"$WORK/state"
  : >"$WORK/secret"
  rm -rf "$WORK/repo/infra"
  mkdir "$WORK/repo/infra"
  cp -R infra/wasabi "$WORK/repo/infra/"
}
ADMIN=(WASABI_ROOT_ACCESS_KEY=ADMIN WASABI_ROOT_SECRET_KEY=admin-secret-value)

# run <arguments ...> [-- ENV=VALUE ...]: sets $rc, $out and $argv.
run() {
  local args=()
  while [ "$#" -gt 0 ] && [ "$1" != -- ]; do args+=("$1"); shift; done
  [ "$#" -eq 0 ] || shift
  : >"$WORK/argv"
  rc=0
  out="$(env -i PATH="$WORK/bin:$PATH" HOME="$HOME" BEX_ENV_FILE=/dev/null BEX_RETRY_SECONDS=0 \
    FAKE_STATE="$WORK/state" FAKE_SECRET="$WORK/secret" FAKE_ARGV="$WORK/argv" \
    TF_STATE_ENDPOINT=https://s3.example.test TF_STATE_REGION=eu-central-2 "$@" \
    bash "$SCRIPT" "${args[@]}" 2>&1)" || rc=$?
  argv="$(cat "$WORK/argv")"
}
users() { jq -r '.users | keys | join(" ")' "$WORK/state"; }
minter_keys() { jq -r '.users["bex-static-publish-minter"].keys // {} | keys | join(" ")' "$WORK/state"; }
installed() { jq -r '.stringData.AWS_ACCESS_KEY_ID // ""' "$WORK/secret"; }
SETTLED="bex-static-publish-minter temporary-administrator"

fresh
for args in "" "provision minters" "verify minter --dry-run" "revoke-legacy minter" "provision shared --dry-run"; do
  # shellcheck disable=SC2086 # the arguments
  run $args
  [ "$rc" = 2 ] && grep -q 'usage:' <<<"$out" && [ -z "$argv" ] && pass "refuses '$args'" || fail "'$args' (exit $rc): $out"
done

run provision minter --dry-run -- PATH="$WORK/bin:$PATH" FAKE_NO_CLUSTER=1
if [ "$rc" = 0 ] && [ -z "$argv" ] && grep -qF '"arn:aws:iam::<account>:user/*/*"' <<<"$out" &&
  grep -qF 'Secret bex-system/bex-static-publish-minter' <<<"$out" && ! grep -q '__' <<<"$out"; then
  pass "the dry run prints the rendered policies and the Secret, with no key and no request"
else
  fail "dry run (exit $rc), requests '$argv': $out"
fi

run provision minter
[ "$rc" != 0 ] && [ -z "$argv" ] && grep -q 'WASABI_ROOT_ACCESS_KEY' <<<"$out" \
  && pass "provision minter asks for an administrator's key" || fail "provision minter without a key (exit $rc): $out"

run provision minter -- "${ADMIN[@]}"
if [ "$rc" = 0 ] && [ "$(users)" = "$SETTLED" ] && [ "$(minter_keys)" = "$(installed)" ] && [ -n "$(installed)" ] &&
  [ "$(jq -r '.stringData | [.IAM_ENDPOINT, .POLICY_ARN] | join(" ")' "$WORK/secret")" = "https://iam.wasabisys.com arn:aws:iam::123456789012:policy/bex-static-publish-workspace" ] &&
  [ "$(jq -r '.metadata.labels["app.bex.co/protected-from-tenant-mount"]' "$WORK/secret")" = true ] &&
  [ "$(jq -c '.objects | keys' "$WORK/state")" = '["bex-tfstate/state"]' ]; then
  pass "provision minter installs a proven key with the calls its header lists, and leaves nothing else"
else
  fail "provision minter (exit $rc), users '$(users)', keys '$(minter_keys)', installed '$(installed)': $out"
fi
grep -q 'secret-value' <<<"$out$argv" && fail "a secret key was printed or put in an argument" || pass "no secret key is printed or put in an argument"

first="$(installed)"
run verify minter
if [ "$rc" = 0 ] && [ "$(users)" = "$SETTLED" ] && [ "$(installed)" = "$first" ] && [ "$(grep -c '^PASS  deny' <<<"$out")" = 14 ]; then
  pass "verify minter needs no administrator, and leaves the minter as it was"
else
  fail "verify minter (exit $rc), users '$(users)': $out"
fi
run provision minter -- "${ADMIN[@]}"
[ "$rc" = 0 ] && [ "$(installed)" != "$first" ] && [ "$(minter_keys)" = "$(installed)" ] \
  && pass "a second run replaces the key and deletes the one before" || fail "provision minter again (exit $rc), keys '$(minter_keys)': $out"
run provision minter -- "${ADMIN[@]}" FAKE_NO_PATHS=1
[ "$rc" = 0 ] && grep -q 'user under a path (ValidationError)' <<<"$out" \
  && pass "a Wasabi that knows no paths passes too" || fail "without paths (exit $rc): $out"

# Each limit, taken out of the reviewed file: the run stops at the check named,
# installs nothing and leaves no key or user of its own.
without() {
  local label="$1" file="$2" change="$3" check="$4"
  fresh
  jq "$change" "$file" >"$WORK/changed"
  cmp -s <(jq -S . "$file") <(jq -S . "$WORK/changed") && { fail "$label: the change changes nothing"; return; }
  cp "$WORK/changed" "$file"
  run provision minter -- "${ADMIN[@]}"
  if [ "$rc" != 0 ] && grep -qF "FAIL  deny   $check" <<<"$out" && [ ! -s "$WORK/secret" ] && [ -z "$(minter_keys)" ] &&
    [ "$(tr ' ' '\n' <<<"$(users)" | grep -c '^st-')" = 0 ]; then
    pass "$label is missed: $check"
  else
    fail "$label (exit $rc), users '$(users)', keys '$(minter_keys)': $out"
  fi
}
without "the prefix condition" "$WORKSPACE_POLICY" 'del(.Statement[0].Condition)' "workspace key lists another workspace's files"
without "the objects' own prefix" "$WORKSPACE_POLICY" '.Statement[1].Resource = "arn:aws:s3:::bex-static/*"' "workspace key reads another workspace's file"
without "the one bucket" "$WORKSPACE_POLICY" '.Statement[0].Resource = "arn:aws:s3:::*"' "workspace key lists the tfstate bucket"
without "the Deny on paths" "$MINTER_POLICY" '.Statement |= map(select(.Effect != "Deny"))' "minter creates a user under a path"
without "the attached policy's condition" "$MINTER_POLICY" 'del(.Statement[].Condition)' "minter attaches another policy to a workspace user"
without "the users' prefix" "$MINTER_POLICY" '(.Statement[] | select(.Resource == "__USER_ARN__") | .Resource) = "arn:aws:iam::123456789012:user/*"' "minter creates a user outside st-tea-*"

fresh
run provision minter -- "${ADMIN[@]}"
jq '(.policies[] | .Statement[1].Action) += ["s3:PutObjectAcl"]' "$WORK/state" >"$WORK/drifted" && mv "$WORK/drifted" "$WORK/state"
before="$(installed)"
run provision minter -- "${ADMIN[@]}"
[ "$rc" != 0 ] && grep -q 'differs from infra/wasabi/static-publish-workspace-policy.json' <<<"$out" && [ "$(installed)" = "$before" ] \
  && pass "a workspace policy that is not the reviewed one stops the run" || fail "a drifted policy (exit $rc): $out"

[ "$failures" -eq 0 ] || { echo "$failures check(s) failed" >&2; exit 1; }
echo "static-s3-credentials: all passed"
