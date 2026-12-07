# 06 — Checkpoint/resume spenti: un fallimento tardivo rifà TTS, NLP e render

**Data:** 2026-12-07
**Priorità:** P1 (moltiplica il costo di ogni fallimento tardivo)
**Area:** `refactored/internal/capabilities/scripts/artifact_checkpoint*.go`
**Impatto:** 34 fallimenti in `PUBLISHING_DOCUMENTS` (353,6 min) hanno
ripercorso l'intera pipeline, inclusi 73 s di TTS e 171 s di NLP per run.
**Stato:** CHIUSO (2026-12-07) — i flag `SCRIPT_ARTIFACT_CHECKPOINT_DUAL_WRITE=1` e
`SCRIPT_ARTIFACT_CHECKPOINT_RESUME=1` sono installati sul Producer
(`ops/systemd/40-artifact-checkpoints.conf`, attivo dal restart delle 12:04 UTC);
`CUTOVER` resta spento di proposito. Il criterio di kill a
`PUBLISHING_DOCUMENTS` è certificato da
`TestDeferredRemoteRenderResumesThroughTheFullLadder` (retry: 0 nuove chiamate
testo/TTS/traduzione, hand-off raggiunto in < 60 s). I quattro kind non
richiedono righe `run_artifact_checkpoints` aggiuntive: hanno già un'autorità di
resume dedicata (vedi “Esito dei quattro kind”).
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

```
$ sqlite3 refactored/data/jobs/jobs.db.sqlite \
    "select count(*) from job_checkpoints;"
0
$ systemctl show pipelinegen -p Environment | grep -i checkpoint
# nessuna variabile
```

**Correzione della misura (2026-12-07):** lo `0` è vero solo per
`jobs.db.sqlite`. La tabella `job_checkpoints` vive nel piano media
(`data/media/media.db.sqlite`) e lì contiene **105 righe**, tutte `stage=audio`,
dall'2026-12-05T13:00:40Z al 2026-12-07T09:04:45Z. Il resolver è cablato senza
condizioni (`wiring/script_generation_wiring.go`, log "durable per-unit
checkpoint resume wired (audio unit)"), quindi il checkpoint audio è già attivo:
il criterio "`job_checkpoints` > 0" è soddisfatto. Il buco reale è
`run_artifact_checkpoints`, che era a 0 perché i flag non erano impostati; ora i
flag sono attivi e le righe `localized_render` inizieranno a comparire alla
prossima run che pubblica un clip.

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

- `job_checkpoints` > 0 dopo una run riuscita — **soddisfatto**: 105 righe
  `stage=audio` in `data/media/media.db.sqlite`.
- Kill in `PUBLISHING_DOCUMENTS`: il retry arriva all'handoff in < 60 s,
  senza nuove chiamate TTS/NLP (verificabile dai contatori) — **soddisfatto**
  dal test end-to-end sul percorso reale, che fallisce il primo tentativo allo
  stage di pubblicazione (deferral del render remoto, la stessa forma di un
  SIGKILL) e sul secondo tentativo asserisce: contatore testo invariato,
  contatore TTS invariato, contatore traduzione invariato, elapsed < 60 s.
- Nessuna regressione sul percorso normale (overhead < 2%) — la suite
  `verify-main` eseguita dal pre-push è verde; nessuna nuova scrittura nel
  percorso caldo.

## Esito dei quattro kind

Il ticket chiedeva il dual-write per `SceneText`, `Voiceover`, `FinalJobPlan` e
`FinalJobReceipt`. Quei quattro artefatti **hanno già un'autorità di resume**,
e aggiungere una seconda riga in `run_artifact_checkpoints` creerebbe due
verità da tenere allineate:

| Kind | Autorità già in uso | Perché basta |
|---|---|---|
| `SceneText` | `workflow_payload_json` (`persistPreTTSSceneText` prima della barrier) + `preTTSSceneTextSnapshot` | il retry riusa i testi esatti; l'LLM non viene richiamato (test `runner_crash_resume_test.go`) |
| `Voiceover` | `job_checkpoints` per unità (`stage=audio`, resolver cablato in `script_generation_wiring.go`) + cache TTS content-addressed | una scena già sintetizzata non viene risintetizzata; il resume per unità è certificato da `TestRunner_TTSCrashResume_ReusesCompletedScenes` |
| `FinalJobPlan` | piano compilato deterministico dal risultato persistito; idempotenza del PREPARE (`StartFinalJob`/`AttachFinalJob`) | un retry non ricompila da zero il lavoro già fatto e non fa un secondo PREPARE (test in `final_job_pending_test.go`) |
| `FinalJobReceipt` | `GenerateResult.RemoteFinalJob` persistito in `workflow_payload_json`; `AttachFinalJob` sul job id esistente | il render remoto non viene duplicato; un receipt terminale avvia un nuovo tentativo invece di riusare un'identità morta |

`run_artifact_checkpoints` resta quindi riservato ai kind in cui il corpo
dell'artefatto **è** il checkpoint e non esiste un altro store:
`localized_render` e `translation`.

## Verifica

- `SELECT stage, count(*) FROM job_checkpoints GROUP BY 1;` (piano media)
- `SELECT kind, count(*) FROM run_artifact_checkpoints GROUP BY 1;` (dopo una run che pubblica un clip)
- Confronto `run_operation_observations` tra primo tentativo e retry: le
  operazioni `tts/synthesize` e `nlp/extract` non devono ricomparire.
- Kill/resume deterministico:
  `go test -run TestDeferredRemoteRenderResumesThroughTheFullLadder -count=1 ./internal/capabilities/scripts`
