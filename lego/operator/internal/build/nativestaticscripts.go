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

package build

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/bex-co/bex/lego/types/toolchains"
)

// How many scripts one build command may make the resolve phase follow, and
// how large each may be.
const (
	nativeStaticScripts     = 50
	nativeStaticScriptBytes = 64 << 10
)

// nativeScriptRunners are the commands that run a package.json's scripts by
// name.
var nativeScriptRunners = []string{"npm", "yarn", "pnpm", "bun"}

// nativeStaticCommandText is a static site's buildCommand followed by the
// text of the scripts it runs, and of the scripts those run, so a tool named
// only in one asks for that tool as the command itself does (commandRuns):
// Render's static image sets Python, Poetry and uv up when anything in the
// build first runs them. A script is a word that names a shell script, or any
// file with a #! line, in the directory the command is in (the service's root
// directory, then where `cd` goes), or a package.json script that npm, Yarn,
// pnpm or Bun runs by name, with its pre and post scripts. A path a variable
// builds and a program that starts others (make, a .js file) are not followed.
//
// The repository is the tenant's: nothing outside sourceDir is read, and no
// file that is a symbolic link.
func nativeStaticCommandText(sourceDir, buildCommand string) string {
	root, err := os.OpenRoot(sourceDir)
	if err != nil {
		return buildCommand
	}
	defer func() { _ = root.Close() }()
	type script struct{ text, dir string }
	var text strings.Builder
	packages, judged, followed := map[string]map[string]string{}, map[string]bool{}, 0
	for queue := []script{{buildCommand, "."}}; len(queue) > 0; queue = queue[1:] {
		text.WriteString(queue[0].text + "\n")
		// follow queues the script id names, once.
		follow := func(id, dir string, body func() string) {
			if judged[id] || followed == nativeStaticScripts {
				return
			}
			judged[id] = true
			if body := body(); body != "" {
				followed++
				queue = append(queue, script{body, dir})
			}
		}
		dir, words := queue[0].dir, commandWords(queue[0].text)
		var scripts map[string]string
		for i, word := range words {
			switch {
			case i > 0 && words[i-1] == "cd":
				dir, scripts = path.Join(dir, word), nil
			case slices.Contains(nativeScriptRunners, word):
				if _, read := packages[dir]; !read {
					packages[dir] = packageScripts(root, dir)
				}
				scripts = packages[dir]
			case scripts[word] != "":
				for _, name := range []string{"pre" + word, word, "post" + word} {
					follow(dir+" "+name, dir, func() string { return scripts[name] })
				}
			case !path.IsAbs(word):
				file := path.Join(dir, word)
				follow(file, dir, func() string { return shellScript(root, file) })
			}
		}
	}
	return text.String()
}

// packageScripts is the scripts of dir's package.json.
func packageScripts(root *os.Root, dir string) map[string]string {
	raw := readRegular(root, path.Join(dir, packageJSON), toolchains.MaxVersionFileBytes)
	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	_ = json.Unmarshal(raw, &manifest) // what it could read: npm reports the rest
	return manifest.Scripts
}

// shellScript is file without its comment lines, when file is a script: a .sh
// or .bash file, or one with a #! line, which stays, since it names what runs
// the file. Any other file is "".
func shellScript(root *os.Root, file string) string {
	body := string(readRegular(root, file, nativeStaticScriptBytes))
	if !strings.HasPrefix(body, "#!") && !slices.Contains([]string{".sh", ".bash"}, path.Ext(file)) {
		return ""
	}
	lines := slices.DeleteFunc(strings.Split(body, "\n"), func(line string) bool {
		line = strings.TrimSpace(line)
		return strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#!")
	})
	return strings.Join(lines, "\n")
}

// readRegular is a regular file of at most limit bytes under root, else nil,
// as is a path that leaves root.
func readRegular(root *os.Root, file string, limit int64) []byte {
	info, err := root.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	raw, err := root.ReadFile(file)
	if err != nil {
		return nil
	}
	return raw
}

// commandWords splits a shell command at blanks, quotes, backquotes and the
// shell's ;, &, |, <, >, ( and ).
func commandWords(command string) []string {
	return strings.FieldsFunc(command, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(";&|<>()`'\"", r) })
}
