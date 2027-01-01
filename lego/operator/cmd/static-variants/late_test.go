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
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runLate runs the step of the pass after a deploy and returns what it printed.
func (d dirs) runLate(t *testing.T, extra ...string) string {
	t.Helper()
	var stderr bytes.Buffer
	args := slices.Concat([]string{lateMode, "-site", d.site, "-out", d.out, "-staging", d.staging,
		"-prefix", testPrefix}, extra)
	if code := variants(args, &stderr); code != 0 {
		t.Fatalf("the step exited %d: %s", code, stderr.String())
	}
	return stderr.String()
}

// Each image gets the forms a publish would have given it, and one that gets
// none costs no other its own: the corrupt, the oversized, and one that ends
// the process each time it is begun. One whose WebP does gets its other form.
func TestTheLatePassMakesTheFormsLeft(t *testing.T) {
	photo := pngFile(t, picture(240, 180, 12))
	files := map[string][]byte{
		"a/photo.jpg": jpegFile(t, picture(240, 180, 12)), "b.png": photo, "c.png": photo, "d.png": photo, "e.png": photo,
		"cut.png": photo[:len(photo)/2], "large.png": claiming(photo, 12000, 12000), "text.png": []byte("no image"),
	}
	published := newDirs(t)
	published.writeSite(t, files)
	published.runStep(t)
	all := published.written(t)
	if len(all) != 10 {
		t.Fatalf("a publish makes %q", all)
	}

	t.Run("all", func(t *testing.T) {
		d := newDirs(t)
		d.writeSite(t, files)
		if printed := d.runLate(t); printed != "" {
			t.Errorf("printed %q", printed)
		}
		if got := d.written(t); !slices.Equal(got, all) {
			t.Errorf("forms = %q, want a publish's %q", got, all)
		}
		want := published.variantSizes(t, map[string]int64{})
		if got := d.variantSizes(t, map[string]int64{}); !maps.Equal(got, want) {
			t.Errorf("sizes = %v, want %v", got, want)
		}
		d.assertNoPartial(t)
	})
	for name, lost := range map[string][]string{
		"one that ends the process": {"smaller/c.png", "webp/c.png"},
		"one whose WebP ends it":    {"webp/c.png"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(passHolds, "c.png")
			t.Setenv(passKilled, "1")
			if len(lost) == 1 {
				t.Setenv(passSpares, "1")
			}
			d := newDirs(t)
			d.writeSite(t, files)
			printed := d.runLate(t, "-max-duration", "1m")
			if !strings.Contains(printed, "image pass") || strings.Count(printed, "\n") > 3 {
				t.Errorf("printed %q, want the crash named once", printed)
			}
			want := slices.DeleteFunc(slices.Clone(all), func(form string) bool { return slices.Contains(lost, form) })
			if got := d.written(t); !slices.Equal(got, want) {
				t.Errorf("forms = %q, want all but %q", got, lost)
			}
			d.assertNoPartial(t)
		})
	}
}

// The pass ends at its bounds with the forms it has made: the bytes hold for
// all runs of the process together.
func TestTheLatePassKeepsToItsBounds(t *testing.T) {
	photo := pngFile(t, picture(240, 180, 12))
	files := map[string][]byte{"a.png": photo, "b.png": photo, "c.png": photo, "d.png": photo}
	t.Run("time", func(t *testing.T) {
		t.Setenv(passHolds, "b.png")
		d := newDirs(t)
		d.writeSite(t, files)
		start := time.Now()
		printed := d.runLate(t, "-max-duration", "2s")
		if took := time.Since(start); took > 8*time.Second || !strings.Contains(printed, "time budget for images") {
			t.Errorf("printed %q after %v", printed, took)
		}
		if got := d.written(t); slices.Contains(got, "webp/b.png") || !slices.Contains(got, "webp/d.png") {
			t.Errorf("forms = %q, want all but b.png's", got)
		}
		d.assertNoPartial(t)
	})
	t.Run("the Job's time", func(t *testing.T) {
		d := newDirs(t)
		d.writeSite(t, files)
		printed := d.runLate(t, "-until", time.Now().Add(-time.Second).UTC().Format(time.RFC3339))
		if got := d.written(t); len(got) != 0 || !strings.Contains(printed, "time budget for images") {
			t.Errorf("wrote %q and printed %q past its time", got, printed)
		}
		d.runLate(t, "-until", time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		if got := d.written(t); len(got) != 8 {
			t.Errorf("forms = %q with time left, want all", got)
		}
	})
	t.Run("bytes", func(t *testing.T) {
		whole := newDirs(t)
		whole.writeSite(t, files)
		whole.runLate(t)
		var each int64
		for form, size := range whole.variantSizes(t, map[string]int64{}) {
			if strings.HasSuffix(form, "/a.png") {
				each += size
			}
		}
		// The process ends at the third image with two done, and starts again
		// with what those two left of a budget for three.
		t.Setenv(passHolds, "c.png")
		t.Setenv(passKilled, "1")
		d := newDirs(t)
		d.writeSite(t, files)
		budget := 2*each + each/2
		d.runLate(t, "-max-duration", "1m", "-max-bytes", strconv.FormatInt(budget, 10))
		var total int64
		for _, size := range d.variantSizes(t, map[string]int64{}) {
			total += size
		}
		if total > budget || total <= each {
			t.Errorf("wrote %d bytes within %d, one image's forms being %d", total, budget, each)
		}
	})
}
