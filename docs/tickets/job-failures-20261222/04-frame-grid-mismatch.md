# JF-04 · Finestra da 336 frame su un asset da 168 classificata sconosciuta

**Stato:** RISOLTO · validazione locale e replay V28 dal 22/12
**Priorità:** P1
**Area:** `internal/capabilities/scripts/jobs/failure_class.go`, `internal/capabilities/scripts/finaljob/`, validazione final_job source windows, preflight
**Evidenza:** `TestJF04ReplaysV28Segment0211`, `TestPlanRejects336FrameRequestFrom168FrameAsset`, `TestPlanAssetsAllows336FrameSourceWithTwo168FrameWindows`, `failure_class_test.go`.

[Indice della wave](00-INDEX.md) · Correlati: [SG-02 · finestre audio/video](../script-generate-20261220/02-finestre-audio-video.md), [SG-10 · budget durata](../script-generate-20261220/10-budget-durata.md), [12 · finestra oltre sorgente](../audit-2026-12-09-strutturale/12-window-past-source-durata-non-frame-allineata.md)

## Problema ed evidenza verificata

Il job `job_1797858758222284327_65742a52` (Villa Milano, chiave
`villa-milano-v28-30-45m-20261221`, creato alle 13:12:38Z, progresso 85%) è
terminato in `PUBLISHING_DOCUMENTS` con:

```text
remote final job: align final_job source windows to the output frame grid:
segment "segment-0211" asks for 336 frames from asset
"5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367",
which carries 168
(source_in_us=0 source_duration_us=14000000 asset_duration_us=14000000 fps=24/1)
(class=unknown stage=PUBLISHING_DOCUMENTS code=PUBLISHING_DOCUMENTS_FAILED)
```

L'asset dichiara 14 s a 24 fps, cioè 168 frame. La richiesta ne vuole 336,
esattamente il doppio: è una violazione deterministica della griglia, non un
errore del Master né un problema di trasporto. Il messaggio contiene
`align`, `asks for` e `which carries`, che non corrispondono alle euristiche
esistenti in `failure_class.go`:

- `cannot fit`, `non-overlapping`, `does not fit` → deterministico;
- `job_not_found`, `invalid_runtime_assets`, `capability is unavailable` → altri casi;

per cui il job è caduto in `FailureUnknown` e ha consumato l'attempt 1/3.

## Causa radice

La guardia remota è corretta, ma il vocabolario della classificazione non
copre la forma del messaggio. Inoltre il difetto è stato rilevato solo dopo
il render, quando il piano era già costoso da ricostruire.

## Soluzione passo per passo

1. Aggiungere in `jobs/failure_class.go`, nel caso
   `PUBLISHING_DOCUMENTS_FAILED`, un riconoscimento esplicito di
   `align final_job source windows`, `asks for ... frames from asset` e
   `which carries`, restituendo `FailureDeterministic`.
2. Derivare un codice stabile, per esempio `SOURCE_FRAME_GRID_MISMATCH`, in
   `runner_retry.go` prima dell'euristica che mappa `render` a
   `ENQUEUE_FAILED`.
3. Portare la stessa validazione nel preflight locale: dati
   `source_duration_us`, `asset_duration_us`, `fps` e `source_in_us`, la
   finestra richiesta non può superare l'asset. Il controllo deve essere
   eseguito prima del TTS e del fan-out GPU.
4. Nel messaggio di errore indicare segmento, clip, frame richiesti, frame
   disponibili e fps, così l'operatore può correggere il payload senza
   interrogare il Master.
5. Verificare che i piani con ripetizioni deliberate (loop) dichiarino
   esplicitamente la ripetizione: in quel caso la richiesta di 336 frame su
   un asset da 168 è legittima solo se il piano contiene due utilizzi
   distinti, non una singola finestra doppia.

## Prove da aggiungere

- `failure_class_test.go` con il messaggio esatto: `FailureDeterministic`,
  non `FailureUnknown`.
- Test di preflight: una finestra di 336 frame su asset da 168 viene
  respinta prima del TTS con `SOURCE_FRAME_GRID_MISMATCH`.
- Test di non regressione: due utilizzi distinti di 168 frame ciascuno
  restano validi.

```bash
go test ./internal/capabilities/scripts/jobs -run 'FailureClass' -count=1
go test ./internal/capabilities/scripts -run 'Preflight|FrameGrid' -count=1
```

## Implementazione del 22/12

1. `finaljob/final_job_plan_source_range.go` avvolge il rifiuto in
   `ErrFinalJobFrameGridMismatch` (alias esportato anche da
   `public_aliases.go`). `deriveErrorCode` restituisce
   `SOURCE_FRAME_GRID_MISMATCH` prima delle euristiche generiche e
   `classifyRunFailure` lo classifica `FailureDeterministic`.
2. Il controllo vive in `AlignFinalJobSegmentSourceWindows`, quindi è
   eseguito dal preflight locale del piano `final_job`, prima del costoso
   fan-out GPU e del handoff al Master. Il messaggio conserva segmento, ID
   asset, frame richiesti/disponibili, `source_in_us`,
   `source_duration_us` e `fps`.
3. `TestJF04ReplaysV28Segment0211` usa lo SHA esatto del DB
   (`5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367`),
   un asset da 14 s/168 frame a 24 fps e la richiesta di 336 frame del
   segmento `segment-0211`; verifica `errors.Is` sul sentinel e tutti i
   token del messaggio storico.
4. `TestPlanAssetsAllows336FrameSourceWithTwo168FrameWindows` e
   `TestPlanRejects336FrameRequestFrom168FrameAsset` distinguono le due
   finestre legittime da una singola finestra doppia: non è stata introdotta
   una regressione sui loop dichiarati.
5. Il commit `f9c20c111` (`isolate localized MP4 variants and reject
   incoherent final-job assets`) era già presente sulla baseline; il replay
   conferma che la guardia è attiva sul codice corrente.

```bash
go test ./internal/capabilities/scripts/finaljob -run 'JF04|PlanRejects|Allows336|ReconcileRejects' -count=1
go test ./internal/capabilities/scripts/jobs -run 'MeasuredMessages' -count=1
```

## Criteri di chiusura

- [x] Codice stabile e classe deterministica per il caso osservato.
- [x] Nessun retry identico dopo il rifiuto della griglia.
- [x] La violazione viene intercettata dal preflight locale, non solo dal Master.
- [x] Test di regressione verdi e revisione registrata nel ticket.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato dichiarato:** RISOLTO · validazione locale e replay V28 dal 22/12. **Verdetto:** chiusura non completata secondo la regola della wave (serve anche prova su job reale).

**Manca per la chiusura:** Un job reale a 336 frame accettato dal preflight senza `SOURCE_FRAME_GRID_MISMATCH`; job ID, piano e conteggio retry. Deploy ≥ `3dc96533b` non presente (`/health` a `77ee35eeb`).

**Evidenza disponibile:** test mirati verdi e codice nel commit `3dc96533b`; i job storici conservano ancora i vecchi codici. Riepilogo in `00-INDEX.md`.
