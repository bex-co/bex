/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// loadFor loads env over baseEnv, so a test sets only the knobs it is about.
// A key env sets to "" reads as unset.
func loadFor(t *testing.T, env map[string]string, args ...string) (*Config, []string, error) {
	t.Helper()
	merged := baseEnv()
	maps.Copy(merged, env)
	return loadConfig(func(k string) string { return merged[k] }, time.Now(), append([]string{"api"}, args...))
}

// baseEnv is the least bex-api starts with: its control-plane database plus
// the two values whose absence is itself fatal (CP token, OpenFGA URL).
func baseEnv() map[string]string {
	return map[string]string{
		"BEX_CP_DB_URI":   "postgres://cp",
		"BEX_CP_TOKEN":    "token",
		"BEX_OPENFGA_URL": "http://openfga:8080",
	}
}

func hasWarning(warnings []string, substr string) bool {
	for _, w := range warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, warnings, err := loadFor(t, nil)
	if err != nil {
		t.Fatalf("the base env must load cleanly: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("the base env produced warnings: %v", warnings)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"APIAddr", cfg.APIAddr, ":8090"},
		{"Namespace", cfg.Namespace, "default"},
		{"CPAddr", cfg.CPAddr, ":8091"},
		{"RequireVerifiedInviteEmail", cfg.RequireVerifiedInviteEmail, true},
		{"PublicImageRegistries", cfg.PublicImageRegistries, true},
		{"MaxBodyBytes", cfg.MaxBodyBytes, int64(2097152)},
		{"MaxQueryHours", cfg.MaxQueryHours, 720},
		{"MaxSSEConns", cfg.MaxSSEConns, int64(100)},
		{"MaxSSEConnsPerSubject", cfg.MaxSSEConnsPerSubject, 5},
		{"MaxSSEConnsPerWorkspace", cfg.MaxSSEConnsPerWorkspace, 20},
		{"MCPListenCaps", cfg.MCPListenCaps, core.StreamCaps{Max: 1000, PerSubject: 100, PerWorkspace: 500}},
		{"BlueprintStreamCaps", cfg.BlueprintStreamCaps, core.StreamCaps{Max: 1000, PerSubject: 20, PerWorkspace: 100}},
		{"RateLimitRPM", cfg.RateLimitRPM, 500.0},
		{"DeviceRateRPM", cfg.DeviceRateRPM, 30.0},
		{"WebhookRateRPM", cfg.WebhookRateRPM, 600.0},
		{"DeployHookLookupRPM", cfg.DeployHookLookupRPM, 60.0},
		{"DeployHookLookupBurst", cfg.DeployHookLookupBurst, 10},
		{"AuthFailureRPM", cfg.AuthFailureRPM, 60.0},
		{"AuthMaxInflight", cfg.AuthMaxInflight, 64},
		{"AuthMaxInflightPerCredential", cfg.AuthMaxInflightPerCredential, 64},
		{"AgentSandboxIdleTTL", cfg.AgentSandboxIdleTTL, 5 * time.Minute},
		{"AgentInterruptRetention", cfg.AgentInterruptRetention, 24 * time.Hour},
		{"AgentTurnTimeout", cfg.AgentTurnTimeout, 30 * time.Minute},
		{"AgentTurnIdleTimeout", cfg.AgentTurnIdleTimeout, 30 * time.Minute},
		{"AgentToolCallTimeout", cfg.AgentToolCallTimeout, 2 * time.Hour},
		{"AgentStatusRetryWindow", cfg.AgentStatusRetryWindow, 10 * time.Minute},
		{"AgentMaxLiveSandboxesPerWorkspace", cfg.AgentMaxLiveSandboxesPerWorkspace, 5},
		{"MaxBlueprintGroupings", cfg.MaxBlueprintGroupings, 1000},
		{"ImageCompatibilityWorkspaces (every workspace)", cfg.ImageCompatibilityWorkspaces["*"], true},
		{"PrivateImagePortsDisabled (default on)", cfg.PrivateImagePortsDisabled, false},
		{"MaxEnvGroupsPerWorkspace", cfg.MaxEnvGroupsPerWorkspace, 100},
		{"MaxGitConnectionsPerWorkspace", cfg.MaxGitConnectionsPerWorkspace, 10},
		{"MaxRegistryCredentialsPerWorkspace", cfg.MaxRegistryCredentialsPerWorkspace, 50},
		{"MaxCustomDomainsPerService", cfg.MaxCustomDomainsPerService, 100},
		{"MaxCustomDomainsPerWorkspace", cfg.MaxCustomDomainsPerWorkspace, 500},
		{"SandboxImage (sandbox off)", cfg.SandboxImage, ""},
		{"StripeEnabled", cfg.StripeEnabled, false},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestLoadConfigSandboxGroupLimits pins Render's sandbox numbers as the defaults
// (10 groups a workspace, 10,000 concurrent sandboxes a group, Render's largest
// per-group number since w41/002), no ceiling on the plan's cap on active
// sandboxes across a workspace's groups (w7/069: the plan sets it,
// core.ConcurrentSandboxes), that 0 disables each, and that a bad value falls
// back to the default with a warning instead of lifting the bound (w22/m311).
func TestLoadConfigSandboxGroupLimits(t *testing.T) {
	type limits struct{ groups, concurrency, active int }
	read := func(env map[string]string) (limits, []string) {
		t.Helper()
		cfg, warnings, err := loadFor(t, env)
		if err != nil {
			t.Fatal(err)
		}
		return limits{cfg.SandboxMaxGroupsPerWorkspace, cfg.SandboxMaxGroupConcurrency, cfg.SandboxMaxActivePerWorkspace}, warnings
	}
	if got, warnings := read(nil); got != (limits{10, 10000, 0}) || len(warnings) != 0 {
		t.Errorf("defaults = %+v (warnings %v), want 10 groups, 10000 a group, no ceiling on the plan's active cap", got, warnings)
	}
	set := map[string]string{
		"BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE": "3", "BEX_SANDBOX_MAX_GROUP_CONCURRENCY": "50", "BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE": "20",
	}
	if got, _ := read(set); got != (limits{3, 50, 20}) {
		t.Errorf("configured = %+v, want 3, 50, 20", got)
	}
	off := map[string]string{
		"BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE": "0", "BEX_SANDBOX_MAX_GROUP_CONCURRENCY": "0", "BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE": "0",
	}
	if got, _ := read(off); got != (limits{0, 0, 0}) {
		t.Errorf("0 = %+v, want each bound disabled", got)
	}
	bad := map[string]string{"BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE": "many", "BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE": "-1"}
	if got, warnings := read(bad); got != (limits{10, 10000, 0}) || !hasWarning(warnings, "BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE") || !hasWarning(warnings, "BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE") {
		t.Errorf("bad values = %+v (warnings %v), want the defaults and a warning for each", got, warnings)
	}
}

// TestLoadConfigSandboxSnapshotRegistry: the storage meter's registry reader is
// off unless a well-formed http(s) URL is set, a trailing slash is dropped, the
// controller's layout defaults to snapshots/sandbox, and a malformed URL turns
// sizing off with a warning rather than aiming the meter at it (w22/m313).
func TestLoadConfigSandboxSnapshotRegistry(t *testing.T) {
	read := func(env map[string]string) (*Config, []string) {
		t.Helper()
		cfg, warnings, err := loadFor(t, env)
		if err != nil {
			t.Fatal(err)
		}
		return cfg, warnings
	}
	if cfg, warnings := read(nil); cfg.SandboxSnapshotRegistryURL != "" || cfg.SandboxSnapshotRepoPrefix != "snapshots" ||
		cfg.SandboxSnapshotContainer != "sandbox" || len(warnings) != 0 {
		t.Errorf("defaults = %q %q %q (warnings %v), want off, snapshots, sandbox", cfg.SandboxSnapshotRegistryURL, cfg.SandboxSnapshotRepoPrefix, cfg.SandboxSnapshotContainer, warnings)
	}
	cfg, _ := read(map[string]string{
		"BEX_SANDBOX_SNAPSHOT_REGISTRY_URL": " http://zot.bex-registry.svc:5000/ ", "BEX_SANDBOX_SNAPSHOT_REGISTRY_USER": "meter",
		"BEX_SANDBOX_SNAPSHOT_REGISTRY_PASSWORD": "pw", "BEX_SANDBOX_SNAPSHOT_REPO_PREFIX": "/snaps/", "BEX_SANDBOX_SNAPSHOT_CONTAINER": "main",
	})
	if cfg.SandboxSnapshotRegistryURL != "http://zot.bex-registry.svc:5000" || cfg.SandboxSnapshotRegistryUser != "meter" ||
		cfg.SandboxSnapshotRegistryPassword != "pw" || cfg.SandboxSnapshotRepoPrefix != "snaps" || cfg.SandboxSnapshotContainer != "main" {
		t.Errorf("configured = %+v", cfg)
	}
	// The storage cap is off unless set, as on Render (w4/855); a bad value
	// keeps it off.
	for env, want := range map[string]int{"": 0, "0": 0, "120": 120, "500": 500, "lots": 0} {
		cfg, _ := read(map[string]string{"BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE": env})
		if cfg.SandboxMaxStorageGBPerWorkspace != want {
			t.Errorf("BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE=%q = %d, want %d", env, cfg.SandboxMaxStorageGBPerWorkspace, want)
		}
	}
	gc, _ := read(map[string]string{"BEX_SANDBOX_SNAPSHOT_REGISTRY_GC_USER": "reaper", "BEX_SANDBOX_SNAPSHOT_REGISTRY_GC_PASSWORD": "gc-pw"})
	if gc.SandboxSnapshotRegistryGCUser != "reaper" || gc.SandboxSnapshotRegistryGCPass != "gc-pw" {
		t.Errorf("gc credential = %q/%q", gc.SandboxSnapshotRegistryGCUser, gc.SandboxSnapshotRegistryGCPass)
	}
	// The orphan sweep reports unowned sandbox images unless told to delete
	// them (ADR130 D2); anything else is a warning and a report.
	for env, want := range map[string]sandbox.SandboxSweepMode{"": sandbox.SandboxSweepReport, "report": sandbox.SandboxSweepReport, "delete": sandbox.SandboxSweepDelete, " delete ": sandbox.SandboxSweepDelete, "yes": sandbox.SandboxSweepReport} {
		cfg, warnings := read(map[string]string{"BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES": env})
		if cfg.SandboxOrphanSweepSandboxes != want {
			t.Errorf("BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES=%q = %q, want %q", env, cfg.SandboxOrphanSweepSandboxes, want)
		}
		if warned := hasWarning(warnings, "BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES"); warned != (env == "yes") {
			t.Errorf("BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES=%q warned %v", env, warned)
		}
	}
	// The operator-minted Secret.
	if cfg, _ := read(nil); cfg.SandboxSnapshotRegistrySecret != "" {
		t.Errorf("default Secret = %q, want none", cfg.SandboxSnapshotRegistrySecret)
	}
	if cfg, _ := read(map[string]string{"BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET": "bex-registry/bex-sandbox-registry"}); cfg.SandboxSnapshotRegistrySecret != "bex-registry/bex-sandbox-registry" {
		t.Errorf("configured Secret = %q", cfg.SandboxSnapshotRegistrySecret)
	}
	if cfg, warnings := read(map[string]string{"BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET": "not-a-ref"}); cfg.SandboxSnapshotRegistrySecret != "" || !hasWarning(warnings, "BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET") {
		t.Errorf("a malformed ref = %q (warnings %v), want it dropped with a warning", cfg.SandboxSnapshotRegistrySecret, warnings)
	}
	for _, bad := range []string{"zot.bex-registry.svc:5000", "ftp://zot:5000", "http://"} {
		cfg, warnings := read(map[string]string{"BEX_SANDBOX_SNAPSHOT_REGISTRY_URL": bad})
		if cfg.SandboxSnapshotRegistryURL != "" || !hasWarning(warnings, "BEX_SANDBOX_SNAPSHOT_REGISTRY_URL") {
			t.Errorf("url %q = %q (warnings %v), want sizing off and a warning", bad, cfg.SandboxSnapshotRegistryURL, warnings)
		}
	}
}

// TestLoadConfigFatalKnobs pins the "fatal" policy: each previously
// log.Fatalf'd parse is now a collected error, raised before any side effect.
func TestLoadConfigFatalKnobs(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{"revalidate interval", map[string]string{"BEX_LOG_STREAM_REVALIDATE_INTERVAL": "bogus"}, "bad BEX_LOG_STREAM_REVALIDATE_INTERVAL"},
		{"trusted proxies", map[string]string{"BEX_TRUSTED_PROXY_CIDRS": "not-a-cidr"}, "bad BEX_TRUSTED_PROXY_CIDRS"},
		{"rate limit", map[string]string{"BEX_RATE_LIMIT": "abc"}, `bad BEX_RATE_LIMIT "abc"`},
		{"device rate limit", map[string]string{"BEX_DEVICE_RATE_LIMIT": "abc"}, "bad BEX_DEVICE_RATE_LIMIT"},
		{"auth max inflight", map[string]string{"BEX_AUTH_MAX_INFLIGHT": "many"}, "bad BEX_AUTH_MAX_INFLIGHT"},
		{"auth max inflight per credential", map[string]string{"BEX_AUTH_MAX_INFLIGHT_PER_CREDENTIAL": "many"}, "bad BEX_AUTH_MAX_INFLIGHT_PER_CREDENTIAL"},
		{"payment method mode", map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": "maybe"}, "BEX_REQUIRE_PAYMENT_METHOD must be 1"},
		{"cp resync", map[string]string{"BEX_CP_RESYNC": "soon"}, "bad BEX_CP_RESYNC"},
		{"cp identity", map[string]string{"BEX_CP_IDENTITY": "not a label!"}, "not a valid Kubernetes label value"},
		{"cp prune paused", map[string]string{"BEX_CP_PRUNE_PAUSED": "yes"}, `BEX_CP_PRUNE_PAUSED: "yes" is not true or false`},
		{"webhook backoff", map[string]string{"BEX_WEBHOOK_BACKOFF": "bogus"}, ""},
		{"stripe epoch", map[string]string{"BEX_STRIPE_SECRET_KEY": "sk_test_x", "BEX_STRIPE_EPOCH": "yesterday"}, "bad BEX_STRIPE_EPOCH"},
		{"stripe settled export", map[string]string{"BEX_STRIPE_SECRET_KEY": "sk_test_x", "BEX_STRIPE_EXPORT_SETTLED": "yes"}, "BEX_STRIPE_EXPORT_SETTLED \"yes\" must be off, shadow or on"},
		{"stripe grace floor", map[string]string{
			"BEX_STRIPE_SECRET_KEY":      "sk_test_x",
			"BEX_STRIPE_DUNNING_ENABLED": "1",
			"BEX_STRIPE_GRACE_PERIOD":    "10s",
		}, "BEX_STRIPE_GRACE_PERIOD must be a duration >= 1m"},
		{"model proxy url", map[string]string{
			"BEX_OPENSANDBOX_URL":       "http://sandbox",
			"BEX_AGENT_MODEL_PROXY_URL": "not a url at all\x7f",
		}, "bad BEX_AGENT_MODEL_PROXY_URL"},
		// ADR090: the dev-only model route never starts on a production control
		// plane (BEX_CP_IDENTITY unset or "production").
		{"dev model route on production", map[string]string{"BEX_AGENT_DEV_MODEL_ROUTE": "openrouter"}, "dev-only"},
		{"dev model route on explicit production", map[string]string{"BEX_AGENT_DEV_MODEL_ROUTE": "openrouter", "BEX_CP_IDENTITY": "production"}, "dev-only"},
		{"unknown dev model route", map[string]string{"BEX_AGENT_DEV_MODEL_ROUTE": "anthropic", "BEX_CP_IDENTITY": "dev-10"}, "not supported"},
		{"agent attachments with half a credential", map[string]string{
			"BEX_AGENT_ATTACHMENTS_S3_ENDPOINT":   "https://s3.example",
			"BEX_AGENT_ATTACHMENTS_S3_BUCKET":     "bex-agent-attachments",
			"BEX_AGENT_ATTACHMENTS_S3_ACCESS_KEY": "AKIAEXAMPLE",
		}, "also set BEX_AGENT_ATTACHMENTS_S3_SECRET_KEY"},
		{"agent attachments credential without a bucket", map[string]string{
			"BEX_AGENT_ATTACHMENTS_S3_ACCESS_KEY": "AKIAEXAMPLE",
			"BEX_AGENT_ATTACHMENTS_S3_SECRET_KEY": "secret",
		}, "also set BEX_AGENT_ATTACHMENTS_S3_BUCKET, BEX_AGENT_ATTACHMENTS_S3_ENDPOINT"},
		{"slack secret without the client id", map[string]string{
			"BEX_SLACK_CLIENT_SECRET": "secret",
		}, "BEX_SLACK_CLIENT_SECRET is set without BEX_SLACK_CLIENT_ID"},
		{"object storage access key without the secret", map[string]string{
			"BEX_OBJECT_STORAGE_ACCESS_KEY": "AKIAEXAMPLE",
		}, "object storage is partly configured; also set BEX_OBJECT_STORAGE_SECRET_KEY"},
		{"object storage secret without the access key", map[string]string{
			"BEX_OBJECT_STORAGE_SECRET_KEY": "secret",
		}, "object storage is partly configured; also set BEX_OBJECT_STORAGE_ACCESS_KEY"},
		{"model proxy port", map[string]string{
			"BEX_OPENSANDBOX_URL":       "http://sandbox",
			"BEX_AGENT_MODEL_PROXY_URL": "http://gw:0",
		}, `bad BEX_AGENT_MODEL_PROXY_URL port "0"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := loadFor(t, tc.env)
			if err == nil {
				t.Fatalf("wanted an error for %v", tc.env)
			}
			if tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

// TestLoadConfigSettingsWithoutCredentials pins that the settings the manifests
// carry in every installation turn nothing on by themselves: bex-api starts
// before an installation's credentials are in its Secrets, with the feature off.
func TestLoadConfigSettingsWithoutCredentials(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_SLACK_CLIENT_ID":               "1234.5678",
		"BEX_WEBPUSH_SUBSCRIBER":            "https://bex.example",
		"BEX_AGENT_ATTACHMENTS_S3_ENDPOINT": "https://s3.example",
		"BEX_AGENT_ATTACHMENTS_S3_BUCKET":   "bex-agent-attachments",
		"BEX_AGENT_ATTACHMENTS_S3_REGION":   "eu-central-2",
		"BEX_DISK_SNAPSHOT_ENDPOINT":        "https://s3.example",
		"BEX_DISK_SNAPSHOT_BUCKET":          "bex-disk-snapshots",
		"BEX_DISK_SNAPSHOT_REGION":          "eu-central-2",
		"BEX_DISK_SNAPSHOT_PREFIX":          "disks",
		"BEX_GITHUB_APP_ID":                 "1",
		"BEX_GITHUB_APP_SLUG":               "bex-example",
		"BEX_GITHUB_APP_CLIENT_ID":          "Iv1.example",
		"BEX_STRIPE_EPOCH":                  "2026-07-01T00:00:00Z",
		"BEX_STRIPE_DUNNING_ENABLED":        "0",
	})
	if err != nil {
		t.Fatalf("settings without credentials must not stop startup: %v", err)
	}
	if cfg.AgentAttachments.Configured() {
		t.Error("agent attachments are configured without a credential")
	}
	if lister := apps.NewS3DiskSnapshotLister(cfg.DiskSnapshot); lister != nil {
		t.Error("disk snapshots are listed without a credential")
	}
	if _, webPush := newPushTransports(cfg); webPush != nil {
		t.Error("web push is on without a key pair")
	}
	if cfg.StripeEnabled {
		t.Error("Stripe is enabled without a key")
	}
}

// TestLoadConfigCollectsEveryProblem pins the crashloop fix's ergonomics: one
// failed start reports the complete fix list, not just the first bad knob.
func TestLoadConfigCollectsEveryProblem(t *testing.T) {
	_, _, err := loadFor(t, map[string]string{
		"BEX_RATE_LIMIT":        "abc",
		"BEX_AUTH_MAX_INFLIGHT": "many",
	})
	if err == nil {
		t.Fatal("wanted an error")
	}
	for _, want := range []string{"BEX_RATE_LIMIT", "BEX_AUTH_MAX_INFLIGHT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("collected error %v is missing %s", err, want)
		}
	}
}

func TestLoadConfigAuthzFailClosed(t *testing.T) {
	// The database without OpenFGA: refuse to start (w1/m53 + w1/m65 F16).
	env := map[string]string{"BEX_OPENFGA_URL": ""}
	if _, _, err := loadFor(t, env); err == nil ||
		!strings.Contains(err.Error(), "Refusing to start a multi-tenant API") {
		t.Fatalf("FGA-off must fail closed, got %v", err)
	}

	// The documented local-dev override downgrades it to a loud warning.
	env["BEX_ALLOW_INSECURE_AUTHZ"] = "1"
	_, warnings, err := loadFor(t, env)
	if err != nil {
		t.Fatalf("insecure-authz override still errored: %v", err)
	}
	if !hasWarning(warnings, "FAIL-OPEN") {
		t.Fatalf("override must warn loudly, warnings = %v", warnings)
	}

	// Healthy: FGA wired, no error, no fail-open warning.
	if _, warnings, err := loadFor(t, nil); err != nil || hasWarning(warnings, "FAIL-OPEN") {
		t.Fatalf("healthy env: err=%v warnings=%v", err, warnings)
	}
}

func TestLoadConfigCPTokenFailClosed(t *testing.T) {
	env := map[string]string{"BEX_CP_TOKEN": ""}
	if _, _, err := loadFor(t, env); err == nil ||
		!strings.Contains(err.Error(), "BEX_CP_TOKEN is required") {
		t.Fatalf("empty CP token must fail closed, got %v", err)
	}
	env["BEX_CP_INSECURE"] = "1"
	if _, _, err := loadFor(t, env); err != nil {
		t.Fatalf("BEX_CP_INSECURE=1 override still errored: %v", err)
	}
}

// A stopped turn's disk is kept for BEX_AGENT_INTERRUPT_RETENTION (ADR047
// D12): 24h by default, 0 keeps nothing, and no value reaches Devin's 14 days.
func TestLoadConfigInterruptRetention(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    time.Duration
		warning bool
	}{
		{"", 24 * time.Hour, false},
		{"48h", 48 * time.Hour, false},
		{"0", 0, false},
		{"720h", agentsessions.MaxRetentionTTL, true},
		{"soon", 24 * time.Hour, true},
		{"-1h", 24 * time.Hour, true},
	} {
		cfg, warnings, err := loadFor(t, map[string]string{"BEX_AGENT_INTERRUPT_RETENTION": tc.value})
		if err != nil {
			t.Fatalf("%q: %v", tc.value, err)
		}
		if cfg.AgentInterruptRetention != tc.want {
			t.Errorf("BEX_AGENT_INTERRUPT_RETENTION=%q = %v, want %v", tc.value, cfg.AgentInterruptRetention, tc.want)
		}
		if got := hasWarning(warnings, "BEX_AGENT_INTERRUPT_RETENTION"); got != tc.warning {
			t.Errorf("BEX_AGENT_INTERRUPT_RETENTION=%q warned = %v, want %v (%v)", tc.value, got, tc.warning, warnings)
		}
	}
	if agentsessions.MaxRetentionTTL >= 14*24*time.Hour {
		t.Errorf("the cap %v is not shorter than Devin's 14 days", agentsessions.MaxRetentionTTL)
	}
}

// TestLoadConfigWarnKnobs pins the "warn" policy: a set-but-invalid tuning
// knob keeps its default and surfaces one startup warning.
func TestLoadConfigWarnKnobs(t *testing.T) {
	cfg, warnings, err := loadFor(t, map[string]string{
		"BEX_AGENT_SANDBOX_IDLE_TTL":       "-5m",
		"BEX_MAX_ENV_GROUPS_PER_WORKSPACE": "-1",
	})
	if err != nil {
		t.Fatalf("warn-policy knobs must not be fatal: %v", err)
	}
	if cfg.AgentSandboxIdleTTL != 5*time.Minute {
		t.Errorf("AgentSandboxIdleTTL = %v, want the 5m default kept", cfg.AgentSandboxIdleTTL)
	}
	if cfg.MaxEnvGroupsPerWorkspace != 100 {
		t.Errorf("MaxEnvGroupsPerWorkspace = %d, want the 100 default kept", cfg.MaxEnvGroupsPerWorkspace)
	}
	if !hasWarning(warnings, "BEX_AGENT_SANDBOX_IDLE_TTL") || !hasWarning(warnings, "BEX_MAX_ENV_GROUPS_PER_WORKSPACE") {
		t.Errorf("warnings missing knob names: %v", warnings)
	}

	// An invalid usage retention warns and keeps the default.
	cfg, warnings, err = loadFor(t, map[string]string{"BEX_USAGE_RETENTION_MONTHS": "0"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.UsageRetentionSet {
		t.Error("invalid retention must not set UsageRetentionSet")
	}
	if !hasWarning(warnings, "BEX_USAGE_RETENTION_MONTHS") {
		t.Errorf("warnings = %v", warnings)
	}

	// A malformed threshold that suspends services is said aloud, and leaves
	// the 10 GiB default (w5/m777).
	cfg, warnings, err = loadFor(t, map[string]string{"BEX_FREE_HIGH_EGRESS_BYTES": "10GiB"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.FreeHighEgressBytes != 0 || !hasWarning(warnings, "BEX_FREE_HIGH_EGRESS_BYTES") {
		t.Errorf("FreeHighEgressBytes = %d, warnings = %v; want 0 (the default) and a warning", cfg.FreeHighEgressBytes, warnings)
	}
	cfg, _, err = loadFor(t, map[string]string{"BEX_FREE_HIGH_EGRESS_BYTES": "1048576"})
	if err != nil || cfg.FreeHighEgressBytes != 1<<20 {
		t.Errorf("FreeHighEgressBytes = %d, %v; want 1048576", cfg.FreeHighEgressBytes, err)
	}

	// A held stream's cap is tuned, never turned off.
	cfg, warnings, err = loadFor(t, map[string]string{
		"BEX_MAX_MCP_STREAMS":                     "2000",
		"BEX_MAX_MCP_STREAMS_PER_SUBJECT":         "0",
		"BEX_MAX_BLUEPRINT_STREAMS_PER_SUBJECT":   "30",
		"BEX_MAX_BLUEPRINT_STREAMS_PER_WORKSPACE": "many",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (core.StreamCaps{Max: 2000, PerSubject: 100, PerWorkspace: 500}); cfg.MCPListenCaps != want {
		t.Errorf("MCPListenCaps = %+v, want %+v", cfg.MCPListenCaps, want)
	}
	if want := (core.StreamCaps{Max: 1000, PerSubject: 30, PerWorkspace: 100}); cfg.BlueprintStreamCaps != want {
		t.Errorf("BlueprintStreamCaps = %+v, want %+v", cfg.BlueprintStreamCaps, want)
	}
	if !hasWarning(warnings, "BEX_MAX_MCP_STREAMS_PER_SUBJECT") || !hasWarning(warnings, "BEX_MAX_BLUEPRINT_STREAMS_PER_WORKSPACE") {
		t.Errorf("warnings missing knob names: %v", warnings)
	}
}

// TestLoadConfigQuietKnobs pins the "quiet" policy: malformed becomes the
// documented sentinel (0) with no error and no warning.
func TestLoadConfigQuietKnobs(t *testing.T) {
	cfg, warnings, err := loadFor(t, map[string]string{"BEX_MAX_BODY_BYTES": "huge"})
	if err != nil || len(warnings) != 0 {
		t.Fatalf("quiet knob must stay quiet: err=%v warnings=%v", err, warnings)
	}
	if cfg.MaxBodyBytes != 0 {
		t.Errorf("MaxBodyBytes = %d, want the 0 sentinel", cfg.MaxBodyBytes)
	}
}

func TestLoadConfigOAuthAudienceWarning(t *testing.T) {
	_, warnings, err := loadFor(t, map[string]string{"BEX_OAUTH_RESOURCE": "https://api.bex.co"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hasWarning(warnings, "BEX_OAUTH_REQUIRE_AUDIENCE is off") {
		t.Fatalf("codex-F6 warning missing: %v", warnings)
	}
	_, warnings, err = loadFor(t, map[string]string{
		"BEX_OAUTH_RESOURCE":         "https://api.bex.co",
		"BEX_OAUTH_REQUIRE_AUDIENCE": "1",
	})
	if err != nil || hasWarning(warnings, "BEX_OAUTH_REQUIRE_AUDIENCE is off") {
		t.Fatalf("audience on must not warn: err=%v warnings=%v", err, warnings)
	}
}

func TestLoadConfigPlatformClientRegistry(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_OAUTH_PLATFORM_CLIENTS": " render-cli, bex-mobile, ,render-cli ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Join(cfg.OAuthPlatformClients, ","); got != "render-cli,bex-mobile,render-cli" {
		t.Errorf("OAuthPlatformClients = %q, want trimmed non-empty IDs", got)
	}
}

// TestLoadConfigRefusesWhatItCannotRun pins bex-api to one way to run
// (w22/m1227): the server, or a one-shot command. The removed stdio MCP
// server, by argument or by variable, and any other argument are refused
// before anything starts, with what to do instead.
func TestLoadConfigRefusesWhatItCannotRun(t *testing.T) {
	load := func(env map[string]string, args ...string) error {
		t.Helper()
		_, _, err := loadFor(t, env, args...)
		return err
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		args []string
		want []string
	}{
		"mcp-stdio":                       {args: []string{"mcp-stdio"}, want: []string{"`api mcp-stdio` is gone", "/mcp endpoint over HTTP"}},
		"mcp-stdio with its toolset flag": {args: []string{"mcp-stdio", "--toolset", "cloud-agents"}, want: []string{"`api mcp-stdio` is gone", "/mcp endpoint over HTTP"}},
		"BEX_MCP_STDIO":                   {env: map[string]string{"BEX_MCP_STDIO": "1"}, want: []string{"BEX_MCP_STDIO is set", "unset it", "/mcp endpoint over HTTP"}},
		"BEX_MCP_STDIO=0":                 {env: map[string]string{"BEX_MCP_STDIO": "0"}, want: []string{"BEX_MCP_STDIO is set"}},
		"an unknown argument":             {args: []string{"nonsense"}, want: []string{`unknown command "nonsense"`, "with no argument to serve", platformRebuildCommand}},
		"a flag":                          {args: []string{"--help"}, want: []string{`unknown command "--help"`}},
	} {
		t.Run(name, func(t *testing.T) {
			err := load(tc.env, tc.args...)
			if err == nil {
				t.Fatal("loaded; want a refusal")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal %q does not say %q", err, want)
				}
			}
		})
	}
	if err := load(nil); err != nil {
		t.Fatalf("no argument (serve): %v", err)
	}
	if len(oneShotCommands) != 8 {
		t.Errorf("%d one-shot commands, want the 8 operators run in the pod", len(oneShotCommands))
	}
	for name := range oneShotCommands {
		if err := load(nil, name, "--any", "arguments"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestLoadConfigStripeStaysInert pins the gate ordering: with no runtime key,
// stale malformed BEX_STRIPE_* values must not fail startup.
func TestLoadConfigStripeStaysInert(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_STRIPE_EPOCH":           "garbage",
		"BEX_STRIPE_GRACE_PERIOD":    "1s",
		"BEX_STRIPE_DUNNING_ENABLED": "1",
	})
	if err != nil {
		t.Fatalf("keyless Stripe env must stay inert: %v", err)
	}
	if cfg.StripeEnabled {
		t.Fatal("StripeEnabled without a secret key")
	}
}

func TestLoadConfigVerifiedInviteEmail(t *testing.T) {
	for raw, want := range map[string]bool{"": true, "1": true, "yes": true, "0": false, "false": false, "FALSE": false} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_REQUIRE_VERIFIED_INVITE_EMAIL": raw})
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if cfg.RequireVerifiedInviteEmail != want {
			t.Errorf("RequireVerifiedInviteEmail(%q) = %v, want %v", raw, cfg.RequireVerifiedInviteEmail, want)
		}
	}
}

// TestLoadConfigVerifiedEmail: the w2/m168 gate is secure by default; only an
// explicit 0/false turns it off.
func TestLoadConfigVerifiedEmail(t *testing.T) {
	for raw, want := range map[string]bool{"": true, "1": true, "0": false, "false": false, "FALSE": false} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_REQUIRE_VERIFIED_EMAIL": raw})
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if cfg.RequireVerifiedEmail != want {
			t.Errorf("RequireVerifiedEmail(%q) = %v, want %v", raw, cfg.RequireVerifiedEmail, want)
		}
	}
}

// TestLoadConfigOpsWorkspacePin covers the ADR088 §4 pin: both vars set arms
// the verb; exactly one set warns loudly and stays disabled. Both-unset
// defaults ride TestLoadConfigDefaults' zero-warning gate.
func TestLoadConfigOpsWorkspacePin(t *testing.T) {
	cfg, warnings, err := loadFor(t, map[string]string{
		"BEX_OPS_WORKSPACE":  "tea-ops",
		"BEX_OPS_ROLE_TOKEN": "s3cret",
	})
	if err != nil || len(warnings) != 0 {
		t.Fatalf("both set: err=%v warnings=%v", err, warnings)
	}
	if cfg.OpsWorkspace != "tea-ops" || cfg.OpsRoleToken != "s3cret" {
		t.Fatalf("ops pin = %q/%q", cfg.OpsWorkspace, cfg.OpsRoleToken)
	}

	for _, env := range []map[string]string{
		{"BEX_OPS_WORKSPACE": "tea-ops"},
		{"BEX_OPS_ROLE_TOKEN": "s3cret"},
	} {
		_, warnings, err := loadFor(t, env)
		if err != nil {
			t.Fatalf("partial pin must not be fatal: %v", err)
		}
		if !hasWarning(warnings, "BEX_OPS_WORKSPACE/BEX_OPS_ROLE_TOKEN") {
			t.Fatalf("partial pin: want the loud disabled warning, got %v", warnings)
		}
	}
}

// BEX_PRIVATE_IMAGE_PORTS is the w6/m148 rollback switch: on by default, and a
// typo refuses startup instead of silently flipping the creation default.
func TestLoadConfigPrivateImagePorts(t *testing.T) {
	for value, disabled := range map[string]bool{"": false, "on": false, " off ": true, "off": true} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_PRIVATE_IMAGE_PORTS": value})
		if err != nil || cfg.PrivateImagePortsDisabled != disabled {
			t.Errorf("%q: disabled=%t err=%v, want disabled=%t", value, cfg.PrivateImagePortsDisabled, err, disabled)
		}
	}
	for _, bad := range []string{"1", "true", "false", "OFF", "disabled"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_PRIVATE_IMAGE_PORTS": bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_PRIVATE_IMAGE_PORTS") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

// BEX_OUTBOUND_IPS is the published egress set (ADR125 D2): unset reads the
// tenant nodes, and an entry that is not one public address refuses startup,
// because an allowlist built from a wrong answer refuses the customer's traffic.
func TestLoadConfigOutboundIPs(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.OutboundIPs != nil {
		t.Fatalf("unset: OutboundIPs=%v err=%v, want nil", cfg.OutboundIPs, err)
	}
	cfg, _, err = loadFor(t, map[string]string{"BEX_OUTBOUND_IPS": " 198.51.100.7/32, 203.0.113.9 ,,203.0.113.9/32"})
	if err != nil || !slices.Equal(cfg.OutboundIPs, []string{"198.51.100.7/32", "203.0.113.9/32"}) {
		t.Fatalf("OutboundIPs=%v err=%v, want the sorted, deduplicated /32s", cfg.OutboundIPs, err)
	}
	for _, bad := range []string{"203.0.113", "203.0.113.0/24", "10.0.0.5", "192.168.1.1/32", "127.0.0.1", "169.254.169.254", "0.0.0.0", "fe80::1%eth0", "srv-abc"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_OUTBOUND_IPS": "198.51.100.7," + bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_OUTBOUND_IPS") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

// BEX_MCP_EGRESS_IPS is Render's MCP_EGRESS_IPS (w37/m944): unset leaves the
// addresses unknown, a list is kept in order, and anything but distinct plain
// addresses refuses startup, as Render's server refuses to start.
func TestLoadConfigMCPEgressIPs(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.MCPEgressIPs != nil {
		t.Fatalf("unset: MCPEgressIPs=%v err=%v, want nil", cfg.MCPEgressIPs, err)
	}
	cfg, _, err = loadFor(t, map[string]string{"BEX_MCP_EGRESS_IPS": " 203.0.113.7, 2001:db8::7 "})
	if err != nil || !slices.Equal(cfg.MCPEgressIPs, []netip.Addr{netip.MustParseAddr("203.0.113.7"), netip.MustParseAddr("2001:db8::7")}) {
		t.Fatalf("MCPEgressIPs=%v err=%v, want both addresses in order", cfg.MCPEgressIPs, err)
	}
	for _, bad := range []string{"203.0.113.7,203.0.113.7", "203.0.113.0/24", "203.0.113.7,", "::ffff:203.0.113.7", "mcp.bex.co"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_MCP_EGRESS_IPS": bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_MCP_EGRESS_IPS") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

// BEX_EDGE_IPV4 is the committed address an apex domain's A-record fallback
// names (w4/740): unset shows none, and a value that is not one public IPv4
// refuses startup, because a tenant keeps the record it is given.
func TestLoadConfigEdgeIPv4(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.EdgeIPv4 != "" {
		t.Fatalf("unset: EdgeIPv4=%q err=%v, want empty", cfg.EdgeIPv4, err)
	}
	// The valid fixture is a genuinely public address (Render's 216.24.57.1,
	// the commit's canonical example): documentation ranges like TEST-NET-3
	// are not publicly routable, so the gate refuses them below.
	cfg, _, err = loadFor(t, map[string]string{"BEX_EDGE_IPV4": " 216.24.57.1 "})
	if err != nil || cfg.EdgeIPv4 != "216.24.57.1" {
		t.Fatalf("EdgeIPv4=%q err=%v, want 216.24.57.1", cfg.EdgeIPv4, err)
	}
	// Beyond the unparsable and the RFC 1918/loopback/link-local families,
	// the IANA special-purpose ranges netutil.UnsafeOriginIP denies are not
	// publicly routable either: a committed CGNAT, documentation,
	// benchmarking or reserved address would hand every apex tenant a record
	// nothing serves on.
	for _, bad := range []string{"203.0.113", "203.0.113.10/32", "203.0.113.10,198.51.100.7", "2001:db8::1", "::ffff:203.0.113.10",
		"10.0.0.5", "192.168.1.1", "127.0.0.1", "169.254.169.254", "0.0.0.0", "255.255.255.255", "edge.onbex.co",
		"100.64.0.1", "100.127.255.255", "192.0.2.1", "198.51.100.7", "203.0.113.10", "198.18.0.1", "192.0.0.170", "240.0.0.1"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_EDGE_IPV4": bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_EDGE_IPV4") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

func TestLoadConfigImageCompatibilityWorkspaces(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_IMAGE_COMPATIBILITY_WORKSPACES": " tea-d98210cbbpdc73dcrkvg , ,tea-daif693dqjvc73e7as3g",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ImageCompatibilityWorkspaces) != 2 || !cfg.ImageCompatibilityWorkspaces["tea-d98210cbbpdc73dcrkvg"] ||
		!cfg.ImageCompatibilityWorkspaces["tea-daif693dqjvc73e7as3g"] {
		t.Fatalf("workspaces = %v", cfg.ImageCompatibilityWorkspaces)
	}
	if cfg, _, err = loadFor(t, map[string]string{"BEX_IMAGE_COMPATIBILITY_WORKSPACES": "*"}); err != nil || !cfg.ImageCompatibilityWorkspaces["*"] {
		t.Fatalf("wildcard: %v %v", cfg.ImageCompatibilityWorkspaces, err)
	}
	// "off" is the only spelling of the strict policy; it is not a list entry.
	if cfg, _, err = loadFor(t, map[string]string{"BEX_IMAGE_COMPATIBILITY_WORKSPACES": " off "}); err != nil || cfg.ImageCompatibilityWorkspaces != nil {
		t.Fatalf("off: %v %v", cfg.ImageCompatibilityWorkspaces, err)
	}
	// The retired boolean spelling and non-workspace ids must refuse startup
	// rather than silently admitting no workspace (or the wrong one).
	for _, bad := range []string{"1", "srv-d98210cbbpdc73dcrkvg", "tea-ops", "off,tea-d98210cbbpdc73dcrkvg"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_IMAGE_COMPATIBILITY_WORKSPACES": bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_IMAGE_COMPATIBILITY_WORKSPACES") {
			t.Errorf("%q: err = %v, want a startup refusal", bad, err)
		}
	}
}

// BEX_AGENT_EGRESS_PROXY_URL's port is the hop the full-posture session policy
// opens, so a malformed origin must refuse startup rather than render a
// policy and a sandbox HTTPS_PROXY that disagree.
func TestEgressProxyPort(t *testing.T) {
	cases := []struct {
		raw     string
		want    uint16
		wantErr bool
	}{
		{"", 8085, false},
		{"http://gateway", 80, false},
		{"http://gateway:9085", 9085, false},
		{"http://gateway:9085/", 9085, false},
		{"https://gateway:9085", 0, true},
		{"http://user:pass@gateway:9085", 0, true},
		{"http://gateway:9085/proxy", 0, true},
		{"http://gateway:0", 0, true},
		{"http://:9085", 0, true},
	}
	for _, tc := range cases {
		got, err := egressProxyPort(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("egressProxyPort(%q) err = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("egressProxyPort(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestModelProxyPort(t *testing.T) {
	cases := []struct {
		raw     string
		want    uint16
		wantErr bool
	}{
		{"", 0, false},
		{"http://gateway", 8084, false},
		{"http://gateway:9000", 9000, false},
		{"http://gateway:0", 0, true},
		{"http://gateway:notaport", 0, true},
	}
	for _, tc := range cases {
		got, err := modelProxyPort(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("modelProxyPort(%q) err = %v, wantErr %v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("modelProxyPort(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}

func TestRouterConfiguration(t *testing.T) {
	for _, endpoint := range []string{"https://router.example/graphql", "http://router.internal/graphql"} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_ROUTER_URL": endpoint, "BEX_ROUTER_ASSERTION_SECRET": strings.Repeat("s", 32)})
		if err != nil || cfg.RouterURL != endpoint {
			t.Fatalf("valid Router configuration rejected: %v", err)
		}
	}
	for _, env := range []map[string]string{
		{"BEX_ROUTER_URL": "https://router.example/graphql"},
		{"BEX_ROUTER_URL": "file:///private/router", "BEX_ROUTER_ASSERTION_SECRET": strings.Repeat("s", 32)},
		{"BEX_ROUTER_URL": "https://user:password@router.example/graphql", "BEX_ROUTER_ASSERTION_SECRET": strings.Repeat("s", 32)},
	} {
		if _, _, err := loadFor(t, env); err == nil {
			t.Fatal("invalid Router configuration accepted")
		}
	}
}

// BEX_RESERVED_DOMAINS (w5/m121) lists zones, normalized like a custom
// domain; a malformed entry refuses to start rather than reserve nothing.
func TestLoadConfigReservedDomains(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_RESERVED_DOMAINS": " Bex.Acme.com. , ,ops.acme.com"})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if got := strings.Join(cfg.ReservedDomains, ","); got != "bex.acme.com,ops.acme.com" {
		t.Fatalf("ReservedDomains = %q, want bex.acme.com,ops.acme.com", got)
	}
	for _, bad := range []string{"bad_zone", "https://bex.acme.com", "localhost", "*.acme.com"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_RESERVED_DOMAINS": bad}); err == nil || !strings.Contains(err.Error(), "BEX_RESERVED_DOMAINS") {
			t.Errorf("BEX_RESERVED_DOMAINS=%q = %v, want a startup error naming it", bad, err)
		}
	}
}

// BEX_ACME_DELEGATION_ZONE (w4/m326) is one concrete zone, normalized like a
// custom domain; a malformed one refuses to start. Unset leaves wildcard
// custom domains refused.
func TestLoadConfigACMEDelegationZone(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_ACME_DELEGATION_ZONE": " ACME.Bexdns.example. "})
	if err != nil || cfg.ACMEDelegationZone != "acme.bexdns.example" {
		t.Fatalf("ACMEDelegationZone = %q, %v", cfg.ACMEDelegationZone, err)
	}
	if cfg, _, err := loadFor(t, map[string]string{}); err != nil || cfg.ACMEDelegationZone != "" {
		t.Fatalf("unset ACMEDelegationZone = %q, %v", cfg.ACMEDelegationZone, err)
	}
	for _, bad := range []string{"bad_zone", "*.bexdns.example", "localhost"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_ACME_DELEGATION_ZONE": bad}); err == nil || !strings.Contains(err.Error(), "BEX_ACME_DELEGATION_ZONE") {
			t.Errorf("BEX_ACME_DELEGATION_ZONE=%q = %v, want a startup error naming it", bad, err)
		}
	}
}

// BEX_CP_PRUNE_PAUSED (w10/m778) is off unless set to exactly "true"; a typo
// refuses startup (the table above) rather than leaving the prunes running
// mid-restore.
func TestLoadConfigPrunePaused(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", false}, {"false", false}, {"true", true}, {" true ", true}} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_CP_PRUNE_PAUSED": tc.value})
		if err != nil {
			t.Fatalf("%q: %v", tc.value, err)
		}
		if cfg.CPPrunePaused != tc.want {
			t.Errorf("BEX_CP_PRUNE_PAUSED=%q: paused=%v, want %v", tc.value, cfg.CPPrunePaused, tc.want)
		}
	}
}

// BEX_SANDBOX_POD_SECURITY (w9/m1116) names the level sandbox namespaces
// enforce; any other value refuses startup rather than relabel every sandbox
// namespace with a level the namespace admission policy refuses.
func TestLoadConfigSandboxPodSecurity(t *testing.T) {
	for _, value := range []string{"", "baseline", "privileged"} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_SANDBOX_POD_SECURITY": value})
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if cfg.SandboxPodSecurity != value {
			t.Errorf("BEX_SANDBOX_POD_SECURITY=%q: SandboxPodSecurity=%q", value, cfg.SandboxPodSecurity)
		}
	}
	for _, bad := range []string{"restricted", "Privileged", "privileged "} {
		if _, _, err := loadFor(t, map[string]string{"BEX_SANDBOX_POD_SECURITY": bad}); err == nil ||
			!strings.Contains(err.Error(), "BEX_SANDBOX_POD_SECURITY") {
			t.Errorf("BEX_SANDBOX_POD_SECURITY=%q = %v, want a startup error naming it", bad, err)
		}
	}
}

// TestLoadConfigDevModelRouteOnDevControlPlane: a dev-N identity admits the
// route, defaulting the model to the pinned DeepSeek flash id.
func TestLoadConfigDevModelRouteOnDevControlPlane(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_AGENT_DEV_MODEL_ROUTE": "openrouter", "BEX_CP_IDENTITY": "dev-10"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentDevModelRoute != "openrouter" || cfg.AgentDevModel != "" {
		t.Fatalf("dev route config = %q / %q", cfg.AgentDevModelRoute, cfg.AgentDevModel)
	}
}

// TestLoadConfigPlatformModelRoute pins the platform model route's startup
// contract (ADR090): route + key enable it for every workspace on a
// production control plane; a malformed route or model refuses startup; a
// missing key only disables the route with a loud warning (the Secret is
// optional, so bex-api must not crash-loop), and the key's value never
// appears in any message.
func TestLoadConfigPlatformModelRoute(t *testing.T) {
	const key = "sk-or-v1-PLATFORM-SECRET"
	base := func(extra map[string]string) map[string]string {
		env := map[string]string{
			"BEX_AGENT_PLATFORM_MODEL_ROUTE": "openrouter",
			"BEX_AGENT_PLATFORM_MODEL_KEY":   key,
		}
		maps.Copy(env, extra)
		return env
	}
	cfg, warnings, err := loadFor(t, base(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentPlatformModelRoute != "openrouter" || cfg.AgentPlatformModelKey != key {
		t.Fatalf("route = %q keySet=%v", cfg.AgentPlatformModelRoute, cfg.AgentPlatformModelKey != "")
	}
	if strings.Contains(strings.Join(warnings, "\n"), key) {
		t.Fatal("a warning carries the platform key")
	}

	for name, extra := range map[string]map[string]string{
		"unknown route": {"BEX_AGENT_PLATFORM_MODEL_ROUTE": "bedrock"},
		"bad model":     {"BEX_AGENT_PLATFORM_MODEL": "claude opus; rm"},
	} {
		_, _, err := loadFor(t, base(extra))
		if err == nil || !strings.Contains(err.Error(), "BEX_AGENT_PLATFORM_MODEL") {
			t.Errorf("%s: err = %v, want a startup refusal naming the platform route", name, err)
		} else if strings.Contains(err.Error(), key) {
			t.Errorf("%s: the startup error carries the platform key", name)
		}
	}

	cfg, warnings, err = loadFor(t, base(map[string]string{"BEX_AGENT_PLATFORM_MODEL_KEY": ""}))
	if err != nil {
		t.Fatalf("missing key refused startup: %v", err)
	}
	if cfg.AgentPlatformModelRoute != "" {
		t.Fatalf("route = %q with no key, want disabled", cfg.AgentPlatformModelRoute)
	}
	if !strings.Contains(strings.Join(warnings, "\n"), "platform model route is DISABLED") {
		t.Fatalf("warnings = %q, want a loud disabled-route warning", warnings)
	}
	// Enabling exactly what loadConfig produced succeeds (route cleared ⇒ off).
	if err := agentsession.EnablePlatformModelRoute(cfg.AgentPlatformModelRoute, cfg.AgentPlatformModel, cfg.AgentPlatformModels, cfg.AgentPlatformModelKey); err != nil {
		t.Fatalf("enable after a disabled route: %v", err)
	}
	if agentsession.PlatformModelKeyReady(false) {
		t.Fatal("route active without a key")
	}

	// Unset route: nothing is required.
	if cfg, _, err := loadFor(t, nil); err != nil || cfg.AgentPlatformModelRoute != "" {
		t.Fatalf("unset route: %v / %q", err, cfg.AgentPlatformModelRoute)
	}
}

func TestLoadConfigPublicImageRegistriesTurnsOffOnlyOnFalse(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_PUBLIC_IMAGE_REGISTRIES": "false"})
	if err != nil || cfg.PublicImageRegistries {
		t.Fatalf("BEX_PUBLIC_IMAGE_REGISTRIES=false => %v, %v; want the allowlist", cfg.PublicImageRegistries, err)
	}
}

// BEX_IMAGE_PLATFORM takes the operator's values, so the image check before
// create resolves what a deploy will (w1/m673); anything else refuses startup.
func TestLoadConfigImagePlatformTakesTheOperatorsValues(t *testing.T) {
	for value, arch := range map[string]string{"": "amd64", "linux/amd64": "amd64", "linux/arm64": "arm64"} {
		cfg, _, err := loadFor(t, map[string]string{"BEX_IMAGE_PLATFORM": value})
		if err != nil || cfg.ImagePlatform.OS != "linux" || cfg.ImagePlatform.Architecture != arch {
			t.Fatalf("BEX_IMAGE_PLATFORM=%q => %+v, %v; want linux/%s", value, cfg.ImagePlatform, err, arch)
		}
	}
	if _, _, err := loadFor(t, map[string]string{"BEX_IMAGE_PLATFORM": "linux/arm"}); err == nil {
		t.Fatal("BEX_IMAGE_PLATFORM=linux/arm was accepted; the operator refuses it")
	}
}

func TestLoadConfigImageRegistryProxyURL(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.ImageRegistryProxyURL != "" {
		t.Fatalf("unset BEX_IMAGE_REGISTRY_PROXY_URL => %q, %v", cfg.ImageRegistryProxyURL, err)
	}
	want := "http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128"
	cfg, _, err = loadFor(t, map[string]string{"BEX_IMAGE_REGISTRY_PROXY_URL": want})
	if err != nil || cfg.ImageRegistryProxyURL != want {
		t.Fatalf("valid BEX_IMAGE_REGISTRY_PROXY_URL => %q, %v", cfg.ImageRegistryProxyURL, err)
	}
	for _, bad := range []string{"https://proxy:3128", "http://u:p@proxy:3128", "http://proxy:3128/path"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_IMAGE_REGISTRY_PROXY_URL": bad}); err == nil {
			t.Errorf("BEX_IMAGE_REGISTRY_PROXY_URL=%q was accepted, want error", bad)
		}
	}
}

// The turn bounds and the Completer's retry window are never disabled: a set
// Go duration is used, 0 means the default silently, and an invalid value
// keeps the default and warns.
func TestLoadConfigAgentTurnBoundsAndRetryWindow(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_AGENT_STATUS_RETRY_WINDOW": "15m",
		"BEX_AGENT_TURN_IDLE_TIMEOUT":   "45m",
		"BEX_AGENT_TOOL_CALL_TIMEOUT":   "90m",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentStatusRetryWindow != 15*time.Minute || cfg.AgentTurnIdleTimeout != 45*time.Minute || cfg.AgentToolCallTimeout != 90*time.Minute {
		t.Fatalf("retry window = %v, idle = %v, tool call = %v; want 15m, 45m, 90m", cfg.AgentStatusRetryWindow, cfg.AgentTurnIdleTimeout, cfg.AgentToolCallTimeout)
	}
	cfg, warnings, err := loadFor(t, map[string]string{
		"BEX_AGENT_STATUS_RETRY_WINDOW": "soon",
		"BEX_AGENT_TURN_IDLE_TIMEOUT":   "-1m",
		"BEX_AGENT_TOOL_CALL_TIMEOUT":   "0",
		"BEX_AGENT_TURN_TIMEOUT":        "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentStatusRetryWindow != 10*time.Minute || cfg.AgentTurnIdleTimeout != 30*time.Minute ||
		cfg.AgentToolCallTimeout != 2*time.Hour || cfg.AgentTurnTimeout != 30*time.Minute {
		t.Fatalf("defaults not kept: retry window = %v, idle = %v, tool call = %v, ceiling = %v",
			cfg.AgentStatusRetryWindow, cfg.AgentTurnIdleTimeout, cfg.AgentToolCallTimeout, cfg.AgentTurnTimeout)
	}
	if !hasWarning(warnings, "BEX_AGENT_STATUS_RETRY_WINDOW") || !hasWarning(warnings, "BEX_AGENT_TURN_IDLE_TIMEOUT") {
		t.Fatalf("warnings missing knob names: %v", warnings)
	}
	if hasWarning(warnings, "BEX_AGENT_TOOL_CALL_TIMEOUT") || hasWarning(warnings, "BEX_AGENT_TURN_TIMEOUT") {
		t.Fatalf("0 warned instead of meaning the default: %v", warnings)
	}
}

// TestLoadConfigObjectStorageCredentials: the Wasabi credential is the only
// object-storage setting read from the environment (ADR112 D9). Both halves
// enable the store, none leaves it off, and nothing else is read.
func TestLoadConfigObjectStorageCredentials(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{
		"BEX_OBJECT_STORAGE_ACCESS_KEY": "AKIAEXAMPLE",
		"BEX_OBJECT_STORAGE_SECRET_KEY": "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ObjectStorage.Enabled() || cfg.ObjectStorage.AccessKey != "AKIAEXAMPLE" || cfg.ObjectStorage.SecretKey != "secret" {
		t.Fatalf("both variables set: %+v", cfg.ObjectStorage)
	}
	cfg, _, err = loadFor(t, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ObjectStorage.Enabled() || cfg.ObjectStorage.Configured() {
		t.Fatalf("no variables set must leave object storage off: %+v", cfg.ObjectStorage)
	}
}

// TestLoadConfigObjectGatewayToken: the one credential public buckets add
// (ADR112 D4, D9). Unset leaves public hosting unmounted, a short value is
// refused (it guards a route that reads every public bucket's location), and a
// real secret is kept as is.
func TestLoadConfigObjectGatewayToken(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{})
	if err != nil || cfg.ObjectGatewayToken != "" {
		t.Fatalf("unset = %q, %v; want empty and no error", cfg.ObjectGatewayToken, err)
	}
	long := strings.Repeat("a", 32)
	cfg, _, err = loadFor(t, map[string]string{"BEX_OBJECT_STORAGE_GATEWAY_TOKEN": long})
	if err != nil || cfg.ObjectGatewayToken != long {
		t.Fatalf("a %d-character token = %q, %v", len(long), cfg.ObjectGatewayToken, err)
	}
	if _, _, err := loadFor(t, map[string]string{"BEX_OBJECT_STORAGE_GATEWAY_TOKEN": long[:32-1]}); err == nil ||
		!strings.Contains(err.Error(), "BEX_OBJECT_STORAGE_GATEWAY_TOKEN") {
		t.Errorf("a token one character short = %v, want an error naming the variable", err)
	}
	// It is independent of the Wasabi credential: bex-api can hold the token
	// before the credential is installed (the verbs then answer 503).
	if cfg, _, err := loadFor(t, map[string]string{"BEX_OBJECT_STORAGE_GATEWAY_TOKEN": long}); err != nil || cfg.ObjectStorage.Enabled() {
		t.Errorf("a token alone = %+v, %v", cfg.ObjectStorage, err)
	}
}

// TestLoadConfigOIDCIssuer: BEX_OIDC_ISSUER_URL turns the Managed OIDC issuer
// on only as an origin, and never on the API's own host (the issuer answers every request to its host; ADR116
// D2). Unset leaves it off.
func TestLoadConfigOIDCIssuer(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_OIDC_ISSUER_URL": "https://oidc.bex.co/", "BEX_API_PUBLIC_URL": "https://api.bex.co"})
	if err != nil || cfg.OIDCIssuerURL != "https://oidc.bex.co" {
		t.Fatalf("configured issuer = %q, %v; want https://oidc.bex.co", cfg.OIDCIssuerURL, err)
	}
	if cfg, _, err := loadFor(t, nil); err != nil || cfg.OIDCIssuerURL != "" {
		t.Fatalf("unset issuer = %q, %v; want off", cfg.OIDCIssuerURL, err)
	}
	for name, env := range map[string]map[string]string{
		"a path":         {"BEX_OIDC_ISSUER_URL": "https://bex.co/oidc"},
		"the API's host": {"BEX_OIDC_ISSUER_URL": "https://API.bex.co:8443", "BEX_API_PUBLIC_URL": "https://api.bex.co"},
		"the API's host, one with a trailing dot": {"BEX_OIDC_ISSUER_URL": "https://api.bex.co", "BEX_API_PUBLIC_URL": "https://api.bex.co."},
	} {
		if _, _, err := loadFor(t, env); err == nil || !strings.Contains(err.Error(), "BEX_OIDC_ISSUER_URL") {
			t.Errorf("%s: err = %v, want a BEX_OIDC_ISSUER_URL refusal", name, err)
		}
	}
}

func TestLoadConfigSandboxBroker(t *testing.T) {
	base := map[string]string{
		"BEX_OPENSANDBOX_URL":  "http://opensandbox.opensandbox-system.svc:8077",
		"BEX_SANDBOX_EXEC_URL": "http://bex-ssh-gateway.bex-system.svc:8081/sandbox-exec",
	}
	// Unset -> disabled cleanly.
	cfg, _, err := loadFor(t, base)
	if err != nil || cfg.SandboxBrokerURL != "" || cfg.SandboxBrokerCACertURL != "" {
		t.Fatalf("unset broker = (%q, %q, %v)", cfg.SandboxBrokerURL, cfg.SandboxBrokerCACertURL, err)
	}
	// Broker URL set without CA path or URL -> derives CA cert URL from BEX_SANDBOX_EXEC_URL.
	envWithBroker := map[string]string{
		"BEX_OPENSANDBOX_URL":    base["BEX_OPENSANDBOX_URL"],
		"BEX_SANDBOX_EXEC_URL":   base["BEX_SANDBOX_EXEC_URL"],
		"BEX_SANDBOX_BROKER_URL": "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
	}
	cfg, _, err = loadFor(t, envWithBroker)
	if err != nil {
		t.Fatalf("valid broker config failed: %v", err)
	}
	if cfg.SandboxBrokerURL != "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086" {
		t.Errorf("SandboxBrokerURL = %q", cfg.SandboxBrokerURL)
	}
	if cfg.SandboxBrokerCACertURL != "http://bex-ssh-gateway.bex-system.svc:8081/sandbox-broker-ca.crt" {
		t.Errorf("derived SandboxBrokerCACertURL = %q", cfg.SandboxBrokerCACertURL)
	}
	// Invalid broker URL or CA cert URL refuses startup.
	if _, _, err := loadFor(t, map[string]string{
		"BEX_OPENSANDBOX_URL":    base["BEX_OPENSANDBOX_URL"],
		"BEX_SANDBOX_BROKER_URL": "https://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
	}); err == nil || !strings.Contains(err.Error(), "BEX_SANDBOX_BROKER_URL") {
		t.Errorf("https broker URL err = %v, want BEX_SANDBOX_BROKER_URL refusal", err)
	}
	if _, _, err := loadFor(t, map[string]string{
		"BEX_OPENSANDBOX_URL":            base["BEX_OPENSANDBOX_URL"],
		"BEX_SANDBOX_BROKER_URL":         "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
		"BEX_SANDBOX_BROKER_CA_CERT_URL": "ftp://invalid",
	}); err == nil || !strings.Contains(err.Error(), "BEX_SANDBOX_BROKER_CA_CERT_URL") {
		t.Errorf("bad CA cert URL err = %v, want BEX_SANDBOX_BROKER_CA_CERT_URL refusal", err)
	}
}

// w6/m888 t004: BEX_SFS_AGENT_URL names the shared filesystem store's agent.
// Unset, it is off (a create that mounts a shared filesystem answers 503); a
// value that is not an http(s) URL refuses startup.
func TestLoadConfigSharedFilesystemAgent(t *testing.T) {
	sandboxes := "http://opensandbox.opensandbox-system.svc:8077"
	cfg, _, err := loadFor(t, map[string]string{"BEX_OPENSANDBOX_URL": sandboxes})
	if err != nil || cfg.SFSAgentURL != "" {
		t.Fatalf("unset agent = (%q, %v), want off", cfg.SFSAgentURL, err)
	}
	cfg, _, err = loadFor(t, map[string]string{"BEX_OPENSANDBOX_URL": sandboxes, "BEX_SFS_AGENT_URL": " http://sfs-store.bex-sfs.svc:8080 "})
	if err != nil || cfg.SFSAgentURL != "http://sfs-store.bex-sfs.svc:8080" {
		t.Fatalf("agent = (%q, %v), want http://sfs-store.bex-sfs.svc:8080", cfg.SFSAgentURL, err)
	}
	for _, bad := range []string{"sfs-store:8080", "ftp://sfs-store", "http://"} {
		if _, _, err := loadFor(t, map[string]string{"BEX_OPENSANDBOX_URL": sandboxes, "BEX_SFS_AGENT_URL": bad}); err == nil || !strings.Contains(err.Error(), "BEX_SFS_AGENT_URL") {
			t.Errorf("BEX_SFS_AGENT_URL=%q err = %v, want a BEX_SFS_AGENT_URL refusal", bad, err)
		}
	}
}

// w22/m447: the default sandbox image is bex's own, pinned by digest, and the
// one ADR104 D2 "Image" names, so the default cannot change without the
// design record saying so. A deployment may still override it.
func TestTheDefaultSandboxImageIsPinnedAndRecorded(t *testing.T) {
	cfg, _, err := loadFor(t, map[string]string{"BEX_OPENSANDBOX_URL": "http://sandbox"})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^ghcr\.io/bex-co/bex-operator:sandbox-base-[0-9a-f]{40}@sha256:[0-9a-f]{64}$`).MatchString(cfg.SandboxImage) {
		t.Fatalf("default sandbox image = %q, want deploy/sandbox-base's published tag pinned by digest", cfg.SandboxImage)
	}
	adr, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "ADR104-sandbox-render-parity.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(adr), "`"+cfg.SandboxImage+"`") {
		t.Fatalf("ADR104 does not name the default sandbox image %q", cfg.SandboxImage)
	}
	overridden, _, err := loadFor(t, map[string]string{"BEX_OPENSANDBOX_URL": "http://sandbox", "BEX_SANDBOX_IMAGE": "example.com/own@sha256:" + strings.Repeat("a", 64)})
	if err != nil || overridden.SandboxImage != "example.com/own@sha256:"+strings.Repeat("a", 64) {
		t.Fatalf("BEX_SANDBOX_IMAGE override = %q (%v)", overridden.SandboxImage, err)
	}
}
