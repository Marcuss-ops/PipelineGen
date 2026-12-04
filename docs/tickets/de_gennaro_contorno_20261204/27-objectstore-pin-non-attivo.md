# Objectstore: pin dei font non attivo sull'immagine in esecuzione

**Status:** MITIGATED + SELF-HEAL IN CODE — pin ancora da attivare con l'immagine nuova
**Priority:** P1
**Area:** Objectstore / retention / font condivisi
**Observed:** 2026-12-04
**Jobs:** `job_1796391794104846730_20de698b`, `job_1796392455690714702_94be8029`

## Errore

Il job v2b falliva ogni render localizzato con:

```text
workspace: resolve 29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031:
object not found
```

Lo SHA è `assets/fonts/Inter.ttf`; erano assenti anche `Inter-Bold.ttf` e gli
altri font canonici.

## Causa

L'oggetto è stato ripristinato nel CAS, ma il container `docker-objectstore-1`
esegue un'immagine creata il **2026-12-02 20:06**, precedente al supporto
`OBJECTSTORE_PINNED_KEYS`. Il log di avvio non riporta `pinned=N`; il pin
aggiunto a `/etc/pipelinegen/objectstore.env` è quindi ignorato dal binario
vecchio. Il volume è a 8.1 GiB contro `OBJECTSTORE_MAX_BYTES=8GiB`, quindi la
retention LRU continua a lavorare senza la protezione dei font.

Il sorgente attuale richiede inoltre `OBJECTSTORE_REFERENCED` quando
`MAX_AGE`/`MAX_BYTES` sono impostati; in produzione manca sia la variabile sia
l'export del ledger (`renderinggen-artifact-keys` non è installato). Un semplice
rebuild dell'immagine senza questa configurazione farebbe fallire l'avvio.

## Mitigazione applicata

- Ripristinati via `PUT` autenticato e verificati con `/verify`:
  `Inter.ttf`, `Inter-Bold.ttf`, `Poppins-Bold.ttf`, `DejaVuSans.ttf`,
  `PlayfairDisplay-Italic.ttf`, `Bricolage-Grotesque.ttf`, `Oswald.ttf`,
  `AbrilFatface-Regular.ttf`.
- Aggiunto `OBJECTSTORE_PINNED_KEYS` con gli SHA Inter/Inter-Bold al file di
  ambiente; sarà effettivo solo con l'immagine nuova.
- Il job v2d non mostra più `object not found`.

## Deploy richiesto

Scegliere una delle due strade, dopo la consegna del job v2d:

1. **Rollback retention (immediato):** rimuovere `OBJECTSTORE_MAX_AGE` e
   `OBJECTSTORE_MAX_BYTES` da `/etc/pipelinegen/objectstore.env` e ricreare il
   container. Il comportamento torna keep-forever, coerente con il vecchio
   binario e senza rischio di cancellare i font. Il volume ha 103 GiB liberi.
2. **Immagine nuova (completa):** ricostruire `objectstore`, installare
   `renderinggen-artifact-keys.timer` + wrapper, esportare il ledger in un file
   montato nel container e impostare `OBJECTSTORE_REFERENCED`; solo allora il
   pin e la retention referenced sono realmente attivi.

Nessun riavvio dell'objectstore è stato fatto durante il job v2d.

## Mitigazione runtime applicata (2026-12-04 14:26)

Non essendo disponibile `sudo` senza password, `/etc/pipelinegen/objectstore.env`
non è stato modificato. Il container è stato ricreato con un override compose
temporaneo (`/tmp/objectstore-no-retention.yaml`) che imposta a vuoto
`OBJECTSTORE_MAX_AGE` e `OBJECTSTORE_MAX_BYTES`. Il log di avvio riporta
`retention: disabled`; `/health` risponde 200 e il volume è preservato.

Questa mitigazione vale finché il container non viene ricreato senza l'override.
Il rollback persistente richiede root su `/etc/pipelinegen/objectstore.env`
(commentare le due variabili) oppure il deploy dell'immagine nuova con
`OBJECTSTORE_REFERENCED`. Il pin `OBJECTSTORE_PINNED_KEYS` resta ignorato
dall'immagine vecchia.
