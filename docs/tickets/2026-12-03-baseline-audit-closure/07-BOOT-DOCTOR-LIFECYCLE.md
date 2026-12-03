# Boot doctor: goroutine di avvio senza owner (log dopo la chiusura)

**Data:** 2026-12-03
**Priorità:** P1
**Stato:** **CHIUSO**
**Area:** `internal/app/wiring/buildbundle`

## 1. Sintomo

`make verify-main` falliva in `verify-unit-fast` su
`TestComposition_NilObligatory_BuildSearchBundle` con due errori collegati:

```text
panic: Log in goroutine after TestComposition_NilObligatory_BuildSearchBundle
has completed: … db doctor (boot): error finding …
testing.go:1464: TempDir RemoveAll cleanup: unlinkat …/observability:
directory not empty
```

## 2. Causa

`runBootDoctor` lanciava una goroutine con un `context.WithTimeout` di 2 minuti
e nessun handle: `Databases.Close()` chiudeva i database senza attendere il
check. La goroutine continuava a interrogare handle chiusi e a loggare sul
logger `zaptest` del test già terminato (che per contratto va in panic). Lo
stesso cleanup dei test chiudeva solo `dbs.Main`, lasciando aperti
observability/cache e facendo fallire la rimozione della `TempDir`.

## 3. Intervento

- `runBootDoctor` registra su `Databases` il `cancel` e un canale `done`, e
  chiude il canale quando il check termina.
- `Databases.Close()` cancella e **attende** il boot doctor prima di chiudere
  qualunque handle; il loop del doctor controlla `ctx.Err()` a ogni piano.
- I test (`composition_ordering_test.go`,
  `build_bundles_ai_whisper_test.go`, `build_bundles_drive_delete_test.go`)
  chiudono l'intero `DatabaseSet` con `dbs.Close()` invece del solo primary.

Nessuna attesa artificiale e nessun `Skip`: la chiusura è deterministica.

## 4. Verifiche

```text
$ go test ./internal/app/wiring -run TestComposition_NilObligatory_BuildSearchBundle -count=5
ok

$ go test ./internal/app/wiring ./internal/app/wiring/buildbundle -count=3
ok  …/internal/app/wiring            36.144s
ok  …/internal/app/wiring/buildbundle
```

Nel corso della stessa verifica è emerso un secondo difetto di isolamento:
`TestOllamaAdmissionObserverPublishesCollectors` asseriva il valore assoluto di
un contatore Prometheus di processo (2), quindi falliva con `-count=3`
(4, 6, …). L'asserzione ora misura il **delta** ed è ripetibile.

## 5. Acceptance

1. [x] Nessun log/query del boot doctor dopo `Databases.Close()`.
2. [x] `Close()` idempotente e in attesa della goroutine.
3. [x] Cleanup dei test chiude tutte le plane.
4. [x] Test ripetibili con `-count=3`.
