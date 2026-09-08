package observability

import (
	"sync"
	"sync/atomic"
)

// CheckState is the public readiness state of one registered dependency.
type CheckState string

const (
	CheckOK       CheckState = "ok"
	CheckDegraded CheckState = "degraded"
	CheckNotReady CheckState = "not_ready"
)

// ReadinessSnapshot is an immutable copy of the current readiness decision.
type ReadinessSnapshot struct {
	Status string
	Checks map[string]CheckState
}

// Readiness separates dependency state from the irreversible drain transition.
type Readiness struct {
	mu          sync.RWMutex
	checks      map[string]CheckState
	initialized atomic.Bool
	draining    atomic.Bool
}

// Set records the current state of a named application check.
func (r *Readiness) Set(name string, state CheckState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.checks == nil {
		r.checks = make(map[string]CheckState)
	}
	r.checks[name] = state
}

// MarkReady records successful initialization for applications with no registered checks.
func (r *Readiness) MarkReady() { r.initialized.Store(true) }

// Snapshot returns a copy that callers may safely encode or inspect.
func (r *Readiness) Snapshot() ReadinessSnapshot {
	r.mu.RLock()
	checks := make(map[string]CheckState, len(r.checks)+1)
	for name, state := range r.checks {
		checks[name] = state
	}
	r.mu.RUnlock()

	if r.draining.Load() {
		checks["lifecycle"] = CheckNotReady
		return ReadinessSnapshot{Status: string(CheckNotReady), Checks: checks}
	}
	status := "ready"
	if len(checks) == 0 && !r.initialized.Load() {
		status = string(CheckNotReady)
	}
	for _, state := range checks {
		if state != CheckOK && state != CheckDegraded {
			return ReadinessSnapshot{Status: string(CheckNotReady), Checks: checks}
		}
		if state == CheckDegraded {
			status = string(CheckDegraded)
		}
	}
	return ReadinessSnapshot{Status: status, Checks: checks}
}

// Ready reports whether process lifecycle and required checks permit traffic.
func (r *Readiness) Ready() bool { return r.Snapshot().Status != string(CheckNotReady) }

// Drain rejects readiness before listeners are closed.
func (r *Readiness) Drain() { r.draining.Store(true) }
