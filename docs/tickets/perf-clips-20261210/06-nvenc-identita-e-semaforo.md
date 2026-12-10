# 06 — NVENC: identità avcC diversa e limite di sessioni GPU

**Stato:** **CHIUSO — NON ATTIVABILE su questo host/driver** (2026-12-10).
La misura ha smentito la premessa "stessa identità di Chronon3d": con
`ffmpeg` 8.1.4 e gli argomenti completi del cutter l'`avcC` prodotto è
`3bfc8edd…` (constqp) o `02dd5a97…` (vbr), non `fee62853…`. La lane resta
spenta. Il dettaglio della misura e le due strade residue (certificare una
terza identità o usare l'encoder nativo di Chronon3d) sono in
[`../perf-extraction-20261210/05-nvenc-cutter-identita-e-semaforo.md`](../perf-extraction-20261210/05-nvenc-cutter-identita-e-semaforo.md).

**Decisione:** una terza identità `avcC` è un cambio di contratto di
bitstream, non un flag. Senza una decisione di prodotto che la autorizzi, la
scelta conservativa è **restare su libx264**. Il ticket va riaperto solo se il
prodotto approva la terza identità o se si sostituisce FFmpeg con l'encoder
nativo di Chronon3d.

## Benchmark misurato

Sorgente reale 1080p60 (Sauce Walka), clip 60 s, stessi flag canonici:

| Lane | Wall | CPU | avcC |
|------|------|-----|------|
| ffmpeg 7.0.2 + libx264 veryfast | 18,47 s | 827% | `7201ce80…` |
| ffmpeg 8.1.4 + h264_nvenc p1 | 11,20 s | 584% | `35a3a19f…` |
| ffmpeg 8.1.4 + NVENC, test controllato | 6,43 s | 363% | — |
| ffmpeg 8.1.4 + `-hwaccel cuda` + NVENC | 24,3–27,5 s | — | — |

Conclusioni:

- NVENC conviene, ma il guadagno dipende dal carico host: 1,65× nel run
  contestato, ~3,3× nel test isolato.
- **Non usare `-hwaccel cuda`**: il decode GPU è più lento del decode CPU su
  questo host/driver. La lane giusta è CPU decode + NVENC encode.
- 6 sessioni NVENC simultanee con Ollama/Chronon attivi hanno prodotto 4 exit
  code 254 su 6 (allocazione sessione fallita). Serve un semaforo.

## Perché non è già attivo

1. **Identità bitstream**: `internal/kernel/media/assembly_contract.go` certifica
   due identità:
   - canonica libx264: `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`
   - NVENC fixed-GOP: `fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d`
2. I flag attuali del crate (`encoder.rs`, `-rc vbr -cq 23`) producono
   `35a3a19ff56d558d…`, che **non è** `fee62853…`. Non è un dettaglio: il
   packet-copy dell'assembler scrive l'avcC del primo input, quindi un hash
   diverso rompe la catena.
3. `verifyCanonicalVideoOutput`
   (`internal/platform/media/rustexec/video_processor.go`) resta pinzato a
   `CanonicalVideoExtradataSHA256`: è corretto, perché certifica l'output
   dell'encoder locale, non una sorgente.
4. `video_processor_cut.go` rifiuta esplicitamente NVENC per lo stock:
   `STOCK_CANONICAL_ENCODER_REQUIRED` — i clip stock sono input packet-copy e
   devono avere l'avcC canonico.
5. `/usr/local/bin/ffmpeg` (7.0.2) non ha NVENC; solo
   `refactored/bin/ffmpeg-nvenc/ffmpeg` (8.1.4) lo espone. Il cutter punta al
   7.0.2, quindi oggi NVENC non è nemmeno raggiungibile dal binario Rust.

## Soluzione completa

### Fase A — Allineare i flag a Chronon3d

Chronon3d produce `fee62853…`. Estrarre la riga di comando esatta usata da
Chronon3d per NVENC e replicarla in `BrainRust/pipelinegen-muscles/src/encoder.rs`
(`append_video_args`), mantenendo:

- `-profile:v high -level:v 4.0`
- `-pix_fmt yuv420p`
- GOP chiuso `-g 48 -keyint_min 48 -sc_threshold 0 -bf 0`
- `-video_track_timescale 90000`
- color tags bt709/tv
- audio AAC 128k/48k/stereo

Poi encodare lo stesso clip 60 s e calcolare l'hash dell'extradata con il probe
Go o `ffprobe -show_streams -show_data`. Criterio: **hash == `fee62853…`**.

Se non ci si arriva:

- **Opzione 2**: certificare `35a3a19f…` come terza identità. Richiede
  aggiornare `certifiedVideoIdentities`, i test, il pacchetto di
  ricertificazione `docs/tickets/perf-garlasco-longform-20261209/02-AVCC-RECERTIFICATION-PACKAGE.md`,
  e tutti i gate sorgente. È un cambio di contratto, non un flag.
- **Opzione 3**: lasciare NVENC fuori produzione. libx264 resta la lane
  certificata.

### Fase B — Deploy del binario giusto

1. Il cutter deve usare `bin/ffmpeg-nvenc/ffmpeg` 8.1.4 (oggi usa
   `/usr/local/bin/ffmpeg` 7.0.2). Aggiungere un path esplicito nella config
   del cutter, non cambiare il default globale: lo stock continua a usare
   7.0.2.
2. Verificare `ffmpeg -encoders | grep nvenc` e `nvidia-smi`.
3. `cargo test -p pipelinegen-muscles` + build release + `mv` atomico.

### Fase C — Semaforo e retry

1. Nuovo `VELOX_NVENC_MAX_SESSIONS` (default 2, range 1–3).
2. Semaforo Go attorno alla chiamata `Cut`/`CutAndNormalize` che usa NVENC;
   il semaforo deve essere per-processo e condiviso da tutte le lane.
3. Exit 254 = sessione non allocata: retry con backoff 250 ms × 2, poi fallback
   esplicito a libx264 per quel clip (solo se il contratto lo consente).
4. Non contare il semaforo come “permesso illimitato”: 2 sessioni + 24 core
   restano il budget.

### Fase D — Gate e certificazione

- `verifyCanonicalVideoOutput` deve accettare l'hash certificato della lane
  NVENC **solo** quando il codec richiesto è NVENC; nessun bypass globale.
- Lo stock resta su libx264 finché non esiste una prova end-to-end di
  packet-copy assembly con l'avcC NVENC.
- Aggiungere un test che encoda un clip noto e confronta l'hash esatto; un
  change di driver/versione deve fallire il test, non passare silenziosamente.

### Fase E — Canary

1. Job da 5 clip con `codec=h264_nvenc`, `sessions=2`.
2. Confrontare frame decodificati (checksum), durata, fps, SAR, colore e avcC
   con la lane libx264.
3. Solo se identici (a meno dell'encode) passare a 20 clip.
4. Misurare wall time e 0 exit 254.

## Esito della certificazione (2026-12-10)

Tutti gli hash di questa tabella sono stati rimisurati con
`ffprobe -show_data_hash sha256`. Il parser manuale del dump testuale perde il
primo byte dell'`avcC` e produce hash falsi (`d1c37575…`, `a195a7e2…`,
`ab5156a8…`): il metodo corretto è in
[`08-metodo-hash-extradata.md`](08-metodo-hash-extradata.md).

| Prova | Esito |
|---|---|
| Flag di produzione FFmpeg 8.1.4 | `3bfc8edd…` — stabile su 3 run, **non** `fee62853…` |
| `-rc constqp -qp 23 -async_depth 4 -surfaces 8` | `3bfc8edd…` — il rate control non cambia SPS/PPS |
| Flag completi + `weighted_pred=1` + `forced-idr` + `surfaces 8` + `constqp` | `3bfc8edd…` |
| Stessa ricetta con `-rc vbr -cq 23` | `02dd5a97…` |
| 90 frammenti locali in `data/final-job-fragments/sources/` | `fee62853…` — identità reale, prodotta dall'encoder nativo |
| Benchmark "manuale" `35a3a19f…` | non riprodotto con gli argomenti completi |
| Identità Chronon3d via FFmpeg CLI | non riproducibile: l'SPS nativo contiene VUI/low-delay che il wrapper NVENC non emette con questi flag |

Conclusione: NVENC **non** può essere attivato in produzione su questo host
senza un cambio di contratto (terza identità certificata) o senza usare
l'encoder nativo di Chronon3d al posto di FFmpeg CLI. La strada "stessi flag,
stessa identità" è **esaurita**: i 90 frammenti certificati dimostrano che
`fee62853…` esiste, ma l'SPS che lo produce ha campi VUI/low-delay che il
wrapper `h264_nvenc` di FFmpeg 8.1.4 non emette con nessuna delle varianti
provate. Entrambe le strade residue richiedono una decisione di prodotto; il
codice del cutter resta sulla lane libx264 certificata.

## Criteri di accettazione

- [ ] Hash avcC esattamente uguale all'identità certificata scelta — **non
  raggiunto**: l'hash misurato è `3bfc8edd…` (constqp) / `02dd5a97…` (vbr).
- [x] Nessun gate aggirato: il cutter continua a produrre e verificare
  `7201ce80…`; `go test ./internal/platform/media/rustexec` resta verde.
- [ ] 0 exit 254 su 20 clip con semaforo a 2 — non applicabile finché la lane
  non è attivata.
- [ ] Output decodificato confrontabile con libx264 — non misurato.
- [x] Rollback: non c'è nulla da riportare indietro perché la lane non è mai
  stata attivata.

## Rollback

`VELOX_VIDEO_CODEC=libx264` (o il knob equivalente) + restart. I clip NVENC già
prodotti restano validi solo se l'identità è certificata; altrimenti vanno
ri-generati.
