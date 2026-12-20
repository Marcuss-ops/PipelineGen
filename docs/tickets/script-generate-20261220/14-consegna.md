# SG-14 — Attendere la consegna effettiva prima di segnare il video completato

**Stato:** IMPLEMENTATO E DEPLOYATO · revisione `2a4f0f758`; consegna Villa ancora da verificare

**Priorità:** P0

**Area:** Polling e Drive

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Difetto aggiuntivo riprodotto localmente con jq · riscontro nel runner del batch

## Problema e riproduzione

Nell’attesa della consegna, jq considera false un valore da scartare con l’operatore `//`. La seguente prova produce zero byte. Il ramo che confronta la stringa con false non può quindi rilevare questa risposta.

```bash
printf '%s\n' '{"result":{"delivery":{"terminal":false}}}' |
  jq -r '.result.delivery.terminal // .delivery.terminal // empty' | wc -c
```

Il controllo degli errori legge solo result.delivery mentre il riepilogo accetta anche delivery alla radice. Inoltre le opzioni di attesa lette nel ciclo iniziale possono essere sovrascritte dall’inizializzazione successiva. Questo dimostra un rischio di falso completamento. Non dimostra che una specifica consegna sia stata persa.

## Dove intervenire

- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)
- [`submit-and-poll_test.sh`](../../../scripts/tests/submit-and-poll_test.sh)
- [`queue_runner.py`](../../../ops/jobs/batch_20261219/queue_runner.py)

## Soluzione passo per passo

1. Inizializzare AWAIT_DELIVERY dall’ambiente prima del parsing e applicare poi le opzioni CLI. Documentare la precedenza. Distinguere attesa del rapporto di consegna da pubblicazione Drive richiesta per quel video.

2. Selezionare prima l’oggetto delivery, poi leggere il booleano. Una possibile estrazione jq è `(.result.delivery // .delivery // {}) | if (.terminal | type) == "boolean" then .terminal else "unknown" end`. Usare lo stesso oggetto per i contatori di errore e il riepilogo.

3. Per un video con consegna obbligatoria attendere quando terminal è falso. In assenza di dati distinguere job precedenti senza rapporto e risposta incompleta, consultando il dettaglio finale. Se la consegna resta indimostrabile, uscire con stato incerto alla scadenza e conservare il job_id.

4. Con terminal vero verificare fallimenti Drive e indice, stato di pubblicazione previsto e identità del final_video. Legare file, cartella, revisione e manifesto allo stesso episodio. Non accettare come video finale un link a una clip intermedia.

5. Usare la stessa decisione anche al riaggancio di un job esistente. Rendere il riepilogo leggibile da macchina e riprovare solo la consegna se il master esiste già.

## Prove da aggiungere

- Fixture con terminal falso, falso, vero. Verificare tre letture e un submit. Ripetere con delivery al livello radice e annidato.
- Provare false annidato e true alla radice, null, campo assente, tipo stringa, errore di indice, file ID mancante, job senza consegna richiesta e timeout.
- Provare entrambe le opzioni CLI con ambiente opposto. Nessun test deve richiedere Drive reale.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
bash -n scripts/submit-and-poll.sh
bash scripts/tests/submit-and-poll_test.sh
bash scripts/tests/submit-series-batch_test.sh
```

## Stato dell’implementazione

Il polling distingue il booleano false senza passarlo attraverso l’operatore jq che lo eliminava. L’opzione CLI non viene più sovrascritta dall’inizializzazione successiva. I contatori di errore sono letti sia dalla struttura annidata sia da quella alla radice. I test locali dello script passano.

## Criteri di chiusura

- [ ] Il booleano falso sopravvive alla lettura e la coda resta in attesa.
- [ ] Il successo richiede la prova del file finale quando la consegna è obbligatoria.
- [ ] I job senza output Drive conservano il comportamento previsto.
