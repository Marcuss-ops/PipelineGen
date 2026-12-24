# Wave TP — Tempo perso e bonifiche strutturali · 2026-12-23

**Stato:** 15 ticket (10 P0, 4 P1, 1 P2): 12 PRONTO codice, 3 PARZIALI (TP-09, TP-10, TP-12: parte Master/Worker fuori `refactored/`). Producer **deployato** il 24/12 su `d4daf1113`; prove live parziali registrate nei singoli ticket (vedi «Verifica 2026-12-24»). Nessun ticket è ancora CHIUSO: la regola richiede evidenza live completa (job ID/metrica) o repo esterno.
**Scopo:** eliminare il lavoro sprecato nella pipeline `script.generate` e nella sessione operativa del 23/12, spostando i controlli prima del fan-out e rendendo impossibili i retry identici.
**Fonti:** sessione `freepi-session-2026-12-23T07-55-27-253Z` (07:55–10:05Z, 1.120 entry, 68 min di tool, 32 min di polling), [audit API del 23/12](../../../ops/reports/pipeline-api-time-audit-20261223.md) (55 job `script.generate`, 3.737 minuti di job-tempo) e stato del working tree di `refactored/`.

[Indice generale](../00-INDEX.md) · [Audit tempo API](../../../ops/reports/pipeline-api-time-audit-20261223.md) · [Wave SG](../script-generate-20261220/00-INDEX.md) · [Wave VS](../perf-generation-speed-20261222/00-INDEX.md) · [Wave JF](../job-failures-20261222/00-INDEX.md)

## Prima di leggere: cosa c'è davvero nel repository

Lo stato del 23/12 è chiuso in commit: `eb13b53e9` (preflight/stock/finestre/outbox/prewarm), `76d0d6ae3` + `ab35e32c1` (retry budget + metrica `script_submit_blocked_duplicate_total`), `84c1516ea` + `6e7115900` (delivery restart), `006e00008` + `1d7d3812e` (long-poll CLI e `job_inspect.py --probe-metrics`), `758c3bbbb` (ticket/report), `7dc4dde78` + `907a68445` + `a2b64265e` + `1d7d3812e` (TP-15: cache probe, semaforo, metriche, preflight, test).

Verifica: `go build ./... && go test ./... -count=1` verde a `aab78a866` (382 pacchetti ok, 0 FAIL). Dopo TP-15: pacchetti impattati verdi e `-race` verde su `assemblyready`/`sqlite`; run completo di HEAD pulito `1d7d3812e` in worktree isolato = 377 pacchetti ok e 5 FAIL **solo ambientali** (disco temporaneamente a 1,6 GiB < 5 GiB, `config.yaml` gitignored assente nel worktree, test `overlayjoin` che vieta path `/tmp`). Il working tree principale porta modifiche non committate di un'altra sessione (`cmd/admin/internal/database/*`, `internal/platform/sqlite/*`, `internal/platform/postgres/media/*`, `migrations/postgres/*`, `docker-compose*.yml`, `scene_text_generator.go`, `remotejob/client.go`, ecc.): non appartengono a questa wave, non vanno committate qui, e possono far fallire il run completo del working tree principale su `internal/platform/sqlite` (`TestStateMatrixMatchesLiveSchema`) mentre HEAD pulito passa.

Restano solo i passi live che richiedono deploy/repo Master: vedi TP-14.

## Dove è andato il tempo (evidenza)

| Voce | Misura | Fonte |
|---|---:|---|
| Job-tempo totale `script.generate` | 3.737 min | audit API 09:30Z |
| Attesa in coda longform | 3.130 min (**84%**) | media 96 min sui riusciti, max 222 min |
| Job falliti | 2.362 min (**63%**) | 43 job su 55 |
| `PUBLISHING_DOCUMENTS` falliti | 1.350 min (27 job) | errori anticipabili in preflight |
| `MEDIA_PREFLIGHT` falliti in 0 s | 772 min (12 job) | 72 min di coda per 0 s di lavoro |
| Submit per 15 video | 55 (40 falliti) | Whack timeline 8 tentativi |
| `GET /api/v1/jobs/{id}` sul final job | 385 (~32 per job) | nessun long-poll |
| Sessione agente: `sleep` di poll | 32,3 min su 130 | 12 chiamate bash |
| Sessione agente: grep+python one-off | 167 grep + 81 script | esplorazione manuale |
| Errori media outbox `asset.certification.decision` | 15.290/giorno | handle assente |

## Mappa dei ticket

### P0 — fail-fast, retry, payload

| ID | Ticket | Priorità | Stato |
|---|---|---|---|
| [TP-01](TP-01-preflight-probe-rotta-capability-remota.md) | Preflight fail-fast: probe reale di rotta e capability remote | P0 | PRONTO — codice+test, live dopo deploy |
| [TP-02](TP-02-stock-bounds-registrazione-preflight.md) | Stock bounds e registrazione asset già nel preflight | P0 | PRONTO — codice+test, live dopo deploy |
| [TP-03](TP-03-soft-floor-clip-only.md) | Soft-floor clip-only rivalidato e job ucciso | P0 | PRONTO — codice+test, live dopo deploy |
| [TP-04](TP-04-outbox-asset-certification-decision.md) | Outbox: handler/ack per `asset.certification.decision` | P0 | PRONTO — codice+test, 24h log dopo deploy |
| [TP-06](TP-06-guardia-retry-duplicati.md) | Guardia ai retry duplicati per `payload_sha256` | P0 | PRONTO — codice+test+metrica `script_submit_blocked_duplicate_total`, live dopo deploy |
| [TP-07](TP-07-finestre-clip-microclip.md) | Finestre clip, microclip e gate d'intro: clamp, non rifiuto | P0 | PRONTO — codice+test, payload rigenerati |
| [TP-11](TP-11-profilo-editoriale-payload.md) | Profilo editoriale unico e generatore payload corretto | P0 | PRONTO codice — payload verbatim con `--model` selezionabile, lint+preflight API verdi; submit live dopo deploy |
| [TP-09](TP-09-allineamento-binario-route-capability.md) | Allineamento binario/route/capability all'avvio | P0 | PARZIALE — lato Producer committato (`eb13b53e9`); self-check/deploy check Master fuori repo |
| [TP-14](TP-14-chiusura-commit-e-verifica.md) | Chiusura: commit dei fix, test interrotti, verifica deploy | P0 | PRONTO codice — commit e suite verde; deploy/live rimandati (working tree condiviso con altra sessione) |
| [TP-15](TP-15-certifica-una-volta-sola.md) | Certifica una volta sola: cache probe ffprobe e semaforo globale | P0 | PRONTO codice+test (`907a68445`+`1d7d3812e`) — misura live wave dopo deploy |

### P1 — attesa, osservabilità, consegna

| ID | Ticket | Priorità | Stato |
|---|---|---|---|
| [TP-05](TP-05-ripubblicazione-per-sha.md) | Ripubblicazione per SHA senza rifare il final job | P1 | PRONTO — endpoint+test, live dopo deploy |
| [TP-08](TP-08-polling-long-poll-ispezione.md) | Long-poll e strumento unico d'ispezione al posto del polling | P1 | PRONTO — long-poll CLI + `job_inspect.py` (anche `--probe-metrics`) |
| [TP-10](TP-10-stato-prefetch-journal-stale.md) | Stato prefetch/journal affidabile e diagnosi non fuorviante | P1 | PARZIALE — `job_inspect` lato Producer (`006e00008`, `1d7d3812e`); vista derivata su Master |
| [TP-12](TP-12-coda-longform-capacita.md) | Coda longform: capacità misurata e admission control | P1 | PARZIALE — metriche presenti, mancano lettura per-lane + decisione capacità |

### P2 — pulizia

| ID | Ticket | Priorità | Stato |
|---|---|---|---|
| [TP-13](TP-13-prewarm-mirato-cartella-stock.md) | Prewarm mirato e cartella stock come errore, non warning | P2 | PRONTO — prewarm da media plan + STOCK_FOLDER_FOREIGN |

## Ordine operativo consigliato

1. **TP-15** — già implementato e testato (`907a68445`, `1d7d3812e`): unica azione ad alto impatto sulla velocità macchina (cache content-addressed, singleflight, semaforo globale ffprobe). Resta la misura live dopo il deploy.
2. **TP-14** — deploy coordinato di Producer/Master 51/Worker 57 (`scripts/deploy/deploy-release.sh <sha> --drain`) appena il job RUNNING e le modifiche dell'altra sessione lo consentono; poi preflight reale positivo dei 3 payload Whack.
3. **TP-01, TP-02, TP-03, TP-04, TP-06** — già scritti, committati e testati: servono deploy e replay dei job reali falliti per chiuderli con l'evidenza live.
4. **TP-07, TP-11** — payload Whack100 (Timeline/Clips/Bond) rigenerati con clip pertinenti, sottotitoli inglesi con stroke, SFX/BGM e clamp delle finestre; manca `VELOX_PREFLIGHT_ONLY=1` e poi un solo submit per variante al segnale dell'operatore.
5. **TP-05, TP-08, TP-10, TP-12, TP-13** — tagliare attesa residua, polling e rumore; per TP-09/10/12 serve anche il repo `VeloxEditiingg`.
6. **TP-09** — chiudere il drift tra binario, rotte e capability inventory con self-check all'avvio e deploy check sul Master 51.

## Convenzioni di verifica

I comandi si eseguono da `refactored/`. I test permanenti usano fixture riproducibili (nessun ID Drive reale, nessun file di sessione). Per verificare i link e i campi dei ticket:

```bash
bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/tempo-pipeline-20261223
```

Per il registro dei ticket aperti:

```bash
python3 ../ops/tools/tickets_open_register.py --check
```

## Verifica 2026-12-24 (Producer `d4daf1113`)

- **Deploy/identità:** `/health` → `release_sha=d4daf1113`, `git_dirty=false`, `build_time=2026-12-23T20:05:53Z`; `/ready` HTTP 200; servizio attivo dalle 07:35 UTC.
- **Suite:** `go build ./...` OK; `go test ./... -count=1` → **382 pacchetti ok, 0 FAIL** (`TEST_EXIT=0`); `git status --short` vuoto in `refactored/`; `check-tickets.sh` → 17 file OK.
- **Preflight live (`VELOX_PREFLIGHT_ONLY=1`):** `…-finaljob-v18` → `ok:false` (`PRIMARY_CLIP_TTS_EXCEEDS_SOURCE`, chapter-01 ~56s su clip 38s); `…-finaljob-v21` → `ok:true`; `whack100_arrested_v23` → `ok:true`; `whack100_goodbye_forever_timeline_20261223-fx-chromatic-cliponly-hardhit-chill-sfx-finaljob-v21` → `ok:true`.
- **Outbox:** 0 occorrenze di `asset.certification.decision` nei log dal riavvio (finestra 24 h da completare).
- **Master 51:** `veloxmanager.duckdns.org/health` → `version=1.4.100`, `commit=6cd028f6…` = testa di `origin/main` del repo Master; mancano nel `/health` `service`/`routes_hash`/`capabilities` (TP-09 residuo).
- **Worker 57:** SSH non accessibile da questo host (`Permission denied (publickey)`): deploy e verifica del Worker restano aperti.
- **Ancora da fare:** submit dei tre payload Whack al segnale dell'operatore (TP-11/TP-07/TP-13/TP-14), finestra 24 h outbox (TP-04), misure aggregate probe (TP-15) e coda longform (TP-12).
