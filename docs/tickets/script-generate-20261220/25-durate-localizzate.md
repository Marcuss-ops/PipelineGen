# SG-25 · P0 · Verificare le finestre sui file effettivi

Aperto · 21 dicembre 2026 · [Indice](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-04](04-preflight.md) e [SG-21](21-identita-render.md). Nel [gate](../../../internal/app/wiring/scriptpreflight/preflight_gate.go#L67-L121) esistono durata, metadati video, SHA, frame e FPS di catalogo. Il [controllo di copertura](../../../internal/capabilities/script/handler_preflight_visual_coverage.go#L29-L105) somma DurationMS per ID. Questa stima non certifica ogni variante localizzata.

## Intervento
1. Condividere fra preflight e submit la risoluzione delle posizioni. Per ciascuna conservare scena, lingua, placement, SHA sorgente, finestra, modalità audio, revisione e SHA della variante selezionata. Non collassare più tagli sul solo ID.
2. Per ogni file già disponibile leggere il certificato legato ai byte immutabili. Se manca, misurare una volta per SHA e versione del probe, con concorrenza limitata. Usare intervalli di presentazione effettivi delle tracce richieste, con PTS iniziali, durata dell'ultimo frame e basi temporali razionali. Non inferire la durata audio dal contenitore. Per sorgenti remote usare attestazione affidabile o preparazione mirata. Evitare di scaricare tutte le clip durante il dry run.
3. Applicare [ResolveClipPlaybackWindow](../../../internal/kernel/script/clip_window.go#L40-L67) alle coordinate sorgente. Su derivato già ritagliato usare la corrispondenza temporale e il tempo locale ripartito da zero. Non riapplicare l'offset. Controllare separatamente audio originale se richiesto. Non imporre una traccia audio al video muto con voce separata.
4. Respingere prima del TTS i tagli impossibili già dimostrabili. Se il derivato deve ancora essere prodotto, indicare deferred con il dato mancante e certificare appena disponibile prima del riuso o montaggio. Sul percorso esecutivo invalidare solo la variante errata e ripianificare se la sorgente basta. Una stima non può sostituire la verifica finale.
5. Mostrare insieme tutte le violazioni con intervalli richiesti e disponibili, lingua, scena e identificatore. Un file sostituito invalida il certificato. Separare errore di rete da insufficienza accertata. Non correggere silenziosamente il taglio.

## Accettazione
Sorgente 14 s, taglio [1,14) e derivato 13 s valido. Derivato 12 s insufficiente. Ripetere con traccia audio corta, video muto, due lingue, due tagli della stessa clip e cache calda. Nessun avvio TTS o GPU per input già impossibile. Una sola misura per contenuto identico e nessuna falsa approvazione per derivati assenti.
