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
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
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
	"github.com/bex-co/bex/lego/operator/internal/staticserver"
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

// A PNG and a JPEG get both forms, smaller than published and listed with
// their sizes. Every other file is left as it is, and so is an image that is
// corrupt, is something else, or claims more pixels than the pass decodes:
// the step stays green and silent.
func TestTheStepReencodesImages(t *testing.T) {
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
	listed := d.writeSite(t, files)
	delete(listed, ".git/objects/xx.png")
	if printed := d.runStep(t); printed != "" {
		t.Errorf("the step printed %q, want nothing", printed)
	}
	var want []string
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
	if got, want := d.manifest(t), d.variantSizes(t, listed); !maps.Equal(got, want) {
		t.Errorf("manifest = %v, want %v", got, want)
	}
	d.assertNoPartial(t)
}

// disk is an origin of what a publish of d stores.
type disk struct{ dirs }

func (d disk) Get(_ context.Context, key string) (staticserver.Object, error) {
	path := filepath.Join(d.site, strings.TrimPrefix(key, testPrefix))
	if rel, ok := strings.CutPrefix(key, identity.StaticVariantPrefix(testPrefix)); ok {
		path = filepath.Join(d.out, rel)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return staticserver.Object{}, staticserver.ErrNotFound
	}
	return staticserver.Object{Body: b}, nil
}

func (disk) Resolve(string) (staticserver.Site, bool) {
	return staticserver.Site{AppID: "web", Revision: "rev-1", Prefix: testPrefix}, true
}

// A GIF a publish has made forms of goes out as a WebP to a browser and as a
// smaller GIF to any other client, and one that got none, or only the GIF, as
// that. One too slow for a deploy to wait for goes out as published, is left
// to the pass after the deploy, and gets its forms there.
func TestAPublishedGIFGoesOutInItsForms(t *testing.T) {
	files := map[string][]byte{
		"clip.gif": gifFile(t, 6, 160, 120), "slow.gif": gifFile(t, 14, 320, 240),
		"photo.png": pngFile(t, picture(240, 180, 12)),
		"cut.gif":   gifFile(t, 6, 160, 120)[:3000], "text.gif": []byte("no image"), "dot.gif": gifFile(t, 1, 8, 8)[:820],
	}
	d := newDirs(t)
	d.writeSite(t, files)
	if printed := d.runStep(t); printed != "" {
		t.Errorf("the step printed %q", printed)
	}
	if left := d.imagesLeft(t); !slices.Equal(left, []string{"slow.gif"}) {
		t.Errorf("images left = %q, want the slow one", left)
	}
	form := func(d dirs, name, rel string) []byte {
		b, err := os.ReadFile(variantFile(d.out, name, rel))
		if err != nil || len(b) >= len(files[rel]) {
			t.Fatalf("the %s form of %s has %d bytes, the file %d (%v)", name, rel, len(b), len(files[rel]), err)
		}
		return b
	}
	server := staticserver.New(disk{d}, disk{d}, 1<<20).UseManifests()
	assertSent := func(rel, accept, wantType string, want []byte) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "http://web.example/"+rel, nil)
		r.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, r)
		gotType := rec.Header().Get("Content-Type")
		if rec.Code != http.StatusOK || gotType != wantType || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("%s for %q = %d, %d bytes of %s, want %d of %s",
				rel, accept, rec.Code, rec.Body.Len(), gotType, len(want), wantType)
		}
	}
	const browser = "image/avif,image/webp,*/*;q=0.8"
	assertSent("clip.gif", browser, "image/webp", form(d, staticmanifest.ImageWebP, "clip.gif"))
	assertSent("clip.gif", "*/*", "image/gif", form(d, staticmanifest.ImageSmaller, "clip.gif"))
	assertSent("photo.png", browser, "image/webp", form(d, staticmanifest.ImageWebP, "photo.png"))
	for _, rel := range []string{"slow.gif", "cut.gif", "text.gif", "dot.gif"} {
		assertSent(rel, browser, "image/gif", files[rel])
		assertSent(rel, "*/*", "image/gif", files[rel])
	}
	late := newDirs(t)
	late.writeSite(t, map[string][]byte{"slow.gif": files["slow.gif"]})
	late.runLate(t)
	form(late, staticmanifest.ImageWebP, "slow.gif")
	form(late, staticmanifest.ImageSmaller, "slow.gif")
}

// Nor does an image that may need all the memory hold up a deploy: it gets its
// forms after it. So does one that only the memory of an image taken alone is
// enough to decode, if it is an image.
func TestALargeImageIsLeftToThePassAfterTheDeploy(t *testing.T) {
	large := picture(4000, 3100, 1) // over 12.2 million pixels, with no grain
	files := map[string][]byte{"large.jpg": jpegFile(t, large), "small.jpg": jpegFile(t, picture(240, 180, 12)),
		"larger.png": claiming(pngFile(t, picture(240, 180, 12)), 9000, 9000)}
	d := newDirs(t)
	d.writeSite(t, files)
	d.runStep(t)
	if left := d.imagesLeft(t); !slices.Equal(left, []string{"large.jpg", "larger.png"}) {
		t.Errorf("images left = %q, want the large ones", left)
	}
	if got, want := d.written(t), []string{"smaller/small.jpg", "webp/small.jpg"}; !slices.Equal(got, want) {
		t.Errorf("forms = %q, want %q", got, want)
	}
	d = newDirs(t)
	d.writeSite(t, files)
	d.runLate(t)
	want := []string{"smaller/large.jpg", "smaller/small.jpg", "webp/large.jpg", "webp/small.jpg"}
	if got := d.written(t); !slices.Equal(got, want) {
		t.Errorf("forms after the deploy = %q, want %q", got, want)
	}
}

// A site with no image starts no process for one, so it publishes in the
// time it did, and one with an image does.
func TestASiteWithNoImageStartsNoImagePass(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv(passStarted, started)
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{"index.html": []byte("hi"), "a.webp": []byte("RIFF"), "a.gif.txt": []byte("GIF89a")})
	d.runStep(t)
	if _, err := os.Stat(started); err == nil {
		t.Error("the image pass started for a site with no image")
	}
	writeFile(t, d.site, "a.png", []byte("x"))
	d.runStep(t)
	if _, err := os.Stat(started); err != nil {
		t.Errorf("the image pass did not start for a site with a PNG: %v", err)
	}
}

// Whatever ends the image pass early, its time or its memory, the step ends
// then, exits 0, keeps and lists the forms in place, and says why.
func TestTheStepOutlivesItsImagePass(t *testing.T) {
	for ends, reason := range map[string]string{"stuck": "time budget for images", "outgrown": "image pass"} {
		t.Run(ends, func(t *testing.T) {
			if ends == "outgrown" && runtime.GOOS == "darwin" {
				t.Skip("macOS sets the pass no memory limit to outgrow")
			}
			t.Setenv(passEnds, ends)
			d := newDirs(t)
			listed := d.writeSite(t, map[string][]byte{"a.png": pngFile(t, picture(240, 180, 12)), "index.html": []byte("hi")})
			var stderr bytes.Buffer
			start := time.Now()
			code := variants([]string{"-site", d.site, "-out", d.out, "-staging", d.staging, "-prefix", testPrefix,
				"-max-image-duration", "3s"}, &stderr)
			if took := time.Since(start); code != 0 || took > 8*time.Second {
				t.Errorf("the step exited %d after %v, want 0 within its time", code, took)
			}
			if !strings.Contains(stderr.String(), reason) || strings.Count(stderr.String(), "\n") > 5 {
				t.Errorf("the step printed %q, want a line or two with %q", stderr.String(), reason)
			}
			if got := d.written(t); len(got) != 2 {
				t.Errorf("forms kept = %q, want both", got)
			}
			if got, want := d.manifest(t), d.variantSizes(t, listed); !maps.Equal(got, want) {
				t.Errorf("manifest = %v, want %v", got, want)
			}
			d.assertNoPartial(t)
		})
	}
}

// With no time left the images go out as published, and nothing half-written
// stays behind.
func TestTheStepSkipsImagesPastItsTime(t *testing.T) {
	d := newDirs(t)
	listed := d.writeSite(t, map[string][]byte{"a.png": pngFile(t, picture(900, 900, 40))})
	printed := d.runStep(t, "-max-image-duration", "30ms")
	if got := d.written(t); len(got) != 0 || !strings.Contains(printed, "time budget for images") {
		t.Errorf("wrote %q and printed %q, want nothing written and the time named", got, printed)
	}
	listed["/left/a.png"] = listed["a.png"]
	if got := d.manifest(t); !maps.Equal(got, listed) {
		t.Errorf("manifest = %v, want %v", got, listed)
	}
	d.assertNoPartial(t)
}

// Images share what the large files left of the byte budget: a form that does
// not fit is left out, and a smaller one after it is kept.
func TestImagesKeepToTheByteBudget(t *testing.T) {
	d := newDirs(t)
	d.writeSite(t, map[string][]byte{
		"large.png": pngFile(t, picture(300, 300, 200)),
		"small.png": pngFile(t, picture(40, 40, 12)),
	})
	const budget = 8 << 10
	d.runStep(t, "-max-bytes", "8192")
	var total int64
	for _, size := range d.variantSizes(t, map[string]int64{}) {
		total += size
	}
	if left := d.imagesLeft(t); !slices.Equal(left, []string{"large.png"}) {
		t.Errorf("images left = %q, want the one the budget kept from its forms", left)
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
		done <- writeForms(site, "a.png", testPrefix, d.out, d.staging, &budget{left: 1 << 30}, memory, false, false)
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

// The pass outgrows its own limit before the container's, whose end would be
// the publish's: what is left between them is the step's.
func TestTheImagePassFitsTheStepsContainer(t *testing.T) {
	job := publish.PublishJob(publish.Options{
		Image: "site", PublishPath: "dist", AppID: "web", Revision: "rev-1", HelperImage: "bex",
		Store: publish.Store{Bucket: "b", Endpoint: "https://s3", Secret: "s"},
	})
	for _, c := range job.Spec.Template.Spec.Containers {
		if c.Name != "variants" {
			continue
		}
		if limit := c.Resources.Limits.Memory().Value(); limit < imageDataLimit+64<<20 {
			t.Errorf("the container has %d bytes, the image pass up to %d", limit, imageDataLimit)
		}
		return
	}
	t.Error("the publish Job has no variants step")
}

// A form whose own key the store cannot name is not written.
func TestAFormTheStoreCannotNameIsLeftOut(t *testing.T) {
	d := relativeDirs(t)
	// The file's key fits the store's 1,024 bytes and its forms' do not.
	dir := strings.Repeat(strings.Repeat("d", 200)+"/", 4)
	rel := dir + strings.Repeat("n", 1024-len(testPrefix)-len(dir)-len(".png")) + ".png"
	d.writeSite(t, map[string][]byte{rel: pngFile(t, picture(64, 64, 12))})
	d.runStep(t)
	if got := d.written(t); len(got) != 0 {
		t.Errorf("wrote %q", got)
	}
}

// imagesLeft is every image the step's manifest lists as left.
func (d dirs) imagesLeft(t *testing.T) []string {
	t.Helper()
	gz, err := os.ReadFile(filepath.Join(d.out, identity.StaticManifestName))
	if err != nil {
		t.Fatal(err)
	}
	m, err := staticmanifest.Parse(gz, staticmanifest.MaxBytes, func(int64) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for rel, size := range m.ImagesLeft() {
		if published, ok := m.Size(rel); !ok || published != size {
			t.Errorf("%s is left at %d bytes, published at %d", rel, size, published)
		}
		left = append(left, rel)
	}
	return left
}

// A pass the step ends for its time, or that dies, leaves exactly the images
// it was not done with: those it had in hand and those after them. The step
// tells the operator how many, and an image that gets no form is not one.
func TestTheManifestListsTheImagesAPassLeft(t *testing.T) {
	files := map[string][]byte{"index.html": []byte("hi"), "broken.png": bytes.Repeat([]byte("no image"), 1<<17)}
	for i, name := range []string{"1.png", "2.png", "3.png", "4.png", "5.png"} {
		files[name] = pngFile(t, picture(200-10*i, 180, 12))
	}
	files["6.gif"] = gifFile(t, 6, 160, 120)
	for name, env := range map[string]map[string]string{
		"its time": {passHolds: "2.png,4.png"},
		"a crash":  {passHolds: "2.png,4.png", passKilled: "2"},
		"a GIF":    {passHolds: "6.gif"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			d := newDirs(t)
			d.writeSite(t, files)
			report := filepath.Join(t.TempDir(), "termination-log")
			d.runStep(t, "-max-image-duration", "3s", "-termination-log", report)
			left := []string{"2.png", "4.png", "5.png", "6.gif"}
			forms := []string{"smaller/1.png", "smaller/3.png", "webp/1.png", "webp/3.png"}
			if name == "a GIF" { // it comes last, so every other is done
				left = left[3:]
				forms = []string{"smaller/1.png", "smaller/2.png", "smaller/3.png", "smaller/4.png", "smaller/5.png",
					"webp/1.png", "webp/2.png", "webp/3.png", "webp/4.png", "webp/5.png"}
			}
			if got := d.imagesLeft(t); !slices.Equal(got, left) {
				t.Errorf("images left = %q, want %q", got, left)
			}
			if got := d.written(t); !slices.Equal(got, forms) {
				t.Errorf("forms = %q, want %q", got, forms)
			}
			if b, _ := os.ReadFile(report); identity.ParseImagesLeftReport(string(b)) != len(left) {
				t.Errorf("reported %q, want %d images left", b, len(left))
			}
		})
	}
	t.Run("nothing", func(t *testing.T) {
		d := newDirs(t)
		d.writeSite(t, files)
		report := filepath.Join(t.TempDir(), "termination-log")
		d.runStep(t, "-termination-log", report)
		if got := d.imagesLeft(t); len(got) != 0 {
			t.Errorf("images left = %q, want none", got)
		}
		if _, err := os.Stat(report); err == nil {
			t.Error("a run with no image left reported some")
		}
	})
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
