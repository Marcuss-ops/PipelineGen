# Triage delle issue aperte — quali sono chiudibili e come (2026-12-09)

**Data:** 2026-12-09
**Ambito:** issue aperte sul ticket project `Marcuss-ops/VeloxEditiingg` (5 aperte: #46, #45, #40, #37, #8)
**Repository attivo:** `refactored/` (PipelineGen). `refactored-r3-*`, `refactored-build-*` e `refactored-r4al-build*` sono snapshot e restano fuori scope.
**Scopo:** classificare ogni criterio di accettazione come **chiudibile con evidenza**, **richiede run live** o **fuori da questo repository**, senza fidarsi dei commenti delle issue (226 commit in `refactored` dal 2026-12-02).

---

## 1. Metodo

1. Lettura di body e commenti delle 5 issue via API pubblica GitHub (`gh` non è autenticato su questa macchina, quindi niente `gh issue list`).
2. Verifica di ogni affermazione **sul codice e sui dati** di `refactored/`, non sui commenti: `git log`, `grep` sui package, `data/jobs/jobs.db.sqlite`, `systemctl show pipelinegen`.
3. Classificazione del criterio, non del ticket: una issue può avere un criterio chiuso e uno bloccato fuori repo.

---

## 2. Matrice criterio → raggiungibilità

| Ticket | Criterio | Stato verificato oggi | Raggiungibile qui? |
|---|---|---|---|
| #46 | Upload diretto Master 51 → Drive (eliminare il doppio hop 51→77→Drive) | **CHIUSO** — 3 consegne `final_job` del 2026-12-09 con `delivery_status=SUCCEEDED`, `drive_file_id` presente, `artifact_download_ms` assente, 0 eventi `drive_delivery` | **Sì — chiuso** (vedi §3) |
| #46 | Telemetria `worker_timing` (`decode_ms`, `compose_ms`, `encode_ms`, `mux_ms`, `upload_ms`) | Modellata e proiettata: `internal/platform/remotejob/client.go:191-195`, `internal/platform/renderinggen/queue_client_artifact.go:62-67` | **No** — il *popolamento* è del worker/Master; qui si può solo leggere ciò che arriva |
| #46 | Fix prefetch + riuso CAS sul worker (`v1.4.55`) | Codice in `VeloxEditiingg/RemoteCodex/native/worker-agent-go` (label `master_asset_bridge`) | **No** — repository del worker, non `refactored/` |
| #46 | Cache **Visual Asset Pack** condiviso cross-lingua | **Non esiste nel codice**: `grep -rin "visual asset pack\|crosslingua"` trova solo i documenti di design (`pipeline-speed-optimization-2026-12-02/06`, `totti-ilary-certification-2026-11-30/35`). L'unica cache cross-lingua reale è quella delle mappe (`dynamicMapVideoCacheKey`, ticket 06) | **Sì, ma è sviluppo, non certificazione** — feature da progettare e implementare |
| #46 | Benchmark ≤ 3m30s su 2 lingue sequenziali | Ultimo run long-form osservato: 528 s (`job_1796829836999724802_bc321ef9`, 15:23:56→15:32:44) | **No**: il criterio dipende dalla cache di cui sopra + telemetria worker |
| #45 | Deploy Chronon3d | `/usr/local/bin/chronon3d_cli` del 2026-12-07 11:51, risponde `Chronon3d 0.1.0 (chronon.render-plan.v2)`; HEAD `9d3db8485` | **Sì — già fatto** il 2026-12-07 |
| #45 | Certificazione VRAM su 5 run di Chronon3d | Nessuna evidenza archiviata nel repository | **No** — richiede 5 run GPU dedicati |
| #45 | Falsi pin `Derby` (PL) / `Dauer` (DE) | Chiusi il 2026-12-02 (BrainRust `bfabb9e`, `78be68d`) | **Sì — già fatto** |
| #45 | Job E2E con `entities: []` | Nessun payload a 0 entità in `ops/jobs/`; l'ultimo ciclo r1–r5 (`totti_ilary_20261209/glitch`) ha gli overlay **tutti disabilitati** e non esercita la proiezione entità | **Sì, ma richiede un run live dedicato** |
| #45 | QA frame corpo (intro `t=3s` + 1 frame per scena 1–5) su lingue ≠ ID | I master non sono nel repository né in `/var/tmp` (solo 6 `pipelinegen-final-*.mp4` da 9–14 s, non long-form). Gli ID Drive sono citati nei ticket, ma la storia del DB locale parte dal **2026-12-04**: i run Totti certificati (1–3 dicembre) non ci sono. Il download pubblico dà **HTTP 404** sui file | **No** — serve un lettore Drive autenticato (vedi §6) |
| #40 | `Content-Range`/status che distingua range da full download | Nessuna misura archiviata | **Sì, ma richiede un run live** di copy-only |
| #40 | Coppia cold/warm con media remoti | La coppia del 2026-11-27 usa asset in cache | **No** senza un `CompiledRenderPlanV2` fornito da remote 77 |
| #37 | Separare Master, stock storage e render capacity | Criteri infrastrutturali (S3-compat, RunPod, throughput misurato, costo/video) | **No** — programma di scaling, non un ticket di codice |
| #8 | De-legacy (una sola implementazione canonica per capability) | 9 workstream, ognuno multi-PR, più purge di storia Git | **No** — programma permanente, non chiudibile in un colpo |

---

## 3. Cosa è stato chiuso oggi con evidenza

### #46(a) — Doppio hop `Master 51 → Producer 77 → Drive`

Tre consegne long-form concluse il 2026-12-09 hanno ricevuto il composito **direttamente dal Master**:

| Job Producer | `delivery_status` | `drive_file_id` | `artifact_download_ms` | `post_writer_finalize` | eventi `drive_delivery` |
|---|---|---|---:|---:|---:|
| `job_1796829836999724802_bc321ef9` | `SUCCEEDED` | `1-F08aDNR6Z4-RC0nXX3TXlSUKW3XMJV_` | assente (skip) | 5 ms | 0 |
| `job_1796827544742674573_006ac8a2` | `SUCCEEDED` | `1hN71Tn-U4a8Ju5k1MBOSkCRDWA-5s0lw` | assente (skip) | — | 0 |
| `job_1796827547816125926_264f5cc8` | `SUCCEEDED` | `1EDMIQCW1kTLtluTNsH8Jl84Xb1-Y-4pn` | assente (skip) | — | 0 |

Query di verifica:

```bash
cd refactored && python3 - <<'PY'
import sqlite3, json
rows = sqlite3.connect("data/jobs/jobs.db.sqlite").execute(
    "select job_id, result_payload from job_results where length(result_payload)>1000").fetchall()
for jid, payload in rows:
    rf = (json.loads(payload).get("result") or {}).get("remote_final_job") or {}
    if not rf.get("drive_file_id"):
        continue
    t = rf.get("timing") or {}
    print(jid, rf.get("delivery_status"), rf.get("drive_file_id"),
          t.get("artifact_download_ms", "assente"), t.get("execution_ms"), t.get("queue_ms"))
PY
```

**Correzione importante al ticket 03:** `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` **non è impostata** su questo host (non compare in `systemctl show pipelinegen -p Environment` né in `/etc/pipelinegen/pipelinegen.env`). Il salto non dipende dall'env: `materializeArtifact`/`withDownloadedArtifact` (`internal/app/modules/script/remote_final_job_artifact.go`, ~riga 225) salta il download quando la **receipt** dichiara `delivery_status=SUCCEEDED` + `drive_file_id` + URL HTTPS. La destination globale serve solo al ramo `optional` (`finalJobMasterOwnsCompositeDelivery`, `internal/app/modules/script/remote_final_job_config.go`).

**Limite dichiarato:** i tre run sono `garlasco_saviano_longform_v9e`, non Totti. Il criterio «su un job Totti» era già coperto dalla certificazione del 2026-12-03 (Producer `job_1796324394005524403_7517bf3a`, file `18CDosQcdEbH3if5oRGqplHhdEu9Dk4vh`); il 2026-12-09 ne conferma la tenuta su un secondo progetto. Il residuo di wall-time (131 s di `remote_final_job` su `bc321ef9`) **non** è trasferimento: è `queue_ms=49 s` + `wait_ms=93 s`, cioè coda del worker (#46(c)), non questo ticket.

---

## 4. Cosa resta e perché non è chiudibile in questo repository

1. **#46 — Visual Asset Pack cross-lingua.** È l'unica parte di #46 che è codice di `refactored/`, ma oggi non esiste: serve progettare un bundle per progetto/storia (immagini verificate per scena + mappe già renderizzate) ereditato dalle lingue #2..#10. Senza questo, il criterio «≤ 3m30s su 2 lingue» non è misurabile onestamente.
2. **#46 — prefetch/CAS e `worker_timing`.** Lato Master 51 / worker Go (`Marcuss-ops/VeloxEditiingg/RemoteCodex`). In `refactored/` si può solo consumare il campo.
3. **#45 — run E2E `entities: []`.** Serve un payload dedicato: i run `totti_ilary_20261209/glitch` hanno `overlay_categories` tutte `disabled` e `extract_entities` disattivato, quindi **non** esercitano la proiezione entità che il fix BrainRust `0d79f54` doveva coprire.
4. **#45 — QA frame corpo.** Fattibile solo scaricando i master da Drive. Gli ID sono citati nei ticket, ma il DB locale parte dal 2026-12-04 e non contiene le receipt dei run Totti certificati (1–3 dicembre): delle 2.369 righe in `jobs`, solo `totti_ilary_20261209` (6 job) è Totti, e nessuno ha consegnato un master long-form.
5. **#40.** Richiede un run copy-only con media remoti e un `CompiledRenderPlanV2` di remote 77: è una misura, non un cambio di codice.
6. **#37, #8.** Programmi architetturali con criteri infrastrutturali e multi-PR. Non hanno un criterio singolo chiudibile.

---

## 5. Blocco operativo osservato oggi: perché i run Totti muoiono a 85%

Il run `totti-ilary-20261209-glitch-r5` (`job_1796839167575532213_0b7d86bd`) è fallito il 2026-12-09 alle 18:05:08, progress 85%, stage `PUBLISHING_DOCUMENTS`:

```
remote final job: final_job clip-only scene "capitolo-12" has no certified rendered clip
for language "it": refusing to hand the unmodified source clip to the runtime
```

**Causa radice (verificata):** nel payload `totti-ilary-20261209-glitch-r5.generate.json` le 22 scene `capitolo-01..12` ed `epilogo-finale-01..10` sono `kind=narration` **senza** `clip_ids`, **senza** stock binding e con `overlay_categories` tutte `disabled` — quindi nessuna lane immagine/frase. Per un `final_job` il builder le instrada su `clipSceneRuntimeAsset` (`internal/capabilities/scripts/finaljob/final_job_clip_assets.go:140`), che pretende un render localizzato certificato che nessuno ha mai chiesto di produrre. Il fail-closed è corretto: il contratto clip-only è «manda il clip che questa pipeline ha prodotto», senza fallback al sorgente.

**Perché il preflight non l'ha fermato:** il guard esiste già — `internal/capabilities/scripts/payloadcheck/visual_sources.go` (`sceneVisualSourceErrors`, agganciato in `payloadcheck.go:89`) — ma è **untracked** (`??` in `git status`), creato alle 16:51 del 2026-12-09, mentre il binario in esecuzione è la build delle 13:39 (`/health` `build_time=2026-12-09T13:39:34Z`, `git_commit=9d8a08f1f612`). Il preflight servito da `/api/script/preflight` non contiene il controllo.

**Prova che il guard basta:** compilando il package e passando l'payload r5 reale a `payloadcheck.SubmissionErrors` si ottengono **22 errori** `SCENE_WITHOUT_VISUAL_SOURCE`, uno per ogni scena senza sorgente visivo (verifica eseguita il 2026-12-09 con un checker temporaneo dentro il modulo, poi rimosso). I test del package passano: `go test ./internal/capabilities/scripts/payloadcheck/ -run Visual` → `ok`.

**Cosa serve per sbloccare #45(a):**
1. Committare `visual_sources.go` + `visual_sources_test.go` (sono lavoro in corso di un'altra sessione: **non** toccati da questo triage) e ricostruire/riavviare il Producer, così il payload invalido viene respinto al submit invece che dopo ~2 minuti di TTS e render.
2. Correggere il payload: ogni scena `narration` deve avere `clip_ids`, uno stock folder/pool, oppure una lane immagine/frase abilitata. Con `overlay_categories` tutte `disabled` non resta che legare clip o stock.
3. Solo dopo ha senso il run dedicato a `entities: []` chiesto da #45.

## 6. Perché la QA frame corpo non è eseguibile da qui

- I master long-form non sono nel repository né in `/var/tmp`: gli unici `pipelinegen-final-*.mp4` presenti durano 9–14 s (non sono i master da 16–19 min).
- Il DB locale conserva 57 consegne con `drive_file_id`, ma la storia inizia il **2026-12-04** (`select min(created_at) from jobs`): i master Totti certificati del 1–3 dicembre non sono più nel DB.
- Il download pubblico non funziona perché i file non sono condivisi pubblicamente: `curl -L "https://drive.google.com/uc?export=download&id=17_fj91-YFwNsNHB9sWVkNJ73nMOpNG2j"` → **HTTP 404**.
- Le credenziali Drive stanno fuori dal repository (`VELOX_CREDENTIALS_FILE=/home/pierone/.config/velox/credentials.json`, `VELOX_TOKEN_FILE=/home/pierone/.config/velox/token.json`) e il binario `pipelinegen` non espone sottocomandi admin (`--help` mostra solo `-config` e `-mode`).

Serve quindi un lettore Drive autenticato dedicato, oppure il download manuale dei master: è un lavoro nuovo, non una verifica.

## 7. Ordine di esecuzione consigliato

1. ~~#46(a) — certificazione del salto diretto~~ → **fatto** (§3).
2. **#45(a)** — payload E2E a 0 entità: è l'unico criterio residuo di #45 che produce una prova binaria (`SUCCEEDED` + `strict` + pubblicazione), e non dipende da lavoro esterno. **Prerequisito: sbloccare §5** (guard nel binario + payload con sorgente visivo per ogni scena).
3. **#45(b)** — contact sheet intro + scene 1–5 sui master Drive delle lingue non-ID.
4. **#40** — coppia cold/warm copy-only con media remoti, appena remote 77 fornisce il piano.
5. **#46(b)** — Visual Asset Pack cross-lingua; solo dopo si può misurare il criterio ≤ 3m30s.
6. **#46(c)**, **#37**, **#8** — restano sui rispettivi repository/programmi.

> Nota operativa: per aggiornare le issue su GitHub serve `gh auth login` (oggi non autenticato), oppure un token con scope `issues:write`.

> **Aggiornamento 2026-12-11.** Il prewarm cache-only del Producer è
> committato (`6738fb956`, locale, non pushato) e lo split `PREPARE` è `on`
> con fallback seriale quando il Master non espone
> `overlay_projection_finalize`. Sono stati pubblicati commenti di stato su
> #46 e #45. Nessuna delle 5 issue è chiudibile: restano i criteri elencati
> in §4 (E2E a 0 entità, QA frame, benchmark ≤ 3m30s, misura copy-only,
> programmi #37/#8).
