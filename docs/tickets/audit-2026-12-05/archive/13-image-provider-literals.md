# [P2] Nomi dei provider immagini come literal fuori dalla tassonomia canonica

**Priorità:** P2
**Stato:** CLOSED (2026-12-05)
**Area:** literal di identità / change amplification
**Owner suggerito:** `internal/kernel/asset/provider_taxonomy.go` + i consumer elencati
**Rischio regressione:** Basso (sostituzione meccanica), Medio se i literal non coincidono per case

## Evidenze

Costanti canoniche:

- `internal/kernel/asset/provider_taxonomy.go:34-38`
  ```go
  ProviderWikipedia        ImageProvider = "wikipedia"
  ProviderWikimediaCommons ImageProvider = "wikimedia_commons"
  ProviderDuckDuckGo       ImageProvider = "duckduckgo"
  ProviderSearXNG          ImageProvider = "searxng"
  ProviderDrive            ImageProvider = "drive"
  ```
- `internal/kernel/asset/detail/image_taxonomy.go:10` — `type ImageProvider = asset.ImageProvider` (alias, nessuna seconda dichiarazione).

Literal usati fuori dalla tassonomia, in decisioni di routing/budget:

| File:linea | Uso |
|---|---|
| `internal/capabilities/scripts/searchpolicy/routing.go:50,52` | ritorno di classe → `"duckduckgo"`, `"wikimedia_commons"` |
| `internal/capabilities/scripts/semanticplan/semantic_search_batch.go:125-127` | `registry.Configure("wikimedia_commons", …)`, `"duckduckgo"`, `"searxng"` |
| `internal/capabilities/scripts/semanticplan/semantic_search_batch.go:177` | `imageProviderPreflightLanes = []string{"wikimedia_commons", "duckduckgo", "searxng"}` |
| `internal/app/modules/script/internet_image_search.go:222,236,267,301,330` | `ResolveProvider("wikimedia_commons"|"duckduckgo"|"searxng")` |
| `internal/app/wiring/wire_script_resolvers.go:256,349` | confronto con `"duckduckgo"`, default `"searxng"` |
| `internal/kernel/script/vidrush.go:25` | switch su `"duckduckgo", "wikimedia_commons", "wikipedia", "searxng"` |
| `internal/capabilities/scripts/vidrush/entity_image_resolver.go:487` | switch su `"wikipedia", "wikimedia", "wikimedia_commons", "wikidata"` |
| `internal/platform/sqlite/mediaregistry/canonical_identity.go:278` | `case "internet_images", "duckduckgo", "wikimedia_commons", "searxng":` |
| `internal/capabilities/research/provider_duckduckgo.go:116` | `func (d *DuckDuckGoSearchProvider) Name() string { return "duckduckgo" }` |

Inoltre il commento del registry di retrieval dichiara una chain di 4 provider ma ne registra 5:

- `internal/capabilities/images/search/provider_registry.go:14-15` — "Default order is Wikipedia → SearXNG → DuckDuckGo → Drive".
- `:47-56` — `NewDefaultProviderRegistry` inserisce `Wikipedia, WikimediaCommons, SearXNG, DuckDuckGo, DriveImageProvider`.

## Perché è un problema architetturale

Il nome del provider è un **fatto di identità** che attraversa routing, budget di rate-limit, preflight, resolver e persistenza. Oggi vive in una costante canonica e in ≥15 literal. Una rename (es. `wikimedia_commons` → `wikimedia`) richiederebbe di modificare tutti i punti elencati; ogni punto dimenticato non produce un errore di compilazione ma un **fallback silenzioso** (provider non trovato → si passa al successivo, o il budget non viene applicato).

Il caso `entity_image_resolver.go:487` mostra già un drift: accetta `"wikimedia"` (senza `_commons`), una variante che non esiste nella tassonomia.

Il commento "4 provider" contro 5 registrati è una seconda verità sullo stesso ordine di fallback: chi legge il commento per capire la priorità ottiene una risposta sbagliata (WikimediaCommons è registrato tra Wikipedia e SearXNG).

## Fatto duplicato / owner

- Fatto: "quali provider immagine esistono e come si chiamano".
- **Owner canonico raccomandato:** `internal/kernel/asset/provider_taxonomy.go` (costanti). La chain di fallback appartiene a `internal/capabilities/images/search/provider_registry.go` (una sola lista ordinata, non un commento).

## Intervento consigliato

1. Sostituire i literal con `asset.ProviderDuckDuckGo`, `asset.ProviderWikimediaCommons`, ecc.
2. Per `searchpolicy/routing.go` e `semanticplan`, derivare le lane dalla chain canonica dei provider invece di una seconda slice.
3. Correggere il commento della chain o il codice, e aggiungere un test che asserisca l'ordine esatto (5 provider).
4. Aggiungere al gate `percheck_identity_ssot` (o a un `percheck` affine) i nomi dei provider immagine, come già fatto per gli eventi.

## Cosa eliminare dopo la migrazione

- `imageProviderPreflightLanes` (sostituita dalla chain canonica).
- Le varianti non canoniche (`"wikimedia"`) nei resolver.
- Il commento con la chain duplicata.

## Verifica

```text
go test ./internal/kernel/asset/ ./internal/capabilities/images/search/ ./internal/capabilities/scripts/searchpolicy/ -count=1
rg -n '"duckduckgo"|"searxng"|"wikimedia_commons"' internal -g '*.go' -g '!*_test.go'   # deve restare solo la tassonomia
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** I literal dei provider immagine sono sostituiti da `asset.Provider*` in 8 file; gli alias non canonici `"wikimedia"`/`"wikidata"` sono stati rimossi perché il check sull'host copre già quei casi. L'ordine di risoluzione è fissato da un test esplicito.

**Verifica eseguita.**

```text
go test ./internal/capabilities/... ./internal/kernel/asset/... -count=1   → ok
nuovo test: TestDefaultProviderRegistryOrder (internal/capabilities/images/search/resolve_test.go)
```
