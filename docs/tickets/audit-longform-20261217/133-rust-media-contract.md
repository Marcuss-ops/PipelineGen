# [P1][Verifica cross-repo] Probe e media executor: certificare audio fisico e conversioni temporali

**Stato:** APERTO — verifica di integrazione, non bug localizzato.
**Issue:** [BrainRust #2](https://github.com/Marcuss-ops/BrainRust/issues/2)

## Contesto
PipelineGen #123/#124: stream audio più corto del video, frame_count non coerente con durata container, final job con finestra oltre sorgente. BrainRust README assegna le operazioni FFmpeg a `pipelinegen-muscles` e mantiene stato/canonical policy in Go. Non è confermato che le operazioni incidentali siano transitate dal Rust executor; questo è un task di verifica, non un bug localizzato.
## Procedura
1. Tracciare dalla versione PipelineGen deployata quali op probe/audio/concat arrivano realmente a pipelinegen-muscles; se nessuna, documentare N/A e non aggiungere codice duplicato.
2. Per le op effettivamente coinvolte, usare fixture FFmpeg con audio troncato (1.633 s su 15 s), stream con offset, AAC priming, 243 frame/24 fps, fps 30000/1001 e durata container non allineata. Confrontare risultati Rust con ffprobe e decodifica effettiva.
3. Conservare facts distinti per stream (PTS/start/end, frame_count, timebase, sample_count, duration, hash/versione). Nei wire contracts evitare float per conversioni frame; distinguere missing vs zero. Nessuna decisione editoriale, accesso DB o Drive nel Rust executor; Go resta authority di policy e job.
4. Aggiungere fixture/golden condivisi con PipelineGen e version bump compatibile se necessario. Misurare regressione prestazionale e aggiornare submodule solo dopo test e release.
## Chiusura
Eseguire `cargo test` per i crate coinvolti e test contract consumer. Allegare SHAs e risultati delle fixture; nessuna finestra oltre stream certificato. Se il percorso è esterno al Rust, chiudere con call trace e owner corretto, non con una modifica artificiale.
