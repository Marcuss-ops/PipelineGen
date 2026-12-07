# Social Publishing Manager — mappa M2M tra Velox e InstaEdit

**Data:** 2026-12-07
**Metodo:** lettura del codice di `refactored/` (PipelineGen),
`VeloxEditiingg/DataServer` (Master) e `InstaeditLogin` (InstaEdit).
**Nessuna chiamata live:** i codici di stato attesi sono dedotti dai
middleware, non osservati in produzione. La sezione [Verifica](#8-verifica)
contiene le probe che li rendono osservabili.
**Perimetro:** la superficie machine-to-machine necessaria alle funzionalità
del piano Social Publishing Manager. Non copre OAuth, la UI InstaEdit, il
render, né il catalogo media.

---

## 0. In una riga

Il **catalogo canali** esiste già ed è leggibile in M2M. **Inventario video,
conteggi, calendario, copertine multiple, modifica metadata con tags, Content
Buffer e ricontrollo copyright** non hanno un endpoint M2M. Prima di
aggiungerli va chiuso un disallineamento di contratto: il client Velox chiama
`/api/v1/velox/*` su `SOCIAL_API_URL`, mentre il repo InstaEdit monta lo stesso
servizio su `/internal/v1/*`. Una delle due forme è un alias d'edge non
presente nel repository, oppure le chiamate non arrivano.

---

## 1. Le tratte e le credenziali

| # | Tratta | Chi chiama → chi risponde | Credenziale | Path | Codice |
|---|---|---|---|---|---|
| **A** | PipelineGen → Master | `veloxsocial`, job submit | `Authorization: Bearer <M2M key>`; scope `jobs.submit` + `social.channels.read`; chiave legata a **un** workspace | `/api/v1/social/*`, `/api/v1/jobs`, `/api/v1/script/*` | `internal/platform/veloxsocial/client.go` |
| **B0** | Master → social API | `socialclient` → `SOCIAL_API_URL` | `Authorization: Bearer $SOCIAL_API_TOKEN` | `/api/v1/velox/deliveries`, `/api/v1/velox/deliveries/batch`, `/api/v1/velox/deliveries/{id}`, `/api/v1/velox/deliveries/{id}/retry`, `/api/v1/velox/destinations/resolve-target`, `/api/v1/velox/destinations/{id}/validate`, `/api/v1/velox/destinations/{id}/videos` | `VeloxEditiingg/DataServer/internal/socialclient/` |
| **B1** | Master → InstaEdit (contratto interno) | `VeloxModule` | `Authorization: Bearer $VELOX_API_TOKEN` (lo stesso segreto di B0) | `/internal/v1/destinations/{id}/validate`, `/internal/v1/destinations/resolve-target`, `/internal/v1/deliveries`, `/internal/v1/deliveries/{id}`, `/internal/v1/thumbnail-sessions` | `InstaeditLogin/pkg/api/modules_velox.go` |
| **C** | PipelineGen → InstaEdit (diretto, `youtube.upload`) | `instaeditpublishing` | `Authorization: Bearer sk_live_…` (API key workspace, permessi `read, accounts, media, write, publish`) | `/api/v1/publishing/targets`, `/api/v1/media/presign`, `/api/v1/media/{id}/complete`, `/api/v1/posts`, `/api/v1/posts/{id}/targets`, `/api/v1/post-targets/{id}` | `internal/platform/instaeditpublishing/client.go` |
| **D** | InstaEdit delivery worker → Master | download degli MP4 caricati via `/social/publish` | `Authorization: Bearer $SOCIAL_API_TOKEN`; `Origin` vietato | `/api/internal/assets/{id}/download` | `VeloxEditiingg/DataServer/internal/handlers/server/pipeline/routes.go:64` |

### 1.1 B0 e B1 sono lo stesso confine, con due nomi

`VeloxEditiingg/deploy/velox-server.env.example` dice, alla riga 215, che per
InstaEdit `SOCIAL_API_URL` è `https://api.instaedit.org` e che
`SOCIAL_API_TOKEN` deve combaciare con `VELOX_API_TOKEN` di InstaEdit: sono
dunque lo stesso servizio. Ma i path non combaciano:

- il client Velox costruisce **solo** `/api/v1/velox/*`
  (`socialclient/client.go:120,165,198,241,343`;
  `socialclient/targets.go:119,161`);
- il repo InstaEdit registra **solo** `/internal/v1/*`
  (`pkg/api/modules_velox.go:72-101`) e non contiene nessuna occorrenza di
  `api/v1/velox/destinations` o `api/v1/velox/deliveries`.

Le due ipotesi, entrambe compatibili con il codice letto:

1. l'edge di `api.instaedit.org` riscrive `/api/v1/velox/*` →
   `/internal/v1/*` (nessuna traccia nel repository: sarebbe infrastruttura);
2. il servizio che risponde su `SOCIAL_API_URL` è una build diversa da questo
   `InstaeditLogin` (il "social_repo" citato dai commenti di `socialclient`).

**Questa è la prima cosa da verificare** (comandi in §8): se B0 risponde 404,
tutto il resto della mappa descrive endpoint che il Master non riesce a
raggiungere, indipendentemente da quante route si aggiungono.

### 1.2 Scope e workspace lato Master

`/api/v1/social/*` è montato su `m2mJobsAuth`, cioè
`NewM2MJwAuthMiddleware` → **richiede `jobs.submit`** per tutte le route
(`routes.go:55-60`, `m2m_auth.go:210-211`). I handler aggiungono poi:

| Route | Scope richiesto dal middleware | Scope richiesto dal handler |
|---|---|---|
| `GET /api/v1/social/channels` | `jobs.submit` | `social.channels.read` |
| `GET /api/v1/social/channels/{destination_id}/videos` | `jobs.submit` | `social.channels.read` |
| `POST /api/v1/social/publish` | `jobs.submit` | `jobs.submit` **e** `social.channels.read` |
| `GET /api/v1/social/publications/{id}` e `/deliveries` | `jobs.submit` | `jobs.submit` **e** `social.channels.read` |
| `POST /api/v1/social/publications/{id}/retry` | `jobs.submit` | `jobs.submit` **e** `social.channels.read` |

Conseguenze operative:

- una chiave creata per il solo Social Publishing Manager **non basta**: senza
  `jobs.submit` il middleware risponde 403 `m2m_scope_rejected` prima ancora di
  leggere `social.channels.read`;
- `M2MAPIKey.WorkspaceID` (`internal/m2mkeys/m2mkeys.go:48`) è un singolo
  workspace; `0` è la chiave legacy globale. Le route social rifiutano
  `workspace_id` diverso dalla chiave con 404 `workspace_not_found`
  (`publishing_channels.go:78-82`). Un manager multi-workspace richiede una
  chiave per workspace, oppure una chiave globale e un controllo esplicito;
- lo scope match è case-insensitive ma **esatto**, senza wildcard
  (`m2mkeys_effective.go:17-28`).

---

## 2. Superficie M2M del Master (esistente)

| Endpoint | Cosa fa | Upstream | Stato |
|---|---|---|---|
| `GET /api/v1/social/channels?workspace_id=&platform=&platform_account_id=` | catalogo canali + gruppi, con `status`, `can_publish`, `block_reason`, `capabilities{upload_video,set_thumbnail,publish,schedule}` e `destination_id` opaco | `POST /resolve-target` con `target.type=catalog` (B0) | ✅ live, ma con il vincolo scope di §1.2 |
| `GET /api/v1/social/channels/{destination_id}/videos?workspace_id=&page_token=` | proxy **grezzo** della vista privati+copyright di una destinazione | `GET /api/v1/velox/destinations/{id}/videos` (B0) | ⚠️ parziale e non normalizzato: il body è quello dell'upstream, nessun contratto M2M stabile |
| `POST /api/v1/social/publish` | upload MP4 multipart e fan-out su InstaEdit; ritorna `publication_id`, `deliveries[]` | `POST /api/v1/velox/deliveries/batch` (B0) | ✅ codice; bloccato in pratica dallo scope (ticket 16) |
| `GET /api/v1/social/publications/{id}` | stato aggregato della pubblicazione | store `social_publications` del Master | ✅ |
| `GET /api/v1/social/publications/{id}/deliveries` | dettaglio per destinazione | idem | ✅ |
| `POST /api/v1/social/publications/{id}/retry` | retry delle consegne fallite | `POST /api/v1/velox/deliveries/{id}/retry` (B0) | ✅ |
| `POST /api/v1/publications/preview` | anteprima del piano di delivery | planner locale | ✅ (fuori dal namespace `/social`) |

Retired per scelta: `POST /api/v1/publishing/targets` e `/catalog` rispondono
`410 editor_catalog_removed`. Il catalogo è solo `/social/channels`.

`POST /social/publish` è multipart e richiede `file`, `workspace_id`,
`idempotency_key`, `publishing_targets` (JSON, max 100) e
`publication_metadata` (JSON, `title` obbligatorio).

`GET /social/channels/{id}/videos` è l'unica lettura video oggi esposta. Il suo
handler si limita a `c.Data(...)` sul body upstream
(`publishing_channel_videos.go:52`): non c'è paginazione normalizzata, né
`counts`, né filtro di stato, né schema versionato.

---

## 3. Superficie InstaEdit: cosa è machine-accessible

Solo le route registrate con `protectedWithAPIKeyPermission` rendono un bearer
`sk_live_…` utilizzabile: quel wrapper deposita `ApiKeyIdentity` prima di
`r.protected` (`pkg/api/auth_middleware.go:88-160`). Con il solo `r.protected`
un bearer `sk_` attraversa il layer JWT **senza identità**
(`internal/auth/jwt_middleware.go:38-41`) e l'handler fallisce su
`identity == nil` / `UserID() <= 0` (es. 401 `missing user identity` in
`pkg/api/publishing_targets.go:74-78`). `/internal/v1/*` usa un middleware
separato con il token statico `VELOX_API_TOKEN`.

| Endpoint InstaEdit | Guard | API key? | Usato da | Stato per il piano |
|---|---|---|---|---|
| `POST /internal/v1/destinations/resolve-target` | `VELOX_API_TOKEN` | — (service) | catalogo Master | ✅ |
| `POST /internal/v1/destinations/{id}/validate` | `VELOX_API_TOKEN` | — | enqueue del Master | ✅ |
| `POST /internal/v1/deliveries`, `GET /internal/v1/deliveries/{id}` | `VELOX_API_TOKEN` | — | consegna finale | ✅ |
| `POST /internal/v1/thumbnail-sessions` | `VELOX_API_TOKEN` | — | provisionamento editor copertine | ✅ |
| `GET /api/v1/publishing/targets` | `r.protected` | ❌ | `instaeditpublishing.fetchChannels` (C) | **gap**: il client diretto manda una API key e riceve 401 |
| `POST /api/v1/media/presign`, `POST /api/v1/media/{id}/complete` | editor session → `protectedWithAPIKeyPermission("media")` | ✅ `media` | upload diretto (C) | ✅ |
| `POST /api/v1/posts` | `protectedWithAPIKeyPermission("write")` | ✅ `write` | creazione post (C) | ✅ |
| `GET /api/v1/posts` | `r.protected` | ❌ | recovery da 409 (`recoverIdempotentPost`) | **gap**: il recovery non può listare |
| `GET /api/v1/posts/{id}/targets` | `r.protected` | ❌ | recovery da 409 | **gap** |
| `POST /api/v1/posts/{id}/publish` | `protectedWithAPIKeyPermission("publish")` | ✅ `publish` | pubblicazione (C) | ✅ |
| `POST /api/v1/posts/{id}/schedule` | `r.protected` | ❌ | scheduling del piano | **gap** |
| `PATCH /api/v1/posts/{id}` | `r.protected` | ❌ | modifica di un post schedulato | **gap** |
| `POST /api/v1/posts/{id}/cancel`, `/retry` | `r.protected` | ❌ | controllo pubblicazione | **gap** |
| `GET /api/v1/post-targets/{id}` | `protectedWithAPIKeyPermission("write")` | ✅ `write` | polling (C) | ✅ |
| `GET /api/v1/groups/{g}/youtube/videos` | `r.protected` | ❌ | inventario per canale | **gap** (e richiede `group_id`, non la destination opaca) |
| `PATCH /api/v1/groups/{g}/youtube/videos/{v}` | `r.protected` | ❌ | modifica metadata | **gap**; il body non ha `tags` |
| `POST /api/v1/groups/{g}/youtube/videos/{v}/thumbnail` | `r.protected` | ❌ | copertina | **gap** |
| `POST /api/v1/accounts/{a}/youtube/videos/{v}/thumbnail` | `r.protected` | ❌ | copertina per video privato | **gap** |
| `GET /api/v1/youtube/copyright-alerts`, `/copyright-check` | `r.protected` | ❌ | copyright | **gap** |
| `POST /api/v1/agent/calendar/events/batch` (max 20), `GET`/`PATCH`/`DELETE /events/{event_key}`, `GET /events/by-job/{job_id}`, `POST /events/{event_key}/cancel` | `protectedWithAPIKeyPermission("automation")` | ✅ `automation` | worker 77 (`InstaeditScheduling`) | ✅ scrittura; ❌ nessuna lista per intervallo/account |

Il calendario M2M quindi **esiste già** come scrittura per evento, ma non ha una
lettura aggregata (`from`/`to`, canale, stato): non basta per la vista calendario
del manager.

---

## 4. Matrice funzionalità → copertura M2M

| # | Funzionalità del piano | Endpoint M2M oggi | Upstream | Stato |
|---|---|---|---|---|
| 1 | Titolo/descrizione/tags automatici | job submit + `publication_metadata` | contratto delivery | ✅ in generazione; ⚠️ per-canale non esprimibile sul ramo script (§6.2) |
| 2 | Copertine multiple generate | — | nessuno storage varianti | ❌ |
| 3 | Selezione/sostituzione copertina | — | `thumbnails.set` JWT-only | ❌ M2M; ⚠️ funzione presente in UI |
| 4 | Catalogo canali | `GET /social/channels` | `/resolve-target` | ✅ |
| 5 | Inventario video per canale | `GET /social/channels/{id}/videos` | `/destinations/{id}/videos` | ⚠️ solo privati+copyright, body grezzo |
| 6 | Conteggi per canale/stato | — | — | ❌ |
| 7 | Modifica metadata post-upload | — | PATCH group videos (JWT, no tags) | ❌ |
| 8 | Calendario | — | agent calendar (solo per evento) | ❌ lettura |
| 9 | Scheduling automatico per canale | — | `publish_at` nel delivery; `/posts/{id}/schedule` JWT | ❌ orchestrato |
| 10 | Content Buffer | — | — | ❌ |
| 11 | Ricontrollo copyright | — | `/copyright-check` JWT | ❌ |
| 12 | Upload privato + distribuzione | `POST /social/publish` | `/deliveries/batch` | ✅ codice; 403 scope (ticket 16) |
| 13 | API pubbliche/M2M | 6 route `/social/*` | — | ⚠️ 6 su ~11 |

---

## 5. Endpoint mancanti: contratto proposto

Regole comuni: bearer M2M, `workspace_id` obbligatorio e uguale alla chiave,
idempotenza obbligatoria sulle scritture, `destination_id` opaco come unica
chiave di canale (mai `channel_name`), errori con lo stesso vocabolario del
catalogo (`target_error_code`, `block_reason`).

### 5.1 Inventario e conteggi (funzionalità 5-6)

Estendere l'esistente, non aggiungere una seconda vista:

```
GET /api/v1/social/channels/{destination_id}/videos
  ?workspace_id=5
  &status=all|private|public|unlisted|scheduled|failed   # default: private
  &published_after=2026-01-01T00:00:00Z
  &cursor=…
  &limit=50

200 {
  "workspace_id": 5,
  "destination_id": "instaedit_extdst_01JABC",
  "items": [{
    "video_id": "AbCd1234",
    "title": "…",
    "privacy_status": "private",
    "upload_status": "processed",
    "published_at": "2026-12-01T18:00:00Z",
    "thumbnail_url": "https://i.ytimg.com/…",
    "copyright_status": "clean"
  }],
  "next_cursor": "…",
  "counts_by_status": {"private": 12, "public": 140, "scheduled": 3, "failed": 0}
}
```

Upstream: oggi `/api/v1/velox/destinations/{id}/videos` (B0) non ha né `status`
né `counts`. Serve una route InstaEdit `GET /internal/v1/destinations/{id}/videos`
che risolva la destination verso gli account del workspace e usi
`videos.list` per stato; `counts` si calcola sulla stessa pagina con una query
`counts=true` (evitare una seconda scansione).

### 5.2 Dettaglio e modifica metadata (funzionalità 7)

```
GET   /api/v1/social/videos/{video_id}?workspace_id=&destination_id=
PATCH /api/v1/social/videos/{video_id}
{"workspace_id":5,"destination_id":"instaedit_extdst_01JABC",
 "title":"…","description":"…","tags":["storia","roma"],
 "category_id":"24","default_language":"it",
 "localizations":{"en":{"title":"…","description":"…"}}}
```

`PATCH` deve essere **parziale** e preservare i campi omessi (il merge oggi lo
fa già InstaEdit). Due modifiche necessarie a valle:

1. `YouTubeMetadataPatch` non ha `Tags`
   (`InstaeditLogin/internal/models/youtube_metadata.go`): va aggiunto, altrimenti
   i tags vengono ri-inviati verbatim e mai modificati;
2. `PATCH /api/v1/groups/{g}/youtube/videos/{v}` è JWT-only: va registrata con
   `protectedWithAPIKeyPermission("write")` oppure esposta come
   `/internal/v1/videos/{id}`.

### 5.3 Copertine (funzionalità 2-3)

```
POST /api/v1/social/videos/{video_id}/thumbnails   # multipart o {asset_id}
GET  /api/v1/social/videos/{video_id}/thumbnails   # varianti + selected
PUT  /api/v1/social/videos/{video_id}/thumbnails/{variant_id}/select
```

Oggi non esiste alcun archivio di varianti in nessuno dei tre repo. Il `select`
può riusare `POST /api/v1/groups/{g}/youtube/videos/{v}/thumbnail` (o la variante
`/accounts/…`), che chiama `thumbnails.set` ma è JWT-only. Lo storage delle
varianti è una decisione nuova: quella del Master evita di aggiungere tabelle a
InstaEdit, ma la copertina serve a InstaEdit al momento del `thumbnails.set`,
quindi la variante selezionata va comunque consegnata come asset id.

### 5.4 Calendario e scheduling (funzionalità 8-9)

```
GET  /api/v1/social/calendar?workspace_id=5&from=…&to=…&destination_id=&status=
POST /api/v1/social/schedules
{"workspace_id":5,"destination_id":"instaedit_extdst_…",
 "cadence":{"kind":"weekly","weekdays":[1,4],"time":"18:00","timezone":"Europe/Rome"},
 "window":{"from":"2026-12-08","to":"2027-01-31"},
 "metadata_defaults":{"privacy_status":"private","tags":["storia"]}}
PATCH /api/v1/social/publications/{id}/schedule  {"publish_at":"…"}
POST  /api/v1/social/publications/{id}/cancel
```

Il contratto di consegna **accetta già `publish_at`** (RFC3339, §5 di
`InstaeditLogin/docs/velox-instaedit-contract.md`;
`DeliverArtifactRequest.PublishAt` in `socialclient/requests.go`). Il problema
è a monte:

- `instaeditpublishing.createPostRequest` non ha `publish_at`
  (`wire.go:79-84`): il ramo `youtube.upload` non può schedulare;
- `finalJobPublicationMetadata` non copia `publish_at`
  (`remote_final_job_config.go:204-233`): il ramo script nemmeno;
- `POST /api/v1/posts/{id}/schedule` è JWT-only e non c'è una lettura
  calendario. La scrittura per evento esiste (`agent/calendar/events`), ma senza
  query per intervallo non si costruisce la vista.

### 5.5 Content Buffer (funzionalità 10)

```
GET    /api/v1/social/buffer?workspace_id=&destination_id=&status=
POST   /api/v1/social/buffer
PATCH  /api/v1/social/buffer/{item_id}
DELETE /api/v1/social/buffer/{item_id}
```

Non esiste in nessun repo. È l'unica funzionalità senza un upstream a cui
appoggiarsi: va deciso se il buffer è **editoriale** (Master: titolo, sorgente,
canale, finestra; la consegna avviene alla scadenza) o **di pubblicazione**
(InstaEdit: post in stato draft). La prima evita di duplicare la coda di
InstaEdit, la seconda riusa `POST /posts` + `schedule`.

### 5.6 Copyright (funzionalità 11)

```
POST /api/v1/social/videos/{video_id}/copyright-check
{"workspace_id":5,"destination_id":"instaedit_extdst_…"}
```

Upstream: `GET /api/v1/youtube/copyright-check` (JWT-only) e
`GET /api/v1/youtube/copyright-alerts`. Oggi il copyright è solo in lettura
durante l'inventario; non c'è un re-check on demand.

---

## 6. Correzioni necessarie prima degli endpoint nuovi

### 6.1 Autenticazione

| Dove | Cosa | Perché |
|---|---|---|
| Master `routes.go` | montare le route di **lettura** social su `NewM2MJwScopeAuthMiddleware(…, "social.channels.read")` invece di `m2mJobsAuth` | una chiave di sola lettura oggi non può leggere il catalogo senza `jobs.submit` |
| Master `routes.go` | lasciare `jobs.submit` su `publish`, `retry`, `schedule`, `cancel` | sono scritture di pubblicazione |
| Master | decidere il modello multi-workspace (chiave per workspace vs chiave globale + filtro) | `WorkspaceID` è singolo e le route rispondono 404 fuori workspace |
| InstaEdit `modules_publishing.go` | `GET /publishing/targets` → `protectedWithAPIKeyPermission("read")` | sblocca il ramo diretto `instaeditpublishing` |
| InstaEdit `modules_publishing.go` | `GET /posts`, `GET /posts/{id}/targets` → `protectedWithAPIKeyPermission("write")` | sblocca il recovery da 409 (oggi il retry non può riconciliare) |
| InstaEdit `modules_publishing.go` | `POST /posts/{id}/schedule`, `PATCH /posts/{id}`, `POST /{id}/cancel`, `POST /{id}/retry` → `protectedWithAPIKeyPermission("publish")` | calendario e controllo pubblicazione |
| InstaEdit `routes.go` | inventory/metadata/thumbnail/copyright → `protectedWithAPIKeyPermission("read")` per le letture, `("write")` per le scritture | inventario, tags, copertine, re-check |
| Edge / deploy | verificare l'alias `/api/v1/velox/*` → `/internal/v1/*` **oppure** allineare il client Velox | B0 altrimenti è 404 |

### 6.2 Contratto PipelineGen

| Gap | File | Effetto |
|---|---|---|
| `publication_metadata` non ha `thumbnail_asset_id` né `publish_at` | `internal/app/modules/script/remote_final_job_config.go:204-233` | il ramo script non può schedulare né scegliere una copertina |
| un solo blocco metadata clonato su tutte le destinazioni | `finalJobPublicationMetadata` + `clonePublicationMetadataMap` | titoli alternativi per canale non esprimibili |
| il DTO canonico **ha già** `metadata_override` per destinazione, `localizations`, `publish_at`, `category_id` | `VeloxEditiingg/DataServer/internal/handlers/server/pipeline/intake_types.go:345-380` | il ramo job è più avanti del ramo script: va allineato, non reinventato |
| `createPostRequest` senza `publish_at` | `instaeditpublishing/wire.go:79-84` | `youtube.upload` non schedula |

---

## 7. Ordine di lavoro

**P0 — sbloccare ciò che esiste**
1. Verificare B0 (`/api/v1/velox/*` vs `/internal/v1/*`) e lo scope
   `social.channels.read` della chiave Master→Producer (ticket 16).
2. Promuovere a API-key le route InstaEdit del ramo diretto:
   `publishing/targets`, `GET /posts`, `GET /posts/{id}/targets`.
3. Separare gli scope di lettura social da `jobs.submit` nel Master.

**P1 — inventario e metadata**
4. `status`/`counts` su `/social/channels/{id}/videos` + normalizzazione del body.
5. `GET/PATCH /social/videos/{id}` con `tags` e merge parziale.
6. `publish_at` su `createPostRequest` e su `publication_metadata`.

**P2 — calendario, copertine, buffer, copyright**
7. `GET /social/calendar` + `POST /social/publications/{id}/schedule|cancel`.
8. Varianti copertina (`POST/GET/PUT …/thumbnails`).
9. Content Buffer e `copyright-check`.

---

## 8. Verifica

Le probe non sono state eseguite: richiedono i segreti di produzione. Vanno
lanciate una volta per chiudere i punti "da verificare".

```bash
# B0 — il path che il Master chiama davvero esiste?
curl -sS -o /dev/null -w '%{http_code}\n' \
  -X POST "$SOCIAL_API_URL/api/v1/velox/destinations/resolve-target" \
  -H "Authorization: Bearer $SOCIAL_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"workspace_id":5,"platform":"youtube","target":{"type":"catalog"}}'
# 200 = alias presente; 404 = drift di path (B0/B1)

# B1 — il contratto interno risponde?
curl -sS -o /dev/null -w '%{http_code}\n' \
  -X POST "$SOCIAL_API_URL/internal/v1/destinations/resolve-target" \
  -H "Authorization: Bearer $SOCIAL_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"workspace_id":5,"platform":"youtube","target":{"type":"catalog"}}'
# 200 = route montata; 401/403 = token; 404 = modulo non montato

# A — catalogo con la chiave M2M del Producer
curl -sS "$MASTER_URL/api/v1/social/channels?workspace_id=5&platform=youtube" \
  -H "Authorization: Bearer $VELOX_M2M_TOKEN" | head -c 400
# 200 = catalogo; 403 m2m_scope_rejected = scope mancante (ticket 16)

# C — una API key può leggere il catalogo InstaEdit?
curl -sS -o /dev/null -w '%{http_code}\n' \
  "$SOCIAL_API_URL/api/v1/publishing/targets?workspace_id=5" \
  -H "Authorization: Bearer $INSTAEDIT_API_KEY"
# oggi atteso 401 "missing user identity"; dopo protectedWithAPIKeyPermission("read"), 200

# C — il recovery da 409 è raggiungibile?
curl -sS -o /dev/null -w '%{http_code}\n' \
  "$SOCIAL_API_URL/api/v1/posts?workspace_id=5" \
  -H "Authorization: Bearer $INSTAEDIT_API_KEY"
# oggi atteso 401; è la chiamata che `recoverIdempotentPost` usa
```

---

## 9. Riferimenti

| Affermazione | File:riga |
|---|---|
| Route social del Master | `VeloxEditiingg/DataServer/internal/handlers/server/pipeline/routes.go:55-65` |
| Middleware `jobs.submit` | `…/pipeline/m2m_auth.go:210-211` |
| Scope handler catalogo/video | `…/pipeline/publishing_channels.go:75`, `publishing_channel_videos.go:23` |
| Scope handler pubblicazioni | `…/pipeline/social_direct_publication_store.go:108,132,178` |
| Chiave legata al workspace | `VeloxEditiingg/DataServer/internal/m2mkeys/m2mkeys.go:48` |
| Path B0 | `VeloxEditiingg/DataServer/internal/socialclient/client.go:120,165,198,241,343`; `targets.go:119,161` |
| Path B1 | `InstaeditLogin/pkg/api/modules_velox.go:72-101` |
| Guard API key vs JWT | `InstaeditLogin/pkg/api/auth_middleware.go:88-160`; `internal/auth/jwt_middleware.go:38-41` |
| Route pubblicazione | `InstaeditLogin/pkg/api/modules_publishing.go:61-101` |
| Route group videos/metadata/copertine/copyright | `InstaeditLogin/pkg/api/routes.go:486,497,510,517,551-552` |
| Calendario agente | `InstaeditLogin/pkg/api/agent_runs.go:99-105` |
| Contratto delivery | `InstaeditLogin/docs/velox-instaedit-contract.md` §5-§8 |
| Metadata script | `refactored/internal/app/modules/script/remote_final_job_config.go:204-233` |
| Metadata canonica per destinazione | `VeloxEditiingg/DataServer/internal/handlers/server/pipeline/intake_types.go:345-380` |
| Sequenza diretta PipelineGen→InstaEdit | `refactored/internal/platform/instaeditpublishing/client.go:1-11` |
| `createPostRequest` senza `publish_at` | `refactored/internal/platform/instaeditpublishing/wire.go:79-110` |
| Scope M2M bloccato | `refactored/docs/tickets/audit-lean-20261207/16-preflight-canali-non-pubblicabili.md` |
