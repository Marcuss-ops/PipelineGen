# BrainRust #3 — [P1] Audio longform con BGM: percorso a segmenti e parity sample-accurate

Fonte: https://github.com/Marcuss-ops/BrainRust/issues/3

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:01Z

## Evidenza verificata
`3cda3fe`, `pipelinegen-muscles/src/render_audio_execution.rs:90+`: `linear_plan` rifiuta qualsiasi overlap e >128 chain; fallback STEM_FANOUT=4. L'audit PipelineGen `risoluzione-20261216/11` registra audio_compile 100–262s, mix/AAC ~133s, con BGM. Il percorso segmentato 1a590d9 è già documentato, non duplicarlo. #2 copre media facts, questo ticket riguarda performance con overlap.
## Procedura
1. Confermare attraverso trace quale ramo usa il binario realmente deployato; preparare piano golden da 35–50 min con foreground non sovrapposto, bed, gap, ducking, clip offset e automazione. Confrontare con plan senza bed e >128 eventi.
2. Separare foreground disgiunto e bed solo quando il piano lo dimostra; usare il percorso segmented esistente oppure concat sample-aligned per foreground + mix bed a timeline assoluta. Se overlap arbitrario, conservare fallback corretto. Rust esegue esattamente il plan Go: nessun loop inventato, nessuna scelta editoriale, nessun DB.
3. Verificare envelope/automation, normalize=0, limiter applicato una sola volta sul master, output 48k stereo e durata esatta; tenere conto di delay, AAC priming, offset e gap. Confrontare PCM prima di AAC e decoder output, loudness ±0.1 LU come obiettivo, nessun clipping o drift; non richiedere hash AAC uguale se encoder non deterministico.
4. Misurare wall/CPU/RSS/I/O e numero di processi. Test fixture corta + lunga, cancellazione e cleanup FIFO; attivare il fast path soltanto per condizioni provate. Release `cargo build --release -p pipelinegen-muscles --locked` e pin dal superprogetto dopo gate.
## DoD
`cargo test -p pipelinegen-muscles --locked`, parity contract mediaexec.v2 e replay con consumer PipelineGen. Target 15s audio_render/30s audio_compile del ticket sorgente da validare sull'hardware, non promessa. Allegare SHA dei binari e report campioni; rollback al ramo esistente se differenza udibile o tempi peggiori.

---

# 21 — [P1] Mixer longform BGM: blocchi sample-accurate e un encode AAC finale

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** BrainRust. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
pipelinegen-muscles/src/render_audio_execution.rs:121–151 linear_plan rifiuta overlap e >128 chain; fallback STEM_FANOUT 4 e FIFO PCM; limiter applicato al mix totale una sola volta (238). Report 133–260s. Metriche mix/aac possono sovrapporsi; non sommarle senza stage semantics. #3 già aperto.
## Implementazione
1. Profilare FFmpeg attuale con longform 40 min reali: decode+resample, placement, FIFO bytes, process/context switches, limiter, AAC e I/O wall. Salvare output PCM pre-AAC e reference decoded AAC, plan SHA e sample count.
2. Conservare Go decides/Rust executes: usare eventi fully resolved, source range semiaperto, gain/automation, silence, espansione loop BGM esplicita, canonical 48 kHz stereo. Validate sources fisici (ticket 09) e conversioni intere; non inventare eventi. Implementare sweep-line di eventi attivi per blocchi di N campioni, decode/resample in pool bounded, streaming ring buffers per asset, precise offsets e deterministic reduction (FP32 o più precisione dove necessario).
3. Mix per blocco parallelo evitando 4 stem completi per 40min e buffering full audio per traccia; ducking/automation con tempo assoluto e state/lookahead preservati attraverso boundary. Limiter sul totale, non per chunk indipendente; conservare attack/release/padding/normalization. Iniziare con baseline alternativa FFmpeg grafi segmentati se più veloce, poi SIMD Rust solo se vantaggio.
4. Un unico encode AAC continuo sul PCM finale o encoder streaming equivalente certificato; NON concatenare AAC chunk indipendenti (priming/padding, timestamp e state). Cancellazione propaga process group, FD e mem budget, backpressure, output atomic e probe; fallback legacy quando capability non supportata.
5. Feature gate e versionare audio recipe/cache. Fixture reference PCM per gain, clipping, ducking, fades, silence, resample, overlap, loop edges, >128 chain; compare peak/LUFS, samples, lag/click e decoded AAC; golden threshold approvato. Go integration parity con source windows.
## Accettazione
- Nessuna differenza temporale sample-accurate nel PCM, tolleranza numerica determinata su golden, loudness/true peak e output duration entro contratto; nessun audible click o clipping, determinismo repeat.
- Benchmark 3 run 40/47 min, p95 CPU RSS IO e wall; obiettivo iniziale almeno 2x sul mixer mantenendo qualità, 5–10s resta ipotesi e non gate cieco. Concorrenza 1/2 episodica con rendering.
- Rollback al fallback stems, non indebolire limiter o source validation; compatibilità BrainRust release/consumer #4.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/BrainRust/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/21-bounded-sample-accurate-mixer.md) (branch di documentazione, non produzione).
