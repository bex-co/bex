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
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// The step runs its image pass as itself, which in a test is the test binary:
// TestMain makes that process the pass, and does to it what a test asks for.
const (
	// passStarted names a file the pass leaves when it starts.
	passStarted = "BEX_TEST_IMAGE_PASS_STARTED"
	// passEnds is how the pass ends once its forms are in place: "outgrown"
	// takes memory until the kernel refuses, "stuck" never ends.
	passEnds = "BEX_TEST_IMAGE_PASS_ENDS"
	// passHolds names images, separated by commas, the pass never gets past
	// beginning, and passKilled, if set, kills it once it holds this many.
	// With passSpares it leaves alone a pass that makes no WebP.
	passHolds  = "BEX_TEST_IMAGE_PASS_HOLDS"
	passKilled = "BEX_TEST_IMAGE_PASS_KILLED_HOLDING"
	passSpares = "BEX_TEST_IMAGE_PASS_SPARES_OWN_ONLY"
)

// held is the standard output of a pass that never gets past beginning some
// of its images.
type held struct {
	images []string
	killed int
	mu     sync.Mutex
	holds  int
}

func (h *held) Write(b []byte) (int, error) {
	n, err := os.Stdout.Write(b)
	if b[0] != byte(stageBegun) || !slices.Contains(h.images, string(b[1:len(b)-1])) {
		return n, err
	}
	h.mu.Lock()
	h.holds++
	if h.holds == h.killed {
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	}
	h.mu.Unlock()
	time.Sleep(time.Hour)
	return n, err
}

func TestMain(m *testing.M) {
	if len(os.Args) < 2 || os.Args[1] != imagesMode {
		os.Exit(m.Run())
	}
	if started := os.Getenv(passStarted); started != "" {
		_ = os.WriteFile(started, nil, 0o600)
	}
	var code int
	spared := os.Getenv(passSpares) != "" && slices.Contains(os.Args, "-own-only=true")
	if images := os.Getenv(passHolds); images != "" && !spared {
		killed, _ := strconv.Atoi(os.Getenv(passKilled))
		code = imagePass(os.Args[2:], os.Stdin, &held{images: strings.Split(images, ","), killed: killed}, os.Stderr)
	} else {
		code = variants(os.Args[1:], os.Stderr)
	}
	switch os.Getenv(passEnds) {
	case "outgrown":
		for held := [][]byte{}; ; {
			held = append(held, bytes.Repeat([]byte{1}, 16<<20))
			if len(held) > 2*imageDataLimit>>24 {
				os.Exit(0) // no limit held it
			}
		}
	case "stuck":
		time.Sleep(time.Hour)
	}
	os.Exit(code)
}

// picture is a w by h photo-like image: colors that change slowly, with grain
// levels of noise.
func picture(w, h, grain int) *image.RGBA {
	noise := rand.New(rand.NewPCG(7, 8))
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		n := noise.Uint32()
		for c := range 3 {
			base := (i%w*90/w + i/w*90/h + c*30) * (256 - grain) / 256
			m.Pix[4*i+c] = uint8(base + int(n>>(8*c)&0xff)*(grain-1)/255)
		}
		m.Pix[4*i+3] = 255
	}
	return m
}

func pngFile(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegFile(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 97}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// claiming is a PNG file that says it has w by h pixels.
func claiming(file []byte, w, h uint32) []byte {
	b := bytes.Clone(file)
	binary.BigEndian.PutUint32(b[16:], w)
	binary.BigEndian.PutUint32(b[20:], h)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	return b
}

// gifFile is a GIF of n frames of w by h pixels, in which a square moves over
// colors that change slowly, whole in every frame.
func gifFile(t *testing.T, n, w, h int) []byte {
	t.Helper()
	g := &gif.GIF{}
	for i := range n {
		m := image.NewPaletted(image.Rect(0, 0, w, h), palette.Plan9)
		for p := range m.Pix {
			if m.Pix[p] = uint8(40 + (p%w*3+p/w*5)%100); p%w/8 == i%(w/8) && p/w/8 == 1 {
				m.Pix[p] = 200
			}
		}
		g.Image, g.Delay = append(g.Image, m), append(g.Delay, 5)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// writeSite writes files into d's site and returns what the manifest lists
// for them.
func (d dirs) writeSite(t *testing.T, files map[string][]byte) map[string]int64 {
	t.Helper()
	for rel, body := range files {
		writeFile(t, d.site, rel, body)
	}
	return sizes(files)
}

// A PNG and a JPEG get both forms, smaller than published. Every other file is
// left as it is, and so is an image that is corrupt, is something else, or
// claims more pixels than the pass decodes: the step stays green and silent.
func TestThePassReencodesImages(t *testing.T) {
	d := newDirs(t)
	photo := picture(240, 180, 12)
	pngBody := pngFile(t, photo)
	files := map[string][]byte{
		"img/photo.jpg":       jpegFile(t, photo),
		"img/a photo é.jpeg":  jpegFile(t, picture(180, 240, 12)),
		"logo.PNG":            pngBody,
		"hero.webp":           pngBody, // by its name
		"icon.svg":            []byte("<svg/>"),
		"favicon.ico":         pngBody,
		"index.html":          []byte("<h1>hi</h1>"),
		"broken/cut.png":      pngBody[:len(pngBody)/2],
		"broken/cut.jpg":      jpegFile(t, photo)[:2000],
		"broken/text.png":     []byte("not an image"),
		"broken/empty.png":    {},
		"broken/wide.png":     claiming(pngBody, 30000, 30000),
		"broken/large.png":    claiming(pngBody, 12000, 12000),
		".git/objects/xx.png": pngBody,
	}
	d.writeSite(t, files)
	if printed := d.runLate(t); printed != "" {
		t.Errorf("the step printed %q, want nothing", printed)
	}
	want := make([]string, 0, 6)
	for _, rel := range []string{"img/photo.jpg", "img/a photo é.jpeg", "logo.PNG"} {
		for _, form := range staticmanifest.ImageForms {
			want = append(want, staticmanifest.VariantPath(form, rel))
			b, err := os.ReadFile(variantFile(d.out, form, rel))
			if err != nil {
				t.Fatal(err)
			}
			if len(b) >= len(files[rel]) {
				t.Errorf("%s form of %s has %d bytes, the file %d", form, rel, len(b), len(files[rel]))
			}
			decode := webp.Decode
			if form == staticmanifest.ImageSmaller {
				if decode = jpeg.Decode; rel == "logo.PNG" {
					decode = png.Decode
				}
			}
			if m, err := decode(bytes.NewReader(b)); err != nil || m.Bounds().Dx() != 240 && m.Bounds().Dy() != 240 {
				t.Errorf("%s form of %s is not that image (%v)", form, rel, err)
			}
		}
	}
	slices.Sort(want)
	if got := d.written(t); !slices.Equal(got, want) {
		t.Errorf("forms written = %q, want %q", got, want)
	}
	d.assertNoPartial(t)
}

// No deploy waits for its site's images: the step that runs in a publish makes
// none of their forms and starts no process for them. It lists every one as
// left, whatever is in it, and tells the operator how many, or nothing where
// the site has none.
func TestAPublishLeavesEveryImageToThePass(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv(passStarted, started)
	others := map[string][]byte{"index.html": []byte("hi"), "a.webp": []byte("RIFF"), "a.gif.txt": []byte("GIF89a"),
		"over.png": make([]byte, 20<<20+1), ".git/objects/xx.png": []byte("x")}
	images := map[string][]byte{"img/photo.jpg": jpegFile(t, picture(240, 180, 12)),
		"logo.PNG": pngFile(t, picture(64, 64, 12)), "clip.gif": gifFile(t, 6, 160, 120), "broken.jpeg": []byte("no image")}
	for name, left := range map[string]map[string][]byte{"some": images, "none": nil} {
		t.Run(name, func(t *testing.T) {
			d := newDirs(t)
			listed := d.writeSite(t, others)
			delete(listed, ".git/objects/xx.png")
			for rel, size := range d.writeSite(t, left) {
				listed[rel], listed["/left/"+rel] = size, size
			}
			report := filepath.Join(t.TempDir(), "termination-log")
			if printed := d.runStep(t, "-termination-log", report); printed != "" {
				t.Errorf("the step printed %q, want nothing", printed)
			}
			if got := d.written(t); len(got) != 0 {
				t.Errorf("forms = %q, want none", got)
			}
			if got := d.manifest(t); !maps.Equal(got, listed) {
				t.Errorf("manifest = %v, want %v", got, listed)
			}
			b, err := os.ReadFile(report)
			if identity.ParseImagesLeftReport(string(b)) != len(left) || (err == nil) != (len(left) > 0) {
				t.Errorf("reported %q (%v), want %d images left", b, err, len(left))
			}
		})
	}
	if _, err := os.Stat(started); err == nil {
		t.Error("the image pass started in a publish")
	}
}

// A GIF gets its forms, however many pixels its frames have. One that is cut, is
// something else, or is no smaller in any form gets none.
func TestAGIFGetsItsForms(t *testing.T) {
	files := map[string][]byte{
		"clip.gif": gifFile(t, 6, 160, 120), "slow.gif": gifFile(t, 14, 320, 240),
		"cut.gif": gifFile(t, 6, 160, 120)[:3000], "text.gif": []byte("no image"), "dot.gif": gifFile(t, 1, 8, 8)[:820],
	}
	d := newDirs(t)
	d.writeSite(t, files)
	if printed := d.runLate(t); printed != "" {
		t.Errorf("the step printed %q", printed)
	}
	want := []string{"smaller/clip.gif", "smaller/slow.gif", "webp/clip.gif", "webp/slow.gif"}
	if got := d.written(t); !slices.Equal(got, want) {
		t.Errorf("forms = %q, want %q", got, want)
	}
	for form, size := range d.variantSizes(t, map[string]int64{}) {
		if published := len(files[filepath.Base(form)]); size >= int64(published) {
			t.Errorf("%s has %d bytes, the file %d", form, size, published)
		}
	}
}

// An image that may need all the memory for images in hand together gets its
// forms too. One that is more than it says costs no other its own.
func TestALargeImageGetsItsForms(t *testing.T) {
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{
		"large.jpg":  jpegFile(t, picture(4000, 3100, 1)), // over 12.2 million pixels, with no grain
		"small.jpg":  jpegFile(t, picture(240, 180, 12)),
		"larger.png": claiming(pngFile(t, picture(240, 180, 12)), 9000, 9000)})
	d.runLate(t)
	want := []string{"smaller/large.jpg", "smaller/small.jpg", "webp/large.jpg", "webp/small.jpg"}
	if got := d.written(t); !slices.Equal(got, want) {
		t.Errorf("forms = %q, want %q", got, want)
	}
}

// Whatever ends the image pass early, its time or its memory, the step ends
// then, exits 0, keeps the forms in place, and says why.
func TestTheStepOutlivesItsImagePass(t *testing.T) {
	for ends, reason := range map[string]string{"stuck": "time budget for images", "outgrown": "image pass"} {
		t.Run(ends, func(t *testing.T) {
			if ends == "outgrown" && runtime.GOOS == "darwin" {
				t.Skip("macOS sets the pass no memory limit to outgrow")
			}
			t.Setenv(passEnds, ends)
			d := newDirs(t)
			d.writeSite(t, map[string][]byte{"a.png": pngFile(t, picture(240, 180, 12))})
			start := time.Now()
			printed := d.runLate(t, "-max-duration", "3s")
			if took := time.Since(start); took > 8*time.Second {
				t.Errorf("the step took %v, want its time", took)
			}
			if !strings.Contains(printed, reason) || strings.Count(printed, "\n") > 5 {
				t.Errorf("the step printed %q, want a line or two with %q", printed, reason)
			}
			if got := d.written(t); len(got) != 2 {
				t.Errorf("forms kept = %q, want both", got)
			}
			d.assertNoPartial(t)
		})
	}
}

// A form that does not fit what is left of the byte budget is left out, and a
// smaller one after it is kept.
func TestImagesKeepToTheByteBudget(t *testing.T) {
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{
		"large.png": pngFile(t, picture(300, 300, 200)),
		"small.png": pngFile(t, picture(40, 40, 12)),
	})
	const budget = 8 << 10
	d.runLate(t, "-max-bytes", "8192")
	var total int64
	for _, size := range d.variantSizes(t, map[string]int64{}) {
		total += size
	}
	got := d.written(t)
	if total > budget || !slices.Contains(got, "webp/small.png") || slices.Contains(got, "webp/large.png") {
		t.Errorf("wrote %q, %d bytes, want the small image's forms within %d", got, total, budget)
	}
	d.assertNoPartial(t)
}

// The images that weigh the most come first, as the time may not reach all, and
// the GIFs last.
func TestTheLargestImagesComeFirst(t *testing.T) {
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{
		"a.png": make([]byte, 10), "b.jpg": make([]byte, 30), "c/d.png": make([]byte, 20),
		"e.gif": make([]byte, 40), "f.GIF": make([]byte, 50),
	})
	site, err := os.OpenRoot(d.site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = site.Close() }()
	files, _ := list(site, testPrefix)
	got := make([]string, len(files))
	for i, f := range inOrder(files) {
		got[i] = f.rel
	}
	if want := []string{"b.jpg", "c/d.png", "a.png", "f.GIF", "e.gif"}; !slices.Equal(got, want) {
		t.Errorf("images = %q, want %q", got, want)
	}
}

// An image waits until those in hand leave memory for it, and gives back what
// it took.
func TestAnImageWaitsForItsMemory(t *testing.T) {
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{"a.png": pngFile(t, picture(240, 180, 12))})
	site, err := os.OpenRoot(d.site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = site.Close() }()
	if err := os.MkdirAll(d.staging, 0o755); err != nil {
		t.Fatal(err)
	}
	memory := semaphore.NewWeighted(maxImageMemory)
	if !memory.TryAcquire(maxImageMemory) {
		t.Fatal("new memory is taken")
	}
	done := make(chan error)
	go func() {
		done <- writeForms(site, "a.png", testPrefix, d.out, d.staging, &budget{left: 1 << 30}, memory, false)
	}()
	select {
	case err := <-done:
		t.Fatalf("an image was encoded with no memory left (%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	memory.Release(maxImageMemory)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := d.written(t); len(got) != 2 {
		t.Errorf("wrote %q, want both forms", got)
	}
	if !memory.TryAcquire(maxImageMemory) {
		t.Error("the image kept the memory it took")
	}
}

// The pass outgrows its own limit before the container's, whose end would take
// every form made with it: what is left between them is the step's.
func TestTheImagePassFitsTheStepsContainer(t *testing.T) {
	job := publish.ImagesJob(publish.Options{AppID: "web", Revision: "rev-1", HelperImage: "bex",
		Store: publish.Store{Bucket: "b", Endpoint: "https://s3", Secret: "s"}}, 1, time.Now())
	for _, c := range job.Spec.Template.Spec.InitContainers {
		if !slices.Contains(c.Command, lateMode) {
			continue
		}
		if limit := c.Resources.Limits.Memory().Value(); limit < imageDataLimit+64<<20 {
			t.Errorf("the container has %d bytes, the image pass up to %d", limit, imageDataLimit)
		}
		return
	}
	t.Error("the Job has no step that encodes")
}

// A form whose own key the store cannot name is not written.
func TestAFormTheStoreCannotNameIsLeftOut(t *testing.T) {
	d := relativeDirs(t)
	// The file's key fits the store's 1,024 bytes and its forms' do not.
	dir := strings.Repeat(strings.Repeat("d", 200)+"/", 4)
	rel := dir + strings.Repeat("n", 1024-len(testPrefix)-len(dir)-len(".png")) + ".png"
	d.writeSite(t, map[string][]byte{rel: pngFile(t, picture(64, 64, 12))})
	d.runLate(t)
	if got := d.written(t); len(got) != 0 {
		t.Errorf("wrote %q", got)
	}
}

// The pass decodes a customer's files, so what it says of an image it was not
// given, or in a form it never uses, changes nothing, however much it says.
func TestOnlyReportsOfTheImagesGivenCount(t *testing.T) {
	p := newProgress([]siteFile{{rel: "a.png"}, {rel: "b.png"}, {rel: "c.png"}})
	flood := bytes.Repeat([]byte("x"), 1<<20)
	for _, said := range []string{
		"\x02a.p", "ng\x00\x01b.png\x00", // in two writes
		"\x02other.png\x00\x00", "\x09c.png\x00", string(flood), "\x00", "\x01a.png\x00",
	} {
		if n, err := p.Write([]byte(said)); n != len(said) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if want := map[string]stage{"a.png": stageDone, "b.png": stageBegun, "c.png": stageWaiting}; !maps.Equal(p.at, want) {
		t.Errorf("progress = %v, want %v", p.at, want)
	}
	if cap(p.part) > 8<<10 {
		t.Errorf("a report with no end holds %d bytes", cap(p.part))
	}
}
