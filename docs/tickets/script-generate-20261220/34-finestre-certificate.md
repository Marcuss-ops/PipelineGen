# SG-34 · P1 · Riconciliare i 186 ms senza nascondere errori audio/video

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

Nel [builder](../../../internal/capabilities/scripts/finaljob/final_job_payload_builder.go#L237-L263) la somma certificata vale per più inserimenti con finestre complete. Prima di adottarla si controllano la timeline e la durata dichiarata, con [50 ms](../../../internal/capabilities/scripts/finaljob/final_job_clip_assets.go#L208) per inserimento. A parità di percorso 186 ms superano 150 ms su tre inserti e rientrano nei 200 ms su quattro. Non è nota la cardinalità v22.

1. Recuperare finestra per posizione, durata dichiarata, timeline audio e versione del builder. Riprodurre con i valori esatti. Distinguere metadato obsoleto da intervallo fuori sorgente o lacuna reale.
2. Derivare la durata della sezione dalle finestre certificate complete, usando unità precise e arrotondando una volta alla fine. Usare la stessa decisione nella proiezione audio e video. Ricalcolare il solo dato derivato obsoleto. Conservare i controlli sulla disponibilità fisica e sulla sincronizzazione finale.
3. Coprire una clip, tre e quattro inserti, finestra mancante, scarto di 186 ms, audio corto e offset non nullo. Confrontare i frame di confine e verificare che nessuna clip venga persa o allungata. Evitare aumento globale delle tolleranze. Verificare la revisione distribuita prima di dichiarare risolto.
