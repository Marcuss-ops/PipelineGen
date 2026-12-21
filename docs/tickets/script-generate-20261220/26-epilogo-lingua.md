# SG-26 · P0 · Verificare la copertura dell’epilogo per lingua

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-04](04-preflight.md). La [stima visiva](../../../internal/capabilities/script/handler_preflight_visual_coverage.go#L29-L80) salta segmenti senza clip esplicite o coperti da stock. Il [probe sottotitoli](../../../internal/capabilities/script/handler_preflight.go#L851-L891) controlla le tracce richieste per lingua e finestra. Rimane da verificare la disponibilità della composizione finale per ogni lingua.

## Intervento
1. Riutilizzare la risoluzione editoriale di epilogo e parti, inclusi ordine dopo l'ultimo post-segmento, lingua di uscita e tipo di visual. Distinguere clip localizzata obbligatoria, stock autorizzato e composizione mista. Non richiedere un MP4 localizzato già esistente quando il piano consente di produrlo o usa stock neutro.
2. Espandere per lingua le posizioni del piano. Per i risultati già prodotti confrontare lingua, ID, SHA, revisione, finestra effettiva, profilo, accessibilità e certificato SG-25. Se è prevista una nuova localizzazione verificare prima sorgente, tracce, traduzione richiesta, capacità del renderer e disponibilità del materiale. Esporre lo stato da produrre e la dipendenza residua.
3. Verificare che il pool stock si risolva in asset ammessi e sufficienti secondo la politica di riuso del piano. Contare solo i tratti realmente utilizzabili. Prima del TTS confrontare con il minimo certo del profilo quando applicabile, separando la stima di parlato. Dopo il TTS usare la timeline misurata per lingua, senza buchi o doppi conteggi.
4. Se manca qualsiasi percorso legittimo bloccare prima del lavoro costoso e restituire episodio, parte, lingua, durata mancante, motivo e rimedio. Evitare sostituzioni implicite di lingua e materiale estraneo. Fallimento tecnico temporaneo della verifica va segnalato separatamente.
5. Prima di FINALIZE esigere riscontro delle unità prodotte e della copertura della timeline finale, con identità invariata. Riutilizzare audio e testi validi se serve rigenerare un solo visual.

## Accettazione
IT presente, EN assente senza sorgente utilizzabile deve indicare EN prima del TTS. Testare stock neutro valido, cartella vuota, due parti dell'epilogo, generazione consentita senza cache, clip troppo corta e audio effettivo oltre la copertura. Verificare che un blocco noto non avvii la GPU e una dipendenza futura sia visibile nel report.
