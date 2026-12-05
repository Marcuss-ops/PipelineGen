# [P1] Estrazione Drive file ID duplicata con regex bare in path distruttivi

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 5 — utility e duplicazioni / duplicazione semantica
**Owner suggerito:** `internal/capabilities/assets/deletion`, `internal/capabilities/jobs/handlers`, `cmd/admin/internal/audit`
**Rischio regressione:** Medio (i path di delete cambiano il modo di risolvere l'ID)

## Evidenze

Parser canonico (unico, validato, con errori tipizzati):

- `pkg/urlutil/urlutil.go:90` — `FileIDFromDriveLink(rawLink string) (string, error)`:
  - valida `host == "drive.google.com"` (`:110`);
  - gestisce `/file/d/<id>` (`:115`);
  - gestisce `/uc?id=` e `/open?id=` (`:128`);
  - **rifiuta** le URL di cartella (`/drive/folders/`, `:136-137`).
- `internal/kernel/driveurl/driveurl.go:15-19` — `FileIDFromLink` delega a `urlutil` (ri-esportazione, non seconda implementazione).

Reimplementazioni con regex bare, in file che decidono **cosa cancellare**:

- `internal/capabilities/assets/deletion/complete_asset.go:16-18`

  ```go
  // Re-declared here (same regex as drive_delete.go::driveLinkFileIDPattern) so the deletion
  // service's extractDriveFileID helper is self-contained.
  var driveLinkFileIDPattern = regexp.MustCompile(`/d/([A-Za-z0-9_-]+)`)
  ```

  (il commento **ammette esplicitamente** la duplicazione)

- `internal/capabilities/jobs/handlers/drive_delete_drive.go:16` — stesso regex; `:20` `extractDriveFileID(clip *asset.Asset)`.
- `cmd/admin/internal/audit/clip_drive_audit.go:518` — terzo parser, a string slicing (`/file/d/` + `id=`), con semantica propria.

Altre estrazioni ad-hoc dello stesso fatto:

- `internal/capabilities/assets/providers/stock/stockpipeline/staging.go:100` delega a `urlutil` (corretto);
- `internal/capabilities/assets/texttracks/backfill_acquire.go:163` (`extractDriveFileID(*asset.Asset)`), `:258` (`extractVideoID`), `:294` (`youtubeVideoID`).

## Perché è un problema architetturale

Il regex `/d/([A-Za-z0-9_-]+)` non valida l'host e non copre le forme `?id=`. La differenza non è teorica:

1. Un asset il cui unico link è un `https://drive.google.com/uc?id=<ID>` (download link) produce `""` con il regex, mentre `urlutil` restituisce `<ID>`.
2. Un URL non-Drive che contiene un segmento `/d/<x>` (path arbitrario) produce un ID con il regex e viene **rifiutato** da `urlutil`.

Nel path `DriveDeleteHandler`/`CompleteAsset` questo ID decide quale file remoto viene cancellato o verificato come cancellato. Due parser con semantica diversa sullo stesso input sono la definizione di **semantic drift** su un confine distruttivo: un test che copre solo uno dei due non vede l'altro.

Il commento in `complete_asset.go` ("Re-declared here … self-contained") è la prova che la duplicazione è stata una scelta, non una svista: esattamente il tipo di eccezione che la governance dovrebbe rifiutare.

## Fatto duplicato / owner

| Implementazione | Forme supportate | Host validato | Cartelle |
|---|---|---|---|
| `urlutil.FileIDFromDriveLink` | `/file/d/`, `/uc?id=`, `/open?id=`, ID bare | sì | rifiutate |
| `deletion/driveLinkFileIDPattern` | `/d/` | no | non distinte |
| `jobs/handlers.driveLinkFileIDPattern` | `/d/` | no | non distinte |
| `cmd/admin/audit` slicing | `/file/d/`, `id=` | no | non distinte |

**Owner canonico raccomandato:** `pkg/urlutil.FileIDFromDriveLink` (raggiungibile via `kernel/driveurl.FileIDFromLink`).

## Intervento consigliato

1. Sostituire i tre parser bare con `driveurl.FileIDFromLink` / `urlutil.FileIDFromDriveLink`.
2. Nei path di delete, trattare l'errore di parsing come **fail-closed** (errore tipizzato, nessuna cancellazione), non come `""`.
3. Aggiungere un test tabellare unico (in `pkg/urlutil`) con tutte le forme, e test nei due handler che usino gli stessi casi.
4. Aggiungere un gate `percheck` che vieti `regexp.MustCompile` su `/d/` fuori da `pkg/urlutil` (stesso pattern dei gate esistenti sui literal di identità).

## Cosa eliminare dopo la migrazione

- `internal/capabilities/jobs/handlers/drive_delete_drive.go:16`
- `internal/capabilities/assets/deletion/complete_asset.go:16-18`
- Il corpo di `cmd/admin/internal/audit/clip_drive_audit.go:518-540`
- Gli helper `extractDriveFileID` locali che restano wrapper di una riga (o li si tiene come adapter documentati, senza regex).

## Verifica

```text
go test ./pkg/urlutil/ ./internal/capabilities/assets/deletion/ ./internal/capabilities/jobs/handlers/ -count=1
# test negativo: link `/uc?id=ABC` e `https://example.com/d/ABC` devono produrre lo stesso esito in tutti i path
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Un solo proprietario del parsing Drive: `driveurl.FileIDFromAssetLinks(explicitID, links...)` con il sentinel `ErrDriveLinkUnparseable`; `urlutil.ErrNotDriveURL` distingue "non è un URL Drive" (skip legittimo) da "è Drive ma non parsabile" (fail-closed). I tre siti distruttivi (`complete_asset.go`, `drive_delete_drive.go`, `clip_drive_audit.go`) delegano al resolver e `extractDriveFileID` ora restituisce `(string, error)`: un link Drive malformato non può più degradare in "niente da cancellare".

**Verifica eseguita.**

```text
go test ./internal/kernel/driveurl/ ./pkg/urlutil/ ./internal/capabilities/... -count=1   → ok
nuovo test: TestFileIDFromAssetLinks (esplicito, link, non-Drive, malformato)
```
