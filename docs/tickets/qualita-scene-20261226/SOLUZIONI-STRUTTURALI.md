# Soluzioni strutturali — wave QS 2026-12-26

**Stato:** PROGETTO ATTUATO IN REPOSITORY — il documento resta la fonte della progettazione; lo stato effettivo è in §“Stato di attuazione” in fondo e in [VERIFICA.md](VERIFICA.md).
**Metodo:** ogni difetto è ricondotto a una catena causa→file→funzione→gate→test. I numeri sono in [VERIFICA.md](VERIFICA.md); i job e i payload coinvolti sono nei [ticket](00-INDEX.md).

## Architettura della correzione (SSOT a 4 livelli)

| Livello | File | Responsabilità |
|---|---|---|
| 1. Contratto editoriale | `ops/scripts/longform_text_contract.py` | Una sola Implementazione di `normalize_topic`, `clean_asr_beat`, `safe_quote`, `act_beat`, `validate_source_text`. Nessun builder deve più costruire `source_text` con `format()` di frasi fisse. |
| 2. Builder di job | `ops/jobs/*/build_payloads.py` | Tabelle editoriali (`ACTS`, `angle_notes`, `epilogue_facts`) e chiamata al contratto. Niente `OPENERS/CLOSERS`, niente `clean_snippet()` sul trascritto. |
| 3. Gate di ammissione | `internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`, `generation_validator.go`, `payloadcheck/payloadcheck.go` | Stesse regole in Go, applicate a generazione, preflight e lint. Un payload non può essere accettato da un boundary e rifiutato dall'altro. |
| 4. Prompt del modello | `internal/capabilities/scripts/usecase/gencore/engine_prompt.go` | Etichettare il trascritto come prova e dare contesto d'atto, così il modello non «espande» il difetto. |

Regola trasversale: **non si aumenta il numero di clip né la durata** per compensare la qualità. Al contrario, si riducono i bridge vuoti (QS-03) e si accorciano gli epiloghi (QS-04); il tempo liberato resta alle clip originali.

---

## QS-01 — Eliminare le formule e bloccarne la riintroduzione

### Causa (fattuale)

- `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py:165-210` definisce `OPENERS_20` (20 frasi con `{n}/{src}/{topic}`) e `:188-209` `CLOSERS_20` (20 frasi con `{n}`). `build_commentary()` a `:291` non le usa più, ma esse restano nel file e sono il modello copiato dai nuovi builder.
- `ops/jobs/malanga_5ep_20261225/build_payloads.py:181` `OPENERS`, `:190` `CLOSERS`, `:241` `OPENERS_20`, `:287` `CLOSERS_20`: quattro liste, tutte non chiamate da `build_commentary()` a `:333`.
- I 15 job misurati mostrano ancora l'effetto di quelle liste: Mafia `nella seconda metà del percorso l'intervento` ×18/ep; Malanga `passando alla seconda parte dell'approfondimento su` ×18/ep; Garlasco `apriamo la sezione con un contributo` ×4–5/ep.

### File 1 — `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`

1. Cancellare i blocchi `OPENERS_20` (r.165) e `CLOSERS_20` (r.188) e la funzione `clean_snippet()` (r.211, che verrà sostituita da QS-02).
2. Aggiungere subito dopo `EPISODES` la tabella editoriale, una per episodio:

```python
ACTS = {
    "mafia_v8_ep01": [
        {
            "title": "Il voto del 20 ottobre 2022",
            "claim": "La fiducia al Governo Meloni arriva nello stesso giorno in cui Scarpinato attacca i legami del partito di maggioranza.",
            "turn": "La polemica non resta uno scontro tra clericali e laici: diventa una questione di tenuta dell'alleanza di governo.",
            "stakes": "Capire se la nomina Scarpinato sia stata una scelta tecnica o un prezzo politico.",
        },
        # ... 3–5 atti per episodio, mai 38 capitoli piatti
    ],
}
```

3. `build_commentary()` passa da «formula + clip» a «atto + counterexample», chiamando il contratto QS-02/03:

```python
from longform_text_contract import act_beat, clean_asr_beat, safe_quote

def build_commentary(idx, clip, ep):
    act = ACTS[ep["num"]][idx // 8]                 # 8 clip max per atto
    facts = clean_asr_beat(
        f"{act['claim']} {clip.get('summary') or clip['name']}.",
        fallback=act["title"],
    )
    quote = safe_quote(clip.get("transcript", ""))
    return act_beat(facts, act["turn"], act["stakes"], quote)
```

Il punto chiave non è la forma esatta della funzione: è che **non esiste più una frase con `{n}`** da cui partire.

### File 2 — `ops/jobs/malanga_5ep_20261225/build_payloads.py`

1. Cancellare `OPENERS`, `CLOSERS`, `OPENERS_20`, `CLOSERS_20` (r.181, 190, 241, 287).
2. Riutilizzare `angle_notes` (già presente, 5 voci per episodio, r.50+) come tabella degli atti: ognuna delle tuple `(titolo, sviluppo)` diventa un atto con `claim/turn/stakes`. Non serve inventare nuova struttura.
3. `build_commentary()` (r.333) usa `angle_notes[idx // 8]` invece di `ep["angle_notes"][idx % len(...)]` (oggi % 5: il quinto angolo torna ogni 5 clip e produce il giro di frasi ×18).

### File 3 — `ops/scripts/longform_text_contract.py`

Aggiungere i pattern storici mancanti a `TEMPLATE_CONNECTORS` (r.12) — sono già presenti `nel capitolo`, `nella seconda metà`, `passando alla seconda parte`, `ascoltiamo ora`; mancano però le formule di chiusura che il gate oggi non vede:

```python
re.compile(r"(?i)^\s*ascoltiamo integralmente il contributo\b"),
re.compile(r"(?i)^\s*per inserirlo nel quadro finale\b"),
re.compile(r"(?i)^\s*qui il nucleo riguarda questo punto\b"),
re.compile(r"(?i)^\s*lasciamo spazio alla registrazione\b"),
re.compile(r"(?i)^\s*diamo parola al contributo\b"),
```

Speculare la stessa lista in `templateConnectorPatterns` (`script_quality_gate.go:22`). Il test di mirrored-list (già presente in `ops/tools/tests/test_build_longform_story_payload.py`) va esteso ai nuovi pattern: se una lista ha un pattern che l'altra non ha, il test deve fallire.

### File 4 — test e CI

- `ops/tools/tests/test_build_longform_story_payload.py`: parametrizzare i 6 nuovi pattern + i 14 incipit misurati nei job; asserire `connector_ratio == 1.0` su quei fixture e `0.0` sugli epiloghi puliti.
- `internal/capabilities/scripts/usecase/gencore/anti_template_gate_test.go`: aggiungere gli stessi 14 incipit come golden del gate Go.
- Nuovo `scripts/ci/check-payload-templates.sh`: `grep -R` sui `*.generate.json` di `ops/jobs/*20261225/payloads` per le vecchie formule; deve uscire 1 se ne trova (oggi i 10 payload rigenerati passano, i 5 Garlasco no: il gate serve proprio a bloccarli alla prossima rigenerazione).

### Rischio / barriera

Le bridge di compilation con `no_voiceover` + bridge 15–35 parole restano esenti (`isCompilationShape`, `script_quality_gate.go:136`): il reference `compilation-reference-20261204.json` continua a lintare pulito. Non rimuovere quella eccezione.

---

## QS-02 — ASR grezzo fuori dalla narrazione

### Causa (fattuale)

- `clean_snippet()` (mafia r.211, malanga r.198) tronca a `max_len` con `+ "..."`: è l'origine diretta dei 180/240 e 127/230 segmenti con `…` nei payload rigenerati.
- `build_commentary()` mafia r.295-298: `detail = clean_snippet(summary) or clean_snippet(source_title); facts = title + detail`; malanga r.337-341: `detail = summary else transcript`. Quando `summary` è vuoto (caso reale in `malanga/clip_pool.json`, prima riga) il narration segment prende l'ASR.
- `normalize_topic()` (`longform_text_contract.py:74`) a sua volta taglia a 95 caratteri con `…`: per questo `topic` e primo periodo di `source_text` sono quasi identici (177/240 e 162/230 casi).
- `safe_quote()` (`:94`) chiude le virgolette ma non impedisce che la citazione sia un frammento con «Eh, dunque…» o una frase senza verbo; `validate_source_text()` (`:130`) controlla solo connettivi, virgolette e `...` ASCII, non `…` Unicode né ASR marker.

### File 1 — `ops/scripts/longform_text_contract.py` (SSOT del testo)

Aggiungere dopo `informative_words()`:

```python
ASR_MARKERS = re.compile(
    r"(?i)\b(?:eh|ehm|allora|vabbè|vabbe|dunque|guarda|no,?\s+ma|boh)\b"
)
CUT_VERB = re.compile(
    r"(?i)\b(?:mand|dic|ven|fatt|avr|sarr|concl|risul|dett|esser|star|andar)\.?$"
)

def complete_sentences(text: str) -> list[str]:
    raw = re.sub(r"\s+", " ", str(text or "")).strip()
    return [s.strip() for s in re.split(r"(?<=[.!?])\s+", raw) if s.strip()]

def clean_asr_beat(raw: str, fallback: str) -> str:
    """One complete, speakable sentence. Never a cut ASR window."""
    for sentence in complete_sentences(raw):
        if ASR_MARKERS.search(sentence) or CUT_VERB.search(sentence):
            continue
        if len(informative_words(sentence)) < 4:
            continue
        return sentence
    return str(fallback or "il punto decisivo").strip()

def dedupe_topic(topic: str, body: str) -> str:
    key = topic.casefold().strip(" .,:;…«»")
    if key and body.casefold().startswith(key[:60]):
        return body[len(topic):].lstrip(" .,:;") or body
    return body
```

Modificare:

- `normalize_topic()` (r.74): al posto di `topic[:95] + "…"`, scegliere `complete_sentences(text)[0]`; se nessuna frase è completa, usare `fallback`. Nessun `…` in uscita.
- `safe_quote()` (r.94): scartare candidati con `ASR_MARKERS`, richiedere ≥6 parole informative e finire con `.`/`?`/`!`; se il testo sorgente era troncato (`…` o nessun punto finale), restituire `""` — meglio nessuna citazione che una citazione rotta.
- `beat_text()` (r.115): applicare `dedupe_topic(facts, ...)` prima di comporre e non aggiungere mai l'attribuzione automatica (vedi QS-03).
- `validate_source_text()` (r.130): aggiungere

```python
if "…" in text or re.search(r"(?<!\.)\.\.\.(?!\.)", text):
    errs.append(f"{label} has a truncated ASR window; use a complete sentence")
if ASR_MARKERS.search(text):
    errs.append(f"{label} contains a raw ASR filler ({ASR_MARKERS.search(text).group(0)})")
if re.search(r":\s+[A-ZÀ-È]", text):
    errs.append(f"{label} pastes ASR punctuation after a colon")
```

### File 2 — builder Mafia e Malanga

- Sostituire `clean_snippet()` con `clean_asr_beat()` (le firme cambiano: `max_len` sparisce).
- In `build_commentary()`, il `detail` **non può mai** venire da `clip["transcript"]`; solo da `summary`, `name` o `angle_notes`. Il trascritto passa esclusivamente a `safe_quote()`.
- Se `summary == ""` e `name` è una stringa troncata, il beat usa `act["claim"]` e salta la citazione: mezza frase in meno, non un errore in più.

### File 3 — `internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`

Aggiungere vicino a `AntiTemplateFindings` (r.112):

```go
var rawASRPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:eh|ehm|allora|vabbè|vabbe|dunque|boh)\b`),
	regexp.MustCompile(`:\s+[A-ZÀ-È]`),
	regexp.MustCompile(`…`),
	regexp.MustCompile(`\.{3}`),
}

func RawASRFindings(segments []scriptpkg.ScriptSegment, ref string) []string {
	if isCompilationShape(segments) {
		return nil
	}
	var out []string
	for i, seg := range segments {
		for _, p := range rawASRPatterns {
			if m := p.FindString(seg.SourceText); m != "" {
				out = append(out, fmt.Sprintf("%s: script_params.segments[%d].source_text contains raw ASR marker %q: rewrite as a complete sentence", ref, i, m))
				break
			}
		}
		words := strings.Fields(strings.ToLower(seg.Topic))
		if len(words) > 6 { words = words[:6] }
		topic := strings.Trim(strings.Join(words, " "), " .,:;…")
		if topic != "" && strings.Contains(strings.ToLower(seg.SourceText), topic) {
			out = append(out, fmt.Sprintf("%s: script_params.segments[%d] repeats its topic inside source_text", ref, i))
		}
	}
	return out
}
```

Chiamare `RawASRFindings` **dentro** `AntiTemplateFindings` in fondo alla funzione, così generation validator (`generation_validator.go:261`) e payloadcheck (`payloadcheck/payloadcheck.go:84`) ereditano la regola senza due wiring distinti.

### File 4 — `engine_prompt.go`

A `buildSegmentBody()` (r.262), dove oggi stampa `Source text:` (r.308), distinguere la provenienza:

```go
b.WriteString("\nAUDIO EVIDENCE (quoted transcript, do NOT repeat verbatim):\n")
b.WriteString(segmentSource)
b.WriteString("\nNARRATION RULE: state the fact in your own words, then explain why it changes the story. Never echo the transcript's filler or its cut ending.")
```

`cleanSegmentSourceText()` (r.64) continua a rimuovere le istruzioni legacy; non deve rimuovere i marcatori ASR (il compito è del gate a monte e del prompt qui).

### File 5 — test

- `ops/tools/tests/test_build_longform_story_payload.py`: test `test_clean_asr_beat_drops_filler_and_cut_verbs`, `test_normalize_topic_never_emits_ellipsis`, `test_safe_quote_rejects_unfinished_window`; fixture dai 6 esempi reali del ticket QS-02.
- `internal/capabilities/scripts/usecase/gencore/anti_template_gate_test.go`: `TestRawASRFindings` con i 6 esempi reali + caso `topic echo`.
- `internal/capabilities/scripts/payloadcheck/anti_template_test.go`: preflight rifiuta un payload con «Allora ascoltate bene perch adesso mand…».

### Acceptance

Come da ticket [QS-02](QS-02-raw-asr-nel-voiceover.md): 0 `…`, 0 marcatori ASR, 0 topic echo sui 10 payload rigenerati, gate globale e test verdi.

---

## QS-03 — Dall'annuncio alla struttura in atti

### Causa (fattuale)

- `beat_text()` (`longform_text_contract.py:115`) compone sempre `facts + quote + attribution`: nei payload rigenerati `Lo racconta` compare in 190/240 segmenti Mafia e 189/230 Malanga.
- I builder scelgono 38 capitoli + 4 intro: `pick_episode_clips(target_chapters=38)` (mafia r.223) e `target_count=38` (malanga r.218). La durata è ottenuta con il numero di annunci, non con un arco.
- Ogni segmento è presentato al modello in isolation (`engine_prompt.go:262`): non c'è il contesto dell'atto precedente.
- Il riferimento positivo è `king_azoulay_downfall_20261225/build_payloads.py`: tabella `CHAPTERS` con 20 voci scritte a mano (r.49), ognuna con evento + conseguenza + giudizio, e TTR 0,444 / rep4 0,2%.

### File 1 — `ops/scripts/longform_text_contract.py`

Aggiungere il costrutto `act_beat()` accanto a `beat_text()` e la sua validazione:

```python
ACT_MAX_CLIPS = 12
BRIDGE_MIN_WORDS, BRIDGE_MAX_WORDS = 12, 25

def act_beat(facts: str, turn: str, stakes: str, quote: str = "") -> str:
    """CONTESTO -> CONFLITTO -> CONSEGUENZA, in una sola frase/para leggibile."""
    parts = [clean_asr_beat(facts, turn), clean_asr_beat(turn, stakes),
             clean_asr_beat(stakes, "")]
    body = " ".join(p for p in dict.fromkeys(parts) if p)
    citation = safe_quote(quote)
    return (body + " " + citation).strip()
```

`validate_beats()` (r.148) acquisisce:

```python
if len({b.get("act") for b in beats}) < 3:
    errs.append("story needs at least 3 acts")
for act, n in collections.Counter(b.get("act") for b in beats).items():
    if n > ACT_MAX_CLIPS:
        errs.append(f"act {act} has {n} clips; max {ACT_MAX_CLIPS}")
for b in beats:
    n = len(b.get("source_text","").split())
    if b.get("kind") == "bridge" and not (BRIDGE_MIN_WORDS <= n <= BRIDGE_MAX_WORDS):
        errs.append(f"bridge must be {BRIDGE_MIN_WORDS}-{BRIDGE_MAX_WORDS} words")
```

### File 2 — builder Mafia e Malanga

- Costruire `ACTS` come in QS-01 (3–5 atti per episodio), con campi `title/claim/turn/stakes`.
- `build_episode()` assegna `segment["act"] = act["title"]` e `segment["kind"] = "narration" | "bridge"`; i bridge sono 1 ogni 8 clip e contengono solo il raccordo tra due atti, non l'annuncio della clip successiva.
- Eliminare l'attribuzione automatica `Lo racconta {ch}.`: il canale può comparire al massimo una volta ogni 6 segmenti e solo quando l'attribuzione è necessaria per distinguere due fonti in conflitto.
- `max_words` resta legato alla durata della clip (serve al timing), ma il testo prodotto è `act_beat()`, non `facts + quote + attribution`.

### File 3 — `internal/capabilities/scripts/usecase/gencore/engine_prompt.go`

In `buildSegmentBody()` (r.262), prima del `Source text:`:

```go
if s.Act != "" {
	fmt.Fprintf(&b, "\nACT: %s", s.Act)
	if s.PrevAct != "" {
		fmt.Fprintf(&b, "\nPREVIOUS ACT (do not repeat its conclusion): %s", s.PrevAct)
	}
	if s.NextAct != "" {
		fmt.Fprintf(&b, "\nNEXT ACT (leave a question open for it): %s", s.NextAct)
	}
}
```

`Act`, `PrevAct`, `NextAct` non esistono oggi in `ScriptSegment`: vanno aggiunti come campi opzionali in `internal/kernel/script/script_spec.go:18`, con `json:"act,omitempty"`, `json:"prev_act,omitempty"`, `json:"next_act,omitempty"`, e propagati dal plan builder (`internal/capabilities/scripts/generation/plan_builder.go`) quando costruisce i `ResolvedGenerationPlan`. Il payload dei nuovi builder li porta; i payload storici senza questi campi restano validi (il gate QS-03 vale solo per i nuovi).

### File 4 — `internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`

Aggiungere:

```go
var attributionPattern = regexp.MustCompile(`(?i)\b(?:lo racconta|riporta|secondo|according to|reports)\b`)

const maxAttributionRatio = 1.0 / 6.0

func attributionRatio(segments []scriptpkg.ScriptSegment) float64 {
	total, hits := 0, 0
	for _, s := range segments {
		if s.NoVoiceover || strings.TrimSpace(s.SourceText) == "" {
			continue
		}
		total++
		if attributionPattern.MatchString(s.SourceText) {
			hits++
		}
	}
	if total == 0 { return 0 }
	return float64(hits) / float64(total)
}
```

Chiamata da `AntiTemplateFindings` solo quando almeno metà dei segmenti porta `Act` (altrimenti i payload storici verrebbero respinti per una struttura che non dichiarano). Lo storico resta coperto dai ticket, non dal gate retroattivo.

### File 5 — test

- `ops/tools/tests/test_act_structure.py` (nuovo): 3+ atti, ≤12 clip/atto, bridge 12–25 parole, attribution ratio ≤1/6, almeno 1 numero/atto.
- `internal/capabilities/scripts/usecase/gencore/engine_prompt_test.go`: verifica che `ACT:`/`PREVIOUS ACT:`/`NEXT ACT:` compaiano nel prompt quando i campi sono presenti e non compaiano quando mancano.
- Pilota: rigenerare `mafia_v8_ep01` e misurare TTR/rep4 con lo script di [VERIFICA.md](VERIFICA.md); target TTR ≥0,40 e rep4 ≤0,10.

### Acceptance

Come da ticket [QS-03](QS-03-narrazione-senza-valore.md). Nota: il target TTR/rep4 è una misura di confronto, non una garanzia; se il pilota non la raggiunge, il difetto è nel contenuto degli atti (troppo simili), non nella forma del gate — riscrivere gli atti, non allentare la soglia.

---

## QS-04 — Epiloghi con fatti, non con massime

### Causa (fattuale)

- `epilogue_paragraphs` nei builder sono 8–10 paragrafi da ~120 parole: soddisfano il vincolo 500–800 parole (`qa_word_budget.go:196`) ma contengono 0 numeri in Malanga e King, e 6 massime letterali in `malanga_ep05`.
- `policySentencePatterns` (`script_quality_gate.go:200`) copre le frasi policy dei corpi, ma l'epilogo non ha un gate dedicato alla concretezza.
- `repeatedSentenceRatio()` (`:234`) rileva solo la ripetizione letterale: tre paragrafi diversi con la stessa morale passano.

### File 1 — builder (Mafia, Malanga, King)

Sostituire ogni `epilogue_paragraphs` con tre voci esplicite:

```python
EPILOGUE_FACTS = {
    "malanga_ep05": {
        "state": "Le tesi di Malanga circolano ancora soprattutto in conferenze e podcast; nessuna delle affermazioni sui campi quantistici è stata pubblicata su riviste revisionate.",
        "change": "Nel 2025-2026 il dibattito pubblico si è spostato sulle piattaforme video; gli interventi critici chiedono definizioni falsificabili.",
        "watch": "Nei prossimi mesi il punto da osservare è se le riviste di psicologia e fisica pubblicheranno protocolli replicabili, non se crescano le visualizzazioni.",
    },
}
```

Regole: 350–500 parole totali; ogni campo deve contenere almeno una data/cifra verificabile; le affermazioni su «cosa succede oggi» devono richiamare un fatto già comparso nel corpo. I paragrafi vengono poi uniti in `source_text` degli segmenti `kind=epilogue` senza ripetere il riassunto del corpo.

### File 2 — `ops/scripts/longform_text_contract.py`

```python
GENERIC_EPILOGUE = re.compile(
    r"(?i)\b(?:verificare sempre le fonti|fonti primarie|non credere|slogan|"
    r"mente aperta|rigore sereno|pazienza costante|receipts|credibility|"
    r"accountability)\b"
)

def validate_epilogue(paragraphs: list[str]) -> list[str]:
    text = " ".join(paragraphs)
    errs = []
    if not (350 <= len(text.split()) <= 500):
        errs.append("epilogue must be 350-500 words")
    nums = len(re.findall(r"\b\d{4}\b|\b\d+[.,]\d+\b", text))
    if nums < 3:
        errs.append(f"epilogue has only {nums} verifiable numbers/dates; need >=3")
    if m := GENERIC_EPILOGUE.search(text):
        errs.append(f"epilogue contains generic moral '{m.group(0)}'")
    return errs
```

Chiamata da ogni builder prima di scrivere il payload (e da `validate()` del builder canonico per gli epiloghi generati).

### File 3 — Go gate

- `script_quality_gate.go`: `genericEpiloguePattern` + `GenericEpilogueFindings(segments)` applicato ai segmenti con `Kind == "epilogue"` o `ID` che inizia con `epilogo-`; rifiuta massime e `<3` numeri/date.
- `qa_word_budget.go:196`: affiancare al controllo 500–800 parole un controllo di concretezza sullo stesso blocco. Durante la migrazione i due limiti coesistono: il payload pilota dichiara esplicitamente `epilogue_target_words: 450` e usa il nuovo limite; dopo la migrazione dei 14 job il vecchio limite viene rimosso in una ticket separato.
- `generation_validator.go`: aggiungere `GenericEpilogueFindings` alla lista dei findings di `validateScriptSegmentShape`, dopo `AntiTemplateFindings` (r.261).

### File 4 — test e doc

- `ops/tools/tests/test_epilogue_contract.py`: 3 massime reali dai job vanno rifiutate; 1 epilogo con 4 date passa.
- `internal/capabilities/scripts/usecase/gencore/anti_template_gate_test.go`: `TestGenericEpilogueFindings`.
- `docs/operations/script-generate-payload-schema.md`: sezione «Epilogo: 350–500 parole, ≥3 fatti datati, 0 massime».

### Acceptance

Come da ticket [QS-04](QS-04-epiloghi-generici.md). In particolare `nums/100w ≥ 0,3` è un *target misurato*: se un epilogo ha 3 date in 400 parole (0,75) passa; se ne ha 3 in 1.200 parole (0,25) no.

---

## QS-05 — Overlay semantici, solo dove ci sono fatti

### Causa (fattuale)

- I builder dichiarano un `DISABLED` globale (`king.../build_payloads.py:18`, equivalente nelle serie IT): 100% delle categorie spente in tutti i 15 job.
- Il contratto `editorial_composition.v1` supporta già date, metriche e citazioni ([EDITORIAL-COMPOSITION](../EDITORIAL-COMPOSITION-WAVE.md) ED-12/ED-15): la limitazione è nel payload, non nel renderer.

### File 1 — `ops/scripts/longform_text_contract.py`

```python
def overlay_for_beat(beat: dict) -> dict:
    """Turn on only the categories the beat can actually substantiate."""
    out = {k: "disabled" for k in OVERLAY_CATEGORIES}
    text = " ".join(filter(None, [beat.get("facts",""), beat.get("quote","")]))
    if re.search(r"\b\d{4}\b|\b\d+[.,]\d+\b", text):
        out["numbers"] = "enabled"
    if "«" in text and "»" in text:
        out["quotes"] = "enabled"
    if beat.get("person"):
        out["titles"] = "enabled"
    return out
```

`OVERLAY_CATEGORIES` è la lista delle 10 chiavi usate oggi in `DISABLED`. La funzione è chiamata dai builder quando costruiscono ogni segmento; il blocco `DISABLED` globale viene cancellato.

### File 2 — builder

- Mafia/Malanga/King: sostituire `"overlay_categories": dict(DISABLED)` con `"overlay_categories": overlay_for_beat(beat)`.
- Garlasco: rigenerare i payload dal nuovo generatore (oggi assente: vedi blocco in [QT-REG](../qualita-testi-20261226/00-INDEX.md)) usando la stessa funzione; non toccare a mano i 5 payload storici.

### File 3 — Go validator

In `internal/capabilities/scripts/usecase/gencore/generation_validator.go`, dentro `validateScriptSegmentShape()` (r.199):

```go
if seg.OverlayCategories[scriptpkg.OverlayCategoryNumbers] == scriptpkg.ToggleEnabled &&
	!containsNumber(seg.SourceText) {
	d = append(d, fmt.Sprintf("%s: segment %q enables numbers overlay without a date/metric in source_text", ref, seg.ID))
}
if containsNumber(seg.SourceText) && hasActEvidence(seg) &&
	seg.OverlayCategories[scriptpkg.OverlayCategoryNumbers] == "" {
	d = append(d, fmt.Sprintf("%s: segment %q has a verifiable date but leaves numbers overlay unspecified", ref, seg.ID))
}
```

Il secondo controllo è un **warn** nei payload storici (nessun `act`) e un **error** solo nei nuovi payload con `act`: così non si respingono i 14 job già consegnati.

### File 4 — test e doc

- `ops/tools/tests/test_overlay_for_beat.py`: caso con data→`numbers`, citazione→`quotes`, nessun fatto→tutto `disabled`.
- `internal/capabilities/scripts/usecase/gencore/generation_validator_media_plan_test.go` (o nuovo file): overlay attivo senza numero → errore.
- `docs/operations/editorial-composition-groups.md`: aggiungere la regola «overlay derivato dal beat, default `disabled` solo se non c'è evidenza».

### Acceptance

Come da ticket [QS-05](QS-05-overlay-disabilitati.md): su un pilota almeno 1 `numbers`, 1 `quotes`, 1 `titles`; nessun overlay introduce un fatto assente dal `source_text`; default conservativo altrove. Nessun giudizio di performance senza misura di render: prima di estendere a tutta la serie va ripetuto il confronto `render_seconds` con overlay spenti/accessi.

---

## Ordine di implementazione e chiusura wave

1. QS-02: pulire il testo (contract + gate + prompt) — è il prerequisite di tutto il resto.
2. QS-03: introdurre atti e bridge — cambia la forma dei payload, quindi va fatto subito dopo.
3. QS-04: epiloghi concreti — riutilizza `validate_source_text` e il gate.
4. QS-01: cancellare le costanti morte e aggiungere il CI grep (dopo che i builder nuovi sono stabili).
5. QS-05: overlay, solo dopo che numeri e citazioni sono verificabili.

Chiusura wave: 10 payload rigenerati + 1 pilota Mafia ep01 con metriche TTR/rep4/ASR/overlay pubblicate in `VERIFICA.md`, `go test ./... -count=1` verde, `pytest` builder verdi, `bash scripts/ci/check-tickets.sh docs/tickets/qualita-scene-20261226/00-INDEX.md` verde. I 15 job storici restano baseline; la qualità va dimostrata sul **nuovo** job, non riscrivendo lo storico.

---

## Stato di attuazione — 2026-12-26 (dopo il lavoro in repository)

| Ticket | Stato | Verifica |
|---|---|---|
| QS-01 | CHIUSO | `grep OPENERS/CLOSERS` = 0 nei tre builder; `bash scripts/ci/check-payload-templates.sh` verde |
| QS-02 | CHIUSO | 0 `…`, 0 marcatori ASR, 0 topic echo sui 11 payload; gate `RawASRFindings` attivo in preflight e generation validator |
| QS-03 | IMPLEMENTATO (target metrico parziale) | 4–5 atti, 3–4 bridge, `act/prev_act/next_act` nei segmenti e nel prompt; pilota TTR 0,313 / rep4 0,154: sotto il target 0,40 / 0,10 |
| QS-04 | CHIUSO | `validate_epilogue` + `GenericEpilogueFindings`; 0 massime, ≥3 numeri, 374–399 parole |
| QS-05 | CHIUSO | `overlay_for_beat` + validatore overlay/evidenza; `numbers/quotes/titles` attivi solo con fatto corrispondente nel `source_text` |

Il residuo QS-03 non è un difetto di wiring: richiede la riscrittura editoriale degli `ACT_ANGLES`/angle_notes, come nel riferimento King Azoulay che raggiunge il target con capitoli scritti a mano. Nessun service restart o sudo è stato usato.
