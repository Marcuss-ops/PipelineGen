# 06 — `index_health=STALE` dopo reindex: `indexed_content_hash` non viene aggiornato

## Sintomo

Dopo il repair di un clip (normalizzazione + upload in place + reindex),
l'asset risulta:

```json
{
  "index_state": "INDEXED",
  "has_embedding": true,
  "pending_outbox_events": 0,
  "content_hash": "b0dda6e0...",
  "indexed_content_hash": null,
  "index_health": {
    "code": "STALE",
    "description": "L'asset è cambiato dopo l'ultima indicizzazione"
  }
}
```

L'embedding esiste e la ricerca ANN funziona, ma la freschezza è segnalata
come stale in modo permanente.

## Evidenza

- `content_hash` cambia dopo l'upload dei byte normalizzati.
- `indexed_content_hash` resta `null` (non viene scritto).
- `pending_outbox_events=0`: non c'è un evento in coda che lo aggiornerà.
- Il fence `applyIndexedFenceTx` (`internal/platform/postgres/media/outbox.go:308`)
  scriverebbe `indexed_content_hash` **se** venisse eseguito; qui non viene
  eseguito perché non parte alcun evento di indicizzazione.

## Causa radice

Nel committer:

`internal/platform/postgres/media/committer.go:170`

```go
requestIndex := req.EmitIndexEvent &&
    semanticIndexRequested(prevSemanticHash, prevIndexState, newSemanticHash)
```

`semanticIndexRequested` confronta il **testo semantico** (titolo,
descrizione, tag, trascrizione), non i byte. Dopo una normalizzazione che
cambia solo PTS/hash, il testo è identico e `prevIndexState` è già `INDEXED`:
la funzione restituisce `false`, quindi **non viene emesso alcun evento**.

Il commit aggiorna `content_hash`, ma nessuno esegue il fence che scrive
`indexed_content_hash`. Il read-model calcola la salute confrontando i due
hash: `content_hash != indexed_content_hash` → `STALE`.

In sintesi: "il testo non è cambiato" viene trattato come "nulla è cambiato",
ma l'hash dei byte è cambiato e la prova di freschezza va comunque riallineata.

## Impatto

- Warning permanente su ogni asset riparato/reindicizzato senza modifica del
  testo (caso frequente: normalizzazione, re-upload, fix PTS).
- Oggi il preflight stock non legge `index_health` (verificato in
  `handler_preflight_stock.go`), quindi non blocca; altre superfici (dashboard,
  inventory, futuri gate) possono invece rifiutare un asset "stale".
- Un operatore non può distinguere "embedding vecchio" da "hash non
  riallineato".

## Fix completo

### Opzione A (raccomandata) — Riallineare lo stamp senza ri-embedding

Quando il testo semantico è invariato ma `ContentHash` è cambiato:

```go
if req.EmitIndexEvent && !semanticIndexRequested(...) &&
   prevIndexState == asset.StateIndexed &&
   prevContentHash != req.ContentHash {
    // i byte sono cambiati, il vettore resta valido: aggiorna solo la prova
    metadataMap["indexed_content_hash"] = req.ContentHash
    metadataMap["indexed_at"] = nowRFC3339()
}
```

Punti:

- va fatto nello stesso commit che scrive `content_hash`, così non esiste una
  finestra con hash nuovo e stamp vecchio;
- non deve emettere un evento (nessun costo di embedding);
- se `prevContentHash == req.ContentHash`, non toccare nulla (idempotenza).

### Opzione B — Forzare l'evento

Emettere un evento quando `ContentHash` cambia, anche a testo invariato. Il
worker ri-esegue il fence e scrive lo stamp. Costo: ri-embedding inutile (o
riuso dell'embedding esistente, se il worker lo supporta). Preferire A.

### Passo 2 — Test

1. Commit di un asset con testo T e hash H1 → `INDEXED`, stamp H1.
2. Commit dello stesso testo T con hash H2 (byte diversi) → nessun nuovo
   embedding, ma `indexed_content_hash=H2` e `index_health=INDEXED`.
3. Commit identico (T, H2) → nessuna scrittura, stato invariato.
4. Commit con testo T2 → evento emesso e fence eseguito.

### Passo 3 — Backfill per gli asset già stale

Per i 90 clip riparati, dopo il fix:

```sql
UPDATE media_assets
SET metadata_json = jsonb_set(
      COALESCE(NULLIF(metadata_json,''),'{}')::jsonb,
      '{indexed_content_hash}',
      to_jsonb(content_hash)
    )::text
WHERE id LIKE 'planner:%'
  AND content_hash IS NOT NULL
  AND COALESCE(metadata_json::jsonb->>'indexed_content_hash','') = '';
```

Eseguire dopo aver verificato che l'embedding esista
(`has_embedding=true`) e che il testo non sia cambiato dall'ultima
indicizzazione.

## Verifica

```bash
curl -sS -G "$BASE/api/assets/operator/assets/<id>" \
  -H "X-Velox-Admin-Token: $TOKEN" | jq \
  '.index_state, .indexed_content_hash, .content_hash, .index_health.code'
# "INDEXED", "<hash>", "<hash>", "INDEXED"
```

## Prevenzione

- Il contratto di freschezza deve essere: "se `content_hash` cambia, lo stamp
  cambia nello stesso commit", indipendentemente dal testo.
- Test di regressione sul caso "stessi metadati, byte diversi" (è esattamente
  il repair di normalizzazione).

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`; backfill già riallineato su 697 righe e i 90 asset SauceDat risultano `INDEXED`. Manca solo la prova d'integrazione PostgreSQL ripetibile: configurare `TEST_POSTGRES_DSN` verso un database disposable con suffisso `_test`, lanciare il test gated, verificare che una modifica ai byte riallinei lo stamp senza emettere un embedding duplicato, poi archiviare output e conteggi. Dopo il deploy, ricontrollare `index_health` per i 90 asset. Non usare il database live come target del test automatico.
