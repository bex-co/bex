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

// Command static-variants is the static-site publish Job's compression step
// (w6/m744, docs/ADR029-static-sites.md § Files above the in-memory bound),
// an entrypoint of the bex image.
//
// Render compresses a compressible file whatever its size. The shared static
// server encodes only up to its in-memory encode bound, so after the site is
// staged this step writes a br and a gzip variant of every larger compressible
// file (staticserver.Precompressed) once per deploy, and the upload stores
// them beside the revision (identity.StaticVariantPrefix).
//
// After those files it re-encodes the site's PNG, JPEG and GIF images smaller,
// as WebP and in their own format (staticserver.Reencoded,
// staticmanifest.ImageForms, w8-routine/m1002, w8-routine/m1005), in a process
// of its own (images.go).
//
// Beside them it writes the revision's manifest (staticmanifest.Manifest,
// w37/m1137): every file the upload stores, and every variant this run
// wrote, with their sizes, so the server answers a path the site has no file
// for without asking the store. It lists every file even once the budgets
// stop the variants, and only the variants actually written. An image the pass
// did not get to in its time, or that is too slow for a deploy to wait for, is
// listed as left too, for the pass that follows the deploy to make its forms
// (late.go, this program's other mode,
// w8-routine/m1003), and -termination-log says how many are. Git metadata,
// which the server never serves, gets neither. A file whose key under the
// revision prefix -prefix the store cannot name (identity.StaticKeyFault),
// which the upload leaves out, gets neither too, and a file gets no variant
// whose own key the store cannot name: it is served identity (w8-routine/m988).
// A walk that could not read every directory, or a site with more files than
// the manifest's bound, gets no manifest, and is served as a revision
// published before it.
//
// Usage: static-variants -site <dir> -out <dir> -staging <dir> -prefix <revision prefix>
// [-running <file>] [-staged <fifo>] [-max-bytes N] [-max-duration D] [-max-image-duration D]
// [-termination-log <file>]
//
// The step runs in a container of its own beside the publish pod's upload,
// not before it (w37/045): the kubelet takes about a second to start each
// step of a pod after the one before it ends. The upload stores the site
// meanwhile and the variants once this step has ended. With -running it
// holds that file locked for as long as it runs, so the upload learns its
// end however it ends, killed included: the file appears under its name
// only once locked, and the kernel releases the lock when the process
// exits.
//
// With -staged the staging step runs beside it too (w37/m1147): once it
// holds -running, the step makes that FIFO and waits on it
// (stagesignal.Await) before it reads -site. A site the staging step did
// not stage gets no variant and no manifest, and the step exits
// stagesignal.NotStagedExit, which the publish reads as the staging step's
// failure, not this step's.
//
// The staged site is tenant output: only regular files are read, through an
// os.Root over -site, so no symlink is followed out of it, and the upload's
// --no-follow-symlinks skips the same entries. Each variant is written under
// -staging and moved into -out, laid out as staticmanifest.VariantPath, only
// once complete, so the upload never stores part of one.
//
// It encodes encoders files at once, each through its own encoder, so a site
// with several large files is not encoded one at a time (w37/m1138); the
// budgets are shared. It never fails the publish of a staged site. A file it
// cannot read, and every file once its byte or time budget is spent, has no
// variant and is served identity; it exits 0. It prints nothing unless the
// variants stopped early or -running could not be held: Render's build log
// says nothing about compression, nor about a manifest or an image.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/listedfile"
	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

func main() {
	os.Exit(variants(os.Args[1:], os.Stderr))
}

// variants runs the step for args, reporting an early stop on stderr, and
// returns its exit status: 0 whatever happens to the variants, so the
// publish goes on, and stagesignal.NotStagedExit for a site the staging
// step beside it did not stage.
func variants(args []string, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case imagesMode:
			return imagePass(args[1:], os.Stdin, os.Stdout, stderr)
		case lateMode:
			return late(args[1:], stderr)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(stderr, "static-variants: stopped: %v\n", r)
		}
	}()
	flags := flag.NewFlagSet("static-variants", flag.ContinueOnError)
	flags.SetOutput(stderr)
	site := flags.String("site", "", "the staged site directory, read only")
	out := flags.String("out", "", "directory the finished variants are left in for the upload")
	staging := flags.String("staging", "", "directory a variant is written in until it is complete, outside -out")
	prefix := flags.String("prefix", "", "the revision's key prefix the upload stores the site under, ending in /")
	maxBytes := flags.Int64("max-bytes", 512<<20, "variant bytes to write in all")
	maxDuration := flags.Duration("max-duration", 2*time.Minute, "time to spend encoding")
	maxImageDuration := flags.Duration("max-image-duration", 5*time.Second, "time of it to spend on images")
	running := flags.String("running", "", "a file, outside -out, the step holds locked until it ends")
	staged := flags.String("staged", "", "the FIFO to make and wait on for the staging step beside this one")
	terminationLog := flags.String("termination-log", "", "where the number of images the run did not get to is written")
	if err := flags.Parse(args); err != nil {
		return 0
	}
	if *site == "" || *out == "" || *staging == "" || *prefix == "" {
		_, _ = fmt.Fprintln(stderr, "static-variants: -site, -out, -staging and -prefix are required")
		return 0
	}
	if *running != "" {
		// Without the lock the upload waits for the step to start, then
		// stores what this run has left by then.
		release, err := hold(*running)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "static-variants: %v\n", err)
		} else {
			defer release()
		}
	}
	if *staged != "" {
		if err := stagesignal.Await(context.Background(), *staged, stagesignal.StartWait); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-variants: %v; no variant was written\n", err)
			return stagesignal.NotStagedExit
		}
	}
	b := &budget{left: *maxBytes, deadline: time.Now().Add(*maxDuration)}
	left, err := run(*site, *out, *staging, *prefix, b, *maxImageDuration)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: stopped: %v\n", err)
	}
	if left > 0 && *terminationLog != "" {
		if err := os.WriteFile(*terminationLog, []byte(identity.ImagesLeftReport(left)), 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-variants: report the images left: %v\n", err)
		}
	}
	return 0
}

// hold creates the file at path locked exclusively, under its name only once
// locked, and keeps it locked until release is called or the process ends.
func hold(path string) (release func(), err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".running-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

var (
	errBudget   = errors.New("the variant byte budget is spent")
	errDeadline = errors.New("the encoding time budget is spent")
)

// encoders is how many files the step encodes at once. Each holds one
// encoder (brotli's state is about 24 MiB, staticserver.brotliEncoderStateBytes),
// well inside the step's memory limit, and the step's CPU limit gives each a
// core (publish.variantsCPULimit).
const encoders = 2

// budget is what the step may still spend, shared by its encoders.
type budget struct {
	mu       sync.Mutex
	left     int64 // variant bytes
	deadline time.Time
}

// take reserves n bytes, or reports that fewer are left.
func (b *budget) take(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.left {
		return false
	}
	b.left -= n
	return true
}

// refund gives back n reserved bytes that were not written.
func (b *budget) refund(n int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.left += n
}

// remaining is what is left of the bytes.
func (b *budget) remaining() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.left
}

// run writes the variants of every file under siteDir that gets them into
// outDir, and the revision's manifest, for the revision stored under prefix.
// It returns how many images the manifest lists as left for a pass after the
// publish, and the error that stopped the variants early, if any.
func run(siteDir, outDir, stagingDir, prefix string, b *budget,
	maxImageDuration time.Duration) (left int, stopped error) {
	site, err := openSite(siteDir, outDir, stagingDir)
	if err != nil {
		return 0, err
	}
	defer func() { _ = site.Close() }()
	files, listed := list(site, prefix)
	var manifest staticmanifest.Manifest
	var large, reencoded []siteFile
	for _, f := range files {
		manifest.AddFile(f.rel, f.listed.Size())
		switch {
		case staticserver.Precompressed("/"+f.rel, f.listed.Size()):
			large = append(large, f)
		case staticserver.Reencoded("/"+f.rel, f.listed.Size()):
			reencoded = append(reencoded, f)
		}
	}
	stopped = encodeAll(site, large, identity.StaticVariantPrefix(prefix), outDir, stagingDir, b, &manifest)
	if len(reencoded) > 0 {
		all := images{files: inOrder(reencoded),
			siteDir: siteDir, outDir: outDir, stagingDir: stagingDir, prefix: prefix}
		deadline := time.Now().Add(maxImageDuration)
		if deadline.After(b.deadline) {
			deadline = b.deadline
		}
		done, err := all.encode(b, deadline)
		stopped = errors.Join(stopped, err)
		all.eachForm(manifest.AddVariant)
		for _, f := range all.only(done, stageWaiting, stageBegun).files {
			if manifest.AddImageLeft(f.rel, f.listed.Size()) {
				left++
			}
		}
	}
	if !listed {
		// The revision is served as one published before there were any.
		return 0, stopped
	}
	if err := place(filepath.Join(outDir, identity.StaticManifestName), stagingDir, manifest.Write); err != nil {
		return 0, stopped
	}
	return left, stopped
}

// openSite opens siteDir, and makes the two directories a step writes in: what
// stores outDir after it reads it whether or not any file got a variant.
func openSite(siteDir, outDir, stagingDir string) (*os.Root, error) {
	for _, dir := range []string{outDir, stagingDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return os.OpenRoot(siteDir)
}

// list is every file of site that the upload stores under prefix, and whether
// that is all of them: an unreadable directory's files are left out. So is
// every entry but a regular file (a symlink, a device), as the upload leaves
// it out, a file whose key the store cannot name, or a directory whose every
// file's key it cannot, and git metadata, which the server never serves.
func list(site *os.Root, prefix string) (files []siteFile, all bool) {
	all = true
	// Every error is judged here, so the walk itself never fails.
	_ = fs.WalkDir(site.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			all = false
			return nil
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() && rel != "." && identity.StaticPathFault(prefix, rel, true) != "" {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || identity.StaticPathFault(prefix, rel, false) != "" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			all = false
			return nil
		}
		files = append(files, siteFile{rel: rel, listed: info})
		return nil
	})
	return files, all
}

// siteFile is a regular file of the site, by its slash-separated path, as the
// walk listed it.
type siteFile struct {
	rel    string
	listed fs.FileInfo
}

// encodeAll writes the variants of large, the site's files that get them,
// encoders files at a time, and lists each one written in manifest. A variant
// whose key under variantPrefix the store cannot name is not written. The
// first error other than errUnreadable stops them: no file starts after it,
// and it is returned.
func encodeAll(site *os.Root, large []siteFile, variantPrefix, outDir, stagingDir string, b *budget,
	manifest *staticmanifest.Manifest) error {
	var mu sync.Mutex
	var stopped error
	halted := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return stopped != nil
	}
	files := make(chan siteFile)
	var wg sync.WaitGroup
	for range encoders {
		wg.Go(func() {
			for f := range files {
				for _, coding := range staticserver.VariantCodings {
					if halted() {
						break
					}
					if identity.StaticKeyFault(variantPrefix+staticmanifest.VariantPath(coding, f.rel)) != "" {
						continue
					}
					n, err := writeVariant(site, f, coding, outDir, stagingDir, b)
					if errors.Is(err, errUnreadable) {
						break
					}
					mu.Lock()
					if err == nil {
						manifest.AddVariant(coding, f.rel, n)
					} else if stopped == nil {
						stopped = err
					}
					mu.Unlock()
				}
			}
		})
	}
	for _, f := range large {
		if halted() {
			break
		}
		files <- f
	}
	close(files)
	wg.Wait()
	return stopped
}

// errUnreadable is a site file that cannot be opened as the regular file the
// walk listed: it gets no variant, and the step goes on to the next.
var errUnreadable = errors.New("not a readable regular file")

// writeVariant encodes the site file f in coding and moves the result to
// its place under outDir, and returns its size. Any other failure than
// errUnreadable leaves nothing behind and stops the variants.
func writeVariant(site *os.Root, f siteFile, coding, outDir, stagingDir string, b *budget) (int64, error) {
	src, err := listedfile.Open(site, f.rel, f.listed)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", errUnreadable, err)
	}
	defer func() { _ = src.Close() }()
	var written int64
	err = place(variantFile(outDir, coding, f.rel), stagingDir, func(w io.Writer) error {
		dst := &budgetWriter{w: w, b: b}
		defer func() { written = dst.written }()
		if err := staticserver.EncodeVariant(dst, &deadlineReader{r: src, deadline: b.deadline}, coding); err != nil {
			return fmt.Errorf("%s variant of %s: %w", coding, f.rel, err)
		}
		return nil
	})
	return written, err
}

// variantFile is where outDir holds the variant of the site file rel.
func variantFile(outDir, coding, rel string) string {
	return filepath.Join(outDir, filepath.FromSlash(staticmanifest.VariantPath(coding, rel)))
}

// place writes a file to final with write: under stagingDir until it is
// complete, then moved, so the upload never stores part of it. It leaves
// nothing behind when it fails.
func place(final, stagingDir string, write func(io.Writer) error) (err error) {
	partial, err := os.CreateTemp(stagingDir, "partial-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = partial.Close()
			_ = os.Remove(partial.Name())
		}
	}()
	buffered := bufio.NewWriterSize(partial, 64<<10)
	if err := write(buffered); err != nil {
		return err
	}
	if err := buffered.Flush(); err != nil {
		return err
	}
	if err := partial.Chmod(0o644); err != nil {
		return err
	}
	if err := partial.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return err
	}
	return os.Rename(partial.Name(), final)
}

// budgetWriter charges what it writes to its budget and refuses a write past
// it.
type budgetWriter struct {
	w       io.Writer
	b       *budget
	written int64
}

func (w *budgetWriter) Write(p []byte) (int, error) {
	if !w.b.take(int64(len(p))) {
		return 0, errBudget
	}
	n, err := w.w.Write(p)
	w.b.refund(int64(len(p) - n))
	w.written += int64(n)
	return n, err
}

// deadlineReader refuses a read once its deadline has passed.
type deadlineReader struct {
	r        io.Reader
	deadline time.Time
}

func (r *deadlineReader) Read(p []byte) (int, error) {
	if time.Now().After(r.deadline) {
		return 0, errDeadline
	}
	return r.r.Read(p)
}
