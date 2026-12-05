# [P2] `legacyTaxonomy` accetta `filename` e lo scarta (`_ = filename`)

**Priorità:** P2
**Stato:** CLOSED (2026-12-05)
**Area:** 1 — codice morto e disallineato (argomenti accettati e mai letti)
**Owner suggerito:** `internal/platform/sqlite/mediaregistry`
**Rischio regressione:** Basso

## Evidenze

- `internal/platform/sqlite/mediaregistry/canonical_identity.go:298` — la query seleziona quattro colonne:

  ```sql
  SELECT id, source, media_type, filename
  ```

- `:310-318` — scansione in `legacyRow{id, source, mediaType, filename string}`, con `filename` popolato da `sql.NullString`.
- `:326-327` — `legacyTaxonomy(id, source, mediaType, filename)`.
- `:351` — firma `func legacyTaxonomy(id, source, mediaType, filename string) (capregistry.AssetTaxonomy, string, bool)`.
- `:403` — unica menzione del parametro nel corpo: `_ = filename`.

## Perché è un problema architetturale

Il parametro esiste nel contratto, viene letto dal database e trasportato, ma **non partecipa ad alcuna decisione**. Questo produce tre effetti:

1. **Costo inutile**: una colonna in più in una SELECT di backfill su `media_assets` (tabella grande) per un valore che non viene usato.
2. **Ambiguità di ownership**: la firma suggerisce che il `filename` sia un input della classificazione (e in effetti in passato lo era, visto il commento "legacy source values"). Un futuro lettore può "ripristinare" una logica basata sul filename credendo che sia prevista.
3. **`_ = filename`** maschera il problema: senza di esso il compilatore segnalerebbe il parametro inutilizzato.

## Fatto duplicato / owner

- Il fatto "come classificare una riga legacy" è già posseduto da `capregistry.ResolveTaxonomy` (il commento in `:346-350` lo dichiara esplicitamente: "The resolver owns every derivation + validation — no taxonomy decision is made here"). Il `filename` è un residuo di una versione precedente della regola.
- **Owner canonico raccomandato:** `internal/capabilities/mediaregistry` (taxonomy) per la decisione; la SELECT di backfill deve leggere solo le colonne usate.

## Intervento consigliato

1. Rimuovere `filename` dalla firma e dalla SELECT (o usarlo davvero, se esiste una regola legacy documentata).
2. Se il filename serve a distinguere casi legacy non coperti da `source`/`mediaType`, aggiungere il caso con un test che lo dimostri — non lasciare il parametro inerte.
3. Rimuovere la variabile `filename` da `legacyRow` e dalla scansione.

## Cosa eliminare dopo la migrazione

- La colonna `filename` nella SELECT di `canonical_identity.go:298`.
- Il campo `filename` di `legacyRow` (`:310`) e l'assegnazione in `:318`.
- `_ = filename` (`:403`).

## Verifica

```text
go test ./internal/platform/sqlite/mediaregistry/ -count=1
go vet ./internal/platform/sqlite/mediaregistry/
```
Nota: il backfill è un percorso di migrazione; verificare che la rimozione della colonna non cambi il piano di query (nessun indice dipende da `filename`).

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** `filename` rimosso dal `SELECT`, dalla struct di scan e dalla firma `legacyTaxonomy` (`_ = filename` eliminato); il test che lo passava è aggiornato.

**Verifica eseguita.**

```text
go test ./internal/platform/sqlite/mediaregistry/... -count=1   → ok
```
