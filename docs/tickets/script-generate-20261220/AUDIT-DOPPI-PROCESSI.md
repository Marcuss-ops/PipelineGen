# Verifica di script.generate del 20 dicembre 2026

Esame statico su PipelineGen fe8e781 e simulazione isolata del runner batch. Nessun accesso ai processi attivi. [Registro incidenti esistente](00-INDEX.md).

- [P0 — Invii duplicati durante ripresa e timeout](19-reinvio-batch.md)
- [P0 — Evitare retry del piano audio respinto per budget editoriale](20-errori-budget.md)
- [P0 — Identità della finestra nei checkpoint dei render](21-identita-render.md)
- [P2 — Ridurre conversioni duplicate di PREPARE e FINALIZE](22-handoff-split.md)
- [P1 — Limitare la memoria dei piani split e preservare la ripresa](23-cache-handoff.md)
- [P2 — Doppia lettura completa del file nel recupero verso Drive](24-letture-render.md)

## Versioni e verifica di rilascio
- [PipelineGen fe8e781](https://github.com/Marcuss-ops/PipelineGen/commit/fe8e78138edc152eb7a069bb88a61ea390cc53f0)
- [BrainRust e4069f3](https://github.com/Marcuss-ops/BrainRust/commit/e4069f3b27380766ed18f879a4943e4c8149e4fd)
- [RenderingGen 9e41137](https://github.com/Marcuss-ops/RenderingGen/commit/9e41137880f68730a051f7be0c485efc5b4d7775)
- [Chronon3d 3b547fa](https://github.com/Marcuss-ops/Chronon3d/commit/3b547fa984df3729bfb24f42323db493ce326f62)
- [VeloxEditing 89704cf](https://github.com/Marcuss-ops/VeloxEditing/commit/89704cfe10e25ca6ac3022f1e15f0676fe0dd4d2)

VeloxEditing 89704cf fissa refactored a 4f1b13a. Prima del canarino confrontare SHA del binario, checkout e gitlink. Verificare inclusione dei fix 927380f, 132d529 e fe8e781. Aggiornare il riferimento solo dopo test integrati. La versione installata resta da accertare.

## Prova conclusiva
Usare un episodio con due finestre della stessa clip, post-segmenti ed epilogo. Ripetere dopo arresto controllato prima di upload e dopo PREPARE. Correlare per episodio, revisione, run, unità e digest i contatori di chiamate effettive a generazione testo, TTS, render, upload, creazione remota e consegna. Separare le notifiche riprodotte, le attese e gli hit di cache. Per una ripresa con artefatti validi attendersi zero nuove produzioni delle unità completate e una sola consegna. Verificare anche la variante con cambio di una singola finestra.

## Verifica del 21 dicembre 2026

- [SG-25 · P0 · Verificare le finestre sui file effettivi](25-durate-localizzate.md)
- [SG-26 · P0 · Verificare la copertura dell’epilogo per lingua](26-epilogo-lingua.md)
- [SG-27 · P1 · Limiti di script.generate e configurazione effettiva](27-limiti-generatore.md)
- [SG-28 · P0 · Contare una volta il fallimento di un tentativo con più render](28-contatore-run.md)

## Recupero v20–v23 · verificare prima SG-30 e SG-29

- [SG-29 · P0 · Ricostruire il visual di epilogo-finale](29-epilogo-v23.md)
- [SG-30 · P0 · Riconciliare PREPARE prima di riprendere v23](30-prepare-v23.md)
- [SG-31 · P0 · Impedire pubblicazione degli intermedi](31-drive-intermedi.md)
- [SG-32 · P0 · Avvio Chronon, retry e crash del daemon](32-gpu-readiness.md)
- [SG-33 · P1 · Verificare il timeout Go/Rust sulle produzioni lunghe](33-budget-audio.md)
- [SG-34 · P1 · Riconciliare i 186 ms senza nascondere errori audio/video](34-finestre-certificate.md)

## Master 51 e Worker 57 · VeloxEditiingg 6e9f35a

- [SG-35 · P0 · Recuperare v23 tra Producer 77, Master 51 e Worker 57](35-recupero-master-worker.md)
- [SG-36 · P1 · Separare le sonde di ingresso dal conteggio finale](36-probe-worker.md)
- [SG-37 · P1 · Trasportare frequenza e canali audio fino al 51](37-audio-worker-master.md)
- [SG-38 · P1 · Riconciliare identità logiche e trasferimenti senza falsi duplicati](38-riferimenti-asset.md)

## Audit delle decisioni duplicate · 21 dicembre 2026

PipelineGen fe8e7813 e VeloxEditiingg fa8c59e4. Analisi statica più prova SQLite SG-42. Le versioni installate e gli incidenti in produzione richiedono riscontro operativo. In Velox 395ca623 distingue le sonde, 5bc1d650 e fa8c59e4 completano il trasporto audio sui percorsi esaminati, 9636eb64 introduce la migrazione 195. Verificare SG-36–38 sul deploy prima di ripetere gli interventi.

Ordine consigliato per rischio e dipendenze

- [SG-42 · P0 · Proteggere la revisione corrente dagli eventi tardivi](42-catalogo-revisioni.md)
- [SG-40 · P0 · Stessa posizione per sottotitoli, recupero e montaggio](40-identita-posizione.md)
- [SG-41 · P1 · Un solo formato per i risultati di prewarm e prefetch](41-evidenza-prefetch.md)
- [SG-44 · P1 · Una decisione dopo PREPARE per flusso diretto e split](44-replay-prepare.md)
- [SG-39 · P1 · Una lingua esplicita per ogni output](39-lingua-output.md)
- [SG-43 · P1 · Regole comuni per i trasferimenti condivisi](43-associazioni-trasferimenti.md)

Il 77 decide il piano e l'identità delle posizioni. Il 57 misura i file locali. Il 51 decide quali prove sono correnti e quali job possono avanzare. Conservare separati preflight e verifica dei byte, cache e certificazione, completamento del render e conferma Drive. Per v23 restano prioritari SG-30 e SG-29. I nuovi rischi non dimostrano la causa di quel blocco.

## Prestazioni di estrazione e rendering · 21 dicembre 2026

- [PERF-YT-01 · P0 · Misurare il percorso reale prima del tuning](PERF-YT-01.md)
- [PERF-YT-02 · P1 · Scegliere tra sezioni e sorgente condivisa](PERF-YT-02.md)
- [PERF-GPU-01 · P1 · Misurare NVENC e rimuovere soltanto le codifiche superflue](PERF-GPU-01.md)

## Villa Milano v28 · 21 dicembre 2026

- [V28-01 · P0 · Isolare gli MP4 delle varianti localizzate](V28-01.md)
- [V28-02 · P0 · Impedire che durata e frame provengano da ricevute diverse](V28-02.md)
- [V28-03 · P0 · Recuperare Villa Milano senza duplicare la consegna](V28-03.md)

Iniziare dalle verifiche in sola lettura di V28-03 prima di toccare la cache. I numeri SG-39–44 del ramo di audit si sovrappongono a quelli della serie operativa. Citare sempre il file. Il contatore render 171/5 è trattato in [41-render-progress-denominator.md](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/docs/tickets/script-generate-20261220/41-render-progress-denominator.md), distinto da [41-evidenza-prefetch.md](41-evidenza-prefetch.md).
