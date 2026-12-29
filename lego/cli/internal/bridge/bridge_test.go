package bridge

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestApplyUsesBexDefaults(t *testing.T) {
	env := map[string]string{}
	_, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil })
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := env[renderHost], DefaultHost; got != want {
		t.Errorf("host = %q, want %q", got, want)
	}
	if got, want := env[renderConfigDir], filepath.Join("/home/alice", ".bex"); got != want {
		t.Errorf("config dir = %q, want %q", got, want)
	}
	if got, exists := env[renderConfigPath]; exists {
		t.Errorf("%s = %q, want unset (DIR supplies cli.yaml)", renderConfigPath, got)
	}
}

// Upstream's release notice names Render's CLI, so it is off whatever the
// caller set: unset, blank, or an explicit 0 (TestUpstreamUpdateNoticeNeverPrints
// drives the binary).
func TestApplyAlwaysTurnsUpstreamsUpdateNoticeOff(t *testing.T) {
	const unset = "<unset>"
	for _, preset := range []string{unset, "", "0", "false"} {
		env := map[string]string{}
		if preset != unset {
			env[renderDisableUpdateNotifier] = preset
		}
		if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got := env[renderDisableUpdateNotifier]; got != "1" {
			t.Errorf("with %s preset to %q, apply left it %q, want 1", renderDisableUpdateNotifier, preset, got)
		}
	}
}

// TestApplyKeepsTheUsersUpdateNotifierSetting: Apply sets the variable for
// upstream, but bex's own notice reads it as the user set it ("1" or "true" in
// any case turns it off, as upstream reads it), and the processes a command
// starts get that value back.
func TestApplyKeepsTheUsersUpdateNotifierSetting(t *testing.T) {
	const unset = "<unset>"
	for preset, wantDisabled := range map[string]bool{
		unset: false, "": false, "0": false, "false": false, "yes": false,
		"1": true, "true": true, "TRUE": true,
	} {
		t.Run(preset, func(t *testing.T) {
			clearApplyEnv(t)
			if preset != unset {
				t.Setenv(renderDisableUpdateNotifier, preset)
			}
			if err := Apply(); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv(renderDisableUpdateNotifier); got != "1" {
				t.Fatalf("after Apply upstream reads %q, want 1", got)
			}
			if got := UpdateNotifierDisabled(); got != wantDisabled {
				t.Errorf("UpdateNotifierDisabled() = %v, want %v", got, wantDisabled)
			}
			RestoreUpdateNotifier()
			got, set := os.LookupEnv(renderDisableUpdateNotifier)
			if preset == unset && set || preset != unset && got != preset {
				t.Errorf("after RestoreUpdateNotifier the variable is %q (set %v), want the user's %q", got, set, preset)
			}
		})
	}
}

// clearApplyEnv starts every variable Apply reads or writes unset in the
// process environment, and has the test put each one back.
func clearApplyEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{
		renderConfigDir, renderConfigPath, renderHost, renderWorkspace, renderOutput,
		renderAPIKey, renderDisableAnalytics, renderDisableUpdateNotifier,
		bexConfigDir, bexConfigPath, bexHost, bexWorkspace, bexOutput, bexAPIKey, bexAccess, bexDisableAnalytics,
	} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
}

// Apply configures this process only: a program the launcher replaces itself
// with gets the environment the user started bex with, item for item, whatever
// Apply set or withheld here (w8-routine/481).
func TestEnvironIsTheUsersOwn(t *testing.T) {
	const bexCredential = "bex_id_secret"
	for _, tc := range []struct {
		name        string
		env         map[string]string
		wantProcess string // RENDER_API_KEY in this process, "" for unset
	}{
		{name: "nothing set"},
		{name: "a Render-issued key", env: map[string]string{renderAPIKey: "rnd_x"}},
		{
			name:        "a Render-issued key beside BEX_API_KEY",
			env:         map[string]string{renderAPIKey: "rnd_x", bexAPIKey: bexCredential},
			wantProcess: bexCredential,
		},
		{
			name:        "a Render-issued key and Render's host beside BEX_API_KEY",
			env:         map[string]string{renderAPIKey: "rnd_x", renderHost: "https://api.render.com/v1/", bexAPIKey: bexCredential},
			wantProcess: "rnd_x",
		},
		{name: "BEX_API_KEY alone", env: map[string]string{bexAPIKey: bexCredential}, wantProcess: bexCredential},
		{name: "a kept key", env: map[string]string{renderAPIKey: "bex_user_key"}, wantProcess: "bex_user_key"},
		{
			name: "every Bex input",
			env: map[string]string{
				bexConfigDir: "/tmp/bex", bexConfigPath: "/tmp/bex.yaml", bexHost: "http://127.0.0.1:8090/v1/",
				bexWorkspace: "tea-demo", bexOutput: "json", bexAccess: "token", bexDisableAnalytics: "1",
			},
			wantProcess: "token",
		},
		{name: "blank variables", env: map[string]string{renderHost: "", renderAPIKey: "", renderDisableUpdateNotifier: "0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearApplyEnv(t)
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			users := os.Environ()
			if err := Apply(); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv(renderAPIKey); got != tc.wantProcess {
				t.Errorf("this process reads %s = %q, want %q", renderAPIKey, got, tc.wantProcess)
			}
			if slices.Equal(os.Environ(), users) {
				t.Fatal("Apply changed nothing, so this case proves nothing")
			}
			// Name only what differs: the rest is the machine's own environment.
			got := Environ()
			missing := slices.DeleteFunc(slices.Clone(users), func(item string) bool { return slices.Contains(got, item) })
			added := slices.DeleteFunc(slices.Clone(got), func(item string) bool { return slices.Contains(users, item) })
			if len(missing) != 0 || len(added) != 0 {
				t.Errorf("Environ lacks the user's %q and adds %q", missing, added)
			}
		})
	}
}

func TestApplyMapsBexOverrides(t *testing.T) {
	env := map[string]string{
		bexConfigPath: "/tmp/bex.yaml",
		bexHost:       "http://127.0.0.1:8090/v1/",
		bexWorkspace:  "tea-demo",
		bexOutput:     "json",
		bexAccess:     "short-lived-access-token",
	}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for upstream, want := range map[string]string{
		renderConfigPath: "/tmp/bex.yaml",
		renderConfigDir:  "/home/alice/.bex",
		renderHost:       "http://127.0.0.1:8090/v1/",
		renderWorkspace:  "tea-demo",
		renderOutput:     "json",
		renderAPIKey:     "short-lived-access-token",
	} {
		if got := env[upstream]; got != want {
			t.Errorf("%s = %q, want %q", upstream, got, want)
		}
	}
}

func TestApplyMapsBexConfigDirectoryToUpstreamDir(t *testing.T) {
	env := map[string]string{bexConfigDir: "/tmp/bex-config"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) {
		t.Fatal("home lookup must not happen for BEX_CLI_CONFIG_DIR")
		return "", nil
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := env[renderConfigDir], "/tmp/bex-config"; got != want {
		t.Errorf("config dir = %q, want %q", got, want)
	}
	if got, exists := env[renderConfigPath]; exists {
		t.Errorf("%s = %q, want unset so state lives under the Bex directory", renderConfigPath, got)
	}
}

func TestApplyNeverOverridesExplicitRenderConfiguration(t *testing.T) {
	env := map[string]string{
		renderConfigPath: "/home/alice/.render/cli.yaml",
		renderHost:       "https://api.render.com/v1/",
		renderWorkspace:  "tea-render",
		renderOutput:     "yaml",
		renderAPIKey:     "render-access-token",
		bexConfigDir:     "/home/alice/.bex",
		bexHost:          "https://api.bex.co/v1/",
		bexWorkspace:     "tea-bex",
		bexOutput:        "json",
		bexAccess:        "bex-access-token",
	}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) {
		t.Fatal("home lookup must not happen when Render config is explicit")
		return "", nil
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for key, want := range map[string]string{
		renderConfigPath: "/home/alice/.render/cli.yaml",
		renderHost:       "https://api.render.com/v1/",
		renderWorkspace:  "tea-render",
		renderOutput:     "yaml",
		renderAPIKey:     "render-access-token",
	} {
		if got := env[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestApplyLeavesRenderConfigDirUnsetSoUpstreamHonorsIt(t *testing.T) {
	env := map[string]string{
		renderConfigDir: "/tmp/rdir",
		bexConfigDir:    "/tmp/bex-config",
	}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) {
		t.Fatal("home lookup must not happen when RENDER_CLI_CONFIG_DIR is set")
		return "", nil
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, exists := env[renderConfigPath]; exists {
		t.Errorf("%s = %q, want unset so upstream reads %s", renderConfigPath, got, renderConfigDir)
	}
	if got := env[renderConfigDir]; got != "/tmp/rdir" {
		t.Errorf("%s = %q, want /tmp/rdir", renderConfigDir, got)
	}
}

func TestApplyRenderConfigDirAloneDoesNotPinDefaultBexPath(t *testing.T) {
	env := map[string]string{renderConfigDir: "/tmp/rdir"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) {
		t.Fatal("home lookup must not happen when RENDER_CLI_CONFIG_DIR is set")
		return "", nil
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, exists := env[renderConfigPath]; exists {
		t.Errorf("%s = %q, want unset (would otherwise write $HOME/.bex/cli.yaml)", renderConfigPath, got)
	}
}

func TestApplyBlankRenderConfigDirIsUnset(t *testing.T) {
	env := map[string]string{renderConfigDir: "", bexConfigDir: "/tmp/bex-config"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) {
		t.Fatal("home lookup must not happen for BEX_CLI_CONFIG_DIR")
		return "", nil
	}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := env[renderConfigDir], "/tmp/bex-config"; got != want {
		t.Errorf("config dir = %q, want %q", got, want)
	}
	if got, exists := env[renderConfigPath]; exists {
		t.Errorf("%s = %q, want unset", renderConfigPath, got)
	}
}

func TestApplyTreatsBlankRenderVariablesAsUnset(t *testing.T) {
	env := map[string]string{
		renderConfigPath: "",
		renderHost:       "",
		bexHost:          "http://127.0.0.1:8090/v1/",
	}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := env[renderConfigDir], "/home/alice/.bex"; got != want {
		t.Errorf("config dir = %q, want %q", got, want)
	}
	if got := env[renderConfigPath]; got != "" {
		t.Errorf("%s = %q, want blank/unset", renderConfigPath, got)
	}
	if got, want := env[renderHost], env[bexHost]; got != want {
		t.Errorf("host = %q, want %q", got, want)
	}
}

func TestApplySendsTelemetryToBexByDefault(t *testing.T) {
	// Telemetry flows to bex-api (the bridge repoints the API base at Bex, so
	// the imported sender already targets us) unless the user opts out.
	env := map[string]string{bexHost: "http://127.0.0.1:8090/v1/"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, exists := env[renderDisableAnalytics]; exists {
		t.Errorf("%s = %q, want unset (default sends to bex-api)", renderDisableAnalytics, got)
	}
}

func TestApplyMapsBexAnalyticsOptOut(t *testing.T) {
	env := map[string]string{bexDisableAnalytics: "1"}
	filled, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil })
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := env[renderDisableAnalytics], "1"; got != want {
		t.Errorf("%s = %q, want %q (Bex opt-out mapped through)", renderDisableAnalytics, got, want)
	}
	// The opted-out telemetry notice names the variable the user set (ADR113 D5).
	if got := filled[renderDisableAnalytics]; got != bexDisableAnalytics {
		t.Errorf("filled[%s] = %q, want %q", renderDisableAnalytics, got, bexDisableAnalytics)
	}
}

func TestApplyKeepsExplicitAnalyticsSetting(t *testing.T) {
	// An explicit upstream setting wins over the Bex opt-out: the user spoke
	// to the imported CLI directly, so the launcher must not override it.
	for _, explicit := range []string{"0", "1"} {
		env := map[string]string{renderDisableAnalytics: explicit, bexDisableAnalytics: "1"}
		if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got := env[renderDisableAnalytics]; got != explicit {
			t.Errorf("%s = %q, want %q (explicit user setting preserved)", renderDisableAnalytics, got, explicit)
		}
	}
}

func TestApplyTreatsBlankAnalyticsOptOutAsUnset(t *testing.T) {
	// A profile that exports BEX_CLI_DISABLE_ANALYTICS= (blank) has not opted
	// out — blank counts as unset throughout, so telemetry still flows.
	env := map[string]string{bexDisableAnalytics: "", doNotTrack: ""}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, exists := env[renderDisableAnalytics]; exists {
		t.Errorf("%s = %q, want unset (blank opt-out is unset)", renderDisableAnalytics, got)
	}
}

func TestApplyLeavesAnalyticsAloneUnderDoNotTrack(t *testing.T) {
	// DO_NOT_TRACK already denies consent upstream, so there is nothing to add.
	env := map[string]string{doNotTrack: "1"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil }); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, exists := env[renderDisableAnalytics]; exists {
		t.Errorf("%s = %q, want unset (DO_NOT_TRACK already opts out)", renderDisableAnalytics, got)
	}
}

// w32/009: the launcher's run-time copy names the Bex variable only for an
// upstream variable the bridge filled, so apply reports exactly those.
func TestApplyReportsWhatItFilledFromBex(t *testing.T) {
	home := func() (string, error) { return "/home/alice", nil }
	for _, tc := range []struct {
		name string
		env  map[string]string
		want map[string]string
	}{
		{"nothing set", map[string]string{}, map[string]string{}},
		{
			"bex inputs only",
			map[string]string{bexAccess: "token", bexOutput: "json", bexWorkspace: "tea-demo", bexHost: "http://127.0.0.1:8090/v1/"},
			map[string]string{renderAPIKey: bexAccess, renderOutput: bexOutput, renderWorkspace: bexWorkspace, renderHost: bexHost},
		},
		{
			"the user's own upstream variable wins and is not reported",
			map[string]string{bexAccess: "token", renderAPIKey: "bex_user-id_user-secret", bexOutput: "json", renderOutput: "yaml",
				bexDisableAnalytics: "1", renderDisableAnalytics: "0"},
			map[string]string{},
		},
		{
			"a Render-issued key is withheld, so the bex input that takes its place is reported",
			map[string]string{bexAccess: "token", renderAPIKey: "rnd_user"},
			map[string]string{renderAPIKey: bexAccess},
		},
		{
			"a blank upstream variable counts as unset, a blank bex input as absent",
			map[string]string{bexAccess: "token", renderAPIKey: "", bexOutput: ""},
			map[string]string{renderAPIKey: bexAccess},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filled, err := apply(lookupFrom(tc.env), setInto(tc.env), unsetFrom(tc.env), home)
			if err != nil {
				t.Fatalf("apply: %v", err)
			}
			if !maps.Equal(filled, tc.want) {
				t.Fatalf("filled = %v, want %v", filled, tc.want)
			}
		})
	}
}

// w7/m426: an API key is one variable, as RENDER_API_KEY is for Render's CLI.
// Highest first: the user's own RENDER_API_KEY, BEX_API_KEY, BEX_ACCESS_TOKEN.
// A blank variable counts as unset at every level, and so does a key Render
// issued (TestApplyKeepsEachServicesKeyFromTheOther).
func TestApplyCredentialPrecedence(t *testing.T) {
	home := func() (string, error) { return "/home/alice", nil }
	for _, tc := range []struct {
		name       string
		env        map[string]string
		wantBearer string // RENDER_API_KEY as upstream reads it
		wantFilled string // the Bex input FilledFromBex names, "" for none
	}{
		{"no credential", map[string]string{}, "", ""},
		{"only BEX_API_KEY", map[string]string{bexAPIKey: "bex_id_secret"}, "bex_id_secret", bexAPIKey},
		{"only BEX_ACCESS_TOKEN", map[string]string{bexAccess: "ory_at_token"}, "ory_at_token", bexAccess},
		{
			"both: the key wins",
			map[string]string{bexAPIKey: "bex_id_secret", bexAccess: "ory_at_token"},
			"bex_id_secret", bexAPIKey,
		},
		{
			"RENDER_API_KEY beside BEX_API_KEY is left untouched",
			map[string]string{renderAPIKey: "bex_user_key", bexAPIKey: "bex_id_secret"},
			"bex_user_key", "",
		},
		{
			"RENDER_API_KEY beside BEX_ACCESS_TOKEN is left untouched",
			map[string]string{renderAPIKey: "bex_user_key", bexAccess: "ory_at_token"},
			"bex_user_key", "",
		},
		{
			"RENDER_API_KEY beside both is left untouched",
			map[string]string{renderAPIKey: "bex_user_key", bexAPIKey: "bex_id_secret", bexAccess: "ory_at_token"},
			"bex_user_key", "",
		},
		{
			"a Render-issued RENDER_API_KEY gives way to BEX_ACCESS_TOKEN",
			map[string]string{renderAPIKey: "rnd_user", bexAccess: "ory_at_token"},
			"ory_at_token", bexAccess,
		},
		{
			"a blank BEX_API_KEY falls through to BEX_ACCESS_TOKEN",
			map[string]string{bexAPIKey: "", bexAccess: "ory_at_token"},
			"ory_at_token", bexAccess,
		},
		{
			"a blank BEX_ACCESS_TOKEN beside BEX_API_KEY",
			map[string]string{bexAPIKey: "bex_id_secret", bexAccess: ""},
			"bex_id_secret", bexAPIKey,
		},
		{
			"a blank RENDER_API_KEY is filled from BEX_API_KEY",
			map[string]string{renderAPIKey: "", bexAPIKey: "bex_id_secret", bexAccess: "ory_at_token"},
			"bex_id_secret", bexAPIKey,
		},
		{
			"a blank RENDER_API_KEY and a blank BEX_API_KEY are filled from BEX_ACCESS_TOKEN",
			map[string]string{renderAPIKey: "", bexAPIKey: "", bexAccess: "ory_at_token"},
			"ory_at_token", bexAccess,
		},
		{"every credential blank", map[string]string{renderAPIKey: "", bexAPIKey: "", bexAccess: ""}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filled, err := apply(lookupFrom(tc.env), setInto(tc.env), unsetFrom(tc.env), home)
			if err != nil {
				t.Fatalf("apply: %v", err)
			}
			if got := tc.env[renderAPIKey]; got != tc.wantBearer {
				t.Errorf("%s = %q, want %q", renderAPIKey, got, tc.wantBearer)
			}
			if got := filled[renderAPIKey]; got != tc.wantFilled {
				t.Errorf("filled[%s] = %q, want %q", renderAPIKey, got, tc.wantFilled)
			}
		})
	}
}

// w8-routine/481: Render's docs have its users export their Render API key
// (`rnd_…`) as RENDER_API_KEY, and the launcher points RENDER_HOST at bex
// whenever the user did not. Such a key cannot sign in to bex, so apply
// withholds it, and BEX_API_KEY or the stored login applies as when it is
// absent. A RENDER_HOST naming another host (the escape hatch for upstream CLI
// developers) keeps it; one naming bex's host, however it is spelled, does not.
// A bex credential fills in for it on any host but Render's own, where apply
// refuses to run. Any other key the user set is kept wherever it goes.
func TestApplyKeepsEachServicesKeyFromTheOther(t *testing.T) {
	const (
		unset     = "<unset>"
		renderKey = "rnd_x"
		bexKey    = "bex_x"
		bexAPIVal = "bex_id_secret"
		localBex  = "http://127.0.0.1:8090/v1/"
	)
	const (
		isBex = iota
		isRender
		isOther
	)
	for _, host := range []struct {
		value string
		kind  int
	}{
		{unset, isBex},
		{DefaultHost, isBex},
		{"https://api.bex.co/v1", isBex},
		{"https://API.BEX.CO:443/v1/", isBex},
		{"HTTPS://api.bex.co./v1/", isBex},
		{"http://api.bex.co", isBex},
		{" https://api.bex.co/v1/", isBex},
		{localBex, isBex},
		{"https://127.0.0.1:8090", isBex},
		{"https://api.render.com/v1/", isRender},
		{"HTTPS://API.Render.com.:443", isRender},
		{"http://render.com/v1/", isRender},
		{"https://api.staging.render.com:8443/v1/", isRender},
		// Self-hosted, named by RENDER_HOST alone.
		{"https://bex.example.test/v1/", isOther},
		{"https://my-bex.onrender.com/v1/", isOther},
		{"https://notrender.com/v1/", isOther},
		{"https://api.render.com.example.test/v1/", isOther},
		// Another program on this machine is another host.
		{"http://127.0.0.1:8091/v1/", isOther},
		{"https://api.bex.co:8443/v1/", isOther},
	} {
		for _, key := range []string{unset, renderKey, bexKey} {
			for _, credential := range []string{unset, bexAPIKey, bexAccess} {
				env := map[string]string{bexHost: localBex}
				if key != unset {
					env[renderAPIKey] = key
				}
				if host.value != unset {
					env[renderHost] = host.value
				}
				if credential != unset {
					env[credential] = bexAPIVal
				}
				wantBearer, wantFilled := key, ""
				if key == unset || key == renderKey && host.kind == isBex {
					wantBearer = unset
					if credential != unset {
						wantBearer, wantFilled = bexAPIVal, credential
					}
				}
				t.Run(key+" to "+host.value+" beside "+credential, func(t *testing.T) {
					filled, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), func() (string, error) { return "/home/alice", nil })
					if host.kind == isRender && wantFilled != "" {
						want := "RENDER_HOST points at Render's API, and the only key set is " + credential + ", which bex does not send to Render: " +
							"unset RENDER_HOST to use bex, or set RENDER_API_KEY to use Render"
						if err == nil || err.Error() != want {
							t.Fatalf("apply: %v, want %q", err, want)
						}
						return
					}
					if err != nil {
						t.Fatalf("apply: %v", err)
					}
					got, exists := env[renderAPIKey]
					if wantBearer == unset && exists || wantBearer != unset && got != wantBearer {
						t.Errorf("%s = %q (set %v), want %q", renderAPIKey, got, exists, wantBearer)
					}
					if got := filled[renderAPIKey]; got != wantFilled {
						t.Errorf("filled[%s] = %q, want %q", renderAPIKey, got, wantFilled)
					}
				})
			}
		}
	}
}

// BEX_HOST names the host as RENDER_HOST does when that is unset, so the same
// rules hold for Render's API there.
func TestApplyReadsRendersHostFromBexHostToo(t *testing.T) {
	home := func() (string, error) { return "/home/alice", nil }
	env := map[string]string{bexHost: "https://api.render.com/v1/", bexAPIKey: "bex_id_secret"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), home); err == nil || !strings.Contains(err.Error(), "unset BEX_HOST to use bex") {
		t.Errorf("with only a bex key: %v, want a refusal that names BEX_HOST", err)
	}
	env = map[string]string{bexHost: "https://api.render.com/v1/", bexAPIKey: "bex_id_secret", renderAPIKey: "rnd_x"}
	if _, err := apply(lookupFrom(env), setInto(env), unsetFrom(env), home); err != nil || env[renderAPIKey] != "rnd_x" {
		t.Errorf("with a Render key: %s = %q (err %v), want the user's", renderAPIKey, env[renderAPIKey], err)
	}
}

// The precedence is apply's own: it must not depend on a write to the
// environment being visible to the next lookup.
func TestApplyCredentialPrecedenceDoesNotReadItsOwnWrites(t *testing.T) {
	env := map[string]string{bexAPIKey: "bex_id_secret", bexAccess: "ory_at_token"}
	written := map[string]string{}
	filled, err := apply(lookupFrom(env), setInto(written), unsetFrom(written), func() (string, error) { return "/home/alice", nil })
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := written[renderAPIKey], "bex_id_secret"; got != want {
		t.Errorf("%s = %q, want %q (BEX_ACCESS_TOKEN must not overwrite BEX_API_KEY)", renderAPIKey, got, want)
	}
	if got := filled[renderAPIKey]; got != bexAPIKey {
		t.Errorf("filled[%s] = %q, want %q", renderAPIKey, got, bexAPIKey)
	}
}

func TestApplyReportsHomeLookupFailure(t *testing.T) {
	_, err := apply(lookupFrom(map[string]string{}), setInto(map[string]string{}), unsetFrom(map[string]string{}), func() (string, error) {
		return "", errors.New("home unavailable")
	})
	if err == nil || err.Error() != "resolve home directory: home unavailable" {
		t.Fatalf("error = %v", err)
	}
}

func TestApplyReportsEnvironmentFailure(t *testing.T) {
	_, err := apply(lookupFrom(map[string]string{}), func(string, string) error { return errors.New("read-only") }, unsetFrom(map[string]string{}), func() (string, error) {
		return "/home/alice", nil
	})
	if err == nil || err.Error() != "set RENDER_CLI_CONFIG_DIR: read-only" {
		t.Fatalf("error = %v", err)
	}
}

func lookupFrom(env map[string]string) lookupEnv {
	return func(key string) (string, bool) {
		value, exists := env[key]
		return value, exists
	}
}

func setInto(env map[string]string) setEnv {
	return func(key, value string) error {
		env[key] = value
		return nil
	}
}

func unsetFrom(env map[string]string) unsetEnv {
	return func(key string) error {
		delete(env, key)
		return nil
	}
}
