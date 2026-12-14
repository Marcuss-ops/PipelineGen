# Durata del file AAC pulito nel piano audio

**Stato** — PARZIALE — contratto e fixture verdi; job analogo non misurato  
**Priorità** — P0

## Evidenza

Impronta r6 richiede 24.051 ms su un file misurato a 23.961 ms, con tolleranza di 40 ms. Archiviazione r9 e Pedali r15 mostrano lo stesso errore con scarti rispettivi di 51 e 41 ms. Impronta r8 e Archiviazione r8 hanno anche un errore separato di edit map, con ultimo intervallo a 34.248.000 µs rispetto a 34.247.999 µs.

Sul worktree corrente `go test ./internal/app/modules/voiceover/... -count=1` fallisce in `TestUseCaseAudioAdapterHashesAndMeasuresCleanedFile`. La patch locale invoca `Probe` una volta e il test ne attende zero quando è disponibile l’edit map. La soluzione va collaudata insieme al contratto di misura del file codificato.

## Correzione

1. Nel [post-processore TTS](../../../internal/app/modules/voiceover/adapters_voiceover_tts.go) usare la mappa per il remapping dei cue e il file finale codificato per la durata riproducibile. Conservare digest, durata e provenance dello stesso file. Se possibile far restituire la misura all’executor che produce il file, evitando un processo aggiuntivo.
2. Per l’edit map usare una base temporale comune. Se resta un arrotondamento terminale di un microsecondo, normalizzarlo solo sul bordo finale con una regola compatibile con il tipo di edit. Validare durata, ordine, intervalli e timestamp remappati. Gli overrun interni o maggiori restano errori espliciti.
3. Prima di `render_audio_plan` verificare che ogni evento stia entro il media misurato. Versionare la firma audio-post per escludere metadati vecchi incompatibili. Ispezionare la patch locale che sonda il file pulito e tocca l’ultimo edit, preservando le modifiche già in corso.
4. Classificare uno scarto di bounds come errore del contratto audio, con ID scena e misure, affinché il job possa riprendere con l’artefatto corretto.

## Verifica eseguita (2026-12-14)

Il worktree ora esegue sempre un solo `Probe` del file codificato nel post-processore TTS; la mappa resta per il remapping dei cue e per la validazione. Il test `TestUseCaseAudioAdapterHashesAndMeasuresCleanedFile` è stato allineato al contratto (attende una sonda e la durata del file) e non è stato indebolito: `go test ./internal/app/modules/voiceover/... -count=1` verde.

Fixture nuove in `adapters_voiceover_tts_test.go`:

- `TestUseCaseAudioAdapterUsesTheEncodedDurationOverTheEditMap` — scarti reali di 90 (Impronta r6), 51 (Archiviazione r9) e 41 ms (Pedali r15): vince la durata del file.
- `TestUseCaseAudioAdapterNormalizesATerminalRoundingMicrosecond` — ultimo edit a +1 µs normalizzato sul solo bordo finale.
- `TestUseCaseAudioAdapterRejectsAnEditBeyondTheSourceDuration` — scarto interno maggiore → errore del contratto audio.
- `TestUseCaseAudioAdapterIsDeterministicOnRepeat` — seconda esecuzione con stessa durata e stesso digest.

`make verify-agent` è verde sul worktree (foundation, static, componenti script e voiceover).

Restano da eseguire: job analogo a Impronta r6 con misura di costo e correttezza del post-processing, e le verifiche end-to-end su un piano reale.

## Prova di chiusura

Fixture con scarti reali di 41, 51 e 90 ms, edit finale +1 µs, edit interno fuori range e seconda run da cache. Validare che cue, durata registrata e file AAC coincidano nei limiti del contratto. Eseguire un job analogo a Impronta r6 e misurare costo e correttezza del post-processing.
