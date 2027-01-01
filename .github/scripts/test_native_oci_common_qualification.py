"""Local command/source controls only; no images, registry or actual SBOM claim."""
import argparse
import base64
import contextlib
import io
import gzip
import importlib.util
import itertools
import json
import os
import re
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


HERE = Path(__file__).resolve().parent


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


qualification = load("native_common_qualification", HERE / "native-common-qualify.py")
publisher = load("native_publisher_controls", HERE / "test_native_oci_workflow.py")
publisher.ROOT = HERE.parents[1]
# Identity projection from the retained real Syft1.55.0 Docker-source report
# in exact-python-default-20261029. Package rows below are small test controls,
# not a replacement or newly generated SBOM.
IMAGE = "sha256:6902ef50f66ace40e04e14dbfac2b58f5cc79f675612b7b4f154d4048e00383d"
MANIFEST = "sha256:645172b6476137c42feb86af17c35515aaf9af122dd7b7bab57ae42f2306e287"
OWNER = "bex-nq-" + "b" * 24
COMMON_REF = "ghcr.io/bex-co/bex-cnb-run@" + IMAGE
RESULTS = ("success", "failure", "cancelled", "skipped")


def inventory():
    return {"source": {"id": MANIFEST[7:], "name": "sha256", "version": IMAGE[7:], "type": "image",
                       "metadata": {"userInput": IMAGE, "imageID": IMAGE, "manifestDigest": MANIFEST,
                                    "mediaType": "application/vnd.docker.distribution.manifest.v2+json",
                                    "architecture": "arm64", "os": "linux"}},
            "unfilteredControlField": {"retained": ["all", "metadata"]}}


def document():
    return {"spdxVersion": "SPDX-2.3", "SPDXID": "SPDXRef-DOCUMENT", "documentDescribes": ["SPDXRef-DocumentRoot-Image-sha256"],
            "packages": [{"SPDXID": "SPDXRef-DocumentRoot-Image-sha256", "name": "sha256", "versionInfo": IMAGE[7:], "checksums": [{"algorithm": "SHA256", "checksumValue": MANIFEST[7:]}]},
                         {"name": "python", "versionInfo": "3.14.8"},
                         {"name": "libbrotli1", "versionInfo": "1.0.9-2+deb12u1", "externalRefs": [{"referenceLocator": "pkg:deb/debian/libbrotli1@1.0.9-2+deb12u1?arch=arm64"}]}],
            "unfilteredControlField": {"retained": ["all", "findings"]}}


class QualificationControls(unittest.TestCase):
    def initialize_owned(self, directory):
        env = dict(COMMON_IMAGE=COMMON_REF,
                   PRODUCER_SHA="a" * 40, VERIFICATION_SHA="a" * 40, GITHUB_SHA="a" * 40,
                   TARGET_PLATFORM="linux/amd64", RUNNER_TEMP=str(directory),
                   GITHUB_RUN_ID="123", GITHUB_RUN_ATTEMPT="1",
                   GITHUB_OUTPUT=str(directory / "outputs"), GITHUB_ENV=str(directory / "environment"))
        with patch.dict(os.environ, env), patch.object(qualification, "source_inventory", return_value={"CONTROL_ONLY": "host init fixture"}):
            qualification.initialize()
        outputs = dict(line.split("=", 1) for line in (directory / "outputs").read_text().splitlines())
        root = Path(outputs["root"])
        inputs = json.loads((root / "inputs.json").read_text())
        return root, inputs, Path(inputs["docker_config"])

    def test_public_qualification_is_secretless_and_uses_its_owned_empty_config(self):
        jobs = ProfileRoutingControls.jobs()
        for name in ("qualify", "qualify-profile"):
            job = jobs[name]
            # amd64 qualification runs natively on the hosted x64 runner.
            self.assertIn("    runs-on: ubuntu-latest\n", job)
            self.assertNotIn("aarch64", job)
            self.assertNotIn("ARM64", job)
            self.assertIn("    permissions:\n      contents: read\n", job)
            self.assertNotIn("packages:", job)
            self.assertNotIn("${{ secrets.", job)
            self.assertNotIn("docker login", job)
            self.assertLess(job.index("id: owned"), job.index("uses: docker/setup-buildx-action@"))
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory).resolve()
            root, inputs, config = self.initialize_owned(temporary)
            self.assertEqual(config.parent, root.parent)
            self.assertNotEqual(config, root)
            self.assertEqual(config.stat().st_mode & 0o777, 0o700)
            self.assertEqual(json.loads((config / ".qualification-owner.json").read_text()),
                             {"owner": inputs["owner"], "evidence_root": str(root)})
            exported = dict(line.split("=", 1) for line in (temporary / "environment").read_text().splitlines())
            self.assertEqual(exported, {"DOCKER_CONFIG": str(config)})
            self.assertFalse((config / "config.json").exists())
            qualification.manifest(root)
            self.assertNotIn(str(config), (root / "MANIFEST.json").read_text())

    def test_initialization_failure_keeps_exact_owner_scope_for_always_cleanup(self):
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory).resolve()
            with patch.object(qualification, "capacity", side_effect=OSError("controlled late init failure")):
                with self.assertRaises(OSError):
                    self.initialize_owned(temporary)
            outputs = dict(line.split("=", 1) for line in (temporary / "outputs").read_text().splitlines())
            root = Path(outputs["root"])
            inputs = json.loads((root / "inputs.json").read_text())
            config = qualification.owned_docker_config(root, inputs)
            self.assertTrue(config.is_dir())
            with patch.object(qualification.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, "", "")):
                qualification.cleanup(root)
            self.assertFalse(config.exists())

    def test_partial_initialization_removes_incomplete_scope_and_cleanup_stays_scoped(self):
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory).resolve()
            original_dump = qualification.dump

            def write(path, data):
                if path.name == ".qualification-owner.json":
                    raise OSError("controlled initial marker failure")
                original_dump(path, data)

            with patch.object(qualification, "dump", side_effect=write), self.assertRaises(OSError):
                self.initialize_owned(temporary)
            outputs = dict(line.split("=", 1) for line in (temporary / "outputs").read_text().splitlines())
            root = Path(outputs["root"])
            inputs = json.loads((root / "inputs.json").read_text())
            config = Path(inputs["docker_config"])
            self.assertFalse(config.exists())
            foreign = temporary / "foreign-config"
            foreign.mkdir()
            (foreign / "config.json").write_text("foreign sentinel")

            def execute(command, **kwargs):
                self.assertEqual(kwargs["env"]["DOCKER_CONFIG"], str(config))
                self.assertTrue((config / ".qualification-owner.json").is_file())
                return subprocess.CompletedProcess(command, 0, "", "")

            with patch.dict(os.environ, DOCKER_CONFIG=str(foreign)), patch.object(qualification.subprocess, "run", side_effect=execute):
                qualification.cleanup(root)
            self.assertFalse(config.exists())
            self.assertEqual((foreign / "config.json").read_text(), "foreign sentinel")

    def test_auth_cleanup_is_finally_scoped_and_drops_credentials_after_prior_failures(self):
        for failure in ("builder", "listing", "removal", "identity", "logout-timeout", "evidence-write"):
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as directory:
                temporary = Path(directory).resolve()
                root, inputs, config = self.initialize_owned(temporary)
                secret = "CONTROL-ONLY-FAKE-TOKEN"
                (config / "config.json").write_text(secret)
                foreign = temporary / "foreign-config"
                foreign.mkdir()
                (foreign / "config.json").write_text("foreign sentinel")
                calls = []

                def execute(command, **kwargs):
                    calls.append(command)
                    self.assertEqual(kwargs["env"]["DOCKER_CONFIG"], str(config))
                    if command[1] == "logout":
                        self.assertEqual(command, ["docker", "logout", "ghcr.io"])
                        self.assertEqual(kwargs["stdout"], subprocess.DEVNULL)
                        self.assertEqual(kwargs["stderr"], subprocess.DEVNULL)
                        if failure == "logout-timeout":
                            raise subprocess.TimeoutExpired(command, 20)
                        return subprocess.CompletedProcess(command, 0, secret, secret)
                    if command[1:3] == ["ps", "-aq"]:
                        return subprocess.CompletedProcess(command, 17 if failure == "listing" else 0,
                                                           "invalid-identity" if failure == "identity" else "a" * 64, "")
                    code = 17 if ((failure == "builder" and command[1] == "buildx")
                                  or (failure == "removal" and command[1] == "rm")) else 0
                    return subprocess.CompletedProcess(command, code, "", "")

                original_dump = qualification.dump

                def write(path, data):
                    if failure == "evidence-write" and path.name == "cleanup.json":
                        raise OSError("controlled evidence failure")
                    original_dump(path, data)

                expected = ValueError if failure == "identity" else OSError if failure == "evidence-write" else RuntimeError
                with patch.dict(os.environ, DOCKER_CONFIG=str(foreign)), patch.object(qualification.subprocess, "run", side_effect=execute), patch.object(qualification, "dump", side_effect=write):
                    with self.assertRaises(expected):
                        qualification.cleanup(root)
                self.assertEqual(calls[-1], ["docker", "logout", "ghcr.io"])
                self.assertFalse(config.exists())
                self.assertEqual((foreign / "config.json").read_text(), "foreign sentinel")
                if failure != "evidence-write":
                    receipt = (root / "cleanup.json").read_text()
                    self.assertNotIn(secret, receipt)
                    auth = json.loads(receipt)["operations"][-1]
                    self.assertTrue(auth["removed"])
                    self.assertEqual(auth["logout_exit_code"], 124 if failure == "logout-timeout" else 0)

    def test_skipped_buildx_setup_requires_both_exact_daemon_absence_proofs(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config = self.initialize_owned(Path(directory).resolve())
            owner = inputs["owner"]
            container = "buildx_buildkit_" + owner + "0"
            calls = []

            def execute(command, **kwargs):
                calls.append(command)
                self.assertEqual(kwargs["env"]["DOCKER_CONFIG"], str(config))
                if command[1:3] == ["container", "inspect"]:
                    self.assertEqual(command, ["docker", "container", "inspect", "--format", "{{json .Name}}", container])
                    self.assertEqual(kwargs["timeout"], 10)
                    return subprocess.CompletedProcess(command, 1, "[]\n", "Error: No such container: " + container + "\n")
                if command[1:3] == ["volume", "inspect"]:
                    self.assertEqual(command, ["docker", "volume", "inspect", "--format", "{{json .Name}}", container + "_state"])
                    self.assertEqual(kwargs["timeout"], 10)
                    return subprocess.CompletedProcess(command, 1, "", "Error response from daemon: get " + container + "_state: no such volume\n")
                if command[1:3] == ["buildx", "rm"]:
                    # The old helper takes this failing CLI path before setup.
                    return subprocess.CompletedProcess(command, 1, "", "docker: unknown command: docker buildx\n")
                self.assertIn(command[1:3], [["ps", "-aq"], ["image", "ls"], ["logout", "ghcr.io"]])
                return subprocess.CompletedProcess(command, 0, "", "")

            with patch.dict(os.environ, QUALIFICATION_BUILDX_SETUP_OUTCOME="skipped"), \
                 patch.object(qualification.subprocess, "run", side_effect=execute):
                qualification.cleanup(root)
            builder = json.loads((root / "cleanup.json").read_text())["operations"][0]
            self.assertEqual(builder["state"], "daemon-confirmed-absent-before-setup")
            self.assertEqual(builder["removal"], "not-invoked")
            self.assertEqual(builder["exit_code"], 0)
            self.assertEqual([row["exit_code"] for row in builder["state_probes"]], [1, 1])
            self.assertTrue(all(row["absence_proved"] for row in builder["state_probes"]))
            self.assertFalse(any(command[1:3] == ["buildx", "rm"] for command in calls))
            self.assertEqual(calls[-1], ["docker", "logout", "ghcr.io"])
            self.assertFalse(config.exists())
        for job in (ProfileRoutingControls.jobs()[name] for name in ("qualify", "qualify-profile")):
            self.assertLess(job.index("native-common-qualify.py bootstrap"), job.index("id: buildx"))
            self.assertIn("QUALIFICATION_BUILDX_SETUP_OUTCOME: ${{ steps.buildx.outcome }}", job)

    def test_builder_removal_outlasts_a_slow_disk_inside_the_cleanup_step(self):
        # Removing the builder's state took up to 46s on green amd64 runs and
        # passed the old 60s bound on a slower runner (run 51868639165).
        slowest_green_removal_seconds = 46
        with tempfile.TemporaryDirectory() as directory:
            root, _, _ = self.initialize_owned(Path(directory).resolve())
            bounds = []

            def execute(command, **kwargs):
                bounds.append((command[1:3], kwargs["timeout"]))
                return subprocess.CompletedProcess(command, 0, "", "")

            with patch.object(qualification.subprocess, "run", side_effect=execute):
                qualification.cleanup(root)
        self.assertEqual([command for command, _ in bounds],
                         [["buildx", "rm"], ["ps", "-aq"], ["image", "ls"], ["logout", "ghcr.io"]])
        self.assertGreaterEqual(bounds[0][1], 3 * slowest_green_removal_seconds)
        workflow = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        steps = [step for step in workflow.split("\n      - ") if "native-common-qualify.py cleanup " in step]
        self.assertEqual(len(steps), 2)
        for step in steps:
            with self.subTest(step=step.splitlines()[0]):
                # Every bound together ends before the step's own timeout,
                # which would kill cleanup ahead of its credential removal.
                minutes = re.findall(r"(?m)^        timeout-minutes: (\d+)$", step)
                self.assertEqual(len(minutes), 1)
                self.assertLess(sum(timeout for _, timeout in bounds), int(minutes[0]) * 60)

    def test_skipped_buildx_setup_probe_errors_keep_removal_and_cleanup_failure(self):
        cases = ("timeout", "daemon-error", "wrong-name", "extra-error", "partial-stdout", "empty-success")
        for fault in cases:
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as directory:
                root, inputs, config = self.initialize_owned(Path(directory).resolve())
                owner = inputs["owner"]
                container = "buildx_buildkit_" + owner + "0"
                calls = []

                def execute(command, **kwargs):
                    calls.append(command)
                    self.assertEqual(kwargs["env"]["DOCKER_CONFIG"], str(config))
                    if command[1:3] == ["container", "inspect"]:
                        self.assertEqual(command, ["docker", "container", "inspect", "--format", "{{json .Name}}", container])
                        self.assertEqual(kwargs["timeout"], 10)
                        if fault == "timeout":
                            raise subprocess.TimeoutExpired(command, 10)
                        stdout, stderr, code = "", "Error: No such container: " + container + "\n", 1
                        if fault == "daemon-error":stderr = "Cannot connect to the Docker daemon\n"
                        if fault == "wrong-name":stderr = "Error: No such container: foreign\n"
                        if fault == "extra-error":stderr += "additional daemon failure\n"
                        if fault == "partial-stdout":stdout = "[partial"
                        if fault == "empty-success":code, stderr = 0, ""
                        return subprocess.CompletedProcess(command, code, stdout, stderr)
                    if command[1:3] == ["volume", "inspect"]:
                        self.assertEqual(command, ["docker", "volume", "inspect", "--format", "{{json .Name}}", container + "_state"])
                        self.assertEqual(kwargs["timeout"], 10)
                        return subprocess.CompletedProcess(command, 1, "", "Error response from daemon: get " + container + "_state: no such volume\n")
                    if command[1:3] == ["buildx", "rm"]:
                        self.assertEqual(command, ["docker", "buildx", "rm", owner])
                        return subprocess.CompletedProcess(command, 7, "", "docker: unknown command: docker buildx\n")
                    self.assertIn(command[1:3], [["ps", "-aq"], ["image", "ls"], ["logout", "ghcr.io"]])
                    return subprocess.CompletedProcess(command, 0, "", "")

                with patch.dict(os.environ, QUALIFICATION_BUILDX_SETUP_OUTCOME="skipped"), \
                     patch.object(qualification.subprocess, "run", side_effect=execute):
                    with self.assertRaisesRegex(RuntimeError, "owned resource cleanup failed"):
                        qualification.cleanup(root)
                builder = json.loads((root / "cleanup.json").read_text())["operations"][0]
                self.assertEqual(builder["exit_code"], 7)
                self.assertEqual(len(builder["state_probes"]), 2)
                self.assertFalse(builder["state_probes"][0]["absence_proved"])
                self.assertIn("unknown command", builder["stderr"])
                self.assertEqual(calls[-1], ["docker", "logout", "ghcr.io"])
                self.assertFalse(config.exists())

    def test_skipped_buildx_setup_present_state_keeps_exact_builder_removal(self):
        for present in ("container", "volume", "both"):
            for removal_exit in (0, 7):
                with self.subTest(present=present, removal_exit=removal_exit), tempfile.TemporaryDirectory() as directory:
                    root, inputs, config = self.initialize_owned(Path(directory).resolve())
                    owner = inputs["owner"]
                    container = "buildx_buildkit_" + owner + "0"
                    calls = []

                    def execute(command, **kwargs):
                        calls.append(command)
                        self.assertEqual(kwargs["env"]["DOCKER_CONFIG"], str(config))
                        if command[1] in ("container", "volume") and command[2] == "inspect":
                            kind, name = command[1], command[-1]
                            self.assertEqual(command, ["docker", kind, "inspect", "--format", "{{json .Name}}", container if kind == "container" else container + "_state"])
                            self.assertEqual(kwargs["timeout"], 10)
                            if present in (kind, "both"):
                                return subprocess.CompletedProcess(command, 0, json.dumps("/" + name if kind == "container" else name) + "\n", "")
                            error = "Error: No such container: " + name if kind == "container" else "Error response from daemon: get " + name + ": no such volume"
                            return subprocess.CompletedProcess(command, 1, "", error + "\n")
                        if command[1:3] == ["buildx", "rm"]:
                            self.assertEqual(command, ["docker", "buildx", "rm", owner])
                            return subprocess.CompletedProcess(command, removal_exit, "retained exact builder removal", "" if removal_exit == 0 else "CONTROL removal failure")
                        self.assertIn(command[1:3], [["ps", "-aq"], ["image", "ls"], ["logout", "ghcr.io"]])
                        return subprocess.CompletedProcess(command, 0, "", "")

                    with patch.dict(os.environ, QUALIFICATION_BUILDX_SETUP_OUTCOME="skipped"), \
                         patch.object(qualification.subprocess, "run", side_effect=execute):
                        if removal_exit:
                            with self.assertRaises(RuntimeError):qualification.cleanup(root)
                        else:
                            qualification.cleanup(root)
                    builder = json.loads((root / "cleanup.json").read_text())["operations"][0]
                    self.assertEqual(builder["exit_code"], removal_exit)
                    self.assertFalse(all(row["absence_proved"] for row in builder["state_probes"]))
                    self.assertIn(["docker", "buildx", "rm", owner], calls)
                    self.assertFalse(any(command[1:3] in (["container", "rm"], ["volume", "rm"]) for command in calls))
                    self.assertEqual(calls[-1], ["docker", "logout", "ghcr.io"])
                    self.assertFalse(config.exists())

    def test_cleanup_refuses_foreign_symlinked_or_changed_credential_ownership(self):
        for invalid in ("path", "directory-symlink", "marker-symlink", "marker-owner", "permissions"):
            with self.subTest(invalid=invalid), tempfile.TemporaryDirectory() as directory:
                temporary = Path(directory).resolve()
                root, inputs, config = self.initialize_owned(temporary)
                foreign = temporary / "foreign"
                foreign.mkdir()
                sentinel = foreign / "sentinel"
                sentinel.write_text("foreign sentinel")
                if invalid == "path":
                    inputs["docker_config"] = str(foreign)
                    qualification.dump(root / "inputs.json", inputs)
                elif invalid == "directory-symlink":
                    (config / ".qualification-owner.json").unlink()
                    config.rmdir()
                    config.symlink_to(foreign, target_is_directory=True)
                elif invalid == "marker-symlink":
                    (config / ".qualification-owner.json").unlink()
                    (config / ".qualification-owner.json").symlink_to(sentinel)
                elif invalid == "marker-owner":
                    qualification.dump(config / ".qualification-owner.json", {"owner": "foreign", "evidence_root": str(root)})
                else:
                    config.chmod(0o755)
                with patch.object(qualification.subprocess, "run") as command, self.assertRaises(ValueError):
                    qualification.cleanup(root)
                command.assert_not_called()
                self.assertEqual(sentinel.read_text(), "foreign sentinel")

    def test_output_is_after_full_signing_and_never_always_on_failure(self):
        workflow = publisher.WORKFLOW_TEXT
        block = workflow.split("      - id: published\n", 1)[1].split("      - name: remove GHCR credentials", 1)[0]
        self.assertNotIn("if:", block)
        self.assertLess(workflow.index("name: sign and attest the immutable candidate"), workflow.index("      - id: published"))
        shell = publisher.run_block("id: published")
        for mode in ("happy", "last_attest_fail"):
            with self.subTest(mode=mode):
                controls = publisher.PublisherShellControls()
                self.addCleanup(controls.doCleanups)
                process, root, _ = controls.run_case(mode)
                output = root / "published-output"
                # GitHub's normal successful-step gate, not an always hook.
                if process.returncode == 0:
                    env = dict(os.environ, DIGEST=IMAGE, PRODUCER="c" * 40, GITHUB_SHA="c" * 40,
                               NATIVE_IMAGE=publisher.REPOSITORY, GITHUB_OUTPUT=str(output))
                    subprocess.run(["bash", "-euo", "pipefail", "-c", shell], env=env, check=True)
                self.assertEqual(output.exists(), mode == "happy")
                if output.exists():
                    self.assertIn("ref=" + publisher.REPOSITORY + "@" + IMAGE, output.read_text())
        common = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        for fragment in ("needs: [plan, publish]", "needs.publish.outputs.ref != ''", "arch: [amd64]", "max-parallel: 1", "use: false", "cleanup: false", "BEX_NATIVE_TEST_PREPARE_WHEELS:", "BEX_NATIVE_TEST_SYFT:", "if: always() && steps.owned.outputs.root != ''"):
            self.assertIn(fragment, common)

    def test_real_report_shape_binds_distinct_config_and_manifest(self):
        self.assertNotEqual(IMAGE, MANIFEST)
        with patch.object(qualification.subprocess, "run") as command:
            bound = qualification.bind_spdx(document(), inventory(), IMAGE, "linux/arm64")
            self.assertEqual(bound["image_config_id"], IMAGE)
            self.assertEqual(bound["syft_manifest_digest"], MANIFEST)
            self.assertEqual(bound["python"], "3.14.8")
            self.assertEqual(command.call_args.args[0], ["dpkg", "--compare-versions", "1.0.9-2+deb12u1", "ge", "1.0.9-2+deb12u1"])

    def test_binding_rejects_wrong_config_platform_root_runtime_or_missing_component(self):
        for wrong in ("config", "platform", "root", "package-arch", "runtime", "missing"):
            data, source = document(), inventory()
            if wrong == "config":
                source["source"]["metadata"]["imageID"] = "sha256:" + "f" * 64
            elif wrong == "platform":
                source["source"]["metadata"]["architecture"] = "amd64"
            elif wrong == "root":
                # This was the old bug: a config digest is not the SPDX root.
                data["packages"][0]["checksums"][0]["checksumValue"] = IMAGE[7:]
            elif wrong == "package-arch":
                data["packages"][2]["externalRefs"][0]["referenceLocator"] = "pkg:deb/debian/libbrotli1@1?arch=amd64"
            elif wrong == "runtime":
                data["packages"][1]["versionInfo"] = "3.14.10"
            else:
                data["packages"].pop()
            with self.subTest(wrong=wrong), self.assertRaises(ValueError):
                qualification.bind_spdx(data, source, IMAGE, "linux/arm64")
        with patch.object(qualification.subprocess, "run", side_effect=subprocess.CalledProcessError(1, "dpkg")), self.assertRaises(subprocess.CalledProcessError):
            qualification.bind_spdx(document(), inventory(), IMAGE, "linux/arm64")

    def test_full_capture_keeps_failure_report_and_gzip_without_success_binding(self):
        for valid in (True, False):
            with self.subTest(valid=valid), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                data, source = document(), inventory()
                if not valid:
                    data["packages"][1]["versionInfo"] = "3.14.10"
                proof = root / "qa-output"
                proof.mkdir()
                for phase in ("build", "runtime"):
                    qualification.dump(proof / ("common-default-" + phase + ".json"), {"python": "3.14.8", "python_env": "3.14.8", "pass": True})

                def execute(command, **kwargs):
                    if command[0] == "controlled-syft":
                        self.assertEqual(command, ["controlled-syft", "scan", "docker:" + IMAGE, "--platform", "linux/arm64",
                                                   "-o", "syft-json=" + str(root / "generated.syft.json"),
                                                   "-o", "spdx-json=" + str(root / "generated.spdx.json")])
                        self.assertEqual(kwargs["env"]["SYFT_CHECK_FOR_APP_UPDATE"], "false")
                        qualification.dump(root / "generated.spdx.json", data)
                        qualification.dump(root / "generated.syft.json", source)
                    else:
                        self.assertEqual(command[0], "dpkg")
                    return subprocess.CompletedProcess(command, 0)

                args = argparse.Namespace(syft="controlled-syft", image=IMAGE, platform="linux/arm64", evidence=str(root))
                with patch.object(qualification.subprocess, "run", side_effect=execute):
                    if valid:
                        qualification.sbom(args)
                    else:
                        with self.assertRaises(ValueError):
                            qualification.sbom(args)
                self.assertEqual(json.loads(gzip.decompress((root / "generated.spdx.json.gz").read_bytes())), data)
                self.assertEqual((root / "generated-spdx-binding.json").exists(), valid)
                self.assertTrue((root / "generated.spdx.json").exists())
                self.assertTrue((root / "generated.syft.json").exists())
                self.assertEqual(json.loads(gzip.decompress((root / "generated.syft.json.gz").read_bytes())), source)
                custody = json.loads((root / "generated-sbom-custody.json").read_text())
                self.assertTrue(all(custody[kind]["roundtrip"] for kind in ("syft", "spdx")))

    def test_cleanup_stops_only_owned_builder_then_cleans_labels_despite_failure(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            qualification.dump(root / "inputs.json", {"owner": OWNER})
            calls = []

            def execute(command, **kwargs):
                calls.append(command)
                if command[:3] == ["docker", "ps", "-aq"]:
                    self.assertEqual(command[-1], "label=" + qualification.LABEL + "=" + OWNER)
                    return subprocess.CompletedProcess(command, 0, "a" * 64 + "\n", "")
                if command[:4] == ["docker", "image", "ls", "-q"]:
                    return subprocess.CompletedProcess(command, 17, "", "controlled listing failure")
                self.assertIn(command, [["docker", "rm", "-f", "a" * 64], ["docker", "buildx", "rm", OWNER]])
                return subprocess.CompletedProcess(command, 0, "", "")

            with patch.object(qualification.subprocess, "run", side_effect=execute), self.assertRaises(RuntimeError):
                qualification.cleanup(root)
            self.assertIn(["docker", "buildx", "rm", OWNER], calls)
            self.assertEqual(calls[0], ["docker", "buildx", "rm", OWNER])
            self.assertFalse(any("prune" in c or "use" in c for c in calls))
            qualification.dump(root / "inputs.json", {"owner": "default"})
            with patch.object(qualification.subprocess, "run") as command, self.assertRaises(ValueError):
                qualification.cleanup(root)
            command.assert_not_called()

    def test_cleanup_timeout_is_recorded_and_does_not_skip_later_owned_cleanup(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            qualification.dump(root / "inputs.json", {"owner": OWNER})

            def execute(command, **kwargs):
                if command[:3] == ["docker", "buildx", "rm"]:
                    raise subprocess.TimeoutExpired(command, 120)
                return subprocess.CompletedProcess(command, 0, "", "")

            with patch.object(qualification.subprocess, "run", side_effect=execute) as command, self.assertRaises(RuntimeError):
                qualification.cleanup(root)
            self.assertEqual(command.call_count, 3)
            receipt = json.loads((root / "cleanup.json").read_text())
            self.assertEqual(receipt["operations"][0]["exit_code"], 124)

    def test_init_refuses_mutable_or_foreign_source_before_resource_creation(self):
        env = dict(COMMON_IMAGE="ghcr.io/bex-co/bex-cnb-run:latest", PRODUCER_SHA="a" * 40,
                   VERIFICATION_SHA="a" * 40, GITHUB_SHA="a" * 40, TARGET_PLATFORM="linux/amd64")
        with patch.dict(os.environ, env), self.assertRaises(ValueError):
            qualification.initialize()
        env["COMMON_IMAGE"] = COMMON_REF
        env["PRODUCER_SHA"] = "b" * 40
        with patch.dict(os.environ, env), self.assertRaises(ValueError):
            qualification.initialize()
        env.update(PRODUCER_SHA="a" * 40, TARGET_PLATFORM="linux/arm64")
        with patch.dict(os.environ, env), patch.object(qualification.tempfile, "mkdtemp", side_effect=AssertionError("no resources")):
            with self.assertRaisesRegex(ValueError, "fully gated immutable common image"):
                qualification.initialize()

    def test_memory_observation_uses_visible_remaining_limit(self):
        host = "MemTotal: 16384 kB\nMemAvailable: 8192 kB\n"
        measured = qualification.memory_capacity(host, "2097152", "1572864")
        self.assertEqual(measured["host_mem_available_bytes"], 8388608)
        self.assertEqual(measured["observed_headroom_hint_bytes"], 524288)
        self.assertEqual(qualification.memory_capacity(host, "max", "100")["observed_headroom_hint_bytes"], 8388608)
        self.assertEqual(qualification.memory_capacity(host, "100", "101")["observed_headroom_hint_bytes"], 0)
        self.assertIsNone(qualification.memory_capacity("", "", "")["observed_headroom_hint_bytes"])
        with self.assertRaises(ValueError):
            qualification.memory_capacity(host, "-1", "0")

    def test_capacity_snapshot_is_read_only_and_not_a_reservation(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "inputs.json").write_text(json.dumps({"owner": OWNER}))
            with patch.object(subprocess, "run", side_effect=AssertionError("capacity must not create or inspect Docker resources")):
                qualification.capacity(root, "before-builder")
            report = json.loads((root / "capacity-before-builder.json").read_text())
            self.assertEqual(report["owner"], OWNER)
            self.assertEqual({row["name"] for row in report["filesystems"]}, {"evidence", "workspace", "temporary"})
            self.assertTrue(all(0 <= row["free_bytes"] <= row["total_bytes"] for row in report["filesystems"]))
            self.assertIn("not additive", report["scope"])
            self.assertIn("not observed", report["daemon_filesystem_and_builder_cache"])
            (root / "inputs.json").write_text(json.dumps({"owner": "foreign"}))
            with self.assertRaises(ValueError):
                qualification.capacity(root, "after-tests")
            self.assertFalse((root / "capacity-after-tests.json").exists())


class BuildKitBootstrapControls(unittest.TestCase):
    """Only fake pull processes and retained policy inputs; no Docker/network."""
    def fixture(self, directory):
        temporary = Path(directory).resolve()
        root, inputs, config = QualificationControls().initialize_owned(temporary)
        source = temporary / "source"
        policy = source / "lego/operator/internal/build/toolchain-freshness.json"
        policy.parent.mkdir(parents=True)
        policy.write_bytes((publisher.ROOT / "lego/operator/internal/build/toolchain-freshness.json").read_bytes())
        output = temporary / "bootstrap-output"
        return root, inputs, config, policy, source / ".github/scripts/native-common-qualify.py", output

    @staticmethod
    def result(code, bound=None, absent=True):
        return ({"exit_code": code, "bound": bound, "direct_child_reaped": True,
                 "process_group_absent": absent}, b"CONTROL stdout\xff\n", b"CONTROL stderr\n")

    def test_pinned_success_records_full_policy_and_emits_only_after_pull(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            pin = next(row["committed"] for row in json.loads(policy.read_text())["images"] if row["id"] == "helper-buildkit")
            def controlled(command, environment, cancellation, output_limit=None, deadline=None):
                self.assertFalse(output.exists())
                self.assertEqual(command[:2] + command[3:], ["timeout", "--kill-after=10s", "docker", "pull", pin])
                self.assertTrue(180 < int(command[2][:-1]) <= 554)
                self.assertIsNotNone(deadline)
                self.assertEqual(output_limit, qualification.BOOTSTRAP_OUTPUT_LIMIT)
                self.assertEqual(environment["DOCKER_CONFIG"], str(config))
                self.assertEqual(json.loads((config / ".qualification-owner.json").read_text())["owner"], inputs["owner"])
                return self.result(0)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled) as pull, patch.object(qualification.time, "sleep") as sleep:
                qualification.bootstrap(root)
            self.assertEqual(pull.call_count, 1)
            sleep.assert_not_called()
            self.assertEqual(output.read_text(), "image=" + pin + "\n")
            receipt = json.loads((root / "bootstrap.json").read_text())
            self.assertEqual(receipt["policy_sha256"], qualification.sha(policy))
            self.assertEqual(receipt["owner"], inputs["owner"])
            self.assertTrue(receipt["image_output_emitted"])
            self.assertEqual((root / receipt["attempts"][0]["stdout"]["path"]).read_bytes(), b"CONTROL stdout\xff\n")
            qualification.manifest(root)
            self.assertIn("bootstrap-1.stdout.log", (root / "MANIFEST.json").read_text())

    def test_shared_budget_allows_one_uninterrupted_pull_beyond180(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            now = [1000.0]
            def controlled(command, environment, cancellation, output_limit=None, deadline=None):
                self.assertEqual(command[2], "554s")
                self.assertEqual(deadline, 1564.0)
                now[0] += 400  # A successful continuous pull that the old180s wrapper would kill.
                return self.result(0)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification.time, "monotonic", side_effect=lambda: now[0]), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled) as pull:
                qualification.bootstrap(root)
            self.assertEqual(pull.call_count, 1)
            receipt = json.loads((root / "bootstrap.json").read_bytes())
            self.assertEqual(receipt["whole_timeout_seconds"], 570)
            self.assertEqual(receipt["cleanup_reserve_seconds"], 16)
            self.assertEqual(receipt["elapsed_seconds"], 400)
            self.assertTrue(receipt["image_output_emitted"])

    def test_shared_budget_no_retry_when_only_cleanup_reserve_remains(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            now = [1000.0]
            def controlled(*args, **kwargs):
                now[0] = 1554.0
                return self.result(124)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification.time, "monotonic", side_effect=lambda: now[0]), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled) as pull, patch.object(qualification.time, "sleep") as sleep:
                with self.assertRaisesRegex(RuntimeError, "budget"):
                    qualification.bootstrap(root)
            self.assertEqual(pull.call_count, 1)
            sleep.assert_not_called()
            self.assertFalse(output.exists())
            receipt = json.loads((root / "bootstrap.json").read_bytes())
            self.assertIn("insufficient-budget", receipt["whole_budget_stop"])
            self.assertEqual((root / "bootstrap-1.stdout.log").read_bytes(), b"CONTROL stdout\xff\n")

    def test_shared_budget_early_error_retry_uses_only_remaining_time(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            now, commands = [1000.0], []
            def controlled(command, environment, cancellation, output_limit=None, deadline=None):
                commands.append((command[2], deadline))
                now[0] += 20 if len(commands) == 1 else 25
                return self.result(1 if len(commands) == 1 else 0)
            def sleep(seconds):now[0] += seconds
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification.time, "monotonic", side_effect=lambda: now[0]), \
                 patch.object(qualification.time, "sleep", side_effect=sleep), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled):
                qualification.bootstrap(root)
            self.assertEqual(commands, [("554s", 1564.0), ("519s", 1564.0)])
            self.assertEqual(json.loads((root / "bootstrap.json").read_bytes())["elapsed_seconds"], 60)
            self.assertTrue(output.exists())

    def test_shared_budget_late_success_refuses_image_and_preserves_raw(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            now = [1000.0]
            def controlled(*args, **kwargs):
                now[0] = 1571.0
                return self.result(0)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification.time, "monotonic", side_effect=lambda: now[0]), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled) as pull:
                with self.assertRaisesRegex(RuntimeError, "budget"):
                    qualification.bootstrap(root)
            self.assertEqual(pull.call_count, 1)
            self.assertFalse(output.exists())
            receipt = json.loads((root / "bootstrap.json").read_bytes())
            self.assertEqual(receipt["whole_budget_stop"], "whole-bootstrap-deadline")
            self.assertEqual((root / "bootstrap-1.stderr.log").read_bytes(), b"CONTROL stderr\n")

    def test_timeout_retries_are_preserved_before_success(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            results = iter([self.result(124), self.result(137), self.result(0)])
            def controlled(*args, **kwargs):
                self.assertFalse(output.exists())
                return next(results)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled), patch.object(qualification.time, "sleep") as sleep:
                qualification.bootstrap(root)
            rows = json.loads((root / "bootstrap.json").read_text())["attempts"]
            self.assertEqual([row["exit_code"] for row in rows], [124, 137, 0])
            self.assertEqual([row["timeout_exit"] for row in rows], [True, True, False])
            self.assertEqual([call.args for call in sleep.call_args_list], [(1,)] * 30)
            for row in rows:
                for label in ("stdout", "stderr"):
                    self.assertEqual(row[label]["sha256"], qualification.sha(root / row[label]["path"]))

    def test_all_failed_attempts_refuse_output_and_remain_manifested(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification, "pull_buildkit", side_effect=[self.result(1), self.result(124), self.result(137)]), \
                 patch.object(qualification.time, "sleep") as sleep:
                with self.assertRaisesRegex(RuntimeError, "all three"):
                    qualification.bootstrap(root)
            self.assertFalse(output.exists())
            receipt = json.loads((root / "bootstrap.json").read_text())
            self.assertEqual([row["exit_code"] for row in receipt["attempts"]], [1, 124, 137])
            self.assertFalse(receipt["image_output_emitted"])
            qualification.manifest(root)
            self.assertIn("bootstrap-3.stderr.log", (root / "MANIFEST.json").read_text())

    def test_outer_bound_or_unreaped_group_cannot_emit_success(self):
        for result in (self.result(0, "python-timeout"), self.result(0, "remaining-process-group"), self.result(0, absent=False), self.result(False)):
            with self.subTest(result=result[0]), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, helper, output = self.fixture(directory)
                with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                     patch.object(qualification, "pull_buildkit", return_value=result), patch.object(qualification.time, "sleep"):
                    with self.assertRaises(RuntimeError):
                        qualification.bootstrap(root)
                self.assertFalse(output.exists())

    def test_mutable_foreign_missing_or_ambiguous_pin_refuses_before_command(self):
        for mutation in ("mutable", "foreign", "missing", "duplicate"):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, helper, output = self.fixture(directory)
                value = json.loads(policy.read_text())
                row = next(row for row in value["images"] if row["id"] == "helper-buildkit")
                if mutation == "mutable":
                    row["committed"] = "moby/buildkit:buildx-stable-1"
                elif mutation == "foreign":
                    row["committed"] = "other/buildkit:v0.30.0@sha256:" + "a" * 64
                elif mutation == "missing":
                    value["images"].remove(row)
                else:
                    value["images"].append(dict(row))
                policy.write_text(json.dumps(value))
                with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                     patch.object(qualification, "pull_buildkit") as pull:
                    with self.assertRaises(ValueError):
                        qualification.bootstrap(root)
                pull.assert_not_called()
                self.assertFalse(output.exists())

    def test_invalid_owner_missing_scope_or_changed_marker_refuses_before_command(self):
        for mutation in ("owner", "missing", "foreign", "marker", "symlink"):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, helper, output = self.fixture(directory)
                if mutation == "owner":
                    inputs["owner"] = "foreign"
                elif mutation == "missing":
                    (config / ".qualification-owner.json").unlink()
                    config.rmdir()
                elif mutation == "foreign":
                    inputs["docker_config"] = str(config.parent / "foreign")
                elif mutation == "marker":
                    (config / ".qualification-owner.json").write_text('{}')
                else:
                    actual = config.with_name(config.name + "-moved")
                    config.rename(actual)
                    config.symlink_to(actual, target_is_directory=True)
                (root / "inputs.json").write_text(json.dumps(inputs))
                with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                     patch.object(qualification, "pull_buildkit") as pull:
                    with self.assertRaises(ValueError):
                        qualification.bootstrap(root)
                pull.assert_not_called()
                self.assertFalse(output.exists())

    def test_python_outer_timeout_kills_even_exited_leader_group(self):
        class ControlledProcess:
            pid = 404040
            returncode = 0  # Leader has exited; inherited output pipe remains held.
            def __init__(self):
                self.calls = []
            def communicate(self, timeout):
                self.calls.append(timeout)
                if len(self.calls) == 1:
                    raise subprocess.TimeoutExpired("CONTROL", timeout, output=b"partial stdout", stderr=b"partial stderr")
                return b"partial stdout", b"partial stderr"
            def wait(self, timeout):
                return self.returncode
        process = ControlledProcess()
        seen = []
        def group(pid, sig):
            self.assertEqual(pid, process.pid)
            seen.append(sig)
            if len(seen) >= 3:
                raise ProcessLookupError
        with patch.object(qualification.subprocess, "Popen", return_value=process) as popen, patch.object(qualification.os, "killpg", side_effect=group), \
             patch.object(qualification.time, "monotonic", side_effect=[0, 0, 196, 197]):
            actual, stdout, stderr = qualification.pull_buildkit(["CONTROL"], {"CONTROL": "fake"})
        self.assertTrue(popen.call_args.kwargs["start_new_session"])
        self.assertEqual(process.calls, [1, 5])
        self.assertEqual(seen, [0, qualification.signal.SIGKILL, 0])
        self.assertEqual(actual["bound"], "python-timeout")
        self.assertTrue(actual["process_group_absent"])
        self.assertEqual((stdout, stderr), (b"partial stdout", b"partial stderr"))

    def test_nominal_success_requires_absent_group_and_canonical_exit(self):
        class ControlledProcess:
            pid = 404041
            returncode = 0
            def communicate(self, timeout):
                return b"complete stdout", b"complete stderr"
            def wait(self, timeout):
                return 0
        with patch.object(qualification.subprocess, "Popen", return_value=ControlledProcess()), \
             patch.object(qualification.os, "killpg", side_effect=ProcessLookupError):
            actual, stdout, stderr = qualification.pull_buildkit(["CONTROL"], {})
        self.assertEqual(actual, {"exit_code": 0, "bound": None, "cancel_signal": None, "direct_child_reaped": True, "process_group_absent": True})
        self.assertEqual((stdout, stderr), (b"complete stdout", b"complete stderr"))

    def test_real_exited_leader_pipeholder_is_stopped_without_docker(self):
        # Only an owned Python fixture runs; its descendant holds inherited pipes.
        actual_popen = subprocess.Popen
        processes = []
        timed_out = [False]
        actual_clock = qualification.time.monotonic
        def shortened(*args, **kwargs):
            process = actual_popen(*args, **kwargs)
            communicate = process.communicate
            def bounded(timeout):
                try:
                    return communicate(timeout=min(timeout, 0.2))
                except subprocess.TimeoutExpired:
                    timed_out[0] = True
                    raise
            process.communicate = bounded
            processes.append(process)
            return process
        script = ("import json,os,pathlib,subprocess,sys; "
                  "child=subprocess.Popen([sys.executable,'-c','import time;time.sleep(30)']); "
                  "pathlib.Path(sys.argv[1]).write_text(json.dumps({'child':child.pid,'group':os.getpgrp()}))")
        with tempfile.TemporaryDirectory() as directory:
            journal = Path(directory) / "owned-process.json"
            try:
                with patch.object(qualification.subprocess, "Popen", side_effect=shortened), \
                     patch.object(qualification.time, "monotonic", side_effect=lambda: actual_clock() + (196 if timed_out[0] else 0)):
                    actual, stdout, stderr = qualification.pull_buildkit([sys.executable, "-c", script, str(journal)], dict(os.environ))
                recorded = json.loads(journal.read_text())
                self.assertEqual(recorded["group"], processes[0].pid)
                self.assertEqual(actual["bound"], "python-timeout")
                self.assertTrue(actual["direct_child_reaped"])
                self.assertTrue(actual["process_group_absent"])
                with self.assertRaises(ProcessLookupError):
                    os.killpg(recorded["group"], 0)
            finally:
                for process in processes:
                    try:
                        os.killpg(process.pid, qualification.signal.SIGKILL)
                    except ProcessLookupError:
                        pass
                    process.wait(timeout=2)

    def test_permission_unknown_group_is_bounded_failure(self):
        class ControlledProcess:
            pid = 404042
            returncode = 0
            def communicate(self, timeout):
                return b"complete stdout", b"complete stderr"
            def wait(self, timeout):
                return 0
        with patch.object(qualification.subprocess, "Popen", return_value=ControlledProcess()), \
             patch.object(qualification.os, "killpg", side_effect=PermissionError), \
             patch.object(qualification.time, "monotonic", side_effect=[0, 0, 0, 6]):
            actual, stdout, stderr = qualification.pull_buildkit(["CONTROL"], {})
        self.assertEqual(actual["bound"], "process-group-permission")
        self.assertFalse(actual["process_group_absent"])

    def test_real_sigint_and_sigterm_cancel_once_record_and_restore_handlers(self):
        import signal
        import time
        runner_source = r"""import importlib.util,json,os,pathlib,signal,subprocess,sys,time
helper,logical,root,journal,result,phase=sys.argv[1:]
spec=importlib.util.spec_from_file_location('controlled_bootstrap',helper)
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
m.__file__=logical
before={s:signal.getsignal(s) for s in (signal.SIGINT,signal.SIGTERM)}
real_popen=subprocess.Popen
program='import time;print("CONTROL owned pull",flush=True);time.sleep(30)'
def controlled(command,**kwargs):
 assert command[:2]+command[3:5]==['timeout','--kill-after=10s','docker','pull']
 assert 0<int(command[2][:-1])<=554
 process=real_popen([sys.executable,'-c',program],**kwargs)
 ready=pathlib.Path(journal+'.pending')
 ready.write_text(json.dumps({'pid':process.pid,'group':process.pid}))
 ready.replace(journal)
 if phase=='registration':time.sleep(.3)
 return process
m.subprocess.Popen=controlled
caught=None
try:m.bootstrap(pathlib.Path(root))
except RuntimeError as error:caught=type(error).__name__
pathlib.Path(result).write_text(json.dumps({'caught':caught,'handlers_restored':all(signal.getsignal(s)==h for s,h in before.items())}))
"""
        for phase, signum in (("registration", signal.SIGTERM), ("communicate", signal.SIGINT)):
            with self.subTest(phase=phase), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, logical, output = self.fixture(directory)
                journal, result = Path(directory) / "owned-pull.json", Path(directory) / "runner-result.json"
                environment = dict(os.environ, GITHUB_OUTPUT=str(output), PYTHONDONTWRITEBYTECODE="1")
                runner = subprocess.Popen([sys.executable, "-c", runner_source, qualification.__file__, str(logical), str(root),
                                           str(journal), str(result), phase], env=environment, stdout=subprocess.PIPE,
                                          stderr=subprocess.PIPE, start_new_session=True)
                child_group = None
                try:
                    deadline = time.monotonic() + 3
                    while not journal.exists() and runner.poll() is None and time.monotonic() < deadline:
                        time.sleep(.01)
                    self.assertTrue(journal.exists(), "owned fake pull did not register")
                    child_group = json.loads(journal.read_text())["group"]
                    os.kill(runner.pid, signum)
                    stdout, stderr = runner.communicate(timeout=8)
                    self.assertEqual(runner.returncode, 0, stderr)
                    report = json.loads(result.read_text())
                    self.assertEqual(report, {"caught": "RuntimeError", "handlers_restored": True})
                    receipt = json.loads((root / "bootstrap.json").read_text())
                    self.assertEqual(receipt["cancel_signal"], signum)
                    self.assertEqual(len(receipt["attempts"]), 1)
                    self.assertEqual(receipt["attempts"][0]["cancel_signal"], signum)
                    self.assertTrue(receipt["attempts"][0]["direct_child_reaped"])
                    self.assertTrue(receipt["attempts"][0]["process_group_absent"])
                    self.assertFalse(receipt["image_output_emitted"])
                    self.assertFalse(output.exists())
                    with self.assertRaises(ProcessLookupError):os.killpg(child_group, 0)
                finally:
                    for group in (child_group, runner.pid):
                        if group is not None:
                            try:os.killpg(group, signal.SIGKILL)
                            except ProcessLookupError:pass
                    runner.communicate(timeout=2)

    def test_partial_signal_installation_restores_each_saved_handler_before_spawn(self):
        for target in ("pull", "bootstrap"):
            with self.subTest(target=target), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, helper, output = self.fixture(directory)
                originals = {qualification.signal.SIGINT: object(), qualification.signal.SIGTERM: object()}
                current = dict(originals)
                failed = [False]
                def install(signum, handler):
                    current[signum] = handler
                    if signum == qualification.signal.SIGTERM and handler is not originals[signum] and not failed[0]:
                        failed[0] = True
                        raise RuntimeError("CONTROL partial signal installation")
                with patch.object(qualification.signal, "getsignal", side_effect=lambda s: current[s]), \
                     patch.object(qualification.signal, "signal", side_effect=install), \
                     patch.object(qualification.subprocess, "Popen") as popen, \
                     patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)):
                    with self.assertRaisesRegex(RuntimeError, "partial"):
                        if target == "pull":qualification.pull_buildkit(["CONTROL"], {})
                        else:qualification.bootstrap(root)
                self.assertEqual(current, originals)
                popen.assert_not_called()
                self.assertFalse(output.exists())

    def test_signal_before_pid_registration_prevents_spawn_and_restores_handlers(self):
        originals = {s: qualification.signal.getsignal(s) for s in (qualification.signal.SIGINT, qualification.signal.SIGTERM)}
        actual_signal = qualification.signal.signal
        triggered = [False]
        def install(signum, handler):
            result = actual_signal(signum, handler)
            if signum == qualification.signal.SIGINT and callable(handler) and handler is not originals[signum] and not triggered[0]:
                triggered[0] = True
                handler(signum, None)
            return result
        with patch.object(qualification.signal, "signal", side_effect=install), patch.object(qualification.subprocess, "Popen") as popen:
            result, stdout, stderr = qualification.pull_buildkit(["CONTROL"], {})
        self.assertEqual(result["cancel_signal"], qualification.signal.SIGINT)
        self.assertEqual(result["bound"], "cancelled")
        self.assertTrue(result["process_group_absent"])
        popen.assert_not_called()
        self.assertEqual({s: qualification.signal.getsignal(s) for s in originals}, originals)

    def test_late_cancel_during_pull_cleanup_or_handler_restoration_blocks_output(self):
        for phase in ("cleanup", "restoration"):
            with self.subTest(phase=phase), tempfile.TemporaryDirectory() as directory:
                root, inputs, config, policy, helper, output = self.fixture(directory)
                originals = {s: qualification.signal.getsignal(s) for s in (qualification.signal.SIGINT, qualification.signal.SIGTERM)}
                actual_signal = qualification.signal.signal
                triggered = [False]
                def install(signum, handler):
                    active = qualification.signal.getsignal(signum)
                    if (phase == "restoration" and handler is originals[signum] and active is not handler
                            and not triggered[0]):
                        triggered[0] = True
                        active(signum, None)
                    return actual_signal(signum, handler)
                def controlled(command, environment, cancellation, output_limit=None, deadline=None):
                    if phase == "cleanup":cancellation["signal"] = qualification.signal.SIGTERM
                    return self.result(0)
                with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                     patch.object(qualification, "pull_buildkit", side_effect=controlled) as pull, \
                     patch.object(qualification.signal, "signal", side_effect=install):
                    with self.assertRaisesRegex(RuntimeError, "cancelled"):
                        qualification.bootstrap(root)
                self.assertEqual(pull.call_count, 1)
                self.assertFalse(output.exists())
                self.assertIsNotNone(json.loads((root / "bootstrap.json").read_text())["cancel_signal"])
                self.assertEqual({s: qualification.signal.getsignal(s) for s in originals}, originals)

    def test_retry_delay_cancellation_records_last_attempt_without_retry(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = self.fixture(directory)
            def cancel_delay(seconds):
                self.assertEqual(seconds, 1)
                qualification.signal.getsignal(qualification.signal.SIGINT)(qualification.signal.SIGINT, None)
            with patch.object(qualification, "__file__", str(helper)), patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification, "pull_buildkit", return_value=self.result(1)) as pull, \
                 patch.object(qualification.time, "sleep", side_effect=cancel_delay):
                with self.assertRaisesRegex(RuntimeError, "cancelled"):
                    qualification.bootstrap(root)
            self.assertEqual(pull.call_count, 1)
            receipt = json.loads((root / "bootstrap.json").read_text())
            self.assertEqual(receipt["cancel_signal"], qualification.signal.SIGINT)
            self.assertEqual(len(receipt["attempts"]), 1)
            self.assertFalse(output.exists())

    def test_corrected_patterns_are_the_exact_closed_reset_and_recursive_set(self):
        patterns = ProfileRoutingControls.sparse_patterns()
        raw = ("\n".join(patterns) + "\n").encode()
        self.assertEqual(qualification.hashlib.sha256(raw).hexdigest(), "aaa198ff89cf5d12d0c4e6aaed028d9476e130af7d70c4d9d09ea566c1e0f5f0")
        self.assertEqual(len(patterns), 32)
        # 9f1c54c8f0: the build package compiles types/imageplatform through internal/registry.
        self.assertIn("/lego/types/imageplatform/**", patterns)
        # w37/m1147: the build package compiles internal/stagesignal through internal/publish.
        self.assertIn("/lego/operator/internal/stagesignal/**", patterns)
        # w32/m576: the build package writes Render's `==>` forms from types/renderlog.
        self.assertIn("/lego/types/renderlog/**", patterns)
        # w27/m1136: the build package signs a Dockerfile build in to ECR and Google hosts.
        self.assertIn("/lego/types/ecr/**", patterns)
        self.assertIn("/lego/types/registrylogin/**", patterns)
        # w4/892: internal/registry reads public Docker Hub images by types/dockerhub's rules.
        self.assertIn("/lego/types/dockerhub/**", patterns)
        # w6/m163: the qualify job installs Syft with scripts/ops/install-syft.py.
        self.assertIn("/scripts/ops/install-syft.py", patterns)
        # The build package compiles internal/cachesave, the S3 cache-save phase.
        self.assertIn("/lego/operator/internal/cachesave/**", patterns)
        # cachesave opens the files it stores through internal/listedfile.
        self.assertIn("/lego/operator/internal/listedfile/**", patterns)
        self.assertEqual(patterns[0], "!/**")
        self.assertEqual(sum(p.endswith('/**') and not p.startswith('!') for p in patterns), 23)
        self.assertIn('/lego/operator/internal/build/**', patterns)
        self.assertFalse(any(p.startswith('/.pm/') for p in patterns))

    def test_both_bootstrap_stanzas_use_only_successful_output_before_owned_builder(self):
        jobs = ProfileRoutingControls.jobs()
        for name in ("qualify", "qualify-profile"):
            body = jobs[name]
            prepull = body.split("      - id: buildkit\n", 1)[1].split("      - id: buildx\n", 1)[0]
            self.assertIn("timeout-minutes: 11", prepull)
            self.assertIn('native-common-qualify.py bootstrap "$QUALIFICATION_ROOT"', prepull)
            self.assertLess(body.index("id: owned"), body.index("id: buildkit"))
            self.assertLess(body.index("id: buildkit"), body.index("uses: docker/setup-buildx-action@"))
            buildx = body.split("      - id: buildx\n", 1)[1].split("      - ", 1)[0]
            self.assertIn("timeout-minutes: 5", buildx)
            self.assertIn("driver-opts: image=${{ steps.buildkit.outputs.image }}", buildx)
            self.assertNotIn("buildx-stable", body)
            self.assertNotIn("continue-on-error", body)

    def test_all_three_checkouts_use_the_same_closed_noncone_set(self):
        jobs = ProfileRoutingControls.jobs()
        blocks = []
        for name in ("plan", "qualify", "qualify-profile"):
            selected = re.findall(r'(?ms)^      - uses: actions/checkout@[^\n]+\n(.*?)(?=^      - |\Z)', jobs[name])
            self.assertEqual(len(selected), 1, name)
            blocks.extend(selected)
        self.assertEqual(len(blocks), 3)
        self.assertEqual(blocks, [blocks[0]] * 3)
        self.assertIn("sparse-checkout-cone-mode: false", blocks[0])
        self.assertIn("persist-credentials: false", blocks[0])
        for literal in ("/.github/**", "/lego/operator/internal/build/**", "/lego/operator/cmd/native-init/**", "/lego/types/v1alpha1/**", "/lego/operator/go.mod", "/lego/types/go.sum", "/scripts/lib/toolchain-freshness.py"):
            self.assertIn("            " + literal + "\n", blocks[0])
        self.assertNotIn("fetch-depth:", blocks[0])
        self.assertNotIn("${{", blocks[0])

    def test_real_git_noncone_rules_select_exactly_the_recorded_qualification_sources(self):
        patterns = ProfileRoutingControls.sparse_patterns()
        required = set(qualification.source_inventory(publisher.ROOT))
        excluded = {".pm/w8/m91/README.md", ".pm/w8/m91/evidence/packet/receipt.json",
                    "lego/backend/foreign.go", "lego/operator/internal/controller/foreign.go", "dashboard/foreign.ts"}
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory) / "repo"
            subprocess.run(["git", "init", "-q", str(root)], check=True, capture_output=True, timeout=10)
            names = sorted(required | excluded)
            # One-byte placeholders carry only the tracked names, never real bodies.
            for name in names:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b"x")
            subprocess.run(["git", "--literal-pathspecs", "-C", str(root), "add", "--force", "--", *names], check=True, capture_output=True, timeout=30)
            subprocess.run(["git", "-C", str(root), "-c", "user.name=Qualification Control", "-c", "user.email=control@example.invalid",
                            "commit", "-q", "-m", "one-byte sparse checkout control"], check=True, capture_output=True, timeout=30)
            subprocess.run(["git", "-C", str(root), "sparse-checkout", "set", "--no-cone", "--stdin"],
                           input=("\n".join(patterns) + "\n").encode(), check=True, capture_output=True, timeout=30)
            actual = {str(path.relative_to(root)) for path in root.rglob("*")
                      if path.is_file() and path.relative_to(root).parts[0] != ".git"}
        self.assertEqual(actual, required)


class BuildKitProgressOutputControls(unittest.TestCase):
    """Owned finite Python byte streams only; never Docker, registry or network."""
    def optional_cap(self, command, cap, cancellation=None):
        # Deliberately run the old implementation too for a behavioral old-RED.
        import inspect
        if "output_limit" in inspect.signature(qualification.pull_buildkit).parameters:
            return qualification.pull_buildkit(command, dict(os.environ), cancellation, output_limit=cap)
        return qualification.pull_buildkit(command, dict(os.environ), cancellation)

    def test_finite_progress_nonutf8_and_natural_failure_keep_full_bytes(self):
        stdout = b"CONTROL layer1\rCONTROL layer2\n\x00\xff"
        stderr = b"CONTROL diagnostic\n\xfe"
        for code in (0, 17):
            with self.subTest(exit=code):
                program = ("import os,sys;os.write(1,bytes.fromhex(" + repr(stdout.hex())
                           + "));os.write(2,bytes.fromhex(" + repr(stderr.hex()) + "));sys.exit(" + str(code) + ")")
                result, out, err = self.optional_cap([sys.executable, "-c", program], 4096)
                self.assertEqual((out, err), (stdout, stderr))
                self.assertEqual(result["exit_code"], code)
                self.assertIsNone(result["bound"])
                self.assertTrue(result["direct_child_reaped"] and result["process_group_absent"])
                self.assertTrue(result.get("output_capture_complete", True))

    def test_real_overcap_aborts_once_without_image_output_and_keeps_prefix(self):
        real_popen = subprocess.Popen
        processes = []
        commands = []
        # Alive until it is stopped, as an over-long pull is: macOS answers EPERM
        # to a signal for a group whose only process has exited.
        program = "import os,time;os.write(1,b'A'*4196);time.sleep(30)"
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = BuildKitBootstrapControls().fixture(directory)
            def controlled(command, **kwargs):
                commands.append(command)
                process = real_popen([sys.executable, "-c", program], **kwargs)
                processes.append(process)
                return process
            try:
                with patch.object(qualification, "__file__", str(helper)), \
                     patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                     patch.object(qualification, "BOOTSTRAP_OUTPUT_LIMIT", 4096, create=True), \
                     patch.object(qualification.subprocess, "Popen", side_effect=controlled), \
                     patch.object(qualification.time, "sleep"):
                    with self.assertRaisesRegex(RuntimeError, "output"):
                        qualification.bootstrap(root)
                self.assertEqual(len(processes), 1)
                self.assertFalse(output.exists())
                receipt = json.loads((root / "bootstrap.json").read_bytes())
                attempt = receipt["attempts"][0]
                self.assertEqual(attempt["bound"], "output-byte-limit")
                self.assertFalse(attempt["output_capture_complete"])
                self.assertEqual(receipt["captured_output_bytes"], 4097)
                self.assertEqual((root / attempt["stdout"]["path"]).read_bytes(), b"A" * 4097)
                self.assertTrue(attempt["direct_child_reaped"] and attempt["process_group_absent"])
                self.assertNotIn("--quiet", commands[0])
                for process in processes:
                    with self.assertRaises(ProcessLookupError):
                        os.killpg(process.pid, 0)
            finally:
                for process in processes:
                    try: os.killpg(process.pid, qualification.signal.SIGKILL)
                    except ProcessLookupError: pass
                    process.wait(timeout=2)

    def test_shared_default_transport_does_not_gain_the_bootstrap_cap(self):
        payload = b"CONTROL unbounded-legacy-default\n" * 512
        program = "import os;os.write(1,bytes.fromhex(" + repr(payload.hex()) + "))"
        with patch.object(qualification, "BOOTSTRAP_OUTPUT_LIMIT", 1, create=True):
            result, out, err = qualification.pull_buildkit([sys.executable, "-c", program], dict(os.environ))
        self.assertEqual(out, payload)
        self.assertEqual(err, b"")
        self.assertIsNone(result["bound"])
        self.assertNotIn("output_limit_bytes", result)
        self.assertTrue(result["direct_child_reaped"] and result["process_group_absent"])

    def test_cancel_and_outer_timeout_preserve_already_captured_progress(self):
        real_read = os.read
        real_clock = qualification.time.monotonic
        for mode in ("cancel", "timeout"):
            with self.subTest(mode=mode):
                cancellation = {"signal": None}
                observed = [False]
                def read(fd, count):
                    body = real_read(fd, count)
                    if b"CONTROL_PROGRESS" in body:
                        observed[0] = True
                        if mode == "cancel":
                            cancellation["signal"] = qualification.signal.SIGTERM
                    return body
                program = "import os,time;os.write(1,b'CONTROL_PROGRESS\\n');time.sleep(30)"
                with patch.object(qualification.os, "read", side_effect=read), \
                     patch.object(qualification.time, "monotonic", side_effect=lambda: real_clock() + (196 if observed[0] and mode == "timeout" else 0)):
                    result, out, err = self.optional_cap([sys.executable, "-c", program], 4096, cancellation)
                self.assertEqual(out, b"CONTROL_PROGRESS\n")
                self.assertEqual(err, b"")
                self.assertEqual(result["bound"], "cancelled" if mode == "cancel" else "python-timeout")
                self.assertTrue(result["direct_child_reaped"] and result["process_group_absent"])
                self.assertFalse(result.get("output_capture_complete", False))

    def test_whole_bootstrap_budget_shrinks_across_failed_attempts(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = BuildKitBootstrapControls().fixture(directory)
            budgets = []
            def controlled(command, environment, cancellation, output_limit=None, deadline=None):
                budgets.append(output_limit)
                body = b"A" * 56 if len(budgets) == 1 else b"B" * 9
                result = {"exit_code": 124, "bound": None if len(budgets) == 1 else "output-byte-limit",
                          "cancel_signal": None, "direct_child_reaped": True, "process_group_absent": True,
                          "output_capture_complete": len(budgets) == 1}
                return result, body, b""
            with patch.object(qualification, "__file__", str(helper)), \
                 patch.dict(os.environ, GITHUB_OUTPUT=str(output)), \
                 patch.object(qualification, "BOOTSTRAP_OUTPUT_LIMIT", 64, create=True), \
                 patch.object(qualification, "pull_buildkit", side_effect=controlled), \
                 patch.object(qualification.time, "sleep"):
                with self.assertRaisesRegex(RuntimeError, "output"):
                    qualification.bootstrap(root)
            self.assertEqual(budgets, [64, 8])
            self.assertFalse(output.exists())
            receipt = json.loads((root / "bootstrap.json").read_bytes())
            self.assertEqual(len(receipt["attempts"]), 2)
            self.assertEqual(receipt["captured_output_bytes"], 65)
            self.assertEqual((root / "bootstrap-1.stdout.log").read_bytes(), b"A" * 56)
            self.assertEqual((root / "bootstrap-2.stdout.log").read_bytes(), b"B" * 9)


class JobLogDiagnosticsControls(unittest.TestCase):
    def test_real_failed_pull_bytes_survive_artifact_unavailability_without_image_output(self):
        real_popen = subprocess.Popen
        processes = []
        stdout = "CONTROL stdout 'quoted' café 雪\n".encode() + b'\x00\xff\n'
        stderr = "CONTROL pull failure 'quoted' café 雪\n".encode() + b'\x00\xfe\n'
        program = ("import os,sys;assert sys.stdin.buffer.read()==b'';"
                   "os.write(1,bytes.fromhex(" + repr(stdout.hex()) + "));"
                   "os.write(2,bytes.fromhex(" + repr(stderr.hex()) + "));sys.exit(17)")
        class FlushedLog(io.StringIO):
            flushes = 0
            def flush(self):
                self.flushes += 1
                super().flush()
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = BuildKitBootstrapControls().fixture(directory)
            log = FlushedLog()
            def controlled(command, **kwargs):
                self.assertEqual(command[:2]+command[3:5], ['timeout', '--kill-after=10s', 'docker', 'pull'])
                self.assertTrue(0 < int(command[2][:-1]) <= 554)
                self.assertEqual(kwargs['env']['DOCKER_CONFIG'], str(config))
                self.assertEqual({p.name for p in config.iterdir()}, {'.qualification-owner.json'})
                self.assertTrue(kwargs['start_new_session'])
                kwargs['stdin'] = subprocess.DEVNULL
                process = real_popen([sys.executable, '-c', program], **kwargs)
                processes.append(process)
                return process
            try:
                with patch.object(qualification, '__file__', str(helper)), \
                     patch.dict(os.environ, GITHUB_OUTPUT=str(output), CONTROL_PRIVATE_ENV='CONTROL_DO_NOT_PRINT_ENV'), \
                     patch.object(qualification.subprocess, 'Popen', side_effect=controlled), \
                     patch.object(qualification.time, 'sleep'), contextlib.redirect_stdout(log):
                    with self.assertRaisesRegex(RuntimeError, 'all three bounded'):
                        qualification.bootstrap(root)
                self.assertEqual(len(processes), 3)
                self.assertFalse(output.exists())
                stored = json.loads((root / 'bootstrap.json').read_text())
                self.assertFalse(stored['image_output_emitted'])
                lines = log.getvalue().splitlines()
                self.assertEqual(len(lines), 3)
                self.assertGreaterEqual(log.flushes, 3)
                messages = []
                for number, line in enumerate(lines, 1):
                    self.assertTrue(line.startswith('BEX_BUILDKIT_PULL_ATTEMPT '))
                    message = json.loads(line.split(' ', 1)[1])
                    self.assertEqual(message['attempt'], stored['attempts'][number - 1])
                    self.assertEqual(message['attempt']['exit_code'], 17)
                    self.assertEqual(message['attempt']['number'], number)
                    self.assertTrue(message['attempt']['process_group_absent'])
                    for label, raw in [('stdout', stdout), ('stderr', stderr)]:
                        self.assertEqual((root / message['attempt'][label]['path']).read_bytes(), raw)
                        self.assertEqual(base64.b64decode(message[label + '_base64'], validate=True), raw)
                        self.assertEqual(message['attempt'][label]['bytes'], len(raw))
                        self.assertEqual(message['attempt'][label]['sha256'], qualification.hashlib.sha256(raw).hexdigest())
                    messages.append(message)
                self.assertNotIn('CONTROL_DO_NOT_PRINT_ENV', log.getvalue())
                # Simulate an unavailable artifact channel after retaining the
                # files: exact diagnostic bytes must still exist in joblog alone.
                for path in root.glob('bootstrap*'):
                    if path.is_file():path.unlink()
                self.assertFalse((root / 'bootstrap.json').exists())
                self.assertEqual([base64.b64decode(m['stderr_base64']) for m in messages], [stderr] * 3)
                for process in processes:
                    with self.assertRaises(ProcessLookupError):os.killpg(process.pid, 0)
            finally:
                for process in processes:
                    try:os.killpg(process.pid, qualification.signal.SIGKILL)
                    except ProcessLookupError:pass
                    process.wait(timeout=2)

    def test_cleanup_joblog_keeps_fixed_owned_errors_without_auth_content_or_path(self):
        with tempfile.TemporaryDirectory() as directory:
            root, inputs, config, policy, helper, output = BuildKitBootstrapControls().fixture(directory)
            credential = config / 'config.json'
            credential.write_text('{"CONTROL_ONLY_PRIVATE_AUTH":"NEVER_PRINT_AUTH_CONTENT"}')
            credential.chmod(0o600)
            calls = []
            def controlled(argv, **kwargs):
                calls.append(argv)
                self.assertEqual(kwargs['env']['DOCKER_CONFIG'], str(config))
                args = argv[1:]
                if args[:2] == ['buildx', 'rm']:
                    self.assertEqual(args, ['buildx', 'rm', inputs['owner']])
                    return subprocess.CompletedProcess(argv, 7, "CONTROL builder 'missing' 雪\n", 'CONTROL fixed cleanup error\n')
                if args[:2] == ['ps', '-aq'] or args[:3] == ['image', 'ls', '-q']:
                    self.assertEqual(args[-2:], ['--filter', 'label=' + qualification.LABEL + '=' + inputs['owner']])
                    return subprocess.CompletedProcess(argv, 0, '', '')
                self.assertEqual(args, ['logout', 'ghcr.io'])
                self.assertIs(kwargs['stdout'], subprocess.DEVNULL)
                self.assertIs(kwargs['stderr'], subprocess.DEVNULL)
                return subprocess.CompletedProcess(argv, 0, None, None)
            log = io.StringIO()
            with patch.object(qualification.subprocess, 'run', side_effect=controlled), contextlib.redirect_stdout(log):
                with self.assertRaisesRegex(RuntimeError, 'owned resource cleanup failed'):
                    qualification.cleanup(root)
            self.assertFalse(config.exists())
            line = log.getvalue().strip()
            self.assertTrue(line.startswith('BEX_NATIVE_CLEANUP_RESULT '))
            message = json.loads(line.split(' ', 1)[1])
            self.assertEqual(message['owner'], inputs['owner'])
            self.assertEqual(message['operations'][0], {'resource': 'builder', 'identity': inputs['owner'],
                'exit_code': 7, 'stdout': "CONTROL builder 'missing' 雪\n", 'stderr': 'CONTROL fixed cleanup error\n'})
            self.assertEqual(message['operations'][-1], {'resource': 'docker-auth', 'exit_code': 0,
                'logout_exit_code': 0, 'removed': True})
            self.assertNotIn(str(config), log.getvalue())
            self.assertNotIn('NEVER_PRINT_AUTH_CONTENT', log.getvalue())
            self.assertEqual(json.loads((root / 'cleanup.json').read_text())['operations'][0], message['operations'][0])


class ProfileRoutingControls(unittest.TestCase):
    @staticmethod
    def jobs():
        workflow = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        names = list(re.finditer(r"(?m)^  ([a-z][a-z0-9-]*):\n", workflow.split("jobs:\n", 1)[1]))
        body = workflow.split("jobs:\n", 1)[1]
        return {match[1]: body[match.end():names[index + 1].start() if index + 1 < len(names) else len(body)]
                for index, match in enumerate(names)}

    @staticmethod
    def sparse_patterns():
        """The first (plan) job's sparse-checkout rules; every qualification job shares them."""
        workflow = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        patterns = []
        for line in workflow.split("          sparse-checkout: |\n", 1)[1].splitlines():
            if not line.startswith("            "):
                break
            patterns.append(line[12:])
        return patterns

    @staticmethod
    def evaluate(expression, values):
        """A GitHub expression over literal contexts; an unknown context raises."""
        for token in sorted(values, key=len, reverse=True):
            expression = expression.replace(token, repr(values[token]))
        return eval(expression.replace("&&", " and ").replace("||", " or "), {"__builtins__": {}}, {})

    @classmethod
    def condition(cls, job, values):
        expression = " ".join(job.split("    if: >-\n", 1)[1].split("    permissions:", 1)[0].split())
        return cls.evaluate(expression.removeprefix("${{ ").removesuffix(" }}"), values)

    @staticmethod
    def run_block(job, name):
        tail = job.split("      - name: " + name + "\n", 1)[1].split("        run: |\n", 1)[1]
        lines = []
        for line in tail.splitlines():
            if line and not line.startswith("          "):
                break
            lines.append(line[10:])
        return "\n".join(lines) + "\n"

    def test_all_routes_are_exact_single_cases_and_bounds_are_fixed(self):
        expected = {"node-addon": (4, 120, 150), "node": (8, 90, 120), "node-donors": (12, 90, 120), "modern-python": (6, 110, 140),
                    "legacy-python": (2, 110, 140), "ruby": (11, 75, 105),
                    "go-rust": (2, 75, 105), "elixir": (6, 90, 120), "native-init": (1, 60, 90)}
        self.assertEqual(set(qualification.PROFILES), set(expected))
        for profile, (test, flag, cases, minutes, job_minutes) in qualification.PROFILES.items():
            self.assertEqual((len(cases), minutes, job_minutes), expected[profile])
            self.assertEqual(qualification.profile_selection(profile, "pilot"), qualification.profile_selection(profile, cases[0]))
            for case in cases:
                selected = qualification.profile_selection(profile, case)
                self.assertEqual(selected["case"], case)
                self.assertEqual(selected["flag"], flag)
                self.assertEqual(selected["go_timeout"], str(minutes) + "m")
                self.assertEqual(selected["job_minutes"], str(job_minutes))
                self.assertIn("not full-family acceptance", selected["scope"])
                self.assertEqual(selected["selector"].split("/", 1)[0], "^" + test + "$")
                if profile != "native-init":
                    pattern = selected["selector"].split("/", 1)[1]
                    self.assertIsNotNone(re.fullmatch(pattern, case))
                    self.assertIsNone(re.fullmatch(pattern, case + "-neighbor"))
                    if "." in case:
                        self.assertIsNone(re.fullmatch(pattern, case.replace(".", "x")))

    def test_every_route_tracks_an_existing_go_test_and_actual_subtest_contract(self):
        build = publisher.ROOT / "lego/operator/internal/build"
        table = (build / "native.go").read_text()
        def table_lines(runtime):
            block = table.split(runtime + ": {", 1)[1].split("\n\t}},", 1)[0]
            return re.findall(r'\{line: "([^"]+)"', block)
        paths = {"node-addon": "nativecommon_nodeaddon_qualification_test.go", "node": "nativecommon_node_qualification_test.go", "node-donors": "nativecommon_node_qualification_test.go", "modern-python": "nativemodern_python_test.go",
                 "legacy-python": "nativelegacy_python_test.go", "ruby": "nativecommon_ruby_test.go",
                 "go-rust": "nativecommon_gorust_test.go", "elixir": "nativecommon_elixir_qualification_test.go",
                 "native-init": "nativequalification_init_test.go"}
        for profile, name in paths.items():
            raw = (build / name).read_text()
            test, flag, cases, _, _ = qualification.PROFILES[profile]
            self.assertIn("func " + test + "(t *testing.T)", raw)
            self.assertIn('"' + flag + '"', raw)
            if profile == "node-addon":
                actual = re.findall(r'\{name: "([^"]+)", runtime:', raw)
                self.assertIn('t.Run(tc.name,', raw)
                self.assertNotIn('BEX_NATIVE_TEST_NODE14_TREE', raw)
            elif profile == "node":
                raw = raw.split("func commonNodeQualificationCases()", 1)[1].split("\nfunc ", 1)[0]
                lines = re.search(r'for _, line := range \[\]string\{([^}]+)\}', raw)[1]
                actual = ["node-" + line for line in re.findall(r'"([^"]+)"', lines)]
                actual += re.findall(r'commonNodeCase\{"([^"]+)",', raw)
            elif profile == "node-donors":
                raw = raw.split("func commonNodeDonorQualificationCases()", 1)[1].split("\nfunc ", 1)[0]
                actual = re.findall(r'\{"([^"]+)",', raw)
            elif profile == "modern-python":
                actual = re.findall(r'"([^"]+)"', re.search(r'var nativeModernPythonLines = \[\]string\{([^}]+)\}', raw)[1])
                self.assertIn('t.Run(name,', raw)
            elif profile in ("legacy-python", "go-rust"):
                variable = "line" if profile == "legacy-python" else "runtime"
                loop = re.search(r'for _, ' + variable + r' := range \[\]string\{([^}]+)\}', raw)[1]
                actual = re.findall(r'"([^"]+)"', loop)
                self.assertIn("t.Run(" + variable + ",", raw)
            elif profile == "ruby":
                actual = ["ruby" + line.replace(".", "") for line in table_lines("nativeRubyRuntime")]
                actual += re.findall(r'nativeRubyQualificationCase\{name: "([^"]+)",', raw)
                self.assertIn('name: "ruby" + strings.ReplaceAll(line.line, ".", "")', raw)
            elif profile == "elixir":
                # Only the case table is a route; unit tests reuse the struct.
                raw = raw.split("func commonElixirCases()", 1)[1].split("\nfunc ", 1)[0]
                actual = ["elixir-" + line for line in table_lines("nativeElixirRuntime")]
                actual += re.findall(r'commonElixirCase\{name: "([^"]+)",', raw)
                self.assertIn('name: "elixir-" + line.line', raw)
            else:
                actual = ["all-launches"]
                self.assertIn('[]string{"npm", "yarn", "pnpm", "direct"}', raw)
            self.assertEqual(set(cases), set(actual), profile)
            self.assertEqual(len(cases), len(actual), profile)

    def test_donor_route_keeps_source_fallback_separate_and_rejects_unpublished_patch(self):
        for case in ("node-exact14212", "ruby-node-exact14212"):
            self.assertEqual(qualification.profile_selection("node", case)["flag"],
                             "BEX_NATIVE_TEST_NODE_PROFILE")
        for case in ("node-exact14213", "ruby-node-exact14213", "node-exact14212", "ruby-node-exact14212",
                     "node-exact24141", "ruby-node-exact24141", "node-exact24210", "ruby-node-exact24210"):
            self.assertEqual(qualification.profile_selection("node-donors", case)["flag"],
                             "BEX_NATIVE_TEST_NODE_DONORS")
        for case in ("node-exact14211", "ruby-node-exact14211", "node-exact24221", "node-22", "all"):
            with self.subTest(case=case), self.assertRaises(ValueError):
                qualification.profile_selection("node-donors", case)

    def test_invalid_selections_fail_before_any_output_or_resource_operation(self):
        for profile, case in (("all", "pilot"), ("node", "all"), ("ruby", "node-14"),
                              ("families", "node-22"), ("families", "3.9"), ("families\n", "all"),
                              ("node", "node-14/.*"), ("modern-python", "3x9"),
                              ("utilities", "node-14"), ("native-init", "npm"),
                              ("node\nother=1", "pilot"), ("ruby", "$(echo bad)"),
                              ("node", "ghcr.io/other@sha256:" + "a" * 64)):
            with self.subTest(profile=profile, case=case), tempfile.TemporaryDirectory() as directory:
                output = Path(directory) / "output"
                env = dict(GITHUB_EVENT_NAME="workflow_dispatch", REQUESTED_PROFILE=profile,
                           REQUESTED_CASE=case, GITHUB_OUTPUT=str(output))
                with patch.dict(os.environ, env), patch.object(qualification.tempfile, "mkdtemp", side_effect=AssertionError("no resources")), patch.object(qualification.subprocess, "run", side_effect=AssertionError("no commands")):
                    with self.assertRaises(ValueError):
                        qualification.plan()
                self.assertFalse(output.exists())
        with patch.dict(os.environ, GITHUB_EVENT_NAME="push", REQUESTED_PROFILE="node", REQUESTED_CASE="pilot"):
            with self.assertRaises(ValueError):
                qualification.plan()

    @staticmethod
    def planned(event, profile, case):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "outputs"
            env = dict(os.environ, GITHUB_EVENT_NAME=event, REQUESTED_PROFILE=profile, REQUESTED_CASE=case,
                       GITHUB_OUTPUT=str(output), PYTHONDONTWRITEBYTECODE="1")
            process = subprocess.run([sys.executable, "-B", str(HERE / "native-common-qualify.py"), "plan"],
                                     env=env, text=True, capture_output=True, timeout=10)
            if process.returncode != 0:
                raise AssertionError(process.stderr)
            actual = dict(line.split("=", 1) for line in output.read_text().splitlines())
        actual["matrix"] = json.loads(actual["matrix"])
        return actual

    def test_plan_cli_outputs_only_validated_values_and_push_keeps_full_utilities(self):
        for event, profile, case, legs in (("push", "utilities", "pilot", []), ("workflow_dispatch", "utilities", "all", []),
                                           ("workflow_dispatch", "modern-python", "3.14", [("modern-python", "3.14")]),
                                           ("workflow_dispatch", "ruby", "pilot", [("ruby", "ruby30")])):
            with self.subTest(event=event, profile=profile):
                actual = self.planned(event, profile, case)
                self.assertEqual(set(actual), {"profile", "case", "matrix"})
                self.assertEqual(actual["profile"], profile)
                self.assertEqual(actual["case"], qualification.profile_selection(profile, case)["case"])
                self.assertEqual(actual["matrix"], [
                    {"profile": p, "case": c, "job_minutes": int(qualification.profile_selection(p, c)["job_minutes"])}
                    for p, c in legs])

    def test_families_plans_every_production_family_case_on_one_run(self):
        for case in ("pilot", "all"):
            with self.subTest(case=case):
                actual = self.planned("workflow_dispatch", "families", case)
                self.assertEqual((actual["profile"], actual["case"]), ("families", "all"))
                legs = [(leg["profile"], leg["case"]) for leg in actual["matrix"]]
                self.assertEqual(len(legs), len(set(legs)))
                # Every case of every profile, except the Node source-fallback
                # lines the production donor route replaces and the historical
                # route that never builds on the common image.
                donors = set(qualification.PROFILES["node-donors"][2])
                expected = {(p, c) for p, entry in qualification.PROFILES.items() for c in entry[2]}
                expected -= {("node", c) for c in donors}
                expected -= {("node-addon", "historical-python313-node16")}
                self.assertEqual(set(legs), expected)
                self.assertEqual({c for p, c in legs if p == "node"}, {"node-22", "node-26"})
                self.assertEqual({c for p, c in legs if p == "node-addon"},
                                 {"common-node14-primary", "common-node16-primary", "common-python313-node16"})
                self.assertEqual(len(legs), 45)
                for leg in actual["matrix"]:
                    selected = qualification.profile_selection(leg["profile"], leg["case"])
                    self.assertEqual(leg["job_minutes"], int(selected["job_minutes"]))
        with patch.dict(os.environ, GITHUB_EVENT_NAME="push", REQUESTED_PROFILE="families", REQUESTED_CASE="all"):
            with self.assertRaises(ValueError):
                qualification.plan()

    def test_profile_environment_clears_all_other_opt_ins_and_rejects_original_gate(self):
        flags = {value[1] for value in qualification.PROFILES.values()}
        for profile in qualification.PROFILES:
            with self.subTest(profile=profile), tempfile.TemporaryDirectory() as directory:
                output = Path(directory) / "environment"
                with patch.dict(os.environ, QUALIFICATION_PROFILE=profile, QUALIFICATION_CASE="pilot", GITHUB_ENV=str(output)):
                    qualification.profile_environment()
                actual = dict(line.split("=", 1) for line in output.read_text().splitlines())
                selected = qualification.profile_selection(profile, "pilot")
                self.assertEqual({name for name in flags if actual[name] == "1"}, {selected["flag"]})
                self.assertTrue(all(actual[name] == "0" for name in flags - {selected["flag"]}))
                self.assertEqual(actual["QUALIFICATION_SELECTOR"], selected["selector"])
                self.assertEqual(actual["QUALIFICATION_CASE"], selected["case"])
                self.assertEqual(actual["BEX_BUILDKIT_INTEGRATION"], "1")
        with patch.dict(os.environ, QUALIFICATION_PROFILE="utilities", QUALIFICATION_CASE="all"):
            with self.assertRaises(ValueError):
                qualification.profile_environment()

    def test_init_records_selected_measurement_bounds_and_generator_before_auth(self):
        with tempfile.TemporaryDirectory() as directory:
            selected = qualification.profile_selection("modern-python", "3.9")
            with patch.dict(os.environ, QUALIFICATION_PROFILE="modern-python", QUALIFICATION_CASE="3.9"):
                root, inputs, config = QualificationControls().initialize_owned(Path(directory).resolve())
            self.assertEqual(inputs["selection"], selected)
            self.assertEqual(set(inputs), {"owner", "common_image", "producer", "verification", "platform", "generator_source",
                                           "selection", "docker_config", "run_id", "run_attempt", "scope"})
            self.assertEqual(inputs["generator_source"], "a" * 40)
            self.assertEqual(inputs["producer"], inputs["verification"])
            self.assertNotEqual(config, root)
        with patch.dict(os.environ, QUALIFICATION_PROFILE="node", QUALIFICATION_CASE="all"), patch.object(qualification.tempfile, "mkdtemp", side_effect=AssertionError("no resource creation")):
            with self.assertRaises(ValueError):
                qualification.initialize()

    def test_workflow_preserves_complete_amd64_job_before_pilot(self):
        jobs = self.jobs()
        self.assertEqual(set(jobs), {"plan", "publish", "qualify", "qualify-profile", "families-tag", "common-arm64-local"})
        # Only a families dispatch every job of which passed moves the tag the
        # freshness monitor reads the common image from (w37/m1151).
        families = jobs["families-tag"]
        self.assertIn("needs: [plan, publish, qualify, qualify-profile]\n", families)
        self.assertIn("needs.plan.outputs.profile == 'families'", families)
        self.assertNotIn("always()", re.search(r"(?m)^    if: .*$", families).group(0))
        self.assertIn("--tag ghcr.io/bex-co/bex-cnb-run:native-common-bookworm-families \"$REF\"", families)
        self.assertIn("needs: plan\n", jobs["publish"])
        self.assertIn("runtime: common-bookworm\n", jobs["publish"])
        self.assertIn("    if: github.ref == 'refs/heads/main'\n", jobs["publish"])
        self.assertEqual(sum("uses: ./.github/workflows/native-base-image.yml" in body for body in jobs.values()), 1)
        plan = jobs["plan"]
        self.assertNotIn("packages:", plan)
        self.assertNotIn("uses: docker/", plan)
        self.assertEqual(re.findall(r"(?m)^        run: (.+)$", plan),
                         ["python3 .github/scripts/native-common-qualify.py plan"])
        self.assertIn("REQUESTED_PROFILE: ${{ inputs.profile || 'utilities' }}", plan)
        self.assertIn("REQUESTED_CASE: ${{ inputs.case || 'pilot' }}", plan)
        self.assertIn("native-common-qualify.py plan", plan)
        original = jobs["qualify"]
        self.assertIn("needs: [plan, publish]\n", original)
        self.assertIn("timeout-minutes: 180", original)
        self.assertIn("QUALIFICATION_PROFILE: utilities\n", original)
        self.assertIn("QUALIFICATION_CASE: all\n", original)
        self.assertIn("BEX_NATIVE_TEST_PREPARE_WHEELS:", original)
        self.assertIn("BEX_NATIVE_TEST_SYFT:", original)
        self.assertIn("python3 scripts/ops/install-syft.py 1.55.0", original)
        command = self.run_block(original, "actual generated offline builds, original replays and exact-default SPDX")
        self.assertIn("-timeout 150m", command)
        self.assertIn("-run '^(TestNativeUtilityGeneratedImages|TestNativeOriginalReplayHTTPOracles)$'", command)
        self.assertNotIn("QUALIFICATION_SELECTOR", command)
        pilot = jobs["qualify-profile"]
        self.assertIn("needs: [plan, publish, qualify]", pilot)
        self.assertIn("github.event_name == 'workflow_dispatch'", pilot)
        self.assertIn("needs.plan.outputs.profile != 'utilities'", pilot)
        self.assertIn("needs.qualify.result == 'success'", pilot)
        self.assertIn("needs.publish.outputs.ref != ''", pilot)
        self.assertIn("always() && !cancelled()", pilot)
        self.assertIn("timeout-minutes: ${{ matrix.leg.job_minutes }}", pilot)
        self.assertIn("leg: ${{ fromJSON(needs.plan.outputs.matrix) }}", pilot)
        self.assertIn("QUALIFICATION_PROFILE: ${{ matrix.leg.profile }}\n", pilot)
        self.assertIn("QUALIFICATION_CASE: ${{ matrix.leg.case }}\n", pilot)
        self.assertNotIn("needs.plan.outputs.case", pilot)
        self.assertIn("max-parallel: 1", original)
        self.assertIn("fail-fast: false", pilot)
        for job in (original, pilot):
            for unchanged in ("arch: [amd64]", "use: false", "cleanup: false",
                              "contents: read"):
                self.assertIn(unchanged, job)
            for retained in ("capacity", "cleanup", "manifest"):
                self.assertIn("native-common-qualify.py " + retained, job)
            self.assertIn("if: always() && steps.owned.outputs.root != ''", job)
            self.assertIn("include-hidden-files: true", job)
        # Both jobs pull public artifacts without importing runner credentials.
        for job in (original, pilot):
            self.assertNotIn("${{ secrets.", job)
            self.assertNotIn("docker login", job)
        self.assertIn("common-family-${{ matrix.leg.profile }}-${{ matrix.leg.case }}-", pilot)
        self.assertNotIn("BEX_NATIVE_TEST_PREPARE_WHEELS:", pilot)
        self.assertNotIn("BEX_NATIVE_TEST_SYFT:", pilot)

    def test_dispatch_offers_only_a_profile_and_a_case(self):
        workflow = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        dispatch = workflow.split("  workflow_dispatch:\n    inputs:\n", 1)[1].split("\npermissions:", 1)[0]
        self.assertEqual(re.findall(r"(?m)^      ([a-z_]+):$", dispatch), ["profile", "case"])
        self.assertEqual(set(re.findall(r"\binputs\.([a-z_]+)", workflow)), {"profile", "case"})

    def test_qualify_runs_only_on_the_image_this_run_published(self):
        job = self.jobs()["qualify"]
        for cancelled, event, planned, published, bound in itertools.product(
                (False, True), ("push", "workflow_dispatch"), RESULTS, RESULTS, (False, True)):
            values = {"always()": True, "!cancelled()": not cancelled, "github.ref": "refs/heads/main",
                      "github.event_name": event, "needs.plan.result": planned, "needs.publish.result": published,
                      "needs.publish.outputs.ref": COMMON_REF if bound else ""}
            expected = not cancelled and planned == published == "success" and bound
            self.assertEqual(self.condition(job, values), expected, values)

    def test_family_case_needs_this_runs_published_image_and_passed_utilities(self):
        job = self.jobs()["qualify-profile"]
        for cancelled, event, profile, published, utilities, bound in itertools.product(
                (False, True), ("push", "workflow_dispatch"), ("utilities", "node"), RESULTS, RESULTS, (False, True)):
            values = {"always()": True, "!cancelled()": not cancelled, "github.ref": "refs/heads/main",
                      "github.event_name": event, "needs.plan.result": "success", "needs.plan.outputs.profile": profile,
                      "needs.publish.result": published, "needs.qualify.result": utilities,
                      "needs.publish.outputs.ref": COMMON_REF if bound else ""}
            expected = (not cancelled and event == "workflow_dispatch" and profile != "utilities"
                        and published == utilities == "success" and bound)
            self.assertEqual(self.condition(job, values), expected, values)

    def test_qualification_env_names_only_the_image_this_run_published(self):
        ref, source = COMMON_REF, "c" * 40
        published = {"needs.publish.outputs.ref": ref, "needs.publish.outputs.producer": source,
                     "needs.publish.outputs.verification": source}
        image = r"(?m)^          (COMMON_IMAGE|PRODUCER_SHA|VERIFICATION_SHA|BEX_NATIVE_TEST_COMMON_IMAGE): \$\{\{ (.+) \}\}$"
        for name in ("qualify", "qualify-profile"):
            with self.subTest(job=name):
                env = dict(re.findall(image, self.jobs()[name]))
                self.assertEqual({key: self.evaluate(value, published) for key, value in env.items()},
                                 {"COMMON_IMAGE": ref, "PRODUCER_SHA": source, "VERIFICATION_SHA": source,
                                  "BEX_NATIVE_TEST_COMMON_IMAGE": ref})

    def test_every_qualifier_command_the_workflow_runs_is_one_the_helper_accepts(self):
        workflow = (publisher.ROOT / ".github/workflows/native-common-image.yml").read_text()
        invoked = set(re.findall(r"native-common-qualify\.py ([a-z-]+)", workflow))
        self.assertIn("init", invoked)
        retired = {"checkout-evidence", "materialize-evidence", "custody-paths"}
        for command in sorted(invoked | retired):
            with self.subTest(command=command), patch.object(sys, "argv", ["native-common-qualify.py", command, "--help"]), \
                 contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()) as error, \
                 self.assertRaises(SystemExit) as exited:
                qualification.main()
            self.assertEqual(exited.exception.code, 2 if command in retired else 0, error.getvalue())
        self.assertIsNone(re.search(r"\boras\b", workflow))

    def test_source_paths_are_the_fixed_files_the_source_inventory_records(self):
        process = subprocess.run([sys.executable, "-B", str(HERE / "native-common-qualify.py"), "source-paths"],
                                 capture_output=True, text=True, timeout=10)
        self.assertEqual(process.returncode, 0, process.stderr)
        listed = process.stdout.splitlines()
        self.assertEqual(listed, sorted(set(listed)))
        packages = {"lego/" + package for package in qualification.SOURCE_PACKAGES}
        recorded = set(qualification.source_inventory(publisher.ROOT))
        self.assertLessEqual(set(listed), recorded)
        self.assertLessEqual({path for path in recorded if not path.startswith("lego/operator/internal/build/")
                              and os.path.dirname(path) not in packages}, set(listed))
        self.assertIn(qualification.BUILDKIT_POLICY, listed)

    def test_actual_pilot_shell_uses_validated_env_and_retains_failed_log(self):
        shell = self.run_block(self.jobs()["qualify-profile"], "measure the selected family case without claiming full-family acceptance")
        self.assertNotIn("${{", shell)
        for profile in qualification.PROFILES:
            for exit_code in (0, 17):
                with self.subTest(profile=profile, exit=exit_code), tempfile.TemporaryDirectory() as directory:
                    temporary = Path(directory)
                    exported = temporary / "environment"
                    with patch.dict(os.environ, QUALIFICATION_PROFILE=profile, QUALIFICATION_CASE="pilot", GITHUB_ENV=str(exported)):
                        qualification.profile_environment()
                    environment = dict(line.split("=", 1) for line in exported.read_text().splitlines())
                    binary = temporary / "bin"
                    binary.mkdir()
                    stub = binary / "go"
                    stub.write_text("#!" + sys.executable + "\n" + r"""import json,os,pathlib,sys
pathlib.Path(os.environ['ARGUMENTS']).write_text(json.dumps({'argv':sys.argv[1:],'flags':{k:v for k,v in os.environ.items() if k.startswith('BEX_NATIVE_')},'integration':os.environ['BEX_BUILDKIT_INTEGRATION']}))
print('controlled case stdout',flush=True)
print('controlled case stderr',file=sys.stderr,flush=True)
sys.exit(int(os.environ['CONTROL_EXIT']))
""")
                    stub.chmod(0o755)
                    env = dict(os.environ, **environment)
                    env.update(PATH=str(binary) + os.pathsep + os.environ["PATH"], QUALIFICATION_ROOT=str(temporary),
                               ARGUMENTS=str(temporary / "arguments.json"), CONTROL_EXIT=str(exit_code))
                    process = subprocess.run(["bash", "-euo", "pipefail", "-c", shell], env=env,
                                             capture_output=True, text=True, timeout=10)
                    self.assertEqual(process.returncode, exit_code, process.stderr)
                    actual = json.loads((temporary / "arguments.json").read_text())
                    selected = qualification.profile_selection(profile, "pilot")
                    self.assertEqual(actual["argv"], ["test", "-p", "1", "-count=1", "-timeout", selected["go_timeout"],
                                                       "./internal/build", "-run", selected["selector"], "-v"])
                    self.assertEqual({key for key, value in actual["flags"].items() if key in {entry[1] for entry in qualification.PROFILES.values()} and value == "1"}, {selected["flag"]})
                    self.assertEqual(actual["integration"], "1")
                    self.assertEqual((temporary / "qualification.log").read_text(), "controlled case stdout\ncontrolled case stderr\n")

    def test_d3_local_arm_smoke_is_unsigned_and_not_a_production_dependency(self):
        jobs = self.jobs()
        local = jobs['common-arm64-local']
        self.assertIn('needs: plan\n', local)
        self.assertIn('continue-on-error: true', local)
        self.assertIn('    runs-on: ubuntu-24.04-arm\n', local)
        self.assertIn('platforms: linux/arm64', local)
        self.assertEqual(local.count('provenance: false'), 2)
        self.assertEqual(local.count('sbom: false'), 2)
        for forbidden in ('cosign', 'trivy', 'syft', 'QUALIFICATION_SELECTOR', 'nativeCommonBase'):
            self.assertNotIn(forbidden, local)
        for name in ('publish', 'qualify', 'qualify-profile'):
            self.assertNotIn('common-arm64-local', jobs[name])
        self.assertLess(local.index('check common ARM64 startup'), local.index('expose only the lightly checked'))
        self.assertIn('if: always()', local)
        smoke = (HERE.parents[1] / 'deploy/native-common/check-local.Dockerfile').read_text()
        self.assertIn('RUN --network=none', smoke)
        self.assertIn('= aarch64', smoke)
        self.assertIn('VERSION_CODENAME=bookworm', smoke)
        self.assertIn('command -v redis-cli', smoke)
        self.assertIn('! command -v redis-server', smoke)
        self.assertIn('redis-cli --version', smoke)
        self.assertNotIn('check-tools.py', smoke)


class CheckToolsRedisCLITests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.check_tools = load("bex_native_check_tools", HERE.parents[1] / "deploy/native-base/check-tools.py")

    @staticmethod
    def _fake_which(cli="/usr/bin/redis-cli", server=None):
        def which(name):
            if name == "redis-cli":
                return cli
            if name == "redis-server":
                return server
            return None
        return which

    @staticmethod
    def _fake_run(version=b"redis-cli 7.0.15\n", help_text=b"Usage: redis-cli --tls --sni\n",
                  pong_override=None, err_override=None, send_req=b"*1\r\n$4\r\nPING\r\n"):
        def run_cmd(*args, data=None, fails=False):
            if args == ("redis-cli", "--version"):
                return version
            if args == ("redis-cli", "--help"):
                return help_text
            if "PING" in args:
                port = int(args[args.index("-p") + 1])
                with socket.create_connection(("127.0.0.1", port), timeout=5) as sock:
                    sock.sendall(send_req)
                    reply = sock.recv(1024)
                if reply == b"+PONG\r\n":
                    return pong_override if pong_override is not None else b"PONG\n"
                if reply.startswith(b"-"):
                    return err_override if err_override is not None else b"(error) " + reply[1:]
                return reply
            if args == ("redis-cli", "--bex-unsupported-flag"):
                if not fails:
                    raise AssertionError("unsupported flag check must expect failure")
                return b""
            raise AssertionError(f"unexpected command: {args!r}")
        return run_cmd

    def test_check_redis_cli_passes_real_loopback_resp_exchange(self):
        self.check_tools.check_redis_cli(run_cmd=self._fake_run(), which=self._fake_which())

    def test_check_redis_cli_rejects_missing_or_shadowed_cli_and_present_server(self):
        with self.assertRaisesRegex(RuntimeError, "redis-cli on PATH"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(), which=self._fake_which(cli=None))
        with self.assertRaisesRegex(RuntimeError, "redis-cli on PATH"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(), which=self._fake_which(cli="/usr/local/bin/redis-cli"))
        with self.assertRaisesRegex(RuntimeError, "unexpected redis-server"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(), which=self._fake_which(server="/usr/bin/redis-server"))

    def test_check_redis_cli_rejects_bad_version_missing_tls_flags_and_bad_resp_replies(self):
        with self.assertRaisesRegex(RuntimeError, "unexpected redis-cli --version"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(version=b"other 1.0\n"), which=self._fake_which())
        with self.assertRaisesRegex(RuntimeError, "missing --tls or --sni"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(help_text=b"Usage: redis-cli --tls\n"), which=self._fake_which())
        with self.assertRaisesRegex(RuntimeError, "unexpected redis-cli PING exchange"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(pong_override=b"NOPE\n"), which=self._fake_which())
        with self.assertRaisesRegex(RuntimeError, "unexpected redis-cli error reply"):
            self.check_tools.check_redis_cli(run_cmd=self._fake_run(err_override=b"OK\n"), which=self._fake_which())


if __name__ == "__main__":
    unittest.main()
