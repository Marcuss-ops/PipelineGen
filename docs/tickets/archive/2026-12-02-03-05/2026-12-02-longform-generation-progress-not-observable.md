# Longform generation reports little progress during long model stages

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — heartbeat con substage, stato, scena completata e retry.
**Evidenza:** `go test ./internal/capabilities/scripts/ -run StageHeartbeat -count=1` → 3 PASS; campi in `internal/capabilities/scripts/runner_stage_heartbeat.go:78`.

**Type:** job observability / generation latency  
**Observed:** 2026-12-02  
**Job:** `job_1796225111209202702_c8b72662`

## Problem

The 4,000-word Gratteri longform job remained at 5% for about twelve minutes
while `generate_scene_text` ran. Heartbeats showed that the worker was alive,
but progress stayed at 5% across scene generation, editorial enrichment, and
semantic search. The job later reached render and succeeded, so the percentage
did not communicate the real progress or long-running substage clearly.

## Acceptance criteria

- Long model stages expose their active substage and elapsed time in job status.
- Progress advances by completed scenes or completed substeps, rather than
  staying at a single percentage for the entire generation stage.
- A long-running stage distinguishes an active heartbeat from a stalled
  operation and reports the relevant timeout or retry state.

## Stato implementazione

Gli heartbeat pubblicano ora `active_substage`, `heartbeat_state`,
`heartbeat_at`, i secondi trascorsi nello stage e nell'operazione,
`completed_scenes`/`total_scenes` e lo stato retry (`retry_attempt`,
`max_retries`, `retry_state`). La generazione streaming avanza il progresso a
ogni scena emessa; il percorso batch aggiorna il progresso al termine del
gruppo generato. Non esiste un timeout per-stage configurato, quindi non viene
inventato: lo stato di timeout resta vuoto finché una sorgente reale non esiste,
mentre il budget di retry della run è ora visibile.
