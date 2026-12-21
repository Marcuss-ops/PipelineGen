# PERF-YT-01 · P0 · Misurare il percorso reale prima del tuning

21 dicembre 2026 · Aperto

Su PipelineGen 9894783e [benchstage](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/cmd/benchstage/main.go#L74) usa Download e omette VideoBlockCount. [Il servizio](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/app/wiring/buildbundle/build_bundles_staging.go#L185) propaga il conteggio, richiede ReturnSourceWindows e usa DownloadWithSourceWindow. [La policy](https://github.com/Marcuss-ops/PipelineGen/blob/9894783e351e854b2d748c60805aaf6547210557/internal/platform/downloader/mirror_sections.go#L360) tratta 0 come legacy e 1 come esclusione del mirror freddo. Il test potrebbe pagare un download completo o un taglio extra che il servizio evita.

## Implementazione

1. Estrarre una factory condivisa dal wiring di produzione. Passare root temporanea e dipendenze in modo esplicito. Sostituire la closure duplicata in benchstage. Trasportare VideoBlockCount uguale a len(blocks) dopo l'esclusione degli hit e conservare SourceWindow e SHA nel callback. Usare lo stesso planner per ordinamento, parsing e unione, lasciando tolleranza e corsie sovrascrivibili nel solo test.
2. Con downloader simulato confrontare le richieste dei due chiamanti. Provare 1 blocco freddo, 1 caldo, 2 e 14 blocchi, mirror escluso e caduta su rete. Verificare finestra assoluta, offset locale, numero di fetch e ricodifiche. Non pubblicare su Drive.
3. Separare cache clip, staging e mirror. Per il freddo usare directory isolate nuove per tutte le cache, senza pulire quelle operative. Per il caldo riutilizzare le stesse directory e verificare gli hit. Annotare commit, configurazione effettiva, identificativo sorgente anonimizzato e dimensioni. Non includere URL firmati o cookie.
4. Eseguire confronti accoppiati su finestre dense, sparse e miste, alternando l'ordine. Primo giro con 15 s e 4 corsie, poi 30 e 60 s a parità di corsie. Sulla combinazione migliore provare 1, 2 e 4 corsie. Ripetere infine il batch tramite il servizio, includendo la coda. Il comando benchstage da solo non misura il tempo alla consegna.

## Accettazione

Per le stesse fixture la decisione di acquisizione e gli offset devono coincidere in servizio e benchmark. Verificare i frame iniziali e finali dopo il taglio. Fino alla parità etichettare le vecchie misure come non confrontabili. Rollback limitato al benchmark.
