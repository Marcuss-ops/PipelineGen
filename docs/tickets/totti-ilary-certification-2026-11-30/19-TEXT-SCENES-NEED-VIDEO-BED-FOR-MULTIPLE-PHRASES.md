# Scene narrative senza video di base rifiuta più frasi nel final job

**Data:** 2026-12-01  
**Priorità:** P1 — blocca la consegna del master R12  
**Stato:** CHIUSO SU R13 — clip certificate come stock bed

## Sintomo

Il job R12 `job_1796112781513298762_9d0d2059` ha generato testo e voiceover per tutte le cinque scene e ha eseguito il renderer nativo delle mappe con esito positivo. È fallito in `PUBLISHING_DOCUMENTS` con `final_job phrase-only scene "scene-01" has multiple rendered phrase visuals`.

## Causa

Per usare overlay immagini e mappe R12 converte correttamente la sorgente in `type=text`, ma non associa un video di base alle scene narrative. Il final-job builder entra quindi nel fallback “phrase-only”, che tratta la prima frase come video dell’intera scena e richiede esattamente un elemento frase. Il contratto non supporta più frasi distinte in una scena senza video di base. Il limite di quattro frasi non è la causa: manca il footage su cui comporre frasi, immagini e mappe.

## Correzione verificata

R13 associa a ogni segmento un clip Totti/Ilary verificato tramite `output.stock_bindings`, con `media_mode=stock_only` e sorgente narrativa `text`. Tutti e cinque i binding si sono risolti come asset Drive certificati. Il final job remoto `job_9f3f025c908940a4` è `SUCCEEDED`, con 43 render overlay e 167 segmenti stock-bound. L’intro è mantenuta nello slot manuale `media_plan.intro`; il blocco protetto `intro` non è duplicato.

## Verifica

R13 ha superato preflight, final job e rendering remoto. La pubblicazione Drive e la revisione editoriale completa si verificano sul master R14.
