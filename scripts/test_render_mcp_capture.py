#!/usr/bin/env python3
"""Unit tests for scripts/render-mcp-capture.py's feature-gated capture (w5/m774).

Network-free: the upstream server is not built. What is under test is how the
capture reads upstream's cmd/features.go and merges each feature's tools/list
into the pin.
"""

import importlib.util
import os
from pathlib import Path
import subprocess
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


class BuildToolchainTest(unittest.TestCase):
    """w6/251: upstream's go.mod moved to go 1.27.5 while setup-go gave 1.27.4
    with GOTOOLCHAIN=local, and the drift job went red without comparing."""

    def test_upstream_is_built_with_the_toolchain_its_go_mod_names(self):
        calls = []

        def fake_run(cmd, **kw):
            calls.append((cmd, kw))
            return subprocess.CompletedProcess(cmd, 0, stdout="0123abc\n", stderr="")

        with (
            mock.patch.dict(os.environ, {"GOTOOLCHAIN": "local"}),
            mock.patch.object(capture, "run", fake_run),
            mock.patch.object(capture, "list_tools", return_value=[]),
            mock.patch.object(capture, "upstream_features", return_value=[]),
        ):
            capture.capture("main")

        builds = [kw for cmd, kw in calls if cmd[:2] == ["go", "build"]]
        self.assertEqual(len(builds), 1)
        self.assertEqual(builds[0].get("env", {}).get("GOTOOLCHAIN"), "auto")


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
