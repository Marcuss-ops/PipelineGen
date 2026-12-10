# 28 — C11: verifiche e trasferimenti seriali

**Stato:** **fatto** nel codice (`RenderingGen` `a0c414e`, `VeloxEditiingg`
`4509c8be`); restano i deploy e le misure live.

## 28.1 `ValidateDecodeSampled`: 3 ffmpeg in serie — **fatto**

`RenderingGen/renderinggen/internal/media/decode.go:75-93` eseguiva tre
passate read-only sullo stesso file in sequenza (traversal keyframe, head,
tail). Il verdetto è il massimo dei tre, non la somma.

Fix: le tre passate girano in goroutine con `sync.WaitGroup`; gli errori sono
raccolti per indice e restituiti nell'ordine canonico. Il contesto condiviso
interrompe le altre passate su cancellazione. Test media verdi.

Misura attesa: ~2-2,5× sul tempo della verifica (da confermare con
`go test -bench` o un timing sul job reale).

## 28.2 `prescale_images.go` seriale — **fatto**

Le immagini uniche vengono decodificate/ridimensionate da 4 worker, con ordine
di prima apparizione preservato e primo errore deterministico. La
pubblicazione in `applyPrescaledImages` usa un pool di 4; l'unione degli alias
resta sequenziale perché muta lo stato condiviso.

Il `store.Put` sui cache hit è **stato lasciato**: non è solo una riscrittura,
è anche la riparazione di un oggetto L3 mancante o corrotto. Saltarlo in modo
sicuro richiede una `HEAD`/verifica del digest, non un semplice `continue`.

Misura residua: `prescale_images_seconds` su un batch di 20 immagini.

## 28.3 Worker 57: doppio SHA-256 del MP4 finale — **fatto**

`ProgressiveUploadOptions.KnownSHA256` salta il secondo passaggio completo sul
file; è cablato da `req.WorkerSHA256` in entrambi i percorsi di upload
progressivo. Se il digest manca, il publisher mantiene il calcolo (fail-safe),
non inventa un'identità.

Verifica: `go test ./internal/publisher/ ./internal/taskrunner/executors/`.

## 28.4 `ffprobe` nel prefetch anche su immagini/JSON — **fatto**

`ComputeVerifiedLocalManifest` salta il probe per `.json`, `.txt`, `.xml`,
`.srt`, `.vtt`, `.md`, `.csv`, `.html`, `.yaml`, `.yml`. La decisione è per
estensione, non per MIME: un `.mp4` troncato viene sniffato come `text/plain` e
deve continuare a essere probeato (il test esistente lo pinna).

Le immagini ora usano un fast path header-only: `image.DecodeConfig` ricava
width/height/formato senza lanciare ffprobe. Il probe resta per i video e per
gli asset non riconosciuti.

## 28.5 `mediarange.FetchWindow` a range 8 MiB sequenziali — **fatto**

`writeSparseFile` consuma i range con un pool di 4 worker (`sparseFetchConcurrency`)
e `WriteAt` su finestre disgiunte; il contatore dei byte scaricati è atomico e
la verifica dei blocchi è resa thread-safe con `verifyMu` e buffer per call.

Misura residua: tempo di download su un asset ≥ 64 MiB e conflitti `verifyMu`
prima/dopo.

## Verifica

```bash
cd RenderingGen/renderinggen && go build ./internal/media/ ./internal/processor/ && \
  go test ./internal/media/ ./internal/processor/
cd VeloxEditiingg/RemoteCodex/native/worker-agent-go && go build ./... && \
  go test ./internal/publisher/ ./internal/taskrunner/executors/
```

## Rollback

28.1: rimettere il ciclo `for _, pass := range passes`. Gli altri fix sono
localizzati e indipendenti.
