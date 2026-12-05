# `/api/script/generate` accetta payload che il preflight rifiuta con 422

**Status:** RESOLVED — gate applicato al submit, test e binario verdi
**Priority:** P1 (spesa LLM/TTS su un payload statisticamente insostenibile)
**Area:** Script generation / validazione / preflight
**Observed:** 2026-12-04 (job Al Bano & Romina Power,
`job_1796407248770154433_50d9bded`)
**Resolved:** 2026-12-04
**Commit:** `d9f2c7dfd`
**Binary:** `saviano-20261204-semanticgate`, sha256
`4c525ce50581e48630e6d7a04ce35f00bad6c0f2ae7ad39de3b2f3a7e9828f79`

## Sintomo

Con `model=gemma4:e4b` e cinque segmenti da `target_words=650`:

- `POST /api/script/preflight` risponde **422** con
  `SEGMENT_TARGET_TOO_LARGE` (tetto di comfort 220 parole per i modelli
  `gemma*e2b/e4b`, `payloadcheck.segmentBudgetFindings`);
- `POST /api/script/generate` accetta lo stesso envelope e il job va a termine.

Lo stesso vale per `SEGMENT_BOUNDS_TOO_TIGHT`: il limite esiste sul confine di
sottomissione solo se il chiamante passa dal preflight.

## Causa

I due endpoint condividevano il binding e il `PayloadValidator`, ma non i check
semantici:

- `handler_preflight.go` (`buildPreflightReport`) appende
  `payloadcheck.SubmissionErrors(env)` e `payloadcheck.SubmissionWarnings(env)`;
- `handler_generate_request.go` (`bindGenerateEnvelope`) eseguiva solo
  `DecodeGenerationEnvelopeStrict`, `RetiredContractFieldReason` e
  `validator.ValidateEnvelope`.

`payloadcheck.SubmissionErrors` non era quindi un gate del percorso di
generazione: era un controllo facoltativo che solo il preflight (e
`cmd/payloadlint`, in banda advisory) applicava.

## Correzione applicata

In `internal/capabilities/script/handler_generate_request.go`:

- nuovo `bindGenerateEnvelopeForSubmit(c, validator)`, che chiama
  `bindGenerateEnvelope` e poi `payloadcheck.SubmissionErrors(env)`;
- se ci sono findings, risponde **422** con
  `code: SEMANTIC_VALIDATION_FAILED`, `stage: request.validation`,
  `retryable: false` e `extra.errors` con la lista;
- `buildGenerateCommand` usa il nuovo wrapper, quindi il gate scatta prima di
  creare il job;
- `bindGenerateEnvelope` resta separato perché il preflight deve costruire il
  suo report completo (inclusi i controlli per clip) invece di fermarsi al
  binding.

Il preflight continua a riportare gli stessi errori nel suo 422; `payloadlint`
resta advisory e non è stato trasformato in un gate di submit.

## Test

`internal/capabilities/script/handler_generate_semantic_gate_test.go`:

- payload da 650 parole su `gemma4:e4b` → 422
  `SEMANTIC_VALIDATION_FAILED` con `SEGMENT_TARGET_TOO_LARGE` in
  `extra.errors`;
- payload da 150 parole → supera il gate e arriva al 503 del nil-submitter
  (prova che un payload semanticamente verde non viene bloccato).

Comandi verdi:

```bash
go test ./internal/capabilities/script \
  -run 'TestGenerateRejectsSemanticSubmissionErrors|TestGenerateKeepsSemanticallyGreenPayloadPastTheGate' -count=1
go test ./internal/capabilities/scripts/payloadcheck -count=1
```

Il pre-commit gate ha eseguito `go build` e `go vet` sul package toccato.

## Impatto residuo

I payload storici che il preflight rifiutava ma che `/generate` accettava ora
vengono rifiutati anche dal submit. Vanno corretti prima del reinvio; non è
stato aggiunto un bypass o un flag di compatibilità. Il payload Saviano
(`job_1796416392025426393_5e7290f1`) passa il gate e ha completato il video.
