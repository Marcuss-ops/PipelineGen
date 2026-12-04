# Garlasco clip batch — 2026-12-04

Batch editoriale (specifica Gemini) per `Clips/Saggezza/Garlasco`. Regola applicata:
un video = un job `youtube_clip.extract`, `exists` prima, nessun job parallelo, e
solo uno stato `SUCCEEDED` verificato fa passare al video successivo.

## Destinazione Drive

Root soggetto: [`Clips/Saggezza/Garlasco`](https://drive.google.com/drive/folders/1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp)
(`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`). Ogni video ha la sua sottocartella
`<video_id> - <titolo breve>`, creata con `admin drive-create-folder` e passata al
job come `destination.folder_id` esplicito con `create_subfolder: false`
(stessa forma piatta usata dai job Ranucci del 2026-12-03).

## Stato per video

| Video | Titolo | Segmenti | Sorgente | Job | Stato |
|---|---|---:|---|---|---|
| `7nBGxdp_mJU` | Sky TG24 — intervista ad Andrea Sempio | 13 | `ERROR: Video unavailable` | `job_1796372730280924723_73c514d7` | FAILED (terminale, 0 clip) |
| `p7ghlquL5Mw` | Saviano — Il grande inganno di Garlasco | 12 | ok | `…_8e5717b7` + retry `job_1796374821032215800_6c12634b` | **12/12 INDEXED + Drive** |
| `-B-la8C38wQ` | Garofano — Vox ON AIR | 17 | ok | `job_1796375784379300465_57aac56f` | **VERIFICATO 17/17**, 17 drive_link |
| `NdB8KgQKaFs` | Zanella — DarkSideItalia | 17 | ok | `job_1796378396919425160_060eb3bf` | **VERIFICATO 17/17**, 17 drive_link |
| `pLsA_6A4-Qc` | Bugalalla — Galt Right | 17 | ok | `job_1796378759268922687_3020f7e3` | **VERIFICATO 17/17**, 17 drive_link |
| `8Ihn75nfdKs` | Bruzzone — Burnout ep.16 | 20 → 19 | ok | `job_1796379466025175994_a8213632` | **VERIFICATO 19/19**, 19 drive_link (clip 5 fuori durata) |
| `dW8uI3LhrMg` | Bocellari — avvocato di Stasi | 12 | ok | `job_1796380495695819029_4d1f7e0e` | **VERIFICATO 12/12**, 12 drive_link |
| `ub_tFfgLZ7Y` | De Giuseppe — Le Iene | 18 | ok | `job_1796380980804760788_488f9fdf` | in corso (runner) |
| `7Zlo_inISoc` | FALSISSIMO EP10 | 16 | ok | `job_…40884d0a` FAILED, `job_…15b4aafb` FAILED, `job_…c80e8e23` FAILED | **BLOCCATO**: 13 clip INDEXED, 0 su Drive, cartella vuota; YouTube chiede sign-in |
| `3L6fqRn2WrA` | Tg1 Talks con Andrea Sempio | 16 | ok | — | **CHIUSO**: 32 clip già indicizzate, spostate in `10tu0RvE_kuvKO_FkaRl6MHTr4RFROib6` |

### Cartelle Drive create (sotto `Clips/Saggezza/Garlasco`)

| Video | Cartella |
|---|---|
| `-B-la8C38wQ` | `1WldhTfukMCELB7NAPBorZSTrhW6J2-xM` |
| `NdB8KgQKaFs` | `19RCMosrj2P7mPD1n65YPUaA3N48Zqgir` |
| `pLsA_6A4-Qc` | `1427GaKsjdYBsx3YjlLxY-wTbhWv6b8e1` |
| `8Ihn75nfdKs` | `1LxRcWNu4Ls2QLpmYibcFx5pzEMKVw4eI` |
| `dW8uI3LhrMg` | `1dLKKTJ89MfeZiId_DB7W9_hQbQi4DmaQ` |
| `ub_tFfgLZ7Y` | `1ZTdEvV3421WgkMy1TI1ERgUndiZzL4Pn` |
| `7Zlo_inISoc` | `1MCfhY5oPtkp-8qbGtyc7fPLgQqqe-hyt` |
| `3L6fqRn2WrA` | `10tu0RvE_kuvKO_FkaRl6MHTr4RFROib6` |

## Come si esegue

- Spec: `spec.<video_id>.json` (formato Gemini compatto, `topic`/`vector`/`summary`).
- Payload: `build_payload.py spec.<id>.json payload.<id>.json` valida timestamp e
  durata (`duration_seconds`), mappa `topic`→`name`, `vector`→`topics`,
  `category` da prefisso `Hook`, e produce un payload piatto su `folder_id`.
  Un segmento fuori durata viene **scartato e segnalato**, non accorciato.
- Coda: `run_queue.sh`, da lanciare **detached** (`setsid ... &`): un job alla
  volta, poll su `/api/jobs/{id}`, verifica su `/api/jobs/{id}/full`
  (`requested = processed + skipped + failed`, `failed = 0`, drive link per
  ogni item) prima del video successivo. Log in `queue.log`.
- `run-with-service-env.sh` esegue `bin/admin` con l'ambiente della systemd
  unit (serve per `drive-create-folder`/`list-drive-folder`), senza stampare
  segreti.
- Attenzione: `submit-and-poll.sh` vale solo per `script.generate`.

## Lezioni operative di questo batch

- **Drive in DEV-STUB = job FAILED al primo clip.** Il rilancio delle 09:43 era
  partito con `/home/pierone/.config/velox/token.json` di proprietà **root**
  (scritto dal CLI admin lanciato con sudo) mentre il servizio gira come
  `pierone`: `drive client not initialized: permission denied`. Fix:
  `chown pierone:pierone token.json` + `chmod 600` + restart. Il CLI admin va
  eseguito con l'ambiente della unit (`run-with-service-env.sh`) e **non deve
  lasciare i file di credenziali di proprietà di root**.
- **Il runner può essere terminato dal cleanup degli strumenti**: stato salvato in
  `job.<video_id>.id` + `verified.<video_id>`; un rilancio salta i video già
  verificati e riusa il job id invece di crearne un doppione.
- Per chiudere: `tail -f ops/jobs/garlasco_20261204/queue.log`; se il runner non
  c'è più, rilanciare
  `setsid bash ops/jobs/garlasco_20261204/run_queue.sh >/tmp/garlasco-queue.out 2>&1 < /dev/null &`.

## Note operative

- `7nBGxdp_mJU` è `Video unavailable` anche su `GET /api/clips/info`: il video non
  esiste più (o è privato). Il job ha fallito in modo terminale prima di
  committare: **zero clip indicizzate**, nessun file su Drive. La cartella creata
  `7nBGxdp_mJU - Sky TG24 Sempio intervista` (`1N1VD7L5aqLC0f8SSKxl4R35Z36Smq2qT`)
  resta vuota: `admin remove-drive-folder-recursive` è ritirato (cutover
  PostgreSQL), quindi la rimozione va fatta a mano o con un comando PostgreSQL-safe.
- `p7ghlquL5Mw` è completo. Il primo job `…_8e5717b7` ha fallito 5/12 perché il
  drop-in systemd non era renderizzato (`YTDLP_PATH=@VELOX_ROOT@/…` →
  `fork/exec … no such file or directory`), errore che colpiva solo i segmenti
  lunghi (download di sezione). Dopo il fix del drop-in
  (`YTDLP_PATH=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/scripts/yt-dlp-pipeline`)
  il retry `job_1796374821032215800_6c12634b` ha dato
  `requested=5 processed=5 skipped=0 failed=0` in ~6 minuti e 5 `drive_link`.
  Verifica DB: 12/12 righe `INDEXED` con `drive_file_id` e `folder_path`
  `1L9l9sWowco4c1vWcFBL4Xuzqaz8zcVWP`.
  I 5 segmenti nuovi hanno per ora solo il text track `it`; le traduzioni `en`
  sono accodate come `asset.text.materialize` dietro un `script.generate` in
  esecuzione (stesso path già usato dalle altre 7 clip, che hanno `en`+`it`).
- `7Zlo_inISoc` ha 13 clip indicizzate ma **nessuna pubblicata su Drive**:
  `folder_path` locale
  `data/media/clips/general/yt_7Zlo_inISoc`. Per pubblicarle serve un
  `POST /api/clips/{id}/reprocess` con `upload_drive: true` (o un re-upload
  mirato), da concordare perché riscrive l'identità Drive delle clip.
- `3L6fqRn2WrA` ha 32 clip pubblicate su Drive ma con `folder_path`
  `Interviste_20261124`: serve `admin folder-path-backfill --asset-ids … --folder-path "Saggezza/Garlasco"`.
- `dW8uI3LhrMg` e `7Zlo_inISoc` non hanno nessun `folder_path` aggiornato a
  `Saggezza/Garlasco/...` nel catalogo: dopo il batch serve il medesimo backfill.
- `3L6fqRn2WrA`: le 32 clip erano già indicizzate e pubblicate, ma nella
  cartella sorgente `13ArB8rR_r79JPIkwws7Xq11-C6KRbW87` (`Interviste_20261124`).
  Sono state spostate con `admin drive-mv --file <32 id> --to 10tu0RvE_... --apply`:
  `moved=32 errors=0`, e `drive-ls` sulla cartella riporta 32 file. Il
  `folder_path` era già `Saggezza/Garlasco`.
- `7Zlo_inISoc`: le 13 clip esistenti sono solo locali (`folder_path` = path su
  disco) e `reprocess` non accetta una cartella di destinazione (usa la policy
  `youtube_clip` e `reprocessGroup(clip)`, che qui sarebbe il path locale): per
  questo si è scelto un job nuovo dei 16 segmenti verso la cartella del video.
  **Il job nuovo fallisce al primo segmento**: YouTube risponde `Sign in to
  confirm you're not a bot` e chiede `--cookies`. Tre tentativi (`40884d0a`,
  `15b4aafb`, `c80e8e23`) falliti identicamente; anche il test diretto
  `yt-dlp --cookies /etc/pipelinegen/secrets/youtube.cookies.txt` fallisce con lo
  stesso errore, quindi il cookie file (854 B, quello di produzione) non è una
  sessione autenticata per questo video. Sostituirlo con un export da browser
  loggato (`VELOX_YOUTUBE_COOKIES_FILE`) per completarlo.
- La specifica editoriale ora è versionata in `spec.<video_id>.json`: un retry
  non dipende più dalla conversazione.

## Log

`poll.<videoid>.log` contiene una riga per poll (`HH:MM:SS status progress stage`).
`submit.p7ghlquL5Mw.retry.log` è il tentativo via `submit-and-poll.sh`, che vale
solo per `script.generate` (il suo preflight rifiuta un payload clip con
`unknown field "url"`): per le clip si usa `POST /api/clips/process` diretto.
