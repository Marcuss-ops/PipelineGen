# Durata 35–50 minuti, raccordi brevi ed epilogo unico

**Stato** — APERTO — la durata tecnica è stata raggiunta in alcune consegne, ma la distribuzione editoriale non rispetta il brief aggiornato
**Priorità** — P0

## Evidenza

Il payload iniziale Pedali chiedeva 3.600 parole senza `min_duration_ms`. Il run r2 certifica 466,5 s e viene correttamente fermato contro il minimo storico di 900 s. Il brief poi si sposta su 35–50 minuti per episodio. Le bozze `35m` avevano raccordi di circa 120–140 parole con ampie ripetizioni. Nella serie successiva da dieci episodi gli outro sono fra 1.778 e 3.254 parole. Il brief aggiornato del 15 dicembre chiede circa 25–30 minuti di clip originali pertinenti e udibili, poi circa 10–15 minuti di epilogo unico; i raccordi devono restare brevi. Il numero di clip va aumentato rispetto ai 23 placement audio attuali, ma si decide sul totale dei secondi certificati e non su una soglia rigida di parole o clip. Il tempo non va colmato con una coda TTS da venti minuti.

## Misura della prima consegna

Impronta `job_1797268523493434342_d6fc7ac7` risulta `SUCCEEDED` e `final_video_delivered: true`. Il report finale registra audio master di 2.322,875 s, pari a 38:42,875, e file Drive `1boCtkDJtk9Jl1hz1JVQa2MdknC5HubQJ`. Il payload usato contiene 5.727 parole, di cui 1.182 nell’epilogo. La misura del file video consegnato e la verifica editoriale dell’epilogo restano da fare. Archiviazione 35m è stata annullata durante il voiceover, mentre Pedali 35m non risulta inviato in quella sequenza.

Il successivo job Impronta `job_1797271538673620055_a6fadf3f` ha consegnato un video con audio master di 2.142,018 s, pari a 35:42,018. Il suo payload alterna estratti dichiarati `kind: clip` e raccordi narrati brevi e porta l’epilogo a 1.835 parole. È un candidato più vicino alla struttura editoriale richiesta. Per dichiararlo finale mancano la verifica della durata del MP4 e il controllo di pertinenza e audio degli estratti sul file consegnato.

Il job Archiviazione `job_1797275798582213310_2dc06a92` è stato consegnato (`final_video_delivered=true`, Drive `1NGHORuCL4ZZHi-Q5iiweIoWgbTYjJjvK`). Il master audio misura 2.189,625 s (36:29,625); `script.json` riporta 2.806 parole e un ultimo segmento `epilogo-finale` da 1.819 parole. Durata e posizione/volume dell’epilogo rispettano il budget richiesto per questo episodio. Pedali `job_1797276259275838535_a8e13a79` è terminato in errore al source-certify remoto, quindi non è conteggiato come consegna; il dettaglio è nel [ticket 15](15-master-source-certify-locator.md).

## Correzione

1. Mantenere la struttura e le modalità audio/video già approvate. Modificare soltanto i placement di clip e il testo dell'epilogo che risultano fuori budget; non ricostruire i payload da zero.
2. Per ogni episodio, selezionare più clip pertinenti delle attuali, con audio originale udibile, fino a circa 25–30 minuti complessivi di parlato sorgente. Sommare le durate certificate delle finestre che entrano davvero nel montaggio, senza contare le immagini coperte dal TTS come durata aggiuntiva.
3. Tenere un solo epilogo finale, dimensionato a circa 10–15 minuti sulla durata TTS realmente sintetizzata. Usare la stima di parole solo in fase di bozza; misurare il file audio prodotto per la decisione finale. Evitare riepiloghi ripetuti e tenere i raccordi brevi, legati alla clip successiva.
4. Mantenere l'obiettivo complessivo di 35–50 minuti: il budget risultante indicativo è 35–45 minuti più eventuali intro e raccordi. Verificare il limite effettivo in preflight, piano compilato e MP4.
5. Aggiornare e preflightare i dieci payload senza inviarli in blocco. Dopo il deploy aggiornato, eseguire un solo episodio completo come canary; consegnarlo per la revisione dell'utente prima degli altri nove.
6. Per ogni canary registrare durata totale MP4, secondi di clip originali, secondi TTS di raccordi, secondi TTS dell'epilogo, conteggio placement, ordine e link Drive.

## Prova di chiusura

Un canary completo consegnato con circa 25–30 minuti di clip originali pertinenti udibili e circa 10–15 minuti di epilogo finale; durata totale nel budget previsto, raccordi brevi e ordine editoriale verificato. L'utente approva questo singolo episodio prima di avviare gli altri nove. Per la serie, mantenere le stesse misure per ciascun video. Le vecchie consegne con epiloghi da 1.778–3.254 parole non sono automaticamente conformi al nuovo obiettivo. Testare entrambi gli estremi del budget e un controllo negativo con clip solo visuali. Vedi [protezione runtime della durata](../incident-2026-12-09/11-duration-budget-shortfall.md).
