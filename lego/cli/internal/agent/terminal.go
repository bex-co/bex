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

package agent

import (
	"io"
	"strings"

	rstrings "github.com/render-oss/cli/pkg/strings"
	"github.com/spf13/cobra"
)

// terminalText is text as a terminal may show it: its colors stay, every
// other control sequence is dropped, as Render's CLI prints a log line. Each
// line is taken by itself, so a sequence left open ends with its line instead
// of taking the lines after it along.
func terminalText(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = rstrings.SanitizeTerminal(line)
	}
	return strings.Join(lines, "\n")
}

// terminalWriter writes terminalText to w.
type terminalWriter struct{ w io.Writer }

func (t terminalWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.w, terminalText(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// terminalError is an error whose message is terminalText; the exit code and
// the cause stay the wrapped error's.
type terminalError struct{ error }

func (e terminalError) Error() string { return terminalText(e.error.Error()) }
func (e terminalError) Unwrap() error { return e.error }

// withTerminalErrors makes c and its subcommands return terminalErrors: the
// root prints them, and they can quote a session's own failure text.
func withTerminalErrors(c *cobra.Command) {
	if run := c.RunE; run != nil {
		c.RunE = func(c *cobra.Command, args []string) error {
			if err := run(c, args); err != nil {
				return terminalError{err}
			}
			return nil
		}
	}
	for _, sub := range c.Commands() {
		withTerminalErrors(sub)
	}
}
