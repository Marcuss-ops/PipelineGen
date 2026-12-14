# YouTube: tagliare ogni blocco appena è pronto

**Priorità:** P1  
**Stato:** APERTO — serve coordinare staging, consumer e receipt  
**Codice:** `internal/capabilities/youtube/usecase/extraction_fanout.go`,
`extraction_staging.go`

## Problema e misura iniziale

Il codice attende che `stageSectionBlocks()` finisca tutti i blocchi e poi
avvia il fanout. Le osservazioni del 14 dicembre riportano staging medio 258 s
e fanout medio 78 s. Senza contesa, sovrapporli potrebbe recuperare al massimo
la fase breve (78 s); non è una previsione del risultato reale.

## Soluzione

Estrarre il lavoro per blocco e pubblicare un risultato locale (canale limitato
o callback) appena il blocco termina. Il fanout attende solo il blocco da cui
dipende la clip; cache hit e finestre non stageabili partono subito. Gli altri
blocchi continuano in parallelo.

Preservare:

- limite attuale di 4 blocchi per richiesta, budget IP globale e fanout;
- mapping tramite indici originali e ordine finale della richiesta;
- receipt posseduti dalla singola chiamata `Extract`;
- `Release` dopo il completamento di tutti i segmenti dipendenti;
- cancellation e panic sbloccano i consumer e non perdono receipt;
- fallimento del blocco rispetta la classificazione definita nel ticket 10;
- nessuna coda persistente, servizio nuovo o aumento indiscriminato di parallelismo.

## Criteri di accettazione

- [ ] Un segmento parte quando il suo blocco è pronto mentre un altro è ancora
      in staging.
- [ ] Nessun consumer legge un file prima che il blocco sia pronto.
- [ ] Ogni receipt viene rilasciato una volta sola dopo l'ultimo consumer.
- [ ] Cancellation, panic e staging failure non lasciano goroutine appese.
- [ ] Test deterministico con due blocchi e barriere controllate dimostra
      overlap senza sleep arbitrari.
- [ ] Benchmark sugli stessi input confronta tempi, byte e picco processi.

## Telemetria

Le misure staging e fanout oggi sono sequenziali. Con overlap, registrarle come
intervalli concorrenti e riportare anche il wall time totale: non sommare le
durate sovrapposte né calcolare percentuali che superino il 100%.
