# 03 — Worker 57: ammissione, priorità e retention

**Dove vive:** `VeloxEditiingg`
`RemoteCodex/native/worker-agent-go/internal/worker/worker_claim_prewarm.go`
(`origin/main`, commit `a8a3e1dc`).
**Stato:** già implementato nel worker canonico; il 77 non lo modifica.

## Perché questo ticket esiste

Il prewarm del 77 non deve trasformarsi in una raffica di download che rallenta
il job foreground. Il worker canonico ha già le protezioni; questo ticket le
documenta perché sono parte del contratto operativo del 77.

## Ammissione

- Ogni richiesta può contenere al massimo **500** asset.
- Il worker valida SHA-256, size positiva, kind e locator HTTPS prima di
  accodare.
- Il pool di lavoro è fisso a **2** item per richiesta
  (`assetPrewarmWorkers = 2`).
- Un semaforo per worker (`prewarmSem`, capacità 2) limita il lavoro
  speculativo complessivo anche quando arrivano più richieste.
- Ogni item ha un timeout di **20 minuti**.
- Il contesto segue il lifecycle della sessione worker: alla chiusura della
  sessione il pool si ferma.
- Una richiesta vuota, non tipizzata o con più di 500 asset viene rifiutata e
  loggata.

## Priorità

I download prewarm usano `downloader.PrioritySpeculative`, inferiore al lavoro
foreground di un assemblaggio già ammesso.

Se un job foreground richiede lo stesso SHA:

- il download manager riusa il trasferimento in corso;
- il trasferimento viene promosso a priorità foreground;
- non parte un secondo download dello stesso contenuto.

Il prewarm è quindi un'anticipazione, non una prenotazione: non crea lease,
non crea task e non modifica il piano del job.

## Certificazione

Con `certify_video: true`:

- il worker esegue `video.source.certify.v1` sugli stessi byte già risolti;
- le certificazioni concorrenti per la stessa `(sha256, preparation revision)`
  condividono una sola esecuzione (`prewarmCertRuns`);
- il certificato viene restituito sul lifecycle stream e validato/registrato dal
  Master nello stesso registry usato da PREPARE/FINALIZE.

## Retention e cache

Il prewarm **non** crea una reservation nel `FutureAssetPlan`. Quindi un asset
può essere scaricato e poi rimosso dal GC della cache prima di FINALIZE se la
pressione disco è alta.

Non è stato introdotto un nuovo lease. La strategia è:

1. il prewarm copre la finestra tra preflight e handoff;
2. il job vero mantiene le sue reservation e rifà il download se serve;
3. la cache content-addressed riusa i byte se sono ancora presenti.

Prima di aumentare aggressivamente il prewarm bisogna verificare:

- la retention effettiva della cache del worker;
- lo spazio libero e la policy di eviction;
- che il prewarm non riduca la latenza foreground.

## Cosa non fare

- Non alzare `PrefetchMaxConcurrent` sopra `AssetDownloadConcurrency`: il
  vincolo documentato in `DataServer/internal/fleet/worker_config_executor.go`
  lascia almeno uno slot al lavoro foreground.
- Non assumere che `PrefetchMaxConcurrent` limiti il prewarm: il prewarm usa il
  cache resolver, non il controller `FutureAssetPlan`.
- Non mandare ogni overlay in una richiesta separata: il 77 usa batch da 16.

## Verifica live

```bash
# Worker connesso e capability
journalctl -u velox-worker -f | grep -E '\[PREWARM\]|asset.prewarm.v1'

# Una richiesta prewarm deve produrre:
#   [PREWARM] accepted request=... assets=N max_concurrent=...
#   [PREWARM] request=... asset=... verified and cached
#   [PREWARM] request=... asset=... verified, cached and source-certified
```

Controllare anche il download manager:

```bash
journalctl -u velox-worker -f | grep -E 'download.*(speculative|promot|dedup)'
```

## Criterio di chiusura

- Almeno un prewarm accettato e completato su Worker 57.
- Nessun aumento della latenza foreground misurato durante il prewarm.
- Un asset prewarmed ancora presente al momento di PREPARE (cache hit).
- Certificato `certify_video` visibile nel registry del Master.
