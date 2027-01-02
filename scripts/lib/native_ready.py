#!/usr/bin/env python3
"""Make the native builds' ready copy (docs/ADR060 D3 amendment (w33/m984)).

  native_ready.py operators <repository>  # the commits whose operators it has to serve
  native_ready.py merge <directory> <operator's directory> ...   # what one copy for them is made from
  native_ready.py date <cache layout> <RFC 3339 time>
  native_ready.py pack <BuildKit state> <OCI layout> <BuildKit image> <platform> <toolchains>
  native_ready.py cat <OCI layout>        # its layer as a plain tar, to stdout
  native_ready.py covers <DaemonSet manifest> <directory>   # exit 1: the copy lacks something
  native_ready.py pin <DaemonSet manifest> <image> <digest> <key> <holds>
  native_ready.py inside <command> ...    # run it in a user and mount namespace

scripts/native-ready-image.sh runs date, pack, cat and inside in the image it
makes the copy in, whose Python 3.14 has zstd in its standard library.
"""

import hashlib
import io
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tarfile
from pathlib import Path

# The layout the operator's nativeReadySeed reads (nativeReadyFormat,
# lego/operator/internal/build/nativeready.go).
FORMAT = "1"
MARKER = "bex-ready"
# The toolchains the copy holds whole, one hash to a line
# (nativeReadyToolchains, the same file). A build on one of them stores no
# layer cache.
TOOLCHAINS = "bex-toolchains"
SNAPSHOTS = "runc-overlayfs/snapshots/snapshots"
BLOBS = "runc-overlayfs/content/blobs/sha256"
# What the seed reads of BuildKit's state; the rest (its lock, its build
# history, the cache mounts, the executor's scratch) stays out.
STATE = (
    "cache.db",
    "runc-overlayfs/containerdmeta.db",
    "runc-overlayfs/metadata_v2.db",
    "runc-overlayfs/workerid",
    "runc-overlayfs/snapshots/metadata.db",
    BLOBS,
    SNAPSHOTS,
)
OPAQUE = "user.overlay.opaque"
WHITEOUT = "user.overlay.whiteout"
# Smaller files are not worth reading twice to find their twins.
TWIN_BYTES = 64 << 10
# What production runs, and what its build nodes hold.
PLATFORM = "deploy/gitops/base/bex.yaml"
MANIFEST = "deploy/gitops/base/native-ready.yaml"
# deploy.yml's write-back, which names the commit it deployed.
DEPLOYED = "chore(deploy): pin platform images to "
# The manifest's account of the copy it pins, in the lines merge writes: the
# operators it was made for, how they start from it, the toolchains it lists.
HOLDS = re.compile(r"(?m)^(    bex\.co/native-ready-holds: \|\n)((?:      .+\n)+)")
HELD = re.compile(r"(?:operator [0-9a-f]{12}|start [0-9a-f]{64}|toolchain [0-9a-f]{64})")


def git(repo, *args):
    return subprocess.run(["git", "-C", str(repo), *args], check=True, stdout=subprocess.PIPE, text=True).stdout


def operators(repo):
    """The commits whose operators production may run until the next copy.

    The nodes get a new copy within the hour and production its new operator
    hours later, so a copy for main's alone would serve no build in between.
    First the one production is pinned to. Then the last other one pinned, which
    goes on running when a deploy's operator does not start, and is what a
    rollback leaves. Then those the nodes' copy was made for since, which a
    deploy already under way may be about to pin.
    """
    def controller(manifest):
        found = re.findall(r"(?m)^\s+- controller=\S+@(sha256:[0-9a-f]{64})$", manifest)
        if len(found) != 1:
            raise SystemExit(f"{PLATFORM} does not pin the operator exactly once")
        return found[0]

    def short(commit):
        return git(repo, "rev-parse", "--short=12", commit + "^{commit}").strip()

    runs = controller(Path(repo, PLATFORM).read_text())
    current = other = None
    for line in git(repo, "log", "-20", "--format=%H %s", "--grep=^" + DEPLOYED).splitlines():
        pin, subject = line.split(" ", 1)
        commit = short(subject.removeprefix(DEPLOYED).split()[0])
        if current is None and controller(git(repo, "show", f"{pin}:{PLATFORM}")) == runs:
            current = commit
        elif other is None:
            other = commit
        if current and other:
            break
    if current is None:
        raise SystemExit("none of the last 20 deploys pinned production's operator")
    made_for = [line.split()[1] for line in holds(Path(repo, MANIFEST)) if line.startswith("operator ")]
    newer = [c for c in made_for if subprocess.run(
        ["git", "-C", str(repo), "merge-base", "--is-ancestor", current, c], stderr=subprocess.DEVNULL).returncode == 0]
    return list(dict.fromkeys(c for c in (current, other, *newer) if c))


def merge(out, sources):
    """Write into out what one copy for several operators is made from.

    Each source is the directory cmd/native-ready wrote at the commit it is
    named after: production's first, main's last. Equal toolchains are made
    once, and the copy's list names them all. An operator that does not start
    from a copy as production's does, on another BuildKit or with another seed,
    is left out: no one copy serves both, and production's goes first.
    """
    sources = [Path(source) for source in dict.fromkeys(sources)]

    def start(source):
        return "".join((source / name).read_text() for name in ("buildkit-image", "seed"))

    served = [source for source in sources if start(source) == start(sources[0])]
    for source in sources:
        if source not in served:
            print(f"native-ready: the copy cannot serve {source.name} beside {sources[0].name}: it starts from one differently")
    files = {name: (sources[0] / name).read_text() for name in ("buildkit-image", "seed")}
    files["tools-image"] = (sources[-1] / "tools-image").read_text()
    for source in served:
        for path in sorted(source.glob("*.Dockerfile")):
            if path.read_text() not in files.values():
                name = path.name if path.name not in files else f"{path.stem}-{source.name}.Dockerfile"
                files[name] = path.read_text()
    toolchains = dict.fromkeys(line for source in served for line in (source / "toolchains").read_text().splitlines())
    files["toolchains"] = "".join(line + "\n" for line in toolchains)
    held = ["start " + hashlib.sha256(start(sources[0]).encode()).hexdigest(), *(f"toolchain {line}" for line in toolchains)]
    files["key"] = hashlib.sha256("\n".join(sorted(held)).encode()).hexdigest() + "\n"
    files["holds"] = "".join(line + "\n" for line in [*(f"operator {source.name}" for source in served), *held])
    for stale in Path(out).glob("*.Dockerfile"):
        stale.unlink()
    for name, body in files.items():
        Path(out, name).write_text(body)


def holds(manifest):
    """The lines of the manifest's account of the copy."""
    found = HOLDS.findall(Path(manifest).read_text())
    if len(found) != 1:
        raise SystemExit(f"{manifest} does not say what the copy holds exactly once")
    return [line.strip() for line in found[0][1].splitlines()]


def missing(manifest, directory):
    """What a copy made from directory holds and the manifest's does not.

    What the manifest's holds beyond that is no reason to make another: the
    operator it was for may come back, and it goes with the next copy.
    """
    held = set(holds(manifest))
    return [line for line in Path(directory, "holds").read_text().splitlines()
            if line not in held and not line.startswith("operator ")]


def date_cache(layout, when):
    """Date every step of an exported layer cache `when`.

    BuildKit takes the newest of the results it has for a step. An App's own
    cache, saved by a build that ran without the copy, holds the same steps with
    a later date than the copy's, and would win for as long as the App deploys:
    its layers would be unpacked again on every build. The dates are BuildKit's
    alone; no image carries them.
    """
    index_path = os.path.join(layout, "index.json")
    with open(index_path) as f:
        index = json.load(f)
    dated = 0
    for descriptor in index["manifests"]:
        manifest = json.loads(read_blob(layout, descriptor["digest"]))
        config = json.loads(read_blob(layout, manifest["config"]["digest"]))
        results = [r for record in config["records"] for r in (record.get("layers") or []) + (record.get("chains") or [])]
        if not results:
            raise SystemExit("a layer cache holds no step")
        for result in results:
            result["createdAt"] = when
        dated += len(results)
        write_blob(layout, config, manifest["config"])
        write_blob(layout, manifest, descriptor)
    with open(index_path, "w") as f:
        json.dump(index, f)
    return dated


def read_blob(layout, digest):
    with open(os.path.join(layout, "blobs", *digest.split(":")), "rb") as f:
        return f.read()


def write_blob(layout, value, descriptor=None):
    """Write value as a JSON blob, point descriptor at it and return it."""
    body = json.dumps(value).encode()
    descriptor = {} if descriptor is None else descriptor
    descriptor["digest"] = "sha256:" + hashlib.sha256(body).hexdigest()
    descriptor["size"] = len(body)
    with open(os.path.join(layout, "blobs", *descriptor["digest"].split(":")), "wb") as f:
        f.write(body)
    return descriptor


class Packer:
    """Writes a BuildKit state as one tar.

    A snapshot's directory is an overlay layer, and says what it takes out of
    the layers below in marks that overlay itself reads. containerd mounts the
    copy as an overlay of its own, which would act on those marks and hide
    them from the build's. So each is written in the form an overlay passes
    through and a nested one reads (Linux 6.7, overlayfs.rst § Nesting
    overlayfs mounts): a file with WHITEOUT, in directories marked OPAQUE "x".
    A build's overlays are mounted in a user namespace, which reads the
    user.overlay.* names.
    """

    def __init__(self, state, tar):
        self.state, self.tar = os.path.abspath(state), tar
        self.snapshots = os.path.join(self.state, SNAPSHOTS)
        self.links, self.twins = {}, {}
        self.holds_whiteout, self.whiteout_layers = set(), set()
        self.counts = {"files": 0, "bytes": 0, "whiteouts": 0, "linked bytes": 0}

    def find_whiteouts(self):
        for directory, names, files in os.walk(self.snapshots):
            for name in names + files:
                if is_whiteout(os.lstat(os.path.join(directory, name))):
                    self.holds_whiteout.add(directory)
                    snapshot = os.path.relpath(directory, self.snapshots).split(os.sep)[0]
                    self.whiteout_layers.add(os.path.join(self.snapshots, snapshot, "fs"))

    def xattrs(self, path, st):
        out = {}
        if stat.S_ISLNK(st.st_mode):
            return out
        for name in os.listxattr(path, follow_symlinks=False):
            if name.startswith(("security.selinux", "system.")):
                continue
            # A state made outside a user namespace has the other names.
            kept = "user." + name.removeprefix("trusted.") if name.startswith("trusted.overlay.") else name
            out[kept] = os.getxattr(path, name, follow_symlinks=False)
        if path in self.holds_whiteout or path in self.whiteout_layers:
            if path in self.holds_whiteout and out.get(OPAQUE) == b"y":
                raise SystemExit(f"{path} is opaque and holds a whiteout")
            out.setdefault(OPAQUE, b"x")
        return out

    def add(self, path, name):
        st = os.lstat(path)
        info = tarfile.TarInfo(name)
        info.uid, info.gid, info.mode, info.mtime = st.st_uid, st.st_gid, stat.S_IMODE(st.st_mode), int(st.st_mtime)
        xattrs = self.xattrs(path, st)
        if is_whiteout(st):
            info.mode, xattrs = 0o644, {WHITEOUT: b"y"}
            self.counts["whiteouts"] += 1
            self.write(info, xattrs)
        elif stat.S_ISREG(st.st_mode):
            self.add_file(path, st, info, xattrs)
        elif stat.S_ISDIR(st.st_mode):
            info.type = tarfile.DIRTYPE
            self.write(info, xattrs)
            for entry in sorted(os.scandir(path), key=lambda e: e.name):
                self.add(entry.path, name + "/" + entry.name)
        elif stat.S_ISLNK(st.st_mode):
            info.type, info.linkname = tarfile.SYMTYPE, os.readlink(path)
            self.write(info, xattrs)
        elif stat.S_ISFIFO(st.st_mode):
            info.type = tarfile.FIFOTYPE
            self.write(info, xattrs)
        else:
            raise SystemExit(f"{path} is a device or a socket, which the copy does not carry")

    def add_file(self, path, st, info, xattrs):
        inode = (st.st_dev, st.st_ino)
        twin = self.links.get(inode)
        if twin is None and st.st_size > TWIN_BYTES and path.startswith(self.snapshots + os.sep):
            with open(path, "rb") as f:
                body = hashlib.file_digest(f, "sha256").hexdigest()
            key = (body, st.st_mode, st.st_uid, st.st_gid, int(st.st_mtime), tuple(sorted(xattrs.items())))
            twin = self.twins.setdefault(key, info.name)
            if twin == info.name:
                twin = None
        self.links.setdefault(inode, twin or info.name)
        if twin is not None:
            info.type, info.linkname = tarfile.LNKTYPE, twin
            self.counts["linked bytes"] += st.st_size
            self.write(info, {})
            return
        info.size = st.st_size
        self.counts["files"] += 1
        self.counts["bytes"] += st.st_size
        with open(path, "rb") as f:
            self.write(info, xattrs, f)

    def write(self, info, xattrs, body=None):
        info.pax_headers = {
            "SCHILY.xattr." + name: value.decode("utf-8", "surrogateescape") for name, value in xattrs.items()
        }
        self.tar.addfile(info, body)

    def pack(self, buildkit_image, toolchains):
        if not re.fullmatch(rb"([0-9a-f]{64}\n)+", toolchains):
            raise SystemExit("not a list of toolchains")
        self.find_whiteouts()
        for path in directories(STATE):
            info = tarfile.TarInfo(path)
            info.type, info.mode = tarfile.DIRTYPE, 0o755
            self.write(info, {})
        for path in STATE:
            self.add(os.path.join(self.state, path), path)
        self.write_text(TOOLCHAINS, toolchains)
        self.mark(buildkit_image)

    def mark(self, buildkit_image):
        """Say, last, what a whole copy holds."""
        snapshots, blobs = (len(os.listdir(os.path.join(self.state, path))) for path in (SNAPSHOTS, BLOBS))
        if not snapshots or not blobs:
            raise SystemExit("the BuildKit state is empty")
        self.write_text(MARKER, f"{FORMAT} {buildkit_image} {snapshots} {blobs}\n".encode())
        self.counts.update(snapshots=snapshots, blobs=blobs)

    def write_text(self, name, body):
        info = tarfile.TarInfo(name)
        info.mode, info.size = 0o644, len(body)
        self.tar.addfile(info, io.BytesIO(body))


class Hashed:
    """A file that counts and hashes what is written through it."""

    def __init__(self, f):
        self.f, self.sha, self.size = f, hashlib.sha256(), 0

    def write(self, body):
        self.sha.update(body)
        self.size += len(body)
        self.f.write(body)
        return len(body)

    def digest(self):
        return "sha256:" + self.sha.hexdigest()


def is_whiteout(st):
    return stat.S_ISCHR(st.st_mode) and st.st_rdev == 0


def directories(paths):
    """The parents of paths, each once and before what it holds."""
    out = []
    for path in paths:
        parts = path.split("/")[:-1]
        for i in range(1, len(parts) + 1):
            parent = "/".join(parts[:i])
            if parent not in out:
                out.append(parent)
    return [d for d in out if d not in paths]


def pack(state, layout, buildkit_image, platform, toolchains):
    from compression import zstd  # Python 3.14

    if os.lstat(state).st_mode & stat.S_ISGID:
        # A new directory inherits it, so the copy's images would differ from
        # the ones a build unpacks for itself.
        raise SystemExit(f"{state} is setgid")
    with open(toolchains, "rb") as f:
        held = f.read()
    blobs = os.path.join(layout, "blobs", "sha256")
    os.makedirs(blobs)
    part = os.path.join(layout, "layer")
    options = {
        zstd.CompressionParameter.compression_level: 3,
        zstd.CompressionParameter.nb_workers: os.cpu_count() or 1,
    }
    with open(part, "wb") as f:
        stored = Hashed(f)
        with zstd.open(stored, "wb", options=options) as z:
            plain = Hashed(z)
            with tarfile.open(fileobj=plain, mode="w|", format=tarfile.PAX_FORMAT) as tar:
                packer = Packer(state, tar)
                packer.pack(buildkit_image, held)
    os.rename(part, os.path.join(blobs, stored.sha.hexdigest()))
    system, architecture = platform.split("/")
    config = write_blob(layout, {
        "architecture": architecture,
        "os": system,
        "config": {"Labels": {"org.opencontainers.image.source": "https://github.com/bex-co/bex"}},
        "rootfs": {"type": "layers", "diff_ids": [plain.digest()]},
        "history": [{"created_by": "scripts/native-ready-image.sh"}],
    })
    manifest = write_blob(layout, {
        "schemaVersion": 2,
        "mediaType": "application/vnd.oci.image.manifest.v1+json",
        "config": {"mediaType": "application/vnd.oci.image.config.v1+json", **config},
        "layers": [{
            "mediaType": "application/vnd.oci.image.layer.v1.tar+zstd",
            "digest": stored.digest(),
            "size": stored.size,
        }],
    })
    with open(os.path.join(layout, "index.json"), "w") as f:
        json.dump({
            "schemaVersion": 2,
            "mediaType": "application/vnd.oci.image.index.v1+json",
            "manifests": [{"mediaType": "application/vnd.oci.image.manifest.v1+json", **manifest}],
        }, f)
    with open(os.path.join(layout, "oci-layout"), "w") as f:
        f.write('{"imageLayoutVersion":"1.0.0"}')
    return {**packer.counts, "layer bytes": stored.size, "unpacked bytes": plain.size, "digest": manifest["digest"]}


def cat(layout, out):
    from compression import zstd  # Python 3.14

    with open(os.path.join(layout, "index.json")) as f:
        manifest = json.loads(read_blob(layout, json.load(f)["manifests"][0]["digest"]))
    with zstd.open(os.path.join(layout, "blobs", *manifest["layers"][0]["digest"].split(":"))) as f:
        shutil.copyfileobj(f, out, 1 << 20)


def pin(path, image, digest, key, held):
    """Write the copy's digest and key, and what it holds, into the native-ready DaemonSet."""
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest) or not re.fullmatch(r"[0-9a-f]{64}", key):
        raise SystemExit("not a digest and a key")
    lines = held.splitlines()
    if not any(line.startswith("toolchain ") for line in lines) or not all(HELD.fullmatch(line) for line in lines):
        raise SystemExit("not an account of what a copy holds")
    with open(path) as f:
        text = f.read()
    for pattern, value in (
        (rf"(?m)^(\s+reference: {re.escape(image)}@)sha256:[0-9a-f]{{64}}$", digest),
        (r'(?m)^(\s+bex\.co/native-ready-key: ")[0-9a-f]{64}(?="$)', key),
        (HOLDS, "".join(f"      {line}\n" for line in lines)),
    ):
        text, count = re.subn(pattern, lambda m, v=value: m.group(1) + v, text)
        if count != 1:
            raise SystemExit(f"{path} does not name the copy exactly once")
    with open(path, "w") as f:
        f.write(text)


def inside(command):
    """Run command as root of a user namespace that maps every id to itself.

    unshare(1) maps a range only through newuidmap, which the image lacks.
    """
    unshared, mapped = os.pipe(), os.pipe()
    child = os.fork()
    if child == 0:
        os.unshare(os.CLONE_NEWUSER)
        os.write(unshared[1], b"1")
        os.read(mapped[0], 1)
        os.unshare(os.CLONE_NEWNS)
        os.execvp(command[0], command)
    os.read(unshared[0], 1)
    for ids in ("uid_map", "gid_map"):
        with open(f"/proc/{child}/{ids}", "w") as f:
            f.write("0 0 65536\n")
    os.write(mapped[1], b"1")
    return os.waitstatus_to_exitcode(os.waitpid(child, 0)[1])


def main(argv):
    if len(argv) == 3 and argv[1] == "operators":
        print("\n".join(operators(argv[2])))
    elif len(argv) > 3 and argv[1] == "merge":
        merge(argv[2], argv[3:])
    elif len(argv) == 4 and argv[1] == "covers":
        lacks = missing(argv[2], argv[3])
        print("\n".join(["the build nodes' copy lacks:", *lacks] if lacks else ["the build nodes' copy has all of it"]))
        sys.exit(1 if lacks else 0)
    elif len(argv) == 4 and argv[1] == "date":
        print(f"dated {date_cache(argv[2], argv[3])} steps {argv[3]}")
    elif len(argv) == 7 and argv[1] == "pack":
        print(json.dumps(pack(*argv[2:])))
    elif len(argv) == 3 and argv[1] == "cat":
        cat(argv[2], sys.stdout.buffer)
    elif len(argv) == 7 and argv[1] == "pin":
        pin(*argv[2:])
    elif len(argv) > 2 and argv[1] == "inside":
        sys.exit(inside(argv[2:]))
    else:
        raise SystemExit(__doc__)


if __name__ == "__main__":
    sys.setrecursionlimit(10000)
    main(sys.argv)
