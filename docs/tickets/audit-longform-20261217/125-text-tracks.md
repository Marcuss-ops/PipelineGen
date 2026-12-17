# [P1] Onboarding testuale: distinguere NO_SPEECH da traccia mancante e risolvere tutti i placement

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#125](https://github.com/Marcuss-ops/PipelineGen/issues/125)

## Evidenza
Un primo backfill di 304 asset ha lasciato 205 asset cap-* senza traccia; dopo cambio clip altri 18 mancanti. Contatori `failed_lang_total` non nulli anche con `source_missing_count=0` richiedono disambiguazione. Il codice `cmd/admin/internal/backfill/text_tracks_backfill.go` esiste; localized render permette il no-speech verificato per fixed media.
## Implementazione
1. Estrarre la dependency closure del payload normalizzato, non solo `source.clip_ids` o kind clip; includere cap, intro, clip, stock se richiesto, lingua e bisogno di sottotitoli. Fare diff dopo ogni rigenerazione.
2. Modellare track state MISSING/PENDING/READY/NO_SPEECH_CONFIRMED/FAILED/STALE per asset+hash+lingua. ASR non avviato non è assenza di parlato. Per cap voiceover-only, verificare se serve solo la traccia del TTS; non richiedere ASR sorgente inutilmente. Rispettare policy per clip con dialogo.
3. Orchestrare materializzazione idempotente per dependency set con retry limitato e checkpoint; separare esito per lingua richiesta da altre lingue. Se traccia assente bloccare submit con lista esatta di asset/placement e reason, non avviare backfill duplicato.
4. Esportare report machine-readable (richieste, già pronte, processate, fallite per lingua, silenzio verificato) e metriche. Verificare copertura temporale cue nella finestra, non mera esistenza.
## Test/chiusura
Fixture 304+205 disgiunti, asset riusato, aggiunta di 18, no speech autentico, traduzione fallita, sottotitoli off e cap con TTS. Backfill dry-run e apply sul solo diff; secondo apply idempotente; preflight verde per tutti e verifica cue nell'MP4.
