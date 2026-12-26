package gencore

import (
	"fmt"
	"regexp"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// policySentencePatterns is the deterministic half of QT-02: it matches
// sentences that narrate the editorial policy (how claims, evidence, sources
// or charges should be handled) instead of telling the story. A sentence that
// matches one of these is not publishable narration: the caller strips it
// (segmentCandidateDraft) and the meta-ratio gate rejects a draft that is
// mostly policy.
// templateConnectorPatterns is the SSOT for the 2026-12-26 anti-template
// gate: a source_text starting with one of these frames is method language,
// not a story beat. The same list is mirrored in the Python contract tests so
// a new connector must be declared once per side, with a fixture proving it.
var templateConnectorPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*nel capitolo\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*con la sequenza\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*il passaggio\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*apriamo la sezione\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*proseguendo la ricostruzione\b`),
	regexp.MustCompile(`(?i)^\s*spostandoci sul blocco\b`),
	regexp.MustCompile(`(?i)^\s*nel blocco\b`),
	regexp.MustCompile(`(?i)^\s*spostiamo la lente\b`),
	regexp.MustCompile(`(?i)^\s*nella registrazione\b`),
	regexp.MustCompile(`(?i)^\s*avanziamo al tassello\b`),
	regexp.MustCompile(`(?i)^\s*al segmento\b`),
	regexp.MustCompile(`(?i)^\s*la clip\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*passando al nodo\b`),
	regexp.MustCompile(`(?i)^\s*nel contributo\b`),
	regexp.MustCompile(`(?i)^\s*il taglio\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*continuando al blocco\b`),
	regexp.MustCompile(`(?i)^\s*alla tappa\b`),
	regexp.MustCompile(`(?i)^\s*il punto\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*nella seconda met[àa](?:\s|$)`),
	regexp.MustCompile(`(?i)^\s*nel passaggio numero\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*ripartiamo dal frammento\b`),
	regexp.MustCompile(`(?i)^\s*la voce che ascolteremo\b`),
	regexp.MustCompile(`(?i)^\s*al momento\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*qui, al capitolo\b`),
	regexp.MustCompile(`(?i)^\s*la testimonianza\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*nel documento\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*chiudiamo la serie\b`),
	regexp.MustCompile(`(?i)^\s*passando alla seconda parte\b`),
	regexp.MustCompile(`(?i)^\s*entrando nella fase conclusiva\b`),
	regexp.MustCompile(`(?i)^\s*ascoltiamo ora\b`),
	regexp.MustCompile(`(?i)^\s*lasciamo (?:spazio|scorrere)\b`),
	regexp.MustCompile(`(?i)^\s*vale la pena ascoltare\b`),
	regexp.MustCompile(`(?i)^\s*il cuore dell['’]estratto\b`),
	regexp.MustCompile(`(?i)^\s*dalle parole originali\b`),
	regexp.MustCompile(`(?i)^\s*in particolare, il contributo\b`),
	regexp.MustCompile(`(?i)^\s*il documento sonoro\b`),
	regexp.MustCompile(`(?i)^\s*ascoltiamo integralmente il contributo\b`),
	regexp.MustCompile(`(?i)^\s*per inserirlo nel quadro finale\b`),
	regexp.MustCompile(`(?i)^\s*qui il nucleo riguarda questo punto\b`),
	regexp.MustCompile(`(?i)^\s*lasciamo spazio alla registrazione\b`),
	regexp.MustCompile(`(?i)^\s*diamo parola al contributo\b`),
}

// rawASRPatterns is the Go mirror of ASR_MARKERS/CUT_VERB in
// ops/scripts/longform_text_contract.py (QS-02). A source_text containing one
// of these is a transcript dump, not narration; the model would dutifully
// expand its cut ending on air.
var rawASRPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:ehm|vabbè|vabbe|dunque|boh|allora ascoltate)\b`),
	regexp.MustCompile(`(?i):\s+(?:Eh|Ehm|Allora|Vabbè|Vabbe|Guarda|Boh|No)\b`),
	regexp.MustCompile(`…`),
	regexp.MustCompile(`\.{3}`),
}

// maxConnectorTemplateRatio: above this share of narration segments opening
// with a template connector, the payload is method padding, not a story. The
// measured separation on the 25/12 corpus is 53-100% (bad) vs 0% (clean longform).
const maxConnectorTemplateRatio = 0.15

// QS-03: an attribution is a source courtesy, not narration. When every beat
// ends with "Lo racconta <channel>" the voiceover announces clips instead of
// carrying a story. The gate applies only to payloads that declare an act, so
// historical payloads without an arc are not rejected retroactively.
var attributionPattern = regexp.MustCompile(`(?i)\b(?:lo racconta|riporta|secondo|according to|reports)\b`)

const maxAttributionRatio = 1.0 / 6.0

func attributionRatio(segments []scriptpkg.ScriptSegment) float64 {
	total, hits := 0, 0
	for _, seg := range segments {
		if seg.NoVoiceover || strings.TrimSpace(seg.SourceText) == "" {
			continue
		}
		total++
		if attributionPattern.MatchString(seg.SourceText) {
			hits++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hits) / float64(total)
}

func segmentsDeclareAct(segments []scriptpkg.ScriptSegment) bool {
	if len(segments) == 0 {
		return false
	}
	acted := 0
	for _, seg := range segments {
		if strings.TrimSpace(seg.Act) != "" {
			acted++
		}
	}
	return acted*2 >= len(segments)
}

// connectorTemplateRatio returns the share of non-empty source_texts that open
// with a known template connector, plus one sample for the error message.
func connectorTemplateRatio(segments []scriptpkg.ScriptSegment) (float64, string) {
	total, hits, sample := 0, 0, ""
	for _, seg := range segments {
		text := strings.TrimSpace(seg.SourceText)
		if text == "" {
			continue
		}
		total++
		if !matchesAny(text, templateConnectorPatterns) {
			continue
		}
		hits++
		if sample == "" {
			if end := strings.IndexByte(text, '.'); end > 0 {
				text = text[:end+1]
			}
			if len(text) > 90 {
				text = text[:90] + "…"
			}
			sample = text
		}
	}
	if total == 0 {
		return 0, ""
	}
	return float64(hits) / float64(total), sample
}

var incipitStopWords = map[string]struct{}{
	"il": {}, "lo": {}, "la": {}, "i": {}, "gli": {}, "le": {}, "un": {}, "una": {},
	"di": {}, "del": {}, "della": {}, "dei": {}, "delle": {}, "da": {}, "dal": {},
	"dalla": {}, "con": {}, "per": {}, "su": {}, "sul": {}, "sulla": {}, "nel": {},
	"nella": {}, "nei": {}, "nelle": {}, "che": {}, "e": {}, "ed": {}, "a": {},
	"al": {}, "alla": {}, "in": {}, "si": {}, "non": {}, "ma": {}, "come": {},
}

// repeatedIncipitInSegments is the stricter acceptance guard requested by
// QT-REG-01: six segments sharing their first five content words are almost
// never six different beats. It is deliberately not the only gate, because
// the 25/12 builders rotated connectors and their identical-prefix maximum
// was only three.
// AntiTemplateFindings is the single exported projection of the 2026-12-26
// gate. Both the generation validator (runtime) and payloadcheck (preflight,
// archive linter entry points) call it, so a payload cannot be accepted by one
// boundary and rejected by the other.
func AntiTemplateFindings(segments []scriptpkg.ScriptSegment, ref string) []string {
	// A compilation is a different editorial contract: its narration bridges
	// are intentionally imperative briefs between original-audio cutaways,
	// and the canonical compilation reference must keep linting clean.
	if isCompilationShape(segments) {
		return nil
	}
	var out []string
	if ratio, sample := connectorTemplateRatio(segments); ratio > maxConnectorTemplateRatio {
		out = append(out, fmt.Sprintf("%s: %.0f%% of script_params.segments start with a template connector (sample %q): rewrite each source_text as a story beat", ref, ratio*100, sample))
	}
	if incipit := repeatedIncipitInSegments(segments, 6); incipit != "" {
		out = append(out, fmt.Sprintf("%s: script_params.segments share the same first five content words %q in 6+ segments: rewrite the repeated beat", ref, incipit))
	}
	if segmentsDeclareAct(segments) {
		if ratio := attributionRatio(segments); ratio > maxAttributionRatio {
			out = append(out, fmt.Sprintf("%s: %.0f%% of acted segments attribute the clip (max %.0f%%): keep the source, drop the narration-by-attribution", ref, ratio*100, maxAttributionRatio*100))
		}
	}
	for i, seg := range segments {
		open, close := strings.Count(seg.SourceText, "«"), strings.Count(seg.SourceText, "»")
		if open != close {
			out = append(out, fmt.Sprintf("%s: script_params.segments[%d].source_text has %d opening and %d closing quotes: close every citation", ref, i, open, close))
			break
		}
	}
	// QS-02: raw ASR and topic echo are part of the same gate so preflight and
	// runtime validator cannot disagree about what is publishable text.
	out = append(out, RawASRFindings(segments, ref)...)
	out = append(out, GenericEpilogueFindings(segments, ref)...)
	return out
}

// RawASRFindings rejects ASR fillers, cut windows and topic echo in one place.
func RawASRFindings(segments []scriptpkg.ScriptSegment, ref string) []string {
	if isCompilationShape(segments) {
		return nil
	}
	var out []string
	for i, seg := range segments {
		text := strings.TrimSpace(seg.SourceText)
		if text == "" {
			continue
		}
		for _, p := range rawASRPatterns {
			if m := p.FindString(text); m != "" {
				code := "RAW_ASR_MARKER"
				if m == "…" || m == "..." {
					code = "RAW_ASR_TRUNCATION"
				}
				out = append(out, fmt.Sprintf("%s: %s script_params.segments[%d].source_text contains %q: rewrite as a complete sentence", ref, code, i, m))
				break
			}
		}
		if echo := topicEcho(seg.Topic, text); echo != "" {
			out = append(out, fmt.Sprintf("%s: RAW_ASR_DUPLICATE script_params.segments[%d] repeats its topic %q inside source_text", ref, i, echo))
		}
	}
	return out
}

// topicEcho returns the shared content prefix when a topic is copied back into
// the first clause of its own source_text. Short or generic topics are ignored.
func topicEcho(topic, source string) string {
	// Keep articles/prepositions: removing them would turn "aggiunto di Catania"
	// into "aggiunto catania" and miss the verbatim echo the builder creates.
	var words []string
	for _, w := range strings.Fields(strings.ToLower(topic)) {
		words = append(words, strings.Trim(w, ".,:;!?«»\"'()[]…"))
	}
	if len(words) < 3 {
		return ""
	}
	if len(words) > 6 {
		words = words[:6]
	}
	key := strings.Join(words, " ")
	if strings.Contains(strings.ToLower(source), key) {
		return key
	}
	return ""
}

// contentWords is the Go counterpart of Python informative_words() for the
// narrow topic-echo check (articles and digits carry no editorial meaning).
func contentWords(text string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(text)) {
		w = strings.Trim(w, ".,:;!?«»\"'()[]…")
		if len(w) <= 2 {
			continue
		}
		if _, stop := incipitStopWords[w]; stop {
			continue
		}
		numeric := true
		for _, r := range w {
			if r < '0' || r > '9' {
				numeric = false
				break
			}
		}
		if numeric {
			continue
		}
		out = append(out, w)
	}
	return out
}

func isCompilationShape(segments []scriptpkg.ScriptSegment) bool {
	cutaways, bridges := 0, 0
	for _, seg := range segments {
		if seg.NoVoiceover {
			cutaways++
			continue
		}
		if seg.MaxWords > 0 && seg.MaxWords <= 35 {
			bridges++
		}
	}
	return cutaways > 0 && bridges > 0
}

func repeatedIncipitInSegments(segments []scriptpkg.ScriptSegment, minSegments int) string {
	counts := make(map[string]int, len(segments))
	first := make(map[string]string, len(segments))
	for _, seg := range segments {
		words := strings.Fields(strings.ToLower(seg.SourceText))
		key := make([]string, 0, 5)
		for _, word := range words {
			w := strings.Trim(word, ".,:;!?«»\"'()[]")
			if len(w) <= 2 {
				continue
			}
			if _, stop := incipitStopWords[w]; stop {
				continue
			}
			numeric := true
			for _, r := range w {
				if r < '0' || r > '9' {
					numeric = false
					break
				}
			}
			if numeric {
				continue
			}
			key = append(key, w)
			if len(key) == 5 {
				break
			}
		}
		if len(key) < 4 {
			continue
		}
		k := strings.Join(key, " ")
		counts[k]++
		if _, ok := first[k]; !ok {
			first[k] = seg.ID
		}
	}
	for k, n := range counts {
		if n >= minSegments {
			return k + " (" + first[k] + ")"
		}
	}
	return ""
}

var policySentencePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:charge|allegation|report|arrest|booking|bond|verdict|conviction)\s+is\s+(?:not|never)\s+a\s+(?:verdict|conviction|fact|finding)\b`),
	regexp.MustCompile(`(?i)\b(?:attribute|distinguish|separate)\s+(?:each|every|the)\s+(?:claim|allegation|fact|opinion|interpretation)\b`),
	regexp.MustCompile(`(?i)\b(?:va|deve essere)\s+(?:mantenut[ao]|attribuit[ao])\b`),
	regexp.MustCompile(`(?i)\b(?:la narrazione|il testo|il racconto|the narration|the script|this segment)\s+(?:deve|must|should)\b`),
	regexp.MustCompile(`(?i)\b(?:fonti|evidence|sources)\s+(?:primaria|primarie|disponibili|available)\b`),
}

// QS-04: an epilogue that ends on a moral instead of a fact is the same class
// of defect as the 25/12 template openers. These patterns are mirrored from
// GENERIC_EPILOGUE in ops/scripts/longform_text_contract.py.
var genericEpiloguePattern = regexp.MustCompile(`(?i)\b(?:verificare sempre le fonti|fonti primarie|non credere|slogan|mente aperta|rigore sereno|pazienza costante|receipts|credibility|accountability)\b`)

var epilogueNumberPattern = regexp.MustCompile(`\b\d{1,4}\b`)

// GenericEpilogueFindings rejects moralising closings and epilogues with
// fewer than three verifiable dates/figures. Only segments explicitly marked
// as epilogues are checked, so ordinary narration is unaffected.
func GenericEpilogueFindings(segments []scriptpkg.ScriptSegment, ref string) []string {
	if isCompilationShape(segments) {
		return nil
	}
	var out []string
	for i, seg := range segments {
		if strings.TrimSpace(seg.Act) == "" ||
			!(strings.EqualFold(strings.TrimSpace(seg.Kind), "epilogue") ||
				strings.HasPrefix(seg.ID, "epilogo-") ||
				strings.HasPrefix(seg.Topic, "Final Epilogue")) {
			continue
		}
		text := strings.TrimSpace(seg.SourceText)
		if m := genericEpiloguePattern.FindString(text); m != "" {
			out = append(out, fmt.Sprintf("%s: GENERIC_EPILOGUE script_params.segments[%d] closes with generic moral %q", ref, i, m))
		}
		if n := len(epilogueNumberPattern.FindAllString(text, -1)); n < 3 {
			out = append(out, fmt.Sprintf("%s: GENERIC_EPILOGUE script_params.segments[%d] has %d verifiable dates/figures, need >=3", ref, i, n))
		}
	}
	return out
}

// maxMetaCommentaryRatio is the fraction of words a draft may spend on
// editorial policy before it is treated as an unpublishable meta paragraph.
const maxMetaCommentaryRatio = 0.20

// metaCommentaryRatio returns the fraction of words that belong to sentences
// flagged as editorial policy/meta-commentary. Empty text scores 0.
func metaCommentaryRatio(text string) float64 {
	total := len(strings.Fields(text))
	if total == 0 {
		return 0
	}
	var metaWords int
	for _, sentence := range splitMetaSentences(text) {
		if matchesAny(sentence, generatedMetaCommentaryPatterns) || matchesAny(sentence, policySentencePatterns) {
			metaWords += len(strings.Fields(sentence))
		}
	}
	return float64(metaWords) / float64(total)
}

// tooMuchMeta reports whether a draft still reads like editorial policy.
func tooMuchMeta(text string) bool { return metaCommentaryRatio(text) > maxMetaCommentaryRatio }

// maxRepeatedSentenceRatio is the fraction of verbatim-repeated sentences a
// draft may contain. Healthy narration scores 0; a padded epilogue repeats
// whole blocks and lands well above this bound.
const maxRepeatedSentenceRatio = 0.10

// repeatedSentenceRatio returns the fraction of sentences that repeat an
// earlier sentence verbatim (case/space-insensitive).
func repeatedSentenceRatio(text string) float64 {
	sentences := splitMetaSentences(text)
	if len(sentences) == 0 {
		return 0
	}
	seen := make(map[string]struct{}, len(sentences))
	var dup int
	for _, s := range sentences {
		key := strings.Join(strings.Fields(strings.ToLower(s)), " ")
		if len(key) < 25 {
			continue
		}
		if _, ok := seen[key]; ok {
			dup++
			continue
		}
		seen[key] = struct{}{}
	}
	return float64(dup) / float64(len(sentences))
}

// tooMuchRepetition reports whether a draft repeats itself like padded
// boilerplate.
func tooMuchRepetition(text string) bool {
	return repeatedSentenceRatio(text) > maxRepeatedSentenceRatio
}

// repeatedSentenceInSegment returns the first sentence (>= 40 chars) repeated
// inside one source_text, or "" when the text is clean. It catches the
// `epilogue_add * 2` style padding before the payload reaches the model.
func repeatedSentenceInSegment(text string) string {
	seen := make(map[string]struct{})
	for _, raw := range splitMetaSentences(text) {
		key := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
		if len(key) < 40 {
			continue
		}
		if _, ok := seen[key]; ok {
			return strings.TrimSpace(raw)
		}
		seen[key] = struct{}{}
	}
	return ""
}

// duplicatedSourceSentence returns the first sentence longer than 50 chars that
// appears verbatim in at least minSegments segment source_texts. A sentence
// shared by many segments is almost always padding boilerplate, not content.
func duplicatedSourceSentence(segments []scriptpkg.ScriptSegment, minSegments int) string {
	counts := make(map[string]int)
	first := make(map[string]string)
	for _, seg := range segments {
		seen := make(map[string]struct{})
		for _, raw := range splitMetaSentences(seg.SourceText) {
			key := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
			if len(key) < 50 {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			counts[key]++
			if _, ok := first[key]; !ok {
				first[key] = strings.TrimSpace(raw)
			}
		}
	}
	for key, n := range counts {
		if n >= minSegments {
			return first[key]
		}
	}
	return ""
}
