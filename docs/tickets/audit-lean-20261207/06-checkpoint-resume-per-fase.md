# 06 — Checkpoint/resume spenti: un fallimento tardivo rifà TTS, NLP e render

**Data:** 2026-12-07
**Priorità:** P1 (moltiplica il costo di ogni fallimento tardivo)
**Area:** `refactored/internal/capabilities/scripts/artifact_checkpoint*.go`
**Impatto:** 34 fallimenti in `PUBLISHING_DOCUMENTS` (353,6 min) hanno
ripercorso l'intera pipeline, inclusi 73 s di TTS e 171 s di NLP per run.
**Stato:** APERTO — non eseguito: richiede attivazione dei flag, estensione dei checkpoint e un test di kill in produzione.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

```
$ sqlite3 refactored/data/jobs/jobs.db.sqlite \
    "select count(*) from job_checkpoints;"
0
$ systemctl show pipelinegen -p Environment | grep -i checkpoint
# nessuna variabile
```

L'infrastruttura esiste (`kernel/script/artifact_checkpoint.go` definisce
`ArtifactCheckpointSceneText`, `Voiceover`, `OverlayPlan`, `OverlayRender`,
`LocalizedRender`, `FinalAudio`, `FinalJobPlan`, `FinalJobReceipt`), ma in
produzione non è attiva. `artifact_checkpoint_dual_write.go` implementa il
dual-write solo per `localized_render`, e i flag
`SCRIPT_ARTIFACT_CHECKPOINT_DUAL_WRITE`, `_RESUME`, `_CUTOVER` non sono
impostati.

La catena r12→r17b lo dimostra: cinque fallimenti a valle (bridge, frame
grid, manifest) hanno rifatto ogni volta testo, TTS, NLP, overlay e render.

## Causa

Il rollout dei checkpoint è rimasto a metà: c'è il codice, manca
l'attivazione e mancano i tipi per gli stage che falliscono davvero
(`SceneText`, `Voiceover`, `FinalJobPlan`, `FinalJobReceipt`). Il resume è
implementato solo per `localized_render`.

## Fix

1. **Attivare ciò che esiste** in `pipelinegen.service`:
   ```
   Environment=SCRIPT_ARTIFACT_CHECKPOINT_DUAL_WRITE=1
   Environment=SCRIPT_ARTIFACT_CHECKPOINT_RESUME=1
   ```
   Loggare all'avvio lo stato dei tre flag.
2. **Estendere il dual-write** ai tipi mancanti, con fingerprint degli
   **input** (non degli output, come l'errore v1→v2 di `localized-render`):
   - `SceneText`: hash testo + revisione;
   - `Voiceover`: hash testo + voce + prosodia + locale;
   - `FinalJobPlan`: hash piano compilato + versione;
   - `FinalJobReceipt`: id remoto + SHA artefatto.
3. **Resume per fase**: al retry, caricare l'ultimo checkpoint valido per
   unità, saltare gli stage con input hash invariato, fallire chiuso su
   checkpoint corrotto o versione sconosciuta.
4. **Retention**: i checkpoint seguono la stessa politica dei job (ticket 10).
5. **Test**: uccidere il processo in `PUBLISHING_DOCUMENTS` e verificare che
   il retry riparta dall'handoff, non dall'inizio.

## Criteri di accettazione

- `job_checkpoints` > 0 dopo una run riuscita.
- Kill in `PUBLISHING_DOCUMENTS`: il retry arriva all'handoff in < 60 s,
  senza nuove chiamate TTS/NLP (verificabile dai contatori).
- Nessuna regressione sul percorso normale (overhead < 2%).

## Verifica

- `SELECT kind, count(*) FROM job_checkpoints GROUP BY 1;`
- Confronto `run_operation_observations` tra primo tentativo e retry: le
  operazioni `tts/synthesize` e `nlp/extract` non devono ricomparire.
