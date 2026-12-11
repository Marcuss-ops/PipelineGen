# 03 — `destination.drive_folder_id` non basta: il render non finisce su Drive

**Data:** 2026-12-10
**Priorità:** P2 (nessun dato perso, ma la consegna richiesta non avviene)
**Area:** `config.yaml` (`jobs.clip_render_delivery_mode`),
`internal/capabilities/cliprender/adapters/cliprender_publisher.go`,
`internal/capabilities/cliprender/worker_result.go`
**Stato:** upload manuale eseguito; modalità automatica aperta.

---

## 1. Sintomo

Il job è `SUCCEEDED`, il media asset è `PUBLISHED`, ma:

```json
{
  "asset": {
    "delivery_status": "not_required",
    "drive_file_id": "",
    "drive_link": "",
    "drive_pending": false
  }
}
```

Nonostante il payload contenesse:

```json
"destination": {
  "drive_folder_id": "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
}
```

L'asset esiste solo nell'ObjectStore
(`http://localhost:9000/objects/<sha256>`), non su Drive.

## 2. Causa

`config.yaml` (riga ~348):

```yaml
jobs:
  clip_render_delivery_mode: "object_store"
```

Il commento nello stesso file lo dice esplicitamente: `object_store` tiene i
byte certificati sull'ObjectStore e li serve dalla rotta media autenticata;
`drive` è un override legacy esplicito. `destination.drive_folder_id` sceglie
**dove** pubblicare se la delivery è Drive, ma non **attiva** la delivery.

La scelta è server-wide, non per richiesta: non esiste un campo
`destination.deliver_to_drive` nel payload.

## 3. Soluzione applicata per la demo

Poiché cambiare la modalità globale non era necessario per una singola clip:

1. scaricare l'artefatto certificato dall'ObjectStore con il token
   dell'artifact store (header `Authorization: Bearer <token>`);
2. caricarlo su Drive con il comando canonico:

```bash
cd refactored
SHA=$(sha256sum /tmp/albano-fullgrid.mp4 | awk '{print $1}')
bin/admin upload-drive-file \
  --file /tmp/albano-fullgrid.mp4 \
  --parent 1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS \
  --name "Albano e Romina - clip 09 - FULL GRID subs plate 1920x1080.mp4" \
  --sha256 "$SHA" \
  --resume \
  --verify-md5 \
  --json
```

Output verificato:

```json
{"file_id":"1xAGllAkJAdQRS_Ber8Bv68lHZM_dzNpZ","size_bytes":2178595,
 "sha256":"93821872…2768","md5":"b86b7327…bf2","verified":true,"reused":true}
```

## 4. Fix definitivo — consegna Drive automatica

### Opzione A — server-wide (subito)

1. Nel file di ambiente del servizio (non nel repository, per non versionare
   configurazione di host):
   ```
   VELOX_CLIP_RENDER_DELIVERY_MODE=drive
   ```
   oppure in `config.yaml`:
   ```yaml
   jobs:
     clip_render_delivery_mode: "drive"
   ```
2. Riavviare il servizio:
   ```bash
   sudo systemctl restart pipelinegen
   ```
3. Verificare che la modalità sia attiva:
   ```bash
   curl -fsS http://127.0.0.1:8000/health | jq .
   ```
4. Rilanciare il payload e attendere il child settle. Il risultato deve
   contenere:
   ```json
   "delivery_status": "published",
   "drive_file_id": "…",
   "drive_link": "https://drive.google.com/file/d/…/view"
   ```
5. Verificare che il file esista nella cartella richiesta e che SHA-256/MD5
   coincidano con l'artefatto:
   ```bash
   bin/admin upload-drive-file --file /tmp/out.mp4 --parent <folder> \
     --name "verifica.mp4" --resume --verify-md5 --json
   ```
   (con `--resume` e lo stesso nome+hash deve rispondere `reused: true`).

### Opzione B — per richiesta (preferibile a lungo termine)

1. Aggiungere a `DestinationSpec`:
   ```go
   DeliverToDrive bool `json:"deliver_to_drive,omitempty"`
   ```
2. In `Normalize`, lasciare il default alla modalità globale; in
   `Validate`, rifiutare `deliver_to_drive=true` se il resolver Drive non è
   wired (stesso pattern di `subfolder_name`).
3. In `worker_result.go`, passare l'intenzione al publisher: la decisione
   diventa `deliverToDrive || mode == "drive"`, e va inclusa nel fingerprint
   (due richieste identiche con delivery diversa non devono condividere la
   cache entry).
4. Test: richiesta con `deliver_to_drive=true` in modalità object_store ⇒
   upload eseguito; richiesta senza flag ⇒ `not_required`.
5. **Criterio di accettazione**: un payload con `destination.drive_file_id`
   valorizzato e `deliver_to_drive=true` produce un asset con
   `delivery_status=published` e un `drive_file_id` non vuoto, senza upload
   manuale.

## 5. Nota operativa

Il media route `/api/v1/media/assets/{id}/content` richiede un bearer M2M con
scope `media.read`; l'admin token da solo risponde `401 m2m bearer token
required`. Per gli script di consegna usare il token ObjectStore (come sopra)
o il comando `velox download <asset_id> --m2m`.
