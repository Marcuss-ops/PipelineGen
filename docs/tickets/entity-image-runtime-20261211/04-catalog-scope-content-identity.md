# 04 — Catalogo solo PERSON e byte che cambiano tra verdetto e materialization

**Data:** 2026-12-11
**Priorità:** P1 (limita la copertura e blocca 121 candidati su byte diversi)
**Area:** `migrations/sqlite/224_entity_image_catalog.sql`,
`internal/capabilities/images/entitycatalog/port.go`,
`internal/capabilities/scripts/vidrush/entity_image_catalog.go`,
`internal/capabilities/scripts/vidrush/processor_vidrush_materialization.go`,
`cmd/admin/internal/entityimages/import.go`
**Stato:** `DECISIONE REGISTRATA (2026-12-11) — migrazione 312 non eseguita`
**Evidenza:** schema `entity_image_catalog_entities` con
`CHECK (canonical_entity_id LIKE 'person:%')` e `CHECK (entity_type = 'PERSON')`
(`migrations/sqlite/224_entity_image_catalog.sql:11-15`); misura reale dell'11/12:
**122** candidati `unknown` su `content changed; materialization bytes differ
from verdict bytes`. Il preflight del payload 05 ha emesso
`IMAGES_ENTITY_ONLY_IN_MEDIA_MODE`: con `media_mode=stock_only` non vengono
acquisite immagini generiche di scena.

## 1. Due problemi distinti

### A. Il catalogo è PERSON-only per schema

```sql
CREATE TABLE entity_image_catalog_entities (
    canonical_entity_id TEXT PRIMARY KEY
        CHECK (canonical_entity_id LIKE 'person:%'),
    entity_type         TEXT NOT NULL DEFAULT 'PERSON'
        CHECK (entity_type = 'PERSON'),
    ...
);
```

Non è un limite del planner: `media_plan.extraction.entity_images.entity_types`
e `media_plan.extraction.include` sanno già esprimere `PERSON`, `ORG`, `PLACE`,
`WORK_OF_ART`, `BRAND`; è il catalogo che rifiuta tutto ciò che non è PERSON.
Su una storia di coppia di 36 minuti, anche funzionando, il catalogo può
recuperare solo persone: non Amici, Sanremo, Belve, Domenica In, Comignago.

### B. Il verdetto è legato ai byte, ma la materialization riscarica

Il catalogo lega `semantic_status` a `content_sha256` (vedi
`docs/operations/entity-image-pipeline-flow.md`, "State contract" e "Failure
rules"). Se tra la verifica e la materialization l'URL serve byte diversi:

- il verdetto riguarda pixel che non esistono più;
- il materialization non può dimostrare che i byte salvati sono quelli
  verificati;
- il candidato viene bloccato (correttamente) e resta inutilizzabile.

La riparazione non è "ignorare il mismatch": è eliminare la seconda lettura
dell'URL. Si verifica e si materializza **lo stesso** oggetto immutabile.

## 2. Decisione registrata l'11/12/2026

Il preflight del payload 05 ha emesso
`IMAGES_ENTITY_ONLY_IN_MEDIA_MODE`: con `media_mode=stock_only` il runner
**non acquisisce immagini generiche di scena**; solo le entity images di
`media_plan.extraction.entity_images` possono entrare nel video. La lane di
scena (`planner.max_images_per_scene`) non è quindi una copertura disponibile
in questa wave: è utile in `hybrid`, non in `stock_only`.

Decisione: **non eseguire la 312 adesso**. Il canary resta PERSON-only con
`max_per_entity: 5`; Belén, Stefano, Maria De Filippi, Mara Venier e Francesca
Fagnani possono già dare 15–20 ritratti. Se il canary chiude con
`entity_images.pipeline.bound < 10`, la 312 e il catalogo multi-tipo diventano
il passo successivo, con la procedura del §3. La migrazione è pronta ma non
applicata: nessun rischio di schema finché non serve.

Il limite resta reale: in `stock_only` un programma o un luogo senza una
persona associata non può avere un'immagine finché il catalogo è PERSON-only.
Per la storia di coppia la copertura persone è sufficiente; per un formato
centrato su programmi/luoghi la 312 è obbligatoria.

## 3. Se si decide di allargare il catalogo: migrazione completa

### 3.1 Nuova migrazione (numero successivo al 311)

File: `migrations/sqlite/312_entity_image_catalog_multi_type.sql`.

```sql
-- database: primary
-- foreign_keys: off
-- 312_entity_image_catalog_multi_type.sql
--
-- Rimuove il vincolo PERSON-only dal catalogo entità. La tabella viene
-- ricostruita con la procedura a 12 passi perché SQLite non supporta
-- DROP CONSTRAINT. I riferimenti dei figli restano su
-- entity_image_catalog_entities (il nome non cambia).

BEGIN;

CREATE TABLE entity_image_catalog_entities_new (
    canonical_entity_id TEXT PRIMARY KEY
        CHECK (canonical_entity_id LIKE 'person:%'
            OR canonical_entity_id LIKE 'org:%'
            OR canonical_entity_id LIKE 'place:%'
            OR canonical_entity_id LIKE 'work_of_art:%'
            OR canonical_entity_id LIKE 'brand:%'),
    entity_type         TEXT NOT NULL DEFAULT 'PERSON'
        CHECK (entity_type IN ('PERSON', 'ORG', 'PLACE', 'WORK_OF_ART', 'BRAND')),
    canonical_name      TEXT NOT NULL,
    first_seen_at       TEXT NOT NULL DEFAULT (datetime('now')),
    last_seen_at        TEXT NOT NULL DEFAULT (datetime('now')),
    last_refresh_at     TEXT NOT NULL DEFAULT '',
    refresh_status      TEXT NOT NULL DEFAULT 'never'
        CHECK (refresh_status IN ('never', 'running', 'succeeded', 'failed')),
    last_error          TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at          TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO entity_image_catalog_entities_new
    (canonical_entity_id, entity_type, canonical_name, first_seen_at,
     last_seen_at, last_refresh_at, refresh_status, last_error, created_at,
     updated_at)
SELECT canonical_entity_id, entity_type, canonical_name, first_seen_at,
       last_seen_at, last_refresh_at, refresh_status, last_error, created_at,
       updated_at
FROM entity_image_catalog_entities;

DROP TABLE entity_image_catalog_entities;
ALTER TABLE entity_image_catalog_entities_new
    RENAME TO entity_image_catalog_entities;

CREATE INDEX IF NOT EXISTS idx_entity_image_catalog_entities_refresh
    ON entity_image_catalog_entities(refresh_status, last_refresh_at);

COMMIT;
```

Note operative:

- `-- foreign_keys: off` è supportato dal runner
  (`internal/platform/sqlite/migrations_splitter.go:222-235`) ed evita che il
  `DROP TABLE` faccia scattare il `ON DELETE CASCADE` sui candidati.
- La migrazione deve essere **idempotente**: se la tabella ha già il vincolo
  nuovo, il runner non deve rieseguirla (ledger delle migrazioni). Non inserire
  `IF NOT EXISTS` sul `CREATE TABLE` nuovo: renderebbe la copia non atomica.
- Non toccare `entity_image_catalog_candidates` né
  `entity_image_catalog_materializations`: la FK punta al nome, che resta
  identico.
- Verifica post-migrazione:

```sql
PRAGMA integrity_check;
PRAGMA foreign_key_check;
SELECT COUNT(*) FROM entity_image_catalog_entities; -- invariato
SELECT sql FROM sqlite_master WHERE name='entity_image_catalog_entities';
```

### 3.2 Codice da cambiare (elenco completo)

1. **Identità generica.** In `internal/capabilities/images/entitycatalog/port.go`
   aggiungere `CanonicalizeEntityIdentity(name, entityType)` che riusa
   `SafeEntityID` e l'alias table; `CanonicalizePersonName` resta il wrapper
   PERSON. `ValidateEntity` non deve più rifiutare `EntityType != PERSON`:
   deve verificare che il prefisso dell'ID corrisponda al tipo.
2. **Tipo nella risoluzione.** `PersonIdentity` e le funzioni
   `CanonicalizePersonNameWithAliases` restano per la lane ritratti. Aggiungere
   un `EntityIdentity` generico usato dal catalogo; non riusare
   `PersonIdentity` per ORG/PLACE (i nomi dei campi mentirebbero).
3. **Gate identità.** `personImageSourceIdentityFailure` è person-specific:
   il catalogo multi-tipo non deve applicarlo a ORG/PLACE. Serve un gate per
   tipo: `person` → nome/sorgente; `org`/`place` → nome canonico e pagina
   ufficiale/enciclopedica, senza euristica "persona singola".
4. **Import admin.** `cmd/admin/internal/entityimages/import.go` è PERSON-only
   (`--entities` nomi persona, `CanonicalizePersonName`). Aggiungere
   `--entity-type` (default `PERSON`) e una risoluzione per tipo, oppure un
   comando separato; non piegare `--trusted-source` a fonti non personali
   senza una policy esplicita.
5. **Query planner.** `durableEntityImagePoolForSegment` oggi filtra
   `entity.Type == "PERSON"` (`entity_image_catalog.go:360-370`). Il filtro
   deve usare `entity_images.entity_types` del piano, non una costante.
6. **Folder Drive.** `CanonicalEntitySlug` non include il tipo: un slug uguale
   per `person:roma` e `place:roma` collide. Aggiungere il prefisso del tipo
   nel folder name (`person-...`, `org-...`) o verificare che il chiamante lo
   faccia già; la collisione va testata.
7. **Migrazione dati.** Le righe esistenti sono tutte PERSON: nessun backfill.
   Gli eventuali ID legacy con prefisso diverso sono già foldati dalla 290.

### 3.3 Test e accettazione per A

- Test di migrazione: DB con 224 applicata, righe PERSON, applicazione di 312,
  `foreign_key_check` vuoto, conteggio invariato, insert `org:` accettato,
  insert con prefisso incoerente rifiutato.
- Test di contratto: `ValidateEntity` accetta `org:amici-di-maria-de-filippi`
  con tipo `ORG` e rifiuta `person:...` con tipo `ORG`.
- Test di isolamento: la lane ritratti continua a usare solo `PERSON`; un
  catalogo con ORG non cambia il pool di un piano `entity_types=["PERSON"]`.
- Accettazione live: un run con `entity_types=["PERSON","ORG","PLACE"]`
  produce almeno un'immagine ORG/PLACE dal catalogo, e il folder Drive non
  collide.

### 3.4 Rollback per A

La 312 è una ricostruzione: il rollback è una migrazione 313 che ricrea la
tabella PERSON-only **solo dopo** aver verificato che non esistono righe
non-PERSON; altrimenti il rollback fallisce e va motivato. Conservare un dump
di `entity_image_catalog_entities` prima della 312.

## 4. Fix per B: un solo oggetto, un solo hash

### 4.1 Regola

Il verdetto e il materialization devono riferirsi allo stesso `content_sha256`,
calcolato **una volta** sui byte scaricati. Non si riscarica l'URL tra verifica
e materialization.

### 4.2 Implementazione (punti esatti)

1. Nel resolver, dopo il download: calcolare `sha256`, scrivere i byte nel CAS
   (`EntityImageContentStore`), verificare i pixel **da CAS**, e solo allora
   persistere il verdetto con lo stesso hash.
2. Nel materializer
   (`internal/capabilities/scripts/vidrush/processor_vidrush_materialization.go:492`),
   leggere i byte da CAS per `content_sha256`; se il CAS non li ha, errore
   esplicito `content bytes not pinned for verdict` e nessun fallback
   all'URL.
3. In `applyEntityImageCatalogMaterialization` (o nella funzione che idrata il
   candidato), rifiutare `m.content_sha256 != c.content_sha256` con un errore
   che nomina entrambi gli hash. Oggi il mismatch viene gestito a valle; deve
   essere un invariante del catalogo.
4. Aggiornare `content_sha256` del candidato **solo** insieme a
   `semantic_status`/`verifier_version`, nella stessa transazione. Un hash
   nuovo con un verdetto vecchio è esattamente il bug.

### 4.3 Riparazione dei 121 candidati bloccati

Non azzerare il blocco in massa. Per ogni candidato:

```sql
SELECT c.candidate_id, c.source_url, c.content_sha256,
       m.content_sha256 AS materialized_sha256, m.status, m.asset_id
FROM entity_image_catalog_candidates c
LEFT JOIN entity_image_catalog_materializations m ON m.candidate_id = c.candidate_id
WHERE c.semantic_status = 'accepted'
  AND m.content_sha256 <> ''
  AND m.content_sha256 <> c.content_sha256;
```

Tre esiti ammessi:

1. **Ri-verifica:** scaricare una volta, verificare i pixel, scrivere il nuovo
   hash e il nuovo verdetto insieme, poi materializzare dal CAS. È il percorso
   normale per un URL che cambia.
2. **Ritiro:** se i byte nuovi non raffigurano l'entità (URL riusato per altro),
   `status='retired'` e `semantic_status='rejected'`.
3. **Nessuna azione:** se il materialization è valido e il candidato ha già un
   asset verificato, non riscaricare: il materialization è la fonte, il
   candidato va marcato `stale` e si riparte dal CAS.

### 4.4 Criteri di accettazione per B

1. Test: candidato con hash A, materialization con hash B ⇒ errore esplicito,
   nessun binding.
2. Test: stesso hash A ⇒ binding riuscito e nessuna seconda richiesta HTTP.
3. Sul DB reale, il conteggio dei mismatch scende a 0 dopo la riparazione (o
   ogni residuo ha un ticket con motivazione).
4. Il log del run non contiene mai `materialization bytes differ from verdict
   bytes` per un'immagine bindata.

## 5. Rischi

- La 312 tocca una tabella con FK: eseguirla su una copia del DB primary e
  verificare `foreign_key_check` prima della produzione. Non eseguirla mentre
  il Producer scrive.
- Allargare il catalogo moltiplica le righe e i refresh: senza un limite per
  tipo, il refresh seriale può diventare un collo di bottiglia. Definire un
  budget per tipo prima di abilitarlo.
- Il pin nel CAS aumenta lo spazio su disco: la retention deve conoscere i
  byte referenziati da un verdetto (non cancellarli come cache).

## 6. Dipendenze

- **01**: senza entità non c'è né PERSON né ORG da catalogare.
- **03**: il filtro di riuso deve essere allineato prima di allargare il
  catalogo, altrimenti si scrivono più righe inutilizzabili.
- **05**: il payload decide se la lane di scena basta (opzione consigliata) o
  se serve il catalogo multi-tipo.
