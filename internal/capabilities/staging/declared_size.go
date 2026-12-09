package staging

import (
	"io"
	"os"
)

// reservationOwner identifies the claim made by the staging write path. It is
// deliberately not the worker id: a job that resumes on another worker replaces
// the claim (the new writer is the authority on that job), and the owner only
// has to be stable within one claim.
const reservationOwner = "staging-store"

// declaredSize reports the size a reader already knows, so the staging write
// can claim its budget BEFORE touching the volume. The three shapes that
// declare a size are the ones the codebase actually passes: a bytes/strings
// reader or buffer (Len), a file (Stat), and anything wrapping one. An
// undeclared stream returns ok=false and is handled by the floor check alone.
func declaredSize(r io.Reader) (int64, bool) {
	switch v := r.(type) {
	case interface{ Len() int }:
		if n := v.Len(); n > 0 {
			return int64(n), true
		}
		return 0, false
	case interface{ Stat() (os.FileInfo, error) }:
		info, err := v.Stat()
		if err != nil || info == nil || info.Size() <= 0 {
			return 0, false
		}
		return info.Size(), true
	}
	return 0, false
}
