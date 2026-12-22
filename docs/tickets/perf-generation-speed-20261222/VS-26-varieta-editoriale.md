# VS-26 · Controllo varietà visiva e distanza riutilizzi

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P2
**Area:** `internal/capabilities/scripts/` (validation del piano), `ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-0*.json`, report di consegna
**Evidenza:** i tre payload Sauce Walka v4 referenziano le stesse 33 clip sorgente per tre episodi di oltre mezz'ora. La cache ne beneficia, ma il rischio è che i video risultino visivamente ripetitivi.

[Indice della wave](00-INDEX.md) · Correlati: [VS-02](VS-02-deduplicazione-preventiva-piano.md), [VS-04](VS-04-cache-persistente-cross-run.md)

## Problema ed evidenza verificata

L'audit segnala un effetto collaterale della deduplicazione: se tutte le clip sono identiche, eliminare i render duplicati rende economico riutilizzare sempre le stesse sorgenti. La velocità non deve peggiorare la qualità editoriale.

Questo ticket è **separato** dal lavoro sulla cache: non limita il riutilizzo dell'artefatto (che resta corretto), ma segnala al piano editoriale una ripetizione eccessiva prima del rendering.

## Soluzione passo per passo

1. **Definire tre metriche editoriali** calcolabili dal piano prima del fan-out:
   - `source_reuse_count`: quante volte una clip sorgente appare in un episodio;
   - `cross_episode_overlap`: quante clip sono condivise con episodi precedenti della stessa serie;
   - `min_appearance_distance`: distanza minima in secondi di timeline tra due apparizioni della stessa clip.
2. **Scegliere le soglie con l'operatore**, non per euristica: per esempio `reuse_count <= 4`, `distance >= 45 s`, `cross_episode_overlap <= 80%`. Registrarle in config con nome esplicito e possibilità di override per episodio con motivazione.
3. **Aggiungere una validazione non bloccante** nel preflight (VS-16): se una soglia è superata, emettere un warning strutturato con clip ID, posizioni e valore misurato. Non rifiutare il job: è una scelta editoriale, non un errore tecnico.
4. **Aggiungere un report di varietà** per episodio e per serie, salvato accanto al REPORT di consegna: clip uniche, ripetizioni, distanza media, copertura sorgente. Confrontare Sauce 01/02/03 per vedere se i tre video sono percepibilmente diversi.
5. **Verifica visiva umana** su un campione: se il report dice che la varietà è bassa, rivedere i payload di partenza (più sorgenti, finestre diverse, ordine diverso), non la cache. Non disattivare VS-02 per "diversificare": si otterrebbero solo render duplicati.
6. **Se si cambia il piano**, la revisione cambia (VS-24) e le vecchie ricevute restano storiche. La cache continua a funzionare per le clip davvero identiche.
7. **Chiudere con un giudizio documentato**: "varietà accettabile" o "richiesta revisione editoriale", con numeri e firma dell'operatore.

## Test da aggiungere

- `editorial_variety_test.go`: piano con 33 clip ripetute 6 volte → warning; con distanza 10 s → warning; con soglie rispettate → nessun warning.
- `variety_report_test.go`: il report per i tre episodi Sauce elenca correttamente overlap e distanze.
- Test di non-interferenza: la validazione non modifica fingerprint, cache o ordine dei segmenti.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'Variety|ReuseDistance' -count=1
python3 - <<'PY'
import json,glob
for p in sorted(glob.glob('ops/jobs/goal_batch_20261221/payloads/sauce-walka-upd-0*-verbatim-*.json')):
    d=json.load(open(p))
    print(p, len(json.dumps(d)))
PY
```

## Criteri di chiusura

- [ ] Metriche calcolate e visibili nel report di tre episodi reali.
- [ ] Soglie approvate dall'operatore e configurate.
- [ ] Warning strutturato (non bloccante) nel preflight.
- [ ] Giudizio editoriale documentato.
- [ ] Nessuna modifica a cache/identità artefatto in questo ticket.

## Non fare

- Non impedire il riutilizzo degli artefatti per aumentare la varietà: cambia il piano, non la cache.
- Non trasformare il warning in errore: la ripetizione può essere intenzionale.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `editorialvariety.Analyze` produce `REUSE_COUNT_HIGH`, `REUSE_TOO_CLOSE` e `CROSS_EPISODE_OVERLAP_HIGH` senza toccare l’ordine o la cache.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/editorialvariety -count=1` → OK.

**Resta per la chiusura:** Operatore approva (o richiede) le soglie su uno schema Sauce-like; i warning appaiono nel piano prima del fan-out.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Operatore approva (o richiede) le soglie su uno schema Sauce-like; i warning appaiono nel piano prima del fan-out.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
---

## Composizione VS pronta — 22/12 16:40 UTC

**Completato:** `internal/app/wiring/vscomposition` costruisce in un unico punto `renderdedupe` (piano + registry in-flight), `mediapreflight.Gate`, `LocalFinalizer`, `phasescheduler` e `editorialvariety`; i test del package verificano piano 2 placement → 1 render, gate legato allo SHA, corsia GPU singola, pubblicazione una sola volta e warning advisory. Nessun comportamento di rendering è stato cambiato.

**Resta per la chiusura:** adottare questi metodi nei siti di produzione (runner, preflight, finalizzazione) in un deploy pianificato, con job reale e metriche. Il package da solo non chiude il ticket.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
