# SG-10 — Decodifica JSON in un solo passaggio

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.generate` / parsing
**Evidenza:** removedFieldReason streaming json.Decoder in handler_generate_request.go; handler_unknown_fields_test.go

## Problema
`bindGenerateEnvelope` esegue un `json.Unmarshal` generico per `removedFieldReason` e poi `DecodeGenerationEnvelopeStrict`. Ogni richiesta decodifica due volte lo stesso corpo; il primo parse alloca l'intero albero.

Evidenza: `handler_generate_request.go:78-130`.

## Soluzione strutturale
Usare una sola decodifica strict e controllare i campi ritirati sul raw JSON con una scansione streaming o su una mappa solo per i nomi vietati.

### File: `internal/capabilities/script/handler_generate_request.go`
Sostituire:
```go
if reason := removedFieldReason(body); reason != "" {...}
decoded, err := scriptpkg.DecodeGenerationEnvelopeStrict(body)
```
con:
```go
decoded, err := scriptpkg.DecodeGenerationEnvelopeStrict(body)
if err != nil { ... }
if reason := scriptpkg.RetiredContractFieldReason(body, decoded.Version); reason != "" { ... }
```
Eliminare `removedFieldReason` o spostarlo nel kernel come utility su `json.RawMessage` con `json.Decoder` token-by-token, senza `map[string]any` completo.

### File: `internal/kernel/script/decode_strict.go`
Aggiungere un decoder che, durante la scansione dei token, intercetta i key ritirati e restituisce `PayloadValidationError{Code: "REMOVED_FIELD"}`. In questo modo la strict decode è l'unica fonte di verità.

### Test di chiusura
- Stesso 400 per `assemble_final` e per campo sconosciuto.
- Benchmark `BenchmarkBindGenerateEnvelope` mostra una sola allocazione di albero.
- Test con JSON malformato invariato.
