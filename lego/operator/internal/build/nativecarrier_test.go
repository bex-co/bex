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
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// carrierOptions is a Node static site publishing publishPath.
func carrierOptions(publishPath string) Options {
	o := nativeOptions()
	o.StaticSite, o.Runtime, o.StartCommand, o.StaticPublishPath = true, "", "", publishPath
	return o
}

// carrierCopy is the one step that brings files into the carrier: from the
// staged source tree to the source tree, never to the image's root.
const carrierCopy = "COPY --from=static-build /opt/bex/static-out/opt/render/project/src/ /opt/render/project/src/\n"

// A static site's image is the carrier (w37/m1138): the build runs in a stage
// named static-build, and the image is busybox holding the publish directory
// at the path extract reads it from, in the working directory extract runs
// in. It takes the source tree alone from the build, so every other file of
// the image is busybox's own. A web service's recipe keeps its single unnamed
// stage.
func TestAStaticSitesImageCarriesItsPublishDirectoryAlone(t *testing.T) {
	o := carrierOptions("dist")
	df := nativeDockerfile(o)
	base := nativeToolchains[nativeNodeRuntime].defaultImage()
	if strings.Count(df, "\nFROM ") != 2 || !strings.Contains(df, "\nFROM "+base+nativeStaticBuildAlias+"\n") {
		t.Fatalf("a static recipe's stages are not the named build and the carrier:\n%s", df)
	}
	wantEnd := "FROM " + nativePreparerImage + "\nWORKDIR " + NativeWorkdir + "\n" + carrierCopy
	if !strings.HasSuffix(df, wantEnd) {
		t.Fatalf("the carrier stage is not the image's end:\n%s", df)
	}
	staging := df[strings.LastIndex(df, "\nRUN ")+1 : strings.Index(df, "\nFROM "+nativePreparerImage)]
	if staging < "RUN [" || strings.Index(df, "RUN --mount=type=secret,id=render-env") > strings.Index(df, staging) {
		t.Fatalf("the staging step is not an exec-form step after the build command:\n%s", df)
	}
	for _, unwanted := range []string{"CMD ", "ENV PORT", "ENTRYPOINT"} {
		if strings.Contains(df[strings.Index(df, "\nFROM "+nativePreparerImage):], unwanted) {
			t.Errorf("the carrier stage has %q", unwanted)
		}
	}
	if web := nativeDockerfile(nativeOptions()); strings.Contains(web, nativeStaticBuildAlias) || strings.Count(web, "\nFROM ") != 1 {
		t.Errorf("a web service's recipe changed:\n%s", web)
	}
	if DefaultNativeBaseAnnotations(o) != nil {
		t.Error("the carrier names a toolchain base it is not on")
	}
}

// A publish directory that does not resolve under the source tree (an
// absolute path elsewhere, ".." above it, none at all), or whose path passes
// through a directory outside it, which the carrier does not hold, keeps the
// build's whole filesystem as the image, where extract reads it as before.
func TestAPublishDirectoryOutsideTheSourceTreeKeepsTheWholeImage(t *testing.T) {
	for _, publishPath := range []string{"/", "/srv/site", "..", "../../x", "  ", "", "/srv/../opt/render/project/src/dist", "../other/../src/dist"} {
		o := carrierOptions(publishPath)
		if publishPath == ".." {
			o.RootDir = ""
		}
		df := nativeDockerfile(o)
		if strings.Contains(df, nativeStaticBuildAlias) || strings.Count(df, "\nFROM ") != 1 || DefaultNativeBaseAnnotations(o) == nil {
			t.Errorf("publish path %q got the carrier:\n%s", publishPath, df)
		}
	}
	for _, publishPath := range []string{"/opt/render/project/src/dist", "web/../dist", ".", "../src/dist", "../../project/src"} {
		if _, carried := nativeStaticCarrier(carrierOptions(publishPath)); !carried {
			t.Errorf("publish path %q under the source tree kept the whole image", publishPath)
		}
	}
	o := carrierOptions("..")
	o.RootDir = "web"
	if _, carried := nativeStaticCarrier(o); !carried {
		t.Error("a root directory's parent is the source tree, which the carrier holds")
	}
}

// extractScript is the publish Job's extract step, as it runs in the image.
const extractScript = `set -e
if [ ! -d "$PUBLISH_PATH" ]; then exit 65; fi
cp -RP "$PUBLISH_PATH"/. "$OUT"/`

// The carrier holds what extract copies out of the whole image, whatever the
// publish path: spaces, quotes, globs and $, a "..", a trailing slash, a
// top-level symlink (followed) and links inside (kept), a root directory's
// parent; and a publish directory that does not exist is missing from it, so
// extract still fails with Render's exit. Each case builds the whole image's
// tree on disk, runs the carrier's staging step in it, and runs extract in
// both trees.
func TestTheCarrierHoldsWhatExtractCopiesFromTheWholeImage(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	for name, tc := range map[string]struct {
		rootDir, publishPath string
	}{
		"plain":            {"", "dist"},
		"trailing slash":   {"", "./dist/"},
		"quoted":           {"", `out dir/../site 'x' "y" $HOME`},
		"glob":             {"", "glob*?[x]"},
		"through a link":   {"", "via/../dist"},
		"top-level link":   {"", "linked"},
		"leading dash":     {"", "-dash"},
		"root":             {"", "."},
		"root dir":         {"web", "build"},
		"root dir parent":  {"web", ".."},
		"missing":          {"", "nope"},
		"missing in link":  {"", "linked/nope"},
		"absolute in tree": {"", NativeWorkdir + "/dist"},
	} {
		t.Run(name, func(t *testing.T) {
			o := carrierOptions(tc.publishPath)
			o.RootDir = tc.rootDir
			end, carried := nativeStaticCarrier(o)
			if !carried {
				t.Fatalf("publish path %q kept the whole image", tc.publishPath)
			}
			tmp := t.TempDir()
			whole, out := filepath.Join(tmp, "whole"), filepath.Join(tmp, "out")
			workdir := whole + nativeSourceDir(o)
			repo := whole + NativeWorkdir
			for name, body := range map[string]string{
				"dist/index.html": "d", "dist/a/b.txt": "b", "out dir/x": "o", "site 'x' \"y\" $HOME/index.html": "q",
				"glob*?[x]/g.html": "g", "-dash/i.html": "-", "build/out/o.html": "o", "web/build/w.html": "w",
				"elsewhere/deep/k": "k", "README.md": "r",
			} {
				writeFile(t, filepath.Join(repo, filepath.FromSlash(name)), body)
			}
			must(t, os.Symlink("../index.html", filepath.Join(repo, "dist", "a", "up.html")))
			must(t, os.Symlink("build/out", filepath.Join(repo, "linked")))
			must(t, os.Symlink("elsewhere/deep", filepath.Join(repo, "via")))
			must(t, os.MkdirAll(filepath.Join(repo, "elsewhere", "dist"), 0o755))
			writeFile(t, filepath.Join(repo, "elsewhere", "dist", "e.html"), "through the link")

			run := strings.ReplaceAll(stagingScript(t, end), nativeStaticOutDir, out)
			if tc.publishPath == NativeWorkdir+"/dist" {
				run = strings.ReplaceAll(run, "'"+NativeWorkdir+"/dist", "'"+whole+NativeWorkdir+"/dist")
			}
			cmd := exec.Command("bash", "-c", run)
			cmd.Dir = workdir
			if said, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("staging: %v\n%s", err, said)
			}
			carrierWorkdir := out + nativeSourceDir(o)
			must(t, os.MkdirAll(carrierWorkdir, 0o755)) // the carrier's WORKDIR
			publishPath := tc.publishPath
			if strings.HasPrefix(publishPath, "/") {
				publishPath = strings.TrimPrefix(publishPath, NativeWorkdir+"/")
			}
			wantTree, wantCode := extractFrom(t, workdir, publishPath)
			gotTree, gotCode := extractFrom(t, carrierWorkdir, publishPath)
			if gotCode != wantCode || !slices.Equal(gotTree, wantTree) {
				t.Fatalf("extract from the carrier = %d %q, from the whole image = %d %q", gotCode, gotTree, wantCode, wantTree)
			}
			if wantCode == 0 && len(wantTree) == 0 {
				t.Fatal("the case extracted nothing from the whole image")
			}
		})
	}
}

// A socket in the publish directory reaches extract as a FIFO of the same
// name (w8-routine/497). BuildKit's COPY --from writes a socket as an empty
// regular file, which the upload published as an empty object, and keeps a
// FIFO, which the upload leaves out and names as not a regular file
// (staticpublish's TestUploadLeavesOutWhatHoldsNothingToStoreAndListsIt).
// The build's own FIFO and every other entry are copied as they are, and a
// name a shell would split or read as an option is replaced whole.
func TestTheCarrierStagesASocketAsAFIFO(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	if !cpCopiesSockets(t) {
		t.Skip("this host's cp -a leaves a socket out, as macOS's does; the extract runs GNU cp, which copies it")
	}
	o := carrierOptions("pub")
	end, carried := nativeStaticCarrier(o)
	if !carried {
		t.Fatal("publish path pub kept the whole image")
	}
	tmp := t.TempDir()
	workdir, out := filepath.Join(tmp, "whole"), filepath.Join(tmp, "out")
	pub := filepath.Join(workdir, "pub")
	writeFile(t, filepath.Join(pub, "index.html"), "i")
	writeFile(t, filepath.Join(pub, "sub", "page.html"), "p")
	sockets := []string{"qa2.sock", "sub/qa3.sock", "sub/-x 'q' \"d\" $HOME\n*.sock"}
	for _, rel := range sockets {
		bindSocket(t, filepath.Join(pub, filepath.FromSlash(rel)))
	}
	if err := syscall.Mkfifo(filepath.Join(pub, "sub", "qa4.fifo"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	cmd := exec.Command("bash", "-c", strings.ReplaceAll(stagingScript(t, end), nativeStaticOutDir, out))
	cmd.Dir = workdir
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("staging: %v\n%s", err, said)
	}
	carrierWorkdir := out + nativeSourceDir(o)
	must(t, os.MkdirAll(carrierWorkdir, 0o755))
	want, _ := extractFrom(t, workdir, "pub")
	for _, rel := range sockets {
		i := slices.Index(want, "s "+rel)
		if i < 0 {
			t.Fatalf("the whole image's extract holds no socket %q: %q", rel, want)
		}
		want[i] = "p " + rel
	}
	if !slices.Contains(want, "p sub/qa4.fifo") || !slices.Contains(want, "f index.html i") {
		t.Fatalf("the whole image's extract = %q, want the FIFO and index.html", want)
	}
	if got, _ := extractFrom(t, carrierWorkdir, "pub"); !slices.Equal(got, want) {
		t.Fatalf("extract from the carrier = %q, want the whole image's with each socket a FIFO, %q", got, want)
	}
}

// bindSocket leaves a Unix socket at path, as a server a build started and
// did not stop does. A socket's address holds at most 108 bytes, so it binds
// in a short directory and is moved into place.
func bindSocket(t *testing.T, path string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "sock")
	must(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	must(t, err)
	defer func() { _ = syscall.Close(fd) }()
	short := filepath.Join(dir, "s")
	must(t, syscall.Bind(fd, &syscall.SockaddrUnix{Name: short}))
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.Rename(short, path))
}

// cpCopiesSockets reports whether this host's cp -a copies a socket, as GNU
// cp on the Linux the extract runs on does; macOS's cp leaves it out, so
// the whole image's extract this test compares against holds none there.
func cpCopiesSockets(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	bindSocket(t, filepath.Join(dir, "in", "s"))
	out := filepath.Join(dir, "out")
	must(t, os.Mkdir(out, 0o755))
	_ = exec.Command("cp", "-a", filepath.Join(dir, "in")+"/.", out+"/").Run()
	info, err := os.Lstat(filepath.Join(out, "s"))
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// stagingScript is the shell the carrier's exec-form staging step runs.
func stagingScript(t *testing.T, end string) string {
	t.Helper()
	line, _, _ := strings.Cut(end, "\n")
	var argv []string
	must(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "RUN ")), &argv))
	if len(argv) != 3 || argv[0] != "/bin/bash" || argv[1] != "-c" {
		t.Fatalf("staging step = %q, want one bash -c script", line)
	}
	return argv[2]
}

// extractFrom runs extract in workdir and lists what it copied: each entry's
// type, path, and a file's bytes or a link's target.
func extractFrom(t *testing.T, workdir, publishPath string) ([]string, int) {
	t.Helper()
	out := t.TempDir()
	cmd := exec.Command("sh", "-c", extractScript)
	cmd.Dir = workdir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "PUBLISH_PATH=" + publishPath, "OUT=" + out}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return nil, exit.ExitCode()
	}
	var tree []string
	must(t, filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err != nil || p == out {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, _ := os.Readlink(p)
			tree = append(tree, "l "+rel+" -> "+target)
		case info.IsDir():
			tree = append(tree, "d "+rel)
		case info.Mode()&os.ModeNamedPipe != 0:
			tree = append(tree, "p "+rel)
		case info.Mode()&os.ModeSocket != 0:
			tree = append(tree, "s "+rel)
		default:
			b, _ := os.ReadFile(p)
			tree = append(tree, "f "+rel+" "+string(b))
		}
		return nil
	}))
	return tree, 0
}

// The resolve phase's rewrites find the carrier's named build stage and keep
// its name: the base swap, the lines after the base and a runtime stage put
// ahead of it.
func TestTheResolverKeepsTheBuildStagesName(t *testing.T) {
	df := "# syntax=docker/dockerfile:1.7\nFROM node:a@sha256:aa" + nativeStaticBuildAlias + "\nRUN build\nFROM " + nativePreparerImage + "\nCOPY --from=static-build /x /\n"
	swapped, err := rewriteNativeBase(df, "node:a@sha256:aa", "base:b@sha256:bb")
	must(t, err)
	after, err := afterNativeBase(swapped, "base:b@sha256:bb", "RUN tools\n")
	must(t, err)
	staged, err := prependNativeRuntimeStage(after, "base:b@sha256:bb", "FROM donor AS bex-donor\n")
	must(t, err)
	want := "# syntax=docker/dockerfile:1.7\nFROM donor AS bex-donor\n\nFROM base:b@sha256:bb" + nativeStaticBuildAlias +
		"\nRUN tools\nRUN build\nFROM " + nativePreparerImage + "\nCOPY --from=static-build /x /\n"
	if staged != want {
		t.Fatalf("rewritten =\n%s\nwant\n%s", staged, want)
	}
	if !carriesStaticSite(staged) || carriesStaticSite(nativeDockerfile(nativeOptions())) {
		t.Error("carriesStaticSite misreads a recipe")
	}
}

// The resolve phase writes the carrier no base annotations, where it writes
// a service's.
func TestTheCarrierNamesNoBase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Dockerfile")
	choice := NativeChoice{Image: nativeToolchains[nativeNodeRuntime].defaultImage(), Line: "24"}
	for carrier, wantEmpty := range map[bool]bool{true: true, false: false} {
		must(t, writeNativeBaseAnnotations(path, nativeNodeRuntime, choice, choice, carrier))
		got, err := os.ReadFile(filepath.Join(dir, nativeBaseAnnotationsName))
		must(t, err)
		if (len(got) == 0) != wantEmpty {
			t.Errorf("carrier %t wrote annotations %q", carrier, got)
		}
	}
}

// Every Node line a static site resolves to keeps the carrier whole: one
// named build stage on the line's base, the stages the line brings ahead of
// it (a legacy line's source-built runtime, pnpm), and the carrier last.
func TestEveryNodeLineResolvesToTheCarrier(t *testing.T) {
	for _, line := range []string{"14", "16", "18", "20", "22", "24", "26"} {
		t.Run(line, func(t *testing.T) {
			o := carrierOptions("dist")
			df := resolvedDockerfileFrom(t, o, map[string]string{"NODE_VERSION": line}, nil)
			build := strings.Index(df, nativeStaticBuildAlias+"\n")
			carrier := strings.Index(df, "\nFROM "+nativePreparerImage+"\n")
			if strings.Count(df, nativeStaticBuildAlias+"\n") != 1 || build < 0 || carrier < build ||
				!strings.HasSuffix(df, "\n"+carrierCopy) {
				t.Fatalf("Node %s's recipe lost the carrier:\n%s", line, df)
			}
			if strings.Contains(df[carrier+1:], "\nFROM ") {
				t.Fatalf("Node %s's recipe has a stage after the carrier:\n%s", line, df)
			}
			if !carriesStaticSite(df) {
				t.Fatalf("Node %s's resolved recipe does not read as the carrier", line)
			}
		})
	}
}

// The base an image is built on is the one the operator links into the App's
// repository before its push (w37/m1139): a carrier is on the pinned busybox,
// whose layer every carrier shares, and any other native image on the common
// base.
func TestNativeImageBaseIsTheImagesOwnBase(t *testing.T) {
	for name, tc := range map[string]struct {
		o    Options
		want string
	}{
		"a static site's carrier":           {carrierOptions("dist"), nativePreparerImage},
		"a static site published from root": {carrierOptions("/srv/site"), nativeCommonBase},
		"a service":                         {nativeOptions(), nativeCommonBase},
	} {
		if got := NativeImageBase(tc.o); got != tc.want {
			t.Errorf("%s: NativeImageBase = %q, want %q", name, got, tc.want)
		}
		if !slices.Contains(NativeImageBases(), tc.want) {
			t.Errorf("%s: the platform repository keeps no copy of %q", name, tc.want)
		}
	}
}

// Only the image a carrier's own build Job pushed reads as a carrier: the
// Job says what it built, whatever the App's settings say now. A Dockerfile
// build, a publish directory outside the source tree, another release's
// image, one the user names, another App lifetime's Job, a Job from before
// the mark and a Job that is gone all read as no carrier.
func TestOnlyTheImageACarriersBuildPushedReadsAsACarrier(t *testing.T) {
	carrier := carrierOptions("dist")
	carrier.AppUID, carrier.Workspace, carrier.AppNamespace = "uid-web", "tea-x", "tea-x"
	dockerfile, whole, reborn := carrier, carrier, carrier
	dockerfile.Builder, dockerfile.Runtime = BuilderDockerfile, ""
	whole.StaticPublishPath = "/srv/site"
	reborn.AppUID = "uid-before"
	unmarked := BuildJob(carrier, carrier.ImageRef())
	unmarked.Annotations = nil
	pushed := carrier.ImageRef() + "@sha256:" + strings.Repeat("a", 64)
	for name, tc := range map[string]struct {
		job   *batchv1.Job
		image string
		want  bool
	}{
		"its own image, pinned":          {BuildJob(carrier, carrier.ImageRef()), pushed, true},
		"its own image, by tag":          {BuildJob(carrier, carrier.ImageRef()), carrier.ImageRef(), true},
		"another release's image":        {BuildJob(carrier, carrier.ImageRef()), strings.Replace(pushed, ":gen-1@", ":gen-10@", 1), false},
		"an image the user names":        {BuildJob(carrier, carrier.ImageRef()), "docker.io/library/nginx:latest", false},
		"a Dockerfile build":             {BuildJob(dockerfile, dockerfile.ImageRef()), pushed, false},
		"a site outside the source tree": {BuildJob(whole, whole.ImageRef()), pushed, false},
		"another App lifetime's Job":     {BuildJob(reborn, reborn.ImageRef()), pushed, false},
		"a Job from before the mark":     {unmarked, pushed, false},
		"a Job that is gone":             {nil, pushed, false},
	} {
		t.Run(name, func(t *testing.T) {
			cl := fake.NewClientBuilder()
			if tc.job != nil {
				cl = cl.WithObjects(tc.job)
			}
			// What the publish knows of the release: not how it was built.
			release := Options{Name: carrier.Name, AppUID: carrier.AppUID, Workspace: carrier.Workspace, AppNamespace: carrier.AppNamespace,
				Registry: carrier.Registry, Revision: carrier.Revision, Namespace: carrier.Namespace}
			if got := BuiltStaticCarrier(context.Background(), cl.Build(), release, tc.image); got != tc.want {
				t.Errorf("BuiltStaticCarrier = %t, want %t", got, tc.want)
			}
		})
	}
}
