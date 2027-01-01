# Obiettivo operativo Garlasco

Ridurre i fallimenti ripetibili dei job documentati nell'[indice](00-INDEX.md), conservando integrità dei media, identità del run e sincronizzazione. Spuntare i passi solo dopo un riscontro verificabile.

- [x] Incrociare 32 job con payload e stati, documentare 26 fallimenti, verificare 4 consegne e collegare i dieci ticket iniziali.
- [x] Riprodurre il contatore 2 → 7 e verificare i 23 deficit di frame con test Go temporanei.
- [x] GAR-08 separare log e conteggio, distinguere ASS, cause e tentativi, verificare con test concorrenti.
- [x] GAR-05 distinguere endpoint indisponibile da piano difettoso e testare socket assente e rifiutato.
- [x] GAR-06 riconoscere timing nativo assente e preservare il rifiuto del certificato.
- [x] GAR-07 distinguere dettaglio assente da mismatch GPU verificato.
- [x] GAR-09 distinguere prepared stall, mancato progresso e stato remoto ignoto, verificare rearm.
- [x] GAR-10 preservare il primario, limitare la diagnostica aggregata e verificare la classificazione.
- [x] GAR-03 selezionare solo la submission per esecuzione durevole e verificare la finestra di correlazione.
- [x] GAR-04 tipizzare il digest errato e verificare che non venga pubblicato nel CAS.
- [x] GAR-01 verificare 12 casi TTS, tipizzare lo sforamento ed evitare la classificazione provider.
- [x] GAR-02 allineare la richiesta del renderer al minimo certificabile e verificare le 23 finestre senza indebolire il controllo.
- [x] GAR-11 impedire intervalli ASS vuoti dopo la conversione a frame e invalidare le cache precedenti.
- [x] GAR-12 registrare una sola volta la stessa unità fallita da callback e ritorno errore.
- [x] Eseguire i test dei package coinvolti, i gate disponibili e riesaminare il diff.
- [x] Verificare i criteri residui per ciascuna scheda e documentare dipendenze esterne e prove mancanti.

## Prove operative ancora aperte

- [ ] GAR-01 e 02 · Verificare una generazione completa con voce reale, audio finale, sorgenti sufficienti e certificati delle varianti. Verificare la corrispondenza temporale a cache fredda e calda.
- [ ] GAR-04 · Identificare la revisione Drive discordante, riconciliare la location nel catalogo e provare nuovamente la clip originale con digest atteso.
- [ ] GAR-05, 06, 07 e 09 · Integrare nel produttore esterno il probe Vulkan, la pubblicazione atomica del timing, la causa nativa e il controllo di generazione sul retry. Simulare un'interruzione IPC con due worker.
- [ ] GAR-08, 10, 11 e 12 · Provare sul worker il piano corretto, l'ASS rigenerato, i contatori e la diagnosi finale. Verificare la consegna senza duplicati.

## Riscontri locali

- [x] GAR-03 · Test temporaneo di riavvio ripetuto tre volte. Processo terminato dopo i commit della submission e della riga attempt, prima del collegamento. Due connessioni SQLite sullo stesso file isolato, due riconsegne simultanee per connessione. Risultato costante, una sola submission, tipo clips preservato.
- [x] GAR-02 · Altri 10 casi distinti del checkpoint Stasi simulati con FFmpeg e verificati con ffprobe. In totale 33 casi di scena e 33 conteggi conformi.
- [x] GAR-12 · Test con callback più errore di ritorno per una clip e solo errore di ritorno per una seconda. Due record, due errori di fase e mantenimento del codice originario. Passato anche sotto race detector.

- [x] GAR-01 · Test preflight con 118 parole e 45 s. Avviso a 47.200 ms, nessun rifiuto sulla sola stima. Test di copertura sulle 12 durate storiche con controllo dell'esatto codice.
- [x] GAR-02 · Test della griglia a 24 e 24000/1001 fps. Per le 23 durate del job 13113eb0, generazione temporanea con FFmpeg H.264 e conteggio tramite ffprobe. Tutti i conteggi coincidono con i minimi della scheda. La prova è sintetica.
- [x] GAR-03 · SQLite in prova con riga attempt, richiesta completa e replay del placeholder. Il secondo job non può appropriarsi della richiesta già collegata attraverso BindSubmissionJobID.
- [x] GAR-04 · Test di fallback da Drive allo store con contenuto corretto, contenuto errato e riuso del CAS.
- [x] GAR-05–09 · I codici terminali endpoint indisponibile, prepared stall e ipc stalled sono retryable entro il budget del run. Un annullamento, una telemetria assente o un mismatch driver non autorizzano lo stesso retry. Il client HTTP ha fatto un solo POST per 16 richieste simultanee e un'altra tardiva.
- [x] GAR-10 · Test con primario ripetuto nel vecchio formato, 136 messaggi lunghi, UTF-8 multibyte e recupero dell'errore originale anche dopo troncamento.
- [x] GAR-11 · Compilazione di prova dai sette testi dell'ASS originale e verifica dell'intervallo finale. Il file originale è rimasto nel CAS senza modifiche.
- [x] Test mirati con rilevazione delle race su renderqueue, drive, localization/adapters, renderinggen, texttracks e scripts.
- [x] Test dei package modificati con conteggio esplicito -count=1. Le prove di concorrenza Drive e overlay hanno avuto un fallimento intermittente sotto carico e sono passate alla riesecuzione senza cambiare soglie o asserzioni.
- [x] make verify-agent e verifica di milestone verify-fast. Controllo whitespace, formattazione Go, collegamenti Markdown e conteggi delle tabelle.
