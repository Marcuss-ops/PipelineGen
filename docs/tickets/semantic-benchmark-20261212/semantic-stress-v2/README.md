# BrainRust + PipelineGen — stress operativo v2

26 casi, 104 scene, 2.815 parole, sei lingue (IT EN DE FR ES PT); 25 payload runtime. `22-santiago-it` è solo semantico: i protagonisti sono inventati, non cercarne ritratti reali. I testi sono fixture narrative sintetiche, non articoli verificati per pubblicazione. Le annotazioni sono parziali e proposte, da revisionare indipendentemente prima di un gate definitivo. I tipi alternativi non sono un'autorizzazione a fondere sensi incompatibili. Il gold non viene inviato al motore; `expect` viene usato dal runner per le asserzioni, non come input del job. I testi non sono generati dal motore durante la prova: sono verbatim per isolare NER, linking e retrieval.

## Installazione nel checkout esistente

Dal checkout PipelineGen (`refactored`), estrarre lo ZIP nella directory `docs/tickets/semantic-benchmark-20261212/`, ottenendo `semantic-stress-v2/` come fratello del corpus precedente. Non sovrascrivere quello precedente. È necessario il main recente con `--expect` e lo scorer gold.

```bash
KIT=docs/tickets/semantic-benchmark-20261212/semantic-stress-v2
ln -s ../corpus/run-brainrust.sh "$KIT/run-brainrust.sh"
bash "$KIT/run-brainrust.sh" ./bin/semantic-engine "$KIT/results/brainrust" --score
```

Il runner esistente utilizza un processo NDJSON persistente e controlla health/configurazione modelli. Usare lo stesso binario, modello, dizionari e ambiente del servizio. Non considerare CONTRACT_PASS un PASS semantico. Se il corpus originale non è presente, recuperare il runner dal main e collocarlo nella stessa struttura. Nessun download di modello implicito. Registrare SHA dell'engine, revisione PipelineGen, modello NER, linguaggi UDPipe, revisione lessico e timestamp.

Adapter Go: eseguire il CLI corrente `cmd/semantic-extract --request` con gli stessi JSON (consultare `--help` per la forma esatta); confrontare le proiezioni di entità e identità, non i byte del manifest. Verificare anche la revisione del binario live.

## Runtime immagini (job reali, non render longform)

Prima di partire certificare immutabilità CAS, readiness, spazio, provider, plate e TTS per la lingua. Il wrapper non contiene un altro client API: invoca `tests/operational/editorial_runtime_cert.sh` tramite `scripts/with-velox-auth`. Il default è `--dry` (può richiedere ambiente auth). Ogni caso è indipendente; le esecuzioni sono seriali. `--run` autorizza submit reali, persistenti, con TTS e ricerca immagini: non lanciare in produzione in presenza di altri carichi o senza autorizzazione. Il runner canonico fa preflight prima del submit. Nessun URL, foto o mapping di persone precaricato. I payload sono bozze coerenti con il formato V3 del corpus precedente, non ancora preflightati live. Nessun `entity_types:[PERSON]`: si testa il default del contratto. Nessun upload Drive richiesto, CAS-first.

```bash
bash "$KIT/run-runtime.sh" 01-king-von-en 02-lil-durk-en 04-berlusconi-it 05-trump-en 06-macron-fr
# wave 1: stessi 5 casi, submit reali
bash "$KIT/run-runtime.sh" --run 01-king-von-en 02-lil-durk-en 04-berlusconi-it 05-trump-en 06-macron-fr
# wave 2: collisioni e casi negativi
bash "$KIT/run-runtime.sh" --run 03-chicago-drill-en 10-belen-it 17-tesla-en 18-apple-en 19-bmw-de 21-paris-jordan-en 23-roma-milan-it 24-negative-en
# wave 3: tutti i 25 payload (solo dopo i primi risultati)
bash "$KIT/run-runtime.sh" --run
# warm test: usare pool già sufficiente e verificato; --warm esegue il secondo job
bash "$KIT/run-runtime.sh" --run --warm 01-king-von-en 06-macron-fr 10-belen-it
```

`--cold` usa force_refresh del runner: non equivale a un CAS vuoto. Per cold reale isolare catalogo/cache con i meccanismi esistenti, non cancellare cache di produzione. Non eseguire `--warm` e `--cold` insieme. Il wrapper salva console e status per caso, distingue exit 3 NOT_RUN, non marca nessun caso PASS visivo. Se setup/preflight fallisce o scade il timeout, interrompe la wave per evitare spam. `summary.tsv` e le directory di prova sono in `results/runtime-*`; il runner genera `report.json`, `REPORT.md`, `contact-sheet.html`, `images/`, `full.json`. Non includere output sensibili nei commit.

## Come giudicare le immagini

`review/*.review.json` contiene obiettivi editoriali per revisore, non query obbligatorie né URL. Per ogni immagine effettivamente selezionata: verificare volto/luogo/logo/evento, fonte e licenza, scena e menzione, ID canonico, query reale, hash e binding nel piano; compilare `review-template.tsv`. Una contact sheet da sola non è una certificazione semantica. Non accettare foto errata con query corretta. Foto di gruppo: utilizzabili come contesto se coerenti; un ritratto deve identificare la persona giusta. Se nessuna foto utilizzabile è disponibile, registrare il motivo; non inventare e non abbassare il gate del benchmark. Per `19`, `23`, `24` non deve esserci alcun ritratto PERSON; la disponibilità di immagini contestuali per `19` e `23` va valutata separatamente. Per `22` verificare separazione dei cluster locali e dei luoghi e assenza di global ID lessicali, senza retrieval di ritratti.

## Matrice successiva

Sui casi 01, 06, 10 e 23, variare un solo parametro per volta: `scope=entity/per_scene`, `required=true/false`, modalità hybrid/stock_only (usare una fixture stock valida già presente, non inventare un Drive ID), categoria immagini disabilitata coerentemente con la policy. Verificare effettive richieste, non solo il report della matrice: il runner corrente registra combinazioni non eseguite come NOT_RUN. Provare lo stesso personaggio su 13 scene e 3–5 immagini distinte con seed persistente per run; confrontare un retry identico e un nuovo video. Aggiungere fault injection in ambiente isolato: modello mancante, provider 429/timeout, download corrotto, riuso CAS, duplicati e assenza legittima di PERSON.

Criteri proposti: 100% primari del corpus, 100% alias primari annotati, 0 identità errate o fuse, 0 immagini sbagliate tra quelle selezionate, 0 CAS mutate, 100% obblighi espliciti, nessuna query/download in più con pool sufficiente, nessun NOT_RUN letto come PASS. Misurare precisione/recall/F1 solo dopo revisione indipendente esaustiva delle annotazioni; lo scorer corrente è parziale e il suo check di tipo aggregato non certifica le omonimie per occorrenza. Report separati per lingua e tipo. In caso di esito incerto, non dichiarare l'intera pipeline certificata.

## Evidenze non ancora disponibili

Archivio, JSON e Bash verificati localmente; nessuna chiamata a BrainRust, provider immagini, Producer 77 o server 51/57 effettuata da chi ha preparato questo kit. Non sono inclusi risultati inventati o immagini di esempio spacciate per output. I payload dipendono dal contratto e dalla disponibilità live del runtime.
