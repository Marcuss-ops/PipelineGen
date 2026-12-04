# Ticket errori job video Contorno — 2026-12-04

Ogni job fallito ha un ticket Markdown individuale. I job v8/v9 sono falliti a `RENDERING_VIDEO` per le tracce sottotitoli; il v10 arresto è fallito a `GENERATING_SCENE_TEXT` (ticket 19). I v10/v11 hanno completato il render tecnico, ma il formato editoriale non corrispondeva alla compilation richiesta (ticket 22); il v11 arresto ha anche un problema di groundedness (ticket 21). Le 6 clip con ASR misdetected sono state riparate in `it` (ticket 20 e 23).

**Consegna 2026-12-04 14:23:** il video “Totuccio Contorno — il rientro e l’arresto del 1989” è stato consegnato dal job `job_1796393655777275235_69f7167a` (v2e): [file Drive](https://drive.google.com/file/d/1-3x2a5qctIdRKG9jJAznQQF8XfDNog75/view?usp=drivesdk), 35:05, 728 MB. Il v2d era fallito per 11 ms di finestra audio (ticket 28); il v2e ha corretto il payload. Il job “carte” resta da lanciare.

**Infrastruttura:** il binario attivo è `7addd0c25` (sha256 `f695d4d9…`, `git_dirty:false`, riavviato 2026-12-04 16:32): contiene tutte le correzioni sotto. La retention objectstore è disattivata in modo **persistente** in `/etc/pipelinegen/objectstore.env` e il container è stato ricreato dai soli compose versionati (ticket 27); il pin resta opzionale con l’immagine nuova.

**Carte:** il job v2d è fallito per timeout TTS e retry senza scena 0 (ticket 29/30); il v2e ha superato il voiceover con il fallback Diego (ticket 31), ma è fallito in `COMPILING_AUDIO` sulla clip 13 (ticket 32). Il v2f ha corretto l’audio ma è stato rifiutato in `PUBLISHING_DOCUMENTS` perché la clip localizzata dura 105541 ms contro 106000 ms del final job (ticket 33). Serve un payload allineato.

- [01-v1-outro-350words.md](01-v1-outro-350words.md)
- [02-v2-narration-100words.md](02-v2-narration-100words.md)
- [03-v2b-outro-500words.md](03-v2b-outro-500words.md)
- [04-v1c-no-segments.md](04-v1c-no-segments.md)
- [05-v2d-outro-250words.md](05-v2d-outro-250words.md)
- [06-v4-minimo-65-su-70.md](06-v4-minimo-65-su-70.md)
- [07-v4-minimo-65-su-70-carte.md](07-v4-minimo-65-su-70-carte.md)
- [08-v5-minimo-65-su-70.md](08-v5-minimo-65-su-70.md)
- [09-v5-minimo-65-su-70-carte.md](09-v5-minimo-65-su-70-carte.md)
- [10-v6-minimo-65-su-70.md](10-v6-minimo-65-su-70.md)
- [11-v6-minimo-65-su-70-carte.md](11-v6-minimo-65-su-70-carte.md)
- [12-v7-minimo-120-su-165.md](12-v7-minimo-120-su-165.md)
- [13-v7-minimo-120-su-165-carte.md](13-v7-minimo-120-su-165-carte.md)
- [14-v8-caso-clip-senza-traccia-sottotitoli.md](14-v8-caso-clip-senza-traccia-sottotitoli.md)
- [15-v8-arresto-clip-senza-traccia-sottotitoli.md](15-v8-arresto-clip-senza-traccia-sottotitoli.md)
- [16-v8-intro-muto-sottotitoli.md](16-v8-intro-muto-sottotitoli.md)

- [17-v9-carte-sottotitoli-disabled.md](17-v9-carte-sottotitoli-disabled.md)
- [18-v9-arresto-sottotitoli-disabled.md](18-v9-arresto-sottotitoli-disabled.md)
- [19-v10-arresto-paragrafo-non-valido.md](19-v10-arresto-paragrafo-non-valido.md)
- [20-backfill-lingua-rilevata.md](20-backfill-lingua-rilevata.md)
- [20-v10-carte-narrazione-ripetitiva.md](20-v10-carte-narrazione-ripetitiva.md)
- [21-v11-arresto-narrazione-non-affidabile.md](21-v11-arresto-narrazione-non-affidabile.md)
- [22-v10-v11-formato-compilation-errato.md](22-v10-v11-formato-compilation-errato.md)
- [23-backfill-lingua-forzata-e-nil-source.md](23-backfill-lingua-forzata-e-nil-source.md)
- [23-v2-epilogo-sotto-il-minimo.md](23-v2-epilogo-sotto-il-minimo.md)
- [24-v2b-epilogo-sotto-il-minimo.md](24-v2b-epilogo-sotto-il-minimo.md)
- [25-v2c-epilogo-sotto-il-minimo.md](25-v2c-epilogo-sotto-il-minimo.md)
- [26-tts-detect-language-dtype.md](26-tts-detect-language-dtype.md)
- [27-objectstore-pin-non-attivo.md](27-objectstore-pin-non-attivo.md)
- [26-v2d-limite-segmenti.md](26-v2d-limite-segmenti.md)
- [28-v2d-audio-window-11ms.md](28-v2d-audio-window-11ms.md)
- [29-tts-timeout-25s-carte.md](29-tts-timeout-25s-carte.md)
- [30-retry-scene-0-missing.md](30-retry-scene-0-missing.md)
- [31-remy-language-mismatch-carte-v2e.md](31-remy-language-mismatch-carte-v2e.md)
- [32-carte-v2e-audio-window-clip-13.md](32-carte-v2e-audio-window-clip-13.md)
- [33-carte-v2f-localized-duration-final-job.md](33-carte-v2f-localized-duration-final-job.md)
- [34-carte-v2g-tts-fallback-timeout.md](34-carte-v2g-tts-fallback-timeout.md)
- [35-v1-titolo-ospedale-non-supportato.md](35-v1-titolo-ospedale-non-supportato.md)
- [36-v2-titolo-contorno-uccide-non-supportato.md](36-v2-titolo-contorno-uccide-non-supportato.md)
- [37-v3-figlio-riina-reazione-non-esiste.md](37-v3-figlio-riina-reazione-non-esiste.md)
- [38-trilogia-limite-50-segmenti.md](38-trilogia-limite-50-segmenti.md)

## Correzioni strutturali di codice — 2026-12-04

I sei difetti ricorrenti sono stati corretti alla radice: i job v2e/v2h restano le
consegne, queste patch eliminano i workaround nei payload.

1. **Retry senza scena 0** (ticket 30) — `runner_scene_text_snapshot_replay.go`:
   il retry che riusa lo snapshot pre-TTS lo ripopola nel coordinator della nuova
   attempt (stessa preparazione di `emit`) prima di `scene_ready_wait`. Test:
   `runner_scene_text_snapshot_replay_test.go`.
2. **Gate lingua TTS** (26/29/31/34) — `scripts/bridges/edge_tts_bridge/server.py`
   decodifica solo i primi 10 s a 16 kHz (`_language_sample`) e passa l'ndarray a
   `detect_language`; il fallback legacy trascrive lo stesso campione, mai il file
   intero. I 422 restano non-retryable lato Go (`ErrSynthesizeRejected` →
   `PipelineError{Retryable:false}`), quindi non si moltiplica più 3×3.
   Test: `test_tts_language_detection_sample.py`, `test_tts_language_gate.py`.
3. **Durate clip fisse** (28/32/33) — `resolveFinalJobFixedMediaAsset` confronta la
   durata resa con la finestra richiesta/probata (`requestedDurationMS`), non con
   il `duration_ms` arrotondato del catalogo, e pubblica la durata certificata
   della resa. Test: `final_job_fixed_clip_duration_test.go`.
4. **Sottotitoli disabled / NO_SPEECH** (16/17/18) — `ensureDatabaseSubtitles` non
   viene più chiamato quando `subtitles.enabled=false`; su fixed media un ASR
   senza parlato produce un render pulito. Chiuso anche il seam che rendeva
   `OnRenderReady` morto: `LocalizationService.Localize` ora propaga
   `OnRendered`, quindi il runner vede l'artefatto RENDERED certificato prima
   della pubblicazione. Verificato con
   `go test ./internal/app/wiring/localizedrender ./internal/capabilities/localization`.
5. **Font objectstore** (27) — `ensureBundledFontObjects` ri-carica dal bundle
   locale ogni font canonico assente dal CAS, una volta per processo. In più la
   retention è stata spenta in modo persistente e il container ricreato senza
   l'override in `/tmp`; il pin (`OBJECTSTORE_PINNED_KEYS`) resta opzionale con
   l'immagine nuova. Test: `queue_asset_prefetch_font_heal_test.go`.
6. **Groundedness e formato compilation** (20/21/22) —
   `gencore.repeatedIncipitIndexes` rifiuta incipit identici tra scene adiacenti;
   `payloadlint -mode=compilation` verifica cutaway `no_voiceover`, raccordi
   15–35 parole, `subtitles.enabled: true` e grid attiva; il template canonico è
   `ops/jobs/canonical/compilation-reference-20261204.json`.
   Test: `segment_validation_incipit_test.go`, `cmd/payloadlint`.

**Deploy e dati (2026-12-04 16:31–16:35):** binario ricostruito da albero pulito
(`make build-server`) e servizio riavviato con identità verificata
(`sha256(/proc/<pid>/exe) == sha256(bin/pipelinegen)`); objectstore ricreato con
retention spenta; 18 `duration_ms` riallineati con `ffprobe` in
`pipelinegen_media.media_assets` (script e rollback in `data/maintenance/`).

Restano operativi (non di codice): rerun live dei job e pulizia delle
trascrizioni ASR storiche nel DB.

## Trilogia 2026-12-04 — tre nuovi video

Costruita in `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/` con tre
payload separati: ultimi momenti di De Gennaro (V1), nuovi video/intercettazioni
su Contorno (V2) e le parole di Salvo Riina (V3). Ogni video ha 16 clip con
audio originale seguite da una micro-descrizione di 15–35 parole, 18 parti di
epilogo e 5 estratti intro. Sovrapposizione clip: V1∩V2 6,2%, V1∩V3 0%,
V2∩V3 0% (limite 30%). Stime: 38,9 / 38,0 / 39,6 minuti. `payloadlint
-mode=compilation` e preflight live passano su tutti e tre (`ok:true`, 22 clip).
Le avvertenze sui titoli non supportati sono nei ticket 35–38.

## Bonifica DB ASR + gate canonico — 2026-12-04

- **DB**: 209 righe di transcript inaffidabili messe in quarantena
  (`is_current=0`, nessuna cancellazione) su 26 asset; 22 originali sotto la
  soglia di confidenza 0,65, 4 trascrizioni errate documentate, 183 traduzioni
  derivate. Backup CSV, manifest con motivazione, script idempotente e rollback
  in `ops/jobs/de_gennaro_contorno_20261204/db-cleanup-20261204/`.
  Verifica: 0 originali correnti sotto 0,65, 0 righe correnti con testo errato,
  totale righe invariato (10.024).
- **Codice**: gate `gencore/source_text_canonical.go` applicato prima
  dell'iniezione nel prompt. `source_text` corrotto (UTF-8 non valido, caratteri
  di controllo, mojibake, placeholder, marcatori `system:`/`assistant:`,
  ripetizioni degeneri) fallisce chiuso; i transcript di evidenza sotto 10
  parole vengono omessi. Test: `source_text_canonical_test.go` (7 test, tutti
  verdi).
