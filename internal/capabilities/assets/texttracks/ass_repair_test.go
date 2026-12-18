package texttracks

// ass_repair_test.go — regression coverage for the De Gennaro #2 blocker:
// one clip produced ASS without a usable [Script Info] section and the whole
// localized video failed. The tests pin the two defences added here:
//
//  1. Validation accepts the legitimate spellings other writers emit (UTF-8
//     BOM, mixed-case section headers, ASS v4 "[V4 Styles]") instead of
//     reporting them as missing.
//  2. A document that really lacks the header can be repaired from its
//     Dialogue rows while preserving the requested style, and every artifact
//     write is atomic so a reader can never see a truncated file.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const validASSBody = `[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,1,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Prima riga
Dialogue: 0,0:00:02.10,0:00:04.00,Default,,0,0,0,,Seconda riga
`

func TestValidateASSContentAcceptsBOMAndMixedCaseSections(t *testing.T) {
	content := "\ufeff[script info]\nScriptType: v4.00+\n[v4+ styles]\n" +
		"Format: Name\nStyle: Default,Arial,20\n[events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Ciao\n"
	if err := ValidateASSContent([]byte(content), 3000); err != nil {
		t.Fatalf("a BOM + mixed-case ASS must validate: %v", err)
	}
}

func TestValidateASSContentAcceptsLegacyV4Styles(t *testing.T) {
	content := "[Script Info]\nScriptType: v4.00\n[V4 Styles]\n" +
		"Format: Name\nStyle: Default,Arial,20\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Ciao\n"
	if err := ValidateASSContent([]byte(content), 3000); err != nil {
		t.Fatalf("ASS v4 [V4 Styles] must validate: %v", err)
	}
}

func TestValidateASSContentNamesMissingSectionAndFirstLine(t *testing.T) {
	err := ValidateASSContent([]byte(validASSBody), 5000)
	if err == nil {
		t.Fatal("a document without [Script Info] must be rejected")
	}
	msg := err.Error()
	for _, want := range []string{
		"missing [Script Info] section",
		"sections present: [V4+ Styles], [Events]",
		`first non-empty line: "[V4+ Styles]"`,
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("diagnostic %q does not contain %q", msg, want)
		}
	}
}

func TestValidateASSContentReportsTruncatedDocument(t *testing.T) {
	// Simulates the partial write that caused the original failure: every
	// section header is present but the writer stopped before the first
	// Dialogue row.
	err := ValidateASSContent([]byte("[Script Info]\nScriptType: v4.00+\n[V4+ Styles]\nFormat: Name\nStyle: Default,Arial,20\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"), 5000)
	if err == nil || !strings.Contains(err.Error(), "missing Dialogue lines") {
		t.Fatalf("truncated document diagnostic = %v, want missing Dialogue lines", err)
	}
}

func TestRepairASSContentPrependsHeaderAndPreservesStyleAndCues(t *testing.T) {
	repaired, changed := RepairASSContent([]byte(validASSBody), "subs-young")
	if !changed {
		t.Fatal("a document without [Script Info] must be repaired")
	}
	if err := ValidateASSContent(repaired, 5000); err != nil {
		t.Fatalf("repaired ASS must validate: %v\n%s", err, repaired)
	}
	text := string(repaired)
	if !strings.HasPrefix(text, "[Script Info]\n") {
		t.Fatalf("repaired ASS does not start with the canonical header:\n%s", text)
	}
	// The original style block is preserved, so its styling (font, black
	// outline, alignment) is not silently replaced by the repair.
	if !strings.Contains(text, "Style: Default,Arial,20,") {
		t.Fatalf("existing style was lost:\n%s", text)
	}
	if !strings.Contains(text, "Prima riga") || !strings.Contains(text, "Seconda riga") {
		t.Fatalf("dialogue text was lost:\n%s", text)
	}
	// The repair is idempotent: a second pass changes nothing.
	if _, changedAgain := RepairASSContent(repaired, "subs-young"); changedAgain {
		t.Fatal("repair must be idempotent")
	}
}

func TestRepairASSContentSynthesizesStyleWithBlackOutline(t *testing.T) {
	bare := strings.Replace(validASSBody, validASSBody[:strings.Index(validASSBody, "[Events]")], "", 1)
	repaired, changed := RepairASSContent([]byte(bare), "subs-young")
	if !changed {
		t.Fatal("a document without styles must be repaired")
	}
	if err := ValidateASSContent(repaired, 5000); err != nil {
		t.Fatalf("repaired ASS must validate: %v\n%s", err, repaired)
	}
	text := string(repaired)
	// The canonical young style: Poppins 54, black outline colour and a
	// positive outline width.
	if !strings.Contains(text, "Style: subs-young,Poppins,54,") {
		t.Fatalf("synthesized style row missing:\n%s", text)
	}
	if !strings.Contains(text, "&H00000000,&H66000000,1,0,0,0,100,100,0,0,1,3.0,3,") {
		t.Fatalf("synthesized style lost the black outline / canonical shadow:\n%s", text)
	}
	if !strings.Contains(text, "Prima riga") {
		t.Fatalf("dialogue text was lost:\n%s", text)
	}
}

// TestRepairASSContentInsertsSectionsAtTheirBoundaries covers the two partial
// documents that are not just "missing the header": styles must follow the
// Script Info section, and Events must sit immediately before the cues, so a
// repaired file is readable by a real ASS parser and not merely accepted by the
// structural check.
func TestRepairASSContentInsertsSectionsAtTheirBoundaries(t *testing.T) {
	withoutStyles := "[Script Info]\nScriptType: v4.00+\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Ciao\n"
	repaired, changed := RepairASSContent([]byte(withoutStyles), "subs-young")
	if !changed {
		t.Fatal("a document without styles must be repaired")
	}
	if err := ValidateASSContent(repaired, 5000); err != nil {
		t.Fatalf("repaired ASS must validate: %v\n%s", err, repaired)
	}
	text := string(repaired)
	if strings.Index(text, "[Script Info]") >= strings.Index(text, "[V4+ Styles]") ||
		strings.Index(text, "[V4+ Styles]") >= strings.Index(text, "[Events]") {
		t.Fatalf("styles must be inserted between Script Info and Events:\n%s", text)
	}

	withoutEvents := "[Script Info]\nScriptType: v4.00+\n[V4+ Styles]\nFormat: Name\nStyle: Default,Arial,20\n" +
		"Dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Ciao\n"
	repaired, changed = RepairASSContent([]byte(withoutEvents), "subs-young")
	if !changed {
		t.Fatal("a document without an Events header must be repaired")
	}
	if err := ValidateASSContent(repaired, 5000); err != nil {
		t.Fatalf("repaired ASS must validate: %v\n%s", err, repaired)
	}
	text = string(repaired)
	if strings.Index(text, "[V4+ Styles]") >= strings.Index(text, "[Events]") ||
		strings.Index(text, "[Events]") >= strings.Index(text, "Dialogue:") {
		t.Fatalf("Events must be inserted immediately before the cues:\n%s", text)
	}
}

func TestRepairASSContentDoesNotTouchADocumentWithoutCues(t *testing.T) {
	if repaired, changed := RepairASSContent([]byte("[Script Info]\nScriptType: v4.00+\n"), "subs-young"); changed {
		t.Fatalf("a document with no Dialogue rows must not be repaired, got %q", repaired)
	}
}

// TestRepairedASSRendersWithLibass closes the gap between "our validator
// accepts the repaired document" and "the real consumer accepts it". The
// broken clip failed in rendering, not in our parser, so the repaired file is
// fed to ffmpeg's libass `ass` filter and the drawn frame must contain
// non-black pixels: a header that validates but that libass cannot parse
// (wrong section order, missing Style line, unreadable cue) would either fail
// the filter or render an empty subtitle layer.
func TestRepairedASSRendersWithLibass(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	if !ffmpegHasASSFilter(t, ffmpeg) {
		t.Skip("ffmpeg built without libass: no `ass` filter")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "clip.ass")
	// Exactly the broken shape: cues and style rows, no [Script Info] and no
	// [Events] wrapper. The cue starts at 0 so the sampled frame must show it.
	broken := "[V4+ Styles]\n" +
		"Format: Name, Fontname, Fontsize, PrimaryColour, OutlineColour, Bold, Outline, Shadow, Alignment, MarginL, MarginR, MarginV\n" +
		"Style: Default,DejaVu Sans,28,&H00FFFFFF,&H00000000,-1,2,0,2,10,10,10\n" +
		"Dialogue: 0,0:00:00.00,0:00:02.00,Default,,0,0,0,,Riparato\n"
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatalf("write broken ASS: %v", err)
	}
	if err := ValidateASSFile(path, 3000); err == nil {
		t.Fatal("precondition failed: the fixture must be invalid before repair")
	}
	repaired, err := RepairASSFile(path, "Default", 3000)
	if err != nil {
		t.Fatalf("RepairASSFile: %v", err)
	}
	if !repaired {
		t.Fatal("RepairASSFile reported no change on an invalid fixture")
	}

	// Run from dir with a bare filename so the filter argument needs no
	// escaping of path separators or drive letters.
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=black:s=320x180:r=10:d=2",
		"-vf", "ass=clip.ass", "-ss", "0.5", "-frames:v", "1",
		"-f", "rawvideo", "-pix_fmt", "gray", "-")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("libass rejected the repaired ASS: %v\n%s", err, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("libass produced no frame for the repaired ASS\n%s", stderr.String())
	}
	for _, b := range stdout.Bytes() {
		if b > 0x20 {
			return
		}
	}
	t.Fatalf("repaired ASS parsed by libass but drew no subtitles (frame is still black)\n%s", stderr.String())
}

func ffmpegHasASSFilter(t *testing.T, ffmpeg string) bool {
	t.Helper()
	out, err := exec.Command(ffmpeg, "-hide_banner", "-filters").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == "ass" {
			return true
		}
	}
	return false
}

func TestWriteASSArtifactAndRepairFileAreAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subtitles.ass")
	if err := os.WriteFile(path, []byte(validASSBody), 0o644); err != nil {
		t.Fatal(err)
	}
	repaired, err := RepairASSFile(path, "subs-young", 5000)
	if err != nil {
		t.Fatalf("RepairASSFile: %v", err)
	}
	if !repaired {
		t.Fatal("RepairASSFile must report the repair")
	}
	if err := ValidateASSFile(path, 5000); err != nil {
		t.Fatalf("repaired file must validate: %v", err)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".ass-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("atomic write left temp files behind: %v", leftovers)
	}
}

// TestWriteASSArtifactConcurrentReadersNeverSeePartialFile pins the root cause
// fix: with an in-place write a reader could observe the truncated prefix while
// another goroutine was writing, which is exactly "missing [Script Info]" on one
// clip. rename(2) makes the replacement atomic, so every observed file is one
// of the complete documents.
func TestWriteASSArtifactConcurrentReadersNeverSeePartialFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subtitles.ass")
	docA := "[Script Info]\nScriptType: v4.00+\n" + validASSBody
	docB := strings.Replace("\ufeff[script info]\nscripttype: v4.00+\n"+validASSBody, "Prima riga", "Altra riga", 1)
	if err := WriteASSArtifact(path, []byte(docA)); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 150 {
				content, err := os.ReadFile(path)
				if err != nil {
					errs <- err
					return
				}
				if err := ValidateASSContent(content, 5000); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	for i := range 4 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for range 100 {
				doc := docA
				if i%2 == 0 {
					doc = docB
				}
				if err := WriteASSArtifact(path, []byte(doc)); err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("reader observed an invalid/partial ASS: %v", err)
	}
}
