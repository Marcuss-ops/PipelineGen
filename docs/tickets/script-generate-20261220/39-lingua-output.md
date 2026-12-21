# SG-39 · P1 · Una lingua esplicita per ogni output

Audit del 21 dicembre 2026 · Proposta aperta

Su 77 [BuildPlan e renderLanguage](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/runner/subtitles/subtitles.go#L65) e [FinalJobRenderLanguage](https://github.com/Marcuss-ops/PipelineGen/blob/fe8e78138edc152eb7a069bb88a61ea390cc53f0/internal/capabilities/scripts/finaljob/final_job_clip_assets.go#L14) ripetono la preferenza tra target, sorgente e render presenti. Il primo, quando manca la scelta e manca la sorgente, può prendere il primo testo utile iterando su scene.Text. Con più lingue l'ordine della mappa Go non garantisce una scelta stabile. La presenza di una riga di render da sola non certifica la copertura.

## Modifica

1. Estrarre nel dominio scripts una funzione pura ResolveOutputLanguage che riceva il target dell'output, la sorgente e i candidati. Normalizzare spazi e maiuscole con la stessa regola prima di contare le lingue distinte. Conservare il codice originale per la visualizzazione.
2. Congelare sul piano un risultato con lingua e motivo. Un target esplicito resta valido anche prima dei render. Con più output risolvere ciascun target separatamente. Per i job solo sorgente usare la sorgente. In assenza di entrambi accettare un unico candidato inequivocabile, altrimenti restituire un errore con i candidati ordinati. Nessun fallback casuale.
3. Passare la decisione a BuildPlan, al selettore finale e al preflight SG-26. Separare la selezione dalla verifica di testi e clip certificate per ogni posizione. Se manca il materiale richiesto indicare lingua, scena e posizione prima del submit. Consentire le scene esplicitamente prive di testo.
4. Registrare lingua e versione della regola nel checkpoint. Per i piani precedenti riusare la lingua documentata oppure rivalidare senza riscrivere il piano in corso.

## Collaudo e rilascio

Confrontare prima le due selezioni in sola lettura. Provare target IT con render EN, IT senza render ancora prodotto, testo IT ed EN senza target né sorgente, righe non certificate e varianti di maiuscole. Permutare ordine di scene e mappe. Stesso output deve dare stessa lingua o stesso errore. Eliminare le due implementazioni dopo la parità sui casi validi. In caso di regressione sospendere i piani ambigui e conservare quelli già risolti. Non attribuire a questa regola i problemi di a capo dei sottotitoli.
