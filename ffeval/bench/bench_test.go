package bench

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
)

type config struct {
	name string
	impl func() Impl
}

var sink uint64

// Each configuration is a top-level benchmark so -test.shuffle randomizes them.
func runSigs(b *testing.B, im Impl) {
	buf := make([]byte, 64)
	for i := range buf {
		buf[i] = byte(i)
	}
	title := new([8]byte)
	title[0] = 'g'
	var pin runtime.Pinner
	pin.Pin(title)
	defer pin.Unpin()
	d := &Desc{Title: &title[0]}
	cb := purego.NewCallback(func(x int64) int64 { return x + 1 })

	b.Run("sig=scalar", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			sink += uint64(im.Add(int64(i), 1))
		}
	})
	b.Run("sig=buffer", func(b *testing.B) {
		for b.Loop() {
			sink += im.Sum(&buf[0], uintptr(len(buf)))
		}
	})
	b.Run("sig=struct", func(b *testing.B) {
		for b.Loop() {
			sink += uint64(im.Desc(d))
		}
	})
	b.Run("sig=callback", func(b *testing.B) {
		for b.Loop() {
			sink += uint64(im.Call(cb, 1))
		}
	})
}

func TestImplsAgree(t *testing.T) {
	buf := []byte{1, 2, 3}
	title := new([8]byte)
	title[0] = 'g'
	var pin runtime.Pinner
	pin.Pin(title)
	defer pin.Unpin()
	d := &Desc{Title: &title[0]}
	cb := purego.NewCallback(func(x int64) int64 { return x + 1 })
	for _, c := range configs {
		im := c.impl()
		if im.Add(2, 3) != 5 || im.Sum(&buf[0], 3) != 6 || im.Desc(d) != 'g' || im.Call(cb, 41) != 42 {
			t.Errorf("%s computes wrong results", c.name)
		}
	}
}
