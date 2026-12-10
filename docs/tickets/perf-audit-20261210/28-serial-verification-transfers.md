# 28 — C11: verifiche e trasferimenti seriali

**Stato:** parziale. Il primo fix è applicato; gli altri hanno un piano puntuale.

## 28.1 `ValidateDecodeSampled`: 3 ffmpeg in serie — **fatto**

`RenderingGen/renderinggen/internal/media/decode.go:75-93` eseguiva tre
passate read-only sullo stesso file in sequenza (traversal keyframe, head,
tail). Il verdetto è il massimo dei tre, non la somma.

Fix: le tre passate girano in goroutine con `sync.WaitGroup`; gli errori sono
raccolti per indice e restituiti nell'ordine canonico. Il contesto condiviso
interrompe le altre passate su cancellazione. Test media verdi.

Misura attesa: ~2-2,5× sul tempo della verifica (da confermare con
`go test -bench` o un timing sul job reale).

## 28.2 `prescale_images.go` seriale — **parziale (decode fatto)**

Le immagini uniche vengono ora decodificate/ridimensionate da 4 worker, con
ordine di prima apparizione preservato e primo errore deterministico. Restano
la pubblicazione seriale in `applyPrescaledImages` e il `store.Put` anche sui
cache hit.

`RenderingGen/renderinggen/internal/processor/prescale_images.go:92-124`
ridimensiona le immagini una alla volta con `At(x,y).RGBA()` per pixel e fa
`store.Put` sincrono (HTTP + SHA + fsync) anche sui cache hit.

Piano residuo:
1. Pubblicare i derivati con un pool limitato invece del ciclo seriale.
2. Su cache hit, saltare `store.Put` dopo aver verificato il digest.
3. Misurare `prescale_images_seconds` su un batch di 20 immagini.

## 28.3 Worker 57: doppio SHA-256 del MP4 finale — **da fare**

`video_assemble_copy.go:159` calcola l'hash del file assemblato;
`publisher/progressive_upload.go:339-342` lo ricalcola sullo stesso file.
Piano: passare il digest già calcolato nel descrittore dell'artefatto e usarlo
nel publisher; il publisher deve rifiutare un digest assente, non ricalcolarlo
silenziosamente.

## 28.4 `ffprobe` nel prefetch anche su immagini/JSON — **parziale (documenti fatti)**

`ComputeVerifiedLocalManifest` ora salta il probe per `.json`, `.txt`, `.xml`,
`.srt`, `.vtt`, `.md`, `.csv`, `.html`, `.yaml`, `.yml`. La decisione è per
estensione, non per MIME: un `.mp4` troncato viene sniffato come `text/plain` e
deve continuare a essere probeato (il test esistente lo pinna). Le immagini
restano probeate perché width/height alimentano il manifest.

`publisher/manifest_verified_cache.go:51-136` lancia `ffprobe` anche su asset
già certificati o non media. Piano residuo: consultare la cache verificata **prima** del probe anche sui
media già certificati e usare le dimensioni note per le immagini, evitando
ffprobe dove il manifest porta già width/height.

## 28.5 `mediarange.FetchWindow` a range 8 MiB sequenziali — **già parallelo (claim superato)**

Verificato il 2026-12-10: `writeSparseFile` usa `forEachSparseChunk`, che
consuma i range con un pool bounded (`sparseFetchConcurrency`) e `WriteAt` su
finestre disgiunte. Non serve alcuna modifica; il limite del pool resta il
knob da misurare su un asset ≥ 64 MiB.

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
