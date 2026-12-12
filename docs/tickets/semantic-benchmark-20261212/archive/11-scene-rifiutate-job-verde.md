
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 11 — Scene rifiutate dal motore diventano un job verde

**Stato:** CHIUSO
**Priorità:** P0 (un motore non configurato produce un video senza entità e senza immagini, dichiarato riuscito)
**Componente:** `internal/platform/media/rustexec/` (adapter), `internal/capabilities/scripts/runner_*` (gate), `internal/capabilities/script/handler_preflight.go` (probe)
**Riferimento:** `refactored` @ `059cb69aa`, BrainRust @ `5b3b3b0`

## 1. Sintomo

BrainRust non fallisce quando l'estrattore rifiuta una scena: la converte in una scena
`rejected` con contenuto vuoto. Il contratto è esplicito nel codice del motore:

```rust
// BrainRust/semantic-engine/src/lib.rs:113
/// Extractor refusals become a `rejected` scene rather than failing the script.
```

PipelineGen però non legge mai quello stato. Nel codice Go non di test non esiste un
consumatore di `status == "rejected"` per le scene del manifest:

```bash
grep -rn '"rejected"' --include=*.go internal | grep -v _test | head
# solo diritti/licenze/qualità immagini — nessuna scena semantica
```

Effetto: con il modello ONNX assente (incidente delle 547 scene) il job finisce
`SUCCEEDED` con zero entità, zero query e zero immagini. Il difetto è invisibile nel
risultato e visibile solo se qualcuno apre il manifest.

## 2. Evidenza

1. Motore: `rejected_scene()` (`lib.rs:127`) restituisce un manifest con `status:
   "rejected"`, `entities: []`, `identities` vuote, `reason`.
2. Runner Go: nessuna soglia, nessun conteggio, nessun errore.
3. Il corpus: `run-brainrust.sh` è l'unico punto che controlla `status == "valid"` — e lo
   fa **fuori** dalla pipeline, in un runner di test.
4. Test negativo immediato (eseguibile senza server):

```bash
cd /tmp
mv /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/bin/semantic-engine{,.bak}
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
./bin/pipelinegen --help >/dev/null   # il job parte comunque: nessun guard
mv bin/semantic-engine{.bak,}
```

## 3. Causa

La scelta "una scena rifiutata non ferma lo script" è ragionevole **per una scena**. Non
è ragionevole per **tutte** le scene: il contratto non distingue un rifiuto locale (testo
strano) da un guasto globale (modello, versione, permessi). Manca la soglia.

## 4. Soluzione, per filo e per segno

### Passo A — esporre il conteggio nell'adapter

1. In `internal/platform/media/rustexec/` aggiungere al bundle:
   `RejectedScenes []{SceneID, Reason}` e `SceneCount int`.
2. Il campo viene popolato leggendo `manifest.scenes[].status` e `reason`. Nessun nuovo
   parsing: il dato è già nel manifest.
3. Test: manifest con 3 scene di cui 1 rejected → `len(RejectedScenes) == 1` con la
   `reason` esatta.

### Passo B — gate nel runner, prima di entità e immagini

1. Nuova funzione `assertSemanticSceneHealth(bundle, policy)` in
   `internal/capabilities/scripts/` chiamata subito dopo l'estrazione semantica.
2. Regola di default:
   - **tutte** le scene rifiutate → errore tipizzato `SEMANTIC_ALL_SCENES_REJECTED`, job
     `FAILED`, con la prima `reason` nel messaggio;
   - più del 50% rifiutate → errore `SEMANTIC_MASS_REJECTION` (configurabile);
   - 1..50% → warning `SEMANTIC_PARTIAL_REJECTION` e conteggio nel risultato;
   - 0 → niente.
3. Le soglie vivono in `config.yaml` (`semantic.rejection.max_ratio`, default `0.5`) con
   override per payload. Il default non deve nascondere il caso storico.
4. Il gate deve essere **fail-closed**: un bundle senza il campo `status` (contratto
   vecchio) è un errore di contratto, non un via libera.

### Passo C — probe nel preflight

Il preflight di un payload semantico deve dimostrare che il motore risponde su un testo
minimo, prima del submit:

1. `/api/script/preflight` esegue una richiesta `analyze_script` su una fixture di ~20
   parole (una sola scena, multi-lingua o lingua del payload) con timeout 5 s.
2. Esiti:
   - `ok` + `status=valid` → `engine_probe: "ok"`;
   - `ok` + `status=rejected` → errore `SEMANTIC_ENGINE_REJECTS_FIXTURE`;
   - errore di processo/versione → errore `SEMANTIC_ENGINE_UNAVAILABLE`.
3. Il probe non deve usare il testo del job (nessun costo TTS, nessun download) e non deve
   essere cachato più di 60 s.
4. Il risultato entra in `report.verified` come gli altri lettori: un probe non eseguito
   è `unverified`, non verde.

### Passo D — contatori e diagnosi

Aggiungere al risultato del job e a `/metrics`:

```
semantic_scenes_total
semantic_scenes_rejected{reason}
semantic_rejection_ratio
```

La contact sheet (ticket 10) deve mostrare le scene rifiutate con la loro `reason`, così
un video "bello" ma vuoto si spiega in un colpo d'occhio.

### Passo E — test di regressione

1. `TestSemanticAllScenesRejectedFailsJob`: engine finto che risponde `rejected` su tutte
   le scene → errore `SEMANTIC_ALL_SCENES_REJECTED`, nessun asset materializzato.
2. `TestSemanticPartialRejectionWarnsAndContinues`: 1/4 rifiutata → warning e conteggio.
3. `TestSemanticBundleWithoutStatusFailsClosed`.
4. `TestPreflightProbeRejectsEngineThatRejectsItsOwnFixture`.
5. Il caso storico: un manifest con 547 scene `rejected` deve produrre un job fallito, non
   547 analisi vuote.

## 5. Criteri di accettazione

1. Nessun job può arrivare a `SUCCEEDED` con tutte le scene rifiutate.
2. Il preflight di un payload semantico dichiara `engine_probe` e fallisce se il motore
   rifiuta la fixture.
3. Il caso del corpus con motore sano resta verde (12/12).

## 6. Non obiettivi

- Non rendere fatale un singolo rifiuto: il testo può contenere una scena illeggibile.
- Non dedurre il guasto da "zero entità": un testo senza persone è legittimo (caso 12).
  Il segnale è `status`, non il conteggio.

## 7. Dipendenze

- Ticket 09 (scorer) per misurare i casi positivi; questo ticket protegge dal falso verde.
- Ticket 01 per il preflight: il probe va nello stesso report.

## Stato di avanzamento

- `ScriptSemanticResult.RejectedScenes` + `SemanticSceneRejection`, popolati e ordinati in `validateSemanticSceneOutcome`; il runner logga un warning sui rifiuti parziali.
- `scriptpreflight/semantic_probe.go` + porta `SemanticEngineProbe` (`handler_preflight_semantic.go`), wiring in `wire_script.go`, campo `semantic_engine` nel report di preflight.
- Test verdi: `-run 'SemanticProbe|ProbeText'` e `rustexec -run Rejection`.
