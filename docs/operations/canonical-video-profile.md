# Profilo video canonico e identità `avcC`

Documento di riferimento per il ticket [05 — profilo `avcC` canonico unico](../tickets/audit-lean-20261207/05-avcc-profilo-canonico-unico.md).
Risponde a una domanda sola: **quali byte video possono entrare nell'assemblaggio
senza essere ricodificati, e chi li garantisce**.

## 1. Perché esiste una sola identità per piano

L'assembler remoto concatena i frammenti con `concat -c copy`: il muxer scrive
**solo l'`avcC` del primo input**, e ogni input successivo viene decodificato con
quei parameter set. Se due frammenti dello stesso piano portano `avcC` diversi,
l'output non è "leggermente diverso": è un difetto di decodifica (flash
verde/arcobaleno descritto in `internal/kernel/media/assembly_contract.go`).

Quindi la regola non è "tutti i video del mondo hanno lo stesso `avcC`", è:

> **tutti i frammenti di un singolo assemblaggio devono condividere una sola
> identità `avcC`, e quella identità deve essere negoziata dai byte.**

## 2. Il profilo canonico (lane libx264)

Unica dichiarazione: `internal/kernel/media/canonical_video.go`.

| Proprietà | Valore | Dove finisce |
|---|---|---|
| codec / preset / CRF | `libx264` / `veryfast` / `23` | SPS/VUI |
| profile / level | High / 4.0 | SPS |
| pixel format | `yuv420p` | SPS |
| GOP / min-keyint | 48 / 48 (`scenecut=0`, `open-gop=0`) | slice header, cadenza IDR |
| B-frame / refs | 0 / 1 | SPS |
| timescale video | 1/90000 | container |
| colore | tv / bt709 / bt709 / bt709 | VUI |

`CanonicalVideoExtradataSHA256` = `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`
è l'identità byte che quei parametri producono a 1920×1080@24. Non è un numero
scelto: è misurato, e vale finché la ricetta non cambia.

## 3. Il limite fisico da non dimenticare

Un encoder GPU (`h264_nvenc`) **non può emettere** i byte SPS/PPS di libx264: sono
implementazioni diverse. "Un solo `avcC` alla fonte" non può quindi significare
"una costante globale uguale per tutte le lane" — quella lettura è quella che ha
prodotto 57/57 e poi 70/106 segmenti ricodificati (ticket
[2026-12-03](../tickets/2026-12-03-finaljob-ridondante-ricodifica-segmenti.md)).
Significa invece:

1. **una sola lane per piano** (un piano non mescola produttori con identità
   diverse), e
2. **identità negoziata per handoff** dai byte
   (`SegmentPreparer.NegotiateVideoSegmentIdentity`), con fallback alla lane
   canonica solo quando la copia non è provabile.

Reintrodurre una costante globale al posto della negoziazione riporta il difetto,
non lo chiude.

## 4. Chi garantisce i byte alla fonte

| Produttore | Punto di pin | Cosa rifiuta |
|---|---|---|
| **Chronon3d** | `src/media/video/encode/native_av_sink.cpp` | GOP dalla stessa autorità di cadenza (48), `max_b_frames=0`, `AV_CODEC_FLAG_CLOSED_GOP`, High/4.0, `refs=1`, bt709; sulla lane canonica preset/CRF/`x264-params` + `GLOBAL_HEADER` e `verify_canonical_extradata`: se l'`avcC` emesso non è quello certificato **la sessione non si apre**. Su NVENC `weighted_pred=1`, così la forma SPS resta quella attesa |
| **RenderingGen** | `renderinggen/internal/media/profile.go` (`canonicalAssemblyCodecConfigSHA256`, profilo `VELOX_OVERLAY_VIDEO_ONLY_V3`) e `processor/canonical_encode.go` (`canonicalOutputFFmpegArgs`, pass di canonicalizzazione in `FinalizeJob`) | un render che non emette avcC canonico e timebase 1/90000 fallisce il finalize invece di pubblicare una sorgente che romperebbe il `concat`. `native_avcc_sha256` è l'allowlist delle identità NVENC **misurate** che possono saltare la ricodifica; il mirror test `overlay_v3_pipelinegen_mirror_test.go` tiene l'hash allineato a questo repository |
| **Stock** | `cmd/admin/internal/drive/ingest_stock_folder.go` (`-normalize`) + `internal/platform/media/assemblyready` (`ProbeVideo`, `NormalizeVerified`) + `index-drive-clip` | un file non assembly-ready (level, B-frame, `avcC`, GOP 48/chiuso, primo frame keyframe, geometria) viene ricodificato con la ricetta canonica e re-indicizzato. La sonda deriva i fatti dai byte: i metadati dichiarati non contano |

## 5. Dove la pipeline rifiuta (fail-closed)

- **Binding stock** — `HandlerGenerate.preflightStockCheck`: `extradata_sha256`
  assente **o** diverso dall'identità canonica è un `problem`, non un warning. La
  risposta nomina il file e il comando di rimedio
  (`admin ingest-stock-folder` / `index-drive-clip`). Prima di questa regola una
  riga indicizzata senza misura passava il preflight e diventava una ricodifica o
  un rifiuto a fine run.
- **Pool stock** — `handler_stock_pool.go`: ogni file del pool che non è
  `VELOX_ASSEMBLY_READY_V1` è elencato come `NotAssemblyReady` con il difetto
  esatto, e il pool è rifiutato.
- **Piano compilato** — il `/preflight` HTTP non può verificarlo (il piano nasce
  dopo il testo e l'audio certificato): la sezione `final_job.plan_dry_run` lo
  dichiara `deferred` e il controllo vive nel dry-run di hand-off
  (`final_job_plan_dry_run.go`), prima che un frammento venga preparato.
- **Frammento** — `NewSegmentPreparer` inchioda la lane canonica; un handoff che
  ha negoziato un'identità non canonica e trova una finestra non copiabile
  restituisce `segment.ErrFragmentNotCopyable` e rifà l'intero handoff nella lane
  canonica, invece di pubblicare un frammento con un `avcC` diverso dai fratelli.

## 6. Verifica

```bash
# identità di un sorgente (deve combaciare con l'atteso del piano)
ffprobe -v error -select_streams v:0 -show_streams -show_data CLIP.mp4 \
  | grep -E 'extradata_hash|profile|level|has_b_frames'

# riga di catalogo stock: i fatti misurati, non quelli dichiarati
sqlite3 data/media/media.db.sqlite \
  "select name, video_extradata_sha256, video_level, video_b_frames, video_gop
     from media_assets where drive_file_id='<id>'"
```

Il valore atteso per la lane canonica è
`7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`.
Un `extradata_hash` diverso è legittimo **solo** se tutto il piano condivide
quella identità e il dry-run di hand-off la negozia; in ogni altro caso il file va
normalizzato e re-indicizzato.
