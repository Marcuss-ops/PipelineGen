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
- [ ] Recuperare i nomi delle sei persone normalizzate dal run fallito. L’API e il record persistito espongono i conteggi (15 annotazioni PERSON, 6 nomi normalizzati), ma non serializzano la mappa delle annotazioni; i log conservati mostrano solo Totti, Ilary Blasi e Noemi Bocchi. Non aggiungere nomi non verificati alla review.
- [ ] Commit, build e deploy del fix del gate.
- [ ] Eseguire il preflight richiesto e inviare un nuovo job finale con `payload-v3.json`.
- [ ] Seguire il job finale `job_1798656621070380152_de3bf0b0` fino allo stato terminale.
- [ ] Verificare il file finale pubblicato nella cartella Drive e controllare durata, audio, immagini/entity, overlay e assenza di sovrapposizioni.

## Esito

- Render di verifica: 34/34 clip completate, 0 fallite; vecchio job QA annullato dopo errore `REMOTE_JOB_STALE`. Build/deploy corrente precedente al fix: `7728f5971`, health/ready e SHA verificati. Il job finale `job_1798656621070380152_de3bf0b0` è terminato `FAILED` prima del TTS con `REQUIRED_ENTITY_IMAGES_MISSING_ASSET`; il nuovo job attende deploy del fix.
- Background Drive originale: `1n4ARj8yw1xTie201EQJq4w3TFTTLm54u`.
- Plate normalizzato caricato: `1rO3UujLrnRUIEF8JdjI8Xm4BRYYGvBl6`.
- Job di verifica: `job_1798652604661801738_48b8a9e2`.
- Commit registrazione background: `c1f58203e`.
