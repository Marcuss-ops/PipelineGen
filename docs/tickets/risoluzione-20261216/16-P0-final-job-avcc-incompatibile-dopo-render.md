# 16 — [P0] Il final job rileva un avcC incompatibile dopo il render

**Data:** 2026-12-17  
**Stato:** CORREZIONE REPOSITORY COMPLETATA il 17/12; resta il canarino live su episodio misto.

## Evidenza

Stock e Clips Process hanno già la pubblicazione canonica in
[`VideoProcessor.Cut`](../../../internal/platform/media/rustexec/video_processor_cut.go)
e [`certifyCanonicalPublish`](../../../internal/capabilities/youtube/usecase/process_segment_canonical_publish.go).
Il render con overlay produce un nuovo file, che va certificato per l'identità
richiesta dall'episodio. `h264` indica il codec. Il packet copy del final job
controlla anche il record `avcC` (SPS/PPS), le proprietà dello stream, il GOP
chiuso e la posizione della finestra.

| Job | Posizione rifiutata | SHA-256 dei byte sorgente | Esito |
|---|---|---|---|
| `job_1797493381147257962_73e27adc` · Ilary Totti 03 | `segment-0005`, 0 µs per 5.583.333 µs | `831882c3d895f40e64e5801ada463fdb2cc5e6b177ded74125b51f268b36f60e` | `source_decoder_configuration` dopo 1.157,6 s. Render overlay registrato alle 10:38:13 UTC. |
| `job_1797493425979446919_9d68d30e` · Orsini 01 | `segment-0004`, 0 µs per 15.000.000 µs | `b91dc16414dbf154e04a07092294ceca2ef703079581252e58bacb4b19d1775e` | `source_decoder_configuration` dopo 1.157,4 s. Render overlay registrato alle 10:25:55 UTC. |

Il journal delle 10:43 UTC mostra due piani misti (97 e 96 posizioni stock)
con `handoff_avcc=7201ce80…`.
[`finalJobSourceCensus.encodeReason`](../../../internal/platform/media/finaljob/segment_prepare.go)
emette quella ragione quando l'extradata misurata nel census differisce
dall'identità richiesta. Ho recuperato i due MP4 dalla cache sorgenti del final
job (`data/final-job-fragments/sources/<prime-due-cifre>/<sha>.mp4`):
`sha256sum` coincide con la colonna sorgente e `ffprobe` restituisce per
entrambi H.264 High 4.0, 1920×1080, 24/1, zero B-frame, timebase 1/90000,
PTS iniziale zero e avcC NVENC
`fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d`.
I log per job del worker (`/tmp/renderinggen/jobs/.workerlogs`) associano
lo stesso SHA e il completamento della canonicalizzazione ai due render
overlay prodotti durante i tentativi. Il difetto osservato è quindi il passaggio
di output NVENC a un piano misto che richiedeva `7201ce80…`.

## Soluzione passo per passo

1. Registrare come fixture di regressione per ciascuno dei due job la catena
   `segment_id → asset_id → source_sha256 → ricevuta → locazione`.
   Leggere job full, log di RenderingGen, checkpoint e piano finale. Recuperare
   i file già individuati o risolverli attraverso il catalogo/CAS e verificare
   lo SHA-256 dell'intero MP4 contro la riga sopra. Registrare anche un asset stock
   della stessa timeline come controllo. Usare ID e digest, così un file
   omonimo o rielaborato dopo il fallimento non sostituisce la prova.
2. Per ogni file recuperato, leggere la configurazione video effettiva.
   Il probe qui sotto è diagnostico. Per certificare GOP e finestra usare
   anche il census di [`finaljob`](../../../internal/platform/media/finaljob/segment_prepare.go)
   e la verifica dei frame che già usa il producer.

   ```bash
   sha256sum "$mp4"
   ffprobe -v error -select_streams v:0 -show_streams -show_data_hash sha256 \
     -show_entries stream=codec_name,profile,level,width,height,pix_fmt,avg_frame_rate,time_base,start_pts,has_b_frames,extradata_hash \
     -of json "$mp4"
   ```

   Correlare hash effettivo, hash nella ricevuta, hash richiesto dal piano e
   versione del producer. Se i byte storici sono scaduti, conservare
   l'esito come indeterminato e riprodurre la stessa topologia su
   un piano breve con artefatti salvati.
3. Determinare l'identità richiesta dal piano quando i binding video sono
   noti, prima del dispatch overlay. Per stock gestito dal Master, mantenere
   la scelta canonica x264 già imposta in
   [`negotiateFinalJobHandoffIdentity`](../../../internal/capabilities/scripts/finaljob/final_job_plan_prepare.go).
   Propagare hash/revisione del profilo richiesto in piano, richiesta renderer,
   checkpoint e riuso. Dopo TTS o altro evento che modifica la durata,
   ricontrollare la finestra effettiva in frame prima di spedirla alla GPU.
   Per copertura video insufficiente riusare il
   [ticket 15](15-P0-finestra-video-insufficiente-dopo-tts.md).
4. Verificare la ricevuta di ogni risultato prima di accettarlo nella timeline
   finale, compresi i risultati recuperati. Se il file non è adatto alla
   lane, risolvere una variante già certificata per lo stesso source/range
   oppure rimandare quel render alla fase producer. Sovrascrivere il metadata
   dell'hash lascerebbe invariati i byte. Il recupero dei risultati vecchi
   appartiene al [ticket 18](18-P1-riuso-overlay-senza-avcc-richiesto.md).
5. Conservare il byte gate nel final job. In caso di rifiuto, riportare
   `job_id`, `segment_id`, digest file, avcC richiesto e misurato,
   provenienza, profilo e finestra. Se il mismatch emerge prima del mux,
   classificare l'esito come deterministico e rendere riprendibili gli altri
   risultati già compatibili. Evitare un secondo avvio completo per una
   sola variante incompatibile.

## Verifica e chiusura

- Testare stock x264 con overlay x264 conforme, stock x264 con overlay
  NVENC, ricevuta incoerente con i byte, finestra fuori GOP e media legacy
  senza ricevuta. Nei casi incompatibili il planner o il producer devono
  produrre un rifiuto mirato o una variante valida prima della consegna al
  Master. Il final job deve continuare a rifiutare input incongruenti.
- Eseguire `go test ./internal/capabilities/scripts/finaljob ./internal/platform/media/finaljob ./internal/app/wiring/localizedrender -count=1`.
- Certificare un episodio breve misto stock + overlay con una release con
  SHA identificabile. Confrontare le varianti reali, verificare che tutti i
  segmenti portino l'identità selezionata, quindi controllare `SUCCEEDED`,
  durata A/V, receipt e destinazione. Ripetere con cache calda.
- In caso di regressione, mantenere il percorso di pubblicazione x264
  corrente e la certificazione finale. Il rollback della validazione
  anticipata non richiede modifica dei file certificati.

## Aggiornamento 2026-12-17 — correzione repository completata

Implementato lato repository (resta il solo canarino live):

- `LocalizedClipPlan`/`RenderOptions`/`ClipRenderPlanV1`/overlay wire portano
  `required_extradata_sha256`; il fingerprint del piano e la chiave di riuso lo
  includono solo quando valorizzato (piani legacy invariati).
- L'episodio final job con stock binding o `media_mode=stock_only` viene
  bloccato sulla lane canonica x264 **prima** dei render overlay
  (`finalJobRequiredExtradataSHA256` in
  `internal/capabilities/scripts/final_job_video_identity.go`).
- RenderingGen rifiuta il fast-path allowlisted quando l'episodio richiede la
  canonical x264 e ricodifica l'artifact; il campo viaggia nel contratto
  `overlay-plan.v1` e nello schema JSON.
- Il renderer rifiuta un risultato fresco con avcC diverso prima di accettarlo
  o scriverlo in cache; il final job verifica le identità dichiarate prima della
  preparazione e nomina segmento, digest, avcC richiesto/misurato, profilo,
  provenienza e finestra nel rifiuto.
- Test aggiunti: `internal/capabilities/localization/render_variant_test.go`,
  `internal/capabilities/scripts/finaljob/final_job_source_identity_test.go`,
  `internal/platform/media/finaljob/copy_refusal_test.go`,
  `RenderingGen/renderinggen/internal/processor/canonical_outcome_test.go`.

Verifica eseguita: `go test ./internal/capabilities/scripts/finaljob
./internal/platform/media/finaljob ./internal/app/wiring/localizedrender
./internal/capabilities/localization ./internal/capabilities/cliprender
./internal/capabilities/scripts/renderqueue ./internal/platform/renderinggen
-count=1` e `go test ./internal/processor -run 'TestCanonical|TestEveryEmittedMetricIsDeclared'`
in RenderingGen: tutti PASS (TMPDIR=/var/tmp).

Resta live: canarino misto stock + overlay su release con SHA identificabile e
verifica byte/ricevute sui file reali.

## Cosa resta da fare (live, 17/12)

Il codice e i test repository sono chiusi; per chiudere il ticket serve la prova
sui file reali:

1. **Commit e deploy drenato.** Committare le modifiche e distribuire una
   release con SHA identificabile (PipelineGen + RenderingGen). Non riavviare il
   worker con render in corso: attendere la coda vuota o drenare.
2. **Canarino misto breve.** Scegliere un episodio breve che contenga stock
   gestito dal Master e almeno un overlay renderizzato. Eseguire prima la
   validazione locale del payload finché prevista, poi inviare con
   `refactored/scripts/submit-and-poll.sh` e controllare:
   - nel log di pianificazione `handoff_avcc=7201ce80…` e
     `required_extradata_sha256=7201ce80…` nella richiesta overlay;
   - nessun `source_decoder_configuration` nel final job e tutti i segmenti con
     lo stesso `avcC` canonico;
   - `SUCCEEDED`, durata A/V, ricevute e destinazione finale.
3. **Seconda esecuzione a cache calda.** Ripetere lo stesso episodio e
   verificare che gli overlay riusino la variante compatibile senza nuove
   ricodifiche né mismatch. Registrare hit/miss di policy, render effettivi e
   hit validati.
4. **Chiusura.** Solo con questi esiti allegare comando, output e digest dei file
   reali al ticket e chiudere 16 e 18. In caso di regressione mantenere la
   pubblicazione x264 corrente e la certificazione finale: il rollback della
   validazione anticipata non richiede modificare i file certificati.
