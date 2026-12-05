# `max_concurrent_script_generations` non è cablato

**Status:** CLOSED (2026-12-05, verifica rieseguita)
**Priority:** P2 (leva che un operatore userebbe per errore su una coda reale)
**Area:** Configurazione / capacità worker
**Observed:** 2026-12-05
**Job:** `job_1796407248770154433_50d9bded` (Albano story, 559 s in coda)

## Evidenza

- `Concurrency.MaxConcurrentScriptGenerations` è dichiarato in
  `internal/platform/config/types.go` (env `VELOX_CONCURRENT_SCRIPT_GENERATIONS`,
  default 2) ed è presente in `config.example.yaml` e
  `config.production.example.yaml`.
- `grep -rn "MaxConcurrentScriptGenerations" --include='*.go'` trova **solo** la
  dichiarazione: nessun consumer nel wiring, nel worker runtime o nei capability.
- Il job Albano è rimasto `job queued` dalle 18:00:48 alle 18:10:07 (**559 s**)
  mentre girava la trilogia: due job `script.generate` in volo.

## Causa

La concorrenza reale dei job di script ha due owner diversi, nessuno dei quali è
questa chiave:

1. **Quanti job `script.generate` in parallelo** — `WorkerProfile.MaxParallel` in
   `internal/app/workerruntime/profiles.go`: `creator` = 1, `content` = 2 (con
   `TypeScriptGenerate` in entrambi). È il motivo dei 559 s: il profilo era
   saturo, non un limite di LLM.
2. **Quante chiamate di scena in parallelo dentro un run** —
   `scripts.script_generation_concurrency` (default 3), applicato in
   `internal/app/wiring/script_generation_wiring.go`
   (`SetSegmentConcurrency` + `Engine.SetGenerationGate`).

## Fix (aggiornato: la chiave è stata ritirata, non solo documentata)

La prima stesura proponeva di lasciare la chiave documentandola come inerte.
Nel frattempo il tree ha fatto la scelta più forte, coerente con la regola
"mai rappresentare una leva assente come un no-op silenzioso": **il campo è
stato rimosso** e la configurazione che lo usa viene **rifiutata fail-closed**
al boot, sia da file sia da env.

- `internal/platform/config/config.go` — blocco `retiredScriptConcurrency`:
  un YAML con `concurrency.max_concurrent_script_generations` fallisce con
  `sets retired concurrency.max_concurrent_script_generations (no consumer)`,
  e `VELOX_CONCURRENT_SCRIPT_GENERATIONS` fallisce con lo stesso messaggio;
  il messaggio nomina i due owner reali (`MaxParallel` del profilo worker e
  `scripts.script_generation_concurrency`).
- `internal/platform/config/types.go` — il campo non esiste più nella config
  tipizzata (niente più "default 2" fantasma).
- `config.example.yaml` / `config.production.example.yaml` — il blocco
  `concurrency` contiene un commento che spiega il ritiro al posto della chiave.

## Perché il ritiro fail-closed e non la rimozione silenziosa

Una chiave ignorata in silenzio è il difetto originale: l'operatore la alza e
non succede nulla. Rifiutarla al boot rende l'errore immediato e dice dove
guardare. La compatibilità è mantenuta dove serve davvero — i file esistenti
vengono corretti una volta sola, con un messaggio che spiega cosa usare.

## Leva corretta (per il ticket 05/A-B)

Se si vuole ridurre l'attesa in coda: alzare `MaxParallel` del profilo `content`
(2 → 3) e misurare RAM + `work_ms` per scena, perché con 3 job in volo il tempo
per scena passa da 3,6 s a 10,2 s (confronto `cf48e287` vs `aea3a68d`): il
guadagno di coda può essere annullato dal degrado per scena. Il numero da
guardare prima e dopo è `operation_elapsed_seconds` dell'operazione
`generate_scene_text` diviso il numero di scene.

## Esito della chiusura (2026-12-05)

**Verifica rieseguita** (il ticket originale non citava un comando; questo è il
criterio ora misurabile):

```text
$ go test ./internal/platform/config/ -run RetiredScriptGenerationConcurrency -count=1 -v
--- PASS: TestConfigLoaderRejectsRetiredScriptGenerationConcurrency (0.01s)
          yaml / environment / default config still loads
--- PASS: TestConfigExamples_DoNotExposeRetiredScriptGenerationConcurrency (0.00s)
ok  github.com/Marcuss-ops/PipelineGen/internal/platform/config
```

I due owner reali restano quelli documentati: `MaxParallel` in
`internal/app/workerruntime/profiles.go` (`creator` = 1, `content` = 2) e
`scripts.script_generation_concurrency` (default 3).
