// Package bridge maps Bex-owned process configuration onto the documented
// configuration seams of the upstream Render CLI. It deliberately does not
// alter the upstream command tree or HTTP client.
package bridge

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/render-oss/cli/pkg/cfg"
)

const (
	DefaultHost = "https://api.bex.co/v1/"

	bexConfigDir  = "BEX_CLI_CONFIG_DIR"
	bexConfigPath = "BEX_CLI_CONFIG_PATH"
	bexHost       = "BEX_HOST"
	bexWorkspace  = "BEX_WORKSPACE"
	bexOutput     = "BEX_OUTPUT"
	// The credential, sent as `Authorization: Bearer` the way upstream sends
	// RENDER_API_KEY. BEX_API_KEY holds an API key (`bex_<id>_<secret>`, which
	// bex-api accepts as a bearer, w7/m426); BEX_ACCESS_TOKEN holds an OAuth
	// access token. When both are set the key is used.
	bexAPIKey = "BEX_API_KEY"
	bexAccess = "BEX_ACCESS_TOKEN"
	// Bex-owned telemetry opt-out. The imported CLI's analytics sender POSTs
	// its per-invocation events to the configured API base — which the bridge
	// above repoints at bex-api, whose `POST /v1/cli-telemetry-events`
	// (w5/m92) is the collection side. Telemetry therefore flows to Bex by
	// default, never to Render; setting this opts back out.
	bexDisableAnalytics = "BEX_CLI_DISABLE_ANALYTICS"

	renderConfigPath = "RENDER_CLI_CONFIG_PATH"
	renderConfigDir  = "RENDER_CLI_CONFIG_DIR"
	renderHost       = "RENDER_HOST"
	renderWorkspace  = "RENDER_WORKSPACE"
	renderOutput     = "RENDER_OUTPUT"
	renderAPIKey     = "RENDER_API_KEY"

	// Render issues its API keys as `rnd_…`; bex's are `bex_<id>_<secret>`.
	// Render's CLI and Sandboxes docs have Render users export theirs as
	// RENDER_API_KEY, where bex finds it though it was never meant for bex
	// (w8-routine/481).
	renderKeyPrefix = "rnd_"

	// Upstream telemetry opt-outs. The imported CLI resolves consent itself:
	// either its own RENDER_CLI_DISABLE_ANALYTICS or the cross-tool
	// DO_NOT_TRACK convention denies it. An explicit upstream setting is
	// always left untouched; otherwise the Bex opt-out above is the only
	// thing the launcher maps through.
	renderDisableAnalytics = "RENDER_CLI_DISABLE_ANALYTICS"
	doNotTrack             = "DO_NOT_TRACK"

	// Upstream's "Update available" notice (v2.38.0, internal/updatenotice)
	// compares the pinned Render CLI version against render-oss/cli releases
	// and tells the reader to install Render's CLI from render.com. Its only
	// off switch is this variable, which it reads before its state file or the
	// network, so the launcher always sets it: an explicit 0 would still name
	// Render's release. bex's own notice (internal/update) honors the value
	// the user set, which Apply records first (UpdateNotifierDisabled).
	renderDisableUpdateNotifier = "RENDER_CLI_DISABLE_UPDATE_NOTIFIER"
)

// The upstream names other launcher packages spell: disclosure's analytics
// opt-out, skills' config dir and branding's input names key off these, so
// the bridge's set and their read cannot drift apart.
const (
	RenderConfigDir        = renderConfigDir
	RenderOutput           = renderOutput
	RenderAPIKey           = renderAPIKey
	RenderDisableAnalytics = renderDisableAnalytics
)

// Apply installs Bex defaults only when their upstream equivalents are absent.
// The one upstream input it takes away is a Render-issued RENDER_API_KEY bound
// for bex (withholdsRenderKey); programs the launcher starts get it back
// (Environ).
//
// Config and persistent state (installation id, analytics notice marker) both
// live under ConfigDir. Mapping a Bex directory onto RENDER_CLI_CONFIG_PATH
// left StateDir() at ~/.render (w8/018). The launcher therefore sets
// RENDER_CLI_CONFIG_DIR to the Bex directory (default $HOME/.bex) and only
// sets RENDER_CLI_CONFIG_PATH for an exact-file override. An explicit
// RENDER_CLI_CONFIG_{PATH,DIR} is left untouched (w8/017).
func Apply() error {
	userUpdateNotifier, userUpdateNotifierSet = os.LookupEnv(renderDisableUpdateNotifier)
	userDisabledUpdateNotifier = cfg.UpdateNotifierDisabled()
	userAPIKey = os.Getenv(renderAPIKey)
	var err error
	filledFromBex, err = apply(os.LookupEnv, os.Setenv, os.Unsetenv, os.UserHomeDir)
	return err
}

// userAPIKey is RENDER_API_KEY as the user set it, before Apply withheld a
// Render-issued key from this process.
var userAPIKey string

// Environ is the environment for a program the launcher starts (the coding
// agent `bex glm` or `bex code` execs, the editor `bex edit` opens): this
// process's, with RENDER_API_KEY as the user set it. Apply withholds a
// Render-issued key from bex's own requests only, so a `render` CLI or Render
// SDK that program runs reads the key the user exported, and a bex it runs
// withholds it again.
func Environ() []string {
	environment := os.Environ()
	if userAPIKey == "" {
		return environment
	}
	environment = slices.DeleteFunc(environment, func(item string) bool {
		return strings.HasPrefix(item, renderAPIKey+"=")
	})
	return append(environment, renderAPIKey+"="+userAPIKey)
}

var filledFromBex map[string]string

// userUpdateNotifier is RENDER_CLI_DISABLE_UPDATE_NOTIFIER as the user set it,
// before Apply set it for upstream, and userDisabledUpdateNotifier whether
// upstream read that value as turning its notice off.
var (
	userUpdateNotifier         string
	userUpdateNotifierSet      bool
	userDisabledUpdateNotifier bool
)

// UpdateNotifierDisabled reports whether the user turned the update notice off
// with RENDER_CLI_DISABLE_UPDATE_NOTIFIER, read by upstream's own rule
// (cfg.UpdateNotifierDisabled). It is the value from before Apply, which
// always sets the variable to keep upstream's own notice off.
func UpdateNotifierDisabled() bool {
	return userDisabledUpdateNotifier
}

// RestoreUpdateNotifier gives RENDER_CLI_DISABLE_UPDATE_NOTIFIER back the
// value the user started with. Upstream reads it once, when cmd.Execute starts
// its own check, so call this after that and before the command runs (a cobra
// initializer): the processes a command starts, such as the agent `bex glm`
// execs and every bex or render that agent runs, then read the user's setting
// rather than the launcher's.
func RestoreUpdateNotifier() {
	if userUpdateNotifierSet {
		_ = os.Setenv(renderDisableUpdateNotifier, userUpdateNotifier)
	} else {
		_ = os.Unsetenv(renderDisableUpdateNotifier)
	}
}

// FilledFromBex names the upstream variables Apply filled from a Bex input in
// this process, each with that input: RENDER_API_KEY → BEX_API_KEY when that
// was set, or → BEX_ACCESS_TOKEN when only that was, and
// RENDER_CLI_DISABLE_ANALYTICS → BEX_CLI_DISABLE_ANALYTICS. An upstream
// variable the user set themselves is absent, so a message about it can keep
// upstream's name (w32/009). A Render-issued RENDER_API_KEY that Apply
// withheld counts as unset, so the variable filled in its place is named.
func FilledFromBex() map[string]string {
	return maps.Clone(filledFromBex)
}

type lookupEnv func(string) (string, bool)
type setEnv func(string, string) error
type unsetEnv func(string) error
type userHomeDir func() (string, error)

// apply returns the upstream variables it filled from a Bex input, each
// mapped to that input's name.
func apply(lookup lookupEnv, set setEnv, unset unsetEnv, home userHomeDir) (map[string]string, error) {
	if err := applyConfigLocation(lookup, set, home); err != nil {
		return nil, err
	}

	// A key Render issued cannot sign in to bex, and it is a credential for
	// another service: bex never sends it. The user's bex credential then
	// applies as when the variable is absent (w8-routine/481).
	withheld := withholdsRenderKey(lookup)
	if withheld {
		if err := unset(renderAPIKey); err != nil {
			return nil, fmt.Errorf("unset %s: %w", renderAPIKey, err)
		}
	}
	userSet := func(key string) bool {
		return (!withheld || key != renderAPIKey) && isSet(lookup, key)
	}

	// In order: where two Bex inputs map to one upstream variable, the first
	// one that is set fills it and the later one is skipped.
	filled := map[string]string{}
	for _, mapping := range []struct{ upstream, bex string }{
		{renderHost, bexHost},
		{renderWorkspace, bexWorkspace},
		{renderOutput, bexOutput},
		{renderAPIKey, bexAPIKey},
		{renderAPIKey, bexAccess},
	} {
		if filled[mapping.upstream] != "" || userSet(mapping.upstream) {
			continue
		}
		if value, exists := lookup(mapping.bex); exists && value != "" {
			if err := set(mapping.upstream, value); err != nil {
				return nil, fmt.Errorf("set %s: %w", mapping.upstream, err)
			}
			filled[mapping.upstream] = mapping.bex
		}
	}

	if !isSet(lookup, renderHost) {
		if err := set(renderHost, DefaultHost); err != nil {
			return nil, fmt.Errorf("set %s: %w", renderHost, err)
		}
	}
	if err := set(renderDisableUpdateNotifier, "1"); err != nil {
		return nil, fmt.Errorf("set %s: %w", renderDisableUpdateNotifier, err)
	}

	// Telemetry consent now flows toward bex-api (see the const block): map
	// the Bex opt-out through only when the user expressed one and no
	// explicit upstream setting already decides the matter. DO_NOT_TRACK
	// needs no mapping — upstream honors it directly.
	if !isSet(lookup, renderDisableAnalytics) {
		if value, exists := lookup(bexDisableAnalytics); exists && value != "" {
			if err := set(renderDisableAnalytics, "1"); err != nil {
				return nil, fmt.Errorf("set %s: %w", renderDisableAnalytics, err)
			}
			filled[renderDisableAnalytics] = bexDisableAnalytics
		}
	}
	return filled, nil
}

// withholdsRenderKey reports whether RENDER_API_KEY holds a key Render issued
// and this process would send it to bex: RENDER_HOST is unset, so the launcher
// points it at bex, or names bex's host itself (BEX_HOST, or DefaultHost), as
// in a program a bex launcher started. A RENDER_HOST naming any other host is
// the escape hatch for upstream CLI developers and keeps every RENDER_* input
// as given; any other key (a `bex_…` key, an OAuth token) is always kept.
func withholdsRenderKey(lookup lookupEnv) bool {
	key, _ := lookup(renderAPIKey)
	if !strings.HasPrefix(key, renderKeyPrefix) {
		return false
	}
	host, _ := lookup(renderHost)
	if host == "" {
		return true
	}
	bex, _ := lookup(bexHost)
	return sameHost(host, DefaultHost) || bex != "" && sameHost(host, bex)
}

// sameHost compares two API base URLs as upstream joins paths onto them, with
// or without a trailing slash.
func sameHost(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

func applyConfigLocation(lookup lookupEnv, set setEnv, home userHomeDir) error {
	if !isSet(lookup, renderConfigDir) {
		dir := ""
		if value, exists := lookup(bexConfigDir); exists && value != "" {
			dir = value
		} else if !isSet(lookup, renderConfigPath) {
			resolved, err := home()
			if err != nil {
				return fmt.Errorf("resolve home directory: %w", err)
			}
			dir = filepath.Join(resolved, ".bex")
		}
		if dir != "" {
			if err := set(renderConfigDir, dir); err != nil {
				return fmt.Errorf("set %s: %w", renderConfigDir, err)
			}
		}
	}
	if !isSet(lookup, renderConfigPath) {
		if value, exists := lookup(bexConfigPath); exists && value != "" {
			if err := set(renderConfigPath, value); err != nil {
				return fmt.Errorf("set %s: %w", renderConfigPath, err)
			}
		}
	}
	return nil
}

// isSet reports whether key holds a non-empty value. apply treats a blank
// variable as unset throughout, so a present-but-empty env var never counts.
func isSet(lookup lookupEnv, key string) bool {
	value, exists := lookup(key)
	return exists && value != ""
}
