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

package sandbox

// The import's missing_boot_tools verdict is only as truthful as fileTree's
// path lookup, and the sandbox boots on a real kernel. So the lookup must
// answer what the kernel answers for the same bytes: regular(p) is true
// exactly when the kernel's own stat of p names a regular file — through
// absolute and relative symlinks, symlink loops, hardlinks, missing
// components, and paths that run through a regular file. A divergence either
// refuses a valid image or admits a toolless one that fails only at boot.

import (
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// testTempRoot returns a TempDir with any symlink prefix (e.g. /var ->
// /private/var on macOS or a symlinked TMPDIR) resolved so host temp-path
// symlinks never eat into the kernel's symlink-hop budget.
func testTempRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	return root
}

// kernelRegular is the independent oracle: what the kernel says p (a
// slash path under root) resolves to, without any of fileTree's code.
func kernelRegular(t *testing.T, root, p string) bool {
	t.Helper()
	fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
	return err == nil && fi.Mode().IsRegular()
}

// linkEntry is one generated symlink or hardlink: its tree path and the
// linkname as the archive records it.
type linkEntry struct {
	name, link string
	hard       bool
}

// materialize writes files and links under root the way an extractor would:
// symlinks shallowest-first so deeper entries pass through them exactly as
// the model resolves them, tree-absolute targets rewritten to
// filesystem-absolute ones.
func materialize(root string, files []string, links []linkEntry) error {
	ordered := append([]linkEntry(nil), links...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].name < ordered[j].name })
	mkdir := func(p string) error {
		return os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(p))), 0o755)
	}
	for _, l := range ordered {
		if l.hard {
			continue
		}
		if err := mkdir(l.name); err != nil {
			return err
		}
		target := l.link
		if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "/nowhere/") {
			target = filepath.Join(root, filepath.FromSlash(target))
		}
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(l.name))); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := mkdir(f); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(f)), []byte("#!/tool\n"), 0o644); err != nil {
			return err
		}
	}
	for _, l := range ordered {
		if !l.hard {
			continue
		}
		if err := mkdir(l.name); err != nil {
			return err
		}
		src := filepath.Join(root, filepath.FromSlash(path.Clean("/"+l.link)))
		if err := os.Link(src, filepath.Join(root, filepath.FromSlash(l.name))); err != nil {
			return err
		}
	}
	return nil
}

// clashes reports whether c can sit beside entry e in a tree an extractor
// builds: never equal, never one a proper prefix of the other. Either
// nesting is order-dependent at extraction (a file where a directory goes,
// or entries shadowed under a symlink the model diverts around), so the
// generator keeps every entry path pairwise prefix-free; symlink targets,
// which resolve rather than nest, stay unrestricted.
func clashes(c, e string) bool {
	return c == e || strings.HasPrefix(c, e+"/") || strings.HasPrefix(e, c+"/")
}

// ensureShapes deals the link shapes the dice missed, from zz-prefixed
// paths the pool cannot produce, so they stay prefix-free. counts names
// the bump keys the generator uses.
func ensureShapes(seen map[string]bool, files *[]string, links *[]linkEntry, symlinks *[]string, counts map[string]int) {
	addFile := func(p string) { seen[p] = true; *files = append(*files, p) }
	addSym := func(name, target string) {
		seen[name] = true
		*links = append(*links, linkEntry{name: name, link: target})
		*symlinks = append(*symlinks, name)
	}
	if counts["abs"] == 0 {
		addFile("/zzfa")
		addSym("/zzsa", "/zzfa")
		counts["abs"]++
	}
	if counts["rel"] == 0 {
		addFile("/zzd/keep")
		addSym("/zzd/rel", "keep")
		counts["rel"]++
	}
	if counts["dangling"] == 0 {
		addSym("/zzdg", "/nowhere/zz")
		counts["dangling"]++
	}
	if counts["loop"] == 0 {
		addSym("/zzlp", "zzlp")
		counts["loop"]++
	}
	if counts["hard"] == 0 {
		addFile("/zzfh")
		seen["/zzhh"] = true
		*links = append(*links, linkEntry{name: "/zzhh", link: "zzfh", hard: true})
		counts["hard"]++
	}
	if counts["chain"] == 0 {
		addFile("/zzfc")
		addSym("/zzc1", "/zzfc")
		addSym("/zzc2", "/zzc1")
		counts["chain"] += 2
	}
	if counts["dotdot"] == 0 {
		addFile("/zzt")
		addSym("/zzdd/l", "../zzt")
		counts["rel"]++
		counts["dotdot"]++
	}
}

// TestFileTreeAgreesWithKernelStat builds random linked trees, mirrors each
// to a real directory, and asks both worlds about every path in it: entries,
// every parent prefix, a child probe of every entry, alias paths through
// symlinks, and the roots.
func TestFileTreeAgreesWithKernelStat(t *testing.T) {
	parts := []string{"a", "b", "bin", "sh", "cat", "usr", "lib", "x", "deep", "tool"}
	for _, seed := range []uint64{1, 7, 42} {
		rng := rand.New(rand.NewPCG(seed, 0x5eed))
		targetEntries := 60 + rng.IntN(120)
		maxSteps := 4 * targetEntries
		var files []string
		var links []linkEntry
		var symlinks []string // tree paths that are symlinks, for chains
		seen := map[string]bool{}
		clearOf := func(c string) bool {
			for e := range seen {
				if clashes(c, e) {
					return false
				}
			}
			return true
		}
		// fresh draws a path no entry holds or nests with. tries is
		// bounded up front; a crowded tree just stops early.
		fresh := func(tries int) (string, bool) {
			for i := 0; i < tries; i++ {
				p := "/" + parts[rng.IntN(len(parts))]
				for i, depth := 1, 1+rng.IntN(3); i < depth; i++ {
					p += "/" + parts[rng.IntN(len(parts))]
				}
				if !seen[p] && clearOf(p) {
					return p, true
				}
			}
			return "", false
		}
		counts := map[string]int{}
		bump := func(name string) { counts[name]++ }
		for i := 0; i < maxSteps && len(files)+len(links) < targetEntries; i++ {
			switch rng.IntN(10) {
			case 0, 1, 2, 3:
				p, ok := fresh(50)
				if !ok {
					continue
				}
				seen[p] = true
				files = append(files, p)
			case 4, 5, 6:
				name, ok := fresh(50)
				if !ok {
					continue
				}
				var target string
				switch rng.IntN(6) {
				case 0: // absolute, to an existing file or a bare dir
					bump("abs")
					if len(files) > 0 && rng.IntN(2) == 0 {
						target = files[rng.IntN(len(files))]
					} else {
						target = "/" + parts[rng.IntN(len(parts))]
					}
				case 1: // relative sibling or dot-prefixed hop
					bump("rel")
					target = parts[rng.IntN(len(parts))]
					if rng.IntN(2) == 0 {
						target = "./" + target
					}
				case 2: // relative escape through the parent
					// Only below depth 1: at the tree root ".." clamps in
					// the model, as it does under a container's /, but it
					// would escape this probe's tempdir root and prove
					// nothing. Deeper links stay inside in both worlds.
					if strings.Count(name, "/") < 2 {
						bump("rel")
						target = parts[rng.IntN(len(parts))]
						break
					}
					bump("rel")
					bump("dotdot")
					target = "../" + parts[rng.IntN(len(parts))]
				case 3: // dangling, absolute and relative
					bump("dangling")
					if rng.IntN(2) == 0 {
						target = "/nowhere/" + parts[rng.IntN(len(parts))]
					} else {
						target = "missing-" + parts[rng.IntN(len(parts))]
					}
				case 4: // a self loop
					bump("loop")
					target = path.Base(name)
				default: // a chain onto an earlier symlink, or a 2-cycle
					if len(symlinks) > 0 && rng.IntN(2) == 0 {
						bump("chain")
						prev := symlinks[rng.IntN(len(symlinks))]
						target = prev
						if rng.IntN(2) == 0 {
							target = strings.TrimPrefix(prev, path.Dir(name)+"/")
						}
					} else {
						other, ok := fresh(50)
						if !ok {
							continue
						}
						bump("loop")
						seen[other] = true
						links = append(links, linkEntry{name: other, link: name})
						symlinks = append(symlinks, other)
						target = other
					}
				}
				seen[name] = true
				links = append(links, linkEntry{name: name, link: target})
				symlinks = append(symlinks, name)
			default:
				// Hardlinks alias an earlier regular file, so the kernel
				// and the model read the same static bytes (a later
				// symlink retarget could not move the kernel's inode).
				// Their linknames stay archive-root-relative, the
				// convention readFiles decodes; a link-directory-relative
				// hardlink name would resolve differently here than in an
				// extractor, and no writer in the suite emits one.
				if len(files) == 0 {
					continue
				}
				name, ok := fresh(50)
				if !ok {
					continue
				}
				bump("hard")
				target := files[rng.IntN(len(files))]
				if rng.IntN(2) == 0 {
					target = "./" + strings.TrimPrefix(target, "/")
				}
				seen[name] = true
				links = append(links, linkEntry{name: name, link: target, hard: true})
			}
		}
		// Coverage is guaranteed, not lucky: any shape the dice missed is
		// dealt from zz-prefixed paths the pool cannot produce, so every
		// claimed branch below is hit on every seed.
		ensureShapes(seen, &files, &links, &symlinks, counts)
		tree := fileTree{}
		for _, f := range files {
			tree[f] = fileEntry{}
		}
		for _, l := range links {
			link := l.link
			if l.hard {
				link = path.Clean("/" + link)
			}
			tree[l.name] = fileEntry{link: link, hard: l.hard}
		}
		root := testTempRoot(t)
		if err := materialize(root, files, links); err != nil {
			t.Fatalf("seed %d: prefix-free tree did not extract: %v", seed, err)
		}
		queries := map[string]bool{"/": true, "": true}
		for p := range seen {
			queries[p] = true
			queries[path.Dir(p)] = true
			queries[path.Join(p, "probe")] = true
		}
		// Alias paths: through each absolute symlink, every part, the
		// way a tool lookup crosses a merged-usr /bin.
		aliased := 0
		for _, l := range links {
			if l.hard || !strings.HasPrefix(l.link, "/") || strings.HasPrefix(l.link, "/nowhere/") {
				continue
			}
			for _, sfx := range parts {
				queries[path.Join(l.name, sfx)] = true
			}
			if aliased++; aliased >= 8 {
				break
			}
		}
		mismatch := false
		for q := range queries {
			if got, want := tree.regular(q), kernelRegular(t, root, q); got != want {
				t.Errorf("seed %d: regular(%q) = %v, kernel says %v", seed, q, got, want)
				mismatch = true
			}
		}
		if mismatch {
			var names []string
			for name := range tree {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				e := tree[name]
				t.Logf("seed %d: tree %q -> link=%q hard=%v", seed, name, e.link, e.hard)
			}
		}
		for _, want := range []struct {
			kind  string
			label string
		}{
			{"abs", "absolute symlinks"}, {"rel", "relative symlinks"},
			{"dangling", "dangling symlinks"}, {"loop", "loops"},
			{"hard", "hardlinks"}, {"chain", "chains"}, {"dotdot", "dotdot escapes"},
		} {
			if counts[want.kind] == 0 {
				t.Errorf("seed %d: no %s generated, the matrix is blind there", seed, want.label)
			}
		}
	}
}

// TestFileTreeBoundaryAgreesWithKernel pins the edges a random tree rarely
// reaches: a symlink chain at exactly Linux's 40-follow limit and one past
// it, links through the root, hardlink chains, entries under a live
// symlink, and a hardlink no kernel could materialize (its target is
// missing, so only the model answers).
func TestFileTreeBoundaryAgreesWithKernel(t *testing.T) {
	// chain links n symlinks head to head, ending at the /end file.
	chain := func(n int) (tree fileTree, files []string, links []linkEntry, head string) {
		tree = fileTree{"/end": fileEntry{}}
		files = []string{"/end"}
		prev := "/end"
		for i := 0; i < n; i++ {
			head = path.Join("/c", strings.Repeat("d", 1+i%4)+strings.Repeat("e", i/4+1))
			tree[head] = fileEntry{link: prev}
			links = append(links, linkEntry{name: head, link: prev})
			prev = head
		}
		return tree, files, links, head
	}
	for _, tc := range []struct {
		name  string
		depth int
		want  bool
	}{
		{"forty follows", 40, true},
		{"forty-one follows", 41, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, files, links, head := chain(tc.depth)
			got := tree.regular(head)
			if got != tc.want {
				t.Errorf("depth %d: regular = %v, want %v", tc.depth, got, tc.want)
			}
			if runtime.GOOS != "linux" {
				// maxLinkHops (40) matches Linux MAXSYMLINKS; other kernels
				// (e.g. Darwin MAXSYMLINKS=32) return ELOOP before depth 40.
				return
			}
			root := testTempRoot(t)
			if err := materialize(root, files, links); err != nil {
				t.Fatalf("materialize: %v", err)
			}
			if kernel := kernelRegular(t, root, head); got != kernel {
				t.Errorf("depth %d: regular = %v, kernel says %v", tc.depth, got, kernel)
			}
		})
	}
	t.Run("links through the root and hardlink chains", func(t *testing.T) {
		tree := fileTree{
			"/bin/tool": fileEntry{},
			"/sh":       {link: "/"},
			"/a":        {link: "/bin/tool", hard: true},
			"/b":        {link: "/a", hard: true},
			"/up":       {link: "/bin/../bin/tool"},
		}
		files := []string{"/bin/tool"}
		links := []linkEntry{
			{name: "/sh", link: "/"},
			{name: "/a", link: "/bin/tool", hard: true},
			{name: "/b", link: "/a", hard: true},
			{name: "/up", link: "/bin/../bin/tool"},
		}
		root := testTempRoot(t)
		if err := materialize(root, files, links); err != nil {
			t.Fatalf("materialize: %v", err)
		}
		for _, q := range []string{"/sh/bin/tool", "/a", "/b", "/up", "/sh/nowhere", "/a/extra"} {
			if got, want := tree.regular(q), kernelRegular(t, root, q); got != want {
				t.Errorf("regular(%q) = %v, kernel says %v", q, got, want)
			}
		}
	})
	t.Run("through a live symlink", func(t *testing.T) {
		// A merged-usr image nests nothing under its bin symlink in the
		// map, but lookups cross it; both worlds divert to the target.
		tree := fileTree{
			"/real/tool": fileEntry{},
			"/u":         {link: "/real"},
		}
		files := []string{"/real/tool"}
		links := []linkEntry{{name: "/u", link: "/real"}}
		root := testTempRoot(t)
		if err := materialize(root, files, links); err != nil {
			t.Fatalf("materialize: %v", err)
		}
		for _, q := range []string{"/u/tool", "/u/nowhere", "/u/tool/extra"} {
			if got, want := tree.regular(q), kernelRegular(t, root, q); got != want {
				t.Errorf("regular(%q) = %v, kernel says %v", q, got, want)
			}
		}
	})
	t.Run("a hardlink to nothing is not a tool", func(t *testing.T) {
		// No kernel can hold this (link(2) needs its target), so only the
		// model answers: a dangling alias is missing, never regular.
		tree := fileTree{"/sh": {link: "/nowhere/tool", hard: true}}
		if tree.regular("/sh") {
			t.Error("regular(/sh) = true for a hardlink to nothing")
		}
	})
}
