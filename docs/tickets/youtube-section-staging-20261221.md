# YouTube `youtube.section_staging` — causa misurata e fix (2026-12-21)

**Area:** `internal/platform/ytdlp/cmd_builder.go`,
`internal/platform/downloader/downloader_ytdlp.go`,
`internal/platform/downloader/youtube_info_cache.go`,
`internal/capabilities/youtube/usecase/extraction_staging.go`

**Stato:** implementato e verificato con test unitari + misura CLI sul binario
yt-dlp/ffmpeg di produzione. **Deployato il 21/12 alle 14:58Z** come commit
`c045e46ed` (build in worktree pulito, drain con 0 job RUNNING, restart di
`pipelinegen.service`, `/health` `git_dirty=false`).

## Perché i job erano lenti

Misura del 21/12 sul job `job_1797852237309793437_b86116c0` (Igor Sibaldi,
14 segmenti → 13 blocchi, video 94 min):

| Fase | Tempo |
|---|---|
| `youtube.section_staging` (13 blocchi, concorrenza 4) | ~800 s |
| ultimo taglio locale | ~50 s |
| `post_writer_finalize` | ~7 ms |

Le cause, misurate sul host con gli stessi argomenti di produzione:

1. **Throttling googlevideo su Range aperte.** `curl` con
   `Range: bytes=0-` (e `0-20000000`) viene servito a ~155 KiB/s; un Range
   **limitato** (`0-5000000`) viene servito a **5–9 MiB/s**. ffmpeg usa di
   default Range aperte: un blocco da 40 s (~6 MiB, itag 137+140) impiegava
   **22–25 s**.
2. **`--force-keyframes-at-cuts` = doppio encode.** Per garantire l'offset
   esatto, yt-dlp invocava ffmpeg con libx264 su tutto il blocco: **~200
   CPU-secondi per blocco da 40 s a 1080p** (poi il cutter canonico ricodifica
   di nuovo il clip). Con `ForceKeyframes=true` il singolo blocco costava 33 s
   wall (25 s ffmpeg + ~7 s estrazione).
3. **Estrazione yt-dlp ripetuta per ogni blocco.** Webpage + JS challenge
   (node) + player API costano **~9 s per invocazione**; un job con 13 blocchi
   ripagava la stessa estrazione della stessa sorgente 13 volte, occupando lo
   slot globale (`youtube_global_concurrency: 6`) quindi generando anche
   contesa/attesa tra job paralleli.

Verifiche fatte con ffmpeg di produzione (`/usr/local/bin/ffmpeg` 7.0.2) e
ffmpeg-nvenc 8.1.4:

- `yt-dlp --download-sections` senza `--force-keyframes-at-cuts` scrive un MP4
  con il pre-roll keyframe nascosto dietro l'edit list: la **presentation
  timeline** ha `t=0` esattamente al secondo richiesto (frame a t=0 e t=10
  confrontati via SSIM: 1.000 contro il riferimento; il keyframe precedente
  darebbe 0.857). Quindi `segmentStart - blockStart` resta corretto.
- dalla stessa fonte: 40 s di sezione passano da **~25 s a 0.5–1 s** con
  `-request_size 4MiB -multiple_requests 1`; il file è byte-identico (md5
  uguale).
- con `--load-info-json` (estrazione fatta una volta per video) un blocco
  sectioned passa da **~9.9 s a ~1.9 s**.
- caveat: `-c copy` (CutCopy) su un blocco stream-copiato emette il pre-roll
  nascosto. Per questi blocchi il cutter **deve** rendere (accurata seek +
  encode canonico), quindi `PreDownloadedStreamCopied` forza
  `CutModeNormalize`.

## Modifiche

- `ytdlp.CommandBuilder.SectionInputDownloaderArgs`: unisce `-hwaccel` a
  `-request_size 4194304 -multiple_requests 1` (override con
  `PIPELINEGEN_YTDLP_SECTION_HTTP_CHUNK_BYTES`).
- `extraction_staging.go`: `ForceKeyframes: false` per i blocchi sectioned +
  flag `StreamCopied` propagato fino a `ProcessSegmentCommand`.
- `resolveSegmentCutModePolicy`: nega il CutCopy per blocchi stream-copiati
  (resta un solo encode canonico per clip).
- `youtube_info_cache.go`: cache metadata per video (TTL 20 min, single-flight
  per video, file `--dump-json` in `$TMPDIR/pipelinegen-ytdlp-info`), usata
  dalle fetch sectioned che passano `ReuseSectionMetadata` (stager YouTube).
  Su qualunque errore del download con cache: invalidazione + retry con
  estrazione live e ladder player-client completo.
- Test: `TestSectionInputDownloaderArgs`,
  `TestResolveSegmentCutMode_StreamCopiedStageNeverCopies`,
  `TestDownload_SectionReusesCachedMetadata`,
  `TestDownload_SectionWithoutOptInSkipsMetadataCache`, più aggiornamento dei
  vincoli di staging.

## Verifica

```
go build ./...
go test ./internal/platform/ytdlp/... ./internal/platform/downloader/... \
  ./internal/capabilities/youtube/... ./internal/app/wiring/...
```

Tutti verdi (il solo fail estraneo è
`internal/app/wiring/localizedrender` da modifiche in corso non correlate).

Prova end-to-end del vero `YTDLPDownloader` (video `-Iq5-75IHP0`, tre blocchi
da 40 s in punti diversi, `ForceKeyframes=false`, `ReuseSectionMetadata=true`,
ffmpeg di produzione, 2026-12-21):

| Blocco | Sezione | Wall | Byte |
|---|---|---|---|
| block1 | `*00:40:00-00:40:40` | 9.05 s (include l'estrazione metadata) | 4.15 MB |
| block2 | `*01:00:00-01:00:40` | 3.88 s (cache hit) | 5.51 MB |
| block3 | `*01:20:00-01:20:40` | 2.08 s (cache hit) | 2.59 MB |

Contro ~25-33 s per blocco prima del fix.

## Secondo giro: cache su disco, fallback, mirror, knob

- **Cache metadata su disco riusata fredda**: se il file
  `$TMPDIR/pipelinegen-ytdlp-info/<hash>.json` esiste ed è dentro il TTL (20
  min), viene riusato anche dopo un restart (`TMPDIR=/var/tmp/pipelinegen` è
  persistente) senza ripagare l'estrazione. Sweep best-effort dei file oltre
  3×TTL.
- **Cache metadata attiva anche fuori dallo stager**: `ReuseSectionMetadata`
  ora è true anche in `stock_adapter.go` (finestre stock dello stesso video),
  `processor_download.go` e nel fallback per-segmento di
  `videomuscles/youtube_pipeline.go`.
- **Mirror full-source: gate di convenienza + log.** Verificato sul processo
  live (PID 419812) che `PIPELINEGEN_YTDLP_MIRROR_ROOT` è impostato a
  `/var/cache/pipelinegen/ytdlp-mirror`, ma la directory non esiste e
  `/var/cache/pipelinegen` è `root:root 0755`: il servizio (`pierone`) non
  può crearla, `mirrorRoot()` ritornava `ok=false` in silenzio (mirror di
  fatto OFF). Ora il fallimento logga una volta sola. Inoltre un fetch
  full-source **a freddo** per richieste multi-blocco parte solo se le
  finestre richieste coprono ≥50% della durata del video
  (`mirrorColdCoverageThreshold`), letta dalla cache metadata: con il nuovo
  downloader a Range limitate, 14 clip sparse su 94 min (~10%) costano ~60 MB
  e ~20 s, mentre un full-source da 1.4 GB sarebbe molto più lento. Le
  entry già calde restano sempre servite dal mirror.
- **Knob env per il benchmark di produzione** (senza rebuild):
  `PIPELINEGEN_YOUTUBE_SECTION_BLOCK_GAP_SECONDS` (default 15) e
  `PIPELINEGEN_YOUTUBE_SECTION_STAGE_CONCURRENCY` (default 4); valori
  assenti/invalidi tornano ai default.
- Test aggiunti: `TestEnsureYouTubeInfoReusesFreshDiskEntryAcrossRestart`,
  `TestSectionStagingEnvKnobs`, `TestFullSourceMirrorAllowedByVideoBlockCount`
  esteso con la copertura.

## Iterazione dopo il deploy (21/12 15:xxZ)

Riesecuiti come probe (`strategy=replace`, `probe=true`, `local_only=true`,
nessuna scrittura Drive/catalogo) i due job `youtube_clip.extract` falliti lo
stesso giorno:

| Video | Segmenti / blocchi | Prima | Dopo deploy |
|---|---|---|---|
| `X6caFkueZ_o` (94 min) | 12 / 12 | 813 s di estrazione + retry (~20 min job) | 36.1 s totali (30 s staging, 6 s tagli) |
| `Z7UmtQerlKI` | 7 / 3 | 150 s | 24.4 s fino a tutti i 7 clip tagliati |

Il mirror resta OFF per filesystem (`/var/cache/pipelinegen/ytdlp-mirror`
non creabile dall'utente di servizio); il nuovo warning one-shot lo conferma
nei log. I blocchi sono andati comunque in rete in ~2-3 s ciascuno.

Correzioni e migliorie successive

- **RJ-03 early EOF**: `download()` rifiuta una finestra che finisce oltre
  `duration + 1s` leggendo la duration già nella metadata cache, prima di
  avviare yt-dlp/ffmpeg. Durata assente/non affidabile → non si rifiuta nulla
  (resta il gate ffprobe post-taglio). Test: `TestDownload_RejectsSectionPastSourceEOF`,
  `TestDownload_AllowsSectionAtPublishedEOF`. Canarino live
  `job_1797866215528815908_814a6afc` (finestra `*99:00:00-99:00:10` su un video
  di 6346 s): terminato in **84 ms**, `retryable=false`, 0 retry, 0 processi
  yt-dlp/ffmpeg avviati.
- **Coverage mirror corretta**: `coveredSeconds()` unisce gli intervalli
  sovrapposti prima di confrontarli con la soglia 50%; sommarli poteva
  autorizzare un full-source non conveniente. Test:
  `TestCoveredSecondsMergesOverlappingRanges`.
- **Log/commenti allineati**: il warning di staging fallito non promette più
  un fallback per-segmento che il fan-out sopprime; il commento sul gap non
  giustifica più il default 15s con i vecchi costi di estrazione.

## Mirror attivo — verifica live 21/12 17:14–17:20Z (release `77ce4e4e0`)

Dopo `install -d -o pierone -g pierone /var/cache/pipelinegen/ytdlp-mirror` il
mirror è passato da OFF (directory non creabile) a ON. Il fix `77ce4e4e0` calcola
la coverage sull'unione dei blocchi della richiesta, non sul singolo blocco.

| Canary | Job | Blocchi | Esito staging | Download duplicati |
|---|---|---:|---|---:|
| cold denso (3 finestre da 40 s, video 207 s) | `job_1797873272255043196_cc930624` | 3 | fetch full-source in ~2 s, 47.636.980 B, `whole_source=true` | 0 (1 solo `.mp4` in cache) |
| cold retry / warm (17:16Z) | retry dello stesso payload | 3 | da mirror, `whole_source=true` | 0 |
| warm finestra 10–24 s | `job_1797873428618306732_d55db0ce` | 1 | da mirror, `whole_source=true`, clip `yt_SySsrVAyYR8_10_24_v1_mirror-warm-canary.mp4` prodotto | 0 |

Il job cold è terminato `FAILED` per `video_processing_failed` su un taglio
segmento (finestra 56–96 s), non per il mirror; il job warm è rimasto in
`RETRY_WAIT` (`delivery_pending/index_pending`) ed è stato cancellato dopo la
misura. La misura certificata riguarda la fase di staging: un solo file
full-source da 46 MB (`9f0264dd38220c8bff37d45cc741c86d.mp4`) ha servito tutte
le richieste, con `whole_source=true` e 0 riestrazioni della sorgente.

## Matrice knob — verifica 21/12 17:35Z

I due knob `PIPELINEGEN_YOUTUBE_SECTION_BLOCK_GAP_SECONDS` (15/30/60) e
`PIPELINEGEN_YOUTUBE_SECTION_STAGE_CONCURRENCY` (4/2/1) sono stati esercitati
in tutte le 9 combinazioni su un harness compilato dal package reale
(`go test -c ./internal/capabilities/youtube/usecase`), senza toccare il
servizio in produzione. Con tre finestre 0–40 / 60–100 / 150–190 s il planner
produce rispettivamente 3 / 2 / 1 blocchi per gap 15 / 30 / 60 s; la
concorrenza risultante è 4 / 2 / 1 come da env. Tutti i 9 casi PASS.

Il canary live col default (15 s / 4) è quello del mirror qui sopra. Le altre
8 permutazioni richiedono un restart del servizio con env diverse: non sono
state eseguite perché la coda aveva 5–6 job `RUNNING` di altri workstream e
un drain sicuro non era disponibile. La configurazione di produzione resta
quindi sui default 15 s / 4 (nessun ENV impostato).

## Chiusura canary non terminati — 21/12 18:56Z

I canary `probe=true`/`register=false` non potevano diventare `SUCCEEDED`:
la barriera di delivery attendeva uno stato dell'indice che quei job non
creano (ticket 24), generando deferral infiniti (`d569317a`: 118
`job_deferred`, 1.204 eventi). Fix `77ee35eeb`:
`skipDeliveryBarrier = req.Probe || (req.Register != nil && !*req.Register)`
con test di regressione. Dopo il deploy, i 3 canary risottomessi
(`ccea3496`, `061513ff`, `2d39a33f`) sono tutti `SUCCEEDED` con 8–12 eventi e
zero deferral, senza scrivere in Drive o nell'indice. Il segmento 56–96 s
che era fallito nel canary cold verifica 40,000 s / 19 MB. Mappa completa dei
vecchi job: `ops/jobs/rai_garlasco_20261221/CANARY-RESOLUTION.md`.

## Deploy / rollback

- Richiede ricompilazione di `bin/pipelinegen` e riavvio in drain (non
  `--force`).
- Rollback: `ForceKeyframes: true` in `extraction_staging.go` ripristina il
  comportamento precedente; `ReuseSectionMetadata=false` disattiva la cache
  metadata; `PIPELINEGEN_YTDLP_SECTION_HTTP_CHUNK_BYTES=off` toglie
  `-request_size` (necessario solo se il muxer ffmpeg di yt-dlp è < 8.1.4:
  il 7.0.2 non conosce l'opzione; in produzione il drop-in
  `50-stock-toolchain.conf` punta già a `bin/ffmpeg-nvenc/ffmpeg` 8.1.4).
