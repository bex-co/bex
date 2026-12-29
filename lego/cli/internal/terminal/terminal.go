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

// Package terminal makes text another person wrote safe to print.
package terminal

import (
	"io"
	"strings"

	rstrings "github.com/render-oss/cli/pkg/strings"
)

// Text is text as a terminal may show it: its colors stay, every other control
// sequence is dropped, as Render's CLI prints a log line. Each line is taken by
// itself, so a sequence left open ends with its line instead of taking the
// lines after it along.
func Text(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = rstrings.SanitizeTerminal(line)
	}
	return strings.Join(lines, "\n")
}

// Writer writes Text to W.
type Writer struct{ W io.Writer }

func (t Writer) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.W, Text(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}
