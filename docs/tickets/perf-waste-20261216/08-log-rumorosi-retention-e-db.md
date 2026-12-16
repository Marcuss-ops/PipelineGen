# 08 — Log rumorosi, retention e dimensione del DB

**Data:** 2026-12-16
**Priorità:** P2 — manutenzione; il grosso del rumore si chiude con 03
**Area:** `journalctl -u pipelinegen` (systemd journal),
`refactored/internal/capabilities/jobs/worker.go`,
`internal/capabilities/scripts/jobs/generation_handler.go`,
`internal/platform/sqlite/retention_plans.go`,
`data/jobs/jobs.db.sqlite`
**Spreco:** Spazio disco, I/O e tempo di lettura dei log
**Stato:** APERTO

## Sintomo misurato (2026-12-16)

| Voce | Valore |
|---|---:|
| Righe di log pipelinegen oggi | ~418k |
| Dimensione log oggi | **124 MB** |
| Warning `failed to requeue retry-wait job` | **250.745** = 67,1 MB = **54%** |
| `jobs.db.sqlite` | **2,45 GB** |
| Step `worker.execution` + `post_writer_finalize` oggi | ~17.370 + 17.354 |
| Finestra retention `job_steps` / `job_events` | 30 giorni (`retention_plans.go`) |

La causa del 54% del log è il ticket 03. Qui si chiude il resto: cosa
loggare, per quanto tempo tenere i log e il DB, e come misurare.

## Evidenza nel codice (verificata)

- `internal/capabilities/jobs/worker.go:565-593`: `requeueDueRetries`
  logga un warning per ogni errore che non sia `ErrTransitionConflict`
  (la race del ticket 03 cade qui).
- `internal/capabilities/scripts/jobs/generation_handler.go:106-119`:
  `script_longform_deferred` è a livello Info a ogni deferral.
- `internal/platform/sqlite/retention_plans.go:41-80`: piani retention
  attivi (`job_steps` 30 gg, `job_events` progress 30 gg, `job_payloads`
  30 gg, `outbox_events` 7 gg, ecc.).
- `internal/app/modules/lifecycle/maintenance.go:131`: job `system.cleanup`
  applica i piani; 4 esecuzioni oggi.

## Passo 1 — chiudere il rumore alla fonte

1. Il warning `failed to requeue retry-wait job` sparisce con il fix del
   ticket 03. Verificare contando le righe dopo il deploy.
2. `script_longform_deferred` in Info: con la notifica del ticket 03 i
   deferral diventano rari; comunque campionare (1 riga ogni 100 per job o
   livello Debug con contatore metrico `longform_lane_deferrals_total`).
3. Aggiungere un test che, con un job in `RETRY_WAIT` e due worker
   concorrenti, non vengano emessi warning di requeue.
4. Controllare gli altri log ad alta frequenza di oggi e classificare:

```bash
journalctl -u pipelinegen --since '2026-12-16 00:00' --no-pager -o cat \
 | awk '{msg=$0; sub(/^.*pipelinegen\[[0-9]+\]: /,"",msg); print substr(msg,1,120)}' \
 | sort | uniq -c | sort -rn | head -25
```

Portare a Debug o campionare i primi 2–3 pattern con più occorrenze non
diagnostiche.

## Passo 2 — retention del journal e dimensione DB

1. Impostare un tetto al journal di sistema (file di drop-in, non toccare
   altro):

```bash
sudo mkdir -p /etc/systemd/journald.conf.d
sudo tee /etc/systemd/journald.conf.d/velox.conf >/dev/null <<'EOF'
[Journal]
SystemMaxUse=500M
SystemKeepFree=2G
MaxRetentionSec=14day
EOF
sudo systemctl restart systemd-journald
journalctl --disk-usage
```

2. Verificare che `system.cleanup` applichi i piani retention una volta al
   giorno e che `jobs.db.sqlite` non cresca per i deferral (ticket 03):
   confrontare la crescita nelle 24 h prima/dopo.
3. Se dopo il ticket 03 il DB resta sopra i 2 GB per dati storici, pianificare
   un vacuum offline seguendo
   [`docs/operations/db-offline-vacuum-and-growth.md`](../../operations/db-offline-vacuum-and-growth.md);
   non eseguire `VACUUM` a caldo su un DB attivo.
4. Controllare la dimensione delle tabelle principali per capire dove stanno
   i 2,45 GB:

```bash
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
 "select name, sum(pgsize)/1024/1024 as mb from dbstat group by name order by mb desc limit 12;"
```

## Passo 3 — misura e chiusura

Criteri numerici da scrivere nel ticket:

- log pipelinegen per giorno < 30 MB dopo il ticket 03 e il campionamento;
- 0 warning `failed to requeue retry-wait job` in una finestra con
  longform in coda;
- `journalctl --disk-usage` sotto il tetto configurato;
- crescita giornaliera di `job_steps` ridotta in proporzione ai deferral
  eliminati;
- nessun errore diagnostico perso: i guasti veri restano visibili a Info o
  Warning.

## Criteri di accettazione

- [ ] Fix del ticket 03 distribuito: warning di requeue = 0.
- [ ] Deferral longform non scrive più una riga Info per ogni giro.
- [ ] Top-25 dei pattern di log classificata; i pattern non diagnostici
      ridotti o campionati con contatore metrico.
- [ ] Tetto journal configurato e verificato con `journalctl --disk-usage`.
- [ ] Dimensione DB e crescita giornaliera misurate prima/dopo.

## Rischi e rollback

- **Perdere un log utile**: campionare solo pattern non diagnostici; errori
  e warning restano sempre a livello pieno.
- **Tetto journal troppo basso**: `SystemMaxUse=500M` conserva giorni di
  log dopo la riduzione; se serve, alzarlo o aumentare `MaxRetentionSec`.
- **Vacuum a caldo**: vietato; usare solo la procedura offline documentata.
- **Rollback**: rimuovere il drop-in journald e ripristinare i livelli di
  log.
