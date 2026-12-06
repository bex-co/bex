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
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The wrapper's tests in internal/sandbox run this helper end to end against
// the shell's contract. These pin what they cannot reach: how the log copy
// cuts and marks what it reads, whatever the read boundaries.

// pieceWriter records each write separately, as the log pipe sees them.
type pieceWriter struct{ writes []string }

func (p *pieceWriter) Write(b []byte) (int, error) {
	p.writes = append(p.writes, string(b))
	return len(b), nil
}

// logged is what lineLog writes for input, fed in chunks of size.
func logged(input string, size int) []string {
	w := &pieceWriter{}
	l := &lineLog{w: w, mark: 'o'}
	for b := []byte(input); len(b) > 0; {
		n := min(size, len(b))
		l.write(b[:n])
		b = b[n:]
	}
	l.flush()
	return w.writes
}

func TestTheLogCopyMarksAndCutsLinesAsTheShellsAwkDoes(t *testing.T) {
	a := strings.Repeat("a", 9000)
	b := strings.Repeat("b", 4000)
	c := strings.Repeat("c", 8000)
	input := "one\n\n" + a + "\n" + b + "\n" + c + "\nlast"
	want := []string{
		"\x1eoone\n",
		"\x1eo\n", // an empty line is a marked empty line, as awk prints it
		"\x1eo" + a[:4000] + "\n", "\x1eo" + a[4000:8000] + "\n", "\x1eo" + a[8000:] + "\n",
		"\x1eo" + b + "\n", // exactly one piece: no empty piece after it
		"\x1eo" + c[:4000] + "\n", "\x1eo" + c[4000:] + "\n",
		"\x1eolast\n", // the unterminated last line is written as a line
	}
	for _, size := range []int{1, 7, 4000, 4096, 32 << 10} {
		if got := logged(input, size); !slices.Equal(got, want) {
			t.Fatalf("read %d bytes at a time: the log got %d writes, want %d:\n%q", size, len(got), len(want), got)
		}
	}
	// Every write is one piece and fits a pipe's atomic write.
	for _, w := range want {
		if len(w) > 4096 {
			t.Fatalf("a write of %d bytes would not be atomic", len(w))
		}
	}
	if got := logged("", 1); len(got) != 0 {
		t.Fatalf("no output logged %q", got)
	}
	if got := logged("x\n", 1); !slices.Equal(got, []string{"\x1eox\n"}) {
		t.Fatalf("a terminated last line logged %q, want it once", got)
	}
}

// brokenAfter accepts n writes, then fails as a stream whose client left.
type brokenAfter struct {
	n      int
	passed bytes.Buffer
}

func (b *brokenAfter) Write(p []byte) (int, error) {
	if b.n == 0 {
		return 0, errors.New("broken pipe")
	}
	b.n--
	return b.passed.Write(p)
}

// chunks reads one chunk per call, so each is passed on before the next.
type chunks struct{ parts []string }

func (c *chunks) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		return 0, os.ErrClosed
	}
	n := copy(p, c.parts[0])
	c.parts = c.parts[1:]
	return n, nil
}

// Render: "Disconnecting your client does not stop an executing command";
// once the stream fails, the log still gets everything after it.
func TestAStreamClosedMidCommandStopsOnlyTheStream(t *testing.T) {
	stream := &brokenAfter{n: 1}
	log := &pieceWriter{}
	copyStream(&chunks{parts: []string{"first\npart", "ial\n", "after\n"}}, stream, &lineLog{w: log, mark: 'e'})
	if got := stream.passed.String(); got != "first\npart" {
		t.Fatalf("the stream got %q, want the first read passed on at once, partial line included", got)
	}
	if want := []string{"\x1eefirst\n", "\x1eepartial\n", "\x1eeafter\n"}; !slices.Equal(log.writes, want) {
		t.Fatalf("the log got %q, want %q", log.writes, want)
	}
}

// A log that fails stops only the log copy; the stream goes on.
func TestALogThatFailsStopsOnlyTheCopy(t *testing.T) {
	stream := &bytes.Buffer{}
	copyStream(&chunks{parts: []string{"a\n", "b\n"}}, stream, &lineLog{w: &brokenAfter{n: 0}, mark: 'o'})
	if stream.String() != "a\nb\n" {
		t.Fatalf("the stream got %q", stream)
	}
}

// The starting directory is the record's, else $HOME, else /; PWD and
// OLDPWD are what the shell's cd exports.
func TestTheStartingDirectoryIsTheWrappers(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	// enterStartDir falls back to / whenever chdir("/root") fails: on macOS
	// /root does not exist, and on Linux runners running as a non-root user
	// /root is 0700 owned by root.
	rootUsable := os.Chdir("/root") == nil
	_ = os.Chdir(wd)
	work := t.TempDir()
	record := filepath.Join(t.TempDir(), "start-directory")
	home := t.TempDir()
	t.Setenv("HOME", home)
	cases := []struct {
		name, record, want string
	}{
		{"recorded", work + "\nignored\n", work},
		{"recorded without a newline", work, work},
		{"recorded with a dot-dot", work + "/x/..\n", work},
		{"relative", "app\n", "/root"},
		{"gone", work + "/gone\n", "/root"},
		{"no record", "", home},
	}
	for _, tc := range cases {
		_ = os.Remove(record)
		if tc.record != "" {
			if err := os.WriteFile(record, []byte(tc.record), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if tc.name == "recorded with a dot-dot" {
			if err := os.Mkdir(filepath.Join(work, "x"), 0o700); err != nil && !os.IsExist(err) {
				t.Fatal(err)
			}
		}
		want := tc.want
		if want == "/root" && !rootUsable {
			want = "/"
		}
		before, _ := os.Getwd()
		env := enterStartDir(record)
		got, _ := os.Getwd()
		if resolved, _ := filepath.EvalSymlinks(want); got != resolved && got != want {
			t.Errorf("%s: started in %q, want %q", tc.name, got, want)
		}
		if !slices.Contains(env, "PWD="+want) || !slices.Contains(env, "OLDPWD="+before) {
			t.Errorf("%s: env PWD/OLDPWD = %q, want PWD=%s OLDPWD=%s", tc.name, pwdVars(env), want, before)
		}
	}
	t.Setenv("HOME", "/nonexistent/bex-m790")
	_ = os.Remove(record)
	if env := enterStartDir(record); !slices.Contains(env, "PWD=/") {
		t.Errorf("without a usable home: %q, want /", pwdVars(env))
	}
}

func pwdVars(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return !strings.HasPrefix(kv, "PWD=") && !strings.HasPrefix(kv, "OLDPWD=")
	})
}
