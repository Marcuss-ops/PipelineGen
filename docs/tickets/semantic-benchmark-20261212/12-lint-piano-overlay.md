# 12 — Nessun lint del piano overlay compilato: gli errori di layout si vedono solo nel video

**Stato:** CHIUSO (codice) — l'esecuzione live del final job resta da fare
**Priorità:** P1 (ogni errore di layout costa un render completo per essere scoperto)
**Componente:** `internal/capabilities/scripts/overlayplan/`, chiamata nel runner dopo la compilazione del piano
**Riferimento:** `refactored` @ `059cb69aa`

## 1. Sintomo

Il piano overlay viene compilato e poi renderizzato. Tra i due passi non esiste alcun
controllo delle invarianti di layout: non c'è `plan_lint`.

```bash
grep -rln "plan_lint\|PlanLint" --include=*.go --include=*.sh .
# nessun risultato
```

L'audit esistente (`overlayplan/overlay_audit.go`) verifica **promesse di contenuto**:
concordanza entità, immagini primarie/opzionali, conteggi della pipeline
(`buildOverlayAuditEntityImages`, `buildOverlayAuditSceneImageTraces`). Non verifica:

- dove sta una card sullo schermo;
- quanto dura;
- se il testo entra nella durata;
- se una famiglia SFX ha almeno un asset;
- se due card si sovrappongono o violano il cooldown.

Alcune invarianti esistono come parametri ma non come controlli: `GapCooldownMS` è
trasportato fino all'envelope (`overlay_plan_v2_envelope.go:138`), nessuno verifica che il
piano lo rispetti. L'intro hook imposta `"position": "center"` in modo fisso
(`fixed_intro_hook.go:83`) e nessun controllo impedisce che tutte le card finiscano nello
stesso punto.

## 2. Perché è un ticket e non una preferenza

Un difetto di layout costa: compilazione + materializzazione + render (minuti), più la
revisione umana del video. Un lint sul piano compilato costa millisecondi e gira in CI.
È inoltre l'unico modo per impedire che una regressione di planner arrivi in produzione
senza accorgersene: il job resta verde, il video è sbagliato.

## 3. Soluzione, per filo e per segno

### Passo A — invarianti, definite una volta

Nuovo file `internal/capabilities/scripts/overlayplan/plan_lint.go`:

```go
type LintIssue struct {
    Code     string // POSITION_SATURATED, CARD_TOO_SHORT, TEXT_OVERFLOW, ...
    ItemID   string
    SceneID  string
    Severity string // error | warning
    Detail   string
}

func LintOverlayPlan(plan *capmodel.OverlayPlan, policy LintPolicy) []LintIssue
```

Invarianti minime (tutte misurabili su `plan.Items`, senza render):

1. **POSITION_SATURATED** — più del 60% delle card della stessa classe (entità, frase,
   immagine) usa la stessa posizione in un video di ≥5 card. Solo `error` se la soglia è
   superata in **tutte** le scene.
2. **CARD_TOO_SHORT** — durata < 1.0 s per una card con testo. `warning` tra 1.0 e 1.2 s.
   Una card più corta del tempo di lettura non si legge.
3. **TEXT_OVERFLOW** — `runes / durata` sopra la soglia di lettura (default 22 caratteri
   al secondo per una card, 15 per un sottotitolo). È il controllo che intercetta le
   frasi da 15–29 parole compilate su una card.
4. **PHRASE_TEMPLATE_MISMATCH** — un template `short-phrase-*` applicato a un testo con
   più di N parole (default 8). Il template dichiara una lunghezza; il testo deve
   rispettarla.
5. **SFX_FAMILY_EMPTY** — una cue SFX con famiglia o pool senza asset risolvibili.
   `error`: il render non può rispettare il piano e produrrà un silenzio non voluto.
6. **GAP_VIOLATION** — due item non raggruppati più vicini di `GapCooldownMS`.
7. **OVERLAP** — due card sovrapposte oltre il 30% del tempo, se non dichiarate nello
   stesso gruppo.
8. **ZERO_ITEMS_WITH_REQUESTS** — il piano non contiene item mentre il payload chiede
   overlay: `error` (è il caso "scene rifiutate silenziosamente" visto dal lato visuale).

La policy è un valore con default, non costanti sparse: `LintPolicy{MaxPositionShare:
0.6, MinCardSeconds: 1.0, MaxCharsPerSecond: 22, MaxShortPhraseWords: 8, MaxOverlapShare:
0.3}`.

### Passo B — invocazione e comportamento

1. Nel runner, subito dopo `compileResultOverlayPlan` e **prima** della
   materializzazione: `issues := LintOverlayPlan(plan, policy)`.
2. Se esiste un `error`: job `FAILED` con codice `OVERLAY_PLAN_LINT` e i primi 10 issue nel
   messaggio; il piano e gli issue vanno in `result.json` e nella contact sheet.
3. Se esistono solo `warning`: job prosegue, warning in `report.json`, contatore
   `overlay_lint_warnings{code}`.
4. Il lint non deve mai modificare il piano: è un gate, non un correttore.

### Passo C — origine, non solo sintomo

Ogni issue porta `ItemID`, `SceneID` e, quando esiste, l'`IntentID` dell'audit. Il lint
serve a correggere il planner, non a nascondere la card difettosa: nessuna rimozione
automatica degli item.

### Passo D — test

1. `TestLintFlagsSaturatedPosition`: 10 card, 9 a `center`, 5 scene → `POSITION_SATURATED`.
2. `TestLintFlagsShortCard`: card da 0.7 s → `CARD_TOO_SHORT` con `ItemID`.
3. `TestLintFlagsOverflowingText`: 25 parole su 2 s → `TEXT_OVERFLOW`.
4. `TestLintFlagsShortPhraseTemplateOnLongText`.
5. `TestLintFlagsEmptySFXFamily`.
6. `TestLintFlagsGapAndOverlapViolations`.
7. `TestLintDoesNotMutatePlan`: piano identico prima/dopo (deep equal).
8. Un piano reale di un job certificato (ticket 10) deve passare senza `error`: serve a
   tarare le soglie, non ad allentarle.

### Passo E — dove finisce il risultato

- `result.json`: `overlay_lint: {errors, warnings, codes}`;
- `contact-sheet.html` (ticket 10): colonna "lint" per item;
- `/metrics`: `overlay_lint_errors_total{code}`.

## 4. Criteri di accettazione

1. `grep -rln plan_lint` trova il nuovo modulo e almeno un test.
2. Un piano con 5 card `center` su 5 e testo lungo non arriva al render.
3. Un piano corretto passa con zero `error`.
4. Il lint costa meno di 50 ms su un piano da 100 item (misurare, non stimare).

## 5. Rischi

- Soglie troppo strette bloccano produzioni legittime (una card corta voluta). Per questo
  le soglie sono policy configurabile e i casi dubbi sono `warning`, non `error`.
- Il lint non sostituisce la revisione umana: verifica la forma, non il significato di
  un'immagine.

## 6. Dipendenze

- Ticket 10: il runner che invoca il lint è quello generalizzato.
- Ticket 07: la pulizia dei concetti visivi riduce gli item e rende le soglie di
  posizione più significative.

## Stato di avanzamento

- `internal/capabilities/overlays/planlint/plan_lint.go`: 8 codici, `LintPolicy` con `WarnOnly` e `OverflowErrorFactor`.
- Il compile nel runner riporta warning; il gate bloccante è `finaljob.FinalJobOverlayLint`, chiamato da `FinalJobPreRenderPreflight` prima di ogni download o render.
- Test: `go test ./internal/capabilities/overlays/planlint` e la suite `./internal/capabilities/scripts` (resta rossa solo la suite `vidrush`, già rossa prima di queste modifiche).
