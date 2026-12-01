# Entity image dell'alias “Ilary” risolta come Hillary Clinton

**Data:** 2026-12-01  
**Priorità:** P0 — identità visiva errata nel master  
**Stato:** FIX STRUTTURALE IN CODICE — R21 e revisione del master ancora da fare

## Evidenza

Nel master R19 (`job_1796121602295500744_3064f0aa`), il piano ha promosso il nome breve `Ilary` a entità PERSON distinta da `Ilary Blasi`. Il binding catalogato è `entity-image-51998`; il frame a 247.7s mostra Hillary Clinton (ritratto con bandiera USA) invece di Ilary Blasi. Il video è stato controllato con un contact sheet estratto dal file finale, non solo tramite il piano.

Le foto contestuali generiche delle cinque scene sono state controllate separatamente e risultano pertinenti; si veda ticket 27. Il problema riguarda la ricerca/binding delle immagini d'identità su alias brevi e ambigui.

## Mitigazione del prossimo master

R20 mantiene le 37 immagini contestuali, le tre mappe e il tetto frasi (massimo 4 per scena), ma disabilita temporaneamente `media_plan.extraction.entity_images`. Restano almeno 10 elementi editoriali per scena senza usare il binding ambiguo: stima conservativa 11/14/12/10/11. Nessuna nuova foto d'identità verrà ammessa senza corrispondenza esatta verificata con l'entità canonica.

Questa mitigazione è limitata al payload R20; non è la correzione strutturale del resolver.

## Correzione strutturale richiesta

- Normalizzare `Ilary` come alias di `Ilary Blasi` quando il contesto del documento è univoco, evitando una seconda entità persona.
- Per la corsia entity-image, costruire la query dalla forma canonica completa e richiedere verifica di identità dell'immagine, non il solo match del nome breve.
- Rifiutare l'asset se titolo, testo OCR/descrizione o embedding non sostengono l'identità canonica.
- Aggiungere fixture/regressione per `Ilary` vs `Hillary Clinton` e per alias ambigui di una parola.
- Chiudere solo dopo frame review dell'intero video R20 e dopo il test strutturale.

## Implementazione locale — 2026-12-01

- Il resolver propaga un alias PERSON alla forma completa solo quando il nome è univoco nell'intero script; gli ID `local:` non vengono più trattati come identità esterne verificate.
- Il catalogo rifiuta nuove entità PERSON non collegate con un solo token. I bucket PERSON di un solo token preesistenti sono stati messi in quarantena nel DB locale: 1.928 candidati ora sono `retired`/`rejected`; la copia precedente è `/var/tmp/pipelinegen-media-db-before-ilary-cleanup-20261201.sqlite`.
- Il verificatore confronta anche il titolo della pagina Commons/Wikipedia. La corsia trusted Wikimedia richiede evidenza della forma canonica; il file `Hillary_Clinton_...jpg` non può più saltare la verifica visiva per `Ilary Blasi`.
- La versione del verificatore è `entity-image-visual/v5`, così i verdetti accettati sotto v4 non vengono riutilizzati.
- Regressioni aggiunte per `Ilary`/`Ilary Blasi`, ID locali, pagina Commons e bypass trusted.

Il ticket rimane aperto finché R21 non completa preflight/render e non viene revisionato il contact sheet dell'intero master.
