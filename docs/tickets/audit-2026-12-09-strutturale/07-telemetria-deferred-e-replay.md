# 07 — Telemetria, DEFERRED e replay: leggere i dati che già esistono

**Data:** 2026-12-09
**Priorità:** P1 (diagnosi) / P2 (ottimizzazione)
**Copre:** D2 (classificazione DEFERRED/FAILED), D4 (Ollama residente e budget
CPU), D5 (replay end-to-end con fault injection)
**Area:** `internal/platform/observability/`, `internal/kernel/observability/`,
`internal/capabilities/scripts/jobs/`, `internal/platform/ollama/`,
`scripts/tools/critical_path_classify.py`, `scripts/run_weekly_scorecard.sh`
**Stato:** la strumentazione c'è; mancano tre campi e una semantica.

---

## 1. Cosa esiste già (non va reinstallato)

| Tabella / strumento | Contenuto |
|---|---|
| `run_observability` | `wall_time_ms`, `active_ms`, `blocked_ms`, `accumulated_operation_ms`, `queue_wait_ms`, `counters_json`, `children_json` |
| `run_stage_observations` | per stage: `items_input/completed/failed`, `bytes_processed`, `cache_status` |
| `run_operation_observations` | per operazione: `duration_ms`, `queue_wait_ms`, `cache_hit`, `strategy`, `input_codec`/`output_codec`, `output_duration_ms`, `cpu_user_ms`/`cpu_system_ms` |
| `run_artifact_checkpoints` | stato per artifact |
| `scripts/tools/critical_path_classify.py` | percorso critico |
| `scripts/run_weekly_scorecard.sh` | scorecard settimanale |

La somma delle operazioni concorrenti può superare il wall time: **non** si
calcola il totale sommando le durate.

---

## 2. D2 — Un'attesa non è un fallimento

### 2.1 Il fatto

Un job remoto che sta ancora renderizzando dopo 60 s non è fallito. Nel modello
attuale un polling non disponibile e un tentativo differito finiscono nello
stesso secchio dei fallimenti, ed è così che 400 minuti sono stati attribuiti a
"FAILED" (92,7% del tempo terminale registrato).

### 2.2 Cosa esiste

- `job.DeferredAfter(delay, reason)` e `OutcomeDeferred` nel worker;
- `WorkerJobDeferredTotal` (metriche per job_type e stato finale);
- il watchdog del prefetch già corretto (`9305d11`) per non consumare i
  tentativi durante una ripresa.

### 2.3 Cosa è già implementato (verificato nel repo)

Il percorso remoto distingue già i due esiti:

- `ErrFinalJobPending` → `deriveErrorCode` produce il codice stabile
  `REMOTE_RENDER_PENDING` **prima** delle euristiche sui messaggi (che
  altrimenti lo avrebbero chiamato `PROVIDER_TIMEOUT`);
- `runner_lifecycle.go` incrementa `receipt.Yields`, salva il checkpoint e
  rilascia l'attesa (`failRunWithRetry`);
- `incompleteRunError` traduce una run non completata in `job.DeferredAfter`
  quando la classe è ritentabile, quindi lo **step** del job è `DEFERRED`
  (`statusDeferred`) e non `FAILED`;
- un worker fermato (`job.WorkerStopped`) non scrive `FAILED`: lascia la run al
  checkpoint per la ripresa differita.

**Residuo reale:** la *run ledger* resta `FAILED` con codice
`REMOTE_RENDER_PENDING`. Il job è differito, la run no. La correzione minima,
senza cambiare lo schema, è un campo derivato nel report
(`deferred: true` quando `error_code=REMOTE_RENDER_PENDING`) e un conteggio
separato nella scorecard; un nuovo stato `DEFERRED` nella tabella run
richiederebbe una migrazione e l'aggiornamento di tutti i lettori, quindi non
va fatto per un problema di sola lettura.

### 2.4 Regola da applicare ovunque

| Situazione | Stato corretto | Retry |
|---|---|---|
| provider ha risposto con errore definitivo | `FAILED` | no |
| provider non raggiungibile, timeout di rete | `DEFERRED` | sì, con backoff |
| job remoto ancora in esecuzione | `RUNNING` (non terminale) | no, si continua a osservare |
| polling non disponibile | `DEFERRED` | sì, ma non consuma il budget di tentativi |
| artefatto valido, pubblicazione fallita | `DELIVERY_RETRY` | sì, senza render |

Criterio: nessun job con `failure_stage=render` e causa "timeout di polling";
il conteggio `WorkerJobDeferredTotal` cresce nei casi di rete, non nei casi di
errore definitivo.

### 2.5 Campi mancanti (senza nuovo database)

**Implementati** in `internal/capabilities/scripts/performance/waste.go` e
proiettati da `admin job-timings` (testo e JSON, per job e aggregato):

| Campo | Come viene contato |
|---|---|
| `render_requests` | operazioni `render` |
| `render_unique` | identità = `source_sha256 + output_duration_ms + strategy` |
| `render_cache_hits` | `render` con `cache_hit` |
| `canonical_reencode_ms` | somma delle operazioni `encode` |
| `bytes_transferred` | `bytes` di `upload`/`download`/`objectstore_upload`/`drive_publish` |
| `delivery_retry_count` | `attempts-1` su `publish`/`drive_publish` |

Sono **conteggi**, non durate: non entrano nella tabella delle fasi e non si
sommano al wall time. `duplicate_renders = render_requests - render_unique` è il
numero con cui si giudica il coalescing.

**Implementati anche i due derivati** (`residency.go`):

| Campo | Sorgente | Regola |
|---|---|---|
| `model.warm_ms` / `warm_operations` | operazioni `warm` di Ollama | zero operazioni = nessun caricamento, non 0 ms misurato |
| `critical_path.total_ms` / `measured` / `stages` | `SceneTimeline.CriticalPath()` | catena più lunga sul DAG per scena, **senza** sommare lavoro concorrente; nessuna timeline persistita → `measured=false` |

Nell'aggregato compaiono come `model_warm` e `critical_path` (`PhaseStats`:
min/median/p95/max) e contribuiscono **solo** i job che hanno misurato il
fatto: un job senza warm o senza timeline non entra come zero. Nel testo:

```text
critical path: 8.00s median (p95 8.00s, 1 jobs) | model warm: 1.00s median (p95 3.00s, 2 loads)
```

Regola: si aggiungono **campi** alle osservazioni esistenti, non un nuovo
database e non un log per frame.

---

## 3. D4 — Ollama residente e budget CPU

### 3.1 Dato

Warm-up medio misurato: **118,8 s**. Se il modello viene scaricato e ricaricato
a ogni richiesta, quel tempo si paga più volte per job.

### 3.2 Regole

1. **Modello residente per batch omogenei**: non alternare modelli piccoli e
   grandi dentro lo stesso job se non necessario.
2. **Concorrenza 3 solo se** coerente con il `GenerationGate` esistente e con la
   memoria disponibile; altrimenti si resta a 1–2.
3. **Watchdog per inattività, non timeout globale**: un modello che sta ancora
   elaborando il prompt iniziale non va interrotto. Il watchdog deve misurare
   l'assenza di avanzamento (token), non il tempo totale.
4. **Quattro timeout distinti**: per tentativo, per assenza di avanzamento,
   budget complessivo dei retry, cancellazione del job.
5. **`force_refresh: false`** nei retry: non è un rimedio.

### 3.3 Misura

```bash
# warm-up: due richieste consecutive allo stesso modello
for i in 1 2; do
  /usr/bin/time -f "run$i %e s" curl -sS "$OLLAMA/api/generate" \
    -d '{"model":"<modello>","prompt":"ping","stream":false}' >/dev/null
done
# il secondo run è il warm-up residuo; se ~118 s, il modello non resta residente
journalctl -u ollama --since -10min | grep -i 'load\|evict'
```

Criterio: seconda richiesta < 5 s; nessun `evict` durante un job; nessun
`OLLAMA_*` che riduca il keep-alive sotto la durata del job.

---

## 4. D5 — Replay end-to-end con fault injection

I test di accettazione dell'audit §20, con il modo concreto di provocarli. Sono
test di certificazione: si eseguono una volta per release, non su ogni video.

| # | Caso | Come provocarlo | Atteso |
|---|---|---|---|
| 1 | sottotitoli invalidi | payload con clip i cui cue sono fuori finestra | 422 `SOURCE_SUBTITLES_OUT_OF_WINDOW` (ticket 01) |
| 2 | ingresso GOP incompatibile | clip con `source_in` non allineato | rifiuto o piano allineato (ticket 02/A5) |
| 3 | render equivalente ripetuto | due scene con stesso clip/testo/finestra | un solo render fisico |
| 4 | riavvio dopo testo e TTS | kill del servizio a metà render | nessuna nuova chiamata LLM/TTS |
| 5 | timeout pubblicazione | proxy che rallenta l'upload oltre il timeout | artifact preservato, delivery riprende |
| 6 | Objectstore con oggetto eliminato | cancellare lo sha dal CAS | recupero selettivo o errore con rimedio |
| 7 | worker con probe interrotto | kill di ffprobe durante il probe | artifact certificato non perso |
| 8 | secondo processo PipelineGen | avvio manuale sulla stessa data dir | avvio rifiutato |
| 9 | 429/409 | proxy che risponde 429/409 | retry/riconciliazione, 0 nuovi render |
| 10 | video 35–50 min | payload con contratto durata | durata dentro la banda |
| 11 | batch multi-video | 3 payload in sequenza | 3 deliverable tracciati |
| 12 | deploy cross-repo | release + worker + chronon | SHA e versione verificabili |

### 4.1 Tre canary rappresentativi

1. **stock-only**: verifica il percorso veloce (4–6 min attesi).
2. **35–50 min con molte clip elaborate**: verifica il carico reale.
3. **ripetizione dello stesso job**: verifica la cache (secondo run più veloce,
   `render_cache_hits > 0`).

### 4.2 Come si registra l'esito

Per ogni caso: comando, output, `run_id`, e la metrica che lo prova. Un caso
senza metrica è "non eseguito", non "passato".

---

## 5. Criteri di accettazione

- [ ] `DEFERRED` distinto da `FAILED` in tutti i percorsi (polling, rete,
      provider) con test.
- [x] Sei campi di spreco proiettati da `job-timings` (conteggi, non durate).
- [x] `model_warm_ms` e `critical_path_ms` nel report (per job e aggregato,
      con `measured` esplicito per la timeline assente).
- [ ] `job-timings` mostra il collo di bottiglia corrente, non la somma delle
      operazioni.
- [ ] Ollama: seconda richiesta < 5 s, nessun evict durante un job.
- [ ] Watchdog per inattività che non interrompe un prompt in elaborazione.
- [ ] I 12 casi di fault injection eseguiti e allegati al ticket di release.
- [ ] Tre canary eseguiti con numeri, non con impressioni.

## 6. Rischi

- **Watchdog troppo aggressivo**: uccide un modello lento ma corretto e brucia
  il budget di retry.
- **Campi in `metadata_json` non indicizzati**: vanno bene per diagnosi, non per
  query frequenti; se servono dashboard, si promuovono a colonne con una
  migrazione.
- **Replay su host con drift**: un canary eseguito su una SHA diversa da quella
  dichiarata non certifica nulla.
