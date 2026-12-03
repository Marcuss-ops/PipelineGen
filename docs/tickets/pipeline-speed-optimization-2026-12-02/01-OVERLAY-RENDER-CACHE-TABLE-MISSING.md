# Ticket 01 — Tabella `overlay_render_cache_entries` mancante in `cache.db.sqlite` (100% cache error su 2.548 overlay)

**Data:** 2026-12-02  
**Priorità:** P0 — bug bloccante su cache GPU overlay  
**Stato:** RISOLTO E ATTIVO — migrazione applicata, `/health` veritiero; prova cold→warm da eseguire  
**Impatto stimato:** **-100s / -190s** su rerun, revisioni (`r1..r8`) e lingue successive che condividono asset immagine/entità; elimina 100% dei `lookup_error` e `store_error`.

---

## 1. Problema ed Evidenza Reale

Nel database `refactored/data/media/media.db.sqlite` (`render_attempt_analytics`, 1–2 dicembre 2026), **il 100% degli overlay cacheabili fallisce sia la lettura sia la scrittura in cache**:

```
cache_outcome                       |   count |  render_ms | encode_ms |  wait_ms
------------------------------------+---------+------------+-----------+----------
lookup_error_rerender_store_error   |   2,548 |   8,464.5s |    276.3s | 38,040.4s
not_applicable                      |      89 |       0.0s |      0.0s |  4,488.3s
lookup_error                        |       2 |       0.0s |      0.0s |     16.4s
```

Su `de-r8-final-20261202` (`run_dfb88446-4f42-4e56-ab18-9ede5b8f9761`), **76 overlay su 76** (49 `image_overlay`, 17 `text_phrase`, 5 `entity_overlay`, 5 chain/static) riportano `lookup_error_rerender_store_error`, obbligando Chronon3D Vulkan a ri-renderizzare, ri-encodare, ri-probare, ri-hashare e ri-caricare su objectstore ogni singolo overlay da zero, nonostante 49 immagini siano condivise tra le revisioni `r4..r8` e tra lingue diverse.

Nel frattempo, `/health` mente sullo stato reale:
```json
"render_cache": {
  "enabled": true,
  "wired": true,
  "epoch": "chronon-textrun-frame-cache-20261104",
  "table": "overlay_render_cache_entries",
  "reason": ""
}
```

---

## 2. Causa Radice (verificata nel codice e nel DB)

1. `refactored/data/cache/cache.db.sqlite` ha un'unica riga in `schema_migrations`:
   ```
   (version=0, migration_id=0, filename='000_baseline_268_cache.sql', applied_at='2026-11-28T20:48:18Z')
   ```
2. Il file `refactored/migrations/sqlite/000_baseline_268_cache.sql` (rigenerato il 2026-11-27) **non contiene** la DDL di `overlay_render_cache_entries` (le uniche tabelle presenti sono `artifact_cache_entries`, `artifact_cache_metrics`, `media_query_cache`, `render_attempt_analytics`, `research_cache`, `semantic_plan_cache`, `stock_source_cache`, `transcript_cache`, `translation_cache`, `vidrush_provider_cache`).
3. All'avvio del server, [`internal/platform/sqlite/migrations.go:316-321`](../../../internal/platform/sqlite/migrations.go) calcola `baselineThreshold >= 278` e **salta** [`migrations/sqlite/278_overlay_render_cache.sql`](../../../migrations/sqlite/278_overlay_render_cache.sql):
   ```json
   {"caller":"sqlite/migrations.go:318","msg":"skipping historical migration (covered by baseline)","version":278,"filename":"278_overlay_render_cache.sql"}
   ```
4. A runtime, [`internal/platform/sqlite/overlayrendercache/cache.go:57-66`](../../../internal/platform/sqlite/overlayrendercache/cache.go) (`Lookup`) e `cache.go:112-131` (`Store`) eseguono query su `overlay_render_cache_entries` ricevendo `SQLITE_ERROR: no such table: overlay_render_cache_entries`.
5. [`internal/capabilities/scripts/renderqueue/render_queue_submit.go:191-192`](../../../internal/capabilities/scripts/renderqueue/render_queue_submit.go) degrada silenziosamente a re-render registrando `lookup_error_rerender_store_error`, senza mai allertare né degradare `/health`.

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Creare una nuova migrazione numerata di repair per il piano `cache`
Come documentato nel commento canonico in `internal/platform/sqlite/migrations.go:175-178`, non va modificata la migrazione `278` (già saltata dal sentinel di baseline), ma va aggiunta una **nuova migrazione con versione > 308**.

Creare `refactored/migrations/sqlite/309_overlay_render_cache_repair.sql`:
```sql
-- database: cache
-- Repair: 000_baseline_268_cache.sql omitted overlay_render_cache_entries while
-- marking versions <= baseline threshold as covered, leaving cache.db.sqlite
-- without the table (100% lookup_error_rerender_store_error).
CREATE TABLE IF NOT EXISTS overlay_render_cache_entries (
    cache_key TEXT PRIMARY KEY,
    render_key TEXT NOT NULL,
    plan_context TEXT NOT NULL,
    epoch TEXT NOT NULL,
    artifact_json TEXT NOT NULL,
    artifact_sha256 TEXT NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    job_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'READY' CHECK (status IN ('READY', 'INVALID')),
    invalidated_reason TEXT NOT NULL DEFAULT '',
    hit_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    last_used_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_cache_overlay_render_status
    ON overlay_render_cache_entries(status);
CREATE INDEX IF NOT EXISTS idx_cache_overlay_render_epoch
    ON overlay_render_cache_entries(epoch);
CREATE INDEX IF NOT EXISTS idx_cache_overlay_render_render_key
    ON overlay_render_cache_entries(render_key);
```
> Verificare prima con `ls refactored/migrations/sqlite/` che `309` sia il prossimo numero libero e verificare se `migrations/sqlite/embed_ddl.go` o la suite test di migrazioni (`migrations_test.go`) richiedono la registrazione della nuova migrazione o l'aggiornamento del conteggio/hash.

### Passo 2 — Allineare il baseline del piano `cache` per installazioni nuove
- Rigenerare o aggiornare `refactored/migrations/sqlite/000_baseline_268_cache.sql` (o verificare come `cmd/gen_baseline` produce i baseline per piano) così che anche i bootstrap futuri contengano `overlay_render_cache_entries` fin dall'inizio.
- Verificare perché `verifyDeclaredTables` (`internal/platform/sqlite/migrations.go:181`) non ha rilevato l'assenza della tabella: se scansiona solo le migrazioni presenti in `schema_migrations` anziché tutte le migrazioni dello scope `cache`, estendere il controllo affinché verifichi **tutte le tabelle dichiarate nello scope del target DB** (incluse quelle coperte dal baseline) e logghi un `ERROR` esplicito su qualsiasi drift.

### Passo 3 — Rendere veritiero `/health` (`render_cache`) e `overlayrendercache.New`
- In `internal/platform/sqlite/overlayrendercache/cache.go` (nel costruttore `New(db)` o in un metodo `VerifySchema(ctx)`): eseguire un check `SELECT 1 FROM sqlite_master WHERE type='table' AND name='overlay_render_cache_entries'`.
- In `internal/app/modules/script/render_cache.go` e `internal/platform/rendercacheinfo/info.go`:
  - Se la tabella manca, non impostare `wired: true`; riportare `wired: false, reason: "missing table overlay_render_cache_entries"` su `/health` ed emettere un `ERROR` rumoroso allo startup.
  - Facoltativamente, se `overlay_render_cache_total{outcome="lookup_error"}` supera una soglia (es. >5 errori consecutivi), loggare l'errore SQL reale una volta al minuto (`rate-limited WARN/ERROR`) invece di nasconderlo dentro `cache_outcome`.

### Passo 4 — Verificare l'identità della chiave di cache cross-lingua per `image_overlay`
- Controllare `internal/capabilities/scripts/renderqueue/overlay_render_cache.go` (`OverlayRenderCacheKey`): assicurarsi che `PlanContext` per gli overlay immagine senza testo localizzato (`image-fade-reveal`, `image-focus-reveal`) **non** includa `job_id`, `run_id`, `language` o `scene_id` volatili che vanificherebbero i cache hit tra lingue diverse dello stesso progetto (es. `de`, `pl`, `es`, `it`, `en` con le stesse 49 immagini di Totti).

---

## 4. Test e Criteri di Accettazione

1. **Unit & Migration Tests:**
   - Aggiungere un test in `internal/platform/sqlite/` che crea un DB `cache` partendo esattamente da `000_baseline_268_cache.sql`, esegue `RunMigrations(..., "cache")`, e verifica che `overlay_render_cache_entries` + i 3 indici esistano e che `overlayrendercache.New(db).Store/Lookup` produca `hit = true`.
   - Testare che `rendercacheinfo` riporti `wired: false` se la tabella viene droppata.
2. **Verifica in produzione (dopo build & restart `pipelinegen`):**
   - Query read-only su `refactored/data/cache/cache.db.sqlite`:
     ```bash
     sqlite3 -readonly refactored/data/cache/cache.db.sqlite ".schema overlay_render_cache_entries"
     ```
   - Lanciare un job Totti (run A = cold): verificare in `render_attempt_analytics` che tutti i 76 item abbiano `cache_outcome = 'miss_store'` (0 `lookup_error`, 0 `store_error`) e che `SELECT COUNT(*) FROM overlay_render_cache_entries` cresca di ~76 righe.
   - Rilanciare lo stesso payload o una revisione con le stesse immagini (run B = warm): verificare **`cache_outcome = 'hit'`** sugli item invariati e riduzione di `overlay_render` da **~233s** a **< 60s** (o < 15s su rerun identico).

## Stato implementazione (2026-12-02)

- Aggiunta la migrazione idempotente `309_overlay_render_cache_repair.sql` per tabella e indici mancanti quando il baseline salta la storica migrazione 278.
- `overlayrendercache.New` verifica la tabella durante il wiring. Se manca, `/health` riporta `wired: false` e la ragione, invece di segnalare un cache adapter apparentemente attivo.
- Restano da verificare in produzione l'applicazione della migrazione e gli hit dopo un render caldo.

### Verifica live (2026-12-02)

- `data/cache/cache.db.sqlite` contiene `overlay_render_cache_entries`; la tabella esiste con i tre indici della migrazione 309.
- `/health` risponde `"render_cache": {"enabled": true, "wired": true, "table": "overlay_render_cache_entries", "reason": ""}`: lo stato non è più dichiarato a vuoto.
- La tabella è vuota perché i job serali successivi non hanno prodotto overlay cacheabili; la certificazione `miss_store` → `hit` richiede una coppia di run con overlay e resta l'unico criterio live aperto.
