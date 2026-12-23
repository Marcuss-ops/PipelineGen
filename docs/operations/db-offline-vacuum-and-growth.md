> **Aggiornamento 2026-12-23:** inventario vivo e policy in
> [`database-inventory.md`](database-inventory.md); i percorsi/istanze
> descritti sotto riflettono la baseline 2026-12-07 (pre-audit).

# VACUUM offline e metriche di crescita del DB (ticket 10)

**Stato:** piano pronto il 2026-12-07. Il `VACUUM` **non è stato eseguito**: è
un'operazione d'esercizio che richiede una finestra con il servizio fermo.
**Misurazioni:** host di produzione, connessioni `mode=ro`, copie in `/tmp`
rimosse a fine prova.

Questo documento risponde a due domande del ticket 10: **quando e come**
compattare i quattro piani SQLite, e **come misurare** che la retention li
tenga limitati. Le soglie non sono inventate: vengono dai numeri misurati il
2026-12-07 e dal modello `dimensione = ingest rate × finestra`.

---

## 1. Baseline misurata (2026-12-07T11:05Z)

| Piano | File | WAL | Reclamabile | Righe | Tabella dominante |
|---|---|---:|---:|---:|---|
| `media` (primary) | 216,0 MB | 9,8 MB | 0 B (0,0%) | 328.080 | `resource_observations` + 4 indici: 176 MB (81%) |
| `jobs` | 327,3 MB | 34,9 MB | 0 B (0,0%) | 96.764 | `job_results` 150,8 MB (46%) |
| `observability` | 239,9 MB | 4,5 MB | 0 B (0,0%) | 73.842 | `run_observability` 167,2 MB (70%) |
| `cache` | 22,9 MB | 4,0 MB | 88 KB (0,4%) | 2.226 | `overlay_render_cache_entries` 13,1 MB, `vidrush_provider_cache` 8,7 MB |

`reclaimable = freelist_count × page_size`. Oggi è **zero su tutti i piani
principali**: il timer legacy `pipelinegen-retention.service` ha fatto un
`VACUUM` completo alle 03:33Z. Un `VACUUM` eseguito adesso reclamerebbe 0,3 MB
su `jobs.db` e praticamente nulla altrove: **non vale la finestra**. Serve dopo
che la retention runtime avrà accumulato pagine libere.

### Due scoperte che cambiano il piano

1. **`auto_vacuum=0` su tutti e quattro i piani.** `PRAGMA
   incremental_vacuum(500)` in `runDBOptimize` (`internal/capabilities/assets/
   maintenance/run_cleanup.go`) è quindi un **no-op che ritorna successo**:
   `system.cleanup` logga “Incremental vacuum completed” senza restituire un
   byte al filesystem. Oggi l'unico percorso che compatta davvero è il full
   `VACUUM` del timer legacy. Se il timer viene ritirato senza sostituirlo, il
   freelist crescerà e nessuno lo reclamerà.
2. **`job_registry_metrics` contiene righe con timestamp `1970-01-01T00:00:00Z`**
   (scrittura con orologio zero). La retention a 7 giorni le pota correttamente,
   ma falsano qualunque metrica “riga più vecchia”: `db-growth.sh` ignora i
   timestamp anteriori al 2000.

### Costo reale del rewrite (misurato su copia, non sul DB vivo)

| Operazione | Sorgente | Tempo | Output | Integrità |
|---|---|---:|---:|---|
| `VACUUM INTO` | `jobs.db.sqlite` 343,2 MB | **1,68 s** | 342,95 MB | `ok`, 3.094 `job_results` (parità) |
| `VACUUM INTO` | `api_requests.db.sqlite` 251,5 MB | **1,22 s** | 249,39 MB | `ok`, `page_count×page_size` = dimensione file |

Il collo di bottiglia di una finestra “offline” è l'arresto/avvio del servizio
e le verifiche, non la riscrittura: 340 MB si compattano in meno di 2 secondi.

---

## 2. Modello di crescita: dove si ferma ogni piano

Ingest misurato sui 3,14 giorni di dati presenti (2026-12-04T07:48Z →
2026-12-07T11:05Z), proiettato sulla finestra di retention di
`DefaultRetentionOps`.

| Tabella | Ora | MB/giorno | Finestra | A regime |
|---|---:|---:|---:|---:|
| `job_results` | 150,8 MB | 48,1 | 30 g | **1,44 GB** |
| `job_registry_events` | 71,7 MB | 22,9 | 30 g | 686 MB |
| `job_steps` | 49,3 MB | 15,7 | 30 g | 472 MB |
| `job_events` (solo `progress`) | 25,0 MB | 8,0 | 30 g | 239 MB |
| `job_payloads` | 6,6 MB | 2,1 | 30 g | 64 MB |
| `dead_letter_jobs` | 4,0 MB | 1,3 | 14 g | 18 MB |
| `job_registry_metrics` | 2,6 MB | 0,8 | 7 g | 6 MB |
| **`jobs` totale** | **327 MB** | **~48** | — | **~3,0 GB** |
| `resource_observations` + indici | 176,1 MB | 56,2 | 7 g | 393 MB |
| `render_attempt_analytics` | 11,8 MB | 3,8 | 7 g | 26 MB |
| `api_requests` (media) | 5,4 MB | 1,7 | 7 g | 12 MB |
| **`media` totale** | **216 MB** | **~56** | — | **~430 MB** |
| `run_observability` | 167,2 MB | 53,3 | 7 g | 373 MB |
| `run_report_snapshots` | 37,0 MB | 11,8 | 7 g | 83 MB |
| `run_operation_observations` + indici | 23,1 MB | 7,4 | 7 g | 52 MB |
| `run_stage_observations` + indici | 7,5 MB | 2,4 | 7 g | 17 MB |
| **`observability` totale** | **240 MB** | **~53** | — | **~525 MB** |

**Totale a regime ≈ 4,0 GB** (oggi 806 MB con la cache). La tabella
`semantic_cache_entries` ha una finestra di 30 giorni dal 2026-12-07 (vedi
§7); le altre tabelle del piano `cache` (`overlay_render_cache_entries`,
`vidrush_provider_cache`) restano senza retention e crescono lineari.

Conseguenze operative:

- `media` e `observability` si stabilizzano **dopo 7 giorni** dall'attivazione
  (finestra telemetria); `jobs` dopo **30 giorni** (storia job).
- Con il rate attuale `jobs.db` supera **1 GiB intorno al giorno 15** e si
  ferma intorno a 3 GB: la soglia di alert del ticket (1 GB) è **sotto il
  livello di regime**, quindi suona a metà rampa e non distingue “retention
  rotta” da “retention che funziona”. Va decisa (§6).
- La crescita di `media` è per l'82% `resource_observations` (tabella + 4
  indici per host/run/job/attempt): ~1 campione al secondo. Se 430 MB non sono
  accettabili, la leva è il sample rate o la finestra, non il `VACUUM`.
- Il criterio “< 500 MB di crescita in 30 giorni” del ticket è **deriva a
  regime**, non rampa: dal giorno 30 al 60 la crescita attesa è ~0; nei primi
  30 giorni `jobs` aggiunge ~1,4 GB prima di stabilizzarsi.

La proiezione assume che il rate dei tre giorni (1.205 job, carico d'audit e
replay incluso) continui: **va rifatta** con `--record` dopo un ciclo completo
di retention.

---

## 3. Quando fare il VACUUM offline

| Trigger | Soglia | Perché |
|---|---|---|
| Freelist alto | ≥ 10% del file o ≥ 100 MB | pagine libere che nessuno reclaimerà (`auto_vacuum=0`) |
| Delete una tantum | > 100 MB in un colpo | es. 63.953 righe di `job_registry_metrics` del timer legacy |
| Cambio `auto_vacuum` | una volta sola | `PRAGMA auto_vacuum` richiede un `VACUUM` completo per avere effetto |
| Archivio/backup offsite | prima della copia | `VACUUM INTO` produce un file compatto e verificabile |
| **Mai** | durante `system.cleanup`, un job attivo o un backup | serve accesso esclusivo per lo swap |

Il controllo del trigger è già strumentato:

```bash
scripts/ops/db-growth.sh          # stampa “↳ freelist ≥ 10%: cue for the offline VACUUM plan”
scripts/ops/db-growth.sh --json   # reclaimable_bytes e freelist_pct per piano
```

---

## 4. Procedura (variante A, raccomandata): copia verificata + swap atomico

Vantaggi: la copia compatta è verificata **prima** di toccare il DB vivo,
esiste un artefatto di rollback, e il downtime è dominato da stop/start.
Sostituisce un file per volta: quattro piani = quattro finestre brevi, oppure
una sola finestra con i quattro file.

```bash
set -euo pipefail
REPO=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
DATA="$REPO/data"
DB="$DATA/jobs/jobs.db.sqlite"          # ripetere per media, observability, cache
DBNAME="$(basename "$DB")"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
WORK="$DATA/vacuum-$STAMP"              # stesso filesystem: lo swap è un mv
ROLL="$DATA/backups/vacuum-$STAMP"      # rollback, tenuto 7 giorni
mkdir -p "$WORK" "$ROLL"
```

### 4.1 Arresto e checkpoint

```bash
# 1. nessun job in volo (o accettare l'interruzione, con job già persistiti)
sqlite3 -readonly "$DATA/jobs/jobs.db.sqlite" \
  "select status, count(*) from jobs group by status;"

# 2. fermare l'unico writer
sudo systemctl stop pipelinegen

# 3. checkpoint del WAL residuo: dopo lo stop deve essere 0 o assente
sqlite3 "$DB" "PRAGMA wal_checkpoint(TRUNCATE);"
ls -l "$DB"-wal "$DB"-shm 2>/dev/null || true
```

### 4.2 Copia compatta e verifica (a servizio fermo)

```bash
# 4. copia compatta: 1,68 s misurati per 343 MB
sqlite3 "$DB" "VACUUM INTO '$WORK/$DBNAME'"

# 5. integrità e chiavi esterne sulla copia, non sul vivo
sqlite3 -readonly "$WORK/$DBNAME" "PRAGMA integrity_check;"     # -> ok
sqlite3 -readonly "$WORK/$DBNAME" "PRAGMA foreign_key_check;"   # -> nessuna riga

# 6. parità righe per tabella (a servizio fermo è esatta)
for t in $(sqlite3 -readonly "$DB" \
      "select name from sqlite_master where type='table' and name not like 'sqlite_%'"); do
  a=$(sqlite3 -readonly "$DB" "select count(*) from \"$t\";")
  b=$(sqlite3 -readonly "$WORK/$DBNAME" "select count(*) from \"$t\";")
  [ "$a" = "$b" ] || echo "MISMATCH $t: vivo=$a copia=$b"
done

# 7. ledger migrazioni e pagina libera della copia
for f in "$DB" "$WORK/$DBNAME"; do
  printf '%s: ' "$f"
  sqlite3 -readonly "$f" "select (select * from pragma_freelist_count),
    (select * from pragma_page_count)*(select * from pragma_page_size),
    (select max(version) from schema_migrations);"
done
stat -c '%n %s' "$WORK/$DBNAME"
```

La copia deve avere `freelist_count = 0`, `page_count×page_size` uguale alla
dimensione del file e lo stesso `max(version)` del ledger.

### 4.3 Swap e riavvio

```bash
# 8. snapshot del file corrente + WAL/SHM nella cartella di rollback
cp -p "$DB" "$ROLL/$DBNAME"
[ -f "$DB"-wal ] && cp -p "$DB"-wal "$ROLL/" || true
[ -f "$DB"-shm ] && cp -p "$DB"-shm "$ROLL/" || true

# 9. permessi identici prima dello swap (chown richiede root)
sudo chown --reference="$DB" "$WORK/$DBNAME"
chmod --reference="$DB" "$WORK/$DBNAME"

# 10. swap: il WAL/SHM appartengono al vecchio file e non devono sopravvivere
mv "$DB" "$ROLL/$DBNAME.old"
mv "$WORK/$DBNAME" "$DB"
rm -f "$DB"-wal "$DB"-shm

# 11. riavvio e salute
sudo systemctl start pipelinegen
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8000/health
```

### 4.4 Verifica post-riavvio

```bash
scripts/ops/db-growth.sh --verbose | head -20
sqlite3 -readonly "$DATA/jobs/jobs.db.sqlite" "pragma integrity_check; pragma freelist_count;"
journalctl -u pipelinegen --since '5 min ago' | grep -Ei 'migrat|retention|vacuum|error'
```

Attesi: `integrity_check=ok`, `freelist_count=0`, ledger invariato (nessuna
migrazione pendente), un job di prova che parte (`/health` 200 e claim
successivo). Il primo `system.cleanup` (2 minuti dopo lo start) deve riportare
`retention_db_0/1/2`.

### 4.5 Rollback

```bash
sudo systemctl stop pipelinegen
rm -f "$DATA/jobs/jobs.db.sqlite" "$DATA/jobs/jobs.db.sqlite"-wal "$DATA/jobs/jobs.db.sqlite"-shm
cp -p "$ROLL/$DBNAME" "$DB"
sudo systemctl start pipelinegen
```

Conservare `$ROLL` per 7 giorni. Un `VACUUM` interrotto non corrompe il file
(SQLite lo esegue in transazione), ma il rollback è comunque la via più rapida
se la verifica fallisce.

---

## 5. Variante B: `VACUUM` in place (più semplice, nessuno swap)

Con il servizio fermo, `VACUUM` riscrive il file sul posto:

```bash
sudo systemctl stop pipelinegen
sqlite3 "$DB" "PRAGMA wal_checkpoint(TRUNCATE); VACUUM; PRAGMA wal_checkpoint(TRUNCATE);"
sqlite3 -readonly "$DB" "pragma integrity_check; pragma freelist_count;"
sudo systemctl start pipelinegen
```

Serve spazio libero pari alla dimensione del DB nella stessa directory (oggi
73 GB liberi). È la scelta giusta per `cache` e per i piani piccoli; la
variante A conviene su `jobs.db`, dove il file di rollback verificato ha valore
anche come backup compatto.

Ordine consigliato: `cache` → `observability` → `media` → `jobs`, così la
procedura si valida sul piano più piccolo e si chiude sul più trafficato.

### Opzione una-tantum: `auto_vacuum=INCREMENTAL`

Con `auto_vacuum=0` l'`incremental_vacuum(500)` che `system.cleanup` esegue a
ogni giro non restituisce nulla. Attivando il modo incrementale (stessa
finestra offline, perché serve un `VACUUM` completo) quel codice inizia a
funzionare e le pagine liberate dai delete giornalieri vengono recuperate
senza un full `VACUUM` notturno:

```bash
sudo systemctl stop pipelinegen
sqlite3 "$DB" "PRAGMA auto_vacuum=INCREMENTAL; VACUUM;"
sqlite3 -readonly "$DB" "pragma auto_vacuum;"   # -> 2
sudo systemctl start pipelinegen
```

Costo: un ulteriore `VACUUM` completo per piano, e il file cambia layout
(pointer map). È reversibile solo con un altro `VACUUM` dopo
`PRAGMA auto_vacuum=NONE`. Da decidere insieme al destino del timer legacy:
è l'alternativa a tenere il timer come unico reclaimer.

---

## 6. Metriche e alert di crescita

Lo strumento è `scripts/ops/db-growth.sh` (sola lettura di default; nessun
file scritto senza `--record`). Gira in ~10 s sui quattro piani reali.

```bash
scripts/ops/db-growth.sh                 # riepilogo umano
scripts/ops/db-growth.sh --verbose       # righe ed età per tabella
scripts/ops/db-growth.sh --json          # contratto macchina
scripts/ops/db-growth.sh --record --check # cron: campiona, valuta, exit 1 su breach
```

Output reale (2026-12-07T11:01Z):

```
media             216.0 MB  wal    9.8 MB  reclaimable     0.0 MB (0.0%)  auto_vacuum=0  rows 328080  oldest 3.1 d  growth n/a
jobs              327.3 MB  wal   34.9 MB  reclaimable     0.0 MB (0.0%)  auto_vacuum=0  rows 96764  oldest 3.1 d  growth n/a
observability     239.9 MB  wal    4.5 MB  reclaimable     0.0 MB (0.0%)  auto_vacuum=0  rows 73842  oldest 3.1 d  growth n/a
cache              22.9 MB  wal    4.0 MB  reclaimable     0.1 MB (0.4%)  auto_vacuum=0  rows 2226  oldest 3.1 d  growth n/a
```

La crescita appare dal secondo campione: confronta la dimensione attuale con
il primo campione dentro `--window-hours` (default 36) e riporta `growth MB/d`.
L'history è un TSV accodato in `<data-dir>/db-growth-history.tsv`:

```
ts  plane  size_bytes  wal_bytes  freelist_bytes  tables  rows  oldest_days
```

### Soglie e azioni

| Segnale | Condizione | Azione |
|---|---|---|
| `db_size` jobs | `size_bytes > 1 GiB` | verificare `retention_db_*` nell'ultimo `system.cleanup`; se gira, la soglia va rivista (§2: regime ~3 GB) |
| `db_growth` | `growth > 200 MB/day` per piano | `--verbose` + `dbstat` per la tabella dominante |
| `retention_lag` | `oldest_days` > finestra + 1 (jobs 31, telemetria 8) | la retention non sta girando: build/ledger/keys, non il DB |
| `db_freelist` | `reclaimable ≥ 10%` del file | finestra VACUUM offline (§4) |
| `db_wal` | WAL > 256 MB per 30 min | checkpoint bloccato o lettore long-lived; non è un problema di retention |

`--check` implementa oggi le prime due (exit 1) e stampa il cue del freelist
senza fallire; `retention_lag` e `db_wal` vanno letti dal `--json` finché non
c'è un esportatore Prometheus.

### Campionamento giornaliero

Il timer replica il pattern del timer retention già installato (03:30, poi il
campione di crescita alle 04:00):

```ini
# /etc/systemd/system/pipelinegen-db-growth.service
[Unit]
Description=PipelineGen SQLite growth sample (ticket 10)
After=pipelinegen.service

[Service]
Type=oneshot
User=pierone
Group=pipelinegen-agents
WorkingDirectory=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
Environment=VELOX_DATA_DIR=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/data
ExecStart=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/scripts/ops/db-growth.sh --record --check
Nice=10
IOSchedulingClass=idle
TimeoutStartSec=10min
```

```ini
# /etc/systemd/system/pipelinegen-db-growth.timer
[Unit]
Description=Daily PipelineGen SQLite growth sample

[Timer]
OnCalendar=*-*-* 04:00:00
Persistent=true
RandomizedDelaySec=300
Unit=pipelinegen-db-growth.service

[Install]
WantedBy=timers.target
```

Installazione e verifica (una volta):

```bash
sudo install -m 0644 pipelinegen-db-growth.service pipelinegen-db-growth.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now pipelinegen-db-growth.timer
systemctl list-timers pipelinegen-db-growth.timer
journalctl -u pipelinegen-db-growth.service -n 20
```

### Contratto per l'esportatore (non ancora cablato)

Se in futuro le stesse misure entrano in `/metrics`, i nomi sono già fissati
dallo script: `pipelinegen_db_size_bytes{plane}`,
`pipelinegen_db_wal_bytes{plane}`,
`pipelinegen_db_reclaimable_bytes{plane}`,
`pipelinegen_db_rows{plane,table}`,
`pipelinegen_db_oldest_row_days{plane,table}`,
`pipelinegen_db_growth_bytes_per_day{plane}`. L'alert PromQL equivalente è
`pipelinegen_db_growth_bytes_per_day > 200*1024*1024` per 24 h. Fino ad allora
la soglia la valuta `--check` sull'history TSV.

---

## 7. Copertura cache: `semantic_cache_entries` (chiuso 2026-12-07)

Il buco rilevato scrivendo questo piano — piano `cache` fuori dai repository di
manutenzione e `semantic_cache_entries` fuori da `DefaultRetentionOps`, con
`DeleteExpired` senza chiamanti — è stato chiuso nel codice:

- `DefaultRetentionOps` contiene
  `{Table: "semantic_cache_entries", TimeColumn: "stored_at", Cutoff: now-30d}`;
  la finestra è quella della storia job, non quella della telemetria, perché
  l'entry è un artefatto ricostruibile che vale come acceleratore di run
  ripetute.
- `BuildMaintBundle` registra anche `dbs.Cache` tra i repository di
  manutenzione: il piano unione gira su **quattro** piani (primary, jobs, logs,
  cache), le tabelle degli altri piani risultano `skipped`, non errore.
  `TestRunRetentionAppliesUnionPlanToCachePlane` blocca la regressione: due
  piani registrati, un solo `semantic_cache_entries` potato, e ogni altra voce
  `table not present` sul piano cache. La variante
  `TestRunRetentionDryRunCountsWithoutDeleting` pinna il dry-run: stessi
  conteggi, zero cancellazioni, nessun `VACUUM`.

Effetto: dopo il deploy del ticket 04, un `system.cleanup` pota la cache per
`stored_at` e la misura `db-growth.sh --verbose` deve mostrare l'età della riga
più vecchia ferma a 30 giorni invece di crescere.

Il piano `cache` resta a rischio per le **altre** tabelle:
`overlay_render_cache_entries` (13,1 MB) e `vidrush_provider_cache` (8,7 MB)
non hanno TTL e non sono in `DefaultRetentionOps`. Se crescono, la leva è una
loro finestra o il `DeleteExpired` del rispettivo store, non il `VACUUM`.

---

## 8. Cosa non fare

- **Non** fare `DROP TABLE` delle 18 tabelle vuote: la verifica del ticket 10
  ha mostrato che hanno tutte un writer vivo. Non liberano spazio e rompono il
  primo run che attraversa quel percorso.
- **Non** eseguire `VACUUM` mentre `system.cleanup` sta girando o con job in
  volo: serve accesso esclusivo e si perde la verifica di parità.
- **Non** toccare `data/pipelinegen.db.sqlite` (orfano fermo al 18/11) né
  `media.db` a 0 byte: sono in quarantena del ticket 11, non piani attivi.
- **Non** scambiare il file senza rimuovere `-wal`/`-shm`: appartengono al file
  vecchio e SQLite li rigiocherebbe sul nuovo.
- **Non** fidarsi di “incremental vacuum completed” come prova di spazio
  reclamato: con `auto_vacuum=0` non fa nulla. La prova è
  `freelist_count`/`reclaimable_bytes` prima e dopo.

---

## Riferimenti

- [Ticket 10](../tickets/audit-lean-20261207/archive/10-retention-ttl-database.md)
- [PIANO-COMPLETAMENTO.md §10](../tickets/audit-lean-20261207/PIANO-COMPLETAMENTO.md)
- `internal/platform/sqlite/retention_plans.go` — piano unico
- `internal/platform/sqlite/retention.go` — `ApplyRetentionPlan` (VACUUM dopo i delete)
- `internal/capabilities/assets/maintenance/run_cleanup.go` — `system.cleanup`
- `scripts/ops/db-growth.sh` — metriche di crescita
- [storage-data-layout.md](storage-data-layout.md) — percorsi dei piani
