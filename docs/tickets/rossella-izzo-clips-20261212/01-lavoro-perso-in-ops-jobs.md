# 01 — La cartella di lavoro in `ops/jobs/` si svuota durante il run

**Data:** 2026-12-12
**Priorità:** P0 (perdita di lavoro non ricostruibile in automatico)
**Osservato durante:** batch `rossella_izzo_clips_20261212`
**Area:** `ops/jobs/`, `cmd/velox/gc.go`, `pipelinegen-scratch-gc.timer`,
`pipelinegen-retention.timer`
**Stato:** PARZIALE — cartella spostata in `data/jobs/` + `snapshot()` nello script (fatto); **terza occorrenza (2026-12-13 04:15Z) con causa identificata: cron `retention_ops_jobs.sh --apply`** (§1.1); le due occorrenze del 2026-12-12 restano senza causa; guardia DataDir in `ops/` non fatta (dipende da 05).

---

## 1. Cosa è successo

Alle ~09:30, mentre il batch stava tagliando le clip, il contenuto della job dir è
sparito:

```text
prima   plan.json build_clips.py README.md json/ manifests/ transcripts/
        uploaded.tsv indexed/ sources/ clips/
dopo    plan.json sources/ clips/          ← plan.json sopravvissuto, tutto il resto no
```

`plan.json` era il file **più vecchio** della dir; gli altri erano stati scritti nei minuti
precedenti. Nessun messaggio d'errore nei comandi in corso, nessuna riga nei log
dell'applicazione. I media erano già in `data/media/clips/saggezza/rossella-izzo/`, quindi
i 66 file si sono salvati e tutto il resto è stato ricostruito a mano.

**Seconda occorrenza, stesso giorno, 09:45:32 UTC.** Durante la scrittura di questi ticket
la cartella è sparita **per intero**, `plan.json` compreso (`stat` di `ops/jobs`:
mtime 09:45:32). Prova che l'evento non tocca il resto del repository: i ticket in
`docs/tickets/rossella-izzo-clips-20261212/` sono rimasti tutti, la cartella sorella
`ops/jobs/rossella_izzo_stock_20261212/` pure, e il backup in `data/` ha retto. Il batch
non ha subito danni: Drive e catalogo contenevano già tutto, e in 2 minuti la cartella di
lavoro è stata rigenerata da `uploaded.tsv` + `drive-ls` + DB (66 manifest, 21 JSON,
66 marker).

### 1.1 Terza occorrenza, 2026-12-13 04:15Z — causa trovata

Il 2026-12-13 alle 04:15:03Z sono sparite **8 directory** di `ops/jobs/`,
**2205 file tracciati** (tutti recuperabili da `HEAD`):

| Directory | File tracciati |
|---|---:|
| `saggezza_clips_20261205` | 1304 |
| `saggezza_clips_backlog_20261205` | 751 |
| `de_gennaro_contorno_20261204` | 67 |
| `mafia_saggezza_20261205` | 45 |
| `produzioni-20261205` | 18 |
| `gratteri_longform_20261203` | 10 |
| `bench_whisper4_20261205` | 10 |
| `cumulative-overlay-debug-10types-20261205` | non tracciata |

**Causa:** cron utente `15 4 * * * /home/pierone/retention_ops_jobs.sh --apply`
(`crontab -l`, tag `velox-ops-jobs-retention`). Lo script, creato il 2026-12-11
17:17, cancella con `rm -rf` le directory di `ops/jobs/` il cui file più recente
è più vecchio di `RETENTION_DAYS=7`, tenendo le `RETENTION_KEEP=10` più recenti.
Log `/home/pierone/retention_ops_jobs.log`:

```text
=== 2026-12-13T04:15:03+00:00 ops/jobs retention (APPLY) days=7 keep=10
    cutoff=2026-12-06T04:15:03+00:00 ===
removed saggezza_clips_20261205 (20M, newest 2026-12-05)
removed de_gennaro_contorno_20261204 (1.7M, newest 2026-12-05)
…
summary: dirs=105 candidates_removed=8 freed=34 MiB kept_recent=10 kept_young=87
```

Lo script **non conosce git**: cancella anche file tracciati, e non sa quali
directory sono citate da un ticket o da un payload. Da qui i 2205 `D` in
`git status`, che tengono rossi `verify-clean-build` e i gate `git_dirty`.

**Cosa questa causa NON spiega:** le due sparizioni del 2026-12-12 (09:30 e
09:45Z). Nel log ci sono solo le esecuzioni delle 04:15 (4 rimozioni il 12/12,
8 il 13/12): alle 09:30 e alle 09:45 non ha girato nulla. Quelle due restano
senza causa e il piano diagnostico di §4 rimane valido per loro.

**Ripristino:**

```bash
cd refactored
git checkout -- ops/jobs
git status --porcelain ops/jobs | grep -c '^ D'   # atteso: 0
```

## 2. Impatto

- ~40 minuti di lavoro persi (23 transcript JSON, manifest, `uploaded.tsv`, README).
- Ricostruzione possibile solo perché lo stato vero sta su Drive + `data/`; chi non ha
  quel doppio strato perde il batch.
- Rischio sistemico: **qualsiasi** job che costruisce manifest o payload in `ops/jobs/`
  mentre gira è esposto allo stesso evento.

## 3. Cosa ho escluso (e con quale prova)

| Sospetto | Prova | Esito |
|---|---|---|
| `pipelinegen-scratch-gc` (`bin/velox gc --older-than 24h --apply`) | `cmd/velox/gc.go:147` raccoglie **solo** `<tempRoot>/pipelinegen/jobs`, `<data>/tmp/*`, `/var/tmp/pipelinegen-final-*`. Prova diretta dopo la seconda occorrenza: `./bin/velox gc --older-than 24h --json` → `"data_dir": "data"`, `"temp_root": "data/tmp"`, `"applied": false`, nessun target fuori da `data/` | **escluso** (percorso + dry-run di default) |
| `pipelinegen-retention` (`bin/admin db retention`) | opera su SQLite (job/observability/media), `WorkingDirectory` = repo; `systemctl list-timers` → ultima esecuzione 03:34 UTC, **non** 09:45 | escluso per timing |
| `systemd-tmpfiles` | `systemd-tmpfiles-clean.timer` ha girato alle 07:22 UTC, non 09:45 | escluso per timing |
| `scripts/ci/*` e trad `rm -rf` | `grep -rn "rm -rf" scripts ops/systemd` → solo tmp dir dei test e worktree CI | escluso per timing (nessuna CI in corso) |
| `git clean` | i file non erano tracciati ma `plan.json` è sopravvissuto: un clean li avrebbe tolti entrambi | **escluso** dal pattern |
| Il mio stesso batch | `build_clips.py` non contiene `unlink`/`rmtree` su `ops/jobs` | escluso per codice |

Il pattern «vecchio sopravvive, nuovi spariscono» è compatibile con un criterio di
**retention per mtime** (cancella i file con mtime > soglia), che nessuno degli strumenti
verificati implementa su `ops/jobs`.

## 4. Piano per identificare la causa (30 minuti, va fatto una volta)

1. Mettere una watch sul percorso, in background, prima del prossimo run:

   ```bash
   sudo inotifywait -m -r --timefmt '%F %T' --format '%T %e %w%f' \
     refactored/ops/jobs > /tmp/opsjobs-watch.log
   ```

2. Aggiungere la regola di audit (sopravvive al riavvio del watch):

   ```bash
   sudo auditctl -w /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs \
        -p wa -k opsjobs_mut
   # dopo l'evento:
   sudo ausearch -k opsjobs_mut -i | grep -E "type=UNLINK|type=RMDIR|comm="
   ```

3. Controllare i tmpfiles che possono puntare al repo:

   ```bash
   grep -rn "VeloxEditing\|ops/jobs" /usr/lib/tmpfiles.d /etc/tmpfiles.d 2>/dev/null
   sudo systemd-tmpfiles --dry-run --clean 2>/dev/null | grep -i velox
   ```

4. Estrarre le unit che girano nella finestra dell'evento:

   ```bash
   sudo journalctl --since "2026-12-12 09:15" --until "2026-12-12 09:45" -o short-precise \
     | grep -E "systemd\[1\]: (Starting|Started)" | sort -k8
   ```

5. Cercare nel codice ogni scrittura/cancellazione che risolva percorsi relativi alla
   **working directory** (la unit ha `WorkingDirectory=refactored/`):

   ```bash
   grep -rn "os.RemoveAll\|os.Remove(" --include=*.go cmd internal | grep -viE "_test|tmp|cas/"
   ```

   In particolare gli oggetti che ricevono `cfg.Storage.DataDir` **relativo**: qualunque
   processo lanciato con `cwd=refactored/` e DataDir `data` scrive dentro il repo.

## 5. Fix definitivo (indipendente dalla causa)

> **Applicato il 2026-12-12 alle 09:50 UTC.** La cartella di lavoro vive ora in
> `refactored/data/jobs/rossella_izzo_clips_20261212/` (plan, `build_clips.py`, README,
> `uploaded.tsv`, `json/` 21 file, `manifests/` 66, `indexed/` 66 marker). `ops/jobs/` non
> contiene più nulla di non rigenerabile per questo batch. Restano da fare i punti 2–4
> (payload durevole in `ops/`, `snapshot()` nello script, guardia sul DataDir).

Separare «artefatti del payload» da «cartella di lavoro»:

1. **`ops/jobs/<nome>/`** contiene solo il payload durevole e un `README.md` di
   puntamento. Nient'altro.
2. **`data/jobs/<nome>/`** contiene tutto il resto (`json/`, `manifests/`, `transcripts/`,
   `uploaded.tsv`, script di build). `data/` non è toccato da GC, retention o tmpfiles:
   è il posto canonico per lo stato rigenerabile ma non ricreabile a costo zero.
3. Nello script di batch, prima di ogni stage, copia lo stato minimo in
   `data/jobs/<nome>/_backup/<timestamp>/` (plan + mappa Drive + manifest già indicizzati):

   ```python
   BACKUP = REPO / "data" / "jobs" / JOB.name / "_backup"
   def snapshot(label: str) -> None:
       dst = BACKUP / f"{datetime.utcnow():%Y%m%dT%H%M%SZ}-{label}"
       dst.mkdir(parents=True, exist_ok=True)
       for name in ("plan.json", "uploaded.tsv", "build_clips.py"):
           src = JOB / name
           if src.exists():
               shutil.copy2(src, dst / name)
   ```

   Chiamata all'inizio di `cut`, `upload`, `index`.
4. Guardia nel codice che risolve DataDir (`config`/`wiring`): se il percorso risolto
   finisce dentro `ops/`, abortire con un errore esplicito invece di scriverci.

## 6. Verifica / criteri di accettazione

- [ ] Un run completo di `build_clips.py all` non perde un solo file se la job dir viene
      cancellata a metà: `sync-tsv` rifà la mappa da Drive e `_backup/` rifà il resto.
- [ ] `find ops/jobs -newer <payload> -type f` dopo un run elenca **solo** payload e README.
- [ ] Test di regressione: unit test che costruisce un `ComposeRoot` con DataDir relativo e
      `cwd=ops/jobs/x`, e si aspetta un errore (non un `data/cas` dentro la job).
- [ ] La causa è documentata con l'output di `inotifywait`/`ausearch` oppure il watch resta attivo e il ticket resta APERTO con quella nota.
- [x] La causa della terza occorrenza è documentata: cron `retention_ops_jobs.sh
      --apply` delle 04:15, con il log di `removed …` (§1.1).
- [x] Il cron retention non rimuove file **tracciati**. **FATTO 2026-12-19**:
      `/home/pierone/retention_ops_jobs.sh` riscritto con (1) guardia
      `git -C "$REPO" ls-files -- "$path"` che salta sempre le directory con
      file tracciati (voce di log `kept tracked <name>`), (2) quarantena
      `mv` in `/home/pierone/retention_ops_jobs_quarantine/` invece di
      `rm -rf`, con comando di restore loggato. Prova eseguita il
      2026-12-19: esecuzione `--apply` con `git status --porcelain ops/jobs`
      vuoto prima e dopo (0 righe), e esercizio positivo del guard con
      `RETENTION_DAYS=-1 --apply` → `kept_tracked=128`, `candidates_removed=0`,
      `git status --porcelain ops/jobs` invariato (0 righe prima e dopo).
      Backup dello script precedente: `/home/pierone/retention_ops_jobs.sh.bak-20261219`.
