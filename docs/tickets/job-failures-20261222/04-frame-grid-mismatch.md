# JF-04 · Finestra da 336 frame su un asset da 168 classificata sconosciuta

**Stato:** APERTO
**Priorità:** P1
**Area:** `internal/capabilities/scripts/jobs/failure_class.go`, validazione final_job source windows, preflight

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

## Criteri di chiusura

- [ ] Codice stabile e classe deterministica per il caso osservato.
- [ ] Nessun retry identico dopo il rifiuto della griglia.
- [ ] La violazione viene intercettata dal preflight locale, non solo dal Master.
- [ ] Test di regressione verdi e revisione registrata nel ticket.
