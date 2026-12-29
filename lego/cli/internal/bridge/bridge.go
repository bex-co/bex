// Package bridge maps Bex-owned process configuration onto the documented
// configuration seams of the upstream Render CLI. It deliberately does not
// alter the upstream command tree or HTTP client.
package bridge

import (
	"fmt"
	"maps"
	"net/url"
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

// Apply installs Bex defaults only when their upstream equivalents are absent.
// The one upstream input it takes away is a Render-issued RENDER_API_KEY bound
// for bex (withholdsRenderKey), and it refuses to run when the only credential
// is bex's and the host is Render's. Programs the launcher starts get none of
// its changes (Environ).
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
	userEnviron = os.Environ()
	var err error
	filledFromBex, err = apply(os.LookupEnv, os.Setenv, os.Unsetenv, os.UserHomeDir)
	return err
}

// userEnviron is the process environment as the user set it, before Apply.
var userEnviron []string

// Environ is the environment for a program the launcher replaces itself with
// (the editor `bex edit` opens, the ssh `bex agent ssh` runs): the user's own,
// without anything Apply set or withheld. A `render` CLI or Render SDK there
// reaches Render with the user's Render settings, and a bex applies its own
// mapping again. Apply must have run.
func Environ() []string {
	return slices.Clone(userEnviron)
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
// initializer): the processes a command starts, and every bex or render they
// run, then read the user's setting rather than the launcher's.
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

	// Nor does bex send Render a bex credential. Leaving it out would run the
	// command with the stored login, against bex, so say what to change.
	if variable, host := chosenHost(lookup); isRenderHost(host) && !userSet(renderAPIKey) {
		for _, credential := range []string{bexAPIKey, bexAccess} {
			if isSet(lookup, credential) {
				return nil, fmt.Errorf("%s points at Render's API, and the only key set is %s, which bex does not send to Render: "+
					"unset %s to use bex, or set %s to use Render", variable, credential, variable, renderAPIKey)
			}
		}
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

// chosenHost is the API base the user chose and the variable that names it:
// RENDER_HOST, else BEX_HOST. It is "" when neither is set, and the launcher
// then uses DefaultHost.
func chosenHost(lookup lookupEnv) (variable, host string) {
	for _, variable := range []string{renderHost, bexHost} {
		if host, _ := lookup(variable); host != "" {
			return variable, host
		}
	}
	return "", ""
}

// withholdsRenderKey reports whether RENDER_API_KEY holds a key Render issued
// and this process would send it to bex: RENDER_HOST is unset, so the launcher
// points it at bex, or names bex's host itself (BEX_HOST, or DefaultHost). A
// host of Render's keeps the key, and so does a RENDER_HOST naming any other
// host, the escape hatch for upstream CLI developers. Any other key (a `bex_…`
// key, an OAuth token) is always kept.
func withholdsRenderKey(lookup lookupEnv) bool {
	key, _ := lookup(renderAPIKey)
	if !strings.HasPrefix(key, renderKeyPrefix) {
		return false
	}
	variable, host := chosenHost(lookup)
	if isRenderHost(host) {
		return false
	}
	bex, _ := lookup(bexHost)
	return variable != renderHost || sameHost(host, DefaultHost) || sameHost(host, bex)
}

// sameHost reports whether two API base URLs name one host and port. Neither
// the scheme nor the path tells two hosts apart.
func sameHost(a, b string) bool {
	name, port := hostPort(a)
	otherName, otherPort := hostPort(b)
	return name != "" && name == otherName && port == otherPort
}

// isRenderHost reports whether an API base URL is on Render's own domain.
// onrender.com is not: Render's customers run their services there.
func isRenderHost(base string) bool {
	name, _ := hostPort(base)
	return name == "render.com" || strings.HasSuffix(name, ".render.com")
}

// hostPort is the host name and port of an API base URL in one spelling: the
// name in lower case with no trailing dot, and no port for the default ones.
// A URL with no host, to which nothing can be sent, has no name.
func hostPort(base string) (name, port string) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", ""
	}
	name = strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if port = u.Port(); port == "80" || port == "443" {
		port = ""
	}
	return name, port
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
