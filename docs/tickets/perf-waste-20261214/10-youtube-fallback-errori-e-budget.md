# YouTube: classificare gli errori di staging e limitare il fallback

**Priorità:** P0  
**Stato:** APERTO — serve un contratto tipizzato al confine di acquisizione  
**Codice:** `internal/capabilities/acquisition/port.go`, adapter concreto dello
stager e `internal/capabilities/youtube/usecase/extraction_staging.go`

## Problema osservato

Quando `SourceStager.Prepare` fallisce, `stageSectionBlocks` registra un
warning e i segmenti coperti ricadono sul percorso individuale. Un errore
temporaneo del blocco può quindi causare più invocazioni yt-dlp. I 17 warning
del report del 14 dicembre non identificano 17 job distinti e non provano che
gli stessi byte siano stati scaricati nuovamente.

Il port restituisce un `error` generico: il chiamante non distingue in modo
affidabile video rimosso, restrizione, HTTP 5xx, timeout, blocco troppo grande o
errore di probe. Classificare il testo libero sarebbe fragile.

## Soluzione completa

1. Aggiungere codici di errore stabili e tipizzati al contratto di acquisizione,
   conservando la causa originale con `Unwrap`.
2. Popolare i codici nel solo adapter che conosce yt-dlp, HTTP e timeout; non
   duplicare parsing del messaggio nella capability YouTube.
3. Applicare una tabella unica: indisponibile/restrizione → terminale per la
   sorgente; HTTP temporaneo → backoff condiviso; timeout senza progresso →
   interrompere e rivalutare; blocco troppo grande → split limitato; probe
   fallito → conservare byte validi e normalizzare; cache valida → no download.
4. Condividere il budget tentativi per sorgente e richiesta fra staging e
   fallback. Nessun budget completo nuovo per ogni segmento; nessun nuovo
   scheduler persistente o servizio.
5. Errori terminali falliscono soltanto le finestre interessate; esaurito il
   budget transitorio, il fallback avviene al massimo una volta per finestra.
6. Misurare tentativi e byte dal downloader, distinguendo `zero` da
   `non misurato`.

## Criteri di accettazione

- [ ] Nessuna decisione di retry basata su stringhe d'errore.
- [ ] Errori permanenti non attivano download individuali ciechi.
- [ ] Retry/backoff e fallback condividono un budget per sorgente/request.
- [ ] Errore di probe non elimina né riscarica byte validi.
- [ ] Test per ogni classe errore, limite tentativi e finestre adiacenti.
- [ ] Benchmark di fallback registra tentativi, byte, segmenti e wall time.

## Rischio da evitare

Non disabilitare il fallback generale prima di una classificazione attendibile
e della prova che il blocco è irrecuperabile. Il fallback attuale protegge la
disponibilità; il fix deve ridurre lavoro quando l'esito è noto.
