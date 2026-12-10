# 17 — L'evento Drive `completed` sopprime il re-delivery dopo un re-extract

**Data:** 2026-12-10
**Priorità:** **P0** — il job E2E resta al 95% con `drive_pending=20`
**Area:** `internal/platform/postgres/media/clip_drive_delivery.go`,
`clip_writer.go`, `outbox_events`
**Stato:** **RISOLTO nel codice**; richiede deploy e rerun E2E

---

## 1. Evidenza

Dopo il deploy del ticket 16 (`452ba2207`, live `df3214a8…`) il batch
`texttracks.materialize` è stato creato e completato in **0,1–0,2 s**
(due job, 10 asset ciascuno). Il parent
`job_1796910841961380856_b5ff687a` è però rimasto al 95% e la barrier ha
continuato a vedere `drive_pending=20`.

Stato del media SSOT per le 20 clip:

```text
id                          drive_file_id  index_state  lifecycle_state
yt_Q3FOSF662C0_42_105_v1                    INDEXED      ACTIVE
… (20/20 con drive vuoto, indice INDEXED)
```

Nel media outbox esistevano solo gli eventi Drive del primo run:

```text
id      event_type                                 status      aggregate_id
116944  youtube.clip.drive_delivery.requested.v1   completed   yt_Q3FOSF662C0_301_357_v1
116936  youtube.clip.drive_delivery.requested.v1   completed   yt_Q3FOSF662C0_744_754_v1
…
20 righe, tutte completed, created_at 09:34–09:39
```

Nessun evento Drive nuovo per il run delle 13:57, nonostante il log:

```text
13:57:03  clip Drive delivery deferred to outbox
          clip_id=yt_Q3FOSF662C0_893_967_v1
          folder_id=15CViufK__xpSxYsXOyGD3u2Uqh14CEvD
13:57:03  asset committer: asset committed
          outbox_emitted=false outbox_event_key=""
```

## 2. Causa

La chiave dell'evento era **solo content-scoped**:

```go
// prima
BuildClipDriveDeliveryEventKey(clipID, contentHash)
// → youtube-drive:<clipID>:<contentHash>:v1
```

Il re-extract ha prodotto gli stessi byte (stesso `content_sha256`), ma una
**destinazione diversa** (folder di test). La chiave coincideva con quella
dell'evento già `completed`; l'insert usa:

```sql
INSERT INTO outbox_events (...) ON CONFLICT (event_key) DO NOTHING
```

Quindi il nuovo intento è stato scartato in silenzio. La riga `media_assets`
è stata aggiornata senza `drive_file_id`, la barrier ha contato 20 pending e il
parent è rimasto al 95% fino al timeout. Il warning
`asset.index.requested ... existing terminal row` riguarda l'indice (già
`INDEXED`), non il delivery Drive: è un secondo effetto dello stesso pattern,
non la causa del blocco.

## 3. Correzione

La chiave ora include un digest SHA-256 del payload completo di delivery
(destinazione, filename, sidecar, byte identity):

```go
// dopo
BuildClipDriveDeliveryEventKey(clipID, contentHash, deliveryJSON)
// → youtube-drive:<clipID>:<contentHash>:<deliveryHash>:v1
```

Proprietà:

- stesso clip + stessi byte + stessa destinazione/sidecar → stessa chiave,
  quindi un retry resta idempotente e non crea upload concorrenti;
- destinazione diversa (o filename/sidecar diversi) → chiave diversa, quindi
  il nuovo evento viene inserito e l'upload parte;
- un evento `completed` del vecchio formato non può più sopprimere un intento
  nuovo, perché il digest cambia la chiave una volta sola al primo replay.

Test aggiornato in `clip_drive_delivery_test.go`:

- payload identico → chiave stabile;
- content hash diverso → chiave diversa;
- folder diversa → chiave diversa;
- payload vuoto → suffisso `:nocontent:nopayload:v1`.

## 4. Verifica eseguita

```bash
go build ./...
go test ./internal/platform/postgres/media/ \
  -run 'TestBuildClipDriveDeliveryEventKey|TestPostgresMediaCommitter' -count=1
# ok
```

`architecture/package_hotspots.json` è stato ri-ratchetato da 13.719 a 13.728
LOC (le 9 righe del digest), con owner e deadline invariati.

## 5. Criteri di accettazione

- [x] Due delivery con stessa destinazione e stessi byte condividono la chiave.
- [x] Due delivery con destinazione diversa producono chiavi diverse.
- [ ] Dopo il deploy, il rerun E2E crea 20 eventi
  `youtube.clip.drive_delivery.requested.v1` nuovi (non `completed`) e li
  processa.
- [ ] Le 20 clip hanno `drive_file_id` valorizzato.
- [ ] La barrier riporta `drive_pending=0`, `index_pending=0`,
  `terminal=true`; il job arriva a `SUCCEEDED`.
- [ ] Il tail `ultimo clip → terminale` è misurato (target ≤ 25 s, salvo coda
  upload reale).

## 6. Rollback

Ripristinare la chiave content-only reintroduce la soppressione quando cambia
la destinazione: non è un rollback sicuro. Se il digest causasse upload
duplicati, il conflitto è limitato allo stesso payload esatto (stessa folder,
stesso filename, stesso sidecar), che è esattamente il caso idempotente.
