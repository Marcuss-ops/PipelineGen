// Package usecase — segment_meta_commentary.go: the deterministic filter that
// keeps editorial instructions out of the narration.
//
// Ticket 53 (Saviano epilogue): the 18 epilogue source_text entries were
// imperative briefs ("Chiarisci che...", "Non collocare...", "Scrivi circa 150
// parole."). The small model followed them literally and echoed them as prose
// ("La narrazione deve rimanere ancorata...", "Non si deve mai lanciare un
// nuovo gancio..."). Two deterministic filters close the loop regardless of
// the payload author:
//
//   - source briefs lose instruction sentences before they reach the prompt;
//   - generated prose loses sentences that talk about the narration itself.
//
// The filters are conservative: they match instruction/meta scaffolding, never
// a declarative fact. A filtered draft still has to pass the word-budget
// validation, so removing a meta sentence can only trigger the bounded repair
// loop — it can never publish a short paragraph silently.
package gencore

import (
	"regexp"
	"strings"
	"unicode"
)

// sourceInstructionSentencePatterns match a sentence whose grammar addresses
// the writer. They are anchored on the directive verb (or a specific negative
// imperative) instead of the word "non", because "Non esiste alcun video..."
// is a fact, not an instruction.
var sourceInstructionSentencePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*(scrivi|descrivi|chiarisci|spiega|presenta|ricostruisci|riassumi|elenca|attribuisci|distingui|evita|usa|mantieni|concentrati|riprendi|integra)\b`),
	regexp.MustCompile(`(?i)^\s*non\s+(inventare|aggiungere|attribuire|collocare|presentare|trasformare|riempire|lanciare|usare|ripetere|dimenticare|anticipare|svelare|sostituire)\b`),
	regexp.MustCompile(`(?i)\bscrivi\s+(?:circa\s+|almeno\s+)?\d+\s+parole\b`),
	regexp.MustCompile(`(?i)\b(?:la|il)\s+(?:narrazione|testo|racconto|video)\s+deve\b`),
	// Accented letters are not ASCII word characters, so a `\b` next to "è"
	// never matches in RE2. Anchor with whitespace instead.
	regexp.MustCompile(`(?i)(?:^|\s)è\s+(?:fondamentale|cruciale)(?:\s|$)`),
	regexp.MustCompile(`(?i)l['’]obiettivo\s+è(?:\s|$)`),
	regexp.MustCompile(`(?i)^\s*(write|describe|explain|present|reconstruct|summari[sz]e|list|attribute|distinguish|avoid|use|keep|focus)\b`),
	regexp.MustCompile(`(?i)^\s*(do not|don't|never)\b`),
	regexp.MustCompile(`(?i)\bclip description\b`),
	regexp.MustCompile(`(?i)\bwrite\s+(?:a|an|about)\b`),
	// QT-01: il boilerplate "metodo" che i builder longform del 22/12 hanno
	// appeso a ogni source_text. È dichiarativo, non imperativo, quindi i
	// pattern del ticket 53 non lo vedevano. Rimuoverlo prima del prompt evita
	// che un modello piccolo lo espanda in narrazione.
	regexp.MustCompile(`(?i)^\s*in questa parte è utile fermarsi\b`),
	regexp.MustCompile(`(?i)\buna dichiarazione va mantenuta nel suo contesto\b`),
	regexp.MustCompile(`(?i)\bun['’]interpretazione va attribuita a chi la propone\b`),
	regexp.MustCompile(`(?i)\bse due ricostruzioni divergono\b`),
	regexp.MustCompile(`(?i)\bcerchiamo invece quali elementi le distinguono\b`),
	regexp.MustCompile(`(?i)(?:^|\s)è\s+così\s+che\s+il\s+racconto\s+resta\s+comprensibile(?:\s|$)`),
	regexp.MustCompile(`(?i)\bogni conclusione deve quindi restare proporzionata\b`),
	regexp.MustCompile(`(?i)\ble clip aiutano a seguire le parole e le domande\b`),
	// I source_text whack100 (24 payload) portano istruzioni redazionali vere.
	regexp.MustCompile(`(?i)^\s*treat the clip as a limited source\b`),
	regexp.MustCompile(`(?i)^\s*compare this material with\b`),
	regexp.MustCompile(`(?i)^\s*develop the chapter topic using\b`),
	regexp.MustCompile(`(?i)\bfocus for this passage:\s*`),
	// QT-REG-01: i connettivi dei builder one-off del 25/12. Sono dichiarativi
	// ("Nel capitolo N, tratto da…"), non imperativi: i pattern del ticket 53
	// non li vedevano. Anchor a inizio frase; \b dopo una vocale accentata non
	// funziona in RE2, quindi quelle voci finiscono con (?:\s|$).
	regexp.MustCompile(`(?i)^\s*nel capitolo\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*con la sequenza\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*il passaggio\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*apriamo la sezione\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*proseguendo la ricostruzione\b`),
	regexp.MustCompile(`(?i)^\s*nella seconda met[àa](?:\s|$)`),
	regexp.MustCompile(`(?i)^\s*nel passaggio numero\s+\d+\b`),
	regexp.MustCompile(`(?i)^\s*passando alla seconda parte\b`),
	regexp.MustCompile(`(?i)^\s*ascoltiamo ora l['’]audio integrale\b`),
	regexp.MustCompile(`(?i)^\s*lasciamo scorrere la registrazione\b`),
	regexp.MustCompile(`(?i)\bnel merito:\s*`),
}

// generatedMetaCommentaryPatterns match prose that talks about the script
// instead of the story. Each pattern keeps the noun attached to the modal or
// meta frame, so a factual "le ricostruzioni di Saviano" survives while the
// manual sentence "Le ricostruzioni devono basarsi su fatti accertati" is
// removed.
var generatedMetaCommentaryPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bla\s+narrazione\s+(?:deve|resta|non\s+deve|è)\b`),
	regexp.MustCompile(`(?i)\ble\s+ricostruzioni\s+devono\b`),
	regexp.MustCompile(`(?i)\bnon\s+si\s+deve\s+mai\b`),
	regexp.MustCompile(`(?i)(?:^|\s)è\s+(?:fondamentale|cruciale)(?:\s|$)`),
	regexp.MustCompile(`(?i)\bcirca\s+\d+\s+parole\b`),
	regexp.MustCompile(`(?i)\bgancio\s+narrativo\b`),
	regexp.MustCompile(`(?i)l['’]obiettivo\s+(?:è|di\s+questa\s+chiusura)(?:\s|$)`),
	regexp.MustCompile(`(?i)\bquest[ao]\s+(?:testo|narrazione|paragrafo)\b`),
	regexp.MustCompile(`(?i)\bil\s+testo\s+(?:deve|resta|non\s+deve)\b`),
	regexp.MustCompile(`(?i)\bthe\s+narration\s+(?:must|should)\b`),
	regexp.MustCompile(`(?i)\bthis\s+(?:segment|narration)\s+(?:must|should)\b`),
	regexp.MustCompile(`(?i)\bdo\s+not\s+mention\s+(?:the\s+)?(?:instructions|prompt)\b`),
	// QT-02: disclaimer normativi generati dal modello quando il brief o la
	// guideline chiedono "attribuzione"/"incertezza". Sono policy, non storia.
	regexp.MustCompile(`(?i)\bthe job is simple\b`),
	regexp.MustCompile(`(?i)\bstart with the sequence not the thumbnail\b`),
	regexp.MustCompile(`(?i)\bkeep the (?:names|timeline) straight\b`),
	regexp.MustCompile(`(?i)\bthis breakdown treats\b`),
	regexp.MustCompile(`(?i)\bwe will keep the question mark visible\b`),
	regexp.MustCompile(`(?i)\bthat makes the story slower to tell\b`),
	regexp.MustCompile(`(?i)\bkeep the claims attributed to the people making them\b`),
	regexp.MustCompile(`(?i)\bseparate what the clips actually show from what commentators infer\b`),
	regexp.MustCompile(`(?i)\ba (?:booking|charge|arrest) is not a verdict\b`),
	regexp.MustCompile(`(?i)\bthis distinction matters to everyone\b`),
	regexp.MustCompile(`(?i)\bthat distinction is everything\s*[.!]`),
	regexp.MustCompile(`(?i)\bun['’]interpretazione deve essere chiaramente attribuita\b`),
	regexp.MustCompile(`(?i)\buna dichiarazione deve rimanere saldamente ancorata\b`),
	regexp.MustCompile(`(?i)\bqualsiasi interpretazione deve essere attribuita\b`),
	regexp.MustCompile(`(?i)(?:^|\s)è\s+necessario\s+analizzare\s+attentamente\s+i\s+termini(?:\s|$)`),
	regexp.MustCompile(`(?i)\bogni affermazione deve essere mantenuta nel suo contesto\b`),
	regexp.MustCompile(`(?i)\bse un passaggio emerge solo in forma indiretta\b`),
	// QT-REG-01: frasi che parlano del mezzo (ascolto/clip/registrazione)
	// invece del fatto. Vengono rimosse dal draft insieme alle policy QT-02.
	regexp.MustCompile(`(?i)^\s*ascoltiamo (?:ora )?(?:integralmente )?(?:la|il|questo)\b`),
	regexp.MustCompile(`(?i)^\s*lasciamo (?:spazio|scorrere)\b`),
	regexp.MustCompile(`(?i)^\s*diamo parola al contributo\b`),
	regexp.MustCompile(`(?i)^\s*passiamo subito all['’]ascolto\b`),
	regexp.MustCompile(`(?i)^\s*riascoltiamo\b`),
	regexp.MustCompile(`(?i)\bvale la pena ascoltare\b`),
	regexp.MustCompile(`(?i)\bil cuore dell['’]estratto\b`),
}

// stripSourceInstructionSentences removes directive sentences from a model
// -facing source brief. It is idempotent and returns the input unchanged when
// no sentence matches.
func stripSourceInstructionSentences(text string) string {
	return stripSentencesMatching(text, sourceInstructionSentencePatterns)
}

// stripGeneratedMetaCommentary removes meta-commentary sentences from a model
// draft before word-budget validation.
func stripGeneratedMetaCommentary(text string) string {
	return stripSentencesMatching(text, generatedMetaCommentaryPatterns)
}

func stripSentencesMatching(text string, patterns []*regexp.Regexp) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	sentences := splitMetaSentences(text)
	kept := make([]string, 0, len(sentences))
	changed := false
	for _, sentence := range sentences {
		if strings.TrimSpace(sentence) == "" {
			continue
		}
		if matchesAny(sentence, patterns) {
			changed = true
			continue
		}
		kept = append(kept, sentence)
	}
	if !changed {
		return text
	}
	return strings.Join(strings.Fields(strings.Join(kept, " ")), " ")
}

func matchesAny(sentence string, patterns []*regexp.Regexp) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(sentence) {
			return true
		}
	}
	return false
}

// splitMetaSentences splits on sentence-final punctuation followed by
// whitespace, keeping the punctuation and any closing quote. RE2 has no
// lookbehind, so the scan is explicit.
func splitMetaSentences(text string) []string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return nil
	}
	out := make([]string, 0, 8)
	start := 0
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '.', '!', '?':
		default:
			continue
		}
		j := i + 1
		for j < len(runes) && strings.ContainsRune("\"»”’)", runes[j]) {
			j++
		}
		if j < len(runes) && !unicode.IsSpace(runes[j]) {
			continue
		}
		out = append(out, strings.TrimSpace(string(runes[start:j])))
		start = j
		i = j - 1
	}
	if start < len(runes) {
		out = append(out, strings.TrimSpace(string(runes[start:])))
	}
	return out
}
