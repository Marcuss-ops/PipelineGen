# Rossella Izzo — testo, notizie e immagini per i video (2026-12-12)

Job dir di preparazione editoriale. Non contiene un payload di render: contiene il
testo pronto, la rassegna stampa con fonti e il pool immagini registrato nel catalogo
entità, così i prossimi `script.generate` / final job possono usarlo senza ripartire
da zero.

## Cosa c'è

| File | Contenuto |
|---|---|
| `testo-video.md` | Script commemorativo in 6 scene, ~5:30, con note visive e query clip. Pronto per TTS. |
| `notizie-2026-12-12.md` | Cronologia 9–11 dicembre 2026, citazioni, fonti con URL, discrepanze. |
| `immagini-inventario.tsv` | Tutte le 40 immagini trovate: ID, file, dominio, dimensioni, verdetto, nota. |
| `selezione-entita.json` | Le 17 immagini `USABILE` con sha256, URL sorgente, link Drive, dimensioni. |
| `register_entity_images.py` | Import reversibile nel catalogo entità SQLite (dry-run di default). |
| `contact-sheet-40.jpg` | Contact sheet delle 40 immagini, con indice e prefisso ID. `*.jpg` è ignorato da git: la copia durevole è in `data/jobs/rossella_izzo_media_20261212/`. |

## Risultato

- **40 immagini** già presenti nel catalogo media Postgres come cache DuckDuckGo
  (`lifecycle_state=STAGING`, `rights_status=review_required`), con 40 consegne Drive
  completate e 40 indicizzazioni completate.
- **17 USABILI**: volti di Rossella, senza watermark, sopra la soglia del catalogo
  (800 px lato lungo / 400.000 px). Sono le uniche registrate nel catalogo entità.
- **7 RISERVA**: duplicati, confronti a due volti da croppare, foto storica non
  verificabile.
- **16 ESCLUSE**: 9 comp Alamy con watermark, 4 volti di altre persone (Simona Izzo,
  Myriam Catania o scatti non suoi), 1 file corrotto, 1 sotto soglia, 1 duplicato.

## Perché il catalogo entità e non `media_assets`

Il renderer non legge le immagini PERSON da `media_assets`: legge
`entity_image_catalog_candidates` + `entity_image_catalog_materializations` (SQLite,
`data/media/media.db.sqlite`). Le 40 righe Postgres sono la cache di retrieval, non il
pool editoriale. Il 12 dicembre il catalogo entità non aveva alcuna entità
`person:rossella-izzo`; ora ne ha una con 17 candidate materializzate.

Scrittura:

```sql
-- entità
INSERT INTO entity_image_catalog_entities (canonical_entity_id, canonical_name, ...)
VALUES ('person:rossella-izzo', 'Rossella Izzo', ...);

-- 17 candidate + 17 materializzazioni (asset_id = sha256, drive_link = copia Drive)
```

Il verdetto scritto è `manual visual identity review confirmed (operator rossella-izzo
2026-12-12)`: è la frase che `IsUsableCandidateQuality` accetta, con il marker usato dal
rollback.

## Riproduzione

```bash
cd refactored

# 1. dry-run: stampa le 17 righe e non scrive nulla
python3 ops/jobs/rossella_izzo_media_20261212/register_entity_images.py

# 2. applica
python3 ops/jobs/rossella_izzo_media_20261212/register_entity_images.py --apply

# 3. verifica con lo stesso predicato del runtime
sqlite3 data/media/media.db.sqlite "
SELECT count(*)
FROM entity_image_catalog_candidates c
JOIN entity_image_catalog_materializations m USING(candidate_id)
WHERE c.canonical_entity_id='person:rossella-izzo'
  AND lower(c.semantic_status)='accepted'
  AND trim(c.verifier_version)='entity-image-visual/v5'
  AND lower(c.quality_reason) LIKE '%manual visual identity review confirmed%'
  AND (c.semantic_score=0 OR c.semantic_score>=0.60)
  AND (c.technical_score=0 OR c.technical_score>=0.50)
  AND c.status IN ('fresh','active','stale')
  AND m.status='materialized' AND m.asset_id<>'' AND m.content_sha256<>''
  AND c.width>=800 AND c.height>0 AND c.width*c.height>=400000;"

# 4. rollback (solo le righe marcate da questo job)
python3 ops/jobs/rossella_izzo_media_20261212/register_entity_images.py --rollback --yes
```

## Diritti

- Le 17 immagini sono **foto editoriali/press** (Corriere della Sera, Fanpage, Oggi,
  Vanity Fair, Sky TG24, Cinemaserietv, Ilsussidiario, ecc.). Il catalogo entità le
  tratta come `unknown_allowed` a runtime, come già fa per gli altri pool PERSON.
  **Prima della pubblicazione verificare o licenziare i singoli scatti.**
- I 9 comp **Alamy** hanno il watermark e non sono stati registrati: non usarli.
- Wikimedia non è un'alternativa: l'articolo italiano non ha immagine di apertura,
  Wikidata non ha P18 e non esiste una categoria Commons dedicata. Il percorso
  `entity-images-import --trusted-source` per Rossella Izzo produce 0 candidate.

## Notizie e testo

- `testo-video.md` usa solo fatti convergenti: nascita 22 aprile 1953, morte 9 dicembre
  2026, funerali 11 dicembre alla Chiesa degli Artisti.
- La ricostruzione della malattia (linfoma non-Hodgkin silente) è attribuita a Simona
  Izzo tramite il *Corriere della Sera* (ripreso da Ohga): nel testo è detta come
  «come ha raccontato Simona», non come fatto medico autonomo.
- Le 66 clip già indicizzate (`data/media/clips/saggezza/rossella-izzo/`) restano la
  fonte principale per le immagini in movimento; le 17 foto servono per ritratti,
  copertine e overlay.

## Prossimi passi

1. Montare un video breve (60–90 s) sulla scena 1 + 6 e usarlo come test end-to-end.
2. Se serve un pool più grande, croppare i confronti `4aa002a547a3` / `db42648832d9`
   e valutare l'acquisto dei comp Alamy.
3. Eseguire un `script.generate` breve con `entity_images` abilitato su «Rossella
   Izzo» per verificare il binding delle 17 candidate nel piano editoriale.
