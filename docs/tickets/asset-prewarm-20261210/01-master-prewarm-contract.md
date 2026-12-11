# 01 — Contratto canonico `POST /api/v1/assets/prewarm`

**Dove vive:** `VeloxEditiingg` `origin/main`, commit `01a038f9` e `a8a3e1dc`.
**File Master:** `DataServer/internal/handlers/server/pipeline/asset_prewarm.go`,
`DataServer/internal/grpcserver/handler_prefetch.go`,
`DataServer/internal/handlers/server/pipeline/routes.go`.

## Perché non si crea un endpoint nuovo

Il prewarm è già un percorso separato da PREPARE:

- riceve solo asset immutabili (SHA, size, locator);
- richiede un worker esplicito;
- non crea job, task, render plan o overlay projection;
- risponde `202` quando il messaggio è accodato sul canale gRPC del worker;
- con `certify_video` esegue anche la certificazione sorgente.

Aggiungere `/api/v1/assets/warm` avrebbe duplicato validazione, dedup, canale
worker, certificazione e lifecycle. Il endpoint duplicato è stato rimosso.

## Richiesta

```http
POST /api/v1/assets/prewarm
Authorization: Bearer <M2M jobs.submit>
Content-Type: application/json

{
  "request_id": "run-123-prewarm-1",
  "worker_id": "host_57_129_132_133",
  "assets": [
    {
      "sha256": "0123...cdef",
      "drive_file_id": "1AbC...",
      "size_bytes": 12500000,
      "kind": "video",
      "mime_type": "video/mp4",
      "certify_video": true
    }
  ]
}
```

Il Master accetta anche `drive_file_id` + `source_uri` insieme; il 77 è più
stretto e ne manda **esattamente uno** per asset (ticket 02).

### Regole di validazione

- `request_id`: obbligatorio, massimo 128 caratteri.
- `worker_id`: obbligatorio; il prewarm non fa fan-out.
- `assets`: da 1 a 500.
- `sha256`: 64 caratteri esadecimali.
- `size_bytes`: positivo.
- `kind`: `video`, `image` o `audio`.
- almeno un locator tra `drive_file_id` e `source_uri`; se c'è `source_uri`,
  deve essere HTTPS con host.
- `certify_video` è ammesso solo con `kind=video`.
- Due asset con lo stesso SHA ma locator, size, kind o MIME diversi vengono
  rifiutati come `conflicting_asset_identity`; le ripetizioni identiche vengono
  deduplicate.

## Risposta

```http
HTTP/1.1 202 Accepted
{
  "ok": true,
  "request_id": "run-123-prewarm-1",
  "worker_id": "host_57_129_132_133",
  "queued_assets": 1,
  "certifications_queued": 1,
  "mode": "cache_only"
}
```

`queued_assets` è il numero deduplicato accettato dal Master, non il numero di
byte già scaricati. `certifications_queued` conta le richieste di
certificazione che non avevano già un certificato valido.

## Cosa fa il Master

1. Valida il body e canonicalizza SHA/locator/kind.
2. Per `certify_video`, costruisce la richiesta standalone con
   `BuildStandaloneVideoSourceCertification` (stessa identità
   content-addressed del percorso finale) e verifica
   `HasVideoSourceCertificate`; se il certificato esiste già, non accoda
   lavoro.
3. Verifica che il worker sia connesso e supporti `asset.prewarm.v1`.
4. Invia `AssetPrewarm` sul canale esistente, con gli asset deduplicati.
5. Non crea righe `jobs`, `task_specs` o delivery.

## Cosa fa il Worker

- risolve ogni asset nel cache resolver content-addressed;
- cache hit: nessun download;
- cache miss: download, verifica SHA/size, priorità speculativa;
- `certify_video`: esegue `video.source.certify.v1` sugli stessi byte e
  restituisce il certificato sul lifecycle stream;
- il Master valida e registra il certificato nello stesso registry usato da
  PREPARE/FINALIZE.

## Sicurezza

- Route montata con middleware M2M (`jobs.submit`), non pubblica.
- URL HTTPS obbligatorio; il worker usa i resolver già esistenti.
- Il worker è selezionato esplicitamente: nessun broadcast.
- Dedup per SHA e rifiuto delle identità contraddittorie.
- Limite di 500 asset per richiesta.

## Cosa il 77 non deve fare

- Non creare un secondo endpoint o una seconda tabella di certificati.
- Non mandare asset senza SHA/size.
- Non mandare tutta la libreria stock senza budget.
- Non usare `Poll()` per attendere il prewarm: non è un render job.
- Non attendere il `202` per decidere se continuare la generazione.

## Verifica live del contratto

```bash
curl -sS -o /tmp/prewarm.json -w '%{http_code}\n' \
  -H "Authorization: Bearer $VELOX_FINAL_JOB_M2M_SECRET" \
  -H 'Content-Type: application/json' \
  -d '{"request_id":"smoke-prewarm-1","worker_id":"host_57_129_132_133","assets":[{"sha256":"<64-hex>","drive_file_id":"<id>","size_bytes":1887364,"kind":"video","mime_type":"video/mp4","certify_video":true}]}' \
  https://<master>/api/v1/assets/prewarm
# atteso 202
```

Poi verificare che non sia nato un job:

```bash
sqlite3 <db> "select count(*) from jobs where id like '%prewarm%';"
# atteso 0
```
