package icons

import (
	"os"
	"strings"
	"testing"
)

func TestInvalid(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("UnityFS\x00\x00\x00\x00\x08"), make([]byte, 128)} {
		if p, err := parse(b); err == nil || p != nil {
			t.Fatal("malformed file")
		}
	}
}
func TestBlock(t *testing.T) {
	// Non-aligned 2x2 sprite. The lower row is red, the upper row green.
	data := []byte{255, 0, 0, 0, 0, 0, 0, 0, 0, 248, 224, 7, 0, 0, 85, 0}
	s := sprite{&texture{4, 4, data}, 1, 1, 2, 2}
	im := s.render()
	if im.NRGBAAt(0, 0).G != 255 || im.NRGBAAt(1, 1).R != 255 {
		t.Fatal(im.Pix)
	}
}
func TestLocalGame(t *testing.T) {
	root := os.Getenv("ECO_DIR")
	if root == "" {
		t.Skip("set ECO_DIR to check the local client")
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../data/catalog.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for _, line := range strings.Split(string(b), "\n")[1:] {
		id, _, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if !p.Has(id) {
			t.Log("fallback:", id)
			continue
		}
		count++
		img := p.Image(id)
		if img == nil || img.Bounds().Empty() {
			t.Fatal(id, "missing icon")
		}

	}
	t.Log("icons:", count)
	if count < 1500 || !p.Has("IronOre") {
		t.Fatal("unexpected icon coverage")
	}
}
