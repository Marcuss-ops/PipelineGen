# BrainRust: riallineare la fixture di entità italiane

**Priorità:** P2  
**Stato:** APERTO — test preesistente rosso su HEAD fad6eb6d8  
**Area:** semantic-engine prepare_entities, entity typing e fixture MVP

## Riproduzione

```bash
VISUALNER_MODEL_DIR="$PWD/.tmp/udpipe-models" \
  cargo test --locked -p semantic-engine --test mvp_semantic_contract \
  apostrophe_variants_keep_source_offsets_and_canonicalize_elided_articles \
  -- --exact --nocapture
```

Il test usa il testo «...dall'Italia...». Con GLiNER non installato, il modello
restituisce una span WORK larga «un comunicato congiunto dall'Italia» e non
una mention Italia; il test fallisce prima su questa aspettativa. Con
GLiNER2.5 abilitato mediante BRAINRUST_NER_MODEL=gliner25 e
ORT_DYLIB_PATH, GLiNER restituisce ancora la span WORK e classifica ANSA come
ORG, mentre il test esige MEDIA_OUTLET. Anche in questa modalità non esiste
una span Italia separata.

## Soluzione completa richiesta

1. Decidere e documentare il contratto per ANSA: se MEDIA_OUTLET è un tipo
   pubblico distinto, il normalizzatore deve conservarlo anche quando GLiNER
   produce ORG; se è stato deprecato, aggiornare fixture e consumer in modo
   coerente, senza indebolire i controlli sugli offset.
2. Aggiungere una fase deterministica che recuperi una mention di luogo
   esattamente groundata dentro una span WORK, solo per nomi del gazetteer
   italiano e per un contesto grammaticale di luogo/preposizione articolata.
   La span risultante deve essere solo Italia, con byte offset calcolati sul
   testo sorgente, senza sovrapporre o cancellare l'identità della WORK.
3. Inserire la mention prima di prepare_entities/IdentityLookup, rispettare
   il safety cap e deduplicare per span/tipo. Non sintetizzare nomi non presenti
   nel testo e non promuovere ogni parola maiuscola a luogo.
4. Testare separatamente apostrofo ASCII e tipografico, dall'Italia e
   dall’Italia, offset UTF-8, ANSA sia isolata sia in paragrafo, e nessuna
   regressione sui tipi WORK/ORG/MEDIA_OUTLET.
5. Rieseguire con e senza GLiNER e con il modello UDPipe italiano; il contratto
   di superfici/offset deve rimanere identico fra modalità NER.

## Evidenza raccolta il 2026-12-14

- Fallback NER: la suite completa si interrompe qui; nessun'altra fixture è
  stata modificata per nascondere il fallimento.
- GLiNER2.5 pinned: il test isolato riproduce un secondo mismatch (ORG rispetto
  a MEDIA_OUTLET) e conferma che non è solo una mancanza di modelli.
- Nessun codice di produzione è stato alterato per questo ticket: non appartiene
  alla wave prestazionale e richiede una scelta di contratto di dominio.
