#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/render-v1-seccomp-profile-keeps-exact-delta.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The profile is generated (scripts/seccomp-render-v1/generate.sh) and reaches
# the nodes in a ConfigMap. This pins what review accepted, so a regeneration
# or hand edit that widens it fails here: io_uring and user-namespace creation
# allowed, the kernel-attack-surface syscalls RuntimeDefault blocks still
# blocked, clone3 still ENOSYS, and the calls allowed for some arguments only,
# with those arguments. A containerd upgrade that rewrites its argument rules
# changes the list below with the profile.
echo "==> render-v1 seccomp profile keeps its exact delta from RuntimeDefault (w6/m150)"
yq -N 'select(.kind == "ConfigMap" and .metadata.namespace == "kube-system") | .data["bex-render-v1.json"] | select(. != null)' \
  "$(gitops_render prod-apps)" >"$check_tmp/profile.json"
if ! python3 - "$check_tmp/profile.json" <<'PY'
import json, sys
p = json.load(open(sys.argv[1]))
assert p["defaultAction"] == "SCMP_ACT_ERRNO", "default action must deny"
rules = p["syscalls"]
# Every action but ERRNO counts as letting the call through: LOG and NOTIFY do.
through = {n for r in rules if r["action"] != "SCMP_ACT_ERRNO" for n in r["names"]}
unlimited = {n for r in rules if r["action"] != "SCMP_ACT_ERRNO" and not r.get("args") for n in r["names"]}
must_allow = {"io_uring_setup", "io_uring_enter", "io_uring_register", "clone", "unshare", "setns", "mount", "umount2", "pivot_root"}
must_block = {"bpf", "perf_event_open", "keyctl", "add_key", "request_key", "userfaultfd", "kexec_load", "kexec_file_load",
              "init_module", "finit_module", "delete_module", "fanotify_init", "lookup_dcookie", "quotactl", "syslog",
              "open_by_handle_at", "reboot", "swapon", "swapoff", "acct"}
missing = sorted(must_allow - unlimited)
widened = sorted(must_block & through)
assert not missing, f"must allow: {missing}"
assert not widened, f"must stay blocked: {widened}"
clone3 = [{k: v for k, v in r.items() if k != "names"} for r in rules if "clone3" in r["names"]]
assert clone3 == [{"action": "SCMP_ACT_ERRNO", "errnoRet": 38}], f"clone3 must stay ENOSYS, in one rule: {clone3}"

# socket(2) leaves out the families AF_ALG (38) and AF_VSOCK (40);
# personality(2) takes the execution domains RuntimeDefault lists.
def limit(name, op, value):
    return json.dumps({"action": "SCMP_ACT_ALLOW", "args": [{"index": 0, "op": f"SCMP_CMP_{op}", "value": value}], "names": [name]},
                      sort_keys=True)
reviewed = {limit("socket", "LT", 38), limit("socket", "EQ", 39), limit("socket", "GT", 40)}
reviewed |= {limit("personality", "EQ", domain) for domain in (0x0, 0x8, 0x20000, 0x20008, 0xFFFFFFFF)}
limited = {json.dumps(r, sort_keys=True) for r in rules if r.get("args")}
assert limited == reviewed, f"argument rules differ from the reviewed ones: lost {sorted(reviewed - limited)}, new {sorted(limited - reviewed)}"
unfiltered = sorted({"socket", "personality"} & unlimited)
assert not unfiltered, f"must be allowed for the reviewed arguments only: {unfiltered}"
PY
then
  echo "FAIL: deploy/gitops/base/seccomp/bex-render-v1.json drifted from its reviewed delta (ADR089, w6/m150)" >&2
  fail=1
fi
