# R11 non include immagini e mappe; densità frasi superiore alla richiesta editoriale

**Data:** 2026-12-01  
**Priorità:** P1 — revisione editoriale del master  
**Stato:** FIX VISIVO VERIFICATO SU R13; limite frasi in R14

## Sintomo

Nel master R11 l’utente non vede immagini contestuali né mappe e considera eccessivo il numero di frasi sovrapposte. Chiede molte più immagini e al massimo quattro frasi per scena: due lunghe e due corte.

## Causa

Il payload R11 imposta `media_plan.mode=disabled`, `provider_policy.internet_images=disabled`, `planner.max_images_per_scene=0`, `max_image_overlays` assente (limite predefinito) e disabilita le categorie `images` e `maps`. Il campo `source.type=clips` inoltre attiva il percorso clip-only: il contratto del final job non materializza overlay immagini per scene clip-only. Le mappe erano quindi escluse dalla configurazione prima che potessero essere pianificate.

Il payload forniva fino a dodici frasi esplicite per scena e concedeva un budget globale di 100 (`max_phrase_overlays`), producendo 14–16 overlay complessivi per scena. Non esiste un limite separato per famiglia frase nel payload: la riduzione deve partire da quattro candidati espliciti per scena e da un tetto di 20 nel run.

## Correzione visiva verificata su R13

- R13 usa scene narrative `source.type=text` e una clip intro nello slot manuale `media_plan.intro`.
- Il piano ha ammesso e renderizzato 12 immagini contestuali e 8 ritratti (20 immagini totali).
- Una mappa ha superato il renderer nativo ed è nel piano finale, nella scena 05.
- Il footage Totti/Ilary di base, lo sfondo avorio e `tts_rate=0%` sono stati mantenuti.

La correzione del numero di frasi è separata nel ticket 20.

## Verifica richiesta

In R14 controllare immagini e mappe nella timeline e nei frame; il controllo del limite frasi è separato nel ticket 20.

Se le mappe falliscono, registrare il punto preciso (estrazione, geocoding, copertura, renderer o lowering) e aprire un ticket tecnico distinto prima di modificare il binario.
