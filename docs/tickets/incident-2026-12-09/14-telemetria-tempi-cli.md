# 14 — Telemetria dei tempi assente sul CLI: stima "circa 2 ore" invece dei 4m00s–4m25s misurati

**Data:** 2026-12-09
**Priorità:** P1 (le decisioni operative si prendono su numeri inventati)
**Area:** `refactored/scripts/submit-and-poll.sh`, `cmd/admin`, `cmd/velox`,
`internal/capabilities/scripts/contract/final_job.go`
**Stato:** RISOLTO NEL WORKING TREE — `admin job-timings` e blocco `TIMING` in `submit-and-poll.sh`.
**Evidenza:** alla domanda "quanto ci mettiamo per ogni video?" l'agente ha
cercato nel transcript sbagliato e ha risposto "circa 2 ore… il tempo del solo
render non è stato misurato separatamente", mentre i dati reali erano:
`r4au` 33:05 → 4m00s, `r4av` 33:58 → 4m25s (di cui 36,27 s di
`video.assemble.copy.v1@1`), `r4aw` 34:54 → 4m19s.

---

## 1. Causa

1. `submit-and-poll.sh` stampa solo `{job_id, status, current_stage, error}`
   alla fine; non riporta le fasi.
2. Non esiste un comando che legga i tempi dai DB; l'unica fonte usata è stata
   un file `.md` di sessione, che non è una fonte operativa.
3. Il contratto dei tempi esiste già ed è ricco:
   `RemoteFinalJobTiming` (`internal/capabilities/scripts/contract/final_job.go:90`)
   espone `queue_ms`, `execution_ms`, `handoff_ms`, `wait_ms`,
   `payload_ms`, `prepare_ms`, `finalize_ms`, `artifact_download_ms`,
   `segment_prep`, `worker.*` (download/decode/compose/encode/mux/upload).
   Nessuno lo stampa.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Riepilogo automatico a fine job (successo e fallimento)

File: `refactored/scripts/submit-and-poll.sh`, ramo `SUCCEEDED` e ramo
`FAILED`.

Aggiungere una funzione:

```bash
print_timings() {
  local job_id="$1"
  local body
  body="$("$CURL_BIN" -fsS --max-time 10 \
    -H "X-Velox-Admin-Token: ${VELOX_ADMIN_TOKEN}" \
    "${BASE_URL}/api/jobs/${job_id}/full")" || return 0
  printf '%s' "$body" | "$JQ_BIN" -r '
    .result // . |
    "job \(.job_id // "-")  status=\(.status // "-")  wall=\(.total_wall_ms // "-")ms\n" +
    "  script          \(.script_ms // "-")ms\n" +
    "  tts             \(.tts_ms // "-")ms\n" +
    "  overlays        \(.overlays_ms // "-")ms\n" +
    "  final_job_prep  \(.final_job_prepare_ms // "-")ms\n" +
    "  remote_render   \(.remote_render_wall_ms // "-")ms\n" +
    "  drive_delivery  \(.drive_delivery_ms // "-")ms\n"
  '
}
```

Regole:

- Va chiamata **sia** su `SUCCEEDED` **sia** su `FAILED|ERROR|CANCELLED`:
  un fallimento dopo 40 minuti è un dato operativo, non un dettaglio.
- I campi assenti stampano `-`, mai `0` (0 è una misura, l'assenza no).
- Se `/full` non risponde, il riepilogo è omesso con un warning su stderr;
  non deve cambiare l'exit code del job.
- Aggiungere `VELOX_TIMINGS=0` per disattivarlo in script automatici.

Se `/api/jobs/:id/full` non espone già tutti i campi, allinearli nel handler
jobs: `total_wall_ms` = `finished_at - created_at`; le altre fasi dai timing
del run report.

### Passo 2 — Comando `bin/admin job-timings`

Nuovo file: `cmd/admin/internal/jobs/timings.go` (o `cmd/velox/timings.go` se
si preferisce la CLI operator).

```text
bin/admin job-timings --project albano-romina --last 10
bin/admin job-timings --job job_… --json
```

Query (SQLite, sola lettura):

1. `jobs`: `id`, `status`, `created_at`, `started_at`, `finished_at`,
   `project`.
2. `job_stage_status`: `stage`, `updated_at` per il job, ordinate; la durata
   di una fase è la differenza tra `updated_at` consecutivi (prima fase:
   `started_at`).
3. `run_observability.report_json` (se presente): timing canonico del run,
   incluso `RemoteFinalJobTiming`. Ha precedenza sui delta di stage.
4. Output tabellare:

```text
job                        status     total   script  tts     overlay  prepare  remote  drive   video
job_179680…_r4au           SUCCEEDED  4m00s   41s     38s     52s      24s      95s     8s      33:05
job_179680…_r4av           SUCCEEDED  4m25s   44s     40s     55s      25s     101s     9s      33:58
```

5. `--json` restituisce un array con gli stessi campi, così un agente non
   deve parsare testo.
6. `--last N` default 10, `--project` obbligatorio se non si passa `--job`.
7. Se una fase non è stata misurata, il campo è `null`; nessuna stima.

### Passo 3 — Una fonte sola per la domanda "quanto ci vuole?"

Documentare in `docs/operations/job-debug-runbook.md`:

```bash
# tempi degli ultimi job di un progetto
bin/admin job-timings --project <p> --last 10

# dettaglio di un job
bin/admin job-timings --job <job_id> --json
```

Regola: **mai** stimare i tempi leggendo transcript o file `.md`; se i numeri
non ci sono, il comando lo dice (`null`), non inventa.

### Passo 4 — Metriche aggregate utili

Aggiungere al comando un riepilogo `--summary`:

```text
n=10  median total 4m12s  p90 4m40s
      median remote 96s  median tts 39s  median overlay 54s
```

Utile per rispondere a "quanto costa un video da 30 minuti" con un numero
ripetibile e per accorgersi di regressioni (es. remote render che passa da
96 s a 8 min).

### Passo 5 — Test

```bash
cd refactored
go test ./cmd/admin/internal/jobs -run 'Timings' -count=1
go test ./cmd/velox -run 'Timings' -count=1
bash -n scripts/submit-and-poll.sh
```

Casi:

- job SUCCEEDED con timing completo → tutte le fasi stampate;
- job FAILED → riepilogo stampato comunque, exit code invariato (1);
- fase assente → `-`/`null`, mai `0`;
- `job-timings --last 3` ordina per `created_at DESC`;
- `--json` è parsabile con `jq`;
- i tre job di riferimento (`r4au`, `r4av`, `r4aw`) producono i valori
  `4m00s`, `4m25s`, `4m19s` (tolleranza di arrotondamento).

---

## 3. Criteri di accettazione

- [ ] Ogni run di `submit-and-poll.sh` termina con un riepilogo tempi, anche
      se fallisce.
- [ ] `bin/admin job-timings --project … --last 10` risponde in <1 s su un DB
      normale e non richiede il servizio attivo.
- [ ] Nessuna fase mancante viene mostrata come 0.
- [ ] La documentazione operativa indica il comando, non il grep di `.md`.
- [ ] I tempi di `r4au`/`r4av`/`r4aw` sono riproducibili dal comando.

## 4. Rischi

- **Rischio:** i delta di `job_stage_status` non coincidono con le fasi del
  report. **Mitigazione:** il report ha precedenza; i delta sono fallback e
  vengono etichettati come `source=stage_deltas`.
- **Rischio:** `/full` è lento su payload grandi. **Mitigazione:** timeout 10 s
  e riepilogo non bloccante; `--json` legge il DB direttamente.
