# 27 — Final job: la coda post-scena da 5 s non è allineata alla griglia frame

**Data:** 2026-12-06
**Area:** `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go`,
`final_job_plan_source_range.go`
**Impatto:** bloccante — il final job rifiuta il piano quando l'ultima clip
della coda da 5 s riceve 121 frame a 24 fps, perché la sorgente ne ha 120
**Stato:** CHIUSO — risolto in r17b (`job_1796584946542547978_b89578bf`).

## Sintomo

Run r14 (`job_1796582417288404551_7f3b09bb`, run
`run_efc95cc8-81ef-4026-ad9a-50513e6a4ae1`) fallito in
`PUBLISHING_DOCUMENTS`:

```
remote final job: align final_job source windows to the output frame grid:
stock segment "segment-0287" source_duration_us=5000000 does not match
frame_count=121 at 24/1 fps (expected 5041666)
```

Il segmento è l'ultima clip dei `media_plan.post_segments` (2 × 5.000 ms per
scena). La sorgente stock è esattamente 5,000,000 µs = 120 frame a 24 fps; il
piano gli assegna 121 frame (5,041,666 µs), quindi il check fail-closed
`alignFinalJobSourceWindows` rifiuta il piano. Il run r11 aveva lo stesso
payload ma la durata audio casuale non produceva il residuo di 1 frame; il
difetto è latente e dipende dai millisecondi della timeline.

## Causa

La coda `post_segments` viene sottratta alla scena e appesa alla fine della
timeline; la copertura video del final job arrotonda l'ultimo segmento alla
griglia frame senza verificare che la sorgente stock abbia abbastanza frame.
Il segmento stock da 5 s è esattamente 120 frame, non 121. Il check è corretto:
non va allentato; va corretto il builder.

## Fix proposto

1. Nel calcolo della copertura (`finalJobAppendBaseSegments` /
   `finalJobPlanBaseSegments`) allocare le code post-scena su frame interi:
   se l'ultimo segmento stock non ha un frame in più, chiudere l'ultimo frame
   sulla sorgente precedente o ripetere l'ultimo frame della clip, senza
   chiedere alla sorgente un frame che non esiste.
2. In alternativa, allineare la durata della scena principale alla griglia
   frame prima di appendere la coda, così `scene_duration - post_ms` cade su
   un confine frame.
3. Test di regressione: scena con durata non multipla di 1/24 s + due clip
   post-scena da 5,000 ms a 24 fps; il piano deve passare
   `alignFinalJobSourceWindows` e mantenere la durata audio.
4. Non disattivare il check: è l'unica guardia che impedisce al Master di
   leggere oltre la sorgente.

## Fix implementato (r17)

In `finalJobAppendBaseSegments`, quando un clip **non-stock** supera la
sorgente per il frame residuo della timeline, il builder emette una passata
piena da 120 frame (source 0..5.000.000 µs) e un segmento tail da 1 frame
(source 4.958.334..5.000.000 µs), entrambi clip (non stock). Il Master li
renderizza con l'executor clip; non viene mai chiesto a un manifest copy stock
un frame che non ha preparato (errore r16). La coda post-scena resta `kind:
clip`, non `stock`.

Test: `TestFinalJobClipTailSplitsOverrun` in
`internal/capabilities/scripts/finaljob/final_job_clip_tail_test.go`.

### Correzione 2026-12-07 (commit `db3691bfa`)

Lo split si applica solo quando la durata della sorgente è un numero intero di
frame (es. `5.000.000 µs` = 120 frame a 24 fps): lì il frame in più non esiste.
Una durata arrotondata dal container (`2.083.000 µs` per 50 frame) conserva
invece l'ultimo frame e deve restare un hold clip-only, come pinna
`TestFinalJobCompiledPlanCertifiesClipOnlyTail`. Senza questa distinzione il
fix del ticket introduceva una regressione sul clip-only tail (r26b).

Verifica: `TestFinalJobCompiledPlanCertifiesClipOnlyTail` e
`TestFinalJobClipTailSplitsOverrun` PASS; `make verify-main` PASS.

### Sorveglianza dal 2026-12-07 (ticket 07)

La guardia che rifiutò r14 viveva solo nel Master, quindi il Producer la
scopriva dopo il submit. Ora la stessa classe è rifiutata **prima** di ogni
submit dal dry-run del piano all'hand-off, con un codice suo:
`STOCK_SEGMENT_FRAME_SHORTFALL` (`final_job_plan_dry_run.go`). La provenienza
stock/preparato non serve sul piano: sta già nel runtime asset (`role: "stock"`
/ `stock_pool_member`), e per un placement stock non vale la tolleranza del
frame clonato che il preparer usa sui clip preparati
(`FrameDurationViolation(..., cloneAllowed bool)`).

Il fix di questo ticket (split della coda in clip-only) resta la correzione
giusta: la nuova guardia non lo sostituisce, blocca la regressione. Test:
`TestFinalJobPlanReplayR14StockFrameGridShortfallIsRefused` (rifiuta la forma
di r14) e `TestFinalJobPlanReplayR14PreparedCloneTailStaysGreen` (nessun falso
positivo sui clip preparati).

## Evidenza

- r14: `ops/jobs/albano_romina_20261206/submit-r14.log`, errore completo.
- r15/r16: tentativi con coda `stock`; r16 rifiutato dal Master con
  `prepared asset certification failed: segment-0005 manifest binding is not
  exact`.
- r17b: `job_1796584946542547978_b89578bf` SUCCEEDED; Master
  `job_77777a86fa8455b4`; il timing `segment_prep` contiene `segment-0063`
  con `frames: 1`, `path: copy`, source SHA `449a41…`, e il master finale ha
  SHA `fff9ed43…` (verificato sul download diretto).
- r11 (stesso payload, vecchio run): `job_1796579431375576985_43028d46`
  SUCCEEDED; la coda era presente e non ha incontrato il residuo.
- r12: fallito prima, sull'asset bridge (ticket 26); r13: `chronon3d`
  (ticket 21). Il plate è stato risolto in tutti i run
  (`background_resolved`, SHA `8c631988…`).
