# 04 — Prewarm del Producer e certificazione del delivery

**Priorità:** P0
**Stato prewarm:** client, proiezione, batcher e hook committati in `6738fb956`
(2026-12-11, locale: `main` è 19 commit avanti a `origin/main`); test verdi;
nessun deploy e nessun readback sincrono.
**Stato delivery:** i quattro fix sono committati; l'E2E da 20 clip non è stato
rifatto dopo il deploy.

## Parte A — Prewarm: cosa manca davvero

### Contratto canonico (già nel Master)

```http
POST /api/v1/assets/prewarm
{
  "request_id": "run-initial-assets",
  "worker_id": "host_57_…",
  "assets": [
    {
      "sha256": "<64 hex>",
      "drive_file_id": "<drive id>",
      "size_bytes": 1887364,
      "kind": "video",
      "mime_type": "video/mp4",
      "certify_video": true
    }
  ]
}
```

Il Master risponde `202 Accepted`; non crea job, task o delivery. Il Worker
scarica in cache content-addressed con priorità speculativa e, con
`certify_video`, esegue `video.source.certify.v1` sul lifecycle stream.

### Cosa è implementato nel Producer (commit `6738fb956`)

| Area | File | Comportamento |
| --- | --- | --- |
| Client HTTP | `internal/platform/remotejob/client_prewarm.go` | POST, attesa `202`, validazione SHA/size/locator |
| Proiezione | `internal/app/modules/script/remote_final_job_prewarm.go` | intro/outro, stock espliciti, pool; esclude immagini/BGM/SFX |
| Batch | `internal/app/modules/script/prewarm_batcher.go` | 16 asset o 200 ms, dedup SHA, stop dopo 3 errori |
| Overlay | `internal/app/modules/script/overlay_prewarm_publisher.go` | forward solo dopo `PublishOverlay == nil` |
| Hook | `internal/capabilities/scripts/runner/execution.go` | dopo `MEDIA_PREFLIGHT`, goroutine detached |
| Pin worker | `remote_final_job_config.go` | solo con `VELOX_FINAL_JOB_WORKER_ID` esplicito |
| Gate | `VELOX_ASSET_PREWARM` | default `on`; `off/false/0/disabled` spegne |

I test della sessione prewarm sono verdi:

```bash
cd refactored
go test ./internal/app/modules/script/ ./internal/platform/remotejob/ ./internal/app/knobs/ -count=1
```

### Cosa manca

1. ~~Commit dei file non tracciati.~~ **Fatto in `6738fb956`** (2026-12-11):
   `remote_final_job_prewarm.go`, `prewarm_batcher.go`, `client_prewarm.go`,
   `overlay_prewarm_publisher.go` e i relativi test sono tracciati. Restano
   push e deploy.
2. **Deploy del Producer.** `/ready` deve riportare lo SHA che contiene il
   prewarm e `git_dirty=false`.
3. **Canary con certificato persistito.** Il ticket del Master riporta 1
   certificato valido, 2 rifiuti `409`, 0 nuovi certificati riusciti. Serve un
   asset con SHA/size aggiornati che arrivi a `certified` e resti nel registro.
4. **Readback.** Il `202` significa accodato, non completato. Per un fail-fast
   prima della GPU serve una proiezione degli esiti lifecycle per `request_id`;
   non un nuovo scheduler.
5. **Fix dell'identità ambigua nel prewarm.** Verificato il 2026-12-11: la
   mappa `byDrive` in `remote_final_job_prewarm.go` assegna ancora
   `byDrive[driveID] = …` in un ciclo (last-wins). Va applicata la preferenza
   di [01](01-drive-identity.md); il commit `6738fb956` non la include.

### Ordine di esecuzione

```bash
# 1. Producer
cd refactored
go build ./cmd/... ./internal/... ./pkg/...
# build isolata e restart secondo il runbook del repository
curl -fsS localhost:8000/ready | jq '{git_sha,git_dirty,build_time}'

# 2. Prewarm senza job
#    usare un run con VELOX_FINAL_JOB_WORKER_ID=host_57_...
#    e verificare 202 + lifecycle certify sul Master

# 3. Canary
#    3 asset: 1 cache hit, 1 cache miss certificato, 1 SHA cambiato
```

### Criterio di chiusura

- [ ] `/ready` del Producer contiene il commit del prewarm, `git_dirty=false`.
- [ ] Senza worker pin il Producer non invia nulla e logga il motivo.
- [ ] Con worker pin il POST parte dopo `MEDIA_PREFLIGHT`, prima di `generate()`.
- [ ] Un asset nuovo riceve un certificato **persistito** e riusabile.
- [ ] Un `409` aggiorna l'identità e reinvia solo gli asset cambiati.
- [ ] Il readback (se implementato) permette di distinguere accodato,
      certificato e rifiutato.

## Parte B — Delivery: certificare i fix al 95%

### Fix già committati

| Fix | Commit | Cosa prova |
| --- | --- | --- |
| Render set per identità scena/clip/lingua | `bcf329e9` | un errore storico non invalida un set completo |
| Texttracks paralleli | `52320b2a` | pool 4, ordine preservato, retry idempotente |
| `active_key` senza job terminali | `452ba220` | un batch concluso si può riaccodare |
| Outbox key con destinazione | `f65339d9` | stessi byte in una nuova cartella non sono una consegna già fatta |

### Replay deterministico

1. Usare lo stesso payload dell'E2E fallito al 95% (20 clip).
2. Prima del run: contare gli eventi Drive attesi per job e per cartella.
3. Eseguire il job con il binario distribuito, non con il working tree.
4. Alla fine verificare:
   - 20/20 artifact presenti e indicizzati;
   - `drive_file_id` valorizzato su ogni artifact;
   - zero job in `drive_pending`;
   - barrier di pubblicazione = 0;
   - job terminale `SUCCEEDED`, non `DEFERRED`;
   - tail post-processing ≤ 25 s misurata su `completed_at`, non `updated_at`.
5. Ripetere lo stesso payload verso una **seconda cartella**: i byte identici
   devono produrre una nuova consegna, non essere soppressi dall'outbox.
6. Interrompere il delivery dopo il primo chunk e riavviare: il relay deve
   riprendere dall'offset persistito, non reinviare l'intero MP4.

### Metriche da registrare

| Metrica | Dove | Atteso |
| --- | --- | --- |
| `drive_pending` | stato job | 0 alla chiusura |
| `wait_before_assets` | log delivery | non crescente con il numero di clip |
| `asset.download` p50/p95 | log worker | sotto la baseline shadow |
| `capacity_full` | log scheduler | nessun picco artificiale |
| `delivery_slot_idle` | log scheduler | coerente con il cooldown 30 s |
| tail post-processing | `completed_at - last_artifact_at` | ≤ 25 s |

### Criterio di chiusura

- [ ] 20/20 clip consegnate e indicizzate.
- [ ] Nessun `FAILED` tardivo dopo il render.
- [ ] Replay nella seconda cartella riuscito.
- [ ] Resume dopo interruzione senza re-upload completo.
- [ ] Le metriche sono registrate nel ticket con il run ID.

## Guardia sullo split

`6738fb956` porta `VELOX_FINAL_JOB_SPLIT_PREPARE` al default **`on`**. Il gate
verifica che il Master annunci `overlay_projection_finalize` e ricade sul
percorso seriale quando la capability manca, quindi un Master vecchio non
riceve un `PREPARE` base-only. Resta la guardia operativa: confronto pixel a
pixel su un job con overlay e canary prima di considerare lo split certificato.
