"""bex's carried patch: Docker's capabilities and data volume on the sandbox container (w9/m1116).

Render's sandboxes run Docker and Docker Compose with no opt-in, and so do
Devin's machines (ADR104 D6). A nested `dockerd` needs two things the OpenSandbox
server 0.2.2 cannot put on a sandbox pod from its configuration:

- `capabilities.add` on the `sandbox` container. `_build_main_container`
  (opensandbox_server/services/k8s/provider_common.py) sets a security context
  only for an egress sidecar or the isolation extension, and the BatchSandbox
  template cannot carry one: `_merge_pod_spec_extras` copies only the
  template's volumes and the `sandbox` container's volumeMounts, and every other
  container field is the server's own.
- A writable volume at `/var/lib/docker`: gVisor needs a tmpfs (or an emptyDir)
  there for Docker 29's overlay upper layer (ADR104 D6).

This patch adds `[kubernetes.sandbox_docker]` to the server's configuration:

    [kubernetes.sandbox_docker]
    capabilities_add = ["SYS_ADMIN", "NET_ADMIN"]
    data_volume = {}                     # an emptyDir at /var/lib/docker on node disk
    data_volume = { medium = "Memory" }  # the same as a tmpfs
    save_data = true                     # suspensions and snapshots keep it

`BatchSandboxProvider.create_workload` (services/k8s/batchsandbox_provider.py)
adds the configured capabilities to the `sandbox` container and the configured
emptyDir, named bex-docker-data, at /var/lib/docker. With the table absent, or
an empty list and no data_volume, the BatchSandbox is exactly the one the server
built before this patch. The RuntimeClass every sandbox runs on is already the
server's own setting, `[secure_runtime] k8s_runtime_class`; the check below
proves it wins over the template's runtimeClassName.

`save_data` puts the annotation bex.co/docker-data on the Pod template, which
tells the snapshot controller to save that volume (w9/m1196,
patches/controller-docker-data.patch). Set it only while `[runtime] execd_image`
brings bex-docker-restore: a sandbox created without that program could not put
the data back. No caller can set the annotation, since the server prefixes a
create's own ones with opensandbox.io/.

Admission decides who may use it: bex-sandbox-pods
(deploy/gitops/base/sandbox-pod-admission.yaml) admits SYS_ADMIN and NET_ADMIN
only on the `sandbox` container of a pod on the approved Docker RuntimeClass.

server.Dockerfile runs this after the other server patches. It renders a
BatchSandbox through the server's own configuration loader and create path
before editing anything, edits the installed modules, then renders again and
fails the build when an edit or a check fails: with the keys empty the
BatchSandbox must equal the unpatched one, and with them set it must differ by
exactly the capabilities, the volume and the RuntimeClass. Drop it once
upstream can set a sandbox container's capabilities and volumes from its
configuration.
"""

import copy
import importlib.util
import json
import pathlib
import subprocess
import sys
import tempfile

CONFIG_FIELD_ANCHOR = """    execd_init_resources: Optional["ExecdInitResources"] = Field(
"""
CONFIG_FIELD_PATCHED = """    sandbox_docker: Optional["SandboxDockerConfig"] = Field(
        default=None,
        description=(
            "bex (w9/m1116): capabilities added to the sandbox container and an "
            "emptyDir at /var/lib/docker, for Docker inside a sandbox. "
            "Absent or empty: neither."
        ),
    )
    execd_init_resources: Optional["ExecdInitResources"] = Field(
"""

CONFIG_CLASS_ANCHOR = """class ExecdInitResources(BaseModel):
"""
CONFIG_CLASS_PATCHED = '''class SandboxDockerConfig(BaseModel):
    """bex (w9/m1116): what a nested dockerd needs on the sandbox container."""

    capabilities_add: list[str] = Field(
        default_factory=list,
        description='Capabilities added to the sandbox container, e.g. ["SYS_ADMIN", "NET_ADMIN"].',
    )
    data_volume: Optional[Dict[str, str]] = Field(
        default=None,
        description=(
            "An emptyDir mounted at /var/lib/docker, in Kubernetes' spelling: "
            '{} for node disk, {medium = "Memory"} for a tmpfs, optionally sizeLimit. '
            "Absent: no volume."
        ),
    )
    save_data: bool = Field(
        default=False,
        description="Suspensions and snapshots keep data_volume, which must be on node disk (w9/m1196).",
    )

    @field_validator("capabilities_add")
    @classmethod
    def _capability_names(cls, value: list[str]) -> list[str]:
        for name in value:
            if not re.fullmatch(r"[A-Z][A-Z0-9_]*", name) or name.startswith("CAP_"):
                raise ValueError(
                    f"sandbox_docker.capabilities_add: {name!r} is not a Kubernetes capability name "
                    "(upper case, without CAP_)"
                )
        if len(set(value)) != len(value):
            raise ValueError("sandbox_docker.capabilities_add names a capability twice")
        return value

    @field_validator("data_volume")
    @classmethod
    def _empty_dir(cls, value: Optional[Dict[str, str]]) -> Optional[Dict[str, str]]:
        if value is None:
            return value
        unknown = set(value) - {"medium", "sizeLimit"}
        if unknown:
            raise ValueError(f"sandbox_docker.data_volume: unknown emptyDir fields {sorted(unknown)}")
        if value.get("medium", "") not in ("", "Memory"):
            raise ValueError("sandbox_docker.data_volume.medium must be empty or Memory")
        return value

    @model_validator(mode="after")
    def _saves_a_disk(self) -> "SandboxDockerConfig":
        if self.save_data and (self.data_volume is None or self.data_volume.get("medium")):
            raise ValueError("sandbox_docker.save_data needs a data_volume on node disk")
        return self


class ExecdInitResources(BaseModel):
'''

PROVIDER_INIT_ANCHOR = """        self.image_pull_policy = k8s_config.image_pull_policy if k8s_config else "IfNotPresent"
"""
PROVIDER_INIT_PATCHED = """        self.image_pull_policy = k8s_config.image_pull_policy if k8s_config else "IfNotPresent"
        # bex (w9/m1116): Docker's capabilities and data volume, or None.
        self.sandbox_docker = k8s_config.sandbox_docker if k8s_config else None
"""

PROVIDER_CONTAINER_ANCHOR = """        containers = [_container_to_dict(main_container)]
"""
PROVIDER_CONTAINER_PATCHED = """        docker_volumes = _bex_add_sandbox_docker(main_container, self.sandbox_docker)
        containers = [_container_to_dict(main_container)]
"""

PROVIDER_VOLUMES_ANCHOR = """        pod_spec = {
            "automountServiceAccountToken": False,
"""
PROVIDER_VOLUMES_PATCHED = """        pod_volumes.extend(docker_volumes)
        pod_spec = {
            "automountServiceAccountToken": False,
"""

PROVIDER_ANNOTATIONS_ANCHOR = """                    "annotations": annotations or {},
"""
PROVIDER_ANNOTATIONS_PATCHED = """                    "annotations": _bex_docker_annotations(annotations, self.sandbox_docker),
"""

PROVIDER_HELPER = '''

def _bex_docker_annotations(annotations, sandbox_docker):
    """bex (w9/m1196): the Pod template's annotations, with the mark that tells
    the snapshot controller to save /var/lib/docker."""
    if sandbox_docker is None or not sandbox_docker.save_data:
        return annotations or {}
    return {**(annotations or {}), "bex.co/docker-data": "save"}


def _bex_add_sandbox_docker(main_container, sandbox_docker):
    """bex (w9/m1116): add [kubernetes.sandbox_docker]'s capabilities and
    /var/lib/docker mount to the sandbox container, and return the pod volumes
    to add. Nothing when the setting is absent or empty."""
    if sandbox_docker is None:
        return []
    from kubernetes.client import V1Capabilities, V1SecurityContext, V1VolumeMount

    if sandbox_docker.capabilities_add:
        context = main_container.security_context or V1SecurityContext()
        capabilities = context.capabilities or V1Capabilities()
        have = list(capabilities.add or [])
        capabilities.add = have + [c for c in sandbox_docker.capabilities_add if c not in have]
        context.capabilities = capabilities
        main_container.security_context = context
    if sandbox_docker.data_volume is None:
        return []
    main_container.volume_mounts = list(main_container.volume_mounts or []) + [
        V1VolumeMount(name="bex-docker-data", mount_path="/var/lib/docker")
    ]
    return [{"name": "bex-docker-data", "emptyDir": dict(sandbox_docker.data_volume)}]
'''

# A template shaped like deploy/opensandbox/batchsandbox-template.yaml: it pins
# its own runtimeClassName and carries a volume the server merges in.
TEMPLATE = """\
metadata:
  labels:
    app.bex.co/regime: sandbox
spec:
  replicas: 1
  template:
    metadata:
      labels:
        app.bex.co/regime: sandbox
    spec:
      runtimeClassName: gvisor
      automountServiceAccountToken: false
      nodeSelector:
        bex.co/pool: sandbox
      volumes:
        - name: from-template
          emptyDir:
            sizeLimit: 1Mi
      containers:
        - name: sandbox
          volumeMounts:
            - name: from-template
              mountPath: /from-template
              readOnly: true
"""

CONFIG = """\
[runtime]
type = "kubernetes"
execd_image = "execd"

[secure_runtime]
type = "gvisor"
k8s_runtime_class = "{runtime_class}"

[kubernetes]
namespace = "check"
workload_provider = "batchsandbox"
batchsandbox_template_file = "{template}"
{docker}
"""

EMPTY_KEYS = """
[kubernetes.sandbox_docker]
capabilities_add = []
"""

DOCKER_CAPABILITIES = ["SYS_ADMIN", "NET_ADMIN"]
DOCKER_KEYS = """
[kubernetes.sandbox_docker]
capabilities_add = ["SYS_ADMIN", "NET_ADMIN"]
data_volume = { medium = "Memory", sizeLimit = "8Gi" }
"""
SAVED_KEYS = """
[kubernetes.sandbox_docker]
data_volume = {}
save_data = true
"""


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


def render(config_path: str) -> dict:
    """The BatchSandbox the server creates for a create shaped like bex-api's,
    under the configuration at config_path, loaded as the server loads it."""
    from opensandbox_server.api.schema import ImageSpec
    from opensandbox_server.config import load_config
    from opensandbox_server.services.k8s.batchsandbox_provider import BatchSandboxProvider

    client = CapturingClient()
    BatchSandboxProvider(client, load_config(config_path)).create_workload(
        sandbox_id="check",
        namespace="check",
        image_spec=ImageSpec(uri="alpine:3"),
        entrypoint=["/bin/sh", "-c", "exec sleep infinity"],
        env={"BEX_X": "1"},
        resource_limits={"cpu": "1", "memory": "2Gi"},
        labels={"bex.co/owner": "check"},
        expires_at=None,
        execd_image="execd",
    )
    return client.created


def render_in_child(config_path: str) -> dict:
    """render() in a fresh interpreter, so it sees the modules as they are on disk."""
    out = subprocess.run(
        [sys.executable, __file__, "--render", config_path],
        check=True,
        capture_output=True,
        text=True,
    )
    return json.loads(out.stdout)


def write_config(directory: pathlib.Path, name: str, docker: str, runtime_class: str = "gvisor") -> str:
    path = directory / name
    path.write_text(
        CONFIG.format(runtime_class=runtime_class, template=directory / "template.yaml", docker=docker)
    )
    return str(path)


def check(before: dict, directory: pathlib.Path) -> None:
    absent = render_in_child(write_config(directory, "absent.toml", ""))
    empty = render_in_child(write_config(directory, "empty.toml", EMPTY_KEYS))
    if absent != before or empty != before:
        sys.exit(
            "with [kubernetes.sandbox_docker] absent or empty the BatchSandbox changed:\n"
            f"before {json.dumps(before, sort_keys=True)}\n"
            f"absent {json.dumps(absent, sort_keys=True)}\n"
            f"empty  {json.dumps(empty, sort_keys=True)}"
        )

    docker = render_in_child(write_config(directory, "docker.toml", DOCKER_KEYS, "check-docker"))
    want = copy.deepcopy(before)
    pod = want["spec"]["template"]["spec"]
    pod["runtimeClassName"] = "check-docker"
    sandbox = [c for c in pod["containers"] if c["name"] == "sandbox"]
    if len(sandbox) != 1 or "securityContext" in sandbox[0]:
        sys.exit(f"the unpatched sandbox container is not the one this check expects: {pod['containers']}")
    sandbox[0]["securityContext"] = {"capabilities": {"add": DOCKER_CAPABILITIES}}
    sandbox[0]["volumeMounts"].insert(1, {"name": "bex-docker-data", "mountPath": "/var/lib/docker"})
    pod["volumes"].insert(1, {"name": "bex-docker-data", "emptyDir": {"medium": "Memory", "sizeLimit": "8Gi"}})
    if docker != want:
        sys.exit(
            "with [kubernetes.sandbox_docker] set the BatchSandbox is not today's plus the capabilities, "
            f"the volume and the RuntimeClass:\ngot  {json.dumps(docker, sort_keys=True)}\n"
            f"want {json.dumps(want, sort_keys=True)}"
        )

    saved = render_in_child(write_config(directory, "saved.toml", SAVED_KEYS))
    want = copy.deepcopy(before)
    want["spec"]["template"]["metadata"]["annotations"]["bex.co/docker-data"] = "save"
    pod = want["spec"]["template"]["spec"]
    pod["containers"][0]["volumeMounts"].insert(1, {"name": "bex-docker-data", "mountPath": "/var/lib/docker"})
    pod["volumes"].insert(1, {"name": "bex-docker-data", "emptyDir": {}})
    if saved != want:
        sys.exit(
            "with save_data set the BatchSandbox is not today's plus the volume and its annotation:\n"
            f"got  {json.dumps(saved, sort_keys=True)}\nwant {json.dumps(want, sort_keys=True)}"
        )

    # Typos fail at startup rather than rendering a pod Docker cannot use.
    for bad in (
        '[kubernetes.sandbox_docker]\ncapabilities_add = ["sys_admin"]\n',
        '[kubernetes.sandbox_docker]\ncapabilities_add = ["CAP_SYS_ADMIN"]\n',
        '[kubernetes.sandbox_docker]\ndata_volume = { medium = "HugePages" }\n',
        '[kubernetes.sandbox_docker]\ndata_volume = { hostPath = "/var/lib/docker" }\n',
        '[kubernetes.sandbox_docker]\nsave_data = true\n',
        '[kubernetes.sandbox_docker]\ndata_volume = { medium = "Memory" }\nsave_data = true\n',
    ):
        bad_config = write_config(directory, "bad.toml", bad)
        refused = subprocess.run(
            [sys.executable, __file__, "--render", bad_config], capture_output=True, text=True
        )
        if refused.returncode == 0:
            sys.exit(f"the server accepted an invalid [kubernetes.sandbox_docker]: {bad!r}")


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--render":
        print(json.dumps(render(sys.argv[2])))
        sys.exit(0)

    with tempfile.TemporaryDirectory() as tmp:
        directory = pathlib.Path(tmp)
        (directory / "template.yaml").write_text(TEMPLATE)
        # The unpatched server ignores the table it does not know.
        before = render_in_child(write_config(directory, "before.toml", EMPTY_KEYS))

        root = package_root()
        patch(root / "config.py", CONFIG_FIELD_ANCHOR, CONFIG_FIELD_PATCHED,
              "KubernetesRuntimeConfig.execd_init_resources")
        patch(root / "config.py", CONFIG_CLASS_ANCHOR, CONFIG_CLASS_PATCHED, "ExecdInitResources")
        provider = root / "services" / "k8s" / "batchsandbox_provider.py"
        patch(provider, PROVIDER_INIT_ANCHOR, PROVIDER_INIT_PATCHED, "BatchSandboxProvider.__init__")
        patch(provider, PROVIDER_CONTAINER_ANCHOR, PROVIDER_CONTAINER_PATCHED,
              "create_workload's main container")
        patch(provider, PROVIDER_VOLUMES_ANCHOR, PROVIDER_VOLUMES_PATCHED, "create_workload's pod volumes")
        patch(provider, PROVIDER_ANNOTATIONS_ANCHOR, PROVIDER_ANNOTATIONS_PATCHED,
              "create_workload's Pod annotations")
        provider.write_text(provider.read_text() + PROVIDER_HELPER)

        check(before, directory)
    print("sandbox container patched: [kubernetes.sandbox_docker] adds Docker's capabilities and /var/lib/docker")
