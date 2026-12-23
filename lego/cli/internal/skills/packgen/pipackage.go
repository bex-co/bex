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
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Pi installs a git source whole and takes no subdirectory, so `pi install
// https://github.com/bex-co/bex` clones all of bex-co/bex to reach PiDir
// through the root manifest, where Render's package is a repository of its
// own, render-oss/render-pi-plugin (w4/785). GeneratePiPackage writes the
// tree such a source holds at its root, a repository's or an npm package's:
// what Pi loads (the manifest, src, skills, LICENSE) and a README that names
// the source; .github/workflows/sync-plugins.yml publishes that tree to
// bex-co/bex-pi-plugin. The tests and the tooling they need stay in PiDir, where CI
// runs them.

// piSourceURL is the source PiDir's README installs from.
const piSourceURL = "https://github.com/bex-co/bex-pi-plugin"

// piRuntime are PiDir's paths Pi loads, copied as they are.
var piRuntime = []string{"src", "skills", "LICENSE"}

var (
	piGitSource = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
	piNPMSource = regexp.MustCompile(`^npm:((?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*)$`)
	// piCommand is a README command line that names piSourceURL.
	piCommand = regexp.MustCompile(`(?m)^(pi [a-z]+) ` + regexp.QuoteMeta(piSourceURL) + `$`)
)

// GeneratePiPackage writes bex's Pi package into out as a source of its own
// holds it, from PiDir under root. source is what `pi install` takes: a
// GitHub repository URL, which the manifest then names as the package's
// repository, or npm:<name>, which names the package. out must be empty or
// absent, because the tree is written whole, never merged into another.
func GeneratePiPackage(root, out, source string) error {
	if err := emptyOrAbsent(out); err != nil {
		return err
	}
	dir := filepath.Join(root, filepath.FromSlash(PiDir))
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return err
	}
	var pkg piPackage
	if err := json.Unmarshal(data, &pkg); err != nil {
		return err
	}
	switch {
	case piGitSource.MatchString(source):
		pkg.Repository = &piRepository{Type: "git", URL: "git+" + source + ".git"}
		pkg.Homepage = source + "#readme"
	case piNPMSource.MatchString(source):
		// The code still lives in PiDir, which the repository field names.
		pkg.Name = piNPMSource.FindStringSubmatch(source)[1]
	default:
		return fmt.Errorf("pi source %q is neither https://github.com/<owner>/<repo> nor npm:<name>", source)
	}
	files := map[string][]byte{}
	for _, p := range piRuntime {
		own, err := readFiles(os.DirFS(dir), p, p)
		if err != nil {
			return err
		}
		maps.Copy(files, own)
	}
	if files["package.json"], err = marshal(pkg); err != nil {
		return err
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return err
	}
	if files["README.md"], err = standaloneReadme(string(readme), source); err != nil {
		return err
	}
	return writeFiles(out, files)
}

// standaloneReadme turns PiDir's README into the one a package of its own
// carries: Install and every command name source, and Development sends
// changes to PiDir, where the package is generated and tested.
func standaloneReadme(readme, source string) ([]byte, error) {
	readme, err := replaceSections(readme, PiDir, map[string]string{
		"Install": "```bash\npi install " + source + "\n```\n\n" +
			"Pi installs the package's runtime dependencies, including its MCP adapter, so there is nothing else to install. " +
			"Restart Pi so it loads the package's skills and MCP adapter.\n",
		"Development": "This package is generated from [`" + PiDir + "`](" + homepage(PiDir) + ") in bex's repository, " +
			"where its tests run. Open issues and pull requests there.\n",
	})
	if err != nil {
		return nil, err
	}
	return []byte(piCommand.ReplaceAllString(readme, "${1} "+source)), nil
}

// replaceSections replaces the body of each `## <heading>` section of dir's
// README with replace[heading], and fails when one is missing, rather than
// ship the monorepo's install steps to a source of its own.
func replaceSections(readme, dir string, replace map[string]string) (string, error) {
	sections := strings.Split(readme, "\n## ")
	replace = maps.Clone(replace)
	for i, section := range sections[1:] {
		heading, _, _ := strings.Cut(section, "\n")
		if body, ok := replace[heading]; ok {
			sections[i+1] = heading + "\n\n" + body
			delete(replace, heading)
		}
	}
	for heading := range replace {
		return "", fmt.Errorf("%s/README.md has no ## %s section", dir, heading)
	}
	return strings.Join(sections, "\n## "), nil
}

// emptyOrAbsent refuses an out directory that holds anything: a tree of its
// own is written whole, never merged into another or over a checkout.
func emptyOrAbsent(out string) error {
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", out)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// writeFiles writes files, keyed by slash paths, under out.
func writeFiles(out string, files map[string][]byte) error {
	for name, data := range files {
		if err := writeFile(filepath.Join(out, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	return nil
}
