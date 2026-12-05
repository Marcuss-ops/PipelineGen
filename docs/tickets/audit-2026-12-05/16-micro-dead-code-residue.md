# [P3] Residui puntuali di codice morto (`containsMetaCommentary`, sort scartato)

**Priorità:** P3
**Stato:** CLOSED (2026-12-05)
**Area:** 1 — codice morto e disallineato
**Owner suggerito:** `internal/capabilities/scripts/usecase/gencore`, `internal/capabilities/images/search`
**Rischio regressione:** Basso

## Evidenze

`staticcheck -checks 'U1000,SA4006,SA9003,SA4017,SA4023' ./internal/... ./cmd/...`:

```text
internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:81:6: func containsMetaCommentary is unused (U1000)
internal/kernel/asset/detail/metadata_registry.go:87:5: var allowedMetadataKeys is unused (U1000)
internal/kernel/script/finaljob/contract_roundtrip_test.go:128:2: this value of finalize is never used (SA4006)
```

Analisi dei tre:

1. **`containsMetaCommentary`** (`internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:81`) — funzione privata senza caller. Il nome suggerisce che la regola "commento meta nel segmento" sia stata spostata altrove; va verificato se la logica è duplicata o semplicemente eliminata.
2. **`allowedMetadataKeys`** — `//nolint:unused` intenzionale: è una superficie dati parsata testualmente. **Non è dead code**, ma è la prova del problema del ticket 02.
3. **`contract_roundtrip_test.go:128`** — valore assegnato e mai usato in un test: il test potrebbe non verificare ciò che sembra verificare.

Secondo residuo non rilevato da `staticcheck` perché il valore viene "usato" con un blank:

- `internal/capabilities/images/search/provider_registry.go:148-155`:

  ```go
  keys := make([]string, 0, len(out))
  for k := range out { keys = append(keys, string(k)) }
  sort.Strings(keys)
  _ = keys // silenced; sort.Strings used as a pre-condition for stable test snapshots
  ```

  Il sort non ha alcun effetto: ordina una slice locale che viene scartata. Il commento ammette che serve solo come "pre-condizione" per snapshot, ma gli snapshot di una `map` non sono ordinati — la `map` restituita non riflette `keys`.

## Perché è un problema architetturale

Sono residui a basso impatto ma ad alto costo cognitivo: un lettore trova una funzione "meta commentary", una sort apparentemente necessaria e un test che assegna senza verificare. In un repository che usa il dead code come gate, questi tre casi mostrano che l'oracolo `staticcheck` non è in CI (altrimenti sarebbero già emersi) e che il pattern `_ = value` aggira la sorveglianza.

## Fatto duplicato / owner

- `containsMetaCommentary` può essere una copia di una regola ora viva in `segment_validation_rules.go`: verificare prima di cancellare.
- **Owner canonico raccomandato:** `internal/capabilities/scripts/usecase/gencore` per la regola meta-commentary; `internal/capabilities/images/search` per `Diagnostics`.

## Intervento consigliato

1. `containsMetaCommentary`: cercare la logica equivalente; se esiste, eliminare la copia; se non esiste, eliminare la funzione (nessun caller).
2. `Diagnostics`: rimuovere il blocco `keys`/`sort`/`_ = keys`; se serve un output deterministico, restituire una slice ordinata invece di una `map`, oppure lasciare la `map` (l'ordinamento non è osservabile).
3. `contract_roundtrip_test.go:128`: usare il valore o rimuovere l'assegnazione, così il test dichiara cosa verifica.

## Cosa eliminare dopo la migrazione

- `containsMetaCommentary` (o la sua copia viva).
- Il blocco `keys` in `provider_registry.go:148-155`.
- L'assegnazione morta nel test.

## Verifica

```text
staticcheck -checks 'U1000,SA4006' ./internal/capabilities/scripts/usecase/gencore/ ./internal/capabilities/images/search/ ./internal/kernel/script/finaljob/
go test ./internal/capabilities/scripts/usecase/gencore/ ./internal/capabilities/images/search/ -count=1
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** `containsMetaCommentary` eliminato (senza caller), il blocco `keys`/`sort` che produceva un ordinamento scartato eliminato, `contract_roundtrip_test.go:128` corretto (`prepare, _, err`), e il residuo segnalato da staticcheck ripulito.

**Verifica eseguita.**

```text
staticcheck -checks 'U1000,SA4006,SA9003,SA4017,SA4023' ./internal/... ./cmd/...   → 0 finding
go test ./internal/capabilities/scripts/... -count=1                               → ok
```
