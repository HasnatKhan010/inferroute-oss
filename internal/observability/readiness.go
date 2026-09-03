package observability

import "sync/atomic"

// Readiness separates application initialization from the irreversible drain
// transition. IR-018 will supply the application dependency checks.
type Readiness struct {
	initialized atomic.Bool
	draining    atomic.Bool
}

// MarkReady records successful application initialization. It cannot undo drain.
func (r *Readiness) MarkReady() { r.initialized.Store(true) }

// Ready reports whether application initialization and process lifecycle permit traffic.
func (r *Readiness) Ready() bool { return r.initialized.Load() && !r.draining.Load() }

// Drain rejects readiness before listeners are closed.
func (r *Readiness) Drain() { r.draining.Store(true) }
