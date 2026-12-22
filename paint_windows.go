package main

import (
	"fmt"
	"image"
	"math"
	"syscall"
	"unsafe"
)

type box struct{ x, y, w, h int }

func (b box) right() int       { return b.x + b.w }
func (b box) bottom() int      { return b.y + b.h }
func (b box) in(x, y int) bool { return x >= b.x && x < b.right() && y >= b.y && y < b.bottom() }
func (b box) pad(n int) box    { return box{b.x + n, b.y + n, b.w - 2*n, b.h - 2*n} }
func (b box) dx(n int) box     { return box{b.x + n, b.y, b.w - 2*n, b.h} }
func (b box) cut(c box) box {
	x, y := max(b.x, c.x), max(b.y, c.y)
	return box{x, y, min(b.right(), c.right()) - x, min(b.bottom(), c.bottom()) - y}
}

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }
type shade uint32

func (s shade) rgb() uintptr { return uintptr((s&255)<<16 | s&0xff00 | (s>>16)&255) }

type palette struct {
	bg, card, tint, ink, muted, edge, line, green, soft, hover, gold, cream, red, bar, blue, sky shade
}

var light = palette{0xf2f6f5, 0xffffff, 0xf7faf9, 0x19332f, 0x59716c, 0xd4e2de, 0xe5edea, 0x08785c, 0xe1f5ec, 0xedf8f3, 0x865400, 0xfff4d9, 0xb34132, 0xc0d4cc, 0x3c608d, 0xeaf0fa}
var night = palette{0x101a20, 0x1b2931, 0x20323b, 0xe5efed, 0xa4bcb8, 0x3c545c, 0x2d4149, 0x60e1ba, 0x153f39, 0x253e43, 0xffce70, 0x45381e, 0xff9084, 0x49646a, 0xa9c8ff, 0x293f57}

const (
	white  shade = 0xffffff
	brand  shade = 0x08795e
	alignL       = 0
	alignC       = 1
	alignR       = 2
)

type bitmap struct {
	handle uintptr
	w, h   int
}
type painter struct {
	dc, aux uintptr
	dpi     int
	W, H    int
	p       palette
	clip    box
	fonts   map[[2]int]uintptr
	images  map[string]bitmap
}

func (c *painter) scale(d int) int   { return int(math.Round(float64(d*c.dpi) / 96)) }
func (c *painter) logical(d int) int { return int(math.Round(float64(d*96) / float64(c.dpi))) }
func (c *painter) rc(b box) rect {
	return rect{int32(c.scale(b.x)), int32(c.scale(b.y)), int32(c.scale(b.right())), int32(c.scale(b.bottom()))}
}
func (c *painter) visible(b box) bool { v := c.clip.cut(b); return v.w > 0 && v.h > 0 }
func (c *painter) crop(b box) func() {
	prev := c.clip
	c.clip = prev.cut(b)
	g("SaveDC", c.dc)
	r := c.rc(b)
	g("IntersectClipRect", c.dc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom))
	return func() { g("RestoreDC", c.dc, ^uintptr(0)); c.clip = prev }
}
func (c *painter) shape(b box, r int, fill, line shade) {
	if !c.visible(b) {
		return
	}
	a := c.rc(b)
	g("SetDCBrushColor", c.dc, fill.rgb())
	g("SetDCPenColor", c.dc, line.rgb())
	if r == 0 {
		g("Rectangle", c.dc, uintptr(a.left), uintptr(a.top), uintptr(a.right), uintptr(a.bottom))
		return
	}
	radius := uintptr(c.scale(r * 2))
	g("RoundRect", c.dc, uintptr(a.left), uintptr(a.top), uintptr(a.right), uintptr(a.bottom), radius, radius)
}
func (c *painter) fill(b box, color shade) { c.shape(b, 0, color, color) }
func (c *painter) card(b box)              { c.shape(b, 14, c.p.card, c.p.edge) }
func (c *painter) line(x, y, w int)        { c.fill(box{x, y, w, 1}, c.p.line) }
func (c *painter) font(size, weight int) uintptr {
	k := [2]int{c.scale(size), weight}
	if f := c.fonts[k]; f != 0 {
		return f
	}
	name := "Segoe UI"
	if weight == 2 {
		name = "Segoe UI Emoji"
		weight = 400
	}
	if weight == 1 {
		name = "Segoe MDL2 Assets"
		weight = 400
	}
	f := g("CreateFontW", uintptr(-k[0]), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(name))))
	c.fonts[k] = f
	return f
}
func (c *painter) write(b box, text string, size, weight int, color shade, align int) {
	if text == "" || !c.visible(b) {
		return
	}
	a := c.rc(b)
	g("SelectObject", c.dc, c.font(size, weight))
	g("SetTextColor", c.dc, color.rgb())
	u("DrawTextW", c.dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&a)), uintptr(align|0x8000|0x800|0x20|4))
}
func (c *painter) label(b box, text string)  { c.write(b, text, 14, 400, c.p.ink, alignL) }
func (c *painter) strong(b box, text string) { c.write(b, text, 14, 600, c.p.ink, alignL) }
func (c *painter) small(b box, text string)  { c.write(b, text, 12, 400, c.p.muted, alignL) }
func (c *painter) glyph(b box, text string, size int, color shade) {
	if text == icoFolder {
		x, y := b.x+(b.w-size)/2, b.y+(b.h-size)/2
		c.shape(box{x, y + 3, size, size - 4}, 2, color, color)
		c.shape(box{x, y + 1, size / 2, 5}, 2, color, color)
		c.fill(box{x + 1, y + 5, size - 2, 1}, c.p.card)
		return
	}
	c.write(b, text, size, 1, color, alignC)
}
func (c *painter) measure(text string, size, weight int) int {
	g("SelectObject", c.dc, c.font(size, weight))
	var a rect
	u("DrawTextW", c.dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&a)), 0x420|0x800)
	return c.logical(int(a.right))
}

// Use the same word wrapping to measure and draw, even outside a scrolling pane.
func (c *painter) wrap(x, y, w int, text string, size int, color shade) int {
	r := c.rc(box{x, y, w, 0})
	g("SelectObject", c.dc, c.font(size, 400))
	str := wide(text)
	u("DrawTextW", c.dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x400|0x810)
	h := c.logical(int(r.bottom-r.top)) + 2
	if c.visible(box{x, y, w, h}) {
		g("SetTextColor", c.dc, color.rgb())
		r = c.rc(box{x, y, w, h})
		u("DrawTextW", c.dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x810)
	}
	return h
}
func (c *painter) releaseImages() {
	for _, b := range c.images {
		if b.handle != 0 {
			g("DeleteObject", b.handle)
		}
	}
	clear(c.images)
}
func (c *painter) releaseFonts() {
	for _, h := range c.fonts {
		g("DeleteObject", h)
	}
	clear(c.fonts)
}

type bitmapHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, ImageSize uint32
	X, Y                   int32
	Used, Important        uint32
}

// Windows AlphaBlend expects top-down, premultiplied BGRA. Downsample each
// sprite once at the target DPI so small icons retain their fine edges.
func makeBitmap(dc uintptr, img *image.NRGBA, n int) bitmap {
	iw, ih := img.Bounds().Dx(), img.Bounds().Dy()
	w, h := max(1, n*iw/max(iw, ih)), max(1, n*ih/max(iw, ih))
	header := bitmapHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
	var raw *byte
	handle := g("CreateDIBSection", dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&raw)), 0, 0)
	if handle == 0 {
		return bitmap{}
	}
	pixels := unsafe.Slice(raw, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, green, b, a, count int
			for sy := y * ih / h; sy < max(y*ih/h+1, (y+1)*ih/h); sy++ {
				for sx := x * iw / w; sx < max(x*iw/w+1, (x+1)*iw/w); sx++ {
					t := img.NRGBAAt(sx, sy)
					r += int(t.R) * int(t.A)
					green += int(t.G) * int(t.A)
					b += int(t.B) * int(t.A)
					a += int(t.A)
					count++
				}
			}
			off := 4 * (y*w + x)
			pixels[off] = byte(b / count / 255)
			pixels[off+1] = byte(green / count / 255)
			pixels[off+2] = byte(r / count / 255)
			pixels[off+3] = byte(a / count)
		}
	}
	return bitmap{handle, w, h}
}

var alphaBlend = syscall.NewLazyDLL("msimg32.dll").NewProc("AlphaBlend")

func (d *desktop) art(b box, id string) {
	if !d.visible(b) || id == "" {
		return
	}
	n := d.scale(min(b.w, b.h))
	key := fmt.Sprintf("%s:%d", id, n)
	img, ok := d.images[key]
	if !ok {
		if len(d.images) > 480 {
			d.releaseImages()
		}
		if sprite := d.app.pack.Image(id); sprite != nil {
			img = makeBitmap(d.dc, sprite, n)
		}
		d.images[key] = img
	}
	if img.handle == 0 {
		d.fallback(b, id)
		return
	}
	old := g("SelectObject", d.aux, img.handle)
	x, y := d.scale(b.x+b.w/2)-img.w/2, d.scale(b.y+b.h/2)-img.h/2
	alphaBlend.Call(d.dc, uintptr(x), uintptr(y), uintptr(img.w), uintptr(img.h), d.aux, 0, 0, uintptr(img.w), uintptr(img.h), 0x01ff0000)
	g("SelectObject", d.aux, old)
}
func (d *desktop) paint(dc uintptr, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	d.W, d.H = d.logical(w), d.logical(h)
	d.clip = box{0, 0, d.W + 1, d.H + 1}
	d.dc = g("CreateCompatibleDC", dc)
	d.aux = g("CreateCompatibleDC", dc)
	surface := g("CreateCompatibleBitmap", dc, uintptr(w), uintptr(h))
	old := g("SelectObject", d.dc, surface)
	g("SetBkMode", d.dc, 1)
	g("SelectObject", d.dc, g("GetStockObject", 18))
	g("SelectObject", d.dc, g("GetStockObject", 19))
	d.draw()
	g("BitBlt", dc, 0, 0, uintptr(w), uintptr(h), d.dc, 0, 0, 0xcc0020)
	g("SelectObject", d.dc, old)
	g("DeleteObject", surface)
	g("DeleteDC", d.aux)
	g("DeleteDC", d.dc)
	d.dc = 0
}
