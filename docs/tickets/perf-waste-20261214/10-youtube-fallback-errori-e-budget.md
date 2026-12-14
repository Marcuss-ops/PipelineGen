# YouTube: classificare gli errori di staging e limitare il fallback

**Priorità:** P0  
**Stato:** PARZIALMENTE RISOLTO — niente fallback moltiplicato; classificazione yt-dlp completa e benchmark ancora aperti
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

## Lavoro applicato in PipelineGen

- Il risultato dello staging distingue `Attempted` da “staging non applicabile”.
- Se un blocco è stato richiesto e fallisce, tutte e sole le sue finestre
  ricevono `section_staging_failed`; non parte un nuovo yt-dlp per ciascuna
  clip. Le clip di blocchi riusciti continuano normalmente.
- Gli errori di timeout mantengono la causa (`errors.Is(context.DeadlineExceeded)`)
  attraverso `FilesystemStager` e `ytdlpStockFetch`. Solo i timeout tipizzati
  sono ritentabili al confine del job; gli errori generici sono terminali,
  invece di essere classificati leggendo testo libero.
- Quando lo stager non è configurato o non è applicabile, resta il percorso
  per-segmento preesistente. L’errore di probe del file staged resta un caso
  distinto: conserva i byte scaricati e fa normalizzare il taglio senza
  avviare un nuovo download.

Riferimenti implementazione: `extraction_fanout.go`,
`extraction_staging.go`, `filesystem_stager_prepare.go` e
`wire_stock_pipeline.go`.

## Limiti ancora aperti

La CLI yt-dlp/process runner espone al chiamante un exit error e output
diagnostico, non un codice strutturato distinto per HTTP 5xx, video rimosso,
restrizione o blocco troppo grande. Il cambiamento evita di interpretare quel
testo nella capability e sopprime il fanout duplicato, ma non può promettere
una classificazione attendibile per ciascuna di quelle cause. Per completarla
serve un risultato tipizzato prodotto dal downloader al suo confine, senza
inventare una classe in base alla stringa stderr. Nel frattempo un errore
generico terminale fallisce le sole finestre del blocco.

Il downloader conserva i retry/backoff per singolo tentativo di acquisizione
già configurati, e il broker possiede il budget esterno del job; non è stata
aggiunta una nuova coda o un nuovo scheduler. I byte e i tentativi reali dei
fallback non sono ancora esposti da questa telemetria: misurarli su fixture
live resta necessario prima di chiudere il ticket.

## Criteri di accettazione

- [x] La capability non decide i retry interpretando stringhe d'errore; timeout tipizzato è preservato.
- [x] Il fallimento di una richiesta condivisa non attiva download individuali ciechi.
- [ ] Codici strutturati dal downloader per tutte le classi e budget condiviso misurabile per sorgente/request.
- [x] Errore di probe non elimina né riscarica byte validi (il probe fallito usa la normalizzazione dei byte staged).
- [ ] Test per ogni classe downloader, limite tentativi e finestre adiacenti.
- [ ] Benchmark di fallback registra tentativi, byte, segmenti e wall time.

## Rischio da evitare

Non disabilitare il fallback generale prima di una classificazione attendibile
e della prova che il blocco è irrecuperabile. Il fallback attuale protegge la
disponibilità; il fix deve ridurre lavoro quando l'esito è noto.
