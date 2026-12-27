# SG-07 — Probe semantico per tutte le lingue

**Stato:** FATTO
**Priorità:** P2
**Area:** `script.preflight` / motore semantico
**Evidenza:** preflightProbeLanguages + SemanticEngines map; handler_preflight_semantic_cache_test.go

## Problema
`preflightProbeLanguage` restituisce solo la prima lingua non vuota del payload. Un payload multilingua può superare il preflight senza che le altre lingue siano state provate.

Evidenza: `handler_preflight_semantic.go:64-80`.

## Soluzione strutturale
Raccogliere l'insieme delle lingue distinte e probare ognuna. Il report deve riportare un esito per lingua.

### File: `internal/capabilities/script/handler_preflight_semantic.go`
Sostituire `preflightProbeLanguage` con:
```go
func preflightProbeLanguages(env *scriptpkg.GenerationEnvelopeV2) []string
```
Ordinare alfabeticamente per output deterministico.

Nel collector:
```go
for _, lang := range langs {
    if err := h.probeWithCache(ctx, lang); err != nil {
        report.Errors = append(report.Errors, fmt.Sprintf("%s: %s: %v", lang, code, err))
    }
}
```
`report.SemanticEngine` diventa `"ok"` solo se tutte hanno successo; altrimenti `"failed:<lang>"`.

### File: `preflightReport` (handler_preflight.go)
Aggiungere:
```go
SemanticEngines map[string]string `json:"semantic_engines,omitempty"`
```
retrocompatibile con il campo singolo.

### Test di chiusura
- Payload con `it` + `en`: fake probe registra due chiamate.
- Un fallimento su una lingua produce 422 e codice corretto.
- Payload con stessa lingua ripetuta su più item: una sola chiamata.
