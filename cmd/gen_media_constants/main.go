// Command gen_media_constants emits the Go and BrainRust media constants
// from contracts/media-constants-v1/media-constants.json.
//
// The rendering lives in this command's mediacontracts package, which the staleness test
// reuses: --check renders in memory and fails when either file on disk
// differs, so CI catches a hand-edited constant instead of trusting one.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Marcuss-ops/PipelineGen/cmd/gen_media_constants/mediacontracts"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

func main() {
	root := flag.String("root", ".", "PipelineGen repository root; the Rust output is its sibling checkout")
	check := flag.Bool("check", false, "verify the files on disk instead of writing them")
	flag.Parse()

	raw, err := os.ReadFile(mediacontracts.Source(*root))
	if err != nil {
		fail("read %s: %v", mediacontracts.Source(*root), err)
	}
	outputs, err := mediacontracts.Render(raw, *root)
	if err != nil {
		fail("parse %s: %v", mediacontracts.Source(*root), err)
	}
	for _, output := range outputs {
		if *check {
			existing, err := os.ReadFile(output.Path)
			if err != nil {
				fail("read %s: %v", output.Path, err)
			}
			if !bytes.Equal(existing, output.Data) {
				fail("%s is stale; run make gen-media-constants", output.Path)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(output.Path), 0o755); err != nil {
			fail("create %s: %v", filepath.Dir(output.Path), err)
		}
		if err := atomicwrite.WriteFile(output.Path, output.Data, 0o644); err != nil {
			fail("write %s: %v", output.Path, err)
		}
		fmt.Printf("wrote %s\n", output.Path)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gen_media_constants: "+format+"\n", args...)
	os.Exit(1)
}
