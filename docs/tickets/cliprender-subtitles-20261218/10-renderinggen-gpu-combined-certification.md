# 10 — [P1] Certificazione GPU combinata: light leak + SFX + sottotitoli + font (RenderingGen #6)

**Commit pronto:** PipelineGen `9c6ee83a7`, RenderingGen `0a6f085`; certificazione GPU ancora da eseguire (Vulkan bloccato).

**Stato:** BLOCCATO — codice pronto e testato a livello Producer/overlay;
manca il render reale su GPU perché nel container RenderingGen Vulkan fallisce
con `VK_ERROR_INCOMPATIBLE_DRIVER (-9)` e la GPU ha solo 1.5/16 GB liberi.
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

\* Il payload ClipRender attuale rifiuta output verticale: il caso E richiede
o di usare il render verticale della lane localized (stessi componenti) o di
sbloccare il verticale in `clip.render` (vedi ticket 05 residui).

## Procedura di certificazione (per filo e per segno)
1. **Sbloccare la GPU**:
   - verificare driver/host: `nvidia-smi` (oggi 1.5/16 GB liberi; liberare
     processi GPU o usare una finestra dedicata);
   - dentro il container RenderingGen:
     `chronon3d_cli doctor --deep` deve riportare Vulkan OK (oggi
     `VK_ERROR_INCOMPATIBLE_DRIVER (-9)`);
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
   - **frame**: estrarre frame campione con ffmpeg; contare le righe di testo
     nella banda sottotitoli con OCR (tesseract) o ispezione visiva; devono
     essere ≤2, bottom-center, nessuna sovrapposizione tra cue; colore bordo
     nero 3 px e ombra 60% coerenti su sfondo chiaro e scuro;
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

## Residui noti prima della certificazione
1. **Vulkan/GPU**: bloccante ambientale (`VK_ERROR_INCOMPATIBLE_DRIVER -9`,
   GPU 1.5/16 GB). Non risolvibile da codice Producer.
2. **Immagini da ricostruire**: RenderingGen con nuovi font embeddati e
   `subtitle_frame_gate.go`; Chronon3D con i TTF copiati in `assets/fonts`.
3. **Chronon3D side gate**: aggiungere controllo C++ ≤2 righe/box prima
   dell'encode (ticket 06).
4. **Burned-in OCR**: opzionale ma richiesto dalla lista test; implementare in
   RenderingGen se tesseract è nell'immagine worker (vedi ticket 06).
5. **Preset riusabili per batch**: gli stili personalizzati sono già
   trasportati nel payload e nella cache identity; per una riusabilità "per
   lotto" va confermato che il batch applichi lo stesso blocco style a tutte le
   clip (test payload batch con stesso preset e font diverso).

## Criterio di chiusura
Tabella A–I verde su GPU reale, con prova comando+output per frame, audio,
light leak, font, cache e remote-assembly. Fino ad allora il ticket resta
BLOCCATO e le feature sono da considerarsi implementate e testate solo a
livello unitario/integrazione locale.
