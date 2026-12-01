# Colore tipografico predefinito incompatibile con canvas scuro

**Data:** 2026-12-01  
**Priorità:** P0 qualità visiva  
**Stato:** MITIGATO E VERIFICATO SU R11; contrasto automatico resta follow-up

## Sintomo e prove

Il piano r9 assegna alle frasi editoriali testo `#000000` e alone `#FFFFFF`. Nei frame overlay il fondo è nero, quindi il testo si distingue soltanto per il bordo sfumato e risulta quasi illeggibile.

## Causa

La presentazione BrainRust seleziona una tipografia nera Playfair per le phrase family, coerente con plate chiari. Il sistema non adatta automaticamente questo preset quando il canvas overlay è scuro.

## Impatto

Gli overlay risultano contabilizzati ma non leggibili. La sola presenza degli item nel render plan non soddisfa il requisito editoriale.

## Mitigazione r10

Usare un canvas avorio esplicito per le finestre overlay e una famiglia motion moderna che non richiami i trattamenti documentary con marker. Verificare i frame prima di promuovere il file.

## Correzione strutturale proposta

Definire e validare una combinazione contrastata tra background e testo; evitare default impliciti nero-su-nero e includere un controllo di contrasto nella revisione del piano/render.

## Chiusura

Ispezionare più overlay per ciascuna scena e confermare leggibilità a risoluzione finale.

## Esito R11

Il testo nero del planner è composto su canvas avorio. I frame campionati in tutte le cinque scene mostrano testo leggibile e nessun caso nero su nero. La selezione automatica di una combinazione contrastata per ogni background resta un follow-up strutturale.
