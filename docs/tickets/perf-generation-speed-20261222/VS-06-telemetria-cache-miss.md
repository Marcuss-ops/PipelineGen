# VS-06 · Telemetria dei motivi di cache miss e delle varianti

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/localization/reuse_metrics.go`, `render_reuse.go`, `internal/capabilities/scripts/runner_stage_heartbeat.go`, `internal/platform/observability/metrics_render_cache.go`, `/health`, `/metrics`
**Evidenza:** l'audit ha dovuto ricostruire i duplicati incrociando SHA dei log, DB dei job e fingerprint. Nessun contatore diceva "placement vs varianti uniche vs cache hit".

[Indice della wave](00-INDEX.md) · Correlati: [VS-01](VS-01-fingerprint-framegate-identita-artefatto.md), [VS-04](VS-04-cache-persistente-cross-run.md), [VS-25](VS-25-verifica-deploy-progresso-varianti.md)

## Problema ed evidenza verificata

Oggi esiste `localized_render_reuse_total` con etichette `result=hit|miss` e `reason` (`cache_disabled`, `lookup_error`, `no_entry`, motivi di variante, `bypassed_by_invalidation_scope`). È un buon inizio, ma è una metrica di processo: non risponde alle domande operative:

- quante clip sono state piazzate nella timeline?
- quante richieste GPU sono state generate?
- quante varianti visive sono davvero distinte?
- quanti hit sono arrivati dalla cache persistente e quanti dal singleflight?
- quanto tempo GPU è stato risparmiato?

Senza questi numeri non si può dimostrare il successo di VS-01…VS-05 né evitare di misurare i benefici della GPU su lavoro duplicato.

## Stato attuale del codice

- `reuse_metrics.go`: contatore hit/miss con motivo e istogramma di verifica byte.
- `runner_stage_heartbeat.go:525`: `renderProgressSnapshot{Completed, Reused, Failed, Total}` con `Detail()` = `"%d/%d (cache %d, fail %d)"`.
- `performance/waste.go`: modello `RenderRequests`, `Unique`, `Duplicate`, `RenderCacheHits` usato nei report.
- `internal/platform/observability/metrics_render_cache.go`: metriche lato overlay.

Il formato desiderato dall'audit aggiunge una dimensione: `varianti uniche` e `render GPU necessari`, distinte da `video placements`.

## Soluzione passo per passo

1. **Definire un evento strutturato unico** `RENDER_PLAN_COMPILED` emesso da VS-02 con:
   ```json
   {"run_id":"...", "placements":185, "render_requests":112,
    "unique_variants":38, "in_flight_hits":0, "cache_hits":24,
    "gpu_renders_required":14, "dedup_savings":98}
   ```
   Tutti i numeri sono interi, con invariante `unique_variants + in_flight_hits + cache_hits == render_requests`.
2. **Aggiungere i motivi di miss specifici al contatore esistente**, senza cambiare il nome della metrica:
   - `framegate_receipt_mismatch` (prima di VS-01; dopo dovrebbe sparire);
   - `overlay_revision_only` (fuga VS-02);
   - `subtitle_ass_changed` (miss legittimo);
   - `extradata_mismatch` (miss legittimo e obbligatorio);
   - `window_not_covered` (miss legittimo);
   - `file_missing`, `sha_mismatch`, `size_mismatch` (hit non verificato → MISS);
   - `invalidation_scope` (già `bypassed_by_invalidation_scope`).
   Ogni motivo deve avere un test che lo produca: un motivo mai emesso è sospetto quanto un miss senza motivo.
3. **Esporre la vista per job** nel payload di progresso e in `/api/jobs/{id}`:
   ```text
   Video placements        185
   Render richiesti        112
   Varianti uniche          38
   Cache persistente        24
   In flight                 2
   Render GPU necessari      14
   Completati               11
   In esecuzione             2
   In attesa                 1
   Errori                    0
   ETA                   00:42
   ```
   Non è la situazione live: è il formato target. `Render GPU necessari` è la differenza tra varianti e hit già noti.
4. **Collegare il tempo risparmiato**: ogni hit porta `render_ms_avoided` stimato dalla mediana dei render della stessa variante nelle ultime 100 esecuzioni. Mostrare `gpu_minutes_saved` nel report del job, dichiarandolo stima e non misura diretta.
5. **Prometheus**: aggiungere `localized_render_variants_total{job_id,run_id}` come GaugeVec a bassa cardinalità (rimuovere le label a job completato) e `localized_render_inflight_wait_seconds` (VS-03). Evitare etichette con SHA o ID clip ad alta cardinalità.
6. **Report automatico**: estendere `internal/capabilities/scripts/performance/waste.go` per consumare i nuovi contatori e stampare la riga `waste:` con `duplicate` e `cache hits` separati. Oggi i duplicati venivano dedotti dai log a mano.
7. **Allerta**: se `render_requests > unique_variants` per più di un job consecutivo, emettere warning strutturato; se `cache_disabled` compare in produzione, errore a `/health`.
8. **Verificare il deployment**: i contatori SG-41 sono in `3dc96533b`, ma il servizio campionato girava con il codice delle 07:58. VS-06 deve leggere lo SHA distribuito e rifiutarsi di chiudere se le nuove etichette non sono presenti in `/metrics`.

## Test da aggiungere

- `reuse_metrics_test.go`: ogni motivo produce esattamente una serie con l'etichetta attesa.
- `render_progress_telemetry_test.go`: dato uno snapshot con 185 placement/112 richieste/38 varianti/24 hit/2 in volo, il JSON emesso ha `gpu_renders_required=14` e rispetta l'invariante.
- Test di cardinalità: dopo 100 job, la GaugeVec non supera N serie attive.

```bash
cd refactored
go test ./internal/capabilities/localization -run 'ReuseMetrics|MissReason' -count=1
go test ./internal/capabilities/scripts -run 'RenderProgress|Waste' -count=1
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/metrics" | grep -E 'localized_render_reuse_total|localized_render_variants_total'
```

## Criteri di chiusura

- [ ] Ogni miss ha un motivo osservato in job reali.
- [ ] Il formato "placements/require/unique/cache/inflight/GPU" compare in un job reale.
- [ ] `gpu_minutes_saved` dichiarato come stima e confrontato con i 120m 07s dell'audit.
- [ ] Nessuna etichetta ad alta cardinalità; allerta `cache_disabled` attiva.
- [ ] SHA distribuito registrato.

## Non fare

- Non duplicare SG-41: i quattro contatori `Completed/Reused/Failed/Total` già esistono; VS-06 aggiunge solo la prospettiva variante/cache.
- Non usare i log journal come fonte della telemetria: è esattamente il difetto del watcher (VS-18).

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `RenderPlanCompiledEvent` e il formato detail in `renderdedupe/telemetry.go` separano placements, varianti, hit, in-flight e render GPU necessari.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/renderdedupe -count=1` → OK.

**Resta per la chiusura:** `RENDER_PLAN_COMPILED` persistito per un job reale e conteggi confrontati con `localized_render_reuse_total` su `/metrics`.

## Pulizia duplicazioni — 22/12 15:25 UTC

La chiave che genera le statistiche di variante passa per un’unica funzione di hashing canonica in `internal/kernel/digest`, con test golden su `CanonicalJSONSHA256`.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** `RENDER_PLAN_COMPILED` persistito per un job reale e conteggi confrontati con `localized_render_reuse_total` su `/metrics`.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
