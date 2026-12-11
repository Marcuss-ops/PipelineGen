# Checklist di wave longform

**Data:** 2026-12-11
**Origine:** `docs/tickets/belen-stefano-postmortem-20261211/14-guardrail-processo-batch.md`
**Scopo:** evitare che una wave da tre video consumi 65 job, tre deploy
concorrenti e un pomeriggio di diagnosi. Non sostituisce i test: è il livello
operativo che impedisce di ripetere lavoro già riuscito.

## 0. Prima di accodare

- [ ] Un solo owner del deploy per host e finestra. Gli altri agenti sanno chi
      è e non installano binari.
- [ ] Il Producer risponde a `/ready` con `git_dirty=false`,
      `running_jobs=0` e lo SHA atteso.
- [ ] Il lock operativo è libero:
      `flock -n /var/lock/velox-production.lock true && echo free`.
- [ ] Il disco è almeno al 25% libero
      (`df -h /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored`).
- [ ] Il payload passa il preflight **HTTP** e i gate durata/immagini:
      `scripts/submit-and-poll.sh payload.json <project>` con
      `VELOX_PREFLIGHT_ONLY=1`.
- [ ] Il README della wave dichiara: numero job previsti, ordine, lane, criteri
      di stop, owner del deploy.

## 1. Un canary, non tre

```text
1 job (1 lingua, 1 payload, la configurazione completa)
  → SUCCEEDED + delivery + durata reale + zero errori infrastrutturali
  → solo dopo: gli altri 1–2 job
```

Mai tre longform in parallelo su una lane singola: 18 `CANCELLED` della wave
Belén/Stefano sono nati esattamente così.

## 2. Criterio di stop

Fermarsi e diagnosticare (non rilanciare) alla prima di queste condizioni:

- un `FAILED` con errore di piattaforma (`SOURCE_CERTIFICATION_INCOMPATIBLE`,
  `range offset no longer valid`, `conflicting identity`, `PACKET_COPY_FAILED`);
- un `CANCELLED` senza `cancel_reason`/`cancel_source`;
- `running_jobs` che non scende per più di 10 minuti;
- load dell'host oltre il numero di CPU per 5 minuti consecutivi;
- `/ready` diverso da 200 durante il render.

## 3. Diagnosi dal dato fisico

Per durata o PTS:

1. leggere `video_stream_duration_ms`, `nb_frames` e PTS dal probe;
2. leggere `container_duration_ms` separatamente;
3. se differiscono, **vince il dato fisico dello stream**; non allargare la
   finestra del piano per far passare il job;
4. controllare **tutte** le righe dello stesso SHA/Drive ID, non solo quella
   appena creata:

```sql
SELECT id, lifecycle_state, drive_file_id,
       metadata_json->>'video_stream_duration_ms' AS stream_ms,
       metadata_json->>'container_duration_ms' AS container_ms,
       metadata_json->>'video_first_packet_pts_known' AS pts_known,
       metadata_json->>'video_first_packet_pts_time' AS pts
FROM media_assets
WHERE binary_sha256 = '<sha>' OR drive_file_id = '<drive_id>';
```

5. solo dopo si modifica il codice o si re-indicizza.

## 4. Completezza del re-index

Dopo ogni re-index:

- [ ] una sola riga canonica `ACTIVE` per Drive ID;
- [ ] zero righe `ACTIVE` con durata diversa per lo stesso SHA;
- [ ] `video_probe` e `video_first_packet_pts_known` presenti;
- [ ] `scripts/check-asset-identity.sh <drive_id>` esce 0.

## 5. Deploy e restart

- [ ] Il deploy passa da `scripts/deploy/pipelinegen_deploy.sh` (lock,
      `/ready`, identità del binario).
- [ ] Nessuna build manuale nell'albero live: usare
      `scripts/build-isolated.sh`.
- [ ] `scripts/systemd/pipelinegenctl restart` rifiuta con job attivi.
- [ ] Dopo il deploy: `/health` riporta lo SHA distribuito e
      `git_dirty=false`.

## 6. Workaround

Ogni workaround deve avere:

- costo misurato (es. `handoff_resolve_ms`, `size_calls`);
- ticket di rimozione;
- deadline.

`GetFileMeta` seriale è l'esempio: +40 s/job, ticket 12, rimosso il 2026-12-11.

## 7. Chiusura della wave

Eseguire:

```bash
python3 scripts/wave-audit.py --wave belen-stefano
```

Il report deve contenere: job totali per stato, errori raggruppati per classe,
ticket aperto per ogni classe e prossimo passo. Una wave con più di
`1,5 × video` job richiede una spiegazione scritta nel README.
