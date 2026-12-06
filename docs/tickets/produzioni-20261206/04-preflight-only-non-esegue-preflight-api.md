# `VELOX_PREFLIGHT_ONLY=1` non esegue il preflight API: verde falso prima del submit

**Status:** RESOLVED (2026-12-06) — vedi «Implementazione» in fondo
**Priority:** P2 (costa un giro di payload e un submit fallito)
**Area:** `scripts/submit-and-poll.sh` / gate preflight / documentazione operativa
**Observed:** 2026-12-06, run `produzioni-20261206`
**Payload:** `ops/jobs/produzioni-20261206/contorno-inchiesta-2026.v28-remy-it-20261206.generate.json`

## Problema

`submit-and-poll.sh` chiama `preflight()` (controllo `/health`, spazio disco,
drift di commit), poi:

```bash
if [[ "${VELOX_PREFLIGHT_ONLY:-0}" == "1" ]]; then
  exit 0
fi
```

La chiamata a `/api/script/preflight` sta **dopo** questo blocco
(`submit-and-poll.sh:148`). Con `VELOX_PREFLIGHT_ONLY=1` quindi il comando
stampa `preflight: free=… health=OK payload=…` ed esce con successo senza mai
eseguire i gate del server: pool stock, sorgenti, semantica del payload.

Nel run è successo esattamente questo:

```text
$ VELOX_PREFLIGHT_ONLY=1 … submit-and-poll.sh …/contorno-inchiesta-2026.v28-…json contorno-inchiesta-2026
preflight: free=27906478080 total=341499809792 required=7516192768 root=/var/tmp/pipelinegen commit=eaf18ef83 health=OK payload=…
✓ (0)
```

Letto come "preflight superato" (ed è ciò che ha concluso l'operatore), mentre
il submit successivo dello stesso file ha ricevuto `422` da
`/api/script/preflight`. La documentazione (`AGENTS.md`) descrive lo script
come «checks disk/health, calls `/api/script/preflight`, submits, then polls»,
il che rafforza l'equivoco.

## Impatto

- Un payload non valido viene considerato pronto e si scopre solo al submit.
- Il nome della variabile e la riga `preflight:` suggeriscono una copertura che
  non esiste; il costo è un ciclo di correzione in più su payload da 50
  segmenti.
- Riguarda ogni uso di `VELOX_PREFLIGHT_ONLY=1` come "solo controllo", non solo
  questo run.

## Criteri di accettazione

1. `VELOX_PREFLIGHT_ONLY=1` esegue anche `POST /api/script/preflight` e
   restituisce l'exit code del verdetto (non zero su `ok:false`), **oppure**
2. la modalità viene rinominata (es. `VELOX_HEALTHCHECK_ONLY`) e stampa
   esplicitamente `healthcheck only — API preflight NOT run`, così nessuno può
   leggere il verde come validazione del payload.
3. `AGENTS.md` e il messaggio di aiuto descrivono il comportamento reale.
4. Test dello script: payload con errore di preflight → `VELOX_PREFLIGHT_ONLY=1`
   esce non-zero (o dichiara di non aver eseguito il gate).

## Implementazione (2026-12-06)

`scripts/submit-and-poll.sh` è stato diviso in due metà: i controlli locali
(`preflight()`) e `run_submit_or_preflight(api_only)`, che possiede la parte
autenticata. `VELOX_PREFLIGHT_ONLY=1` ora chiama la funzione con `api_only=1`:
esegue `POST /api/script/preflight`, stampa il verdetto e termina con l'exit
code reale; su `ok:false` esce non-zero e **non** chiama
`/api/script/generate`. La modalità normale usa `api_only=0` e prosegue con
submit e polling.

Un 422 del preflight è un verdetto, non un errore di trasporto: `request_json`
accetta un flag per restituire il body anche su 4xx, così l'operatore legge gli
errori del gate (`STOCK_BINDING_INDEX_MISMATCH`, ecc.) invece di un solo
`HTTP request failed (status=422)`. Un 5xx/errore curl continua a fallire.

`AGENTS.md` descrive ora il comportamento reale. `scripts/tests/submit-and-poll_test.sh`
ha due casi nuovi: payload rifiutato dal preflight API → exit non-zero, messaggio
`preflight non ammesso`, nessuna chiamata a `/generate`; payload pulito →
exit 0, riepilogo `{"ok":true}`, nessun submit.

Verifica: `bash scripts/tests/submit-and-poll_test.sh` → `PASS`.

## Note

La correzione è locale allo script e non tocca il contratto dei payload.
