# Invalidazione selettiva invece di `force_refresh` globale

**Stato** — APERTO — `force_refresh` invalida tutte le cache e costa nuove sintesi e nuovi render
**Priorità** — P1
**Collegati** — [11 · Misurare riuso di render, TTS e assenza di generazione Gemma](../garlasco-longform-20261214/11-riuso-e-verbatim.md)

## Sintomo

Per evitare vecchi audio con pitch differente è stato usato `force_refresh: true` globale. Questo ha comportato nuova sintesi TTS, nuovi render e nuovo lavoro anche per artefatti non dipendenti dalla voce. La soluzione non è disabilitare la cache, ma renderla affidabile.

## Cosa è già nel codice

- `internal/capabilities/scripts/builder.go` e `builder_force_refresh_test.go`: `force_refresh` raggiunge `Source.ForceRefresh`, `ScriptParams.ForceRefresh`, `MediaPlan.ForceRefreshExtraction`, `MediaPlan.ForceRefreshAssets`; inoltre `runner_phase_voiceover_phase.go:236` considera `force_refresh` motivo di scarto dei riferimenti voiceover di run precedenti.
- La cache TTS usa il fingerprint V4 (testo, lingua, voce, provider, timing, silenzi, rate, pitch): un cambio di pitch **già** causa miss solo per il nuovo profilo.
- Il piano audio canonico include `voiceover_synthesis_fingerprint` e `voiceover_artifact_sha256` (commit locali; ticket 17): un cambio di byte TTS cambia `PlanSHA256` e invalida il master audio.
- La guardia checkpoint (`validateCheckpointVoiceovers`) scarta i riferimenti con fingerprint o SHA non corrispondenti anche senza `force_refresh`.

## Correzione completa

1. **Mappa delle dipendenze degli artifact.** Scrivere in questo ticket la tabella delle dipendenze e verificarla nel codice:
   - TTS dipende da: testo, lingua, profilo vocale, timing, silenzi.
   - Master audio dipende da: eventi del piano audio (incluse identità TTS e clip), policy di mix.
   - Render localizzato (video) dipende da: sorgente, finestra, effetti, sottotitoli, lingua; **non** dall'audio TTS (i render final-job sono video-only). Se un overlay o un'animazione usa il timing TTS, la sua identità deve includere il fingerprint/SHA del timing TTS.
   - Assemblaggio finale dipende da: video track, overlay, master audio, timeline.
   Verificare che ogni cache key includa esattamente i campi della sua riga.
2. **Introdurre l'invalidazione mirata.** Aggiungere al contratto della richiesta un campo esplicito (es. `invalidation_scope: ["tts"]` con enum `tts`, `render`, `audio_master`, `final_assembly`, `assets`) che bypassa solo la cache indicata. Il default è vuoto. Deve essere distinto da `force_refresh`, che resta per i casi rari di rigenerazione totale (e va loggato come tale).
3. **Non usare `force_refresh` per correggere il profilo vocale.** Con il fingerprint V4 corretto, cambiare il pitch (configurazione per lingua) produce già:
   - miss TTS per le scene del nuovo profilo;
   - rigenerazione del master audio perché `PlanSHA256` cambia;
   - riuso dei render video e degli asset non dipendenti.
   Aggiungere un test che lo dimostri contando le chiamate al generatore TTS e ai renderer: cambio pitch → solo TTS e master rigenerati; scene con profilo uguale → riuso.
4. **Guardia sui checkpoint.** Già presente: al resume un riferimento con fingerprint diverso viene scartato e rigenerato solo quello. Aggiungere test con due scene, una con profilo cambiato e una uguale: solo la prima viene rigenerata.
5. **Log e metriche.** Registrare per ogni job: quanti item TTS generati/riusati, quanti render generati/riusati, quale `invalidation_scope` o `force_refresh` è stato usato. Senza questi numeri non si può dimostrare il risparmio.
6. **Documentazione.** In `docs/operations/script-generate-payload-schema.md` spiegare la differenza tra `force_refresh` (tutte le cache) e `invalidation_scope` (mirato), con l'esempio del cambio pitch.

## Prova di chiusura

Un retry con pitch cambiato rigenera solo TTS e audio master; i render delle clip restano riusati e il job lo dimostra nelle metriche. Un `force_refresh` resta possibile ma è esplicito e registrato. Nessun uso di `force_refresh` per riparare la voce.

## Esito implementazione (15 dicembre 2026)

- Aggiunto `invalidation_scope` all'envelope (`GenerationEnvelopeV2`), validato con scope ammessi `tts`, `render`, `audio_master`, `final_assembly`, `assets`; propagato a `GenerateRequest` con `Invalidates(scope)`.
- `tts` bypassa la cache TTS: `ForceSynthesis` e la guardia checkpoint voiceover lo trattano come invalidazione mirata, senza toccare source/script/asset cache e senza impostare `force_refresh`.
- Test: `kernel/script/invalidation_scope_test.go`, `runner_checkpoint_voiceover_test.go`, `builder_force_refresh_test.go` (verdi).
- Cablati tutti gli scope: `assets` imposta solo `MediaPlan.ForceRefreshAssets`; `audio_master` bypassa checkpoint e cache del master (`runner_phase_audio.go`); `render` propaga `InvalidateCache` a `LocalizedRenderInput`/`LocalizedClipPlan.BypassRenderReuse` e bypassa staged result, checkpoint e cache di riuso (`artifact_checkpoint_resume.go`, `localization/renderer.go`); `final_assembly` archivia il receipt precedente, forza un nuovo tentativo e bypassa il riuso (`final_job_source.go`).
- Log `scriptgeneration: invalidation policy` con `force_refresh` e `invalidation_scope`; documentazione in `docs/operations/script-generate-payload-schema.md` con esempio cambio pitch.
- Test aggiunti: `runner_localized_render_skip_drive_test.go` (bypass staged), `localization/renderer_test.go` (bypass reuse), `builder_force_refresh_test.go` (assets mirato). Verificati con `go test ./internal/capabilities/scripts ./internal/capabilities/localization ./internal/capabilities/script ./cmd/velox/... -count=1`.
- Residuo: contare su un job reale i TTS/render generati vs riusati (canary ticket 09).
