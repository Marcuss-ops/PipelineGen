# 22 — `POST /api/media/search`: `filters.source_id` ignorato quando `query` non è vuota

**Data:** 2026-12-09
**Priorità:** **P1** (filtro che sembra onorato e non lo è: risultati globali
spacciati per enumerazione di un video)
**Area:** `internal/capabilities/assets/search/handler.go`,
`internal/platform/postgres/media/media_searcher.go`, gamba ANN/hybrid
**Stato:** **CHIUSO E VERIFICATO LIVE** — `SourceID` viaggia in
`AssetFilter`/`VectorSearchRequest`/`HybridSearchRequest` e
`compileMediaSearchWhere` compila il predicato su entrambe le gambe. Test
`media_search_source_id_test.go` verdi; live: query `pimping` +
`source_id=RbqkMSu2Si4` → 41 (poi 40 dopo la rimozione del probe), un solo
video distinto.

---

## 1. Sintomo

Per verificare i 40 clip di `RbqkMSu2Si4` la ricerca con testo e `source_id`
restituiva **100 risultati globali**, non i soli clip del video:

```json
{
  "query": "Tupac",
  "mode": "lexical",
  "filters": {
    "source": "youtube",
    "media_type": "video",
    "source_id": "P4KzhCY8QhE"
  },
  "limit": 200
}
```

Risposta: `total=100`, con asset di **12 video diversi**
(`a1tHoalGgso`, `5f-EFWtN4fs`, `AVcf0lcchlc`, `CUZuSqH14WY`, …,
`xboo56WYGh8`), non i 9 clip attesi di `P4KzhCY8QhE`.

La stessa richiesta con **query vuota** funziona:

```json
{"query":"","filters":{"source_id":"P4KzhCY8QhE"},"limit":200}
```

→ `total=9`, esattamente i 9 asset `yt_P4KzhCY8QhE_*`.

---

## 2. Evidenza

```bash
# 1. testo + source_id → 100 risultati globali
curl -sS -X POST "$VELOX_BASE_URL/api/media/search" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"Tupac","mode":"lexical","filters":{"source":"youtube","media_type":"video","source_id":"P4KzhCY8QhE"},"limit":200}' \
  | jq '{total, n:(.items|length), vids:([.items[].asset_id|split("_")[1]]|unique)}'
# total=100, vids=[...12 video...]

# 2. query vuota + source_id → 9
curl -sS -X POST "$VELOX_BASE_URL/api/media/search" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"","filters":{"source_id":"P4KzhCY8QhE"},"limit":200}' \
  | jq '{total, ids:[.items[].asset_id]}'
# total=9, solo yt_P4KzhCY8QhE_*
```

Lo stesso comportamento si osserva con `mode=ann` e con il filtro `tags`
(`tags:["P4KzhCY8QhE"]` restituisce 100 risultati di altri video).

---

## 3. Causa

**Verificato:** il predicato `source_id` esiste in
`buildLocalMediaSearchQuery` (`internal/platform/postgres/media/media_searcher.go`):

```sql
AND ($9 = '' OR id = $9 OR source_video_id = $9 OR drive_file_id = $9)
```

**Ipotesi da confermare in codice:** quando `query` non è vuota, il percorso
di ricerca non è (solo) `buildLocalMediaSearchQuery`; la gamba ANN/hybrid o
il ramo “all terms” applica il testo senza il predicato `SourceID`, e il
merge restituisce i candidati globali. Il sintomo è identico a quello già
visto per `folder_id` prima del fix di `appendMediaFolderScope`: **un filtro
onorato da una sola gamba non è un filtro**.

Punti da ispezionare:

- `internal/capabilities/assets/search/handler.go` — mapping
  `Filters.SourceID` → `AssetFilter`/`VectorSearchRequest`;
- `internal/app/modules/search` — passaggio del filtro all'Aggregator;
- `internal/platform/postgres/media/media_searcher.go` — `SearchLocal`,
  `compileMediaSearchWhere`, ramo `AllTerms`;
- eventuale merge/rerank che non riapplica i filtri.

---

## 4. Soluzione completa, passo per passo

### Passo 1 — Un unico predicato condiviso

Estrarre `appendMediaSourceScope` accanto a `appendMediaFolderScope` e
compilarlo in **entrambe** le gambe (lessicale e ANN/hybrid), con gli stessi
placeholder:

```sql
AND ($n = '' OR id = $n OR source_video_id = $n OR drive_file_id = $n)
```

Non duplicare la logica nel handler.

### Passo 2 — Rifiutare i filtri non supportati

Se per una modalità il filtro non è implementabile, il server deve
restituire **400** `UNSUPPORTED_FILTER` invece di ignorarlo. Un filtro
accettato e non applicato è peggio di un errore esplicito.

### Passo 3 — Test di contratto

Aggiungere test che falliscono sul comportamento attuale:

- `query="Tupac"` + `source_id=P4KzhCY8QhE` → solo i 9 asset del video;
- `query="Tupac"` + `source_id` inesistente → `total=0`, non 100;
- `query="Tupac"` + `tags:["P4KzhCY8QhE"]` → solo i clip con quel tag;
- `query="Tupac"` + `folder_id` → già coperto, mantenere;
- `query=""` + `source_id` → enumerazione esatta (regressione).

Test da eseguire:

```bash
go test ./internal/platform/postgres/media -run 'Source|Folder|LocalMediaSearch'
go test ./internal/capabilities/assets/search ./internal/capabilities/mediasearch
go test ./cmd/velox
```

### Passo 4 — CLI e documentazione

- `velox clips search --source-id <id> --query "..."` deve restituire gli
  stessi risultati dell'API, non un fallback globale.
- Aggiornare `docs/operations/media-clip-discovery-and-review.md`:
  - enumerazione esatta = query vuota + `source_id`;
  - ricerca semantica = query breve, senza `source_id` (o con, dopo il fix);
  - avvertenza esplicita sul comportamento attuale finché non è corretto.

### Passo 5 — Osservabilità

Loggare i filtri effettivamente applicati e il numero di candidati per gamba:

```text
search q="Tupac" source_id=P4K... lexical=9 ann=0 merged=9
```

Se `source_id` è presente e `merged` contiene asset con `source_id` diverso,
emettere un warning `FILTER_LEAK`.

---

## 5. Criteri di accettazione

- [ ] `query` non vuota + `source_id` restituisce solo gli asset di quel
      video (9/9 per `P4KzhCY8QhE`).
- [ ] `source_id` inesistente + query → `total=0`.
- [ ] `tags` si comporta allo stesso modo (AND semantics, nessun leak).
- [ ] Un filtro non supportato produce 400, non un risultato globale.
- [ ] I test di regressione coprono entrambe le gambe e il merge.

---

## 6. Note

- Workaround immediato per gli operatori: usare **query vuota** +
  `filters.source_id` per enumerare un video; usare una query breve senza
  `source_id` per la discovery semantica.
- Il ticket 10 ha già chiuso lo stesso difetto per `folder_id`: usare quel
  fix come modello.
