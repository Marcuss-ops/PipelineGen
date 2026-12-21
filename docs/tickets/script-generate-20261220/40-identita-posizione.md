# SG-40 · P0 · Stessa posizione per sottotitoli, recupero e montaggio

Audit del 21 dicembre 2026 · Proposta aperta

Su 77 [BuildPlan](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/runner/subtitles/subtitles.go#L97) scorre le unità ma [il port dei sottotitoli](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/final_job_subtitles.go#L31) cerca solo scena, clip e lingua. Anche la costruzione dell'input a riga 57 non esplicita indice e finestra. [RenderIdentityKey](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/renderunits/render_expectations.go#L57) ha la stessa granularità in deduplicazione e rimozione dei fallimenti. [Il selettore finale per posizione](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/finaljob/final_job_clip_assets.go#L108) invece distingue indice e intervallo. Questo completa SG-21 sul versante dei lettori.

## Riproduzione minima

Stessa scena IT, stessa clip C, posizione 0 da 0 a 2 s e posizione 1 da 2 a 4 s. Certificare solo la prima. La domanda attuale al port è identica due volte. Se risponde sì, entrambe vengono saltate. Se le due ricevute passano per DedupeLocalizedRenders, la seconda sostituisce la prima. Verificare i chiamanti effettivi prima di attribuire un incidente a tale helper.

## Modifica

1. Definire una chiave tipizzata con scena, lingua risolta, clip, indice stabile del piano, inizio e fine in microsecondi. Validare prima della conversione. [RenderUnitKeyWithWindow](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/renderunits/render_units.go#L659) prende millisecondi e non contiene lingua. Versionare il formato e convertire da ms una volta sola. Vietare troncamenti e finestre negative.
2. Trasportare la chiave attraverso Job, port, LocalizedRenderInput, ricevuta, fallimento e checkpoint. Richiamare il selettore esatto per lo skip. Dedupe e rimozione errori devono operare sulla stessa chiave. L'ordine resta quello del piano.
3. Separare il riuso dei byte dall'identità della posizione. Per riusare un render verificare sorgente, finestra, testo, font, stile, effetti e profilo. Due posizioni possono riferirsi allo stesso file certificato.
4. Leggere le ricevute legacy senza intervallo solo per sorgente intera e corrispondenza univoca. Rigenerare solo le unità ambigue. Confrontare prima in ombra gli skip vecchi e nuovi, mantenendo le ricevute precedenti per rollback.

## Accettazione

Il caso minimo pianifica solo la posizione 1. Dopo il completamento restano due ricevute e zero nuove richieste al riavvio. Ripetere con stesso intervallo e indice diverso, differenza di 1 µs, due lingue e fallimento della sola seconda posizione. Nessun successo della prima deve cancellarlo.
