# `/api/script/generate` accetta payload che il preflight rifiuta con 422

**Status:** OPEN — seam identificato, nessuna modifica di comportamento applicata
**Priority:** P1 (spesa LLM/TTS su un payload statisticamente insostenibile)
**Area:** Script generation / validazione / preflight
**Observed:** 2026-12-04 (job Al Bano & Romina Power,
`job_1796407248770154433_50d9bded`)
**Payload:** `ops/jobs/albano_romina_power_20261204/story-5scene.generate.json`

## Sintomo

Con `model=gemma4:e4b` e cinque segmenti da `target_words=650`:

- `POST /api/script/preflight` risponde **422** con
  `SEGMENT_TARGET_TOO_LARGE` (tetto di comfort 220 parole per i modelli
  `gemma*e2b/e4b`, `payloadcheck.segmentBudgetFindings`);
- `POST /api/script/generate` accetta lo stesso envelope e il job va a termine.

Lo stesso vale per `SEGMENT_BOUNDS_TOO_TIGHT`: il limite esiste sul confine di
sottomissione solo se il chiamante passa dal preflight.

## Causa

I due endpoint condividono il binding e il `PayloadValidator`, ma non i check
semantici:

- `handler_preflight.go` (`buildPreflightReport`) appende
  `payloadcheck.SubmissionErrors(env)` e `payloadcheck.SubmissionWarnings(env)`;
- `handler_generate_request.go` (`bindGenerateEnvelope`) esegue solo
  `DecodeGenerationEnvelopeStrict`, `RetiredContractFieldReason` e
  `validator.ValidateEnvelope`.

`payloadcheck.SubmissionErrors` non è quindi un gate del percorso di
generazione: è un controllo facoltativo che solo il preflight (e
`cmd/payloadlint`, in banda advisory) applica.

## Impatto

Il payload da 650 parole per scena ha speso generazione, TTS e render su una
forma che il preflight dichiarava insostenibile; il testo prodotto ha poi
mostrato ripetizioni interne nelle scene lunghe. Il gate non impedisce la spesa
sul percorso realmente usato dagli operatori.

## Correzione proposta (da approvare)

1. Applicare `payloadcheck.SubmissionErrors(env)` anche in
   `bindGenerateEnvelope` (o nel use case di submit), così preflight e generate
   condividono lo stesso verdetto; risposta `422` con la lista degli errori.
2. Tenere `payloadlint` in banda advisory per non invalidare il corpus
   registrato (`cmd/payloadlint` continua a riportare warning, non errori).
3. Aggiungere un test di parità: un envelope rifiutato dal preflight deve essere
   rifiutato anche da `/generate`, e un envelope verde deve passare entrambi.

Il rischio è il rifiuto di payload storici che oggi funzionano: prima del
deploy va ripassato `go run ./cmd/payloadlint -strict ops/jobs` e vanno
verificate le submission attive.

## Nel frattempo

La nota operativa è corretta in
`ops/jobs/albano_romina_power_20261204/README.md`: `max_words` esiste su
`segments[]`, non su `script_params`; il limite superiore non è imposto dalla
generazione, va verificato sul testo prodotto.
