# Stato batch clip 2026-12-23 — 32 job — ESITO FINALE: 32/32 SUCCEEDED

**Submission:** 32 job `youtube_clip.extract` accettati alle 09:56Z (code vuota).
**Poller:** `clips_wait.py` unico, `all-jobs.json` + `all-payloads/`, terminato con exit 1 dopo ~47 min.

## Risultato finale (verifica API su tutti i 32 ID)

- **18 SUCCEEDED** — tutti con `drive.uploaded = index.indexed`, `failed=0`, `pending=0`, `terminal=true`.
- **14 CANCELLED** — 0 FAILED.
- Già conclusi: 8 Ballando + 3 Garlasco + 5 Cacciari + 2 Sibaldi = 18.

## I 14 cancellati

```
sibaldi-4wSxevGyWKM      sibaldi-G5hEKW6rqj0      sibaldi-hWKxQ4kF7sU
sibaldi-r8Uk2jfgKjU      caracciolo-4pIgSOkiOOM   caracciolo-6fwJ0LbElEc
caracciolo-FlLSY6JP06w   caracciolo-UD8ajkkDkLE   caracciolo-mW8iaSxeNlQ
fabbri-1xy2KYYwOlc       fabbri-42mNiJo0tOo       fabbri-Xjl56TxaUug
fabbri-hHooHaPAqrE       fabbri-vySaUUR7mwM
```

## Causa

Non è un difetto di payload: i job erano in estrazione avanzata (es. `r8Uk2jfgKjU`
aveva 19/46 segmenti) quando è comparso l’evento `job_cancelled` alle ~10:41Z.

E evidenza dal journal:

- `10:42:02 jobs/worker_execution_lease.go:115 — worker: lease renewal observed terminal cancellation; cancelling jobCtx`
- i worker hanno poi ricevuto `context canceled` durante commit/progress/Drive upload.

Non risultano `POST /api/jobs/{id}/cancel` nel journal e non ci sono job `system.cleanup`
in quella finestra: la cancellazione è arrivata da un attore esterno al
poller (non da questo agente). I job cancellati possono aver già committato e uploadato
alcuni clip prima della cancellazione.

## Blocker e prossimo passo

Dopo il riavvio del binario, i 14 job cancellati sono stati risottomessi con
`revision` bumpata a 2 nei tre job dir interessati (`clips_submit.py --apply`),
poi ripollati con `clips_wait.py --resume`: 12/14 SUCCEEDED, 2 FAILED.

I 2 FAILED erano entrambi lo stesso bug di payload: hook e micro nello stesso
intervallo esatto (stesso `yt_<video>_<start>_<end>_v1`), con nomi/summary diversi
→ `conflicting SHA` in `dedupeExtractItems`. Fix applicato su editorial + payload
(shift +1s della finestra, micro o hook) e revision bumpata a 3:

- `sibaldi-4wSxevGyWKM`: micro 47:54→47:56 (finestra 47:56-48:03, 7s) → SUCCEEDED (33 asset).
- `fabbri-vySaUUR7mwM`: hook 00:21→00:20 (finestra 00:20-00:30, 10s) → SUCCEEDED (3 asset).

Esito finale: **32/32 SUCCEEDED**, 458 asset uploadati e indicizzati, 0 failed/pending.

Nota: altri payload contengono lo stesso pattern hook/micro sovrapposto (es.
`sibaldi-hWKxQ4kF7sU`, `sibaldi-r8Uk2jfgKjU`, `cacciari-N85P05g4R7Q`); sono passati
perché le SHA corrispondevano, ma è un rischio latente per eventuali resubmit.

## Nota sui riavvii del binario

Durante il round r2 il servizio si è riavviato più volte (10:55, 10:57, 11:18);
i job sono entrati in `RETRY_WAIT` e poi ripresi senza intervento. Il poller
trascurava gli errori di poll (`URLError Connection refused`) e continuava.

## Fix collaterale

`ops/tools/clips_submit.py` aveva `NameError: os is not defined` in `--apply`.
Aggiunto `import os`; `python3 -m py_compile` OK; i 32 submit sono andati a buon fine dopo il fix.
