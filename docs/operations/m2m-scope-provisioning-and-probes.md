# Provisionare `jobs.submit` + `social.channels.read` e verificare le due probe

**Data:** 2026-12-09
**Perimetro:** chiave M2M con cui il Producer (PipelineGen) chiama il
**Master** (`VeloxEditiingg/DataServer`). Il Master non è in questo repository:
qui ci sono il client, i path che chiama, i codici di errore attesi e le probe.
**Ticket:** [#09](../tickets/incident-2026-12-09/09-drive-upload-grandi-e-scope-m2m.md)
(scope M2M) e [ticket 16](../tickets/audit-lean-20261207/16-preflight-canali-non-pubblicabili.md)
(catalogo canali non leggibile).

---

## 0. Perché servono entrambi gli scope

Il Producer usa **una sola** chiave M2M per due superfici del Master:

| Superficie | Path (lato Master) | Scope richiesto | Codice Producer |
| --- | --- | --- | --- |
| Job submit / polling | `POST /api/v1/jobs`, `GET /api/v1/jobs/{id}` | `jobs.submit` (submit) · `jobs.read` (poll) | `internal/platform/jobs`, `cmd/velox` |
| Catalogo canali social | `GET /api/v1/social/channels?workspace_id=N&platform=youtube` | `social.channels.read` | `internal/platform/veloxsocial/client.go` (`catalogScope`) |

Due conseguenze che determinano la procedura:

1. **`jobs.submit` viene controllato prima.** Il middleware `m2mJobsAuth` del
   Master esige `jobs.submit` su tutte le route del gruppo social, e solo dopo
   l'handler controlla `social.channels.read`. Una chiave con il solo scope
   social riceve comunque `403 m2m_scope_rejected`.
2. **Il 403 non distingue i due casi.** Il body nomina lo scope mancante
   (`"message":"social.channels.read scope required"`), ma solo se il primo
   controllo è già passato. Per questo la diagnosi parte sempre da
   `jobs.submit` e solo dopo verifica il catalogo.

Sintomo osservato il 2026-12-09:

```json
{"error":"m2m_scope_rejected","message":"social.channels.read scope required","ok":false}
```

con `client_id=creator-77-master-01`.

---

## 1. Prerequisiti

| Cosa | Dove | Come verificarlo |
| --- | --- | --- |
| Accesso admin al Master | host del Master | `GET $MASTER_URL/api/v1/admin/m2m/keys` risponde 200 |
| Versione del Master che monta `/api/v1/social/channels` | host del Master | `curl -o /dev/null -w '%{http_code}' $MASTER_URL/api/v1/social/channels` → **401/403**, non 404 |
| `social.channels.read` fra gli scope concedibili | codice del Master | vedi §2.1 se il Master è **questo** codebase |
| Secret attuale della chiave | password manager / `~/creator-77-master.env` | il secret non è recuperabile: se manca, si ruota (§2.2) |
| `jq` e `curl` sulla macchina Producer | Producer | `jq --version` |

### 2.1 Se il Master gira questo codebase (PipelineGen)

Il set di scope concedibili è chiuso e vive in
`internal/platform/httpserver/routes_m2m_admin.go` (`knownM2MScopes`). Dal
2026-12-09 include `social.channels.read` accanto a `jobs.submit`, `jobs.read`,
`jobs.cancel` e `media.read`:

```go
var knownM2MScopes = map[string]bool{
	"jobs.submit":          true,
	"jobs.read":            true,
	"jobs.cancel":          true,
	"media.read":           true,
	"social.channels.read": true, // GET /api/v1/social/channels
}
```

Un **Master più vecchio** di questa modifica risponde ancora
`400 unknown scope: social.channels.read` sul mint: in quel caso il Master va
deployato con questo codice (o lo scope va aggiunto al suo set) prima di
provisionare. Il set è replicato in `ops/jobs/remote/provision-key.sh`
(`VALID_SCOPES`), aggiornato insieme al server: se i due divergono la chiave o
non si crea dallo script o non si crea dall'API.

Se invece il Master è `VeloxEditiingg/DataServer`, il set è nel suo
pannello/endpoint di mint e questa mappa non c'entra.

---

## 2. Procedura sul Master

### 2.1 Inventario della chiave

Sul Master (con il token admin del Master, non con la chiave M2M):

```bash
export MASTER_URL="https://<master-host>"
export MASTER_ADMIN_TOKEN="<admin token del Master>"

curl -fsS "$MASTER_URL/api/v1/admin/m2m/keys" \
  -H "X-Velox-Admin-Token: $MASTER_ADMIN_TOKEN" \
  | jq -r '.clients[] | "\(.client_id)\t\(.enabled)\t\(.scopes|join(","))"'
```

Cerca `creator-77-master-01`. Il campo `scopes` è la verità: se manca
`social.channels.read` (o `jobs.submit`), la chiave va **ruotata**, non
"integrata" — l'endpoint non espone un update degli scope.

### 2.2 Rotazione con entrambi gli scope

L'endpoint di mint restituisce il secret **una sola volta** e rifiuta un
`client_id` già esistente: revoca e ricrea.

```bash
# 1. revoca (enabled=0; le richieste in volo con la vecchia chiave iniziano a
#    ricevere 401, quindi falla in una finestra senza job attivi)
curl -fsS -X DELETE "$MASTER_URL/api/v1/admin/m2m/keys/creator-77-master-01" \
  -H "X-Velox-Admin-Token: $MASTER_ADMIN_TOKEN"

# 2. ricrea con i quattro scope che il Producer usa davvero
curl -fsS -X POST "$MASTER_URL/api/v1/admin/m2m/keys" \
  -H "X-Velox-Admin-Token: $MASTER_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
        "client_id": "creator-77-master-01",
        "description": "PipelineGen Producer (velox) — final job + social catalog",
        "scopes": ["jobs.submit", "jobs.read", "media.read", "social.channels.read"]
      }' | tee /tmp/m2m-key.json | jq '{client_id:.client.client_id, scopes:.client.scopes}'
```

> Il secret è in `/tmp/m2m-key.json` campo `.secret`: spostalo subito nel
> gestore di segreti (o nel file del §3), poi `rm /tmp/m2m-key.json`.
> Il body del mint **non** viene loggato dal Master; non incollarlo in chat.

Se la chiave ha già `jobs.submit`/`jobs.read`/`media.read` e serve solo
aggiungere il social, l'alternativa al ciclo revoca+ricrea è ruotare lo stesso
`client_id` **dopo** aver verificato che nessun altro consumer lo usi (il ticket
#09 lo impone come condizione).

---

## 3. Installare il secret sul Producer

Il Producer legge la chiave dall'ambiente del servizio. Il formato del file è
quello che `ops/jobs/remote/verify-remote.sh` e
`scripts/ops/verify-master-social-scope.sh` sanno già leggere:

```bash
# ~/creator-77-master.env  (mode 600, mai in git)
VELOX_MASTER_URL=https://<master-host>
VELOX_CLIENT_ID=creator-77-master-01
VELOX_M2M_SECRET=<secret dal mint>
VELOX_SOCIAL_WORKSPACE_ID=5
VELOX_SOCIAL_PLATFORM=youtube
```

```bash
chmod 600 ~/creator-77-master.env
# il servizio deve vedere lo stesso secret: aggiungilo al suo EnvironmentFile
# (o al file .env che il deploy legge) e riavvia con
sudo systemctl restart pipelinegen.service   # oppure: scripts/systemd/pipelinegenctl restart
```

Sul Producer `VELOX_M2M=true` non serve per le chiamate in uscita: quel flag
governa la superficie M2M **in ingresso**.

---

## 4. Le due probe live

### 4.1 `jobs.submit` — probe A

```bash
cd refactored
ops/jobs/remote/verify-remote.sh
```

Interpretazione (il probe manda JSON invalido, quindi **non crea job**):

| Output | Significato |
| --- | --- |
| `POST /api/v1/jobs ... key=400` / `422` | ✅ `jobs.submit` concesso: l'autenticazione è passata e ha risposto la validazione |
| `key=403` | ❌ scope mancante o chiave disabilitata → `verify-remote: FAIL — no jobs.submit` (exit 3) |
| `key=401` | ❌ secret sbagliato/ruotato |
| `no-token=400/422` | ❌ `security.enable_m2m` è **off** sul Master: la superficie è aperta, non verde |

Exit code atteso: `0`.

### 4.2 `social.channels.read` — probe B

```bash
cd refactored
scripts/ops/verify-master-social-scope.sh
# oppure, senza file di credenziali:
VELOX_MASTER_URL="$MASTER_URL" VELOX_M2M_SECRET="<secret>" \
  scripts/ops/verify-master-social-scope.sh
```

Cosa fa, nell'ordine:

1. `GET /api/v1/social/channels` **senza** header → deve essere `401/403`
   (controllo negativo: se risponde `200`, l'auth M2M è spenta e la probe
   fallisce);
2. stessa GET **con** `Authorization: Bearer $VELOX_M2M_SECRET` → deve essere
   `200` con un array `channels`, e stampa i primi 10 canali con lo stato.

Exit code: `0` ok · `3` scope/chiave rifiutati · `4` route non montata (drift
`/api/v1/velox/*` vs `/internal/v1/*`) · `2` trasporto.

### 4.3 La prova che conta davvero (preflight, non render)

Con entrambe le probe verdi, il catalogo si materializza nel preflight:
un payload con `publishing_targets: ["@Gossipando"]` deve passare la
risoluzione del canale (**200**, canale nominato), non rispondere più 422
`channel not found / m2m_scope_rejected`.

```bash
cd refactored
scripts/with-velox-auth bash -c '
velox preflight ops/jobs/<payload-con-publishing-targets>.json
' 2>&1 | tail -20
```

L'ultimo passo (pubblicazione reale su `@Gossipando` con `post_id`) richiede un
render completo e resta il criterio end-to-end del ticket #09.

---

## 5. Matrice degli errori

| HTTP | Body | Causa | Azione |
| --- | --- | --- | --- |
| 401 | `m2m_token_rejected` / `invalid client` | secret sbagliato, chiave ruotata o `client_id` inesistente | reinstalla il secret (§3) |
| 403 | `m2m_scope_rejected` + `social.channels.read scope required` | manca lo scope social | §2.2 |
| 403 | `m2m_scope_rejected` senza nome di scope | manca `jobs.submit`: il middleware si ferma prima | §2.2 (entrambi) |
| 403 | `m2m_scope_rejected` + `disabled` | chiave revocata | ricreala (§2.2) |
| 404 | `404 page not found` | la route non è montata: drift di path/versione del Master | verificare il deploy del Master e l'alias `/api/v1/velox/*` |
| 400 | `unknown scope: social.channels.read` (sul **mint**) | il Master usa un set di scope chiuso che non lo prevede | §2.1 |
| 200 anonimo | — | `security.enable_m2m=false` | **non** è un successo: chiudere la superficie prima di proseguire |

---

## 6. Rollback

1. `DELETE /api/v1/admin/m2m/keys/creator-77-master-01` sul Master (la vecchia
   chiave smette di funzionare subito).
2. Ripristina il vecchio secret nel file del §3 e riavvia il Producer.
3. Con la chiave senza scope social, il preflight torna a dichiarare i
   `publishing_targets` come **unverified/422**: è il comportamento fail-closed
   atteso, non un verde silenzioso.

---

## 7. Riferimenti nel codice

| Fatto | File:riga |
| --- | --- |
| Scope richiesto dal client del catalogo | `internal/platform/veloxsocial/client.go` (`catalogScope`) |
| Messaggio 403 che nomina lo scope | `internal/platform/veloxsocial/client.go` (`HTTPError`) |
| Set chiuso degli scope concedibili | `internal/platform/httpserver/routes_m2m_admin.go` (`knownM2MScopes`) |
| Mint/revoca chiavi (admin) | `internal/platform/httpserver/routes_m2m_admin.go` |
| Ordine dei middleware (jobs.submit prima) | `docs/operations/social-publishing-m2m-surface.md` §6.1 |
| Probe `jobs.submit`/`media.read` | `ops/jobs/remote/verify-remote.sh` |
| Probe `social.channels.read` | `scripts/ops/verify-master-social-scope.sh` |
