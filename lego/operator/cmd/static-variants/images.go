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
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

// The image pass (w8-routine/m1002, docs/ADR029-static-sites.md § Images)
// decodes files a customer published, so it runs in a process of its own,
// which the step ends after its time and the kernel when it outgrows its
// memory. Whatever ends it, the forms it has put in place are whole, the
// images it did not reach are served as published, and the publish goes on.

// imagesMode is the first argument of the process that runs the pass.
const imagesMode = "images"

const (
	// maxImageMemory bounds the images in hand at once by what each takes
	// (staticimage.Image.Memory), and with it the largest image: 12.2 million
	// pixels of a JPEG, which is a phone's photo, 8.7 of an opaque PNG and 4.5
	// of a transparent one. The collector keeps the process near it.
	maxImageMemory = 432 << 20
	// imageDataLimit is the memory the kernel lets the process map, for what
	// Memory does not foresee and what the runtime has yet to give back. It
	// is under the container's limit (publish.variantsMemoryLimit), past which
	// the kernel would end the step, and the publish, instead.
	imageDataLimit = 960 << 20
)

// encodeImages runs the image pass for at most maxDuration, within what b has
// left, and returns why it ended early, if it did.
func encodeImages(siteDir, outDir, stagingDir, prefix string, b *budget, maxDuration time.Duration) error {
	deadline := time.Now().Add(maxDuration)
	if deadline.After(b.deadline) {
		deadline = b.deadline
	}
	ctx, cancel := context.WithDeadlineCause(context.Background(), deadline, errImageDeadline)
	defer cancel()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// Its unfinished files go with the directory.
	staging := filepath.Join(stagingDir, imagesMode)
	if err := os.Mkdir(staging, 0o755); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	// The encoders of the large files have left their memory to this process.
	debug.FreeOSMemory()
	cmd := exec.CommandContext(ctx, self, imagesMode, "-site", siteDir, "-out", outDir, "-staging", staging,
		"-prefix", prefix, "-max-bytes", strconv.FormatInt(b.remaining(), 10))
	var said bytes.Buffer
	cmd.Stderr = &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		// Of a crash, its first line without the stacks.
		line, _, _ := strings.Cut(said.String(), "\n")
		return fmt.Errorf("the image pass: %w: %s", err, line)
	}
	return nil
}

var errImageDeadline = errors.New("the time budget for images is spent")

// listImageForms lists in manifest the forms of files, images, that the image pass
// left in outDir.
func listImageForms(manifest *staticserver.Manifest, files []siteFile, outDir string) {
	for _, f := range files {
		for _, form := range staticserver.ImageForms {
			if info, err := os.Stat(variantFile(outDir, form, f.rel)); err == nil {
				manifest.AddVariant(form, f.rel, info.Size())
			}
		}
	}
}

// images is the process of the image pass: it writes the forms of every image
// of the site, the largest first, as those save the most.
func images(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("static-variants images", flag.ContinueOnError)
	flags.SetOutput(stderr)
	site := flags.String("site", "", "the staged site directory, read only")
	out := flags.String("out", "", "directory the finished forms are left in for the upload")
	staging := flags.String("staging", "", "directory a form is written in until it is complete, outside -out")
	prefix := flags.String("prefix", "", "the revision's key prefix the upload stores the site under, ending in /")
	maxBytes := flags.Int64("max-bytes", 0, "bytes to write in all")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	limit := syscall.Rlimit{Cur: imageDataLimit, Max: imageDataLimit}
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &limit); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: bound the image pass's memory: %v\n", err)
		return 1
	}
	debug.SetMemoryLimit(maxImageMemory)
	root, err := os.OpenRoot(*site)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: %v\n", err)
		return 1
	}
	defer func() { _ = root.Close() }()
	b := &budget{left: *maxBytes}
	memory := semaphore.NewWeighted(maxImageMemory)
	files := make(chan siteFile)
	var wg sync.WaitGroup
	for range encoders {
		wg.Go(func() {
			for f := range files {
				// Its error leaves the image as published, and no other.
				_ = writeForms(root, f, identity.StaticVariantPrefix(*prefix), *out, *staging, b, memory)
			}
		})
	}
	for _, f := range pictures(root, *prefix) {
		files <- f
	}
	close(files)
	wg.Wait()
	return 0
}

// pictures is the images of site to encode, the largest first.
func pictures(site *os.Root, prefix string) []siteFile {
	files, _ := list(site, prefix)
	files = slices.DeleteFunc(files, func(f siteFile) bool { return !staticserver.Reencoded("/"+f.rel, f.listed.Size()) })
	slices.SortStableFunc(files, func(a, b siteFile) int { return cmp.Compare(b.listed.Size(), a.listed.Size()) })
	return files
}

// writeForms writes the forms of the image f that are worth storing, once
// memory has room for it.
func writeForms(site *os.Root, f siteFile, variantPrefix, outDir, stagingDir string, b *budget,
	memory *semaphore.Weighted) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: %v", f.rel, r)
		}
	}()
	src, err := listedfile.Open(site, f.rel, f.listed)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	img, err := staticimage.Open(src, f.listed.Size())
	if err != nil {
		return err
	}
	if img.Memory() > maxImageMemory {
		return fmt.Errorf("%s takes %d bytes to encode", f.rel, img.Memory())
	}
	if err := memory.Acquire(context.Background(), img.Memory()); err != nil {
		return err
	}
	defer memory.Release(img.Memory())
	forms, err := img.Encode()
	if err != nil {
		return err
	}
	// The WebP first: a server that finds the other form alone takes it for
	// the smallest (staticserver.ImageForms).
	for _, form := range []struct {
		name string
		body []byte
	}{{staticserver.ImageWebP, forms.WebP}, {staticserver.ImageSmaller, forms.Own}} {
		if form.body == nil || identity.StaticKeyFault(variantPrefix+staticserver.VariantPath(form.name, f.rel)) != "" {
			continue
		}
		err := place(variantFile(outDir, form.name, f.rel), stagingDir, func(w io.Writer) error {
			_, err := (&budgetWriter{w: w, b: b}).Write(form.body)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
