# 04 — generazione vuota di un segmento: `no segments generated`

Stato: **CHIUSO** (2026-12-13)
Osservato: 2026-12-13 16:57 UTC
Job: `job_1797180962646183611_9ef08763` (payload massive-raid, `concurrency: 5`)

## Sintomo

```
stage GENERATING_SCENE_TEXT blocked in operation "generate_scene_text"
for 1m56s: scenetext: segment 14 generate failed:
engine: ollama generation failed: generation: segment validation failed:
no segments generated
```

Il segmento 14 è `chapter-03` ("US Marshals, federal charges", target 130
parole). Nessun testo è tornato dal modello, quindi il validatore non aveva
nulla da misurare.

## Causa

`internal/capabilities/scripts/usecase/gencore/segment_validation.go:650`
restituisce `ErrSegmentValidationFailed: no segments generated` quando il
parser non trova blocchi. L'origine è il client Ollama: una risposta con
`response` vuota.

Il commento in `internal/platform/ollama/client/client_generate.go:178-186`
documenta lo stesso sintomo del 2026-12-04: Gemma spende tutto `num_predict` nel
canale di ragionamento nascosto se `think` non è esplicito, e torna
`chars=0`. Il client oggi forza `think=false`, quindi la protezione esiste ma
non copre tutti i casi: qui la risposta è arrivata vuota lo stesso.

## Impatto

- Il job intero fallisce in `GENERATING_SCENE_TEXT`; nessuno dei 49 segmenti
  già generati viene salvato come risultato riutilizzabile (il job è FAILED).
- La generazione è la fase più lenta dopo il render: con un solo segmento
  vuoto si ripaga tutto.
- `concurrency 5` aumenta la pressione sul runner; nella prova successiva con
  `concurrency 3` il segmento vuoto non si è ripresentato, quindi il carico è
  un fattore plausibile ma non dimostrato.

## Criteri di accettazione

1. Una risposta vuota è un errore `retryable=true`, non deterministico.
2. Il singolo segmento viene riprovato almeno una volta con seed/`num_predict`
   diversi prima di chiudere il run.
3. Il job conserva i segmenti già validati e riparte da quelli al retry.
4. Log che riportano `prompt_chars`, `response_chars` e `eval_count` della
   risposta vuota, per distinguere timeout da canale di ragionamento.

## Fix proposto

- In `gencore`, classificare `no segments generated` come retryable e riprovare
  il segmento con un limite di token più alto.
- In `platform/ollama`, loggare i contatori della risposta e, se
  `response_chars=0` con `eval_count>0`, riprovare una volta con
  `think=false` esplicito e `num_predict` raddoppiato.
- Valutare `concurrency` massimo per i payload con 49+ segmenti.

## Evidenza

- `job_1797180962646183611_9ef08763`: `segment 14 ... no segments generated`.
- `client_generate.go:178-186`: precedente del 2026-12-04 con lo stesso testo.
- Dopo il cambio a `concurrency: 3` il blocco non si è ripresentato
  (`job_1797181257243753784_ef203083` è arrivato a un errore diverso).
- Si è ripresentato il 2026-12-13 17:38Z sul payload `-v2` con target 200:
  `job_1797184693345976807_0fd3a509`, `segment 16 ... no segments generated`
  con `concurrency: 3`. Non è quindi solo una questione di concorrenza.
- Il run successivo con lo stesso payload (`job_1797185317489380865_86d5f05a`)
  è passato oltre il segmento 16 e si è fermato sulla lunghezza (ticket 03):
  la generazione vuota è intermittente e non legata a un segmento fisso.

---

## Procedura di risoluzione (verificata su HEAD `61fdbe67a`)

### Fatti verificati

| Punto | File | Riga | Cosa fa |
|---|---|---|---|
| origine dell'errore | `internal/capabilities/scripts/usecase/gencore/segment_validation.go` | 647-649 | `assembleSegmentResult`: se `first == nil` → `no segments generated` |
| client Ollama | `internal/platform/ollama/client/client_generate.go` | 147-151 | logga `chars` e restituisce il contenuto senza distinzione |
| protezione già attiva | idem | 165-196 | `extractGenerateControls` impone `think=false` |
| campi disponibili | `internal/platform/ollama/types/client_types.go` | 67-77 | `GenerateResponse` ha `Done`, `EvalCount`, `PromptEvalCount`; **non** ha `done_reason` |

L'errore non è ritentabile: `no segments generated` non è
`retry.IsTransient`, quindi `runner_lifecycle.go:330` non imposta `NextRetryAt` e
il job chiude al tentativo 1/3. È la stessa catena del ticket 03.

### Passi

1. `client_generate.go`: dopo il decode, una risposta vuota è un errore
   tipizzato, non un risultato valido.

   ```go
   if strings.TrimSpace(result.Response) == "" {
       logger.Warn("ollama returned an empty response",
           zap.Int("prompt_chars", len(prompt)),
           zap.Int("response_chars", 0),
           zap.Bool("done", result.Done),
           zap.Int64("eval_count", result.EvalCount),
           zap.Int64("prompt_eval_count", result.PromptEvalCount))
       return GenerateResult{}, errEmptyResponse{evals: result.EvalCount}
   }
   ```

   `errEmptyResponse` è un tipo locale con `IsRetryable() bool { return true }`:
   soddisfa `retry.RetryableError`, quindi `retry.IsTransient` lo riconosce senza
   importare `pkg/retry` nel client.

2. `gencore`: retry del singolo segmento. In `generateSegment`, una risposta
   vuota consuma un tentativo in più con `num_predict` raddoppiato, senza
   contare il fallimento come validazione (nessun testo da validare).

3. `assembleSegmentResult` (riga 648): mantenere
   `scriptpkg.ErrSegmentValidationFailed` e avvolgere l'errore vuoto come
   transient, così il run riparte dal checkpoint con i segmenti già validati.

4. Test:
   - `internal/capabilities/scripts/usecase/gencore/segment_batch_test.go`: un
     generatore che risponde vuoto una volta e testo valido la seconda → segmento
     valido, un retry contato;
   - `internal/platform/ollama/client/`: risposta `{"response":""}` → errore che
     soddisfa `retry.IsTransient`.

### Verifica

```bash
cd refactored
go test ./internal/capabilities/scripts/usecase/gencore/ -run 'Empty|Retry' -count=1
go test ./internal/platform/ollama/client/ -count=1
```

### Criterio di chiusura

Una risposta vuota produce un `WAIT` (non `FAILED`) e il segmento viene generato
al tentativo successivo. Il log riporta `prompt_chars`, `response_chars=0` e
`eval_count`, così si distingue un timeout dal canale di ragionamento.

### Esito (2026-12-13)

`client_generate.go` restituisce `errEmptyGenerateResponse` (retryable) con i
contatori nel log. `gencore.generateSegmentBatch` riprova un batch fallito per
errore transient con `num_predict` raddoppiato (`doubledNumPredict`).
`assembleSegmentResult` avvolge `no segments generated` come transient.
`UnloadModel` tratta la risposta vuota come successo, perché lì è voluta. Test:
`TestGenerateDetailedEmptyResponseIsRetryable`,
`TestEngineGenerate_RetriesBatchAfterEmptyResponse`.
