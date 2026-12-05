# Trilogia V3 — clip fissa 17 ms più corta della durata canonica

**Status:** RESOLVED — tolleranza di frame/pacchetto assorbita sull'ultima clip fissa; binario delle 18:35
**Priority:** P1
**Area:** Final job / fixed media / arrotondamento frame
**Observed:** 2026-12-04T17:38Z
**Job:** `job_1796405895652432103_7a310181` (V3, terzo invio)

## Errore

V3 ha superato script, voiceover, render e `COMPILING_AUDIO`, poi è fallito in
`PUBLISHING_DOCUMENTS`:

```text
remote final job: resolve intro clip clip-originale-01:
fixed scene "clip-originale-01" clips are 17ms shorter than its canonical duration
```

Il render localizzato della clip dichiarava 11.983 ms invece dei 12.000 ms
canonici: 17 ms di differenza, lo stesso ordine di grandezza dei 11 ms del v2d
(ticket 28) e dei 459 ms del v2f (ticket 33).

## Causa

`appendFixedSegment` (`internal/capabilities/scripts/finaljob/final_job_payload_builder.go`)
costruiva la scena come `sceneMS = min(durationMS, remainingMS)` per ogni clip
fissa e, alla fine del ciclo, pretendeva `remainingMS == 0`:

```go
if remainingMS > 0 {
    return fmt.Errorf("fixed scene %q clips are %dms shorter than its canonical duration", segment.ID, remainingMS)
}
```

Un render H.264/AAC è arrotondato al frame o al pacchetto: la durata certificata
può essere più corta di 1–50 ms rispetto alla finestra richiesta anche quando il
render è onesto. Il final job trattava quindi un residuo di 17 ms come un trim
volontario e rifiutava l'intero video. Il gate di durata in
`resolveFinalJobFixedMediaAsset` accetta già uno scarto fino a
`finalJobFixedClipDurationToleranceMS = 50`; il builder non applicava la stessa
tolleranza alla somma della scena.

## Correzione

- `final_job_payload_builder.go`:
  - `remainingMS` non supera mai `localScene.DurationMS` su una scena fixed-media
    (la durata della scena locale è l'autorità sigillata: è quella su cui è
    stato limitato il render, ticket 41);
  - `requestedWindowMS` viene limitato a `remainingMS`;
  - sull'**ultima** clip fissa, uno shortfall `0 < remainingMS - sceneMS <= 50`
    viene assorbito estendendo la clip al resto canonico, invece di far
    fallire il job. `source_out_ms` resta `source_in_ms + sceneMS`, quindi la
    finestra pubblicata coincide con quella canonica.
- Nessuna modifica ai payload: la finestra di 12.000 ms era già corretta.

## Test

- `TestAppendFixedSegmentAbsorbsFrameRoundingShortfall`
  (`final_job_fixed_clip_shortfall_test.go`): un render da 11.983 ms su una
  scena da 12.000 ms completa la scena e produce `duration_ms = 12000`.
- `TestAppendFixedSegmentKeepsRejectingATrimmedFixedClip`: uno shortfall di
  100 ms (oltre la tolleranza) continua a fallire, così la correzione non
  indebolisce il gate.
- Restano verdi `final_job_fixed_clip_duration_test.go` (ticket 33) e
  `audio_prepare_fixed_timing_test.go` (ticket 43).

## Deploy e reinvio

- Patch nel working tree, compilata nel binario attivo delle **18:35:08**
  (`binary_sha256 3d922b90…452279`, commit `7def5eb0e`, `git_dirty:true`;
  `/health` riporta gli stessi valori).
- Reinvio: V3-v6. V1-v6 e V2-v5 sono stati rilanciati sullo stesso binario per
  il difetto dell'outro (ticket 43).

## Verifica attesa

`PUBLISHING_DOCUMENTS` non deve più riportare `clips are Nms shorter than its
canonical duration` su `clip-originale-01`; il piano del final job deve
contenere la clip con `duration_ms = 12000` e il video deve essere pubblicato
nella cartella Drive `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`.
