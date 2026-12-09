//go:build unix

package staging

import "syscall"

// workspaceFreeBytes reports the bytes available to an unprivileged writer on
// the filesystem that holds path. Bavail (not Bfree) is deliberate: the
// reserved-for-root blocks are not available to the staging service, so
// counting them would let a write fill the volume.
func workspaceFreeBytes(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}
