//go:build !ffcheck

package bench

import (
	"testing"

	"github.com/TotallyGamerJet/ffcheck/ffcheckrt"

	"github.com/ebitengine/purego"
)

var configs = []config{
	{"purego", func() Impl { return Register(purego.RegisterFunc) }},
	{"passthrough", func() Impl { return Register(ffcheckrt.RegisterFunc) }},
	{"cgo", Cgo},
}

func BenchmarkPurego(b *testing.B)      { runSigs(b, configs[0].impl()) }
func BenchmarkPassthrough(b *testing.B) { runSigs(b, configs[1].impl()) }
func BenchmarkCgo(b *testing.B)         { runSigs(b, configs[2].impl()) }
