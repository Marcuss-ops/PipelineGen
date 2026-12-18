# Chronon3d #72–74 — misure GPU e verifica acceptance (2026-12-18)

## Ambito

Misurati i pass GPU, throughput e VRAM del percorso Vulkan. La priorità concordata è ridurre il tempo di rendering; differenze di pochi pixel sono accettabili se il video resta integro e utilizzabile. SSIM/PSNR sono diagnostici, non un gate di parità estetica. Nessuno shader è stato modificato. È stata corretta e ricostruita una transizione di layout/lifetime Vulkan dell'immagine CUDA importata.

## Metodo e corpus

- CLI Vulkan: `Chronon3d/build/chronon/linux-video-release/apps/chronon3d_cli/chronon3d_cli`.
- Tre asset indicizzati, local path e SHA verificati tramite catalogo: `yt_g3Rft3UMqP4_0_8_v1` (garlasco), `yt_3Zr1ZhA3vug_150_156_v1` (home_raid), `yt_Nu6lcFP4eWk_157_165_v1` (parliament).
- Varianti: controllo, blur raggio 24, bloom raggio 24. Dodici frame per variante a 1920×1080; timings ricavati dai sidecar Vulkan per frame. GPU richiesta in modalità strict `require_gpu_native`; tutti i render Vulkan misurati riportano `full_graph_native` e zero downgrade.
- Confronto CPU/software contro Vulkan con FFmpeg SSIM e PSNR sugli output renderizzati. Il controllo stima la differenza di codec/backend senza l'effetto.
- Sweep aggiuntivo sul primo clip: blur raggi 0, 1, 4, 8, 24, 48, 96; bloom raggi 0, 1, 4, 8, 10, 10.1, 16, 24, 96. Tre ripetizioni per controllo, blur 24, bloom 10, 10.1 e 24.
- Evidenze grezze temporanee: `/tmp/chronon3d-perf72-74/baseline/results.json` e `/tmp/chronon3d-perf72-74/multiclip/results.json`, più MP4 e sidecar nella stessa directory. Questi file non sono artefatti versionati.
- Validation post-fix: `/tmp/chronon3d-perf72-74-validation/{blur24-fixed,bloom24-fixed}.log`; entrambi i render hanno completato 12/12 frame con `VK_LAYER_KHRONOS_validation`, zero errori e zero downgrade.
- Benchmark lungo: `/tmp/chronon3d-perf72-74-throughput/results.json`; due run da 120 frame per effetto, 1920×1080, strict Vulkan, NVENC.
- Concurrency: `/tmp/chronon3d-perf72-74-concurrency/results.json` (due render simultanei) e `/tmp/chronon3d-perf72-74-concurrency3/results.json` (tre render simultanei), inclusi log e MP4.
- Stack effects: `/tmp/chronon3d-perf72-74-effect-stack/results.json`, con sidecar, log e MP4 per scanlines solo, bloom24 solo e bloom24+scanlines.
- Canary lifetime 100 clip sullo stesso daemon Vulkan persistente: `/tmp/chronon3d-perf72-74-100clip-corpus.json` (asset ID, local URI e SHA verificato), `/tmp/chronon3d-perf72-74-100clip-daemon/summary.json`, `daemon.log` e `decode-summary.json`.
- Matrice edge alpha/bordi/dimensioni dispari: `/tmp/chronon3d-perf72-74-edgecases/matrix-summary.json` (canvas 31×17, controllo + raggi blur 0/1/4/10/24/48/96 e bloom 0/1/4/8/10/10.1/24/96) e `/tmp/chronon3d-perf72-74-odd-fullhd/summary.json` (1919×1079, alpha 0/1 ai bordi, raggi blur 0/24/96 e bloom24).

## Pass GPU e throughput osservati

| Clip | Effetto | Pass GPU medio per frame | FPS render loop osservati | VRAM processo Chronon picco | VRAM totale picco |
| --- | --- | ---: | ---: | ---: | ---: |
| garlasco | blur 24 | 0,404 ms | 8,38 | 1.054 MiB | 9.370 MiB |
| garlasco | bloom 24 | 0,893 ms | 4,89 | 1.068 MiB | 9.361 MiB |
| home_raid | blur 24 | 0,468 ms | 16,18 | 1.158 MiB | 9.386 MiB |
| home_raid | bloom 24 | 1,055 ms | 10,14 | 1.060 MiB | 9.361 MiB |
| parliament | blur 24 | 0,468 ms | 16,75 | 1.060 MiB | 9.374 MiB |
| parliament | bloom 24 | 0,885 ms | 5,14 | 1.044 MiB | 9.375 MiB |

Gli FPS sono throughput end-to-end e variano molto; non vanno interpretati come prestazione stabile. Il pass bloom osservato include il percorso selezionato dal codice attuale: per `radius > 10` la piramide RGBA16F esistente è attiva. Nessuna soglia è stata cambiata. Differenze visive minori sono accettate se l'output resta integro e usabile; dare priorità alle fasi che assorbono circa il 50% del wall time.

### Benchmark lungo dopo il fix Vulkan

| Effetto | GPU pass medio/frame (2 run) | Render loop (2 run) | FPS render loop | VRAM Chronon picco | VRAM totale picco |
| --- | ---: | ---: | ---: | ---: | ---: |
| blur 24 | 0,387–0,435 ms | 0,877–1,216 s / 120 frame | 98,7–136,9 | 1.168–1.172 MiB | 9.085–9.093 MiB |
| bloom 24 | 0,904–2,312 ms | 2,325–2,797 s / 120 frame | 42,9–51,6 | 1.156–1.168 MiB | 9.065–9.133 MiB |

Ollama/Whisper e i daemon Chronon erano ancora attivi, quindi il dato aggregato e gli FPS non certificano una concurrency target. I pass misurati rappresentano circa il 4–10% del tempo per frame nei rispettivi render loop: questi due kernel da soli non spiegano un collo di bottiglia del 50%. I dati attuali non giustificano una modifica agli shader; per individuare il grosso del costo serve una traccia di episodio/render completo che attribuisca il tempo a decode, compositing, interop, encode e altre fasi.

### Prova di concurrency 1/2/3

| Render simultanei | Frame completati per job | Picco memoria GPU totale | Tempo render loop osservato | Esito |
| ---: | ---: | ---: | --- | --- |
| 2 | 120 + 120 | 10.047 MiB | blur 1,350 s; bloom 2,467 s | exit 0; entrambi gli MP4 decodificabili |
| 3 | 120 × 3 | 11.429 MiB | blur 2,111 s e 3,333 s; bloom 5,326 s | exit 0; tre MP4 decodificabili |

Il campione a tre job dimostra che questo carico breve strict-Vulkan non va in OOM e rimane sotto 12 GiB di uso GPU totale, con Ollama/Whisper e i tre daemon presenti. Il bloom rallenta nettamente quando la GPU è condivisa. È un'indicazione positiva per una terza lane, non un certificato per job lunghi, mix di effetti arbitrario, recovery/cancel o admission della configurazione RenderingGen: questi render sono stati lanciati direttamente dalla CLI.

### Profilo dello stack bloom + scanlines

| Stack 1080p | GPU pass medi/frame | P95 GPU pass | Render loop | Frame P95 |
| --- | --- | --- | ---: | ---: |
| scanlines | color_adjust 0,160 ms; composite 0,515 ms | 0,169 + 0,539 ms | 1,426 s / 120 frame (84,1 FPS) | 29,3 ms |
| bloom24 | bloom 1,631 ms; composite 0,517 ms | 3,373 + 0,541 ms | 2,582 s / 120 frame (46,5 FPS) | 38,9 ms |
| bloom24 + scanlines | bloom 0,887 ms; color_adjust 0,176 ms; composite 0,511 ms | 0,909 + 0,179 + 0,529 ms | 2,897 s / 120 frame (41,4 FPS) | 41,5 ms |

Ogni stack è stato renderizzato una volta; la variabilità tra il run bloom isolato e il run combinato è evidente, quindi non tratto la differenza come un effetto causale. Nel run combinato gli effetti GPU sommano ~1,06 ms/frame (~4,4% del render loop medio); anche includendo composite, i pass misurati sono ~1,57 ms (~6,5%). `scanlines` è implementato come `color_adjust`, non come un pass che costa decine di ms. Nel sidecar dello stesso run, graph prepare totalizza 47,67 ms, submit CPU Vulkan 10,20 ms, attese CPU 6,16 ms e surface management 1,13 ms su 120 frame: circa 65 ms registrati contro 2,90 s di render loop (~2,2%; somma indicativa delle voci, non una misura separata di tempo seriale). Il costo osservato di prepare/dispatch/handle non sostiene una pool/fusione per risparmiare tempo in questo caso. Il singolo run non basta da solo per attribuzione causale, ma indica che questi stack non sono il collo di bottiglia dominante.

### Trace di episodio reale e admission

La ricevuta live già persistita per `garlasco_ep03_pedali_settembre_2007_v3` (`job_1797289718198708783_bfd74e99`, correlazione `garlasco-ep03-pedali-settembre-2007-v3`) è stata riletta da `GET /api/jobs/{id}/full` il 2026-12-18. Il job risulta `SUCCEEDED`, `final_video_delivered=true`, `drive_publication=published`; la configurazione richiedeva background `blur_source` a raggio 24. La ricevuta contiene 42 record `localized_renders`, tutti `chronon_vulkan`, ma tutti hanno `render_source=deterministic_render_cache` e `reused=true`. I 24.696 frame e le metriche reported (`work_ms=7.743`, `wall_ms=96.002`, concurrency 2, P50 item 145 ms / P95 359 ms) descrivono quindi il percorso cache del job, non render GPU freschi. Questi dati sono esclusi dalla stima di throughput/tempo GPU; la trace è valida per il wall time end-to-end e la pubblicazione dell'episodio.

La fase più lunga nell'episodio è `audio_compile` (119,193 s, 35,2%), seguita da `remote_final_job` (117,988 s, 34,8%) e `voiceover` (100,668 s, 29,7%). Nessuna singola fase raggiunge il 50%. La ricevuta attribuisce il remote final job a 58 s di coda Master, 37 s di execution Master, 22,455 s di handoff e 95,328 s di wait locale; non sono additivi tra loro. Il worker remoto non ha riportato frame o tempi encode (`frames=0`, `encode_ms=0`), quindi quella ricevuta non fornisce picco VRAM o breakdown GPU del final job. L'admission RenderingGen è stata misurata con un canary fresco separato, descritto sotto. L'evidenza API sanitizzata dell'episodio è in [`chronon3d-real-episode-trace-20261218.json`](chronon3d-real-episode-trace-20261218.json).

Un canary fresco RenderingGen con 5 clip, cache-bust, concorrenza 3 e `final_job=false` è stato effettivamente inviato (`job_1797605694704695630_8bdb2321`, `/tmp/chronon3d-rg-fresh-5clip-20261218-job.log`). I campioni `nvidia-smi` ogni secondo (`/tmp/chronon3d-rg-fresh-5clip-20261218-gpu-samples.tsv`) coprono 121 punti in 132 s; i tre daemon Chronon hanno superato l'idle in 77 campioni. Picco osservato per daemon: 1.729 MiB; picco combinato dei tre: 5.103 MiB. Il massimo della memoria totale riportata da `nvidia-smi` durante l'attività Chronon è 8.279 MiB, con utilizzo GPU 78%; al campione del massimo ogni daemon era a 867 MiB e Ollama/Whisper erano anch'essi attivi. È quindi una misura di picco VRAM nel canary concorrente, non un budget isolato o headroom controllato. Il job è poi fallito in `GENERATING_VOICEOVERS`: la TTS della scena 1 durava 14,4 s contro 10 s di finestra sorgente. Non ha prodotto una ricevuta di render completato né metriche utilizzabili di throughput; l'attività GPU conferma render freschi avviati, ma non chiude l'acceptance end-to-end. Un secondo payload è stato respinto nel render perché la durata massima della scena (58 s) superava la finestra sorgente disponibile (57 s). Il primo payload longform era stato inoltre fermato da preflight.

Due payload intermedi non hanno raggiunto il renderer: quello solo cutaway/no-voiceover è stato rifiutato in `GENERATING_SCENE_TEXT` con `EMPTY_RESULT`; quello con clip brevi è stato fermato in `GENERATING_VOICEOVERS` perché la TTS ha prodotto 12,048 s per una finestra sorgente da 9 s. Il successivo canary ha usato clip profiled da 32–36 s, sottotitoli disabilitati e sfondo nero locale. Una prima run ha completato 5/5 render ma è fallita in audio finale sul default Drive `drive-background-02` (404); impostando lo sfondo locale nero e un nuovo fingerprint blur25, la run successiva è riuscita con 5/5 render freschi.

La run fresca riuscita è `job_1797607470735688854_8e8dc585`: `render_source=fresh_gpu` su tutte le cinque clip, zero cache reuse, 4.080 frame totali, concorrenza 3, `render_metrics.wall_ms=172.040`, `work_ms=657.629`. Il throughput aggregato per wall è 23,72 frame/s; le durate per elemento sono 102,1–172,0 s. Tutti i cinque MP4 localized sono 1920×1080/24 fps, con conteggio frame e SHA-256 uguali alla receipt, e decodificano interamente. Uno spot check del risultato blur25 non mostra corruzioni evidenti; non è stata richiesta parità estetica. Anche il video finale locale (41,784 s, 1920×1080/24 fps) ha hash corrispondente e decodifica completa; `final_job=false`, nessuna pubblicazione Drive.

Il campionamento `nvidia-smi` della run blur25 copre i primi 102 dei 172 s del fanout: picco osservato 1.661 MiB per daemon, 4.949 MiB combinati e 5.227 MiB GPU totali durante il lavoro Chronon; utilizzo GPU massimo osservato 35%. La run fresca blur24 precedente è stata campionata per l'intero intervallo (209 punti/229 s) e ha raggiunto 1.949/1.661/1.925 MiB sui tre daemon, 5.093 MiB combinati, 5.227 MiB GPU totali e 34% di utilizzo durante il render. Il 100% di utilizzo visto in alcuni campioni era prima dell'attività Chronon e non è attribuito a questo workload. La receipt completa, i frame/hashes, i tempi e l'ambito dei campioni sono in [`chronon3d-renderinggen-fresh-canary-20261218.json`](chronon3d-renderinggen-fresh-canary-20261218.json).

Per #74, nei log Vulkan a 120 frame il numero di immagini fisiche/VMA resta costante per job: blur 20, bloom24 24, bloom+scanlines 25; le superfici logiche create/rilasciate crescono con i frame, mentre `vram_bytes` resta rispettivamente a ~600, ~595 e ~630 MB. Questo prova un working set fisico limitato nei campioni; non prova che il costo CPU di creazione degli handle sia trascurabile, ma smentisce l'ipotesi che venga allocata una nuova immagine fisica RGBA32F ad ogni effetto/frame. Misurare il costo handle/dispatch prima di introdurre un altro pool.

### Canary consecutivo su 100 clip

Il runbook del catalogo ha fornito 100 asset YouTube con `has_local_file=true`; per ogni asset sono stati letti i dettagli correnti e verificati path e SHA-256. Un daemon Chronon isolato con `VK_LAYER_KHRONOS_validation` ha poi processato 100 job video distinti, uno per clip, con bloom raggio 24, strict Vulkan/native, in tre `RENDER_BATCH` consecutivi (2 + 64 + 34 job) sullo stesso processo persistente. Tutti i 100 piani riportano `required_gpu_native_full_graph`, senza fallback/downgrade; 100/100 job `ok`; zero validation error/warning, zero device lost, picco GPU totale 8.843 MiB, peak RSS daemon 1.299.604 KiB (il pilot separato da 2 job aveva 1.291.352 KiB). Tutti i 100 MP4 sono stati decodificati completamente e contengono il frame atteso. Sui 100 sidecar il pass bloom ha P50 0,9014 ms e P95 0,9109 ms/frame (max 2,9586 ms); composite P50 0,5291 e P95 0,5570 ms. Il timing end-to-end del primo frame è cold e non va usato come throughput steady-state. Questo chiude il canary lifetime/leak del percorso testato; cancel e device loss indotto restano fuori scope del canary.

### Bordi, alpha e raggi estremi

Sul fixture RGBA 31×17 sono passati 16/16 casi con output raw GPU-native della dimensione attesa e zero validation finding: controllo; blur 0/1/4/10/24/48/96; bloom 0/1/4/8/10/10,1/24/96. Il kernel blur 96 su un canvas più stretto del raggio riduce l'alpha del pattern quasi a zero, come atteso dalla diffusione su un'immagine minuscola; non è un frame corrotto. Sul fixture 1919×1079 con alpha 0/1 ai bordi, controllo, blur 0/24/96 e bloom24 hanno passato 5/5; output raw 8.282.404 B (esattamente 1919×1079×4), input alpha 0/1/255 e zero validation finding. Pass GPU blur96 3,836 ms e bloom24 0,722 ms su questo singolo frame. Questi test dimostrano limiti, bounds e vita immagine su Vulkan; non sono un golden di parità estetica.

## Differenza visiva software/Vulkan (diagnostica)

Il precedente gate suggerito SSIM ≥ 0,995 è ritirato su richiesta utente. Differenze estetiche minori sono accettabili; le metriche sotto quantificano la differenza dal percorso software, ma non sono da sole un fallimento. Restano da escludere artefatti e risultati inutilizzabili.

| Clip | Controllo SSIM / PSNR | Blur 24 SSIM / PSNR | Bloom 24 SSIM / PSNR |
| --- | ---: | ---: | ---: |
| garlasco | 0,996135 / 45,95 dB | 0,943619 / 21,59 dB | 0,546723 / 13,15 dB |
| home_raid | 0,998326 / 53,28 dB | 0,901872 / 15,21 dB | 0,686803 / 8,96 dB |
| parliament | 0,996518 / 47,36 dB | 0,945312 / 20,09 dB | 0,597581 / 11,52 dB |

Sul primo clip anche blur 4/8 ottiene SSIM 0,875218/0,919799. Bloom raggi 0/10/24 ottiene 0,800221/0,793571/0,546723. Spegnere `CHRONON3D_BLUR_HALF_RES` non ha corretto la differenza del blur 24. Da rivedere solo se produce artefatti o rende l'effetto inutilizzabile; non si investe tempo per ottenere pixel-identità. È stato fatto uno spot check di un frame per effetto, senza golden approvato né revisione visiva estesa.

## VRAM e validità del throughput

Durante i render multi-clip la memoria GPU totale è salita da un idle osservato di circa 1.481 MiB a 9.200–9.386 MiB. Nello stesso periodo erano attivi Ollama (`llama-server`, circa 5.392 MiB), due processi Whisper (circa 2.290 MiB e 168 MiB) e tre daemon Chronon (circa 121 MiB ciascuno). La memoria del solo processo Chronon è stata misurata, ma il picco aggregato non è attribuibile a una lane o a un carico controllato.

I primi confronti erano brevi (12 frame) e alcuni render software hanno segnalato downgrade sotto carico concorrente. Il benchmark successivo dura 120 frame per run ma mantiene contesa esterna. Pertanto:

- **Pass GPU per-frame:** misurati su tre clip; Vulkan full-graph native senza downgrade.
- **Validazione qualità:** SSIM/PSNR sono diagnostici, senza gate estetico. I cinque render freschi RenderingGen e il video finale hanno hash corrispondenti, risoluzione/frame rate e decode completi; non si richiede identità pixel-per-pixel.
- **Vulkan validation layer/lifetime immagine importata:** blur24 e bloom24 post-fix hanno completato 12/12 frame senza errori o downgrade; inoltre 100 job bloom24 su asset distinti nello stesso daemon persistente hanno completato senza validation error/warning o device lost. Cancel e device-loss indotto non sono coperti.
- **VRAM di processo:** misurata sui campioni; budget e headroom del workload non certificati.
- **VRAM aggregata e throughput:** misurati con 1/2/3 CLI concorrenti; a tre job il picco è 11.429 MiB e tutti i render terminano. Misurato anche un fanout fresco RenderingGen a concorrenza 3: 5/5 cache miss, 4.080 frame, 23,72 frame/s aggregati per wall, fino a 5.227 MiB GPU totali mentre Chronon era attivo. La trace episodio reale mantiene valore per wall time e pubblicazione, ma i suoi 42 render in cache non sono usati per throughput GPU.
- **#74 lifetime Vulkan/pool/fusion/FP16:** il working set fisico è bounded nei campioni e il costo registrato di prepare/dispatch/handle nello stack è circa il 2,2% del loop; non emerge un caso prestazionale per aggiungere pool/fusione/FP16. Nessuna modifica a scratch lifetime o agli shader è stata fatta.

## Checklist residua

- [x] Registrare timestamp per-pass blur/bloom e controllo su tre clip.
- [x] Eseguire confronto qualità CPU/Vulkan e misurare VRAM/FPS; riportare i fallimenti e la contaminazione.
- [x] Registrare SSIM/PSNR come diagnostica; il gate di pixel-parità ≥ 0,995 è ritirato. Da segnalare solo artefatti o perdita di usabilità.
- [x] Controllo spot dei frame blur/bloom e decodifica completa dei due MP4 da 120 frame: nessun frame corrotto/torn o errore di decodifica. L'aspetto bloom è più intenso del sorgente; registrato come differenza visiva, non come problema di integrità.
- [x] Profilare un render stack 1080p bloom+scanlines con timestamp GPU, P95 per pass, frame P95, throughput e working set Vulkan; i pass effetti osservati non sono dominanti.
- [x] Catturare una trace end-to-end di un episodio reale: Garlasco ep. 3, 338,8 s wall. Fasi maggiori: audio_compile 35,2%, remote_final_job 34,8%, voiceover 29,7%; nessuna è al 50%. I 42 localized render Vulkan blur24 erano tutti cache reuse; dettagli nella trace API sanitizzata.
- [x] Provare 2 e 3 render strict-Vulkan simultanei, 120 frame ciascuno: nessun OOM e picco totale 10.047/11.429 MiB; tutti gli output decodificabili.
- [x] Eseguire un job fresco attraverso l'admission RenderingGen con cache miss espliciti: job blur25 `job_1797607470735688854_8e8dc585`, 5/5 `fresh_gpu`, 4.080 frame, concurrency 3, wall 172,040 ms, work 657,629 ms e ~23,72 FPS aggregati. Misurare VRAM per processo/daemon/lane; verificare gli hash e decodificare integralmente i cinque output e l'MP4 locale finale. Evidenza completa in [`chronon3d-renderinggen-fresh-canary-20261218.json`](chronon3d-renderinggen-fresh-canary-20261218.json).
- [x] Misurare VRAM aggregata e throughput con 1/2/3 CLI simultanee, 120 frame per job: nessun OOM e picco totale 10.047/11.429 MiB; tutti gli output decodificabili.
- [x] Verificare bounded physical image working set e attribuire il costo CPU osservabile nel benchmark 120-frame: 20–25 VMA allocation fisiche stabili; prepare/submit/wait/surface management circa 65 ms su 2,90 s nel run bloom+scanlines (~2,2%). Il dato non giustifica pool/fusione/FP16 per prestazioni su questo stack. Cancel/error/device loss indotto e rollback restano fuori dai test effettuati.
- [x] Eseguire Vulkan validation layer su blur24 e bloom24 dopo il fix: entrambi 12/12 frame, zero errori.
- [x] Eseguire canary su 100 asset distinti nello stesso daemon persistente, bloom24 strict Vulkan: 100/100 full-graph native, job e MP4 validi; zero validation error/warning e device lost. Per-pass P50/P95 registrati.
- [x] Estendere Vulkan validation a alpha/bordi, dimensione dispari 1919×1079 e raggi blur 0/1/4/10/24/48/96 + bloom fino a 96: 21/21 casi raw output riusciti senza errori.
