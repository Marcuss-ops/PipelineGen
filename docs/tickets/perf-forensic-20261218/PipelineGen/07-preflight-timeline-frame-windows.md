# 07 — [P0] Preflight a due gate: finestre video e griglia frame prima del render

**Stato:** PARZIALE — fixture e gate TTS/render locale implementati; ticket ancora aperto per wiring certificato, test fan-out zero-render, canary/E2E e P95. **Aggiornato:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte iniziale: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti.

## Evidenza
Report LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP e perdita 15,5 h aggregata local render; non tutto il tempo è attribuibile a questo solo codice. internal/app/wiring/localizedrender/localized_render_request.go:380–385 controlla source_out/max_duration in costruzione request. #121 e #124 già aperti: questo approfondisce #121, collega #124 per certificazione frame.
## Implementazione
1. Creare un compilatore/preflight puro comune alla validazione API, alla compilazione timeline e al localized renderer; input immutabile: revisione script, asset SHA e certificate con frame_count, timebase, fps razionale e duration video effettiva, placement source_in/out, rate, policy e cut. Evitare ricalcoli indipendenti in ms; usare frame index e razionali/tick interi, intervallo semiaperto [start,end), rounding documentato.
2. Gate 1 prima TTS: controllare finestre già note, asset mancanti, overflow, intervalli non validi, scope progetto, policy e budget; rigettare deterministicamente per scena/asset. Per durata TTS sconosciuta, dichiarare vincolo e necessita di gate 2, mai inventare durata.
3. Gate 2 dopo TTS effettivo, prima di schedulare qualunque scena: risolvere TUTTI i placement con durata misurata e revisione timeline congelata; controllare end_frame <= certified_frames, start >=0, durata richiesta/ritaglio, closed GOP e keyframe solo per copy lane; overlay deve renderizzare numero frame esatto. Se eccede, scegliere solo azioni editoriali autorizzate (split, sostituzione stock o nuova finestra valida), riscrivere piano e ripetere l'intero gate. Nessun clamp invisibile/loop.
4. Generare receipt preflight con plan SHA, source SHA, media cert, version e tabella scene; bind all'enqueue. Se source/cert/durata cambia, invalidare e ri-preflight. Tenere guardie tardive come defense in depth, classificarle come invariant violation e segnalare, non ritentarle all'infinito.
5. Restituire lista errori strutturata con scene_id, clip_id, source_in/out richiesto, frame_count reale, delta e remediation; status 422 per payload deterministico, retry separato per probe transitorio; metriche work evitato e causa.
## Accettazione
- Fixture 243 vs 244 frame, 256 vs 257, TTS più lungo, ms non allineati, rate/rounding, cache stale e asset sostituito; anche ultima scena invalida -> 0 render submit.
- E2E 90 scene valide, ripetizione deterministica plan SHA, final job senza window_past_source; test Go della libreria/prober adapter e integrazione con BrainRust #2.
- Gate locale cached target P95 <200 ms, probe esterni misurati separatamente; non promettere zero work prima di TTS. Rollback compatibile dietro shadow mode poi enforce; non rimuovere guardie runtime.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/121

## Evidenza verificata — 2026-12-18

**Libreria compilatore** (`internal/capabilities/scripts/framegate/framegate.go`, 450 righe, pura):
- `FPS{Num,Den}` razionale con `Validate`, `FrameAtMS` (round-half-up, stesso
  criterio di `FinalJobFrameAtUS`) e `DurationMS`; intervallo semiaperto `[start,end)`.
- `MediaCertificate` (AssetID, SHA256, fps razionale, `FrameCount`, durata,
  keyframe, `ClosedGOP`) con `Validate`.
- `Plan` immutabile (revisione, scope progetto, policy, budget, placements).
- `Gate1` (pre-TTS): valida finestre note, asset mancanti, intervalli, budget,
  copy lane; dichiara `Deferred/NeedGate2` per placement TTS-dipendenti non
  risolti e **non inventa mai una durata**.
- `Gate2` (post-TTS): pretende `Resolved && DurationMS>0`, ricalcola in frame
  interi, raccoglie TUTTE le violazioni (non fail-fast) con
  `scene_id/clip_id/source_in/out/requested_frames/certified_frames/delta/remediation`,
  `retryable=false`, `http_status=422`; emette `Receipt` (versione
  `framegate.receipt.v1`, plan SHA, tabella scene con sha sorgente e fps).
- `VerifyReceipt` (rafforzato oggi): oltre a versione, revisione e plan SHA,
  richiede `gate=gate2`, ricalcola Gate2 e confronta la tabella scene: un receipt
  con righe manomesse o un asset sostituito (nuovo SHA/frame count) viene
  rifiutato; nessun receipt emesso se il piano è invalido.

**Fixture di accettazione e test** (`go test ./internal/capabilities/scripts/framegate/` verde):

| Criterio ticket | Test |
|---|---|
| 243 vs 244 frame con delta | `TestWindow243Vs244FramesRejectedWithDelta` (244/243, delta 1, 422) |
| 256 vs 257 frame | `TestWindow256Vs257FramesRejected` |
| TTS più lungo dopo Gate1 | `TestGate1DefersTTSGate2ResolvesAndRejectsLongerDuration` |
| ms non allineati, rate razionale | `TestRationalFPSAndUnalignedMilliseconds` (30000/1001) |
| intervalli non validi, start negativo | `TestInvalidIntervalsAndNegativeStartAreDeterministic422` |
| finestra positiva che mappa 0 frame | `TestWindowMappingToZeroFramesIsRejected` |
| certificato incompleto | `TestInvalidCertificateIsRefusedPerScene` |
| Gate1 senza receipt / overflow noto rifiutato | `TestGate1ValidatesKnownWindowsWithoutEmittingReceipt` |
| revisione mancante / piano vuoto | `TestMissingRevisionAndEmptyPlacementsRefused` |
| cache stale, versione mutata, asset sostituito, certificato assente | `TestReceiptTamperedScenesOrWrongVersionRejected`, `TestVerifyReceiptRejectsStaleCertificateOrSource` |
| digest deterministico (ordine mappa/keyframe) | `TestPlanDigestStableAcrossCertificateOrderAndKeyframeOrder` |
| budget e asset mancante | `TestBudgetAndMissingAssetViolations`, `TestBudgetExceededProducesNoReceipt` |
| copy lane: closed GOP + keyframe di partenza | `TestCopyLaneRequiresClosedGOPAndKeyframeStart` |
| 90 scene valide, SHA ripetibile, ultima scena invalida | `TestGate2CollectsAllViolationsIncludingLastSceneAndReceiptDeterministic` |

**Residui dopo wiring locale**
- Nessun residuo locale noto per frame_count, Gate1/Gate2, barrier streaming,
  fixture Framegate, E2E deterministico a 90 scene o misura P95.
- Restano integrazione BrainRust #2 e canary Garlasco 06 sul Master/worker 51.
  L'ultimo riscontro documentato è `capabilities: []` senza
  `video_source_certification.v1`; il canary va eseguito dopo l'aggiornamento
  remoto e deve includere i 12 payload e un longform completo.

### Aggiornamento verifica locale — 2026-12-18

- Fixture Framegate: intervalli negativi/vuoti e a zero frame, certificato
  invalido, receipt stale/manomesso o con versione errata, digest stabile,
  budget senza receipt e 90 scene con ultima scena invalida.
- Regressione Ticket 15: i test usano cap-06 fisico 35 s e cap-08 fisico 15 s;
  le vecchie cifre 14,8 s e 11,6 s sono stime TTS, non durate fisiche.
- Verifiche verdi:
  `go test ./internal/capabilities/scripts/... ./internal/capabilities/script/... ./internal/app/wiring/localizedrender/... -count=1`
  e `git diff --check`.
- `make verify-agent` non è verde: `verify-no-secrets` ha segnalato due
  rilevamenti Gitleaks nella checkout locale. Il gate va risolto/triagiato
  prima della certificazione complessiva; nessun valore è riportato qui.
- Al momento di quella verifica il wiring non era ancora presente; l'aggiornamento
  successivo qui sotto registra le modifiche completate in questa sessione.

### Checklist di completamento — 2026-12-18

- [x] Fixture Framegate per finestre invalide/vuote, zero frame, certificato
  invalido, receipt stale/manomesso/versione mutata, budget e 90 scene con
  ultima scena invalida.
- [x] Gate post-TTS del percorso batch prima dell'invio dei render: i render
  vengono accodati localmente e il fan-out avviene solo se tutte le sintesi e
  validazioni terminano senza errore.
- [x] Regressioni cap-06/cap-08 corrette usando le durate fisiche 35 s/15 s,
  separandole dalle stime TTS 14,8 s/11,6 s.
- [x] Verificati `go test ./internal/capabilities/scripts/... ./internal/capabilities/script/... ./internal/app/wiring/localizedrender/... -count=1` e i package mirati.
- [x] `TestRunVoiceoverPhaseLateInvalidSceneSubmitsZeroLocalizedRenders` prova
  zero submit renderer quando fallisce l'ultima scena del batch.
- [x] Il percorso streaming sigilla la finestra stimata usando la durata TTS
  della lingua sorgente; `TestApplySceneVoiceoversUsesSourceLanguageDurationForEstimatedWindow`
  evita che il risultato dipenda dall'ordine delle lingue.
- [x] Portare `frame_count` certificato (non derivato dalla durata) nel catalogo
  e nei fatti di preflight, quindi invocare Gate1/Gate2 e vincolare il receipt
  all'enqueue.
- [x] Chiudere il barrier multi-scena anche nel percorso streaming.
- [x] E2E deterministico 90 scene, SHA deterministico e P95 cached <200 ms.
- [ ] E2E con renderer reale e integrazione BrainRust #2 sul Master remoto.
- [ ] Canary e verifica di capacità sul Master: al controllo disponibile il
  worker non esponeva `video_source_certification.v1`; nessun job live è stato
  inviato.

### Aggiornamento wiring locale — 2026-12-18

- [x] Il probe usa `ffprobe -count_frames`, preferisce `nb_read_frames` e usa
  `nb_frames` solo come conteggio dichiarato esatto; non stima mai i frame dalla
  durata. `VideoFacts.Metadata()` pubblica `video_frame_count`.
- [x] Il read model catalogo proietta SHA-256, fps razionale e frame_count nei
  fatti preflight; Gate1 compila le finestre dichiarate e rifiuta certificati
  assenti/incompleti.
- [x] Gate2 rilegge il certificato corrente prima di ogni localized enqueue,
  controlla la SHA attesa, produce e verifica il receipt, e lo include nel piano
  di localizzazione e nel fingerprint cache.
- [x] Il percorso streaming attende che tutte le scene/NLP siano validate prima
  di avviare qualsiasi render, con regressione che prova zero enqueue quando
  l'ultima scena è invalida.
- [x] P95 Gate1 cached su 90 scene: **6,937 µs** su 500 campioni in questa
  checkout; regressione con soglia <200 ms aggiunta.
- [x] E2E deterministico del compilatore su 90 scene, digest ripetibile e
  rifiuto dell'ultima scena, più test enqueue Gate2 valid/missing/zero-frame.
- [ ] BrainRust #2 e canary Master/worker 51 non completabili da questa
  checkout: l'ultimo riscontro documentato del Master è `capabilities: []` e
  manca `video_source_certification.v1`. Per chiudere il ticket, il deployment
  remoto deve esporre tale capability e poi va eseguito il canary dei 12 payload
  più un longform completo, verificando durata master, scene e MP4 pubblicato.
- Verifiche locali eseguite dopo il wiring: `go test` dei package assemblyready,
  scriptpreflight, script, scripts/framegate, scripts, localization,
  localizedrender e wiring; `git diff --check`.
- [x] `git diff --check` completato senza errori.
- [ ] `make verify-agent`: bloccato da `verify-no-secrets`/Gitleaks (2 rilevamenti
  nella checkout; il controllo non ha prodotto percorsi o valori utilizzabili
  per una triage sicura).

### Prova locale successiva

Il batch TTS trattiene gli input di rendering fino al successo dell'intera
fan-out. `TestRunVoiceoverPhaseLateInvalidSceneSubmitsZeroLocalizedRenders`
verifica che una scena invalida finale impedisca tutti i submit render. Il
percorso streaming resta per scena e non offre ancora lo stesso barrier globale.
