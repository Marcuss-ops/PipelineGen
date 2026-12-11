# 16 — Run longform 2026-12-09 (Saviano/Garlasco): otto difetti e rimedi passo per passo

**Data:** 2026-12-09
**Fonte:** `codex-session-01a25a75-df97-7d23-b0a0-68595288a7c1.md`
(40.246 righe), confrontata con il codice di `refactored/` a
**HEAD `ac5c0142c`**.
**Stato:** **APERTO — solo verifiche live.** I punti 1–8 sono implementati e
testati in questo checkout: build e test degli otto package sono verdi, e il
dettaglio delle prove in-repo è nel §15.1. Restano il deploy e le prove 1–7 del
§15, che richiedono Master 51, worker 57 o un LLM reale. Per i tre host (worker
57, Master 51, host 77) il runbook è nel ticket
[17](17-piano-multi-host-20261209.md).
**Regola di chiusura:** un punto si chiude solo con **commit + test eseguito +
output allegato** (SHA e comando). Un criterio non raggiungibile in questa
macchina resta non spuntato, con il motivo scritto accanto.

> **Nota sui numeri.** I tempi delle run (8m54s, 25m51s, 41m27s, ecc.) sono
> misure della trascrizione, non ri-eseguite qui. Le righe di codice citate sono
> state verificate su `ac5c0142c`; i numeri di riga possono scorrere dopo il
> primo fix, quindi ogni riferimento cita **funzione + file**, non solo `:N`.
>
> **Nota sul working tree.** Al momento della stesura il worktree contiene
> modifiche **non committate di un'altra sessione** sul predicato sottotitoli e
> sulla finestra clip (`internal/app/modules/media/preflight.go`,
> `internal/capabilities/scripts/media_preflight.go`,
> `internal/kernel/asset/detail/subtitle_source.go`,
> `internal/app/wiring/localizedrender/*`). Questo ticket non le tocca: le cita
> come punto di innesto per il P0-4 e presuppone che vengano committate prima
> del fix HTTP. Non fare `git checkout`/`stash` su quei file per “pulire”.

---

## 1. Quanto è costata la sessione

Per consegnare **3 longform da ~45 minuti** (`v10b`, `v8b`, `v9e`) la sessione
ha eseguito **17 run `script.generate`**: 14 fallite/cancellate, 3 riuscite.

| Run | Esito | Durata | Causa |
|---|---|---|---|
| v1 | FAILED | 8m27s | `TEXT_GENERATION_FAILED` seg 69/71: 69 < min 78 |
| v2 | FAILED | 25m25s | `LOCALIZED_RENDER_FAILED`: hook-ris-02 senza cue usabili |
| v3 | FAILED | 25m51s | `ENQUEUE_FAILED`: clip-only scene `epilogo-01` senza render certificato |
| v4 | FAILED | 10m33s | worker 57: `ffprobe exec: signal: killed` (già risolto, §6) |
| v5 | FAILED | 0m21s | `TEXT_GENERATION_FAILED` seg 0: 71 < min 72 |
| v6 | FAILED | 4m49s | seg 67/81: 70 < min 100 |
| v7 | FAILED | 4m46s | seg 53: 18 < min 20 |
| v8 | FAILED | 23m04s | `ENQUEUE_FAILED`: intro 14000ms → 17000ms |
| v9 | FAILED | 2m31s | seg 30: 52 < min 54 |
| v10 | FAILED | 11m45s | seg 71/90: 65 < min 70 |
| v9b | CANCELLED | 10m51s | 2 hook dichiarati 14000ms ma lunghi 48–55s |
| v9c | FAILED | 24m57s | asset `1b2c1272…` sparito durante GC (già risolto, §6) |
| v9d | FAILED | 7m32s | intro 57000ms → 58000ms (1s) |
| v10b / v8b / v9e | SUCCEEDED | 20m25s / 21m41s / 8m54s | 90 localized render ciascuno |

**Spreco misurato:** ~161 minuti di run fallite, più ~25 minuti di batch
ClipRender fallito/rilanciato e ~15 minuti di recovery manuale su v4 (scartato
per scanlines invisibili). **Oltre 3h20m** per un lavoro che, a payload pulito e
senza contesa, richiede **8m54s** (v9e).

**Lezione:** il costo non è il motore di render. È che **tre classi di errore
arrivano troppo tardi** (dopo generazione, TTS, 90 render) e **una classe di
errore uccide 90 scene per 1–5 parole**.

---

## 2. Mappa dei rimedi

| # | Problema | Priorità | Costo evitato | Ticket collegato |
|---|---|---|---|---|
| 1 | Word-count rigido + nessuna cache per segmento | **P0** | 6 run / ~33 min | — |
| 2 | Preflight non controlla la durata *corta* delle clip fisse | **P0** | 3 run / ~41 min | [11](11-duration-budget-shortfall.md) (solo runtime) |
| 3 | Preflight non rifiuta scene senza sorgente visuale | **P0** | 1 run / ~26 min | [06](06-preflight-falsi-verdi.md) |
| 4 | Preflight HTTP non usa il predicato sottotitoli del runner | **P0** | 1 run / ~25 min | [15](15-sottotitoli-senza-cue-falso-verde.md) |
| 5 | `destination.subfolder_name` accettato in object_store e fallito nel worker | P1 | 35 job falliti | — |
| 6 | Nessun limite ai longform concorrenti | P1 | run 8m54s → 20–25m | — |
| 7 | Effetti impercettibili accettati senza warning | P2 | rifacimento v4 | — |
| 8 | Attrito CLI/deploy (binari stale, transcript 404) | P2 | diagnosi fuorvianti | [08](08-release-tree-drift-ready-disco.md) |

**Ordine di esecuzione:** 1 → 4 → 3 → 2 → 5 → 6 → 8 → 7.
Motivo: 1 e 4 eliminano il maggior numero di run morte; 3 e 2 chiudono i falsi
verdi che costano l'intera pipeline; 5–8 sono igiene e concorrenza.

---

## 3. Correzioni all'analisi precedente (verificate su HEAD)

Tre affermazioni della prima analisi non reggono contro `ac5c0142c`. Vanno
corrette **prima** di scrivere patch, altrimenti si ripara il punto sbagliato.

1. **`budget.RequestedMin <= 0` non è la causa dei fallimenti word-count.**
   `ResolveWordBudget` (`internal/kernel/script/narration_contract.go`) imposta
   `RequestedMin = HardMin` quando `min_words` è assente, quindi è sempre > 0
   con un target. Il blocco reale è due righe sotto: in
   `softFloorAcceptable` (`segment_validation_rules.go:139`) il ramo
   multi-scena richiede `plan.MinWords > 0` e poi confronta il deficit con
   `slack/len(plan.Segments)`. Nei payload v5/v7/v10 `min_total_words` **non è
   dichiarato** (`plan.MinWords == 0`), quindi il soft-floor non si applica mai;
   anche dichiarandolo, su 90 scene lo slack diviso per 90 vale 0–2 parole.
2. **`VELOX_SKIP_PREFLIGHT=1` non saltava `/api/script/preflight`.**
   `scripts/submit-and-poll.sh:146-148` salta solo il `preflight()` locale
   (health, drift commit, disco). La chiamata API è dentro
   `run_submit_or_preflight` (`:205`) e viene sempre eseguita: i v1–v10 sono
   passati da un **falso verde dell'endpoint**, non da un preflight saltato.
   La correzione utile è quindi il punto 4, non il flag.
3. **Il preflight runner sui sottotitoli è già chiuso** (`25b89cb95`):
   `internal/app/modules/media/preflight.go:252-308` usa
   `detail.UsableSubtitleSource`. Manca solo l'allineamento dell'endpoint HTTP
   (punto 4). Non riscrivere il runner.

---

## 4. P0-1 — Word-count: soft floor per segmento + cache per segmento

### 4.1 Sintomo

Sei run su quattordici sono morte su **un solo segmento** per **1–5 parole**:

- v5: 71 parole contro `min_words: 72` (1 parola, run morta in 21 secondi);
- v7: 18 contro 20 (2 parole, dopo 4m46s);
- v9: 52 contro 54 (2 parole);
- v10: 65 contro 70 (5 parole);
- v6: 70 contro 100 (30 parole, ma su 1 segmento su 81);
- v1: 69 contro 78.

Il gate fa il suo lavoro (un minimo esplicito è un contratto), ma **un contratto
per-segmento non può essere giudicato con la media del piano**: 1 parola su
3.340 non è un difetto editoriale, e rigenerare 70–90 segmenti per ripararla è
il costo sbagliato.

### 4.2 Evidenza nel codice

- `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:139-190`
  — `softFloorAcceptable`: ristretto a modelli `e2b/e4b` (riga 147), richiede
  `plan.MinWords > 0` e divide lo slack per il numero di segmenti (righe
  165-173).
- `internal/capabilities/scripts/usecase/gencore/segment_validation_outcomes.go:50-80`
  — `exhaustedAttemptOutcome`: chiama il soft floor solo sull'ultimo tentativo.
- `internal/capabilities/scripts/usecase/gencore/segment_validation.go:84-140`
  — `generateSegments`: nessun checkpoint/cache; ogni run riparte da zero.
- `internal/kernel/script/narration_contract.go:97-128` — `ResolveWordBudget`:
  `RequestedMin` è già il minimo effettivo quando `min_words` è assente.
- Payload reali: `ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-*-v5/v7/v10*.json`
  non dichiarano `min_total_words`; 55 segmenti hanno `min_words` esplicito.

### 4.3 Causa radice

Il soft floor è scritto come una proprietà **del piano** (“lo stesso deficit
ripetuto su ogni scena deve stare nello slack aggregato”), ma viene valutato
**per segmento** e senza il consenso aggregato reale. Con 90 scene lo slack per
scena è 0–2 parole, quindi qualunque deficit viene rifiutato; senza
`min_total_words` il ramo non parte proprio. Inoltre la soglia assoluta non
esiste: `ceil(72 × 10%) = 8` parole, ma `ceil(20 × 10%) = 2` e un deficit di 3
su un raccordo da 20 parole viene rifiutato anche quando il copione totale è
ampiamente sopra il minimo.

### 4.4 Rimedio — passo 1: soft floor per segmento, contabilità per run

**Obiettivo:** accettare un deficit **piccolo e limitato nel numero**, lasciando
al gate aggregato (`validateSegmentTexts`, totale parole) il giudizio sul
copione intero. Non si allarga il contratto di 90 scene: si accettano al
massimo **2 segmenti** per run.

1. In `segment_validation_rules.go` sostituire il corpo di
   `softFloorAcceptable`:

```go
const (
    softFloorDeficitPercent = 10
    // Un raccordo da 20 parole non può avere una tolleranza di 2 parole:
    // 3 è il deficit massimo osservato che non cambia il senso della scena.
    softFloorDeficitWords = 3
)

// softFloorAcceptable decide SOLO se il deficit di questa scena è piccolo.
// Quanti segmenti possano usufruirne è una decisione della run (softFloorLedger):
// senza quel limite, 90 scene al 90% del minimo passerebbero tutte e il
// contratto esplicito non esisterebbe più.
func softFloorAcceptable(plan *scriptpkg.ResolvedGenerationPlan, budget segmentBudget, actual int, reasons []string) bool {
    if plan == nil || actual <= 0 || budget.RequestedMin <= 0 || actual >= budget.Min {
        return false
    }
    if budget.Max > 0 && actual > budget.Max {
        return false
    }
    deficit := budget.RequestedMin - actual
    limit := int(math.Ceil(float64(budget.RequestedMin) * softFloorDeficitPercent / 100))
    if limit < softFloorDeficitWords {
        limit = softFloorDeficitWords
    }
    if deficit <= 0 || deficit > limit {
        return false
    }
    if len(reasons) == 0 {
        return false
    }
    for _, reason := range reasons {
        if strings.Contains(reason, "below effective minimum") {
            continue
        }
        if strings.Contains(reason, "total words=") && strings.Contains(reason, "below minimum=") {
            continue
        }
        // Fatti mancanti, incipit duplicato, testo copiato: non sono deficit
        // di lunghezza e non hanno alcuna tolleranza.
        return false
    }
    return true
}
```

   **Non** reintrodurre il controllo del modello: il modello non è la causa
   (tutti i payload usano `gemma4:e4b`, che oggi passa il filtro) e il filtro
   impedirebbe domani a un modello locale diverso di usare la stessa regola.
   **Non** reintrodurre `plan.MinWords`/`slack/len`: il gate aggregato esiste
   già in `validateSegmentTexts` e vede il totale reale.

2. Aggiungere un ledger per-run in un nuovo file
   `segment_validation_softfloor.go`:

```go
// softFloorLedger limita il numero di scene che possono usare il soft floor
// nella stessa run. È per-run, non per-Engine: lo stesso Engine serve più job.
type softFloorLedger struct {
    mu   sync.Mutex
    used int
    max  int
}

func newSoftFloorLedger(max int) *softFloorLedger {
    if max <= 0 {
        max = 2
    }
    return &softFloorLedger{max: max}
}

func (l *softFloorLedger) tryConsume() bool {
    if l == nil {
        return false
    }
    l.mu.Lock()
    defer l.mu.Unlock()
    if l.used >= l.max {
        return false
    }
    l.used++
    return true
}

func (l *softFloorLedger) Used() int { ... }
```

3. Propagarlo lungo la catena:
   - `generateSegments` crea `ledger := newSoftFloorLedger(0)`;
   - `runSegmentFanout(..., ledger)` → `generateSegment(..., ledger)`;
   - `exhaustedAttemptOutcome(..., ledger)`:
     ```go
     if softFloorAcceptable(...) && ledger.tryConsume() {
         // log strutturato: policy=soft_floor, deficit, used/max
         return accepted, nil
     }
     ```
   - Nel log di accettazione, `segmentBudgetLogFields` oggi scrive sempre
     `word_budget_policy: "segment_words_tolerance"`: passare la policy reale
     (`"segment_words_tolerance"` o `"soft_floor"`) come parametro, così una
     chiusura futura può contare i soft floor dai log.

4. Configurazione: `scripts.segment_soft_floor_max` (default 2, env
   `VELOX_SEGMENT_SOFT_FLOOR_MAX`). Un valore 0 disabilita il soft floor
   (comportamento attuale). Documentarlo in
   `docs/operations/script-generate-payload-schema.md`.

### 4.5 Rimedio — passo 2: cache per segmento

**Obiettivo:** se una run successiva cambia **un solo segmento**, i 68–89
segmenti già validati non vengono rigenerati. Oggi `force_refresh`/cache del
copione è tutto-o-niente: cambiare il segmento 69 invalida l'intero input hash.

1. **Chiave** in `segment_validation_cache.go`:

```go
// segmentCacheKey è l'identità ESATTA di un segmento generato: modello,
// lingua, layout del prompt, testo sorgente, evidenze clip e budget. Se una
// qualsiasi di queste cambia, la chiave cambia e il testo non è riusabile.
// segmentCacheKey viene chiamata DOPO che segmentReq è stato composto: usa i
// tre campi esatti che il modello vede, non una loro ricostruzione. Se il
// layout del prompt cambia (SegmentPromptLayout), la versione nella chiave
// cambia con lui.
func segmentCacheKey(plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, segmentReq ports.TextGenerationRequest) string {
    h := sha256.New()
    write := func(parts ...string) {
        for _, part := range parts {
            io.WriteString(h, strings.TrimSpace(part))
            io.WriteString(h, "\x00")
        }
    }
    write("segment-cache-v1", plan.Model, plan.Language, SegmentPromptLayout())
    write(segmentReq.Prompt, segmentReq.SharedPrefix, segmentReq.SegmentAssignment)
    write(segmentReq.SourceText, segment.Topic)
    write(fmt.Sprint(segment.TargetWords, segment.MinWords, segment.MaxWords))
    for _, id := range segment.ClipIDs { write("clip", id) }
    if plan.ClipEvidence != nil {
        // L'evidenza è già ordinata per segmento: un fingerprint stabile evita
        // di concatenare trascrizioni intere nella chiave.
        write("evidence", plan.ClipEvidence.Fingerprint())
    }
    return hex.EncodeToString(h.Sum(nil))
}
```

   Se `ClipEvidence` non espone `Fingerprint()`, aggiungerlo in
   `internal/kernel/script/clip_evidence.go` calcolando SHA-256 dei campi
   ordinati (topic, source_text, clip id, transcript). La chiave deve essere
   **deterministica** e non includere timestamp/job id.

2. **Porta**: riusare `ports.MemoryGate` con `mode = "segment-v1"` e
   `inputHash = segmentCacheKey`, invece di creare una tabella nuova:
   - `FindExactOutput(ctx, project, "segment-v1", key)` → testo + modello;
   - `SaveGeneration(ctx, SaveGenerationInput{ChannelID, Mode: "segment-v1",
     Language, Title: segment.ID, Prompt: key, Model, WordCount, JobID}, text)`.
   - Il TTL di 90 giorni e lo sweep esistono già (`memory.go:316-323`).
   - Il primo argomento di `MemoryGate` si chiama `channelID`, ma qui è
     l'identità dello spazio di cache: passare `plan.Project` (o `"global"` se
     vuoto), così la chiave resta stabile tra run dello stesso progetto.
   - `FindSegment`/`SaveSegment` sono lo shorthand dell'adapter; in alternativa
     chiamare direttamente `FindExactOutput`/`SaveGeneration` con
     `mode="segment-v1"`. Non aggiungere una seconda tabella.

3. **Uso** in `generateSegment`, prima del loop dei tentativi:

```go
if cache != nil && !plan.ForceRefresh {
    key := segmentCacheKey(plan, segment, segmentReq)
    if cached, hit, err := cache.FindSegment(ctx, plan.Project, key); err != nil {
        // La cache non è un gate: un errore si logga e si genera.
        log.Warn("segment cache read failed", zap.Error(err))
    } else if hit {
        // RIVALIDARE sempre: la cache può contenere testo prodotto con un
        // contratto diverso (stesso prompt ma regole cambiate). Solo un testo
        // che passa i gate correnti è un hit.
        report := validateSegmentTexts(&segmentPlan, []string{cached}, settings)
        if report.Valid && !isRepeatedClipSource(cached, segment.SourceText) &&
            len(scriptpkg.MissingRequiredFacts(cached, segment.Anchors())) == 0 {
            observability.ScriptCacheHits.WithLabelValues("segment", plan.Project).Inc()
            return segmentOutput{index: index, text: cached}
        }
    }
}
```

   Dopo l'accettazione (in `generateSegment`, prima del return) salvare il
   testo con la stessa chiave. Non salvare i fallback (`sourceTextFallback`) né
   i testi accettati via soft floor se `plan.ForceRefresh` è attivo.

4. **Invalidamento:** la chiave cambia automaticamente se cambia modello,
   lingua, prompt, budget o evidenza. Aggiungere un `SegmentCacheVersion`
   costante da incrementare quando cambia la **semantica** dei gate (es. nuova
   regola anti-incipit), così un vecchio hit non sopravvive a un gate nuovo.

5. **Metrica:** `ScriptCacheHits` esiste già
   (`internal/platform/observability/metrics_scripts.go`); aggiungere la label
   `segment`. Esporre `segment_cache_hits` nel riepilogo tempi di
   `submit-and-poll.sh` (facoltativo, punto 8).

### 4.6 Test

In `internal/capabilities/scripts/usecase/gencore/segment_validation_rules_test.go`:

- `TestSoftFloorAcceptsSmallDeficitWithoutAggregateMin` — piano 90 scene,
  `plan.MinWords == 0`, segmento 18/20: accettato.
- `TestSoftFloorHonorsAbsoluteFloor` — 2/20 (deficit 18) rifiutato.
- `TestSoftFloorRejectsMissingFacts` — stesso deficit ma reason
  `missing required facts`: rifiutato.
- `TestSoftFloorLedgerCapsAcceptedSegments` — 3 segmenti in deficit: solo 2
  accettati, il terzo produce `ErrSegmentValidationFailed`.
- `TestSoftFloorAggregateStillFails` — tutti i segmenti al 90% del minimo e
  totale sotto `totalMin`: `assembleSegmentResult` fallisce comunque con
  `total words=... below minimum=`.
- `TestSoftFloorSingleSegmentStillAccepted` — regressione del caso epilogo
  86/90.

In `segment_validation_cache_test.go`:

- `TestSegmentCacheHitRevalidatesText` — hit con testo troppo corto → miss.
- `TestSegmentCacheKeyChangesWithContract` — cambia `min_words` o modello →
  chiave diversa.
- `TestSegmentCacheBypassedByForceRefresh`.
- `TestSegmentCacheErrorIsNonFatal`.

Fixture: copiare i segmenti 50–55 di
`ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v7.generate.json`
in un fixture Go (solo id, target, min, max, topic), così il test riproduce il
caso reale senza dipendere dal file di produzione.

### 4.7 Verifica e criteri

```bash
cd refactored
export GOCACHE=$PWD/.gocache-verify GOFLAGS=-buildvcs=false
go test ./internal/capabilities/scripts/usecase/gencore -run 'SoftFloor|SegmentCache' -count=1
# replay mirato: correggere solo il segmento 53 di v7 e rilanciare
VELOX_PREFLIGHT_ONLY=0 scripts/submit-and-poll.sh ops/jobs/.../v7-fix53.generate.json garlasco 3600
# atteso: 89/90 cache hit, wall della fase GENERATING_SCENE_TEXT < 60s,
# nessun errore TEXT_GENERATION_FAILED
```

**Criteri**

- [ ] v7 con un solo segmento modificato riusa ≥ 89/90 segmenti (log
      `segment_cache_hit`). — codice + test: `TestSegmentCacheHitSkipsGeneration`,
      `TestSegmentCacheHitRevalidatesText`; il conteggio 89/90 richiede il replay
      reale di v7 con LLM, non eseguibile in-repo senza costo.
- [x] Un deficit di 1–5 parole su un raccordo non uccide più la run; il log
      dice `word_budget_policy=soft_floor` e `soft_floor_used=1/2`.
      — prova: `TestSoftFloorAcceptable`, `TestSoftFloorLedgerCapsAcceptedSegments`
      (`go test ./internal/capabilities/scripts/usecase/gencore` ok).
- [x] Il terzo segmento in deficit fallisce ancora (il contratto non è un
      suggerimento). — prova: `TestSoftFloorLedgerCapsAcceptedSegments` (cap 2,
      terzo rifiutato).
- [x] Il totale sotto minimo fallisce ancora nel gate aggregato. — prova:
      `TestValidateSegmentTexts_BoundsAndTotal`; il gate totale è saltato solo
      per piani con UN segmento.
- [x] Nessun test esistente di `gencore` cambia esito. — prova: package intero
      verde dopo l'aggiornamento di `TestSoftFloorAcceptable`.

---

## 5. P0-2 — Durata clip fisse: il preflight controlla solo l'overflow

### 5.1 Sintomo

Tre run sono passate il preflight e sono morte **dopo** generazione, 90 render
e audio compile, perché la finestra dichiarata era **più corta** della clip
fisica:

- v8: `intro yt_dW8uI3LhrMg_91_108_v1 14000ms -> 17000ms`;
- v9b: due hook dichiarati `duration_ms: 14000` ma lunghi 48–55s;
- v9d: `intro yt_p7ghlquL5Mw_390_448_v1 57000ms -> 58000ms` (1 secondo).

### 5.2 Evidenza nel codice

- `internal/capabilities/script/handler_preflight.go:1290-1296` — confronta
  solo `req.DurationMS - fact.DurationMS > 250ms`. Un delta **negativo** non è
  mai un problema.
- `internal/capabilities/script/handler_preflight.go:748-758` —
  `validateEditorialClips` verifica solo `duration_ms > 0`; non conosce il
  catalogo e non confronta nulla.
- `internal/capabilities/scripts/finaljob/final_job_clip_assets.go:148-200` —
  il final job invece è bidirezionale e strettissimo: ±50ms, con messaggio
  `refusing a trimmed or extended subtitle render`.
- Il payload v3/v8/v9d dichiara le clip in `media_plan.intro` / `segments[].duration_ms`
  senza `start_ms`: è una **finestra completa**, non un trim.

### 5.3 Causa radice

Il preflight tratta `duration_ms` come “quanto deve durare il render”, mentre
il builder la tratta come “quale finestra della sorgente copiare”. Le due
semantiche divergono quando la clip è intera:

- il preflight accetta 14s su una clip da 17s (non c'è overflow);
- il render produce 17s (la clip intera);
- il final job rifiuta perché il render non è 14s.

Il difetto non è la tolleranza: è che **non esiste una regola unica** per
distinguere “finestra intera” da “trim esplicito”.

### 5.4 Rimedio — passo 1: un solo resolver della finestra

Nuovo file `internal/kernel/script/clip_window.go`:

```go
// ClipDurationToleranceMS copre l'arrotondamento del catalogo (secondi interi)
// e un frame a 24fps. Non copre un secondo di differenza: quello è un errore.
const ClipDurationToleranceMS = 250

type ClipPlaybackWindow struct {
    StartMS    int64
    DurationMS int64
    // FullClip è true quando la finestra è la clip intera: in quel caso la
    // durata dichiarata DEVE coincidere col catalogo.
    FullClip bool
}

// ResolveClipPlaybackWindow è l'unica regola:
//   - start_ms > 0 + duration_ms > 0  → trim esplicito, deve stare nel catalogo;
//   - start_ms == 0 + duration_ms > 0 → clip intera: |duration-catalog| <= tol;
//   - duration_ms == 0               → clip intera, durata = catalogo.
func ResolveClipPlaybackWindow(startMS, durationMS, catalogMS int64) (ClipPlaybackWindow, error) {
    if startMS < 0 || durationMS < 0 {
        return ClipPlaybackWindow{}, fmt.Errorf("start_ms/duration_ms non possono essere negativi")
    }
    if catalogMS <= 0 {
        return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS}, nil
    }
    if durationMS == 0 {
        if startMS >= catalogMS {
            return ClipPlaybackWindow{}, fmt.Errorf("start_ms=%d oltre la durata catalogo=%d", startMS, catalogMS)
        }
        return ClipPlaybackWindow{StartMS: startMS, DurationMS: catalogMS - startMS, FullClip: startMS == 0}, nil
    }
    end := startMS + durationMS
    if end > catalogMS+ClipDurationToleranceMS {
        return ClipPlaybackWindow{}, fmt.Errorf("finestra [%d,%d]ms supera la durata catalogo=%dms", startMS, end, catalogMS)
    }
    if startMS == 0 {
        delta := durationMS - catalogMS
        if delta < -ClipDurationToleranceMS || delta > ClipDurationToleranceMS {
            return ClipPlaybackWindow{}, fmt.Errorf("clip intera dichiarata %dms ma catalogo %dms (delta %+dms, tolleranza ±%dms): per un trim esplicito serve start_ms > 0", durationMS, catalogMS, delta, ClipDurationToleranceMS)
        }
        return ClipPlaybackWindow{StartMS: 0, DurationMS: durationMS, FullClip: true}, nil
    }
    return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS}, nil
}
```

La regola “un trim corto richiede `start_ms > 0`” è la parte che rende il
controllo utile: senza, non si può distinguere una clip intera sbagliata da un
trim voluto.

### 5.5 Rimedio — passo 2: usarla in tutti e tre i punti

1. **`preflightAssetCheck`** (`handler_preflight.go`):
   ```go
   if req.DurationMS > 0 && fact.DurationMS > 0 {
       if _, err := scriptpkg.ResolveClipPlaybackWindow(req.StartMS, req.DurationMS, fact.DurationMS); err != nil {
           check.Problems = append(check.Problems, "CLIP_DURATION_MISMATCH: "+err.Error())
       }
   }
   ```
   Per questo serve `StartMS` in `ClipRequirement`: aggiungerlo in
   `clip_requirements.go` (il binding con la finestra più lunga, come già fa
   `DurationMS`) e valorizzarlo da `segment.DurationMS`/`media_plan` visual clip.

2. **`validateEditorialClips`**: accettare `DurationMs == 0` come “clip
   intera” (oggi lo rifiuta). Il controllo di coerenza col catalogo si sposta
   in `collectFixedSectionWindows`, che ha già `report.Assets` con le durate.
   Nel builder la promozione delle clip editoriali deve **risolvere** lo zero
   alla durata catalogo prima di creare la finestra: `appendFixedSegment` e
   `clipSceneRuntimeAsset` oggi usano il campo così com'è, quindi uno zero
   arriverebbe al render come finestra nulla. Aggiungere un unico
   `resolveEditorialClipDuration(clip, catalogMS)` usato in entrambi i punti.

3. **`collectFixedSectionWindows`**: oggi copre solo `item.Intro`/`item.Outro`.
   Aggiungere `media_plan.intro` e `media_plan.post_segments[].clips`:
   ```go
   for _, clip := range append(intro.Clips, post.Clips...) {
       catalog, ok := durations[clip.AssetID]
       if !ok { continue }
       if _, err := scriptpkg.ResolveClipPlaybackWindow(clip.StartMs, clip.DurationMs, catalog); err != nil {
           report.Errors = append(report.Errors, fmt.Sprintf("%s: CLIP_DURATION_MISMATCH: %s", label, err))
       }
   }
   ```
   Con `duration_ms: 0` il builder usa la durata catalogo: nessun agente deve
   più ricopiare millisecondi a mano.

4. **Final job**: **non** allargare `finalJobFixedClipDurationToleranceMS`
   (50ms). Il render deve restare fedele alla finestra richiesta; il fix è a
   monte, nella richiesta. Aggiungere però un messaggio che nomini la causa:
   `requested=%dms rendered=%dms source=%dms` e, se `requested == source`, dire
   `full-clip window changed by the render`.

5. **Documentazione**: in `docs/operations/script-generate-payload-schema.md`
   scrivere la semantica:
   - `duration_ms: 0` → clip intera, durata dal catalogo;
   - `start_ms > 0` + `duration_ms` → trim esplicito;
   - `start_ms: 0` + `duration_ms` → clip intera, deve coincidere col catalogo
     ±250ms.

### 5.6 Test

- `TestPreflightRejectsShorterFullClipWindow` — catalogo 17.000ms, richiesta
  14.000ms, `start_ms=0` → `CLIP_DURATION_MISMATCH`.
- `TestPreflightAcceptsExplicitTrim` — catalogo 58.000ms, `start_ms=10.000`,
  `duration_ms=5.000` → OK.
- `TestPreflightAcceptsFullClipWithCatalogRounding` — catalogo 58.000ms,
  richiesta 57.800ms → OK (dentro 250ms).
- `TestPreflightAcceptsZeroDurationAsFullClip`.
- `TestFixedSectionWindowsIncludeMediaPlanIntro` — v8/v9d fixture.
- `TestFinalJobToleranceUnchanged` — 50ms resta 50ms (nessuna regressione).

### 5.7 Verifica e criteri

```bash
cd refactored
go test ./internal/capabilities/script ./internal/kernel/script -run 'Duration|ClipWindow|Editorial' -count=1
# i tre payload reali devono essere rifiutati PRIMA del submit
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v8.generate.json \
  garlasco 2>&1 | tee /tmp/v8.preflight.txt
grep -c CLIP_DURATION_MISMATCH /tmp/v8.preflight.txt   # atteso >= 1, exit != 0
```

**Criteri**

- [ ] v8 e v9d falliscono in `/api/script/preflight` in < 2s, con
      `CLIP_DURATION_MISMATCH` e il delta esatto. — in-repo: resolver unico +
      `TestScriptPreflightFailsWhenClipDurationDiffersFromCatalog`; `--offline`
      non ha il catalogo, quindi la prova è live-only.
- [x] Un trim esplicito (`start_ms > 0`) resta ammesso. — prova:
      `TestFixedSectionWindowsAcceptExplicitTrimAndZero`.
- [x] `duration_ms: 0` è ammesso e produce la durata catalogo. — prova:
      `TestResolveClipPlaybackWindow` + `TestFixedSectionWindowsAcceptExplicitTrimAndZero`.
- [x] Nessun job arriva a `PUBLISHING_DOCUMENTS` con una finestra diversa dalla
      clip. — prova: `promoteFinalJobVisualSlots` lascia `SourceOutMS=0` come
      sentinella clip intera e il resolver unico rifiuta il mismatch in preflight
      e nel final job; test finaljob verdi.

---

## 6. P0-3 — Scene senza sorgente visuale in un final job

### 6.1 Sintomo

v3: le sei scene `epilogo-01..06` erano `kind: narration`, senza `clip_ids`,
senza `stock_binding`, con provider immagini disabilitati. Il preflight ha
risposto verde; il job è morto dopo **25m51s** in `PUBLISHING_DOCUMENTS` con:

```
final_job clip-only scene "epilogo-01" has no certified rendered clip for language "it"
```

### 6.2 Evidenza nel codice

- `internal/capabilities/scripts/payloadcheck/stock_bindings.go:40-44` —
  `stockBindingErrors` fa `return nil` se `len(bindings) == 0`: non cammina mai
  i segmenti, quindi non può accorgersi che una scena non ha **nessuna**
  sorgente visuale.
- `internal/capabilities/scripts/payloadcheck/payloadcheck.go:64-89` —
  `SubmissionErrors` chiama stock, durata, font, media mode, diversità; nessun
  controllo di copertura visuale.
- `internal/capabilities/scripts/finaljob/final_job_payload_builder.go:243-280`
  — se la scena non è fixed, non è pool, non è stock_only e non ha binding,
  finisce in `appendClipScene`; se non esiste un render certificato per quella
  scena, `clipSceneRuntimeAsset` fallisce (`final_job_clip_assets.go:140`).
- Payload v3: 71 segmenti, 0 `stock_bindings`, `epilogo-*` senza `clip_ids`.

### 6.3 Causa radice

Il builder ha un fallback (clip-only) che richiede un artefatto che il payload
non ha mai chiesto di produrre. Nessun gate di submit verifica la **copertura
visuale** scena per scena, quindi il difetto è scoperto dal compilatore del
piano finale, dopo l'intera pipeline.

### 6.4 Rimedio

Nuovo file `internal/capabilities/scripts/payloadcheck/visual_sources.go`,
chiamato da `SubmissionErrors` **dopo** `stockBindingErrors`:

```go
// SceneVisualSourceErrors rifiuta un final_job in cui una scena non ha NESSUNA
// sorgente visuale. Il builder la instraderebbe su appendClipScene, che esige
// un render certificato che il payload non può produrre (v3, 2026-12-09).
func sceneVisualSourceErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
    if env == nil || !env.FinalJob { return nil }
    var out []string
    for i := range env.Items {
        item := &env.Items[i]
        ref := strings.TrimSpace(item.ID)
        if ref == "" { ref = fmt.Sprintf("items[%d]", i) }
        // Posizioni coperte da un binding concreto o pool, risolte per
        // segment_id/index (scene_id è un'identità runtime: non dimostrabile).
        bound := make(map[int]bool)
        unresolvedSceneID := false
        for _, b := range item.Output.StockBindings {
            if strings.TrimSpace(b.SceneID) != "" && strings.TrimSpace(b.SegmentID) == "" && !b.IndexSet {
                unresolvedSceneID = true
                continue
            }
            if pos, ok := stockBindingPosition(item, b); ok { bound[pos] = true }
        }
        for pos, seg := range item.ScriptParams.Segments {
            if bound[pos] { continue }
            if len(seg.ClipIDs) > 0 { continue }
            if strings.TrimSpace(seg.StockFolderID) != "" || strings.TrimSpace(seg.StockFolderLink) != "" { continue }
            // stock_only sceglie gli asset a runtime: non è dimostrabile qui.
            if item.MediaMode == scriptpkg.MediaModeStockOnly { continue }
            // Immagini di scena: solo se il postprocessor è acceso E il budget
            // è positivo (la combinazione che produce davvero un visual).
            if item.Output.GenerateSceneImages == scriptpkg.ToggleEnabled && item.ScriptParams.ImagesPerScene > 0 { continue }
            // Fallback phrase-only: produce un render full-frame certificato,
            // ma solo se la lane text_phrase è accesa per la scena.
            if segmentAllowsPhraseOverlay(item, seg) { continue }
            out = append(out, fmt.Sprintf(
                "%s: SCENE_WITHOUT_VISUAL_SOURCE: segment %q (kind=%s) has no clip_ids, no stock_binding/pool and no enabled image or phrase lane; a final_job would route it to the clip-only path and fail after TTS/render. Bind a clip, a stock folder/pool, or enable a visual lane",
                ref, segmentLabel(seg, pos), seg.Kind))
        }
        if unresolvedSceneID && len(out) > 0 {
            out = append(out, ref+": SCENE_VISUAL_SOURCE_UNPROVEN: a scene_id-only stock binding cannot be resolved at submit time; use segment_id or index")
        }
    }
    return out
}
```

Dettagli:

- `stockBindingPosition` va **estratto** da `stockBindingErrors` (stessa
  risoluzione: segment_id, poi index) e usato da entrambi, non duplicato: la
  regola segment_id/index deve avere un solo proprietario. Se il binding è solo
  `scene_id` senza indice,
  **non** copre staticamente: warning `SCENE_VISUAL_SOURCE_UNPROVEN`, non
  silenzio.
- `segmentAllowsPhraseOverlay`: vera se `seg.ShortPhraseOverlay` o
  `seg.OverlayCategories[text_phrase] == enabled`. È il fallback usato da
  `finalJobPhraseOverlayClip`; senza lane frase, una narrazione nuda non ha
  visual.
- `stock_only`: non è un errore qui perché la run sceglie gli asset; ma se non
  esiste né folder né pool, `stockBindingErrors`/`finalJobStockDiversityErrors`
  devono già rifiutare. Aggiungere un warning esplicito
  `STOCK_SOURCE_MISSING` se `MediaModeStockOnly` e nessun pool/folder.
- Le scene fixed (`item.Intro`, `media_plan.intro`, `post_segments`) sono
  escluse: hanno il loro gate (`validateEditorialClips`).

### 6.5 Test

- `TestFinalJobRejectsSceneWithoutVisualSource` — fixture ridotta del payload
  v3: 6 epiloghi nudi → 6 errori `SCENE_WITHOUT_VISUAL_SOURCE`.
- `TestFinalJobAcceptsClipBackedScene`.
- `TestFinalJobAcceptsStockBindingBySegmentID` e `...ByIndex`.
- `TestSceneIDOnlyBindingIsUnprovenNotSilent`.
- `TestStockOnlyWithoutPoolWarns`.
- `TestNonFinalJobIsNotGated` — un payload `script_only` senza clip resta
  valido.
- `TestPhraseOverlayCountsAsVisualSource`.

I test stanno in `internal/capabilities/scripts/payloadcheck/visual_sources_test.go`
e usano costruttori `scriptpkg.GenerationEnvelopeV2` (non JSON) per restare
leggeri.

### 6.6 Verifica e criteri

```bash
cd refactored
go test ./internal/capabilities/scripts/payloadcheck -run 'VisualSource' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v3.generate.json \
  garlasco 2>&1 | tee /tmp/v3.preflight.txt
grep -c SCENE_WITHOUT_VISUAL_SOURCE /tmp/v3.preflight.txt  # atteso 6, exit != 0
# v9e (payload che ha funzionato) deve restare ok
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-saviano-longform-v9e.generate.json \
  garlasco 2>&1 | tail -5   # atteso ok=true, exit 0
```

**Criteri**

- [x] v3 è rifiutato in < 2s con sei errori che nominano `epilogo-01..06`.
      — prova offline: `go run ./cmd/velox preflight --payload=...v3... --offline`
      → 6× `SCENE_WITHOUT_VISUAL_SOURCE`, exit 1. La prova HTTP resta live (§15).
- [x] v9e resta `ok=true`. — prova offline: stesse opzioni su v9e → `ok`.
- [x] Un binding `scene_id`-only non produce un falso verde: o risolve, o è
      `SCENE_VISUAL_SOURCE_UNPROVEN`. — prova: `TestSceneIDOnlyBindingIsUnprovenNotSilent`.
- [ ] Nessun final job arriva a `PUBLISHING_DOCUMENTS` con una scena priva di
      visual. — codice: gate in `SubmissionErrors`; manca la prova su un job live.

---

## 7. P0-4 — Preflight HTTP e runner non usano lo stesso predicato sottotitoli

### 7.1 Sintomo

v2: `yt_gM_7UnW1YZw_220_228_v1` aveva una riga `text_tracks` READY ma testo
piatto/brief, senza cue usabili. L'endpoint ha risposto verde; il job è morto
dopo **25m25s** con `LOCALIZED_RENDER_FAILED: has no usable timed cues`.

### 7.2 Evidenza nel codice

- Runner (già corretto, `25b89cb95`): `ProbeClipSubtitle` in
  `internal/app/modules/media/preflight.go` usa `detail.UsableSubtitleSource`
  + `ReliableSubtitleSource`, distingue `SOURCE_SUBTITLES_UNUSABLE` da “track
  assente”.
- **Working tree (non committato):** la stessa sessione parallela ha aggiunto
  `ClipWindowSubtitleProber` / `ProbeClipSubtitleWindow` e
  `detail.UsableSubtitleSourceInWindow` + `SOURCE_SUBTITLES_OUT_OF_WINDOW`: una
  traccia può essere READY e con testo valido ma non avere cue **dentro la
  finestra renderizzata**. Il P0-4 deve riusare questa estensione, non
  reimplementarla.
- HTTP: `internal/capabilities/script/handler_preflight.go:1297-1299` —
  controlla solo `fact.TextTracks == 0`.
- `AssetPreflightFact` (`handler_preflight.go:64-85`) non porta alcuna
  informazione su cue/usabilità.
- `scriptAssetPreflightGate.PreflightAssetFacts`
  (`internal/app/wiring/scriptpreflight/preflight_gate.go:38-110`) proietta
  `len(inspection.TextTracks)`, ma `operator.TextTrackProjection` contiene già
  `TextKind`, `Status`, `Confidence` e `Cues` (`inventory_types.go:146-169`).

### 7.3 Causa radice

Due verità sullo stesso fatto: il runner usa il predicato canonico sui cue, il
preflight HTTP conta le righe. Una traccia READY ma inutilizzabile è un “1”
per il conteggio e un “0” per il render.

### 7.4 Rimedio — una sola porta, non una seconda copia

**Scelta consigliata:** far chiamare all'HTTP lo **stesso** `ClipSubtitleProber`
del runner, invece di reimplementare il predicato sulle proiezioni.

1. Estrarre `assetSubtitleProber` da `internal/app/modules/media/preflight.go`
   in `internal/app/wiring/scriptpreflight/subtitle_prober.go` (o in
   `internal/platform/media/subtitleprobe/`), esportando:
   ```go
   type SubtitleProber struct { tracks SubtitleTrackLookup }
   func NewSubtitleProber(tracks SubtitleTrackLookup) *SubtitleProber
   func (p *SubtitleProber) ProbeClipSubtitle(ctx context.Context, clipID, language string) error
   ```
   Il corpo è **identico** a quello attuale (righe 252-308), incluso il
   messaggio `SOURCE_SUBTITLES_UNUSABLE`. Sia `media.PreflightDeps` sia
   `script.PreflightDeps` lo ricevono per interfaccia (Go structural typing).

2. In `internal/capabilities/script/handler_preflight.go`:
   ```go
   type ClipSubtitleProber interface {
       ProbeClipSubtitle(ctx context.Context, clipID, language string) error
   }
   // Stessa estensione del runner: la finestra è clip-local.
   type ClipWindowSubtitleProber interface {
       ProbeClipSubtitleWindow(ctx context.Context, clipID, language string, sourceInMS, sourceOutMS int64) error
   }
   // in PreflightDeps / HandlerGenerate
   subtitleProber ClipSubtitleProber
   func (h *HandlerGenerate) SetSubtitlePreflight(p ClipSubtitleProber) { h.preflightSubtitles = p }
   ```

3. In `collectPreflightAssets`, per ogni requisito con `NeedSpeech` e lingue
   note, usare la variante **window-aware** quando la finestra è dichiarata
   (la stessa regola “finestra più larga vince” del runner):
   ```go
   languages := req.SubtitleLanguages // vedi punto 4
   if len(languages) == 0 && item.Language != "" { languages = []string{item.Language} }
   for _, lang := range languages {
       var err error
       if wp, ok := h.preflightSubtitles.(ClipWindowSubtitleProber); ok && req.DurationMS > 0 {
           err = wp.ProbeClipSubtitleWindow(ctx, req.ClipID, lang, req.StartMS, req.StartMS+req.DurationMS)
       } else if h.preflightSubtitles != nil {
           err = h.preflightSubtitles.ProbeClipSubtitle(ctx, req.ClipID, lang)
       } else {
           report.Unverified = true
           continue
       }
       if err != nil { check.Problems = append(check.Problems, err.Error()) }
   }
   ```
   `ClipWindowSubtitleProber` e `SOURCE_SUBTITLES_OUT_OF_WINDOW` sono quelli
   già introdotti nel working tree dal lavoro parallelo: committarli prima, poi
   collegare l'HTTP. Se non sono ancora disponibili, il fix HTTP parte con il
   solo predicato senza finestra e si completa nello stesso commit che porta
   l'estensione.
   Se il prober non è cablato e `NeedSpeech` è vero: `report.Unverified = true`
   e warning esplicito, **mai** verde silenzioso.

4. `ClipRequirement` deve portare le lingue: aggiungere
   `SubtitleLanguages []string` in `internal/kernel/script/clip_requirements.go`
   e valorizzarlo in `CollectClipRequirements` da `item.Output.Languages`
   quando i sottotitoli sono attivi (`item.Output.Render.Subtitles == nil ||
   .Enabled`), con fallback `item.Language`. Deduplicare.

5. Wiring: in `internal/app/wiring/wire_script.go`, accanto a
   `SetAssetPreflight`, costruire il prober con `root.Repos.TextTrackRepo` (lo
   stesso repository usato dal runner) e chiamare
   `preflight.SetSubtitlePreflight(prober)`. Se il repository manca, lasciare
   nil: il preflight risponde `unverified`.

6. Non duplicare `UsableSubtitleSource` sulle proiezioni: la proiezione non
   porta `IsOriginal`/`SourceType` completi come `detail.TextTrack`, e una
   seconda implementazione è esattamente il difetto che il ticket 15 ha
   chiuso.

### 7.5 Test

- `TestHTTPPreflightRejectsBriefTranscript` — prober fake che restituisce
  `SOURCE_SUBTITLES_UNUSABLE` → 422, errore che nomina la clip e la lingua.
- `TestHTTPPreflightAcceptsUsableTranscript`.
- `TestHTTPPreflightNoTrackStillFails` — `TextTracks == 0` resta errore prima
  del prober (fast path).
- `TestHTTPPreflightRejectsCuesOutsideWindow` — traccia valida ma cue tutte
  fuori dalla finestra dichiarata → `SOURCE_SUBTITLES_OUT_OF_WINDOW`, stessa
  sentenza del runner.
- `TestHTTPPreflightWidestWindowWins` — clip usata da un beat corto e dal corpo
  intero: la finestra più larga con cue rende la clip ammissibile.
- `TestHTTPPreflightUnwiredProberIsUnverifiedNotOK`.
- `TestClipRequirementCarriesSubtitleLanguages` — item con
  `output.languages=[it,en]` → requisito con due lingue, senza duplicati.
- `TestSubtitleProberParity` — la funzione estratta produce lo stesso errore
  del runner sui tre casi (track assente, track READY con brief, track
  affidabile).

### 7.6 Verifica e criteri

```bash
cd refactored
go test ./internal/capabilities/script ./internal/app/wiring/scriptpreflight \
  ./internal/app/modules/media -run 'Subtitle|Preflight' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v2.generate.json \
  garlasco 2>&1 | tee /tmp/v2.preflight.txt
grep -c SOURCE_SUBTITLES_UNUSABLE /tmp/v2.preflight.txt  # atteso >= 1
```

**Criteri**

- [x] Un payload come v2 è rifiutato dall'endpoint HTTP con la **stessa**
      sentenza del runner. — prova in-repo: handler e runner condividono
      `NewClipSubtitleProber`; `go test ./internal/capabilities/script`,
      `./internal/app/modules/media`, `./internal/app/wiring/scriptpreflight` verdi.
      La prova con curl su v2 resta live (§15).
- [x] Una clip senza traccia continua a fallire con `NO_SPEECH`. — prova: test
      prober esistenti verdi (nessuna modifica al significato `NO_SPEECH`).
- [x] Prober non cablato → `unverified=true`, mai `ok=true`. — prova:
      `handler_preflight_subtitles_test` (nil prober → `SUBTITLE_PREFLIGHT_UNWIRED`).
- [x] Il runner non cambia comportamento (nessuna regressione sui suoi test). —
      prova: suite `./internal/capabilities/scripts/...` verde.

---

## 8. P1-5 — `destination.subfolder_name` in `delivery_mode=object_store`

### 8.1 Sintomo

Un batch di 35 job con `destination.subfolder_name` ha ricevuto **HTTP 202**;
tutti i job sono poi falliti nel worker con:

```
clip.render: destination.subfolder_name="..." declared but no DestinationFolderResolver is wired
```

### 8.2 Evidenza nel codice

- `internal/app/wiring/registry_internal_modules_render.go:264-315` —
  `deliveryMode, _ := config.NormalizeClipRenderDeliveryMode(...)`;
  `needsDrive := deliveryMode != ClipRenderDeliveryObjectStore`; il resolver
  viene cablato **solo** dentro `if needsDrive`.
- `internal/capabilities/cliprender/worker_phases.go:151-156` — il worker
  fallisce chiuso se `SubfolderName != ""` e `folderResolver == nil`.
- `internal/capabilities/cliprender/handler_batch.go` — nessun controllo su
  `Destination`; `RenderBatch` accoda e risponde 202.
- `internal/capabilities/cliprender/handler.go:73-97` — `Handler` non conosce
  né delivery mode né resolver.

### 8.3 Causa radice

L'incompatibilità è nota al wiring (il resolver non esiste in object_store) ma
non al bordo HTTP, che è l'unico punto in cui si può rifiutare **prima** di
creare 35 job. Il worker ha ragione a fallire chiuso; il 202 è la bugia.

### 8.4 Rimedio

1. `cliprender.Dependencies` (in `module.go`) e `Handler` ricevono un fatto
   esplicito, non un’inferenza:
   ```go
   type Dependencies struct {
       // ...
       // DestinationFolderResolverWired è true quando il worker può creare la
       // sottocartella Drive. In object_store è false: il publisher non deve
       // mai creare cartelle.
       DestinationFolderResolverWired bool
   }
   ```
   `Build` chiama `handler.WithDestinationFolderResolverWired(deps.DestinationFolderResolverWired)`.

2. In `Handler`, un unico validatore:
   ```go
   func (h *Handler) validateDestination(req *RenderRequest) error {
       if req.Destination == nil { return nil }
       name := strings.TrimSpace(req.Destination.SubfolderName)
       if name == "" || h.destinationFolderWired { return nil }
       return fmt.Errorf("destination.subfolder_name=%q is not supported in delivery_mode=object_store: Drive folder creation is disabled; omit subfolder_name or set jobs.clip_render_delivery_mode=drive", name)
   }
   ```

3. `Render` e `RenderBatch` lo chiamano **prima** di normalizzare/accodare:
   - `Render`: 400 `invalid_payload` con il messaggio;
   - `RenderBatch`: validare **tutti** gli item e rifiutare l'intero batch
     atomicamente (zero job creati), coerente con `normalizeBatchItems`.

4. Wiring: passare `DestinationFolderResolverWired: needsDrive` a
   `cliprender.Build` in `registerClipRender`.

5. Alternativa accettabile solo se il prodotto vuole “ignora e normalizza”:
   azzerare `Destination` in object_store e restituire un warning nel body.
   Non consigliata: il chiamante crede di aver scelto una cartella. Se si
   sceglie questa, deve essere documentata e testata, non silenziosa.

### 8.5 Test

- `TestHandler_ObjectStoreRejectsSubfolderName` — 400, zero job creati.
- `TestHandler_DriveAcceptsSubfolderName` — 202.
- `TestHandler_BatchRejectsOneBadDestinationAtomically` — 3 item, 1 con
  subfolder in object_store → 400 e `jobsSvc` mai chiamato.
- `TestHandler_BatchAcceptsMixedWithoutSubfolder`.
- `TestBuildWiresDestinationAvailability` — `Dependencies{...}` con false →
  handler rifiuta; con true → accetta (unit su `Build`/handler, senza worker).

### 8.6 Verifica e criteri

```bash
cd refactored
go test ./internal/capabilities/cliprender/... -run 'Destination' -count=1
# integrazione: server in object_store, batch con subfolder
curl -sS -o /tmp/batch.out -w '%{http_code}\n' -X POST "$VELOX_BASE_URL/api/clips/render/batch" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" -H 'Content-Type: application/json' \
  --data-binary @/tmp/batch-subfolder.json   # atteso 400
```

**Criteri**

- [x] In object_store un `subfolder_name` è rifiutato con 400 e **nessun** job
      creato. — prova: `TestHandler_ObjectStoreRejectsSubfolderName`,
      `TestHandler_BatchRejectsOneBadDestinationAtomically` (batch atomico).
- [x] In drive il comportamento resta 202. — prova:
      `TestHandler_DriveAcceptsSubfolderName`, `TestBuildWiresDestinationAvailability`.
- [x] Il worker mantiene il fail-closed (difesa in profondità). — codice
      invariato: `resolvePublishFolder` rifiuta `subfolder_name` senza resolver.
- [x] Il messaggio dice cosa fare (omettere il campo o cambiare delivery mode). —
      prova: il test verifica `object_store`, `subfolder_name` e
      `delivery_mode=drive` nel 400.

---

## 9. P1-6 — Tre longform concorrenti: nessun limite di lane

### 9.1 Sintomo

`v10b`, `v8b`, `v9c` lanciati insieme. I tempi per fase sono esplosi:

| Fase | v9e da solo | con 3 longform |
|---|---|---|
| generate | 254s | 500–620s |
| remote_final_job | 131s | 370s |
| lease handoff | OK | scaduto su v8b |

Risultato: 3 video da ~9 minuti l’uno, eseguiti in 20–25 minuti ciascuno, con
un lease scaduto.

### 9.2 Evidenza nel codice

- `internal/app/modules/lifecycle/jobrunner.go:264-280` — l’unica leva è
  `jobs.scheduler_max_concurrent`, **globale** e applicata solo ai job
  differiti (`SCHEDULED → QUEUED`).
- `internal/capabilities/jobs/worker.go` — il worker fa `ClaimNext` e dispatcha
  in parallelo; nessuna nozione di “job pesante”.
- `internal/capabilities/scripts/jobs/generation_handler.go:480-520` — esiste
  già la traduzione di un errore in `job.DeferredAfter(delay, ...)`: è il punto
  giusto per un “lane occupata”.
- `internal/platform/config/jobs.go:221-228` — `SchedulerMaxConcurrent=0`
  (illimitato) è il default.

### 9.3 Causa radice

La concorrenza è limitata solo per numero di job, non per **costo**. Tre
`script.generate` da 90 scene non sono tre job qualunque: saturano Ollama, la
GPU locale e il canale di handoff. Il sistema non ha un concetto di lane
“longform”.

### 9.4 Rimedio — passo 1 (immediato, zero codice server): lock operativo

In `scripts/submit-and-poll.sh`, prima di `run_submit_or_preflight 0`:

```bash
# Serializza i submit longform quando richiesto. Non è un limite server-side:
# è una protezione per l'operatore che lancia 3 payload a mano.
if [[ "${VELOX_SERIALIZE_LONGFORM:-0}" == "1" ]]; then
  exec 9>"${VELOX_LONGFORM_LOCK:-/tmp/velox-longform.lock}"
  flock -w "${VELOX_LONGFORM_LOCK_WAIT:-1800}" 9 || {
    echo "longform lock occupato: un'altra run è in corso" >&2; exit 3
  }
fi
```

Questo va documentato come misura temporanea, non come fix strutturale.

### 9.5 Rimedio — passo 2 (strutturale): lane longform nel job runner

1. Config (`internal/platform/config/jobs.go`):
   ```go
   // ScriptLongformLane attiva il limite per i job script.generate pesanti.
   // Default: 1. Zero disabilita il limite (comportamento attuale).
   ScriptLongformMaxConcurrent int `yaml:"script_longform_max_concurrent" env:"VELOX_SCRIPT_LONGFORM_MAX_CONCURRENT" default:"1"`
   ScriptLongformMinScenes     int `yaml:"script_longform_min_scenes" env:"VELOX_SCRIPT_LONGFORM_MIN_SCENES" default:"20"`
   ScriptLongformRetrySeconds  int `yaml:"script_longform_retry_seconds" env:"VELOX_SCRIPT_LONGFORM_RETRY_SECONDS" default:"60"`
   ```

2. Nuovo `internal/capabilities/scripts/jobs/longform_lane.go`:
   ```go
   // LongformLane è un semaforo process-wide. Un job che non ottiene lo slot
   // NON aspetta tenendo il lease: ritorna un deferral e torna in coda, così il
   // lease non scade (la causa misurata su v8b).
   type LongformLane struct { sem chan struct{} }
   func NewLongformLane(max int) *LongformLane { ... }
   func (l *LongformLane) TryAcquire() bool { select { case l.sem <- struct{}{}: return true; default: return false } }
   func (l *LongformLane) Release() { <-l.sem }
   func IsLongformRequest(req *scriptgen.GenerateRequest, minScenes int) bool {
       return len(req.ScriptParams.Segments) >= minScenes || req.ScriptParams.TargetWords >= 1500
   }
   ```

3. In `GenerateJobHandler` (dove inizia `Handle`), dopo aver letto la
   richiesta durevole:
   ```go
   if h.longformLane != nil && IsLongformRequest(req, h.longformMinScenes) {
       if !h.longformLane.TryAcquire() {
           return job.DeferredAfter(time.Duration(h.longformRetrySeconds)*time.Second,
               "script longform lane busy: retry when the running longform finishes")
       }
       defer h.longformLane.Release()
   }
   ```
   `job.DeferredAfter` è già usato da `incompleteRunError`
   (`generation_handler.go:512`): il job torna in `RETRY_WAIT` senza consumare
   tentativi e senza tenere il lease per l’intera attesa.

4. Wiring: costruire una sola `LongformLane` per processo in
   `wireScriptFlow` e passarla all’handler; registrarla con capacità
   `cfg.Jobs.ScriptLongformMaxConcurrent`. Con più processi/worker la lane
   process-wide non basta: in quel caso sostituire il semaforo con una riga
   `job_lanes(name PRIMARY KEY, holder_job_id, lease_until)` aggiornata con
   `INSERT ... ON CONFLICT DO UPDATE ... WHERE lease_until < now()` e heartbeat.
   Documentare quale delle due è attiva.

5. Osservabilità: log `script_longform_deferred`, metrica
   `script_longform_lane_wait_total`; nel riepilogo `job-timings` mostrare
   `lane_wait_ms`.

### 9.6 Test

- `TestLongformLaneSerializesTwoJobs` — secondo job → `DeferredAfter`, terzo
  dopo il release → parte.
- `TestLongformLaneIgnoresShortJobs` — 10 scene non consumano lo slot.
- `TestLongformLaneDisabledWhenZero` — config 0 → nessun limite.
- `TestLongformRequestThreshold` — 20 scene o 1500 parole.
- `TestDeferralDoesNotConsumeAttempt` — il job resta con lo stesso
  `retry_count` e `next_retry_at` valorizzato.

### 9.7 Verifica e criteri

```bash
cd refactored
go test ./internal/capabilities/scripts/jobs ./internal/platform/config -run 'Longform' -count=1
# prova live: 3 payload da 90 scene, atteso 1 RUNNING + 2 RETRY_WAIT,
# nessun lease scaduto, wall per video ~9-12 min (non 20-25)
```

**Criteri**

- [ ] Con 3 longform inviati insieme, al massimo 1 è `RUNNING`; gli altri sono
      in attesa con `next_retry_at`. — codice: lane `jobs.ScriptLongformMaxConcurrent`
      (default 1) con deferral; test `TestLongformLaneSerializesTwoJobs`. La prova
      con 3 job reali richiede il server live.
- [ ] Nessun `lease expired` / handoff scaduto. — prova solo live (dopo deploy).
- [ ] Il wall per video resta nell’ordine dei 9–12 minuti, non 20–25. — prova solo
      live (dopo deploy).
- [x] I job brevi non sono penalizzati. — prova:
      `TestLongformLaneIgnoresShortJobs` (sotto soglia la lane non è toccata).

---

## 10. P2-7 — Scanlines invisibili: nessun preset, nessun warning

### 10.1 Sintomo

v4 usava `scanlines: amount 0.08, wavelength 0.12`. Su 1080p le scanlines erano
praticamente invisibili; il video da 35 minuti è stato scartato e rifatto da
zero (v5…v9e).

### 10.2 Evidenza nel codice

- `internal/kernel/script/generation_effect_validation.go:92-95` — accetta
  `amount` in `[0, 0.25]` e `wavelength` in `[0.002, 1]`, senza preset né
  warning di percettibilità.
- Non esiste un comando “renderizza un frame di prova” nel repo (`cmd/velox`
  non ha `preview-frame`).

### 10.3 Causa radice

Il contratto valida i **range**, non la **percepibilità**. Un valore legale ma
invisibile produce un artefatto formalmente corretto e visivamente inutile, e
il costo si scopre solo dopo il render completo.

### 10.4 Rimedio — passo 1: warning deterministico al submit

Nuovo `internal/kernel/script/effect_perceptibility.go`:

```go
// EffectPerceptibilityWarnings segnala combinazioni legali ma non percepibili
// a 1080p. Non blocca: un payload può volere un effetto impercettibile, ma
// l'operatore deve vederlo PRIMA di un render da 45 minuti.
func EffectPerceptibilityWarnings(e VideoClipEffectSpec) []string {
    if !strings.EqualFold(strings.TrimSpace(e.Type), "scanlines") {
        return nil
    }
    var out []string
    // wavelength è una frazione dell'altezza: >0.05 su 1080p produce linee
    // più larghe di ~5px, che il downscale/encoding cancella.
    if e.Wavelength > 0.05 || e.Wavelength < 0.010 {
        out = append(out, fmt.Sprintf("EFFECT_NEARLY_INVISIBLE: scanlines wavelength=%.3f is outside the visible band 0.015-0.035 on 1080p", e.Wavelength))
    }
    if e.Amount < 0.10 {
        out = append(out, fmt.Sprintf("EFFECT_NEARLY_INVISIBLE: scanlines amount=%.3f is below the visible floor 0.12-0.22 on 1080p", e.Amount))
    }
    return out
}
```

Chiamarlo da `payloadcheck.SemanticWarnings` per ogni effetto di ogni clip
(il walker esiste già per la validazione). Ogni warning è prefissato col codice
stabile, così `velox preflight` e `payloadlint -strict` lo mostrano.

### 10.5 Rimedio — passo 2: preset nominati

Aggiungere al contratto degli effetti un campo opzionale `preset` (solo per
`scanlines`), con tre valori chiusi:

| preset | amount | wavelength | uso |
|---|---|---|---|
| `crt_subtle` | 0.12 | 0.020 | documentario, texture appena visibile |
| `crt_visible` | 0.18 | 0.025 | default per il look CRT |
| `crt_strong` | 0.24 | 0.030 | inserti stilizzati |

Regole:
- `preset` e campi espliciti sono mutuamente esclusivi: se entrambi presenti →
  errore `EFFECT_PRESET_CONFLICT`.
- Il preset viene **espanso** in `amount`/`wavelength` durante la
  normalizzazione del payload, così il renderer non cambia e il contratto
  resta uno.
- Documentare i preset in `docs/operations/script-generate-payload-schema.md`.

### 10.6 Rimedio — passo 3 (facoltativo ma risolutivo): frame di prova

Nuovo comando:

```bash
velox preview-frame PAYLOAD.json --scene epilogo-01 --at-ms 1500 --out /tmp/frame.png
```

Implementazione minima:
1. `cmd/velox/preview_frame.go`: carica il payload, seleziona la scena, chiama
   lo stesso compilatore del piano che produce un singolo frame (o, se non
   esiste, usa `ffmpeg -ss` sul render della scena già certificato).
2. Non crea un job: è un comando locale, ~1s, pensato per essere eseguito
   **prima** del longform.
3. Se il frame non è disponibile (nessun render), stampa
   `PREVIEW_UNAVAILABLE` con il motivo, mai un’immagine finta.

Se il comando è troppo costoso da cablare subito, il warning + preset chiude
comunque il difetto: il valore invisibile non passa più silenziosamente.

### 10.7 Test

- `TestScanlinesNearlyInvisibleWarns` — amount 0.08, wavelength 0.12 → 2
  warning.
- `TestScanlinesVisibleDoesNotWarn` — 0.18/0.025 → 0.
- `TestPresetExpandsToCanonicalValues`.
- `TestPresetAndExplicitConflict`.
- `TestNonScanlineEffectUnaffected`.

### 10.8 Verifica e criteri

```bash
cd refactored
go test ./internal/kernel/script ./internal/capabilities/scripts/payloadcheck \
  -run 'Scanline|Perceptibility|Preset' -count=1
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v4.generate.json \
  garlasco 2>&1 | grep EFFECT_NEARLY_INVISIBLE   # atteso 2
```

**Criteri**

- [x] v4 produce `EFFECT_NEARLY_INVISIBLE` al preflight (warning, non blocco).
      — prova offline: `velox preflight --payload=...v4... --offline` → 2 warning
      (wavelength 0.120, amount 0.080), exit 0.
- [x] I tre preset producono i valori canonici. — prova:
      `TestExpandEffectPresetTurnsLookIntoNumbers`.
- [x] Un preset + campi espliciti è rifiutato. — prova:
      `TestExpandEffectPresetRejectsConflictsAndUnknownValues`,
      `TestValidateVideoClipEffectsAcceptsPresetAndRejectsConflict`
      (`EFFECT_PRESET_CONFLICT`).
- [ ] (Se implementato) `velox preview-frame` produce un PNG in < 5s. — non
      implementato: era facoltativo; il warning + preset chiude il difetto.

---

## 11. P2-8 — Attrito di tooling: binari stale, transcript 404

### 11.1 Sintomo

- Da v5 in poi l’agente ha usato `VELOX_SKIP_PREFLIGHT=1` su ogni lancio per
  evitare il blocco drift/`/ready 503` (righe 30.700–40.110 della trascrizione).
  Come chiarito in §3, questo **non** ha saltato il preflight API, ma ha
  saltato health, disco e verifica commit.
- `bin/admin` installato era disallineato dai sorgenti; `velox` non era nel
  PATH.
- `GET /api/clips/transcript` ha risposto 404 su `gM_7UnW1YZw` nonostante le
  auto-caption italiane, innescando i workaround che hanno prodotto clip senza
  cue (v2).

### 11.2 Evidenza nel codice

- `scripts/submit-and-poll.sh:92-148` — `preflight()` locale + flag unico
  `VELOX_SKIP_PREFLIGHT`; manca un flag separato per il solo drift.
- `scripts/deploy/pipelinegen_deploy.sh:179-190` — `step_build` esegue solo
  `make build-server`; `bin/admin` e `bin/velox` sono costruiti da `make build`
  (`make/build.mk:104-123`) e restano quindi alla revisione precedente.
- `internal/platform/youtube/subtitles_fetch.go:44-107` — `--write-auto-subs`
  con `--sub-langs` **configured**; se la lingua non è nella lista non viene
  scaricata.
- `internal/capabilities/assets/youtube/youtube_transcript.go:82-100` — il 404
  dice “no captions on the configured languages” ma non elenca le lingue
  disponibili.

### 11.3 Rimedio — passo 1: separare i flag del preflight

In `submit-and-poll.sh`:

1. Rinominare il flag locale:
   ```bash
   if [[ "${VELOX_SKIP_LOCAL_PREFLIGHT:-0}" != "1" ]]; then
     preflight || exit $?
   else
     echo "preflight locale saltato (VELOX_SKIP_LOCAL_PREFLIGHT=1): /api/script/preflight resta obbligatorio" >&2
   fi
   ```
2. Mantenere `VELOX_SKIP_PREFLIGHT` come alias deprecato che stampa un warning
   e mappa su `VELOX_SKIP_LOCAL_PREFLIGHT`, per non rompere gli script
   esistenti.
3. Aggiungere `--allow-commit-drift` come alias esplicito di
   `--allow-server-revision` (che già esiste e richiede `/ready` 200): così
   l’operatore non è incentivato a saltare tutto per un drift documentale.
4. Non consentire alcun flag che salti `/api/script/preflight`: è il gate che
   questo ticket rende affidabile.

### 11.4 Rimedio — passo 2: deploy ricompila anche i tool

In `make/build.mk` aggiungere:

```make
# Tool CLI usati dagli operatori (admin, velox). Stessa revisione del server:
# un bin/admin vecchio produce diagnosi contro un contratto che non esiste più.
build-tools: check-clean-tree go-version-check
	@mkdir -p bin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -o bin/admin ./cmd/admin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -o bin/velox ./cmd/velox
```

In `pipelinegen_deploy.sh::step_build`, dopo `make build-server`:

```bash
log "build: make build-tools"
"$MAKE_BIN" -C "$ROOT_DIR" build-tools
TOOLS_SHA="$(sha256sum "$ROOT_DIR/bin/admin" "$ROOT_DIR/bin/velox")"
log "build: tools $TOOLS_SHA"
```

Il deploy diventa attribuibile: server e CLI sono costruiti dallo stesso
commit, e il log lo prova. In alternativa, sostituire `build-server` con
`make build` (costruisce anche `worker`), ma è più lento e include Rust: la
target dedicata è preferibile.

### 11.5 Rimedio — passo 3: transcript, fallback auto-caption esplicito

1. In `subtitles_fetch.go`, dopo il primo tentativo con `--sub-langs` configurato
   e nessun VTT trovato, eseguire **un** secondo tentativo bounded:
   ```
   --write-auto-subs --sub-langs "all" --skip-download
   ```
   Limiti: solo sottotitoli automatici, massimo N file (es. 10 lingue),
   cache nella stessa `cacheDir`, poi scegliere:
   - il VTT nella lingua richiesta (`language` query, se presente);
   - altrimenti il primo VTT la cui lingua coincide con `media.multilingual`;
   - altrimenti il primo per ordine alfabetico, **etichettato** con la sua
     lingua reale (il codice già estrae il token dal filename).
2. Se anche il secondo tentativo non produce nulla, il 404 deve includere le
   lingue disponibili:
   ```json
   {"error":"no transcript available","available_subtitle_languages":["it","en"],"reason":"configured_languages_missing"}
   ```
   Ottenere l’elenco con `yt-dlp --list-subs` (solo metadati, nessun download).
3. Aggiungere `source_type: "auto_caption"` nel bundle restituito: il
   chiamante sa che il testo non è manuale e può decidere se usarlo per il
   render. Non presentarlo mai come `whisper`/manuale.
4. Test:
   - `TestTranscriptFallsBackToAutoCaptions` — config `it,en`, video con solo
     auto `it` → 200 con `source_type=auto_caption`.
   - `TestTranscript404ListsAvailableLanguages`.
   - `TestTranscriptPrefersRequestedLanguage`.
   - `TestTranscriptDoesNotDownloadWhenManualTrackExists` (fast path).

### 11.6 Verifica e criteri

```bash
cd refactored
go test ./internal/platform/youtube ./internal/capabilities/assets/youtube -run 'Transcript' -count=1
bash -n scripts/submit-and-poll.sh
# deploy dry-run: il log deve mostrare build-tools e gli sha dei tool
scripts/deploy/pipelinegen_deploy.sh --dry-run 2>&1 | grep -E 'build-tools|tools '
# transcript live su una clip con sole auto-caption
curl -sS "$VELOX_BASE_URL/api/clips/transcript?asset_id=yt_gM_7UnW1YZw_220_228_v1&language=it" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq '.source_type, .cue_count'
```

**Criteri**

- [x] `VELOX_SKIP_LOCAL_PREFLIGHT=1` non può saltare il preflight API (e il
      vecchio flag lo dice). — prova: il gate `/api/script/preflight` è fuori dal
      ramo skippabile; `bash -n scripts/submit-and-poll.sh` ok, il vecchio flag
      stampa il warning e mappa sul nuovo.
- [ ] Il deploy logga gli SHA di `bin/admin` e `bin/velox` e sono dello stesso
      commit del server. — codice: `build-tools` + log SHA in `step_build`;
      dry-run mostra `make build-server + build-tools`. La prova reale richiede il
      deploy.
- [x] Una clip con sole auto-caption italiane restituisce 200 con cue e
      `source_type=auto_caption`. — prova:
      `TestTranscriptFallsBackToAutoCaptions` (fallback `--sub-langs all`,
      max 10, `auto_caption`).
- [x] Un 404 elenca le lingue disponibili. — prova:
      `TestTranscript404ListsAvailableLanguages`,
      `TestAvailableSubtitleLanguagesListsCodes`.

---

## 12. Errori operativi dell’agente (non codice, ma vanno resi impossibili)

Questi non si “fixano” nel server, ma il ticket li registra perché sono
costati tempo quanto i bug. Ogni voce ha una contromisura concreta.

| # | Errore | Contromisura |
|---|---|---|
| 1 | Diagnosi “coda TTS lenta” per 25 min mentre erano i render GPU | Heartbeat separati (già in `06305b091`); regola: non attribuire una fase senza `lane_wait/render_ms` |
| 2 | Durate clip copiate a mano (14000ms su clip da 17/48/55s) | `duration_ms: 0` = catalogo (punto 2) + preflight bidirezionale |
| 3 | Nessun frame di prova prima del longform (scanlines) | warning al submit (punto 7) + `velox preview-frame` |
| 4 | Confusione host 57 / RenderingGen locale | Documento ruoli host in `docs/operations/…`; non dedurre dal nome host |
| 5 | 3 longform in parallelo | lane longform (punto 6) |
| 6 | `ffprobe -count_frames` su 35 file, query SQLite con colonna inesistente | Usare il catalogo Postgres e i comandi `velox`; nessun probe massivo ad-hoc |
| 7 | `VELOX_SKIP_PREFLIGHT=1` sistematico | flag separati + warning (punto 8) |

---

## 13. Cosa NON rifare (già chiuso su HEAD)

Per non duplicare lavoro già pagato:

1. **Worker 57 ffprobe killed** — risolto e distribuito a metà sessione
   (`e3d98a64`/`9fe52318`); i 3 video finali sono arrivati su Drive.
2. **GC concorrente / frammenti in uso** (`1b2c1272…`) — chiuso con
   `9533b0d39` + `19e367c7a` (lock per data-dir e protezione cache).
3. **Runner preflight sottotitoli brief** — chiuso con `25b89cb95`; manca solo
   l’HTTP (punto 4).
4. **Osservabilità `scene_ready_wait` + timings** — `dbbd93485`, `06305b091`,
   `19e367c7a`.
5. **Seconda identità avcC NVENC** — registro e gate in `ac5c0142c`; manca solo
   la prova end-to-end sul Master 51 (vedi
   `perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md`).
6. **Transcript asset non-YouTube** — `AssetTranscriptResolver` esiste già;
   il punto 8 riguarda solo il fallback auto-caption e il 404 diagnostico.

---

## 14. Ordine, dipendenze, stima

| Ordine | Fix | Dipende da | Stima | Rischio |
|---|---|---|---|---|
| 1 | Punto 4 (preflight sottotitoli condiviso) | — | 0,5 g | basso (sposta un adapter) |
| 2 | Punto 3 (copertura visuale) | — | 0,5 g | basso (solo submit) |
| 3 | Punto 2 (finestra clip) | punto 3 per i payload | 1 g | medio (semantica nuova) |
| 4 | Punto 1 (soft floor + cache) | — | 1,5 g | medio (tocca il core gen) |
| 5 | Punto 5 (destination) | — | 0,5 g | basso |
| 6 | Punto 6 (lane longform) | deploy multi-processo? | 1 g | medio |
| 7 | Punto 8 (tooling/transcript) | — | 1 g | basso |
| 8 | Punto 7 (scanlines/preset) | — | 0,5 g | basso |

**Regola:** ogni punto è un commit separato con i suoi test. Non accorpare
punto 1 e 2: sono due contratti diversi e un rollback deve poterli separare.

---

## 15. Verifica finale della wave

```bash
cd refactored
export GOCACHE=$PWD/.gocache-verify GOFLAGS=-buildvcs=false
go build ./...
go test ./internal/capabilities/scripts/usecase/gencore \
        ./internal/capabilities/scripts/payloadcheck \
        ./internal/capabilities/script \
        ./internal/capabilities/cliprender/... \
        ./internal/capabilities/scripts/jobs \
        ./internal/platform/youtube \
        ./internal/kernel/script -count=1
make verify-deliverables
make verify-clean-build
```

**Prova end-to-end (dopo il deploy):**

1. v3 → 422 con 6 `SCENE_WITHOUT_VISUAL_SOURCE`;
2. v8/v9d → 422 con `CLIP_DURATION_MISMATCH`;
3. v2 → 422 con `SOURCE_SUBTITLES_UNUSABLE` (o `SOURCE_SUBTITLES_OUT_OF_WINDOW` se i cue sono fuori finestra);
4. v7 con un segmento modificato → ≥89 cache hit e nessun word-count kill;
5. 3 longform insieme → 1 RUNNING, 2 in attesa, nessun lease scaduto;
6. batch object_store con `subfolder_name` → 400 e 0 job;
7. un payload con scanlines 0.08/0.12 → warning `EFFECT_NEARLY_INVISIBLE`.

Solo quando 1–7 sono allegati con output, il ticket può passare a **CHIUSO**.

### 15.1 Stato in-repo al 2026-12-09

Verifiche eseguite in questo checkout (nessun deploy, nessun job live):

```bash
go build ./...                                   # OK
go test ./internal/capabilities/scripts/usecase/gencore \
        ./internal/capabilities/scripts/payloadcheck \
        ./internal/capabilities/script \
        ./internal/capabilities/cliprender/... \
        ./internal/capabilities/scripts/jobs \
        ./internal/platform/youtube \
        ./internal/kernel/script -count=1        # OK
make verify-deliverables                         # OK (1 ledger)
make verify-clean-build                          # OK
bash -n scripts/submit-and-poll.sh               # OK
bash scripts/deploy/pipelinegen_deploy.sh --dry-run  # pianifica build-tools + SHA tool
```

Tutti i rimedi P0-1…P2-8 hanno codice + test in-repo. Restano **solo** le prove
che richiedono il Master 51 / worker 57 o un replay reale con LLM:
preflight HTTP su v2/v3/v8/v9d, 3 longform concorrenti con wall e lease, SHA dei
tool dopo un deploy reale, 89/90 cache hit su v7, e la lista 1–7 qui sopra con
gli output allegati.

### 15.2 Prove HTTP eseguite il 2026-12-10 (Producer `cf26d5618`)

Comando comune:

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh <payload> garlasco <key> 60 --allow-server-revision
```

| Payload | Exit | Output verificato |
|---|---:|---|
| `garlasco-ris-longform-20261209-v3.generate.json` | 1 | **6× `SCENE_WITHOUT_VISUAL_SOURCE`**, 2× `EFFECT_NEARLY_INVISIBLE` |
| `garlasco-ris-longform-20261209-v8.generate.json` | 1 | **2× `CLIP_DURATION_MISMATCH`** |
| `garlasco-saviano-longform-v9d.generate.json` | 1 | rifiutato prima del mismatch: asset YouTube non assembly-ready (`timestamp iniziale video non misurato`) |
| `garlasco-ris-longform-20261209-v2.generate.json` | 1 | rifiutato prima del predicato sottotitoli: 6× `SCENE_WITHOUT_VISUAL_SOURCE`, 2× `EFFECT_NEARLY_INVISIBLE`; nessun `SOURCE_SUBTITLES_*` |

Prove 1, 2 (parziale: v8) e 7 del §15 hanno quindi l'output HTTP. Le prove 2
(v9d), 3 (v2), 4 (89/90 cache hit), 5 (3 longform) e 6 (batch `subfolder_name`)
restano aperte: le prime due richiedono di ri-indicizzare gli asset YouTube
`yt_*` non assembly-ready; la 4 e la 5 richiedono un replay reale con LLM e la
lane longform libera; la 6 richiede il payload batch object_store.

**SHA dei tool dopo il deploy (Producer `73329a0e0`, 2026-12-10 20:59 UTC):**

```text
57bbfaa406726f714e3e3fc7c7660f5743e3b26e1c87802976bb4b9031f27908  bin/pipelinegen
d19c0b2373ca257e1548aa10e6ab2dced340ee2bacc73521c9d443ad5f585df6  bin/semantic-engine
0057e6a9f72ebac1f34e2486f9b78023b186b6479e37564bb974cc21a0dcfa54  bin/pipelinegen-muscles
```

`/health` riporta `git_commit=73329a0e0`, `git_dirty=false`; `/ready` è HTTP
200. Il canary final job di P0-7 è stato interrotto da un deploy esterno dirty
e da un cleanup (`context canceled` a `COMPILING_AUDIO`), non dal difetto
sottotitoli.
