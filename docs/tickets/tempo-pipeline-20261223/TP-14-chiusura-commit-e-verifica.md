# TP-14 · Chiusura: commit dei fix, test interrotti, verifica deploy

**Stato:** PRONTO codice — commit e suite completa verdi; deploy/live rinviati (job RUNNING attivo sulla piattaforma)
**Priorità:** P0
**Area:** working tree `refactored/`, `go build ./... && go test ./...`, deploy Producer/Master
**Evidenza:** alla fine dell'export della sessione del 23/12 (10:05Z) il working tree di `refactored/` ha **40 file modificati/nuovi non committati** (28 modificati + 12 nuovi, inclusi tutti i fix TP-01…TP-07) e l'ultima modifica (`prepare_whack_fx_payloads.py`) è seguita da `go build ./... && go test ./...` **senza risultato registrato**. Inoltre `ops/reports/pipeline-api-time-audit-20261223.md` e `ops/jobs/.../prepare_whack_fx_payloads.py` non sono committati.

[Indice della wave](00-INDEX.md) · Correlati: [TP-01](TP-01-preflight-probe-rotta-capability-remota.md), [TP-06](TP-06-guardia-retry-duplicati.md), [TP-07](TP-07-finestre-clip-microclip.md), [TP-11](TP-11-profilo-editoriale-payload.md)

## Problema

Il lavoro della sessione (i gate P0 che chiudono i buchi del 23/12) esiste solo nel filesystem locale. Un `git checkout`, un riavvio, un'altra sessione o un deploy da HEAD perderebbero tutto. La verifica completa non è stata registrata: l'ultimo `go test ./...` delle 09:52Z passava con un solo FAIL preesistente (`TestCredentialFileStaysBehindTheAuthWrapper`, corretto alle 09:56Z), ma dopo le modifiche di TP-07 e TP-11 non c'è un esito.

Inoltre la sessione ha consumato tempo in igiene improvvisata: 167 grep, 81 script Python usa-e-getta, file temporanei in `/tmp`, poll manuali. Serve una procedura di chiusura riutilizzabile.

## Dove intervenire

- `refactored/` (commit, test)
- (`ops/reports/`, `ops/jobs/longform_batch_20261223/` — sono dentro il repo principale? verificare il repo radice)
- deploy Producer/Master/Worker

## Soluzione passo per passo

1. **Revisione del diff.** Rivedere per area: preflight/stock (`handler_preflight*.go`, `clip_window.go`, `fixed_window_validation.go`), retry (`preflight_duplicate_retry.go`, `recent_failed_submits.go`, `payload_identity.go`), outbox (`outbox_ack_handler.go`, `identities.go`, `registry.go`, `build_outbox_handlers.go`), delivery (`remote_final_job.go`), script operativi (`prepare_whack_fx_payloads.py`, `tombstone_old_assets.go`, `clips_submit.py`), report. Verificare che ogni modifica risponda a un ticket di questa wave o delle wave precedenti.
2. **Separare in commit logici.** Almeno: (a) preflight fail-fast TP-01/02/03, (b) guardia retry TP-06, (c) outbox ack TP-04, (d) delivery restart TP-05, (e) clamp finestre TP-07, (f) payload Whack TP-11, (g) report audit. Ogni commit con messaggio che cita l'ID ticket.
3. **Chiudere la verifica interrotta.** Eseguire `go build ./... && go test ./...` per intero e salvare l'esito nel ticket; se qualcosa fallisce, correggere prima del commit. Verificare in particolare i test toccati da TP-07 (`clip_window`, `fixed_window_validation`, `handler_preflight_fixed_windows`, `handler_preflight_stock`, `handler_preflight_test`).
4. **Check-ticket e registro.** `bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/tempo-pipeline-20261223` deve passare; aggiornare lo stato di ogni ticket con commit hash ed esito dei test.
5. **Deploy coordinato.** Producer con il nuovo commit, Master 51 e Worker 57 allineati (TP-09). Dopo il deploy: `/health` con commit atteso, eventuali migrazioni DB, e un preflight negativo/positivo di prova.
6. **Verifica live minima.** Un preflight negativo (rotta rotta simulata o payload con finestra clampata) e un payload Whack che supera preflight + lint. Solo dopo i tre submit (uno per variante).
7. **Igiene operativa.** Spostare gli script di ispezione riutilizzabili in `ops/tools/` (TP-08) e rimuovere i file temporanei da `/tmp`; non lasciare lavori non committati a fine sessione.
8. **Chiusura amministrativa.** Aggiornare `docs/tickets/00-INDEX.md` con la voce della wave TP e lo stato reale (committato, distribuito, verificato live).

## Test da aggiungere

- Nessun test nuovo: la verifica è suites esistenti + check-tickets + prova live documentata.

```bash
cd refactored
go build ./...
go test ./... -count=1
bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/tempo-pipeline-20261223
git status --short   # deve essere vuoto dopo i commit
```

## Criteri di chiusura

- [x] `git status` pulito sul repository attivo: tutti i fix della wave committati con riferimento al ticket. (2026-12-24: `git status --short` vuoto in `refactored/`)
- [x] `go build ./... && go test ./...` verde con esito allegato. (2026-12-24: build OK; `go test ./... -count=1` → 382 pacchetti ok, 0 FAIL, `TEST_EXIT=0`)
- [ ] Producer, Master 51 e Worker 57 sulla versione attesa dopo il deploy (`/health`). Producer sì: `release_sha=d4daf1113`, `git_dirty=false`; Master 51 su `v1.4.100` (`6cd028f6` = `origin/main` del repo Master); Worker 57 non raggiungibile in SSH da questo host.
- [x] `check-tickets.sh` passa sui file della wave. (2026-12-24: `✅ check-tickets: 17 file(s) OK`)
- [ ] Un job Whack completo consegnato con i nuovi gate attivi. (serve il via dell'operatore: i 3 submit Whack partono al segnale)

## Non fare

- Non committare tutto in un unico commit opaco: serve tracciabilità ticket→commit.
- Non dichiarare chiusi i ticket TP-01…TP-07 solo per il test locale: manca deploy e prova live.

## Stato operativo — 2026-12-23

- Revisione del diff completata; il working tree contiene i fix TP-01…TP-07 + TP-11/13 + TP-08 e i ticket della wave.
- `go build ./...` e `go test ./<pacchetti toccati>` verdi; suite completa `go test ./...` in esecuzione.
- Resta: commit logici, aggiornamento esiti, deploy Producer/Master/Worker e prova live.

## Blocco deploy — 2026-12-23 11:39Z

- Nessun job `RUNNING`/`QUEUED` sul DB delle 11:39Z (l'ultimo `youtube_clip.extract` è terminato alle 11:36Z).
- Il deploy resta comunque impossibile in sicurezza adesso:
  1. `HEAD` locale (`b19bf3d22`) è **avanti di 14 commit** rispetto a `origin/main` (`633dd05e8`): `scripts/build-release.sh` rifiuta HEAD ≠ `origin/main` e non esiste ancora la release `/opt/pipelinegen/releases/<sha>`;
  2. il working tree ha **71 file modificati/non tracciati** di un'altra sessione (`cmd/admin`, `internal/platform/sqlite`, `internal/platform/postgres/media`, `migrations/postgres`, `docker-compose*.yml`, ecc.): `build-release.sh` rifiuta un worktree sporco;
  3. il servizio attivo gira su build dirty `a2b64265e` (health: `git_dirty=true`, build_time 11:10:43Z), che include il primo commit TP-15 ma non `1d7d3812e`/`ab35e32c1`/`b19bf3d22`.
- Passi corretti per sbloccare: pushare i commit su `origin/main` (o allineare il ramo concordato), attendere che l'altra sessione committi/chiuda i propri file, poi `scripts/build-release.sh` e `scripts/deploy/deploy-release.sh <sha> --drain`.
- Lato Master/Worker (`../.external/VeloxEditiingg`, clone locale dietro `origin/main`): `origin/main` ha già `version`/`commit`/`build_time` in `/health` ma non `service`/`routes_hash`, non deriva `/api/v1/jobs/capabilities` dal router e non ha la scadenza automatica delle issue prefetch: TP-09/10/12 restano PARZIALI.

## Stato operativo — 2026-12-24

- **Producer allineato:** il servizio locale gira `release_sha=d4daf1113`, `git_dirty=false`, `build_time=2026-12-23T20:05:53Z` (`/health`), `/ready` HTTP 200. Il lavoro della wave è quindi distribuito sul Producer.
- **Verifica riprodotta il 24/12 su `d4daf1113`:** `VELOX_PREFLIGHT_ONLY=1` con `whack100_...-finaljob-v18` → `ok:false` (`PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`, chapter-01 ~56s vs clip 38s); `...-finaljob-v21` → `ok:true`; `whack100_arrested_v23` → `ok:true`.
- **Suite completa:** `go build ./...` OK; `go test ./... -count=1` → 382 pacchetti ok, 0 FAIL, `TEST_EXIT=0` (07:47–07:56 UTC).
- **Master 51:** `https://veloxmanager.duckdns.org/health` → `version=1.4.100`, `commit=6cd028f6…`, `status=healthy`. `6cd028f6` è esattamente `origin/main` del repo Master (`VeloxEditiingg`), che contiene `GET /api/v1/jobs/capabilities` e le rotte di probe.
- **Worker 57 (`57.129.132.133`):** SSH rifiutato (`Permission denied (publickey)`), quindi deploy/verifica del Worker non sono eseguibili da questo host.
- **Non ancora eseguibile:** job Whack completo con i nuovi gate (serve il via dell'operatore).

**Commit:** `eb13b53e9`, `76d0d6ae3`, `ab35e32c1`, `84c1516ea`, `6e7115900`, `006e00008`, `758c3bbbb`, `7dc4dde78`, `a2b64265e`, `907a68445`, `1d7d3812e` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Producer: `/health` = `git_commit=d4daf1113`, `git_dirty=false`, `release_sha=d4daf1113`, `started_at=2026-12-24T07:35:47Z`; worktree pulito.
- Master 51: versione 1.4.100 (`6cd028f68ec4`) via `/health`; nessun `routes_hash`/`service` (vedi TP-09).
- Worker 57: non verificabile da questa workstation.
- `check-tickets.sh` sui quattro alberi del 23/12: 41 file OK.
