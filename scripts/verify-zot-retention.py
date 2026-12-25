#!/usr/bin/env python3
"""Run the registry's tag-retention rules on a real Zot (w8/m156).

A service's build is pushed as gen-<n> and, when a release runs on it, as
live-<n> for the same manifest. Zot gives each tag to the FIRST keepTags entry
whose pattern matches and applies that entry's count inside its own group, so
the order of the entries decides whether the live- rule ever sees a tag.

Pushes twelve builds that each went live, then six that never did, waits for
retention, and asserts what a running service and a rollback need:
  - the ten newest live- manifests are still there (by digest),
  - the two oldest live- manifests are gone,
  - of the builds that never went live, the five newest are there.

Runs only disposable Docker containers.
  python3 scripts/verify-zot-retention.py               # the rules as bex renders them
  python3 scripts/verify-zot-retention.py --legacy      # catch-all first: reproduces the loss
  python3 scripts/verify-zot-retention.py --kept-builds # a plan's count ahead of the catch-all
  python3 scripts/verify-zot-retention.py --rollback    # a rollback drops the older live- tag
  python3 scripts/verify-zot-retention.py --source      # buildpack builds' source- tags

With --legacy it passes when the old order loses every build that went live,
which is the defect; any other outcome fails.

With --kept-builds (w7/m429) the repository carries its workspace plan's count
as bex renders it (lego/operator/internal/registry/kept_builds.go): a policy
naming its workspace as "<workspace>/*" (w37/m1146), listed ahead of the "**"
catch-all. Zot applies the FIRST policy whose repositories match (pkg/retention
getRepoPolicy), so that repository and a second App's of the same workspace
keep only their plan's newest live- builds, while a repository of another
workspace the same builds are pushed to stays on the catch-all's ten. The plan
is Hobby: Render keeps "5 + current live build" (render.com/docs/rollbacks,
w41/m5), so the policy keeps six live- builds, the serving one and the five it
replaced.

With --rollback (w41/015) two repositories under that Hobby policy take twelve
builds that each went live, then a rollback to build ROLLBACK_TO: live-13 is
pushed at that build's manifest, as the operator's protectServingImage does.
In the first repository the older live- tag naming the same build is then
deleted (DELETE /v2/<repo>/manifests/<tag>), as the operator's stored-image
reading does (registry.SupersededLiveTags); the second keeps it, as bex did
before. Six builds that never went live follow, which age the restored
build's gen- tag out. It asserts that deleting one tag keeps the manifest
another tag names, and that after retention the first repository holds the
serving build under live-13 alone and the five it replaced, Render's "5 +
current live build", while the second holds one fewer.

With --source (w41/m14) every build is a buildpack build: before its gen-
tag, its source image, the build clone's checkout kpack builds from, is
pushed as source-gen-<n>. The source- rule sits between the live- rule and
the catch-all, so the same builds stay as without source tags, and only the
newest source images. With --source-unruled the source tags are pushed
without their rule, and the catch-all's five then hold source images in place
of builds: it passes when that loss is reproduced.
"""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

from docker_isolated import isolate_docker
import zot_image

isolate_docker()
IMAGE = os.environ.get("BEX_ZOT_IMAGE") or zot_image.production()
# lego/operator/internal/registry/zotconfig.go: defaultRetentionCount and
# liveRetentionCount, in the order buildBaseZotConfig renders them.
LIVE = {"patterns": ["^live-.*"], "mostRecentlyPushedCount": 10}
PUSHED = {"patterns": [".*"], "mostRecentlyPushedCount": 5}
# zotconfig.go: SourceTagPrefix and sourceRetentionCount.
SOURCE = {"patterns": ["^source-.*"], "mostRecentlyPushedCount": 2}
LIVE_BUILDS, LATER_BUILDS = 12, 6
REPO = "tea-fixture/web"
# --kept-builds: REPO and SIBLING are Hobby services of one workspace, whose
# policy keeps their 5 replaced live- builds plus the serving one
# (kept_builds.go's servingBuild): fewer than the catch-all, so the run tells
# which policy Zot applied. OTHER, of another workspace, stays on the catch-all.
HOBBY_KEPT_BUILDS = 5
KEPT = {"patterns": ["^live-.*"], "mostRecentlyPushedCount": HOBBY_KEPT_BUILDS + 1}
SIBLING, OTHER = "tea-fixture/api", "tea-other/web"
# --rollback: the build the service rolls back to, in the middle of the six
# live builds the Hobby policy keeps.
ROLLBACK_TO = 10


def docker(*args, check=True):
    return subprocess.run(
        ["docker", *args], check=check, text=True, capture_output=True, timeout=120
    )


def main():
    legacy = "--legacy" in sys.argv[1:]
    kept_builds = "--kept-builds" in sys.argv[1:]
    rollback = "--rollback" in sys.argv[1:]
    unruled = "--source-unruled" in sys.argv[1:]
    sourced = unruled or "--source" in sys.argv[1:]
    assert legacy + kept_builds + rollback + sourced <= 1, "--legacy, --kept-builds, --rollback and --source are separate runs"
    keep_tags = [PUSHED, LIVE] if legacy else [LIVE, PUSHED]
    if sourced and not unruled:
        keep_tags = [LIVE, SOURCE, PUSHED]
    policies = [{"repositories": ["**"], "deleteUntagged": True, "keepTags": keep_tags}]
    live_kept = {REPO: LIVE["mostRecentlyPushedCount"]}
    if rollback:
        policies.insert(0, {
            "repositories": [REPO, OTHER], "deleteUntagged": True, "keepTags": [KEPT, PUSHED],
        })
        live_kept = {REPO: KEPT["mostRecentlyPushedCount"], OTHER: KEPT["mostRecentlyPushedCount"]}
    if kept_builds:
        policies.insert(0, {
            "repositories": [REPO.split("/")[0] + "/*"], "deleteUntagged": True, "keepTags": [KEPT, PUSHED],
        })
        live_kept = {**dict.fromkeys([REPO, SIBLING], KEPT["mostRecentlyPushedCount"]),
                     OTHER: LIVE["mostRecentlyPushedCount"]}
    repos = list(live_kept)
    name = "bex-w8-retention-" + uuid.uuid4().hex[:10]
    with tempfile.TemporaryDirectory(prefix="bex-zot-retention-") as directory:
        root = Path(directory)
        data_directory = root / "data"
        data_directory.mkdir(mode=0o777)
        data_directory.chmod(0o777)
        config = {
            "distSpecVersion": "1.1.0",
            "storage": {
                "rootDirectory": "/var/lib/registry",
                "dedupe": True,
                "gc": True,
                "gcDelay": "5s",
                "gcInterval": "5s",
                "retention": {"policies": policies},
            },
            "http": {"address": "0.0.0.0", "port": "5000"},
            "log": {"level": "debug"},
        }
        (root / "config.json").write_text(json.dumps(config))
        try:
            docker(
                # As the caller, so the temporary directory can be removed.
                "run", "-d", "--name", name, "--user", f"{os.getuid()}:{os.getgid()}",
                "-p", "127.0.0.1::5000",
                "-v", f"{root / 'config.json'}:/etc/zot/config.json:ro",
                "-v", f"{data_directory}:/var/lib/registry", IMAGE,
            )
            port = docker("port", name, "5000/tcp").stdout.strip().split(":")[-1]
            origin = "http://127.0.0.1:" + port

            def request(path, method="GET", data=None, content_type=None):
                headers = {"Content-Type": content_type} if content_type else {}
                req = urllib.request.Request(
                    urllib.parse.urljoin(origin, path), data=data,
                    method=method, headers=headers,
                )
                try:
                    with urllib.request.urlopen(req, timeout=10) as response:
                        return response.status, response.headers, response.read()
                except urllib.error.HTTPError as error:
                    return error.code, error.headers, error.read()

            deadline = time.monotonic() + 60
            while True:
                try:
                    if request("/v2/")[0] == 200:
                        break
                except (OSError, urllib.error.URLError):
                    pass
                assert time.monotonic() < deadline, "registry did not become ready"
                time.sleep(0.25)

            def blob(repo, data):
                digest = "sha256:" + hashlib.sha256(data).hexdigest()
                code, headers, _ = request(f"/v2/{repo}/blobs/uploads/", "POST", b"")
                assert code == 202, ("start blob upload", code)
                location = headers["Location"]
                separator = "&" if "?" in location else "?"
                code, _, _ = request(
                    location + separator + urllib.parse.urlencode({"digest": digest}),
                    "PUT", data, "application/octet-stream",
                )
                assert code == 201, ("finish blob upload", code)
                return {"digest": digest, "size": len(data)}

            source_digests = {}

            def build(number, live):
                """Push build <number> to every repository as gen-<n>, and as
                live-<n> when it went live. The manifest is the same in each.
                With --source its source image goes first, as source-gen-<n>."""
                if sourced:
                    for repo in repos:
                        source = json.dumps({
                            "schemaVersion": 2,
                            "mediaType": "application/vnd.oci.image.manifest.v1+json",
                            "config": {**blob(repo, b"{}"), "mediaType": "application/vnd.oci.image.config.v1+json"},
                            "layers": [{
                                **blob(repo, f"checkout {number}".encode()),
                                "mediaType": "application/vnd.oci.image.layer.v1.tar+gzip",
                            }],
                        }).encode()
                        code, _, _ = request(
                            f"/v2/{repo}/manifests/source-gen-{number}", "PUT", source,
                            "application/vnd.oci.image.manifest.v1+json",
                        )
                        assert code == 201, ("source push", repo, number, code)
                    source_digests[number] = "sha256:" + hashlib.sha256(source).hexdigest()
                    time.sleep(1.1)
                for repo in repos:
                    manifest = json.dumps({
                        "schemaVersion": 2,
                        "mediaType": "application/vnd.oci.image.manifest.v1+json",
                        "config": {**blob(repo, b"{}"), "mediaType": "application/vnd.oci.image.config.v1+json"},
                        "layers": [{
                            **blob(repo, f"build {number}".encode()),
                            "mediaType": "application/vnd.oci.image.layer.v1.tar",
                        }],
                    }).encode()
                for tag in [f"gen-{number}"] + ([f"live-{number}"] if live else []):
                    for repo in repos:
                        code, _, _ = request(
                            f"/v2/{repo}/manifests/{tag}", "PUT", manifest,
                            "application/vnd.oci.image.manifest.v1+json",
                        )
                        assert code == 201, ("manifest push", repo, tag, code)
                    time.sleep(1.1)  # distinct push times, as real builds have
                return "sha256:" + hashlib.sha256(manifest).hexdigest()

            digests = {}
            for number in range(1, LIVE_BUILDS + 1):
                digests[number] = build(number, live=True)

            def stored(repo, number):
                return request(f"/v2/{repo}/manifests/{digests[number]}")[0] == 200

            def tags(repo):
                code, _, body = request(f"/v2/{repo}/tags/list")
                assert code == 200, ("tags list", repo, code)
                return set(json.loads(body)["tags"])

            # The build each live- tag names, oldest push first, per repository.
            live_order = {repo: list(range(1, LIVE_BUILDS + 1)) for repo in repos}
            first_later = LIVE_BUILDS + 1
            if rollback:
                # Generation 13 is the rollback: it builds nothing, and its
                # release pushes live-13 at the restored build's manifest.
                rolled = LIVE_BUILDS + 1
                older, newer = f"live-{ROLLBACK_TO}", f"live-{rolled}"
                for repo in repos:
                    code, headers, manifest = request(f"/v2/{repo}/manifests/{digests[ROLLBACK_TO]}")
                    assert code == 200, ("read the restored manifest", repo, code)
                    code, _, _ = request(
                        f"/v2/{repo}/manifests/{newer}", "PUT", manifest, headers["Content-Type"],
                    )
                    assert code == 201, ("rollback tag push", repo, code)
                    live_order[repo].append(ROLLBACK_TO)
                time.sleep(1.1)
                code, _, body = request(f"/v2/{REPO}/manifests/{older}", "DELETE")
                assert code == 202, ("delete the older live- tag", code, body)
                live_order[REPO].remove(ROLLBACK_TO)  # its first, older entry
                held_tags = tags(REPO)
                assert older not in held_tags and newer in held_tags, sorted(held_tags)
                assert stored(REPO, ROLLBACK_TO), f"deleting {older} removed the manifest {newer} names"
                print(f"{REPO}: DELETE {older} answered 202; build {ROLLBACK_TO} is still stored under {newer}")
                first_later = rolled + 1
            # Builds that never went live, which age gen- tags out of the
            # pushed window, so a build older than them is held by its live-
            # tag alone.
            last = first_later + LATER_BUILDS - 1
            for number in range(first_later, last + 1):
                digests[number] = build(number, live=False)

            # The newest live- builds the repository's policy keeps, and the
            # five newest of the builds that never went live.
            pushed_kept = set(range(last - PUSHED["mostRecentlyPushedCount"] + 1, last + 1))
            want = {
                repo: set(live_order[repo][-count:]) | pushed_kept
                for repo, count in live_kept.items()
            }
            want_kept = want[REPO]
            want_gone = set(digests) - want_kept

            # The old order keeps the five newest pushes of any kind.
            legacy_kept = pushed_kept
            settled = {REPO: legacy_kept} if legacy else want
            # Without their rule, source tags share the catch-all's five with
            # the gen- tags: the newest pushes alternate source, gen.
            if unruled:
                settled = {REPO: set(live_order[REPO][-LIVE["mostRecentlyPushedCount"]:]) | set(range(last - 2, last + 1))}

            # Retention has run once nothing it should drop is left; then wait
            # two more GC cycles, in which nothing else may go.
            def holdings():
                return {repo: {number for number in digests if stored(repo, number)} for repo in repos}

            deadline = time.monotonic() + 150
            while time.monotonic() < deadline:
                if all(held <= settled[repo] for repo, held in holdings().items()):
                    break
                time.sleep(3)
            time.sleep(12)
            held = holdings()
            kept = held[REPO]
            order = "catch-all first (legacy)" if legacy else "live- first"
            if kept_builds or rollback:
                for repo in repos:
                    print(f"{repo} ({live_kept[repo]} live kept): builds stored after retention: {sorted(held[repo])}")
                for repo in repos:
                    missing, extra = sorted(want[repo] - held[repo]), sorted(held[repo] - want[repo])
                    assert not missing, f"{repo}: builds {missing} are gone"
                    assert not extra, f"{repo}: builds {extra} should have been removed"
                if rollback:
                    # Only live-13 names the restored build now: its gen- tag
                    # aged out of the pushed window.
                    held_tags = tags(REPO)
                    assert f"gen-{ROLLBACK_TO}" not in held_tags and older not in held_tags, sorted(held_tags)
                    replaced = {
                        repo: sorted(set(live_order[repo][-KEPT["mostRecentlyPushedCount"]:]) - {ROLLBACK_TO})
                        for repo in repos
                    }
                    print(
                        f"PASS: after the rollback to build {ROLLBACK_TO}, {REPO}, which deleted {older}, holds it "
                        f"under {newer} alone and {len(replaced[REPO])} replaced live builds {replaced[REPO]}; "
                        f"{OTHER}, which kept {older}, holds {len(replaced[OTHER])} {replaced[OTHER]}"
                    )
                    return
                print(
                    f"PASS: the policy of {REPO}'s workspace, listed first, kept the {live_kept[REPO]} newest "
                    f"live- builds of {REPO} and {SIBLING}; {OTHER} stayed on the catch-all's {live_kept[OTHER]}"
                )
                return
            print(f"{order}: builds stored after retention: {sorted(kept)}")
            if sourced:
                sources = {number for number, digest in source_digests.items()
                           if request(f"/v2/{REPO}/manifests/{digest}")[0] == 200}
                print(f"source images stored after retention: {sorted(sources)}")
                if unruled:
                    lost = sorted(want_kept - kept)
                    assert lost, f"without the source- rule every build stayed: {sorted(kept)}"
                    print(f"REPRODUCED: without the source- rule, builds {lost} gave their place to source images {sorted(sources)}")
                    return
                newest = set(sorted(source_digests)[-SOURCE["mostRecentlyPushedCount"]:])
                assert sources == newest, f"source images {sorted(sources)} stored, want the newest {sorted(newest)}"
            if legacy:
                assert kept == legacy_kept, (
                    f"{order}: expected the old order to keep only {sorted(legacy_kept)}, got {sorted(kept)}"
                )
                print(
                    f"REPRODUCED: with the catch-all first, every build that went live "
                    f"({sorted(want_kept - legacy_kept)}) is gone after {LATER_BUILDS} later pushes"
                )
                return
            missing, extra = sorted(want_kept - kept), sorted(kept - want_kept)
            assert not missing, (
                f"{order}: builds {missing} are gone; a service running one of them cannot start a new "
                "instance, and a rollback to it cannot pull"
            )
            assert not extra, f"{order}: builds {extra} should have been removed"
            print(
                f"PASS: the {LIVE['mostRecentlyPushedCount']} newest live- builds and the "
                f"{PUSHED['mostRecentlyPushedCount']} newest other builds are stored; "
                f"{sorted(want_gone)} were removed"
            )
        except Exception:
            logs = docker("logs", "--tail", "15", name, check=False)
            print((logs.stdout + logs.stderr)[-3000:], file=sys.stderr)
            raise
        finally:
            docker("rm", "-f", name, check=False)


if __name__ == "__main__":
    main()
