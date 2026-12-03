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

package packgen

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// examplePiSource stands for the source of its own w4/785 asks the user for.
const examplePiSource = "https://github.com/bex-co/bex-pi-plugin"

// piPackageOfItsOwn writes the checkout's Pi package for source into a new
// directory and returns it.
func piPackageOfItsOwn(t *testing.T, source string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "pi")
	if err := GeneratePiPackage(repoRoot, out, source); err != nil {
		t.Fatal(err)
	}
	return out
}

// readmeSection is the body of README section heading, "" when absent.
func readmeSection(readme, heading string) string {
	_, after, ok := strings.Cut(readme, "\n## "+heading+"\n")
	if !ok {
		return ""
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return body
}

// A repository of its own holds at its root exactly what Pi loads from PiDir
// (w4/785): the manifest with its pi paths unchanged, src, the skills and the
// LICENSE, and a README that names the repository. Pi installs it whole, so
// nothing else goes in: the tests and their tooling stay in PiDir.
func TestPiPackageOfItsOwn(t *testing.T) {
	out := piPackageOfItsOwn(t, examplePiSource)
	pi := filepath.Join(repoRoot, PiDir)

	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"LICENSE", "README.md", "package.json", "skills", "src"}; !slices.Equal(names, want) {
		t.Errorf("package root holds %v, want %v", names, want)
	}
	for _, p := range piRuntime {
		want, err := readFiles(os.DirFS(pi), p, p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readFiles(os.DirFS(out), p, p)
		if err != nil {
			t.Fatal(err)
		}
		if len(want) == 0 || !maps.EqualFunc(want, got, bytes.Equal) {
			t.Errorf("%s differs from %s/%s", p, PiDir, p)
		}
	}
	if n := skillCount(t, out); n != 20 {
		t.Errorf("package has %d skills, want the pack's 20", n)
	}

	raw, err := os.ReadFile(filepath.Join(out, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"node": ">=22.19.0"`)) {
		t.Errorf("package.json does not keep the engines range as written:\n%s", raw)
	}
	var own, src map[string]any
	readJSON(t, filepath.Join(out, "package.json"), &own)
	readJSON(t, filepath.Join(pi, "package.json"), &src)
	for _, key := range []string{"name", "version", "description", "keywords", "license", "type", "engines", "pi", "dependencies", "peerDependencies"} {
		a, _ := json.Marshal(src[key])
		b, _ := json.Marshal(own[key])
		if !bytes.Equal(a, b) || string(a) == "null" {
			t.Errorf("package.json %s = %s, want %s/package.json's %s", key, b, PiDir, a)
		}
	}
	var paths struct {
		Pi piResources `json:"pi"`
	}
	readJSON(t, filepath.Join(out, "package.json"), &paths)
	for _, p := range append(paths.Pi.Extensions, paths.Pi.Skills...) {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(p))); err != nil {
			t.Errorf("pi path %s: %v", p, err)
		}
	}
	// Pi installs a git source with --omit=dev, and nothing here runs the
	// scripts' tools: the package declares neither.
	for _, key := range []string{"scripts", "devDependencies", "private"} {
		if _, ok := own[key]; ok {
			t.Errorf("package.json sets %s", key)
		}
	}
	repo, _ := json.Marshal(own["repository"])
	if string(repo) != `{"type":"git","url":"git+https://github.com/bex-co/bex-pi-plugin.git"}` {
		t.Errorf("repository = %s, want the source", repo)
	}
	if own["homepage"] != examplePiSource+"#readme" {
		t.Errorf("homepage = %v, want the source's README", own["homepage"])
	}

	data, err := os.ReadFile(filepath.Join(out, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	for _, want := range []string{"pi install " + examplePiSource + "\n", "pi remove " + examplePiSource + "\n", "Restart Pi", homepage(PiDir)} {
		if !strings.Contains(readme, want) {
			t.Errorf("README does not contain %q", want)
		}
	}
	// What only a checkout of bex-co/bex can do, or only its clone costs.
	for _, monorepo := range []string{"pi install " + repository + "\n", "pi remove " + repository + "\n", "hack/plugins", "npm run verify", "1 GB"} {
		if strings.Contains(readme, monorepo) {
			t.Errorf("README still says %q", monorepo)
		}
	}
	source, err := os.ReadFile(filepath.Join(pi, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, heading := range []string{"What you get", "Auth", "Skills-only mode", "License"} {
		if body := readmeSection(string(source), heading); body == "" || readmeSection(readme, heading) != body {
			t.Errorf("README section %s differs from %s/README.md's", heading, PiDir)
		}
	}
}

// An npm package is named by its source, and its repository stays PiDir,
// where its code lives.
func TestPiPackageOfItsOwnOnNPM(t *testing.T) {
	out := piPackageOfItsOwn(t, "npm:@bex-co/pi-bex")
	var own, src map[string]any
	readJSON(t, filepath.Join(out, "package.json"), &own)
	readJSON(t, filepath.Join(repoRoot, PiDir, "package.json"), &src)
	if own["name"] != "@bex-co/pi-bex" {
		t.Errorf("name = %v, want @bex-co/pi-bex", own["name"])
	}
	for _, key := range []string{"repository", "homepage"} {
		a, _ := json.Marshal(src[key])
		b, _ := json.Marshal(own[key])
		if !bytes.Equal(a, b) {
			t.Errorf("%s = %s, want %s/package.json's %s", key, b, PiDir, a)
		}
	}
	readme, err := os.ReadFile(filepath.Join(out, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(readme, []byte("pi install npm:@bex-co/pi-bex\n")) {
		t.Errorf("README does not install npm:@bex-co/pi-bex:\n%s", readme)
	}
}

// A source pi install cannot take, or that would not be the package's root,
// is refused, and so is a directory that already holds files: the package is
// written whole, never over a checkout.
func TestPiPackageOfItsOwnRefuses(t *testing.T) {
	for _, source := range []string{
		"",
		repository + "/tree/main/" + PiDir,
		"git:github.com/bex-co/bex-pi-plugin",
		"https://gitlab.com/bex-co/bex-pi-plugin",
		"npm:@bex-co/pi-bex@1.0.0",
		"npm:Pi-Bex",
	} {
		if err := GeneratePiPackage(repoRoot, filepath.Join(t.TempDir(), "pi"), source); err == nil {
			t.Errorf("source %q accepted", source)
		}
	}
	out := t.TempDir()
	keep := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := GeneratePiPackage(repoRoot, out, examplePiSource); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("non-empty directory: err = %v, want a refusal", err)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "mine" {
		t.Errorf("a refused write touched %s: %q, %v", keep, data, err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 1 {
		t.Errorf("a refused write left %d entries", len(entries))
	}
}

// A README that lost a section the package rewrites fails, rather than
// shipping the monorepo's install steps to the package's users.
func TestStandaloneReadmeNeedsItsSections(t *testing.T) {
	for _, missing := range []string{"Install", "Development"} {
		readme := "# bex for Pi\n\nIntro.\n\n## Install\n\n```bash\npi install " + repository + "\n```\n\n## Development\n\nnpm ci\n"
		readme = strings.Replace(readme, "## "+missing+"\n", "## Other\n", 1)
		if _, err := standaloneReadme(readme, examplePiSource); err == nil || !strings.Contains(err.Error(), "## "+missing) {
			t.Errorf("README without %s: err = %v", missing, err)
		}
	}
}
