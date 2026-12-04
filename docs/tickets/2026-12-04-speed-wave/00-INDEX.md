# Pipeline Speed Wave — Ticket (2026-12-04)

**Data:** 2026-12-04
**Ambito:** i colli di bottiglia rilevati sui job del 2026-12-03 e sul run di controllo `esperti_long_coda_v6` (07:22–07:35Z)
**Metodo:** ogni punto dell'analisi è stato **riverificato sul codice a HEAD `f71b0f763`** (2026-12-04 08:41) e sull'ambiente live del processo `pipelinegen` (binario 08:45, quindi include HEAD). Tre dei dieci punti risultano già risolti e non hanno ticket: rifarli sarebbe lavoro sprecato.

---

## 1. Stato dei dieci punti dell'analisi

| # | Punto dell'analisi | Esito della verifica | Dove |
|---|---|---|---|
| 1 | `NegotiateVideoSegmentIdentity` scarica e sonda in serie ogni sorgente | **RISOLTO a HEAD** — `finalJobCertifiedSourceIdentity` accetta il certificato del render, i probe girano sulle lane e preferiscono `local_path`/CAS (`identity.go:230-330`). Resta un costo diverso: il *prepare* riscarica le sorgenti → **Ticket 03** | — / 03 |
| 2 | Clip stock/B-roll pagano ASR, Ollama sincrono e traduzioni | **PARZIALMENTE RISOLTO** — l'Ollama sincrono è già nell'outbox (`VELOX_YOUTUBE_ASYNC_ENRICHMENT=true` live); ASR e fan-out traduzioni restano perché il fast path non è raggiungibile con `keep_audio: true` → **Ticket 02** | 02 |
| 3 | `_detect_audio_language` decodifica l'intero segmento | **RISOLTO a HEAD** — `detect_language()` sulle feature mel + pool di modelli (`edge_tts_bridge/server.py`), commit `06e0482f5`/`c4bacc674`. Resta il tetto TTS → **Ticket 04** | — / 04 |
| 4 | `VELOX_CONCURRENT_VIDEO_EXTRACTS=1` in produzione | **RISOLTO** — processo live con `=4`; `fanOutConcurrency` onora `min(req.Concurrency, maxConcurrentVideos)` (`extraction_fanout.go:158-172`) | — |
| 5 | I payload forzano `concurrency: 1` / `render_concurrency: 1` | **CONFERMATO** → **Ticket 05** | 05 |
| 6 | `max_concurrent_tts: 4` contro `tts_concurrency: 12` | **CONFERMATO**, e la motivazione nel commento è obsoleta → **Ticket 04** | 04 |
| 7 | Taglio clip stock su `libx264` CPU invece di NVENC | **CONFERMATO ma con causa diversa**: il codec è una costante di compilazione, `video.codec` non lo governa → **Ticket 06** | 06 |
| 8 | `split_overlap_ms = 0` in `audioCompilePhase` | **CONFERMATO strutturalmente**: il PREPARE parte dopo `renderAndCertifyFinalAudio` e richiede `FinalAudio` → **Ticket 01** | 01 |
| 9 | 4 FIFO `pcm_f32le` + coder AAC lento in `pipelinegen-muscles` | **CONFERMATO** (`render_audio_execution.rs`, nessun flag `-aac_coder` nel sorgente), ma **già coperto** dal ticket 08 della wave precedente, ancora aperto: nessun duplicato | [`../pipeline-speed-optimization-2026-12-02/08-AUDIO-COMPILE-VOICEOVER-ONLY-BGM-AND-FIFO-OVERHEAD.md`](../pipeline-speed-optimization-2026-12-02/08-AUDIO-COMPILE-VOICEOVER-ONLY-BGM-AND-FIFO-OVERHEAD.md) |
| 10 | Patch cache-aware di Master 51 pronta ma non deployata | **CONFERMATO**: il patch esiste, `RenderingGen/shared/contract/placement_pin.go` non esiste (DataServer non è in questo workspace) → **Ticket 07** | 07 |

---

## 2. Ticket di questa wave

| # | Ticket | Priorità | Guadagno atteso | Intervento |
|---|---|---|---|---|
| 01 | [01-FINALJOB-SPLIT-PREPARE-NO-OVERLAP.md](./01-FINALJOB-SPLIT-PREPARE-NO-OVERLAP.md) | **P0** | **-90 / -105 s** su ogni longform | Avviare il PREPARE da `OnPlanReady`, prima di `renderAndCertifyFinalAudio`, usando `CanonicalTimeline` |
| 02 | [02-STOCK-CLIPS-TEXT-PIPELINE-NOT-SKIPPED.md](./02-STOCK-CLIPS-TEXT-PIPELINE-NOT-SKIPPED.md) | **P0** | **-35 / -45 min** sui batch stock | Separare "niente audio" da "niente obblighi testuali" con una `TextPolicy` esplicita |
| 03 | [03-FINALJOB-PREPARE-REDOWNLOADS-SOURCES.md](./03-FINALJOB-PREPARE-REDOWNLOADS-SOURCES.md) | **P1** | **-10 / -30 s** per handoff | `stagedSourceLocalFirst` + dedupe per digest nel prepare |
| 04 | [04-TTS-CONCURRENCY-CEILING-STALE.md](./04-TTS-CONCURRENCY-CEILING-STALE.md) | **P1** | voiceover tail **< 3 s** | `max_concurrent_tts` 4 → 8/12, con misura del gate |
| 05 | [05-PAYLOAD-CONCURRENCY-PINS.md](./05-PAYLOAD-CONCURRENCY-PINS.md) | **P1** | **-3 / -4 min** su `generate` | Togliere i pin dai payload; `render_concurrency: 2` solo dopo cert VRAM |
| 06 | [06-STOCK-ENCODER-HARDCODED-LIBX264.md](./06-STOCK-ENCODER-HARDCODED-LIBX264.md) | **P1** | **-10 s / clip** (se il taglio è transcode) | Knob esplicito, senza toccare `CanonicalVideoCodec` |
| 07 | [07-MASTER51-CACHE-AWARE-PLACEMENT-UNAPPLIED.md](./07-MASTER51-CACHE-AWARE-PLACEMENT-UNAPPLIED.md) | **P1** | `remote_execution_ms` **60–98 s → 20–30 s** | Applicare e certificare il patch nel repo del Master |

---

## 3. Ordine di esecuzione consigliato

1. **01 + 03** — stesso sottosistema (`final_job`), guadagno additivo sul percorso di consegna, nessun cambio di payload.
2. **02** — il guadagno più grande in assoluto sui batch stock; richiede una decisione di contratto (`TextPolicy`), quindi va aperto presto perché tocca l'API del comando.
3. **04 + 05** — solo configurazione/payload, reversibili in un minuto, da misurare con una run di controllo.
4. **07** — fuori repo, parallelo a tutto il resto.
5. **06** — ultimo: prima va misurato quanto del taglio è già packet-copy, altrimenti il guadagno è teorico.

## 4. Traiettoria attesa

| Tipo di job | 2026-12-03 | 2026-12-04 post-fix notturni | Con questa wave |
|---|---|---|---|
| Longform 45 min | 38–54 min | 10–12 m 30 s | **~6–8 min** (01+03+05) |
| Estrazione 20–25 clip | 32–64 min | ~30 min | **~7–12 min** (04+06) |
| Batch stock 75 clip | 54 m 12 s | ~50 min | **≤ 10 min** (02) |

Le stime restano stime finché non c'è una run di controllo: ogni ticket indica la metrica da leggere per confermarle o smentirle.

## 5. Come è stata fatta la verifica

```bash
git -C refactored log -1 --format='%h %ci %s'      # HEAD f71b0f763, 08:41
ls -la refactored/bin/pipelinegen                   # binario 08:45 → include HEAD
systemctl show pipelinegen -p Environment           # =4 extracts, async enrichment=true
```

Poi lettura diretta dei punti citati in ogni ticket (`file:riga`), non dei riassunti delle run.

---

## 6. Esito implementazione (2026-12-04, working tree)

| # | Stato | Cosa è cambiato | Verifica |
|---|---|---|---|
| 01 | **BLOCCATO** | Il piano base incorpora `FinalAudio` (`final_job_payload_builder.go:562`): un PREPARE anticipato non è valido. Serve un protocollo Master v2. Il PREPARE già si sovrappone al render overlay. | Lettura del builder + commento in `final_job_split.go` |
| 02 | **DONE** | `category="stock"` attiva il fast path anche con `keep_audio: true`; saltati Whisper, analisi metadata e fan-out traduzioni. | Test `VisualOnly*` verdi; 75/75 segmenti stock dichiarano `category: stock` |
| 03 | **DONE** | Il prepare usa `stagedSourceLocalFirst` con `local_path`; dedupe già garantito dalla cache sorgenti per `(sha256,size)` con lock per digest. | `go test ./internal/platform/media/finaljob/` verde |
| 04 | **DONE** | Pool del gate 2 → 6 e `detect_language()` (Python); tetto provider e pool scene allineati a 8 (rollback env a 4); commenti Go/YAML corretti. | `EdgeFastLanguageDetectionTests`; `go test ./internal/platform/config/...`; `go build ./...` |
| 05 | **DONE** | Rimossi i pin `script_params.concurrency: 1` da 26 payload (18 trilogia + 8 Gratteri); nuova warning `CONCURRENCY_PIN_BELOW_DEFAULT` per pin sotto `3`/`2`; `render_concurrency: 1` resta solo dove richiede la certificazione VRAM. | `go test ./cmd/payloadlint ./internal/capabilities/scripts/payloadcheck` verdi; JSON rivalidato dopo ogni edit |
| 06 | **CHIUSO (WONTFIX)** | Il codec stock è un contratto packet-copy: `rustexec` rifiuta codec/preset non canonici prima dell'encode; un knob NVENC romperebbe la lane copy. | `video_processor_cut_test.go` |
| 07 | **BLOCCATO** | Il codice del Master non è in questo workspace: il patch va applicato e testato in `DataServer`. | `ls RenderingGen/shared/contract` → assente |

Comandi eseguiti il 2026-12-04:

```bash
go build ./...                                             # 0
go test ./internal/platform/media/finaljob/ -count=1        # ok
go test ./internal/capabilities/youtube/usecase/ -run VisualOnly -count=1  # ok
go test ./internal/capabilities/scripts/payloadcheck/ ./cmd/payloadlint/ -count=1  # ok
go run ./cmd/payloadlint ops/jobs                           # warning attesi; gli errori del corpus sono preesistenti (es. TOO_MANY_SEGMENTS)
```

## 7. Prossimi passi, in ordine

1. **Misurare la wave già implementata** (nessun nuovo codice): una run longform con overlay per leggere `split_prepare_ms`/`split_overlap_ms`, e una run stock da 75 clip per confermare la scomparsa di Whisper e `asset.text.materialize`. Senza queste due misure i guadagni restano stimati.
2. **A/B TTS verso 12**: il default è ora 8; su una scena campione confrontare TTS media/p95, `language_validation_ms` p95 e 429. Se stabili, alzare config + default + `tts_concurrency` a 12.
3. **Payload nuovi senza pin**: i 26 payload riusabili ora ereditano `script_generation_concurrency: 3`; usare `render_concurrency: 2` solo dopo la certificazione VRAM (`payloadlint` lo segnala).
4. **Master 51**: applicare `0002-master51-cache-aware-placement.patch` nel repo `DataServer`, test, deploy e misura di `remote_execution_ms` p50.
5. **PREPARE anticipato**: aprire l'epica di contratto Master "prepare without final audio"; solo dopo ha senso spostare il launch in `OnPlanReady`.
6. **Fuori repo**: mixer BrainRust a blocchi (ticket 08 della wave precedente), NVENC p4/p2 in Chronon3d, cache piani in RenderingGen, baking animazioni in ChrononMotion3d, riconciliazione dei 9.041 record READY nel catalogo VeloxEditiingg.

### Criteri non raggiungibili da questo checkout

- Tempi per clip e wall-clock delle run (servono job reali e telemetria).
- `remote_execution_ms` e quota di FINALIZE pinnati (Master 51).
- PSNR/SSIM NVENC e handoff con clip NVENC (host GPU + Chronon3d).
- Riconciliazione catalogo (database/storage live).
