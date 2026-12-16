# Ticket 16 — 73 campi location untagged su struct interne/checkpoint (44 struct)

**Stato:** APERTO — debito residuo misurato il 2026-12-16 dopo Wave 1+2 (baseline 164)
**Priorità:** P1 (campi esportati senza `json:"-"`: possono essere serializzati di default o attraversare port interni)
**Area:** Port, repository, comandi e risultati in-process (`internal/capabilities/**`, `internal/kernel/**`, `cmd/admin/**`)

---

## 1. Sintomo ed evidenze

Il gate segnala **73 campi location senza `json:"-"`** in **44 struct**. A differenza del [Ticket 15](15-media-identity-wire-json-91.md) questi campi non hanno un tag JSON esplicito: in Go un campo esportato senza tag **viene comunque serializzato con il proprio nome** da `encoding/json`, quindi è potenzialmente reachable; in altri casi la struct è un comando/port solo in memoria ma mescola comunque identità e posizione.

Casi rappresentativi:

- `localization/renderer.go` (`RenderFacts` L45) e `localization/compiler.go` (`SourceFacts` L53): `SHA256+LocalPath`, `AssetID+LocalPath`.
- `cliprender/prepared.go` (`AssetRef` L26–27, `MaterializedAsset` L47/L60): `AssetID+LocalPath+DriveFileID`.
- `cliprender/subtitle.go` (`SubtitleArtifact` L50/L57/L58): `SHA256` + tre location.
- `scripts/adapters/processor/reconciliation/reconciliation_plan.go` (`ReconcileAction` L32): `AssetID+DriveFileID` in un piano di azioni.
- `kernel/script/spec/asset_location_verification.go` (`AssetLocationChange` L157–158): `AssetID+DriveFileID+DriveLink`.
- `voiceover/service/result.go` (`VoiceoverItemResult` L147–181): `ContentSHA256` + quattro location.
- `platform` stock: `StockArtifact`, `ChunkState`, `MetadataState`, `Artifact`, `Metadata`, `Entry`.

## 2. Causa radice

Sono gli stessi due fatti mescolati del [Ticket 07](07-media-identity-vs-location-debito-architetturale.md), ma in struct che non hanno un contratto JSON dichiarato. Nessuno le ha mai classificate: a volte sono port in-process (dove il tag `json:"-"` sarebbe innocuo ma non risolve la proprietà del dato), a volte sono record di persistenza/cache o risultati di render che poi finiscono in un JSON per default.

## 3. Elenco completo (73 campi, 44 struct)

Legenda: `identità+location` con riga; ogni voce è una violazione del gate (campo untagged).

| File | Struct | Campi location |
| --- | --- | --- |
| `internal/capabilities/acquisition/port.go` | `PrepareContext` | `SHA256+LocalPath` (L180) |
| `internal/capabilities/ai/semantic/types.go` | `WriteRequest` | `AssetID+LocalPath` (L132) |
| `internal/capabilities/assets/persistence/committer.go` | `CommitRequest` | `AssetID+LocalPath` (L83), `AssetID+DownloadLink` (L87) |
| `internal/capabilities/assets/persistence/mutator.go` | `AssetPatch` | `AssetID+DriveFileID` (L48), `+DriveLink` (L49), `+DownloadLink` (L50), `+LocalPath` (L51) |
| `internal/capabilities/assets/persistence/mutator.go` | `DriveLocationPatch` | `AssetID+DriveFileID` (L84), `AssetID+DriveLink` (L85) |
| `internal/capabilities/assets/providers/stock/enrichment/handler.go` | `AssetRow` | `ContentSHA256+DriveFileID` (L93) |
| `internal/capabilities/assets/providers/stock/stockpipeline/core/batch_repository.go` | `StockArtifact` | `SHA256+LocalPath` (L123), `+DriveFileID` (L126), `+DriveLink` (L128) |
| `internal/capabilities/assets/providers/stock/stockpipeline/core/finalizer_gates.go` | `ChunkState` | `SHA256+LocalPath` (L140) |
| `internal/capabilities/assets/providers/stock/stockpipeline/core/finalizer_gates.go` | `MetadataState` | `SHA256+LocalPath` (L250) |
| `internal/capabilities/assets/providers/stock/stockpipeline/finalize/finalize.go` | `Artifact` | `SHA256+LocalPath` (L27) |
| `internal/capabilities/assets/providers/stock/stockpipeline/finalize/finalize.go` | `Metadata` | `SHA256+LocalPath` (L60) |
| `internal/capabilities/assets/providers/stock/stockpipeline/sourcecacheport/port.go` | `Entry` | `ContentSHA256+LocalPath` (L40) |
| `internal/capabilities/assets/soundeffect/ports.go` | `MetadataWriteRequest` | `AssetID+LocalPath` (L40) |
| `internal/capabilities/assets/sourcing/ports.go` | `ExistingClip` | `ContentSHA256+LocalPath` (L99), `+DriveLink` (L100), `+DriveFileID` (L101) |
| `internal/capabilities/assets/sourcing/ports.go` | `FetchedAsset` | `AssetID+LocalPath` (L18) |
| `internal/capabilities/assets/sourcing/types.go` | `RegisterClipResult` | `ContentSHA256+DriveLink` (L83), `+DriveFileID` (L84), `+LocalPath` (L89) |
| `internal/capabilities/assets/sourcing/youtube/register_helpers.go` | `buildResultInput` | `ContentSHA256+LocalPath` (L454) |
| `internal/capabilities/assets/texttracks/acquire.go` | `AcquireCommand` | `AssetID+LocalPath` (L100), `AssetID+DriveFileID` (L103) |
| `internal/capabilities/assets/texttracks/ass_materializer.go` | `SubtitleMaterializerOutput` | `ContentSHA256+LocalPath` (L45) |
| `internal/capabilities/cliprender/ports_publish.go` | `OverlaySegment` | `SHA256+LocalPath` (L186) |
| `internal/capabilities/cliprender/ports_publish.go` | `RenderPublishResult` | `AssetID+DriveFileID` (L29), `AssetID+DriveLink` (L30) |
| `internal/capabilities/cliprender/prepared.go` | `AssetRef` | `AssetID+LocalPath` (L26), `AssetID+DriveFileID` (L27) |
| `internal/capabilities/cliprender/prepared.go` | `MaterializedAsset` | `AssetID+LocalPath` (L47), `AssetID+DriveFileID` (L60) |
| `internal/capabilities/cliprender/subtitle.go` | `SubtitleArtifact` | `SHA256+LocalPath` (L50), `+DriveFileID` (L57), `+DriveLink` (L58) |
| `internal/capabilities/clips/ports.go` | `ClipMetaWriteRequest` | `AssetID+LocalPath` (L75) |
| `internal/capabilities/clips/ports.go` | `ClipVoiceoverRecordDTO` | `ContentSHA256+LocalPath` (L106), `+DriveFileID` (L110), `+DriveLink` (L111), `+DownloadLink` (L112) |
| `internal/capabilities/clips/reupload_usecase.go` | `ReuploadResult` | `ContentSHA256+DriveLink` (L64) |
| `internal/capabilities/clips/upload/result.go` | `UploadClipResult` | `ContentSHA256+DriveLink` (L28), `+DriveFileID` (L29), `+LocalPath` (L34) |
| `internal/capabilities/images/entitycatalog/verified_asset_registry.go` | `VerifiedAsset` | `AssetID+LocalPath` (L55) |
| `internal/capabilities/images/search/spec_aliases.go` | `RetrievalSearchResult` | `AssetID+DriveLink` (L28) |
| `internal/capabilities/indexing/backfill/backfill.go` | `Candidate` | `ContentHash+LocalPath` (L105) |
| `internal/capabilities/localization/compiler.go` | `SourceFacts` | `AssetID+LocalPath` (L53) |
| `internal/capabilities/localization/drive_upload.go` | `DriveUploadInput` | `ContentHash+LocalPath` (L30) |
| `internal/capabilities/localization/drive_upload.go` | `SubtitleUploadInput` | `ContentHash+LocalPath` (L39) |
| `internal/capabilities/localization/render_reuse.go` | `ReusedRenderArtifact` | `SHA256+DriveFileID` (L101), `SHA256+DriveLink` (L102) |
| `internal/capabilities/localization/renderer.go` | `RenderFacts` | `SHA256+LocalPath` (L45) |
| `internal/capabilities/localization/subtitle_wire.go` | `SubtitleAsset` | `SHA256+LocalPath` (L54) |
| `internal/capabilities/overlays/planner_input.go` | `ImageCandidate` | `AssetID+LocalPath` (L28) |
| `internal/capabilities/scripts/adapters/processor/reconciliation/reconciliation_plan.go` | `ReconcileAction` | `AssetID+DriveFileID` (L32) |
| `internal/capabilities/voiceover/service/result.go` | `VoiceoverItemResult` | `ContentSHA256+DriveFileID` (L147), `+DriveLink` (L150), `+LocalPath` (L154), `+DownloadLink` (L181) |
| `internal/capabilities/youtube/dto/types.go` | `ClipAsset` | `ContentSHA256+LocalPath` (L621) |
| `internal/capabilities/youtube/dto/types.go` | `ProcessSegmentResult` | `ContentSHA256+DriveFileID` (L490), `ContentSHA256+DriveLink` (L491) |
| `internal/kernel/asset/detail/clips_core.go` | `ClipManifestItem` | `ContentSHA256+LocalPath` (L96), `ContentSHA256+DriveLink` (L97) |
| `internal/kernel/script/spec/asset_location_verification.go` | `AssetLocationChange` | `AssetID+DriveFileID` (L157), `AssetID+DriveLink` (L158) |

## 4. Triage obbligatorio e soluzione per classe

Per ogni struct classificare prima il confine reale (cercare `json.Marshal`, `encoding/gob`, scan SQL, uso come payload HTTP/outbox):

### Classe A — Comandi/port in-process (nessuna serializzazione)

`PrepareContext`, `WriteRequest`, `CommitRequest`, `AssetPatch`, `DriveLocationPatch`, `MetadataWriteRequest`, `AcquireCommand`, `ClipMetaWriteRequest`, `DriveUploadInput`, `SubtitleUploadInput`, `SourceFacts`, `RenderFacts`, `ImageCandidate`, `buildResultInput`, `SubtitleMaterializerOutput`, `OverlaySegment`, `AssetRef`, `MaterializedAsset`.

1. Togliere i campi location dalla struct di comando/identità. Passare la posizione con un wrapper `Located[ContentRef]{Ref, Location}` come parametro esplicito, oppure farla risolvere al confine via `AssetLocator.ResolveLocal(ctx, ref)`.
2. Se un campo deve restare nella struct per brevità transitoria, marcarlo `json:"-"` **solo** dopo aver aggiunto un test che serializza lo struct e verifica che il campo non compaia. In tal caso il calo del ratchet è valido, ma va registrato come debito di follow-up (Ticket 17): la separazione strutturale resta da fare.
3. Nei `*Patch` (`AssetPatch`, `DriveLocationPatch`) l'identità dell'asset è il soggetto della patch; la nuova location è il valore della patch: separare `Target ContentRef` da `Location RuntimeLocation` (in `DriveLocationPatch` il campo `AssetID` sparisce dal patch e va nel comando/DTO esterno).

### Classe B — Record di persistenza/cache/checkpoint

`ExistingClip`, `FetchedAsset`, `RegisterClipResult`, `AssetRow`, `StockArtifact`, `ChunkState`, `MetadataState`, `Artifact`, `Metadata`, `Entry`, `ReusedRenderArtifact`, `VerifiedAsset`, `ClipVoiceoverRecordDTO`, `ProcessSegmentResult`, `ClipManifestItem`.

1. Il record persistito conserva solo `ContentRef` (`AssetID`, `SHA256`, `SizeBytes`). La location vive in `asset_locations` (per Drive) o nel CAS locale (per il path) e non viene serializzata nel record di identità.
2. Dove la cache ha bisogno del path per velocizzare, usare una mappa/chiave separata (`map[digest]path` in un tipo `RuntimeLocationCache`) con scadenza, non un campo nello struct di identità.
3. Aggiornare i repository SQLite/Postgres e i decoder: se una vecchia riga contiene `local_path`, leggerlo in un DTO legacy e verificarlo contro `sha256` prima dell'uso; non riscriverlo.
4. `RegisterClipResult` e `ProcessSegmentResult` sono risultati di registrazione/elaborazione: esporre `ContentRef` e, se serve, `Location *RuntimeLocation` separato; aggiornare i chiamanti.

### Classe C — Risultati di render/publish/upload e piani di riconciliazione

`RenderPublishResult`, `SubtitleArtifact` (cliprender), `UploadClipResult`, `ReuploadResult`, `RetrievalSearchResult`, `VoiceoverItemResult`, `ClipAsset`, `ReconcileAction`, `AssetLocationChange`.

1. `RenderPublishResult`, `UploadClipResult`, `ReuploadResult`, `VoiceoverItemResult`: il risultato dichiara l'identità (`AssetID`/`ContentSHA256`) e un `Location *RuntimeLocation` separato, oppure solo l'identità se il chiamante risolve via locator.
2. `ReconcileAction`: il piano deve separare l'asset soggetto (`AssetRef`) dalla azione/location attesa; `AssetID+DriveFileID` nello stesso struct è il caso d'uso di `Located[ContentRef]` o di due campi tipizzati.
3. `AssetLocationChange`: è literalmente un cambio di location. Deve diventare `{ Ref ContentRef; Location RuntimeLocation }` con l'identità annidata nel ref, non `AssetID`+location piatti.
4. `ClipVoiceoverRecordDTO`: è il DTO più denso (4 location): applicare la stessa separazione in blocco `location` e aggiornare i consumer della clip.
5. `SubtitleArtifact` (cliprender) e `SubtitleAsset`: contengono `SHA256` + location: rimuovere `LocalPath`/`Drive*` dal tipo e risolvere il file tramite CAS/`asset_locations` (o `Located[ContentRef]` al confine di rendering).

## 5. Regola sul tag `json:"-"`

Il tag è una **dichiarazione di confine**, non una scorciatoia di conteggio:

- è corretto solo se il campo è davvero un valore di runtime che vive e muore in un processo, documentato con un commento sul campo e coperto da un test che verifica l'assenza sul wire/JSON;
- non è corretto per un campo che un consumer deve leggere da un altro processo (in quel caso serve `Location` separato o `AssetLocator`);
- ogni uso di `json:"-"` chiude la violazione del gate ma va elencato nel [Ticket 17](17-media-identity-governance-esenzioni-followup.md) come debito di separazione strutturale da saldare.

## 6. Test e verifica

```bash
go test ./<package>...
go build ./...
go run ./cmd/archcheck
```

- Per ogni struct modificata: test dei chiamanti (port/adapter) e test di serializzazione se la struct può essere serializzata.
- Per i record di persistenza: test round-trip repository e test di migrazione/lettura del record legacy con path non verificato (deve fallire closed).
- Per `AssetLocationChange`/`ReconcileAction`: test che l'identità (`AssetID`/`SHA256`) non venga mai presa dal campo location.

## 7. Criteri di accettazione

- [ ] Le 44 struct / 73 campi elencati sono risolti: campi rimossi e sostituiti da `ContentRef` + `RuntimeLocation`/`Located[T]`/`AssetLocator`, oppure `json:"-"` solo per campi process-local testati e annotati.
- [ ] Nessuna delle 44 struct compare più nel residuo del gate; baseline aggiornata nella stessa wave ([Ticket 14](14-media-identity-residuo-164-indice-e-piano.md)).
- [ ] Nessuna struct di record/checkpoint serializza una location accanto al content address (test JSON/golden).
- [ ] Test mirati verdi e `go build ./...` verde.
