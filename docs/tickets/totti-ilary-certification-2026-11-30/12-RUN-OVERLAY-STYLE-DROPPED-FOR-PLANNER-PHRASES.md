# Lo stile run-level viene scartato sulle phrase family pianificate

**Data:** 2026-12-01  
**Priorità:** P1 — gli override visuali dichiarati possono non arrivare al renderer  
**Stato:** FIX DEPLOYATO — package test verdi

## Sintomo e prove

Nel piano r9 le 64 `text_phrase` hanno `phrase_family` già impostata dal planner e stile nero. Il ramo di finalizzazione applica il run style soltanto se `plannerPhraseFamilyLocked(item.Params)` è falso.

## Causa

`internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go` salta l’intero `runStyle` quando la phrase family è locked. La protezione necessaria per mantenere font e dimensione scelti dal planner finisce per scartare anche colore, glow, stroke, shadow e card background.

## Impatto

Un payload può dichiarare `overlay_style` e sembrare valido, ma gli override di contrasto non raggiungono le frasi pianificate. Un retry basato solo su `overlay_style` rischia di riprodurre il difetto senza segnalarlo.

## Correzione richiesta

Quando la phrase family è locked, preservare soltanto `font_family` e `font_size_px` del planner e applicare gli altri campi visuali consentiti dello stile run-level. Aggiungere copertura per entrambe le classi di campi e verificare lo stile risultante nel piano finale.

## Chiusura

Un payload con colore/glow/card background deve produrre quei valori in ogni phrase item con `phrase_family`, senza alterare la famiglia o la dimensione tipografica pianificata.

## Risoluzione

PipelineGen ora filtra dal run style soltanto `font_family` e `font_size_px` (anche nelle chiavi annidate) per le phrase family bloccate, applicando gli altri override. Aggiunti test per phrase e entity card solo testo. `go test ./internal/capabilities/scripts/... -count=1` è passato e il nuovo binario è attivo.
