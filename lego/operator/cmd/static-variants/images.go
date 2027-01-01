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
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/listedfile"
	"github.com/bex-co/bex/lego/operator/internal/staticimage"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// The image pass (w8-routine/m1002, docs/ADR029-static-sites.md § Images)
// decodes files a customer published, so it runs in a process of its own,
// which the step ends after its time and the kernel when it outgrows its
// memory. Whatever ends it, the forms it has put in place are whole, and the
// step knows which images it was done with (progress): it lists the rest in the
// manifest, and the pass after the deploy makes theirs (late.go).

// imagesMode is the first argument of the process that runs the pass.
const imagesMode = "images"

const (
	// maxImageMemory bounds the images in hand at once by what each takes
	// (staticimage.Image.Memory). Two fit whatever is in them up to 6 million
	// pixels of a JPEG each. One of over 12.2 million, or of 10.7 of an opaque
	// PNG and 4.7 of a transparent one, may need all of it, and is taken alone.
	// The collector keeps the process near it.
	maxImageMemory = 432 << 20
	// aloneImageMemory bounds what an image taken alone may hold. It has room
	// for a phone's photo of 48 million pixels, and asks no more of the
	// container: 23 photos of 24 to 48 million took it to 567 MiB, and to 565 with
	// maxImageMemory for each. Noise that just fits takes 675, and may take the
	// process past imageDataLimit: it then gets its own format (late.go).
	aloneImageMemory = 608 << 20
	// imageDataLimit is the memory the kernel lets the process map, for what
	// Memory does not foresee and what the runtime has yet to give back. It
	// is under the container's limit (publish.variantsMemoryLimit), past which
	// the kernel would end the step, and the publish, instead.
	imageDataLimit = 960 << 20
)

// images are files of one site for the image pass, in the order it takes them,
// and where their forms go.
type images struct {
	files                               []siteFile
	siteDir, outDir, stagingDir, prefix string
	// slow is whether the pass takes the images that are too slow for a
	// deploy to wait for (staticimage.Image.Slow), or leaves them.
	slow bool
	// ownOnly is whether the pass leaves out the WebP (staticimage.Image.Encode).
	ownOnly bool
}

// encode runs the image pass over i until deadline, within what b has left.
// It returns how far the pass got, and why it ended early, if it did.
func (i images) encode(b *budget, deadline time.Time) (*progress, error) {
	p := newProgress(i.files)
	ctx, cancel := context.WithDeadlineCause(context.Background(), deadline, errImageDeadline)
	defer cancel()
	self, err := os.Executable()
	if err != nil {
		return p, err
	}
	// Its unfinished files go with the directory.
	staging := filepath.Join(i.stagingDir, imagesMode)
	if err := os.Mkdir(staging, 0o755); err != nil {
		return p, err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	// The encoders of the large files have left their memory to this process.
	debug.FreeOSMemory()
	cmd := exec.CommandContext(ctx, self, imagesMode, "-site", i.siteDir, "-out", i.outDir, "-staging", staging,
		"-prefix", i.prefix, "-max-bytes", strconv.FormatInt(b.remaining(), 10), "-slow="+strconv.FormatBool(i.slow),
		"-own-only="+strconv.FormatBool(i.ownOnly))
	var names strings.Builder
	for _, f := range i.files {
		names.WriteString(f.rel + "\x00")
	}
	var said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(names.String()), p, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return p, context.Cause(ctx)
		}
		// Of a crash, its first line without the stacks.
		line, _, _ := strings.Cut(said.String(), "\n")
		return p, fmt.Errorf("the image pass: %w: %s", err, line)
	}
	return p, nil
}

var errImageDeadline = errors.New("the time budget for images is spent")

// progress is how far an image pass got with each of its images. The pass
// says so on its standard output as it goes (report), so it is known of one
// that was killed too.
type progress struct {
	at   map[string]stage
	part []byte // of a report still to end
}

// stage is how far the pass got with an image.
type stage byte

const (
	stageWaiting stage = iota
	// stageBegun is an image the pass had in hand.
	stageBegun
	// stageDone is an image the pass has nothing more to do for: its forms are
	// in place, or it gets none.
	stageDone
)

func newProgress(files []siteFile) *progress {
	p := &progress{at: make(map[string]stage, len(files))}
	for _, f := range files {
		p.at[f.rel] = stageWaiting
	}
	return p
}

// report is what the pass writes when it gets the image rel to stage s.
func report(w io.Writer, rel string, s stage) {
	_, _ = w.Write(append([]byte{byte(s)}, rel+"\x00"...))
}

// Write reads the reports in b. The pass decodes a customer's files, so
// one of an image it was not given counts for nothing.
func (p *progress) Write(b []byte) (int, error) {
	n := len(b)
	for {
		end := bytes.IndexByte(b, 0)
		if end < 0 {
			break
		}
		if said := append(p.part, b[:end]...); len(said) > 0 {
			if at, given := p.at[string(said[1:])]; given && stage(said[0]) > at && stage(said[0]) <= stageDone {
				p.at[string(said[1:])] = stage(said[0])
			}
		}
		p.part, b = p.part[:0], b[end+1:]
	}
	if len(p.part)+len(b) <= identity.MaxStaticKeyBytes+1 { // the longest name, or no name
		p.part = append(p.part, b...)
	}
	return n, nil
}

// only is the files of i the pass got to one of stages with.
func (i images) only(p *progress, stages ...stage) images {
	files := i.files
	i.files = nil
	for _, f := range files {
		if slices.Contains(stages, p.at[f.rel]) {
			i.files = append(i.files, f)
		}
	}
	return i
}

// eachForm calls do with every form of i's files that is in outDir, one of
// staticmanifest.ImageForms, its image and its size.
func (i images) eachForm(do func(form, rel string, size int64)) {
	for _, f := range i.files {
		for _, form := range staticmanifest.ImageForms {
			if info, err := os.Stat(variantFile(i.outDir, form, f.rel)); err == nil {
				do(form, f.rel, info.Size())
			}
		}
	}
}

// imagePass is the process of the image pass: it writes the forms of every
// image named in stdin, in that order, and says in stdout how far it got.
func imagePass(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("static-variants images", flag.ContinueOnError)
	flags.SetOutput(stderr)
	siteDir := flags.String("site", "", "the staged site directory, read only")
	out := flags.String("out", "", "directory the finished forms are left in for the upload")
	staging := flags.String("staging", "", "directory a form is written in until it is complete, outside -out")
	prefix := flags.String("prefix", "", "the revision's key prefix the upload stores the site under, ending in /")
	maxBytes := flags.Int64("max-bytes", 0, "bytes to write in all")
	slow := flags.Bool("slow", false, "take the images no deploy should wait for too")
	ownOnly := flags.Bool("own-only", false, "make no WebP")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	// macOS, where only the tests run, refuses a limit under the hundreds of
	// GiB of address space every process starts with, so there it has none.
	limit := syscall.Rlimit{Cur: imageDataLimit, Max: imageDataLimit}
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &limit); err != nil && runtime.GOOS != "darwin" {
		_, _ = fmt.Fprintf(stderr, "static-variants: bound the image pass's memory: %v\n", err)
		return 1
	}
	debug.SetMemoryLimit(maxImageMemory)
	names, err := io.ReadAll(stdin)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: read the images' names: %v\n", err)
		return 1
	}
	site, err := os.OpenRoot(*siteDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: %v\n", err)
		return 1
	}
	defer func() { _ = site.Close() }()
	b := &budget{left: *maxBytes}
	memory := semaphore.NewWeighted(maxImageMemory)
	variantPrefix := identity.StaticVariantPrefix(*prefix)
	files := make(chan string)
	var wg sync.WaitGroup
	for range encoders {
		wg.Go(func() {
			for rel := range files {
				report(stdout, rel, stageBegun)
				// Any other error leaves the image as published, for good.
				err := writeForms(site, rel, variantPrefix, *out, *staging, b, memory, *slow, *ownOnly)
				if !errors.Is(err, errLeft) {
					report(stdout, rel, stageDone)
				}
			}
		})
	}
	for rel := range strings.SplitSeq(string(names), "\x00") {
		if rel != "" {
			files <- rel
		}
	}
	close(files)
	wg.Wait()
	return 0
}

// inOrder orders images for the pass, whose time may not reach all: the largest
// save the most, and a GIF takes the time of many stills.
func inOrder(files []siteFile) []siteFile {
	gif := func(f siteFile) int {
		if strings.EqualFold(filepath.Ext(f.rel), ".gif") {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(files, func(a, b siteFile) int {
		return cmp.Or(cmp.Compare(gif(a), gif(b)), cmp.Compare(b.listed.Size(), a.listed.Size()))
	})
	return files
}

// errLeft is an image another pass may make the forms of: this one had no room
// for them, or no time for such an image.
var errLeft = errors.New("the image is left")

// writeForms writes the forms of the image rel that are worth storing, once
// memory has room for it.
func writeForms(site *os.Root, rel, variantPrefix, outDir, stagingDir string, b *budget,
	memory *semaphore.Weighted, slow, ownOnly bool) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: %v", rel, r)
		}
	}()
	listed, err := site.Lstat(rel)
	if err != nil {
		return err
	}
	src, err := listedfile.Open(site, rel, listed)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	img, err := staticimage.Open(src, listed.Size(), maxImageMemory, aloneImageMemory)
	if err != nil {
		return err
	}
	if img.Slow() && !slow {
		return errLeft
	}
	if err := memory.Acquire(context.Background(), img.Memory()); err != nil {
		return err
	}
	defer memory.Release(img.Memory())
	forms, err := img.Encode(ownOnly)
	if err != nil {
		return err
	}
	// The WebP first: a server that finds the other form alone takes it for
	// the smallest (staticmanifest.ImageForms).
	for _, form := range []struct {
		name string
		body []byte
	}{{staticmanifest.ImageWebP, forms.WebP}, {staticmanifest.ImageSmaller, forms.Own}} {
		if form.body == nil || identity.StaticKeyFault(variantPrefix+staticmanifest.VariantPath(form.name, rel)) != "" {
			continue
		}
		err := place(variantFile(outDir, form.name, rel), stagingDir, func(w io.Writer) error {
			_, err := (&budgetWriter{w: w, b: b}).Write(form.body)
			return err
		})
		if err != nil {
			return fmt.Errorf("%w: %w", errLeft, err)
		}
	}
	return nil
}
