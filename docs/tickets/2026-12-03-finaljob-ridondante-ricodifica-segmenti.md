# Final job: eliminare la ricodifica ridondante dei segmenti già renderizzati

**Stato:** aperto  
**Priorità:** P1 — tempo e CPU sul percorso di consegna  
**Ambito:** PipelineGen final job handoff / RenderingGen assembly

## Problema

I clip sono già stati renderizzati con compositing, sottotitoli ed effetti. Durante il final job PipelineGen scarica però nuovamente le sorgenti e prepara un frammento per ogni placement. Se il packet-copy certificato non è possibile, `SegmentPreparer` codifica di nuovo ciascun frammento con libx264 prima di caricarlo nell’Objectstore. Il renderer remoto concatena poi quei frammenti con packet-copy e muxa l’audio.

Per il job Gratteri v8 (`job_1796314711251326348_99d66d98`), il piano contiene 106 segmenti e il final job remoto è entrato in `RUNNING`. L’handoff locale ha pianificato 106 segmenti per la preparazione. Il film atteso dura 47:17 (`-t 2837.333333`). Il run va lasciato terminare; questo ticket cambia il percorso dei job successivi.

**Esito del job v8:** completato e pubblicato su Drive: [Gratteri e De Gennaro — versione estesa v8](https://drive.google.com/file/d/1fB-JiUfrj7tbhzJnhth9GGEExk7-Rx3B/view). `SUCCEEDED`, 99/99 render, 0 falliti; durata ffprobe 2837,375 s (47:17), H.264 1920×1080 a 24 fps, file 515.178.619 byte. Il percorso di handoff ha però impiegato 9m11s e ricodificato 70 segmenti.

## Perché ricodifica

Il packet-copy è già abilitato di default (`VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS=1` nel processo) e sono configurate quattro lane. Nonostante ciò, i frammenti sorgente dei render localizzati non sono considerati compatibili con il certificato assembly.

Il vincolo è esplicito in `refactored/internal/platform/media/finaljob/segment_prepare.go`: il certificato usa l’avcC canonico libx264; il commento di `finalJobFragmentFormatVersion` v10 dice che una sorgente con avcC non canonico non può essere packet-copied e viene ricodificata. `NewSegmentPreparer` forza quindi il codec canonico libx264 anche se il renderer di clip usa h264_nvenc. Il censimento deriva le proprietà dai byte, non si fida dei metadati dichiarati. La copia richiede inoltre un in-point sulla griglia GOP e un GOP chiuso certificato.

In altre parole: la prima codifica produce il clip finito per la timeline; la seconda non aggiunge effetti o qualità, converte il bitstream per soddisfare il contratto copy-only dell’assembler. È un costo CPU e I/O dell’architettura di assemblaggio.

## Evidenza operativa

- V7: 71 segmenti pianificati; il receipt ha riportato 67 `encode`, 2 `cache`, 2 `derived` e 0 `copy`; `encode_ms=981871` (circa 16,4 minuti CPU), `normalization_count=0`. La normalizzazione geometrica non spiega il costo dominante.
- V8 (misura live, final job ancora `RUNNING`): 109 placement nel receipt; 70 `encode`, 36 `cache`, 3 `derived`; zero `copy`. `encode_ms=1690116` (28,2 minuti aggregati), `split_prepare_ms=551072` (9m11s wall con quattro lane), `download_ms=19848`, `publish_ms=16067`, `verify_ms=11156`. Il render localizzato osservato è H.264 High, 1920×1080, yuv420p, 24 fps NVENC. L’uscita effettiva del codice v10 è che il bitstream sorgente non passa il requisito avcC canonico; l’attuale receipt non espone quale proprietà byte-level ha causato il rifiuto per ogni placement.
- Non esiste attualmente un contatore leggibile che associ a ogni segmento l’esito e il motivo di fallback. Aggiungerlo è parte del ticket, così i prossimi receipt distinguono avcC, GOP, allineamento, frame range, geometria e cache miss.

## Modifica richiesta: togliere completamente il secondo encode

Obiettivo: il percorso ordinario deve consegnare il master già composto e certificato, senza scaricare, ritagliare, codificare e ricaricare 106 clip individuali.

1. Rendere il render della timeline finale il proprietario del compositing e dell’output: clip, effetti, sottotitoli e transizioni vengono renderizzati una volta nel profilo di consegna; il final job muxa l’audio e pubblica quel singolo artifact verificato.
2. Rimuovere dal percorso ordinario il passaggio `PrepareFinalJobVideoSegments` che sostituisce ogni placement con un nuovo asset ricodificato. Conservare la validazione del piano e la certificazione dell’output finale.
3. Se la composizione finale resta nel worker remoto, cambiare il contratto affinché accetti i render localizzati già certificati e li decodifichi/componga una sola volta sul canvas finale. Non convertire prima ogni clip in un bitstream intermedio libx264.
4. Mantenere il censimento byte-based dove serve a certificare asset riusati o un master; non disabilitare il gate e non dichiarare `copy_ready` da soli metadati. Gli asset incompatibili devono essere composti nel render finale, non ricodificati singolarmente in una fase preliminare.
5. Nel frattempo, registrare per ogni segmento `reuse/copy/cache/encode` e una causa esplicita del fallback, includendo encoder/avcC, GOP e allineamento in-point. Questo rende misurabile il residuo e impedisce un altro costo opaco.

## Criteri di accettazione

- Un job longform con clip già renderizzati non esegue un secondo encode video per ogni segmento prima dell’assemblaggio.
- Il percorso standard non scarica e carica un oggetto intermedio per ognuno dei placement, salvo asset incompatibili gestiti direttamente nel render finale.
- Receipt e log espongono il numero di encode intermedi (atteso zero sul percorso standard) e la causa dei fallback eccezionali.
- Output finale conserva effetti, sottotitoli, frame/sample count, sincronizzazione audio-video e durata prevista (35–50 minuti per questo formato).
- Un run end-to-end dimostra che il master è certificato e pubblicato senza il secondo encode per-segmento.

## Punti del codice

- Pianificazione e invocazione per ogni segmento: `refactored/internal/capabilities/scripts/finaljob/final_job_plan_prepare.go` (`PrepareFinalJobVideoSegments`).
- Scelta copy oppure encode, censimento e statistiche: `refactored/internal/platform/media/finaljob/segment_prepare.go` (`prepareFinalJobVideoSegmentMap`, `sourceCensus`, `encodeFragment`).
- Vincolo avcC canonico e fallback encode: commenti di `finalJobFragmentFormatVersion` v10 e `NewSegmentPreparer` nello stesso file.
- Produrre un output già pronto e certificato richiede anche di rivedere il contratto di handoff in `refactored/internal/capabilities/scripts/finaljob/` e l’assemblaggio in `RenderingGen/renderinggen/`.

## Intervento applicato (2026-12-03)

Il gate remoto (`BrainRust/pipelinegen-muscles/src/transform_assemble.rs`) non impone l’avcC di libx264: impone che **tutti** gli input siano uguali fra loro. Il Producer imponeva invece una costante globale, quindi ogni clip renderizzata con NVENC veniva rifiutata e ricodificata. L’identità ora è **negoziata per handoff**:

1. `VideoSegmentRequest.ExtradataSHA256` porta l’avcC che tutti i frammenti di quell’assemblaggio devono avere; vuoto significa la lane canonica libx264.
2. `SegmentPreparer.NegotiateVideoSegmentIdentity` scarica ogni sorgente una volta (la stessa staging che la preparazione riusa subito dopo), la sottopone al censimento byte-based e restituisce l’unica identità condivisa **solo se**: nessun segmento è stock (plan misto), ogni finestra parte su un confine GOP, ogni finestra è dentro la sorgente, ogni sorgente supera il contratto di stream e ha un GOP chiuso/fisso, e tutte le sorgenti hanno lo stesso avcC. In ogni altro caso restituisce la lane canonica.
3. Se una finestra negoziata non è copiabile, la preparazione intera viene rieseguita nella lane canonica (`ErrFragmentNotCopyable` + retry in `prepareFinalJobVideoSegments`): un frammento non può avere un’identità diversa dai fratelli, quindi non esiste un fallback parziale. La lane lenta resta sempre disponibile.
4. Il certificato del frammento, il gate di riuso, la cache (formato v11) e il riferimento pubblicato usano l’identità dell’handoff, non la costante. La cache non può più rispondere con byte di un’altra lane.
5. Il receipt espone `reason` per ogni finestra encodata: `source_decoder_configuration`, `source_stream_contract`, `source_gop_not_closed`, `off_gop_grid`, `window_past_source`, `source_probe_failed`, `copy_disabled`, `copy_failed`. Le finestre copy/reuse/cache/derived restano senza `reason`.

Effetto atteso: un job clip-only uniforme (tutte le clip già renderizzate dallo stesso encoder) non esegue più il secondo encode per segmento; il costo residuo è un download per sorgente e un remux per finestra. Un piano misto clip+stock resta nella lane canonica, perché i byte stock non sono certificabili dal Producer.

### Verifica eseguita

- `go build ./...`, `make verify-agent` (foundation, static, component registry) verdi.
- Test dedicati in `internal/platform/media/finaljob/identity_test.go` e `final_job_plan_prepare_identity_test.go`: identità relativa all’handoff, negoziazione di una lane condivisa, tutti i fallback, `reason` del fallback, ref/cache identity-aware.

### Intervento applicato (2026-12-03, `clip.render` → frammento final-job)

Un job `final_job` compila ora i render localizzati come **input di assemblaggio**, non come deliverable:

1. **Video-only.** `LocalizedRenderPlan.VideoOnly` (impostato da `LocalizedRenderInput.FinalJob`) sceglie il profilo `VELOX_OVERLAY_VIDEO_ONLY_V3` e forza il ramo `ExecuteExtended`. Il mapper del piano (`MapClipPlanToOverlayPlan`) omette il blocco `audio` per quel profilo: il worker non muxa più la traccia sorgente dentro l’MP4 visuale, che l’audio ce l’ha già in `final_audio.m4a`. Il flag è un input del fingerprint, quindi un artefatto video-only non può collidere in cache con lo stesso render della lane locale.
2. **Durata = scena.** `MaxDurationMS` (già sigillato dal voiceover) limita `DurationMS` del piano, che entra nel fingerprint: una clip da 50 s usata per 6–8 s non viene più renderizzata per intero. Il taglio è già nel piano, non a valle.
3. **Certificato nel receipt.** `RenderOutcome` porta ora `FrameCount`, `DurationUS`, `ProfileID`, `CopyEligible`, `FirstFrameKeyframe`, `ClosedGOP` e `ExtradataSHA256` (da `output_facts.codec_config_sha256`); `RenderFacts` → `LocalizedClipArtifact` → `LocalizedRenderResult` li propagano, e `RenderedClipAssetRef` li proietta sul runtime asset. Il prepare del final job li legge: se la finestra richiesta coincide con l’artefatto, scatta `finalJobSourceIsExactPreparedFragment` → **`reused` a 0 ms** (nessun download, nessun `ffprobe`, nessun `ffmpeg`, nessun secondo upload).
4. **Due lane ammesse.** L’esattezza del frammento accetta sia il profilo V1 canonico sia il V3 video-only: entrambi sono input copy-compatible, e il gate continua a rifiutare ogni altro profilo.

Il certificato è fail-closed: senza profilo V3, `copy_eligible`, keyframe iniziale, GOP chiuso, frame count e avcC a 64 caratteri, il runtime asset resta invariato e la preparazione segue la lane normale (probe + copy oppure encode).

### Cosa resta (fuori da questo repository o da questa modifica)

- (Chiuso il 2026-12-03) La cache di riuso dei render localizzati persiste ora il certificato di copia: `ReusedRenderArtifact` porta `frame_count`, `duration_us`, `profile_id`, `copy_eligible`, `first_frame_keyframe`, `closed_gop`, `extradata_sha256`, la migrazione `020_localized_render_reuse_copy_certificate.sql` aggiunge le colonne e l’adapter PostgreSQL le scrive/legge. Un hit caldo entra nel final job già certificato; una riga scritta prima della migrazione ha valori neutri e viene trattata come non certificata (fallback alla lane normale).
- La negoziazione scarica le sorgenti in serie: con molte clip il download iniziale è sequenziale (misurato 19,8 s per 109 segmenti con 4 lane). Parallelizzarla sulle `VELOX_FINAL_JOB_PREPARE_LANES` è il prossimo guadagno misurabile.
- Serve un run end-to-end reale su Master 51 per chiudere i criteri 4 e 5: il codice è pronto, ma la certificazione del master pubblicato non è riproducibile in questo repository. Il payload e il comando sono in `ops/jobs/finaljob-zero-reencode-verify-20261203.generate.json` e nel ticket 01.

