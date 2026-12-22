# VS-21 · Recupero locale e download concorrente degli asset

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `internal/capabilities/scripts/finaljob/final_job_objectstore.go`, `internal/capabilities/localization/render_reuse.go` (hydrator), `scripts/watch_local_job.py` (legacy)
**Evidenza:** il watcher scarica un segmento alla volta da ObjectStore; su Sauce 01 185 segmenti, 8 secondi tra audio disponibile e download completato. Il watcher prova `/objects/<sha256>` e `/objects/<id>`, legge interi file per SHA e copia.

[Indice della wave](00-INDEX.md) · Correlati: [VS-18](VS-18-piano-finale-strutturato.md), [VS-22](VS-22-verifiche-audio-integrita.md), [VS-04](VS-04-cache-persistente-cross-run.md)

## Problema ed evidenza verificata

Il download sequenziale non è la priorità (8 secondi su 34 minuti), ma diventa rilevante quando più job finalizzano in parallelo (VS-23) e quando la cache ha già gli artefatti sul disco locale: oggi il watcher li scarica comunque.

Il watcher inoltre:
- determina il path con ricerca nella tmp dir (`NEW_AUDIO` globale);
- verifica SHA leggendo `pathlib.Path(cand).read_bytes()`;
- copia e poi ricalcola lo SHA;
- scrive il file dest e poi lo rilegge per l'hash.

## Soluzione passo per passo

1. **Costruire l'elenco di download dal piano VS-18**, con `(asset_id, sha256, expected_size)` per ogni segmento. Non provare due URL per asset a caso: scegliere il locator canonicale (`StorageKey`/`ArtifactURL`) e usare il fallback solo se il primo fallisce con errore typed.
2. **Cache locale per SHA**: prima di scaricare, controllare `local_cache/<sha256>` con verifica size + SHA ottenuta in streaming. Se il file esiste ed è valido, usarlo. Riutilizzare `RenderReuseHydrator` di VS-04 invece di scrivere un quinto downloader.
3. **Download concorrente limitato**: pool di 4–6 worker (non oltre, per non saturare ObjectStore), uno per SHA, con:
   - scrittura in file temporaneo `.part`;
   - hash SHA256 calcolato durante lo streaming (non in un secondo passaggio);
   - rename atomico solo se size e hash corrispondono;
   - retry con backoff per errori transienti, fail-fast per 404.
4. **Deduplicare le richieste**: 185 placement su 33 clip → al massimo 33 download unici. Usare `singleflight` per SHA in modo che due segmenti che puntano allo stesso artefatto non scarichino due volte.
5. **Rendere l'audio esplicito**: il piano VS-18 contiene l'audio master con SHA; non cercare `*.m4a` nella tmp dir. Il file locale va risolto per SHA e, se assente, scaricato come gli altri asset.
6. **Integrazione con VS-19**: la ricevuta di consegna include gli SHA dei segmenti già verificati durante il download: non ricalcolarli durante l'assemblaggio.
7. **Osservabilità**: `objectstore_download_total{result=hit_local|downloaded|failed}`, `objectstore_download_bytes`, `objectstore_download_concurrency`. Aggiungere un test che il conteggio di download unico sia 33 per 185 placement.
8. **Legacy**: lo script Python resta ma non è la via ufficiale; se usato, deve leggere il piano strutturato invece di indovinare gli asset.

## Test da aggiungere

- `asset_fetch_concurrency_test.go`: 33 SHA duplicati 185 volte → 33 richieste HTTP, 0 duplicati.
- `atomic_hash_test.go`: download troncato → nessun rename; hash calcolato in streaming uguale a quello calcolato a posteriori.
- `local_cache_hit_test.go`: file locale valido → zero HTTP.
- `audio_from_plan_test.go`: nessuna scansione globale della tmp dir.

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob ./internal/capabilities/localization -run 'ObjectStore|Hydrate|Fetch|Cache' -count=1
```

## Criteri di chiusura

- [ ] 185 placement → 33 download unici su un job reale.
- [ ] Hit locali verificati (0 HTTP) su un replay con cache calda.
- [ ] Hash in streaming e verifica atomica testati.
- [ ] Audio risolto dal piano, non da glob.
- [ ] Metriche esposte.

## Non fare

- Non aumentare la concorrenza oltre 6 senza misurare ObjectStore: il collo non è qui.
- Non fidarsi del nome file come prova di identità: solo SHA.
- Non eliminare la verifica finale sull'MP4 assemblato (VS-22): controlla il risultato consegnato.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `BuildFetchPlan` e `FetchWorkerPool` in `asset_fetch.go`: 185 placement deduplicati a 33 SHA, concorrenza limitata.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** Canary reale con 33 download invece di 185 e cache disco condivisa tra i tentativi.

## Pulizia duplicazioni — 22/12 15:25 UTC

`FetchPlanFromEvent` riutilizza `FinalPlanEvent.AssetSHAs()` invece di tenere un secondo loop di dedup degli SHA; ordine first-seen preservato.

**Verifica:** `go test ./internal/kernel/digest ./internal/capabilities/scripts/... ./internal/capabilities/finalization -count=1` → tutti i package OK.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Canary reale con 33 download invece di 185 e cache disco condivisa tra i tentativi.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
