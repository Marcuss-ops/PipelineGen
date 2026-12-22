# CP-02 · Ripresa dopo `job_deferred` senza ripetere l'estrazione

**Stato:** PARZIALE · P0 · proposto il 2026-12-22
**Area:** `internal/capabilities/youtube/jobs/job_handler.go`, `internal/capabilities/youtube/usecase/`, `internal/kernel/job/`
**Evidenza:** 225 eventi `job_deferred` su 80 job; `job_handler.go:143`, `job_handler.go:276`.

[Indice della wave](00-INDEX.md) · Correlati: [CP-01](01-P0-upsert-preservazione-certificazioni.md), [CP-03](03-P0-deduplicazione-risultati.md), [CP-04](04-P0-certificazione-prima-di-succeded.md), [CP-11](11-P1-orchestratore-unico-resume.md)

## Problema

Il handler YouTube esegue sempre:

```go
resp, err := h.svc.Extract(ctx, &req)
```

Quando Drive o l'indice non sono terminali, la barriera restituisce:

```go
kerneljob.DeferredAfter(clipsDeliveryDeferralDelay(), "waiting for clip delivery outbox")
```

Al risveglio il broker riesegue il handler dall'inizio. Dovrebbe invece ripartire
da `EXTRACTION_COMPLETED` e fare solo un nuovo snapshot della consegna.

Il codice commenta che i segmenti già commit “replay as cache hits”, quindi non
possiamo affermare che siano avvenute 225 riestrazioni complete. Possiamo
affermare che **225 volte il handler è rientrato senza un checkpoint di fase**
e che il percorso di rientro non è esplicitamente protetto. Va misurato con
CP-14 quante chiamate `Extract` reali sono state fatte dopo il primo deferral.

## Causa radice

Non esiste uno stato persistente fra “commit dei clip” e “consegna terminale”.
L'unica informazione di rientro è il result map costruito dalla risposta
dell'estrattore; se la risposta viene ricostruita, anche l'elenco degli ID e le
ricevute vengono ricostruite dal più recente passaggio, non da un checkpoint
immutabile.

## Architettura target

```text
SUBMITTED → PREFLIGHT → EXTRACTING → COMMITTING
                                      ↓
                          EXTRACTION_COMPLETED  ← checkpoint persistente
                                      ↓
                          DELIVERY_PENDING ←────┐
                                      ↓        │
                              Drive + Index    │
                                      ↓        │
                                 Pending ──────┘
                                      ↓
                                VERIFYING
                                      ↓
                                 SUCCEEDED
```

`EXTRACTION_COMPLETED` è l'unico punto che può essere attraversato una volta.

## Soluzione passo per passo

### 1. Definire il checkpoint

Aggiungere `internal/capabilities/youtube/checkpoint.go`:

```go
type ExtractionCheckpoint struct {
    Schema       string             // "clips.extract.checkpoint.v1"
    JobID        string
    Identity     string             // payload SHA + corr ID
    Phase        string             // EXTRACTING, EXTRACTION_COMPLETED, DELIVERY_PENDING, VERIFYING
    AssetIDs     []string
    SegmentKeys  []string           // yt_<video>_<start>_<end>_<policy>
    OutputSHA256 map[string]string  // asset ID → SHA certificato
    Receipts     map[string][]byte  // asset ID → TransformReceipt serializzato
    FolderID     string
    FolderPath   string
    OutboxKeys   []string           // intent di consegna già emessi
    PolicyVersion string
    UpdatedAt    time.Time
}
```

Il checkpoint è append-only per fase: non riscrivere `EXTRACTION_COMPLETED`
con valori diversi senza un cambio di identità.

### 2. Persistire il checkpoint prima del deferral

In `job_handler.go`, subito dopo `ClassifyExtractionResult` e la normalizzazione
di `resp.Items`, salvare il checkpoint con `Phase=EXTRACTION_COMPLETED` **nella
stessa transazione** che scrive il result del job. Se la persistenza fallisce,
il job deve fallire in modo terminale, non deferrire: altrimenti si rientra
senza checkpoint.

### 3. Aggiungere un checkpoint store

Usare la tabella checkpoint già presente nel kernel/jobs dove possibile; se non
c'è un port adatto, introdurre `ExtractionCheckpointStore` con:

- `Load(ctx, jobID, identity) (*ExtractionCheckpoint, error)`
- `SaveCompleted(ctx, checkpoint) error` con CAS su `Phase`
- `SavePhase(ctx, jobID, phase, outboxKeys)` per le fasi successive

Non salvare token, URL firmati o path locali temporanei non rigenerabili.

### 4. Rientro: saltare `Extract`

All'inizio del handler, prima di `h.svc.Extract`:

```go
cp, err := h.checkpoints.Load(ctx, job.ID, req.Identity())
if err != nil { return ..., err }
if cp != nil && cp.Phase >= PhaseExtractionCompleted && cp.Identity == req.Identity() {
    ids := cp.AssetIDs
    // non chiamare Extract; vai direttamente alla barriera
}
```

Se l'identità non corrisponde (payload cambiato), il checkpoint è obsoleto:
crearne uno nuovo con `Phase=EXTRACTING` e procedere normalmente.

### 5. Usare gli ID del checkpoint alla barriera

Sostituire il ciclo su `resp.Items` in `job_handler.go:250` con `cp.AssetIDs`
quando siamo in ripresa. `resp.Items` resta la fonte solo nel primo passaggio.
Questo evita che un item mancante nella risposta ricostruita escluda un asset
già committato dal controllo Drive/indice.

### 6. Ricostruire il result senza duplicati

Quando si rientra, `buildResultMap` deve essere chiamato con gli item deduplicati
dal checkpoint (vedi CP-03), non con una lista append-only. Le ricevute vengono
letto dal checkpoint, non da una nuova esecuzione.

### 7. Outbox idempotente

Salvare in `cp.OutboxKeys` le chiavi emesse al primo commit. Prima di
`EnqueueAndIndex` in ripresa, verificare che la chiave esista già: se è
terminale e valida, non riarricolare; se è `dead_letter`, sollevare un errore
deterministico che richieda una riconciliazione esplicita.

### 8. Contatori di osservabilità

Aggiungere metriche/struct log:

- `clips.extract.calls` (solo primo passaggio),
- `clips.delivery.snapshots`,
- `clips.resume.from_checkpoint`,
- `clips.resume.checkpoint_mismatch`.

Il canarino CP-14 deve mostrare `extract.calls == 1` anche con 10 deferral.

## Test obbligatori

`job_handler_resume_test.go`:

1. Primo handler: `Extract` chiamato una volta, outbox pending → `DeferredAfter`.
2. Dieci rientri: `Extract` chiamato **0** volte aggiuntive; una snapshot di
   consegna per rientro.
3. Riavvio del worker a metà: checkpoint letto dal DB, stessa identità.
4. Payload cambiato: checkpoint scartato, nuova estrazione.
5. Item duplicato nella risposta: result finale deduplicato.
6. Outbox `dead_letter`: errore deterministico, non deferral infinito.

```bash
go test ./internal/capabilities/youtube/jobs -run 'Resume|DeferredDelivery' -count=1
go test ./internal/capabilities/youtube/usecase -run 'Checkpoint' -count=1
make verify-main
```

**Aggiornamento 22/12 — implementazione locale:** `job_handler.go` carica/salva `ExtractionCheckpoint` prima del deferral e salta `h.svc.Extract` su ripresa con identità uguale; lo store SQLite usa il port condiviso `internal/platform/sqlite/checkpoint` (il codice capability non importa più `database/sql`). Test: `go test ./internal/capabilities/youtube/jobs -run 'Checkpoint|Resume|DeferredDelivery' -count=1` → OK. Dieci deferral reali e restart worker restano da osservare in canary.
## Criteri di chiusura

- [ ] Checkpoint `EXTRACTION_COMPLETED` persistito prima di ogni deferral.
- [ ] Dieci deferral consecutivi con una sola chiamata `Extract`.
- [ ] Restart durante l'attesa Drive senza duplicazione di `result.items`.
- [ ] Nessun asset commit prima del checkpoint.
- [ ] Nessuna modifica ai job storici già terminali.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** La chiusura formale resta legata a
CP-14/canary reale.

- `internal/capabilities/youtube/jobs/checkpoint.go` definisce
  `EXTRACTION_COMPLETED` / `DELIVERY_PENDING` e il port
  `ExtractionCheckpointStore`; il checksum del payload è
  `input_fingerprint`.
- `checkpoint_store.go` è un adapter al port condiviso
  `internal/platform/sqlite/checkpoint`: la capability non importa
  `database/sql` e non possiede SQL proprio (gate archcheck verde).
- `job_handler.go` scrive il checkpoint prima del primo `job_deferred` e al
  rientro salta `h.svc.Extract`, ricostruendo asset/upper/outbox dal
  checkpoint.
- Wiring in `internal/app/wiring/buildbundle/build_bundles_domain_media.go`.
- Verifica: `go test ./internal/capabilities/youtube/jobs -run 'Resume|Checkpoint' -count=1`
  → **OK**, inclusi 10 deferral consecutivi con una sola chiamata `Extract`.

**Rimane da fare:** osservare il comportamento su un deferral reale con Drive
lento e confermare che non nascano duplicati in `result.items`.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** La chiusura formale resta legata a CP-14/canary reale.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
