// Package ffcheckrt checks purego call arguments at run time when built with
// the ffcheck tag. Without the tag it calls purego directly.
package ffcheckrt

import (
	"fmt"
	"sync"
)

// Violation is an argument that failed the runtime's cgo pointer check.
type Violation struct {
	RuleID   string
	Binding  string
	ArgIndex int // 0-based
	Cause    any // recovered panic value
}

func (v *Violation) Error() string {
	return fmt.Sprintf("%s: argument %d of %s: %v", v.RuleID, v.ArgIndex+1, v.Binding, v.Cause)
}

// ViolationHandler decides what happens when a call fails the check.
type ViolationHandler interface{ Handle(v *Violation) }

// PanicHandler panics with the violation. It is the default.
type PanicHandler struct{}

func (PanicHandler) Handle(v *Violation) { panic(v) }

// RecordingHandler records violations and skips the failing call.
type RecordingHandler struct {
	mu         sync.Mutex
	Violations []*Violation
}

func (h *RecordingHandler) Handle(v *Violation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Violations = append(h.Violations, v)
}

// Len returns the number of recorded violations.
func (h *RecordingHandler) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.Violations)
}

var (
	_ error            = (*Violation)(nil)
	_ ViolationHandler = PanicHandler{}
	_ ViolationHandler = (*RecordingHandler)(nil)
)
