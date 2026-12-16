# 10 — Stato live 2026-12-16 19:20Z e analisi dei job recenti Garlasco e Malanga

**Data:** 2026-12-16 19:20Z
**Fonte:** `data/jobs/jobs.db.sqlite` e `data/observability/api_requests.db.sqlite` (letti in sola lettura), `journalctl -u pipelinegen`, `journalctl -u renderinggen-worker`, `nvidia-smi`, `systemctl`, `/etc/renderinggen/renderinggen.yaml`, `config.yaml`.
**Scopo:** fotografare lo stato dopo il deploy delle 18:43–19:00, misurare dove il tempo si perde nei job Garlasco e Malanga del 15–16/12 e dire cosa fare per la massima velocità.

---

## 1. Stato live (verificato alle 19:15Z)

| Componente | Stato | Prova |
|---|---|---|
| `pipelinegen` | commit `164648f30`, avviato 19:00:00Z, PID 589474, `/ready` ok `git_dirty=false` | `/health` |
| `renderinggen-worker` | riavviato 18:46:40Z, PID 545717; log: `NVENC avcC recertification: 1`, `chronon report telemetry: false`, `gpu_lanes=2`, 2 socket | journal |
| `chronon3d` / `chronon3d-b` | riavviati 18:44:24/25Z, binario `/usr/local/bin/chronon3d_cli` 173.611.968 B (Release, era 2,71 GB Debug) | `systemctl` |
| drop-in `chronon3d-b` | allineati: `10-protect-production`, `10-runtime`, `10-session-reuse`, `30-vram-budget` | `systemctl show` |
| VRAM a riposo | **447 MiB / 16.384 MiB**: chronon3d 121 + chronon3d-b 121 + Whisper 160; Ollama non residente | `nvidia-smi` |
| `config.yaml` longform | `script_longform_retry_seconds: 60`; **`script_longform_max_concurrent` non impostato → default 1** | `grep` |
| Coda job | 0 `QUEUED`, 0 `RUNNING`, 0 `RETRY_WAIT` | DB `jobs` |
| `jobs.db.sqlite` | 2.486.837.248 B (2,49 GB) | `ls` |
| `api_requests.db.sqlite` | 740.696.064 B (741 MB) | `ls` |
| Render dopo il deploy | **nessuno**: l'ultimo `renderinggen-worker` con lavoro è del 17:26; solo `system.cleanup` 18:51–18:52 | journal |
| `/ready` | risponde 200 ma **3,30–4,42 s** su 6 chiamate tra 19:03 e 19:14: il TTL 15 s (`readyCacheTTL`) scade tra un poll e l'altro | journal `Request completed /ready` |

**Conclusione:** i fix del 16/12 sono in produzione, ma nessun `script.generate` ha girato dopo il deploy. Tutte le misure dei paragrafi 2–3 sono **pre-deploy** (binario vecchio `aa53b6ab46c9`, chronon Debug, x264 canonico attivo, cache fingerprint con `RenderJobID`).

---

## 2. Esiti dei job recenti

### 2.1 `garlasco_garofano_serie10_20261215` (10 episodi, 15/12 20:03–20:08)

| Esito | Episodi |
|---|---|
| `SUCCEEDED` | **02** (1534,8 s = 25,6 min) |
| `CANCELLED` senza nuova esecuzione | **01** (302 s poi annullato), **04** (300 s poi annullato), **03, 05, 06, 07, 08, 09, 10** (annullati da deferral, 0,1 s) |

Nessun job di questa serie è stato ri-inviato: **9 episodi su 10 non sono stati prodotti**.

### 2.2 `garlasco_clips_only_serie10_20261215` (10 episodi)

Ep.01 già `SUCCEEDED` il 15/12 (1022,4 s). Oggi, del 9 inviati alle 07:09, risultano 9/10 consegnati:

| Ep | Tentativi | Esito | Attesa | Esecuzione |
|---|---|---|---|---:|---:|
| 02 | v1 FAILED (390 s, `COMPILING_AUDIO` finestra 15 s > audio 1,6 s); v2 `SUCCEEDED` | consegnato | v2: 58,9 min | 4,9 min |
| 03 | v1 `SUCCEEDED` | consegnato | 6,5 min | 9,8 min |
| 04 | v1 `SUCCEEDED` | consegnato | 44,3 min | 8,5 min |
| 05 | v1 `SUCCEEDED` (6,2 min); **v2 `SUCCEEDED`** (58,7 min) | consegnato, ri-eseguito | v1: 27,5 min / v2: 0,1 min | 6,2 + 58,7 min |
| 06 | v1/v2 CANCELLED; v3 FAILED (33 s, `PUBLISHING_DOCUMENTS`, `segment-0017` `window_past_source`) | **NON consegnato** | v3: 294,0 min | 0,6 min |
| 07 | v1 FAILED (220 s); v2 CANCELLED; v3 `SUCCEEDED` | consegnato | v3: 93,7 min | 65,8 min |
| 08 | v1 `SUCCEEDED` (5,4 min); v3 FAILED (19,3 min); v4 CANCELLED | consegnato (v1) | v3: 166,2 min / v4: 60,9 min | 5,4 min |
| 09 | v1 `SUCCEEDED` (5,1 min); v2 FAILED (5,1 s); **v3 `SUCCEEDED`** (42,5 min) | consegnato, ri-eseguito | v3: 51,2 min | 5,1 + 42,5 min |
| 10 | v1 `SUCCEEDED` (7,6 min); **v3 `SUCCEEDED`** (54,7 min) | consegnato, ri-eseguito | v3: 28,4 min | 7,6 + 54,7 min |

Da verificare la causa dei 4 ri-esecuzioni di episodi già `SUCCEEDED` al v1 (05, 08, 09, 10): solo il v3 fallito di 08 e il v3 di 09/10 sono partiti dopo le 10:52 con il payload aggiornato.

### 2.3 `malanga_serie5_20261216` (5 episodi)

| Ep | Esito | Attesa | Esecuzione |
|---|---|---|---:|---:|
| 01 | `CANCELLED` 15:59 dopo 15 min di esecuzione; **mai reinviato** | 92,1 min | 15,0 min (sprecati) |
| 02 | `SUCCEEDED` | 49,2 min | 43,2 min |
| 03 | v1 `CANCELLED`; v2 `SUCCEEDED` (ripresa da checkpoint) | 33,5 min | 1,1 min |
| 04 | v1 FAILED (1,7 min); v2 CANCELLED; v3 `SUCCEEDED` (ripresa) | 30,8 min | 2,6 min |
| 05 | v1 CANCELLED; v2 `SUCCEEDED` | 34,3 min | 46,8 min |

**4 episodi su 5 consegnati; Ep.01 manca.**

### 2.4 Totale `script.generate` Garlasco+Malanga del 16/12

34 job: **15 `SUCCEEDED`**, 6 `FAILED`, 13 `CANCELLED`.
- Attesa prima dell'avvio (15 riusciti): **546,8 min = 9,1 h** di coda; massimo 294,0 min (garlasco 06 v3).
- Esecuzione (15 riusciti): **362,9 min = 6,05 h**.
- **60% del tempo end-to-end è attesa lane, non lavoro.**

---

## 3. Dove si perde il tempo (misure)

### 3.1 Ripartizione per fase (job riusciti)

| Job | Wall | `VOICEOVER` | `remote_final_job` | `AUDIO_COMPILE` | TTS (`synthesize`) |
|---|---:|---:|---:|---:|---:|
| malanga 05 v2 | 2809 s | **2551 s (90,8%)** | 155 s | 101 s | 96,1 s (30 call) |
| malanga 02 v2 | 2593 s | **2341 s (90,3%)** | 150 s | 100 s | 124,4 s (35 call) |
| garlasco 05 v2 | 3524 s | **3087 s (87,6%)** | 171 s | 262 s | 100,9 s (15 call) |
| garlasco 07 v3 | 3948 s | **3430 s (86,9%)** | 326 s | 190 s | 34,1 s (7 call) |
| garlasco 09 v3 | 2550 s | **2122 s (83,2%)** | 306 s | 120 s | 55,6 s (11 call) |
| garlasco 10 v3 | 3283 s | **2915 s (88,8%)** | 178 s | 187 s | 50,7 s (13 call) |

`VOICEOVER` contiene la fan-out dei render clip + il canonico; i render sono la quasi totalità.

### 3.2 Dentro `VOICEOVER`: render GPU e canonico x264 (log `renderinggen-worker`, malanga)

| Episodio | Render | Frame | `render_ms` somma | `canonical` x264 somma | ms/frame medio | Cache hit |
|---|---:|---:|---:|---:|---:|---|
| malanga 05 v3 | 83 | 49.032 | 4441,7 s | 551,7 s | **90,6** | 0/83 |
| malanga 02 v2 | 53 | 40.896 | 3399,9 s | 443,1 s | **83,1** | 30/83 |
| malanga 03 v3 | 83 | 48.888 | 2418,0 s | 527,2 s | 49,5 | 0/83 |
| malanga 01 v2 (annullato) | 64 | 33.816 | 1368,9 s | 376,4 s | 40,5 | 0/83 (parziale) |

- Due corsie GPU: **4442 s / 2 ≈ 2221 s di render + 552 s di x264 (≈276 s di esposizione)** = **2497 s sui 2551 s di `VOICEOVER` di malanga 05 (98%)**.
- Il canonico x264 costa **5,5–6,6 s per clip** (≈ 4,5–5,5 min per episodio da 83 clip).
- Ep.03 e Ep.05 hanno ri-renderizzato **83 clip ciascuno** nonostante le clip condivise con gli altri episodi (20–38 per coppia): il fingerprint includeva `RenderJobID` (fix deployato alle 19:00).
- Ep.02 ha già riusato 30 clip su 83 (cache intra-serie funzionava in parte).

### 3.3 Totale giornata (osservabilità, include anche i batch clip 16/12)

| Voce | Call | Somma | Media |
|---|---:|---:|---:|
| `voiceover` | 25 esecuzioni | 26.374,9 s (7,3 h) | 1055 s |
| `youtube.cut` | 777 | 19.399,3 s (5,4 h) | 25,0 s |
| `youtube.segment_fanout` | 94 | 15.832,5 s (4,4 h) | 168,4 s |
| `youtube.section_staging` | 94 | 7.987,2 s (2,2 h) | 85,0 s |
| `remote_final_job` | 21 | 2.853,1 s | 135,9 s (max 325,6) |
| `audio_compile` | 23 | 2.254,6 s | 98,0 s (max 261,6) |
| `tts synthesize` | 919 | 2.046,3 s | 2,23 s |
| job `youtube_clip.extract` | 94 | 19.483,7 s | 207,3 s (max 731,3) |
| job `asset.text.materialize` | 183 | 6.398,9 s | 35,0 s (max 542,3) |

---

## 4. Cause e rimedi, in ordine di massima velocità

| # | Causa misurata | Rimedio | Stato |
|---|---|---|---|
| 1 | Chronon **Debug `-O0`** fino alle 18:43: 40–91 ms/frame, 79–90% del wall di episodio | Release `-O3` installato 18:43 (ticket 01) | deployato, **misura canary mancante**; atteso −40÷−70% sul tempo frame |
| 2 | x264 canonico **5,5–6,6 s/clip** (552 s/ep) | `native_avcc_sha256` attivo 18:46 (ticket 02) | deployato, **misura canary mancante**; atteso ~−276 s/ep |
| 3 | Fingerprint con `RenderJobID`: 83 re-render per episodio condiviso | fix in `164648f30` attivo 19:00 (ticket 04) | deployato, **misura canary mancante** |
| 4 | **Lane longform a 1**: attesa 34–107 min per job, max 294 min (60% dell'end-to-end) | impostare `script_longform_max_concurrent: 2` (o 3) in `config.yaml`: sovrappone TTS/audio/finaljob di un episodio con i render di un altro; il limite GPU resta `gpu_lanes` | **APERTO** — chiave assente, resta default 1 |
| 5 | **Solo 2 corsie GPU** con 16 GB VRAM quasi vuoti (447 MiB a riposo) | aggiungere `chronon3d-c/d` (template drop-in), `gpu_lanes: 4`, parità `RENDERINGGEN_GPU_SLOTS=4` e `localized_render_global_concurrency=4`; dimezza il wall di render per episodio | **APERTO** (ticket 04 residuo) |
| 6 | Coda finale per episodio: `remote_final_job` 150–326 s, `audio_compile` 100–262 s, TTS 96–124 s | ticket 07: `audio_render` lineare (<10 s), Drive async, taglio NVENC; indagare `remote_final_job` (handoff ~18 s, execution ~40 s, polling) | **APERTO** (ticket 07) |
| 7 | `/ready` **3,3–4,4 s** a ogni poll: TTL 15 s < intervallo di poll | alzare `readyCacheTTL` a 60–120 s o stale-while-revalidate | **APERTO** (residuo ticket 05) |
| 8 | Ottimizzazioni per-pass Chronon (text/shadow/mask/statici) | dopo la misura Release; build bloccata dalla rimozione di `Chronon3d/vcpkg_installed` | **BLOCCATO** (ticket 03) |

**Conto atteso per un episodio da 83 clip, dopo 1–5 (da confermare sul canary):** render 2221 s → ~550–890 s con 3–4 corsie e Release; canonico 276 s → ~0–15 s; attesa lane 34–107 min → 0–10 min; `audio_compile` ~100 s → <10 s (ticket 07). L'episodio passa da ~45 min di esecuzione + ~35 min di attesa a ~15–20 min end-to-end.

---

## 5. Cosa resta da consegnare

1. **`malanga_01_ti_stanno_controllando`**: annullato 15:59, nessun nuovo job → reinviare.
2. **`garlasco_only_06`**: v3 fallito 13:33 (Bug A, `window_past_source` su `segment-0017`); il fix è nel binario 19:00 → reinviare come canary.
3. **`garlasco_garofano_serie10` ep. 01, 03–10** (9 episodi): annullati il 15/12 e mai reinviati.
4. **`garlasco_only_08` v4**: payload modificato nel working tree (clip `yt_o7RqneY0p7Y_259_294` → `_3374_3410`), job annullato 12:54; l'episodio è comunque già consegnato dal v1 (07:53). Decidere se serve un nuovo run.
5. **Misure post-deploy**: nessun render dopo il deploy. Il primo job utile deve registrare `mean_frame_ms`, `canonical wall`, cache hit cross-episodio, zero warning deferral e `/ready` <1 s.

---

## 6. Ordine operativo consigliato

1. **Canary post-deploy** su `garlasco_only_06` (valida anche il fix Bug A) o `malanga_01`; raccogliere i 4 numeri del punto 5.
2. **`script_longform_max_concurrent: 2`** in `config.yaml` e restart di `pipelinegen` a coda vuota; con 2 episodi in parallelo i tail non-GPU si sovrappongono ai render.
3. **3–4 corsie GPU**: dopo il canary, creare i drop-in/istanze c/d e alzare `gpu_lanes` con parità di config. VRAM disponibile oggi: ~15,9 GB a riposo.
4. **Ticket 07**: `audio_render` lineare e Drive async; test su un episodio.
5. **Ticket 03**: reinstallare le dipendenze vcpkg di Chronon3d, poi cache statici/testo/shadow/mask solo sui pass >5% misurati sul binario Release.

## 7. Comandi di verifica usati

```bash
# coda e job del giorno
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
  "select id, project, status, created_at, started_at, completed_at, duration_ms
   from jobs where created_at >= '2026-12-16T00' and type='script.generate'
   and (project like 'garlasco%' or project like 'malanga%') order by created_at;"

# fasi per job
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
  "select step_name, count(*), sum(duration_ms)/1000.0 from job_steps
   where job_id='job_1797437384822760420_30ad5425' group by step_name order by sum(duration_ms) desc;"

# render e canonico per episodio
journalctl -u renderinggen-worker --since "2026-12-16 00:00" --no-pager \
  | grep -E 'render_ms=|canonicalized to the canonical avcC'

# VRAM e servizi
nvidia-smi --query-gpu=memory.used,memory.total --format=csv
systemctl show chronon3d chronon3d-b -p ActiveEnterTimestamp,DropInPaths
journalctl -u renderinggen-worker --since "2026-12-16 18:46" --no-pager \
  | grep -E 'NVENC avcC|chronon report telemetry|job_state=rendered'
```
