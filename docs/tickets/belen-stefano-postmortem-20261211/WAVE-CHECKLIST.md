# Checklist wave longform — da applicare alla prossima wave

Questa checklist è il guardrail di processo del ticket 14. Non sostituisce i
test: li precede e li rende leggibili.

## Prima di accodare

- [ ] Un solo owner del deploy; il lock `velox-production.lock` è libero.
- [ ] `/ready` risponde e `running_jobs=0`; SHA e `git_dirty` registrati.
- [ ] Disco ≥ 15% libero; `velox gc --older-than 24h --dry-run` letto.
- [ ] Payload passato da `velox preflight` senza `SEGMENT_DURATION_OVERFLOW`.
- [ ] Stima durata scritta nel README del job: `projected=…m target=…m`.
- [ ] Istruzioni ambigue riformulate e confermate per iscritto.

## Ordine della wave

1. **Un canary**: 1 job, 1 lingua, 1 payload.
2. Verifica del canary: `SUCCEEDED`, delivery, durata fisica, zero
   `SOURCE_CERTIFICATION_INCOMPATIBLE`, zero `cancel_reason` inatteso.
3. Solo dopo: gli altri job, mai 3 longform in parallelo su una lane singola.
4. Criterio di stop: 1 `FAILED` o 1 durata fuori banda → stop e diagnosi.

## Diagnosi durata

- [ ] Leggere `video_stream_duration_ms`, frame count e PTS dal probe.
- [ ] Leggere il container separatamente.
- [ ] Se differiscono, vince la sorgente fisica; non allargare la finestra.
- [ ] Controllare **tutte** le righe dello stesso SHA/Drive ID, non solo la
      nuova.
- [ ] Solo dopo modificare codice o re-indicizzare.

## Completezza del re-index

Dopo ogni re-index:

- [ ] Una sola riga canonica `ACTIVE` per Drive ID.
- [ ] Zero righe `ACTIVE` con durata diversa.
- [ ] `video_probe` presente.
- [ ] Il payload che usa l'asset passa il preflight.

## Deploy

- [ ] Lock acquisito; nessuna build detached installata a mano.
- [ ] `pipelinegen_deploy.sh` eseguito da un solo owner.
- [ ] Dopo il deploy: `/health` riporta lo SHA costruito.
- [ ] Smoke test: 1 job canary, non un batch.

## Workaround

Ogni workaround deve avere:

- [ ] costo misurato (es. `handoff_resolve_ms`);
- [ ] ticket di rimozione;
- [ ] deadline.

## Audit di fine wave

```sql
SELECT status, COUNT(*)
FROM jobs
WHERE video_name LIKE '<wave>%'
GROUP BY status;
```

Il report deve includere: job totali per stato, errori raggruppati per classe,
ticket aperto per classe, prossimo passo. Obiettivo: job totali ≤ 1,5× il
numero di video, 0 batch da 3 su lane singola, 0 re-index incompleti, 0 deploy
da worktree detached.
