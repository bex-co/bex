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

package update

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/blang/semver/v4"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/style"
)

// The post-command notice follows Render CLI's own (render-oss/cli
// internal/updatenotice since v2.38.0) for bex releases: the same audience,
// cadence, waits and layout, with bex's upgrade command and release page.
const (
	// checkInterval is how long a lookup result, success or failure, is
	// reused before GitHub is asked again.
	checkInterval = 4 * time.Hour
	// notifyInterval is the least time between two notices.
	notifyInterval = 24 * time.Hour
	// exitGracePeriod is how long Show waits for a lookup still running when
	// the command finishes. After that the lookup is cancelled, nothing is
	// recorded, and the next command tries again: a quick command does not
	// wait on GitHub.
	exitGracePeriod = 300 * time.Millisecond
	// homebrewGracePeriod holds the notice back for a Homebrew install until
	// `brew upgrade bex` can find the release: Homebrew refreshes a tap only
	// every so often.
	homebrewGracePeriod = 6 * time.Hour
)

// Conditions are the runtime facts that decide whether the notice may run.
type Conditions struct {
	// Interactive reports whether a person is at the terminal: every stream is
	// a TTY, the terminal is not dumb, and the CLI is not running in CI.
	Interactive bool
	// Agent reports whether an AI coding agent runs the CLI, outside CI.
	// Agents get the notice as one plain line, terminal or not.
	Agent bool
	// Disabled reports an opt-out: BEX_NO_UPDATE_NOTIFIER, or the user's own
	// RENDER_CLI_DISABLE_UPDATE_NOTIFIER.
	Disabled bool
}

// Install is how the running binary upgrades.
type Install struct {
	// Command upgrades this install: `bex upgrade`, or `brew upgrade bex`.
	Command string
	// Homebrew holds the notice back for homebrewGracePeriod after a release.
	Homebrew bool
}

// Check is a post-command update check started by Start. A nil *Check is
// valid and never shows anything.
type Check struct {
	checker *Checker
	current semver.Version
	install Install
	line    bool
	cancel  context.CancelFunc
	done    chan struct{}
	// state is the lookup result. It is written before done is closed and
	// must only be read after.
	state state
}

// Start begins the check for currentVersion, returning nil when no notice can
// show on this run. A run with neither a person at the terminal nor an agent,
// an opted-out run, a dev build, or a run within a day of the last notice
// makes no request; a lookup younger than checkInterval is reused without one.
// detect reports how the binary upgrades; it runs only for a run that may tell.
func Start(conditions Conditions, checker *Checker, currentVersion string, detect func() Install) *Check {
	if (!conditions.Interactive && !conditions.Agent) || conditions.Disabled {
		return nil
	}
	current, err := semver.ParseTolerant(currentVersion)
	if err != nil {
		// A dev build has nothing to compare against.
		return nil
	}
	cached, _ := checker.readState()
	now := checker.Now()
	if now.Sub(cached.NotifiedAt) < notifyInterval {
		return nil
	}

	c := &Check{
		checker: checker,
		current: current,
		install: detect(),
		line:    conditions.Agent,
		done:    make(chan struct{}),
	}
	if now.Sub(cached.CheckedAt) < checkInterval {
		c.state = cached
		c.cancel = func() {}
		close(c.done)
		return c
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go func() {
		defer close(c.done)
		c.state, _ = checker.refresh(ctx, cached)
	}()
	return c
}

// Cancel stops a lookup still in flight and waits for it to return, for a run
// that will not show the notice. A cancelled lookup records nothing, so the
// next run checks again.
func (c *Check) Cancel() {
	if c == nil {
		return
	}
	c.cancel()
	<-c.done
}

// Show prints the notice to w when a newer release exists, then records that
// it was shown so the next notice waits a day. It waits at most
// exitGracePeriod for a lookup still in flight, and reports whether the
// notice was printed.
func (c *Check) Show(w io.Writer) bool {
	if c == nil {
		return false
	}
	select {
	case <-c.done:
	case <-time.After(exitGracePeriod):
		c.Cancel()
		return false
	}
	c.cancel()

	latest := c.state.Release
	if !Newer(c.current.String(), latest.Version) {
		return false
	}
	now := c.checker.Now()
	if c.install.Homebrew && now.Sub(latest.PublishedAt) < homebrewGracePeriod {
		return false
	}
	// Another command may have shown the notice since Start read the state.
	if saved, err := c.checker.readState(); err == nil && now.Sub(saved.NotifiedAt) < notifyInterval {
		return false
	}

	stream := command.NewStream(w)
	var err error
	if c.line {
		_, err = fmt.Fprintln(stream, RenderLine(c.current.String(), latest, c.install.Command))
	} else {
		_, err = fmt.Fprintf(stream, "\n%s\n", Render(stream, c.current.String(), latest, c.install.Command))
	}
	if err != nil {
		return false
	}
	c.checker.updateState(c.state, func(s *state) { s.NotifiedAt = now })
	return true
}

// Render returns the notice for moving from current to latest as three lines:
// the versions, how to upgrade, and the release notes, in Render's colors when
// s is a terminal and plain otherwise.
func Render(s *command.Stream, current string, latest Release, upgrade string) string {
	r := s.Renderer()
	heading := r.NewStyle().Foreground(style.ColorWarning).Bold(true).Render("Update available:")
	old := r.NewStyle().Foreground(style.ColorDeprioritized).Render("v" + current)
	arrow := r.NewStyle().Foreground(style.ColorWarning).Render("→")
	changed := r.NewStyle().Foreground(style.ColorOK).Bold(true).Render
	return fmt.Sprintf("%s %s %s v%s\nTo upgrade, run: %s\nRelease notes: %s",
		heading, old, arrow, highlightChanged(current, latest.Version, changed),
		r.NewStyle().Bold(true).Render(upgrade), latest.URL)
}

// RenderLine returns the notice as one uncolored line, for AI agents and other
// readers that are not a person at a terminal.
func RenderLine(current string, latest Release, upgrade string) string {
	return fmt.Sprintf("Update available: v%s → v%s. To upgrade, run: %s. Release notes: %s",
		current, latest.Version, upgrade, latest.URL)
}

// RenderStatus returns the update status `bex --version` prints: the notice
// when latest is newer than current, or a short confirmation otherwise. With
// line set, the notice is RenderLine's single line.
func RenderStatus(s *command.Stream, current string, latest Release, upgrade string, line bool) string {
	switch {
	case !Newer(current, latest.Version):
		return s.Renderer().NewStyle().Foreground(style.ColorOK).Render("You are using the latest version")
	case line:
		return RenderLine(current, latest, upgrade)
	default:
		return Render(s, current, latest, upgrade)
	}
}

// highlightChanged returns latest with each dot-separated component that
// differs from the same component of current passed through highlight, so
// 0.8.0 → 0.9.0 draws attention to "9" alone.
func highlightChanged(current, latest string, highlight func(...string) string) string {
	currentParts := strings.Split(current, ".")
	latestParts := strings.Split(latest, ".")
	for i, part := range latestParts {
		if i >= len(currentParts) || currentParts[i] != part {
			latestParts[i] = highlight(part)
		}
	}
	return strings.Join(latestParts, ".")
}
