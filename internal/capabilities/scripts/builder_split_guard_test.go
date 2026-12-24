package scriptgeneration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuilderFilesStaySplit pins the AC-02 split: builder.go is the pure
// composition entry point, and each concern lives in its own file under the
// size budget. Adding logic back into builder.go fails here.
func TestBuilderFilesStaySplit(t *testing.T) {
	files := map[string]int{
		"builder.go":         400,
		"builder_input.go":   400,
		"builder_publish.go": 300,
		"builder_visual.go":  300,
	}
	for name, max := range files {
		src, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if n := len(strings.Split(string(src), "\n")); n > max {
			t.Errorf("%s is %d lines (max %d): keep concerns in their own file", name, n, max)
		}
	}
}
