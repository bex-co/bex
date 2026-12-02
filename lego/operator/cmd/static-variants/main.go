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
// Usage: static-variants -site <dir> -out <dir> -staging <dir> [-max-bytes N] [-max-duration D]
//
// The staged site is tenant output: only regular files are read, through an
// os.Root over -site, so no symlink is followed out of it, and the upload's
// --no-follow-symlinks skips the same entries. Each variant is written under
// -staging and moved into -out, laid out as staticserver.VariantPath, only
// once complete, so the upload never stores part of one.
//
// It never fails the publish. A file it cannot read, and every file once its
// byte or time budget is spent, has no variant and is served identity; it
// always exits 0. It prints nothing unless it stopped early: Render's build
// log says nothing about compression.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

func main() {
	variants(os.Args[1:], os.Stderr)
}

// variants runs the step for args, reporting an early stop on stderr. It
// returns nothing: whatever happens, the publish goes on.
func variants(args []string, stderr io.Writer) {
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
	maxBytes := flags.Int64("max-bytes", 512<<20, "variant bytes to write in all")
	maxDuration := flags.Duration("max-duration", 2*time.Minute, "time to spend encoding")
	if err := flags.Parse(args); err != nil {
		return
	}
	if *site == "" || *out == "" || *staging == "" {
		_, _ = fmt.Fprintln(stderr, "static-variants: -site, -out and -staging are required")
		return
	}
	b := &budget{left: *maxBytes, deadline: time.Now().Add(*maxDuration)}
	if err := run(*site, *out, *staging, b); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: stopped: %v\n", err)
	}
}

var (
	errBudget   = errors.New("the variant byte budget is spent")
	errDeadline = errors.New("the encoding time budget is spent")
)

// budget is what the step may still spend.
type budget struct {
	left     int64 // variant bytes
	deadline time.Time
}

// run writes the variants of every file under siteDir that gets them into
// outDir. It returns the error that stopped it early, if any.
func run(siteDir, outDir, stagingDir string, b *budget) error {
	// The upload syncs outDir whether or not any file gets a variant.
	for _, dir := range []string{outDir, stagingDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	site, err := os.OpenRoot(siteDir)
	if err != nil {
		return err
	}
	defer func() { _ = site.Close() }()
	return fs.WalkDir(site.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		// An unreadable directory's files, and every entry but a regular
		// file (a symlink, a device), are left out.
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !staticserver.Precompressed("/"+rel, info.Size()) {
			return nil
		}
		for _, coding := range staticserver.VariantCodings {
			err := writeVariant(site, rel, coding, outDir, stagingDir, b)
			if errors.Is(err, errUnreadable) {
				return nil
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// errUnreadable is a site file that cannot be opened as a regular file: it
// gets no variant, and the step goes on to the next.
var errUnreadable = errors.New("not a readable regular file")

// writeVariant encodes the site file at rel in coding and moves the result to
// its place under outDir. Any other failure than errUnreadable leaves nothing
// behind and stops the step.
func writeVariant(site *os.Root, rel, coding, outDir, stagingDir string, b *budget) (err error) {
	src, err := site.Open(rel)
	if err != nil {
		return fmt.Errorf("%w: %v", errUnreadable, err)
	}
	defer func() { _ = src.Close() }()
	if info, err := src.Stat(); err != nil || !info.Mode().IsRegular() {
		return errUnreadable
	}
	partial, err := os.CreateTemp(stagingDir, "variant-*")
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
	dst, in := &budgetWriter{w: buffered, b: b}, &deadlineReader{r: src, deadline: b.deadline}
	if err := staticserver.EncodeVariant(dst, in, coding); err != nil {
		return fmt.Errorf("%s variant of %s: %w", coding, rel, err)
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
	final := filepath.Join(outDir, filepath.FromSlash(staticserver.VariantPath(coding, rel)))
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return err
	}
	return os.Rename(partial.Name(), final)
}

// budgetWriter charges what it writes to its budget and refuses a write past
// it.
type budgetWriter struct {
	w io.Writer
	b *budget
}

func (w *budgetWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.b.left {
		return 0, errBudget
	}
	n, err := w.w.Write(p)
	w.b.left -= int64(n)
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
