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
	"archive/tar"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// sourceFixture is a checkout with what a repository can hold.
func sourceFixture(t *testing.T) (dir string, at time.Time) {
	t.Helper()
	dir, at = t.TempDir(), time.Date(2026, 12, 28, 23, 0, 0, 123456789, time.UTC)
	for path, mode := range map[string]os.FileMode{
		"package.json": 0o644, "bin/run.sh": 0o755, ".git/HEAD": 0o644, ".gitignore": 0o600,
		"vendor/lib/.git": 0o644, "nested/.git/config": 0o644, "nested/kept.txt": 0o640,
		"a dir/ünïcode\nname": 0o644, strings.Repeat("deep/", 60) + "file": 0o644,
	} {
		full := filepath.Join(dir, path)
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		must(t, os.WriteFile(full, []byte("body of "+path), mode))
		must(t, os.Chmod(full, mode))
		must(t, os.Chtimes(full, at, at))
	}
	must(t, os.Symlink("../package.json", filepath.Join(dir, "bin/link")))
	must(t, os.Symlink("/nowhere", filepath.Join(dir, "dangling")))
	return dir, at
}

// The archive holds the tree `COPY . .` copies: nativeDockerignore leaves out
// every .git but the checkout's own, and a COPY gives every file to root.
func TestTheSourceArchiveHoldsWhatACopyWould(t *testing.T) {
	dir, at := sourceFixture(t)
	archive := filepath.Join(t.TempDir(), "made", "source.tar")
	must(t, PackNativeSource(dir, archive))
	f, err := os.Open(archive)
	must(t, err)
	defer func() { _ = f.Close() }()
	got := map[string]string{}
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		must(t, err)
		if h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" {
			t.Errorf("%q belongs to %d:%d %q:%q, want root", h.Name, h.Uid, h.Gid, h.Uname, h.Gname)
		}
		body, err := io.ReadAll(r)
		must(t, err)
		switch h.Typeflag {
		case tar.TypeReg:
			if !h.ModTime.Equal(at) {
				t.Errorf("%q was changed %s, want %s", h.Name, h.ModTime, at)
			}
			got[h.Name] = h.FileInfo().Mode().String() + " " + string(body)
		case tar.TypeSymlink:
			got[h.Name] = "-> " + h.Linkname
		case tar.TypeDir:
			if !strings.HasPrefix(h.Name, "deep/") {
				got[h.Name] = "dir"
			}
		default:
			t.Errorf("%q has type %q", h.Name, h.Typeflag)
		}
	}
	deep := strings.Repeat("deep/", 60) + "file"
	want := map[string]string{
		"package.json": "-rw-r--r-- body of package.json", ".gitignore": "-rw------- body of .gitignore",
		"bin/": "dir", "bin/run.sh": "-rwxr-xr-x body of bin/run.sh", "bin/link": "-> ../package.json", "dangling": "-> /nowhere",
		".git/": "dir", ".git/HEAD": "-rw-r--r-- body of .git/HEAD", "vendor/": "dir", "vendor/lib/": "dir",
		"nested/": "dir", "nested/kept.txt": "-rw-r----- body of nested/kept.txt",
		"a dir/": "dir", "a dir/ünïcode\nname": "-rw-r--r-- body of a dir/ünïcode\nname", deep: "-rw-r--r-- body of " + deep,
	}
	if !maps.Equal(got, want) {
		t.Errorf("the archive holds\n%q\nwant\n%q", got, want)
	}
}

// A checkout the archive cannot stand for leaves none behind, so its build
// copies the source as before.
func TestASourceThatCannotBePackedLeavesNoArchive(t *testing.T) {
	dir, _ := sourceFixture(t)
	fifo := t.TempDir()
	must(t, syscall.Mkfifo(filepath.Join(fifo, "pipe"), 0o644))
	for name, tc := range map[string]struct {
		dir string
		max int64
	}{
		"over the bound": {dir, 40}, "empty": {t.TempDir(), nativeSourceMaxBytes},
		"a pipe": {fifo, nativeSourceMaxBytes}, "missing": {filepath.Join(dir, "absent"), nativeSourceMaxBytes},
	} {
		archive := filepath.Join(t.TempDir(), "source.tar")
		if err := packNativeSource(tc.dir, archive, tc.max); err == nil {
			t.Errorf("%s: packed", name)
		}
		if _, err := os.Stat(archive); !os.IsNotExist(err) {
			t.Errorf("%s: an archive is left (%v)", name, err)
		}
	}
}

// Every runtime's Dockerfile adds the archive in place of its copy, in the
// same place, and keeps the key its dependency directories are stored under.
func TestTheArchiveTakesTheCopysPlaceInEveryRecipe(t *testing.T) {
	key := func(dockerfile string) string {
		t.Helper()
		line, _, _ := strings.Cut(xdgSeed[strings.Index(xdgSeed, "bex_deps_key=$(sed"):], "\n")
		out, err := exec.Command("sh", "-c", strings.ReplaceAll(line, "/native/Dockerfile", dockerfile)+"\nprintf %s \"$bex_deps_key\"").Output()
		must(t, err)
		return string(out)
	}
	recipes := make([]Options, 0, 2+len(nativeToolchains))
	recipes = append(recipes, Options{Runtime: nativeNodeRuntime, StaticSite: true}, Options{Runtime: nativeNodeRuntime, RootDir: "examples/hello-node"})
	for _, runtime := range slices.Sorted(maps.Keys(nativeToolchains)) {
		recipes = append(recipes, Options{Runtime: runtime})
	}
	seen := map[string]bool{}
	for _, o := range recipes {
		o.Builder, o.StartCommand, o.BuildCommand = BuilderNative, "start", "make"
		path := filepath.Join(t.TempDir(), "Dockerfile")
		before := nativeDockerfile(o)
		must(t, os.WriteFile(path, []byte(before), 0o600))
		copied := key(path)
		must(t, AddNativeSource(path))
		after, err := os.ReadFile(path)
		must(t, err)
		if want := strings.Replace(before, "\nCOPY . .\n", "\nADD source.tar .\n", 1); string(after) != want || want == before {
			t.Errorf("%s: the recipe became\n%s", o.Runtime, after)
		}
		if added := key(path); added != copied || len(added) != 64 {
			t.Errorf("%s: the dependency key moved from %q to %q", o.Runtime, copied, added)
		}
		seen[copied] = true
	}
	if len(seen) < 2 {
		t.Errorf("every recipe has the one key %v", seen)
	}

	path := filepath.Join(t.TempDir(), "Dockerfile")
	for before, want := range map[string]string{
		"FROM a\nCOPY src .\n":         "",
		"FROM a\nCOPY . .\nCOPY . .\n": "FROM a\nADD source.tar .\nCOPY . .\n", // the second is the service's
	} {
		must(t, os.WriteFile(path, []byte(before), 0o600))
		if err := AddNativeSource(path); (err != nil) != (want == "") {
			t.Errorf("%q: %v", before, err)
		}
		if after, _ := os.ReadFile(path); string(after) != cmp.Or(want, before) {
			t.Errorf("%q became %q", before, after)
		}
	}
}

// The buildkit phase reads the archive's directory as its context exactly when
// the Dockerfile adds the archive, whatever the resolve phase left on disk.
func TestTheArchiveIsTheContextOnlyWhenTheRecipeAddsIt(t *testing.T) {
	o := cachedNativeOptions("https://example.test/repo")
	o.RootDir = "examples/hello-node"
	spec := BuildJob(o, "example.test/build:1").Spec.Template.Spec
	resolver := containerByName(spec.InitContainers, nativeResolveContainer)
	if resolver == nil || !slices.ContainsFunc(resolver.Env, func(e corev1.EnvVar) bool { return e.Name == NativeSourceEnv && e.Value == sourceMount }) {
		t.Fatalf("the resolve phase is not told to pack %s: %+v", sourceMount, resolver)
	}
	buildkit := containerByName(append(spec.InitContainers, spec.Containers...), buildkitPhase)
	if !strings.Contains(buildkit.Command[3], nativeSourceContext) {
		t.Fatal("the buildkit phase does not look for the archive")
	}
	for line, want := range map[string]string{
		"COPY . .":         "--local context=/source",
		"ADD source.tar .": "--local context=/source --local context=/native/source",
		"ADD sourceXtar .": "--local context=/source",
	} {
		path := filepath.Join(t.TempDir(), "Dockerfile")
		must(t, os.WriteFile(path, []byte("FROM a\n"+line+"\nRUN b\n"), 0o600))
		script := strings.ReplaceAll(nativeSourceContext, "/native/Dockerfile", path) + `echo "$*"`
		out, err := exec.Command("sh", "-euc", script, "sh", "--local", "context=/source").Output()
		must(t, err)
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("%q: buildctl gets %q, want %q", line, got, want)
		}
	}
}

// The pinned BuildKit makes one tree of the archive and of the copy it stands
// for: the names, contents, modes, owners, links and times.
func TestBuildKitMakesTheSameTreeOfTheArchiveAsOfTheCopy(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	source, _ := sourceFixture(t)
	native, out := t.TempDir(), t.TempDir()
	must(t, os.Chmod(out, 0o777))
	must(t, PackNativeSource(source, filepath.Join(native, "source", nativeSourceArchiveName)))
	dockerfile := filepath.Join(native, "Dockerfile")
	must(t, os.WriteFile(dockerfile+".dockerignore", []byte(nativeDockerignore), 0o644))
	must(t, os.WriteFile(dockerfile, []byte("FROM scratch\nWORKDIR /src\n"+nativeSourceCopyLine+"\n"), 0o644))
	tree := func(name string) map[string]string {
		t.Helper()
		must(t, os.Chmod(dockerfile, 0o644))
		log, err := exec.Command("docker", "run", "--rm", "--privileged", "--network", "none", "--entrypoint", "sh",
			"-v", source+":"+sourceMount+":ro", "-v", native+":/native:ro", "-v", out+":/out", defaultBuildkitImage,
			"-euc", nativeSourceContext+`buildctl-daemonless.sh "$@"`, "sh", "build", "--frontend", "dockerfile.v0",
			"--local", "context="+sourceMount, "--local", "dockerfile=/native", "--output", "type=tar,dest=/out/"+name).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, log)
		}
		f, err := os.Open(filepath.Join(out, name))
		must(t, err)
		defer func() { _ = f.Close() }()
		entries := map[string]string{}
		for r := tar.NewReader(f); ; {
			h, err := r.Next()
			if errors.Is(err, io.EOF) {
				return entries
			}
			must(t, err)
			body, err := io.ReadAll(r)
			must(t, err)
			if h.Name == "src/" {
				h.ModTime = time.Time{} // the working directory's, each build's own
			}
			entries[h.Name] = fmt.Sprintf("%c %s %d:%d %s %s %q", h.Typeflag, h.FileInfo().Mode(), h.Uid, h.Gid, h.ModTime.UTC(), h.Linkname, body)
		}
	}
	copied := tree("copied.tar")
	must(t, AddNativeSource(dockerfile))
	added := tree("added.tar")
	if len(copied) < 10 {
		t.Fatalf("the copy made only %v", copied)
	}
	for name := range maps.Keys(copied) {
		if copied[name] != added[name] {
			t.Errorf("%q: a copy makes\n%s\nthe archive\n%s", name, copied[name], added[name])
		}
	}
	if len(added) != len(copied) {
		t.Errorf("the archive makes %d entries, a copy %d", len(added), len(copied))
	}
}
