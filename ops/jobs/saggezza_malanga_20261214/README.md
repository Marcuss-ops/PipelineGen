# Saggezza — Corrado Malanga (2026-12-14)

Batch creato su richiesta dell'utente. Il limite di 25k iscritti è stato
rimosso per questo batch: il canale PointMistery (11,3k iscritti) è incluso
su link esplicito dell'utente.

- Cartella Drive: `Clips/Saggezza/Corrado Malanga`
  (id `1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv`), creata il 2026-12-14.
- 4 video, 35 segmenti, tutti con `copyright` attivo.
- Finestre agganciate ai cue (tolleranza 4 s). Limiti: clip ≤40 s,
  hook e micro ≤15 s. Un micro è di 4 s (minimo del builder).
- Le clip non sono state guardate a vista: i tagli seguono solo i sottotitoli.

## Job

| Payload | Job id | Segmenti | File su Drive |
|---|---|---:|---:|
| malanga-FC_WZAGpPyE | `job_1797245173943842357_037a4ec3` | 9 | 9 |
| malanga-HFGDKlo5RUs | `job_1797245174041251210_39a26291` | 9 | 9 |
| malanga-TPp1Uydq9fY | `job_1797245174116424805_1e5dbf7d` | 8 | 8 |
| malanga-ye-Fa5_UIjE | `job_1797245174204040004_4d2c95ad` | 9 | 9 |

Stato finale: 4 job `SUCCEEDED`, `terminal=true`. Conteggio Drive verificato
con `bin/admin drive-ls --folder 1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv --recursive`:
35 file in 4 sottocartelle, coerenti con i payload.

## Sorgenti

| Video | Canale | Iscritti | Durata |
|---|---|---:|---:|
| `HFGDKlo5RUs` | PointMistery | 11.300 | 47:57 |
| `TPp1Uydq9fY` | Mediocracy | 47.100 | 1:53:01 |
| `FC_WZAGpPyE` | Corrado Malanga Experience | 93.200 | 51:08 |
| `ye-Fa5_UIjE` | Pianeta B12 | 141.000 | 52:59 |

## Note

- Ogni hook è contenuto nel clip corrispondente: è la coppia clip + hook
  prevista dal piano (stesso quarto di video, due durate).
- Fuori batch, restano da decidere (da sessioni precedenti):
  - 2 coppie doppie in `Crime/LingLiang` (`yt_FVopVXj7ZNw_111_123_v1`,
    `yt_6MmR_cxZFUM_100_110_v1`): tenere o rimuovere un file per coppia;
  - cartella vuota `Boxe/TysonFuryVsAj` (`1YD4Orcvr63MCr086LfPvoU-UlQBw03MU`):
    cancellare o tenere.

## Audit trascrizione + ANN (2026-12-14)

L'audit completo dei due batch Malanga (95 clip: 35 di questo batch + 60 del
secondo, inclusi i 2 video recuperati con ASR) è documentato nel README del
batch `saggezza_malanga2_20261214`, sezione "Audit trascrizione + ANN".
Esito: trascrizione italiana presente 95/95; hit ANN esatta 93/95 con query
editoriale e 95/95 con le parole reali della trascrizione. Nessun backfill
necessario. Dettagli (asset esposti, metodo): `audit_ann.py`, `audit.json`,
`audit.csv` nella cartella del secondo batch.
