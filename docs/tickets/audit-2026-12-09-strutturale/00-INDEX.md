# Audit strutturale 2026-12-09 — indice e piano di completamento

**Origine:** audit strutturale del 2026-12-09 sulle sette repository
(`PipelineGen`, `RenderingGen`, `Chronon3d`, `VeloxEditiingg`, `InstaeditLogin`,
`VeloxEditing`, `BrainRust`), letto contro il codice di `refactored/` (unico
repository attivo in questo workspace) e i ticket già esistenti.

**Regola:** ogni riga dichiara cosa è **verificato nel repo** e cosa è
**esterno** (host 77/51/57, altre repository). Un item non è chiuso perché
esiste un commit: si chiude con uno SHA **e** un comando con output, oppure
resta aperto con il motivo scritto accanto.

---

## 1. Cosa cambia rispetto all'audit

L'audit elenca 14 famiglie di problemi e 22 attività. Molte erano già state
affrontate dall'incidente del 2026-12-08/09. La differenza vera, trovata in
questa passata, è **una sola classe di falso verde ancora aperta**:

| Classe | Stato reale nel codice | Conseguenza |
|---|---|---|
| Sottotitoli: cue esistenti ma **fuori dalla finestra** resa | **aperta** → corretta in questo audit (ticket 01) | preflight verde, render morto all'83% |
| Probe ffprobe ucciso (A1) | corretto nel codice (worker `d24448bd`), deploy esterno | recupero manuale se il worker non è aggiornato |
| Split-brain (A3) | corretto: `internal/platform/proclock` + `runtimefacts`, test di esclusività | resta la prova live su systemd |
| GOP grid (A5) | corretto: invariante + certificazione avcC (`ac5c0142c`) + property test; il test ha trovato un secondo difetto (clamp con `source_in` non nullo), corretto | — |
| Cache Objectstore (A6) | corretto: `ensureCertifiedFinalJobObjectStored` fa HEAD prima della firma | resta la matrice di retention come policy scritta |
| Budget di staging (A7) | **corretto**: il passo quota/disco era uno stub fail-open; ora cap per artifact, floor prima e dopo la scrittura e prenotazione per job con scadenza, rilasciata alla consegna | il client calcola ancora lo spazio per conto suo (ticket 08 §3.3) |
| Coalescing burn-in (B1) | **chiuso**: la causa era il sigillo tardivo della durata, non il coalescer | nessun codice da scrivere (perf/03) |
| Contatori `scene_ready_wait` (D1) | corretto: tre barrier + ticker 25 s (perf/05) | resta la lettura nei job nuovi |
| DEFERRED vs FAILED (D2) | parziale: `job.DeferredAfter` + `WorkerJobDeferredTotal` esistono | resta la semantica uniforme su polling remoto |

Quindi il lavoro di codice di questo audit è concentrato nel ticket 01; tutto
il resto è **certificazione e orchestrazione**, che è esattamente la tesi
dell'audit ("non aggiungere uno strato, completare le garanzie ai confini").

---

## 2. Piano operativo — 22 attività

Legenda stato: **FATTO** (codice + test nel repo) · **PARZIALE** (codice
presente, manca una prova) · **ESTERNO** (richiede host o altra repository) ·
**DECISO** (chiuso per decisione, non serve codice).

### Pacchetto A — Affidabilità

| # | Attività | Ticket | Stato | Residuo |
|---|---|---|---|---|
| A1 | Certificare il worker 57 con il fix muxer/ffprobe | [02](02-certificazione-cross-repo-e-deploy.md) | ESTERNO | deploy + canary con SHA-256 e `probe_ms` |
| A2 | Clean build e revisioni dei submodule | [02](02-certificazione-cross-repo-e-deploy.md) | PARZIALE | URL `RenderginGen.git` in `.gitmodules`; inventario SHA |
| A3 | Eliminare lo split-brain e correggere la readiness | [02](02-certificazione-cross-repo-e-deploy.md) | PARZIALE | prova "seconda istanza non reclama job" su host |
| A4 | Unificare il validatore dei timed cue (finestra inclusa) | [01](01-finestra-cue-sottotitoli.md) | **FATTO** | replay del payload reale |
| A5 | Finestre GOP: invariante e property test | [02](02-certificazione-cross-repo-e-deploy.md) | **FATTO** | property test aggiunto; ha trovato un clamp off-grid con `source_in` non nullo, corretto |
| A6 | Cache Objectstore scaduta: politica | [02](02-certificazione-cross-repo-e-deploy.md) | **FATTO** | codice (HEAD deduplicata) + policy §5b del runbook |
| A7 | Budget di staging: cap per artifact, floor e prenotazioni per job | [08](08-budget-staging-e-prenotazioni.md) | **FATTO** | l'autorità dello spazio deve passare al server anche per il client |

### Pacchetto B — Eliminazione degli sprechi

| # | Attività | Ticket | Stato | Residuo |
|---|---|---|---|---|
| B1 | Coalescing dei render realmente equivalenti | perf/03 (chiuso) | DECISO | nessun codice: i piani post-fix non sono più identici |
| B2 | Resume per scena senza `force_refresh` | [06](06-longform-resume-ledger-template.md) | PARZIALE | invalidazione selettiva delle scene dipendenti |
| B3 | Certificare encoding single-session e fast-path | [03](03-profilo-nativo-nvenc-e-lane-gpu.md) | PARZIALE | profilo nativo condiviso fra 4 componenti |
| B4 | Benchmark GPU con 2 e 3 lane | [03](03-profilo-nativo-nvenc-e-lane-gpu.md) | ESTERNO | matrice A/B/C/D sull'host con la A4000 |
| B5 | Distribuire l'audio parallelo già implementato | [04](04-audio-brainrust-segmenti.md) | ESTERNO | deploy BrainRust + misura 1/4/8/16 segmenti |
| B6 | Anticipare il prepare plan-independent | [06](06-longform-resume-ledger-template.md) | PARZIALE | separare le unità che non dipendono dall'audio |

### Pacchetto C — Automazione operativa

| # | Attività | Ticket | Stato | Residuo |
|---|---|---|---|---|
| C1 | Release immutabili e drain controllato | [02](02-certificazione-cross-repo-e-deploy.md) | PARZIALE | `scripts/build-release.sh` esiste; manca `/opt/.../releases/<sha>` |
| C6 | Staging: prenotazioni per job e tmpfs vs NVMe | [08](08-budget-staging-e-prenotazioni.md) | PARZIALE | cap, floor e prenotazioni fatti; il resolver tmpfs/NVMe resta |
| C2 | Provisioning degli scope M2M | [05](05-delivery-resumable-e-scope-m2m.md) | ESTERNO | `social.channels.read` sulla chiave del Master |
| C3 | Delivery diretta resumable senza download del Producer | [05](05-delivery-resumable-e-scope-m2m.md) | PARZIALE | stato di delivery separato dal render |
| C4 | Template longform con contratti editoriali | [06](06-longform-resume-ledger-template.md) | PARZIALE | `min/max_duration_ms` propagati fino al receipt |
| C5 | Riusare il ledger job per batch e deliverable | [06](06-longform-resume-ledger-template.md) | PARZIALE | conteggio per deliverable, non per job |

### Pacchetto D — Ottimizzazione finale

| # | Attività | Ticket | Stato | Residuo |
|---|---|---|---|---|
| D1 | Separare i contatori TTS, NLP e render | perf/05 (chiuso) | FATTO | — |
| D2 | Correggere la classificazione DEFERRED/FAILED | [07](07-telemetria-deferred-e-replay.md) | PARZIALE | job già `DEFERRED` (`REMOTE_RENDER_PENDING`); resta la run ledger `FAILED` |
| D6 | `model_warm_ms` e `critical_path_ms` in `job-timings` | [07](07-telemetria-deferred-e-replay.md) | **FATTO** | proiettati con `measured` esplicito, per job e aggregato |
| D3 | Profilare blur e condividere la texture | perf/06 | ESTERNO | misura prima di toccare gli shader |
| D4 | Tuning Ollama residente e CPU budget | [07](07-telemetria-deferred-e-replay.md) | ESTERNO | warm-up 118,8 s misurato |
| D5 | Replay end-to-end con fault injection | [07](07-telemetria-deferred-e-replay.md) | ESTERNO | i 10 casi di accettazione dell'audit §20 |

---

## 3. Ordine di esecuzione (dipendenze reali)

1. **A4** — già fatto qui: è l'unico difetto deterministico ancora verde al
   submit. Verifica: `go test ./internal/kernel/asset/detail
   ./internal/app/modules/media ./internal/capabilities/scripts
   ./internal/app/wiring/localizedrender`.
2. **A5/A2** — i property test GOP e l'inventario SHA sono prerequisiti del
   deploy: senza, il deploy non è attribuibile.
3. **C1 + A1** — release immutabile e drain, poi il worker 57 sulla stessa SHA.
   Un deploy prima della release tree ripete il drift del 2026-12-09.
4. **C2/C3** — sbloccano la pubblicazione: senza `social.channels.read` la
   delivery resta 403 e ogni retry può rifare il render.
5. **B3/B4** — solo dopo che il deploy è stabile: cambiare lane e profilo su un
   host con drift rende il benchmark non interpretabile.
6. **B5, B2/B6, C4/C5, D2/D4/D5** — ottimizzazioni e certificazione finale.

**Non** si avviano due pacchetti in parallelo sullo stesso host: è la causa
misurata dei restart concorrenti del 2026-12-09.

---

## 4. Criteri di accettazione finali (audit §20)

| Test di accettazione | Risultato richiesto | Dove si verifica |
|---|---|---|
| Job con sottotitoli fuori finestra | 422 al submit | ticket 01 |
| Clip con ingresso GOP incompatibile | rifiutata o preparata | A5 |
| Render equivalente ripetuto | una sola esecuzione fisica | perf/03 + B1 |
| Riavvio dopo testo e TTS | nessun rifacimento delle unità valide | B2 |
| Timeout pubblicazione | artifact preservato | C3 |
| Cache Objectstore con oggetto eliminato | recupero selettivo | A6 |
| Worker con probe interrotto | nessuna perdita di artifact | A1 |
| Secondo processo PipelineGen | avvio rifiutato | A3 |
| Pubblicazione 429/409 | retry/riconciliazione senza render | C2/C3 |
| Video 35–50 minuti | durata rispettata | C4 |
| Batch di più video | tutti i deliverable tracciati | C5 |
| Deploy cross-repo | SHA e versione verificabili | C1 |

---

## 5. Cosa non va aggiunto (vincolo di progetto)

Nessun nuovo scheduler, cache parallela, motore di rendering, database di
telemetria, orchestratore di deployment, agente LLM di validazione, fallback
CPU automatico. Ogni ticket qui sotto è scritto per **usare** le primitive
esistenti: `proclock`, `runtimefacts`, CAS content-addressed, checkpoint,
admission control GPU, receipt del muxer, `reservation` dello staging, tabelle
`run_*`.

---

## 6. Stato delle verifiche eseguite in questo audit

```text
go build ./internal/...                                        OK
go test ./internal/kernel/asset/detail -count=1                OK
go test ./internal/app/modules/media -count=1                  OK
go test ./internal/app/wiring/localizedrender -count=1         OK
go test ./internal/capabilities/scripts -count=1               OK
go test ./internal/capabilities/scripts/finaljob -count=1      OK
  (property test GOP: ha trovato il clamp off-grid con source_in non nullo)
gofmt -l <file toccati>                                        vuoto
```

`go build ./...` e `go test ./internal/capabilities/scripts/...` possono essere
rossi **per file in lavorazione di un agente parallelo**
(`payloadcheck/stock_bindings.go` + `visual_sources.go` non tracciati,
`undefined: stockBindingPosition`; `usecase/gencore/segment_validation.go` con
`segmentCacheKey` variabile chiamata come funzione e
`segment_validation_cache.go` non tracciato). Non sono regressioni di questo
audit e non sono stati toccati qui: i pacchetti modificati in questo lavoro
passano tutti.

Nessuna misura live, nessun deploy e nessun benchmark GPU è stato eseguito:
questi richiedono gli host 77/51/57 e sono marcati ESTERNO nei ticket.

---

## 7. Ticket aperti durante l'esecuzione operativa (2026-12-09)

Emersi costruendo i longform `totti-ilary-20261209-glitch-r7` (16 clip, 50
scene) e `-r8` (24 clip, 96 scene). Non sono regressioni dell'audit: sono
difetti di osservabilità e di robustezza del final job che la selezione clip ha
reso visibili.

| # | Problema | Impatto misurato | Stato |
|---|---|---|---|
| [09](09-fatti-di-montaggio-assenti-dalla-search.md) | La search ANN non porta `duration_ms`/fatti `assembly_*` che il runbook promette; il CLI `velox` del runbook non esiste sull'host | 252 candidati → 252 `GET` per-asset; un clip non pronto scoperto solo a mano | **RISOLTO NEL CODICE** (`7e8f0c08a`): fatti idratati da `metadata_json` in `GetMany`, filtro `assembly_ready` applicato anche sulla lane ANN, `width`/`height` nel wire; test verdi. Resta la prova live al redeploy |
| [10](10-assembly-ready-ignoto-diventa-falso.md) | Il dettaglio asset piega il tri-stato `assembly_ready` a `false` senza motivo | «mai misurato» e «misurato non montabile» sono indistinguibili | **RISOLTO NEL CODICE** (`7e8f0c08a`): `assembly_ready_known` + `assembly_ready_reason` dal vocabolario del preflight; test verdi. Resta la prova `curl` al redeploy |
| [11](11-remote-final-job-404.md) | Il Master risponde 404 `job_not_found` sul job remoto durante `PUBLISHING_DOCUMENTS` e il run diventa `FAILED` al primo attempt | Render r8 completo (96 scene) buttato; ~24 min e un resubmit manuale per consegnare 49:52 | **PARZIALE** (P1, 2026-12-10): 404 classificato `remote_not_found` e retryable nel Producer (test verdi); restano forwarding/lease lato Master e replay live |
| [12](12-window-past-source-durata-non-frame-allineata.md) | Una clip da 75.010 ms produce un frammento da 75.000 ms: il final job chiede 10 ms oltre la sorgente (`window_past_source`) e rifiuta il run | Render r9 completo (96 scene) buttato; resubmit con clip da 58 s | **RISOLTO NEL CODICE** (`6eb76589b`): durata certificata sulla griglia frame, clamp senza encode e warning `FRAME_ALIGNMENT` nel preflight; test verdi. Resta la prova live sul binario riavviato alle 08:13 del 2026-12-10; il r11 (29:44) non contiene la clip da 75.010 ms, quindi non la fornisce |

Il tetto di 50 `script_params.segments` (già
[38](../de_gennaro_contorno_20261204/38-trilogia-limite-50-segmenti.md)) è stato
incontrato con la r7: per stare nel cap ha rinunciato alle 10 frasi-ponte e ha
tentato 10 capitoli + 10 clip + 18 parti di epilogo. Il valore deployato ora è
`max_segments_cap: 100`: la r8 usa 96 segmenti (24 clip) e non ha dovuto
sacrificare nulla. La limitazione resta per payload sopra il centinaio.
