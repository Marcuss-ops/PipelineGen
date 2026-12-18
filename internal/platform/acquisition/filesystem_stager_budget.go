package acquisition

import (
	"fmt"
	"syscall"

	appacq "github.com/Marcuss-ops/PipelineGen/internal/capabilities/acquisition"
)

// syscallStatfs is the production free-space probe (Linux + darwin share
// Bavail/Bsize on syscall.Statfs_t).
func syscallStatfs(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

// checkStagingBudget fails closed when the staging filesystem has less free
// space than the configured floor. Negative MinFreeBytes disables the check.
func (f *FilesystemStager) checkStagingBudget() error {
	if f == nil || f.minFreeBytes < 0 {
		return nil
	}
	probe := f.freeSpaceFn
	if probe == nil {
		probe = syscallStatfs
	}
	free, err := probe(f.stagingRoot)
	if err != nil {
		return appacq.Wrap(appacq.ErrAcquisitionPrepareFailed,
			fmt.Sprintf("staging free-space probe failed for %q: %v", f.stagingRoot, err))
	}
	if free < f.minFreeBytes {
		return appacq.Wrap(appacq.ErrAcquisitionPrepareFailed,
			fmt.Sprintf("staging disk budget insufficient: free=%d bytes min=%d bytes at %q", free, f.minFreeBytes, f.stagingRoot))
	}
	return nil
}
