# SG-17 — Legare la certificazione al primo episodio della serie

**Stato:** APERTO

**Priorità:** P1

**Area:** Controlli del batch

**Dipendenze per la chiusura:** [SG-12](12-ripresa.md), [SG-14](14-consegna.md)

[Indice della serie](00-INDEX.md) · Difetto rilevato nella lettura dello script di serie e delle sue fixture

## Problema e riproduzione

validate_certification controlla la forma del documento, le durate positive, la voce e l’approvazione. Non confronta job_id e hash con il primo episodio effettivamente selezionato. Inoltre ammette av_delta_frames assente. Dopo aver letto il certificato lo script chiama comunque run_submit sul primo episodio. Su una ripresa si rischia un blocco per progetto già riuscito o un nuovo tentativo. Questo rischio è distinto dagli incidenti effettivamente osservati il 20 dicembre.

## Dove intervenire

- [`submit-series-batch.sh`](../../../scripts/submit-series-batch.sh)
- [`submit-series-batch_test.sh`](../../../scripts/tests/submit-series-batch_test.sh)
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)

## Soluzione passo per passo

1. Riprodurre con VELOX_SUBMIT_BIN finto due serie A e B, ognuna con il proprio primo episodio e la stessa struttura. Provare a sbloccare B usando il certificato di A. Il log del finto invio deve rimanere vuoto.

2. Determinare il primo episodio dall’elenco esplicito della serie e collegarlo a progetto, revisione del payload, profilo e release da certificare. Rifiutare elenchi ambigui. Salvare la ricevuta del primo invio con la stessa identità del manifesto di submit.

3. Confrontare il certificato con i dati durevoli di quel job, incluso stato di consegna, hash del manifesto e hash MP4. Richiedere valori numerici misurati per durata audio, durata video e scarto A/V. Se manca lo scarto, ricavarlo da misure sufficienti oppure lasciare la prova incompleta.

4. Nel percorso iniziale eseguire soltanto il primo episodio fino alla certificazione prevista dal flusso. Nel percorso di ripresa con certificato valido riagganciare l’esito già verificato e saltare il submit del primo episodio. Mantenere l’approvazione prevista dallo script e non sintetizzarla.

5. Invalidare la prova se cambiano episodio, contenuto, versione del profilo o release da certificare. Gestire i vecchi certificati incompleti recuperando i dati verificabili dal job, altrimenti indicare cosa manca senza rilanciare in automatico.

## Prove da aggiungere

- Certificato valido della serie corretta, altra serie, altro MP4, altro SHA di payload, job annullato e approvazione mancante.
- Provare delta assente, zero, ±1 e ±2 frame. Rispettare la soglia prevista dallo script.
- Riprendere due volte dopo la prima certificazione. Verificare sui log finti zero nuovi submit dell’episodio certificato.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
bash -n scripts/submit-series-batch.sh
bash scripts/tests/submit-series-batch_test.sh
```

## Criteri di chiusura

- [ ] Un certificato di un altro episodio non sblocca la coda.
- [ ] Il primo episodio viene eseguito una sola volta per revisione.
- [ ] Il test dimostra che ogni sblocco si riferisce al file e al job corretti.
