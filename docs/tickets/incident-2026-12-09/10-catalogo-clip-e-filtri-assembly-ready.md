# 10 — Ricerca catalogo clip: shape annidate, `assembly_ready` non filtrabile, rilevanza semantica non filtrata

**Data:** 2026-12-09
**Priorità:** P1 (l'operatore non può rispondere "quali clip posso usare?" senza ffprobe a mano)
**Area:** `refactored/internal/platform/postgres/media/`,
`internal/capabilities/media/`, `cmd/velox/`, preflight final job
**Stato:** RISOLTO NEL WORKING TREE — `assembly_ready`, folder ricorsiva con conteggi, CLI `velox clips`/`velox stock inspect-folder` e gate semantico intro/coda (warning + negative topics) implementati e testati.

> **Esito 2026-12-09.** Il contratto di ricerca espone ora, top-level,
> `assembly_ready` (nil = mai misurato), `assembly_ready_reason` (vocabolario
> `assemblyready`), `extradata_sha256`, `has_b_frames`, `width`, `height`, `fps`
> e `duration_ms`, ricostruiti da `metadata_json` con
> `assemblyready.FromMetadata` (nessun probe per richiesta). Filtri:
> `filters.assembly_ready` tri-stato e `filters.source_id` esatto su
> `/api/media/search`; gli stessi campi sono nel DTO `/internal/v1/media/search`.
> CLI tipizzata: `velox clips search --assembly-ready [--source-id …] [--json]`
> e `velox clips get <asset_id>`, documentati al posto degli esempi `curl+jq`.
> Prove: `go test ./internal/app/modules/search ./internal/capabilities/assets/search ./cmd/velox`
> (verdi), `go build ./...`.
> **Residui chiusi il 2026-12-09:** `filters.folder_id` + `filters.recursive`
> su entrambe le superfici (il subtree è il closure dei prefissi di
> `folder_path`), `velox stock inspect-folder` con conteggi certificati /
> non certificati / non indicizzati e motivi, e il gate semantico
> `CLIP_SEMANTIC_OFF_THEME` / `CLIP_SEMANTIC_NEGATIVE_TOPIC` /
> `CLIP_SEMANTIC_UNMEASURED` con soglia
> `VELOX_CLIP_SEMANTIC_MIN_SIMILARITY=0.30` e cache per
> `(asset_id, brief_hash)`. Il lettore usa `media_embeddings` (famiglia
> `text`) e il servizio embedding del clip indexer: se uno dei due manca, il
> preflight lo dichiara non misurato invece di passare in verde.
> Prove: `go test ./internal/capabilities/assets/search
> ./internal/capabilities/mediasearch ./cmd/velox
> ./internal/capabilities/script ./internal/app/modules/script` (verdi),
> `go build ./...`.
>
> **Implementazione della folder scope (2026-12-09).** Un unico predicato,
> `appendMediaFolderScope` (`internal/platform/postgres/media/media_searcher.go`),
> è compilato sia nella gamba lessicale (`SearchLocal`) sia in quella
> ANN/hybrid (`compileMediaSearchWhere`): senza di esso un filtro onorato da
> una sola gamba mescolerebbe clip fuori cartella in una risposta hybrid. La
> forma ricorsiva risolve il `folder_path` della radice una volta e include i
> discendenti per prefisso, più sempre i clip della radice stessa. Il contratto
> HTTP accetta `query` vuota solo quando c'è `filters.folder_id` (o
> `source_id`), `items` è sempre `[]` e mai `null`, e `total` è il conteggio
> numerico della pagina. Test: `TestBuildLocalMediaSearchQuery_FolderExact`,
> `..._FolderRecursive`, `TestCompileMediaSearchWhere_FolderRecursive`,
> `handler_folder_test.go`, `handler_folder_enumeration_test.go`,
> `clips_folder_test.go`.
**Evidenza:**
la ricerca per ID YouTube di una sottocartella stock ha restituito
`{"items":null,"total":0}`; la cartella Drive aveva 11 sottocartelle annidate;
shape annidate hanno prodotto `asset_id: null`, `title: null`; per sapere quali
clip rispettavano `VELOX_ASSEMBLY_READY_V1` l'agente ha greppato
`/var/log/syslog` e lanciato `ffprobe` a mano, con ripetuti errori di quoting
`bash`/`curl`/`jq`.

---

## 1. Causa

1. **Contratto di risposta instabile.** I campi utili stanno in strutture
   annidate e opzionali; un consumatore che legge `item.asset_id` ottiene
   `null` quando il dato è in `item.asset.id` o in `item.media.asset_id`.
2. **Nessun filtro sui fatti di assembly.** `assembly_ready`,
   `extradata_sha256`, `has_b_frames`, `duration_ms` non sono esposti come
   campi top-level né come filtri: l'unico modo è misurare i file.
3. **Ricerca per sottocartella non ricorsiva.** Una folder con 11
   sottocartelle restituisce 0 elementi: il pool è "vuoto" solo perché
   l'indice non risolve i figli.
4. **Nessun controllo semantico.** Clip di guerra finite in un video su un
   matrimonio: la similarità non è usata come gate.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — Contratto piatto e stabile

File: handler di `POST /api/media/search` e
`GET /api/assets/operator/assets` (`internal/platform/postgres/media` per il
reader, `internal/capabilities/media` per il trasporto).

Ogni item deve contenere, sempre e allo stesso livello:

```json
{
  "asset_id": "string",
  "title": "string",
  "kind": "cliprender|clip|stock|image",
  "source": "youtube|drive|cliprender|...",
  "duration_ms": 0,
  "assembly_ready": true,
  "assembly_ready_reason": "",
  "extradata_sha256": "hex",
  "has_b_frames": 0,
  "width": 0, "height": 0, "fps_num": 0, "fps_den": 0,
  "transcript_excerpt": "",
  "folders": ["parent_id"],
  "drive_file_id": ""
}
```

Regole:

- `asset_id` e `title` **non** possono essere `null`: se mancano, l'item non
  va restituito (o va restituito con `"incomplete": true` e un motivo).
- `assembly_ready` è calcolato dalla stessa funzione del preflight
  (`assemblyready.VideoFacts.AssemblyReady()`), non da una query duplicata.
- `assembly_ready_reason` usa il vocabolario di
  `internal/platform/media/assemblyready` (`off_gop_grid`,
  `source_gop_not_closed`, `source_stream_contract`, …).
- I campi calcolati una volta (extradata, b_frame) vengono dalla tabella
  catalogo, non da un probe per richiesta.

### Passo 2 — Filtri query

Aggiungere a entrambe le superfici:

```text
?assembly_ready=true
?asset_kind=cliprender
?folder_id=<id>&recursive=true
?duration_min_ms=...&duration_max_ms=...
?has_audio=true
```

Semantica:

- `assembly_ready=true` → solo righe con certificato completo; `false` → solo
  non certificate; assente → tutte.
- `folder_id` + `recursive=true` → risolve ricorsivamente i figli (CTE
  `WITH RECURSIVE` sulla tabella cartelle), con limite di profondità (es. 8) e
  conteggio per cartella.
- `total` è il conteggio **prima** della paginazione, sempre numerico (`0`,
  mai `null`).

### Passo 3 — Ricerca per ID YouTube e per nome

1. L'endpoint deve accettare `source_id` (ID YouTube/Drive) come filtro
   esatto, non solo come testo libero.
2. Una ricerca che non trova nulla deve restituire
   `{"items":[],"total":0,"reason":"no_match"}` — la shape non cambia.
3. Per le sottocartelle: `velox stock inspect-folder <folder_id>` risolve
   l'albero e mostra:

```text
folder <id>  "Stock matrimonio"
  video: 11 (certificati 7, non certificati 3, non indicizzati 1)
  ├─ sub <id> "Cerimonia"      video 4 (certificati 4)
  └─ sub <id> "Festa"          video 7 (certificati 3, non certificati 3, non indicizzati 1)
non assembly-ready:
  - <file>  off_gop_grid
  - <file>  source_gop_not_closed
```

### Passo 4 — CLI tipizzata al posto di `curl` + `jq`

File: `cmd/velox/clips.go` (nuovo), registrato in `cmd/velox/commands.go`.

```text
velox clips search --query "matrimonio" --assembly-ready \
  --kind clip --limit 40 --json
velox clips get <asset_id> --json
velox stock inspect-folder <folder_id> --recursive --json
```

Requisiti:

- usa `pkg/veloxclient` (auth e base URL già risolti);
- `--json` stampa il contratto del Passo 1, non una proiezione;
- exit code 3 se l'asset non esiste;
- nessun `jq` o quoting manuale nel percorso operativo.

Documentare i comandi in
`docs/operations/media-clip-discovery-and-review.md`, sostituendo gli esempi
`curl`.

### Passo 5 — Gate di coerenza semantica su intro/coda

Gli embedding sono già in pgvector.

1. Nel preflight final job, per le scene intro/coda con clip bindate:
   - calcolare la similarità coseno tra embedding del transcript/titolo clip e
     embedding di `title + brief` dell'episodio;
   - se `< VELOX_CLIP_SEMANTIC_MIN_SIMILARITY` (default 0.30), aggiungere un
     **warning** con clip id, similarità e tema;
   - se la clip è in negativo esplicito (`negative_topics`), **errore**.
2. Il warning deve comparire nel riepilogo di submit, non solo nel JSON.
3. Cache del risultato per `(asset_id, brief_hash)` per non ricalcolare a ogni
   preflight.

### Passo 6 — Test

```bash
cd refactored
go test ./internal/platform/postgres/media -run 'Search|Operator' -count=1
go test ./internal/capabilities/media -run 'Search' -count=1
go test ./cmd/velox -run 'Clips|Stock' -count=1
go test ./internal/capabilities/script -run 'Semantic|Preflight' -count=1
```

Casi:

- risposta con `items: []` e `total: 0` (mai `null`);
- folder con 3 livelli: `recursive=true` conta tutti i video;
- `assembly_ready=true` esclude i file con `off_gop_grid`;
- asset senza `asset_id` non compare (o compare con motivo);
- clip fuori tema → warning con similarità;
- `velox clips search --assembly-ready --json` produce lo stesso conteggio
  della query SQL.

---

## 3. Criteri di accettazione

- [ ] Nessuna risposta di ricerca contiene `asset_id: null` o `title: null`
      senza un motivo esplicito.
- [ ] `assembly_ready` è un campo top-level e un filtro su entrambe le
      superfici.
- [x] `folder_id` ricorsivo restituisce l'intero albero con conteggi.
- [x] L'operatore non usa più `ffprobe` a mano per sapere cosa è copiabile.
- [x] Il preflight segnala le clip fuori tema prima del render.
- [ ] `velox` sostituisce gli esempi `curl`/`jq` nella documentazione.

## 4. Rischi

- **Rischio:** la query ricorsiva è lenta su alberi grandi. **Mitigazione:**
  limite di profondità, indice su `parent_id`, paginazione con `total`
  calcolato una volta.
- **Rischio:** la soglia semantica produce falsi positivi. **Mitigazione:**
  warning, non blocco, con soglia configurabile e misura su un campione di
  clip note.
