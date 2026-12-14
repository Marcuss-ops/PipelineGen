# Copertura video insufficiente alla coda del final job

**Stato** — APERTO — riprodotto, origine dello scarto da misurare  
**Priorità** — P0

## Evidenza

Impronta r9–r13 fallisce al final job per due o tre frame mancanti. In r10 è `segment-0091`. R5 presenta un caso più grande, 650 frame richiesti da un asset con 67. Sono due controlli di copertura con ampiezze diverse. L’origine AAC dei 2–3 frame resta un’ipotesi da verificare.

Nota del 2026-12-14: il repository non contiene ancora il piano di r10 né i suoi asset, e `segment-0091` compare solo in questo ticket. Il compilatore quantizza già da confini cumulativi su una sola griglia (`final_job_compiled_plan.go`, `finalJobFramesCoveringUS`), e la copertura ammette al massimo il frame di hold finale (`FinalJobValidateVideoCoverage`). Senza gli estremi del piano fallito non è possibile stabilire se i 2–3 frame vengano dall’AAC o da un binding, e allargare la tolleranza senza la misura sarebbe un aumento cieco. La chiusura richiede il dump del piano di una run fallita.

## Correzione

1. Per una run fallita salvare gli estremi del piano canonico prima e dopo quantizzazione, FPS razionale, frame disponibili per l’asset, source-in/out, campioni riproducibili del mix e durata contenitore. Individuare il primo punto in cui audio e video divergono. Verificare separatamente l’identità e la finestra sorgente del caso 650/67.
2. Nel [compilatore della griglia](../../../internal/capabilities/scripts/finaljob/final_job_plan_source_range.go) quantizzare da confini cumulativi su una sola griglia. Calcolare la durata di consegna dalla timeline autoritativa e rispettare finestre immutabili dei binding.
3. Se resta davvero coda audio utile, allocare copertura verificata durante la pianificazione. Per materiale rigido, aggiungere una coda renderizzabile esplicita solo se il contratto la ammette. Se invece lo scarto è solo padding del codec, risolverlo con la durata riproducibile concordata fra produttore e Master. Evitare aumenti ciechi della tolleranza.
4. Validare binding e copertura prima dell’handoff e usare il piano risultante nel Master. Nel caso 650/67 restituire un errore del binding e correggere selezione o suddivisione del placement.

## Diagnostica aggiunta

Il compilatore ora include nell’errore di copertura i frame richiesti e disponibili, gli estremi sorgente, la durata misurata dell’asset e il frame rate razionale. Questo rende riproducibili i casi 2–3 frame e 650/67 quando si verifica un nuovo fallimento. Il dato aggiuntivo individua il confine da correggere e non modifica la tolleranza o il piano. `go test ./internal/capabilities/scripts/finaljob/... -count=1` e `make verify-agent` passano. La riproduzione live con il nuovo messaggio resta da eseguire.

## Prova di chiusura

Riprodurre 0, 1, 2 e 3 frame di residuo a 25 fps e a frame rate razionale, con sorgente esaurita e con margine. Includere stock vincolato, fixed clip e il caso 650/67. Controllare ordine e sincronizzazione di audio, video e overlay sul file consegnato. Vedi [ticket precedente sulla coda fuori griglia](../produzioni-20261206/27-final-job-coda-post-scena-non-allineata-alla-griglia-frame.md).
