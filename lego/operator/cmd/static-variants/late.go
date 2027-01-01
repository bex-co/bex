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
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
)

// A site's images get their forms after its deploy is live (w8-routine/m1003,
// w8-routine/611, docs/ADR029-static-sites.md § Images left), in a pod of their
// own (publish.ImagesJob): one step reads them from the store into -site, this
// one encodes them, and a third stores what is in -out. This one holds no store
// credential. The images it has not got to by the end of its time are named in
// -out too (staticmanifest.LeftFile), for another pass (w8-routine/620).
//
// Usage: static-variants late -site <dir> -out <dir> -staging <dir> -prefix <revision prefix>
// [-max-bytes N] [-max-duration D] [-until T]

// lateMode is the first argument of that step.
const lateMode = "late"

// late runs the step and returns its exit status: 0 whatever happens to the
// images, so that the forms it made are stored, unless it cannot say which are
// left.
func late(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("static-variants late", flag.ContinueOnError)
	flags.SetOutput(stderr)
	siteDir := flags.String("site", "", "the directory of the images, by their paths under the site, read only")
	out := flags.String("out", "", "directory the finished forms are left in for the store step")
	staging := flags.String("staging", "", "directory a form is written in until it is complete, outside -out")
	prefix := flags.String("prefix", "", "the revision's key prefix, ending in /")
	maxBytes := flags.Int64("max-bytes", 2<<30, "bytes of forms to write in all")
	maxDuration := flags.Duration("max-duration", 15*time.Minute, "time to spend encoding")
	var until time.Time
	flags.TextVar(&until, "until", until, "when to stop encoding, however little of -max-duration is spent")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *siteDir == "" || *out == "" || *staging == "" || *prefix == "" {
		_, _ = fmt.Fprintln(stderr, "static-variants late: -site, -out, -staging and -prefix are required")
		return 2
	}
	site, err := openSite(*siteDir, *out, *staging)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: %v\n", err)
		return 1
	}
	defer func() { _ = site.Close() }()
	files, _ := list(site, *prefix)
	var left []siteFile
	for _, f := range files {
		if staticserver.Reencoded("/"+f.rel, f.listed.Size()) {
			left = append(left, f)
		}
	}
	all := images{files: inOrder(left), siteDir: *siteDir, outDir: *out, stagingDir: *staging, prefix: *prefix}
	deadline := time.Now().Add(*maxDuration)
	if !until.IsZero() && until.Before(deadline) {
		deadline = until
	}
	notReached, err := all.encodeThrough(&budget{left: *maxBytes}, deadline)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: stopped: %v\n", err)
	}
	// Written when none is left too: the process that decodes writes in -out.
	if err := place(filepath.Join(*out, staticmanifest.LeftFile), *staging, func(w io.Writer) error {
		for _, f := range notReached {
			if _, err := io.WriteString(w, f.rel+"\x00"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-variants: say which images are left: %v\n", err)
		return 1
	}
	return 0
}

// encodeThrough runs the image pass over i until deadline, within b, and again
// after each crash of it: over the images it had yet to begin, and then over
// each it had in hand alone, so that an image that ends the pass costs no other
// its forms. One that ends it alone is taken once more without its WebP. It
// returns the images it did not get to, or was not done with, before something
// other than an image ended it, and why the pass stopped, or the last crash.
func (i images) encodeThrough(b *budget, deadline time.Time) (left []siteFile, stopped error) {
	for queue := []images{i}; len(queue) > 0; {
		batch := queue[0]
		queue = queue[1:]
		if len(batch.files) == 0 {
			continue
		}
		done, err := batch.encode(b, deadline)
		batch.charge(b)
		if err == nil {
			continue
		}
		stopped = err
		inHand := batch.only(done, stageBegun)
		if errors.Is(err, errImageDeadline) || len(inHand.files) == 0 { // out of time, or no image's doing
			left = append(batch.only(done, stageWaiting).files, inHand.files...)
			for _, later := range queue {
				left = append(left, later.files...)
			}
			return left, err
		}
		if len(batch.files) == 1 {
			if !batch.ownOnly { // its doing; else it stays as published
				batch.ownOnly = true
				queue = append([]images{batch}, queue...)
			}
			continue
		}
		queue = append([]images{batch.only(done, stageWaiting)}, queue...)
		for _, f := range inHand.files {
			alone := batch
			alone.files = []siteFile{f}
			queue = append(queue, alone)
		}
	}
	return nil, stopped
}
