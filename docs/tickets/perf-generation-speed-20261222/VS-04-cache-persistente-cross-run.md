# VS-04 · Cache persistente cross-run e cross-episodio

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/localization/render_reuse.go`, `renderer.go`, `internal/platform/postgres/cliprender/render_cache.go`, `internal/capabilities/cliprender/render_cache.go`, `internal/app/modules/script/render_cache.go`
**Evidenza:** 172 render aggiuntivi già prodotti in episodi/tentativi precedenti (38m 50s GPU). I tre payload Sauce Walka v4 referenziano le stesse 33 clip sorgente. Su Sauce Walka 02, 28 dei 30 output distinti erano già presenti in Sauce 01.

[Indice della wave](00-INDEX.md) · Correlati: [VS-01](VS-01-fingerprint-framegate-identita-artefatto.md), [VS-02](VS-02-deduplicazione-preventiva-piano.md), [VS-05](VS-05-recupero-artefatti-post-failure.md), [VS-06](VS-06-telemetria-cache-miss.md)

## Problema ed evidenza verificata

Sommano a 491/840 i render che avevano già prodotto byte osservati (58,5%), per 120m 07s di GPU. Di questi, 172 appartengono a job o tentativi diversi da quello in cui sono stati nuovamente eseguiti. Il caso Sauce Walka è il canarino ideale: stesse 33 sorgenti per tre episodi di oltre mezz'ora.

Il repository contiene già la maggior parte del meccanismo:

- `RenderReuseCache` con `Lookup`/`Store` (`render_reuse.go:130`);
- chiave `RenderReuseKey(plan, ass)` che include il digest ASS (`:345` in `renderer.go`);
- record con `StorageKey`, `ArtifactURL`, `DriveFileID`, certificato copy-readiness (frame count, duration, avcC, GOP) e `RenderReuseHydrator` per rimaterializzare da ObjectStore;
- fail-soft: cache assente/errore/file changing/non verifica → MISS, mai hit cieco.

La parte mancante non è l'astrazione: è la **prova che gli hit avvengano nel carico reale** e che la chiave non contenga più identity di run (VS-01).

## Soluzione passo per passo

1. **Verificare la catena di wiring in produzione** prima di scrivere nuovo codice:
   - `LocalizedClipRenderer.WithRenderReuseCache(...)`, `WithRenderReuseDir(...)` e l'hydrator devono essereNonNulli nel processo che esegue i job;
   - `RenderReuseDir` deve essere su disco persistente (non tmpfs pulito a ogni run);
   - il backend Postgres `render_cache` (`internal/platform/postgres/cliprender/render_cache.go`) deve essere migrato e raggiungibile.
   - Registrare in questo ticket il risultato: hit count, miss count e motivi (VS-06). Se la cache è disabilitata, il motivo `cache_disabled` apparirà in `localized_render_reuse_total`.
2. **Rendere la chiave davvero cross-run**:
   - `RenderReuseKey` usa `plan.Fingerprint`; dopo VS-01 il fingerprint non contiene più `PlanRevision`/`SceneID`;
   - aggiungere un test cross-run: due piani con `JobID`, `RunID`, `SceneID`, overlay revision diversi ma stessi fatti visivi → stessa chiave;
   - se il test fallisce, la fuga è in `overlayFingerprint` (VS-02) o in `RequiredExtradataSHA256` (campo legittimo: due avcC richiesti diversi non possono condividere l'artefatto).
3. **Stabilire la politica di conservazione** (oggi non documentata per i render localizzati):
   - tenere almeno i record con `StorageKey` valido per tutta la durata di una serie (Sauce 01/02/03);
   - non eliminare un record quando un job viene cancellato: il byte è certificato indipendentemente dal destino del job;
   - definire TTL/eviction in base a SHA e dimensione, non a run_id;
   - registrare la policy in `docs/operations/render-cache-policy.md`.
4. **Completare l'hydrate path**:
   - quando il file locale manca, `HydrateReusedRender` deve scaricare da `StorageKey`/`ArtifactURL` con verifica streaming di size + SHA256;
   - fallire come MISS su errore di rete, non come errore di job;
   - scrivere in temp file e rinominare atomicamente;
   - aggiungere un test con artifact rimosso dal disco e hit da ObjectStore.
5. **Registrare l'identità Drive insieme ai byte** quando il file è già pubblicato: `RecordDriveIdentity` evita di caricare di nuovo gli stessi MP4 (403,5 MB per run nei casi storici). La pubblicazione resta idempotente per SHA.
6. **Non fidarsi della cache senza verifica**: mantenere i controlli `ensureReusableBytes` (stat, size, SHA), `cachedVariantMissReason` (avcC richiesto) e la verifica copy-readiness. Un hit che saltasse questi passaggi potrebbe portare a un final job con avcC misto.
7. **Introdurre la dedup dell'intero piano prima della cache lookup** (VS-02): la cache risponde a richieste duplicate, ma se il piano genera 112 richieste identiche si fanno comunque 112 lookup. La combinazione VS-02 + VS-04 è il risparmio atteso.
8. **Canary cross-episodio**:
   - eseguire Sauce 02 dopo Sauce 01 con la cache calda;
   - target: di 30 output distinti, almeno 28 hit `deterministic_render_cache`, 0 nuovi render per quei byte;
   - comparare SHA del video finale e profilo avcC con Sauce 01 (il video finale può e deve cambiare per testi/ordine, ma gli artefatti riutilizzati devono essere identici).

## Test da aggiungere

- `render_reuse_cross_run_test.go`: due piani con JobID/RunID/SceneID/overlay revision diversi → stessa chiave e hit verificato.
- `render_reuse_hydrate_test.go`: file locale rimosso → hit da ObjectStore con verifica streaming SHA/size.
- `render_reuse_variant_test.go`: avcC richiesto diverso → miss obbligatorio, nessun riutilizzo.
- `render_reuse_drive_identity_test.go`: secondo run con lo stesso SHA → nessun secondo upload.

## Comandi di verifica

```bash
cd refactored
go test ./internal/capabilities/localization -run 'RenderReuse|DeterministicCache|Hydrate' -count=1
go test ./internal/platform/postgres/cliprender -run 'RenderCache' -count=1
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/metrics" | grep localized_render_reuse_total
```

## Criteri di chiusura

- [ ] Wiring verificato: `cache_disabled=0` Su job reali.
- [ ] Test cross-run con overlay/revision diversi → stessa chiave e hit verificato.
- [ ] Hit da ObjectStore dopo rimozione file locale dimostrato.
- [ ] Canary Sauce 02: ≥28 hit cache su 30 varianti già presenti in Sauce 01.
- [ ] Policy di conservazione documentata e applicata.

## Non fare

- Non usare `JobID`, `RunID`, cartella Drive o ricevuta FrameGate come prefisso della chiave: sono tutti metadati di utilizzo.
- Non trasformare la cache in autorità: se la verifica fallisce, si renderizza di nuovo.
- Non svuotare la cache per "pulizia" prima del canary: si perderebbe proprio l'evidenza cross-episodio.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Test cross-run in `render_reuse_cross_run_test.go`: piani con JobID/SceneID/FrameGate diversi condividono `RenderReuseKey`; policy operativa in `docs/operations/render-cache-policy.md`.

**Verifica eseguita:** `go test ./internal/capabilities/localization -run RenderReuse -count=1` → OK.

**Resta per la chiusura:** Hit reale tra due episodi Sauce con `localized_render_reuse_total{result="hit"}` e SHA finali uguali; richiede SHA distribuito ≥ `3ff228b71`.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Hit reale tra due episodi Sauce con `localized_render_reuse_total{result="hit"}` e SHA finali uguali; richiede SHA distribuito ≥ `3ff228b71`.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
