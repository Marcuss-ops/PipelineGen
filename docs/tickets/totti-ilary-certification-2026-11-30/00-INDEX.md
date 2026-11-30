# Totti & Ilary: prima tappa della certificazione

**Data:** 2026-11-30  
**Ambito:** testo intro leggero e controllo statico dei requisiti intro EN/ES, sottotitoli localizzati e zero-overlay.

| Ticket | Priorità | Stato | Problema |
| --- | --- | --- | --- |
| [01 — Verifica fallback caption sorgente](01-SUBTITLE-SOURCE-FALLBACK-STRICTNESS.md) | P0 per la certificazione EN/ES | CLOSED — falso positivo sul runtime | Il helper di display caption ammette fallback; la traccia temporizzata usata dal burn-in rifiuta già il fallback sorgente se manca la lingua richiesta. |
| [02 — Sottotitoli intro senza display text](02-INTRO-SUBTITLES-WITHOUT-DISPLAY-TEXT.md) | P0 bloccante | FIX LOCALE APPLICATO — deploy e live test in corso | Il burn-in delle clip intro protette veniva saltato se mancava `display_text`, anche con subtitles attivi. |

## Esito degli altri controlli iniziali

- **Zero overlay:** nessun problema confermato in questa verifica. `TestDisabledOverlaysSkipLocalOverlayRender` copre il piano vuoto e il solo background, e richiede che il job prosegua senza inviare un render vuoto. `TestRunner_ExtractEntitiesDisabledLeavesResultWithoutEntities` copre il completamento senza estrazione o aggregato di entità. Non viene aperto un ticket duplicato.
- **Audio originale, ordine delle clip e sottotitoli effettivamente impressi:** non certificati dal controllo statico svolto qui; restano criteri da verificare sui due job EN ed ES e sui rispettivi video.
- **Generazione Gemma nella lingua richiesta:** non ancora verificata; è una fase successiva.

## Stato certificazione live

- Job 001 EN inviato: `job_1796072662418918382_77933e7c`. È `SUCCEEDED`, ma fallisce il criterio sottotitoli intro: nessuna delle due clip protette ha una localized render EN. Audio originale protetto nel piano; il testo breve generato non è accettato editorialmente perché introduce un dettaglio non presente nelle fonti fornite.
- Correzione locale per il burn delle intro senza display text applicata e testata; deploy e ripetizione dello stesso caso restano da completare.
- Non avviare il job ES finché la verifica EN non passa.
