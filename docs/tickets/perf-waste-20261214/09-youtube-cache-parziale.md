# YouTube: non ristagiare i segmenti già in cache

**Priorità:** P0  
**Stato:** IMPLEMENTATO; test package superati il 2026-12-14  
**Codice:** `internal/capabilities/youtube/usecase/extraction_fanout.go`, `extraction_staging.go`  
**Prova:** `go test ./internal/capabilities/youtube/usecase/... -count=1`

## Problema

Il fanout verificava la cache con un booleano `allCached`. Al primo miss
pianificava `sectionBlocksForSegments(segments)`, includendo anche le clip già
presenti. Il secondo livello poteva colpire la propria cache, quindi questo non
dimostrava un nuovo download per ogni hit; tuttavia mandava finestre non
necessarie al planner e rendeva possibile nuovo staging.

## Correzione

Il fanout raccoglie gli indici mancanti e costruisce blocchi solo per questi.
`sectionBlocksForSegmentIndexes` mantiene gli indici della richiesta originale,
anche quando ordina le finestre per tempo. Ogni segmento continua a passare dal
caso d'uso esistente: cache hit, validazione, pubblicazione e risultati non
vengono saltati.

## Criteri di accettazione

- [x] Pianificare staging solo per segmenti cache miss.
- [x] Conservare gli indici originali nei blocchi sparsi e ordinati.
- [x] Conservare ordine risultati e percorso normale dei cache hit.
- [x] Testare la proiezione sparse block → segmento originale.
- [x] Test usecase YouTube passato.
- [ ] Misurare fixture live 10 hit + 2 miss; serve ambiente operativo.

## Misura da raccogliere

Usare stessa sorgente e 12 finestre. Registrare intervalli passati a
`SourceStager.Prepare`, byte staged, clip pubblicate e wall time. Atteso: solo
le due finestre mancanti vengono pianificate. Non si presume un risparmio di
byte finché lo staging non lo misura.
