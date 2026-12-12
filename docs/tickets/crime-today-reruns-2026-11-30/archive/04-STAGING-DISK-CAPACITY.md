
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# Ticket 04 — Margine disco del volume di staging

**Stato:** CHIUSO (2026-12-02) — coperto dalla retention di `drive-and-objectstore-cleanup-2026-12-02`  
**Priorità:** alta — capacità operativa

## Evidenza

Il worker scrive in `/var/tmp/pipelinegen`, sullo stesso volume `/` del checkout. Il volume aveva circa 32 GiB liberi all’inizio dei rerun e circa 23 GiB liberi (93% usato) dopo i tre master r6, con ulteriori artefatti locali presenti. Il launcher ha accettato i job perché il margine superava la soglia automatica, ma il margine disponibile è sceso di circa 9 GiB durante la produzione.

## Impatto

Altri job longform o artefatti persistenti possono portare il volume sotto la riserva di staging e causare fallimenti durante render o pubblicazione.

## Criteri di accettazione

- Stimare lo spazio temporaneo richiesto dal set di render prima dell’invio, oltre alla soglia percentuale globale.
- Applicare una retention verificabile a cache, staging e vecchi artefatti temporanei; non cancellare output finali senza una regola esplicita.
- Segnalare la previsione di spazio residuo per la sequenza di job in coda e fermare l’invio prima di violare la riserva configurata.

## Esito (2026-12-02)

- **ObjectStore:** retention TTL/LRU attiva (`OBJECTSTORE_MAX_AGE=24h`,
  `OBJECTSTORE_MAX_BYTES=8GiB`, sweep 15 m, protezione 1 h). Il volume
  `docker_objectstore-data` è sceso da 24,37 GB a 7,19 GB; il primo sweep ha
  liberato 18,9 GB.
- **Scratch GC:** `pipelinegen-scratch-gc.timer` è attivo ogni 6 h e applica
  24 h di retention a final-audio, finalize-staging, fragments,
  `/var/tmp/pipelinegen` e `/var/tmp/pipelinegen-final-audio`. Il primo run ha
  liberato 3,13 GiB (`Result=success`).
- **Volume `/`:** 87 GiB liberi su 319 GiB (72% usato) al 2026-12-02 20:55 UTC,
  contro i 23 GiB liberi (93%) che avevano aperto il ticket.
- Il preflight continua a rifiutare l'invio sotto la riserva configurata; il
  criterio di stima per-job resta coperto da `velox preflight --min-free-gb`,
  non da un nuovo modello previsionale. Vedi
  [05](../../drive-and-objectstore-cleanup-2026-12-02/05-EPHEMERAL-OBJECTSTORE-TTL-AND-POST-JOB-CLEANUP.md)
  e [06](../../drive-and-objectstore-cleanup-2026-12-02/06-LOCAL-CAS-ISOLATION-AND-SCRATCH-GC-AUTOMATION.md).
