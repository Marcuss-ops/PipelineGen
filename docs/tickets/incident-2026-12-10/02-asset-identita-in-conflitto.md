# 02 — Asset con identità in conflitto a `PUBLISHING_DOCUMENTS` (Belén/Stefano)

**Data:** 2026-12-10
**Priorità:** P1 (job editoriale fallito dopo il render, non ripartibile da solo)
**Area:** `finaljob` (compilazione piano), manifest overlay/documenti, catalogo
asset sul Master
**Stato:** **diagnosi completa + errore auto-diagnosticante** (`6f8b4b9d3`);
la riparazione dei dati va eseguita sul Master 51 perché il job è remoto.

## Evidenza

| Campo | Valore |
|---|---|
| Job | `job_1796922588028067028_c2ed34db` |
| Correlation | `belen-stefano-due-carriere-una-famiglia-pool18` |
| Run | `run_0e226ded-2da5-44fb-a314-c6ac45a626e6` |
| Stato | `FAILED` (dead letter), attempt 1/3 |
| Stage | `PUBLISHING_DOCUMENTS` |
| Asset | `04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480` |
| Scena | 34 |

Errore originale (job `jobs.db.sqlite`, tabella `jobs.error`):

```
remote final job: final_job scene 34: asset "04fc1e33..." was referenced
with conflicting identity (class=unknown stage=PUBLISHING_DOCUMENTS
code=PUBLISHING_DOCUMENTS_FAILED)
```

L'errore **non diceva** quale delle due identità fosse sbagliata: il job è
morto dopo aver reso la scena 34, quindi il costo del render è già stato
pagato.

## Cosa è stato verificato

1. Il job esiste in `data/jobs/jobs.db.sqlite` (status `FAILED`, creato
   17:09:48Z, aggiornato 17:15:41Z).
2. Lo SHA **non** è in `job_payloads.payload` né in `job_results`: l'identità
   viene costruita a runtime dal piano/ manifest, non è scritta nel payload
   originale. Per questo non basta correggere il payload e rilanciare.
3. Lo SHA **non** è nel `media.db.sqlite` locale (`media_assets.binary_sha256`,
   `content_sha256`, `asset_artifacts.file_sha256`): l'oggetto è un artefatto
   di overlay/render remoto, non una clip del catalogo locale.
4. La causa cade in `finalJobPlanAssets.add`
   (`internal/capabilities/scripts/finaljob/final_job_compiled_plan_assets.go`):
   lo stesso `AssetID` è stato aggiunto due volte con `sha256`, `size_bytes` o
   `kind` diversi. Le due referenze possono venire da fasi diverse (scena stock
   vs riga overlay/documento).

## Fix già applicato: errore che nomina entrambe le identità

Commit `6f8b4b9d3` (`refactored`). Il messaggio ora è:

```
asset "<id>" was referenced with conflicting identity:
prior{sha256=<...> size_bytes=<N> kind=<video|image|...> key=<locator>}
current{sha256=<...> size_bytes=<N> kind=<...> key=<locator>}
```

Test: `TestPlanAssetsConflictNamesBothIdentities` in
`final_job_compiled_plan_assets_identity_test.go` (verde con
`go test ./internal/capabilities/scripts/finaljob/ -run TestPlanAssets`).

**Aggiornamento 17:39 UTC — attenzione alla concorrenza.** Una sessione Codex
concorrente ha distribuito `6bbb83719` dal worktree
`/tmp/pipelinegen-stock-dedupe`. Quel commit contiene un messaggio
**equivalente** (stessi quattro campi) ma non il nostro test né gli altri fix;
non è un discendente di `6f8b4b9d3`. Quindi il messaggio dettagliato è già
live in forma equivalente, ma il Producer **non** è la nostra build mainline.
Prima di ritentare il job, verificare `/ready.build.git_sha` e non sovrascrivere
il debug mentre la sessione Codex sta lavorando: coordinarsi e poi deployare
`6f8b4b9d3` (o successivo) da `main`.

## Procedura di riparazione, passo per passo

Tutti i comandi sono read-only finché non è indicato `BEGIN`. Eseguire sul
Master 51 (o sull'host che ha prodotto il run), non sul Producer.

### 1. Aprire il run e leggere le due identità

Con il binario nuovo, ritentare il job (o un replay del payload) e copiare
l'errore completo. Se non si vuole ritentare subito, cercare il manifest del
run:

```bash
# placeholder: la radice dati del DataServer sul Master
ROOT=/var/lib/velox            # adattare a VELOX_DATA_DIR
find "$ROOT" -type f \( -name '*.json' -o -name '*.jsonl' \) \
  -newermt '2026-12-10 17:00' | xargs grep -l '04fc1e33' 2>/dev/null | head
```

Nel manifest devono comparire due referenze con lo stesso `asset_id` e
metadati fisici diversi. Annotare: SHA, `size_bytes`, `kind`, `key` di
entrambe.

### 2. Stabilire quale identità descrive i byte veri

Se il file è raggiungibile:

```bash
F=/percorso/del/file
stat -c '%s %n' "$F"
sha256sum "$F"
file --mime-type "$F"
```

Confrontare con le due identità. Casi:

- **Una sola corrisponde** → l'altra referenza è stantia: passare al punto 3.
- **Nessuna corrisponde** → il file è stato sostituito/corrotto: risegnare
  l'artefatto (render/overlay) e non modificare il catalogo per farlo
  combaciare.
- **Entrambe corrispondono a file diversi con lo stesso SHA** → collisione o
  copia incolla di un `asset_id`: errore di identità, non di metadati.
  Risegnare l'asset con un ID distinto; non scegliere arbitrariamente.

### 3. Riparare la riga di catalogo (solo se i byte sono corretti)

Trovare l'asset per SHA:

```sql
-- DB del Master; il nome del file dipende dalla configurazione
SELECT id, binary_sha256, content_sha256, asset_kind, media_type
FROM media_assets
WHERE binary_sha256 = '04fc1e33...' OR content_sha256 = '04fc1e33...';

SELECT asset_id, location_kind, uri, mime_type, file_size_bytes, content_sha256
FROM asset_locations
WHERE content_sha256 = '04fc1e33...'
   OR asset_id IN (SELECT id FROM media_assets WHERE binary_sha256 = '04fc1e33...');
```

Se `file_size_bytes` o `mime_type` sono sbagliati e il file è quello giusto:

```sql
BEGIN IMMEDIATE;
UPDATE asset_locations
   SET file_size_bytes = <size_reale>,
       mime_type = '<mime_reale>',
       updated_at = datetime('now')
 WHERE asset_id = '<asset_id>'
   AND location_kind = '<local|drive|object_storage>';
COMMIT;
```

Se `media_assets.asset_kind` è sbagliato (es. un documento marcato `video`),
correggerlo nella stessa transazione. **Non** aggiornare lo SHA a mano: è la
chiave di verifica, non un'etichetta.

### 4. Se il problema è il manifest, non il catalogo

Se l'identità sbagliata arriva da una riga di overlay/documento (il `key`
lo dice, es. `overlay:...`), correggere il manifest o rigenerare l'artefatto.
Aggiornare il DB per farlo combaciare con un manifest sbagliato sposta il
problema al job successivo.

### 5. Ritentare

Il payload è immutabile e il piano viene ricompilato al nuovo hand-off:

1. Quando la sessione Codex ha finito, deployare `main` con `6f8b4b9d3`
   (errore dettagliato + test). Il live `6bbb83719` ha già un messaggio
   equivalente, quindi si può leggere l'errore anche prima del rebuild.
2. Ritentare lo stesso job dal meccanismo di replay usato per gli altri
   `FAILED` (nuova run, stessa correlation).
3. Se il job è in dead letter, usare la procedura di replay già adottata per
   `run_resource_*`; non modificare `jobs.status` a mano.

### 6. Verifica di chiusura

- L'errore `conflicting identity` non compare.
- La scena 34 compare nell'output pubblicato.
- `job_results` contiene l'artefatto finale con lo SHA atteso.
- I documenti della fase `PUBLISHING_DOCUMENTS` sono consegnati.
- Il job passa a `SUCCEEDED` (o arriva a un errore **diverso**, che va
  trattato come nuovo ticket).

## Prevenzione (lavoro successivo, non ancora implementato)

1. Validare l'identità **prima** del render: due referenze dello stesso
   `asset_id` con metadati fisici diversi devono fallire al preflight, non
   dopo la scena 34.
2. Un verificatore di catalogo che confronti `asset_locations.file_size_bytes`
   con `stat`/HEAD del file e segnali le righe stantie.
3. Un test end-to-end con due referenze reali (stock scene + overlay) che
   condividono l'ID ma non i metadati.

## Riferimenti

- Fix diagnostico: `6f8b4b9d3`.
- Test: `internal/capabilities/scripts/finaljob/final_job_compiled_plan_assets_identity_test.go`.
- Codice: `final_job_compiled_plan_assets.go` (`finalJobPlanAssets.add`).
