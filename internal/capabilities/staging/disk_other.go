//go:build !unix

package staging

import "math"

// workspaceFreeBytes has no portable implementation outside unix. Returning
// the maximum keeps the per-artifact cap active while the free-space floor is
// a no-op on a platform the service does not deploy to; the alternative
// (refusing every stage) would make the package unusable for local
// development.
func workspaceFreeBytes(string) (int64, error) {
	return math.MaxInt64, nil
}
