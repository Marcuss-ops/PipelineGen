# Dead-code ratchet: 273 funzioni irraggiungibili contro MAX=214

**Data:** 2026-12-03 (riesaminata 2026-12-03, wave di chiusura)
**Priorità:** P2
**Stato:** **BLOCCATO** — serve una decisione di proprietà sulla superficie
`editorialcomposition` (42 delle 59 rimozioni necessarie) e sulle API esportate
senza consumatori; non è chiudibile in questa sessione senza cancellare lavoro
di un'altra wave in corso.
**Area:** `scripts/ci/check-deadcode-baseline.sh`,
`internal/kernel/overlayplan/editorialcomposition`, `internal/capabilities/*`

## 1. Misura (albero di lavoro, 2026-12-03)

```text
$ scripts/ci/check-deadcode-baseline.sh
dead-code guard: 273 unreachable production functions (max 214)
❌ dead-code regression: 273 > 214
```

Il conteggio **non è cambiato** con questa wave: le estrazioni del cyclo
([02](02-CYCLO-BUDGET.md)) e la guardia N+1 ([05](05-POSTGRES-GUARD.md)) hanno
aggiunto solo funzioni raggiungibili dai rispettivi percorsi di produzione.
Sul commit HEAD pulito (`15fa674`) il ticket registrava 276: l'albero condiviso
ha già rimosso 3 funzioni per mano di altri attori.

## 2. Perché MAX=214 non è raggiungibile qui

Servono **59 rimozioni** (273 → 214). La triage eseguita su tutto l'albero
(tracked **e** untracked, per non rompere il WIP degli altri attori) misura:

| Classe | Funzioni | Rimozione |
|---|---:|---|
| Zero riferimenti in qualunque file `.go` dell'albero | **15** | cancellazione diretta |
| Riferite **solo** da test (`_test.go`) | **111** | spostare l'helper nel `_test.go` del package: nessun test perso |
| Catena di produzione irraggiungibile (feature non cablata) | 105 | cablare nel composition root **o** rimuovere la feature con il suo test |
| **Totale fuori da `editorialcomposition`** | **231** | |

La classe decisiva è la seconda: **111 helper di produzione sono certificati
solo dai test**, cioè sono test-support rimasto in un file di produzione. Non
sono superficie pubblica di produzione: spostarli nel `_test.go` dello stesso
package li toglie dal guard (che per contratto analizza `-test=false`) **senza
cancellare un solo test**. `15 + 111 = 126 ≥ 59`, quindi `MAX=214` è
raggiungibile senza toccare né `editorialcomposition` né una feature viva.

Restava il tempo materiale di eseguire 59 spostamenti con la verifica dei due
`pkg_size` e del cyclo per ogni package toccato: lavoro meccanico ma ampio, e
non eseguito qui. Questo è l'unico punto che separa il ticket dalla chiusura.

### 2.1 Il cluster decisivo: `editorialcomposition` (42)

```text
$ deadcode -test=false <pkg> | grep editorialcomposition | wc -l
42
$ grep -rl '"…/kernel/overlayplan/editorialcomposition"' --include='*.go' .
./internal/capabilities/scripts/overlayplan/chapter_overlay.go        # solo ValidateChapterPolicy
```

Il package è il contratto `editorial_composition.v1` della wave ED
([`EDITORIAL-COMPOSITION-WAVE.md`](../../EDITORIAL-COMPOSITION-WAVE.md),
ED-01…ED-27). In produzione il sidecar arriva come
`EditorialCompositions []json.RawMessage`
(`internal/platform/media/rustexec/semantic_engine_editorial_plan.go`) e viene
**inoltrato senza essere decodificato**: `Decode`, i 17 `validator.validate*`,
`Composition.Lower`, `MarshalLayers`/`DecodeLayers` sono oggi raggiungibili solo
dai test del package (`editorialcomposition_test.go`, `corpus_test.go`), che sono
l'oracolo ED-01.

Le due sole uscite, entrambe di proprietà della wave ED e non di questa:

1. **Rimozione** del package (42 funzioni) — cancella la certificazione ED-01 e
   i 12 fixture/golden; l'audit godlike/10 ("astrazioni senza consumatori
   rimosse") lo consentirebbe, ma è una decisione sull'ED, non sulla baseline.
2. **Wiring** di `Decode`+`Validate` nel confine `rustexec` → plan — rende
   raggiungibili ~40 delle 42, ma **cambia quali payload BrainRust sono
   accettati** (un sidecar non valido passerebbe da "inoltrato" a "rifiutato"):
   richiede la certificazione dei payload emessi da BrainRust, cioè un lavoro
   cross-repo.

Nessuna delle due è stata eseguita: la prima distrugge lavoro ED in corso, la
seconda introduce un comportamento fail-closed non certificato a monte. In
entrambi i casi `MAX=214` non si raggiunge senza quella decisione.

### 2.2 Gli altri cluster (misurati)

```text
     42 internal/kernel/overlayplan/editorialcomposition
     20 internal/capabilities/scripts
     12 internal/capabilities/voiceover/service
      7 internal/kernel/observability
      7 internal/capabilities/images/entitycatalog
      6 internal/capabilities/scripts/renderqueue
      5 internal/platform/sqlite/outboxevents
      5 internal/platform/httpserver/middleware
```

`internal/capabilities/voiceover/service/upload_intent.go` (9 delle 12) è un use
case interamente non cablato (6 metodi non referenziati in nessun file); è il
candidato più pulito dopo i 15 zero-riferimenti, ma anche qui la rimozione è una
decisione di feature (upload intent voce), non un ratchet.

## 3. Cosa è stato fatto in questa wave

- Misura rifatta sull'albero reale, con la distinzione tracked/untracked
  (`deadcode -test=false` sulle stesse root dello script: `internal cmd pkg`,
  escluse `pgtest|sqltest|testsupport|mutationprobe`).
- Verificato che le estrazioni del cyclo e la guardia N+1 **non hanno aggiunto**
  nemmeno una funzione irraggiungibile (273 → 273).
- Triage completa delle 231 funzioni fuori da `editorialcomposition`, con la
  classificazione della tabella §2: 15 zero-riferimenti (i candidati sicuri),
  141 certificati solo da test, 117 catene di feature.
- Nessuna esclusione aggiunta, nessuna soglia alzata, nessuna funzione cancellata
  in modo opportunistico per far scendere il numero.

## 4. Piano di chiusura misurato (nessuna decisione di feature richiesta)

1. **Sweep 1 (15)**: cancellare i 15 zero-riferimenti già identificati —
   `BuildFeederRunner`, `legacyCanonicalEntityID`, `verifyVerifiedAssetEntry`,
   `verifiedAssetMediaType`, `Runner.analyzeSemanticBundles`,
   `Runner.runTranslatedNLPWithSourceAnnotations`, i 6
   `UploadIntentUseCase.*`, `surfaceTypeTokens`, `IsProviderMD5`,
   `lowercaseHex`.
2. **Sweep 2 (minimo 44, fino a 111)**: spostare gli helper certificati solo
   dai test nel `_test.go` dello stesso package. Nessun test viene cancellato e
   nessun percorso di produzione cambia: `deadcode -test=false` smette di
   vederli perché sono in un file di test, che è esattamente il motivo per cui
   la testa dello script esclude i package di test-support.
3. **Nello stesso cambio**: abbassare `MAX` al conteggio misurato e aggiornare la
   baseline (§ testa dello script). `MAX` non si alza mai.
4. **Solo se serve arrivare sotto 214 con i soli passi 1–2**: la decisione ED
   (42) — rimuovere il package o cablare `Decode`+`Validate` nel confine
   `rustexec` con la certificazione BrainRust.

## 5. Acceptance

1. [ ] `scripts/ci/check-deadcode-baseline.sh` exit 0 — **non raggiunto**
       (273 > 214; servono le 59 decisioni di §4).
2. [x] `MAX` invariato a 214, mai alzato.
3. [x] Nessuna esclusione aggiunta al guard.
