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

// Package output makes a bex-native command fail when its standard output
// could not be written, as every command of the imported Render CLI does: a
// script that saves a listing to a full disk must not go on with an empty file
// (w8-routine/624).
//
// The commands print a line at a time and drop each print's error. Guard keeps
// the first one for them, so a new command cannot forget to.
package output

import (
	"io"
	"sync"

	"github.com/spf13/cobra"

	"github.com/bex-co/bex/lego/cli/internal/usage"
)

// GuardedAnnotation marks a command Guard covers.
const GuardedAnnotation = "bex.co/output-guarded"

// Guard makes every command of root's tree that ran without an error, but
// whose standard output met a write error, return that error. A command that
// failed keeps its own error, and so its exit code.
//
// A reader that went away (`bex s3 ls | head -1`) is not such an error: the Go
// runtime ends the process on SIGPIPE, with nothing said.
//
// Help is left to cobra, which reports the write error itself and exits 0 for
// Render's commands too, and which reads the terminal's width from the
// unwrapped output. So a group that only prints its help is not covered, nor
// is a command that parses no flags (`bex edit`), whose own help is all it
// prints.
func Guard(root *cobra.Command) {
	for _, sub := range root.Commands() {
		Guard(sub)
	}
	run := root.RunE
	if run == nil || usage.HelpOnly(root) || root.DisableFlagParsing {
		return
	}
	if root.Annotations == nil {
		root.Annotations = map[string]string{}
	}
	root.Annotations[GuardedAnnotation] = "true"
	root.RunE = func(c *cobra.Command, args []string) error {
		out := c.OutOrStdout()
		kept := &firstError{w: out}
		c.SetOut(kept)
		defer c.SetOut(out)
		if err := run(c, args); err != nil {
			return err
		}
		return kept.get()
	}
}

// firstError writes to w and keeps the first error a write met. Transfers
// print from several goroutines.
type firstError struct {
	w   io.Writer
	mu  sync.Mutex
	err error
}

func (f *firstError) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.err == nil {
			f.err = err
		}
	}
	return n, err
}

func (f *firstError) get() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}
