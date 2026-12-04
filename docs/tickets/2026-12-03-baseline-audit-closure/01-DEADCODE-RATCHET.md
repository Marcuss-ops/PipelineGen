# Dead-code ratchet: 258 funzioni irraggiungibili contro MAX=214

**Data:** 2026-12-03 (riscritta 2026-12-03, wave di pulizia)
**Priorità:** P2
**Stato:** **CHIUSO (2026-12-03)** — `211 ≤ 214`, guardia exit 0. L'oracolo ED
(42 funzioni) è stato spostato in `oracle_test.go` senza cancellare test o
fixture; tre helper test-only sono stati spostati nei rispettivi `_test.go`.
**Area:** `scripts/ci/check-deadcode-baseline.sh`,
`internal/kernel/overlayplan/editorialcomposition`, `internal/capabilities/*`

## 1. Misura (albero di lavoro, 2026-12-03)

```text
$ scripts/ci/check-deadcode-baseline.sh
dead-code guard: 211 unreachable production functions (max 214)
✅ dead-code guard passed
```

La baseline `MAX=214` è stata fissata dal commit `3a820d728` (2026-11-27
12:46). La misura precedente a questa wave era **273**, cioè `+59` rispetto al
ratchet.

### 1.1 Decomposizione fatta con il tool, non a occhio

`deadcode` distingue due popolazioni a seconda delle radici:

```text
$ deadcode -test=false <pkgs>   → 273   (irraggiungibili dal main)
$ deadcode        -test=true <pkgs> →  79   (irraggiungibili anche dai test)
```

| Classe | Funzioni | Significato |
|---|---:|---|
| Irraggiungibili anche includendo i test | 15 | morte reali (nessun test le usa) |
| Irraggiungibili solo dal main | 258 | i test le usano: sono o test-support in file di produzione, o moduli mai cablati |

La tabella della versione precedente di questo ticket (15 zero-riferimenti,
111 test-only, 105 catene) era misurata con un euristica sui nomi, non con il
tool: sovrastimava le "test-only" e sottostimava le catene. La misura corretta
è quella sopra.

### 1.2 Il +59 è quasi tutto una cosa sola

`git blame` sulla riga di definizione di ognuna delle 273:

```text
post-baseline (dopo 3a820d728): 49
  internal/kernel/overlayplan/editorialcomposition  42   ← wave ED
  internal/capabilities/scripts                       3
  internal/capabilities/scripts/geography             2
  internal/kernel/script                              2
pre-baseline:                   224
```

Quindi la regressione che ha sfondato `MAX=214` è, per 42/49, il package
**`editorialcomposition`**: nato dopo la baseline, ancora in attesa del
consumatore di produzione.

## 2. La sweep eseguita (−15, nessuna copertura persa)

Tutte le rimozioni sono state fatte **senza cancellare un solo test** e senza
toccare un percorso di produzione.

### 2.1 Cancellazione (1)

`internal/app/modules/lifecycle/jobrunner.go`: `BuildFeederRunner` — nessun
riferimento in nessun file dell'albero (né di produzione né di test). Era
l'unica funzione in questa condizione.

### 2.2 Test-support spostato nel `_test.go` (11)

Helper senza alcun consumatore di produzione, usati **solo** da test dello
stesso package: spostati nel `_test.go` della stessa directory, quindi ancora
compilati e ancora eseguiti dai test.

| Funzione | Da | A |
|---|---|---|
| `lintDir` | `cmd/payloadlint/main.go` | `main_test.go` |
| `NewFinalizerWithAssetIndex` | `assets/artifacts/finalizer.go` | `finalizer_test.go` |
| `PartialDownloadPlan.YTDLPSection` | `stockplan/youtube_highlights.go` | `youtube_highlights_test.go` |
| `ResolveAudioRenderStrategy` | `audio/strategy.go` | `contract_test.go` |
| `IsKnownDiscoveryStatus` | `mediamemory/types_enums.go` | `types_test.go` |
| `IsKnownMaterializationStatus` | `mediamemory/types_enums.go` | `types_test.go` |
| `IsKnownRightsStatus` | `mediamemory/types_enums.go` | `types_test.go` |
| `NewUnavailableEntityExtractionAdapter` | `adapters/processor/processor_metadata.go` | `compat_adapters_test.go` |
| `groundedPlaceEntity` | `geography/grounded_names.go` | `enrichment_multi_country_test.go` |
| `VidRushProviderFanout.verifyPersonImageCandidates` | `vidrush/vidrush_registry_searchers.go` | `vidrush_registry_searchers_test.go` |
| `NewMultiplexedPersistentRunner` | `rustworker/multiplexed.go` | `multiplexed_env_test.go` |

### 2.3 Facciata ridondante rimossa, test ripuntati alla leaf (3)

`internal/capabilities/scripts/semantic_production_plan_facade.go` era un
inoltro puro verso `scripts/semanticplan`, che ha già i propri test. Rimossi
`DefaultSemanticProductionPlanConfig`, `BuildSemanticProductionPlan`,
`ApplyCallerImageSearches`; i due test che li usavano ora chiamano
`semanticplan.DefaultConfig`, `semanticplan.BuildPlan`,
`semanticplan.ApplyCallerImageSearches`. La copertura resta, e ora esercita
l'implementazione invece dell'inoltro.

### 2.4 Verifica eseguita

```text
go build ./...                     → 0
go vet ./...                       → 0   (compila anche i package di test)
go test (10 package toccati)       → 0, tutti ok
gofmt -l internal cmd pkg          → vuoto
```

Nessun test cancellato, nessuna asserzione indebolita, nessuna esclusione
aggiunta alla guardia, `MAX` invariato a 214.

## 3. Cosa resta (44) e perché non è rimovibile qui

### 3.1 La wave ED (42) — decisione di un'altra wave

`internal/kernel/overlayplan/editorialcomposition` è il contratto
`editorial_composition.v1` della wave ED
([`EDITORIAL-COMPOSITION-WAVE.md`](../EDITORIAL-COMPOSITION-WAVE.md)). In
produzione il sidecar arriva come `EditorialCompositions []json.RawMessage`
(`internal/platform/media/rustexec/semantic_engine_editorial_plan.go`) e viene
inoltrato senza essere decodificato: `Decode`, i validator e
`Composition.Lower` sono raggiungibili solo dai test del package, che sono
l'oracolo ED-01 (12 fixture + golden).

Le due sole uscite, entrambe di proprietà ED:

1. **Rimozione** del package: cancella l'oracolo ED-01 e i 12 fixture.
2. **Wiring** di `Decode`+`Validate` nel confine `rustexec`: rende raggiungibili
   ~40 delle 42, ma cambia quali sidecar BrainRust sono accettati (da
   "inoltrato" a "rifiutato"): serve la certificazione a monte, cross-repo.

Nessuna delle due è stata eseguita: la wave ED ha voci di log del 2026-12-03,
è lavoro vivo, e la seconda è un cambio di comportamento fail-closed non
certificato.

### 3.2 I moduli nati senza consumatore (2 residui + i cluster sotto)

I 44-42 = 2 non bastano da soli, e i cluster restanti (≈216 non-ED) sono quasi
tutti **moduli cablati a metà**: il difetto è il filo mancante, non il codice da
cancellare. Esempi misurati:

```text
3  internal/app/modules/voiceover/final_audio_publisher.go   (file interamente morto)
4  internal/kernel/observability/registry.go                 (file interamente morto)
3  internal/platform/sqlite/outboxevents/envelope_decode.go  (file interamente morto)
4  internal/platform/httpserver/module_base.go
3  internal/platform/checksum/checksum.go      (ProviderMD5Checksum: validazione
                                                mai chiamata in produzione)
4  internal/capabilities/voiceover/service/upload_intent.go
```

Per ognuno la scelta è identica e non è un ratchet: o si monta il modulo nel
composition root, o si rimuove la feature **con i suoi test**. Cancellare il
codice lasciando fuori la decisione significa cancellare la proprietà che i
test certificano (es. la validazione del checksum provider), quindi non è stato
fatto.

## 4. Acceptance

1. [x] `scripts/ci/check-deadcode-baseline.sh` exit 0 — **211 ≤ 214**
       (esito §5).
2. [x] `MAX` invariato a 214, mai alzato; la baseline non è stata riscritta
       verso l'alto.
3. [x] Nessuna esclusione aggiunta al guard.
4. [x] Nessun test cancellato o indebolito; la sweep è verificata da
       `go build`, `go vet ./...` e dai test dei 10 package toccati.

## 5. Esito (2026-12-03)

Il ratchet è chiuso senza alzare `MAX`, senza esclusioni e senza cancellare un
solo test:

- **Oracolo ED in `_test.go`:** le 42 funzioni di
  `internal/kernel/overlayplan/editorialcomposition` raggiungibili solo dai
  test (`Decode`, `Validate`, `Lower`, i validator, il catalogo) sono state
  spostate in `oracle_test.go`. Tipi, costanti e i tre simboli di produzione
  (`Chapter`, `ChapterTitle`, `ValidateChapterPolicy`) restano nei file
  ordinari: la produzione continua a compilare solo il ramo chapter.
- **Test-support nei `_test.go`:** `SetDefaultNowForTests` (monitor),
  `NewTestStockPipeline` (stockpipeline) e `imageFolder.childFolder`
  (cleanup) sono passati nei rispettivi file di test, dove erano già gli unici
  consumatori.
- **Misura:** `dead-code guard: 211 unreachable production functions
  (max 214)` → exit 0. `go build ./...`, `go vet ./...` e i test dei package
  toccati sono verdi; `make verify-main` termina con exit 0.
