# 03 — Catalogo write-only: il filtro di riuso scarta il verdetto `vlm disabled`

**Data:** 2026-12-11
**Priorità:** P0 (le foto vengono scaricate, verificate, scritted e poi ignorate)
**Area:** `internal/capabilities/images/entitycatalog/port.go`,
`internal/capabilities/images/entitycatalog/port_test.go`,
`internal/capabilities/images/entitycatalog/testdata/catalog_policy_contract.json`,
`internal/capabilities/scripts/vidrush/entity_image_resolver.go`
**Stato:** `CHIUSO-CODICE/TEST` per il filtro; `CHIUSO-DATI` per i 3 falsi
positivi Belén; `APERTO` solo il re-index ANN delle foto importate.
**Evidenza:** test del catalogo e del contratto verdi (2026-12-11); pulizia DB
del 2026-12-11: 3 righe ritirate (`candidate_id` 37496, 37497, 37498), backup
`data/media/media.db.sqlite.bak-pre-belen-cleanup-20261211` (521 MB),
`PRAGMA integrity_check = ok`.

## 1. Sintomo

La pipeline scarica, verifica e persiste le immagini web, ma al giro successivo
il catalogo non ne riusa nessuna. La misura riportata l'11/12: 382 foto con
`quality_reason = "deterministic identity verification confirmed (vlm
disabled)"` (351 DuckDuckGo, 22 SearXNG, 9 Wikipedia) e nessuna eleggibile.

## 2. Causa (verificata)

Il runtime, con VLM spento, scrive uno di questi due verdetti
(`internal/capabilities/scripts/vidrush/entity_image_resolver.go:441-450`):

```text
deterministic identity verification confirmed (vlm disabled)
deterministic identity verification confirmed (vlm unconfigured)
```

Il gate kernel li accetta entrambi perché confronta la **frase**
(`internal/kernel/script/imagegate/imagegate.go:51`).

Il catalogo, invece, richiedeva il suffisso esatto:

```go
!strings.Contains(qualityReason, "deterministic identity verification confirmed (trusted source)")
```

Quindi `(vlm disabled)` e `(vlm unconfigured)` cadevano nel ramo fail-closed
insieme ai veri metadata-only. Il catalogo era scrivibile e non riusabile: la
peggiore combinazione, perché il costo di download/verifica era già stato
pagato.

## 3. Fix applicato

In `internal/capabilities/images/entitycatalog/port.go:344-365` il filtro ora
confronta la frase del verdetto deterministico, non un suffisso:

```go
!strings.Contains(qualityReason, "ollama visual identity verification confirmed") &&
!strings.Contains(qualityReason, "manual visual identity review confirmed") &&
!strings.Contains(qualityReason, "deterministic identity verification confirmed") &&
!strings.Contains(qualityReason, "pinned by media_manifest.v1: offline sha256 verify")
```

Restano fail-closed:

- `semantic_status != accepted`;
- `verifier_version` assente o non corrente;
- ragioni metadata-only (`"query matched the entity name"`);
- score semantico `< 0.60`, tecnico `< 0.50`, dimensioni sotto il floor.

Il fix è allineato a `imagegate.ReusablePersonImageVerdict`: una sola policy,
due consumatori.

## 4. Test aggiunti

- `TestIsUsableCandidateQualityAcceptsEveryDeterministicVerdictSuffix`: accetta
  `(vlm disabled)`, `(vlm unconfigured)`, `(trusted source)`; rifiuta
  `"query matched the entity name ..."`.
- Due casi nel contratto condiviso
  `testdata/catalog_policy_contract.json` (`accepted_deterministic_vlm_disabled`,
  `accepted_deterministic_vlm_unconfigured`) con `want_eligible: true`.

## 5. Verifica sui dati (SQL, sola lettura)

Sul DB primary:

```sql
-- distribuzione dei verdetti
SELECT semantic_status, quality_reason, COUNT(*) AS n
FROM entity_image_catalog_candidates
GROUP BY 1, 2
ORDER BY n DESC;

-- righe che il vecchio filtro scartava e il nuovo riusa
SELECT COUNT(*) AS reusable_after_fix
FROM entity_image_catalog_candidates
WHERE lower(trim(semantic_status)) = 'accepted'
  AND lower(quality_reason) LIKE 'deterministic identity verification confirmed%';

-- quante hanno anche un materialization valido
SELECT COUNT(*) AS reusable_materialized
FROM entity_image_catalog_candidates c
JOIN entity_image_catalog_materializations m ON m.candidate_id = c.candidate_id
WHERE lower(trim(c.semantic_status)) = 'accepted'
  AND lower(c.quality_reason) LIKE 'deterministic identity verification confirmed%'
  AND lower(trim(m.status)) = 'materialized'
  AND trim(m.asset_id) <> ''
  AND trim(m.content_sha256) <> '';
```

Non serve un `UPDATE`: il filtro è in lettura. Le 385 righe diventano
riusabili al primo run dopo il deploy, **se** `verifier_version` è quella
corrente e il materialization è integro.

Misure reali dell'11/12 sul DB media:

| `semantic_status` | `quality_reason` | righe |
|---|---|---|
| accepted | `deterministic identity verification confirmed (trusted source)` | 399 |
| accepted | `deterministic identity verification confirmed (vlm disabled)` | 385 |
| unknown | `content changed; materialization bytes differ from verdict bytes` | 122 |
| accepted | `manual visual identity review confirmed` | 32 |

Tutte le righe accepted hanno `verifier_version = entity-image-visual/v5`; le
124 `unknown` sono quelle da riparare nel ticket 04. Totale deterministico
eleggibile dopo il fix: **781** (385 + 396 trusted dopo il ritiro di 3).

## 6. Pulizia dei falsi positivi (procedura, non eseguita)

La misura riporta 17 foto sotto `person:bel-n-rodr-guez`, di cui 3 della
Spagna di pallamano, e 1 di Stefano. Non cancellare nulla senza review visiva.

### 6.1 Trova i sospetti

```sql
SELECT candidate_id, source_url, source_page_url, quality_reason
FROM entity_image_catalog_candidates
WHERE canonical_entity_id = 'person:bel-n-rodr-guez'
  AND (
    lower(source_url) LIKE '%handball%'
    OR lower(source_page_url) LIKE '%handball%'
    OR lower(source_url) LIKE '%spain%'
    OR lower(source_page_url) LIKE '%spain%'
  );
```

### 6.2 Apri i file e conferma

I file sono in `ops/assets-store/entities/bel-n-rodr-guez/` (path esatto nel
campo `archive.local_path` del review document). Aprire ogni immagine: una
maglia della nazionale spagnola non è Belén.

### 6.3 Ritira, non cancellare

```sql
UPDATE entity_image_catalog_candidates
SET status = 'retired',
    semantic_status = 'rejected',
    quality_reason = 'manual visual identity review rejected: wrong person (Spain women handball team)'
WHERE candidate_id IN (/* ID confermati visivamente */);
```

Il `retired` conserva l'audit; `ON DELETE CASCADE` eliminerebbe anche il
materialization e la storia. Dopo l'update, rimuovere i file locali solo se
nessun altro candidate li referenzia:

```sql
SELECT COUNT(*) FROM entity_image_catalog_candidates
WHERE source_url LIKE '%<file-name>%' AND status <> 'retired';
```

### 6.4 Verifica che il fix non riapra i ritirati

`IsUsableCandidateQuality` non guarda `status`; è `IsUsableCandidateStatus` che
esclude `retired`. Il test `TestIsUsableCandidateQuality...` non deve essere
usato come prova di esclusione dei ritirati: la prova è nel filtro di stato
(`ClassifyCandidateStatus` + `IsUsableCandidateStatus`). Aggiungere, se manca,
un test che una riga `accepted` con `status=retired` non entri nel pool.

## 6.5 Pulizia eseguita (2026-12-11)

Le tre immagini `Spain women's national handball team` sono state aperte e
confermate visivamente: sono la nazionale spagnola di pallamano all'EHF Euro
2026 (cartellone `TÜRKİYE`, `WOMEN'S EHF EURO 2026`), nessuna è Belén
Rodríguez. Procedura eseguita:

1. backup consistente del DB media con `.backup` (521 MB);
2. verifica di nessun job `RUNNING`/`QUEUED`;
3. `UPDATE entity_image_catalog_candidates SET status='retired',
   semantic_status='rejected', quality_reason='manual visual identity review
   rejected: wrong person (Spain women handball team)' WHERE candidate_id IN
   (37496,37497,37498)` → `changed=3`;
4. `PRAGMA integrity_check` → `ok`;
5. stato catalogo Belén: **14** `fresh/accepted` + **3** `retired/rejected`.

I file locali `15-Spain-...JPG`, `16-Spain-...JPG`, `17-Spain-...JPG` restano
in `ops/assets-store/entities/bel-n-rodr-guez/` come audit; non sono più
referenziati da un candidato eleggibile. Nessun `DELETE`: la storia resta.

Rollback: ripristinare il backup e riportare le 3 righe a `fresh/accepted`
solo se la review visiva viene smentita.

## 7. Materialization e indice ANN (perché il riuso non basta)

Il catalogo riusa solo se esiste un materialization con `asset_id` e
`content_sha256`. La misura riporta 0 match ANN su Postgres per le foto
importate in `ops/assets-store/entities/`: sono in SQLite ma non indicizzate
con embedding in `media_assets`.

Procedura di verifica:

```sql
-- ogni materialization deve avere un asset indicizzato
SELECT COUNT(*) AS orphans
FROM entity_image_catalog_materializations m
LEFT JOIN media_assets a ON a.content_sha256 = m.content_sha256
WHERE m.status = 'materialized'
  AND m.content_sha256 <> ''
  AND a.content_sha256 IS NULL;
```

Se `orphans > 0`, la riparazione è il re-index via `CommitAsset` (outbox) per
quei contenuti, non un `INSERT` manuale in `media_assets`. Il criterio: dopo il
re-index, la ricerca ANN sull'entità deve restituire almeno un asset del
catalogo.

## 8. Criteri di accettazione

1. Test del catalogo e del contratto verdi (fatto).
2. Su un run con `internet_images=enabled` e catalogo caldo,
   `entity_images.pipeline.retrieved > 0` **senza** nuove chiamate ai provider
   per le stesse entità. La prova è il log `reused persisted image candidates`
   o il contatore del catalogo.
3. `reusable_after_fix > 0` sul DB reale, con il numero nel ticket.
4. I falsi positivi confermati sono `retired`, non cancellati, e il loro
   `candidate_id` è elencato nel ticket.
5. `orphans = 0` dopo il re-index, oppure l'elenco motivato dei contenuti non
   indicizzabili.

## 9. Rischi e rollback

- Allargare il filtro riabilita righe che il vecchio codice considerava
  sospette. Sono tutte con verdetto deterministico esplicito, non metadata-only;
  il rischio residuo (gruppi, sosia) è quello già accettato nel ticket
  `2026-12-05-entity-image-visual-identity-gate.md`.
- Rollback: ripristinare il suffisso esatto. Le righe restano nel catalogo, non
  si perde nulla.
- Non usare `DELETE` per pulire i falsi positivi: perdi l'audit e la prova.

## 10. Dipendenze

- **02**: porta nuove foto web nel catalogo; senza questo fix restano
  write-only.
- **04**: riguarda lo scope del catalogo e il cambio byte tra verdetto e
  materialization; non blocca il riuso delle righe integre.
- **05**: il payload deve chiedere `per_scene` per usare il pool.
