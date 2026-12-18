package fontface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryFacesResolveToRealCertifiedFiles(t *testing.T) {
	for _, face := range All() {
		res, err := Resolve(face.ID)
		if err != nil {
			t.Fatalf("resolve %s (%s): %v", face.ID, face.Family, err)
		}
		if !filepath.IsAbs(res.LocalPath) || res.SHA256 == "" || res.SizeBytes < 1024 {
			t.Fatalf("%s is not a certified real file: %+v", face.ID, res)
		}
		if _, err := os.Stat(res.LocalPath); err != nil {
			t.Fatalf("%s missing on disk: %v", res.LocalPath, err)
		}
		if got, ok := LookupFamily(face.Family); !ok || got.ID != face.ID {
			t.Fatalf("family %q does not resolve back to %s (got %+v ok=%v)", face.Family, face.ID, got, ok)
		}
	}
}

func TestCoverageMatchesRealGlyphTables(t *testing.T) {
	for _, face := range All() {
		for _, script := range []Script{ScriptLatin, ScriptCyrillic} {
			actual, err := Coverage(face.ID, script)
			if err != nil {
				t.Fatalf("coverage %s/%s: %v", face.ID, script, err)
			}
			if face.Scripts[script] != actual {
				t.Errorf("%s (%s): declared %s=%v, real cmap=%v", face.ID, face.File, script, face.Scripts[script], actual)
			}
		}
	}
}

func TestRealFontMetricsDistinguishFamilies(t *testing.T) {
	const text = "La Procura riapre il caso Stasi"
	anton, ok1 := MeasureLine("font-anton", 60, text)
	bebas, ok2 := MeasureLine("font-bebas-neue", 60, text)
	roboto, ok3 := MeasureLine("font-roboto-bold", 60, text)
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("real font metrics unavailable: anton=%v bebas=%v roboto=%v", ok1, ok2, ok3)
	}
	if anton <= 0 || bebas <= 0 || roboto <= 0 {
		t.Fatalf("non-positive advance: anton=%v bebas=%v roboto=%v", anton, bebas, roboto)
	}
	if anton == bebas || anton == roboto || bebas == roboto {
		t.Fatalf("families collapsed onto identical metrics: anton=%v bebas=%v roboto=%v", anton, bebas, roboto)
	}
}

func TestWrapToWidthUsesMeasuredPixelsAndKeepsWords(t *testing.T) {
	const text = "Questa è una frase troppo lunga che non deve mai diventare quattro righe"
	const maxW = 900.0
	const size = 58.0
	lines, overflow := WrapToWidth("font-poppins-bold", size, maxW, text, 2)
	if !overflow {
		t.Log("phrase fits in two lines")
	}
	if len(lines) > 2 && !overflow {
		t.Fatalf("returned %d lines without overflow flag", len(lines))
	}
	joined := strings.Join(lines, " ")
	if strings.Join(strings.Fields(joined), " ") != text {
		t.Fatalf("wrap changed the words: %q", joined)
	}
	for _, line := range lines {
		w, ok := MeasureLine("font-poppins-bold", size, line)
		if !ok {
			t.Fatalf("unmeasurable line %q", line)
		}
		if w > maxW && len(strings.Fields(line)) > 1 {
			t.Fatalf("line %q measures %.1f px, above %.1f", line, w, maxW)
		}
	}
}

func TestZeroGlyphsFailsClosedForMissingScript(t *testing.T) {
	missing, err := ZeroGlyphs("font-anton", "Привет")
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) == 0 {
		t.Fatal("Anton has no Cyrillic glyphs; missing runes must be reported")
	}
	missing, err = ZeroGlyphs("font-roboto-bold", "Привет")
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("Roboto covers Cyrillic; unexpected missing runes %q", missing)
	}
}
