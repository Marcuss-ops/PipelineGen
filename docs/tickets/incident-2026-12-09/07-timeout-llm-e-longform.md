# 07 — Timeout e hang nella generazione testi: 3 minuti fissi, 10m37s appeso, tetto 220 parole incompatibile con i 30 minuti

**Data:** 2026-12-09
**Priorità:** P1 (blocca il long-form e produce script degradati)
**Area:** `refactored/internal/app/modules/script/scene_text_generator.go`,
`internal/platform/ollama/`, `internal/capabilities/scripts/payloadcheck/payloadcheck.go`
**Stato:** RISOLTO — watchdog idle sui token, deadline per chiamata, cap globale del run e long-form nativo a beat (`script_params.auto_beats`); test dedicati verdi. Residuo operativo: deploy.

> **Esito 2026-12-09.** La chat Ollama è ora **streamed** (`client_core.go`):
> `decodeChatStream` riarma un watchdog a ogni frame e cancella la richiesta
> dopo `VELOX_OLLAMA_STREAM_IDLE_TIMEOUT` (default 30 s) di silenzio, con
> `VELOX_OLLAMA_FIRST_TOKEN_TIMEOUT` (default 5 min) per il cold start.
> `ErrStreamStalled` non è ritentato. L'attesa in coda ha un budget separato
> (`VELOX_OLLAMA_ADMISSION_TIMEOUT`, default 60 s): saturazione ≠ inferenza.
> Il messaggio `SEGMENT_TARGET_TOO_LARGE` nomina le remedy senza suggerire di
> accorciare il video. Prove: `go test ./internal/platform/ollama/...`,
> `go test ./internal/capabilities/scripts/payloadcheck`.
>
> **Beat long-form (chiuso il 2026-12-09).** `scriptpkg.PlanBeats(total, 220)`
> partiziona il budget (900 → `[220 220 220 240]`, somma conservata) e
> `script_params.auto_beats=true` è il flag che la attiva: payloadcheck non
> rifiuta più `SEGMENT_TARGET_TOO_LARGE` ma emette `BEATS_PLANNED` con il piano,
> e il generatore esegue una chiamata per beat, in sequenza, passando l'ultimo
> periodo narrato come contesto di continuità (in `Guidelines`, così il
> fingerprint/cache key di due beat con lo stesso budget non collidono). I testi
> vengono concatenati e convertiti in UN solo scene come prima; un beat fallito
> fallisce il segmento con `BEAT_GENERATION_FAILED` e l'indice, mai un testo
> troncato. Il cap globale è ora `VELOX_SCRIPT_TOTAL_TIMEOUT` (default 45m,
> valori sotto 1m ignorati), applicato all'intera fase di testo dell'item, da cui
> derivano tutte le deadline per chiamata. Prove:
> `go test ./internal/kernel/script -run PlanBeats`,
> `go test ./internal/capabilities/scripts/payloadcheck` (incluso
> `payloadcheck_auto_beats_test.go`), `go test ./internal/app/modules/script`,
> `go build ./...`.
**Evidenza:**
`job_1796800587457787190_a41c44e9` → `PROVIDER_TIMEOUT` dopo 3m0s;
`job_1796800951669398744_dfaf2374` → bloccato 10m37s su script 1/6
(`gemma4:e4b`) senza fallire;
payload da 30 min (850–900 parole/scena) bocciati con
`SEGMENT_TARGET_TOO_LARGE` (ceiling 220).

---

## 1. Cause distinte

1. **Timeout unico e fisso.** `defaultSceneGenerationTimeout = 3 * time.Minute`
   (`scene_text_generator.go:128`) copre insieme attesa in coda e generazione.
   Un modello che produce 200 parole in 4 minuti viene ucciso; un modello
   impallato che non produce nulla resta appeso se il ctx non viene applicato
   al transport o se i retry ripartono.
2. **Nessun idle timeout.** Non esiste un timer "nessun token per N secondi".
   Il caso 10m37s è un hang del modello, non una generazione lenta.
3. **Tetto 220 parole.** È un limite del modello piccolo, corretto come
   protezione, ma non ha una via d'uscita per il long-form: l'unica alternativa
   è `source_text_verbatim`, che l'agente non ha usato.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Watchdog idle sul flusso Ollama

Il timeout deve misurare **l'inattività**, non il tempo totale.

Nel client Ollama (`internal/platform/ollama/client`), avvolgere la lettura
dello stream:

```go
const defaultStreamIdleTimeout = 30 * time.Second

type idleReader struct {
    r      io.Reader
    timer  *time.Timer
    cancel context.CancelFunc
    d      time.Duration
}

func (ir *idleReader) Read(p []byte) (int, error) {
    n, err := ir.r.Read(p)
    if n > 0 {
        ir.timer.Reset(ir.d) // ogni token riarma il watchdog
    }
    return n, err
}

func (ir *idleReader) start() {
    ir.timer = time.AfterFunc(ir.d, func() {
        ir.cancel() // il ctx della richiesta muore con un errore tipizzato
    })
}
```

Regole:

- `OLLAMA_STREAM_IDLE_TIMEOUT` (default `30s`, minimo `5s`).
- Allo scadere, l'errore restituito è
  `PROVIDER_STALLED: nessun token per 30s`, distinto da
  `PROVIDER_TIMEOUT`.
- Nessun retry automatico su `PROVIDER_STALLED`: un modello impallato non
  migliora riprovando; si passa al modello successivo o si fallisce subito.

### Passo 2 — Separare attesa in coda e generazione

In `scene_text_generator.go`:

1. `admissionCtx` con `OLLAMA_ADMISSION_TIMEOUT` (default `60s`): copre solo
   l'attesa dello slot (`OLLAMA_MAX_LOADED_MODELS=1`).
2. `generationCtx` con budget proporzionale al lavoro:

```go
budget := 3 * time.Minute
if words := segment.TargetWords; words > 0 {
    // 220 parole in 3 minuti è il caso piccolo; sopra, si scala.
    scaled := time.Duration(float64(words)/220.0*180.0) * time.Second
    if scaled > budget {
        budget = scaled
    }
}
if budget > 15*time.Minute {
    budget = 15 * time.Minute // cap per segmento
}
```

3. Cap globale del run (`VELOX_SCRIPT_TOTAL_TIMEOUT`, default `45m`): nessun
   job può restare appeso oltre.
4. I due ctx non si sommano: l'attesa in coda non consuma il budget di
   generazione, e viceversa.

### Passo 3 — Generazione gerarchica a micro-beat (long-form nativo)

Quando `target_words > 220` e il modello è piccolo e il testo **non** è
verbatim, spezzare in beat invece di rifiutare:

```go
// 850 parole -> 4 beat da ~213
func planBeats(totalWords, maxWords int) []int
```

Procedura per ogni segmento:

1. Generare il **sommario del capitolo** (1 frase, dal topic/brief).
2. Per ogni beat `i`:
   - prompt = sommario + ultimo periodo del beat precedente + istruzione
     "non ripetere fatti già narrati, avanza la storia";
   - target = min(220, remaining);
   - il testo prodotto viene concatenato e il sommario aggiornato con
     `summarize(beat)` (stessa chiamata, budget ridotto).
3. Validazione finale: conteggio parole entro ±10%, nessuna frase duplicata
   (shingle da 8 parole), nessun ritorno al topic già chiuso.
4. Se un beat fallisce, il segmento fallisce con `BEAT_GENERATION_FAILED` e
   l'indice del beat: non si consegna un testo troncato.

Attivazione:

- `script_params.auto_beats=true` → il generatore spezza automaticamente.
- In assenza del flag, `SEGMENT_TARGET_TOO_LARGE` resta un errore, ma il
  messaggio deve offrire le tre vie d'uscita (vedi Passo 4).

### Passo 4 — Messaggio utile, mai "riduci la durata"

In `payloadcheck.go:209-211` sostituire il testo:

```text
SEGMENT_TARGET_TOO_LARGE: segment "s1" target=900 exceeds the small-model
comfort ceiling 220. Non ridurre la durata del video: usa
source_text_verbatim=true (prosa già scritta), un modello large/cloud, oppure
script_params.auto_beats=true per generare 4 beat da ~220 parole con stato
progressivo.
```

Il messaggio deve citare la durata richiesta e il numero di beat calcolato:
l'operatore vede subito che il video resta da 30 minuti.

### Passo 5 — Diagnostica

Aggiungere al report del run:

- `generation.model`, `generation.beats`, `generation.tokens_in/out`,
  `generation.first_token_ms`, `generation.inter_token_p95_ms`,
  `generation.idle_timeouts`.
- Su `PROVIDER_STALLED`, includere l'ultimo token ricevuto e il prompt hash:
  senza questi dati il hang non è riproducibile.

### Passo 6 — Test

```bash
cd refactored
go test ./internal/platform/ollama/... -run 'Stream|Idle|Timeout' -count=1
go test ./internal/app/modules/script -run 'SceneText|Beat|Timeout' -count=1
go test ./internal/capabilities/scripts/payloadcheck -count=1
```

Casi:

- server finto che invia 3 token e poi tace → errore `PROVIDER_STALLED` in
  ~30s, non 10 minuti;
- server finto che risponde in 4 minuti con 200 parole → nessun timeout
  (budget scalato);
- `planBeats(900, 220)` → `[220,220,220,240]` e somma corretta;
- payload 900 parole senza flag → errore con le tre remedy;
- payload 900 parole con `auto_beats` → 4 chiamate, nessuna ripetizione
  (shingle overlap < 10%).

---

## 3. Criteri di accettazione

- [ ] Nessun job resta appeso più di `idle_timeout` senza token.
- [ ] `PROVIDER_STALLED` è distinto da `PROVIDER_TIMEOUT` e non viene
      ritentato.
- [ ] Un segmento da 900 parole è generabile in modo nativo (beat) senza
      ridurre la durata del video.
- [ ] Il messaggio `SEGMENT_TARGET_TOO_LARGE` non suggerisce mai di accorciare
      il video.
- [ ] Il cap globale del run è rispettato anche con 6 segmenti lunghi.

## 4. Rischi

- **Rischio:** i beat producono ripetizioni. **Mitigazione:** sommario
  progressivo + shingle check + test di overlap.
- **Rischio:** l'idle timeout uccide un modello lento ma vivo.
  **Mitigazione:** 30s senza **alcun** token è hang, non lentezza; il budget
  totale resta separato e scalato.
- **Rollback:** `OLLAMA_STREAM_IDLE_TIMEOUT=0` disattiva il watchdog (solo per
  diagnostica, non in produzione).
