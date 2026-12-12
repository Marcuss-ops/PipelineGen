# 07 — Riga ricreata dopo soft-delete resta `DISCOVERED`: evento `asset.index.requested` già terminale

**Data:** 2026-12-12
**Priorità:** P2 (una clip indicizzata risulta non indicizzata pur avendo il file)
**Osservato durante:** re-index delle clip soft-cancellate dal sweeper (ticket 02)
**Area:** `platform/postgres/media/outbox.go`, `platform/postgres/media/media_committer.go`,
`cmd/admin/internal/drive/index_drive_clip.go`,
`app/wiring/buildbundle/build_outbox_handlers.go`
**Stato:** FIXED nel codice (2026-12-12) — `index-drive-clip --asset-id` ora chiama `pgmedia.NewReindexRequester(...).RequestIndex`, che coalesce su un evento pending e crea una chiave nuova quando la deterministica è terminale (`requestIndexAfterCommit`). Prova live su una riga ricreata da fare.

---

## 1. Cosa è successo

Dopo il ripristino di una riga cancellata, `index-drive-clip` terminava con successo ma:

```sql
SELECT lifecycle_state, index_state FROM media_assets WHERE id = '<asset>';
-- ACTIVE | DISCOVERED
```

Nessun embedding. Il file c'era, il manifest era corretto, l'`index-drive-clip` aveva
stampato `Drive clip indexed`.

## 2. Causa

L'evento `asset.index.requested` ha una `event_key` deterministica costruita da
`(event_type, source, asset_id, source_version)` — `idempotency.OutboxKey(...)` in
`internal/platform/postgres/media/registry.go:287`. L'insert è:

```sql
INSERT INTO outbox_events (...) VALUES (...)
ON CONFLICT (event_key) WHERE event_key <> '' DO NOTHING
```

(`platform/postgres/media/outbox.go`). La riga ricreata ha lo **stesso** hash di quella
cancellata: l'evento esiste già, in stato `completed`. L'insert non fa nulla, il worker
pgvector non ha niente da consumare, e `index_state` resta `DISCOVERED`. Il comando
riporta successo perché la scrittura della riga è andata a buon fine: è il *reindex* che
non è stato richiesto.

La riga ricreata ha la **stessa** `source_version` (l'hash del file non cambia: il file è
lo stesso), quindi la chiave coincide, l'insert non fa nulla e il worker non ha niente da
consumare.

C'è già il meccanismo giusto per il caso «stessa identità, nuova indicizzazione»:
`IndexRequest.EventKeySuffix` (`registry.go:198-203`), applicato in
`registry.go:302-310` con `":reindex:" + uuid.NewString()` (`outbox.go:496`). Il fix non è
una nuova primitiva: è la sua adozione da parte di `index-drive-clip`.

## 3. Impatto

- Asset «fantasma»: presenti, con Drive e CAS, ma esclusi dalla ricerca semantica.
- Il reintroduzione è silenziosa (exit 0): si scopre solo con una query.
- Chi ripete un batch dopo un incidente (esattamente il caso di oggi) ci sbatte sempre.

## 4. Fix

### 4.1 `index-drive-clip` chiede esplicitamente il reindex quando serve

In `cmd/admin/internal/drive/index_drive_clip.go`, prima di `EnqueueAndIndex`, verificare
se per la chiave `idempotency.OutboxKey("asset.index.requested", source, assetID, sourceVersion)`
esiste già un evento terminale:

```sql
SELECT status FROM outbox_events
 WHERE event_type = 'asset.index.requested' AND event_key = $1;
```

Se lo stato è `completed`/`failed`/`dead_letter`, impostare
`EventKeySuffix: ":driveindex:" + uuid.NewString()` (o `--force-reindex` esplicito) così
l'evento è nuovo e il worker lo consuma. Se lo stato è `pending`, non fare nulla (è già in
coda: un secondo evento sarebbe rumore).

### 4.2 Alternativa dichiarativa: `asset.index.restore_requested`

Il sistema ha già un handler che ri-emette `asset.index.requested`
(`build_outbox_handlers.go`, «asset.index.restore_requested → re-emit
asset.index.requested»). Per una riga che riappare dopo un soft-delete, emettere
`restore_requested` è semanticamente più preciso del suffisso: lo stato desiderato è «la
clip è di nuovo viva, reindicizzala», non «reindicizza perché il contenuto è cambiato».
Scegliere **uno** dei due percorsi e scriverlo nel commento della funzione, non entrambi.

### 4.3 Diagnostica a portata di mano

Aggiungere a `admin` un sottocomando read-only:

```bash
bin/admin outbox-inspect --asset <id>
# asset, event_type, event_key, status, attempt_count, last_error
```

`platform/postgres/media/operator_inventory_queries.go` ha già la query (riga ~762, per
`--event`/`--status`): manca il filtro per asset.

## 5. Verifica / criteri di accettazione

- [ ] Test in `platform/postgres/media`: commit, soft-delete, re-commit dello stesso hash →
      due `event_key` distinti, `index_state` finale `INDEXED`.
- [ ] Test: re-commit con evento ancora `pending` → **un solo** evento (nessun suffisso).
- [ ] Live: `UPDATE ... SET lifecycle_state='ACTIVE'` su una riga `DELETED`, poi
      `index-drive-clip` → `index_state=INDEXED` e 1 embedding, senza cancellare a mano
      nessuna riga di `outbox_events`.
- [ ] `bin/admin outbox-inspect --asset <id>` risponde con lo stato dell'evento.
