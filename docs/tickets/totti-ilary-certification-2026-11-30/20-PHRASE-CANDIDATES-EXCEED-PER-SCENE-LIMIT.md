# L’estrazione automatica supera il budget editoriale delle frasi

**Data:** 2026-12-01  
**Priorità:** P1 — master non conforme al brief editoriale  
**Stato:** FIX STRUTTURALE APPLICATO — certificazione R15 pendente

## Sintomo

Nel piano R13 risultano 22 `text_phrase`: scena 01 = 6, scena 02 = 4, scena 03 = 6, scena 04 = 4, scena 05 = 2. Il brief richiede al massimo quattro frasi per scena, due lunghe e due corte.

## Causa

Il payload forniva quattro hint per scena, ma includeva anche `important_phrases` nell’estrazione semantica con un limite di quattro. BrainRust ha aggiunto candidati automatici a quelli richiesti esplicitamente. `max_phrase_overlays=20` è un tetto complessivo di run, non un tetto per scena; non applica da solo la distribuzione 4×5.

## Perché R14 non ha chiuso il problema

- Il payload R14 disattivava la nuova estrazione automatica delle frasi, ma BrainRust ammetteva candidati automatici residui senza un tetto per scena.
- Il recovery Go confrontava il numero di testi unici, non il numero degli overlay. La stessa frase in due scene occupava due item ma una sola chiave nel contatore.
- Il recovery assegnava sempre `short_phrase`, anche a testo lungo.

## Fix strutturale

- BrainRust riceve ora `max_phrases_per_scene`, `max_short_phrases_per_scene` e `max_long_phrases_per_scene` e li applica durante l’admission, registrando le esclusioni come `phrase_per_scene`.
- PipelineGen inoltra i tre limiti e applica gli stessi tetti sul piano compilato prima del recovery.
- Il recovery conta gli item per scena (incluse le frasi nei segmenti chain), tratta i duplicati cross-scena come item separati e assegna la lane dal conteggio parole.
- La policy è configurabile: R15 richiede massimo 4 per scena, con massimo 2 short (1–5 parole) e 2 long (6+ parole).

## Verifica

Contare i `text_phrase` nel piano sealed per scena e controllare `params.phrase_family`: nessuna scena può superare quattro elementi e il target è due `short_phrase` più due `long_phrase` per scena. R14 non è conforme (21 item); il ticket si chiude solo quando il piano R15 e il video verificato rispettano i cap. Immagini, entity image e mappe restano categorie distinte.
