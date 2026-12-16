# Ticket 07 — Violazione `percheck_media_identity_no_location_fields` (`RenderArtifact.LocalPath` e 250 debiti preesistenti)

**Stato:** PATCHATO per la regressione (commit `0067bc223`: `RenderArtifact.LocalPath` marcato `json:"-"` con `TestRenderArtifactLocalPathIsRuntimeOnly`); pattern `ContentIdentity` vs `RuntimeLocation`/`AssetLocator` documentato; **Wave 1 e Wave 2 eseguite il 2026-12-16: ratchet 250 → 164 (-86 campi), `RenderArtifact.LocalPath` rimosso anche in memoria; restano 164 campi in 99 struct su 82 file da drenare (piano: [Ticket 14](14-media-identity-residuo-164-indice-e-piano.md), [Ticket 15](15-media-identity-wire-json-91.md), [Ticket 16](16-media-identity-runtime-untagged-73.md), [Ticket 17](17-media-identity-governance-esenzioni-followup.md))**
**Priorità:** P1 (ogni nuova struct media rischia di rompere `cmd/archcheck` se non si separa identità da localizzazione)
**Area:** Kernel / Contratti Media / Governance Architetturale (`internal/kernel/script/renderqueue`, `internal/capabilities/delivery`, `internal/platform/drive`, `internal/capabilities/assets`)

---

## 1. Sintomo osservato ed evidenze

Durante `make verify-main` sul worktree di rilascio (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 82568 e 84343):
```text
percheck_media_identity_no_location_fields error
media identity gate GREW from 250 to 251: a struct that carries a content address must not also carry a location or producer-local field (godlike/06, one owner per fact)
```
La regressione era stata introdotta aggiungendo `LocalPath` serializzato JSON su `renderqueue.RenderArtifact` accanto al digest `SHA256` / `AssetID`.
Inoltre, il log di `cmd/archcheck` (righe 82227–82330) espone **250 violazioni preesistenti** nello stesso ratchet (es. `PublishRequest`, `PutFileRequest`, `ReconcileAction`, `Record`, `RegisterClipResult`, `RemoteFinalJobResult`, `StockCandidate`, `View`, `overlayPlannedEntityImage`).

---

## 2. Causa radice

1. **Confusione tra identità immutabile e posizione fisica effimera:** in una pipeline distribuita (Producer locale + Worker remoto + Master + Google Drive + CAS locale), un file locale (`LocalPath`) o un link Drive (`DriveFileID`/`DriveLink`) **non è un'identità**: cambia tra un host e l'altro, scade o viene spostato dal GC. L'unica identità immutabile è `(AssetID, ContentSHA256, SizeBytes)`.
2. **Scorciatoia nei contratti di passaggio:** invece di risolvere la posizione fisica tramite un `AssetLocator` al momento dell'I/O, molte struct trasportano sia `AssetID`/`SHA256` sia `LocalPath`/`DriveFileID`, creando **due fonti di verità per lo stesso fatto** (se `LocalPath` punta a byte diversi da `SHA256`, o se il checkpoint viene ripreso su un altro host, il sistema si rompe o usa byte sbagliati).
3. **`json:"-"` è solo un tampone:** impedisce che `LocalPath` finisca sul wire/checkpoint, ma lascia ancora un campo di posizione agganciato allo struct di identità in memoria.

---

## 3. Serve un cambiamento strutturale?

**SÌ — progressivo ma strutturale.**
Il ratchet `percheck_media_identity_no_location_fields` esiste proprio per impedire nuova crescita del debito. Serve una convenzione chiara e un tipo `ResolvedLocation` separato per eliminare nuovi campi `LocalPath`/`DriveFileID` dai contratti di identità e drenare gradualmente le 250 violazioni esistenti (che alimentano anche `warning_budget`).

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Consolidamento immediato (zero regressioni)
1. Assicurarsi che il fix del commit `0067bc223` (`RenderArtifact.LocalPath` con `json:"-"` + `internal/kernel/script/renderqueue/contract_localpath_test.go`) venga consolidato su `main` (Ticket 11).
2. Verificare che `go run ./cmd/archcheck` riporti esattamente `250` (mai `> 250`) su `percheck_media_identity_no_location_fields`.

### Fase B — Introduzione del pattern strutturale `ContentRef` vs `LocatedArtifact`
1. **Separare i tipi nei confini `kernel` / `capabilities`:**
   - `ContentIdentity` (persistibile, serializzabile JSON, chiave di cache/checkpoint): `AssetID`, `SHA256`, `SizeBytes`, `ProfileID`. **Zero campi `LocalPath`, `DriveFileID`, `DriveLink`, `DownloadLink`.**
   - `RuntimeLocation` (solo in memoria nel layer `platform` / I/O adapter): `LocalPath`, `DriveFileID`, `HTTPURL`, `VerifiedAt`.
   - Quando un handler I/O ha bisogno sia dell'identità sia del path, usa un wrapper esplicito di bordo `Located[T]{Identity T, Location RuntimeLocation}` (non aggiungendo `LocalPath` a `T`) oppure risolve il path al volo tramite `AssetLocator.ResolveLocal(ctx, identity.AssetID, identity.SHA256)`.
2. **Eliminare `RenderArtifact.LocalPath` anche in memoria:**
   - Sostituire i pochi call-site che leggono `artifact.LocalPath` con una chiamata al `CASStore.PathForDigest(artifact.SHA256)` (o passare un map effimero `localPathsByDigest map[string]string` nel contesto del run locale).
   - **Fatto (2026-12-16):** campo rimosso da `renderqueue.RenderArtifact`; `finalJobRenderArtifactRef` verifica l'oggetto senza path e `ensureCertifiedFinalJobObjectStored` non accetta più path locali. Il recupero dei byte locali resta sul confine che possiede il file (`publishFinalJobLocalObject`/`PublishFinalJobLocalObjectVerified`, usati da `RenderedClipAssetRef` via `LocalizedRenderResult.LocalPath`).

### Fase C — Drenaggio pianificato del debito (250 → 0 per area)
Aggredire in wave separate (con riduzione automatica del ratchet a ogni wave):
1. **Wave 1 (Delivery & Drive):** `internal/capabilities/delivery/types.go` (`PublishRequest`), `internal/platform/drive/publisher_types.go` (`PutFileRequest`), `internal/capabilities/assets/sourcing/youtube/usecase/publish_drive.go`.
2. **Wave 2 (SQLite / Registry repositories):** `voiceovers_repository.go` (`Record` — 4 violazioni in un solo struct), `reconciliation_plan.go`, `sourcing/types.go`.
3. **Wave 3 (Scripts / FinalJob / Stock):** `RemoteFinalJobResult`, `StockCandidate`, `overlayPlannedEntityImage`.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `TestRenderArtifactLocalPathIsRuntimeOnly` presente e verde su `main`; `percheck_media_identity_no_location_fields` ≤ 164. (Test verde in `internal/kernel/script/renderqueue`; `go run ./cmd/archcheck` esce 0 con `has_hard_gate_hits=false`, baseline 164 rispettata.)
- [x] `RenderArtifact` non trasporta `LocalPath` sul wire/checkpoint e i consumer risolvono i byte tramite digest/CAS. (Campo `LocalPath` rimosso dal tipo; `TestRenderArtifactLocalPathIsRuntimeOnly` verifica via reflection e JSON wire che il campo non esista; il republish oggettistico verifica SHA-256 e size e usa lo SHA come chiave `/objects/<sha>`.)
- [x] Documentato il pattern `ContentIdentity` vs `AssetLocator` per evitare future regressioni durante i fix di pipeline. (Vedi sezione “Pattern identità vs posizione” sotto.)
- [x] Ogni wave di pulizia abbassa effettivamente il contatore del ratchet in `cmd/archcheck`. (Wave 1: 250 → 219, 31 campi su DTO in-process marcati `json:"-"`; Wave 2: 219 → 164, 55 campi su righe/cache/port/result interni marcati `json:"-"`; `go run ./cmd/archcheck` esce 0 senza warning media-identity. Restano 164 campi in 99 struct su 82 file: piano operativo dettagliato nei ticket 14 (indice e wave), 15 (91 campi su payload JSON/wire), 16 (73 campi untagged) e 17 (governance, esenzioni, follow-up).)

## Follow-up

Il residuo di 164 campi in 99 struct su 82 file è pianificato in:
- [Ticket 14](14-media-identity-residuo-164-indice-e-piano.md) — indice, modello target e wave 3–6 con conteggi attesi;
- [Ticket 15](15-media-identity-wire-json-91.md) — 91 campi su payload JSON/wire (55 struct);
- [Ticket 16](16-media-identity-runtime-untagged-73.md) — 73 campi untagged (44 struct);
- [Ticket 17](17-media-identity-governance-esenzioni-followup.md) — esenzioni per struct, vocabolario (`DriveFolderID`), follow-up Wave 1+2.

---

## Pattern identità vs posizione

I contratti di identità persistenti o serializzati (`ContentIdentity`: `AssetID`, `SHA256`, `SizeBytes`, `ProfileID`) non devono contenere campi di posizione (`LocalPath`, `DriveFileID`, `DriveLink`, `DownloadLink`). La posizione fisica è un fatto effimero di runtime: risiede in `RuntimeLocation` nel layer `platform`/adapter e viene risolta al momento dell'I/O tramite `AssetLocator`/CAS (`SHA256` → `StorageKey` `/objects/<sha>` o percorso locale verificato). Quando un handler di bordo deve trasportare entrambi, usa un wrapper esplicito `Located[T]{Identity T, Location RuntimeLocation}` invece di aggiungere `LocalPath` a `T`. Per i campi runtime transitori già esistenti che attraversano un boundary usare `json:"-"`, come `RenderArtifact.LocalPath`; i test di forward-prevention devono verificare che il campo non compaia sul wire. Ogni nuova violazione di `percheck_media_identity_no_location_fields` oltre il baseline corrente va rifiutata; quando una wave rimuove campi, abbassare `mediaIdentityBaselineOffenses` nello stesso change.
