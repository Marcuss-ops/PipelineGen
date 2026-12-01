# Ticket 04 — Margine disco del volume di staging

**Stato:** aperto  
**Priorità:** alta — capacità operativa

## Evidenza

Il worker scrive in `/var/tmp/pipelinegen`, sullo stesso volume `/` del checkout. Il volume aveva circa 32 GiB liberi all’inizio dei rerun e circa 23 GiB liberi (93% usato) dopo i tre master r6, con ulteriori artefatti locali presenti. Il launcher ha accettato i job perché il margine superava la soglia automatica, ma il margine disponibile è sceso di circa 9 GiB durante la produzione.

## Impatto

Altri job longform o artefatti persistenti possono portare il volume sotto la riserva di staging e causare fallimenti durante render o pubblicazione.

## Criteri di accettazione

- Stimare lo spazio temporaneo richiesto dal set di render prima dell’invio, oltre alla soglia percentuale globale.
- Applicare una retention verificabile a cache, staging e vecchi artefatti temporanei; non cancellare output finali senza una regola esplicita.
- Segnalare la previsione di spazio residuo per la sequenza di job in coda e fermare l’invio prima di violare la riserva configurata.
