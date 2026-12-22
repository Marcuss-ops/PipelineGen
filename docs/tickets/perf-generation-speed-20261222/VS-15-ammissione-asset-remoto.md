# VS-15 · Verifica preventiva asset admission remoto

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/mediapreflight/media_preflight.go`, `internal/platform/veloxsocial`/asset API, `internal/app/wiring/buildbundle/`, `refactored/scripts/with-velox-auth`
**Evidenza:** Fredo 01, 11:03, 4m01s, errore `asset_not_registered`; la registrazione remota degli asset veniva scoperta dopo l'inizio del job.

[Indice della wave](00-INDEX.md) · Correlati: [VS-13](VS-13-preflight-transcript-subtitle-translator.md), [VS-16](VS-16-gate-preflight-unico-fan-out.md), [CP-05](../clip-persistence-20261222/05-P0-bootstrap-media-postgres-admin.md)

## Problema ed evidenza verificata

Un asset deve essere registrato nel catalogo/Media SSOT prima che il job lo usi. Oggi la mancata registrazione è un errore runtime: il job ha già speso minuti di preflight/TTS prima di scoprirla. `EnsureTranslatedSubtitleTrack` (`ensure_translated_subtitle.go:135`) segnala lo stesso problema in forma diversa: `asset %q not found in the media SSOT`.

Il repository ha già una procedura operativa per risolvere l'asset ID → posizioni correnti (`docs/operations/media-clip-discovery-and-review.md`, `ops/jobs/de_gennaro_contorno_20261130/CLIP-LOCATIONS.md`), ma non è un controllo automatico nel preflight.

## Soluzione passo per passo

1. **Definire la port `RemoteAssetAdmissionProbe`** in `mediapreflight/media_preflight.go`:
   ```go
   type RemoteAssetAdmissionProbe interface {
       ProbeRemoteAsset(ctx context.Context, assetID, sha256 string, policy PublicationPolicy) error
   }
   ```
   Deve rispondere in <2 s per asset con timeout e cache locale per la durata del preflight.
2. **Derivare l'elenco dal piano**: clip ID, overlay asset ID, watermark, background, BGM/SFX e audio master. Deduplicare per ID+SHA. Non limitare il controllo solo alle clip principali: l'errore di Fredo poteva essere su un asset di supporto.
3. **Verificare tre cose per ogni asset**:
   - esiste nel catalogo (Media SSOT / API admin);
   - lo SHA catalogato corrisponde a quello richiesto dal piano;
   - la policy di pubblicazione consente l'uso remoto (alcuni asset locali non sono pubblicabili, vedi ticket SG-16).
4. **Distinguere "non registrato" da "non raggiungibile"** con due codici typed:
   - `ASSET_NOT_REGISTERED` (deterministico: richiede bootstrap/registrazione);
   - `ASSET_REMOTE_UNAVAILABLE` (transiente: retry consentito).
   Il primo va in `FailureDeterministic` in `jobs/failure_class.go`; usare la classificazione esistente invece di un controllo ad hoc.
5. **Collegare il probe al wiring reale**: riutilizzare il client admin autenticato di `scripts/with-velox-auth` (token da env, mai nei file). Non introdurre un secondo client con credenziali diverse.
6. **Aggiungere un controllo "dry-run remoto"** che simuli l'ammissione del final job con gli stessi asset ID: se il Master rifiuterebbe l'asset, rifiutare qui. `finaljob/final_job_client_preflight_test.go` è il punto di estensione.
7. **Permettere la registrazione automatica solo se policy lo consente**: se il piano dichiara `register=true`, il preflight può registrare e poi verificare; altrimenti fail-closed con istruzioni operative (percorso `media-clip-discovery-and-review.md`).
8. **Replay del fallimento delle 11:03**: il job deve terminare in preflight con `ASSET_NOT_REGISTERED`, zero TTS, zero render.

## Test da aggiungere

- `media_preflight_remote_asset_test.go`: asset mancante → codice deterministico; SHA diverso → rifiuto; policy non pubblicabile → rifiuto; provider down → codice transiente.
- `final_job_admission_preflight_test.go`: asset rigettato dal Master → rifiuto locale prima del fan-out.
- Test di deduplicazione: 185 placement su 33 clip → 33 probe, non 185.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'MediaPreflight|RemoteAsset' -count=1
go test ./internal/capabilities/scripts/finaljob -run 'ClientPreflight|Admission' -count=1
refactored/scripts/with-velox-auth bash -c 'curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/health"'
```

## Criteri di chiusura

- [ ] Probe collegato al preflight e al runner.
- [ ] `ASSET_NOT_REGISTERED` deterministico e distinto da errore transiente.
- [ ] Replay Fredo 11:03: zero GPU, zero TTS.
- [ ] 33 probe per 185 placement (deduplica dimostrata).
- [ ] Nessuna credenziale nei ticket o nei file di configurazione.

## Non fare

- Non rendere il probe una chiamata di rete per placement: 185 chiamate identiche sono uno spreco peggiore del bug.
- Non trasformare `asset_not_registered` in warning: è un rifiuto deterministico.
- Non usare questo ticket per riscrivere la procedura di discovery: la documentazione esiste già, va solo invocata dal preflight.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `probeRemoteAssets` deduplica per (assetID, ruolo) e restituisce `ASSET_NOT_REGISTERED` typed; test di dedup e replay.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/mediapreflight ./internal/capabilities/scripts/jobs -count=1` → OK.

**Resta per la chiusura:** Replay del Fredo con `asset_not_registered`: errore typed prima del fan-out, con asset ID e fonte nel payload.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Replay del Fredo con `asset_not_registered`: errore typed prima del fan-out, con asset ID e fonte nel payload.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
