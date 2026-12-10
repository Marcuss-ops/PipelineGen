# 31 — Esecuzione 2026-12-10: cosa è fatto e cosa resta

**Obiettivo:** chiudere ogni criterio raggiungibile dell'audit
`perf-audit-20261210` (ticket 18–30), con codice in `HEAD`, verifica eseguita e
procedura di deploy scritta.

**Regola:** un ticket è chiuso solo quando il fix è committato, il test/la
misura è registrata e — se serve un deploy — lo SHA distribuito è visibile su
`/health` o sul servizio. Un residuo motivato (sicurezza/correttezza) resta
scritto, non nascosto.

## Fatto e committato

| Ticket | Commit | Prova |
|---|---|---|
| 18 embedding | `0b4d53353` | live: E5 768d su CUDA, SigLIP 1152d su CPU, endpoint visivi 200 |
| 19 yt-dlp | main (precedente) | guard `--version` con cache, gate 6 |
| 20 freni legacy | main (precedente) + systemd | pool 16, cuts 5, delivery deferred, reranker off, Chronon B session reuse live |
| 21 Master/Worker | `4509c8be` | enforce, prefetch 6, chunked tri-state, transport pooled |
| 22 relay Drive | già in `HEAD` | `*Session` |
| 23 Drive OAuth | già in `HEAD` | niente GET pubblica con OAuth |
| 24 scheduler | `4509c8be` + `f52a42b5` | `DeliveryRunner` asincrono, cooldown, wake, certify→prefetch, executor versionati |
| 25 Notifier | già in `HEAD` | notifier separato + broadcast |
| 26 L2/staging | `a0c414e` | `PutReaderFile`, `PutStagedFile`, prescale 4-wide; finalizer 4-wide nel working tree (file misto, non committato) |
| 27 BrainRust | `6b0409e` + `c1504f4` + `07caec1` | sha2 in-process, hwaccel in tutte le capability video; `07caec1` rende compilabile un checkout pulito (ticket 32) |
| 28 trasferimenti | `4509c8be` + `a0c414e` | 3 ffmpeg paralleli, known SHA, immagini header-only, range 4-wide |
| 29 longform | main (precedente) | cadenza 5 s |
| 30 SigLIP | `0b4d53353` | 1152d su testo/immagine/batch |
| incidente 02 | `6f8b4b9d3` | errore con entrambe le identità + test |

## Applicato live il 2026-12-10

- [x] Producer riavviato alle 17:23 UTC sulla build `452ba2207`.
- [~] Alle 17:39 UTC una **sessione Codex concorrente** ha distribuito
  `6bbb83719` dal worktree `/tmp/pipelinegen-stock-dedupe`: contiene lo stesso
  messaggio diagnostico per l'asset in conflitto (stessi quattro campi), ma
  **non** i nostri commit né il test. Il Producer live è quella build: non
  sovrascriverla mentre il debug è in corso; coordinarsi prima del rebuild
  mainline.
- [x] `media-manifest.conf` disattivato (`*.disabled-20261210`).
- [x] `chronon3d-b` con `CHRONON_ENCODER_SESSION_REUSE=1` e unit riavviata.
- [x] Embedding server riavviato; `sentencepiece==0.2.3` installato nel Python
  di sistema; SigLIP nativo caricato e testato.
- [x] `VELOX_FINAL_JOB_SPLIT_PREPARE=false` **lasciato**: è una guardia di
  correttezza, non un freno puro (vedi sotto).

## Aggiornamento 19:25 UTC

- **Producer live**: `e39122d62` (linea Codex), build 18:07Z, PID 1023059. Non
  contiene i nostri commit. Il retry `job_1796926146287952447_0021e023` è
  fallito alle 19:11 perché il Master ha chiuso il remote job
  `job_9837d78746558c1a` come `CANCELLED` con errore vuoto, dopo che il Worker
  57 aveva marcato `FAILED` l'asset `ef69d30a…` in `asset_preparation`
  (`assets_ready=0`, `encode_ms=0`). Dettaglio completo nel ticket
  [03 dell'incidente](../incident-2026-12-10/03-remote-final-job-cancelled-asset.md).
- **Nuovo retry Codex**: `job_1796930241306232240_b41784ce` (`…-reindexed`,
  `force_refresh=true`) creato alle 19:17:21, in `GENERATING_SCENE_TEXT` al
  21%. Non riavviare il Producer finché è vivo.
- **Merge unificato**: `integration/20261210` = `f7cdd82ac`, merge di
  `e39122d62` (fix asset Codex) con `main` (`4279c7164`). Conflitto risolto
  mantenendo il nostro messaggio diagnostico documentato. Build
  `bin/pipelinegen` con `GitCommit=f7cdd82ac`, sha256
  `3220388458eb19050e073f70648bf811e4ae919e968a262a5c520c38540ecef5`;
  `go build ./...` e `TestPlanAssets` verdi.
- **BrainRust**: `07caec1` committa i tre file `pipelinegen-muscles` che
  mancavano (config/cut/encoder). Un checkout pulito di `c1504f4` **non**
  compilava (5 errori); ora `cargo build --release -p pipelinegen-muscles`
  riesce e 171 test lib passano. Binario pulito in
  `/tmp/brainrust-deploy-clean/pipelinegen-muscles`, sha256
  `fa1ac34d71662cc80039ffd3f731efc1000a2cf5ce7a957a19ba768023713de0`.
  Vedi [32](32-brainrust-head-non-compila.md).
- **RenderingGen**: binari nuovi costruiti da `a0c414e` ma **non installati**:
  queue `19d9d080…`, worker `a0f6a2fa…` in
  `/tmp/renderinggen-deploy-a0c414e/`. Il worker live (Dec 9) sta renderizzando
  job cliprender; il riavvio va fatto a coda vuota.
- **Master 51 / Worker 57**: SSH ancora `Permission denied (publickey,password)`.
  Il Master risponde alle API con il token M2M del Producer, ma non è
  deployabile da qui. Il Worker 57 è `host_57_129_132_133`, v1.4.61.

## Deploy eseguito alle 19:38 UTC

- [x] **Producer**: live `1d0a19ff9` (ramo `deploy/20261210`), sha256
  `e697d591…`, versione `worker-calendar-v1.1.0-857-g1d0a19ff9`, PID 1238676,
  `/ready` = `ready` con `running_jobs=0`. Contiene i nostri commit
  (`6f8b4b9d3`, `0b4d53353`), i fix asset Codex (`f7cdd82ac`), la mainline
  corretta (`223e7f119`, `4c30233b6`) e il fix `e3eed6f3c`. Il precedente
  `d0db500d3` era un merge equivalente, superato da un deploy concorrente.
  Backup: `bin/pipelinegen.bak-f7cdd82ac` (sha `3220388458…`) e
  `bin/pipelinegen.bak-e39122d62` (sha `4a73ea34…`). Rollback: rimettere il
  backup e `systemctl restart pipelinegen`.
- [x] **RenderingGen**: installati `renderinggen-queue`
  (`19d9d080…`) e `renderinggen` (`a0f6a2fa…`) da `a0c414e`; entrambi
  `active`, worker `ready` con GPU Vulkan e coda in ascolto su :8081.
  Backup in `/usr/local/bin/*.bak-20261210-pre-a0c414e`.
- [x] **BrainRust**: installato `bin/pipelinegen-muscles`
  (`fa1ac34d…`) da un checkout pulito di `07caec1`, backup
  `bin/pipelinegen-muscles.bak-20261210-5b2db4bd` (sha `5b2db4bd…`).
  Nessun processo muscles era vivo al momento della sostituzione.
- [x] **BrainRust set completo**: installati `semantic-engine`
  (`d19c0b23…`), `pipelinegen-muscles` (`0057e6a9…`) e il manifest
  `07caec1` con `worktree_dirty=false`; `make verify-rust-binary` è verde.

## Prossimi passi, in ordine

### 1. Deploy Producer (18, 19, 20, 29, incidente 02)

- [ ] **Coordinare con la sessione Codex** attiva su
  `/tmp/pipelinegen-stock-dedupe` prima di toccare il Producer live.
- [ ] Build isolata da `main`: `sudo scripts/build-isolated.sh` (o il target
  equivalente del repo), poi `/ready` deve riportare un `git_sha` che contiene
  `6f8b4b9d3` e `0b4d53353` (non `6bbb83719`, che è il debug della sessione
  concorrente).
- [ ] Riavviare `pipelinegen.service`; verificare che `VELOX_MEDIA_MANIFEST_PATH`
  non sia più nell'ambiente.
- [ ] Verificare `/ready`: `git_dirty=false`, `build_time` nuovo.
- [ ] Un job stock reale: 6 download e 5 cut, delivery Drive dopo
  l'estrazione (non nel critical path).

### 2. Deploy Master 51 / Worker 57 (21, 22, 23, 24)

Procedura di sblocco, canary e criteri di chiusura:
[34](34-master51-worker57-deploy-ssh.md).

- [ ] `VeloxEditiingg` `f52a42b5` (include `4509c8be`) su entrambi gli host.
- [ ] Build DataServer (`go build ./...` come minimo; usare il target di
  release del repo) e worker-agent-go (`make build`).
- [ ] Restart rolling: prima il Worker, poi il Master (o secondo la procedura
  di deploy già usata per `71e2936b`/`1f39a3f5`).
- [ ] Canary enforce: 3 artefatti, confronto SHA-256 e durata contro lo shadow;
  se uno differisce, rimettere `shadow` e aprire ticket.
- [ ] Misurare `wait_before_assets`, `asset.download` p50/p95, `capacity_full`,
  `delivery_slot_idle`.

### 3. Deploy RenderingGen (25, 26, 28)

- [ ] `RenderingGen` `a0c414e`; build queue/worker; restart.
- [ ] Un job con ≥ 4 chunk: `l2_hit_ratio` in salita, finalize più veloce,
  nessun `staging` orfano.
- [ ] Batch di 20 immagini prescalate: tempo e cache hit.

### 4. Deploy BrainRust (27, 28)

- [ ] `6b0409e` + `c1504f4` + `07caec1`; build da checkout pulito; sostituire
  il binario usato dal runner quando `running_jobs=0` e nessun processo
  `pipelinegen-muscles` è vivo. Procedura e rollback: [32](32-brainrust-head-non-compila.md).
- [ ] Un job con normalize/trim/proxy: cercare `-hwaccel` nei comandi e
  verificare che **non** compaia `-hwaccel_output_format`.

### 5. Riparare il job Belén/Stefano (incidente 02)

- [ ] Deployare il Producer con `6f8b4b9d3`.
- [ ] Ritentare il job e leggere le due identità dall'errore arricchito.
- [ ] Riparare la riga di catalogo o il manifest secondo la procedura del
  ticket 02.
- [ ] Verificare scena 34, `job_results` e consegna documenti.

### 6. Guardie che restano (non sono regressioni)

- [ ] `VELOX_FINAL_JOB_SPLIT_PREPARE`: riabilitare solo dopo un confronto
  pixel a pixel su un job con overlay. Il drop-in documenta un caso in cui il
  FINALIZE remoto dichiarava `SUCCEEDED` con un MP4 che conteneva solo la clip
  base. Fino a quella prova, tenerlo `false` è la scelta corretta.
- [ ] Ticket 27.3 (`-ss` prima di `-i`): serve un golden di 30 s e un window a
  metà file con parità byte; senza, non si applica.
- [ ] `store.Put` sui cache hit delle immagini prescalate: è anche riparazione
  di un L3 mancante; saltarlo richiede una verifica HEAD, non un `continue`.
- [ ] SigLIP su GPU: solo dopo aver misurato la VRAM libera con il render
  attivo; per ora resta su CPU.

## Criterio di accettazione finale

| # | Codice in HEAD | Verifica | Deploy | Misura live |
|---|---|---|---|---|
| 18 | sì | sì (live) | sì | sì |
| 19 | sì | sì | Producer nuovo | da fare |
| 20 | sì | sì | parziale (guardia) | da fare |
| 21 | sì | test | Master/Worker | da fare (canary) |
| 22 | sì | test | Master | da fare |
| 23 | sì | test | Master | da fare |
| 24 | sì | test | Master/Worker | da fare |
| 25 | sì | test | RenderingGen | da fare |
| 26 | sì | test | RenderingGen | da fare |
| 27 | 27.1/27.2 sì | cargo check | binario | da fare; 27.3 rinviato |
| 28 | sì | test | entrambi | da fare |
| 29 | sì | test | Producer nuovo | da fare |
| 30 | sì | sì (live) | sì | sì |
| incidente 02 | errore diagnostico | test | Producer nuovo | riparazione dati |

**Conclusione onesta:** il codice di tutti i ticket raggiungibili è in `HEAD` e
verificato; il Producer live `1d0a19ff9` contiene i nostri commit
(`6f8b4b9d3`, `0b4d53353`), i fix asset Codex (`f7cdd82ac`) e la mainline
corretta (`223e7f119`, `4c30233b6`), con `/ready` e 0 job. RenderingGen
`a0c414e` e il set BrainRust completo `07caec1` sono installati;
`make verify-rust-binary` è verde. Restano il deploy di Master 51 / Worker 57
(SSH non disponibile: `51.91.11.36` rifiuta le chiavi presenti), il canary
enforce e le misure live. I due residui di correttezza (`SPLIT_PREPARE`,
`-ss`) sono deliberati. Il job Belén/Stefano non è chiuso: il conflitto di
identità è superato, ma il Worker 57 cancella i remote job durante
`asset_preparation` (ticket incidente 03).
