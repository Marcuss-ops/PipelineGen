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
- [x] Verificare che la sovrapposizione si ripeteva anche in `story-08` con l’override solo locale: il problema è la card numerica ridondante dentro mixed-chain, non la scena 23.
- [x] Aggiungere la deduplicazione dei numeri ripetuti in una data card dentro mixed-chain; quando rimane una sola card, convertirla in overlay standalone valido. Test `go test ./internal/capabilities/scripts/overlayplan` verde.
- [x] Mantenere il testo verbatim e le categorie attive. L’override locale `story-23/numbers=disabled` resta una protezione circoscritta; la deduplicazione generale copre il caso osservato in `story-08`.
- [x] Rigenerare il payload: 27 scene narrative, 34 clip uniche, 2275 parole; verificato il solo override locale per `story-23`.
- [x] Completare commit/build/deploy dei fix di catena cumulativa e deduplicazione numerica; il runtime finale risponde con health OK sul commit `5088efddd`.
- [x] Eseguire il preflight del payload finale: 34 clip, final job attivo, delivery Drive richiesta.
- [x] Verificare che il gate entità immagini passa nel run finale; non servono import manuali né nomi non verificati per superare il gate.
- [x] Inviare il nuovo job finale `job_1798666166041588743_937f9b5f` con chiave `totti-noemi-final-no-random-glow-20261230`.
- [ ] Seguire il job fino allo stato terminale. Al momento: voiceover completati, 34/34 overlay render pronti senza fallimenti, `COMPILING_AUDIO` ancora in corso.
- [ ] Verificare il file finale pubblicato nella cartella Drive e controllare durata, audio, immagini/entity, overlay e assenza di sovrapposizioni.

## Esito

- Render di verifica: 34/34 clip completate, 0 fallite; vecchio job QA annullato dopo `REMOTE_JOB_STALE`. Il job finale precedente è fallito prima del TTS per `REQUIRED_ENTITY_IMAGES_MISSING_ASSET`; i due run successivi hanno superato il gate immagini e completato 28/28 voiceover, ma entrambi hanno rilevato doppie card numeriche identiche nella stessa mixed-chain (`story-23`, poi `story-08`). Il fix generico elimina la card anno ridondante e mantiene la data estesa.
- Background Drive originale: `1n4ARj8yw1xTie201EQJq4w3TFTTLm54u`.
- Plate normalizzato caricato: `1rO3UujLrnRUIEF8JdjI8Xm4BRYYGvBl6`.
- Job di verifica: `job_1798652604661801738_48b8a9e2`.
- Commit registrazione background: `c1f58203e`.
