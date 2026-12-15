# Final job audio: invalidare la proiezione scene prima della compilazione

**Priorità:** P0  
**Stato:** fix applicato e test unitario mirato verde; binario da ricostruire e canarino da ripetere  
**Riferimenti:** `internal/capabilities/scripts/finaljob/final_job_source.go`, `runner_phase_audio.go`, [ticket 03](03-mix-audio-e-alternanza.md), [ticket 09](09-canarino-certificazione.md)

## Sintomo riprodotto

Il canarino `job_1797328215886705538_a64217ad` ha completato 50/50 render scene e la fase di sintesi ha riutilizzato 19/19 voiceover dal cache con profilo del payload. In `COMPILING_AUDIO` è fallito con:

```text
compile canonical audio plan failed: scene intro-clip-01 clip audio asset is missing
```

La scena intro è una fixed media con `audio_mode=original_clip`. Il renderer locale aveva già materializzato/renderizzato le clip; era il piano audio canonicale che non vedeva il path fisico audio della clip.

## Causa

`FinalJobAudioInput` copia e riscrive `Scenes` (execution mode, audio intents, post-segmenti), ma conservava `GenerateResult.ResolvedScenes` dalla proiezione precedente. La preparazione clip audio applica poi i path verificati alle scene della copia detached. Quando il compilatore invoca `ResolvedScenesFor`, la presenza della proiezione preesistente la rende autorevole e impedisce di ricostruire i `ClipAudioPaths` dai scene aggiornati. Il compilatore quindi incontra l'intent protetto `AudioClip` dell'intro senza un path e fallisce correttamente.

Questo spiega perché i log `audio prefetch complete` non bastavano a dimostrare che il master finale potesse risolvere i byte: il materiale era stato prefetched, ma una proiezione stale nascondeva la posizione alla compilazione.

## Correzione

In `FinalJobAudioInput`, subito dopo la riscrittura delle scene, azzerare `result.ResolvedScenes`. La successiva compilazione risolve la proiezione dalla lista `Scenes` corrente, dopo che il `ClipAudioSnapshot` è stato applicato. Non introdurre un secondo resolver o una cache: il compilatore canonico resta l'unico owner della proiezione audio.

Il test `TestFinalJobAudioInputDropsStaleResolvedSceneProjection` crea un input con una scena fixed media e un `ResolvedScene` deliberatamente obsoleto e verifica che l'audio projection scarti quest'ultimo mantenendo la scena.

## Verifica eseguita

- [x] Il test mirato passa: `go test ./internal/capabilities/scripts/finaljob -run TestFinalJobAudioInputDropsStaleResolvedSceneProjection -count=1`.
- [x] La regressione end-to-end del compilatore passa con fixed `original_clip` e path audio materializzato: `TestFinalJobAudioInputRecompilesFixedClipAudioPath`.
- [x] Suite completa `go test ./internal/capabilities/scripts/...` verde, incluso finaljob/audio/runner.
- [x] Suite coinvolte preflight, localization, kernel script, SQLite scripts e admin Drive verde.
- [x] La correzione è applicata nel repository.
- [x] Test di regressione `TestFinalJobAudioInputRecompilesFixedClipAudioPath` in `internal/capabilities/scripts/final_job_audio_projection_test.go` verde: la scena fixed `original_clip` ritrova il path fisico dopo la proiezione e la compilazione canonica produce l'asset atteso.
- [ ] Ricostruire e installare il binario PipelineGen aggiornato; verificare `/ready` e la revisione dichiarata.
- [ ] Rilanciare soltanto Ep.01 con idempotency key nuova; non avviare gli altri nove.
- [ ] Verificare nel piano il clip audio protetto dell'intro, gli altri placement originali, la continuità stock dell'epilogo e le misure/fingerprint/SHA del TTS.
- [ ] Consegnare il file su Drive, misurare durate reali, estrarre l'audio muxato e confrontare gli hash; ascolto umano del canarino richiesto prima di chiudere i ticket audio.

## Piano di recupero dopo un nuovo errore

1. Leggere `stage`, `scene_id` e asset mancante dall'errore; non cambiare i clip ID per mascherare un path non propagato.
2. Confermare nel payload che intro/cutaway siano `no_voiceover=true` e `original_clip`, e nel checkpoint che il `ClipAudioSnapshot` contenga il path e la durata fisica.
3. Se la scena compare in `ResolvedScenes` con path vuoto, verificare che nessun wrapper successivo a `FinalJobAudioInput` ripristini la vecchia proiezione.
4. Ripetere il test unitario e quello di integrazione sul compilatore canonico prima del prossimo invio.
