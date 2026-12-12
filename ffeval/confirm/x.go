package confirm

import (
	"ffcheck/ffeval/corpus"
	"ffcheck/ffeval/run"
)

type CorpusFinding struct {
	Module  *corpus.Module
	Warning run.Warning
}
