# 23 — `/api/media/index-health` e `/api/media/diagnostics` riportano 0 asset con catalogo PostgreSQL pieno

**Data:** 2026-12-09
**Priorità:** **P2** (diagnostica fuorviante; nessun dato perso)
**Area:** `internal/capabilities/assets/diagnostics`,
`internal/capabilities/assets/operator` (`index-health`),
piano PostgreSQL `media_assets`
**Stato:** **CHIUSO E VERIFICATO LIVE** — `GET /api/assets/operator/index-health`
legge i facet PostgreSQL e dichiara `backend=postgres`, `measured_at` e i
conteggi per `index_state` (live: 28.934 asset, 28.123 `INDEXED`). L'endpoint
legacy dichiara `backend=sqlite`, `deprecated=true` e il replacement, invece
di restituire zeri silenziosi.

---

## 1. Sintomo

Con 195 clip Tupac e 40 clip Sauce Walka `ACTIVE/INDEXED` nel catalogo,
questi endpoint restituivano zeri:

```bash
curl -sS "$VELOX_BASE_URL/api/media/index-health" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
```

```json
{
  "asset_stats": {
    "by_status": {"ready": 0},
    "by_type": {"indexed": 0, "total": 0},
    "ok": true,
    "total": 0
  },
  "degraded": false,
  "index_health": {
    "degraded_sources": null,
    "ok": true,
    "sqlite_assets": 0,
    "sqlite_indexed": 0
  },
  "ok": true
}
```

`/api/media/diagnostics` restituiva lo stesso blocco. In parallelo:

```bash
curl -sS "$VELOX_BASE_URL/api/assets/operator/assets/yt_RbqkMSu2Si4_4_64_v1" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{index_state,has_embedding,has_drive_file,index_health}'
# INDEXED / true / true / {"code":"INDEXED",...}
```

`GET /api/assets/operator/index-health` rispondeva solo:

```json
{"degraded": false, "ok": true}
```

senza conteggi.

---

## 2. Causa

1. **Due piani dati.** PostgreSQL è la SSOT del catalogo; la diagnostica
   legacy legge il vecchio SQLite (`sqlite_assets`, `sqlite_indexed`), vuoto
   in questo deployment.
2. **Endpoint legacy ancora pubblico.** `/api/media/index-health` e
   `/api/media/diagnostics` sono montati e rispondono `ok:true`, quindi un
   operatore li interpreta come “catalogo vuoto” o “indice sano” senza
   sapere quale backend stanno leggendo.
3. **Nessun campo `backend`.** La risposta non dichiara la sorgente; non è
   possibile distinguere “0 perché vuoto” da “0 perché non misurato”.
4. **`operator/index-health` non aggrega.** Espone solo `ok/degraded`, non i
   conteggi per stato (`INDEXED`, `PENDING`, `FAILED`, `STALE`).

---

## 3. Soluzione completa, passo per passo

### Passo 1 — Scegliere la sorgente canonica

La diagnostica deve leggere PostgreSQL (`media_assets`), non SQLite, quando
il piano PostgreSQL è configurato. SQLite resta solo come fallback
dichiarato.

### Passo 2 — Contratto esplicito

Risposta minima consigliata:

```json
{
  "ok": true,
  "backend": "postgres",
  "catalog": {
    "total": 235,
    "by_index_state": {
      "INDEXED": 235,
      "EMBEDDED": 0,
      "DISCOVERED": 0,
      "FAILED": 0,
      "STALE": 0
    },
    "with_embedding": 235,
    "with_drive_file": 235
  },
  "index": {
    "ok": true,
    "degraded": false,
    "pending_outbox": 0
  },
  "measured_at": "2026-12-09T20:10:00Z"
}
```

Regole:

- `backend` obbligatorio (`postgres` | `sqlite` | `none`);
- se il piano è `none`, `ok:false` e `reason=not_configured`, non zeri
  silenziosi;
- i conteggi vengono da query aggregate, non da un campione.

### Passo 3 — Deprecare l'endpoint legacy

- `/api/media/index-health` → 301/308 verso
  `/api/assets/operator/index-health`, oppure 410 con body che indica il
  nuovo endpoint.
- `/api/media/diagnostics` mantiene i check di processo ma delega i conteggi
  catalogo alla stessa funzione del nuovo endpoint.
- Aggiornare `docs/api/ACTIVE_API_GENERATED.md` e i runbook.

### Passo 4 — Test

```bash
# con catalogo noto
curl -sS "$VELOX_BASE_URL/api/assets/operator/index-health" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '.catalog.total, .backend'
# atteso: >= 235, "postgres"

# dopo un job di 40 clip, il totale cresce di 40
```

Unit test:

- repository stub con 3 asset in stati diversi → conteggi corretti;
- piano PostgreSQL assente → `ok:false`, `reason=not_configured`;
- endpoint legacy → redirect/410.

### Passo 5 — Osservabilità

- Esportare `media_catalog_assets{state=...}` come metrica.
- Alert se `catalog.total` scende improvvisamente o se `backend` cambia.
- Non usare `sqlite_*` nei check di salute del deployment PostgreSQL.

---

## 4. Criteri di accettazione

- [ ] `/api/media/index-health` non restituisce più 0 con catalogo pieno.
- [ ] Ogni risposta dichiara `backend` e `measured_at`.
- [ ] `operator/index-health` espone i conteggi per stato.
- [ ] L'endpoint legacy è deprecato o reindirizzato, con documentazione.
- [ ] Un test con 3 asset in stati diversi dimostra i conteggi.

---

## 5. Note

- Questo ticket non ha causato perdita di dati: i clip sono sempre stati
  `INDEXED` nel piano PostgreSQL.
- Il rischio è operativo: un `ok:true` con zeri può far credere che
  l'indicizzazione non stia funzionando e innescare reindex inutili.
