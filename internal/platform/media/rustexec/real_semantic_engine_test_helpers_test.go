package rustexec

import (
	"sync"

	"go.uber.org/zap"
)

var (
	realSemanticEngineExecutorOnce sync.Once
	realSemanticEngineExecutor     *Executor
)

// sharedRealSemanticEngineExecutor keeps real-worker acceptance tests on one
// persistent process instead of leaking a fresh process from every test.
func sharedRealSemanticEngineExecutor(binary string) *Executor {
	realSemanticEngineExecutorOnce.Do(func() {
		realSemanticEngineExecutor = NewMultiplexedExecutorWithEnvironment(
			binary,
			resolveFFmpegBinary(),
			1,
			semanticEngineOutputLimit,
			semanticCacheEnvironment(),
			zap.NewNop(),
		)
	})
	return realSemanticEngineExecutor
}

func closeSharedRealSemanticEngineExecutor() {
	if realSemanticEngineExecutor != nil {
		realSemanticEngineExecutor.Close()
	}
}
