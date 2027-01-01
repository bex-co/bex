#!/usr/bin/env python3
"""Unit tests for scripts/render-mcp-capture.py.

Network-free: the upstream server is not built. What is under test is how the
capture reads upstream's cmd/features.go and merges each feature's tools/list
into the pin (w5/m774), and what the processes it starts get of this machine.
"""

import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest import mock

SCRIPT = Path(__file__).with_name("render-mcp-capture.py")
spec = importlib.util.spec_from_file_location("render_mcp_capture", SCRIPT)
capture = importlib.util.module_from_spec(spec)
spec.loader.exec_module(capture)

# cmd/features.go as upstream wrote it at aad66ef (#291).
FEATURES_GO = """package cmd

const featuresEnabledEnv = "FEATURES_ENABLED"

// Features listed here are off unless named in FEATURES_ENABLED.
const (
	featureDurability21   = "durability-2.1"
	featureServiceSuspend = "service-suspend"
	featureSoleWorkspace  = "sole-workspace"
)

var knownFeatures = []string{featureDurability21, featureServiceSuspend, featureSoleWorkspace}
"""


def tool(name, *args, **extra):
    return dict({"name": name, "args": list(args), "required": [], "argTypes": {}, "annotations": {}}, **extra)


class UpstreamFeaturesTest(unittest.TestCase):
    def features(self, source):
        with tempfile.TemporaryDirectory() as workdir:
            if source is not None:
                os.makedirs(os.path.join(workdir, "cmd"))
                with open(os.path.join(workdir, "cmd", "features.go"), "w", encoding="utf-8") as fh:
                    fh.write(source)
            return capture.upstream_features(workdir)

    def test_reads_known_features_not_the_env_name(self):
        self.assertEqual(self.features(FEATURES_GO), ["durability-2.1", "service-suspend", "sole-workspace"])

    def test_a_literal_in_known_features_is_read(self):
        source = FEATURES_GO.replace("featureSoleWorkspace}", 'featureSoleWorkspace, "brand-new"}')
        self.assertIn("brand-new", self.features(source))

    def test_no_features_file_means_no_features(self):
        self.assertEqual(self.features(None), [])

    def test_a_file_without_known_features_stops_the_capture(self):
        with self.assertRaises(SystemExit) as stopped:
            self.features(FEATURES_GO.replace("knownFeatures", "otherFeatures"))
        self.assertIn("knownFeatures", str(stopped.exception))

    def test_an_undefined_constant_stops_the_capture(self):
        with self.assertRaises(SystemExit) as stopped:
            self.features(FEATURES_GO.replace("featureSoleWorkspace}", "featureMissing}"))
        self.assertIn("featureMissing", str(stopped.exception))

    def test_durability_is_declined(self):
        self.assertIn("durability-2.1", capture.DECLINED_FEATURES)


class WithGatedToolsTest(unittest.TestCase):
    base = [tool("get_service", "serviceId"), tool("list_services")]

    def test_a_tool_only_a_feature_registers_carries_the_feature(self):
        merged = capture.with_gated_tools(
            self.base,
            {
                "service-suspend": self.base + [tool("suspend_service", "serviceId"), tool("resume_service", "serviceId")],
                "sole-workspace": self.base,
            },
        )
        self.assertEqual([t["name"] for t in merged], ["get_service", "list_services", "resume_service", "suspend_service"])
        by_name = {t["name"]: t for t in merged}
        self.assertEqual(by_name["suspend_service"]["feature"], "service-suspend")
        self.assertEqual(by_name["resume_service"]["feature"], "service-suspend")
        self.assertNotIn("feature", by_name["get_service"])

    def test_a_feature_that_changes_a_tool_stops_the_capture(self):
        changed = [tool("get_service", "serviceId", "extra"), tool("list_services")]
        with self.assertRaises(SystemExit) as stopped:
            capture.with_gated_tools(self.base, {"brand-new": changed})
        self.assertIn("changes get_service", str(stopped.exception))

    def test_a_feature_that_drops_a_tool_stops_the_capture(self):
        with self.assertRaises(SystemExit) as stopped:
            capture.with_gated_tools(self.base, {"brand-new": [tool("get_service", "serviceId")]})
        self.assertIn("list_services", str(stopped.exception))

    def test_a_tool_two_features_register_keeps_the_first(self):
        gated = self.base + [tool("suspend_service", "serviceId")]
        merged = capture.with_gated_tools(self.base, {"b-feature": gated, "a-feature": gated})
        self.assertEqual({t["name"]: t.get("feature") for t in merged}["suspend_service"], "a-feature")


class CaptureProcessesTest(unittest.TestCase):
    """What the clone, the build and the server get of this machine. Every
    process a capture starts is recorded here instead of started."""

    # A caller's environment: what the clone needs, what only the build needs,
    # and what neither may see.
    CLONE = {"PATH": "/usr/bin", "HOME": "/home/dev", "HTTPS_PROXY": "http://proxy:3128", "SSL_CERT_FILE": "/etc/ca.pem"}
    BUILD = {"GOPROXY": "https://goproxy.example", "GOMODCACHE": "/home/dev/mod"}
    OTHER = {"SYNTHETIC_TOKEN": "stays-here", "SSH_AUTH_SOCK": "/tmp/agent", "GOFLAGS": "-mod=mod"}

    def capture(self, serve=None):
        """Run a capture; serve(cmd) replaces what `docker run` answers."""
        self.calls, self.image_files = [], None
        answer = json.dumps({"id": 2, "result": {"tools": [{"name": "get_service"}]}})

        def fake_run(cmd, **kw):
            self.calls.append((cmd, kw))
            stdout = ""
            if cmd[:2] == ["git", "clone"]:
                self.workdir = cmd[-1]
                os.makedirs(os.path.join(self.workdir, "cmd"))
                Path(self.workdir, "cmd", "features.go").write_text(FEATURES_GO, encoding="utf-8")
            elif cmd[:2] == ["go", "build"]:
                Path(cmd[cmd.index("-o") + 1]).touch(mode=0o700)
            elif cmd[:2] == ["docker", "version"]:
                stdout = "arm64\n"
            elif cmd[:2] == ["docker", "import"]:
                with tarfile.open(cmd[-2]) as tar:
                    self.image_files = {member.name: member.mode & 0o777 for member in tar}
            elif cmd[:2] == ["docker", "run"]:
                stdout = serve(cmd) if serve else answer
            return subprocess.CompletedProcess(cmd, 0, stdout=stdout, stderr="")

        # GOTOOLCHAIN=local is what actions/setup-go exports.
        environ = {**self.CLONE, **self.BUILD, **self.OTHER, "GOTOOLCHAIN": "local"}
        with mock.patch.dict(os.environ, environ, clear=True), mock.patch.object(capture.subprocess, "run", fake_run):
            return capture.capture("main")

    def started(self, *prefix):
        return [(cmd, kw) for cmd, kw in self.calls if cmd[: len(prefix)] == list(prefix)]

    def test_git_gets_only_the_clone_variables(self):
        self.capture()
        self.assertEqual([kw.get("env") for _, kw in self.started("git")], [self.CLONE] * 4)

    def test_the_build_gets_only_its_variables(self):
        # GOTOOLCHAIN=auto, not the caller's local (w6/251): upstream's go.mod
        # moved to go 1.27.5 while setup-go gave 1.27.4, and the drift job went
        # red without comparing.
        self.capture()
        want = {**self.CLONE, **self.BUILD, "GOTOOLCHAIN": "auto", "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "arm64"}
        self.assertEqual([kw.get("env") for _, kw in self.started("go")], [want])

    def test_the_image_holds_only_the_server(self):
        self.capture()
        self.assertEqual(self.image_files, {"server": 0o755})

    def test_the_server_runs_without_network_files_or_other_variables(self):
        self.capture()
        starts = [cmd for cmd, _ in self.started("docker", "run")]
        image = starts[0][-1]
        # The whole command: one more option could be a mount or a network.
        self.assertEqual(
            starts,
            [
                [
                    *("docker", "run", "--rm", "--interactive", "--name", image, "--pull", "never"),
                    *("--network", "none", "--read-only", "--cap-drop", "ALL"),
                    *("--security-opt", "no-new-privileges", "--user", "65534:65534"),
                    *("--env", "RENDER_API_KEY=rnd_placeholder_capture_only"),
                    *("--env", f"FEATURES_ENABLED={features}", image),
                ]
                for features in ("", "service-suspend", "sole-workspace")
            ],
        )

    def assert_nothing_left(self):
        image = self.started("docker", "import")[0][0][-1]
        self.assertEqual(
            [cmd for cmd, _ in self.calls[-2:]],
            [["docker", "rm", "--force", image], ["docker", "image", "rm", "--force", image]],
        )
        self.assertFalse(os.path.exists(self.workdir))

    def test_a_capture_leaves_nothing_behind(self):
        self.capture()
        self.assert_nothing_left()

    def test_a_server_that_hangs_leaves_nothing_behind(self):
        def hang(cmd):
            raise subprocess.TimeoutExpired(cmd, 120)

        with self.assertRaises(subprocess.TimeoutExpired):
            self.capture(serve=hang)
        self.assert_nothing_left()

    def test_without_docker_nothing_is_cloned(self):
        for failure in (FileNotFoundError("docker"), subprocess.CalledProcessError(1, "docker", stderr="no daemon")):
            with (
                self.subTest(failure=failure),
                mock.patch.object(capture.subprocess, "run", side_effect=failure) as started,
                self.assertRaises(SystemExit) as stopped,
            ):
                capture.capture("main")
            self.assertIn("Docker is not running", str(stopped.exception))
            self.assertEqual(started.call_count, 1)


class CheckoutTest(unittest.TestCase):
    """A real clone of a local repository, on a branch other than its default."""

    def test_a_capture_writes_only_in_its_checkout(self):
        with tempfile.TemporaryDirectory() as top:
            outside = Path(top, "outside")
            outside.write_text("kept", encoding="utf-8")
            upstream, workdir = os.path.join(top, "upstream"), os.path.join(top, "checkout")

            def git(*args):
                identity = ("-c", "user.name=test", "-c", "user.email=test@example.com")
                subprocess.run(["git", *identity, *args], cwd=upstream, check=True, capture_output=True)

            def start(cmd, **kw):
                if cmd[:2] == ["go", "build"]:
                    Path(cmd[cmd.index("-o") + 1]).write_text("server", encoding="utf-8")

            os.mkdir(upstream)
            # HOME: the developer's own Git settings decide nothing here.
            with mock.patch.dict(os.environ, {"HOME": top}), mock.patch.object(capture, "UPSTREAM", upstream):
                git("init", "--quiet", "--initial-branch=main")
                git("commit", "--quiet", "--allow-empty", "--message=main")
                git("checkout", "--quiet", "-b", "other")
                os.symlink(outside, os.path.join(upstream, "render-mcp-server.bin.tar"))
                git("add", "render-mcp-server.bin.tar")
                git("commit", "--quiet", "--message=other")
                git("checkout", "--quiet", "main")
                capture.checkout("other", workdir)
                with mock.patch.object(capture, "run", start):
                    capture.build_image(workdir, "arm64", "image")

            self.assertEqual(outside.read_text(encoding="utf-8"), "kept")
            self.assertTrue(tarfile.is_tarfile(os.path.join(workdir, "render-mcp-server.bin.tar")))


class NormalizeTest(unittest.TestCase):
    def listed(self, **schema):
        return {"name": "list_services", "inputSchema": dict({"type": "object", "properties": {"mode": {"type": "string"}}}, **schema)}

    def test_an_open_top_level_records_nothing(self):
        # Every tool at b9c331b: the pin stays byte-identical.
        self.assertNotIn("additionalProperties", capture.normalize([self.listed()])[0])

    def test_a_closed_top_level_is_recorded(self):
        # mcp-go's WithStrictInputSchemaDefault or WithSchemaAdditionalProperties (w5/211).
        self.assertIs(capture.normalize([self.listed(additionalProperties=False)])[0]["additionalProperties"], False)


# pkg/service/tools.go's two result shapes #295 and #297 added (b9c331b): a
# map literal in listEnvVars, and a struct declared inside a handler.
TOOLS_GO = """package service

func listEnvVars(serviceRepo *Repo) server.ServerTool {
	return server.ServerTool{
		Handler: func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			respJSON, err := json.Marshal(map[string]any{"serviceId": serviceId, "keys": keys})
			return mcp.NewToolResultText(string(respJSON)), err
		},
	}
}

func listServices(serviceRepo *Repo) server.ServerTool {
	return server.ServerTool{
		Handler: func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if mode == "compact" {
				type compactService struct {
					Id   string             `json:"id"`
					Name string             `json:"name"`
					Type client.ServiceType `json:"type"`
				}
			}
			return nil, nil
		},
	}
}
"""


class ResultShapesTest(unittest.TestCase):
    def test_a_map_literal_result_records_its_keys(self):
        self.assertEqual(capture.map_literal_keys(TOOLS_GO, "listEnvVars"), (["keys", "serviceId"], []))

    def test_a_struct_declared_inside_a_handler_is_found(self):
        self.assertEqual(capture.struct_keys(TOOLS_GO, "compactService"), (["id", "name", "type"], []))

    def test_list_services_records_its_compact_mode(self):
        self.assertEqual(capture.RESULT_FORMS["list_services"]["modes"], {"compact": {"form": "array", "type": "CompactService"}})


if __name__ == "__main__":
    unittest.main()
