# Entity images — Drive folder "Saggezza" (2026-12-10)

Bulk seed of the durable PERSON image catalog for the 73 names listed in the
Drive folder **Saggezza** (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`, 41 folders).
Target: at least 15 usable images per person, with career moments, ready for
`script.generate` scene analysis.

## Result

48 entities catalogued through the trusted-source path. Coverage over the 73
names (a spelling alias counts for its person):

| Bucket | People |
|---|---:|
| ≥ 15 usable images | 13 |
| 1–14 usable images | 31 |
| 0 usable images | 29 |

People at or above 15: Álvaro Morata (20), Eros Ramazzotti (20), Lorenzo
Jovanotti (20), Rocco Siffredi (20), Naomi Campbell (19), Belén Rodríguez (17),
Francesco Totti (17), Ilary Blasi (17), Raimondo Vianello (17), Roberto Saviano
(17), Elisabetta Canalis (15), Loredana Bertè (15), Michelle Hunziker (15).

Partial pools (Commons has no more eligible files): Adriano Celentano 12,
Heather Parisi 12, Martina Colombari 11, Alberto Tomba 10, Al Bano 9, Corrado
Augias 8, Nicola Gratteri 8, Chiara Ferragni 6, Sandra Mondaini 6, Damiano
David 5, Simona Ventura 5, Roberto Vannacci 5, Claudia Mori 4, Flavio Briatore
4, Maurizio Costanzo 4, Orietta Berti 4, Patty Pravo 4, Antonella Clerici 3,
Gigi D'Alessio 3, Mara Maionchi 3, Mara Venier 3, Rocío Muñoz Morales 3, Romina
Power 3, Anna Tatangelo 2, Francesca Cipriani 2, Maria De Filippi 2, Raoul Bova
2, Anna Falchi 1, Ivana Spagna 1, Stefano De Martino 1, Tina Cipollari 1.

Zero: Alice Campello, Cecilia Rodríguez, Ignazio Moser, Christian Vieri, Giorgia
Soleri, Gianni De Gennaro, Elodie, Marracash, Fabrizio Corona, Nina Moric,
Fedez, Fiorello, Flavia Vento, Francis Kaufman, Sigfrido Ranucci, Salvo Riina,
Stefano Bettarini, Sonia Bruganelli, Gemma Galgani, Lory Del Santo, Melissa
Satta, Paola Perego, Rita De Crescenzo, Stefania Nobile, Chiara Poggi, Alberto
Stasi, Andrea Sempio, Alberto Marino, Antonio Scoppetta.

## Identity rules

- Only candidates whose identity the source proves are admitted: article lead
  image, Wikidata P18, a file in the Commons category owned by the person
  (P373 or the category's Wikidata item), a `depicts` (P180) statement, or a
  file name that states the full name.
- A mononym is never proved by a file name that merely contains it:
  `File:Fiorello La Guardia.jpg` is another person. For single-token names only
  lead, P18, owned category or depicts admits a candidate.
- An explicit `article` title in `people.json` is an operator mapping and is
  used verbatim on both it/en; a lookup failure is not replaced by the bare
  name on another wiki. This is how `Lorenzo Jovanotti` resolves to `Jovanotti`,
  and why `Elodie (cantante)` can never fall back to the French actress
  `Élodie`.
- The catalog itself rejects an **unlinked single-token PERSON** bucket
  (`entitycatalog.ValidateEntity`): `Fedez`, `Marracash`, `Elodie` and
  `Fiorello` cannot enter it even with valid images. Their review is kept in
  `review-single-token.json`; the bulk `review.json` stays clean so the apply
  exits 0.
- Elodie's first run resolved the wrong person (Élodie Balandras, Élodie
  Bollée); those three candidates and their archive directory were removed.

## Non-recoverable gaps

- **Garlasco** (Chiara Poggi, Alberto Stasi, Andrea Sempio, Alberto Marino,
  Antonio Scoppetta): no Wikipedia article or Commons portrait. Available
  images are places/objects, not PERSON identities.
- **Fabrizio Corona**: Commons files are 640×427, below the catalog floor
  (800 px long side / 400k px).
- **Stefano De Martino**: one free image on Commons.
- **Al Bano, Romina Power**: the legacy web pool (37/35 rows) is materialized in
  Drive but has no bytes in `data/cas`, so it cannot be reviewed and
  recertified locally.
- **Gemma Galgani**: the TV personality has no article; the title resolves to
  the saint (Q239122), whose 24 files are refused by the article filter.

## Reproduction

```bash
cd refactored
# 1. seed missing people (writes review.json; idempotent by person)
python3 -u ops/jobs/entity_images_20261210/seed.py \
  --people ops/jobs/entity_images_20261210/people-missing.json \
  --max-per-person 20
# 2. apply the provenance-approved review (48 entities)
./bin/admin.new entity-images-import --apply --trusted-source \
  --review ops/jobs/entity_images_20261210/review.json --max-per-entity 20
# 3. audit the usable pool (same predicate as the runtime gate)
sqlite3 data/media/media.db.sqlite "
SELECT e.canonical_name, COUNT(c.candidate_id)
FROM entity_image_catalog_entities e
JOIN entity_image_catalog_candidates c USING(canonical_entity_id)
WHERE lower(c.semantic_status)='accepted'
  AND trim(c.verifier_version)='entity-image-visual/v5'
  AND (lower(c.quality_reason) LIKE '%manual visual identity review confirmed%'
    OR lower(c.quality_reason) LIKE '%deterministic identity verification confirmed (trusted source)%')
  AND (c.semantic_score=0 OR c.semantic_score>=0.60)
  AND (c.technical_score=0 OR c.technical_score>=0.50)
  AND c.status IN ('fresh','active','stale')
GROUP BY e.canonical_entity_id ORDER BY 2 DESC;"
```

Wikimedia rate limits: use the pre-rendered `thumb.wikimedia.org` URL (never
`Special:FilePath`, which redirects to the throttled original host), pace
downloads at ~1.1 s and API calls at ~0.6 s. `seed.py` honours `Retry-After`
with a 10–15 s cap and a shared cooldown, so one 429 pauses the whole batch
instead of burning the next request.
