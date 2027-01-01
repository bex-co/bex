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

package staticimage

import (
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	vpxwebp "github.com/gen2brain/vpx/webp"
)

func gifOf(t testing.TB, g *gif.GIF) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// frames is a GIF of n frames on a w by h canvas that show for 40 ms each, in
// colors, without end. paint draws frame i, whose pixels are transparent until
// then where the first color is.
func frames(n, w, h int, colors color.Palette, paint func(i int, m *image.Paletted)) *gif.GIF {
	g := &gif.GIF{Config: image.Config{Width: w, Height: h, ColorModel: colors}}
	for i := range n {
		m := image.NewPaletted(image.Rect(0, 0, w, h), colors)
		paint(i, m)
		g.Image, g.Delay, g.Disposal = append(g.Image, m), append(g.Delay, 4), append(g.Disposal, gif.DisposalNone)
	}
	return g
}

// disposed is g with every frame undone in that way.
func disposed(g *gif.GIF, how byte) *gif.GIF {
	for i := range g.Disposal {
		g.Disposal[i] = how
	}
	return g
}

var someColors = color.Palette{color.NRGBA{}, color.NRGBA{250, 200, 40, 255}, color.NRGBA{30, 30, 40, 255}, color.NRGBA{40, 90, 220, 255}, color.NRGBA{245, 245, 250, 255}}

func fill(m *image.Paletted, r image.Rectangle, v uint8) {
	r = r.Intersect(m.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			m.SetColorIndex(x, y, v)
		}
	}
}

// disc is a sticker: a speckled disc with an eye that moves right, on nothing.
func disc(i int, m *image.Paletted) {
	size := m.Rect.Size()
	for y := range size.Y {
		for x := range size.X {
			if dx, dy := 2*x-size.X, 2*y-size.Y; dx*dx+dy*dy < size.Y*size.Y {
				m.SetColorIndex(x, y, 1)
				if (x*x*7+y*y*3+x*y)%23 < 5 {
					m.SetColorIndex(x, y, 4)
				}
			}
		}
	}
	fill(m, image.Rect(40+3*i, 29, 50+3*i, 40), 2)
}

// clip is grain over colors that change slowly, each frame in a palette of its
// own.
func clip(n, w, h int) *gif.GIF {
	noise := rand.New(rand.NewPCG(9, 10))
	g := &gif.GIF{Config: image.Config{Width: w, Height: h}}
	for i := range n {
		colors := make(color.Palette, 256)
		for v := range colors {
			colors[v] = color.NRGBA{uint8(v), uint8(v * 3 / 4), uint8(255 - v/2 - i), 255}
		}
		m := image.NewPaletted(image.Rect(0, 0, w, h), colors)
		for p := range m.Pix {
			m.Pix[p] = uint8(20 + (p%w+p/w)*180/(w+h) + 2*i + noise.IntN(16))
		}
		g.Image, g.Delay = append(g.Image, m), append(g.Delay, 4)
	}
	return g
}

// gifs is one of each kind of GIF.
func gifs() map[string]*gif.GIF {
	recording := frames(12, 90, 60, someColors, func(i int, m *image.Paletted) {
		fill(m, m.Rect, 4)
		for line := range 5 {
			for c := range 12 {
				fill(m, image.Rect(5+7*c, 5+11*line, 5+7*c+2+(c*line)%4, 5+11*line+6), 2)
			}
		}
		fill(m, image.Rect(7*i, 27, 7*i+3, 38), 3)
	})
	once := frames(4, 120, 90, someColors, disc)
	once.LoopCount = -1
	thrice := frames(4, 120, 90, someColors, disc)
	thrice.LoopCount = 2
	delays := frames(9, 120, 90, someColors, disc)
	copy(delays.Delay, []int{0, 1, 2, 3, 0, 0, 65535, 700, 1})
	// Frames that change nothing: joined with the one before where a browser
	// shows neither for longer than it says.
	idle := frames(12, 120, 90, someColors, func(i int, m *image.Paletted) { disc(i/4*2, m) })
	copy(idle.Delay, []int{5, 5, 1, 1, 7, 65535, 7, 0})
	// Small frames over a background, each undone in its own way, and one that
	// uncovers what a cleared one left.
	mixed := frames(1, 120, 90, someColors, disc)
	for i, how := range []byte{gif.DisposalPrevious, gif.DisposalBackground, 0, gif.DisposalPrevious, gif.DisposalPrevious, gif.DisposalNone, gif.DisposalBackground, gif.DisposalNone} {
		m := image.NewPaletted(image.Rect(5+4*i, 3+2*i, 85+4*i, 70+2*i), someColors)
		fill(m, m.Rect, uint8(1+i%2))
		for y := range 20 {
			fill(m, image.Rect(0, 3*y+i%3, 120, 3*y+1+i%2), 3)
		}
		fill(m, m.Rect.Inset(25), 0) // see-through
		mixed.Image, mixed.Delay, mixed.Disposal = append(mixed.Image, m), append(mixed.Delay, 6), append(mixed.Disposal, how)
	}
	// 200 colors in each frame, others in each: no table has them all.
	colorful := frames(3, 40, 40, nil, func(int, *image.Paletted) {})
	for i, m := range colorful.Image {
		m.Palette = color.Palette{color.NRGBA{}}
		for v := range 200 {
			m.Palette = append(m.Palette, color.NRGBA{uint8(v), uint8(80 * i), uint8(255 - v), 255})
		}
		for p := range m.Pix {
			if p%40 > 4*i {
				m.Pix[p] = uint8(1 + (p*7+i)%200)
			}
		}
	}
	return map[string]*gif.GIF{
		"a clip":              clip(4, 64, 48),
		"a recording":         recording,
		"a sticker":           disposed(frames(6, 120, 90, someColors, disc), gif.DisposalBackground),
		"a sticker, restored": disposed(frames(6, 120, 90, someColors, disc), gif.DisposalPrevious),
		"played once":         once,
		"played three times":  thrice,
		"uneven delays":       delays,
		"idle":                idle,
		"mixed disposals":     mixed,
		"many colors":         colorful,
		"a still":             frames(1, 120, 90, someColors, disc),
		"a still photo":       clip(1, 64, 48),
	}
}

// moment is a picture an animation shows until some time, in milliseconds.
type moment struct {
	until int
	shown *image.NRGBA
}

// shownFor is how long a browser shows a frame that says ms.
func shownFor(ms int) int {
	if ms <= 10 {
		return 100
	}
	return ms
}

// played is what a browser shows of a GIF and how often, 0 for without end, by
// Go's decoder and this reading of its disposals alone.
func played(t testing.TB, file []byte) (moments []moment, plays int) {
	t.Helper()
	g, err := gif.DecodeAll(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	screen, now := image.NewNRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height)), 0
	for i, m := range g.Image {
		before := nrgba(screen)
		draw.Draw(screen, m.Rect, m, m.Rect.Min, draw.Over)
		now += shownFor(10 * g.Delay[i])
		moments = append(moments, moment{now, nrgba(screen)})
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(screen, m.Rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious, 4:
			screen = before
		}
	}
	switch g.LoopCount {
	case -1:
		return moments, 1
	case 0:
		return moments, 0
	}
	return moments, g.LoopCount + 1
}

// playedWebP is the same of a WebP, by a decoder this package does not use.
func playedWebP(t testing.TB, file []byte) (moments []moment, plays int) {
	t.Helper()
	w, err := vpxwebp.DecodeAll(bytes.NewReader(file), vpxwebp.Options{ToRGBA: true})
	if err != nil {
		t.Fatalf("the WebP cannot be read: %v", err)
	}
	now := 0
	for i, m := range w.Image {
		delay := 0
		if i < len(w.Delay) {
			delay = w.Delay[i]
		}
		now += shownFor(delay)
		moments = append(moments, moment{now, nrgba(m)})
	}
	return moments, w.LoopCount
}

// assertShows checks that both forms of a GIF show the pictures it does, for as
// long and as often: its own to the pixel.
func assertShows(t testing.TB, file []byte, f Forms) {
	t.Helper()
	want, plays := played(t, file)
	check := func(form string, got []moment, gotPlays int, same func(want, got *image.NRGBA) error) {
		t.Helper()
		if len(want) > 1 && (gotPlays != plays || got[len(got)-1].until != want[len(want)-1].until) {
			t.Errorf("the %s plays %d ms %d times, the GIF %d ms %d times", form, got[len(got)-1].until, gotPlays, want[len(want)-1].until, plays)
		}
		for i, w := range want {
			for len(got) > 1 && got[0].until < w.until {
				got = got[1:]
			}
			if err := same(w.shown, got[0].shown); err != nil {
				t.Errorf("the %s shows another picture up to %d ms, frame %d: %v", form, w.until, i, err)
				return
			}
		}
	}
	if f.Own != nil {
		got, gotPlays := played(t, f.Own)
		check("GIF", got, gotPlays, func(want, got *image.NRGBA) error {
			if !bytes.Equal(want.Pix, got.Pix) {
				return errors.New("other pixels")
			}
			return nil
		})
	}
	if f.WebP != nil {
		got, gotPlays := playedWebP(t, f.WebP)
		check("WebP", got, gotPlays, func(want, got *image.NRGBA) error {
			return alike(want.Rect.Size(), onCanvas(want).sample, onCanvas(got).sample)
		})
	}
}

// whateverTheSize is both forms of a GIF, also one that is no smaller.
func whateverTheSize(t testing.TB, file []byte) Forms {
	t.Helper()
	m, err := open(file)
	if err != nil {
		t.Fatal(err)
	}
	a := m.animation
	own, webp := &gifWriter{limit: room}, &animatedWebP{limit: room, spare: room}
	if err := a.cuts(m.src, false, own.frame); err != nil {
		t.Fatal(err)
	}
	if err := a.cuts(m.src, true, webp.frame); err != nil {
		t.Fatal(err)
	}
	return Forms{Own: own.file(a.size, a.plays), WebP: webp.file(a.size, a.plays)}
}

// Whatever the kind of GIF, both forms show the same pictures for as long and
// as often, and none is kept that is as large as what it stands in for.
func TestAGIFsFormsShowItsFrames(t *testing.T) {
	// Go's encoder leaves nothing to save in a photo and in frames already
	// cut, and a few flat shapes take less in a GIF than in a WebP.
	noGIF, noWebP := []string{"a clip", "a still photo", "mixed disposals"}, []string{"a recording", "a sticker", "a sticker, restored", "uneven delays"}
	for name, g := range gifs() {
		t.Run(name, func(t *testing.T) {
			file := gifOf(t, g)
			assertShows(t, file, whateverTheSize(t, file))
			f := forms(t, file)
			assertShows(t, file, f)
			t.Logf("%d bytes: a GIF of %d, a WebP of %d", len(file), len(f.Own), len(f.WebP))
			if (f.Own == nil) != slices.Contains(noGIF, name) || (f.WebP == nil) != slices.Contains(noWebP, name) ||
				len(f.Own) >= len(file) || len(f.WebP) >= len(file) || f.Own != nil && len(f.WebP) >= len(f.Own) {
				t.Errorf("%d bytes got a GIF of %d and a WebP of %d", len(file), len(f.Own), len(f.WebP))
			}
			if f.WebP != nil && bytes.Contains(f.WebP[:48], []byte(webpAnimation)) != (len(g.Image) > 1) {
				t.Errorf("a GIF of %d frames got a WebP that begins %q", len(g.Image), f.WebP[:48])
			}
		})
	}
}

// control is the block ahead of a frame, for a GIF put together by hand.
func control(disposal byte, transparent int) string {
	return string(appendControl(nil, 0, undo(disposal), transparent))
}

// frameOf is a frame of pixels at r, in the canvas's colors.
func frameOf(r image.Rectangle, interlaced bool, pixels string) string {
	b := []byte{gifFrameStart}
	for _, v := range []int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()} {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	flags := byte(0)
	if interlaced {
		flags = 0x40
	}
	var codes gifCodes
	px := make([]gifPixel, len(pixels))
	for i, v := range pixels {
		px[i] = gifPixel{color: int16(v - '0'), skip: none}
	}
	return string(codes.append(append(b, flags, 2), px, 2))
}

// onScreen is a GIF of parts on a w by h canvas in black, red, green and blue,
// in that order of its colors.
func onScreen(w, h int, parts ...string) []byte {
	b := binary.LittleEndian.AppendUint16([]byte(gifStart), uint16(w))
	b = binary.LittleEndian.AppendUint16(b, uint16(h))
	b = append(b, gifHasTable|1, 0, 0, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255)
	return append(append(b, strings.Join(parts, "")...), gifEnd)
}

func app(name, data string) string {
	return "\x21\xff\x0b" + name + string(rune(len(data))) + data + "\x00"
}

// A GIF is read as browsers draw it, whatever another encoder has written:
// expected is each frame's pixels by color, a dot for one that does not show.
func TestAGIFIsReadAsABrowserDrawsIt(t *testing.T) {
	all := image.Rect(0, 0, 2, 2)
	column := image.Rect(0, 0, 1, 9)
	older := onScreen(2, 2, frameOf(all, false, "0123"))
	copy(older, gifOlderStart)
	for name, tc := range map[string]struct {
		file   []byte
		frames []string
		plays  int
	}{
		"a canvas partly drawn":        {onScreen(2, 2, frameOf(image.Rect(1, 0, 2, 2), false, "12")), []string{".1.2"}, 1},
		"an older one":                 {older, []string{"0123"}, 1},
		"an interlaced one":            {onScreen(1, 9, frameOf(column, true, "012301230")), []string{"013223001"}, 1},
		"drawn over":                   {onScreen(2, 2, frameOf(all, false, "0000"), control(0, 3), frameOf(all, false, "1332")), []string{"0000", "1002"}, 1},
		"cleared to nothing":           {onScreen(2, 2, frameOf(all, false, "0000"), control(2, -1), frameOf(image.Rect(0, 0, 2, 1), false, "11"), frameOf(image.Rect(0, 0, 1, 1), false, "2")), []string{"0000", "1100", "2.00"}, 1},
		"restored":                     {onScreen(2, 2, frameOf(all, false, "0123"), control(3, -1), frameOf(all, false, "1111"), frameOf(image.Rect(0, 0, 1, 1), false, "3")), []string{"0123", "1111", "3123"}, 1},
		"restored by its other name":   {onScreen(2, 2, frameOf(all, false, "0123"), control(4, -1), frameOf(all, false, "1111"), frameOf(image.Rect(0, 0, 1, 1), false, "3")), []string{"0123", "1111", "3123"}, 1},
		"restored to nothing":          {onScreen(2, 2, control(3, -1), frameOf(all, false, "1111"), frameOf(image.Rect(0, 0, 1, 1), false, "3")), []string{"1111", "3..."}, 1},
		"a transparent color, one off": {onScreen(2, 2, control(1, 9), frameOf(all, false, "0123")), []string{"0123"}, 1},
		"its control once":             {onScreen(2, 2, control(1, 0), frameOf(all, false, "0123"), frameOf(all, false, "0123")), []string{".123", "0123"}, 1},
		"without end":                  {onScreen(2, 2, app("NETSCAPE2.0", "\x01\x00\x00"), frameOf(all, false, "0123")), []string{"0123"}, 0},
		"five times more":              {onScreen(2, 2, app("ANIMEXTS1.0", "\x01\x05\x00"), "\x21\xfe\x02hi\x00", frameOf(all, false, "0123"), app("XMP DataXMP", "\x01\x07\x00")), []string{"0123"}, 6},
	} {
		t.Run(name, func(t *testing.T) {
			a, err := readGIF(bytes.NewReader(tc.file), int64(len(tc.file)))
			if err != nil {
				t.Fatal(err)
			}
			if a.plays != tc.plays || len(a.frames) != len(tc.frames) {
				t.Errorf("%d frames %d times, want %d and %d", len(a.frames), a.plays, len(tc.frames), tc.plays)
			}
			p := a.play(bytes.NewReader(tc.file))
			for i, want := range tc.frames {
				if _, err := p.next(); err != nil {
					t.Fatal(err)
				}
				got := ""
				for _, v := range p.shown.pix {
					got += map[uint32]string{0: ".", 0xff000000: "0", 0xffff0000: "1", 0xff00ff00: "2", 0xff0000ff: "3"}[v]
				}
				if got != want {
					t.Errorf("frame %d shows %s, want %s", i, got, want)
				}
			}
			assertShows(t, tc.file, whateverTheSize(t, tc.file))
		})
	}
}

// What a GIF says of itself decides whether it is taken, before any of its
// pixels is decoded: here they are no codes at all.
func TestAGIFPastABoundIsLeftAsPublished(t *testing.T) {
	const noCodes = "\x02\x00"
	frame := func(x, y, w, h int) string {
		b := []byte{gifFrameStart}
		for _, v := range []int{x, y, w, h} {
			b = binary.LittleEndian.AppendUint16(b, uint16(v))
		}
		return string(append(b, 0)) + noCodes
	}
	one := frame(0, 0, 1, 1)
	bare := func(file []byte) []byte { // with no color table
		return slices.Concat(file[:10], []byte{0, 0, 0}, file[25:])
	}
	type kind struct {
		file []byte
		ok   bool
	}
	for name, tc := range map[string]kind{
		"5,000 frames":                      {onScreen(9, 9, strings.Repeat(one, 5000)), true},
		"5,001 frames":                      {onScreen(9, 9, strings.Repeat(one, 5001)), false},
		"as many pixels as fit":             {onScreen(2048, 1024, strings.Repeat(frame(0, 0, 2048, 1024), 125)), true},
		"one frame more":                    {onScreen(2048, 1024, strings.Repeat(frame(0, 0, 2048, 1024), 126)), false},
		"one pixel, 512 times on 2 million": {onScreen(2048, 1024, strings.Repeat(one, 512)), true},
		"one pixel, 513 times on 2 million": {onScreen(2048, 1024, strings.Repeat(one, 513)), false},
		"one pixel on 18 million":           {onScreen(4096, 4500, one), true},
		"one pixel on 20 million":           {onScreen(4096, 4900, one), false},
		"one pixel on 268 million":          {onScreen(16383, 16383, one), false},
		"a side no WebP has":                {onScreen(16384, 1, one), false},
		"no canvas":                         {onScreen(0, 9, one), false},
		"up to the corner":                  {onScreen(9, 9, frame(8, 8, 1, 1)), true},
		"past the right":                    {onScreen(9, 9, frame(8, 8, 2, 1)), false},
		"past the bottom":                   {onScreen(9, 9, frame(8, 8, 1, 2)), false},
		"an empty frame":                    {onScreen(9, 9, frame(0, 0, 0, 5)), false},
		"no frame":                          {onScreen(9, 9), false},
		"no colors":                         {bare(onScreen(9, 9, one)), false},
		"no end":                            {onScreen(9, 9, one)[:25+len(one)], false},
		"cut in a frame":                    {onScreen(9, 9, one)[:24+len(one)], false},
		"cut in a rectangle":                {onScreen(9, 9, one)[:30], false},
		"cut in its colors":                 {onScreen(9, 9, one)[:20], false},
		"a block nobody knows":              {onScreen(9, 9, one, "\x00"), false},
		"a disposal nobody knows":           {onScreen(9, 9, control(5, -1), one), false},
		"a control of another length":       {onScreen(9, 9, "\x21\xf9\x05\x00\x00\x00\x00\x00", one), false},
		"a control with more to it":         {onScreen(9, 9, "\x21\xf9\x04\x00\x00\x00\x00\x01", one), false},
	} {
		m, err := open(tc.file)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v, want it taken: %t", name, err, tc.ok)
		}
		if err == nil {
			if f, err := m.Encode(false); err == nil || f.Own != nil || f.WebP != nil {
				t.Errorf("%s: pixels that are none got forms", name)
			}
		}
	}
	// Up to a million pixels in all frames are quick enough for a deploy.
	for n, slow := range map[int]bool{16: false, 17: true} {
		if m, err := open(onScreen(256, 256, strings.Repeat(one, n))); err != nil || m.Slow() != slow {
			t.Errorf("%d frames on 256 x 256 pixels are slow: %t (%v), want %t", n, !slow, err, slow)
		}
	}
	// What needs more memory than is there is refused, or gets the GIF alone.
	photo := gifOf(t, clip(2, 400, 300))
	need := (&animation{size: image.Pt(400, 300)}).canvases() + 2*int64(len(photo))
	if _, err := Open(bytes.NewReader(photo), int64(len(photo)), need-1, room); !errors.Is(err, errAsPublished) {
		t.Errorf("a GIF was opened with less memory than its canvases take (%v)", err)
	}
	for _, tc := range []struct {
		spare int64
		webp  bool
	}{{400*300*opaqueBytes - 1, false}, {400 * 300 * opaqueBytes, true}} {
		m, err := Open(bytes.NewReader(photo), int64(len(photo)), need+tc.spare, room)
		if err != nil {
			t.Fatal(err)
		}
		if f, err := m.Encode(false); err != nil || (f.WebP != nil) != tc.webp {
			t.Errorf("with %d bytes for a frame: a WebP of %d bytes (%v)", tc.spare, len(f.WebP), err)
		}
	}
}

// A form that does not show the published frames is an error, whatever is
// wrong with it.
func TestAWrongAnimationIsNotKept(t *testing.T) {
	file := gifOf(t, gifs()["a sticker"])
	m, err := open(file)
	if err != nil {
		t.Fatal(err)
	}
	good := whateverTheSize(t, file)
	if err := errors.Join(m.showsGIF(good.Own), m.showsWebP(good.WebP)); err != nil {
		t.Fatal(err)
	}
	of := func(g *gif.GIF) Forms { return whateverTheSize(t, gifOf(t, g)) }
	other := func(change func(*gif.GIF)) Forms {
		g := gifs()["a sticker"]
		change(g)
		return of(g)
	}
	patched := func(file []byte, at int, v byte) []byte {
		b := bytes.Clone(file)
		b[at] ^= v
		return b
	}
	firstFrame := bytes.Index(good.WebP, []byte(webpFrame)) + 8
	for name, f := range map[string]Forms{
		"a frame less": other(func(g *gif.GIF) { g.Image, g.Delay, g.Disposal = g.Image[:5], g.Delay[:5], g.Disposal[:5] }),
		"a frame more": other(func(g *gif.GIF) {
			g.Image, g.Delay, g.Disposal = append(g.Image, g.Image[0]), append(g.Delay, 4), append(g.Disposal, 1)
		}),
		"a frame shorter":      other(func(g *gif.GIF) { g.Delay[2]-- }),
		"a frame longer":       other(func(g *gif.GIF) { g.Delay[2]++ }),
		"played once":          other(func(g *gif.GIF) { g.LoopCount = -1 }),
		"two frames swapped":   other(func(g *gif.GIF) { g.Image[1], g.Image[4] = g.Image[4], g.Image[1] }),
		"another color":        other(func(g *gif.GIF) { fill(g.Image[3], image.Rect(60, 60, 76, 76), 3) }),
		"a hole":               other(func(g *gif.GIF) { fill(g.Image[3], image.Rect(60, 60, 64, 64), 0) }),
		"a wider canvas":       other(func(g *gif.GIF) { g.Config.Width++ }),
		"cut short":            {Own: good.Own[:len(good.Own)-9], WebP: good.WebP[:len(good.WebP)-9]},
		"nothing":              {},
		"a still":              forms(t, gifOf(t, gifs()["a still"])),
		"a frame moved":        {WebP: patched(good.WebP, firstFrame, 1)},
		"a frame out of place": {WebP: patched(good.WebP, firstFrame+1, 1)},
		"a frame cleared":      {WebP: patched(good.WebP, firstFrame+15, 1)},
		"no animation":         {WebP: patched(good.WebP, 20, hasAnimation)},
		"other chunks":         {WebP: patched(good.WebP, 30, 1)},
	} {
		if err := m.showsGIF(f.Own); err == nil {
			t.Errorf("a GIF passed: %s", name)
		}
		if err := m.showsWebP(f.WebP); err == nil {
			t.Errorf("a WebP passed: %s", name)
		}
	}
	defer func(encode func(io.Writer, image.Image, ...vpxwebp.EncodeOptions) error) { encodeWebP = encode }(encodeWebP)
	encodeWebP = func(w io.Writer, m image.Image, o ...vpxwebp.EncodeOptions) error {
		return vpxwebp.Encode(w, image.NewGray(m.Bounds()), o...) // all black
	}
	for _, kind := range []string{"idle", "a still photo"} {
		if m, err = open(gifOf(t, gifs()[kind])); err != nil {
			t.Fatal(err)
		}
		if f, err := m.Encode(false); err == nil || f.WebP != nil || f.Own != nil {
			t.Errorf("%s got forms of %d and %d bytes with a black WebP (%v)", kind, len(f.WebP), len(f.Own), err)
		}
	}
}

// Frames of one picture are one for as long, but where a browser would show the
// two for longer than the one, or a GIF cannot say how long.
func TestFramesOfOnePictureAreOne(t *testing.T) {
	still := func(delays ...int) *gif.GIF {
		g := frames(len(delays)+1, 120, 90, someColors, func(i int, m *image.Paletted) { disc(i/len(delays), m) })
		copy(g.Delay, delays)
		return g
	}
	for _, tc := range []struct{ delays, want []int }{
		{[]int{5, 6, 7}, []int{18, 4}},
		{[]int{2, 2}, []int{4, 4}},
		{[]int{1, 5, 5}, []int{1, 10, 4}},
		{[]int{5, 1, 5, 0, 0}, []int{5, 1, 5, 0, 0, 4}},
		{[]int{65000, 535, 2}, []int{65535, 2, 4}},
	} {
		f := whateverTheSize(t, gifOf(t, still(tc.delays...)))
		g, err := gif.DecodeAll(bytes.NewReader(f.Own))
		if err != nil {
			t.Fatal(err)
		}
		w, err := vpxwebp.DecodeAll(bytes.NewReader(f.WebP))
		if err != nil {
			t.Fatal(err)
		}
		for i := range w.Delay {
			w.Delay[i] /= 10
		}
		if !slices.Equal(g.Delay, tc.want) || !slices.Equal(w.Delay, tc.want) {
			t.Errorf("delays %v became %v in the GIF and %v in the WebP, want %v", tc.delays, g.Delay, w.Delay, tc.want)
		}
	}
}

// A frame is stored as no more than what changes, and its pixels as they take
// the least room: a drawing with its very colors, a photo not.
func TestAFrameIsCutToWhatChanges(t *testing.T) {
	file := gifOf(t, gifs()["a recording"])
	f := whateverTheSize(t, file)
	g, err := gif.DecodeAll(bytes.NewReader(f.Own))
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range g.Image[1:] {
		if want := image.Rect(7*i, 27, 7*i+10, 38); m.Rect != want {
			t.Errorf("frame %d of the GIF is %v, want %v", i+1, m.Rect, want)
		}
	}
	want, _ := played(t, file)
	got, _ := playedWebP(t, f.WebP)
	for i := range want {
		if !bytes.Equal(want[i].shown.Pix, got[i].shown.Pix) {
			t.Errorf("frame %d of a drawing has other colors in the WebP", i)
		}
	}
	if photo := whateverTheSize(t, gifOf(t, clip(4, 64, 48))); bytes.Count(photo.WebP, []byte(webpLossy)) != 4 {
		t.Error("the frames of a photo are lossless")
	}
}

// anyGIF is a GIF of up to a dozen frames, each anywhere, of flat shapes or of
// grain, in colors of its own or the canvas's, and undone in any way.
func anyGIF(seed uint64) *gif.GIF {
	r := rand.New(rand.NewPCG(seed, 11))
	size := image.Pt(1+r.IntN(70), 1+r.IntN(50))
	colors := func() color.Palette {
		p := make(color.Palette, 2+r.IntN([]int{3, 29, 254}[r.IntN(3)]))
		for i := range p {
			p[i] = color.NRGBA{uint8(r.IntN(256)), uint8(r.IntN(8) * 32), uint8(r.IntN(3) * 100), 255}
		}
		if r.IntN(3) != 0 {
			p[0] = color.NRGBA{}
		}
		return p
	}
	shared := colors()
	g := &gif.GIF{Config: image.Config{Width: size.X, Height: size.Y, ColorModel: shared}, LoopCount: []int{-1, 0, 1, 7, 65534}[r.IntN(5)]}
	for range 1 + r.IntN(12) {
		corner := image.Pt(r.IntN(size.X), r.IntN(size.Y))
		rect := image.Rectangle{Min: corner, Max: corner.Add(image.Pt(1+r.IntN(size.X-corner.X), 1+r.IntN(size.Y-corner.Y)))}
		if r.IntN(3) == 0 {
			rect = image.Rectangle{Max: size}
		}
		m := image.NewPaletted(rect, shared)
		if r.IntN(3) == 0 {
			m.Palette = colors()
		}
		if r.IntN(3) == 0 {
			for i := range m.Pix {
				m.Pix[i] = uint8(r.IntN(len(m.Palette)))
			}
		}
		for range r.IntN(4) {
			at := image.Pt(r.IntN(size.X), r.IntN(size.Y))
			fill(m, image.Rectangle{Min: at, Max: at.Add(image.Pt(r.IntN(30), r.IntN(30)))}, uint8(r.IntN(len(m.Palette))))
		}
		g.Image = append(g.Image, m)
		g.Disposal = append(g.Disposal, byte(r.IntN(5)))
		g.Delay = append(g.Delay, []int{0, 1, 2, 3, 10, 65534, 65535}[r.IntN(7)])
	}
	for i, how := range g.Disposal {
		// Go's encoder may leave it out, and its decoder then has the frame
		// take the last one's, as no browser does.
		g.Disposal[i] = max(how, 1)
	}
	return g
}

// Whatever a GIF draws, both forms show it.
func FuzzAnimation(f *testing.F) {
	for seed := range uint64(200) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, seed uint64) {
		file := gifOf(t, anyGIF(seed))
		assertShows(t, file, whateverTheSize(t, file))
		kept := forms(t, file)
		assertShows(t, file, kept)
		if len(kept.Own) >= len(file) || len(kept.WebP) >= len(file) {
			t.Errorf("forms of %d and %d bytes for a file of %d", len(kept.WebP), len(kept.Own), len(file))
		}
	})
}

// Once 4,096 codes are taken, a frame goes on with them for as long as they
// fit, and begins anew where another picture starts.
func TestTheCodesBeginAnewWhereTheyFitWorse(t *testing.T) {
	const n = 200000
	size := func(pixels []gifPixel) int {
		var codes gifCodes
		return len(codes.append(nil, pixels, 8))
	}
	// Words of eight colors each, as many as codes hold, in any order.
	of := func(seed uint64) []gifPixel {
		r := rand.New(rand.NewPCG(seed, 3))
		var words [60][8]int16
		for i := range words {
			for c := range words[i] {
				words[i][c] = int16(r.IntN(256))
			}
		}
		var pixels []gifPixel
		for len(pixels) < n {
			for _, v := range words[r.IntN(len(words))] {
				pixels = append(pixels, gifPixel{color: v, skip: none})
			}
		}
		return pixels
	}
	one, other := of(1), of(2)
	alone, both := size(one)+size(other), size(append(slices.Clone(one), other...))
	if both > alone*11/10 {
		t.Errorf("two pictures in one frame take %d bytes, apart %d", both, alone)
	}
	// Begun anew each time they are full, they take 53,479 bytes.
	if got := size(one); got > 48000 {
		t.Errorf("a picture of words the codes know takes %d bytes", got)
	}
}

// Whatever the pixels, their codes are read as one of the ways each may be
// written, over many more than the 4,096 runs codes can stand for.
func FuzzGIFCodes(f *testing.F) {
	f.Add(uint64(1), 70000, 8, 3)
	f.Add(uint64(2), 200000, 2, 200)
	f.Add(uint64(3), 1, 2, 1)
	f.Add(uint64(4), 30000, 5, 1)
	f.Fuzz(func(t *testing.T, seed uint64, n, bits, runs int) {
		if n < 1 || n > 300000 || bits < 2 || bits > 8 || runs < 1 {
			return
		}
		noise := rand.New(rand.NewPCG(seed, 1))
		pixels := make([]gifPixel, n)
		for i := range pixels {
			pixels[i] = gifPixel{color: int16(noise.IntN(1 << bits)), skip: none}
			if i > 0 && noise.IntN(runs) != 0 {
				pixels[i] = pixels[i-1]
			}
			switch noise.IntN(4) {
			case 0:
				pixels[i].skip = 1
			case 1:
				pixels[i] = gifPixel{color: none, skip: 1}
			}
		}
		var codes gifCodes
		codes.append(nil, pixels[:min(n, 100)], uint(bits)) // one before, whose runs are not known
		blocks := codes.append(nil, pixels, uint(bits))
		var data []byte
		for len(blocks) > 1 {
			size := int(blocks[0])
			data, blocks = append(data, blocks[1:1+size]...), blocks[1+size:]
		}
		if len(blocks) != 1 || blocks[0] != 0 {
			t.Fatalf("the blocks end in %v", blocks)
		}
		got, err := io.ReadAll(lzw.NewReader(bytes.NewReader(data), lzw.LSB, bits))
		if err != nil || len(got) != n {
			t.Fatalf("%d pixels of %d (%v)", len(got), n, err)
		}
		for i, v := range got {
			if p := pixels[i]; int16(v) != p.color && int16(v) != p.skip {
				t.Fatalf("pixel %d is %d, want one of %v", i, v, p)
			}
		}
	})
}
