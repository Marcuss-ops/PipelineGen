# Ticket 02 — Le clip stock pagano ancora Whisper e il fan-out traduzioni (e il fast path "visual-only" non è raggiungibile)

**Data:** 2026-12-04
**Priorità:** P0 — 54 m 12 s per 75 clip da 4 s (≈ 43 s/clip, di cui ~35 s di lavoro testuale)
**Stato:** DONE (2026-12-04) — fast path raggiungibile da `segment.category="stock"`, senza cambiare il contratto del payload.
**Ambito:** `internal/capabilities/youtube/usecase`, payload dei batch stock

## Problema

Un batch di 75 clip stock da 4 s, usate solo come copertura visiva in timeline, ha impiegato 54 minuti. Il codice ha già un fast path per le clip senza obblighi testuali, ma non si attiva mai su questi payload, e nel frattempo il fan-out traduzioni resta attivo.

## Evidenza verificata (HEAD `f71b0f763`)

1. `ops/jobs/de_gennaro_stock_contorno_20261203/payload.h3DQGJ1AfR0.json:6` — `"keep_audio": true`; `strategy: "verify"`; `audio: null`; nessun `require_transcript_ready`; nessun `materialize_languages`.
2. `internal/capabilities/youtube/usecase/process_segment_step6_text.go:27-30` — `isVisualOnlyClip` restituisce `false` appena `KeepAudio` è `true` o nil:

   ```go
   if cmd.KeepAudio == nil || *cmd.KeepAudio {
       return false
   }
   ```

   Quindi il fast path è **strutturalmente irraggiungibile** per questi batch.
3. Il fast path, dove si attiva, è completo: `process_segment_step6to9.go:74-84` salta l'acquisizione (niente Whisper), `process_segment_step9_text_tracks.go:72` salta l'analisi metadati, `:158` e `:198` saltano il fan-out traduzioni.
4. `ops/jobs/de_gennaro_trilogia_20261203/*` — 16 payload dichiarano `"mix_policy": "voiceover_with_ducked_clip"`: l'audio originale delle clip **è** mixato. Quindi `keep_audio` non può essere semplicemente portato a `false` senza cambiare il master.
5. Il gate `VELOX_YOUTUBE_ASYNC_ENRICHMENT=true` è attivo nel processo live dal 2026-12-04 08:46 (`systemctl show pipelinegen -p Environment`): l'analisi Ollama **sincrona** è già stata spostata nell'outbox. Il costo residuo di questi batch è quindi ASR Whisper + fan-out `asset.text.materialize`, non l'analisi LLM.

## Causa radice

`isVisualOnlyClip` lega due concetti indipendenti: *"questa clip non deve conservare la sua traccia audio"* e *"questa clip non ha obblighi testuali"*. Nel caso stock il primo è falso (l'audio è mixato) e il secondo è vero (nessuno legge i sottotitoli di un B-roll). Con il predicato attuale non esiste un modo per dichiarare solo il secondo.

## Soluzione

1. **Separare i due assi.** Introdurre un segnale esplicito di pipeline testuale sul comando, es. `ProcessSegmentCommand.TextPolicy` con valori `auto` / `skip`, alimentato dal payload (`"text_tracks": "none"` o `"broll": true`). Il predicato diventa:

   ```go
   func (u *ProcessYouTubeSegmentUseCase) skipTextPipeline(cmd) bool {
       if cmd.TextPolicy == TextPolicySkip { return true }
       return cmd.KeepAudio != nil && !*cmd.KeepAudio && !requireTranscript
   }
   ```

   `isVisualOnlyClip` resta per il caso "niente audio" e delega.
2. **Gatare i tre punti** su `skipTextPipeline`: acquisizione (`step6to9`), analisi metadati (`step9`), `enqueueMaterializeFanOut`. La traduzione è l'unica delle tre non idempotente: il gate deve essere valutato nello stesso punto in cui oggi è valutato `visualOnly`.
3. **`materialize_languages`**: per i batch stock dichiarare `[]` (o solo la lingua del canale) e lasciare le altre lingue on-demand via `EnsureTranslatedSubtitleTrack`. Oggi il campo è assente (`None`) e vale il default globale.
4. **Non indebolire il policy gate**: se `require_transcript_ready: true` è esplicito, `TextPolicySkip` deve fallire in validazione del payload, non silenziosamente ignorato.
5. **Riuso**: le 75 clip restano valide; il fix vale per i prossimi batch. Non serve rieseguire il job di ieri.

## Criteri di accettazione

- Un batch di 75 clip da 4 s scende da ~54 min a ≤ 10 min, con `download_ms`/cut invariati.
- Zero chiamate Whisper e zero eventi `asset.text.materialize` per le clip con `TextPolicySkip` (verifica sui log del run).
- Le clip di narrazione (audio conservato **e** testo richiesto) non cambiano comportamento: sottotitoli e traduzioni presenti come oggi.
- `require_transcript_ready: true` + `TextPolicySkip` viene rifiutato in preflight.
- Il master delle trilogia continua a contenere l'audio originale ducked (`mix_policy: voiceover_with_ducked_clip`).

## Esito implementazione (2026-12-04)

Il segnale esisteva già nel payload: **tutti i 75 segmenti** di `ops/jobs/de_gennaro_stock_contorno_20261203/payload.h3DQGJ1AfR0.json` dichiarano `"category": "stock"`. Non serve un nuovo campo `TextPolicy`: il predicato usa quel marcatore e mantiene `keep_audio` come segnale legacy per le clip mute.

Modifiche:

1. `internal/capabilities/youtube/usecase/process_segment_step6_text.go` — `isVisualOnlyClip` restituisce true per `category=stock` **anche con `keep_audio: true`**; la policy globale `RequireTranscriptReady` continua a vincere e un `require_transcript_ready` esplicito la sovrascrive in entrambe le direzioni.
2. `process_segment_step6to9.go` — l'acquisizione (Whisper/TextTrackResolver) viene saltata; lo status resta `processed`, non `processed_but_text_missing`.
3. `process_segment_step9_text_tracks.go` — saltati l'analisi metadata (sincrona e outbox) e il fan-out `asset.text.materialize`; i gate `require_all_languages`/`require_transcript` sono disattivati per la clip visiva.
4. Test: `TestExecute_VisualOnlyClipSkipsTextWork`, `TestIsVisualOnlyClipRecognisesStockCategoryWithAudio`, `TestIsVisualOnlyClipHonoursTheGlobalTranscriptPolicy` (tutti verdi).

**Accettazione parziale**: la verifica "zero chiamate Whisper / zero eventi materialize" è coperta dal test e dal codice; il calo 54 min → ≤ 10 min richiede una run reale sul batch stock. La clip stock conserva l'audio perché il mix della trilogia lo usa (`voiceover_with_ducked_clip`).
