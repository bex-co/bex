"""bex's carried patch to the OpenSandbox server's execd installer (w22/m790).

Every sandbox pod gets an `execd-installer` init container that copies execd
and bootstrap.sh out of the configured `execd_image` into the `opensandbox-bin`
emptyDir at /opt/opensandbox (`_build_execd_init_container`,
opensandbox_server/services/k8s/provider_common.py). Its script is fixed in the
server, and a BatchSandbox template cannot add an init container of its own:
the server's `_deep_merge` replaces lists. So this adds four steps to the script:
copy ./bex-exec, bex's exec helper, ./bex-docker-restore, which puts Docker's
data back after a resume (w9/m1196), ./bex-dockerd, which starts Docker in a
customer's own image (w9-routine/169), and ./bex-ca-roots.crt, the public CAs
for an image without any (w3-routine/310), when the image has them
(deploy/opensandbox/execd.Dockerfile). Without one its step does nothing and the
installer still exits 0, so an upstream execd image keeps working.

server.Dockerfile runs this right after installing the server. It edits the
installed module, then runs the patched script against an image layout with
these files and some without, and fails the build when either the edit or a
check fails. Drop it once upstream lets a template add an init container.
"""

import importlib.util
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

ANCHOR = '''        "(cp /usr/local/bin/bwrap /opt/opensandbox/bwrap && "
        "chmod +x /opt/opensandbox/bwrap || true)"
    )'''
PATCHED = '''        "(cp /usr/local/bin/bwrap /opt/opensandbox/bwrap && "
        "chmod +x /opt/opensandbox/bwrap || true) && "
        "(cp ./bex-exec /opt/opensandbox/bex-exec && "
        "chmod +x /opt/opensandbox/bex-exec || true) && "
        "(cp ./bex-docker-restore /opt/opensandbox/bex-docker-restore && "
        "chmod +x /opt/opensandbox/bex-docker-restore || true) && "
        "(cp ./bex-dockerd /opt/opensandbox/bex-dockerd && "
        "chmod +x /opt/opensandbox/bex-dockerd || true) && "
        "(cp ./bex-ca-roots.crt /opt/opensandbox/bex-ca-roots.crt || true)"
    )'''
HELPERS = ["bex-exec", "bex-docker-restore", "bex-dockerd"]
FILES = [*HELPERS, "bex-ca-roots.crt"]


def module_path() -> pathlib.Path:
    spec = importlib.util.find_spec("opensandbox_server")
    if spec is None or not spec.submodule_search_locations:
        sys.exit("opensandbox_server is not installed")
    root = pathlib.Path(list(spec.submodule_search_locations)[0])
    return root / "services" / "k8s" / "provider_common.py"


def patch(path: pathlib.Path) -> None:
    source = path.read_text()
    if source.count(ANCHOR) != 1:
        sys.exit(f"{path}: the execd installer script changed upstream; re-author this patch")
    path.write_text(source.replace(ANCHOR, PATCHED))


def installer_script() -> str:
    from opensandbox_server.services.k8s.provider_common import _build_execd_init_container

    return _build_execd_init_container("execd", None).args[0]


def check(script: str) -> None:
    """Run the installer in an execd image's layout, with every file of bex's,
    with each alone and with none. It writes to /opt/opensandbox, so this runs
    only in the image build, which removes that directory afterwards."""
    target = pathlib.Path("/opt/opensandbox")
    for files in (FILES, *([name] for name in FILES), []):
        shutil.rmtree(target, ignore_errors=True)
        target.mkdir(parents=True)
        with tempfile.TemporaryDirectory() as image:
            names = ["execd", "bootstrap.sh"] + files
            for name in names:
                pathlib.Path(image, name).write_text("#!/bin/sh\n")
            result = subprocess.run(["/bin/sh", "-c", script], cwd=image, check=False)
            if result.returncode != 0:
                sys.exit(f"the installer exited {result.returncode} (bex's files in the image: {files})")
            installed = sorted(os.listdir(target))
            want = sorted(names)
            if installed != want:
                sys.exit(f"the installer installed {installed}, want {want}")
            for name in files:
                if name in HELPERS and not os.access(target / name, os.X_OK):
                    sys.exit(f"the installed {name} is not executable")
    shutil.rmtree(target)


if __name__ == "__main__":
    patch(module_path())
    script = installer_script()
    for name in FILES:
        if f"./{name} " not in script:
            sys.exit(f"the patched installer script does not copy {name}")
    check(script)
    print("execd installer patched:", script)
