# Totti e Noemi — criteri di completamento

Aggiornamento: 2026-12-30. Stato aggiornato man mano che ogni criterio viene verificato.

## Preparazione

- [x] Scrivere il voiceover verbatim e rimuovere le istruzioni editoriali che sarebbero lette dal TTS.
- [x] Selezionare 34 clip, verificare il preflight, il budget audio e la durata richiesta.
- [x] Normalizzare il background fornito in un plate video di 15 secondi, 1920×1080, 30 fps, senza audio.
- [x] Caricare il plate normalizzato e indicizzare il pool stock specifico del progetto.
- [x] Aggiungere e registrare l'alias editoriale `drive-background-gossip-totti`.
- [x] Configurare catena cumulativa, date e numeri typewriter, SFX per frasi/immagini/entità, font unico, immagini/entità, e disattivare bullet e chart.
- [x] Compilare il server dal commit dell'alias e passare i controlli pre-commit build/vet.
- [x] Inviare il render di verifica senza quote overlay; job `job_1798652604661801738_48b8a9e2`.
- [x] Chiudere il vecchio job QA rimasto in retry: annullato via API e verificato `CANCELLED` (errore preesistente `REMOTE_JOB_STALE`).

## Verifica e rilascio

- [x] Renderizzare tutte le 34 clip di verifica e controllare gli overlay: 34/34 completate, 0 fallite; output render durevole confermato. Il wrapper resta RUNNING sulla finalizzazione remota.
- [x] Deployare il commit dell’alias; build server/tool, restart recuperabile, `/health`, `/ready` e identità binario verificati. Runtime al commit `7728f5971`.
- [x] Controllare `/health` (200), `/ready` (200) e identità runtime/binario (`MATCH`).
- [x] Rigenerare e preflightare il payload finale: 34 clip, background Drive, catene cumulative, SFX, typewriter, font unico, entity images required, bullet/chart disattivati.
- [x] Tracciare il fallimento pre-TTS: le portrait con identità contenuto arrivavano in `SegmentAssets.Candidates`, ma il gate contava soltanto `SecondaryImages` e `GeneratedImages`; il catalogo inoltre non impostava `Purpose=portrait` sulle righe reidratate.
- [x] Correggere il gate per contare le portrait pronte anche in `Candidates` e assegnare `Purpose=portrait` alle candidate PERSON verificate e reidratate dal catalogo.
- [x] Aggiungere test mirati per portrait nel candidate pool e per tag portrait dopo la selezione; `go test ./internal/capabilities/scripts/runner ./internal/capabilities/scripts/vidrush` passa.
- [x] Deployare il fix `bffaeae20`; build clean-tree, SHA live coincidente, `/health` OK e preflight con `VELOX_REQUIRED_FIX` superato.
- [x] Inviare un nuovo render; il gate immagini è passato e il run ha completato 28/28 voiceover.
- [x] Tracciare il blocco successivo in compilazione: `story-23` produceva due foglie mixed-chain sullo stesso intervallo `[1281007,1286008)`.
- [x] Mantenere il testo verbatim e disattivare solo la categoria `numbers` in `story-23`; date/numeri, typewriter e catene restano attivi nelle altre scene.
- [x] Rigenerare il payload: 27 scene narrative, 34 clip uniche, 2275 parole; verificato il solo override locale per `story-23`.
- [ ] Eseguire preflight del payload aggiornato e inviare un nuovo job finale.
- [ ] Recuperare i nomi delle sei persone normalizzate dal run fallito. L’API e il record persistito espongono i conteggi (15 annotazioni PERSON, 6 nomi normalizzati), ma non serializzano la mappa delle annotazioni; i log conservati mostrano solo Totti, Ilary Blasi e Noemi Bocchi. Non aggiungere nomi non verificati alla review.
- [ ] Seguire il nuovo job fino allo stato terminale.
- [ ] Verificare il file finale pubblicato nella cartella Drive e controllare durata, audio, immagini/entity, overlay e assenza di sovrapposizioni.

## Esito

- Render di verifica: 34/34 clip completate, 0 fallite; vecchio job QA annullato dopo `REMOTE_JOB_STALE`. Il job finale precedente è fallito prima del TTS per `REQUIRED_ENTITY_IMAGES_MISSING_ASSET`; il primo run corretto ha superato il gate immagini e completato 28/28 voiceover, poi è fallito alla seal overlay per doppia foglia in story-23. Il payload aggiornato evita il conflitto solo in quella scena mantenendo verbatim il testo.
- Background Drive originale: `1n4ARj8yw1xTie201EQJq4w3TFTTLm54u`.
- Plate normalizzato caricato: `1rO3UujLrnRUIEF8JdjI8Xm4BRYYGvBl6`.
- Job di verifica: `job_1798652604661801738_48b8a9e2`.
- Commit registrazione background: `c1f58203e`.
