# 20 — InstaeditLogin & PipelineGen client: chiudere i 5 gap su resumable recovery, riconciliazione e idempotenza composita

**Data:** 2026-12-11  
**Priorità:** **P1** (elimina re-upload completi su retry, perdita `videoID` su HTTP 200/201, 409 garantiti su refresh URL/retry e target bloccati in `publishing`)  
**Wave:** Wave 4 — Compattazione e qualità (Master Checklist #31 parte delivery + audit §11)  
**Repo & Revisioni verificate:**
- `InstaeditLogin`: `HEAD=ba42f30c09` (`origin/main=ba42f30c09`, pulito — molto più avanti della `a77e2fc815` dell'audit!)
- `PipelineGen` (`refactored/`): `HEAD=027a1a03bb`  
**File esatti:**
- `InstaeditLogin/internal/services/youtube_upload.go` (righe 99–184, 366–415)
- `InstaeditLogin/internal/services/youtube_upload_resumable.go` (righe 40–43, 304–321, 372–391)
- `InstaeditLogin/internal/repository/upload_job_youtube_session.go` (righe 12–69)
- `InstaeditLogin/internal/worker/upload_worker_publish.go` (righe 402–406)
- `InstaeditLogin/internal/repository/queries.go` (righe 214–256)
- `InstaeditLogin/pkg/api/deliveries_handler.go` (righe 35, 60) & `deliveries_batch_handler.go` (righe 65, 74)
- `InstaeditLogin/pkg/api/posts_create.go` (righe 113–142, 254–263) & `idempotency.go` (righe 87–132)
- `refactored/internal/platform/instaeditpublishing/client.go` (righe 158–171, 384–423, 477–526, 545–597)
- `refactored/internal/capabilities/youtube/jobs/upload_job_handler.go` (righe 153–164)  
**Stato:** `APERTO` (molte parti §11 già risolte in `ba42f30c09` — vedi sotto; **5 gap concreti verificati ancora aperti**)

---

## 1. Sintomo & spreco misurato

**Cosa è GIÀ RISOLTO in `InstaeditLogin` `ba42f30c09` (NON riaprire):**
- Separazione asincrona 4-stadi (`202 Accepted` → `VeloxArtifactDownloader` → Phase-1 private upload + transactional outbox → Phase-2 publish + `ReconcileWorker` + `YouTubeCopyrightWorker`).
- Quarantena `upload_result_unknown` (`48d390c6`), reconcile manuale operatore (`1174954c`), live-evidence delivery reconciliation via `YouTubeCopyrightWorker` (`2eb59e63`), safe lease reclaim con `youtube_video_id` (`863e2d59`), dead-letter/terminal retry senza re-upload (`d5487961`, `7afbd75b`, `fde769f2`, `3a3f743f`), Drive export reconciliation (`8486efce`), `Retry-After` su publish/reconcile/chunk PUT (`0da14d47`, `5b69141c`).

**I 5 gap reali ANCORA APERTI verificati nel codice:**
1. **Persistenza sessione YouTube resumable è DEAD CODE in produzione:** `AttachUploadSession` (`youtube_upload.go:155-160`) e `SaveYouTubeSession`/`ClearYouTubeSession` (`upload_job_youtube_session.go:12-69`) hanno **0 chiamanti in produzione**! `UploadVideoAsPrivate` (`youtube_upload.go:398`) apre sempre una nuova sessione da zero e `upload_jobs.youtube_session_uri` (1:1 con `upload_jobs`) non può nemmeno memorizzare sessioni per-canale su `youtube_target_publications`!
2. **`queryUploadStatus` distrugge il `videoID` su HTTP `200`/`201` (`youtube_upload_resumable.go:304-321`):** nel protocollo resumable Google, se l'ultimo chunk è già andato a buon fine prima di un timeout/drop, la query `PUT Content-Range: bytes */TOTAL` risponde `200 OK` o `201 Created` con `{"id":"<videoID>"}`. Oggi la riga 319 tratta ogni status `!= 308` come errore (`"unexpected status query response: 200"`), perdendo il video già creato su YouTube! Inoltre `queryUploadStatusWithRetry` (righe 372–391) ritenta anche su `ErrYouTubeSessionLost` (404).
3. **`initiateResumableSession` & `processYouTubeDelivery` buttano via 429 `Retry-After` e `ErrPermanentUpload`:** `youtube_upload_resumable.go:40-43` scarta body e header `Retry-After` su 429/5xx; `upload_worker_publish.go:402-406` ignora `Retry-After` e `ErrPermanentUpload`, bruciando 8 tentativi + quote API anche su errori 4xx permanenti!
4. **Nessuna riconciliazione automatica per `upload_result_unknown` né per target direct-API (`post.UploadJobID == nil`):** `upload_result_unknown` richiede intervento umano; i `post_targets` creati via `POST /api/v1/posts` (senza riga `youtube_target_publications`) con lease scaduta restano **bloccati per sempre in `status='publishing'`** (`queries.go:214-256` li salta!).
5. **Idempotency key e `request_sha256` rotti sui retry:**
   - `/internal/v1/deliveries` (`deliveries_handler.go:60`) hasha i **byte HTTP raw** inclusa la `download_url` firmata (che cambia quando scade/si rinnova il token!) → un retry legittimo dopo refresh URL riceve **HTTP 409 `idempotency_key_conflict`**!
   - `POST /api/v1/posts` (`posts_create.go:118,254-263`) scrive `idempotency_records` **dopo** `postStore.Create` (non atomico, errori ignorati), scade dopo 24 h e hasha `asset_id` effimero.
   - `refactored/internal/platform/instaeditpublishing/client.go:158-171, 407-419, 477-526`: usa `IdempotencyKey: jobID` (privo di destination, content SHA-256, account!), **ricarica l'intero MP4** ad ogni retry (`presign→upload→complete` → nuovo `asset_id` → **409 garantito**!) e poi tenta un recupero fragile basato solo su `title` esatto entro 24 h (che fallisce su `failed`/`dlq` e rischia di adottare il post sbagliato su due video con lo stesso titolo!).

---

## 2. Evidenza verificata nel codice

- `InstaeditLogin/internal/services/youtube_upload.go:155-160, 180-184, 366-415`
- `InstaeditLogin/internal/services/youtube_upload_resumable.go:40-43, 304-321, 372-391`
- `InstaeditLogin/internal/worker/upload_worker_publish.go:402-406`
- `InstaeditLogin/internal/repository/queries.go:214-256`
- `InstaeditLogin/pkg/api/deliveries_handler.go:35,60` & `deliveries_batch_handler.go:65,74`
- `InstaeditLogin/pkg/api/posts_create.go:113-142,254-263`
- `refactored/internal/platform/instaeditpublishing/client.go:158-171,407-419,477-526,545-597`

---

## 3. Causa radice

1. La migrazione al percorso a due fasi (`youtube_target_publications` + `/internal/v1/deliveries`) non ha portato con sé il cablaggio della sessione resumable per-canale né il client standalone `youtube.upload` di `PipelineGen`.
2. Gli hash di idempotenza HTTP hanno hashato il payload di trasporto grezzo (URL firmate temporanee, `asset_id` di upload transitori) invece della **identità semantica composita** `(destination, content_sha256, account_id, publish_intent)`.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Riparare `queryUploadStatus`, `initiateResumableSession` e `processYouTubeDelivery` (`InstaeditLogin`)

1. **`internal/services/youtube_upload_resumable.go:304-321` (`queryUploadStatus`):**
   - Cambiare il ritorno da `(offset int64, err error)` a `(status UploadProbeStatus, err error)` dove `UploadProbeStatus` distingue:
     - `Completed bool` + `VideoID string` (quando YouTube risponde **`200 OK` o `201 Created`**: parsare il JSON `{"id": "..."}` e restituire il `VideoID` completato senza mai ricaricare un byte!);
     - `ResumeOffset int64` (quando risponde `308 Resume Incomplete`, leggendo `Range: bytes=0-N` → `N+1`, o `0` se header `Range` assente);
     - `ErrYouTubeSessionLost` (su `404`/`410`).
   - In `queryUploadStatusWithRetry` (righe 372–391): uscire immediatamente (`return ..., ErrYouTubeSessionLost`) senza ritentare su `404`/`410` o `ErrPermanentUpload`.
2. **`internal/services/youtube_upload_resumable.go:40-43` (`initiateResumableSession`):**
   - Su `429` o `5xx`: leggere `Retry-After` e un estratto limitato del body (2 KiB) e restituire un errore tipizzato `*YouTubeRateLimitError{StatusCode, RetryAfter, Body}` / `*YouTubeTransientError`.
   - Su `4xx` permanenti (`400`, `401`, `403` non-quota, `422`): restituire `*ErrPermanentUpload`.
3. **`internal/worker/upload_worker_publish.go:402-406` (`processYouTubeDelivery`):**
   - Ispezionare l'errore:
     - `errors.As(err, &rateLimitErr)` → schedulare il retry rispettando `rateLimitErr.RetryAfter` (senza consumare quota/backoff fisso errato);
     - `errors.Is(err, ErrPermanentUpload)` → portare direttamente a stato terminale/DLQ con codice errore reale invece di bruciare 8 tentativi e 8 prenotazioni di quota YouTube.

### Passo 2 — Persistere e riprendere la sessione resumable per-canale (`youtube_target_publications`)

1. Nuova migrazione SQL additiva in `InstaeditLogin/migrations/`:
   - Aggiungere `resumable_session_uri_enc BYTEA`, `resumable_uploaded_bytes BIGINT DEFAULT 0`, `resumable_session_expires_at TIMESTAMPTZ` su `youtube_target_publications` (per-canale, non solo su `upload_jobs`!).
2. Cablare `AttachUploadSession` (o il nuovo `TargetSessionStore` con cifratura a riposo già esistente) nel `UploadWorker` in produzione:
   - Prima di `initiateResumableSession` in `UploadVideoAsPrivate`: se `youtube_target_publications` ha un `resumable_session_uri_enc` valido non scaduto, chiamare `queryUploadStatus`:
     - se `Completed == true` → salvare subito `youtube_video_id` e transizionare a `youtube_uploaded` (**0 byte re-upload!**);
     - se `ResumeOffset > 0` → riprendere lo streaming dal byte `ResumeOffset`;
     - se `ErrYouTubeSessionLost` → azzerare la sessione e aprirne una nuova.
   - Dopo `initiateResumableSession`, salvare immediatamente `resumable_session_uri_enc` **prima** di inviare il primo chunk; cancellarla a upload completato.

### Passo 3 — Riconciliazione automatica di `upload_result_unknown` e target direct-API orfani

1. **Worker di riconciliazione per `upload_result_unknown`:**
   - Se `youtube_target_publications` è in `upload_result_unknown` e possiede `resumable_session_uri_enc`: interrogare `queryUploadStatus` automaticamente:
     - `200`/`201` con `VideoID` → invocare `ReconcileUnknownUpload` automaticamente!
     - `308` con `ResumeOffset < totalSize` → la sessione è ancora aperta e incompleta → riprendere in sicurezza (`ready_to_upload` mantenendo la `resumable_session_uri_enc`) senza rischio duplicati!
     - `404`/`410` (sessione scaduta) → mantenere `upload_result_unknown` per controllo/reconcile esplicito (o lookup sicuro su YouTube Data API solo se `external_delivery_id` è nel metadata privato).
2. **Direct-API `post_targets` (`post.UploadJobID == nil`, `queries.go:214-256`):**
   - Non lasciare mai un target scaduto in `status='publishing'` in eterno: se la lease è scaduta e non esiste `youtube_video_id`, transizionarlo esplicitamente in uno stato riconciliabile/quarantena (`reconcile_required` o `failed` con `error_code='UPLOAD_LEASE_EXPIRED_NO_VIDEO_ID'`) con alert/evento, invece di ignorarlo silenziosamente per sempre.

### Passo 4 — Idempotency key composita e `request_sha256` semantico (`InstaeditLogin` + `PipelineGen`)

1. **`InstaeditLogin` `/internal/v1/deliveries` (`deliveries_handler.go:60`, `deliveries_batch_handler.go:65`):**
   - Calcolare `request_sha256` su una **struttura canonica semantica** che include:
     `{external_destination_id, artifact_sha256, artifact_size_bytes, title, description, language, privacy, publish_at, tags, publish_intent}`
     ed **ESCLUDE** i campi di trasporto volatili (`download_url` firmata, `callback_url` token, spaziature JSON)!
   - Usare la **stessa** funzione `CanonicalDeliveryRequestDigest(req)` sia nell'endpoint singolo sia in quello batch.
   - Risultato: un retry dopo scadenza/rinnovo della `download_url` firmata con stessa `idempotency_key` non provoca più `409`, ma aggiorna/riusa in modo idempotente la delivery esistente!
2. **`InstaeditLogin` `POST /api/v1/posts` (`posts_create.go:113-142, 254-263`):**
   - Inserire `idempotency_records` **nella stessa transazione SQL** di `postStore.Create` (eliminando la race post-commit!).
   - Estendere la retention da 24 h a 30 giorni (o legata al ciclo di vita del post).
   - Includere `content_sha256` (quando fornito nel body) nel confronto di idempotenza al posto dell'effimero `asset_id`.
3. **`PipelineGen` `refactored/internal/platform/instaeditpublishing/client.go` & `youtube/jobs/upload_job_handler.go`:**
   - Costruire una **chiave di idempotenza composita canonica**:
     ```go
     // Distingue chiaramente:
     // - retry dello stesso intento (stesso publishIntentID) -> stessa chiave -> riusa delivery/post
     // - ripubblicazione intenzionale dello stesso video (nuovo publishIntentID) -> chiave diversa -> consentita!
     idempotencyKey = sha256(fmt.Sprintf("v2|%s|%s|%s|%s",
         destinationID,       // destinazione
         video.SHA256,        // contenuto (64 hex)
         platformAccountID,   // account / canale
         publishIntentID,     // intento di pubblicazione (j.ID / explicit intent)
     ))
     ```
   - **Migrare `youtube.upload` standalone al percorso canonico `/internal/v1/deliveries`** (già usato da Velox Master) oppure persistere `(asset_id, post_id)` sul checkpoint del job `youtube.upload` prima di `createPost`, così un retry:
     - **NON** ricarica i byte dell'MP4 se `asset_id`/`post_id` è già persistito;
     - **NON** ricorre al matching euristico per solo `title` in `recoverIdempotentPost` (che va integrato con verifica esplicita di `content_sha256` e supporto a `/internal/v1/deliveries/{id}/retry` per `failed`/`dlq`);
     - passa un `Idempotency-Key` valorizzato anche su `POST /api/v1/posts/{id}/publish` (oggi `""` a `client.go:545`).
   - Assicurarsi che **nessun fallimento di pubblicazione social** propaghi mai un fallimento al render video certificato a monte (il render resta `SUCCEEDED` con artifact durevole, e solo la delivery va in retry/DLQ).

### Passo 5 — Cosa NON fare

- **NON** costruire un terzo workflow di pubblicazione social nel Producer: consolidare su `/internal/v1/deliveries` e `InstaeditLogin` esistenti.
- **NON** rimuovere la quarantena `upload_result_unknown` per rilanciare ciecamente `videos.insert` (creerebbe duplicati pubblici su YouTube).

---

## 5. Piano di test e comandi di verifica esatti

### Test da aggiungere
1. **`InstaeditLogin`:**
   - `TestQueryUploadStatus_Handles200And201AsCompletedWithVideoID`: mock HTTP `200` e `201` con `{"id":"yt_abc123"}` → restituisce `Completed=true, VideoID="yt_abc123"`, 0 re-upload.
   - `TestUploadVideoAsPrivate_ResumesPersistedSessionAfterCrash`: 1º tentativo salva `resumable_session_uri_enc`, simula crash a metà; 2º tentativo interroga `308 Range` e riprende dall'offset salvato.
   - `TestProcessYouTubeDelivery_Honors429RetryAfterAndFailsFastOnPermanent4xx`: 429 con `Retry-After: 120` schedula >= 120 s; 400 permanent va diretto a DLQ al tentativo 1.
   - `TestDeliveriesIdempotency_AllowsRetryWithRefreshedSignedDownloadURL`: due `POST /internal/v1/deliveries` con stessa `idempotency_key`, stesso `artifact_sha256` ma `download_url` diversa → `202` idempotente (non `409`!); cambiare `artifact_sha256` con stessa chiave → `409`.
   - `TestCreatePost_IdempotencyRecordAtomicInTransaction`: verifica rollback/commit atomico.
2. **`PipelineGen` (`internal/platform/instaeditpublishing/`):**
   - `TestCompositeIdempotencyKey_DistinguishesRetryFromIntentionalRepublish`: stesso video + stesso account + stesso intent → chiave identica; nuovo intent → chiave diversa.
   - `TestClientRetry_DoesNotReuploadMP4WhenPostOrDeliveryAlreadyExists`.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/InstaeditLogin
go test -race -count=1 ./internal/worker/... ./internal/repository/... ./internal/services/... ./internal/outbox/... ./pkg/api/...
make verify

cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 ./internal/platform/instaeditpublishing/... ./internal/capabilities/youtube/jobs/...
```

---

## 6. Criteri di accettazione

- [ ] `queryUploadStatus` gestisce HTTP `200`/`201` estraendo `videoID` e non ritenta su `404`/`410`.
- [ ] Sessioni resumable per-canale persistite su `youtube_target_publications` e riprese dopo crash/restart senza duplicare upload.
- [ ] `initiateResumableSession` e `processYouTubeDelivery` rispettano `Retry-After` su 429 e falliscono subito su 4xx permanenti.
- [ ] `upload_result_unknown` riconciliato automaticamente quando la sessione resumable risponde `200`/`201`/`308`; nessun target direct-API resta bloccato in `publishing`.
- [ ] `request_sha256` di `/internal/v1/deliveries` ignora le URL firmate volatili; `PipelineGen` usa chiave composita `(destination, content_sha256, account, publish_intent)` e non ricarica l'MP4 su retry.
- [ ] `make verify` verde su `InstaeditLogin` e `go test -race` verde su `PipelineGen`.

---

## 7. Rischi e rollback

- **Rischio:** cambiare `request_sha256` di `/internal/v1/deliveries` potrebbe far divergere l'hash di un retry di una delivery creata immediatamente prima del deploy.  
  **Mitigazione:** versione dual-check transitoria per 24 h (accetta match sul nuovo `canonical_request_sha256` oppure sul vecchio `request_sha256` raw per righe pre-migrazione), poi solo canonico.
- **Rischio:** un bug nella ripresa `308` potrebbe mandare chunk con offset errato.  
  **Mitigazione:** validare sempre `0 <= resumeOffset <= fileSize`, cercare esplicitamente `file.Seek(resumeOffset, io.SeekStart)` e testare con mock Google resumable server (partial chunk + 200 + 308 + 404).
- **Rollback:** migrazione SQL additiva (colonne nullable su `youtube_target_publications`); revert applicativo sicuro senza downtime.
