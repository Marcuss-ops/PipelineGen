# VS-25 · Verifica deploy SG-41 e contatori varianti

**Stato:** BLOCCATO — ticket di verifica, deploy non avvenuto
**Priorità:** P2
**Area:** `internal/capabilities/scripts/runner_stage_heartbeat.go`, `scene_ready_coordinator.go`, `runner_localized_render.go`, `/health`, `/metrics`
**Evidenza:** il job Sauce 02 mostrava `RUNNING 85 render 58/5` e avanzamento fermo all'85%. Il commit `3dc96533b` (22/12 13:23:03 UTC) ha già migrato il denominatore; il servizio campionato era stato avviato alle 07:58 UTC, quindi emitteva ancora il vecchio formato.

[Indice della wave](00-INDEX.md) · Correlato: [SG-41](../script-generate-20261220/41-render-progress-denominator.md), [VS-06](VS-06-telemetria-cache-miss.md)

## Problema ed evidenza verificata

`render 58/5` non è un denominatore reale: 5 era il numero di clip fixed dell'intro, non le unità GPU dell'intero job. L'audit raccomanda di **non aprire un nuovo intervento duplicato**: la migrazione strutturale è già in `3dc96533b` e i test `TestSG41*` sono verdi.

Quello che resta è una verifica operativa: il codice corretto è distribuito? I numeri mostrati riflettono le varianti o solo i placement?

## Soluzione passo per passo

1. **Verificare lo SHA distribuito**: leggere `/health` di PipelineGen e confrontare con `3dc96533b` (e successivi). Se il binario attivo è precedente, il ticket resta APERTO: non c'è nulla da fixare nel codice.
2. **Riavviare in finestra dedicata**, non durante un job (regola della wave). Dopo il restart, controllare che il log di startup riporti il nuovo SHA e che `/health` mostri `git_dirty=false`.
3. **Osservare un job reale** con almeno 100 placement e confermare il nuovo formato:
   ```text
   render N/M (cache R, fail F)
   ```
   con `N+R+F <= M` in ogni snapshot. Nessun `render 58/5`.
4. **Verificare i quattro contatori strutturati** in `/api/jobs/{id}`: `completed`, `reused`, `failed`, `total`. `reused` deve essere >0 quando VS-04 è attivo: se resta 0 per tutti i job, la cache non sta venendo usata e il problema è VS-06, non SG-41.
5. **Aggiungere la distinzione richiesta dall'audit** solo se non già coperta da VS-06: `video placements` / `render richiesti` / `varianti uniche` / `cache persistente` / `in flight` / `render GPU necessari`. VS-06 possiede già la specifica: qui basta verificare che i campi arrivino all'API. Non aprire una seconda implementazione.
6. **Controllare l'ETA**: con la migrazione, ETA non deve più bloccarsi all'85% per un denominatore errato. Registrare tre snapshot consecutivi con ETA decrescente.
7. **Chiudere il ticket con la prova**: SHA distribuito, job ID e tre snapshot di progresso. Se il comportamento vecchio persiste con lo SHA nuovo, riaprire **SG-41** con la nuova evidenza, non creare un VS-25bis.

## Test da aggiungere

Nessun test di refactoring: questo ticket verifica solo il deploy. I test di regressione sono già in `TestSG41*` (vedi SG-41). Aggiungere semmai un controllo operativo che confronta lo SHA di `/health` con `3dc96533b` e asserisce assenza della stringa `render N/5` nei progressi del job canary.

## Comandi

```bash
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/health" | jq '.git_sha, .build_time, .started_at'
cd refactored
go test ./internal/capabilities/scripts/... -run 'SG41|RenderProgress' -count=1
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/<job_id>" | jq '.progress'
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/metrics" | grep -E 'localized_render_reuse_total|render_progress'
```

## Criteri di chiusura

- [ ] SHA distribuito ≥ `3dc96533b`.
- [ ] Job reale con progresso coerente e senza `N/5`.
- [ ] Contatori `reused`/`failed` distinti e coerenti.
- [ ] ETA non congelato.
- [ ] Nessun duplicato di SG-41 introdotto.

## Non fare

- Non riscrivere `renderProgress()` o `writeRenderProgress()`: la logica è già oggetto di migrazione completata.
- Non confondere "0 cache hit" con "contatore rotto": può significare che VS-01/VS-04 non sono ancora distribuiti.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Procedura di verifica descritta nel ticket e riportata in `GOAL.md`; nessun intervento su SG-41.

**Verifica eseguita:** `curl -sS "$VELOX_BASE_URL/health" | jq .git_commit` → `77ee35eeb` (build 2026-12-21T18:54:59Z)..

**Resta per la chiusura:** Distribuire ≥ `3dc96533b`, confermare `/health` e osservare un job reale con `Completed/Reused/Failed/Total` invece di `render N/5`.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** BLOCCATO — ticket di verifica, deploy non avvenuto — **non chiuso**.

**Manca per la chiusura:** Distribuire ≥ `3dc96533b`, confermare `/health` e osservare un job reale con `Completed/Reused/Failed/Total` invece di `render N/5`.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
