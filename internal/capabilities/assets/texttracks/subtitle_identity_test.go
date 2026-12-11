package texttracks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func identityCues() []detail.TimedCue {
	return []detail.TimedCue{
		{StartMs: 0, EndMs: 1500, Text: "hello"},
		{StartMs: 1500, EndMs: 3000, Text: "world"},
	}
}

func TestComputeSubtitleArtifactIdentityChangesOnEveryInput(t *testing.T) {
	base := ComputeSubtitleArtifactIdentity("en", "shorts-v1", identityCues(), DefaultSubtitleCanvas(), nil)
	if base.CuesHash == "" || base.ArtifactKey == "" {
		t.Fatalf("identity is incomplete: %+v", base)
	}
	if base.CompilerVersion != ASSCompilerVersion || base.WrapChars != assWrapChars {
		t.Fatalf("identity does not pin compiler/wrap: %+v", base)
	}

	cues := identityCues()
	cues[0].Text = "hello there"
	style := &scriptpkg.VideoVisualStyleSpec{}
	mutations := []struct {
		name string
		got  SubtitleArtifactIdentity
	}{
		{"language", ComputeSubtitleArtifactIdentity("it", "shorts-v1", identityCues(), DefaultSubtitleCanvas(), nil)},
		{"style", ComputeSubtitleArtifactIdentity("en", "shorts-v2", identityCues(), DefaultSubtitleCanvas(), nil)},
		{"cues", ComputeSubtitleArtifactIdentity("en", "shorts-v1", cues, DefaultSubtitleCanvas(), nil)},
		{"canvas", ComputeSubtitleArtifactIdentity("en", "shorts-v1", identityCues(), SubtitleCanvas{1080, 1920}, nil)},
		{"explicit-style", ComputeSubtitleArtifactIdentity("en", "shorts-v1", identityCues(), DefaultSubtitleCanvas(), style)},
	}
	for _, mutation := range mutations {
		if mutation.got.ArtifactKey == base.ArtifactKey {
			t.Errorf("%s change did not change ArtifactKey", mutation.name)
		}
	}
}

func TestComputeSubtitleArtifactIdentityIsStableAndCanvasDefaults(t *testing.T) {
	first := ComputeSubtitleArtifactIdentity(" EN ", " shorts-v1 ", identityCues(), SubtitleCanvas{}, nil)
	second := ComputeSubtitleArtifactIdentity("en", "shorts-v1", identityCues(), DefaultSubtitleCanvas(), nil)
	if first != second {
		t.Fatalf("identity is not deterministic:\n%+v\n%+v", first, second)
	}
}

func TestReadValidateAndHashASSMatchesTheSingleBuffer(t *testing.T) {
	content, err := CompileASSContent(identityCues(), "shorts-v1")
	if err != nil {
		t.Fatalf("CompileASSContent: %v", err)
	}
	path := filepath.Join(t.TempDir(), "subtitles.ass")
	if err := WriteASSArtifact(path, []byte(content)); err != nil {
		t.Fatalf("WriteASSArtifact: %v", err)
	}
	read, sha, err := ReadValidateAndHashASS(path, 3000)
	if err != nil {
		t.Fatalf("ReadValidateAndHashASS: %v", err)
	}
	if string(read) != content {
		t.Fatal("helper returned different bytes than it validated")
	}
	if want := digest.SHA256Bytes([]byte(content)); sha != want {
		t.Fatalf("sha = %s, want %s", sha, want)
	}
}

func TestReadValidateAndHashASSFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.ass")
	if err := os.WriteFile(path, []byte("not an ass document"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadValidateAndHashASS(path, 1000); err == nil {
		t.Fatal("malformed ASS must fail closed")
	}
	if _, _, err := ReadValidateAndHashASS(filepath.Join(t.TempDir(), "missing.ass"), 1000); err == nil {
		t.Fatal("missing ASS must return an error")
	}
}
