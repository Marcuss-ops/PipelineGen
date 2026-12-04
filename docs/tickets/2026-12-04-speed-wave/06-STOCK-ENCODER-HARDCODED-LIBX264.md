# Ticket 06 — Il taglio stock è hardcoded a `libx264`: `video.codec` non lo governa

**Data:** 2026-12-04
**Priorità:** P1 — ~10–12 s di CPU per clip estratta su host senza AVX2
**Stato:** CHIUSO — WONTFIX: il codec stock non è una preferenza di encoding, è il contratto packet-copy dell'assemblaggio.
**Ambito:** `refactored/internal/platform/config`, `internal/app/wiring`, stock media pipeline

## Problema

L'host ha uno Xeon Ivy Bridge senza AVX2 e una RTX A4000 con ~10 GB liberi, ma ogni clip YouTube viene normalizzata in CPU. Il punto importante — e diverso da quanto ipotizzato nell'analisi del 2026-12-04 — è che **cambiare `video.codec` in `config.yaml` non ha alcun effetto sul taglio**: il codec dello stock pipeline è una costante di compilazione.

## Evidenza verificata (HEAD `f71b0f763`)

1. `internal/kernel/media/canonical_video.go:21` — `CanonicalVideoCodec = "libx264"`.
2. `internal/platform/config/video.go:14` — `CanonicalStockEncoderCodec = kernelmedia.CanonicalVideoCodec` (alias, non knob).
3. `internal/app/wiring/wire_stock_pipeline.go:277` — `stockMediaConfig.Policy.Codec = config.CanonicalStockEncoderCodec`: la policy viene **sovrascritta** con la costante.
4. `config.yaml:240` — `codec: "libx264"`: è la config del render di timeline, non del taglio stock.
5. `internal/capabilities/mediaexec/cut_mode_resolver.go:85-103` — il taglio va in **packet copy** quando il sorgente è già `h264` + `yuv420p` conformante. Prima di pagare NVENC va misurato quanto lavoro è davvero transcode.

## Soluzione

1. **Misurare prima**: per un batch stock, contare `copy` vs `transcode` e la distribuzione di `ffmpeg_encode_ms` per clip dal receipt mediaexec. Se la maggior parte è già copy, il guadagno reale è più piccolo di 10 s/clip e il ticket diventa P2.
2. Introdurre un knob esplicito letto dal wiring (es. `video.stock_codec` / `VELOX_STOCK_ENCODER_CODEC`), con default `libx264` per non cambiare comportamento a chi non lo imposta.
3. **Non cambiare `kernelmedia.CanonicalVideoCodec`**: quella costante è l'identità avcC che il final job negozia (`internal/platform/media/finaljob/identity.go`). Toccala e la lane copy/`reused` del final job si rompe in modo silenzioso. Il knob deve agire solo sulla policy dello stock pipeline, e solo su host dove l'encoder è disponibile.
4. Su host con GPU, validare `libx264` vs `h264_nvenc` su 10 clip con PSNR/SSIM oltre che col tempo; NVENC produce un avcC diverso, quindi il test deve includere un handoff final-job con clip NVENC.
5. Coerente con il commento in `config.yaml:237-239`: un fallimento NVENC resta **terminale**, niente fallback silenzioso a CPU.

## Criteri di accettazione

- Il knob è l'unica leva: `video.stock_codec: h264_nvenc` cambia l'encoder senza rebuild, `libx264` ripristina la baseline.
- Su 10 clip campione: tempo per clip misurato prima/dopo e delta SSIM documentato.
- Un job `final_job` che consuma clip NVENC passa la negoziazione e non ricodifica (nessun `reason` di fallback).
- Nessun cambio di `CanonicalVideoCodec`; i test di `identity_negotiation_test.go` restano verdi.

## Esito verifica (2026-12-04)

Il knob proposto non è implementabile senza rompere l'assemblaggio, e il codice lo dichiara già in modo esplicito:

1. `internal/platform/media/rustexec/video_processor_cut.go:27-40` — il cutter stock rifiuta **prima di codificare** qualunque codec diverso da `CanonicalStockEncoderCodec` e qualunque preset diverso da `CanonicalStockEncoderPreset`, con `STOCK_CANONICAL_ENCODER_REQUIRED`.
2. `internal/platform/media/finaljob/segment_prepare.go` — la lane copy pubblica un frammento solo se l'avcC coincide con `kernelmedia.CanonicalVideoExtradataSHA256`; un avcC NVENC farebbe fallire la lane e ricadere sull'encoder canonico, annullando il guadagno.
3. Test esistenti: `video_processor_cut_test.go` pinna entrambi i rifiuti (codec e preset).

**Conclusione**: `newStockCutter` che sovrascrive `Policy.Codec/Preset` con le costanti è la scelta corretta, non un bug. L'unica ottimizzazione lecita è misurare quanto taglio è già packet-copy (`cut_mode_resolver.go:85-103`) e, se il transcode domina, valutare un encoder GPU **solo** cambiando insieme il contratto avcC del final job (epica separata, non un knob).
