# Ticket 01 — Il PREPARE del `final_job` parte dopo `audio_compile`, quindi `split_overlap_ms ≈ 0`

**Data:** 2026-12-04
**Priorità:** P0 — ~90–105 s di wall-clock su ogni longform con final job
**Stato:** BLOCCATO — richiede un protocollo Master "PREPARE senza audio" (v2). Non implementabile nel solo Producer.
**Ambito:** `refactored/internal/capabilities/scripts` (runner phases + split handoff)

## Problema

Il vantaggio dichiarato dello split handoff è che il Master prepara il job **mentre** la GPU compone. Nella pratica l'unica sovrapposizione possibile è con l'`overlay_render`, e sui job senza overlay canvas quel ramo dura millisecondi: risultato misurato `split_overlap_ms ≈ 0`, con `unattributed_percent` al 20–29% del run.

## Evidenza verificata (HEAD `f71b0f763`)

1. `internal/capabilities/scripts/runner_phase_overlay_plan.go:127` — `splitDone = r.startFinalJobSplitPrepare(...)` è **dopo** `r.runAudioCompilePhase(...)`. Quando la funzione viene chiamata, `renderAndCertifyFinalAudio` (83–106 s) è già terminata.
2. `internal/capabilities/scripts/final_job_split.go:42` — `if r == nil || !req.FinalJob || result == nil || result.FinalAudio == nil { return nil }`. Il PREPARE si rifiuta di partire senza il master audio certificato.
3. `internal/capabilities/scripts/runner_phase_audio.go` — `out.OnPlanReady(result)` è invocato **prima** di `r.renderAndCertifyFinalAudio(...)`, quindi a quel punto `CanonicalTimeline` è già congelata ma `FinalAudio` non esiste ancora.
4. `internal/capabilities/scripts/contract/final_job.go:103` — `SplitOverlapMS` esiste già nel receipt: la metrica che deve guidare il fix è disponibile.

## Causa radice

Il guard su `FinalAudio` è una scelta conservativa, non un requisito della fase: la **base plan** del PREPARE legge solo le durate della `CanonicalTimeline` (frame/ms per scena), mentre `final_audio.m4a` serve al **FINALIZE** per il mux a video time zero. Congelando l'audio dopo aver lanciato il PREPARE si paga in serie ciò che potrebbe essere parallelo.

## Soluzione

1. **Spostare il launch** in `OnPlanReady` (dentro `runner_phase_audio.go`, subito dopo `!out.OnPlanReady(result)`/prima di `renderAndCertifyFinalAudio`), così il PREPARE parte insieme al render audio invece che dopo. In `runner_phase_overlay_plan.go` va solo conservato il join (`<-splitDone`) al confine con il render overlay.
2. **Sostituire il guard**: in `final_job_split.go` la precondizione diventa `result.CanonicalTimeline != nil` (o il campo equivalente già usato da `newFinalJobSplitInput`), non `result.FinalAudio != nil`. `finalJobFinalizeEnvelope` continua a richiedere il master audio: il FINALIZE resta dopo il render, invariato.
3. **Verificare l'envelope base**: se `finalJobFinalizeEnvelope`/`newFinalJobSplitInput` leggono `FinalAudio` anche per la sola durata, derivare la durata da `CanonicalTimeline.DurationUS` (allineata al frame grid da `alignFinalJobAudioMaster`).
4. **Idempotenza invariata**: l'intento durabile `PREPARE_INTENT` è già scritto prima della rete; un retry deve riusare la stessa idempotency key.
5. **Misura**: esporre `split_prepare_ms` e `split_overlap_ms` nel `/full` view e nel receipt; oggi il dato esiste ma non è nella tabella di riepilogo del job.

## Criteri di accettazione

- Su un longform senza overlay canvas: `split_overlap_ms >= 0.8 × split_prepare_ms`.
- `audio_compile` e `split_prepare` hanno intervalli sovrapposti nel trace del run (non solo nello stesso stage padre).
- Il piano base è identico a parità di `CanonicalTimeline` (stesso SHA del documento) prima e dopo la modifica.
- Un retry dopo crash non produce un secondo PREPARE sul Master.
- `unattributed_percent` del run scende sotto il 10%.

## Test

- Test di runner che asserisce l'ordine: `splitPrepareStarted` prima di `finalAudioCertified`, senza richiedere `FinalAudio` per il piano base.
- Test che il base plan compila da `CanonicalTimeline` sola e che il FINALIZE continua a fallire senza `FinalAudio`.

## Esito verifica (2026-12-04, HEAD `f71b0f763` + working tree)

Il punto 2 della soluzione **non è eseguibile**: il piano base non è indipendente dall'audio, lo incorpora.

1. `internal/capabilities/scripts/final_job_payload_builder.go:562` — `buildFinalJobCompiledPlanTyped(..., *result.FinalAudio, audioRef, ...)` dereferenzia il riferimento audio: con `FinalAudio == nil` il builder va in panic, non produce un piano "senza audio".
2. `finalJobFinalizeEnvelope` (`:525-541`) trata `hasFinalAudio` come due contratti distinti: con audio verifica durata audio vs scene e allega `RuntimeAudioV1`; senza audio verifica la timeline. Il PREPARE deve dichiarare quale dei due sta chiedendo al Master.
3. `final_job_split.go:35-42` documenta ora questa dipendenza nel codice. Il PREPARE parte già **prima** del render overlay e si sovrappone ad esso (`runner_phase_overlay_plan.go:123-127`); è zero solo quando non c'è un render overlay da attendere.

**Per sbloccarlo serve**: una revisione del contratto Master che accetti un PREPARE con piano video e音频 differito (o un PREPARE "sources only" + FINALIZE che allega il mix). Senza quella modifica, anticipare il launch produce un piano non valido o un panic.

**Alternativa già disponibile, senza toccare il Master**: misurare `split_prepare_ms` e `split_overlap_ms` sui job con overlay; il codice li registra già (`final_job_split.go:150-157`). Se `split_prepare_ms` è la voce dominante anche dopo l'overlap con l'overlay, la priorità è il ticket 03 (rete), non il riordino delle fasi.
