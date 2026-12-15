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

// Package update owns bex's release identity and update discovery. The
// upstream Render CLI's own update check compares against render-oss/cli
// releases behind the const cfg.RepoURL, which cannot be repointed at build
// time — so the launcher intercepts the version path before upstream code
// runs (IsRootVersionRequest) and performs its own check against this repo's
// `bex-cli/v*` GitHub releases: cached, silent on any failure, and shown after
// a command under the rules of Render's own notice (notice.go).
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/blang/semver/v4"
	"github.com/spf13/pflag"
)

// TagPrefix is the release-tag namespace of the bex CLI inside the bex
// monorepo; /releases/latest is unusable because other components release
// from the same repository.
const TagPrefix = "bex-cli/v"

const (
	// defaultAPIBase is the GitHub API origin; NewChecker lets
	// BEX_UPDATE_API_URL override it for tests.
	defaultAPIBase = "https://api.github.com"
	apiBaseEnv     = "BEX_UPDATE_API_URL"
	repo           = "bex-co/bex"

	// optOutEnv turns every bex update check off.
	optOutEnv = "BEX_NO_UPDATE_NOTIFIER"
)

// httpClient is deliberately short-fused: the explicit `bex -v` path blocks
// on it, so a bad network costs at most this once per cache window.
var httpClient = &http.Client{Timeout: 3 * time.Second}

// IsRootVersionRequest mirrors the upstream Render CLI's unexported detector
// byte for byte: --version / -v counts only before the first subcommand
// token, and values consumed by global flags (e.g. `-o text`) are skipped.
// Diverging here would change which invocations upstream handles.
func IsRootVersionRequest(args []string, rootFlags *pflag.FlagSet) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if isVersionFlag(arg) {
			return true
		}
		if isSubcommandToken(arg) {
			return false
		}
		if strings.Contains(arg, "=") {
			continue
		}
		flag, ok := rootFlag(arg, rootFlags)
		if !ok {
			return false
		}
		if flag.Value.Type() != "bool" && flag.NoOptDefVal == "" {
			i++
		}
	}
	return false
}

// isVersionFlag reports whether arg is one of the two version spellings the
// root command accepts, inline value included.
func isVersionFlag(arg string) bool {
	return arg == "--version" || arg == "-v" || strings.HasPrefix(arg, "--version=")
}

// isSubcommandToken reports whether arg ends the global-flag prefix: the first
// non-flag token, or the "--" terminator.
func isSubcommandToken(arg string) bool {
	return !strings.HasPrefix(arg, "-") || arg == "--"
}

// rootFlag resolves a single global flag token. ok is false for a flag the root
// command does not define, or for a clustered shorthand, which ends the scan.
func rootFlag(arg string, rootFlags *pflag.FlagSet) (*pflag.Flag, bool) {
	if strings.HasPrefix(arg, "--") {
		flag := rootFlags.Lookup(strings.TrimPrefix(arg, "--"))
		return flag, flag != nil
	}
	short := strings.TrimPrefix(arg, "-")
	if len(short) != 1 {
		return nil, false
	}
	flag := rootFlags.ShorthandLookup(short)
	return flag, flag != nil
}

// IsReleaseBuild reports whether version is a real release identity rather
// than a local/dev build. A "dev" (or empty) build has nothing to compare or
// upgrade to, so both the notice and `bex upgrade` gate on this.
func IsReleaseBuild(version string) bool {
	return version != "" && version != "dev"
}

// Allowed reports whether `bex --version` may check for a newer release: a
// release build, not opted out, not in CI. The post-command notice has its own
// conditions (Start).
func Allowed(version string, lookup func(string) (string, bool)) bool {
	if !IsReleaseBuild(version) || OptedOut(lookup) {
		return false
	}
	v, _ := lookup("CI")
	return v == ""
}

// OptedOut reports whether BEX_NO_UPDATE_NOTIFIER holds any value, which turns
// every bex update check off.
func OptedOut(lookup func(string) (string, bool)) bool {
	v, _ := lookup(optOutEnv)
	return v != ""
}

// A Release is the newest published bex-cli release.
type Release struct {
	Version string `json:"version"`
	// URL is the release's page, which carries its notes.
	URL string `json:"url"`
	// PublishedAt is when the release was published, zero when unknown.
	PublishedAt time.Time `json:"published_at,omitzero"`
}

// An Asset is a file attached to a GitHub release (the per-target archive,
// checksums.txt, or the cosign signature bundle).
type Asset struct {
	Name string
	URL  string
}

// A FullRelease carries a release's downloadable assets. The notice only
// needs Release's version, page and publication time, but the explicit
// `bex upgrade` path needs the asset download URLs, so it queries this
// uncached.
type FullRelease struct {
	Version     string
	Tag         string
	URL         string
	PublishedAt time.Time
	Assets      []Asset
}

// Asset returns the named asset's download URL and whether it was found.
func (r FullRelease) Asset(name string) (string, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL, true
		}
	}
	return "", false
}

// LatestRelease returns the newest matching release with its assets, always
// from the network — the explicit upgrade path must see fresh asset URLs, not
// the notice's cached lookup.
func (c *Checker) LatestRelease() (FullRelease, error) {
	return c.latestRelease(context.Background())
}

func (c *Checker) latestRelease(ctx context.Context) (FullRelease, error) {
	releases, err := c.fetchReleases(ctx)
	if err != nil {
		return FullRelease{}, err
	}
	best, ok := newest(releases)
	if !ok {
		return FullRelease{}, fmt.Errorf("no %s* release found", TagPrefix)
	}
	return best, nil
}

// Checker finds the newest `bex-cli/v*` release, remembering the answer —
// including a failed one — for checkInterval, and when the notice was last
// shown, in one state file.
type Checker struct {
	APIBase   string
	Repo      string // "owner/name"
	CachePath string // "" disables the cache
	Now       func() time.Time
}

// NewChecker assembles the production checker: bex's release channel, the
// test-only BEX_UPDATE_API_URL override, and the on-disk cache (dropped when
// the home directory is unresolvable).
func NewChecker(lookup func(string) (string, bool)) *Checker {
	apiBase := defaultAPIBase
	if v, _ := lookup(apiBaseEnv); v != "" {
		apiBase = v
	}
	cachePath := ""
	if home, err := os.UserHomeDir(); err == nil {
		cachePath = filepath.Join(home, ".bex", "cache", "bex-cli-update.json")
	}
	return &Checker{APIBase: apiBase, Repo: repo, CachePath: cachePath, Now: time.Now}
}

// state is the most recent lookup and when the notice was last shown,
// persisted between invocations (Render's internal/updatenotice state).
type state struct {
	CheckedAt time.Time `json:"checked_at"`
	// Release is the newest release seen, empty while no lookup succeeded.
	Release Release `json:"release"`
	// NotifiedAt is when the notice was last shown, zero if never.
	NotifiedAt time.Time `json:"notified_at,omitzero"`
}

// Latest returns the newest matching release for `bex --version`: the saved
// one when it was looked up within checkInterval, otherwise a fresh lookup. A
// failed lookup is recorded too, keeping the release seen before, so an
// offline or misbehaving network is retried at most once per checkInterval;
// an empty Release means nothing to report.
func (c *Checker) Latest() (Release, error) {
	saved, _ := c.readState()
	if c.Now().Sub(saved.CheckedAt) < checkInterval {
		return saved.Release, nil
	}
	next, err := c.refresh(context.Background(), saved)
	if err != nil {
		return Release{}, err
	}
	return next.Release, nil
}

// refresh looks the newest release up and records the attempt, merged into
// whatever is saved by then, so a notice another command showed meanwhile
// stays recorded. A lookup whose ctx was cancelled records nothing: the next
// command asks again.
func (c *Checker) refresh(ctx context.Context, previous state) (state, error) {
	best, err := c.latestRelease(ctx)
	if ctx.Err() != nil {
		return previous, ctx.Err()
	}
	next := c.updateState(previous, func(s *state) {
		s.CheckedAt = c.Now()
		if err == nil {
			s.Release = Release{Version: best.Version, URL: best.URL, PublishedAt: best.PublishedAt}
		}
	})
	return next, err
}

func (c *Checker) readState() (state, error) {
	var s state
	if c.CachePath == "" {
		return s, fmt.Errorf("no cache path")
	}
	data, err := os.ReadFile(c.CachePath)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return state{}, err
	}
	return s, nil
}

// updateState applies change to the saved state, or to fallback when nothing
// readable is saved, and saves the result, which it returns. Reading again
// first keeps what another command saved in the meantime.
func (c *Checker) updateState(fallback state, change func(*state)) state {
	// A lookup finishing late must not overwrite another command's
	// NotifiedAt between the read and the rename. Lock a stable sibling
	// because each write replaces the cache file itself.
	var locked bool
	if c.CachePath != "" && os.MkdirAll(filepath.Dir(c.CachePath), 0o700) == nil {
		if lock, err := os.OpenFile(c.CachePath+".lock", os.O_CREATE|os.O_RDWR, 0o600); err == nil {
			defer func() { _ = lock.Close() }()
			locked = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) == nil
		}
	}
	next := fallback
	if saved, err := c.readState(); err == nil {
		next = saved
	}
	change(&next)
	if locked {
		c.writeState(next)
	}
	return next
}

// writeState is best-effort: a read-only home must not break the CLI, and a
// lost write only means the next command looks the release up again. It
// replaces the file in one rename, so a command reading it concurrently never
// sees half of it.
func (c *Checker) writeState(s state) {
	if c.CachePath == "" {
		return
	}
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	dir := filepath.Dir(c.CachePath)
	tmp, err := os.CreateTemp(dir, filepath.Base(c.CachePath)+".*")
	if err != nil {
		return
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil || os.Rename(tmp.Name(), c.CachePath) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// fetchReleases lists the published, non-draft/prerelease bex-cli releases,
// normalizing each tag to a semver and capturing its assets. Malformed or
// out-of-namespace releases are skipped, never fatal.
func (c *Checker) fetchReleases(ctx context.Context) ([]FullRelease, error) {
	url := strings.TrimRight(c.APIBase, "/") + "/repos/" + c.Repo + "/releases?per_page=30"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list releases: HTTP %d", resp.StatusCode)
	}
	var releases []struct {
		TagName     string    `json:"tag_name"`
		HTMLURL     string    `json:"html_url"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	var out []FullRelease
	for _, r := range releases {
		if r.Draft || r.Prerelease || !strings.HasPrefix(r.TagName, TagPrefix) {
			continue
		}
		v, err := semver.ParseTolerant(strings.TrimPrefix(r.TagName, TagPrefix))
		if err != nil {
			continue
		}
		assets := make([]Asset, 0, len(r.Assets))
		for _, a := range r.Assets {
			assets = append(assets, Asset{Name: a.Name, URL: a.URL})
		}
		out = append(out, FullRelease{Version: v.String(), Tag: r.TagName, URL: r.HTMLURL, PublishedAt: r.PublishedAt, Assets: assets})
	}
	return out, nil
}

// newest returns the highest-semver release. ok is false for an empty slice.
func newest(releases []FullRelease) (FullRelease, bool) {
	var best FullRelease
	var bestVersion semver.Version
	found := false
	for _, r := range releases {
		v, err := semver.ParseTolerant(r.Version)
		if err != nil {
			continue
		}
		if !found || v.GT(bestVersion) {
			best, bestVersion, found = r, v, true
		}
	}
	return best, found
}

// Newer reports whether latest is a strictly newer version than current.
// Unparseable versions are never "newer" — the notice stays silent rather
// than nagging on malformed data.
func Newer(current, latest string) bool {
	cur, err := semver.ParseTolerant(current)
	if err != nil {
		return false
	}
	lat, err := semver.ParseTolerant(latest)
	if err != nil {
		return false
	}
	return lat.GT(cur)
}
