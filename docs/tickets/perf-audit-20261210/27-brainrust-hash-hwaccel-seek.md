# 27 — C10: sha256sum forkato, hwaccel non cachati, `-ss` dopo `-i`

**Stato:** **fatto 27.1 e 27.2** (commit `6b0409e`, riallineamento `c1504f4`);
27.3 resta rinviato di proposito in attesa del test di parità byte.

## 27.1 `sha256sum` forkato per ogni file e per ~40 byte — **fatto**

`BrainRust/pipelinegen-muscles/src/hash.rs` lanciava il binario esterno
`sha256sum` per ogni file e fino a due volte per `probe_file`, solo per hashare
l'extradata di ffprobe. Ogni chiamata è un fork + exec + dynamic loader su un
percorso caldo.

Fix: SHA-256 in-process con `sha2` (già nel lock del workspace) e lettura a
blocchi da 64 KiB. `sha256_file` e `sha256_bytes` mantengono firma e contratto
(lowercase hex, 64 caratteri) e `encode_digest` rivalida la forma.
`Cargo.toml` del crate dichiara `sha2 = "0.10"`.

Verifica: `cargo check -p pipelinegen-muscles --offline` verde; i test/bench
che chiamano `sha256_file` restano compatibili.

## 27.2 `ffmpeg -hwaccels` a ogni capability — **fatto**

`gpu.rs:132-191` eseguiva il probe a ogni chiamata, ma era collegato solo a
`cut_batch`: `render_stock`, `normalize`, `trim`, `proxy`,
`extract_timeline_window` decodificavano in CPU anche con GPU disponibile.

Fix: cache `OnceLock<Mutex<HashMap<String, Vec<DecodeAccelerator>>>>` per path
ffmpeg. Il probe avviene una volta per processo; un errore non viene cachato
(resta riprovabile). Nota: un upgrade del binario allo stesso path richiede il
restart del worker per ri-probare.

**Cablato in tutte le capability video (2026-12-10):** `gpu::request_decode_preamble`
è ora usato da `render_stock` (parti canoniche), `normalize`, `cut_copy`,
`cut_and_normalize`, `generate_proxy`, `storyboard`, `trim`,
`transform_operations` (proiezione overlay) e `extract_timeline_window`
(`transform_manifest`). Il preamble rispetta il policy Go (auto/esplicito) e
non emette mai `hwaccel_output_format`.

Verifica: `cargo check -p pipelinegen-muscles --offline` verde e `git diff
--check` pulito dopo il riallineamento a spazi.

## 27.3 `-ss` dopo `-i` — **rinviato, non sicuro a costo zero**

`transform_manifest.rs:338-346` (`extract_timeline_window`) usa
`-i artifact` + `filter_complex trim`; `render_audio_execution.rs:481-483`
apre N input e applica il filtro. Mettere `-ss` prima di `-i` cambia il
timestamp di riferimento: nel primo caso il filtro `trim` va riallineato a
`0..duration`, nel secondo ci sono più input con offset diversi.

Piano:
1. `extract_timeline_window`: `-ss plan.start -i artifact`, poi
   `trim=0:duration` e `setpts=PTS-STARTPTS`. Parità byte da verificare su un
   golden di 30 s e su un window a metà file.
2. `render_audio_execution`: `-ss` per input solo se tutti gli input
   condividono lo stesso offset; altrimenti lasciare il decode completo.
3. Misurare il tempo su un asset da 47 min: il guadagno atteso è O(N²) → O(N).

Non applicare il seek senza il test di parità: un off-by-one sul timestamp
sposta l'audio di un frame e non è visibile in un test di exit code.

## Verifica

```bash
cd BrainRust && cargo check -p pipelinegen-muscles --offline && \
  cargo test -p pipelinegen-muscles hash --offline
# commit di riferimento: 6b0409e (funzionale) + c1504f4 (solo indentazione)
```

## Rollback

27.1: ripristinare il subprocess (sconsigliato). 27.2: rimuovere la cache;
il comportamento torna a un probe per chiamata.
