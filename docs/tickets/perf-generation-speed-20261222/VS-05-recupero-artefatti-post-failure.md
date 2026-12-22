# VS-05 · Recupero artefatti certificati dopo failure

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/localization/render_reuse.go`, `internal/capabilities/scripts/runner_retry.go`, `internal/capabilities/scripts/runner_localized_render.go`, `internal/capabilities/scripts/jobs/failure_class.go`, CP wave
**Evidenza:** Fredo 01 ha renderizzato 118 clip e poi è fallito per traduttore Argos assente; 73 ulteriori render di quel tentativo risultano già prodotti nel tentativo riuscito (16m 57s). I fallimenti del 10:58/11:03/11:10 sono costati ~36 minuti effettivi.

[Indice della wave](00-INDEX.md) · Correlati: [VS-04](VS-04-cache-persistente-cross-run.md), [VS-13](VS-13-preflight-transcript-subtitle-translator.md), [CP-02](../clip-persistence-20261222/02-P0-resume-consegna-senza-riestrazione.md)

## Problema ed evidenza verificata

Quando un job fallisce dopo aver certificato molte clip, il lavoro GPU rimane negli artefatti (ObjectStore + cache) ma il tentativo successivo spesso lo ripete. Il caso più grave dell'audit è il job terminato alle 11:41: 118 clip renderizzate, poi `texttracks.EnsureTranslatedSubtitleTrack: local Argos translator unavailable` su una clip dell'intro. Il 73% circa del lavoro è stato rifatto.

Il repository ha già i mattoni: `render_reuse.go` memorizza l'artefatto dopo la certificazione dei byte, e la wave CP preserva le certificazioni sugli upsert. Manca una politica esplicita di **recupero nel retry** e una prova che il retry non riesegua la GPU.

## Soluzione passo per passo

1. **Separare il ciclo di vita dell'artefatto dal ciclo di vita del job**:
   - il `Store` della cache va chiamato subito dopo la certificazione SHA/avcC del singolo render, non in `onJobSucceeded`;
   - aggiungere test: job FAILED con 50 render certificati → 50 record di cache presenti e verificabili.
2. **Aggiungere un `resumeFromCache` all'inizio del retry**:
   - leggere il piano del tentativo fallito (deve essere lo stesso piano o una revisione con varianti equivalenti);
   - per ogni variante, fare lookup VS-04 e verificare SHA/ASS/avcC/finestra;
   - segnare l'unità come `Reused` nel progresso SG-41 (VS-06), non come `Completed`: l'operatore deve vedere la differenza;
   - inviare a RenderingGen solo i MISS.
3. **Non recuperare ciecamente da un job con piano diverso**: se la revisione del payload è cambiata (VS-24), il confronto va fatto sulla chiave visiva, non sul run. Un cambiamento di testo ASS produce chiave diversa → render nuovo legittimo.
4. **Classificare la causa del fallimento prima del retry** ( usa `jobs/failure_class.go` e la wave JF):
   - capability mancante (Argos, font, transcript) → `FailureDeterministic`/`FailureCapability`: niente retry finché la capability non è ripristinata (VS-13);
   - errore transiente del provider → retry normale;
   - mix di unità già certificate e mancanti → retry ibrido con cache hit, senza aspettare che tutto il piano sia rifatto.
5. **Persistire la ricevuta di recupero** nel DB del job:
   - `recovered_artifacts` con fingerprint, SHA, provenienza (run fallito), esito verifica;
   - la ricevuta serve a VS-19 per dimostrare che il video finale usa byte certificati, non ricostruiti.
6. **Riconciliare i job falliti storici**: fare un replay offline dei job di Fredo 01 e dei quattro fallimenti delle 10:58–11:14; contare quanti byte potevano essere recuperati e quanto tempo GPU si risparmiava. Salvare il report in `ops/jobs/goal_batch_20261221/REPORT_recovery_fredo_01.md`.
7. **Verificare l'interazione con la cancellazione remota**: un job annullato non deve cancellare i record di cache (oggi il watcher fa `cancel` manuale, VS-17). Aggiungere test che un cancel a metà job lasci intatti gli artefatti certificati.

## Test da aggiungere

- `render_reuse_failure_test.go`: renderer certifica 3 clip, poi il job fallisce per errore typed; ripetizione con stessa chiave → 3 hit, 0 chiamate GPU.
- `runner_retry_cached_test.go`: errore deterministico → `attempts=1`, zero enqueue dopo il fallimento; errore transiente → retry solo dei MISS.
- `artifact_receipt_test.go`: la ricevuta di recupero contiene SHA, fingerprint e run di origine.
- Integrazione: replay del piano Fredo 01 v4 con cache pre-populata dal tentativo fallito.

```bash
cd refactored
go test ./internal/capabilities/localization -run 'RenderReuse|Recovery' -count=1
go test ./internal/capabilities/scripts -run 'Retry|Recovery' -count=1
go test ./internal/capabilities/scripts/jobs -run 'FailureClass' -count=1
```

## Criteri di chiusura

- [ ] Store della cache avviene per singolo artefatto certificato, non a job riuscito.
- [ ] Replay Fredo 01: 0 render per gli artefatti già certificati; conteggio `Reused` coerente.
- [ ] Errori di capability non generano retry GPU.
- [ ] Cancel job non elimina artefatti certificati.
- [ ] Ricevuta di recupero persistita e consultabile.

## Non fare

- Non recuperare da un job il cui SHA sorgente o ASS differisce: il recupero è per byte identici, non per "clip simile".
- Non usare il recupero per aggirare un fallimento di capability: prima VS-13 certifica che il traduttore e i font ci sono.
- Non confondere questo ticket con CP-02 (checkpoint di estrazione): qui parliamo di artefatti video renderizzati.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `recovery_after_failure_test.go` prova che un artefatto certificato di un job fallito è riutilizzato da un job con identità diversa senza chiamare il renderer.

**Verifica eseguita:** `go test ./internal/capabilities/localization -run RecoveryAfterFailedJob -count=1` → OK.

**Resta per la chiusura:** Replay di un Fredo fallito con ricevuta di recupero persistita e zero GPU spesi sulle varianti già certificate.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Replay di un Fredo fallito con ricevuta di recupero persistita e zero GPU spesi sulle varianti già certificate.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
