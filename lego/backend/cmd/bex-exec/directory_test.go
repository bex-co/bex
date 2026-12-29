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
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The file gateway's tests (internal/sshgateway/sandboxfiles) copy directories
// end to end. The gateway refuses an unsafe archive itself, so these give the
// extraction what it never forwards.

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// tarOf is the archive of entries. A regular file holds its Linkname.
func tarOf(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, h := range entries {
		body := ""
		if h.Typeflag == tar.TypeReg {
			body, h.Linkname = h.Linkname, ""
			h.Size = int64(len(body))
		}
		if h.Mode == 0 {
			h.Mode = 0o755
		}
		must(t, tw.WriteHeader(&h))
		_, err := io.WriteString(tw, body)
		must(t, err)
	}
	must(t, tw.Close())
	return out.Bytes()
}

// listing is what is under dir: a directory as "name/", a symlink with its
// target, a file with its content.
func listing(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(dir, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name := strings.TrimPrefix(p, dir+"/")
		switch entry.Type() {
		case fs.ModeDir:
			out[name+"/"] = ""
		case fs.ModeSymlink:
			target, err := os.Readlink(p)
			out[name] = "-> " + target
			return err
		default:
			body, err := os.ReadFile(p)
			out[name] = string(body)
			return err
		}
		return nil
	}))
	return out
}

// oddName holds the bytes a Linux name may hold; macOS wants UTF-8.
func oddName() string {
	if runtime.GOOS == "linux" {
		return "a\\s\xff\n"
	}
	return "a\\s\n"
}

// extraction is a tree to extract into, beside a directory outside it that
// nothing may touch.
func extraction(t *testing.T) (root string, tree *os.Root) {
	t.Helper()
	root = t.TempDir()
	must(t, os.Mkdir(root+"/tree", 0o700))
	must(t, os.Mkdir(root+"/outside", 0o700))
	must(t, os.WriteFile(root+"/outside/keep", []byte("mine"), 0o600))
	tree, err := os.OpenRoot(root + "/tree")
	must(t, err)
	t.Cleanup(func() { _ = tree.Close() })
	return root, tree
}

func onlyTheTreeChanged(t *testing.T, root string) {
	t.Helper()
	got := listing(t, root)
	maps.DeleteFunc(got, func(name, _ string) bool { return strings.HasPrefix(name, "tree/") })
	if want := map[string]string{"outside/": "", "outside/keep": "mine"}; !maps.Equal(got, want) {
		t.Errorf("beside the tree is %q, want %q", got, want)
	}
	info, err := os.Lstat(root + "/outside/keep")
	must(t, err)
	if info.Mode() != 0o600 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		t.Errorf("the file outside = %v with %d names, want it as it was", info.Mode(), info.Sys().(*syscall.Stat_t).Nlink)
	}
}

// Nothing in an archive is made outside the tree, through a link or over what
// is there.
func TestExtractRefusesWhatWouldLeaveTheTree(t *testing.T) {
	f := func(name string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeReg, Linkname: "written"}
	}
	dir := func(name string) tar.Header { return tar.Header{Name: name, Typeflag: tar.TypeDir} }
	link := func(name, target string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target}
	}
	hard := func(name, target string) tar.Header {
		return tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: target}
	}
	for name, tc := range map[string]struct {
		entries func(root string) []tar.Header
		want    error
	}{
		"an absolute file":      {func(root string) []tar.Header { return []tar.Header{f(root + "/outside/new")} }, errName},
		"an absolute directory": {func(root string) []tar.Header { return []tar.Header{dir(root + "/outside/new")} }, errName},
		"an absolute symlink":   {func(root string) []tar.Header { return []tar.Header{link(root+"/outside/new", "x")} }, errName},
		"a file above":          {func(string) []tar.Header { return []tar.Header{f("../outside/new")} }, errName},
		"a directory above":     {func(string) []tar.Header { return []tar.Header{dir("../new")} }, errName},
		"a climb below a directory": {func(string) []tar.Header {
			return []tar.Header{dir("d"), f("d/../../outside/new")}
		}, errName},
		"a name that climbs and returns": {func(string) []tar.Header { return []tar.Header{dir("d"), f("d/../new")} }, errName},
		"the tree itself":                {func(string) []tar.Header { return []tar.Header{dir("./")} }, errName},
		"a file through a link out": {func(string) []tar.Header {
			return []tar.Header{link("l", "../outside"), f("l/new")}
		}, errParent},
		"a file through an absolute link": {func(root string) []tar.Header {
			return []tar.Header{link("l", root+"/outside"), f("l/new")}
		}, errParent},
		"a file through a link inside": {func(string) []tar.Header {
			return []tar.Header{dir("d"), link("l", "d"), f("l/new")}
		}, errParent},
		"a directory through a link": {func(string) []tar.Header {
			return []tar.Header{link("l", "../outside"), dir("l/new")}
		}, errParent},
		"a file below a file":        {func(string) []tar.Header { return []tar.Header{f("f"), f("f/new")} }, errParent},
		"a file below no directory":  {func(string) []tar.Header { return []tar.Header{f("missing/new")} }, errParent},
		"a file in a link's place":   {func(string) []tar.Header { return []tar.Header{f("f"), link("l", "f"), f("l")} }, fs.ErrExist},
		"a file in a file's place":   {func(string) []tar.Header { return []tar.Header{f("f"), f("f")} }, fs.ErrExist},
		"a directory in its place":   {func(string) []tar.Header { return []tar.Header{dir("d"), dir("d")} }, fs.ErrExist},
		"a symlink in a file's":      {func(string) []tar.Header { return []tar.Header{f("f"), link("f", "x")} }, fs.ErrExist},
		"a hard link out":            {func(string) []tar.Header { return []tar.Header{hard("h", "../outside/keep")} }, errLink},
		"an absolute hard link":      {func(root string) []tar.Header { return []tar.Header{hard("h", root+"/outside/keep")} }, errLink},
		"a hard link through a link": {func(string) []tar.Header { return []tar.Header{dir("d"), f("d/f"), link("l", "d"), hard("h", "l/f")} }, errLink},
		"a hard link to a link":      {func(string) []tar.Header { return []tar.Header{link("l", "../outside/keep"), hard("h", "l")} }, errLink},
		"a hard link to a directory": {func(string) []tar.Header { return []tar.Header{dir("d"), hard("h", "d")} }, errLink},
		"a hard link to nothing":     {func(string) []tar.Header { return []tar.Header{hard("h", "missing")} }, errLink},
		"a pipe":                     {func(string) []tar.Header { return []tar.Header{{Name: "p", Typeflag: tar.TypeFifo}} }, errKind},
		"a device":                   {func(string) []tar.Header { return []tar.Header{{Name: "c", Typeflag: tar.TypeChar, Devmajor: 1}} }, errKind},
	} {
		t.Run(name, func(t *testing.T) {
			root, tree := extraction(t)
			if err := extract(tree, bytes.NewReader(tarOf(t, tc.entries(root)...))); !errors.Is(err, tc.want) {
				t.Errorf("extract = %v, want %v", err, tc.want)
			}
			onlyTheTreeChanged(t, root)
		})
	}
}

// The helper takes a step only as it was agreed. An upload that replaces a
// directory, which is given the sandbox's mounts, and any other layout are handed
// back to the script.
func TestAStepTheHelperDoesNotTakeIsTheScripts(t *testing.T) {
	const mounts = "/proc/self/mountinfo"
	for _, args := range [][]string{
		{"upload-check", "", "/", "x", directory, "", ""},
		{"upload-check-directory", "", "/", "x", file, "", ""},
		{"upload-check-directory", "", "/", "x", directory, mounts, ""},
		{"upload-stage-directory", "", "/", "x", ".stage", directory, mounts},
		{"upload-publish-directory", "", "/", "x", ".stage", directory, "755", "0", mounts},
		{"upload-publish-directory", "", "/", "x", ".stage", directory, "755", "0"},
		{"upload-remove-directory", "", "/", "x"},
		{"download-directory", "", "/", "x"},
		{"download", "", "/"},
	} {
		if code, ok := copyStep(args[0], args[1:]); ok {
			t.Errorf("%q was taken (exit %d), want it handed back", args, code)
		}
	}
}

// swapper changes the tree when the extraction asks for the rest of the
// archive, which is when it has made every entry before it.
type swapper func()

func (s swapper) Read([]byte) (int, error) { s(); return 0, io.EOF }

// The sandbox runs on while an archive is extracted. A directory of the tree
// that becomes a link out leads nothing there: neither what is made in it, nor a
// hard link's target, nor its own mode and time at the end.
func TestExtractDoesNotFollowALinkPutInADirectorysPlace(t *testing.T) {
	dir := tar.Header{Name: "d", Typeflag: tar.TypeDir, Mode: 0o777}
	for name, rest := range map[string][]tar.Header{
		"a file in it":        {{Name: "d/keep", Typeflag: tar.TypeReg, Linkname: "written"}},
		"a new file in it":    {{Name: "d/new", Typeflag: tar.TypeReg, Linkname: "written"}},
		"a directory in it":   {{Name: "d/new", Typeflag: tar.TypeDir}},
		"a symlink in it":     {{Name: "d/new", Typeflag: tar.TypeSymlink, Linkname: "x"}},
		"a hard link to it":   {{Name: "h", Typeflag: tar.TypeLink, Linkname: "d/keep"}},
		"its own mode":        nil,
		"its own mode, later": {{Name: "f", Typeflag: tar.TypeReg}},
	} {
		t.Run(name, func(t *testing.T) {
			root, tree := extraction(t)
			before, err := os.Stat(root + "/outside")
			must(t, err)
			first, all := tarOf(t, dir), tarOf(t, append([]tar.Header{dir}, rest...)...)
			made := len(first) - 1024 // without the end marker
			err = extract(tree, io.MultiReader(bytes.NewReader(all[:made]), swapper(func() {
				must(t, os.Rename(root+"/tree/d", root+"/tree/moved"))
				must(t, os.Symlink(root+"/outside", root+"/tree/d"))
			}), bytes.NewReader(all[made:])))
			if err == nil {
				t.Error("the archive was extracted, want an error")
			}
			onlyTheTreeChanged(t, root)
			if after, err := os.Stat(root + "/outside"); err != nil || after.Mode() != before.Mode() || !after.ModTime().Equal(before.ModTime()) {
				t.Errorf("the directory outside = %v at %v (%v), want %v at %v", after.Mode(), after.ModTime(), err, before.Mode(), before.ModTime())
			}
		})
	}
}

// Nor does a link put in the stage's place.
func TestStageTreeDoesNotFollowALinkInTheStagesPlace(t *testing.T) {
	root, _ := extraction(t)
	t.Chdir(root + "/tree")
	must(t, os.Symlink(root+"/outside", ".stage"))
	if err := stageTree(".stage", bytes.NewReader(tarOf(t))); err == nil {
		t.Error("the stage was entered, want an error")
	}
	onlyTheTreeChanged(t, root)
}

// An extracted tree has the archive's modes, whatever the umask, its times, its
// links as links and no setuid bit. A symlink keeps any target and is not
// followed: the file outside keeps its mode and time.
func TestExtractKeepsModesTimesAndLinks(t *testing.T) {
	root, tree := extraction(t)
	defer syscall.Umask(syscall.Umask(0o077))
	at := time.Unix(1767323045, 0)
	entries := []tar.Header{
		{Name: "closed/", Typeflag: tar.TypeDir, Mode: 0o500, ModTime: at},
		{Name: "closed/run.sh", Typeflag: tar.TypeReg, Linkname: "run", Mode: 0o4755, ModTime: at.Add(time.Hour)},
		{Name: "open", Typeflag: tar.TypeDir, Mode: 0o1777, ModTime: at.Add(2 * time.Hour)},
		{Name: "open/hard", Typeflag: tar.TypeLink, Linkname: "closed/run.sh"},
		{Name: "open/out", Typeflag: tar.TypeSymlink, Linkname: "../../outside/keep", ModTime: at},
		{Name: "dangling", Typeflag: tar.TypeSymlink, Linkname: "/no where\n"},
		{Name: oddName(), Typeflag: tar.TypeReg, Linkname: "odd", Mode: 0o640, ModTime: at},
	}
	must(t, extract(tree, bytes.NewReader(tarOf(t, entries...))))
	want := map[string]string{"closed/": "", "closed/run.sh": "run", "open/": "", "open/hard": "run",
		"open/out": "-> ../../outside/keep", "dangling": "-> /no where\n", oddName(): "odd"}
	if got := listing(t, root+"/tree"); !maps.Equal(got, want) {
		t.Errorf("the tree holds %q, want %q", got, want)
	}
	for name, want := range map[string]struct {
		mode fs.FileMode
		at   time.Time
	}{
		"closed":          {fs.ModeDir | 0o500, at},
		"closed/run.sh":   {0o755, at.Add(time.Hour)},
		"open/hard":       {0o755, at.Add(time.Hour)},
		"open":            {fs.ModeDir | 0o777, at.Add(2 * time.Hour)},
		oddName():         {0o640, at},
		"../outside/keep": {0o600, time.Time{}},
	} {
		info, err := os.Lstat(root + "/tree/" + name)
		must(t, err)
		if info.Mode() != want.mode || !want.at.IsZero() && !info.ModTime().Equal(want.at) {
			t.Errorf("%q = %v at %v, want %v at %v", name, info.Mode(), info.ModTime(), want.mode, want.at)
		}
	}
	must(t, os.Chmod(root+"/tree/closed", 0o700)) // for the test's own cleanup
	onlyTheTreeChanged(t, root)
}

// An archive cut anywhere is refused, also between two entries, where tar reads
// it as complete.
func TestExtractRefusesACutArchive(t *testing.T) {
	whole := tarOf(t, tar.Header{Name: "a", Typeflag: tar.TypeReg, Linkname: "aaa"}, tar.Header{Name: "b", Typeflag: tar.TypeReg})
	for _, end := range []int{0, 100, 512, 600, 1024, 1500, 1536, 2048} {
		_, tree := extraction(t)
		if err := extract(tree, bytes.NewReader(whole[:end])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("the first %d of %d bytes = %v, want an unexpected end", end, len(whole), err)
		}
	}
	_, tree := extraction(t)
	must(t, extract(tree, bytes.NewReader(whole)))
}

// A download's archive names its entries as tar does and gives a file's second
// name as a link to the first. Links are not followed and special files are left
// out.
func TestDownloadArchivesATree(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	at := time.Unix(1767323045, 0)
	dir := root + "/dir"
	must(t, os.MkdirAll(dir+"/sub/empty", 0o700))
	must(t, os.WriteFile(dir+"/"+oddName(), []byte("odd"), 0o600))
	must(t, os.WriteFile(dir+"/big", bytes.Repeat([]byte("x"), 200<<10), 0o600))
	must(t, os.WriteFile(dir+"/none", nil, 0o600))
	must(t, os.Chmod(dir+"/big", 0o754))
	must(t, os.Chtimes(dir+"/big", at, at.Add(900*time.Millisecond)))
	must(t, os.Link(dir+"/big", dir+"/sub/again"))
	must(t, os.Symlink(root, dir+"/up"))
	must(t, os.Symlink("gone", dir+"/sub/dangling"))
	must(t, syscall.Mkfifo(dir+"/pipe", 0o600))
	must(t, syscall.Mkfifo(dir+"/pipe-1", 0o600))
	must(t, os.Symlink("dir", root+"/to-dir"))

	for _, name := range []string{"dir", "to-dir"} {
		var out bytes.Buffer
		if code := download("", root, name, &out); code != 0 {
			t.Fatalf("%s: exit %d, want 0", name, code)
		}
		archive, ok := bytes.CutPrefix(out.Bytes(), []byte("directory\n"))
		if !ok {
			t.Fatalf("%s: the output begins %q", name, out.Bytes()[:min(20, out.Len())])
		}
		var got []string
		tr := tar.NewReader(bytes.NewReader(archive))
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			must(t, err)
			got = append(got, string(h.Typeflag)+" "+h.Name+" "+h.Linkname)
			if h.Name == "./big" && (h.Size != 200<<10 || h.Mode != 0o754 || !h.ModTime.Equal(at)) {
				t.Errorf("%s: big has %d bytes, mode %o, time %v", name, h.Size, h.Mode, h.ModTime)
			}
		}
		if want := []string{"5 ./ ", "0 ./" + oddName() + " ", "0 ./big ", "0 ./none ", "5 ./sub/ ", "1 ./sub/again ./big",
			"2 ./sub/dangling gone", "5 ./sub/empty/ ", "2 ./up " + root}; !slices.Equal(got, want) {
			t.Errorf("%s: the archive holds\n%q, want\n%q", name, got, want)
		}
	}
}

// A download answers what the script does: a file's content, and 66 for what is
// missing or is neither a file nor a directory, without waiting on a pipe.
func TestDownloadTakesFilesAndDirectoriesOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	root := t.TempDir()
	must(t, os.WriteFile(root+"/f", []byte("a\x00\xff"), 0o600))
	must(t, os.Symlink("f", root+"/link"))
	must(t, os.Symlink("gone", root+"/dangling"))
	must(t, syscall.Mkfifo(root+"/pipe", 0o600))
	for name, want := range map[string]struct {
		code int
		out  string
	}{
		"f": {0, "file\na\x00\xff"}, "link": {0, "file\na\x00\xff"},
		"dangling": {exitNoParent, ""}, "missing": {exitNoParent, ""}, "pipe": {exitNoParent, ""},
	} {
		var out bytes.Buffer
		if code := download("", root, name, &out); code != want.code || out.String() != want.out {
			t.Errorf("%s = exit %d %q, want %d %q", name, code, out.String(), want.code, want.out)
		}
	}
	if code := download("", root+"/missing", "f", io.Discard); code != exitNoParent {
		t.Errorf("a missing parent = exit %d, want %d", code, exitNoParent)
	}
}

// truncating cuts file short once some of it was written.
type truncating struct{ file string }

func (w truncating) Write(p []byte) (int, error) {
	if len(p) > len("directory\n") {
		_ = os.Truncate(w.file, 1)
	}
	return len(p), nil
}

// A file that shrinks while it is read fails the download: its archive would
// hold bytes the file never had, or be cut.
func TestDownloadFailsOnAFileCutMeanwhile(t *testing.T) {
	t.Chdir(t.TempDir())
	root := t.TempDir()
	must(t, os.Mkdir(root+"/dir", 0o700))
	must(t, os.WriteFile(root+"/dir/f", bytes.Repeat([]byte("x"), 1<<20), 0o600))
	if code := download("", root, "dir", truncating{root + "/dir/f"}); code != exitFailed {
		t.Errorf("exit %d, want %d", code, exitFailed)
	}
}
