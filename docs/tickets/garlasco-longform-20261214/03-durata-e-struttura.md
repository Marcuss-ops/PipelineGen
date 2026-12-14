# Durata 35–50 minuti, raccordi brevi ed epilogo unico

**Stato** — APERTO — regressione editoriale e collaudo  
**Priorità** — P0

## Evidenza

Il payload iniziale Pedali chiedeva 3.600 parole senza `min_duration_ms`. Il run r2 certifica 466,5 s e viene correttamente fermato contro il minimo storico di 900 s. Il brief poi si sposta su 35–50 minuti per episodio. Le bozze `35m` avevano raccordi di circa 120–140 parole con ampie ripetizioni. La riscrittura dell’Impronta ha anche ridotto l’epilogo da 1.565 a 1.182 parole mentre era richiesto più lungo.

## Correzione

1. Bloccare il brief nel payload con `min_duration_ms: 2100000` e `max_duration_ms: 3000000`. Materializzare i testi approvati con `source_text_verbatim: true`. Dare a ciascun raccordo una sola funzione editoriale e scrivere un solo epilogo finale originale e più lungo della versione sostituita.
2. Misurare due budget. Quello di preflight è una stima testuale, mentre quello di montaggio somma solo estratti effettivamente riprodotti e audio narrato misurato. Una clip visuale sotto parlato occupa lo stesso tempo del parlato. Aggiungere estratti pertinenti con finestre e policy esplicite, in base alla durata mancante. Eliminare i recap ripetuti.
3. Eseguire il controllo del budget stimato prima del submit e del budget certificato dopo la compilazione audio. Verificare anche sul file consegnato il limite inferiore e superiore, l’ordine di scene e la posizione dell’epilogo. Controllare come il limite superiore è applicato effettivamente da preflight, runner e consegna.
4. Per ogni episodio mettere a disposizione durata misurata, posizione dell’epilogo e link Drive. Per la stima dei tempi operativi usare `TIMING` e `admin job-timings`, separando l’attesa dal tempo di lavoro.

## Prova di chiusura

Tre file consegnati tra 35:00 e 50:00 inclusi. Il confronto del testo e un controllo a campione dei raccordi attestano che l’espansione è nell’epilogo e negli estratti. Testare entrambi gli estremi del budget e un controllo negativo con clip solo visuali. Vedi [protezione runtime della durata](../incident-2026-12-09/11-duration-budget-shortfall.md).
