# 02 — TTS Remy: 907 s per scena quando il provider si blocca, e un secondo run intero per riprovare

**Data:** 2026-12-07 (UTC)
**Priorità:** P1 — 15–20 minuti di attesa certa in un solo job
**Area:** `refactored/internal/app/modules/voiceover/build_bundles_voiceover_rate_limits.go`
(`retryableTTSProvider`), timeout `VELOX_VOICEOVER_TTS_TIMEOUT_SEC`
**Spreco:** Attese (Waiting) + Difetti (Rigenerazioni)
**Stato:** PARZIALE (2026-12-08) — il probe pre-fan-out esiste (commit
`14e44879f`): una sintesi di prefisso con la voce reale, budget 30 s
(`VELOX_VOICEOVER_TTS_PROBE_TIMEOUT_SEC`, 0 disabilita), e il fanout fallisce
tutte le scene con `PROVIDER_UNAVAILABLE` prima di eseguirne una. Il retry è
già per chunk (`chunkedTTSProvider` avvolge il provider retryable), ma un chunk
che esaurisce i tentativi ricade ancora sulla sintesi dell'intera scena: il
criterio “1+1 chiamate” resta aperto perché cambiare quel fallback richiede la
certificazione byte/loudness prevista dal ticket.
**Impatto misurato:** job `0e9c9ef5` 32,6 min, di cui **15 min 07 s** spesi nel
primo tentativo fallito e **300 s** in un chunk fallito al secondo tentativo.

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Attese + Difetti (rigenerazioni) |
| Frequenza | per evento di provider appeso: 1 job su 4 del 7/12 mattina |
| Tempo cumulato | 907 s × 6 scene + 300 s = ~19 min nel job `0e9c9ef5`; 45,6 min nel job `288723ad` |
| Impatto critical path | diretto: il voiceover è la fase più lunga (527 s) e il retry la raddoppia |
| Eliminabile completamente? | no il guasto del provider; sì l'attesa di 907 s (probe + abort anticipato) |
| Riutilizzabile? | sì: i 6 chunk sani non vanno rigenerati |
| Parallelizzabile? | già parallelo (6 scene); il probe va fatto **prima** del fan-out |
| Dipendenze | provider Remy, gate lingua, checkpoint audio |
| Sforzo | M (probe + retry per chunk + metrica) |
| Risparmio atteso | −15 min per evento di blocco e −300 s di rigenerazione per chunk fallito |

## Sintomo

Nella run `run_1796632658757847206_9f307362ebb3` (tentativo 1 del job
`job_1796632658565080498_0e9c9ef5`) **tutte e sei** le sintesi falliscono con lo
stesso errore, dopo ~907 s ciascuna, in parallelo:

```
stage=tts retryable=retryable: retryableTTSProvider.Synthesize:
all 3 attempts failed: synthesize request failed:
Post "http://127.0.0.1:40679/synthesize": context deadline exceeded
```

Nessuna scena riesce; la run fallisce dopo 15 m 07 s e il job viene ritentato da
capo. Al secondo tentativo (`run_1796633572198306147_34fe30522e25`) una scena
paga ancora `300.016 ms` e fallisce, le altre sei riescono in 114–286 s; il
`voiceover` costa 527 s. Job totale: **32,6 min** (`duration_ms = 1.042.983`).

Un secondo job della stessa mattina, `288723ad`, fallisce del tutto:
`PROVIDER_TIMEOUT` dopo 3 tentativi e 45,6 min.

## Evidenza misurata

| Run | `synthesize` | Esito |
|---|---|---|
| `9f307362ebb3` (tentativo 1) | 6 × 907.341–907.359 ms | tutti `failed` |
| `34fe30522e25` (tentativo 2) | 114.590 / 198.008 / 258.208 / 261.664 / 269.084 / 285.864 / **300.016 failed** | 6 ok, 1 failed |
| job `288723ad` | `PROVIDER_TIMEOUT` su `scene-3-sanremo` dopo 3 tentativi | job FAILED 45,6 min |

Il conto dei 907 s è esattamente `3 × 300 s + backoff (2 s + 4 s)`: il timeout
configurato è `VELOX_VOICEOVER_TTS_TIMEOUT_SEC=300` (env del processo,
verificata) e `maxRetries=3`.

Il codice (`build_bundles_voiceover_rate_limits.go:155-200`) riprova la **stessa**
`TTSInput` con lo stesso `ctx`, con `retry.Do` e `IsRetryable: retry.IsTransient`.
Non esiste una sonda del provider prima del fan-out: sei scene partono insieme e
scoprono il blocco tutte insieme.

## Causa radice

1. **Timeout per tentativo, non per unità di lavoro.** Un provider appeso costa
   il timeout intero a ogni tentativo. Con 6 scene in parallelo la latenza non
   cresce, ma il tempo perso è il massimo (907 s) e viene pagato **prima** di
   scoprire che il run va rifatto.
2. **Unità di retry = scena intera.** `TTSInput` è il testo completo della scena:
   un chunk che fallisce fa rigenerare tutti gli altri. Il secondo tentativo
   dimostra che 6 scene su 7 erano sane mentre una pagava 300 s.
3. **Nessun preflight Remy** (domanda 49 dell'audit): il primo servizio che
   dovrebbe essere interrogato è l'unico che può bloccare tutto il resto.
4. **Nessuna metrica di salute del provider**: `tts` non espone un p95 per
   provider/voce, quindi il blocco si vede solo a posteriori nei 907 s.

## Soluzione (nell'ordine: eliminare, riusare, parallelizzare, ottimizzare)

1. **Eliminare l'attesa inutile**: prima del fan-out delle scene, una singola
   sintesi di prova (testo fisso, ~10 parole, voce `fr-FR-RemyMultilingualNeural`)
   con timeout breve. Se fallisce, il job si ferma subito con
   `PROVIDER_UNAVAILABLE`, senza impegnare NLP, media e render.
2. **Riusare il lavoro sano**: rendere il retry **per chunk** (la pipeline ha già
   `TTSChunkTimeoutSec=90` per il chunk): un chunk fallito viene risintetizzato
   da solo, non l'intera scena.
3. **Parallelizzare in modo controllato**: il probe iniziale può essere seguito
   da un limitatore adattivo (se il primo chunk supera il p95 storico, ridurre il
   fan-out) invece di mandare 6 richieste identiche a un server bloccato.
4. **Misurare**: `voiceover_tts_attempt_seconds{provider,voice,outcome}` e un
   alert quando il p90 supera 2× il baseline (oggi ~114–286 s per scena).

## Vincoli di prodotto (inderogabili)

- Voce **solo** `fr-FR-RemyMultilingualNeural`, niente Diego.
- Il gate lingua italiana resta attivo: il probe non lo sostituisce.
- Nessun aumento indiscriminato della concorrenza TTS come “fix”.

## Criteri di accettazione

- Con il provider Remy bloccato (test controllato), il job fallisce entro
  **60 s** dal probe, non dopo 907 s.
- Un chunk fallito non rigenera gli altri: misurato dal numero di chiamate
  `synthesize` (deve essere 1 + 1, non 6).
- Run identica a `0e9c9ef5`: `voiceover` ≤ 5 min e job totale < 20 min.
- Il gate lingua continua a rifiutare l'audio non italiano.

## Verifica

```bash
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select operation, duration_ms, attempts, status, error_code
  from run_operation_observations
  where operation='synthesize' and run_id='<run nuovo>' order by started_at;"
```

Atteso: nessuna riga da 907 s; il probe compare come operazione separata con
timeout breve.

## Rischi

- Un probe troppo aggressivo può rifiutare un provider lento ma sano: soglia
  iniziale conservativa (30–60 s) e misurata sui dati storici (p95 ~286 s per
  scena intera, ~90 s per chunk).
- Il retry per chunk cambia il contratto di output audio: va certificata
  l'identità del file (stessi chunk, stesso ordine, stesso loudness).

## Stato

PARZIALE — il probe pre-fan-out è implementato e testato con un executor
simulato bloccabile; il retry per chunk esiste già nella catena, ma il suo
fallback whole-scene non è stato cambiato perché tocca il contratto dell'audio
finale e richiede un confronto byte/loudness.

## Evidenza 2026-12-08

- `RunVoiceoverSceneFanout` chiama `ProbeTTSProvider` **una volta** prima di
  eseguire qualsiasi scena; su errore restituisce un `SceneOutcome` failed per
  ogni input con `PROVIDER_UNAVAILABLE`, nell'ordine di input.
- Budget 30 s (`VELOX_VOICEOVER_TTS_PROBE_TIMEOUT_SEC`); `0` disabilita il probe,
  un valore malformato o oltre 60 s torna al default invece di spegnere il gate.
- Il probe usa la voce del batch e un prefisso del testo reale (max 12 parole),
  così il gate lingua ascolta la lingua che il run parlerà davvero.
- Cablaggio: `ProcessVoiceoverItemUseCase.ProbeTTSProvider` sintetizza in una
  directory temporanea (rimossa a fine probe) e `RunVoiceoverSceneFanout` lo
  invoca una sola volta prima di eseguire qualunque scena; su errore nessuna
  scena parte e tutte ricevono `PROVIDER_UNAVAILABLE`.
- Con il budget di default 30 s, il criterio «provider bloccato → fallisce entro
  60 s» è certificato a livello unitario dal test con executor che fallisce
  subito (0 esecuzioni di scena); la prova con Remy reale bloccato resta
  esterna al repository.
- Test: `go test ./internal/capabilities/scripts/adapters/processor/voiceover/
  -run TestSceneFanoutProbe -count=1` e `go test
  ./internal/capabilities/voiceover/service/ -count=1`.
- Limite onesto: il test usa un executor fake, non il provider Remy reale; la
  prova live con provider bloccato e la certificazione del fallback per-chunk
  restano da fare.
