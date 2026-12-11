# 14 — Errori di processo che hanno moltiplicato le ore

**Data:** 2026-12-11
**Priorità:** P1 (non è un bug di codice, ma ha causato la maggior parte dei
rifacimenti)
**Area:** operatività delle wave longform, diagnosi, batch, deploy
**Stato:** `CHIUSO-CODICE` in `ec003941c`; applicazione alla prossima wave
`APERTA`.

## Aggiornamento 2026-12-11 — cosa è cambiato

- `docs/operations/longform-wave-checklist.md`: preflight, canary singolo,
  verifica, poi gli altri due job; stop sulle violazioni.
- `scripts/wave-audit.py`: classifica i job della wave per stato e causa
  (output su `belen-stefano`: 65 job, 28 CANCELLED, 28 FAILED, 9 SUCCEEDED).
- `scripts/check-asset-identity.sh`: verifica SHA/size/locator di un asset
  prima del render.
- Regola di conteggio: un tentativo annullato per scelta editoriale non è un
  fallimento infrastrutturale, ma va registrato con il motivo.

Residuo: applicare la checklist a una wave reale di 3 longform e misurare
job/restart/interventi (ticket `consolidation-20261211/07`).

## 1. Sintomo

La sessione ha richiesto 65 job per 3 video. Oltre ai bug di piattaforma,
sei cause operative hanno moltiplicato i tentativi:

1. **Diagnosi al contrario** sul caso 3.333 s vs 4.021 s: è stato patchato il
   reconcile per sovrascrivere con la durata del piano, allargando la
   finestra, invece di usare la durata fisica dello stream.
2. **Re-index incompleto** di `clip_012`: la nuova copia e i due `clip_001`
   sono stati reindicizzati, ma la vecchia riga `1s5…` è rimasta `ACTIVE` a
   4.021 ms.
3. **Prompt frainteso**: “troppo poco stock” è stato letto come “troppo
   stock” e il pool è stato ridotto da 11 a 6 clip, causando 3 job annullati
   e rifatti.
4. **Guerra di deploy**: build da worktree detached installate sopra i deploy
   main di un'altra sessione, perdendo fix già distribuiti.
5. **Workaround costoso**: `GetFileMeta` seriale per aggirare le size
   stantie, +40 s per job (ticket 12).
6. **Batch da 3 longform** su una lane singola nelle prime 4 ore, con oltre
   una dozzina di `CANCELLED` inutili.

## 2. Evidenza verificata

- DB: 28 `CANCELLED`, di cui 18 `script longform lane busy`.
- Sessione: 3 job falliti per `source_range_out_of_bounds` dopo il fix
  “widen”; la riga `1s5…` è citata come ancora attiva.
- 20 worktree e VeloxEditiingg dietro 52 commit (ticket 13).
- `handoff_resolve_ms=40083` (ticket 12).

## 3. Causa

1. Il piano di wave non aveva un canary obbligatorio prima del batch.
2. La diagnosi non partiva dal dato fisico (frame/PTS), ma dal piano.
3. Il re-index non aveva una query di completezza.
4. Le istruzioni ambigue non venivano riformulate prima di eseguire.
5. Non c'era un owner unico del deploy.
6. I workaround venivano accettati senza misurarne il costo.

## 4. Procedura completa

### Passo 1 — Piano di wave con canary

Prima di ogni wave longform:

```text
1 canary (1 job, 1 lingua, 1 payload)
  → verifica: SUCCEEDED + delivery + durata + errori
  → solo dopo: gli altri 1–2 job, mai 3 in parallelo su lane singola
```

Scrivere il piano in `ops/jobs/<wave>/README.md`:

- numero job previsti;
- ordine (canary → resto);
- lane disponibili;
- criterio di stop (es. 1 FAILED = stop e diagnosi).

### Passo 2 — Diagnosi basata sul dato fisico

Regola per durata/PTS:

1. leggere `video_stream_duration_ms`, frame count, PTS dal probe;
2. leggere il container separatamente;
3. se differiscono, **la sorgente fisica vince**; mai allargare la finestra;
4. verificare **tutte** le righe dello stesso SHA/Drive ID, non solo quella
   appena creata:

```sql
SELECT id, lifecycle_state, drive_file_id,
       metadata_json->>'video_stream_duration_ms' AS stream_ms,
       metadata_json->>'container_duration_ms' AS container_ms
FROM media_assets
WHERE binary_sha256 = '<sha>' OR drive_file_id = '<drive_id>';
```

5. solo dopo si modifica il codice o si re-indicizza.

### Passo 3 — Completezza del re-index

Dopo ogni re-index:

- una sola riga canonica attiva per Drive ID;
- zero righe `ACTIVE` con durata diversa;
- `video_probe` presente;
- il job che usa l'asset passa il preflight.

Aggiungere uno script `scripts/check-asset-identity.sh <drive_id>` che
esegue le query e restituisce exit 1 se trova duplicati/stantii.

### Passo 4 — Riformulare le istruzioni ambigue

Prima di eseguire un cambio di parametro:

```text
Ho capito: "poco stock" = il pool è troppo piccolo e va ampliato.
Confermi? Se invece intendevi "troppe clip", la modifica è opposta.
```

Registrare la conferma nel README del job. Per i batch, niente modifiche
“interpretate” senza una riga esplicita.

### Passo 5 — Owner unico del deploy

- Un solo owner per host/finestra.
- Il deploy passa dal lock (ticket 09); nessuna build detached installata a
  mano.
- Prima del deploy: `/ready`, `running_jobs`, `git_dirty`, SHA.
- Dopo: smoke test e SHA in `/health`.

### Passo 6 — Misurare i workaround

Ogni workaround deve avere:

- costo misurato (es. `handoff_resolve_ms`);
- ticket di rimozione;
- deadline.

`GetFileMeta` seriale è l'esempio: +40 s/job, ticket 12, da rimuovere prima
del prossimo batch.

### Passo 7 — Audit di fine wave

Automatizzare un report:

```bash
python3 - <<'PY'
import sqlite3
c=sqlite3.connect("data/jobs/jobs.db.sqlite")
for row in c.execute("""select status,count(*) from jobs
where video_name like ? group by status""", ("<wave>%",)):
    print(row)
PY
```

Il report deve includere:

- job totali per stato;
- errori raggruppati per classe;
- ticket aperti per ogni classe;
- prossimo passo per ciascuno.

## 5. Verifica

Applicare la checklist alla **prossima** wave e misurare:

- job totali ≤ 1,5× il numero di video;
- 0 batch da 3 su lane singola;
- 0 re-index incompleti;
- 0 deploy da worktree detached;
- ogni workaround ha un ticket e una misura.

## 6. Criteri di accettazione

- [ ] Ogni wave ha un README con canary, ordine e criterio di stop.
- [ ] La diagnosi durata parte sempre dal dato fisico.
- [ ] Il re-index ha una query di completezza eseguita.
- [ ] Le istruzioni ambigue vengono riformulate e confermate.
- [ ] Un solo owner del deploy, con lock.
- [ ] I workaround hanno costo misurato e ticket.
- [ ] L'audit di fine wave è prodotto.

## 7. Rollback e rischi

- Un canary lento non deve diventare un blocco infinito: timeout e
  decisione esplicita.
- La checklist non sostituisce i test: è un livello sopra, non un permesso
  a saltarli.
- Non usare la “velocità” come giustificazione per saltare il canary: questa
  sessione dimostra che il costo è maggiore.
