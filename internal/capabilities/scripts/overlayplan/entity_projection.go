// Package scriptgeneration — entity_projection.go owns the deterministic
// projection of the incremental VidRush enrichment results onto the durable
// result's typed entity aggregate (persons / places / concepts), the legacy
// compatibility projection derived from it, the SINGLE derivation of an
// annotation entity's identity, and the entity-image overlay composition
// (grouping nearby portraits into composites of up to five items with per-layer
// certified motions).
//
// The durable runner consumes these helpers after the final barrier so a
// SUCCEEDED run exposes the entities its extraction backend actually produced —
// the same typed buckets the batch flow projects into Artifacts.Entities — and
// so every downstream join (overlay intent, entity-card media index, semantic
// render bundle) resolves an entity's identity through ONE function instead of
// re-deriving it from a display name.
package overlayplan

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	capabilityentities "github.com/Marcuss-ops/PipelineGen/internal/capabilities/entities"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/entitytype"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const minUnlinkedPersonSceneOccurrences = 3

// recurringEditorialPersonNames admits document-local PERSON candidates only
// when the extractor independently names them in several scenes. This keeps
// a strong, repeated person candidate usable for image search without
// promoting a one-off NER mistake (often a program or organization) into a
// global person identity.
func recurringEditorialPersonNames(segments []scriptpkg.VidRushSegmentResult) map[string]struct{} {
	scenesByName := make(map[string]map[string]struct{})
	for _, seg := range segments {
		for _, entity := range seg.Insights.Entities {
			if !entitytype.Is(entity.Type, entitytype.Person) || !entity.EditorialDecision || !entity.VisualAdmission {
				continue
			}
			status := strings.ToLower(strings.TrimSpace(entity.LinkStatus))
			if status != "unlinked" && status != "ambiguous" {
				continue
			}
			name := entitySurfaceKey(entity.EditorialSurface)
			if name == "" {
				name = entitySurfaceKey(entity.Value)
			}
			if name == "" {
				continue
			}
			sceneID := strings.TrimSpace(seg.SceneID)
			if sceneID == "" {
				sceneID = "position:" + strconv.Itoa(seg.Position)
			}
			if scenesByName[name] == nil {
				scenesByName[name] = make(map[string]struct{})
			}
			scenesByName[name][sceneID] = struct{}{}
		}
	}
	accepted := make(map[string]struct{})
	for name, scenes := range scenesByName {
		if len(scenes) >= minUnlinkedPersonSceneOccurrences {
			accepted[name] = struct{}{}
		}
	}
	return accepted
}

// RecurringEditorialPersonNames exposes the cross-scene admission evidence to
// the concurrent overlay-prepare branch, which projects scene annotations
// before the final result projection runs.
func RecurringEditorialPersonNames(segments []scriptpkg.VidRushSegmentResult) map[string]struct{} {
	return recurringEditorialPersonNames(segments)
}

func entitySurfaceKey(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

// AggregateEntityResult merges the fenced per-scene VidRush segment results
// into one canonical EntityResult. Classification is deterministic and matches
// the legacy batch projection: PERSON → persons; LOCATION/PLACE/COUNTRY/CITY →
// places; every other type → concepts. Repeated mentions collapse onto one row
// per canonical (type, value), and a surname-only PERSON mention resolves onto
// the grounded full name of its segment. Returns nil when no segment produced
// any entity (or no segments were passed), so the durable surface omits the
// block instead of exposing an empty aggregate.
func AggregateEntityResult(segments []scriptpkg.VidRushSegmentResult) *scriptpkg.EntityResult {
	agg := &scriptpkg.EntityResult{}
	recurringPeople := recurringEditorialPersonNames(segments)
	seenPhrases := make(map[string]struct{})
	seenWords := make(map[string]struct{})
	seenPersons := make(map[string]int)
	seenPlaces := make(map[string]int)
	seenConcepts := make(map[string]int)
	// addEntity keeps ONE row per canonical (type, value). A repeated mention
	// is not a second entity: the strongest score wins and the row keeps its
	// first position, so the aggregate stays deterministic across arrival
	// order.
	addEntity := func(bucket *[]scriptpkg.Entity, seen map[string]int, entity scriptpkg.Entity) {
		key := entitytype.Fold(entity.Type) + "\x00" + strings.ToLower(entity.Value)
		if index, exists := seen[key]; exists {
			if entity.Score > (*bucket)[index].Score {
				(*bucket)[index] = entity
			}
			return
		}
		seen[key] = len(*bucket)
		*bucket = append(*bucket, entity)
	}
	for _, seg := range segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			text = seg.SourceText
		}
		for _, phrase := range seg.Insights.ImportantPhrases {
			phrase = normalizeImportantPhrase(text, phrase)
			key := strings.ToLower(phrase)
			if phrase != "" {
				if _, exists := seenPhrases[key]; !exists {
					seenPhrases[key] = struct{}{}
					agg.ImportantPhrases = append(agg.ImportantPhrases, phrase)
				}
			}
		}
		for _, word := range seg.Insights.ImportantWords {
			word = strings.TrimSpace(word)
			key := strings.ToLower(word)
			if word != "" {
				if _, exists := seenWords[key]; !exists {
					seenWords[key] = struct{}{}
					agg.ImportantWords = append(agg.ImportantWords, word)
				}
			}
		}
		for _, ent := range seg.Insights.Entities {
			value := strings.TrimSpace(ent.Value)
			if value == "" {
				continue
			}
			if entitytype.Is(ent.Type, entitytype.Person) {
				if strings.EqualFold(strings.TrimSpace(ent.LinkStatus), "unlinked") || strings.EqualFold(strings.TrimSpace(ent.LinkStatus), "ambiguous") {
					if _, recurring := recurringPeople[entitySurfaceKey(value)]; !recurring || !ent.EditorialDecision || !ent.VisualAdmission {
						continue
					}
				}
				// One identity per person: a surname-only mention that this
				// segment resolves to a grounded full name collapses onto it,
				// exactly like the annotation projection.
				value = ExpandPersonName(text, value)
			}
			entity := scriptpkg.Entity{Value: value, Type: ent.Type, Score: float32(ent.Confidence)}
			switch {
			case entitytype.Is(ent.Type, entitytype.Person):
				addEntity(&agg.Persons, seenPersons, entity)
			case entitytype.Is(ent.Type, entitytype.Place):
				addEntity(&agg.Places, seenPlaces, entity)
			default:
				addEntity(&agg.Concepts, seenConcepts, entity)
			}
		}
	}
	// Cross-segment pass: a scene that says only "Stasi" cannot resolve the
	// surname inside its own text, so the aggregate must match it against the
	// unique grounded full name elsewhere in the run.
	agg.Persons = unifySurnameOnlyPersons(agg.Persons)
	agg.Concepts = canonicalizeDateConcepts(agg.Concepts)
	if len(agg.Persons)+len(agg.Places)+len(agg.Concepts)+
		len(agg.ImportantPhrases)+len(agg.ImportantWords) == 0 {
		return nil
	}
	return agg
}

// unifySurnameOnlyPersons collapses a surname-only PERSON onto the unique
// grounded full name that ends with that surname anywhere in the run. It
// recognizes a two-token surname when the first token is a known surname
// particle (for example "De Filippi"). With zero or multiple full-name
// candidates the surface stays untouched.
func unifySurnameOnlyPersons(persons []scriptpkg.Entity) []scriptpkg.Entity {
	fullBySurname := make(map[string]map[string]string)
	for _, person := range persons {
		fields := strings.Fields(strings.TrimSpace(person.Value))
		if len(fields) < 2 || surnameOnlyName(fields) {
			continue
		}
		full := strings.Join(fields, " ")
		for _, surname := range personSurnameKeys(fields) {
			if fullBySurname[surname] == nil {
				fullBySurname[surname] = make(map[string]string)
			}
			fullBySurname[surname][strings.ToLower(full)] = full
		}
	}
	out := make([]scriptpkg.Entity, 0, len(persons))
	seen := make(map[string]int, len(persons))
	for _, person := range persons {
		fields := strings.Fields(strings.TrimSpace(person.Value))
		if surnameOnlyName(fields) {
			if names := fullBySurname[normalizedPersonSuffix(fields)]; len(names) == 1 {
				for _, full := range names {
					person.Value = full
				}
			}
		}
		key := strings.ToLower(strings.TrimSpace(person.Value))
		if index, exists := seen[key]; exists {
			if person.Score > out[index].Score {
				out[index].Score = person.Score
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, person)
	}
	return out
}

var surnameParticles = map[string]struct{}{
	"da": {}, "de": {}, "del": {}, "della": {}, "di": {}, "dos": {}, "du": {},
	"la": {}, "le": {}, "van": {}, "von": {},
}

func surnameOnlyName(fields []string) bool {
	if len(fields) == 1 {
		return true
	}
	if len(fields) != 2 {
		return false
	}
	_, ok := surnameParticles[normalizePersonToken(fields[0])]
	return ok
}

func normalizedPersonSuffix(fields []string) string {
	if len(fields) == 0 {
		return ""
	}
	if len(fields) == 2 && surnameOnlyName(fields) {
		return normalizePersonToken(fields[0]) + " " + normalizePersonToken(fields[1])
	}
	return normalizePersonToken(fields[len(fields)-1])
}

func personSurnameKeys(fields []string) []string {
	if len(fields) < 2 {
		return nil
	}
	last := normalizePersonToken(fields[len(fields)-1])
	if last == "" {
		return nil
	}
	keys := []string{last}
	if len(fields) >= 2 {
		particle := normalizePersonToken(fields[len(fields)-2])
		if _, ok := surnameParticles[particle]; ok {
			keys = append(keys, particle+" "+last)
		}
	}
	return keys
}

// dateMonthNumbers is the calendar vocabulary of the projection: month names
// for every language the pipeline emits (it, en, fr, es, de, pt). Calendar
// months are fixed data, not language policy: keeping them here lets a French
// or German date surface collapse onto its full form exactly like an Italian
// one, instead of being an opaque DATE row that the overlay repeats verbatim.
// No name maps to two different months across these languages.
var dateMonthNumbers = map[string]int{
	// January
	"gennaio": 1, "january": 1, "janvier": 1, "enero": 1, "januar": 1, "janeiro": 1,
	// February
	"febbraio": 2, "february": 2, "février": 2, "fevrier": 2, "febrero": 2,
	"februar": 2, "fevereiro": 2,
	// March
	"marzo": 3, "march": 3, "mars": 3, "märz": 3, "maerz": 3, "março": 3, "marco": 3,
	// April
	"aprile": 4, "april": 4, "avril": 4, "abril": 4,
	// May
	"maggio": 5, "may": 5, "mai": 5, "mayo": 5, "maio": 5,
	// June
	"giugno": 6, "june": 6, "juin": 6, "junio": 6, "juni": 6, "junho": 6,
	// July
	"luglio": 7, "july": 7, "juillet": 7, "julio": 7, "juli": 7, "julho": 7,
	// August
	"agosto": 8, "august": 8, "août": 8, "aout": 8,
	// September
	"settembre": 9, "september": 9, "septembre": 9, "septiembre": 9, "setembro": 9,
	// October
	"ottobre": 10, "october": 10, "octobre": 10, "octubre": 10, "oktober": 10, "outubro": 10,
	// November
	"novembre": 11, "november": 11, "noviembre": 11, "novembro": 11,
	// December
	"dicembre": 12, "december": 12, "décembre": 12, "decembre": 12, "diciembre": 12,
	"dezember": 12, "dezembro": 12,
}

type parsedDateSurface struct {
	Day, Month, Year int
	Surface          string
}

// parseDateSurface recognizes the date surfaces the extractor emits in any of
// the pipeline languages: day month year, day month, month year and a bare
// four-digit year. Anything else stays an opaque DATE rather than being
// guessed, so an unrecognized surface never loses information.
func parseDateSurface(value string) (parsedDateSurface, bool) {
	surface := strings.TrimSpace(value)
	fields := strings.Fields(strings.ToLower(strings.Trim(surface, ".,;:")))
	parsed := parsedDateSurface{Surface: surface}
	number := func(token string) (int, bool) {
		n, err := strconv.Atoi(token)
		return n, err == nil
	}
	switch len(fields) {
	case 1:
		if year, ok := number(fields[0]); ok && year >= 1000 && year <= 2100 {
			parsed.Year = year
			return parsed, true
		}
	case 2:
		if day, ok := number(fields[0]); ok {
			month, ok := dateMonthNumbers[fields[1]]
			if !ok || day < 1 || day > maxCalendarMonthDay(month) {
				return parsedDateSurface{}, false
			}
			parsed.Day, parsed.Month = day, month
			return parsed, true
		}
		if month, ok := dateMonthNumbers[fields[0]]; ok {
			year, ok := number(fields[1])
			if !ok || year < 1000 || year > 2100 {
				return parsedDateSurface{}, false
			}
			parsed.Month, parsed.Year = month, year
			return parsed, true
		}
	case 3:
		day, ok := number(fields[0])
		if !ok {
			return parsedDateSurface{}, false
		}
		month, ok := dateMonthNumbers[fields[1]]
		if !ok {
			return parsedDateSurface{}, false
		}
		year, ok := number(fields[2])
		if !ok || day < 1 || year < 1000 || year > 2100 || !validCalendarDate(year, month, day) {
			return parsedDateSurface{}, false
		}
		parsed.Day, parsed.Month, parsed.Year = day, month, year
		return parsed, true
	}
	return parsedDateSurface{}, false
}

func maxCalendarMonthDay(month int) int {
	if month == 2 {
		return 29
	}
	if month == 4 || month == 6 || month == 9 || month == 11 {
		return 30
	}
	return 31
}

func validCalendarDate(year, month, day int) bool {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	value := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return value.Year() == year && int(value.Month()) == month && value.Day() == day
}

// longestValidDateSurface strips adjacent verbs or conjunctions accidentally
// included by entity extraction while preserving the longest contiguous date
// value. It never supplies missing precision: “26 settembre serve” becomes
// “26 settembre”, not a guessed year.
func longestValidDateSurface(value string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 {
		return "", false
	}
	// A full date with an explicit but impossible calendar day is rejected as
	// one fact; do not silently downgrade “29 febbraio 2023” to a partial date.
	for start := 0; start+2 < len(fields); start++ {
		candidate := strings.Join(fields[start:start+3], " ")
		parts := strings.Fields(strings.ToLower(strings.Trim(candidate, ".,;:")))
		if len(parts) == 3 {
			day, dayErr := strconv.Atoi(parts[0])
			month, monthOK := dateMonthNumbers[parts[1]]
			year, yearErr := strconv.Atoi(parts[2])
			if dayErr == nil && monthOK && yearErr == nil && year >= 1000 && year <= 2100 && !validCalendarDate(year, month, day) {
				return "", false
			}
		}
	}
	var best parsedDateSurface
	bestWidth := 0
	for width := 1; width <= 3 && width <= len(fields); width++ {
		for start := 0; start+width <= len(fields); start++ {
			candidate := strings.Join(fields[start:start+width], " ")
			parsed, ok := parseDateSurface(candidate)
			if ok && width > bestWidth {
				best, bestWidth = parsed, width
			}
		}
	}
	if bestWidth == 0 {
		return "", false
	}
	return best.Surface, true
}

// canonicalizeDateConcepts maps partial DATE surfaces onto the unique full
// date that contains them and drops a partial when the match is ambiguous or
// absent. A bare year remains a distinct display unit. This is the aggregate
// cleanup for the 22-row DATE list: six full dates plus five years, instead of
// the same facts repeated as day/month fragments.
func canonicalizeDateConcepts(concepts []scriptpkg.Entity) []scriptpkg.Entity {
	type normalizedDate struct {
		concept scriptpkg.Entity
		parsed  parsedDateSurface
		isDate  bool
		valid   bool
	}
	normalized := make([]normalizedDate, 0, len(concepts))
	fullDates := make([]parsedDateSurface, 0, len(concepts))
	for _, concept := range concepts {
		if !strings.EqualFold(concept.Type, "DATE") {
			normalized = append(normalized, normalizedDate{concept: concept})
			continue
		}
		canonical, valid := longestValidDateSurface(concept.Value)
		if !valid {
			normalized = append(normalized, normalizedDate{isDate: true, valid: false})
			continue
		}
		concept.Value = canonical
		parsed, ok := parseDateSurface(canonical)
		normalized = append(normalized, normalizedDate{concept: concept, parsed: parsed, isDate: true, valid: ok})
		if ok && parsed.Day > 0 && parsed.Month > 0 && parsed.Year > 0 {
			fullDates = append(fullDates, parsed)
		}
	}

	out := make([]scriptpkg.Entity, 0, len(concepts))
	seen := make(map[string]int, len(concepts))
	for _, item := range normalized {
		concept := item.concept
		if item.isDate {
			if !item.valid {
				continue
			}
			parsed := item.parsed
			switch {
			case parsed.Day > 0 && parsed.Month > 0 && parsed.Year == 0:
				if canonical, found, ambiguous := matchingFullDate(fullDates, parsed.Day, parsed.Month, 0); ambiguous {
					continue
				} else if found {
					concept.Value = canonical
				}
			case parsed.Day == 0 && parsed.Month > 0 && parsed.Year > 0:
				if canonical, found, ambiguous := matchingFullDate(fullDates, 0, parsed.Month, parsed.Year); ambiguous {
					continue
				} else if found {
					concept.Value = canonical
				}
			}
		}
		key := entitytype.Fold(concept.Type) + "\x00" + strings.ToLower(concept.Value)
		if index, exists := seen[key]; exists {
			if concept.Score > out[index].Score {
				out[index].Score = concept.Score
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, concept)
	}
	return out
}

func matchingFullDate(dates []parsedDateSurface, day, month, year int) (surface string, found, ambiguous bool) {
	for _, date := range dates {
		if (day == 0 || date.Day == day) && (month == 0 || date.Month == month) && (year == 0 || date.Year == year) {
			if found && surface != date.Surface {
				return "", false, true
			}
			surface, found = date.Surface, true
		}
	}
	return surface, found, false
}

// normalizeImportantPhrase repairs the two selector artefacts that reached the
// durable surface: a lowercase sentence start and a phrase that begins in the
// middle of its sentence ("rinvio significa…"). It prepends at most two words
// from the sentence start and capitalizes the first rune; the result remains a
// verbatim span of the source text.
func normalizeImportantPhrase(text, phrase string) string {
	phrase = strings.TrimSpace(phrase)
	if phrase == "" {
		return ""
	}
	span, ok := findEntitySpan(text, phrase)
	if !ok {
		return capitalizeFirstRune(phrase)
	}
	runes := []rune(text)
	sentenceStart := 0
scan:
	for i := span.StartRune - 1; i >= 0; i-- {
		switch runes[i] {
		case '.', '!', '?', '\n':
			sentenceStart = i + 1
			break scan
		}
	}
	candidate := span.Text
	if prefix := strings.TrimSpace(string(runes[sentenceStart:span.StartRune])); prefix != "" {
		words := strings.Fields(prefix)
		if len(words) <= 2 {
			candidate = strings.Join(words, " ") + " " + span.Text
		}
	}
	return capitalizeFirstRune(candidate)
}

func capitalizeFirstRune(value string) string {
	runes := []rune(value)
	if len(runes) == 0 {
		return value
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// DropSurnameOnlyAnnotationDuplicates removes a surname-only PERSON annotation
// when exactly one grounded multi-token PERSON in the run ends with that
// surname. Two-token surnames beginning with a recognized particle are also
// treated as surname-only. The full name is already spoken and annotated
// elsewhere; keeping the shorter copy would mint a second identity and an
// extra entity card. With zero or multiple candidate full names it is kept.
func DropSurnameOnlyAnnotationDuplicates(annotations map[int]*scriptpkg.SceneAnnotations) {
	fullBySurname := make(map[string]map[string]struct{})
	for _, ann := range annotations {
		if ann == nil {
			continue
		}
		for _, entity := range ann.PrimaryEntities {
			if !strings.EqualFold(entity.Type, "PERSON") {
				continue
			}
			name := strings.TrimSpace(entity.CanonicalName)
			if name == "" {
				name = strings.TrimSpace(entity.Text)
			}
			fields := strings.Fields(name)
			if len(fields) < 2 || surnameOnlyName(fields) {
				continue
			}
			for _, surname := range personSurnameKeys(fields) {
				if fullBySurname[surname] == nil {
					fullBySurname[surname] = make(map[string]struct{})
				}
				fullBySurname[surname][strings.ToLower(strings.Join(fields, " "))] = struct{}{}
			}
		}
	}
	for _, ann := range annotations {
		if ann == nil {
			continue
		}
		kept := ann.PrimaryEntities[:0]
		for _, entity := range ann.PrimaryEntities {
			if strings.EqualFold(entity.Type, "PERSON") {
				name := strings.TrimSpace(entity.CanonicalName)
				if name == "" {
					name = strings.TrimSpace(entity.Text)
				}
				fields := strings.Fields(name)
				if surnameOnlyName(fields) {
					if names := fullBySurname[normalizedPersonSuffix(fields)]; len(names) == 1 {
						continue
					}
				}
			}
			kept = append(kept, entity)
		}
		// Keep the annotation object even when the dropped surname was its only
		// entity: downstream geocoding uses the scene annotation as its carrier
		// and must still be able to add a place from the same text.
		ann.PrimaryEntities = kept
	}
}

// DropSurnameOnlyAnnotationDuplicatesForLanguage applies the run-wide
// unambiguous surname rule to one language's scene annotations. It changes
// entity candidates only; the authored scene text and spoken timing remain
// untouched. Keeping this at the annotation boundary makes the entity
// timeline, portrait lookup and BrainRust request consume the same identity
// set instead of letting a later surname-only card reappear in another lane.
func DropSurnameOnlyAnnotationDuplicatesForLanguage(scenes []contract.Scene, language, sourceLanguage contract.Language) {
	annotations := make(map[int]*scriptpkg.SceneAnnotations, len(scenes))
	for index := range scenes {
		scene := &scenes[index]
		if language == sourceLanguage || (sourceLanguage == "" && language == "") {
			if scene.Annotations != nil {
				annotations[index] = scene.Annotations
			}
			continue
		}
		if localized := scene.LocalizedAnnotations[language]; localized != nil {
			annotations[index] = localized
		}
	}
	DropSurnameOnlyAnnotationDuplicates(annotations)
}

// ProjectEntityCompatibility restores the legacy wire surfaces consumed by
// existing E2E clients while keeping EntityResult and VidRush segment results
// as the only semantic sources of truth.
func ProjectEntityCompatibility(result *contract.GenerateResult, segments []scriptpkg.VidRushSegmentResult) {
	if result == nil {
		return
	}
	if len(segments) > 0 {
		result.Segments = append([]scriptpkg.VidRushSegmentResult(nil), segments...)
	}
	if result.Entities != nil {
		result.Artifacts = &contract.GenerateArtifacts{Entities: result.Entities}
	}
}

// AnnotationCanonicalEntityID returns the canonical, readable identity
// ("person:floyd-mayweather", "gpe:los-angeles") of one annotation entity.
//
// Precedence — use BrainRust's linked ID when available, otherwise the stable
// local derivation from (type, canonical name) in capabilities/entities.
//
// Empty only when the annotation carries no usable (type, name); a caller must
// then treat the entity as identity-less rather than mint an id itself. Every
// consumer that needs the canonical id (overlay intent, entity card media
// index, semantic render bundle) joins through this one function.
func AnnotationCanonicalEntityID(entity scriptpkg.AnnotatedEntity) string {
	if id := strings.TrimSpace(entity.CanonicalEntityID); id != "" {
		return id
	}
	return capabilityentities.CanonicalEntityID(entity.Type, entity.CanonicalName)
}

// annotationStableEntityID returns the content-addressed machine identity
// ("ent_<16 hex>") of one annotation entity — the id the canonical entity
// timeline stamps on every occurrence and the render plane keys plan items by.
// It is derived through the same single owner as AnnotationCanonicalEntityID,
// so the annotation surface, the overlay intent and the plan item always agree
// WITHOUT any consumer comparing display names.
func annotationStableEntityID(entity scriptpkg.AnnotatedEntity) string {
	return capabilityentities.StableEntityID(entity.Type, entity.CanonicalName)
}
