#!/usr/bin/env bash
# Exercises the actual audit with metadata fixtures, without a cluster or .env.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
audit="${1:-$repo_root/scripts/delete-audit.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/repo/scripts/ops/lib" "$tmp/bin"
# Preserve the script's bootstrap while keeping the real repository's .env out
# of the test. The optional path permits the same cases against a before-fix copy.
cp "$audit" "$tmp/repo/scripts/delete-audit.sh"
cp "$repo_root/scripts/ops/lib/curl-auth.sh" "$tmp/repo/scripts/ops/lib/"

cat >"$tmp/bin/kubectl" <<'PY'
#!/usr/bin/env python3
import json
import os
import sys

def contract_error(error_type, error, traceback):
    with open(os.environ["AUDIT_TEST_TRACE"], "a") as trace:
        trace.write("HARNESS_ERROR: " + str(error) + "\n")

sys.excepthook = contract_error
args = sys.argv[1:]
with open(os.environ["AUDIT_TEST_TRACE"], "a") as trace:
    trace.write(json.dumps(args) + "\n")
assert args[0] == "get", "the audit must never mutate cluster resources"
kind = args[1]
namespace = output = selector = name = None
i = 2
while i < len(args):
    flag = args[i]
    if flag in ("-n", "-o", "-l"):
        value = args[i + 1]
        if flag == "-n":
            namespace = value
        elif flag == "-o":
            output = value
        else:
            selector = value
        i += 2
    elif flag == "--ignore-not-found":
        i += 1
    else:
        assert not flag.startswith("-"), "unexpected or unsafe kubectl flag"
        assert name is None, "multiple names are outside this fixture's scope"
        name = flag
        i += 1
if kind == "deployment":
    # Where the operator writes Key Value backups: the one read outside the
    # supplied namespace, and of one variable's value.
    assert (namespace, name) == ("bex-system", "bex-controller-manager"), "unexpected Deployment read"
    settings = {"BEX_KV_BACKUP_DESTINATION": "s3://audit-backups", "BEX_KV_BACKUP_ENDPOINT": "https://s3.example.test"}
    wanted = [key for key in settings
              if output == 'jsonpath={.spec.template.spec.containers[*].env[?(@.name=="' + key + '")].value}']
    assert len(wanted) == 1, "operator output must be one backup setting"
    if os.environ["AUDIT_TEST_SCENARIO"] == "operator-error":
        sys.exit(43)
    if os.environ["AUDIT_TEST_SCENARIO"].startswith("operator-"):
        print(settings[wanted[0]], end="")
    sys.exit(0)
assert namespace == "tea-audit", "the audit must use the supplied namespace"
assert kind in {
    "keyvalues.app.bex.co", "pvc", "statefulset", "secret",
    "certificates.cert-manager.io", "certificaterequests.cert-manager.io",
    "cronjobs", "jobs", "pods", "databases.app.bex.co", "cluster.postgresql.cnpg.io",
    "apps.app.bex.co", "secrets", "serviceaccounts", "networkpolicies",
    "images.kpack.io", "builds.kpack.io", "certificate",
}, "unexpected resource kind"
if kind in ("secret", "secrets"):
    assert output == "name", "Secret reads must be name-only"
    if os.environ["AUDIT_TEST_TARGET"] == "--kv":
        assert (name is not None and selector is None) or (
            name is None and selector == "app.bex.co/keyvalue-authority=red-audit"
        ), "Key Value Secret reads must be exact names or the store's authority label"

scenario = os.environ["AUDIT_TEST_SCENARIO"]
kv = "red-audit"
certificate = kv + "-kv-tls"
if ((scenario == "secret-error" and kind == "secret" and name == certificate)
    or (scenario == "certificate-error" and kind == "certificates.cert-manager.io")
    or (scenario == "request-error" and kind == "certificaterequests.cert-manager.io")
    or (scenario == "backup-error" and kind == "jobs")
    or (scenario.endswith("helper-error") and kind == "jobs")
    or (scenario == "keyvalue-error" and kind == "keyvalues.app.bex.co")
    or (scenario.endswith("app-read-error") and kind == "apps.app.bex.co")
    or (scenario == "authority-error" and kind == "secret" and selector)):
    print("Forbidden: simulated metadata access refusal", file=sys.stderr)
    sys.exit(43)
if scenario == "request-invalid" and kind == "certificaterequests.cert-manager.io":
    print("{invalid metadata")
    sys.exit(0)

def resource(resource_kind, resource_name, **metadata):
    return {"kind": resource_kind, "metadata": {
        "name": resource_name, "namespace": "tea-audit", **metadata,
    }}

resources = []
if scenario == "tls-only":
    # cert-manager's observed issued-Secret shape: issuance annotations but no
    # ownerReferences. No labels or owner refs may be required to detect it.
    secret = resource("secret", certificate,
        uid="2dab3f40-8ab4-4f56-b0ac-087a4ecb99fb",
        annotations={"cert-manager.io/certificate-name": certificate,
                     "cert-manager.io/issuer-name": "letsencrypt-prod",
                     "cert-manager.io/alt-names": kv + ".kv.example.test"})
    secret["type"] = "kubernetes.io/tls"
    secret["data"] = {"tls.key": "SENSITIVE_FIXTURE_MUST_NOT_BE_READ"}
    resources.append(secret)
elif scenario == "certificate-only":
    resources.append(resource("certificates.cert-manager.io", certificate))
elif scenario == "request-annotation":
    resources.append(resource("certificaterequests.cert-manager.io", "unpredictable-request-name",
        annotations={"cert-manager.io/certificate-name": certificate}))
elif scenario == "request-owner":
    resources.append(resource("certificaterequests.cert-manager.io", certificate + "-17",
        ownerReferences=[{"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
                          "name": certificate, "uid": "owned-certificate-uid"}]))
elif scenario == "authority-orphan":
    # The authority a password replacement wrote, under a name the exact
    # reads cannot know.
    resources.append(resource("secret", kv + "-auth-0123456789",
        labels={"app.bex.co/keyvalue-authority": kv}))
elif scenario == "backup-orphan":
    resources.append(resource("jobs", kv + "-backup-123",
        labels={"app.bex.co/keyvalue-job": kv, "app.bex.co/component": "keyvalue-backup"}))
elif scenario == "app-helper-orphan":
    resources.append(resource("jobs", kv + "-build",
        labels={"app.bex.co/app": kv}))
elif scenario == "db-helper-orphan":
    resources.append(resource("jobs", kv + "-purge",
        labels={"app.bex.co/database": kv, "app.bex.co/component": "database-backup-purge"}))
elif scenario == "neighbors":
    # Similar names, another namespace and a same-name non-Certificate owner
    # do not establish a relation to this exact issued certificate.
    for resource_kind in ("secret", "certificates.cert-manager.io"):
        resources.append(resource(resource_kind, certificate + "-other"))
        other_namespace = resource(resource_kind, certificate)
        other_namespace["metadata"]["namespace"] = "tea-other"
        resources.append(other_namespace)
    resources.append(resource("certificaterequests.cert-manager.io", certificate + "-other-1",
        annotations={"cert-manager.io/certificate-name": certificate + "-other"},
        ownerReferences=[{"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
                          "name": certificate + "-other"}]))
    resources.append(resource("secret", kv + "-other-auth-0123456789",
        labels={"app.bex.co/keyvalue-authority": kv + "-other"}))
    resources.append(resource("certificaterequests.cert-manager.io", certificate + "-unrelated",
        ownerReferences=[{"apiVersion": "app.bex.co/v1alpha1", "kind": "KeyValue",
                          "name": certificate}]))

items = [item for item in resources if item["kind"] == kind
         and item["metadata"]["namespace"] == namespace
         and (name is None or item["metadata"]["name"] == name)]
if selector:
    labels = dict(part.split("=", 1) for part in selector.split(","))
    items = [item for item in items if all(
        item["metadata"].get("labels", {}).get(key) == value
        for key, value in labels.items())]
if output == "name":
    for item in items:
        print(kind + "/" + item["metadata"]["name"])
elif output == "jsonpath={.items}" and kind != "secret":
    # The original audit used this format; support it for the mutation check.
    print(json.dumps(items))
elif kind == "certificaterequests.cert-manager.io":
    assert output == 'jsonpath={range .items[*]}{.metadata}{"\\n"}{end}', "request output must be metadata-only"
    for item in items:
        print(json.dumps(item["metadata"]))
else:
    raise AssertionError("unexpected output format")
PY

cat >"$tmp/bin/aws" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
# Key Value backups are listed with their own reader key, a static site's
# objects with the AWS_ pair.
case "$* $AWS_ACCESS_KEY_ID/$AWS_SECRET_ACCESS_KEY" in
  's3 ls s3://audit-backups/red-audit/ --recursive --endpoint-url https://s3.example.test fixture-reader-id/fixture-reader-key') ;;
  's3 ls s3://audit-static/tea-audit/red-audit/ --recursive --endpoint-url https://s3.example.test fixture-other-id/fixture-other-key') ;;
  's3 ls s3://audit-static/st-tea-audit/red-audit/ --recursive --endpoint-url https://s3.example.test fixture-other-id/fixture-other-key') ;;
  *)
    echo 'HARNESS_ERROR: unexpected S3 operation or key' >>"$AUDIT_TEST_TRACE"
    exit 91
    ;;
esac
# As the real CLI does: 1 for a prefix that holds nothing, 254 for a refusal.
case "$AUDIT_TEST_SCENARIO $*" in
  *s3-error\ *) exit 254 ;;
  static-own-s3-orphan\ *s3://audit-static/tea-audit/*) exit 1 ;;
  *s3-orphan\ *) echo '2026-10-02 00:00:00 100 dump.rdb' ;;
  *) exit 1 ;;
esac
SH
# OpenBao, for the token it is sent on stdin; the token never shows in the
# arguments. AUDIT_TEST_SCENARIO ends in what it answers: a value still held at
# env, a status, or nothing. As the real curl does, it prints the body, then what
# -w asks for, and with -f ends 22 for an error.
cat >"$tmp/bin/curl" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in *fixture-bao-token*) echo 'HARNESS_ERROR: the OpenBao token is in an argument' >>"$AUDIT_TEST_TRACE" ;; esac
[ "$(cat)" = 'header = "X-Vault-Token: fixture-bao-token"' ] || exit 22
status=200 body='{"data":{"data":{}}}'
case "$AUDIT_TEST_SCENARIO $*" in
  *-secret-orphan*"http://bao.example.test/v1/tenants/data/tea-audit/services/red-audit/env") body='{"data":{"data":{"KEY":"value"}}}' ;;
  *-bao-unreachable\ *) exit 7 ;;
  *-bao-[0-9]*) status="${AUDIT_TEST_SCENARIO##*-}" body='{"errors":[]}' ;;
esac
case " $* " in *" -sf "*) [ "$status" -lt 400 ] || exit 22 ;; esac
printf '%s' "$body"
case "$*" in *'%{http_code}'*) printf '\n%s' "$status" ;; esac
SH
chmod +x "$tmp/bin/kubectl" "$tmp/bin/aws" "$tmp/bin/curl"

run_case() {
  local scenario="$1" expected_status="$2" expected_text="$3" s3="${4:-0}"
  local target="${5:---kv}" bao="${6:-}" destination="" endpoint="" status=0
  if [ "$s3" = "1" ]; then
    destination="s3://audit-backups"
    endpoint="https://s3.example.test"
  fi
  : >"$tmp/trace"
  env -i PATH="$tmp/bin:$PATH" APPS_NS=tea-audit \
    AUDIT_TEST_SCENARIO="$scenario" AUDIT_TEST_TRACE="$tmp/trace" AUDIT_TEST_TARGET="$target" \
    BEX_KV_BACKUP_DESTINATION="$destination" BEX_KV_BACKUP_ENDPOINT="$endpoint" \
    BEX_STATIC_S3_BUCKET=audit-static BEX_STATIC_S3_ENDPOINT=https://s3.example.test \
    BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID=fixture-reader-id \
    BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY=fixture-reader-key \
    AWS_ACCESS_KEY_ID=fixture-other-id AWS_SECRET_ACCESS_KEY=fixture-other-key \
    BEX_OPENBAO_URL="$bao" BAO_TOKEN="${bao:+fixture-bao-token}" \
    bash "$tmp/repo/scripts/delete-audit.sh" "$target" red-audit \
    >"$tmp/output" 2>&1 || status=$?
  local case_failed=0
  if { [ "$expected_status" = pass ] && [ "$status" -ne 0 ]; } || \
     { [ "$expected_status" = fail ] && [ "$status" -eq 0 ]; }; then
    echo "FAIL: $scenario expected $expected_status, got exit $status" >&2
    case_failed=1
  fi
  if [ -n "$expected_text" ] && ! grep -Fq -- "$expected_text" "$tmp/output"; then
    echo "FAIL: $scenario did not report $expected_text" >&2
    case_failed=1
  fi
  if grep -Eq 'SENSITIVE_FIXTURE|Traceback|AssertionError|HARNESS_ERROR' "$tmp/output" "$tmp/trace"; then
    echo "FAIL: $scenario exposed material or violated the command contract" >&2
    case_failed=1
  fi
  # Validate the recorded requests independently: kubectl stderr is suppressed,
  # so an assertion inside the command shim cannot be the only safety guard.
  if ! python3 - "$tmp/trace" "$target" <<'VERIFY'
import json, sys
requests = [json.loads(line) for line in open(sys.argv[1]) if not line.startswith("HARNESS_ERROR:")]
assert requests, "audit made no metadata queries"
for args in requests:
    assert args[0] == "get", "audit attempted a mutation"
    if args[1:5] == ["deployment", "bex-controller-manager", "-n", "bex-system"]:
        continue
    assert "-n" in args and args[args.index("-n") + 1] == "tea-audit", "wrong namespace"
    kind = args[1]
    output = args[args.index("-o") + 1]
    if kind in ("secret", "secrets"):
        assert output == "name", "audit requested Secret contents"
        if sys.argv[2] == "--kv" and "-l" in args:
            assert args[args.index("-l") + 1] == "app.bex.co/keyvalue-authority=red-audit" and not any(
                name in args for name in ("red-audit", "red-audit-auth", "red-audit-kv-tls")), "Secret list was not the store's authorities"
        elif sys.argv[2] == "--kv":
            assert any(name in args for name in
                ("red-audit", "red-audit-auth", "red-audit-kv-tls")), "Secret query was not exact"
    if kind == "certificates.cert-manager.io":
        assert output == "name" and "-l" not in args and "red-audit-kv-tls" in args, "Certificate query was not exact"
    if kind == "certificaterequests.cert-manager.io":
        assert output == 'jsonpath={range .items[*]}{.metadata}{"\\n"}{end}', "request query included non-metadata fields"
VERIFY
  then
    case_failed=1
  fi
  if [ "$case_failed" -ne 0 ]; then
    cat "$tmp/output" >&2
    failures=$((failures + 1))
    return
  fi
  echo "PASS: $scenario"
}

failures=0
run_case absent pass 'SKIP  KeyValue S3 check'
run_case tls-only fail 'KeyValue TLS secret red-audit-kv-tls still exists'
run_case certificate-only fail 'KeyValue TLS certificates.cert-manager.io red-audit-kv-tls still exists'
run_case request-annotation fail '1 CertificateRequest(s) still exist'
run_case request-owner fail '1 CertificateRequest(s) still exist'
run_case neighbors pass '0 failed'
run_case secret-error fail 'could not verify KeyValue TLS secret'
run_case certificate-error fail 'could not verify KeyValue TLS certificates.cert-manager.io'
run_case request-error fail 'cannot inspect CertificateRequests'
run_case request-invalid fail 'cannot inspect CertificateRequests'
run_case authority-orphan fail '1 KeyValue password authority Secret(s) still exist'
run_case authority-error fail 'could not list KeyValue password authorities'
run_case backup-orphan fail '1 keyvalue-backup jobs remain'
run_case backup-error fail 'Cannot inspect jobs'
run_case keyvalue-error fail ''
run_case s3-absent pass 'no KeyValue backup objects' 1
run_case s3-orphan fail '1 KeyValue backup object(s) remain' 1
run_case s3-error fail 'could not list s3://audit-backups/red-audit/' 1
run_case operator-s3-absent pass 'no KeyValue backup objects'
run_case operator-s3-orphan fail '1 KeyValue backup object(s) remain'
run_case operator-error fail 'could not read where the operator writes KeyValue backups'
run_case app-absent pass 'no App-owned jobs' 0 --app
run_case app-helper-orphan fail '1 App-owned jobs' 0 --app
run_case app-helper-error fail 'Cannot inspect jobs' 0 --app
run_case app-secret-orphan fail 'services/red-audit/env' 0 --app http://bao.example.test
# A value is gone when OpenBao says so, by 404 or an empty map, and not when it
# says anything else or nothing.
run_case app-bao-empty pass 'no OpenBao values at services/red-audit/files' 0 --app http://bao.example.test
run_case app-bao-404 pass 'no OpenBao values at services/red-audit/env' 0 --app http://bao.example.test
run_case app-bao-403 fail 'could not read OpenBao path services/red-audit/env (HTTP 403)' 0 --app http://bao.example.test
run_case app-bao-503 fail 'could not read OpenBao path services/red-audit/files (HTTP 503)' 0 --app http://bao.example.test
run_case app-bao-unreachable fail 'could not read OpenBao path services/red-audit/env (no answer)' 0 --app http://bao.example.test
run_case app-read-error fail '' 0 --app
run_case static-app-read-error fail '' 0 --static
run_case static-helper-error fail 'Cannot inspect jobs' 0 --static
run_case static-s3-absent pass 'no S3 objects under s3://audit-static/tea-audit/red-audit/' 0 --static
run_case static-s3-orphan fail '1 S3 object(s) still under s3://audit-static/tea-audit/red-audit/' 0 --static
run_case static-own-s3-orphan fail '1 S3 object(s) still under s3://audit-static/st-tea-audit/red-audit/' 0 --static
run_case static-s3-error fail 'could not list s3://audit-static/tea-audit/red-audit/' 0 --static
run_case db-absent pass 'no durable backup-purge jobs' 0 --db
run_case db-helper-orphan fail '1 backup-purge jobs remain' 0 --db
run_case db-helper-error fail 'Cannot inspect jobs' 0 --db
[ "$failures" -eq 0 ] || exit 1
echo 'PASS: delete audit detects TLS residue, scopes metadata reads, and fails closed'
