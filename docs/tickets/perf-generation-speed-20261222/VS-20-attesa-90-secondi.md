# VS-20 · Eliminazione attesa artificiale dei 90 secondi

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `scripts/watch_local_job.py` (scratch fuori repo), `finalization/` outbox event, `runner_stage_heartbeat.go`
**Evidenza:** `elif time.time() - handoff_at >= 90: break`. Su Sauce 01: ultimo render 13:17:41, piano segmenti 13:17:58, inventario asset 13:18:20, audio pronto 13:20:05, download 13:20:13, MP4 13:20:27, cancel 13:21:32. 3m51s totali, di cui 90 s di attesa fissa.

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-18](VS-18-piano-finale-strutturato.md)

## Problema ed evidenza verificata

Il watcher dorme 90 secondi dopo l'handoff per "dare tempo" al final job remoto di produrre l'inventario degli asset nei log. È una pausa cieca: se il piano è pronto in 17 secondi (come Sauce 01), l'operatore aspetta 73 secondi inutili; se il piano non è pronto, 90 secondi non bastano e il watcher cerca un inventario parziale.

La causa è l'assenza di un evento strutturato: il watcher non ha un modo per sapere che il piano è pronto.

## Soluzione passo per passo

1. **Sostituire il polling temporale con `FINAL_PLAN_READY` (VS-18)**: il consumatore resta in attesa dell'evento con contesto e deadline, non di `time.time() - handoff_at >= 90`.
2. **Mantenere un timeout reale**, non una pausa: `deadline = handoff_at + budget_configurato` con errore esplicito `FINAL_PLAN_TIMEOUT` se scade. Il budget va nella config (per esempio 180 s), non hardcoded.
3. **Distinguere tre stati dell'handoff**:
   - `WAITING_FINAL_PLAN` — evento non arrivato;
   - `FINALIZING` — evento ricevuto, finalizzatore locale al lavoro;
   - `DELIVERING` / `DELIVERED` — ricevuta VS-19.
   Ogni stato ha un timestamp nel progresso del job.
4. **Eliminare la lettura `journalctl` da questo points**: con l'evento non serve più controllare periodicamente i log per vedere se l'inventario è comparso. L'unico uso legittimo dei log resta il debug, non il controllo di flusso.
5. **Verificare la sovrapposizione con VS-17**: la fine del render e l'inizio dell'assemblaggio devono potersi sovrapporre: appena l'ultimo segmento è certificato e il piano è sealed, si parte. Non aspettare il cancel del job remoto.
6. **Misurare il nuovo timeline** su un canary e aggiornare la tabella dei 13:17–13:21: target: assemblaggio iniziato entro pochi secondi dal piano pronto, cancel sparito.
7. **Modalità legacy**: se `finalization.mode=remote`, il vecchio watcher può restare con la sua attesa, ma deve loggare `legacy_90s_wait=true`: così le misure future non confondono le due modalità.

## Test da aggiungere

- `finalization_wait_test.go`: evento emesso a T+17 s → consumatore parte a T+17 s, non a T+90 s.
- `finalization_timeout_test.go`: evento assente → errore typed `FINAL_PLAN_TIMEOUT` e job non chiuso falsamente.
- `legacy_flag_test.go`: modalità remote conserva il comportamento e lo dichiara.

```bash
cd refactored
go test ./internal/capabilities/finalization -run 'Wait|Timeout|Event' -count=1
grep -n 'handoff_at' /home/pierone/.gemini/antigravity-cli/brain/e712683d-1b88-4f87-8bd2-30cca275b64d/scratch/watch_local_job.py
```

## Criteri di chiusura

- [ ] Nessun `>= 90` nel percorso locale.
- [ ] Timeout configurabile e typed.
- [ ] Canary con tempi misurati e riduzione della coda di 73+ secondi.
- [ ] Stati dell'handoff visibili nel progresso del job.

## Non fare

- Non sostituire i 90 secondi con 30: resta una pausa cieca.
- Non far partire l'assemblaggio prima che il piano sia sealed: si rischia di usare un inventario incompleto.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `WaitForFinalPlan` event-driven con `ErrFinalPlanTimeout` tipizzato e isolamento per run in `event_wait.go`.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** Nessun `time.sleep(90)` nel percorso di chiusura: il runs termina all’evento o con timeout tipizzato, mai per polling cieco.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Nessun `time.sleep(90)` nel percorso di chiusura: il runs termina all’evento o con timeout tipizzato, mai per polling cieco.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.

**Aggiornamento 22/12 16:40 UTC:** grep su `internal/capabilities/finalization`, `scripts/` e `ops/tools/` → 0 occorrenze di `time.Sleep(90)`, `sleep(90)` o `sleep 90`; `ErrFinalPlanTimeout` e `WaitForFinalPlan` sono presenti in `event_wait.go` con test `TestWaitForFinalPlanIgnoresOtherRunsAndTimesOut` → PASS. La parte offline è completa; resta solo il canary con tempi misurati.

**Canary 19:50 UTC:** job `job_1797966384286149173_4350216e` sul deploy `c3d320e6e`: render completato dal worker entro 19:07:38Z, ma attesa del final job senza receipt per ~43 minuti e poi cancellazione operativa. Nessun timing breakdown utilizzabile: la riduzione della coda non è misurata, quindi il ticket resta bloccato.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
