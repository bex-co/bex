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
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"slices"
)

// canvas is what an animation shows: a pixel is 0xffrrggbb, or 0 where nothing
// has been drawn.
type canvas struct {
	size image.Point
	pix  []uint32
}

func newCanvas(size image.Point) *canvas {
	return &canvas{size: size, pix: make([]uint32, size.X*size.Y)}
}

// row is the pixels of c in row y of r.
func (c *canvas) row(r image.Rectangle, y int) []uint32 {
	return c.pix[y*c.size.X:][r.Min.X:r.Max.X]
}

func (c *canvas) clear(r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		clear(c.row(r, y))
	}
}

// copy brings r of from to c.
func (c *canvas) copy(from *canvas, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(c.row(r, y), from.row(r, y))
	}
}

// draw draws m in r, and with whole its transparent pixels too.
func (c *canvas) draw(r image.Rectangle, m image.Image, whole bool) {
	read := rowsOf(m)
	px := make([]uint32, r.Dx())
	for y := range r.Dy() {
		read(y, px)
		row := c.row(r, r.Min.Y+y)
		for x, v := range px {
			if v>>24 != 0 {
				row[x] = v
			} else if whole {
				row[x] = 0
			}
		}
	}
}

// where is the smallest rectangle in r that has every pixel that is one thing
// in c and another in o, as differ tells them.
func (c *canvas) where(o *canvas, r image.Rectangle, differ func(from, to uint32) bool) image.Rectangle {
	found := image.Rectangle{Min: r.Max, Max: r.Min}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		a, b := c.row(r, y), o.row(r, y)
		if slices.Equal(a, b) {
			continue
		}
		first := 0
		for first < len(a) && !differ(a[first], b[first]) {
			first++
		}
		if first == len(a) {
			continue
		}
		last := len(a) - 1
		for !differ(a[last], b[last]) {
			last--
		}
		found.Min = image.Pt(min(found.Min.X, r.Min.X+first), min(found.Min.Y, y))
		found.Max = image.Pt(max(found.Max.X, r.Min.X+last+1), y+1)
	}
	if found.Empty() {
		return image.Rectangle{}
	}
	return found
}

// gifPlayer draws the frames of a GIF one after another, as a browser does.
type gifPlayer struct {
	*animation
	src    io.ReaderAt
	n      int     // frames drawn
	shown  *canvas // what the last one shows
	before *canvas // what undoRestore goes back to, once a frame has it
}

func (a *animation) play(src io.ReaderAt) *gifPlayer {
	return &gifPlayer{animation: a, src: src, shown: newCanvas(a.size)}
}

// next draws the next frame, and returns what it may have changed.
func (p *gifPlayer) next() (image.Rectangle, error) {
	var touched image.Rectangle
	if p.n > 0 {
		switch last := p.frames[p.n-1]; last.undo {
		case undoClear:
			p.shown.clear(last.rect)
			touched = last.rect
		case undoRestore:
			p.shown.copy(p.before, last.rect)
			touched = last.rect
		}
	}
	f := p.frames[p.n]
	p.n++
	if f.undo == undoRestore {
		if p.before == nil {
			p.before = newCanvas(p.size)
		}
		p.before.copy(p.shown, f.rect)
	}
	m, err := p.decode(p.src, f)
	if err != nil {
		return touched, err
	}
	p.shown.draw(f.rect, m, false)
	return touched.Union(f.rect), nil
}

// packed is a palette with its colors as a canvas has them.
func packed(palette color.Palette) *[256]uint32 {
	var colors [256]uint32
	for i, c := range palette {
		if n := color.NRGBAModel.Convert(c).(color.NRGBA); n.A != 0 {
			colors[i] = pack(n)
		}
	}
	return &colors
}

func pack(c color.NRGBA) uint32 {
	return uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// cut is a frame of an animation as a form stores it: no more of the canvas
// than changes.
type cut struct {
	rect  image.Rectangle // what the frame draws
	delay int             // in hundredths of a second
	// clears is whether rect shows nothing before the next frame is drawn.
	clears bool
	// shown is the canvas with the frame, and under without it.
	shown, under *canvas
}

func changes(from, to uint32) bool { return from != to }

func hides(from, to uint32) bool { return from != 0 && to == 0 }

// cuts calls do with each frame of a in turn, as a GIF stores it or a WebP.
// Frames that show the same picture are one. The canvases are do's until it
// returns.
//
// A pixel that shows can be drawn over, and in a WebP hidden. In a GIF the
// frame before has to clear it away with all of its rectangle. The corner of a
// WebP's frame is at an even place.
func (a *animation) cuts(src io.ReaderAt, webp bool, do func(cut) error) error {
	p := a.play(src)
	c := cut{shown: newCanvas(a.size), under: newCanvas(a.size)}
	changed, err := p.next()
	if err != nil {
		return err
	}
	for more := true; more; {
		c.shown.copy(p.shown, changed)
		c.rect = c.under.where(c.shown, changed, changes)
		c.delay, c.clears = p.delay(), false
		for more = false; p.n < len(a.frames); {
			if changed, err = p.next(); err != nil {
				return err
			}
			differs := !c.shown.where(p.shown, changed, changes).Empty()
			if more = differs || !joins(c.delay, p.delay()); more {
				break
			}
			c.delay += p.delay()
		}
		if webp {
			c.rect.Min = image.Pt(c.rect.Min.X&^1, c.rect.Min.Y&^1)
		} else if more {
			gone := c.shown.where(p.shown, changed, hides)
			c.rect, c.clears = c.rect.Union(gone), !gone.Empty()
		}
		if c.rect.Empty() {
			c.rect.Max = c.rect.Min.Add(image.Pt(1, 1)) // nothing changes, for as long as it says
		}
		if err := do(c); err != nil {
			return err
		}
		c.under.copy(c.shown, c.rect)
		if c.clears {
			c.under.clear(c.rect)
			changed = changed.Union(c.rect)
		}
	}
	return nil
}

// joins reports whether one frame can show for as long as two of these delays
// do. A browser shows one of under two hundredths of a second for ten.
func joins(a, b int) bool { return a > 1 && b > 1 && a+b <= math.MaxUint16 }

// delay is how long the frame drawn last shows, in hundredths of a second.
func (p *gifPlayer) delay() int { return p.frames[p.n-1].delay }

// shows checks a form that has been read back against the GIF in src: every
// frame the same for as long, and as often. form draws the form's next frame
// and returns its delay in milliseconds, or io.EOF, and same compares what the
// two show.
func (a *animation) shows(src io.ReaderAt, form func() (int, error), same func(published *canvas) error) error {
	p := a.play(src)
	for p.n < len(a.frames) {
		delay, err := form()
		if err != nil {
			return errors.Join(errNotShown, err)
		}
		for shown := -1; shown < delay; {
			if p.n == len(a.frames) {
				return fmt.Errorf("%w: a frame shows for too long", errNotShown)
			}
			if _, err := p.next(); err != nil {
				return err
			}
			if err := same(p.shown); err != nil {
				return err
			}
			if shown = max(shown, 0) + 10*p.delay(); shown > delay {
				return fmt.Errorf("%w: frame %d shows for %d ms", errNotShown, p.n, delay)
			}
		}
	}
	if _, err := form(); err != io.EOF {
		return fmt.Errorf("%w: a frame too many (%v)", errNotShown, err)
	}
	return nil
}

var errNotShown = errors.New("staticimage: the form written is not the GIF")

// encodeGIF returns the forms of a GIF worth storing: every frame the same
// picture for as long, and as often.
func (m *Image) encodeGIF(ownOnly bool) (Forms, error) {
	own, err := formOf(m.size, m.smallerGIF, m.showsGIF)
	if err != nil || ownOnly {
		return Forms{Own: own}, err
	}
	limit := m.size
	if own != nil {
		limit = int64(len(own))
	}
	w := &animatedWebP{limit: limit, spare: m.limit - m.animation.canvases() - 2*m.size}
	write, shows := m.animatedWebP, m.showsWebP
	if len(m.animation.frames) == 1 {
		write, shows = m.stillWebP, m.showsStill
	}
	webp, err := formOf(limit, func() ([]byte, error) { return write(w) }, shows)
	if err != nil {
		return Forms{}, err
	}
	return Forms{WebP: webp, Own: own}, nil
}

// formOf is the file write returns once shows has read it back, or nil for one
// of limit bytes or more.
func formOf(limit int64, write func() ([]byte, error), shows func([]byte) error) ([]byte, error) {
	file, err := write()
	if errors.Is(err, errNoForm) || err == nil && int64(len(file)) >= limit {
		return nil, nil
	}
	if err == nil {
		err = shows(file)
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (m *Image) smallerGIF() ([]byte, error) {
	w := &gifWriter{limit: m.size}
	if err := m.animation.cuts(m.src, false, w.frame); err != nil {
		return nil, err
	}
	return w.file(m.animation.size, m.animation.plays), nil
}

func (m *Image) animatedWebP(w *animatedWebP) ([]byte, error) {
	if err := m.animation.cuts(m.src, true, w.frame); err != nil {
		return nil, err
	}
	return w.file(m.animation.size, m.animation.plays), nil
}

// stillWebP is a GIF of one frame as a WebP that is no animation.
func (m *Image) stillWebP(w *animatedWebP) ([]byte, error) {
	p := m.animation.play(m.src)
	if _, err := p.next(); err != nil {
		return nil, err
	}
	shown := func(y int, px []uint32) { copy(px, p.shown.pix[y*p.size.X:]) }
	picture, err := w.picture(p.size, shown, shown)
	if err != nil {
		return nil, err
	}
	return stillWebP(p.size, picture, nil, nil), nil
}

// showsGIF reads file back with Go's decoder: it has to show the very pixels
// of the published one.
func (m *Image) showsGIF(file []byte) error {
	src := bytes.NewReader(file)
	a, err := readGIF(src, src.Size())
	if err != nil {
		return err
	}
	if a.size != m.animation.size || a.plays != m.animation.plays {
		return errNotShown
	}
	p := a.play(src)
	return m.animation.shows(m.src, func() (int, error) {
		if p.n == len(a.frames) {
			return 0, io.EOF
		}
		_, err := p.next()
		return 10 * p.delay(), err
	}, func(published *canvas) error {
		if !slices.Equal(published.pix, p.shown.pix) {
			return errNotShown
		}
		return nil
	})
}

// showsWebP reads file back with the Go project's decoders: it has to show the
// published frames as closely as a still.
func (m *Image) showsWebP(file []byte) error {
	p, err := playWebP(file)
	if err != nil {
		return err
	}
	if p.size != m.animation.size || p.plays != min(m.animation.plays, math.MaxUint16) {
		return errNotShown
	}
	return m.animation.shows(m.src, p.next, func(published *canvas) error {
		return alike(p.size, published.sample, p.shown.sample)
	})
}

// showsStill is showsWebP for a GIF of one frame.
func (m *Image) showsStill(file []byte) error {
	p := m.animation.play(m.src)
	if _, err := p.next(); err != nil {
		return err
	}
	still, err := decodeWebP(file, p.size)
	if err != nil {
		return err
	}
	shown := newCanvas(p.size)
	shown.draw(image.Rectangle{Max: p.size}, still, true)
	return alike(p.size, p.shown.sample, shown.sample)
}
