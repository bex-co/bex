"""bex's carried patch: a sandbox's env is exactly the caller's (w22/m1088).

Render reserves no env name, and bex-api passes a create's `env` to the
OpenSandbox server unchanged. The server 0.2.2 changed it on the way to the
sandbox's `sandbox` container in three ways:

- `_build_create_workload_context` (opensandbox_server/services/k8s/
  create_helpers.py) runs `split_egress_env` on every create. That moves each
  `OPENSANDBOX_EGRESS_*` name out of the sandbox's env for an egress sidecar,
  and refuses one it does not know with a 400. bex never sends a
  `networkPolicy` (its egress is Cilium's), so no sidecar exists and the
  names were dropped. Without a network policy the env now stays whole; with
  one, upstream's split is unchanged.
- `_build_main_container` (services/k8s/provider_common.py) appended
  `EXECD=/opt/opensandbox/execd` after the caller's env, and Kubernetes keeps
  the last of two entries with one name, so a caller's EXECD was hidden.
  Nothing reads it any more: bex's bootstrap.sh starts no execd and reads no
  env (deploy/opensandbox/execd.Dockerfile), so the server adds nothing.
- `_build_main_container` also put each value and each entrypoint argument in
  the Pod as sent, where the kubelet reads `$$` as an escaped `$` and `$(NAME)`
  as a variable of the container (w9-routine/180): a password `pa$$word`
  arrived as `pa$word`, and an agent session's task, its secrets and an
  imported image's WORKDIR changed the same way. Each `$` now goes in doubled,
  and the kubelet's one pass gives back what was sent. A resume starts its Pod
  from the same template, so it gets one pass too. Only this function doubles:
  bex-api sends values as they are, and the server's Docker runtime, which
  rewrites nothing, does not call it.

server.Dockerfile runs this after the other server patches. It edits the
installed modules, then sends a create shaped like bex-api's through the
server's own create path for the Kubernetes BatchSandbox provider, and fails
the build when an edit or a check fails: once the kubelet has read it, the
`sandbox` container's env must be the request's, every name once, in its order,
and its command bootstrap.sh and the request's entrypoint. Drop it once
upstream leaves a create's env alone without a network policy, stops setting
EXECD and escapes what the kubelet would rewrite.
"""

import datetime
import importlib.util
import pathlib
import re
import sys
import types

SPLIT_ANCHOR = """    sandbox_env, egress_env = split_egress_env(request.env)
"""
SPLIT_PATCHED = """    if request.network_policy:
        sandbox_env, egress_env = split_egress_env(request.env)
    else:
        # bex (w22/m1088): no egress sidecar, so the caller's env is the
        # sandbox's, OPENSANDBOX_EGRESS_* names included.
        sandbox_env, egress_env = dict(request.env or {}), {}
"""

EXECD_ANCHOR = """    env_vars = [V1EnvVar(name=k, value=v) for k, v in env.items()]
    env_vars.append(V1EnvVar(name="EXECD", value="/opt/opensandbox/execd"))
"""
EXECD_PATCHED = """    # bex (w22/m1088): the caller's env alone; bex's bootstrap.sh reads no EXECD.
    # bex (w9-routine/180): the kubelet rewrites `$$` and `$(NAME)` in env values
    # and in the command, so each `$` goes in doubled and arrives as sent.
    env_vars = [V1EnvVar(name=k, value=v and v.replace("$", "$$")) for k, v in env.items()]
    entrypoint = [arg.replace("$", "$$") for arg in entrypoint]
"""

# Every name OpenSandbox 0.2.2 or the v1.0.16 bootstrap.sh acted on, a name
# upstream's split refuses, every form the kubelet rewrites, and ordinary ones
# around them. The order is deliberately not sorted, so a reordering shows.
CALLER_ENV = {
    "Z_FIRST": "1",
    "OPENSANDBOX_EGRESS_FOO": "foo",
    "EXECD": "/bin/false",
    "OPENSANDBOX_EGRESS_MODE": "dns",
    "OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT": "1",
    "BOOTSTRAP_CMD": "exit 1",
    "BOOTSTRAP_SHELL": "/bin/false",
    "EXECD_ENVS": "/root/marker",
    "EXECD_TOKEN": "t",
    "BEX_X": "b",
    "DOLLARS": "pa$$word $$$ $",
    "REFERENCE": "x$(DOLLARS)y $$(BEX_X)",
    "NOT_A_REFERENCE": "$(NOT_SET) $BEX_X ${BEX_X} $(date $$",
    "A_LAST": "",
}

# bex-api's shape: a script of its own, then an imported image's WORKDIR.
ENTRYPOINT = ["/bin/sh", "-c", 'echo "$1 $$ $(BEX_X)"; exec sleep infinity', "_", "/srv/a$$b$(BEX_X)"]


def package_root() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    return pathlib.Path(list(spec.submodule_search_locations)[0])


def patch(path: pathlib.Path, anchor: str, patched: str, what: str) -> None:
    source = path.read_text()
    if source.count(anchor) != 1:
        sys.exit(f"{path}: {what} changed upstream; re-author this patch")
    path.write_text(source.replace(anchor, patched, 1))


class CapturingClient:
    """The provider's Kubernetes client, recording the BatchSandbox it creates."""

    def __init__(self) -> None:
        self.created = None

    def create_custom_object(self, **kwargs):
        self.created = kwargs["body"]
        return {**kwargs["body"], "metadata": {**kwargs["body"]["metadata"], "uid": "uid"}}


def expand(value, env):
    """What the kubelet makes of an env value or a command argument
    (kubernetes third_party/forked/golang/expansion): `$$` is `$`, and `$(NAME)`
    is NAME's value where env has it."""
    return re.sub(r"\$(?:\$|\(([^)]*)\))", lambda m: "$" if m[1] is None else env.get(m[1], m[0]), value)


def started(container):
    """The env and the command the container's process gets. The kubelet expands
    each env value with the ones before it, and the command with all of them."""
    env = {}
    for entry in container.get("env") or []:
        if entry["name"] in env:
            sys.exit(f"the sandbox container's env names {entry['name']} twice")
        env[entry["name"]] = expand(entry["value"], env)
    return env, [expand(arg, env) for arg in container["command"]]


def create(env, network_policy=None):
    """Run a create shaped like bex-api's (internal/sandbox/client.go
    createRequest) through the server's create path; return the workload
    context and the BatchSandbox's `sandbox` container."""
    from opensandbox_server.api.schema import CreateSandboxRequest
    from opensandbox_server.services.k8s.batchsandbox_provider import BatchSandboxProvider
    from opensandbox_server.services.k8s.create_helpers import _build_create_workload_context

    body = {
        "image": {"uri": "alpine:3"},
        "entrypoint": ENTRYPOINT,
        "resourceLimits": {"cpu": "1", "memory": "2Gi"},
        "env": env,
        "metadata": {"bex.co/owner": "check"},
    }
    if network_policy is not None:
        body["networkPolicy"] = network_policy
    request = CreateSandboxRequest.model_validate(body)
    context = _build_create_workload_context(
        app_config=types.SimpleNamespace(egress=None),
        request=request,
        sandbox_id="check",
        created_at=datetime.datetime.now(datetime.timezone.utc),
        egress_token_factory=lambda: "egress-token",
        secure_access_token_factory=lambda: "access-token",
    )
    client = CapturingClient()
    BatchSandboxProvider(client).create_workload(
        sandbox_id="check",
        namespace="check",
        image_spec=request.image,
        entrypoint=request.entrypoint,
        env=context.sandbox_env,
        resource_limits=context.resource_limits,
        labels=context.labels,
        expires_at=None,
        execd_image="execd",
        egress_env=context.egress_env,
    )
    containers = client.created["spec"]["template"]["spec"]["containers"]
    sandbox = [c for c in containers if c["name"] == "sandbox"]
    if len(sandbox) != 1:
        sys.exit(f"the BatchSandbox has {len(sandbox)} sandbox containers: {containers}")
    return context, sandbox[0]


def check() -> None:
    _, container = create(CALLER_ENV)
    env, command = started(container)
    if list(env.items()) != list(CALLER_ENV.items()):
        sys.exit(f"the sandbox starts with the env {env}, want the caller's {CALLER_ENV}")
    if command != ["/opt/opensandbox/bootstrap.sh", *ENTRYPOINT]:
        sys.exit(f"the sandbox starts {command}, want bootstrap.sh and the caller's {ENTRYPOINT}")

    _, container = create({})
    if container.get("env"):
        sys.exit(f"a create with no env gave the sandbox container {container['env']}")

    # With a network policy, upstream's split for its egress sidecar stands.
    context, _ = create(
        {"OPENSANDBOX_EGRESS_LOG_LEVEL": "debug", "KEEP": "1"},
        network_policy={"defaultAction": "deny", "egress": []},
    )
    if context.sandbox_env != {"KEEP": "1"} or context.egress_env != {"OPENSANDBOX_EGRESS_LOG_LEVEL": "debug"}:
        sys.exit(f"with a network policy the split gave {context.sandbox_env} and {context.egress_env}")


if __name__ == "__main__":
    root = package_root()
    patch(root / "services" / "k8s" / "create_helpers.py", SPLIT_ANCHOR, SPLIT_PATCHED,
          "_build_create_workload_context's egress split")
    patch(root / "services" / "k8s" / "provider_common.py", EXECD_ANCHOR, EXECD_PATCHED,
          "_build_main_container's env")
    check()
    print("sandbox env patched: the caller's env and entrypoint reach the sandbox's process unchanged")
