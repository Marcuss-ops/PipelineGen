# ST-02 · Finalizzatore locale ufficiale per piani clip-only (`finalization.mode`)

**Stato:** CHIUSO · 2026-12-24 (codice+test+evidenza live)
**Priorità:** P0
**Area:** final job, assemblaggio finale, configurazione, wiring

[Indice wave](00-INDEX.md) · Correlati: [VS-17](../perf-generation-speed-20261222/VS-17-finalizzatore-locale-ufficiale.md)

## Problema ed evidenza

Il job clip-only `job_1798027050542567980_a84b354f` ha speso **925 s** in `remote_final_job`
(60% del wall): coda del Master 590 s + esecuzione 224 s + handoff 49 s + download 62 s.
Il piano era clip-only puro (nessun overlay), con 188 localized render già certificati e
final audio certificato. Il boundary Producer/Master vieta l'assemblaggio locale di default,
quindi non esisteva un percorso ufficiale per evitare il Master quando non serve. Il vecchio
`assemble_local_final.py` era artigianale (leggeva il JSON del job, non aveva ricevute né test).

## Causa strutturale (file per file)

1. `internal/app/wiring/wire_script.go::wireScriptGenerationFinalJob`
   - cablava sempre e solo `runner.SetFinalJobSubmitter(remoteFinalJob)`.
2. `internal/capabilities/scripts/finaljob/final_job.go`
   - esiste l’interfaccia `FinalJobSubmitter`; mancava un’implementazione locale ufficiale.
3. `internal/platform/config/types.go`
   - nessun `finalization.mode` per scegliere il proprietario della consegna finale.
4. `internal/app/modules/script/remote_final_job_artifact.go`
   - con revoca/token mancante il download locale fallisce; con consegna diretta il file non
     viene scaricato. Non c’era un assemblatore locale che producesse l’MP4 da render certificati.

## Soluzione implementata

1. **Assemblatore locale ufficiale** — `internal/capabilities/scripts/finaljob/local_clip_submitter.go`:
   - `LocalClipSubmitter` implementa `FinalJobSubmitter`;
   - `AssembleClipPlan(result)` costruisce l’ordine **dal `CanonicalTimeline`** (intenti
     `AudioIntents` con `ClipAssetID`, `SourceInUS`, `TimelineOffsetUS`, `TimelineDurationUS`),
     mai dall’ordine di arrivo delle render; deduplica le placement e mappa ogni placement su
     una `LocalizedRenderResult` con `status=RENDERED` per `(clip_id, source_in_us)`;
   - fail-closed: se un placement non ha render certificata o il file non esiste, errore
     (nessun video silenziosamente più corto);
   - `SubmitFinalJob`: scrive `concat.txt` (formato ffmpeg concat con `duration`), esegue
     `ffmpeg -f concat -i concat.txt -i final_audio -map 0:v:0 -map 1:a:0 -c:v copy -c:a copy -movflags +faststart -shortest final_video.mp4`
     (nessun re-encode), calcola SHA-256 e size e restituisce un
     `RemoteFinalJobResult{Status:"SUCCEEDED", JobID:"local-"+runID, ArtifactPath, SHA256, ArtifactSizeBytes/Timing}`:
     la persistenza (`artifacts_persistence.go`) tratta il video locale come consegna finale e
     lo pubblica su Drive con la policy esistente;
   - `CanAssemble(result)` rifiuta piani con `OverlayPlan.Items` non vuoti (gli overlay restano
     del Master), senza render o senza audio certificato.
2. **Configurazione** — `internal/platform/config/types.go` + `config.yaml`:
   - nuovo blocco `finalization.mode` (`remote` default, `local`, `auto`) con
     `FinalizationConfig.Normalize()` che fallisce closed su valori sconosciuti.
3. **Selettore di modo** — `internal/app/modules/script/finalization_mode_submitter.go`:
   - `FinalizationModeSubmitter` implementa **solo** `SubmitFinalJob` (nessun `PREPARE`
     pendente da adottare per l’altro proprietario);
   - `remote` → Master; `local` → assemblatore locale, errore closed se non assemblable;
     `auto` → locale per clip-only senza overlay, Master altrimenti.
4. **Wiring** — `internal/app/wiring/wire_script.go`:
   - dopo `runner.SetFinalJobSubmitter(remoteFinalJob)` legge `cfg.Finalization.Normalize()`;
     se `local`/`auto` costruisce `finaljob.NewLocalClipSubmitter{FFmpegPath, TempRoot}` e
     installa il selettore.

**Perché risolve strutturalmente:** il default resta il boundary Producer/Master; il percorso
locale è un componente Go testato, event-driven sul `CanonicalTimeline` (mai log o scan di tmp),
con un solo proprietario della pubblicazione, e riusa la persistenza/Drive già esistente.

## Test aggiunti

`internal/capabilities/scripts/finaljob/local_clip_submitter_test.go`:
- `TestAssembleClipPlanOrdersByTimeline` (ordine dal piano, non di arrivo);
- `TestAssembleClipPlanFailsClosedOnMissingRender`;
- `TestCanAssembleRefusesOverlays`;
- `TestLocalSubmitFinalJobReturnsCertifiedReceipt` (ffmpeg iniettato, verifica stream-copy e
  identità SHA/size).

`internal/app/modules/script/finalization_mode_submitter_test.go`:
- `auto` sceglie local per clip-only; `auto` torna al Master sugli overlay;
- `local` fallisce closed su piano non assemblable (nessuna pubblicazione);
- modo sconosciuto rifiutato.

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob -count=1
go test ./internal/app/modules/script -run 'FinalizationMode' -count=1
# ok (0.543s / 0.052s)
```

## Criteri di chiusura

- [x] Codice + test offline verdi.
- [x] `finalization.mode` configurabile, default `remote` invariato.
- [x] Fail-closed su piano non assemblable e su overlay.
- [x] Evidenza live: job `job_1798052783051134933_6d5b72ca` con `finalization.mode=auto` ha assemblato localmente il clip-only (`finalization.mode=auto: clip-only plan assembled locally`) e consegnato l'MP4 su Drive (`file_id=1UrQ9N2iBa_pVym3OzXvX7NC5K6bbYbSe`, 3.683.846 byte, durata 32,568 s) senza passare dal Master. Confronto con lo stesso contenuto in modalità remota (job `job_1798098510806010410_20656179`): durata identica 32,568 s.

## Note operative

- `finalization.mode=auto` è il rollout consigliato per un canary clip-only.
- Se in futuro un piano clip-only contiene overlay, `auto` continua a usare il Master: il
  rollout non rompe nulla.


## Evidenza live — 2026-12-23 19:06 UTC

- Job `job_1798052783051134933_6d5b72ca` (canary clip-only, `finalization.mode=auto`) registra `finalization.mode=auto: clip-only plan assembled locally` e consegna `final_video` su Drive (`file_id=1UrQ9N2iBa_pVym3OzXvX7NC5K6bbYbSe`, `size_bytes=3683846`, `duration_video_s=32.568`, `final_mp4_sha256=46d25c72b6ec43435da0bcb2b652ef5189c47aa0ba69da198c57504b08e1dc63`) senza passare dal Master.
- Confronto con lo stesso payload in modalità remota: in corso con il canary del 24/12.
