# 09 — [P0] SFX sincronizzati e audio sorgente corto/assente (PipelineGen #148)

**Commit:** PipelineGen `9c6ee83a7`.

**Stato:** RISOLTO lato codice e test audio (misure ffmpeg reali); certificazione
render combinato su GPU nel ticket 10.
**Area:** `internal/capabilities/cliprender/{request_specs.go,sound_effect.go,
request_validate.go,worker_sound_effect.go}`.

## Sintomo
1. Con audio sorgente più corto del video, il mix `amix duration=first` chiudeva
   la traccia alla fine dell'audio: gli SFX posizionati verso la fine (es.
   2.6–2.9 s su clip 3 s) venivano troncati o persi.
2. Su una sorgente senza stream audio il filtro `[0:a]` falliva e il render SFX
   non riusciva.
3. Gli SFX non erano collegati al light leak: il foley restava al secondo 0
   invece di cadere sull'inizio della transizione (es. 7.1 s con leak 900 ms su
   clip 8 s).

## Causa radice
`worker_sound_effect.go:mixSoundEffectsAudioOnly`:
- assumeva `[0:a]` esistente;
- `amix=inputs=N:duration=first` con input base non paddato alla durata clip;
- solo `-t durata` in uscita, senza `apad/atrim` della base.
`request_specs.go`/`sound_effect.go`: nessun campo di ancoraggio al light leak;
la risoluzione dello start era solo `spec.AtMS`.

## Regole del payload SFX (invariate)
- fino a 8 cue per clip (`MaxClipSoundEffects=8`);
- durata cue ≤ 300 ms (`MaxSoundEffectMS`), default 300;
- gain in [-60, 0] dB;
- uscita audio AAC stereo 48 kHz su traccia separata `audio-with-sfx.m4a`
  (video copiato, nessuna ricodifica video);
- `asset_id` vuoto → pick deterministico dalla libreria indicizzata SFX.

## Fix completo (implementato)
1. **Anchor SFX** (`SoundEffectSpec.Anchor`):
   - `""`/`clip_start`: origine = inizio clip (storico);
   - `light_leak_start`: origine = primo frame del light leak
     (`durationMS - leak.DurationMS`); `at_ms` è un offset da tale origine;
   - auto-sync: se `anchor` è omesso, `at_ms == 0` e la richiesta dichiara un
     light leak, l'origine diventa `light_leak_start` (il foley cade sulla
     transizione);
   - validazione al confine richiesta: anchor sconosciuto rifiutato;
     `light_leak_start` senza `light_leak` rifiutato;
   - `SoundEffectStartMS(spec, durationMS, leak)` in `sound_effect.go`;
     usato da `resolveSoundEffects`; la finestra risolta
     `start..start+durata` deve stare nella durata clip;
   - l'anchor entra nel fingerprint/plan seal via `AudioSpec` e `PlanSoundEffect`.
2. **Pad audio corto**: base
   `[0:a]aresample=48000,aformat=fltp/stereo,apad=whole_dur=DUR,atrim=0:DUR,asetpts=N/SR/TB[base]`;
   mix `amix=inputs=N:duration=longest:normalize=0,atrim=0:DUR,asetpts=N/SR/TB,alimiter=limit=0.95`;
   uscita `-t DUR`.
3. **Sorgente senza audio**: `sourceHasAudioStream` con ffprobe; se assente,
   bed silenzioso `anullsrc=r=48000:cl=stereo,atrim=0:DUR,asetpts=N/SR/TB[base]`
   (nessun errore, gli SFX suonano).
4. **Test** (`sound_effect_sync_padding_test.go`, + esistenti):
   - `TestSoundEffectAnchorResolvesToLightLeakStart` (auto 7100 ms, offset
     +50, clip_start esplicito 0, nessun leak 0, errore senza leak);
   - `TestSoundEffectAnchorValidationAtRequestBoundary`;
   - `TestMixPadsShortSourceAudioToClipDuration` (video 3 s, audio 1 s, cue a
     2.6 s → durata ≈3.0 s e cue udibile > -20 dBFS nel finale);
   - `TestMixOnVideoOnlySourceSynthesizesAudioBed` (video muto 3 s, cue a
     2.6 s → AAC 48 kHz ~3 s, cue udibile, silenzio prima del cue);
   - `TestSoundEffectAudibleAgainstBaseline` (cue +15 dB sopra il bed, nessun
     clipping, audio fuori finestra invariato ±3 dB);
   - `TestMixSoundEffectsProducesAudio` (audio-only master, AAC 48 kHz, no
     video), `TestCompileSealsSoundEffects`.

## Residui e passi per chiudere
1. **Certificazione combinata**: render reale con light leak 900 ms + SFX a
   7.1 s + sottotitoli + font custom; verificare sul file finale:
   - durata audio == durata video (±40 ms AAC priming);
   - picco nella finestra leak-start..+300 ms > bed di almeno 15 dB;
   - stream audio AAC 48 kHz stereo; video copiato (stesso bitstream);
   - traccia `audio-with-sfx.m4a` separata consegnata.
2. **SFX asset senza stream audio**: oggi un asset SFX indicizzato malformato
   farebbe fallire ffmpeg con errore chiaro; aggiungere validazione in
   ingestione della libreria SFX (ffprobe audio presente, durata ≤300 ms).
3. **Sorgente audio più lungo del video**: il trim a DUR taglia il bed come
   previsto; testarlo in certificazione insieme al caso corto.

## Comandi di verifica
```bash
cd refactored
go test ./internal/capabilities/cliprender/ -run "SoundEffect|Mix" -v
```
