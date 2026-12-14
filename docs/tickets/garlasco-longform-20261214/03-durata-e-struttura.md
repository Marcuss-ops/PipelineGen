# Durata 35–50 minuti, raccordi brevi ed epilogo unico

**Stato** — PARZIALE — due consegne nel budget con epilogo lungo; terzo episodio e revisione editoriale da completare
**Priorità** — P0

## Evidenza

Il payload iniziale Pedali chiedeva 3.600 parole senza `min_duration_ms`. Il run r2 certifica 466,5 s e viene correttamente fermato contro il minimo storico di 900 s. Il brief poi si sposta su 35–50 minuti per episodio. Le bozze `35m` avevano raccordi di circa 120–140 parole con ampie ripetizioni. La riscrittura dell’Impronta ha anche ridotto l’epilogo da 1.565 a 1.182 parole mentre era richiesto più lungo.

## Misura della prima consegna

Impronta `job_1797268523493434342_d6fc7ac7` risulta `SUCCEEDED` e `final_video_delivered: true`. Il report finale registra audio master di 2.322,875 s, pari a 38:42,875, e file Drive `1boCtkDJtk9Jl1hz1JVQa2MdknC5HubQJ`. Il payload usato contiene 5.727 parole, di cui 1.182 nell’epilogo. La misura del file video consegnato e la verifica editoriale dell’epilogo restano da fare. Archiviazione 35m è stata annullata durante il voiceover, mentre Pedali 35m non risulta inviato in quella sequenza.

Il successivo job Impronta `job_1797271538673620055_a6fadf3f` ha consegnato un video con audio master di 2.142,018 s, pari a 35:42,018. Il suo payload alterna estratti dichiarati `kind: clip` e raccordi narrati brevi e porta l’epilogo a 1.835 parole. È un candidato più vicino alla struttura editoriale richiesta. Per dichiararlo finale mancano la verifica della durata del MP4 e il controllo di pertinenza e audio degli estratti sul file consegnato.

Il job Archiviazione `job_1797275798582213310_2dc06a92` è stato consegnato (`final_video_delivered=true`, Drive `1NGHORuCL4ZZHi-Q5iiweIoWgbTYjJjvK`). Il master audio misura 2.189,625 s (36:29,625); `script.json` riporta 2.806 parole e un ultimo segmento `epilogo-finale` da 1.819 parole. Durata e posizione/volume dell’epilogo rispettano il budget richiesto per questo episodio. Pedali `job_1797276259275838535_a8e13a79` è terminato in errore al source-certify remoto, quindi non è conteggiato come consegna; il dettaglio è nel [ticket 15](15-master-source-certify-locator.md).

## Correzione

1. Bloccare il brief nel payload con `min_duration_ms: 2100000` e `max_duration_ms: 3000000`. Materializzare i testi approvati con `source_text_verbatim: true`. Dare a ciascun raccordo una sola funzione editoriale e scrivere un solo epilogo finale originale e più lungo della versione sostituita.
2. Misurare due budget. Quello di preflight è una stima testuale, mentre quello di montaggio somma solo estratti effettivamente riprodotti e audio narrato misurato. Una clip visuale sotto parlato occupa lo stesso tempo del parlato. Aggiungere estratti pertinenti con finestre e policy esplicite, in base alla durata mancante. Eliminare i recap ripetuti.
3. Eseguire il controllo del budget stimato prima del submit e del budget certificato dopo la compilazione audio. Verificare anche sul file consegnato il limite inferiore e superiore, l’ordine di scene e la posizione dell’epilogo. Controllare come il limite superiore è applicato effettivamente da preflight, runner e consegna.
4. Per ogni episodio mettere a disposizione durata misurata, posizione dell’epilogo e link Drive. Per la stima dei tempi operativi usare `TIMING` e `admin job-timings`, separando l’attesa dal tempo di lavoro.

## Prova di chiusura

Tre file consegnati tra 35:00 e 50:00 inclusi. Il confronto del testo e un controllo a campione dei raccordi attestano che l’espansione è nell’epilogo e negli estratti. Impronta e Archiviazione rispettano il budget audio, ma l’episodio Archiviazione usa clip di impronta/pedali/alibi non pertinenti al suo brief: la conformità cronologica da sola non chiude il ticket. Pedali non ha consegnato per il fallimento del ticket 15. Sostituire/validare i cut con controllo editoriale. Testare entrambi gli estremi del budget e un controllo negativo con clip solo visuali. Vedi [protezione runtime della durata](../incident-2026-12-09/11-duration-budget-shortfall.md).
