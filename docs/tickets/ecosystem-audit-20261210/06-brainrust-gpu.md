# 06 — BrainRust, seek e contesa GPU

**Priorità:** P1/P2
**Stato:** hashing in-process e cache hwaccel fatti; seek 27.3 rinviato con
piano di parità; contesa GPU da misurare.

## Parte A — SHA-256 in-process (chiuso)

`pipelinegen-muscles/src/hash.rs` non avvia più `sha256sum`. Le due funzioni
canoniche restano:

```rust
sha256_file(...)
sha256_bytes(...)
```

Il corpo usa `sha2` e una lettura a buffer; non esiste una seconda libreria
interna di hashing. Commit `6b0409e`; verifica:

```bash
cd BrainRust
cargo test -p pipelinegen-muscles hash --offline
```

La cache hwaccel è applicata a tutte le capability video (`6b0409e`), non solo
al cutter; `c1504f4` è solo indentazione.

## Parte B — Seek: spostare `-ss` solo con parità certificata

### Perché è rinviato

`-ss` prima di `-i` è un seek veloce ma può atterrare al keyframe precedente.
Se il decoder restituisce frame diversi, l'exit code resta 0 e l'errore è
silenzioso. Per l'audio un off-by-one di un campione non fallisce nulla.

### Golden di parità

Costruire un golden con:

| Caso | Invariante |
| --- | --- |
| Taglio video a inizio file | stessi frame |
| Taglio a metà file | stessi frame, nessuno slittamento |
| Sorgente con GOP lungo | seek accurato dopo il keyframe precedente |
| Audio | stesso campione di ingresso |
| Ducking | stessa automazione temporale |
| Timeline | nessuno slittamento cumulativo |

Procedura:

1. Scegliere una sorgente ≥ 10 minuti con GOP lungo.
2. Estrarre la stessa finestra con `-ss` prima e dopo `-i`.
3. Confrontare i frame decodificati (non solo la durata): hash dei frame o
   confronto pixel.
4. Confrontare l'audio campione per campione all'ingresso.
5. Ripetere su una finestra a metà file e su una con B-frame.
6. Solo se tutte le righe sono identiche, spostare `-ss` e rieseguire la suite.

Finché il golden non è verde, il comportamento resta quello attuale. Il piano
è in `docs/tickets/perf-audit-20261210/27-brainrust-hash-hwaccel-seek.md`.

## Parte C — Audio parallelo

L'encoder AAC parallelo esiste già (`1a590d9a`); non va riscritto. Il residuo è
la distribuzione con audio sovrapposto, BGM e ducking.

Prima di separare la produzione del mix PCM dalla codifica AAC:

- misurare CPU, memoria e I/O del mix intermedio;
- verificare che l'automazione del ducking resti identica;
- non introdurre un file PCM enorme solo per ottenere parallelismo.

## Parte D — Contesa GPU sulla A4000 (16 GB)

Servizi che condividono la GPU:

| Servizio | Uso |
| --- | --- |
| Chronon3d | compositing Vulkan/CUDA |
| NVENC | codifica |
| Ollama | generazione/arricchimento |
| Whisper | trascrizione |
| E5 | embedding CUDA (768d) |
| SigLIP/CLAP | **CPU** (VRAM insufficiente sotto render) |

### Configurazioni da misurare

| Test | Lane Chronon | Whisper | E5 | SigLIP/CLAP |
| --- | --- | --- | --- | --- |
| A | 1 | CUDA | CPU | CPU |
| B | 2 | CUDA | CUDA | CPU |
| C | 3 | CUDA | CUDA | CPU |

Non testare E5 + SigLIP + CLAP tutti su GPU: 16 GB non bastano con il render
attivo. La configurazione live attuale è E5 CUDA, SigLIP/CLAP CPU.

### Misure per ogni configurazione

- FPS aggregati del render;
- VRAM di picco (non a riposo);
- attesa Ollama;
- tempo ASR;
- throughput embedding;
- wall time totale;
- errori OOM o fallback.

### Regola di scelta

Non scegliere la configurazione che rende il render più veloce ma rallenta
tutte le altre fasi. La metrica primaria è il wall time dell'ecosistema, non
l'FPS di una lane.

### Criterio di chiusura

- [ ] Golden di parità seek verde prima di qualsiasi spostamento di `-ss`.
- [ ] Le tre configurazioni GPU misurate con lo stesso carico.
- [ ] VRAM di picco registrata.
- [ ] Nessun OOM nei run certificati.
- [ ] Configurazione scelta e motivata nel ticket.
