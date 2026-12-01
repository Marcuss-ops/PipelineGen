# Scene stock-bound con corsia immagini contestuali disattivata

**Data:** 2026-12-01  
**Priorità:** P0 — il final job R20 rifiuta un piano senza immagini verificate  
**Stato:** FIX IN CODICE — rilancio R21 ancora da verificare

## Evidenza

R20 (`job_1796122686987110153_5c4ed21f`) è fallito al 70% in `COMPILING_AUDIO`: il final-job preflight ha trovato zero immagini verificate nel piano compilato, pur avendo immagini contestuali richieste. Tutte le cinque scene erano `stockBound`.

Quattro gate del percorso stock controllavano solo `entity_images.enabled && scope=per_scene`. Disattivare la corsia di ritratti per evitare il falso match `Ilary` → Hillary Clinton faceva quindi marcare `internet_images` come `BYPASSED`, scartando anche le query contestuali esplicite.

## Correzione

- Il gate stock-bound considera ora entrambe le richieste: ritratti per-scena oppure categoria overlay immagini esplicitamente abilitata, mantenendo attivo il provider Internet Images e rispettando `image_search_mode=disabled`.
- Lo stesso helper è usato da materializzazione, ricerca provider, risoluzione segmenti ed esecuzione scene.
- Regressione aggiunta per scene stock-bound con `entity_images.enabled=false`, `explicit_only` e `overlay_categories.images=enabled`; verifica anche che `image_search_mode=disabled` chiuda tutte le corsie.

R21 deve confermare il comportamento live e il conteggio/render delle immagini contestuali.
