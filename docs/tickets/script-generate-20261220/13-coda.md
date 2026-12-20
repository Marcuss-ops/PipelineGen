# SG-13 — Riconciliare la vecchia coda e serializzare gli invii

**Stato:** APERTO

**Priorità:** P0

**Area:** Batch e recupero

**Dipendenze per la chiusura:** [SG-12](12-ripresa.md), [SG-14](14-consegna.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 5366–7578, 10556, 35300 e 48130 · riscontro sullo stato locale

## Problema e riproduzione

Lo stato locale letto il 20 dicembre ha 3 done, 3 failed, 1 cancelled e 15 pending. I 15 pending puntano agli originali con stock Garlasco. È una fotografia del file, da riconciliare con i job reali. Il runner usa progetto e chiave variabili per tentativo, salva il job_id dopo il ritorno del sottoprocesso e, dopo un errore, può avanzare all’episodio successivo. Il filtro non esclude esplicitamente cancelled.

Non riavviare la vecchia lista. Le tre bozze corrette coprono tre casi e non dimostrano la sostituzione dei quindici titoli originari.

## Dove intervenire

- [`queue_state.json`](../../../ops/jobs/batch_20261219/queue_state.json)
- [`queue_runner.py`](../../../ops/jobs/batch_20261219/queue_runner.py)
- [`queue_manifest.json`](../../../ops/jobs/batch_20261219/queue_manifest.json)
- [`submit-series-batch.sh`](../../../scripts/submit-series-batch.sh)
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)
- [`submit-series-batch_test.sh`](../../../scripts/tests/submit-series-batch_test.sh)

## Soluzione passo per passo

1. Costruire una riconciliazione in sola lettura per progetto, episodio e revisione. Associare originali, eventuali job corretti, job attivi, file consegnati e hash del payload. Distinguere completamento tecnico da approvazione editoriale. Produrre un elenco delle corrispondenze ambigue.

2. Marcare i payload contaminati come non inviabili nel nuovo elenco. Conservare gli originali per la tracciabilità. Trattare annullati, superati, falliti e già consegnati come esclusi finché non esiste una revisione esplicitamente valida. Non trasformare automaticamente cinque titoli in uno.

3. Estendere il percorso canonico di serie con un ordine esplicito e un progetto per episodio. Evitare la scansione indiscriminata della directory e l’ordinamento alfabetico per casi diversi. Ritirare il runner ad hoc dopo aver verificato l’importazione.

4. Acquisire un blocco per la coda e verificare lo stato durevole prima di ogni submit. Usare submit-and-poll.sh con progetto stabile, chiave della revisione e VELOX_MANIFEST separato per episodio. Registrare il job appena accettato. Non estrarre lo stato analizzando righe di log.

5. Consentire un solo video attivo nella coda. Dopo errore definitivo, esito ignoto o consegna incompleta sospendere il passaggio al successivo. Dopo riavvio riprendere dal job già registrato. Distinguere la scadenza del polling dal fallimento del job.

6. Scrivere lo stato in modo atomico e restituire un codice di uscita diverso da zero in caso di blocco. Usare l’API dei job come autorità per lo stato di esecuzione.

## Prove da aggiungere

- Importare una copia sintetica dei 22 record e dimostrare zero invii dei 15 originali e dell’annullato.
- Avviare due coordinatori, interrompere il primo dopo l’accettazione e riavviarlo. Verificare un solo job e un solo upload.
- Simulare fallimento Villa e consegna pendente. Argint e Subway devono restare fermi. Dopo certificazione, ripartire nell’ordine previsto.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
bash scripts/tests/submit-series-batch_test.sh
bash scripts/tests/submit-and-poll_test.sh
jq -r '.items | group_by(.status)[] | [.[0].status, length] | @tsv' ops/jobs/batch_20261219/queue_state.json
```

## Criteri di chiusura

- [ ] Ogni voce del vecchio elenco ha una destinazione o un motivo di esclusione documentato.
- [ ] Nessuna seconda istanza può avviare lo stesso episodio.
- [ ] Una coda interrotta non dichiara successo e non passa a un altro video.
