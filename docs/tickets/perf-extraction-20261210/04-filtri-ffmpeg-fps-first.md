# 04 — Catena filtri FFmpeg: `fps` prima di `scale/pad`

**Data:** 2026-12-10
**Priorità:** **P1** — CPU sprecata su ogni sorgente 1080p60, zero cambi di
contratto bitstream (misurato)
**Area:** `BrainRust/pipelinegen-muscles/src/cut.rs`,
`BrainRust/pipelinegen-muscles/src/transform_operations.rs`,
`BrainRust/pipelinegen-muscles/src/render_stock_canonical_executor.rs`
**Stato:** APERTO

---

## 1. Il problema

La catena attuale è:

```text
scale=1920:1080:force_original_aspect_ratio=decrease,
pad=1920:1080:(ow-iw)/2:(oh-ih)/2,
fps=24/1,
setsar=1
```

Su una sorgente 1080p60 (Sauce Walka, OTF) il filtro `scale` e il `pad`
lavorano su **60 frame al secondo**, poi `fps=24/1` butta il 60% dei frame.
Tutto il lavoro di scaler/pad su quei frame è sprecato. La sorgente è già
1920×1080: il `scale` è un no-op geometrico, ma viene comunque eseguito su
tutti i frame prima del taglio di framerate.

## 2. Evidenza verificata

| File | Riga | Contesto |
|---|---|---|
| `cut.rs` | 279 | `cut_batch` stock (libx264) |
| `transform_operations.rs` | 137 | `configure_normalize` |
| `transform_operations.rs` | 191 | `configure_cut_and_normalize` (clip render) |
| `render_stock_canonical_executor.rs` | 239 | render stock canonico |

Tutte usano la stessa stringa `scale…,pad…,fps…,setsar=1`.

## 3. Prova misurata il 2026-12-10

Fixture: `testsrc2=1920x1080@60`, 2 s, encoder `libx264` con gli argomenti
canonici esatti (`veryfast`, CRF 23, `-bf 0`, GOP 48 chiuso, bt709,
`-video_track_timescale 90000`).

| Variante | `avcC` SHA-256 | SHA-256 file | Dimensione |
|---|---|---|---|
| ordine attuale (`scale,pad,fps,setsar`) | `7201ce80a2b2b32a0c1a8950…` | `b6e4387c31b0a6d1…` | 1.187.783 B |
| nuovo ordine (`fps,scale,pad,setsar`) | `7201ce80a2b2b32a0c1a8950…` | `b6e4387c31b0a6d1…` | 1.187.783 B |

**Il file è byte-identico**, non solo l'`avcC`. Questo è atteso: `fps` seleziona
gli stessi frame che l'encoder avrebbe comunque ricevuto; scalarli prima o
dopo la selezione non cambia i pixel dei frame tenuti. La prova va ripetuta su
una sorgente reale da 60 s (Sauce) prima del merge, perché la fixture
sintetica non ha motion compensata.

## 4. Soluzione

### Passo 1 — Cambiare l'ordine

In tutti e quattro i punti, sostituire:

```text
scale={w}:{h}:force_original_aspect_ratio=decrease,pad={w}:{h}:(ow-iw)/2:(oh-ih)/2,fps={n}/{d},setsar=1
```

con:

```text
fps={n}/{d},scale={w}:{h}:force_original_aspect_ratio=decrease,pad={w}:{h}:(ow-iw)/2:(oh-ih)/2,setsar=1
```

Note:

- `setsar=1` resta **dopo** scale/pad: deve normalizzare il SAR del risultato.
- In `render_stock_canonical_executor.rs` la catena inizia con
  `trim=…,setpts=PTS-STARTPTS`; quelli restano primi (selezionano la finestra),
  poi `fps`, poi scale/pad.
- Non togliere `scale/pad` quando la sorgente è già 1920×1080 in questo
  ticket: il no-op costa poco e la rimozione condizionale richiede un probe
  della sorgente che oggi non è disponibile nel punto di costruzione del
  filtro. È un'ottimizzazione separata, da fare solo con una misura.

### Passo 2 — Test Rust

In `pipelinegen-muscles` aggiungere/aggiornare:

1. Un test che costruisce il filtro per `cut_and_normalize` e verifica che
   inizi con `fps=` e che `setsar=1` sia l'ultimo elemento.
2. Un test golden (se la CI ha libx264) che codifica 3 s di
   `testsrc2=1920x1080@60` con i due ordini e confronta l'`avcC` calcolato dal
   probe Rust. Deve essere uguale.
3. `cargo test` completo.

### Passo 3 — Misura

```bash
cd BrainRust
cargo build --release
# fixture 60 s 1080p60 reale (Sauce/OTF), stesso comando per i due ordini
/usr/bin/time -v ./target/release/pipelinegen-muscles ... 2>&1 | grep -E 'Elapsed|Percent of CPU'
```

Confrontare: wall, CPU%, `avcC`, frame count, PTS. Atteso: stesso output,
meno CPU/wall sul filtro; il taglio dell'encoder resta dominante.

## 5. Criteri di accettazione

- [ ] I quattro punti usano `fps` prima di `scale/pad`.
- [ ] Su una fixture 60 s 1080p60 reale: `avcC` identico, stesso numero di
      frame, stessa durata, PTS a 0.
- [ ] Su 3 clip reali: SSIM ≥ 0,999 contro l'output vecchio (nessuna
      differenza visiva).
- [ ] `cargo test` verde.
- [ ] Guadagno misurato: almeno 10% di CPU in meno sul filtro; se il wall non
      cambia perché l'encoder domina, annotarlo e chiudere come guadagno di
      headroom (permette più corsie).

## 6. Rollback

Ripristinare la stringa nella posizione originale. Poiché l'output è
byte-identico, non ci sono artefatti da invalidare.

## 7. Rischi

- **Sorgenti con frame rate variabile o timestamp non monotoni.** `fps` prima
  di `scale` può cambiare quali frame il filtro `fps` considera "duplicati" se
  il decoder produce timestamp irregolari. La fixture CFR non lo copre: la
  prova su 3 sorgenti reali è obbligatoria.
- **`force_original_aspect_ratio`.** Su sorgenti non 16:9 il `pad` dipende
  dalla geometria dopo `scale`; l'ordine con `fps` non cambia la geometria, ma
  va verificato su una sorgente verticale (es. 1080×1920) che il `pad` resti
  centrato.
- **Contratto `avcC`.** Se anche un solo clip produce un hash diverso, fermarsi:
  il ticket non è più "solo filtri", è un cambio di lane e richiede la
  ricertificazione.
