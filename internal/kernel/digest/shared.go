package digest

// shared.go — the ONE process-lifetime verifier.
//
// verifier.go promises "one cache and one invalidation rule", but every layer
// that constructed its own Verifier silently got its own memo: the Drive
// materializer, the final-job segment preparer and the assets materializer each
// called NewVerifier and could hash the same bytes once per layer. A 20 MB
// source read four times per job is 80 MB of I/O that buys no safety.
//
// Shared() is the fix: the construction sites that have no reason to inject a
// hasher take the same instance, so a file content-verified by one layer is
// already verified for the next. Callers that need a counting/alternate hasher
// (tests, the clip.render factory) keep NewVerifier.

import "sync"

var (
	sharedOnce     sync.Once
	sharedVerifier *Verifier
)

// Shared returns the process-wide verifier. It is safe for concurrent use and
// never nil. Do not hold the result across a fork; each process builds its own.
func Shared() *Verifier {
	sharedOnce.Do(func() {
		sharedVerifier = NewVerifier(nil)
	})
	return sharedVerifier
}
