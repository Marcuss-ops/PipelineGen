# Mix audio e alternanza narratore/clip originali

**Stato** — APERTO — la policy `voiceover_only` esiste e protegge le clip `no_voiceover`; manca la verifica end-to-end dell'alternanza e della separazione dei layer
**Priorità** — P0
**Collegati** — [02 · Audio originale senza asset nel piano canonico](../garlasco-longform-20261214/02-binding-audio-clip.md), [16 · Piano di lavoro e criteri di accettazione](../garlasco-longform-20261214/16-piano-di-lavoro-e-accettazione.md)

## Sintomo

Il montaggio alterna raccordi narrati e clip originali, ma il mix non garantisce che il narratore e il parlato originale non si sovrappongano involontariamente. Si sentono due voci insieme o il narratore copre la clip.

## Cosa è già nel codice

- `internal/kernel/audio/mix_policy.go`: `MixVoiceoverOnly` (alias wire `voiceover_only`) e `MixVoiceoverWithDuckedClip`.
- `internal/capabilities/audio/compiler.go`: `applyMixPolicy` con `MixVoiceoverOnly` chiama `removeUnprotectedClipEvents`; gli eventi con `ProtectedOriginalAudio` o `StockOriginalAudio` sopravvivono, gli altri eventi clip vengono rimossi. `removeEmptyTracks` elimina la traccia clip vuota.
- `internal/capabilities/scripts/builder.go`: con `mix_policy=voiceover_only` la selezione implicita della BGM viene saltata; una `background_music` esplicita resta ammessa.
- `internal/capabilities/scripts/runner_scene_materialization.go` e `workunits/scene_fixed_sections.go`: i segmenti `no_voiceover` diventano fixed media e producono audio originale protetto.
- `payloadcheck.go`: `CLIP_SEGMENT_VOICEOVER_UNDECLARED` rifiuta un segmento con `clip_ids` senza dichiarare `no_voiceover`, `target_words` o `source_text`. `cmd/payloadlint -mode=compilation`: `COMPILATION_NO_CUTAWAY` e `COMPILATION_CUTAWAY_WITHOUT_CLIP`.
- `docs/operations/script-generate-payload-schema.md` documenta `voiceover_only` con preservazione dell'audio originale per le scene `no_voiceover`.

Quindi non serve inventare una nuova mix policy. Serve imporre e verificare l'uso corretto.

## Timeline desiderata

| Tipo di scena | TTS | Audio originale |
| --- | --- | --- |
| Intro (fixed `no_voiceover`) | No | Sì |
| Raccordo narrato | Giuseppe −12 Hz | No |
| Clip integrale (`no_voiceover: true`) | No | Sì |
| Epilogo | Giuseppe −12 Hz | No |

Regola: nessun intervallo con voce TTS e parlato originale non marcato come protetto/autorizzato si sovrappone. Il parlato originale compare solo dove il payload lo dichiara (`no_voiceover`, clip stock, intro fixed).

## Correzione completa

1. **Imporre la policy nel payload della serie.** Nei payload Garlasco impostare `mix_policy: "voiceover_only"` (alias di `MixVoiceoverOnly`). Verificare che l'ingress builder non lo sovrascriva (test esistenti `builder_bgm_mix_policy_test.go`). Aggiungere in `payloadcheck` un errore `MIX_POLICY_REQUIRED` per i payload con `no_voiceover` + narrazione TTS se `mix_policy` manca, per evitare il default `voiceover_with_ducked_clip` che lascia l'audio clip sotto il narratore.
2. **Alternanza strutturale, non affidarsi solo alla policy.** Nel generatore/payload i segmenti del corpo devono alternare raccordo narrato breve (25–45 parole) e clip `no_voiceover: true` con `clip_ids`. Aggiungere un controllo di sequenza (preflight o validator del piano): ogni clip `no_voiceover` ha audio protetto; nessun segmento narrato contiene `clip_ids` con audio non protetto; nessun segmento `no_voiceover` è vuoto di `clip_ids`.
3. **Verifica della separazione nel piano compilato.** Aggiungere in `internal/capabilities/scripts/audio` una funzione `ValidateAudioLayerSeparation(plan)` accanto a `ValidateVoiceoverSourceIdentity`:
   - costruire gli intervalli degli eventi `TrackVoiceover` e degli eventi `TrackClipAudio` (con flag `ProtectedOriginalAudio`/`StockOriginalAudio`);
   - se un intervallo VO si sovrappone a un evento clip NON protetto e la policy non lo consente esplicitamente (`MixVoiceoverWithDuckedClip`), restituire errore con ID evento, tempo, durata;
   - con `voiceover_only`, verificare che gli eventi clip presenti siano solo protetti e che la traccia clip esista solo se ci sono eventi protetti;
   - verificare che ogni scena fixed `no_voiceover` abbia il proprio evento audio originale nella timeline (durata > 0) e nessun evento VO.
   Chiamarla nello stesso punto in cui oggi si valida `ValidateVoiceoverSourceIdentity`, prima del render e della cache master.
4. **Verifica del file finale.** Nel canarino estrarre l'audio dal video con `ffmpeg -i final.mp4 -vn -acodec pcm_s16le audio.wav` e controllare:
   - i segmenti `no_voiceover` contengono segnale audio originale (misurare RMS/energia e ascoltare);
   - i raccordi e l'epilogo contengono la voce TTS e non il parlato della clip;
   - le giunzioni non hanno overlap: controllare nel piano che la fine di un segmento coincida con l'inizio del successivo e che il file abbia la stessa durata del piano.
   Registrare i tempi di ogni segmento nel manifest.
5. **Test.** Aggiungere test in `internal/capabilities/scripts/audio` per: piano con VO e clip protetta → passa e la clip resta; piano con VO e clip non protetta sotto `voiceover_only` → evento rimosso e validazione passa; piano con VO e clip non protetta non rimossa → `ValidateAudioLayerSeparation` fallisce; scena `no_voiceover` senza evento audio → errore. Aggiungere test payloadcheck per `MIX_POLICY_REQUIRED`. Eseguire `go test ./internal/capabilities/audio/... ./internal/capabilities/scripts/audio/... ./internal/capabilities/scripts/payloadcheck/... -count=1`.
6. **Non confondere questo con il pitch.** Questo ticket elimina le sovrapposizioni. Non dimostra la voce corretta: per quella serve il ticket 01 con confronto dei byte.

## Prova di chiusura

Canarino con almeno due raccordi e due clip originali: nel piano compilato nessuna sovrapposizione non autorizzata; nel file finale ascolto in cui il narratore parla solo nei raccordi e nell'epilogo, l'originale solo nelle clip; nessun calo o doppia voce alle giunzioni; manifest con i tempi. Ripetere con una clip muta: deve esistere una policy esplicita (silenzio) e non deve produrre voce TTS.

## Esito implementazione (15 dicembre 2026)

- `ValidateAudioLayerSeparation` e `ValidateFixedMediaAudioCoverage` in `scripts/audio/layer_separation.go`, chiamate in `renderAndCertifyFinalAudio` prima del render: verificano policy `voiceover_only`, assenza di eventi clip non protetti, assenza di sovrapposizioni non autorizzate e copertura audio protetta delle scene fixed.
- `MIX_POLICY_REQUIRED` è nel gate `editorialBudgetErrors` del payloadcheck.
- Test: `scripts/audio/layer_separation_test.go`, `payloadcheck/editorial_budget_test.go` (verdi).
