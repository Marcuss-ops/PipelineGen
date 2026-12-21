# Ticket — Rai/Garlasco batch del 2026-12-21

**Area:** clip discovery + extraction YouTube, qualità editoriale, consegna Drive.
**Evidenza:** `ops/jobs/rai_garlasco_20261221/REPORT.md`, `verify-result-v2-final.json`.

| # | Titolo | Stato | Evidenza |
|---|---|---|---|
| RJ-01 | Topic clip preso dalla prima frase (riempitivi) | **CHIUSO** | `gen.py` rank per salience; 52/52 topic riscritti e riconsegnati in v2 |
| RJ-02 | `strategy=replace` lascia file Drive vecchi e righe catalogo attive | **CHIUSO** | `previous_drive_file_id` + `TargetFileID`/`ConflictOverwrite`; canary live `job_1797872331371063676_c9541451` (stesso file ID, 7 file in cartella, verify 0 issue) |
| RJ-03 | `copyright_receipt` mancante nei clip con policy copyright | **CHIUSO (non riproducibile)** | 52/52 receipt `verified` senza flag; i 52 clip v1 senza receipt sono stati tombstonati con RJ-02 |
| RJ-04 | `clips_verify.py --jobs-json` ignorato | **CHIUSO** | `jobs_path` in `verify_batch()` + test; CLI live v1=48 issue, v2=0 issue senza swap file |
| RJ-05 | Video Rai già processati (`YSSEx-9Zmeo`, `n6T3XXUkZtI`) | **CHIUSO** | esclusi dalla scoperta; 0 duplicati nel batch |

## RJ-01 — topic non informativi (chiuso)
**Sintomo.** Esempi v1: `Buongiorno veramente a tutti quanti`, `Ovviamente, solo per precisare Sì`,
`Sentite cosa ha detto`, `Perché io una cosa le volevo chiedere`, `… (2)`.
**Causa.** `make_topic()` sceglieva la prima frase di lunghezza 18–95 della finestra.
**Fix.** Ranking per `salience()` con soglia 3.0, dedup per `key()` (no "(2)"), premio alla
`best_sentence_salience()` nella selezione delle finestre.
**Verifica.** 6 job v2 SUCCEEDED, 351.7 s; `matched=52/52`, `issues=0`.

## RJ-02 — residui del replace (chiuso)
**Sintomo.** Dopo 6 job con `strategy=replace`, le cartelle Drive contenevano 76 asset
invece di 52 e il catalogo 24 righe v1 ancora `ACTIVE`.
**Causa immediata.** L'uploader fa lookup per filename: un nuovo slug per la stessa finestra
crea un file Drive nuovo invece di sovrascrivere; il replace non emette delete del vecchio.
**Azione di emergenza eseguita (approvata).** 24 clip con finestra cambiata + 13 duplicati
stessa finestra = 37 file Drive trashati; 24 righe `media_assets` tombstonate (`DELETED`)
sullo SSOT PostgreSQL. Verifier verde.
**Fix.** `buildClipDriveDeliveryIntent()` legge l'identità Drive precedente (solo per
`strategy=replace`, senza mai riutilizzare l'artifact) e la mette nel intent come
`previous_drive_file_id`. Il consumer outbox passa `TargetFileID` + `ConflictOverwrite`
e stampa il `clipID` come idempotency key, così i replace successivi puntano sempre
allo stesso oggetto. `Uploader.PutFile` ammette il rename solo con `ConflictOverwrite`
(altre policy restano fail-closed sul nome).
**Test.** `go test ./internal/capabilities/youtube/... ./internal/app/modules/clips ./internal/platform/drive` OK;
nuovi test `TestDeferredDriveDelivery_ReplaceIntentCarriesPreviousDriveIdentity`,
`TestYouTubeClipDriveDelivery_ReplaceOverwritesPreviousDriveFile`,
`TestPutFile_TargetIDAllowsRenameOnlyForOverwrite`.
**Canary live.** `job_1797872331371063676_c9541451`: replace di `yt_79KHZCkd_wk_18_32_v1`
con slug cambiato → `drive_file_id` invariato (`1aZD5IePpDjq5sVNFQU2zkzibvI4Yg0NS`),
nome aggiornato, cartella ancora 7 file, `clips_verify` `issues=0`, copyright 52/52 verified.

## RJ-03 — ricevuta copyright (chiuso: non riproducibile sul release corrente)
Payload corretto (`zoom_percent=5`, `mirror=true`, `old_tv_audio=true`) ma `metadata.copyright_receipt`
assente nei 52 clip della prima onda (15:35Z), ma **non più nella seconda onda** sul release
`858a02bee`: `verify-result-v2-final.json` riporta `copyright: verified 52/52` senza
`--allow-missing-copyright-receipt`. La ricevuta è presente in `media_assets.metadata_json`
(`profile_revision=copyright.v1`, `zoom=5`, `mirror=true`, `old_tv_audio=true`,
`audio_status=applied`, `output_sha256` = hash del clip) eArriva intatta fino
all'endpoint `/api/assets/operator/assets/:id` usato dal verifier.
**Conclusione.** Non c'è un difetto di propagazione da correggere nel codice attuale: i clip v1
erano stati prodotti prima del restart delle 15:42 e sono stati rimossi dal cleanup RJ-02.
**Verifica.** `clips_verify.py` senza flag → `ok=true`, `issues=0`, `copyright verified 52/52`.

## RJ-04 — verifier `--jobs-json` (chiuso)
`clips_verify.py` dichiara l'opzione ma `main()` non la passa a `verify_batch()`, che legge
sempre `job_dir/jobs.json`. Nella validazione v2 ha prodotto 120 falsi issue; aggirato
sostituendo `jobs.json` con `jobs-v2.json`. Fix: passare `jobs_path` esplicito e aggiungere
test con due file jobs diversi.

## RJ-05 — duplicati (chiuso)
2 dei 8 video Rai trovati erano già stati processati il 19/12; esclusi prima del submit.
