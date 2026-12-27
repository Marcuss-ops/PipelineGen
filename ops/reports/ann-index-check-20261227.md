# Verifica ANN index — clip 2026-12-27

## Risultato
- **82 clip totali** elaborate oggi: 21 Jake Paul, 51 Jake Paul legal, 10 GPA gossip.
- **82/82** con `index_state = INDEXED` su `pipelinegen_media`.
- **82/82** con embedding testo **768d** `intfloat/multilingual-e5-base` in `media_embeddings`.
- **0** asset mancanti, **0** embedding mancanti.
- Indice HNSW presente: `idx_media_embeddings_text_hnsw` (`vector_cosine_ops`).
- Test HNSW sulle 10 clip gossip: **10/10 top-1 con similarità 1.0000**.
- `clips_verify --drive` già verde: upload, indice, Drive e inventory 0 issue.

## Nota
La ricerca ANN testuale via CLI con query generiche non restituisce sempre tutte le clip nei primi risultati; la ricerca ibrida le trova e il test diretto HNSW conferma che i vettori sono correttamente indicizzati. È un tema di ranking/query embedding, non di indicizzazione.
