// Package runtimefacts publishes process-local wiring facts that the health
// and preflight surfaces must report honestly.
//
// These are not configuration: they describe what the running process actually
// managed to wire. A green /ready or preflight must never claim a capability
// that the runner behind it does not have.
package runtimefacts

import "sync/atomic"

var finalJobHandoffWired atomic.Bool

// SetFinalJobHandoffWired records whether the remote final-job handoff was
// wired into the script runner. It is set once at composition time.
func SetFinalJobHandoffWired(wired bool) {
	finalJobHandoffWired.Store(wired)
}

// FinalJobHandoffWired reports whether final_job=true requests can be
// dispatched by this process.
func FinalJobHandoffWired() bool {
	return finalJobHandoffWired.Load()
}
