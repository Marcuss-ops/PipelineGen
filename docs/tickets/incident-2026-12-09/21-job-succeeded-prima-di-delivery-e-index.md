# 21 — `SUCCEEDED` prima che Drive e indice siano completi (falso verde di consegna)

**Data:** 2026-12-09
**Priorità:** **P1** (l'operatore considera “fatto” un job con file mancanti o
clip non cercabili)
**Area:** `internal/capabilities/youtube` (job `clips.process`),
outbox `media.enrich`, delivery Drive, `scripts/submit-and-poll.sh`
**Stato:** **CHIUSO LATO CODICE** — il result espone `delivery.drive/index`,
`terminal` e `completed_at`; il job interroga il media SSOT PostgreSQL e
attende Drive+indice (default 900s), fallendo con `delivery_timeout` o
`delivery_failed` invece di un falso `SUCCEEDED`. Il poller attende
`delivery.terminal=true` quando il blocco è presente. Residui: badge UI
`DELIVERING` e prova live di un nuovo job con barriera attiva.

---

## 1. Sintomo

Il job Sauce Walka `job_1796845482191944915_8c2fedd6` è passato a
`SUCCEEDED` con:

```json
{"stats":{"requested":40,"processed":40,"skipped":0,"failed":0},
 "items":40}
```

Subito dopo, la verifica indipendente dava (primo check: 19 asset ancora
`DISCOVERED`, 15 senza file Drive):

| Ora (2026-12-09) | Asset indicizzati | File Drive nella cartella |
|---|---:|---:|
| 20:00 (primo check) | 21/40 | 202 (di cui 177 preesistenti → 25 nuovi; 15 asset senza file) |
| 20:01 | 24/40 | 204 (27 nuovi) |
| 20:03 | 27/40 | 204 |
| 20:05 | 33/40 | 210 |
| 20:07 | **40/40** | **217** (177 + 40) |

Inoltre il campo `delivery_status` dei result restava `pending` anche dopo
l'upload. In altre parole: `SUCCEEDED` descrive l'estrazione, non la
consegna.

---

## 2. Evidenza

```bash
JOB=job_1796845482191944915_8c2fedd6
curl -sS "$VELOX_BASE_URL/api/jobs/$JOB/full" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{status, stats:(.result.stats), items:(.result.items|length)}'
# status=SUCCEEDED, 40/40

curl -sS "$VELOX_BASE_URL/api/assets/operator/assets/yt_RbqkMSu2Si4_4_64_v1" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{lifecycle_state,index_state,has_embedding,has_drive_file,index_health}'
# subito dopo: ACTIVE / DISCOVERED / false / false / PENDING
# dopo ~7 minuti: ACTIVE / INDEXED / true / true / INDEXED
```

I 40 asset sono poi risultati tutti `INDEXED`, con 217 file Drive e
`source_id` che enumera 41 asset (40 + probe, vedi ticket 24). Quindi **non
mancava nulla**: mancava solo la finestra di finalizzazione.

---

## 3. Causa

1. **Il job di estrazione termina dopo cut + register**, mentre:
   - l'upload Drive è un evento outbox asincrono;
   - l'embedding/indicizzazione è un job `media.enrich` separato.
2. **Il result non espone lo stato di consegna aggregato.** `delivery_status`
   è per-item e può restare `pending`; non c'è un campo
   `delivery.indexed/pending` a livello job.
3. **Il poller si ferma al primo `SUCCEEDED`.** `submit-and-poll.sh` e i
   client operatore non attendono il drenaggio dell'outbox.
4. **Nessuna barriera di finalizzazione.** Non esiste un timeout/limite che
   trasformi “in consegna” in `PARTIAL`/`FAILED` invece di un successo
   ambiguo.

---

## 4. Soluzione completa, passo per passo

### Passo 1 — Definire il contratto di consegna

Aggiungere al result del job un blocco esplicito:

```json
{
  "delivery": {
    "drive": {"uploaded": 40, "pending": 0, "failed": 0},
    "index": {"indexed": 40, "pending": 0, "failed": 0},
    "terminal": true,
    "completed_at": "2026-12-09T20:07:12Z"
  }
}
```

Regole:

- `terminal=false` finché `pending > 0`;
- `SUCCEEDED` solo con `terminal=true` e `failed=0`;
- con pending oltre il deadline → `PARTIAL` (nuovo stato) o `FAILED` con
  codice `DELIVERY_TIMEOUT`, mai `SUCCEEDED`.

### Passo 2 — Barriera di finalizzazione nel job

Nel runner di `clips.process`, dopo l'estrazione:

1. leggere gli eventi outbox pendenti per gli asset del job;
2. attendere il drenaggio con deadline configurabile
   (`VELOX_CLIPS_DELIVERY_TIMEOUT`, default 15 min);
3. ricontrollare `index_state` e `has_drive_file` per ogni asset;
4. scrivere il blocco `delivery` e solo allora chiudere il job.

Se il job è `local_only`, impostare `delivery.drive.required=false` e
`delivery.index.required=true` (l'indice resta necessario per la ricerca).

### Passo 3 — Poller operatore

Estendere `scripts/submit-and-poll.sh`:

```bash
# default: attendere anche la consegna
--await-delivery            # attivo di default per clips.process
--delivery-timeout 900      # secondi
```

Il poller deve:

- mostrare `EXTRACTING → DELIVERING → INDEXING → DONE`;
- fallire con exit ≠ 0 se `delivery.failed > 0` o timeout;
- stampare i conteggi finali (`drive 40/40`, `index 40/40`).

### Passo 4 — UI/admin

In `GET /api/jobs/{id}/full` e nella console:

- badge `DELIVERING` quando `status=SUCCEEDED` ma `delivery.terminal=false`;
- link diretto alla cartella Drive solo quando `drive.pending=0`;
- filtro “job con consegna incompleta”.

### Passo 5 — Riconciliazione e retry

- Un reconciler periodico cerca asset `DISCOVERED`/`EMBEDDED` più vecchi di
  N minuti e riaccoda `media.enrich` (idempotente).
- Un upload Drive fallito deve avere retry con backoff e un campo
  `delivery_error` leggibile.
- Test di fault injection: upload lento, indice lento, upload fallito.

---

## 5. Test

```bash
# job con 40 segmenti: il poller deve attendere e stampare i conteggi
scripts/submit-and-poll.sh payload.json progetto CHIAVE 1800

# verifica indipendente
for id in $(jq -r '.segments[] | "yt_RbqkMSu2Si4_\(.start|...)"' payload.json); do
  curl -sS "$VELOX_BASE_URL/api/assets/operator/assets/$id" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    | jq -r '[.id,.index_state,.has_drive_file]|@tsv'
done
```

Test unitari:

- runner con outbox che non drena → `DELIVERY_TIMEOUT`, non `SUCCEEDED`;
- runner con 40/40 dopo 2 secondi → `SUCCEEDED` + `delivery.terminal=true`;
- `local_only` → `drive.required=false`, `index.required=true`.

---

## 6. Criteri di accettazione

- [ ] Nessun job `clips.process` termina `SUCCEEDED` con `delivery.pending>0`.
- [ ] `GET /api/jobs/{id}/full` espone `delivery.drive/index` e `terminal`.
- [ ] `submit-and-poll.sh` attende la consegna e fallisce sui timeout.
- [ ] Un test di fault injection dimostra `PARTIAL`/`FAILED` al posto del
      falso verde.
- [ ] La console mostra `DELIVERING` e non “completato” durante la coda.

---

## 7. Note

- Il ritardo osservato (circa 7 minuti per 40 clip) è accettabile se
  dichiarato; il problema è l'ambiguità, non la durata.
- `delivery_status=pending` per-item non basta: serve un aggregato a livello
  job, altrimenti ogni consumer deve reimplementare la verifica.
