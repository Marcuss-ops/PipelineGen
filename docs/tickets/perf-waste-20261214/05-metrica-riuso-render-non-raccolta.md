# 05 — L'hit rate della cache render non viene raccolto da nessuno

**Data:** 2026-12-14
**Priorità:** P1 (è il numero che dice se il render è sprecato)
**Area:** `internal/capabilities/localization/reuse_metrics.go` + `/metrics` del Producer
**Stato:** FATTO (2026-12-14, resta lo scrape fuori repo)
**Evidenza (misura prima, 2026-12-14):**

```
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8000/metrics
401

curl -sS http://127.0.0.1:8081/metrics | grep -c '^localized'
0          # l'endpoint 8081 espone solo il registry di RenderingGen (13 famiglie)

ps -eo cmd | grep -iE 'prometheus|grafana' | grep -v grep
(vuoto)
```

La metrica esiste, l'endpoint esiste ma richiede un token, e nessun processo la
raccoglie. In pratica il tasso di riuso dei render non è osservabile.

## Sintomo

`localized_render_reuse_total{result,reason}` è definita in
`internal/capabilities/localization/reuse_metrics.go:17` e incrementata da
`recordReuseHit`/`recordReuseMiss`. Non compare in nessuna serie storica, quindi
non si può rispondere a "la cache dei render funziona?" senza leggere i log.

Nello stesso periodo il journal mostra `localized render checkpoint reused` su
45/45 clip: il dato esiste negli eventi, non nelle metriche.

## Causa

Tre cause indipendenti:

1. `/metrics` è fail-closed: senza `METRICS_AUTH_TOKEN` risponde 401
   (`internal/platform/httpserver/routes_metrics.go:33`). Il comportamento è
   voluto; il problema è che nessuno ha configurato il token e lo scrape.
2. `http://127.0.0.1:8081/metrics` è il registry di RenderingGen, non quello
   dell'applicazione: espone solo `renderinggen_*`.
3. Non c'è un Prometheus (né equivalente) sull'host: nessuno scrape.

## Come risolverlo

### Passo 1 — Generare il token

```bash
openssl rand -hex 32
```

Salvarlo fuori dal repository, per esempio in
`~/.config/velox/metrics.token` con permessi `600`, e passarlo al servizio via
drop-in (non modificare `config.yaml` con un segreto):

```bash
sudo systemctl edit pipelinegen.service
```

```ini
[Service]
Environment=METRICS_AUTH_TOKEN=<64-hex>
```

```bash
sudo systemctl daemon-reload && sudo systemctl restart pipelinegen.service
```

### Passo 2 — Verificare l'esposizione

```bash
curl -s -H "Authorization: Bearer $METRICS_AUTH_TOKEN" http://127.0.0.1:8000/metrics \
  | grep -E 'localized_render_reuse_total'
```

Esito atteso:

```
localized_render_reuse_total{reason="",result="hit"} 45
localized_render_reuse_total{reason="no_entry",result="miss"} 3
```

`reason` è già bounded nel codice: `no_entry`, più i motivi di
`ensureReusableBytes` (file mancante, size cambiata, hash diverso).

### Passo 3 — Raccogliere

Aggiungere uno scrape minimo (Prometheus o `prometheus-agent`, o anche il
`vmagent` già usato altrove se presente):

```yaml
scrape_configs:
  - job_name: pipelinegen
    scrape_interval: 30s
    authorization:
      type: Bearer
      credentials_file: /home/pierone/.config/velox/metrics.token
    static_configs:
      - targets: ["127.0.0.1:8000"]
```

### Passo 4 — Due allarmi che rendono la metrica utile

```yaml
- alert: RenderReuseCacheNeverHits
  expr: |
    sum(rate(localized_render_reuse_total{result="hit"}[1h])) == 0
    and
    sum(rate(localized_render_reuse_total{result="miss",reason="no_entry"}[1h])) > 0
  for: 6h
  annotations:
    summary: "La cache dei render non fa mai hit: ogni clip paga il render GPU"

- alert: RenderReuseVerificationSlow
  expr: |
    histogram_quantile(0.95, rate(localized_render_reuse_verify_seconds_bucket[15m])) > 2
  for: 30m
  annotations:
    summary: "La verifica dei byte in cache costa più di 2s al p95"
```

Il secondo allarme esiste perché una cache che verifica troppo (hash di file
grandi) può costare più del render che evita.

### Passo 5 — Se non si vuole installare Prometheus

Alternativa minima, coerente con il repo: aggiungere a `admin job-timings` una
riga "render reuse" letta da un contatore persistito nel database di
osservabilità. Non creare un secondo sistema di misura: la metrica Prometheus
resta la fonte, il contatore è una sua proiezione periodica.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `internal/platform/httpserver/routes_metrics_test.go` (esistente, estendere) | token impostato, header corretto | 200 e corpo non vuoto |
| idem | token impostato, header assente | 401 |
| `localization/reuse_metrics_test.go` (nuovo) | un hit e un miss | i due contatori valgono 1, con `reason` etichettato |

## Verifica

```bash
curl -s -H "Authorization: Bearer $METRICS_AUTH_TOKEN" http://127.0.0.1:8000/metrics | grep overlay_render_cache_requests_total
```

Esito atteso: la famiglia presente, con `hit` > 0 su una run che riusa i render.

## Criterio di chiusura

- [x] `overlay_render_cache_requests_total` visibile su `/metrics` con bearer valido (route e famiglia metriche testati).
- [ ] Uno scrape attivo da almeno 24 h (configurazione Prometheus esterna).
- [ ] L'allarme `RenderReuseCacheNeverHits` valutato su dati reali (configurazione esterna).
- [ ] Valore `hit` > 0 registrato durante un resume live dopo il deploy.

## Rischi

- Il token su `/metrics` è un segreto: non metterlo in `config.yaml`, nello
  `status` di sistema, né nei log. Verificare che il drop-in non finisca in un
  backup pubblico.
- Lo scrape loopback funziona solo se l'app ascolta su loopback o se il token è
  impostato: entrambe le condizioni sono rispettate da `VELOX_HOST=127.0.0.1`.

## Esito (2026-12-14)

**File modificati**

- `internal/platform/observability/metrics_render_cache.go` (nuovo):
  `overlay_render_cache_requests_total{outcome}`. L'etichetta è il vocabolario
  che il submit path già scrive in `RenderCompletionMetrics.CacheOutcome`
  (`hit`, `miss_stored`, `invalid_rerender_stored`, `disabled`, …), così metrica
  e record dell'attempt non possono divergere.
- `internal/capabilities/scripts/renderqueue/render_queue_completion.go`:
  `observeCompletionWait` incrementa il contatore una volta per attempt
  concluso. Il punto è scelto apposta: `applyOverlayRenderCacheTiming` gira fino
  a 3 volte per richiesta (iniziale, dopo l'attesa, dopo lo store) e contare lì
  gonfierebbe il rapporto di riuso.
- `internal/platform/httpserver/routes_metrics_test.go` (nuovo): il route
  `/metrics` con token risponde 401 senza header, con token sbagliato e con un
  prefisso del token; 200 solo col bearer esatto. Un bind non loopback senza
  token non monta il route (404). Lo scrape contiene la famiglia nuova.

**Test**

```bash
go test ./internal/platform/httpserver/ -run 'MetricsRoute|RenderCacheOutcome' -count=1 -v   # ok
```

**Criteri**

- [x] Il rapporto di riuso è esposto su `/metrics`.
- [x] Il route è coperto da test (token, prefisso, bind pubblico).
- [ ] Scrape Prometheus e allarmi: vivono fuori da questo repository.
