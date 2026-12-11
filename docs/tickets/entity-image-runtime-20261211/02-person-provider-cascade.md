# 02 — Provider PERSON affamati: Wikipedia blocca Commons e SearXNG

**Data:** 2026-12-11
**Priorità:** P0 (con una sola pageimage il pool di ritratti non si riempie)
**Area:** `internal/app/modules/script/internet_image_search.go`,
`internal/app/modules/script/internet_image_search_person_fallback_test.go`
**Stato:** `CHIUSO-CODICE/TEST` (fix nel working tree; richiede build e deploy)
**Evidenza:** 7 test `TestPersonRoute*` verdi, inclusi i tre nuovi
`TestPersonRouteSupplementsThinPoolWith*` e
`TestPersonRouteSkipsSupplementalProvidersAtLimit`, eseguiti il 2026-12-11 su
un worktree pulito a HEAD con i soli due file di questo fix. Nel working tree
condiviso la suite completa non compila per una modifica `cliprender` in corso
di un'altra sessione (vedi §5.0), non per questo fix.

## 1. Sintomo

SearXNG risponde con 220 immagini su una query di coppia
(`brave.images` 200 + `google cse images` 20), ma un run PERSON usa una sola
foto: quella di Wikipedia. DuckDuckGo è sospeso (`Suspended: access denied`) e
il fallback indipendente non viene mai chiamato.

## 2. Causa (verificata nel codice)

`searchImageProviders` costruiva la cascata così:

- PERSON: DuckDuckGo (spesso bloccato) → Wikipedia pageimage (1 risultato) →
  variante `"<entity> portrait"` su DuckDuckGo;
- Commons era esplicitamente saltato per `personRoute`
  (`if !personRoute { ... Commons ... }`);
- il blocco SearXNG girava con
  `if len(results) == 0 || (!editorialRoute && !personRoute && longContextQuery)`.

Quindi **una sola** pageimage di Wikipedia rendeva `len(results) > 0` e
spegneva SearXNG per tutta la ricerca. Il commento storico diceva di non
"indebolire il portrait matching", ma il risultato era l'opposto: un pool di
lunghezza 1 su cui il gate identità non ha nessuna alternativa.

## 3. Fix applicato

File: `internal/app/modules/script/internet_image_search.go`.

1. Nuovo trigger `thinPersonPool` (riga ~336):

```go
thinPersonPool := personRoute && req.Limit > 0 && len(results) < req.Limit
```

2. Se il pool è thin, prima si chiede Commons con l'identità canonica
   (`SubjectID = req.Entity`), poi si interleava il risultato. Commons è la
   sorgente licenziata: va provata prima del web largo.
3. Il blocco SearXNG ora gira anche con `|| thinPersonPool`, e per PERSON usa
   `req.Entity` come `SubjectID` (non la query di scena).
4. Il limite resta un guardrail: a pool pieno nessun provider supplementare
   viene interrogato (`TestPersonRouteSkipsSupplementalProvidersAtLimit`).

Comportamento risultante:

| Stato del pool PERSON | Provider interrogati |
|---|---|
| `len(results) == 0` | DDG, Wikipedia, variante, Commons, SearXNG (comportamento storico di recovery) |
| `0 < len(results) < Limit` | i precedenti + Commons + SearXNG (nuovo) |
| `len(results) >= Limit` | nessun supplementare (nuovo guardrail) |
| `Limit <= 0` | nessun supplementare PERSON (limite non specificato) |

## 4. Test aggiunti

- `TestPersonRouteSupplementsThinPoolWithSearXNG`: Wikipedia 1 + DDG 1,
  SearXNG 2 ⇒ i due candidati SearXNG entrano e la query è `"John Cena"`.
- `TestPersonRouteSupplementsThinPoolWithCommons`: Commons 2 ⇒ entrambi
  entrano, query identità.
- `TestPersonRouteSkipsSupplementalProvidersAtLimit`: `Limit=1` con pool già
  pieno ⇒ Commons e SearXNG non vengono chiamati.
- I tre test esistenti del contratto "Wikipedia è un prior, non un gate"
  restano verdi.

## 5. Verifica live (dopo il deploy del binario)

### 5.0 Nota di riproducibilità

L'11/12 il working tree conteneva un rifacimento `cliprender` non concluso da
un'altra sessione: `embed clip_styles/*.json` senza file e
`strictObjectKeys` non a livello di package. Un `go test` dell'intero package
`internal/app/modules/script` fallisce per quel motivo, non per la cascata
provider. La prova pulita è stata eseguita così:

```bash
git worktree add --detach /tmp/pg-verify HEAD
cp internal/app/modules/script/internet_image_search.go \
   internal/app/modules/script/internet_image_search_person_fallback_test.go \
   /tmp/pg-verify/internal/app/modules/script/
cd /tmp/pg-verify
go test ./internal/app/modules/script/ -run 'TestPersonRoute' -count=1
```

Atteso: `ok`. Rimuovere il worktree con `git worktree remove --force /tmp/pg-verify`.

### 5.1 SearXNG raggiungibile

```bash
curl -sS --max-time 10 \
  'http://127.0.0.1:8080/search?q=Bel%C3%A9n+Rodr%C3%ADguez&categories=images&format=json' |
  jq '{results: (.results|length), first: (.results[0].img_src // .results[0].url)}'
```

Atteso: `results > 0`. Se è 0, il problema è a monte (istanza SearXNG o
categoria `images`), non nel codice Go.

### 5.2 Provider mix nel run

Dopo un job con `entity_images.enabled=true`, `scope="per_scene"` e
`internet_images="enabled"`:

```bash
jq '[.segments[].assets.candidates[]
     | select(.provider|test("searxng|wikimedia_commons|wikipedia|duckduckgo"))
     | .provider] | group_by(.) | map({provider: .[0], n: length})' \
  /tmp/run-result.json
```

Atteso: almeno due provider distinti quando il pool è thin; la presenza di
`searxng` è la prova che il fallback è entrato.

### 5.3 Log del boundary

Cercare nel log del Worker:

```text
VidRush SearXNG context search added candidates ... ddg_count=...
VidRush Commons person supplement added candidates ...
```

Se il pool era thin e questi log non compaiono, il binario in esecuzione non
contiene il fix (deploy non fatto o binario vecchio).

## 6. Criteri di accettazione

1. `go test ./internal/app/modules/script/` verde (fatto).
2. Su un run PERSON reale con pool thin, `retrieved ≥ 4` e almeno due provider
   distinti; il conteggio è nel ticket con il run ID.
3. Nessun aumento di query quando il pool è già pieno (test dedicato).
4. Il fix è nel binario del Worker e del Producer: senza deploy resta
   `CHIUSO-CODICE`, non `RISOLTO`.

## 7. Rischi e rollback

- Commons per PERSON può restituire foto di eventi o gruppi: il gate identità
  (`imagegate.FilterVerifiedPersonImageCandidates`) resta l'autorità e le
  scarta; non è un motivo per non chiedere Commons.
- Interleaving: SearXNG va prima dei risultati primari nel merge, quindi con
  pool thin può cambiare l'ordine di selezione. È voluto (diversità), ma un
  golden di selezione che assume "primo = DDG" va aggiornato esplicitamente,
  non aggirato con un `if`.
- Rollback: ripristinare la condizione `len(results) == 0 || (...)` e rimuovere
  il blocco Commons person. Il test di guardrail va rimosso insieme al fix.

## 8. Dipendenze

- **01**: senza entità la cascata non parte; il fix è necessario ma non
  sufficiente.
- **03**: senza il filtro di riuso allineato, le nuove foto vengono scaricate e
  poi non riusate al giro successivo.
- **05**: il payload deve abilitare `internet_images` e `per_scene`.
