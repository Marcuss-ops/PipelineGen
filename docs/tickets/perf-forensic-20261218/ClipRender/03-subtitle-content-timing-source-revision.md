# 03 — [P0] ClipRender: sottotitoli corretti per sorgente, lingua, trim, leggibilità e revisione

**Stato:** aperto, da implementare o certificare. **Data:** 2026-12-18. **Scope:** ClipRender Producer 77; RenderingGen e Chronon3d coordinati. Non cambia l'assembly remoto. La verifica è statica su main e documentazione dei run precedenti, non un nuovo GPU test su host live.

## Evidenza verificata
adapters/cliprender_transcript.go:272–303 Lookup READY in lingua richiesta (fallback lingua errata già rimosso); SourceAudioSHA256 viene popolato con in.SourceSHA256, quindi verificare se lo storage/immutabilità per asset_id prova davvero il legame al contenuto. Non dichiarare regressione live senza fixture. async_worker.go:144–154 applica trim e rebaseCues; :198–216 compila ASS da cue originali. Font unificati e strict lookup già implementati, shortform_cues.go contiene policy; il report live 11/12 ha 2 cue IT e nessun SFX. Non prova qualità trascrizione/generalizzazione su tutte le clip.
## Implementazione
1. Verificare catena asset_id/source_sha, track_id, lingua originale vs traduzione, audio revision, modello ASR e cue hash; per source sostituito rifiutare track stale o rigenerare solo per policy auto/generate. Reuse non traduce automaticamente: materializzare traccia target solo se richiesta e attestata, mai ripiegare a lingua diversa. NO_SPEECH esplicito senza caption inventate; se subtitle obbligatorio per clip parlata, reject actionable.
2. Gate prima GPU: cue testo non-vuoto, in/out non negativi e monotoni, overlap policy, entro finestra source, trim intersect/rebase una sola volta, verificare frame grid/output duration. Calcolare digest dei cue effettivi (timing incluso, non solo text hash), source+lang+revision+style+font/renderer nel fingerprint. Correzione editoriale versionata del transcript con audit; non rigenerare ASR ad ogni font diverso.
3. Verificare tramite policy short-form parole al secondo, wrapping basato sulle metriche del font effettivo, max 2 righe dove preset lo richiede, safe area per 16:9/9:16, contrasto/stroke/plate e centratura. Non spezzare nomi/parole o perdere testo; se non entra, last resort warning/revision/segmentazione corretta, non alterare parole. Definire toleranze umane per audio-sync e una revisione a campione su clip italiana reale.
4. Burn con file font verificato ticket 01; ASS sidecar da stessi cues, family/size/timing coerenti, dichiarare differenze visuali plate/animazioni. Verificare layer ordering durante leak (subtitle sopra glow se leggibilità richiesta, oppure leak meno intenso nel safe region). Se flash nasconde le ultime parole, test/correggere z-order/intensità preservando cue: no taglio automatico dei sottotitoli.
5. Receipt espone track revision, cue digest/count, language, trim, font digest, subtitle raster counters; preview frame all'inizio/centro/fine di cue e transizione. Cache sostituzione traccia/cue timing/plate/font causa miss; identica fonte e transcript riusa.
## Accettazione
- Fixture clip italiana con accenti, nomi, due righe; cue prima/durante/dopo trim; richiesta IT con solo EN track; track stale stessa asset_id, cue fuori finestra, no speech, editing testo e timing. Nessuna submit GPU su contract invalid, nessuna caption inventata. Audio e subs testati post-mux e alla coda leak.
- Canary 3 clip parlato (audio chiaro, musica/rumore, trim) e fixture verificata manualmente: confrontare transcript e timestamps con audio, leggibilità nelle diverse font. ASR non garantisce zero errori: review umana per termini/nome critici.
- Rollback a burn preset e transcript READY certificati; mantenere gate lingua/finestra. Collegato #137 e #125 (longform/asset), ticket 02/09 cliprender-styles.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/149
