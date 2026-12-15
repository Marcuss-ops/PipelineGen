# Voce e pitch certificati sui byte finali

**Stato** — APERTO — i log attestano le richieste; manca la certificazione dei byte agganciati al montaggio finale
**Priorità** — P0
**Collegati** — [04 · Identità TTS verificata fino ai byte finali](../garlasco-longform-20261214/04-voce-pitch-mix.md), [11 · Riuso e verbatim](../garlasco-longform-20261214/11-riuso-e-verbatim.md), [17 · Cache master e identità TTS](../garlasco-longform-20261214/17-cache-master-identita-tts.md)

## Sintomo

L'utente sente un narratore con pitch diverso tra i video e anche dentro lo stesso video. I log riportano sempre la richiesta `it-IT-GiuseppeMultilingualNeural` e `-12Hz`. La voce degli intervistati nelle clip originali non spiega il cambio: cambia il narratore TTS.

## Cosa è già nel codice

- `internal/capabilities/voiceover/service/process_segment_fingerprint.go`: `BuildVoiceoverContentFingerprintV4` include testo (via `TextHash`), lingua, voce, identità provider, cartella, timing, policy silenzi, rate e pitch. `VoiceoverPostPolicy` include `Rate`, `Pitch` e `Silence`.
- `internal/capabilities/voiceover/service/process_voiceover_item.go`: `voiceoverSynthesisFingerprint` usa la stessa funzione e `ProcessVoiceoverItemUseCase` la espone in `VoiceoverItemResult.SynthesisFingerprint`.
- `internal/capabilities/scripts/contract/model_values.go`: `AudioReference` ha `SynthesisFingerprint`, `SynthesisRunID`, `ArtifactSHA256`, `FilePath`, `Duration`.
- `internal/capabilities/scripts/runner_phase_voiceover_phase.go`: `validateCheckpointVoiceovers` rimuove i riferimenti di checkpoint con fingerprint mancante/diverso o SHA non rileggibile; con `force_refresh` scarta i riferimenti di run precedenti.
- `internal/capabilities/scripts/audio/canonical_timeline.go`: `ValidateVoiceoverSourceIdentity` confronta fingerprint e SHA fra scena, evento del piano e file su disco.
- `internal/capabilities/audio/compiler.go`: gli eventi `TrackVoiceover`riportano `voiceover_synthesis_fingerprint` e `voiceover_artifact_sha256`.

Quindi la catena fingerprint TTS → checkpoint → piano audio → cache master esiste (in parte in modifiche locali non ancora committate).

## Lacune ancora aperte

1. `internal/capabilities/scripts/runner_phase_voiceover.go:57` salta la scena quando `scene.Voiceover[item.Lang].ID != ""`, senza guardare il profilo. Oggi è corretto solo perché `validateCheckpointVoiceovers` viene chiamato subito prima in `runner_phase_voiceover_phase.go:81`. Ogni altro chiamante di `buildVoiceoverWorkForLanguages` (coordinatore streaming, resume, test, futuri percorsi) può riusare un ID non verificato.
2. Il coordinatore streaming (`internal/capabilities/scripts/scene_ready_coordinator.go:183`) produce TTS prima della fase voiceover. Va provato che il riferimento prodotto abbia sempre fingerprint e SHA e non venga scartato/riusato per solo ID.
3. La cache del render localizzato e il manifest di consegna non sono verificati su ogni placement: serve che il manifest leghi placement → asset ID → fingerprint → voce/pitch/rate → SHA TTS → SHA master → SHA del video consegnato.
4. La causa reale del pitch anomalo nei dieci video non è localizzata sui byte. Serve il test a quattro stadi descritto sotto.
5. `force_refresh` globale è usato come riparazione, ma invalida tutte le cache (vedi ticket 08).

## Normalizzazione pitch per il canarino (15 dicembre 2026)

Per il remake richiesto è stato aggiunto un postprocess che misura il median F0 di ogni chunk italiano Giuseppe e applica Rubber Band a tempo invariato per portarlo a 163 Hz. L'output resta MP3 (`pitch-normalization-v2=it-giuseppe-f0-163hz-mp3`), così il merger dei chunk continua a ricevere il formato previsto; gli artifact precedenti vengono esclusi dalla cache. La normalizzazione copre il worker persistente e il fallback legacy.

`go build ./internal/platform/audio ./internal/capabilities/voiceover/service` è riuscito. La verifica acustica sul nuovo TTS, sul master e sulla traccia estratta dall'MP4 non è ancora avvenuta: nessun canarino nuovo è stato inviato, perché il preflight del runtime `8872fa722` non riconosce ancora il campo di autorizzazione overlap richiesto dal checkout aggiornato.

## Correzione completa

1. **Unificare la guardia di riuso.** In `runner_phase_voiceover.go`, sostituire il controllo `existing.ID != ""` con una funzione unica, ad esempio `voiceoverReferenceReusable(ctx, ref, expectedFingerprint, filePath)` che richiede: `ID != ""`, `SynthesisFingerprint == expected`, `ArtifactSHA256 != ""`, `FilePath != ""`, hash del file uguale, e (con `force_refresh`) `SynthesisRunID == runID`. Deve essere la stessa funzione usata da `validateCheckpointVoiceovers`. In alternativa, eliminare lo skip nel builder e lasciare che la pool decida il riuso tramite la guardia. Aggiungere un commento che vieti altri skip basati sul solo ID.
2. **Coprire il percorso streaming.** Aggiungere un test che materializza una scena via `scene_ready_coordinator` e poi esegue la fase voiceover: il riferimento fresco (stesso run) viene riusato; il riferimento di un run precedente con pitch diverso viene rigenerato. Se il coordinatore non scrive fingerprint e SHA nel risultato, aggiungerli nello stesso punto in cui scrive `out.Voiceover[res.lang] = res.audioRef`.
3. **Certificare il profilo nella cache TTS.** Verificare che ogni riga di cache TTS usi come chiave il fingerprint V4 e non l'ID asset. Aggiungere un test con due richieste identiche tranne `pitch` (`-12Hz` contro `-18Hz`): devono produrre fingerprint diversi, cache miss e due file distinti. Ripetere con `voice` e `rate` diversi.
4. **Esporre il profilo nel manifest di consegna.** Estendere il manifest del final job (e il report di consegna) con un blocco per placement narrato: `scene_id`, `segment_id`, `asset_id`, `provider`, `voice`, `pitch`, `rate`, `synthesis_fingerprint`, `artifact_sha256`, `duration_ms`, `plan_sha256`, `master_audio_sha256`, `final_video_sha256`. I dati provider/voce/pitch/rate derivano dal profilo risolto; fingerprint e SHA dall'`AudioReference`; gli SHA finali dai file. Non creare un secondo algoritmo di fingerprint.
5. **Verificare il master prima dell'handoff.** Già presente in `ValidateVoiceoverSourceIdentity`. Aggiungere che il manifest venga confrontato con il piano compilato e con il master audio effettivamente incluso nel final job: un placement il cui asset non compare nel piano o il cui SHA è cambiato deve fallire prima del render.
6. **Diagnosi del pitch sui quattro stadi.** Eseguire i test A–D con la stessa frase e conservare i file:
   - A: sintesi grezza del provider (output Edge TTS prima del post-processing).
   - B: audio dopo il post-processing (taglio silenzi, normalizzazione).
   - C: master audio BrainRust (mix).
   - D: traccia audio estratta dal video finale con `ffmpeg -vn`.
   Per ciascuno misurare la frequenza fondamentale media della stessa frase (es. `ffmpeg`/`librosa`/`praat`) e ascoltare i campioni. Non confrontare il pitch medio di frasi diverse. La prima divergenza indica il responsabile:

   | Divergenza fra | Componente da correggere |
   | --- | --- |
   | A e richiesta | provider TTS, bridge Edge (pitch non applicato o perso) |
   | A e B | post-processing BrainRust (resample, filtri, normalizzazione) |
   | B e C | binding, mix, resampling del master |
   | C e D | assemblaggio o mux |

   Eseguire anche i cinque test del report: cinque sintesi identiche a −12 Hz; confronto −12/−18/naturale; sintesi lunga attraverso l'epilogo (più chunk); ripresa da checkpoint con pitch diverso; confronto raw → post → master → video.
7. **Controllo del bridge.** Verificare che il payload HTTP a Edge TTS contenga `pitch` in tutti i percorsi (non solo il CLI): `scripts/bridges/edge_tts_bridge/request.py` e `server.py`. Aggiungere un test che dimostri che il valore `-12Hz` arriva al sintetizzatore per ogni chunk e per ogni richiesta lunga.
8. **Test di regressione.** Estendere `internal/capabilities/scripts/runner_checkpoint_voiceover_test.go` con: fingerprint uguale → riuso; fingerprint mancante → rigenerazione; `-18Hz` contro `-12Hz` → rigenerazione; SHA file alterato → rigenerazione; `force_refresh` → rigenerazione; streaming fresco → riuso. Eseguire `go test ./internal/capabilities/scripts/... ./internal/capabilities/voiceover/... ./internal/capabilities/audio/... -count=1`.

## Prova di chiusura

Il manifest di un canarino consegnato lega ogni placement TTS al profilo, fingerprint, SHA e durata; il confronto dei quattro stadi localizza la prima divergenza (o dimostra che non c'è); il video finale estratto contiene lo stesso audio certificato nel manifest; ascolto approvato dall'utente. Fino ad allora il ticket resta aperto. I soli log TTS non lo chiudono.

## Esito implementazione (15 dicembre 2026)

- Aggiunta la guardia unica `reusableVoiceoverReference` in `runner_phase_voiceover.go`: il riuso richiede ID, `synthesis_fingerprint`, `artifact_sha256` e `file_path`; una guardia ID-only non salta più la sintesi. `validateCheckpointVoiceovers` usa la stessa guardia.
- Test: `runner_checkpoint_voiceover_test.go` (profilo/byte diversi, legacy, force_refresh, invalidation_scope, builder senza guardia) e test `ValidateVoiceoverSourceIdentity` in `audio_timeline_test.go`; fixture aggiornate.
- Il manifest di consegna per-placement (`pipelinegen.delivery-placements.v1`) è ora generato in `contract.DeliveryPlacementManifest` e allegato ai metadata degli artefatti `script_json` e `final_video`: ogni placement narrato porta `scene_id`, `segment_id`, `asset_id`, `provider`, `voice`, `pitch`, `rate`, `synthesis_fingerprint`, `artifact_sha256`, `duration_ms`, `plan_sha256`, `master_audio_sha256`, `final_video_sha256`; i placement di render portano `placement_id`, `source_asset_id`, finestra, `render_job_id`, `render_artifact_id`, `render_sha256`. `AudioReference` porta `Provider`/`Voice`/`Pitch`/`Rate` da `voiceover.Generate`. Test: `contract/delivery_manifest_test.go`, `adapters/processor/artifacts/artifacts_persistence_delivery_manifest_test.go` (verdi).
- Residuo operativo: la diagnosi a quattro stadi del pitch (A provider, B post-processing, C master BrainRust, D audio estratto con `ffmpeg -vn`) richiede i file/output del job reale e un ascolto umano: non eseguibile in questo ambiente; resta da fare sul canary del ticket 09.
