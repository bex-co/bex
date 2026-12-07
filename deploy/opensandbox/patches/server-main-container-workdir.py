"""bex's carried patch to the OpenSandbox server's main container (w3-routine/m833).

Every sandbox pod's main container (`_build_main_container`,
opensandbox_server/services/k8s/provider_common.py) is built without
`working_dir`, and `_container_to_dict` does not serialize `working_dir` into
the BatchSandbox / Sandbox CRD manifest either. The container runtime therefore
starts PID 1 and every `pods/exec` in the image's OCI `WORKDIR`, which:

- fails container start when `WORKDIR` names a regular file (e.g. `/etc/passwd`),
- creates a missing `WORKDIR` directory on disk before the entrypoint runs, and
- breaks every subsequent `pods/exec` if the tenant removes `WORKDIR` at runtime.

Setting `working_dir="/"` on the main `sandbox` container (and serializing
`workingDir` in `_container_to_dict`) avoids all three: `/` always exists,
containerd/runc and gVisor create nothing, and bex's entrypoint / exec wrappers
decide and enter the starting directory themselves (`sandboxdir.Decide`,
`/workspace` for agent sessions). The `execd-installer` init container keeps
its own image `WORKDIR` so `cp ./execd` and `cp ./bex-exec` keep working.

server.Dockerfile runs this right after installing the server. It edits the
installed module, then constructs and serializes both the main container and
the execd init container, failing the build when either the edit or a check
fails. Drop it once upstream supports `working_dir` on sandbox pods.
"""

import importlib.util
import pathlib
import sys

MAIN_CONTAINER_ANCHOR = """    return V1Container(
        name="sandbox",
        image=image_spec.uri,
        image_pull_policy=image_pull_policy,
        command=["/opt/opensandbox/bootstrap.sh"] + entrypoint,
        env=env_vars if env_vars else None,
        resources=resources,
        volume_mounts=volume_mounts,
        security_context=security_context,
    )"""

MAIN_CONTAINER_PATCHED = """    return V1Container(
        name="sandbox",
        image=image_spec.uri,
        image_pull_policy=image_pull_policy,
        command=["/opt/opensandbox/bootstrap.sh"] + entrypoint,
        working_dir="/",
        env=env_vars if env_vars else None,
        resources=resources,
        volume_mounts=volume_mounts,
        security_context=security_context,
    )"""

SERIALIZE_ANCHOR = """    if container.command:
        result["command"] = container.command
    if container.args:
        result["args"] = container.args"""

SERIALIZE_PATCHED = """    if container.command:
        result["command"] = container.command
    if container.args:
        result["args"] = container.args
    if container.working_dir:
        result["workingDir"] = container.working_dir"""


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "provider_common.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if source.count(MAIN_CONTAINER_ANCHOR) != 1:
        sys.exit(
            f"{path}: _build_main_container changed upstream; re-author this patch"
        )
    if source.count(SERIALIZE_ANCHOR) != 1:
        sys.exit(
            f"{path}: _container_to_dict changed upstream; re-author this patch"
        )
    source = source.replace(MAIN_CONTAINER_ANCHOR, MAIN_CONTAINER_PATCHED, 1)
    source = source.replace(SERIALIZE_ANCHOR, SERIALIZE_PATCHED, 1)
    path.write_text(source)


def check() -> None:
    from opensandbox_server.api.schema import ImageSpec
    from opensandbox_server.services.k8s.provider_common import (
        _build_execd_init_container,
        _build_main_container,
        _container_to_dict,
    )

    main = _build_main_container(ImageSpec(uri="alpine:3"), ["/bin/sh"], {}, {})
    if main.working_dir != "/":
        sys.exit(f"main container working_dir = {main.working_dir!r}, want '/'")

    serialized = _container_to_dict(main)
    if serialized.get("workingDir") != "/":
        sys.exit(
            f"serialized main container workingDir = {serialized.get('workingDir')!r}, want '/'"
        )

    init = _build_execd_init_container("execd", None)
    if init.working_dir is not None:
        sys.exit(
            f"execd-installer working_dir = {init.working_dir!r}, want None"
        )
    init_serialized = _container_to_dict(init)
    if "workingDir" in init_serialized:
        sys.exit(
            f"execd-installer serialized workingDir = {init_serialized['workingDir']!r}, want absent"
        )


if __name__ == "__main__":
    patch(module_path())
    check()
    print("main container working_dir patched to /")
