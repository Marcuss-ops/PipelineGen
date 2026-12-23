# Wave TP — Tempo perso e bonifiche strutturali · 2026-12-23

**Stato:** 15 ticket (9 P0, 5 P1, 2 P2): 10 PRONTI codice+test (chiusura live dopo deploy), 3 PARZIALI (parte Master/Worker fuori `refactored/`), 1 in chiusura (TP-14 commit+suite completa)
**Scopo:** eliminare il lavoro sprecato nella pipeline `script.generate` e nella sessione operativa del 23/12, spostando i controlli prima del fan-out e rendendo impossibili i retry identici.
**Fonti:** sessione `freepi-session-2026-12-23T07-55-27-253Z` (07:55–10:05Z, 1.120 entry, 68 min di tool, 32 min di polling), [audit API del 23/12](../../../ops/reports/pipeline-api-time-audit-20261223.md) (55 job `script.generate`, 3.737 minuti di job-tempo) e stato del working tree di `refactored/`.

[Indice generale](../00-INDEX.md) · [Audit tempo API](../../../ops/reports/pipeline-api-time-audit-20261223.md) · [Wave SG](../script-generate-20261220/00-INDEX.md) · [Wave VS](../perf-generation-speed-20261222/00-INDEX.md) · [Wave JF](../job-failures-20261222/00-INDEX.md)

## Prima di leggere: cosa c'è davvero nel repository

Lo stato del 23/12 è stato chiuso in commit: `eb13b53e9` (preflight/stock/finestre/outbox/prewarm), `76d0d6ae3` (retry budget), `84c1516ea` + `6e7115900` (delivery restart), `006e00008` (long-poll CLI + job_inspect), `758c3bbbb` (ticket/report). `go build ./... && go test ./... -count=1` è verde (382 pacchetti ok, 0 FAIL). Restano solo i passi live che richiedono deploy/repo Master: vedi TP-14.

Regola di chiusura: ogni ticket richiede (1) commit che contiene la modifica, (2) comando di verifica eseguito con esito, (3) evidenza live (job ID e metrica) quando il criterio è operativo. Un test verde da solo non chiude il ticket.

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
| [TP-06](TP-06-guardia-retry-duplicati.md) | Guardia ai retry duplicati per `payload_sha256` | P0 | PRONTO — codice+test, live dopo deploy |
| [TP-07](TP-07-finestre-clip-microclip.md) | Finestre clip, microclip e gate d'intro: clamp, non rifiuto | P0 | PRONTO — codice+test, payload rigenerati |
| [TP-11](TP-11-profilo-editoriale-payload.md) | Profilo editoriale unico e generatore payload corretto | P0 | PRONTO codice — payload rigenerati, lint verde; live dopo deploy |
| [TP-09](TP-09-allineamento-binario-route-capability.md) | Allineamento binario/route/capability all'avvio | P0 | PARZIALE — probe lati Producer; self-check Master fuori repo |
| [TP-14](TP-14-chiusura-commit-e-verifica.md) | Chiusura: commit dei fix, test interrotti, verifica deploy | P0 | PRONTO codice — commit e suite verde; deploy/live rimandati |
| [TP-15](TP-15-certifica-una-volta-sola.md) | Certifica una volta sola: cache probe ffprobe e semaforo globale | P0 | APERTO — 23/12: 18 ffprobe su 24 core, GPU 0%, 2 decodifiche per clip |

### P1 — attesa, osservabilità, consegna

| ID | Ticket | Priorità | Stato |
|---|---|---|---|
| [TP-05](TP-05-ripubblicazione-per-sha.md) | Ripubblicazione per SHA senza rifare il final job | P1 | PRONTO — endpoint+test, live dopo deploy |
| [TP-08](TP-08-polling-long-poll-ispezione.md) | Long-poll e strumento unico d'ispezione al posto del polling | P1 | PRONTO — long-poll CLI + job_inspect.py |
| [TP-10](TP-10-stato-prefetch-journal-stale.md) | Stato prefetch/journal affidabile e diagnosi non fuorviante | P1 | PARZIALE — job_inspect lato Producer; vista derivata su Master |
| [TP-12](TP-12-coda-longform-capacita.md) | Coda longform: capacità misurata e admission control | P1 | PARZIALE — metriche presenti, manca per-lane + decisione capacità |

### P2 — pulizia

| ID | Ticket | Priorità | Stato |
|---|---|---|---|
| [TP-13](TP-13-prewarm-mirato-cartella-stock.md) | Prewarm mirato e cartella stock come errore, non warning | P2 | PRONTO — prewarm da media plan + STOCK_FOLDER_FOREIGN |

## Ordine operativo consigliato

1. **TP-15** — unica azione ad alto impatto sulla velocità macchina: eliminare il doppio probe per clip, cache content-addressed condivisa, semaforo globale ffprobe (evidenza 23/12 10:54Z: 18 ffprobe, load 22–31, GPU 0%).
2. **TP-14** — committare subito lo stato attuale (40 file non tracciati = rischio di perdita) e chiudere il test rimasto in sospeso.
2. **TP-01, TP-02, TP-03, TP-04, TP-06** — sono già scritti e testati: servono commit, deploy e replay dei job reali falliti per chiuderli.
3. **TP-07, TP-11** — rigenerare i tre payload Whack100 (Timeline/Clips/Bond) con clip pertinenti, sottotitoli inglesi con stroke, SFX/BGM e clamp delle finestre; validare con `payloadlint` + `VELOX_PREFLIGHT_ONLY=1` prima di qualsiasi submit.
4. **TP-05, TP-08, TP-10, TP-12, TP-13** — tagliare attesa residua, polling e rumore.
5. **TP-09** — chiudere il drift tra binario, rotte e capability inventory con un self-check all'avvio e un check di deploy.

## Convenzioni di verifica

I comandi si eseguono da `refactored/`. I test permanenti usano fixture riproducibili (nessun ID Drive reale, nessun file di sessione). Per verificare i link e i campi dei ticket:

```bash
bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/tempo-pipeline-20261223
```

Per il registro dei ticket aperti:

```bash
python3 ../ops/tools/tickets_open_register.py --check
```
