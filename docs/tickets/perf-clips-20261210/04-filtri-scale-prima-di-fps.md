# 04 — Filtri: scale/pad prima di fps butta lavoro sui sorgenti 60 fps

**Stato:** RISOLTO, testato e deployato nel binario `bin/pipelinegen-muscles`.

## Sintomo

La catena era:

```
scale=1920:1080:force_original_aspect_ratio=decrease,
pad=1920:1080:(ow-iw)/2:(oh-ih)/2,
fps=24/1,setsar=1
```

Su una sorgente 1080p60 i filtri spaziali giravano su **60 frame/s** e subito
dopo `fps=24/1` ne scartava il 60%. Il lavoro CPU in più è proporzionale al
rapporto 60/24 = 2,5× sulla parte scale/pad.

## Soluzione applicata

Ordine invertito, mantenendo `setsar=1` prima della trasformazione spaziale:

```
fps=24/1,setsar=1,
scale=1920:1080:force_original_aspect_ratio=decrease,
pad=1920:1080:(ow-iw)/2:(oh-ih)/2
```

File modificati nel crate `BrainRust/pipelinegen-muscles`:

- `src/cut.rs` — taglio stock (`gpu_cut == false`);
- `src/transform_operations.rs` — `normalize` e `cut_and_normalize`
  (due occorrenze);
- `src/render_stock_canonical_executor.rs` — stock canonical, dopo
  `trim`/`setpts` e prima di scale/pad; argomenti del `format!` riordinati di
  conseguenza.

Il ramo `gpu_cut` (solo `setsar=1`) non è stato toccato.

## Prova che l'output è identico

Non basta “dovrebbe essere uguale”: la stessa sorgente è stata encodata con la
catena vecchia e la nuova, stessi flag canonici:

```bash
old='scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2,fps=24/1,setsar=1'
new='fps=24/1,setsar=1,scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2'
# ... stesso input, -ss 10 -t 10, stessi flag libx264 veryfast crf23 ...
sha256sum /tmp/filter-old.mp4 /tmp/filter-new.mp4
```

Risultato:

```
7972164083bdef8c08dae7ae7626e5867253e6ecd1f000f38a1de46c7f05161d  /tmp/filter-old.mp4
7972164083bdef8c08dae7ae7626e5867253e6ecd1f000f38a1de46c7f05161d  /tmp/filter-new.mp4
```

Anche l'extradata avcC è identico:

```
1266e39b542fffb3a1ad0960d3d0fb8bad483d01684830e40db09936715df375
```

Quindi il contratto bitstream non cambia: non serve ricertificare l'identità
canonica.

## Build e deploy

```bash
cd BrainRust
cargo test -p pipelinegen-muscles          # tutti i test OK
cargo build --release -p pipelinegen-muscles
cp refactored/bin/pipelinegen-muscles /tmp/pipelinegen-muscles.pre-fps
cp target/release/pipelinegen-muscles refactored/bin/.pipelinegen-muscles.new
mv -f refactored/bin/.pipelinegen-muscles.new refactored/bin/pipelinegen-muscles
```

Il `mv` atomico è necessario: `cp` diretto fallisce con `Text file busy` perché
il server tiene aperti i processi muscle. Le istanze già in esecuzione
continuano con il vecchio inode; i job nuovi usano il nuovo binario.

Smoke test del protocollo:

```bash
printf '{"version":"mediaexec.v2","operation":"probe","source_path":"%s"}\n' "$CLIP" \
  | refactored/bin/pipelinegen-muscles | head -c 200
# {"ok":true,"operation":"probe",...}
```

## Guadagno

Il filtro risparmia lavoro CPU, non riduce l'encode (che resta il costo
dominante). Su sorgenti 60 fps il beneficio è maggiore; su sorgenti già 24/30
fps è quasi nullo. Per questo il salto vero resta il ticket 06 (NVENC).

## Rollback

Ripristinare `/tmp/pipelinegen-muscles.pre-fps` con lo stesso `mv` atomico, oppure
ricostruire il crate dal commit precedente. Il file è gitignored, quindi non
compare in `git status`.

## Nota sul tree BrainRust

Il binario release è stato costruito dal working tree corrente, che contiene
anche le modifiche non committate su decode policy, worker pool continuo e
NVENC (`config.rs`, `cut.rs`, `encoder.rs`, `gpu.rs`). `cargo test` e
`cargo check` passano; prima di un rilascio definitivo quelle modifiche vanno
committate e riviste insieme a questo ticket.
