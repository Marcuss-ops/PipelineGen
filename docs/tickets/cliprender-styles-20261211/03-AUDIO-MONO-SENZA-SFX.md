# 03 — Audio mono senza SFX artificiale

**Stato:** RISOLTO nel codice (2026-12-11)
**Priorità:** P0

## Problema

La sorgente della clip demo era mono. Il contratto di output richiede AAC
48 kHz **stereo**, e il gate di settle falliva con `channels 1 != 2`. L'unico
punto di preparazione audio era il mix SFX: per far passare un render senza
effetti sonori si aggiungeva un cue fittizio da 250 ms. Un effetto sonoro
diventava obbligatorio per una clip che non lo voleva.

## Soluzione

`worker_audio.go` aggiunge una fase di preparazione dedicata:

1. `probeSourceAudio` legge il primo stream audio
   (`codec_name`, `sample_rate`, `channels`);
2. `audioCompatible` confronta con il contratto risolto;
3. se incompatibile, `normalizeSourceAudio` ricodifica **solo l'audio**
   (`-c:v copy`), alla codec/rate/channel del contratto;
4. il derivato viene hashato e caricato nell'object store, come il mix SFX;
5. il piano nomina i byte normalizzati.

Se la sorgente non ha audio e il contratto ne richiede uno, il job fallisce
subito con un messaggio azionabile ("source has no audio stream but the output
contract requires…"), non a fine render.

## Perché non è più necessario il SFX

`preparePlan` esegue la normalizzazione quando **non** ci sono cue SFX. Se ci
sono cue, il mix (`mixSoundEffects`) produce già `aformat=…stereo`, 48 kHz:
normalizzare prima sarebbe una seconda codifica audio inutile.

## Casi coperti

| Sorgente | Comportamento |
|---|---|
| AAC 48 kHz stereo | nessun lavoro (`copy`) |
| AAC mono | ricodifica audio → stereo |
| codec diverso | ricodifica audio |
| sample rate diverso | resampling nell'unica ricodifica |
| con SFX | il mix SFX fa la conversione, un solo pass audio |
| senza audio | errore esplicito, nessun silenzio inventato |

## File

- `internal/capabilities/cliprender/worker_audio.go` (nuovo)
- `internal/capabilities/cliprender/async_worker.go` (ordine: trim → audio → SFX)

## Verifica

```bash
go test ./internal/capabilities/cliprender/... -count=1
go build ./...
```

## Residuo

Nessun test di integrazione con un file mono reale in questa wave: il probe
viene saltato per i path sintetici usati dai test. Per chiudere completamente:

1. generare in test un MP4 mono con FFmpeg (`-ac 1`);
2. chiamare `ensureCompatibleSourceAudio` con un contratto stereo;
3. verificare con `ffprobe` che l'output sia `aac/48000/2` e che
   `source.SHA256` sia cambiato.

Il test richiede FFmpeg nel runner; i test esistenti del pacchetto non lo
presuppongono, quindi va marcato `testing.Short()`-skip.
