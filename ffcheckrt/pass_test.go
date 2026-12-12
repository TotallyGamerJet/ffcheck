//go:build !ffcheck

package ffcheckrt

import "testing"

func TestPassThroughDoesNotCheck(t *testing.T) {
	b := load(t)
	d := &nested{s: new([64]byte)}
	b.nested(d, 0, 8) // must not panic
}
