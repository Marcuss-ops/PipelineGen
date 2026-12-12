
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 01 — `location_kind = "objectstore"` viola il CHECK: 176 commit falliti per run, immagini mai catalogate

**Data:** 2026-12-07 (UTC)
**Priorità:** P0 — regressione silenziosa della libreria immagini
**Area:** `refactored/internal/capabilities/assets/finalizer/asset_finalizer_committer.go`
(commit) + `internal/capabilities/finalization/artifact_drive_policy.go` (produttore
della location) + `migrations/postgres/001_media_schema.sql` (vincolo)
**Spreco:** Difetti / Rilavorazione + Inventario (libreria che non cresce)
**Stato:** FIX DISTRIBUITO — prova live end-to-end pendente (nessuna run di produzione lanciata)
**Impatto misurato:** 176 tentativi falliti e ~113 s per run; ~59 asset immagine
per run non scritti; **0 nuove immagini** in `media_assets` dopo le 14:00 del
2026-12-07.
**Ticket correlati:** [Drive → locale 01](../../drive-locale-20261207/01-immagini-entita-upload-drive-sincrono.md),
[Drive → locale 04](../../drive-locale-20261207/04-vidrush-clip-ruolo-intermedio.md)

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Difetti / Rilavorazione + Inventario |
| Frequenza | 176 tentativi per run (3 per asset), ~59 asset/run; ricorrente dal 5/12 |
| Tempo cumulato | 455 s il 7/12 (751 tentativi); ~113 s per run |
| Impatto critical path | nessun allungamento diretto (gira nel voiceover), ma perde **tutte** le immagini nuove della run |
| Eliminabile completamente? | sì: i 3 retry sono la conseguenza di un valore sbagliato, non lavoro utile |
| Riutilizzabile? | sì: CAS locale e dedup per hash esistono già, ma non trovano la riga mai scritta |
| Parallelizzabile? | no (già parallelo per asset) |
| Dipendenze | policy `deliverables`, CHECK PostgreSQL, finalizer/committer |
| Sforzo | S (mapping provider→kind + validazione + 2 test) |
| Risparmio atteso | −113 s/run e +59 immagini/run nella libreria permanente |

## Sintomo

In ogni run riuscita, il componente `vidrush` registra `persist / finalize`
falliti con lo stesso errore, ritentato 3 volte per asset:

```
finalize failed after 3 attempt(s): vidrush finalizer: commit asset:
asset finalizer: commit asset: media committer: upsert media_assets:
asset committer: upsert location objectstore: ERROR: new row for relation
"asset_locations" violates check constraint
"asset_locations_location_kind_check" (SQLSTATE 23514)
```

Il job `script.generate` **termina SUCCEEDED**: il fallimento è per-asset e
viene assorbito dal retry del materializzatore.

## Evidenza misurata

`data/observability/api_requests.db.sqlite`, `run_operation_observations`,
`error_message LIKE '%location_kind_check%'`:

| Run | Ora | Tentativi | Somma `duration_ms` |
|---|---|---|---|
| `run_1796656448716963482_6891ce483341` | 15:14 | 176 | 113.187 |
| `run_1796658493024827925_48148614c3ee` | 15:48 | 176 | 100.418 |
| `run_1796659404078149851_3386dd6535e2` | 16:03 | 174 | 104.421 |
| `run_1796659909664467373_1c23c3a0fdf0` | 16:11 | 168 | 101.430 |
| `run_1796654654739630923_49831068765d` | 14:44 | 57 | 35.550 |
| 2026-12-05 (3 ore) | 13–16 | 101 | 59.022 |

Totale 2026-12-07: **751 tentativi, ~455 s** cumulati. Con 3 tentativi per
asset sono ~250 asset distinti, ~59 per run.

Conseguenza sul catalogo (PostgreSQL `pipelinegen_media`):

```
select count(*) from media_assets where media_type='image' and created_at > '2026-12-07T14:00';
→ 0
```

Ultime immagini scritte: 45 alle 16:00 del 6/12, 7 alle 17:00 del 6/12, 1 alle
08:00 del 7/12. Le run delle 14:44–16:11 non hanno scritto **nessuna** immagine,
benché `finalize` riporti 155–463 esiti `completed` (sono ri-commit idempotenti
di asset già esistenti, non immagini nuove).

## Causa radice (verificata sul codice)

1. `artifact_preparation.Prepare`, quando l'artefatto è `intermediate` e la
   policy non richiede Drive, restituisce
   `finalization.ObjectStoreLocation(artifact)`
   (`artifact_drive_policy.go:107-113`), che imposta:
   ```go
   Provider: "objectstore"
   ```
2. Il finalizer copia il **provider** nel **kind** della riga:
   ```go
   // asset_finalizer_committer.go:158-169
   locations = append(locations, persistence.LocationCommit{
       Kind:     artifact.Location.Provider,
       Provider: artifact.Location.Provider,
       ...
   ```
3. Il DB accetta solo tre valori:
   ```sql
   -- migrations/postgres/001_media_schema.sql
   location_kind TEXT NOT NULL
       CHECK (location_kind IN ('local', 'drive', 'object_storage'))
   ```
   Il valore canonico per l'object store è `object_storage`
   (`internal/kernel/asset/location.go:11`), non `objectstore`.
4. `persistence.CommitRequest.Validate()` **non valida le location**
   (`internal/capabilities/assets/persistence/committer.go:460`): il valore
   arriva a SQL senza essere canonicalizzato.
5. Sul Producer è attiva `PIPELINE_ARTIFACT_DRIVE_POLICY=deliverables`
   (env del processo, verificata): ogni immagine entità senza richiesta esplicita
   di Drive diventa `intermediate` e prende il percorso rotto.

La stessa transazione, dopo `FinalizeAsset`, accoderebbe il backup Drive
(`image.drive_delivery.requested`): poiché il commit fallisce prima, **nemmeno
l'archivio asincrono viene accodato**. Il commento del codice promette
«rendered from the local CAS, archived asynchronously»; oggi non accade né
l'una né l'altra cosa.

## Perché è P0 e non un warning

- Il requisito di prodotto è «libreria immagini permanente su Drive»: ogni run
  non aggiunge nulla e il backup non viene nemmeno pianificato.
- Il dedup per content address (`reusePublishedImageByContent`) interroga
  `media_assets`: se la riga non viene scritta, la run successiva **riscarica e
  riverifica** le stesse immagini (spreco a ogni run, non una volta sola).
- Il fallimento è invisibile nel risultato del job (`SUCCEEDED`): solo
  `run_operation_observations` lo mostra. Un audit che guarda i job non lo vede.

## Soluzione

**Eliminare la doppia verità provider/kind**, non aggiungere un altro valore al
CHECK:

1. Una sola funzione di mapping nel confine di persistenza:
   `locationKindForProvider(provider string) (asset.LocationKind, error)`:
   `google_drive`/`drive` → `drive`, `objectstore`/`object_storage` → `object_storage`,
   `local` → `local`; qualunque altro valore → errore tipizzato.
   Usarla in `buildCommitRequest` **e** in `CommitRequest.Validate()`.
2. `LocationCommit` valida il proprio `Kind` (fail-closed) prima che
   l'adapter SQL lo veda: un provider sconosciuto non deve arrivare al CHECK.
3. Test di contratto: per ogni `AssetLocation.Provider` prodotto nel repo, il
   `Kind` risultante è nell'insieme ammesso; test di integrazione PostgreSQL che
   committa un asset `intermediate` e verifica la riga `object_storage`.
4. Dopo il fix, ri-eseguire una run: deve comparire almeno un asset immagine
   nuovo e un evento `image.drive_delivery.requested` in outbox.

Non serve toccare `ObjectStoreLocation`: il provider resta la provenienza;
il `kind` è la categoria fisica e va derivato.

## Criteri di accettazione

- `grep -c location_kind_check` su `run_operation_observations` di una run nuova
  = **0**.
- `select count(*) from media_assets where media_type='image' and created_at > <start run>`
  ≥ numero di immagini materializzate nella run.
- Outbox PostgreSQL: gli asset immagini hanno un evento
  `image.drive_delivery.requested` `pending`/`completed`.
- I 250 asset delle run 14:44–16:11 restano fuori catalogo: vanno ri-materializzati
  (non recuperabili), quindi la verifica va fatta su una run nuova.

## Verifica

```bash
# dopo il deploy
sqlite3 -readonly data/observability/api_requests.db.sqlite \
  "select count(*) from run_operation_observations
   where error_message like '%location_kind_check%' and started_at > '<deploy>';"
# atteso: 0

# su PostgreSQL
select count(*) from media_assets where media_type='image' and created_at > '<start run>';
# atteso: > 0
```

## Rischi

- Il mapping sbagliato oggi è l'unica cosa che impedisce la scrittura: correggerlo
  aumenta il carico su PostgreSQL durante il voiceover. È carico dovuto, non
  aggiuntivo (i 3 retry spariscono).
- Le righe già scritte con kind non canonico non esistono (il CHECK le ha
  rifiutate), quindi non serve backfill.

## Esecuzione (2026-12-07 18:40–18:52 UTC)

| Modifica | File |
|---|---|
| `CanonicalLocationKind(provider)` — mapping unico `objectstore`/`filesystem`/`google_drive` → `local\|drive\|object_storage`, fail-closed su provider ignoto | `internal/kernel/asset/location.go` |
| il finalizer deriva il `Kind` dal provider invece di copiarlo | `internal/capabilities/assets/finalizer/asset_finalizer_committer.go` |
| `CommitRequest.Validate()` rifiuta ogni kind non canonico con `ErrAssetCommitLocationInvalid`, prima dell'adapter SQL | `internal/capabilities/assets/persistence/committer.go` |
| test di mapping, regressione del finalizer e validazione | `location_kind_test.go`, `asset_finalizer_committer_location_kind_test.go`, `asset_committer_ssot_test.go` |

Verifiche eseguite:

- `go test ./internal/kernel/asset ./internal/capabilities/assets/persistence ./internal/capabilities/assets/finalizer ./internal/capabilities/scripts` → **ok** (exit 0).
- `go build ./cmd/server` → ok; la stringa del sentinel è nel binario distribuito (`strings bin/pipelinegen | grep -c 'location kind is not a canonical asset location kind'` = **1**).
- deploy: `bin/pipelinegen` ricostruito e installato, `systemctl restart pipelinegen`, unit **active**, `/health` risponde (PID 881429).
- **prova PostgreSQL live in transazione con `ROLLBACK`**: con `location_kind='object_storage'` l'INSERT in `asset_locations` passa; con `'objectstore'` fallisce con `asset_locations_location_kind_check` (SQLSTATE 23514). Residuo in tabella dopo il rollback: **0** righe. È esattamente la coppia «valore prodotto dal fix / valore che violava il CHECK».

## Prova live (2026-12-07 19:12–19:29 UTC)

Due run reali sullo stesso payload a 6 scene, dopo il deploy del fix:

| Job | Finestra | Esito del job |
|---|---|---|
| `job_1796670757384889684_62f35900` | 19:12:37–19:18:45 | FAILED sul render remoto (`PACKET_COPY_FAILED`), **dopo** la fase immagini |
| `job_1796671353456245246_0bd0502c` | 19:22:33–19:29:05 | FAILED sullo stesso executor remoto |

Misure prese su PostgreSQL e sull'observability DB, con `created_at >= 19:10`:

| Criterio | Misura | Esito |
|---|---|---|
| `location_kind_check` nelle operation | **0** | ✅ |
| nuove righe `media_assets` immagine | **155** (tutte `source='internet_images'`) | ✅ |
| eventi `image.drive_delivery.requested` | **524** (373 `pending`, 138 `completed`, 13 `processing`) | ✅ |

Il fallimento finale è del renderer remoto (`video.assemble.copy.v1`: `PACKET_COPY_FAILED` in
`staging_copy_inputs`), non del percorso di commit degli asset: le 155 immagini e i 524
eventi Drive sono stati scritti prima. Il criterio «0 errori CHECK su run nuova» è
soddisfatto; il job rosso non riapre il P0.

## Stato

**CHIUSO** — mapping canonico + validazione fail-closed, e prova end-to-end su due run
nuove: 155 immagini catalogate, 524 eventi Drive, 0 violazioni del CHECK.
