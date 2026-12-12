package stats

import (
	"ffcheck/ffeval/confirm"
	"ffcheck/ffeval/run"
)

type CorpusPrecision struct{ findings []*confirm.CorpusFinding }
type Metrics struct{}

func (*Metrics) Count(o run.Outcome) {}
