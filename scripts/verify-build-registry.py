#!/usr/bin/env python3
"""Check layer transfers at the build registry (w5/193).

Run python3 scripts/verify-build-registry.py with Docker and buildx. All
images, layers and requests are disposable, on an internal Docker network
with no published ports. The source serves one synthetic base layer. Zot
starts empty with the operator's dedupe and Docker compatibility settings.
The test observes requests, so it needs neither credentials nor another
workspace's content. The lifecycle receives synthetic buildpack output.
"""

import gzip
import hashlib
from http.server import BaseHTTPRequestHandler, HTTPServer
import io
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import parse_qs, urlsplit
import uuid


ROOT = Path(__file__).resolve().parent.parent
PYTHON = "python:3.12-slim@sha256:bd342b955c858c7a24b802810f1d0a236c9333365e9e4df6fadaa5545dde27f1"
BASE = "source.local:5000/base:latest"
ZOT = "zot.local:5000"


def pin(path, pattern):
    (image,) = re.findall(pattern + r"@sha256:[0-9a-f]{64}", (ROOT / path).read_text())
    return image


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def serve_base():
    """The layer stays offline until the successful-build control."""
    files = {"/v2/": ("application/json", b"{}")}

    def blob(media, data):
        files["/v2/base/blobs/" + digest(data)] = media, data
        return dict(mediaType=media, size=len(data), digest=digest(data))

    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w") as archive:
        archive.addfile(tarfile.TarInfo("base.txt"))
    raw = stream.getvalue()
    layer = blob("application/vnd.oci.image.layer.v1.tar+gzip", gzip.compress(raw, mtime=0))
    config = blob("application/vnd.oci.image.config.v1+json", json.dumps({
        "os": "linux",
        "architecture": {"x86_64": "amd64", "aarch64": "arm64"}[platform.machine()],
        "config": {"User": "1000:1000"},
        "rootfs": {"type": "layers", "diff_ids": [digest(raw)]},
        "history": [{"created_by": "fixture"}],
    }).encode())
    media = "application/vnd.oci.image.manifest.v1+json"
    manifest = json.dumps(dict(schemaVersion=2, mediaType=media, config=config, layers=[layer])).encode()
    for ref in ("latest", digest(manifest)):
        files["/v2/base/manifests/" + ref] = media, manifest

    class Source(BaseHTTPRequestHandler):
        def do_GET(self):
            path = urlsplit(self.path).path
            offline = path.endswith(layer["digest"]) and not Path("/tmp/online").exists()
            if path not in files or offline:
                self.send_error(404)
                return
            kind, data = files[path]
            self.send_response(200)
            self.send_header("Content-Type", kind)
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Docker-Content-Digest", digest(data))
            self.end_headers()
            if self.command == "GET":
                self.wfile.write(data)

        do_HEAD = do_GET

    server = HTTPServer(("", 5000), Source)
    print(layer["digest"], flush=True)
    server.serve_forever()


def docker(*args, check=True):
    result = subprocess.run(["docker", *args], text=True, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, timeout=180)
    if check and result.returncode:
        raise RuntimeError(result.stdout)
    return result


def lifecycle(network, root):
    # kpack v0.18's build_pod.go selects Platform API 0.9. Supply the files
    # normally produced by the detector and builder, plus one cacheable layer.
    image = pin("deploy/gitops/charts/kpack/upstream/release-0.18.0.yaml",
                "ghcr.io/buildpacks-community/kpack/lifecycle")
    layers = root / "layers"
    (layers / "config").mkdir(parents=True)
    (layers / "config/metadata.toml").write_text('[[processes]]\ntype="web"\ncommand="true"\ndirect=true\n')
    (layers / "group.toml").write_text('[[group]]\nid="test/fixture"\nversion="1.0"\napi="0.9"\n')
    (layers / "test_fixture/app").mkdir(parents=True)
    (layers / "test_fixture/app/content").write_text("launch")
    (layers / "test_fixture/app.toml").write_text("[types]\nlaunch=true\ncache=true\n")
    (root / "stack.toml").write_text(f'[run-image]\nimage="{BASE}"\n')
    uid, gid = os.getuid(), os.getgid()
    common = ["run", "--rm", "--network", network, "--user", f"{uid}:{gid}",
              "-e", "CNB_PLATFORM_API=0.9", "-e", f"CNB_USER_ID={uid}", "-e", f"CNB_GROUP_ID={gid}",
              "-e", "HOME=/tmp", "-v", f"{layers}:/layers", "-v", f"{root}/app:/workspace:ro",
              "-v", f"{root}/stack.toml:/cnb/stack.toml:ro", image]
    refs = [f"-cache-image={ZOT}/pack:kpack-cache", f"{ZOT}/pack:gen-1"]
    docker(*common, "/cnb/lifecycle/analyzer", "-run-image=" + BASE, *refs)
    docker(*common, "/cnb/lifecycle/exporter", "-report=/layers/report.toml", *refs)


def verify_requests(log, base):
    expected = {"pack/manifests/gen-1", "pack/manifests/kpack-cache",
                "app/manifests/gen-1", "app_cache/manifests/cache"}
    # A stripped query string would hide every mount. Require the same log
    # to show the positive control's base digest on the final upload PUT.
    uploaded = False
    mounts = 0
    for line in log.splitlines():
        if not line.startswith("{"):
            continue
        request = json.loads(line)
        if request.get("message") != "HTTP API":
            continue
        url = urlsplit(request["path"])
        query = parse_qs(url.query, keep_blank_values=True)
        if "mount" in query:
            mounts += 1
            if url.path != "/v2/pack/blobs/uploads/" or query["mount"] != [base]:
                raise AssertionError(f"unexpected mount request: {request['path']}")
        if request["method"] == "PUT" and request["statusCode"] == 201:
            expected.discard(url.path.removeprefix("/v2/"))
            if url.path.startswith("/v2/app/blobs/uploads/") and query.get("digest") == [base]:
                uploaded = True
    if expected:
        raise AssertionError(f"missing manifest writes in Zot log: {expected}")
    if not uploaded:
        raise AssertionError("Zot did not log the Dockerfile base layer upload")
    print(f"Image and cache pushes passed. Skopeo mounts 0, lifecycle run-image mounts {mounts}.")


def verify(network, root):
    source, destination = network + "-source", network + "-zot"
    build = "lego/operator/internal/build/build.go"
    buildkit = pin(build, r"moby/buildkit:v[\d.]+")
    skopeo = pin(build, r"quay.io/skopeo/stable:v[\d.]+")
    zot = "ghcr.io/project-zot/zot:" + pin("deploy/gitops/base/zot.yaml", r"v[\d.]+")
    (root / "config.json").write_text(json.dumps({
        "distSpecVersion": "1.1.0",
        "storage": {"rootDirectory": "/var/lib/registry", "dedupe": True},
        "http": {"address": "0.0.0.0", "port": "5000", "compat": ["docker2s2"]},
        "log": {"level": "info"},
    }))
    (root / "buildkitd.toml").write_text('[registry."source.local:5000"]\n  http=true\n')
    (root / "app").mkdir()
    (root / "app/content").write_text("fixture")
    (root / "app/Dockerfile").write_text(f"FROM {BASE}\n")
    docker("network", "create", "--internal", network)
    try:
        docker("run", "-d", "--name", source, "--network", network, "--network-alias", "source.local",
               "-v", f"{Path(__file__).resolve()}:/fixture.py:ro", PYTHON, "python", "/fixture.py", "--serve")
        docker("run", "-d", "--name", destination, "--network", network, "--network-alias", "zot.local",
               "-v", f"{root}/config.json:/etc/zot/config.json:ro", zot)
        docker("buildx", "create", "--name", network, "--driver", "docker-container",
               "--driver-opt", f"image={buildkit}", "--driver-opt", f"network={network}",
               "--buildkitd-config", root / "buildkitd.toml", "--bootstrap")
        source_log = docker("logs", source).stdout
        base = source_log.partition("\n")[0]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", base):
            raise AssertionError(f"source did not start: {source_log}")
        args = ["buildx", "build", "--builder", network, "--provenance=false", "--progress=plain",
                "--output", f"type=oci,dest={root}/image.tar,compression=zstd",
                "--cache-to", f"type=local,dest={root}/cache,mode=max,image-manifest=true,compression=zstd,ignore-error=true",
                root / "app"]
        # A FROM-only build can defer reading its base until the archive export.
        failed = docker(*args, check=False)
        if not failed.returncode or base not in failed.stdout or "not found" not in failed.stdout:
            raise AssertionError(f"expected unavailable layer to stop export: {failed.stdout}")
        print("An unavailable base layer stopped the Dockerfile export.")
        docker("exec", source, "touch", "/tmp/online")
        lifecycle(network, root)
        # COPY makes the cache non-empty. Both Skopeo copies start from disk.
        (root / "app/Dockerfile").write_text(f"FROM {BASE}\nCOPY content /content\n")
        docker(*args)
        copy = ["run", "--rm", "--network", network, "-v", f"{root}/image.tar:/data/image.tar:ro",
                "-v", f"{root}/cache:/data/cache:ro",
                skopeo, "copy", "--dest-tls-verify=false"]
        docker(*copy, "oci-archive:/data/image.tar", f"docker://{ZOT}/app:gen-1")
        docker(*copy, "--all", "oci:/data/cache", f"docker://{ZOT}/app_cache:cache")
        verify_requests(docker("logs", destination).stdout, base)
    finally:
        docker("buildx", "rm", network, check=False)
        docker("rm", "-fv", source, destination, check=False)
        docker("network", "rm", network)


if __name__ == "__main__":
    if sys.argv[1:] == ["--serve"]:
        serve_base()
    else:
        with tempfile.TemporaryDirectory(prefix="bex-build-registry-") as folder:
            os.environ["DOCKER_CONFIG"] = folder + "/docker"
            verify("dev-5-registry-" + uuid.uuid4().hex[:10], Path(folder))
