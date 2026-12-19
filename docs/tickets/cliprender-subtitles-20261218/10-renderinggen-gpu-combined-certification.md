# 10 — [P1] Certificazione GPU combinata: light leak + SFX + sottotitoli + font (RenderingGen #6)

**Commit pronto:** PipelineGen `9c6ee83a7` + `827b38dad`, RenderingGen `0a6f085`; gate Chronon3D e font bundle in verifica locale.

**Stato:** PARZIALE — `chronon3d_cli` nel tree Release locale è stato
ricollegato dopo la compilazione incrementale del decoder aggiornato; il suo
`build_sha` resta però `f0afbaed3` perché il tree CMake è stato configurato
prima del commit corrente. Il render raw Vulkan esplicito a 320×180 è passato
(1 frame, 230400 byte; SHA-256
`6fcc5f81ad4155bd7f5ea7224a626a122cc2eb5fc90c5b125065ec98ed197c52`).
`doctor --deep` salta il proprio smoke perché la build non include C ABI. La
ricerca ANN per asset reali fallisce perché PostgreSQL su `127.0.0.1:16432`
non è in ascolto. Nessun caso A–I è stato certificato.

**Aggiornamento 2026-12-19 08:00–10:50Z — setup certificazione quasi completo:**
- **Binario distribuito allineato:** `chronon3d_cli doctor --json` →
  `capabilities.build_sha = f0f823f87a`, `build_type = Release` (il claim del
  `build_sha` stale `f0afbaed3` è superato; il binario del 18/12 20:35 è
  successivo al commit gate del 18/12 17:28).
- **Blocco asset caduto:** PostgreSQL `127.0.0.1:16432` ora in ascolto;
  `POST /api/media/search` restituisce clip `assembly_ready` con avcC
  canonico `7201ce80…` (es. `yt_QhEQgGQ0Oco_1_14_v1`, `yt_cfgGqz6oO1w_780_790_v1`).
- **Test C++ compilati e verdi** (`linux-video-test`, build 19/12):
  `ctest -R chronon3d_c_abi_tests` 476/476 (incluso
  `test_render_plan_decoder_validation.cpp` del gate),
  `chronon3d_cli_tests` 274/274 e `test_surface_registry_zero_leak` verde.
  Trovati e corretti due rossi pre-esistenti in Chronon3d (commit
  `3b547fa984`): `span.font` mancante nel `content_fingerprint` (rischio di
  cache che serve un piano rifontato) e test SFX/sidecar disallineati al
  contratto corrente.
- **Payload certificazione pronto:**
  `ops/jobs/cliprender-gpu-cert-20261219/payload-batch.json` (20 item:
  A Montserrat no-plate, B Anton+Bebas con plate, C Impact+Roboto Bold,
  D Poppins con plate, E Inter Bold 1080×1920, F tutti i 12 light leak,
  G 8 cue SFX con `anchor: light_leak_start`; `destination.drive: none`).
  Casi H/I (audio 1s su video 3s, sorgente muta): nessuna sorgente muta in
  libreria (ffprobe su 25 clip, tutte con audio AAC) — rimandati con nota;
  il path mute/padding resta coperto dai test unitari del ticket 09.
- **In corso:** rebuild del tree `linux-video-release` con il fix fingerprint
  (riconfigurazione + vcpkg `linux-video-release` copiato dal test tree),
  a `-j 1` per pressione memoria (2 job RUNNING e sessione parallela attiva).
  Deploy e submit del batch dopo il drain dei job.
**Repo:** RenderingGen (certificazione), PipelineGen (payload), Chronon3D
(esecuzione GPU/NVENC). Nessuna modifica a Master 51 / Worker 57 richiesta.

## Obiettivo
Un unico render reale deve dimostrare che le feature convivono senza
regressioni:
1. light leak: una delle 12 animazioni (`lightleak_*`), durata 200–1000 ms
   (default 900), auto-ancorata alla fine clip;
2. SFX: fino a 8 cue ≤300 ms, gain -60..0, traccia separata
   `audio-with-sfx.m4a` AAC stereo 48 kHz, cue allineato all'inizio del light
   leak (auto-sync);
3. sottotitoli: max 2 righe reali, bottom-center, box sicuro, stile canonico
   (bianco, bordo nero 3 px, ombra nera 60% blur 6 off 2/3), colori/bordi/
   ombre/sfondi/posizione/dimensione personalizzabili, preset riusabili per
   batch;
4. font: famiglia reale dal registry (non Montserrat sostitutivo), SHA-256
   verificato, glifi coperti;
5. qualità preservata: video NVENC/copy come prima, cache valida e
   compatibilità remote-assembly intatta.

## Matrice di certificazione richiesta
| Caso | Font | Orientamento | Plate | Sfondo | Esito atteso |
|---|---|---|---|---|---|
| A | Montserrat Bold | 1920×1080 | no | chiaro | 2 righe, bordo/ombra visibili |
| B | Anton / Bebas Neue | 1920×1080 | sì | scuro | nessuna sostituzione, glifi ok |
| C | Impact / Roboto Bold | 1920×1080 | no | misto | cirillico ok se presente |
| D | Poppins Bold | 1920×1080 | sì | chiaro+scuro | stile canonico |
| E | Inter Bold | 1080×1920* | no | chiaro | 2 righe, split verticale |
| F | tutti i 12 light leak | Montserrat | 1920×1080 | — | leak su ultimi 900 ms |
| G | SFX 8 cue, incluso cue a leak-start | Montserrat | — | — | audio 3.0 s, cue udibile |
| H | sorgente audio 1 s su video 3 s | Montserrat | — | — | padding, nessun troncamento |
| I | sorgente video muta | Montserrat | — | — | bed sintetico + cue |

\* `clip.render` accetta ora canvas verticali (coperto dal test di validazione
  1080×1920); il caso E può usare lo stesso payload ClipRender. La verifica GPU
  reale del caso E resta da eseguire.

## Checklist di chiusura

- [x] Gate cue C++ implementato e test aggiunti in Chronon3D (commit `f0f823f87`); compilazione e test mirati ancora da eseguire.
- [x] Bundle font runtime completo allineato tra RenderingGen e Chronon3D (commit Chronon3D `4221588e4`; hash file confrontati).
- [x] Supporto verticale `clip.render` presente e testato a livello di validazione (`go test` del package passato); caso GPU E ancora da certificare.
- [x] Compilati il decoder aggiornato e `chronon3d_cli` nel tree Release locale; render Vulkan raw 320×180 passato (1 frame, 230400 byte, SHA-256 `6fcc5f81ad4155bd7f5ea7224a626a122cc2eb5fc90c5b125065ec98ed197c52`). Il `build_sha` del tree è stale (`f0afbaed3`), quindi va rifatta la configurazione canonica prima del deploy.
- [x] Test mirati Go per fontface, texttracks, adapter ClipRender e validazione ClipRender passati.
- [ ] Configurare `linux-video-test`, compilare ed eseguire il test C++ del gate, poi rigenerare il tree Release così il `build_sha` corrisponde al commit corrente (vcpkg/CMake condiviso ancora in corso).
- [ ] Ripristinare il backend media indicizzato e selezionare gli asset A–I con la ricerca ANN prescritta.
- [ ] Eseguire e archiviare i render A–I; raccogliere frame, ffprobe/audio, hash/cache e prova di remote assembly.
- [ ] Verificare/purgare eventuali artefatti `ass-compiler-v2` e aggiornare esiti e job ID.
- [ ] Deploy controllato dei binari certificati e verifica di salute dopo il render reale.

## Procedura di certificazione (per filo e per segno)
1. **Sbloccare la GPU**:
   - verificare driver/host: `nvidia-smi` (ultimo snapshot: 13.1 GiB liberi,
     GPU allo 0%; non avviare wave concorrenti);
   - il vecchio errore del container RenderingGen
     `VK_ERROR_INCOMPATIBLE_DRIVER (-9)` non è stato riprodotto in questo
     controllo. Il `doctor` bare-metal registra Vulkan/NVENC, ma
     `doctor --deep` salta il render smoke perché il binario installato ha
     `CHRONON3D_BUILD_C_API=OFF`; serve una build che esegua davvero uno smoke.
   - in alternativa eseguire la certificazione su Worker 57 con la stessa
     immagine RenderingGen + Chronon3D aggiornate, senza modificare Master 51.
2. **Preparare payload di certificazione** (uno per caso A–I) tramite
   `clip.render` con:
   - `source_asset_id` di una clip indicizzata con audio (e una variante muta);
   - `output` 1920×1080 (o 1080×1920 dove supportato), fps 24–30;
   - `light_leak: {motion_id, duration_ms: 900}`;
   - `audio.sound_effects` con cue incluso `{anchor: "light_leak_start",
     at_ms: 0, duration_ms: 300, gain_db: -6}`;
   - `subtitles` con style completo (font, size, color, stroke, shadow,
     background, position) e cue lunghe per stressare il wrap;
   - `destination.drive: "none"` per non spedire su Drive in prova.
3. **Eseguire** con submit-and-poll; salvare job id, plan SHA, sha256 output.
4. **Verifiche automatiche sull'output**:
   - **frame**: estrarre frame campione con ffmpeg e verificare visivamente/geometricamente
     che le righe siano ≤2, bottom-center, senza sovrapposizione tra cue; colore bordo
     nero 3 px e ombra 60% coerenti su sfondo chiaro e scuro; (OCR burned-in NON richiesto);
   - **font**: confrontare il glifo/family renderizzato con il font scelto
     (hash registry) e verificare assenza di tofu;
   - **light leak**: nei frame finali (ultimi 900 ms) differenza luminosa
     rispetto al frame base e animazione presente;
   - **audio**: ffprobe `audio-with-sfx.m4a` → AAC 48 kHz stereo, durata
     == video ±40 ms; volumedetect nella finestra leak-start..+300 ms ≥ bed
     +15 dB; nessun clipping (>0.5 dBFS);
   - **video qualità**: bitrate/profilo/extradata invariati rispetto al caso
     senza overlay (stesso encoder path NVENC), avcC identity rispettata;
   - **cache**: secondo render identico → cache hit (hash artefatti uguali,
     nessun nuovo encode); cambio stile/font → cache miss e nuovo ASS con
     `ass-compiler-v3`;
   - **remote assembly**: l'output resta assemblable (stesso profilo video,
     audio separato presente, marker sidecar coerenti).
5. **Allegare evidenza** al ticket: comandi, job id, output json/ffprobe,
   screenshot/frame campione, tabella A–I con esito.

## Closeout checklist
- [x] Confermare con controlli read-only che worker, queue e tre daemon Chronon
  sono attivi e la GPU è inattiva.
- [x] Cercare un asset reale tramite API media indicizzata; registrare il
  blocker PostgreSQL su `127.0.0.1:16432` (`connection refused`).
- [x] Eseguire un singolo frame 320×180 con `--backend vulkan`,
  `--gpu-hot-path-mode require_gpu_native` e `--video-sink raw`; ispezionare il
  PNG derivato dal frame raw. La lane ha riportato `vulkan_native`.
- [x] Aggiungere allo staging Chronon3D i 26 TTF del bundle RenderingGen e le
  licenze disponibili; verificare gli SHA identici.
- [x] Aggiungere il gate C++ per righe, posizione e finestre cue con test.
- [ ] Completare build seriale e test C++; il build locale è in attesa di un
  build vcpkg concorrente; il binario installato non include C ABI.
- [ ] Committare/pushare Chronon3D e aggiornare il binario solo dopo i test.
- [ ] Ottenere un asset attivo via media API e completare casi A–I, preset
  batch, ffprobe/frame/audio/cache e remote-assembly.
- [ ] Segnare la wave `RISOLTO` solo dopo la matrice verde.

## Residui noti prima della certificazione
1. **Build/runtime**: il binario installato ha Vulkan/NVENC registrati, ma il
   smoke `doctor --deep` è saltato perché C ABI è disabilitato; il render raw
   esplicito prova la lane Vulkan base, mentre i servizi attivi usano ancora il
   binario precedente al gate Chronon3D.
2. **Asset media**: PostgreSQL non è disponibile; senza un asset reale non si
   può preparare in modo affidabile la matrice A–I.
3. **Preset riusabili per batch**: gli stili personalizzati sono già
   trasportati nel payload e nella cache identity; per una riusabilità "per
   lotto" va confermato che il batch applichi lo stesso blocco style a tutte le
   clip (test payload batch con stesso preset e font diverso).

## Criterio di chiusura
Tabella A–I verde su GPU reale, con prova comando+output per frame, audio,
light leak, font, cache e remote-assembly. Fino ad allora il ticket resta
PARZIALE e le feature sono da considerarsi implementate e testate solo a
livello unitario/integrazione locale.
