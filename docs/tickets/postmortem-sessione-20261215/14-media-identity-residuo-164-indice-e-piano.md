# Ticket 14 — Drenaggio residuo `percheck_media_identity_no_location_fields` (164 campi in 99 struct / 82 file)

**Stato:** APERTO — piano operativo dopo Wave 1+2 (baseline 164); nessuna wave 3+ eseguita
**Priorità:** P1 (il ratchet è verde ma fermo a 164 coppie campo; ogni nuovo campo location va rimosso, non marcato)
**Area:** Governance Architetturale / Contratti Media / Kernel + Capabilities (`cmd/archcheck/scan/governance/percheck_media_identity_no_location_fields.go`, `internal/kernel`, `internal/capabilities`, `internal/platform`)

---

## 1. Sintomo osservato ed evidenze

Dopo il commit `7fa246757` (`Wave 1+2`) `go run ./cmd/archcheck` esce 0, `has_hard_gate_hits=false` e il contatore `mediaIdentityBaselineOffenses` è **164**. La misura esatta del residuo è:

- **164 coppie** identità+location (una coppia per campo location che convive con un content address nello stesso struct);
- **99 struct** distinte su **82 file** di produzione (`internal/**`, `cmd/**`, esclusi `_test.go`, `cmd/archcheck/**` e i 5 file esenti);
- ripartizione per campo location: `LocalPath` 60, `DriveLink` 50, `DriveFileID` 44, `DownloadLink` 10;
- ripartizione per forma: **91 campi con tag JSON esplicito** (`json:"..."`) in **55 struct** → [Ticket 15](15-media-identity-wire-json-91.md); **73 campi senza `json:"-"`** in **44 struct** → [Ticket 16](16-media-identity-runtime-untagged-73.md);
- problema di governo del gate (esenzioni a livello file, vocabolario incompleto, follow-up dei campi già marcati `json:"-"` nelle Wave 1+2) → [Ticket 17](17-media-identity-governance-esenzioni-followup.md).

Il gate è silenzioso a quota 164 per non sfondare il `warning_budget`; la lista completa compare solo in caso di crescita (vedi commento in `percheck_media_identity_no_location_fields.go`). Questo ticket è il punto d'ingresso unico per le wave successive.

## 2. Causa radice

1. **Il debito non è più "solo tag":** le Wave 1+2 hanno abbassato il ratchet marcando 86 campi `json:"-"` su DTO in-process (31 + 55). Restano struct dove il campo location **non può essere nascosto con `json:"-"`** perché è letto/scritto su un confine JSON, un checkpoint, un payload HTTP o un contratto worker, oppure perché la struct è un record interno senza tag dove la location è mescolata all'identità.
2. **Due fatti in un tipo solo:** finché `ContentRef` e posizione fisica stanno nello stesso struct, un producer può scrivere un path non verificato accanto al digest (o un Drive ID diverso da quello registrato in `asset_locations`). Il consumer non può sapere quale dei due sia autorevole.
3. **Il gate misura solo i nomi elencati:** la regola scatta su `(AssetID|SHA256|ContentHash|ContentSHA256|BinarySHA256|ContentAddress)` + `(LocalPath|DriveFileID|DriveLink|DownloadLink)`. Un campo annidato in un sotto-oggetto `RuntimeLocation` non scatta (e va bene: è il target), un nome alternativo come `DriveFolderID` oggi non scatta (vedi Ticket 17).

## 3. Modello target (una volta per tutte)

```
ContentRef (serializzabile, persistibile, chiave di cache/checkpoint)
  AssetID, SHA256, SizeBytes, ProfileID, MimeType, Kind
  — zero LocalPath, DriveFileID, DriveLink, DownloadLink, DriveFolderID

RuntimeLocation (solo adapter / bordo I/O, in memoria)
  LocalPath, DriveFileID, DriveLink, DownloadLink, DriveFolderID, VerifiedAt
  — zero content address

Located[T] { Identity T; Location RuntimeLocation }   // wrapper esplicito di bordo
```

Regole vincolanti:

1. Un oggetto JSON/wire o un checkpoint serializza solo `ContentRef`, oppure un wrapper con **sotto-oggetto separato** `"location": {...}` (tipo `RuntimeLocation`). Mai `asset_id`/`sha256` e `local_path`/`drive_file_id`/`drive_link`/`download_link` nello stesso oggetto.
2. Il recupero dei byte avviene sul confine che possiede la posizione: `AssetLocator` (interfaccia da definire nel kernel media) con `ResolveLocal(ctx, ref ContentRef) (string, error)` e `ResolveDrive(ctx, ref ContentRef) (RuntimeLocation, error)`, implementata con CAS `/objects/<sha>` + verifica SHA-256/size, `asset_locations` e adapter Drive. Oggi non esiste un'interfaccia unica con questo nome: `mediacommit.ContentIdentity` copre solo `ContentSHA256` ed è il contratto del committer, non un contenitore di location; gli adapter esistenti vanno esposti dietro `AssetLocator` senza duplicare identità.
3. `json:"-"` è ammesso **solo** per un campo davvero process-local, con commento e test di forward-prevention che dimostri che non compare nel JSON (come `internal/kernel/script/renderqueue/contract_localpath_test.go`). Non è la soluzione finale per i 91 campi JSON del Ticket 15.
4. Le esenzioni in `mediaIdentityNoLocationExemptFiles` restano solo per i proprietari canonici documentati (Ticket 17), non per "tutta la cartella/file".

## 4. Sequenza wave e conteggi attesi

Le aree sotto sono calcolate sull'intero residuo (164). Ogni wave è un blocco unico che tocca tipi + produttori + consumatori + test e **abbassa `mediaIdentityBaselineOffenses` nello stesso commit**.

| Wave | Ambito | Struct | File | Campi | di cui JSON | di cui untagged | Baseline dopo |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| W3 | Script / FinalJob / Renderqueue / Audio / Job manifest (`internal/kernel/script/**`, `internal/capabilities/scripts/**`, `kernel/audio/render_contract.go`, `kernel/job/artifact_manifest.go`) | 28 | 25 | 37 | 34 | 3 | 127 |
| W4 | Assets / Ingest / Stock / Sourcing / Acquisition / Semantic / Indexing | 26 | 22 | 49 | 17 | 32 | 78 |
| W5 | ClipRender / Clips / Images / Overlays / Localization / YouTube / Voiceover / Entities / Finalization / Jobs handlers | 36 | 27 | 63 | 27 | 36 | 15 |
| W6 | Kernel asset / Platform / Admin CLI (`cmd/admin/**`, `internal/kernel/asset/**`, `internal/platform/**`) | 9 | 8 | 15 | 13 | 2 | 0 |
| **Totale** | | **99** | **82** | **164** | **91** | **73** | **0** |

Ordine consigliato: **W3** (ha `RenderArtifact`, `RemoteFinalJobResult`, `LocalizedRenderResult`, `FinalAudioArtifact`: sono i contratti del canarino Ep.01 e sbloccano la certificazione live), poi **W4** (stock/ingest), **W5** (delivery/rendering), **W6** (read model e CLI).

## 5. Procedura obbligatoria per ogni struct (Definition of Done)

1. **Classificare il confine:** il campo esce via JSON? (`json.Marshal`, HTTP, outbox, checkpoint su disco) → pattern "sotto-oggetto `location` o rimozione + `AssetLocator`". È solo in memoria? → wrapper `Located[T]`; se il campo resta davvero process-local, `json:"-"` + test.
2. **Trovare tutti i produttori e consumatori:** `code_search` sul nome campo e sullo struct; aggiornare entrambi i lati nella stessa modifica. Nessun consumer legge più `asset.LocalPath`/`asset.DriveLink` per decidere l'identità: chiama `AssetLocator` o legge `Location`.
3. **Non duplicare la fonte:** la location canonica resta in `asset_locations`/CAS; il payload può portare al massimo una copia di comodo dentro `"location"`, popolata dall'adapter che l'ha verificata (con SHA/size).
4. **Compatibilità:** per i payload wire già in giro, aggiungere un DTO legacy di sola decodifica (campi piatti → conversione in `Located[ContentRef]`) coperto da test golden; il producer nuovo scrive solo la forma separata. Non riscrivere mai la forma piatta.
5. **Test minimi:** round-trip JSON (o checkpoint) che dimostri l'assenza di chiavi location nello stesso oggetto dell'identità; test del consumer che risolve via locator/CAS; test negativo (location assente/errata → errore, mai fallback silenzioso).
6. **Chiudere la wave:** aggiornare `mediaIdentityBaselineOffenses` al valore misurato; eseguire:
   ```bash
   go test ./<package-toccati>...
   go build ./...
   go run ./cmd/archcheck
   bash scripts/ci/check-tickets.sh docs/tickets/postmortem-sessione-20261215 docs/tickets/00-INDEX.md
   git diff --check
   ```
   `go run ./cmd/archcheck` deve uscire 0 con `has_hard_gate_hits=false` e il nuovo numero; altrimenti il ratchet ha "slack" e va abbassato ancora.

## 6. Criteri di accettazione

- [ ] Le 99 struct / 164 campi sono a zero: `mediaIdentityBaselineOffenses == 0` e `go run ./cmd/archcheck` resta verde.
- [ ] Ogni wave ha ridotto il contatore nello stesso commit (164 → 127 → 78 → 15 → 0) e nessuna wave ha aggiunto `json:"-"` in blocco per far scendere il numero.
- [ ] Nessun payload JSON/checkpoint contiene un campo location nello stesso oggetto del content address (verificato da test golden + scansione).
- [ ] I consumer di byte risolvono via `AssetLocator`/CAS con verifica SHA-256 e size; nessun consumer usa `LocalPath`/`DriveLink` come fonte di identità.
- [ ] I 5 file esenti sono stati verificati e congelati secondo il [Ticket 17](17-media-identity-governance-esenzioni-followup.md).
- [ ] Test mirati verdi, `go build ./...` verde, `check-tickets.sh` verde su questo ticket e su 15/16/17.
- [ ] Ticket 07 aggiornato con baseline 0 e criteri `[x]`.

## 7. Rischi e rollback

| Rischio | Mitigazione |
| --- | --- |
| Contratti wire con worker/consumer esterni (RenderingGen, prewarm, Master) | DTO legacy in sola decodifica per una release, test golden, poi rimozione; non cambiare la forma in-place senza versione |
| Checkpoint su disco già scritti con campi piatti | Decoder legacy che converte in `Located[ContentRef]`; il writer nuovo scrive solo la forma separata |
| Perdita di path locale quando il CAS non è disponibile | Il producer che possiede il file lo passa come `RuntimeLocation` esplicita al confine; il consumer non inventa path |
| Regressione del gate per campi annidati | Il gate controlla i campi top-level: il wrapper `Location RuntimeLocation` è esattamente la forma consentita |
| Debito residuo dimenticato dopo le Wave 1+2 | Questo ticket + ticket 15/16/17 sono l'unica coda; ogni commit che tocca struct media aggiorna la baseline |

## 8. Collegamenti

- [Ticket 07](07-media-identity-vs-location-debito-architetturale.md) — origine, pattern `ContentIdentity` vs `AssetLocator`, Wave 1+2.
- [Ticket 15](15-media-identity-wire-json-91.md) — 91 campi location su payload JSON (55 struct).
- [Ticket 16](16-media-identity-runtime-untagged-73.md) — 73 campi location untagged su struct interne/checkpoint (44 struct).
- [Ticket 17](17-media-identity-governance-esenzioni-followup.md) — esenzioni, vocabolario del gate, follow-up Wave 1+2.
