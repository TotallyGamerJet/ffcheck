//go:build ffcheck

package bench

import (
	"testing"

	"github.com/TotallyGamerJet/ffcheck/ffcheckrt"
)

var configs = []config{
	{"checker", func() Impl { return Register(ffcheckrt.RegisterFunc) }},
}

func BenchmarkChecker(b *testing.B) { runSigs(b, configs[0].impl()) }
