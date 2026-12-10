# 02 — Outbox media seriale: lane parallele e ordine enrich → index

**Data:** 2026-12-10
**Priorità:** **P0** — dopo l'estrazione, la coda da sola vale ~2 m 01 s su 28
clip e diventa il collo di bottiglia appena l'estrazione accelera
**Area:** `internal/platform/postgres/media/outbox_worker.go`,
`internal/platform/postgres/media/outbox_lease.go`,
`internal/platform/postgres/media/media_committer.go`,
`internal/app/modules/clips/youtube_drive_outbox.go`
**Stato:** APERTO

---

## 1. Il problema misurato

Il job Sauce chiude l'estrazione e resta fermo **2 m 01 s** prima di
`SUCCEEDED`. Non è `write_summary` (ticket 09): è la barriera
`AwaitDelivery` (`internal/capabilities/youtube/jobs/job_handler.go:201-231`,
timeout 15 min) in attesa che l'outbox media completi. Oggi il worker:

1. fa un `ClaimBatch` di fino a 32 eventi sotto un solo lease
   (`outbox_lease.go:144`);
2. li processa **uno alla volta** in `processClaims`
   (`outbox_worker.go:420-437`);
3. per ogni clip esegue in serie: enrichment Ollama (~5 s), upload Drive di
   `.mp4` e `.txt` in sequenza (~3,5–5 s), embedding/index (~0,5 s).

Su 28 clip sono ~4 minuti di lavoro serializzato; i 2 m 01 s misurati sono la
parte che eccede l'estrazione.

## 2. Evidenza verificata nel codice

| Fatto | File / riga |
|---|---|
| Il batch viene processato in un `for` sequenziale | `outbox_worker.go:420-437` (`processClaims`) |
| Il batch condivide un lease | `outbox_lease.go:141-200` |
| Handlers registrati: enrich, Drive YouTube, Drive clip.render, Drive immagini, index | `build_outbox_handlers.go:240-340` |
| Il commit clip emette `asset.index.requested` **prima** degli eventi aggiuntivi | `media_committer.go:330-365`, step 7 |
| L'enrich, a sua volta, emette un **secondo** `asset.index.requested` | `clip_writer.go:617` (`updateClipMetadata`) |
| L'upload del sidecar è sequenziale dopo il video | `youtube_drive_outbox.go:113-176` |
| La barriera polla ogni 2 s ed è terminale solo con Drive+index terminali | `delivery_barrier.go:16-90` |

### La conseguenza semantica che l'analisi non aveva visto

Siccome il commit iniziale emette l'index **prima** dell'enrich, oggi il primo
evento `asset.index.requested` può essere claimato e completato prima che
l'enrich abbia scritto `search_text`. La barriera vede `index_state=INDEXED`,
dichiara il job terminale e solo dopo arriva il secondo evento di index
(quello emesso dall'enrich) che rifà l'embedding con il testo arricchito.

Quindi non c'è solo un problema di throughput: c'è un **doppio embedding per
clip** e una finestra in cui la ricerca semantica vede il testo grezzo. Se si
parallelizza senza correggere l'ordine, la finestra peggiora perché l'index
gira davvero in concorrenza con l'enrich.

## 3. Soluzione

### 3.1 Lane per tipo di evento

Sostituire il drain unico con **lane indipendenti**, ognuna con la propria
larghezza e il proprio claim:

| Lane | Eventi | Larghezza default | Perché |
|---|---|---|---|
| `enrich` | `metadata.enrich.requested` | 3 | Ollama è limitato da `OLLAMA_NUM_PARALLEL` |
| `drive` | `clip.drive.delivery.requested`, `clip.render.drive_delivery.requested`, `image.drive_delivery.requested` | 6 | rete/Drive, non CPU |
| `index` | `asset.index.requested` | 3 | embedding HTTP + una tx PostgreSQL |
| `other` | tutto il resto | 2 | fallback conservativo |

Env: `VELOX_MEDIA_OUTBOX_ENRICH_WORKERS`, `..._DRIVE_WORKERS`,
`..._INDEX_WORKERS`, `..._OTHER_WORKERS`. Default derivati:
`enrich = OLLAMA_NUM_PARALLEL` (3), `drive = 6`, `index = 3`, `other = 2`.

Implementazione minima, senza toccare la semantica del lease:

1. Aggiungere in `outbox_lease.go`:

   ```go
   func (r *Repository) ClaimBatchForTypes(
       ctx context.Context, workerID string, leaseTTL time.Duration,
       limit int, eventTypes []string,
   ) ([]*OutboxClaim, error)
   ```

   Stessa query di `ClaimBatch`, con `AND event_type IN ($6,$7,…)` costruito
   dai tipi della lane. I tipi sono costanti di compilazione: il numero di
   placeholder è limitato e non c'è input utente.
2. In `outbox_worker.go`, avviare una goroutine per lane:

   ```go
   func (w *PostgresIndexWorker) RunLane(ctx context.Context, lane Lane, log Logger)
   ```

   Ogni lane fa claim del proprio tipo, processa fino a `workers` eventi in
   parallelo, poi torna a claimare. Il lease resta per batch; ogni evento ha
   il proprio `MarkCompleted` fenced sullo stesso `lease_id`.
3. Lasciare `Run` come wrapper che avvia le quattro lane e un solo giro di
   housekeeping (metrics refresh, reclaim, retention). Il reclaim è
   idempotente, ma farlo da una sola goroutine evita 4 `COUNT(*)` inutili.
4. `processClaims` resta per i test esistenti; la lane usa un
   `processLaneClaims` che conserva il prefetch batch dei vettori solo per la
   lane `index`.

### 3.2 Correggere l'ordine enrich → index

Due difese, entrambe necessarie:

**A. Non emettere l'index iniziale quando c'è un enrich nello stesso commit.**

In `PostgresMediaCommitter.commitTx`, prima dello step 7:

```go
enrichPending := false
for _, ev := range req.AdditionalOutboxEvents {
    if ev.EventType == EventMetadataEnrichRequested {
        enrichPending = true
        break
    }
}
if req.IndexPolicy.Indexable && !enrichPending {
    // step 7 esistente
}
```

L'enrich emetterà l'index canonico dopo aver scritto lo snapshot semantico
(`updateClipMetadata` → `EventAssetIndexRequested`). Per gli asset senza
enrich il comportamento resta identico. Test:
`TestCommitSkipsInitialIndexWhenEnrichmentIsCoCommitted` e il caso
inverso senza enrich.

**B. Non claimare un index finché l'enrich dello stesso asset è pending.**

Nel claim della lane `index`:

```sql
AND NOT EXISTS (
  SELECT 1 FROM outbox_events e2
  WHERE e2.aggregate_id = outbox_events.aggregate_id
    AND e2.event_type = 'metadata.enrich.requested'
    AND e2.status IN ('pending','processing')
)
```

Questo protegge anche le righe già emesse prima del fix e i producer
concorrenti. Se l'enrich finisce `dead_letter`, l'index procede: un enrichment
fallito non deve rendere il clip per sempre non indicizzabile.

Aggiungere una migrazione con indice parziale:

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_outbox_enrich_pending_aggregate
ON outbox_events (aggregate_id)
WHERE event_type = 'metadata.enrich.requested'
  AND status IN ('pending','processing');
```

La migrazione va in `migrations/postgres/` con il numero successivo; usare
`CONCURRENTLY` fuori transazione secondo la convenzione del repo.

### 3.3 Parallelizzare video e sidecar

In `youtube_drive_outbox.go`, `deliverSidecar` oggi parte dopo il publish del
video. Estrarre i due publish in un `errgroup`:

```go
g, gctx := errgroup.WithContext(ctx)
var videoResult *delivery.PublishResult
g.Go(func() error { /* publish video */ })
g.Go(func() error { /* publish sidecar, se presente */ })
if err := g.Wait(); err != nil { return err }
```

Regole da mantenere:

- entrambi devono riuscire prima di `ReconcileDriveLocations` e
  `markDeliveryCompleted`;
- `ConflictSkip` + `ContentHash` rendono il retry idempotente;
- un fallimento del sidecar fa fallire l'evento e ritenta l'intero intent; il
  video non viene duplicato grazie a `ConflictSkip`;
- il sidecar assente/empty resta un errore terminale, come oggi.

Guadagno atteso: ~1,4 s/clip (la metà del round-trip Drive), su 28 clip ~39 s
se la lane Drive fosse seriale; con 6 worker il guadagno si somma.

### 3.4 Robustezza dei worker

- Ogni handler in lane va eseguito con `recover`: un panic non deve uccidere
  la lane né lasciare l'evento `processing` fino alla scadenza del lease.
  Su panic: `failOrFail` con errore tipizzato.
- Il `context` della lane deve essere cancellabile; un `SIGTERM` non deve
  interrompere a metà un upload già confermato (il retry è idempotente, quindi
  va bene, ma il log deve dire quale evento è stato interrotto).
- La lane `drive` non deve superare il limite di connessioni del publisher:
  il semaforo è la larghezza della lane, non un `go func` per evento.

## 4. Test

1. `outbox_worker_lanes_test.go` (nuovo):
   - handler fake che blocca `enrich` su un canale;
   - verificare che `drive` e `index` di **altri** asset partano mentre
     l'enrich è bloccato;
   - verificare che l'index dello **stesso** asset non parta finché l'enrich
     non è terminale;
   - verificare che un errore su un evento non fermi la lane.
2. `outbox_lease_types_test.go`: `ClaimBatchForTypes` rispetta il filtro e
   `FOR UPDATE SKIP LOCKED` con due claim concorrenti.
3. `media_committer_index_order_test.go`: con enrich co-committato non c'è
   index iniziale; senza enrich c'è; dopo l'enrich c'è esattamente un index.
4. `youtube_drive_outbox_test.go`: publisher fake che registra l'ordine di
   avvio; video e sidecar devono partire prima che uno dei due finisca;
   fallimento del sidecar → evento in errore, video pubblicato una volta sola
   al retry.
5. `go test -race ./internal/platform/postgres/media/... ./internal/app/modules/clips/...`.

## 5. Criteri di accettazione

- [ ] Su 28 clip, la coda post-estrazione scende da **2 m 01 s** a **≤ 60 s**
      (stretch ≤ 30 s se l'enrich misura <2 s/clip). Il numero va allegato con
      i tempi per lane, non solo il totale.
- [ ] Per un clip nuovo, il numero di eventi `asset.index.requested`
      completati è **1**, non 2 (query su `outbox_events` per aggregate).
- [ ] La barriera non può tornare `Terminal` prima che l'enrich sia
      `completed`/`dead_letter`: test dedicato.
- [ ] Nessun aumento di `dead_letter`; un errore Drive resta ritentabile e non
      blocca le altre lane.
- [ ] `go test -race` verde sui package toccati.
- [ ] Con `VELOX_MEDIA_OUTBOX_ENRICH_WORKERS=1` e `..._DRIVE_WORKERS=1` il
      comportamento torna seriale (rollback operativo).

## 6. Rollout e rollback

1. Deploy del codice con le lane a larghezza 1 e il fix d'ordine: misura la
   baseline senza cambiare la concorrenza.
2. Alzare `enrich=3`, `drive=6`, `index=3`; monitorare `outbox_events`
   pending, età della coda e 429 del Drive.
3. Se il Drive inizia a rispondere 429, ridurre `drive` a 4: il limite è
   esterno, non CPU.
4. Rollback: env a 1 per tutte le lane (nessun redeploy); il fix d'ordine
   resta e non peggiora nulla.

## 7. Rischi

- **Doppio embedding transitorio.** Il fix A evita il doppio per i nuovi clip;
  le righe legacy possono ancora averlo. Non è un errore di correttezza
  (l'upsert è idempotente), ma va contato per non attribuire il costo al
  nuovo codice.
- **Ollama.** `OLLAMA_NUM_PARALLEL=3` è il vero limite dell'enrich: se il
  server è a 1, la lane 3 accoda e basta. Verificare
  `ollama ps`/`OLLAMA_NUM_PARALLEL` prima di alzare.
- **Lease.** Un handler più lungo di `DefaultLeaseTTL` (5 min) può perdere il
  lease mentre lavora. Non è introdotto da questo ticket, ma la lane `drive`
  con file grandi va monitorata; se serve, alzare il TTL per quella lane.
- **Ordine di pubblicazione.** Le lane non cambiano l'ordine dei clip nel
  risultato: l'ordinamento resta responsabilità del job, non del worker.
