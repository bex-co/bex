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

package pintest

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Builder builds commands of the module at root as the image builds them,
// before or after a synthetic source edit.
type Builder struct {
	t        testing.TB
	root     string
	work     string
	commands []string
}

// NewBuilder builds commands (package paths such as "./cmd/staticserver")
// from the module at root.
func NewBuilder(t testing.TB, root string, commands ...string) *Builder {
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return &Builder{t: t, root: root, work: t.TempDir(), commands: commands}
}

// Go runs the go command in the module and returns its output.
func (b *Builder) Go(args ...string) string {
	b.t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = b.root
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if exit, ok := err.(*exec.ExitError); ok {
			stderr = string(exit.Stderr)
		}
		b.t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, stderr)
	}
	return string(out)
}

// Links lists the bex packages command links, the operator's commands aside.
func (b *Builder) Links(command string) []string {
	b.t.Helper()
	var links []string
	for dep := range strings.FieldsSeq(b.Go("list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", command)) {
		if strings.HasPrefix(dep, "github.com/bex-co/") && !strings.HasPrefix(dep, "github.com/bex-co/bex/lego/operator/cmd/") {
			links = append(links, dep)
		}
	}
	return links
}

// PackageDir is the source directory of the package at importPath.
func (b *Builder) PackageDir(importPath string) string {
	b.t.Helper()
	return strings.TrimSpace(b.Go("list", "-f", "{{.Dir}}", importPath))
}

// Overlay writes a build overlay that replaces each file with a copy in which
// each of its old/new pairs was replaced once, so the tree stays as it is, and
// returns the overlay's path.
func (b *Builder) Overlay(name string, edits map[string][][2]string) string {
	b.t.Helper()
	dir := filepath.Join(b.work, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		b.t.Fatal(err)
	}
	replace := map[string]string{}
	for file, pairs := range edits {
		source, err := os.ReadFile(file)
		if err != nil {
			b.t.Fatal(err)
		}
		for _, pair := range pairs {
			if !bytes.Contains(source, []byte(pair[0])) {
				b.t.Fatalf("%s no longer holds %q; edit something else here", file, pair[0])
			}
			source = bytes.Replace(source, []byte(pair[0]), []byte(pair[1]), 1)
		}
		edited := filepath.Join(dir, filepath.Base(file))
		if err := os.WriteFile(edited, source, 0o600); err != nil {
			b.t.Fatal(err)
		}
		replace[file] = edited
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		b.t.Fatal(err)
	}
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, overlay, 0o600); err != nil {
		b.t.Fatal(err)
	}
	return path
}

// Build builds every command, through overlay when it is set, and returns
// each binary's sha256 by name.
func (b *Builder) Build(name, overlay string) map[string][sha256.Size]byte {
	b.t.Helper()
	dir := filepath.Join(b.work, name+"-bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		b.t.Fatal(err)
	}
	args := []string{"build", "-o", dir + string(filepath.Separator)}
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	b.Go(append(args, b.commands...)...)
	sums := map[string][sha256.Size]byte{}
	for _, command := range b.commands {
		data, err := os.ReadFile(filepath.Join(dir, filepath.Base(command)))
		if err != nil {
			b.t.Fatal(err)
		}
		sums[filepath.Base(command)] = sha256.Sum256(data)
	}
	return sums
}
