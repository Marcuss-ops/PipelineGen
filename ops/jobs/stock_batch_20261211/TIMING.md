# Stock batch 2026-12-11 — tempi misurati

Run `POST /api/stock-pipeline/run` eseguiti uno alla volta, 12 clip × 4 s
(48 s) per sorgente, `download_mode: sections_only`, durate e titoli forniti
dal chiamante.

| Gruppo | Payload | Job | Destinazione | Sorgenti | Clip | Esito |
|---|---|---|---|---|---:|---:|---|
| Fedez / Ferragni | `../fedez_ferragni_stock_20261211/fedez.stock-run.json` | `job_1796997429620526494_9da0490c` | `Clips/Saggezza/Fedez e Chiara Ferragni/20261211-stock` (`1axXur8bRDsacFUz6CU3ygMD2SaF-aGch`) | 11 | 132 | SUCCEEDED |
| Briatore / Gregoraci | `../briatore_gregoraci_stock_20261211/briatore-gregoraci.stock-run.json` | `job_1796998397623781919_bcf3a60b` | `Clips/Saggezza/Flavio Briatore e Elisabetta Gregoraci/20261211-stock` (`1JgI4jFbc0calZ6cvhSkm6LO9hGnv8axJ`) | 14 | 168 | SUCCEEDED |
| Bonolis / Bruganelli | `../bonolis_bruganelli_stock_20261211/bonolis-bruganelli.stock-run.json` | `job_1797000284634871482_4dd65018` | `Clips/Saggezza/Paolo Bonolis e Sonia Bruganelli` (`1YCpjQkr2NK6fVPW2qqxgkOZSD8lLvurs`) | 14 | 168 | SUCCEEDED |
| Gerry Scotti | `../gerry_scotti_stock_20261211/gerry-scotti.stock-run.json` | `job_1797001150917035809_1cc3d5da` + retry `job_1797005038285814457_29443493` | `Clips/Saggezza/Gerry Scotti` (`1VdNvTotwE6QqjzI54IIZSgDWDzXbGHwE`) | 12 | 144 (132 + 12 retry) | SUCCEEDED |
| Costanzo / De Filippi | `../costanzo_de_filippi_stock_20261211/costanzo-de-filippi.stock-run.json` | `job_1797003325257696684_7cf5f508` | `Clips/Saggezza/Maurizio Costanzo e Maria De Filippi` (`1gTAKwloNIM61bbQuu6wsS_dHGFwf0-eX`) | 12 | 144 | SUCCEEDED |
| Silvio Berlusconi | `../berlusconi_stock_20261211/berlusconi.stock-run.json` | `job_1797004202131875467_69968754` + retry `job_1797004804355119869_b72f2917` | `Clips/Saggezza/Silvio Berlusconi` (`1PcTxyVgtbZXA6yqDkKMx14JsaTQSN3Aq`) | 12 | 144 (120 + 24 retry) | SUCCEEDED |

Destinazione su sottocartella datata per i primi due batch (Fedez, Briatore): la
fase `reconcilePublishedDestination` rimuove dalla cartella di destinazione gli
artefatti pipeline-owned non presenti nel nuovo piano, quindi pubblicare
direttamente in una cartella con clip preesistenti le esporrebbe alla GC.
Per Bonolis, Scotti, Costanzo e Berlusconi la cartella di destinazione era
nuova e vuota, quindi la publish è andata direttamente nella cartella del
gruppo senza sottocartella. Verificato: i 101 file tclip in
`Fedez e Chiara Ferragni` sono rimasti intatti.

Fonti RAI escluse per copyright (vincolo esplicito): per ogni gruppo sono stati
usati solo canali non-RAI (NOVE, Fanpage, Il Fatto Quotidiano, Mediaset
Infinity, La7, Radio 105, BBC, AC Milan, radio/podcast, reupload).

Esclusi/mancanti (misurati con `yt-dlp --print duration`):
- Fedez: `yb2SMVgbs1g`, `rpfEDcn4qTU`, `KC_UcJPik9U` (non disponibili nella
  regione del server), `HGP-Tlyyyaw` (bloccato da claim Sky), `NWvk50T57Jw`
  (36 s: non soddisfa il contratto 12 × 4 s = 48 s per sorgente).
- Scotti: `gCgvYxCLYWc` (157 s) scartata: `PARTIAL run — publishing staged
  sources only`, 11/12 sorgenti.
- Berlusconi: `ZnWJz3R7vlE` e `w1GLJN66aGQ` scartate con lo stesso meccanismo
  (`PARTIAL run`, 10/12). Causa riprodotta fuori dal pipeline: il download
  della sezione con `scripts/yt-dlp-pipeline --download-sections` fallisce con
  `ERROR: ffmpeg exited with code -11` (SIGSEGV) su entrambe, in modo
  deterministico. Non è un claim né un problema di disponibilità.

## Retry delle sorgenti scartate

`reconcilePublishedDestination` rende rischioso rifare la run completa nello
stesso folder con una lista diversa, quindi il retry è una run separata, con la
sola sorgente mancante, pubblicata in una sottocartella `20261211-retry`:

| Batch | Job retry | Folder retry | Sorgente | Clip | Wall |
|---|---|---|---|---:|---:|
| Gerry Scotti | `job_1797005038285814457_29443493` | `20261211-retry` (`1U7rwmQui6l3DRkWcJo_krYYCuDsMftHc`) | `gCgvYxCLYWc` | 12 | 100 s |
| Silvio Berlusconi | `job_1797004804355119869_b72f2917` | `20261211-retry` (`17dwwf2SERtE1SJgI3Olp0BricqnJ1GN6`) | `ZnWJz3R7vlE`, `w1GLJN66aGQ` | 24 | 187 s |

Funziona perché il retry trova la sorgente intera già materializzata nella
cache cross-run (`stock source warm`) e quindi evita il download della sezione
che crasha. Vale come workaround, non come fix: la causa (ffmpeg -11 sul taglio
di sezione di quelle due sorgenti) resta aperta.

## Tempi per run

| Misura | Fedez | Briatore | Bonolis | Scotti | Costanzo | Berlusconi |
|---|---:|---:|---:|---:|---:|---:|
| wall (claim → SUCCEEDED) | 933 s | 783 s | 857 s | 836 s | 820 s | 509 s |
| attribuito | 583 s | 529 s | 554 s | 612 s | 544 s | 297 s |
| non attribuito | 270 s (28,9%) | 175 s (22,4%) | 222 s (25,9%) | 133 s (15,9%) | 204 s (24,9%) | 153 s (30,1%) |
| `stock.duration_probe` | 47 s | 51 s | 49 s | 81 s | 35 s | 32 s |
| `stock.stage_sources` (critical path) | 341 s (36,5%) | 307 s (39,1%) | 314 s (36,6%) | 352 s (42,1%) | 289 s (35,2%) | 141 s (27,7%) |
| `stock.extract` (lavoro cumulato) | 764 s | 661 s | 751 s | 619 s | 941 s | 441 s |
| `stock.publish` (critical path) | 2 s | 2 s | 2 s | 2 s | 2 s | 2 s |
| `stock.finalize` | 1 s | 2 s | 2 s | 2 s | 2 s | 2 s |
| clip | 132 | 168 | 168 | 132 | 144 | 120 |
| s/clip end-to-end | 7,1 | 4,7 | 5,1 | 6,3 | 5,7 | 4,2 |

Operazioni (lavoro cumulato, concorrenza inclusa):

| Operazione | Fedez | Briatore | Bonolis | Scotti | Costanzo | Berlusconi |
|---|---|---|---|---|---|---|
| `youtube.download` | 11 chiamate, 1.809 s | 14, 1.550 s | 14, 1.620 s | 12, 1.798 s | 12, 1.524 s | 12, 658 s |
| `ffmpeg.cut` | 11, 756 s | 14, 660 s | 14, 747 s | 11, 612 s | 12, 910 s | 10, 428 s |
| `drive.upload` | 133, 427 s | 169, 477 s | 169, 491 s | 133, 502 s | 145, 420 s | 121, 311 s |
| `drive_publish` | 134, 391 s | 170, 420 s | 170, 461 s | 134, 496 s | 146, 394 s | 122, 309 s |

`calls` di `ffmpeg.cut`/`youtube.download` conta le sorgenti lavorate (una
chiamata per sorgente, N clip dentro), non le clip.

## Dove si perde tempo

1. **`stock.stage_sources` è il bottleneck dichiarato** (35–42% su cinque run su
   sei): 111–164 s per scaricare una sezione da 48 s. Il costo è dominato da
   avvio yt-dlp, POT/JS e pacing, non dai byte. `max_concurrent_stock_downloads`
   e `youtube_global_concurrency` sono allo stesso valore (6): alzarli insieme è
   l'unico modo di guadagnare su questo step.
2. **`stock.extract` è il blocco più grande sul wall** quando il critical path
   passa da lì (Costanzo 941 s cumulati): 4–6 s di FFmpeg + ~3 s di upload per
   clip, con `max_concurrent_stock_cuts: 5`.
3. **`stock.duration_probe` (32–81 s) è pagato anche con durate e titoli già
   forniti**, perché `skip_unavailable_sources: true` forza il probe di ogni URL
   come unico controllo geo pre-download. Togliendo quel flag su liste già
   verificate il probe viene saltato del tutto.
4. **Non attribuito (133–270 s)**: è il lavoro di orchestrazione e salvataggio
   per clip (cut → upload → `stock.database_save` → index) tra le operazioni
   strumentate, non una coda finale.
5. **`stock.publish` non è un bottleneck** (2 s sul critical path): gli upload
   scorrono durante `extract`.
6. **`stage_sources` non è l'unico rischio di resa**: il download manuale della
   sezione via `scripts/yt-dlp-pipeline` può fallire con `ffmpeg exited with code
   -11`, e in quel caso la run pubblica solo le sorgenti staged (`PARTIAL run`)
   invece di fallire: 132/168 e 120/144 clip sono il risultato della run
   principale, recuperati poi con le run di retry (100–187 s per 12–24 clip).
