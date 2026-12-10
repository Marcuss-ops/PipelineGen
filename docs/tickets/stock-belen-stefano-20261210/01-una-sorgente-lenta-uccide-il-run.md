# 01 — Una sola sorgente lenta fa fallire l'intero run stock e butta 7/8 download

**Data:** 2026-12-10
**Priorità:** P1 (butta ~600 s di download e 0 clip su 120 pianificate)
**Osservato durante:** run `stefano.stock-run.json` (8 sorgenti, 60 s per sorgente, clip 4 s)
**Area:** `internal/platform/acquisition/filesystem_stager_prepare.go`,
`internal/capabilities/assets/providers/stock/stockpipeline/source_cache_port.go`,
`internal/capabilities/assets/providers/stock/stockpipeline/ingest/step_stage_sources.go`

**Stato:** FIXED (2026-12-10, vedi §6)

---

## 1. Cosa è successo

Il primo submit del run Stefano (`job_1796887455328492130_cd8b434e`,
2026-12-10 07:24:15 UTC) pianifica 120 clip su 8 sorgenti. Dopo 604,92 s il job
termina:

```text
stock.stage_sources: one or more sources failed to stage:
  staged=7 requested=8
  failed_sources=https://www.youtube.com/watch?v=JBuQ7mfZ_-w:
  acquisition: Prepare failed (network or filesystem layer):
  stock stager: yt-dlp download "…JBuQ7mfZ_-w": stage section:
  prepare via acquisition.SourceStager ("…" section="*00:17:07.000-00:18:07.000"):
  fetch closed with error: context deadline exceeded
```

Subito dopo:

```text
job moved to dead letter queue  job_id=job_1796887455328492130_cd8b434e  retry_count=0
```

Il secondo submit dello **stesso identico payload**
(`job_1796888125119430982_202a848a`, 07:35:25) passa: la sorgente incriminata
viene staggiata in 4 m 51 s (864.099.967 byte) e il run chiude `SUCCEEDED` con
120 clip. La differenza è la cache sorgenti riscaldata dai 7 download del primo
tentativo, non un cambio di payload.

## 2. Causa

Due costanti indipendenti, entrambe non configurabili dal payload:

| Costante | Valore | File |
|---|---|---|
| timeout di `Prepare` quando `req.Timeout` è zero | `10 * time.Minute` | `internal/platform/acquisition/filesystem_stager_prepare.go:27` |
| budget del riscaldamento cache pre-claim | `10 * time.Minute` | `internal/capabilities/assets/providers/stock/stockpipeline/source_cache_port.go:202` |

Con 8 sorgenti in parallelo che scaricano l'**intero** video (vedi ticket
[02](02-download-integrale-e-doppio-nonostante-sections-only.md)) il budget di
10 minuti non basta per un video da 54 minuti: il primo tentativo lo ha
superato di pochi secondi, il secondo — con la rete libera e il file parziale
ripreso con `--continue` — è entrato nel budget.

Il fallimento di **una** sorgente è fatale per l'intero run: `step_stage_sources`
restituisce errore se `staged != requested`, il job va in `FAILED` e in dead
letter con `retry_count=0`, quindi non c'è né retry automatico né salvataggio
parziale delle clip già pianificate per le 7 sorgenti pronte.

## 3. Impatto

- 7 sorgenti su 8 già scaricate e verificate vengono buttate; zero clip
  prodotte su 120 pianificate.
- Il costo si paga due volte: il retry manuale rifà lo staging (fortunatamente
  dalla cache) e nel frattempo il job è già in dead letter.
- Non esiste un campo payload per alzare il timeout né per dichiarare
  "best effort": l'operatore può solo riprovare e sperare che la cache sia
  calda.

## 4. Criterio di accettazione

1. Il timeout di staging è configurabile (payload o config) e il valore di
   default copre una sorgente da almeno 60 minuti su link condiviso.
2. Il fallimento di una sorgente produce un run **parziale** con le clip delle
   sorgenti riuscite, oppure un retry automatico con backoff; in nessun caso
   `retry_count=0` verso dead letter per un timeout di rete.
3. Il job result espone `staged_sources`, `failed_sources` e
   `clips_produced` anche quando il run fallisce.
4. Test: uno staging che supera il budget su 1 sorgente su N lascia N-1
   sorgenti utilizzabili e un esito esplicito.

## 5. Evidenza

- `job_1796887455328492130_cd8b434e` → `FAILED`, `error` al §1, 604,92 s.
- `job_1796888125119430982_202a848a` → `SUCCEEDED`, 120 clip, stesso payload.
- Log `orchestrator: stock.stage_sources: SUCCEEDED staged_count=8 plan_count=120`
  alle 07:40:16 nel secondo tentativo.

---

## 6. Chiusura (2026-12-10)

**Stato: FIXED (codice + test; run parziale live non rieseguito).**

- `RuntimeConfig.SourceStagingTimeout` (`service_types.go`) alimentato da
  `jobs.youtube_section_download_timeout_seconds` (2700 s in `config.yaml`);
  `StageSource`, `stageSection` e il warmer pre-claim lo passano come
  `PrepareRequest.Timeout`. Il default 10 minuti non è più l'unico bound.
- In `stock.stage_sources` una sorgente fallita **non fa più fallire il run**:
  i piani delle sorgenti fallite vengono rimossi e il run prosegue con le
  sorgenti riuscite. È il comportamento di default; `allow_partial_sources` è
  stato rimosso dal payload perché non esiste più la modalità all-or-nothing.
  Solo il caso in cui **tutte** le sorgenti falliscono resta fatale
  (`ErrStockStageSourcesAllFailed`), perché non c'è alcun artefatto da
  pubblicare.
- Il job result espone `staged_sources`, `failed_sources` (mappa sorgente →
  motivo) e `clips_produced`, oltre a `counts.clips_produced`.
- Test: `ingest/step_stage_sources_partial_test.go` e
  `ingest/step_stage_sources_concurrency_test.go` (`N-1` sorgenti usabili senza
  flag, piani falliti rimossi, motivi esposti);
  `core/run_counts_test.go::TestDeriveRunCountsUsesCompletedStages` verifica
  `clips_produced`. Passano.
- Il timeout ora copre una sorgente da 54 minuti; il caso osservato
  (`context deadline exceeded` a 604,92 s) non può più scattare a 10 minuti.
