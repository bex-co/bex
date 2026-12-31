"""Tests for scripts/manifest_secret_guard.py against throwaway git repositories (w22/059)."""

import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

try:
    import yaml
except ImportError:  # pragma: no cover - the guard itself refuses manifest pushes without PyYAML
    yaml = None

import manifest_secret_guard as guard

DEPLOY = ".github/workflows/deploy.yml"
REGISTRY_INSTALLER = "scripts/ops/registry-secret.sh"
DNS_INSTALLER = "scripts/ops/onbex-run-dns01-token-secret.sh"
ISSUER = "deploy/gitops/charts/onbex-default-tls/issuer.yaml"
# Not the real token Secret's name: ADR093 D3 lets only the DNS-01 renewal path
# name it (scripts/gitops-checks/production-onbex-co-wildcard-default-tls.sh).
DNS_TOKEN = "onbex-run-dns-token"
TLS = "deploy/gitops/charts/onbex-default-tls/tls.yaml"
MANAGER = "lego/operator/config/manager/manager.yaml"


def dump(*documents):
    return yaml.safe_dump_all(documents)


def installer(secret):
    return f"#!/usr/bin/env bash\nkubectl -n traefik create secret generic {secret} --from-file=api-token=/dev/stdin\n"


def deployment(replicas=1, **spec):
    pod = {"containers": [{"name": "manager", "image": "controller:latest", **spec.pop("container", {})}], **spec}
    return {
        "apiVersion": "apps/v1",
        "kind": "Deployment",
        "metadata": {"name": "controller-manager"},
        "spec": {"replicas": replicas, "template": {"spec": pod}},
    }


def issuer(token):
    return {
        "apiVersion": "cert-manager.io/v1",
        "kind": "Issuer",
        "metadata": {"name": "onbex-run-dns01", "namespace": "traefik"},
        "spec": {
            "acme": {
                "privateKeySecretRef": {"name": "onbex-run-dns01-account"},
                "solvers": [{"dns01": {"cloudflare": {"apiTokenSecretRef": {"name": token, "key": "api-token"}}}}],
            }
        },
    }


def env_from_secret(name, **ref):
    return {"container": {"env": [{"name": "TOKEN", "valueFrom": {"secretKeyRef": {"name": name, "key": "t", **ref}}}]}}


@unittest.skipIf(yaml is None, "PyYAML unavailable")
class ManifestSecretGuardTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.repo = Path(self.tmp.name)
        self.cwd = os.getcwd()
        os.chdir(self.repo)
        self.addCleanup(os.chdir, self.cwd)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "user.name", "test")
        self.git("config", "commit.gpgsign", "false")
        # Production is pinned to a deploy that installs registry-pull.
        self.write(DEPLOY, f"jobs:\n  deploy:\n    steps:\n      - run: bash {REGISTRY_INSTALLER}\n")
        self.write(REGISTRY_INSTALLER, installer("registry-pull"))
        self.write(MANAGER, dump(deployment()))
        self.base = self.pin(self.commit("platform"))

    def git(self, *args):
        return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", message)
        return self.rev("HEAD")

    def pin(self, deployed):
        self.git("commit", "-q", "--allow-empty", "-m", f"chore(deploy): pin platform images to {deployed[:12]} [skip ci]")
        return self.rev("HEAD")

    def rev(self, ref):
        return self.git("rev-parse", ref).strip()

    def refused(self, base, head):
        return guard.check(base, head)[1]

    def test_installer_and_reference_in_one_push_are_refused(self):
        # a64ac7af7d's shape: the token's installer and the Issuer that needs it in one commit.
        # The installer's test names the Secret too, and installs nothing.
        self.write(DNS_INSTALLER, installer(DNS_TOKEN))
        self.write("scripts/ops/dns01-token-secret.test.sh", f"expect {DNS_TOKEN}\n")
        self.write(ISSUER, dump(issuer(DNS_TOKEN)))
        head = self.commit("onbex.run")
        self.assertEqual(self.refused(self.base, head), [(ISSUER, DNS_TOKEN, [DNS_INSTALLER])])

    def test_installer_shipped_first_but_not_yet_deployed_is_refused(self):
        self.write(DNS_INSTALLER, installer(DNS_TOKEN))
        base = self.commit("installer first")
        self.write(ISSUER, dump(issuer(DNS_TOKEN)))
        head = self.commit("issuer, no pin between")
        self.assertEqual(self.refused(base, head), [(ISSUER, DNS_TOKEN, [DNS_INSTALLER])])

    def test_reference_once_a_pin_carries_its_installer_passes(self):
        self.write(DNS_INSTALLER, installer(DNS_TOKEN))
        base = self.pin(self.commit("installer first"))
        self.write(ISSUER, dump(issuer(DNS_TOKEN)))
        self.assertEqual(self.refused(base, self.commit("issuer")), [])

    def test_secret_no_deploy_step_names_passes(self):
        # CNPG writes platform-db-app itself; no deploy step installs it.
        self.write(MANAGER, dump(deployment(**env_from_secret("platform-db-app"))))
        self.assertEqual(self.refused(self.base, self.commit("db uri")), [])

    def test_secret_a_certificate_produces_passes(self):
        # The TLSStore lists the wildcard's Secret, which its Certificate writes,
        # even while a new deploy step waits for it.
        self.write(DNS_INSTALLER, installer(DNS_TOKEN) + "kubectl -n traefik wait secret/onbex-run-wildcard\n")
        certificate = {
            "apiVersion": "cert-manager.io/v1",
            "kind": "Certificate",
            "metadata": {"name": "onbex-run-wildcard"},
            "spec": {"secretName": "onbex-run-wildcard", "issuerRef": {"name": "onbex-run-dns01"}},
        }
        store = {
            "apiVersion": "traefik.io/v1alpha1",
            "kind": "TLSStore",
            "metadata": {"name": "default"},
            "spec": {"certificates": [{"secretName": "onbex-run-wildcard"}]},
        }
        self.write(ISSUER, dump(certificate))
        self.write(TLS, dump(store))
        self.assertEqual(self.refused(self.base, self.commit("store")), [])

    def test_optional_reference_passes(self):
        self.write(DNS_INSTALLER, installer("sandbox-token"))
        self.write(MANAGER, dump(deployment(**env_from_secret("sandbox-token", optional=True))))
        self.assertEqual(self.refused(self.base, self.commit("optional")), [])

    def test_refactoring_an_installer_the_pin_carries_passes(self):
        self.git("rm", "-q", REGISTRY_INSTALLER)
        self.write("scripts/ops/lib/registry.sh", installer("registry-pull").replace("generic", "docker-registry"))
        self.write(DEPLOY, "jobs:\n  deploy:\n    steps:\n      - run: bash scripts/ops/lib/registry.sh\n")
        self.write(MANAGER, dump(deployment(replicas=2)))
        self.assertEqual(self.refused(self.base, self.commit("refactor beside an unrelated change")), [])
        self.write(MANAGER, dump(deployment(replicas=2, imagePullSecrets=[{"name": "registry-pull"}])))
        self.assertEqual(self.refused(self.base, self.commit("use the carried Secret")), [])

    def test_references_of_each_kind_are_collected(self):
        manifest = dump(
            issuer("dns-token"),
            deployment(
                imagePullSecrets=[{"name": "pull"}],
                volumes=[
                    {"name": "a", "secret": {"secretName": "volume"}},
                    {"name": "b", "secret": {"secretName": "volume-optional", "optional": True}},
                    {"name": "c", "projected": {"sources": [{"secret": {"name": "projected"}}]}},
                ],
                container={"envFrom": [{"secretRef": {"name": "env-from"}}, {"secretRef": {"name": "skip", "optional": True}}]},
            ),
            {"kind": "Ingress", "spec": {"tls": [{"hosts": ["a.example"], "secretName": "ingress-tls"}]}},
            {"grafana": {"admin": {"existingSecret": "grafana-admin"}}},
            {"kind": "Certificate", "spec": {"secretName": "written", "keystores": {"pkcs12": {"passwordSecretRef": {"name": "keystore"}}}}},
        )
        self.assertEqual(
            guard.manifest_references(manifest),
            {"dns-token", "pull", "volume", "projected", "env-from", "ingress-tls", "grafana-admin", "keystore"},
        )

    def test_whole_word_names_only(self):
        self.write(DNS_INSTALLER, installer("sandbox-token-v2"))
        self.write(MANAGER, dump(deployment(**env_from_secret("sandbox-token"))))
        self.assertEqual(self.refused(self.base, self.commit("prefix only")), [])

    def test_no_pin_commit_skips_with_a_warning(self):
        self.git("checkout", "-q", "--orphan", "fresh")
        base = self.commit("fresh base")
        self.write(DNS_INSTALLER, installer("sandbox-token"))
        self.write(MANAGER, dump(deployment(**env_from_secret("sandbox-token"))))
        head = self.commit("unpinned")
        stderr = io.StringIO()
        with contextlib.redirect_stderr(stderr):
            self.assertEqual(self.refused(base, head), [])
        self.assertIn("no pin commit", stderr.getvalue())

    def test_main_names_the_secret_and_its_installer_and_fails(self):
        self.write(DNS_INSTALLER, installer(DNS_TOKEN))
        self.write(ISSUER, dump(issuer(DNS_TOKEN)))
        head = self.commit("onbex.run")
        stderr = io.StringIO()
        with contextlib.redirect_stderr(stderr):
            self.assertEqual(guard.main(["guard", self.base, head]), 1)
        message = stderr.getvalue()
        self.assertIn(f"needs Secret {DNS_TOKEN}, which {DNS_INSTALLER} installs", message)
        self.assertIn("dispatch deploy.yml", message)
        # deploy.yml pushes the pin before it installs the Secret, so the pin alone is no go-ahead.
        self.assertIn("once that run succeeds", message)


class WithoutPyYAMLTest(unittest.TestCase):
    """A host without PyYAML: only a push that changes a manifest naming a Secret under the Argo-applied paths is refused."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.cwd = os.getcwd()
        os.chdir(self.tmp.name)
        self.addCleanup(os.chdir, self.cwd)
        for args in (("init", "-q", "-b", "main"), ("config", "user.email", "test@example.invalid"),
                     ("config", "user.name", "test"), ("config", "commit.gpgsign", "false")):
            subprocess.run(["git", *args], check=True)
        self.base = self.commit(ISSUER, "kind: Issuer\n")
        saved, guard.yaml = guard.yaml, None
        self.addCleanup(setattr, guard, "yaml", saved)

    def commit(self, path, text):
        Path(path).parent.mkdir(parents=True, exist_ok=True)
        Path(path).write_text(text)
        subprocess.run(["git", "add", "-A"], check=True)
        subprocess.run(["git", "commit", "-q", "-m", path], check=True)
        return subprocess.run(["git", "rev-parse", "HEAD"], check=True, capture_output=True, text=True).stdout.strip()

    def test_a_push_without_manifests_passes(self):
        head = self.commit("README.md", "docs\n")
        self.assertEqual(guard.main(["guard", self.base, head]), 0)

    def test_a_manifest_that_names_no_secret_passes(self):
        head = self.commit(ISSUER, "kind: Issuer\nspec: {}\n")
        self.assertEqual(guard.main(["guard", self.base, head]), 0)

    def test_a_push_that_changes_a_manifest_naming_a_secret_is_refused(self):
        head = self.commit(ISSUER, "kind: Issuer\nspec: {apiTokenSecretRef: {name: token}}\n")
        stderr = io.StringIO()
        with contextlib.redirect_stderr(stderr):
            self.assertEqual(guard.main(["guard", self.base, head]), 1)
        self.assertIn("needs PyYAML", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
