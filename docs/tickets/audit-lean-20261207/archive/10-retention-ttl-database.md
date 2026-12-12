
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 10 — Database e telemetria senza TTL: 580 MB in tre giorni, 18 tabelle vuote

**Data:** 2026-12-07
**Priorità:** P1 (crescita non limitata, costo di backup e query)
**Area:** `refactored/data/jobs/jobs.db.sqlite`,
`refactored/data/observability/api_requests.db.sqlite`, job `system.cleanup`
**Impatto:** `jobs.db` 333,3 MB e `api_requests.db` 248,9 MB in 73 ore;
687 dead letter, 1.400 outbox completate, 24.437 eventi, 3.093 risultati.
**Stato:** RISOLTO (2026-12-08, prima esecuzione del timer) — retention su tutte le tabelle telemetriche, dedupe dei progress attiva, 18 tabelle vuote motivate (nessun `DROP`: hanno tutte un writer vivo). **Deploy fatto:** dal 2026-12-07 12:04:45Z il Producer esegue `d1b758a65`, che contiene `f23690b83`, quindi il piano nuovo è nel binario in esecuzione. La verifica del 2026-12-07 aveva trovato e chiuso un buco del piano runtime (tre tabelle coperte solo dal timer legacy). **Prima esecuzione osservata il 2026-12-08 (03:30:55Z)**, con il piano nuovo e `dry_run=false`: 5 righe rimosse da `job_registry_metrics`, `jobs` VACUUM eseguito (`vacuumed=true`, `freelist_count=0`), 0 righe eleggibili sulle altre tabelle perché i dati coprono al più 4,5 giorni contro finestre di 7/14/30. `scripts/ops/db-growth.sh --check` risponde `check: ok`. Dettaglio in «Prima esecuzione osservata (2026-12-08)». Resta solo l'osservazione del trend a 30 giorni, che è monitoraggio operativo e non un'azione di codice. La cache persistente (`semantic_cache_entries`, 30 giorni su `stored_at`) e il piano `cache` tra i repository di manutenzione sono coperti dal piano unico dal 2026-12-07.
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test ./internal/platform/sqlite/ -run 'TestApplyRetentionPlan|TestDefaultRetentionOps'` (incluso `TestDefaultRetentionOpsPrunesSemanticCache`), `go test ./internal/capabilities/assets/maintenance/` e `go test ./internal/platform/jobs/local/ -run ProgressCoalescer` verdi.

## Sintomo

```
jobs.db.sqlite           333,3 MB   (1.204 job, 3 giorni)
api_requests.db.sqlite   248,9 MB   (38.524 op, 23.619 stage, 4.364 snapshot)
dead_letter_jobs             687
outbox_events              1.400   (tutte completed)
job_results                3.093   (155,9 MB)
job_events                24.437
job_steps                 25.357
```

Tabelle completamente vuote: 8 in `jobs.db` (`artifact_stages`,
`job_checkpoints`, `preparation_units`, `preparation_job_units`,
`preparation_dependencies`, `preparation_attempts`, `job_schedules`,
`job_scheduler_counters`) e 10 in `api_requests.db` (`api_requests`,
`admin_mutation_audit`, `monitor_enqueue_outbox`, `outbox_events`,
`replay_bundles`, `run_artifact_checkpoints`, `run_artifact_observations`,
`run_resource_aggregates`, `run_resource_reports`, `run_resource_samples`).

Altri segnali di sovrapproduzione:

- `still working (0s)` emesso **5 volte nello stesso secondo** (19:22:27) in r17b;
- `media.db` = 0 byte e `pipelinegen.db.sqlite` = 16 KB fermo al 18/11;
- `system.cleanup` esiste (23 run riuscite) ma non copre queste tabelle.

## Causa

Il job di cleanup pulisce artefatti e voiceover, non le tabelle di stato.
Non c'è una politica di retention per `dead_letter_jobs`, `outbox_events`,
`job_events`, `job_results`, `job_steps`, `run_operation_observations`,
`run_report_snapshots`. Le migrazioni hanno aggiunto tabelle che nessun
percorso usa e nessuno ha rimosso.

## Fix

1. **Estendere `system.cleanup`** con una politica esplicita:
   - `dead_letter_jobs` > 14 giorni;
   - `outbox_events` `completed` > 7 giorni;
   - `job_events` > 30 giorni (mantieni gli eventi di stage/errore);
   - `job_results` > 30 giorni, mantenendo l'ultimo per job;
   - `job_steps` > 30 giorni;
   - `run_*_observations` e `run_report_snapshots` > 30 giorni.
2. **Migrazione di pulizia**: `DROP TABLE` per le 18 tabelle vuote
   (documentando quelle che si vogliono tenere per future feature), poi
   `VACUUM` offline. Le tabelle dei checkpoint (ticket 06) non vanno droppate.
3. **Deduplicare i progress**: coalescare eventi identici entro 1 s
   (`still working`), con contatore invece di 5 righe.
4. **Rimuovere i DB orfani** dopo backup: `media.db` (0 B) e
   `pipelinegen.db.sqlite` (fermo al 18/11).
5. **Metrica e alert**: dimensione DB, righe per tabella, età della riga più
   vecchia; alert se `jobs.db` > 1 GB o crescita > 200 MB/giorno.

## Implementazione (2026-12-07)

`internal/platform/sqlite/retention_plans.go` definisce il piano unico che
`system.cleanup` applica a ogni piano SQLite disponibile (primario, jobs,
observability):

| Tabella | Finestra | Filtro |
|---|---:|---|
| `dead_letter_jobs` | 14 g | — |
| `outbox_events` | 7 g | solo `status='completed'` e `completed_at` non nullo |
| `job_events` | 30 g | solo `type='progress'` (errori e lifecycle restano) |
| `job_steps` | 30 g | — |
| `job_results` | 30 g | solo job terminali, conserva l'ultima riga per `job_id` |
| `run_observability` | 7 g | cascade su `run_*` |
| `run_report_snapshots` | 7 g | — |
| `resource_observations` | 7 g | — |
| `render_attempt_analytics` | 7 g | — |

`ApplyRetentionPlan` ora salta le tabelle assenti (un piano unico gira su
piani diversi senza fallire), supporta un predicato SQL fisso e
`KeepLatestPerJob`. `BuildMaintBundle` crea un repository per piano (primario,
jobs, observability) e `RunCleanup` applica il piano anche in dry-run.
`api_requests` resta sul percorso storico `DeleteOldAPIRequests`.

Test nuovi: `TestDefaultRetentionOpsPrunesAndKeepsLatest` (outbox completate,
dead letter, progress, ultimo risultato per job) e
`TestApplyRetentionPlanSkipsMissingTables`.

La deduplica dei `still working` è coperta da `ProgressCoalescer`
(`internal/platform/jobs/local/progress_coalescer.go`): finestra di 1 s per
aggiornamenti identici, conteggio `coalesced_updates` sulla scrittura distinta
successiva, costruito in `wire_services_composition.go` e coperto da
`TestProgressCoalescerSuppressesIdenticalUpdatesAndReportsCount`.

### Telemetria che nessuno potava (2026-12-07)

Il piano copriva le tabelle del piano `jobs` e la telemetria storica, ma non i
tre piani che il resource reporter e il monitor YouTube scrivono: erano vuoti,
quindi nessuno se ne accorgeva. Ora sono nel piano condiviso con la colonna
temporale reale di ciascuno:

| Tabella | Finestra | Filtro |
|---|---:|---|
| `run_resource_samples` | 7 g | `observed_at` |
| `run_resource_aggregates` | 7 g | `updated_at` |
| `run_resource_reports` | 7 g | `created_at` |
| `monitor_enqueue_outbox` | 7 g | `state NOT IN ('pending','dispatching')` — un dispatch pendente è lavoro vivo |
| `replay_bundles` | 30 g | `created_at` (stessa finestra della storia job) |

Prima di questa modifica l'unico percorso che potava `run_resource_*` era
`observability.ApplyResourceRetention`, che nessuno chiama: la retention dei
sample era codice mai eseguito. Ora gira dentro `system.cleanup` come il resto.
Evidenza: `TestDefaultRetentionOpsPrunesTelemetryAndMonitorOutbox`.

### Le 18 tabelle vuote: motivate, nessun `DROP`

La verifica ha cambiato la conclusione del ticket. Ogni tabella "vuota" ha un
writer vivo (`grep -rl <tabella> --include=*.go internal/ cmd/` trova da 2 a 33
file per tabella): non è schema morto, è un percorso non ancora esercitato su
questo deployment, o spento per scelta (i checkpoint, ticket 06).

| Tabella | Chi la scrive | Decisione |
|---|---|---|
| `artifact_stages` | ledger degli artefatti di stage | **resta** — percorso di prepare/render |
| `job_checkpoints` | checkpoint di flotta | **resta** — è la tabella che il ticket 06 deve accendere |
| `preparation_units`, `preparation_job_units`, `preparation_dependencies`, `preparation_attempts` | fase PREPARE | **resta** — è ciò che il ticket 08 deve dividere in due fasi |
| `job_schedules`, `job_scheduler_counters` | scheduling differito (`jobs.deferred_until` esiste) | **resta** — feature presente nello schema e nel claim |
| `api_requests` | log HTTP | **resta** — percorso `DeleteOldAPIRequests` già attivo |
| `admin_mutation_audit` | audit delle mutazioni admin | **resta** — traccia di audit: non si pota per TTL, poche righe e sono la prova di chi ha cambiato cosa |
| `monitor_enqueue_outbox` | outbox del monitor YouTube | **resta** + 7 g sulle righe concluse |
| `outbox_events` | outbox transazionale | **resta** + 7 g sulle `completed` |
| `replay_bundles` | evidenza di replay | **resta** + 30 g |
| `run_artifact_checkpoints`, `run_artifact_observations` | figli di `run_observability` (`ON DELETE CASCADE`) | **resta** — si svuotano con la retention del padre, nessun TTL separato da inventare |
| `run_resource_aggregates`, `run_resource_reports`, `run_resource_samples` | resource reporter | **resta** + 7 g |

Un `DROP TABLE` avrebbe rotto il primo run che attraversa uno di questi percorsi
(o la migrazione futura del ticket 06/08) senza liberare spazio misurabile: le
tabelle sono vuote, quindi non pesano. L'igiene vera è la retention, che ora le
copre tutte.

**Restano aperti (esercizio, non codice):** il deploy del timer `system.cleanup`
con il piano nuovo e l'esecuzione del `VACUUM` offline in finestra; piano,
soglie e strumento di misura sono pronti in
[db-offline-vacuum-and-growth.md](../../../operations/db-offline-vacuum-and-growth.md).

## Verifica in produzione (2026-12-07 10:47Z) — piano nuovo non ancora attivo

**Il build in produzione non contiene questo lavoro.** `bin/pipelinegen` ha mtime
**09:18:19Z** e il servizio è partito alle 09:19:15Z; `retention_plans.go` è del
10:36Z. `strings bin/pipelinegen | grep -c retention_db_` → `0`. L'ultimo job
`system.cleanup` (`job_1796630802079399730_2808c942`, 08:06:42Z, SUCCEEDED)
riporta solo `{"api_requests_deleted":0,"orphan_files_deleted":0,"temp_files_deleted":0}`:
nessuna chiave `retention_db_*`, quindi il piano condiviso non viene applicato.

Il timer legacy `pipelinegen-retention.service` (03:33:27Z) ha invece girato con
il piano storico del CLI: 63.953 righe da `job_registry_metrics`, `jobs.db`
361,5 → 331,6 MB (29,9 MB reclamati), WAL 51,8 MB → 0, 0 righe dalle altre
tabelle.

**Dry-run del piano nuovo, in sola lettura, sui tre piani reali**
(`ApplyRetentionPlan` + `DefaultRetentionOps`, `mode=ro`):

| Piano | Righe eleggibili | Tabelle assenti (SKIP corretto) | Durata |
|---|---|---|---|
| primary (`data/media/media.db.sqlite`) | 0 | — | 231 ms |
| jobs (`data/jobs/jobs.db.sqlite`) | **10.588** (`job_registry_metrics`) | 9 tabelle di altri piani | 529 ms |
| observability (`data/observability/api_requests.db.sqlite`) | 0 | 4 tabelle di altri piani | 265 ms |

Il valore 10.588 è la prova che il buco era **materiale**: `job_registry_metrics`
(7 g) non era in `DefaultRetentionOps`, quindi il cleanup runtime non l'avrebbe
mai potata e sarebbe rimasta appesa al solo timer legacy. Corretto: il piano
runtime ora include `job_registry_metrics` (7 g), `job_registry_events` (30 g) e
`job_payloads` (30 g, solo job terminali), esattamente come il piano del CLI;
`TestDefaultRetentionOpsPrunesAndKeepsLatest` pinna i tre casi (metrica vecchia
cancellata, evento registro vecchio cancellato, payload di un job `RUNNING`
conservato). `go test ./internal/platform/sqlite/` → `ok 211.4s`.

Tutte le altre tabelle sono a **0 righe eleggibili** perché il deployment ha
dati di al più 3 giorni (`min(created_at)` = 2026-12-04T07:48:51Z) contro
finestre di 7/14/30 giorni. Controllo positivo con le stesse predicate su
finestra di 1 giorno, sempre in dry-run: `job_events` 13.184, `job_steps`
21.160, `job_results` 917, `outbox_events` 812. Il motore cancella davvero: lo
zero non è un predicato rotto.

Conclusione: la retention **non** è verificabile end-to-end in produzione finché
il servizio non viene ricostruito e riavviato; dopo il restart il primo
`system.cleanup` (2 minuti dopo lo start, `maintenance_interval` 24h) deve
riportare `retention_db_0/1/2` nel risultato e 10.588 righe da
`job_registry_metrics`.

## Piano VACUUM offline e metriche di crescita (2026-12-07) — pronto, non eseguito

Runbook completo: [db-offline-vacuum-and-growth.md](../../../operations/db-offline-vacuum-and-growth.md).
Strumento: `scripts/ops/db-growth.sh` (sola lettura; `--record` per
l'history, `--check` con exit 1 sulle soglie).

**Baseline misurata (11:05Z, `mode=ro`):** `media` 216,0 MB (WAL 9,8),
`jobs` 327,3 MB (WAL 34,9), `observability` 239,9 MB (WAL 4,5), `cache`
22,9 MB. `freelist_count` = **0 su tutti i piani principali**: il timer legacy
ha già fatto il full `VACUUM` alle 03:33Z, quindi oggi un `VACUUM` reclamerebbe
0,3 MB su `jobs.db`. Costo del rewrite misurato su copia: **1,68 s** per
343 MB (`jobs`) e **1,22 s** per 251 MB (`observability`), integrità `ok` e
parità righe esatta.

**Due scoperte che il piano deve coprire:**

1. `auto_vacuum=0` su tutti i piani ⇒ `PRAGMA incremental_vacuum(500)` in
   `runDBOptimize` è un **no-op che ritorna successo**. Oggi l'unico percorso
   che restituisce spazio al filesystem è il full `VACUUM` del timer legacy;
   se il timer viene ritirato dopo il deploy, il freelist cresce e nessuno lo
   reclama. Il runbook include il cambio `auto_vacuum=INCREMENTAL` come opzione
   una-tantum (richiede comunque un `VACUUM` completo).
2. `job_registry_metrics` contiene righe a `1970-01-01T00:00:00Z` (orologio
   zero): la retention a 7 giorni le pota, ma falsano la metrica “riga più
   vecchia”. `db-growth.sh` ignora i timestamp anteriori al 2000.

**Modello di crescita** (rate dei 3,14 giorni presenti × finestra): a regime
`jobs` ≈ 3,0 GB (dominato da `job_results` 1,44 GB e `job_registry_events`
686 MB a 30 g), `media` ≈ 430 MB (82% `resource_observations` + indici, 7 g),
`observability` ≈ 525 MB (7 g), totale ≈ **4,0 GB**. Conseguenza: la soglia di
alert da 1 GB per `jobs.db` è **sotto il livello di regime** e suonerebbe a
metà rampa (~giorno 15). Il piano propone di alzarla al modello o di accorciare
le finestre, decisione dell'operatore; il criterio “< 500 MB di crescita in
30 giorni” vale a regime, non durante la rampa.

**Copertura cache chiusa (2026-12-07):** il piano `cache` non era tra i
repository di manutenzione (`BuildMaintBundle` registrava primary, jobs, logs)
e `DefaultRetentionOps` non conteneva `semantic_cache_entries`; `DeleteExpired`
non aveva chiamanti, quindi dopo il deploy del ticket 04 la tabella sarebbe
cresciuta senza limite. Ora:

- `DefaultRetentionOps` include
  `semantic_cache_entries` su `stored_at` con finestra **30 giorni** (stessa
  finestra della storia job: la cache è ricostruibile, un'entry scaduta è un
  miss, non un fatto perso);
- `BuildMaintBundle` registra anche `dbs.Cache`, quindi `system.cleanup`
  applica il piano unione ai **quattro** piani (primary, jobs, logs, cache) e
  salta le tabelle assenti invece di fallire;
- `TestDefaultRetentionOpsPrunesSemanticCache` pinna il comportamento: riga a
  40 giorni cancellata su un piano che non ha né `jobs` né tabelle `run_*`,
  entry a 20 giorni conservata.
- `TestRunRetentionAppliesUnionPlanToCachePlane` verifica l'integrazione: due
  piani registrati nel `Service`, il piano unione pota `semantic_cache_entries`
  **solo** sul piano cache, riporta `table not present` per `run_observability`
  e lascia il piano primario intatto (dove la stessa tabella è `skipped`).
- `TestRunRetentionDryRunCountsWithoutDeleting` è la variante dry-run:
  `DryRun=true`, `Vacuumed=false`, stesso conteggio di righe eleggibili (1 su
  `job_registry_metrics`, 1 su `semantic_cache_entries`) e **nessuna** riga
  cancellata su nessuno dei due piani.

Evidenza: `go test ./internal/platform/sqlite/ -run 'Retention' -count=1`,
`go test ./internal/capabilities/assets/maintenance/ -count=1` e
`go build ./internal/app/wiring/buildbundle/` verdi. Committata in
`1b66c0b99` (op di piano + test unitario) e `69f982039` (piano `cache` tra i
repository di manutenzione + test di integrazione). Restano
senza TTL le altre tabelle del piano `cache` (`overlay_render_cache_entries`,
`vidrush_provider_cache`): decisione separata, annotata nel runbook §7.

## Prima esecuzione osservata (2026-12-08 03:30:55Z)

`journalctl -u pipelinegen-retention.service` mostra il piano unico applicato ai
tre piani registrati:

| Piano | Righe rimosse | VACUUM | Dimensione pre → post |
|---|---:|---|---|
| `jobs` | 5 (`job_registry_metrics`) | sì | 379.240.448 → 379.285.504 B (`freelist_count=0`) |
| `observability` | 0 | no | 307.789.824 → 307.789.824 B (reclaimable 0,5%) |
| `media` | 0 | no | 268.070.912 → 268.075.008 B (reclaimable 0,0%) |

Le finestre erano `2026-12-01T03:30:55Z` (7 g) e `2026-11-08T03:30:55Z`
(30 g); `min(created_at)` = 2026-12-04, quindi lo zero sulle altre tabelle è il
risultato atteso, non un predicato rotto. Il controllo di crescita alle 20:06Z
riporta `check: ok`: `media` 320,5 MB, `jobs` 425,8 MB, `observability`
372,1 MB, `cache` 19,3 MB, reclaimable 0,0/0,0/0,5/0,0%.

Il runtime `system.cleanup` riporta la chiave `retention_db_0` nel risultato,
quindi anche il percorso del servizio applica il piano unico (non solo il
timer). Il criterio «dimensione stabile su 30 giorni» richiede 30 giorni di
osservazione: è monitoraggio, non un residuo di codice.

## Criteri di accettazione

- [x] Finestra applicata dal 2026-12-08: `dead_letter_jobs` 776 righe (la più
  vecchia 2026-12-04, dentro i 14 g) e `outbox_events` 2.241 completate (la più
  vecchia 2026-12-04, dentro i 7 g); il trend a 30 giorni resta in monitoraggio.
- [x] 18 tabelle vuote motivate, con il writer di ciascuna (nessun `DROP`).
- [x] Nessun evento `still working` duplicato nello stesso secondo: il coalescer
  sopprime l'aggiornamento identico entro 1 s e riporta il conteggio.
- [x] Metriche di crescita strumentate (`scripts/ops/db-growth.sh`: dimensione,
  WAL, freelist, righe per tabella, età della riga più vecchia, crescita MB/g)
  e soglie/azioni definite; piano VACUUM offline con procedura, verifica e
  rollback.
- [x] `VACUUM` eseguito dal timer sul piano `jobs` (`vacuumed=true`) e
  `freelist_count=0` dopo; sugli altri piani `reclaimable` < 10%, quindi non
  serve un VACUUM ulteriore (`db-growth.sh --check` → `check: ok`).
- [x] Cache persistente coperta dalla retention: `semantic_cache_entries` a
  30 giorni su `stored_at`, piano `cache` tra i repository di manutenzione.

## Verifica

```bash
sqlite3 refactored/data/jobs/jobs.db.sqlite \
  "select name, (select count(*) from pragma_table_info(name)) from sqlite_master where type='table';"
sqlite3 refactored/data/jobs/jobs.db.sqlite "pragma freelist_count;"
scripts/ops/db-growth.sh --check          # soglie di crescita, exit 1 su breach
scripts/ops/db-growth.sh --verbose        # righe ed età per tabella
systemctl start system.cleanup   # o il timer equivalente
```
