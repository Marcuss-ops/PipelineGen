# Clip italiane pertinenti, con selezione motivata per episodio

**Stato** — APERTO — contaminazione riprodotta nei payload storici
**Priorità** — P0

## Evidenza

`yt_G2cwTFbO15M_988_1000_v1`, segnalata come clip inglese fuori tema, compare nell’intro del payload corto Archiviazione e nel payload Pedali r17. Il primo job risulta `SUCCEEDED`, mentre r17 è stato annullato. Il preflight tecnico di una clip misura la capacità di montarla e da solo non ne attesta lingua e pertinenza.

Il controllo dei manifest consegnati del 14 dicembre conferma che il problema è ancora editoriale anche dopo aver rimosso quella clip inglese. L’Archiviazione `job_1797275798582213310_2dc06a92` monta nel corpo gli stessi estratti usati dall’episodio Impronta (`yt_HqshVryJ6lg_416_461_v1`, `yt_xxpJfbMG7Oo_455_541_v1`, `yt_zldJjKZqbZE_876_946_v1` e altri), inclusi passaggi su impronta 33, pedali/DNA e alibi informatico. I testi dei raccordi li presentano come capitoli dell’indagine sull’archiviazione del 2017; il matching tecnico non ha rilevato questa incompatibilità di tema.

Anche il manifest Impronta `job_1797271538673620055_a6fadf3f` contiene `yt_sf5ZrrVqY3Q_1230_1312_v1`. La scheda media verificata via `velox clips get` lo identifica come estratto di 82 s dal video “GARLASCO: CHI HA RECLUTATO I SATANISTI?”; la trascrizione attribuisce all’ospite una teoria non dimostrata su sfruttamento minorile, ricatti e movente dell’omicidio. È materiale speculativo e non pertinente al perimetro delle prove sull’impronta 33, quindi va escluso. Queste consegne dimostrano che ANN/metadata da soli non sono una revisione editoriale e che la whitelist di clip non è specifica per episodio.

Il controllo dei manifest consegnati del 14 dicembre conferma che il problema è ancora editoriale anche dopo aver rimosso quella clip inglese. L’Archiviazione `job_1797275798582213310_2dc06a92` monta nel corpo gli stessi estratti usati dall’episodio Impronta (`yt_HqshVryJ6lg_416_461_v1`, `yt_xxpJfbMG7Oo_455_541_v1`, `yt_zldJjKZqbZE_876_946_v1` e altri), inclusi passaggi su impronta 33, pedali/DNA e alibi informatico. I testi dei raccordi li presentano come capitoli dell’indagine sull’archiviazione del 2017; il matching tecnico non ha rilevato questa incompatibilità di tema.

Anche il manifest Impronta `job_1797271538673620055_a6fadf3f` contiene `yt_sf5ZrrVqY3Q_1230_1312_v1`, clip indicizzata con titolo relativo ai “satanisti”, fuori dal perimetro probatorio richiesto. Queste consegne dimostrano che l’ANN/metadata da solo non è una revisione editoriale e che la whitelist di clip non è ancora specifica per episodio.

## Correzione

1. Partire dalla [procedura media](../../operations/media-clip-discovery-and-review.md). Cercare via ANN con query corte per filone, poi ispezionare asset esatto, lingua sorgente, trascrizione/cue dell’intervallo e anteprima. Usare titolo, traccia originale e ascolto come verifica, in particolare quando la lingua è incerta o il contenuto è tradotto.
2. Preparare una scelta per episodio con ID, sorgente, intervallo, lingua e motivo. Cercare anche sovrapposizioni fra finestre della stessa sorgente, come 40–57 e 40–95. Collocare diversamente gli estratti condivisi quando servono a entrambi i temi. Verificare che ogni raccordo descriva il contenuto dell’asset effettivamente scelto.
3. Estendere il controllo editoriale in preflight ai riferimenti nel corpo quando il payload dichiara un brief per scena. Presentare con evidenze separate i verdetti di lingua, pertinenza e montabilità. Misurare il tasso di falsi positivi prima di rendere bloccante un punteggio semantico.
4. Verificare nel piano finale i riferimenti aggiunti dinamicamente e le prime battute udibili di ogni sequenza. Conservare i job storici come evidenza e identificare inequivocabilmente la versione sostitutiva.

## Prova di chiusura

Fixture con clip italiana a tema, clip inglese, clip italiana fuori tema e clip con sola traduzione italiana. Il report identifica la finestra e la causa. Nel cut di ciascun episodio esclusione di G2cwTFbO15M, apertura distinta e controllo di tutti gli estratti effettivamente riprodotti.
