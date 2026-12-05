# Bonifica DB: tracce ASR inaffidabili (De Gennaro Contorno)

**Data:** 2026-12-04
**Database:** `pipelinegen_media` (Postgres, container `pipelinegen-postgres-test`)
**Ticket collegati:** 20, 21, 20-backfill, 23-backfill
**Stato:** APPLICATO E VERIFICATO

## Perché

Le righe Whisper erano state salvate come traccia **originale corrente** con
testo confidente ma sbagliato, e la generazione dello script le leggeva come
evidenza fattuale:

| asset | testo persistito | problema |
|---|---|---|
| `yt_Qjvt-waE_go_0_4_v1` | `Michela Greco, capocommissione.` | nome e ruolo errati (Michele Greco, capo della Commissione) |
| `yt_Qjvt-waE_go_24_28_v1` | `Lo sarò ricco buono, toduccio il caiglione.` | frase inventata dall'ASR |
| `yt_Qjvt-waE_go_20_24_v1` | `Ho ricordato pure la remanenza, tutto ci inserirlo.` | testo non senso |
| `yt_Qjvt-waE_go_12_16_v1` | `Benardo Provenzano` | nome errato, confidenza 0,58 |
| `yt_Qjvt-waE_go_16_20_v1` (id) | `Pippo Callef 10-12 euro` | traduzione con nome inventato |

Il filtro di confidenza già presente nel renderer (0,65) non bastava: alcune
righe sbagliate avevano confidenza 0,75–0,95. Il problema era a monte — testo
plausibile ma falso — e si propagava al prompt attraverso `source_text` e
`Transcript` dell'evidenza clip.

## Regole applicate

1. **Originale inaffidabile → quarantena dell'intera famiglia** (originale +
   tutte le traduzioni derivate) quando la confidenza è sotto 0,65 oppure il
   testo contiene una delle trascrizioni errate documentate. Nel corpus ogni
   asset ha un solo originale corrente, quindi l'asset identifica la famiglia.
2. **Singola traduzione avvelenata → quarantena della sola riga** quando la
   sorgente italiana è plausibile (caso `Pippo Callef`).

`is_current = 0` è il gate che tutti i lettori già rispettano (`FindReady`,
inventario operatore, clip writer, search text rebuilder filtrano
`is_current=1 AND status='READY'`). Nessuna riga è stata cancellata: il testo
resta per audit e indagine.

## Numeri

| | prima | dopo |
|---|---|---|
| righe totali `asset_text_tracks` | 10.024 | **10.024** (nessuna cancellazione) |
| tracce correnti (`transcript`) | 8.937 | 8.728 |
| originali correnti | 1.923 | 1.897 |
| originali correnti con confidenza < 0,65 | 22 | **0** |
| righe correnti con trascrizione errata documentata | 4 | **0** |

Quarantena: **209 righe** (26 originali + 182 traduzioni + 1 traduzione
isolata) su **26 asset**. Motivi dal manifest:

- 22 `low_confidence`
- 4 `known_mis_transcription`
- 182 `translation_of_unreliable_source`
- 1 `poisoned_translation_only`

## File

| file | contenuto |
|---|---|
| `quarantine_backup.sql` | export CSV delle righe toccate (eseguito **prima**) |
| `quarantine_manifest.sql` | id, asset, lingua, confidenza, motivo, anteprima testo |
| `quarantine_unreliable_asr.sql` | UPDATE idempotente in transazione |
| `verify_quarantine.sql` | controlli post-bonifica |
| `backup/asset_text_tracks_affected_before.csv` | backup round 1 (208 righe) |
| `backup/asset_text_tracks_affected_before_round2.csv` | backup round 2 (1 riga) |
| `backup/affected_rows_manifest.csv` | manifest round 1 |
| `backup/affected_rows_manifest_round2.csv` | manifest round 2 |
| `backup/apply-report.txt` | output integrale di backup, apply e verify |

## Esecuzione

```bash
DB="sudo docker exec -i pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media -v ON_ERROR_STOP=1"

$DB < quarantine_backup.sql   > backup/asset_text_tracks_affected_before_roundN.csv
$DB < quarantine_manifest.sql > backup/affected_rows_manifest_roundN.csv
$DB < quarantine_unreliable_asr.sql
$DB < verify_quarantine.sql
```

La regola è idempotente: una seconda esecuzione tocca solo righe ancora
`is_current=1` (nel round 2 ha isolato una sola traduzione).

## Verifica (output reale)

```text
 current_low_confidence_originals
                                0
 current_known_mis_transcriptions
                                0
 total_text_tracks
                            10024
 unreliable_assets_with_current_transcript
                                         0
 quarantined_transcript_rows_today
                               221
```

Le 221 righe includono le 12 righe `es/hr/bn` già messe in quarantena dal
backfill del mattino; questa bonifica ne ha aggiunte 209.

## Rollback

Le righe non sono state cancellate. Per ripristinare:

```bash
# 1. copia il backup nel container
sudo docker cp backup/asset_text_tracks_affected_before.csv \
  pipelinegen-postgres-test:/tmp/restore_tracks.csv

# 2. ripristina solo dove non esiste già una riga corrente per la stessa
#    (asset, lingua, kind): il backfill potrebbe aver riacquisito nel frattempo
sudo docker exec -i pipelinegen-postgres-test psql -U pipelinegen -d pipelinegen_media <<'SQL'
BEGIN;
CREATE TEMP TABLE _restore (LIKE asset_text_tracks);
\copy _restore FROM '/tmp/restore_tracks.csv' CSV HEADER
UPDATE asset_text_tracks t
SET is_current = 1, updated_at = now()
FROM _restore r
WHERE t.id = r.id
  AND NOT EXISTS (
    SELECT 1 FROM asset_text_tracks c
    WHERE c.asset_id = t.asset_id
      AND c.language_code = t.language_code
      AND c.text_kind = t.text_kind
      AND c.is_current = 1
  );
COMMIT;
SQL
```

## Cosa resta

- Gli asset quarantinati non hanno più una traccia corrente: il prossimo
  render li riacquisisce (Whisper forzato in italiano) oppure fallisce chiuso
  nel preflight. Non vengono riusati silenziosamente.
- Un decode forzato espone `confidence = NULL`, quindi il filtro 0,65 non lo
  copre: la protezione contro frammenti ASR brevi è nel codice
  (`MinEvidenceTranscriptWords`, gate canonico prima del prompt), non nel DB.
- Nomi sbagliati ma plausibili non sono rilevabili strutturalmente: servono
  brief verificati (`required_facts`) e revisione editoriale, come già
  indicato nei ticket 44 (backfill ASR) e 21 (narrazione non affidabile).
