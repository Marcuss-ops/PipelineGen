# VS-18 · Piano finale strutturato e vincolato al run

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go`, `final_job_compiled_plan_assets.go`, `final_job_payload_envelope.go`, `internal/kernel/jobs/` (tipi CompiledPlanV2), `runner_stage_heartbeat.go`
**Evidenza:** il watcher ricostruisce gli asset da righe `final_job producer asset index=...` e prende l'ultimo blocco `index=0`; la selezione non è legata al run ID. L'ordine dell'inventario non è una garanzia dell'ordine della timeline.

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-19](VS-19-consegna-drive-ricevuta.md), [VS-21](VS-21-download-concorrente-asset.md), [VS-23](VS-23-scheduler-longform-sovrapposizione.md)

## Problema ed evidenza verificata

Nel watcher reale:

```python
asset_lines = [l for l in jl.splitlines() if "final_job producer asset index=" in l]
last_zero = max((i for i, l in enumerate(asset_lines) if "index=0 " in l), default=-1)
asset_lines = asset_lines[last_zero:]
```

Se partono più video in parallelo (VS-23), l'ultimo blocco `index=0` può appartenere a un altro job. Lo stesso vale per la scoperta dell'audio con scansione globale della tmp dir. Inoltre `index` è un indice di inventario: non garantisce l'ordine editoriale dei segmenti.

Il repository ha già il tipo giusto: `FinalJobCompiledPlan = kerneljob.CompiledPlanV2` con `PlanSegment`, `PlanAsset`, audio, timelineDurationUS e identity (`finalJobTimelineIdentity`). Manca un evento che lo pubblichi e un consumatore ufficiale.

## Soluzione passo per passo

1. **Definire l'evento `FINAL_PLAN_READY`** come struttura tipizzata, non come log:
   ```json
   {
     "event": "FINAL_PLAN_READY",
     "run_id": "...",
     "job_id": "...",
     "revision": 3,
     "plan_sha256": "...",
     "timeline_duration_us": 2100000000,
     "audio": {"asset_id":"...","sha256":"...","duration_us":...},
     "segments": [
       {"index":0,"asset_id":"...","sha256":"...","in_us":...,"out_us":...,
        "start_frame":...,"end_frame":...,"role":"..."}
     ]
   }
   ```
   Ogni segmento include i frame di ingresso/uscita già calcolati in `final_job_compiled_plan_physical.go`.
2. **Emettere l'evento una sola volta**, dopo `finalJobSealCompiledPlan` e dopo la certificazione degli asset (`final_job_clip_assets.go`), nello stesso punto in cui viene scritto il payload del final job. L'evento va nell'outbox del job e in un file per run under `ops/jobs/<batch>/.../final-plan/<run_id>.json`; non in un log globale.
3. **Vincolare ogni lettura al run ID**: il consumatore (VS-17) riceve `run_id` e rifiuta un evento con run diverso. Aggiungere test con due eventi sovrapposti: il consumer prende solo il proprio.
4. **Ordinare i segmenti per `index` del piano, non per ordine di completamento GPU**: il piano è compilato prima del fan-out e immutable. VS-02 garantisce che il fan-out non riordini i placement.
5. **Includere la destinazione Drive e le regole di verifica** nello stesso evento (VS-17): in questo modo il finalizzatore non deve dedurre nulla da journal o cartelle.
6. **Rendere l'evento idempotente**: lo stesso `(run_id, revision, plan_sha256)` può essere letto più volte (retry del watcher) senza duplicare publish. La ricevuta usa la stessa chiave.
7. **Rimuovere gradualmente la dipendenza dal watcher**: prima fare convivere evento e log per un job, confrontando gli asset ricostruiti; poi disattivare il parsing del log. Il confronto va salvato nel ticket come prova.
8. **Esporre l'evento anche via API** `/api/jobs/{id}/final-plan`: il watcher e gli operatori possono leggerlo senza filesystem condiviso. Utile quando il processo di finalizzazione gira su un'altra macchina.
9. **Variante cross-lane**: se il piano contiene overlay window e segmenti base, l'evento deve contenere il piano composito già unito (`finalJobComposePlanSegments`), non le due liste separate: è li che l'ordine editoriale può perdersi.

## Test da aggiungere

- `final_plan_event_test.go`: evento emesso con lo SHA del piano sealed; due run diversi non si contaminano.
- `final_plan_order_test.go`: segmenti completati in ordine casuale → evento ordinato per index.
- `final_plan_idempotency_test.go`: due letture → una sola ricevuta di consegna.
- `watcher_parity_test.go`: confronto fra inventario ricostruito dai log e piano strutturato su un job reale → stesso insieme di asset.

```bash
cd refactored
go test ./internal/capabilities/scripts/finaljob -run 'CompiledPlan|Payload|Segment' -count=1
go test ./internal/capabilities/scripts -run 'FinalPlan|Event' -count=1
```

## Criteri di chiusura

- [ ] `FINAL_PLAN_READY` emesso e persistito per job reale.
- [ ] Nessun parsing journalctl nel percorso ufficiale.
- [ ] Evento vincolato a run/revision; test su due job sovrapposti.
- [ ] Ordine segmenti uguale alla timeline compilata.
- [ ] Parità inventario log vs piano documentata.

## Non fare

- Non usare l'ordine di download o di completamento come ordine editoriale.
- Non mettere l'evento solo su stdout: deve essere persistito e rileggibile.
- Non includere credenziali o URL firmati nell'evento: solo asset ID e SHA.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `FINAL_PLAN_READY` strutturato con hash piano, binding run/job, segmenti ordinati e validazione in `final_plan_event.go`.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** Evento emesso dal runner con 185/33 segmenti nell’ordine editoriale e nessun evento di un altro run accettato.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Evento emesso dal runner con 185/33 segmenti nell’ordine editoriale e nessun evento di un altro run accettato.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
