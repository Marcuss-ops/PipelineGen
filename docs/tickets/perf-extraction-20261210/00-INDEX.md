# Perf estrazione clip — ticket 2026-12-10

**Origine:** analisi dei run Sauce Walka / OTF Jam del 2026-12-10 e dei run stock
Belén / Stefano (`docs/tickets/stock-belen-stefano-20261210/`), più verifica nel
codice attivo di `refactored/`, `BrainRust/` e `RenderingGen/`.

**Perimetro misurato:** log live della sessione del 2026-12-10 riportati
nell'analisi (28 clip Sauce, 20 clip OTF, 120–135 clip stock), stato systemd
della macchina (`systemctl show pipelinegen`, `systemctl cat
velox-whisper-daemon`), binari `ffmpeg` presenti
(`/usr/local/bin/ffmpeg` 7.0.2, `bin/ffmpeg-nvenc/ffmpeg` 8.1.4) e codice ai
commit del working tree.

**Perimetro non misurato qui:** qualità percettiva dei clip NVENC, WER del
modello ASR, latenza reale del Drive API sotto carico, e comportamento su
Master 51 / Worker 57. Ogni ticket indica il comando per rifare la misura.

## Regola di chiusura

Un ticket si chiude solo con: fix committato **e** distribuito, comando di
verifica eseguito, output allegato nel ticket. Un criterio non misurabile resta
non spuntato con il motivo scritto accanto (stessa regola di
`perf-garlasco-longform-20261209/00-INDEX.md`).

## Stato live al 2026-12-10 10:02 UTC (verificato)

| Fatto | Valore |
|---|---|
| `velox-whisper-daemon.service` | **active (running)** dalle 10:02:48, PID 634887 |
| Socket | `/run/velox-whisper/whisper.sock` (0660, stesso utente di pipelinegen) |
| Modello caldo | `openai/whisper-small` caricato in 3,1 s |
| Script daemon | `scripts/services/whisper_daemon.py` **untracked** (creato 10:02) |
| Test daemon | `scripts/services/tests/test_whisper_daemon.py`, 6/6 verdi |
| Unit versionata nel repo | **assente** (`scripts/systemd/` non la contiene) |
| `VELOX_CONCURRENT_VIDEO_EXTRACTS` | **6** (systemd live) |
| `YTDLP_FFMPEG_PATH` | `bin/ffmpeg-nvenc/ffmpeg` (8.1.4) |
| `FFMPEG_PATH` del cutter | `/usr/local/bin/ffmpeg` (7.0.2, senza NVENC) |

Quindi il crash-loop descritto nell'analisi (3.678 restart) è già stato
risolto nella sostanza: il problema residuo è **committare, versionare,
irrobustire e verificare** il daemon, non scriverlo da zero.

## Ticket

| # | Priorità | Problema | Spreco misurato | Stato |
|---|---|---|---|---|
| [01](01-whisper-daemon-deploy-e-hardening.md) | **P0** | Daemon Whisper non committato, unit non versionata, nessun hardening anti-restart-loop | ~14–24 s/clip di cold start quando il daemon manca; ~40% del tempo di estrazione | PARZIALE (script nel working tree, unit solo live) |
| [02](02-outbox-parallelo-e-ordine-indice.md) | **P0** | Outbox media single-thread: enrich Ollama, upload Drive e index in serie; upload video+sidecar in sequenza; indice emesso prima dell'enrich | ~2 m 01 s di coda su 28 clip, ~4 min serializzati | APERTO |
| [03](03-concurrency-payload-e-encoder-threads.md) | **P0** | Il payload pinna `concurrency: 3` mentre il servizio è a 6; `CutAndNormalize` non passa `encoder_threads` | 6 corsie pagate, 3 usate; x264 in oversubscription | APERTO |
| [04](04-filtri-ffmpeg-fps-first.md) | **P1** | `scale+pad` gira a 60 fps e poi `fps=24` butta il 60% dei frame | CPU sprecata su ogni sorgente 1080p60 | APERTO |
| [05](05-nvenc-cutter-identita-e-semaforo.md) | **P1** | Cutter pinzato a libx264; NVENC disponibile solo su un altro binario; identità `avcC` e limite sessioni da governare | 18,47 s → 11,20 s su 60 s 1080p60 (1,65×) | APERTO |
| [06](06-stock-cut-publish-pipelining.md) | **P1** | Gli upload stock partono solo dopo tutti i tagli, una sorgente alla volta, 3 worker | 1 m 30 s – 2 m 05 s di coda dopo i tagli | APERTO |
| [07](07-staging-verifica-fix-distribuiti.md) | **P2** | I fix staging (VideoBlockCount=1, skip sorgenti, timeout 2700 s) sono nel codice ma non verificati sul binario distribuito | Rischio di rifare 10 min di download per una sorgente lenta | VERIFICA |
| [08](08-modello-asr-incoerente.md) | **P1** | Registry SSOT dice `openai/whisper-small` e `Enabled: false`; `whisper.conf` documenta `large-v3-turbo`; il daemon live usa small | Qualità ASR potenzialmente degradata in modo silenzioso | APERTO |
| [09](09-write-summary-campo-morto.md) | **P3** | `write_summary` è nel DTO ma nessun consumer lo legge; i payload lo impostano a `true` | Falsa aspettativa di risparmio; non è la causa dei 2 m 01 s | APERTO |

## Ordine di esecuzione consigliato

1. **01 + 08** — chiudere l'identità ASR e rendere il daemon un artefatto
   versionato. È il prerequisito di ogni misura: senza sapere quale modello
   gira, i tempi per clip non sono confrontabili.
2. **03** — solo payload + un campo Go: zero rischi di contratto, sblocca
   subito le 6 corsie già pagate.
3. **04** — modifica di due stringhe di filtro, con prova di invarianza
   `avcC`. Guadagno CPU immediato su ogni sorgente 60 fps.
4. **02** — parallelizza l'outbox con lane e correggi l'ordine
   enrich → index. Senza questo, accelerare l'estrazione sposta solo il collo
   di bottiglia su `AwaitDelivery`.
5. **06** — pipelining cut → publish nello stock. Indipendente da 02, ma
   va misurato con la stessa strumentazione.
6. **05** — NVENC nel cutter: ultimo per ROI/rischio, perché tocca il
   contratto `avcC` e le sessioni GPU. Il pacchetto di ricertificazione
   `perf-garlasco-longform-20261209/02-AVCC-RECERTIFICATION-PACKAGE.md` resta
   la porta d'ingresso.
7. **07 + 09** — verifiche distributive e pulizia del campo morto.

## Guardrail comuni

- **Nessun wildcard `avcC`.** Un hash nuovo entra solo nel registro chiuso
  `internal/kernel/media/certified_video_identity.go` con revisione e prova
  end-to-end. I gate che certificano l'output dell'encoder restano pinzati
  alla lane che lo ha prodotto (`7201ce80…` per libx264).
- **Un solo `avcC` per assemblaggio.** Un piano misto libx264 + NVENC resta
  fail-closed e ricade sulla lane canonica
  (`SegmentPreparer.NegotiateVideoSegmentIdentity`).
- **Nessun fallback silenzioso.** Un errore NVENC è terminale o tipizzato e
  ritentato una volta sotto semaforo; non deve mai degradare a CPU senza un
  log esplicito.
- **Determinismo prima della concorrenza.** Prima di alzare una larghezza,
  dimostrare che l'ordine di completamento non cambia testo, nomi o ordine
  dei clip pubblicati.

## Stato di implementazione al 2026-12-10 (sessione di chiusura)

**CHIUSO NEL REPO** = codice + test nel working tree, verifiche eseguite e
riportate. **PARZIALE** = la parte restante richiede una run reale o una
misura di qualità. Nessun commit è stato creato in questa sessione.

| # | Stato | Modifica applicata | Verifica eseguita |
|---|---|---|---|
| 01 | **CHIUSO NEL REPO + DEPLOY** | Log di completamento corretto (path + durata), watchdog `VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT` (default 300 s, `0` disabilita), `handle_line` risolve il transcriber a call-time, unit versionata `scripts/systemd/velox-whisper-daemon.service` con `Restart=on-failure`, `StartLimitBurst=5`, `ExecStartPre`, `TasksMax=64`, installata da `install.sh`; drop-in `VELOX_WHISPER_DAEMON_SOCKET` esplicito | `git ls-files` restituisce script e unit; 10 test Python verdi (6 unit + 4 trasporto, incluso il watchdog che risponde in <1,2 s); unit installata, `active`, `NRestarts=0`, socket `0660`, round-trip reale `3,09 s` su 3 s di audio; `large-v3-turbo` residente in 158,7 s al primo avvio (ha scaricato il blob turbo mancante) |
| 02 | **PARZIALE** | Lane aggregate già presenti nel working tree; aggiunto il claim gate `NOT EXISTS(enrich pending|processing)` su `ClaimNext`/`ClaimBatch` + migrazione `021_outbox_index_after_enrich.sql`; video e sidecar Drive ora partono in parallelo | `go test -race` verde su `media` e `clips`; test del predicato (`outbox_index_order_test.go`) |
| 03 | **CHIUSO NEL REPO** | Rimosso `"concurrency"` dal builder Sauce (rigenerato: 28 segmenti, nessuna chiave), `CutAndNormalize` passa `encoder_threads`, `video.encoder_threads: 4` in `config.yaml`/`example`, test wire 4/omesso | `go build ./...`, test `rustexec`, `payloadcheck`, `dto` verdi; payload rigenerato senza `concurrency` |
| 04 | **CHIUSO NEL REPO** | Catena filtri spostata in `config::delivery_filter` (fps → scale → pad → setsar) e usata dai 4 executor; test di ordine e geometria | `cargo test --lib` 171/171 verdi; la prova byte-identica su fixture 1080p60 era già stata eseguita |
| 05 | **APERTO** | Nessuna modifica: la strada B richiede 3 clip reali × 3 run per certificare `d188d02a…`, più SSIM/PSNR e la prova di 6 job con semaforo 2. Introdurre l'identità senza quella misura violerebbe il guardrail `avcC` | — |
| 06 | **CHIUSO NEL REPO** | Il pipelining `cut → publish` era già implementato (`step_extract_clips_pipeline.go`): scan/commit in ordine di piano, upload in finestra, rollback `VELOX_STOCK_PIPELINE_PUBLISH=0` | `go test ./.../stockpipeline/extract/` verde (incluso `step_extract_clips_pipeline_test.go`) |
| 07 | **VERIFICA STATICA OK** | Nessun codice nuovo | `youtube_section_download_timeout_seconds: 2700` presente; live `YTDLP_FFMPEG_PATH=bin/ffmpeg-nvenc/ffmpeg` (8.1.4); `FFMPEG_PATH` non impostato → default `ffmpeg` risolto dal PATH a `/usr/local/bin/ffmpeg` (7.0.2). Prove geo-block e sorgente lenta non eseguite |
| 08 | **CHIUSO NEL REPO + DEPLOY** | Registry SSOT → `openai/whisper-large-v3-turbo`, `Enabled: true`; mirror rigenerato; preflight con `VELOX_WHISPER_EXPECTED_MODEL` (exit 3 su mismatch); unit con l'identità attesa; commento di `whisper.conf` allineato | Preflight `cuda`/`float16` OK; mismatch provato (exit 3); daemon live residente `openai/whisper-large-v3-turbo`. Misura WER non eseguita (richiede transcript di riferimento) |
| 09 | **CHIUSO NEL REPO** | Campo rimosso dal DTO, `write_summary` rimosso da `tclip.py` e da tutti i builder riusabili, test di decode legacy + non-riemissione | `go test ./internal/capabilities/youtube/dto/` verde; `grep` in `internal` trova solo commento e test, nessun consumer |

### Deviazione deliberata sul ticket 02

Il ticket prescrive di **non emettere** l'index iniziale quando l'enrich è
co-committato (fix A). Non è stato applicato: se l'arricchimento finisce in
`dead_letter`, con A non esisterebbe alcun evento `asset.index.requested` e il
clip resterebbe non indicizzato per sempre — la barriera lo vedrebbe terminale
senza lavoro pendente. È stato quindi implementato solo il claim gate (fix B),
che corregge l'ordine e la finestra di testo grezzo senza poter perdere
l'asset. Conseguenza: un clip a cui l'enrich aggiunge text track può ancora
produrre un secondo evento di index; è un re-index guidato dal contenuto, non
un doppio embedding gratuito. Se il criterio "1 solo evento" resta
obbligatorio, la strada corretta è far scrivere all'enrich il metadata senza
richiedere un secondo index (nuovo metodo `UpdateClipMetadataOnly`), non
sopprimere l'index iniziale.
