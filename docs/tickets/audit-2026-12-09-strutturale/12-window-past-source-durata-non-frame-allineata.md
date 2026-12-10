# 12 — `window_past_source`: una durata non allineata al frame brucia il render in pubblicazione

**Data:** 2026-12-09
**Priorità:** P1 (render completo buttato, resubmit manuale)
**Osservato durante:** payload `totti-ilary-20261209-glitch-r9`
**Area:** certificazione durata clip / `finaljob` prepare / preflight
**Stato:** risolto nel codice (`6eb76589b`) — resta la prova live al redeploy

---

## 1. Cosa è successo

Il job `job_1796850080685967373_29a4e62f` ha completato testo, TTS, 96/96 scene
e il render locale. In `PUBLISHING_DOCUMENTS` il final job remoto ha rifiutato
il segmento 55:

```text
prepare final_job segment "segment-0055" from asset
"b4849dd5…" role "clip" at 0us for 75000000us:
LOCAL_ENCODE_FORBIDDEN: segment "segment-0055" asset
final-fragment-752c2d80… is not copyable (window_past_source)
```

La clip è `yt_kjV3iAPKTik_307_383_v1`, durata di catalogo **75.010 ms**. Il
frammento localizzato con overlay e sottotitoli è di **75.000 ms**: a 24 fps
sono 1.800 frame esatti, mentre 75.010 ms sono 1.800,24 frame. Il payload
dichiara la durata intera della sorgente (75.010 ms) e il final job prova a
copiare 75.000 ms da un frammento che finisce 10 ms prima.

Il preflight API era verde: `duration_ms` coincideva con il catalogo e
`assembly_ready=true`. Il difetto non è nel payload, è nel fatto che la durata
certificata non è sulla griglia frame.

## 2. Impatto

- Un render completo (96 scene) e ~45 minuti di coda bruciati.
- Il resubmit ha richiesto di cambiare una clip e rigenerare il payload: il
  testo delle altre 95 scene è stato rifatto.
- L’errore arriva solo alla pubblicazione, dopo il costo maggiore.

## 3. Proposta

1. **Certificare la durata sulla griglia frame** quando l’asset viene misurato:
   `duration_ms = floor(duration_ms * fps / 1000) * 1000 / fps`. Per 75.010 ms
   a 24 fps diventa 75.000 ms; la finestra richiesta non supera più la sorgente.
2. **Preflight**: segnalare (warning bloccante) ogni clip la cui durata non è
   un multiplo esatto del frame, invece di lasciarla passare fino al final job.
3. **Final job**: se il frammento è più corto della finestra dichiarata di meno
   di un frame, clampare all’ultimo frame completo e registrare la durata
   effettiva nel receipt, invece di rifiutare l’intero run.

## 4. Criteri di accettazione

- [x] Una clip da 75.010 ms a 24 fps viene certificata come 75.000 ms, oppure
      normalizzata con durata frame-aligned.
- [x] Il preflight rifiuta o avvisa su durate non frame-aligned (`FRAME_ALIGNMENT`).
- [x] Nessun `window_past_source` per uno scarto inferiore a un frame.
- [x] Test: finestra da 1.800 frame su asset da 1.800 frame accettata dal gate
      copy; scena da 75.010 ms clampata a 75.000 ms.

## 5. Evidenza

- Job fallito: `job_1796850080685967373_29a4e62f`.
- Log: `ops/jobs/totti_ilary_20261209/submit-r9.log`.
- Payload corretto: `totti-ilary-20261209-glitch-r9.generate.json` (clip
  sostituita con `yt_2pj0Qx8wgHA_0_58_v1`, 58.000 ms).
- Resubmit: `job_1796852675330831666_9fd0adf2`.

## 6. Fix implementato (`6eb76589b`)

1. **Certificazione frame-aligned.** `FrameAlignedDurationUSFloor` /
   `FrameAlignedDurationMSFloor` (`internal/kernel/media/frame_time.go`)
   convertono 75.010 ms a 24 fps in 1.800 frame / 75.000 ms. Il final job usa
   `finalJobAssetGridExtentUS`, che limita la durata certificata all'ultimo
   frame realmente presente anche quando il catalogo riporta il residuo del
   container.
2. **Clamp senza encode.** `AlignFinalJobSegmentSourceWindows` non conserva più
   un frame in più della sorgente: riduce il placement ai frame certificati e
   sposta indietro i successivi, mantenendo la traccia contigua. La copertura
   video lascia al muxer il solo hold finale `< 1/24 s`, già ammesso da
   `FinalJobValidateVideoCoverage`; non chiede più al preparer un frame che non
   esiste.
3. **Preflight.** `FRAME_ALIGNMENT` è un warning per ogni clip la cui durata
   non è multipla del frame a 24 fps, con la durata che il final job userà.

Test verdi: `go test ./internal/kernel/media/`,
`go test ./internal/capabilities/scripts/`,
`go test ./internal/capabilities/scripts/finaljob/...`,
`go test ./internal/capabilities/script/`,
`go test ./internal/platform/media/finaljob/...` e `go vet` sui pacchetti
   toccati.
