# Copertura stock dell'epilogo lungo

**Priorità:** P0 per il canarino Ep.01  
**Stato:** pool curato e preflight certificati; canarino fallito in compilazione audio per il difetto del ticket 12  
**Ambito:** visuale dell'epilogo; nessuna modifica al testo o al profilo TTS.

## Sintomo osservato

Il primo canarino `job_1797325204796503654_5319358e` era fallito in `RENDERING_VIDEO / LOCALIZED_RENDER_FAILED`: l'epilogo da circa 1.810 parole era legato a `yt_jdr5-Qx479g_592_654_v1`, sorgente da 62 secondi, mentre il render chiedeva una finestra da 724 secondi.

Il canarino stock `job_1797328215886705538_a64217ad` ha superato la fase video (50/50 scene renderizzate), poi è fallito in `COMPILING_AUDIO` con `scene intro-clip-01 clip audio asset is missing`. Quel secondo errore non riguarda la copertura stock; è documentato nel [ticket 12](12-proiezione-audio-finaljob-obsoleta.md).

## Risultato dell'audit della cartella

La cartella indicata dall'utente è `1af5FidEsOQyPiKvowEvfLdqaph0jOGhE`. Contiene 240 video: l'audit bitstream ne ha trovati 24 già assembly-ready e 216 che richiedono normalizzazione per il profilo copy-only del Master. Il preflight verifica ogni candidato del pool e quindi rifiuta l'intera cartella; normalizzare gli originali in-place non è necessario né desiderato.

L'indicizzazione inizialmente falliva perché l'admin CLI partiva senza `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` e il suo dispatcher non era collegato al canonical `AssetCommitter`. `ingest-stock-folder` funziona se avviato con il media PostgreSQL configurato; `onboard-folder` è stato corretto separatamente per riusare il canonical committer e ora fallisce subito con un messaggio operativo se manca.

## Correzione applicata

1. Il payload canarino rimuove `clip_ids` dal solo segmento `epilogo-finale` e associa il visual stock alla scena tramite `media_mode: mixed`, `stock_enabled` e un binding con `scene_id`/`segment_id` `epilogo-finale`.
2. È stata creata la cartella Drive isolata `garlasco-ep01-epilogue-stock-canary` (`1x5I0I4fWpCyOTXo9h1qrpQ6922jJymoS`). Contiene una copia del solo file già certificato `clip_001.mp4` dalla cartella utente: sorgente `14VFCfOpMX5lcDKcOPPZuXUntaUUUlh0H`, copia `1w1OwJ2IF6gJvI1iZY-o4jP1UeQ_eOpe_`.
3. La copia è stata indicizzata tramite `ingest-stock-folder` con `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` e il DSN caricato da `refactored/.env` senza stamparlo. Esito: `assembly-ready`, B-frames 0, GOP allineato e chiuso, primo frame keyframe, `indexed=1`, `failed=0`. Gli originali nella cartella di 240 video non sono stati modificati.
4. Il payload usa la cartella isolata da un solo asset per il solo epilogo. `appendExpandedStockPoolScene` ripete ciclicamente i file ammessi e somma le finestre fino alla durata TTS; il pool di un solo file è quindi deliberato e non richiede quattro asset distinti.
5. Il preflight remoto ha restituito `ok:true`, `errors:null`; ha segnalato che le scene stock in modalità `mixed` restano senza sottotitoli. Non è stato aggirato il gate del pool originale: è stato ridotto il pool selezionabile a un asset effettivamente certificato.

## Criteri di accettazione

- [x] La cartella data dall'utente è la sorgente dell'asset stock usato solo nell'epilogo.
- [x] Il file originale resta intatto; la copia isolata è assembly-ready e indicizzata.
- [x] Il payload conserva l'epilogo verbatim da 1.810 parole e i 32 placement originali udibili (25:16 dichiarati), Giuseppe -12Hz e gli altri segmenti.
- [x] Il preflight API è passato senza errori.
- [x] Il rendering ha completato 50/50 scene, inclusa la visuale stock dell'epilogo.
- [ ] Il final job completa e pubblica su Drive dopo la correzione audio del ticket 12.
- [ ] Dal piano e dal file finale si misurano 25–30 minuti di audio clip originale e 10–15 minuti di epilogo TTS; si verifica inoltre l'identità vocale sui byte e l'ascolto.

## Diagnostica per il prossimo tentativo

- `FOLDER_ONBOARDING_REQUIRED` sulla cartella sorgente: comportamento atteso finché contiene file non indicizzati/non assembly-ready. Non indicizzare il pool completo; mantenere un sotto-pool isolato di soli asset certificati.
- `canonical AssetCommitter is required`: verificare che l'esecuzione admin abbia `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` e il DSN corretto; usare il binario aggiornato e il dispatcher canonicale.
- `stock ... no resolvable asset`: verificare il listing della cartella isolata, la riga registry della copia e la corrispondenza del Drive ID.
- `scene intro-clip-01 clip audio asset is missing`: risolvere prima il ticket 12. Non cambiare clip o stock per coprire un difetto nella proiezione audio.
- Se la durata stock non copre l'epilogo, confrontare la somma dei `stock` placements col TTS certificato; non ridurre il testo né allargare tolleranze.
