// Package icons reads the two DXT5 icon atlases in the local Eco client.
// It never loads game code or writes game assets to disk.
package icons

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/pierrec/lz4/v4"
)

var errFormat = errors.New("неподдерживаемый или повреждённый пакет иконок Eco")
var le = binary.LittleEndian
var be = binary.BigEndian

type Pack struct{ sprites map[string]sprite }
type texture struct {
	w, h int
	data []byte
}
type sprite struct {
	tex        *texture
	x, y, w, h int
}

func Load(root string) (*Pack, error) {
	dir := filepath.Join(root, "Eco_Data", "StreamingAssets", "aa", "StandaloneWindows64")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("не найдена папка с ресурсами Eco")
	}
	var found string
	var latest int64
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "icons_assets_all_") || !strings.HasSuffix(e.Name(), ".bundle") {
			continue
		}
		if st, err := e.Info(); err == nil && st.Mode().IsRegular() && st.ModTime().UnixNano() > latest {
			found = filepath.Join(dir, e.Name())
			latest = st.ModTime().UnixNano()
		}
	}
	if found == "" {
		return nil, errors.New("не найден пакет иконок Eco")
	}
	f, err := os.Open(found)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 64 || st.Size() > 128<<20 {
		return nil, errFormat
	}
	b := make([]byte, st.Size())
	if _, err = io.ReadFull(f, b); err != nil {
		return nil, err
	}
	return parse(b)
}

// All malformed offsets and lengths are rejected at the parsing boundary.
// No unchecked slices from a bundle are used during subsequent rendering.
type cursor struct {
	b     []byte
	pos   int
	order binary.ByteOrder
}

func (r *cursor) take(n int) []byte {
	if n < 0 || n > len(r.b)-r.pos {
		panic(errFormat)
	}
	r.pos += n
	return r.b[r.pos-n : r.pos]
}
func (r *cursor) u32() int { return int(r.order.Uint32(r.take(4))) }
func (r *cursor) u64() int {
	v := r.order.Uint64(r.take(8))
	if v > 256<<20 {
		panic(errFormat)
	}
	return int(v)
}
func (r *cursor) align(n int) { r.take((-r.pos) & (n - 1)) }
func (r *cursor) cstr() string {
	n := bytes.IndexByte(r.b[r.pos:], 0)
	if n < 0 || n > 1024 {
		panic(errFormat)
	}
	return string(r.take(n + 1)[:n])
}
func inflate(src, dst []byte, flags int) {
	switch flags & 63 {
	case 0:
		if len(src) != len(dst) {
			panic(errFormat)
		}
		copy(dst, src)
	case 2, 3:
		n, err := lz4.UncompressBlock(src, dst)
		if err != nil || n != len(dst) {
			panic(errFormat)
		}
	default:
		panic(errFormat)
	}
}
func parse(file []byte) (pack *Pack, err error) {
	defer func() {
		if recover() != nil {
			pack = nil
			err = errFormat
		}
	}()
	r := cursor{file, 0, be}
	if r.cstr() != "UnityFS" || r.u32() != 8 {
		return nil, errFormat
	}
	r.cstr()
	r.cstr()
	if r.u64() != len(file) {
		return nil, errFormat
	}
	packed, size, flags := r.u32(), r.u32(), r.u32()
	if flags&0x80 != 0 || size > 4<<20 {
		return nil, errFormat
	}
	r.align(16)
	meta := cursor{make([]byte, size), 16, be}
	inflate(r.take(packed), meta.b, flags)
	if flags&0x200 != 0 {
		r.align(16)
	}
	count := meta.u32()
	if count > 8192 {
		return nil, errFormat
	}
	blocks := meta.take(count * 10)
	total := 0
	for i := 0; i < len(blocks); i += 10 {
		total += int(be.Uint32(blocks[i:]))
	}
	if total > 256<<20 {
		return nil, errFormat
	}
	data := cursor{make([]byte, total), 0, be}
	for i := 0; i < len(blocks); i += 10 {
		dst := data.take(int(be.Uint32(blocks[i:])))
		src := r.take(int(be.Uint32(blocks[i+4:])))
		inflate(src, dst, int(be.Uint16(blocks[i+8:])))
	}
	var cab, stream []byte
	for n := meta.u32(); n > 0; n-- {
		off, length := meta.u64(), meta.u64()
		meta.take(4)
		name := meta.cstr()
		if strings.HasSuffix(name, ".resS") {
			stream = data.b[off : off+length]
		} else if !strings.Contains(name, ".") {
			cab = data.b[off : off+length]
		}
	}
	return index(cab, stream)
}

// SerializedFile v22, Unity 6. Offsets below are relative to the aligned
// end of the object's name. Ignore unrelated UI textures and mip levels.
func index(cab, stream []byte) (*Pack, error) {
	if be.Uint32(cab[8:]) != 22 {
		return nil, errFormat
	}
	start := be.Uint64(cab[32:])
	if start > uint64(len(cab)) {
		return nil, errFormat
	}
	r := cursor{cab, 48, le}
	if !strings.HasPrefix(r.cstr(), "6000.") {
		return nil, errFormat
	}
	r.take(4)
	if r.take(1)[0] != 1 {
		return nil, errFormat
	}
	types := []int{}
	for n := r.u32(); n > 0; n-- {
		if n > 256 {
			return nil, errFormat
		}
		types = append(types, r.u32())
		r.take(19)
		nodes, pool := r.u32(), r.u32()
		r.take(nodes*32 + pool)
		r.take(4 * r.u32())
	}
	textures := map[uint64]*texture{}
	type entry struct {
		name string
		body []byte
	}
	var sprites []entry
	for n := r.u32(); n > 0; n-- {
		if n > 32768 {
			return nil, errFormat
		}
		r.align(4)
		key := le.Uint64(r.take(8))
		off, size := int(start)+r.u64(), r.u32()
		typ := types[r.u32()]
		if typ != 213 && typ != 28 {
			continue
		}
		obj := cursor{cab[off : off+size], 0, le}
		length := obj.u32()
		if length > 512 {
			continue
		}
		name := string(obj.take(length))
		obj.align(4)
		body := obj.b[obj.pos:]
		if typ == 213 {
			if len(body) >= 112 {
				sprites = append(sprites, entry{name, body})
			}
		} else if strings.HasPrefix(name, "UI_Icons_Baked_") && len(body) >= 104 && le.Uint32(body[20:]) == 12 {
			w, h := int(le.Uint32(body[4:])), int(le.Uint32(body[8:]))
			pos := le.Uint64(body[92:])
			if w <= 0 || h <= 0 || w > 16384 || h > 16384 || w%4 != 0 || h%4 != 0 || int(le.Uint32(body[100:])) < w*h || pos > uint64(len(stream)) {
				continue
			}
			textures[key] = &texture{w, h, stream[int(pos) : int(pos)+w*h]}
		}
	}
	p := &Pack{map[string]sprite{}}
	for _, sp := range sprites {
		t := textures[le.Uint64(sp.body[104:])]
		if t == nil {
			continue
		}
		coord := func(off int) int { return int(math.Float32frombits(le.Uint32(sp.body[off:]))) }
		x, y, w, h := coord(0), coord(4), coord(8), coord(12)
		if x < 0 || y < 0 || w <= 0 || h <= 0 || w > 256 || h > 256 || x > t.w-w || y > t.h-h {
			continue
		}
		p.sprites[sp.name] = sprite{t, x, y, w, h}
	}
	if len(p.sprites) == 0 {
		return nil, fmt.Errorf("%w (Texture2D)", errFormat)
	}
	return p, nil
}
func (p *Pack) find(id string) (sprite, bool) {
	for _, key := range []string{id + "Item_FG", id + "Item", id + "_FG", id} {
		if sp, ok := p.sprites[key]; ok {
			return sp, true
		}
	}
	return sprite{}, false
}
func (p *Pack) Has(id string) bool { _, ok := p.find(id); return ok }
