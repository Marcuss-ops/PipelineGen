# 08 — [P1] Episodi già `SUCCEEDED` ri-eseguiti da zero: manca un guardrail contro le ri-esecuzioni

**Data:** 2026-12-16
**Stato:** CHIUSO sul guardrail (20:13Z) — commit `9dddca580` (guard + fix long-poll) e `cc03093a3`; deploy live `cc03093a3`. Restano non eseguiti: archivio Drive degli output duplicati di 05/09/10 e indagine sull'origine dei submit batch 08:03Z.
**Area:** `scripts/submit-and-poll.sh`, `scripts/tests/submit-and-poll_test.sh`, `ops/jobs/**/submitted_jobs.jsonl`

## Evidenza (DB `data/jobs/jobs.db.sqlite`, query di sola lettura)

| Project | v1 | v2 | v3 | v4 |
|---|---|---|---|---|
| `garlasco_only_05` | **SUCCEEDED** 07:09–07:43 | **SUCCEEDED** 08:03–09:02 (59 min) | — | — |
| `garlasco_only_08` | **SUCCEEDED** 07:09–07:53 | CANCELLED 08:37 | FAILED 11:44 | CANCELLED 12:54 (attesa 60,9 min) |
| `garlasco_only_09` | **SUCCEEDED** 07:43–07:48 | CANCELLED 08:37 | FAILED 10:48 | **SUCCEEDED** 11:44–12:26 |
| `garlasco_only_10` | **SUCCEEDED** 07:25–07:33 | CANCELLED 08:37 | **SUCCEEDED** 09:07–10:01 | — |

- 05 riuscito **due volte**; 09 e 10 riusciti dopo che esisteva già un `SUCCEEDED` con lo stesso project; 08 è rimasto senza v2/v3/v4 utili ma con 60,9 min di coda sprecati.
- Stima di ricomputo inutile: ~2,9 h di render/tempo GPU su job che avevano già un output completo.
- Il circuit breaker esistente (`submit-circuit-breaker.json`) blocca solo i fallimenti **deterministici** (FAILED con `error.class`), non i progetti già `SUCCEEDED`.
- Causa operativa probabile: alle 08:03Z sono stati risottoposti in blocco 05/06/08/09/10 (stesso minuto) e alle 08:38Z 06/08/09/10, senza controllare l'esito v1 in DB. Inoltre i payload/`submitted_jobs.jsonl` sono stati modificati a mano in working tree (vedi ticket 13).

## Soluzione passo-passo

### Passo 1 — Diagnosi puntuale (perché è successo)
1. Confronta i payload delle versioni:
   ```bash
   cd refactored
   git log --oneline -5 -- ops/jobs/garlasco_clips_only_serie10_20261215
   git diff -- ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-08-capo-ris-incastrato-stasi.generate.json
   ```
2. Controlla i Drive output di 05/09/10: se le v2/v3 hanno creato file duplicati con suffissi `-v2`, vanno archiviati/marcati, non cancellati in automatico.
3. Nel log di submit delle 08:03Z (`ops/jobs/.../logs/`) cerca se il submit era partito da un comando batch o da un retry automatico: scrivi l'esito in questo ticket (se è stato un retry automatico è un bug, va corretto alla radice).

### Passo 2 — Guardrail in `scripts/submit-and-poll.sh`
Aggiungi, accanto a `check_guard` (circa riga 308), un controllo "progetto già consegnato":
```bash
check_existing_success() {
  local db="${VELOX_JOBS_DB:-$ROOT/data/jobs/jobs.db.sqlite}" rows
  [[ -r "$db" ]] || return 0
  [[ "$project" =~ ^[A-Za-z0-9_-]+$ ]] || { echo "guard: project non valido: $project" >&2; exit 2; }
  rows=$(sqlite3 -readonly "$db" \
    "select id||' '||status||' '||coalesce(substr(completed_at,1,16),'-')
       from jobs where type='script.generate' and project='$project'
       and status='SUCCEEDED' order by completed_at desc limit 3;") || return 0
  if [[ -n "$rows" ]]; then
    if [[ -z "${ACK_PROJECT_SUCCESS:-}" ]]; then
      printf 'guard: progetto %s ha già un job SUCCEEDED:\n%s\n' "$project" "$rows" >&2
      printf 'guard: per ri-eseguire serve --ack-project-success "<motivo>"\n' >&2
      exit 1
    fi
    printf 'guard: ri-esecuzione autorizzata di %s (job già SUCCEEDED): %s\n' "$project" "$ACK_PROJECT_SUCCESS" >&2
  fi
}
```
- Parsing del nuovo flag `--ack-project-success "<motivo>"` (stesso schema di `--ack-previous-failure`, motivo non vuoto obbligatorio).
- Invoca `check_existing_success` **prima** di `/api/script/preflight` e prima del submit, sia nel ramo submit sia in `VELOX_PREFLIGHT_ONLY=1` (il preflight deve avvisare).
- Permetti bypass esplicito `VELOX_ALLOW_PROJECT_RERUN=1` solo per test automatici.
- Aggiorna l'usage in testa al file (riga 44).

### Passo 3 — Test
Aggiungi a `scripts/tests/submit-and-poll_test.sh` (o nuovo `submit_and_poll_project_guard_test.sh`) un caso con DB SQLite temporaneo:
1. project `p1` con job `SUCCEEDED` → submit senza flag esce 1 con messaggio `guard: progetto p1 ha già un job SUCCEEDED`;
2. stesso comando con `--ack-project-success "nuovo clip sostituito"` → passa;
3. project senza SUCCEEDED → passa.
```bash
bash -n scripts/submit-and-poll.sh
bash scripts/tests/submit-and-poll_test.sh
```

### Passo 4 — Pulizia delle duplicazioni
- Per `garlasco_only_05` (due SUCCEEDED), `09` e `10` (v1 + v2/v3): verifica su Drive quale file è quello buono (manifest + ffprobe + durata); conserva il migliore e archivia gli altri in una cartella `_superseded/` sul Drive (operazione manuale con conferma, nessun DELETE automatico).
- Aggiorna `extras`/`manifest.json` con `superseded_jobs`.

## Criteri di chiusura

- [ ] Causa delle 08:03/08:38 documentata nel ticket.
- [ ] `submit-and-poll.sh` rifiuta un project con `SUCCEEDED` senza `--ack-project-success`; test verdi.
- [ ] Eventuali output duplicati archiviati e documentati.
- [ ] Nessun nuovo caso di ri-esecuzione dopo un `SUCCEEDED` nelle 24 h successive.

## Esito 20:13Z

- Funzione `check_existing_success` in `scripts/submit-and-poll.sh`: se `jobs` ha un `script.generate` `SUCCEEDED` per lo stesso project, il submit/preflight esce 1 con `PROJECT_ALREADY_SUCCEEDED` e l'elenco dei job esistenti; si procede solo con `--ack-project-success "<motivo>"` (motivo non vuoto) o `VELOX_ALLOW_PROJECT_RERUN=1`. DB override `VELOX_JOBS_DB` (default `data/jobs/jobs.db.sqlite`).
- Verifica live: `VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh ... garlasco_only_08_... --allow-server-revision` → exit 1, `PROJECT_ALREADY_SUCCEEDED: project=garlasco_only_08_capo_ris_incastrato_stasi ha gia un job SUCCEEDED: job_1797404984451191846_2d47d920 ...`.
- **Bug incidentale risolto nello stesso commit:** il commit `164648f30` (ticket 05) aveva rotto `submit-and-poll.sh` inserendo apici singoli dentro il blocco `bash -c '...'` (righe 413/507/509): il long-poll non partiva e i test fallivano; apici corretti e fake curl aggiornato con `/api/jobs/:id/status`. `bash -n` e suite `scripts/tests/submit-and-poll_test.sh` verdi (inclusi i nuovi casi guard).
- Non fatto: archivio degli output duplicati su Drive (05/09/10) e causa documentata dei submit delle 08:03Z; il guardrail impedisce comunque il ripetersi del caso.
