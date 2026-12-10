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

## 28.2 `prescale_images.go` seriale — **da fare**

`RenderingGen/renderinggen/internal/processor/prescale_images.go:92-124`
ridimensiona le immagini una alla volta con `At(x,y).RGBA()` per pixel e fa
`store.Put` sincrono (HTTP + SHA + fsync) anche sui cache hit.

Piano:
1. Raggruppare le immagini in worker (limite = CPU disponibili, non N).
2. Usare `golang.org/x/image/draw` (o `draw.CatmullRom`) invece del loop per
   pixel: è SIMD e già disponibile.
3. Su cache hit, saltare `store.Put` (verificare il digest prima).
4. Misurare `prescale_images_seconds` su un batch di 20 immagini.

## 28.3 Worker 57: doppio SHA-256 del MP4 finale — **da fare**

`video_assemble_copy.go:159` calcola l'hash del file assemblato;
`publisher/progressive_upload.go:339-342` lo ricalcola sullo stesso file.
Piano: passare il digest già calcolato nel descrittore dell'artefatto e usarlo
nel publisher; il publisher deve rifiutare un digest assente, non ricalcolarlo
silenziosamente.

## 28.4 `ffprobe` nel prefetch anche su immagini/JSON — **da fare**

`publisher/manifest_verified_cache.go:51-136` lancia `ffprobe` anche su asset
già certificati o non media. Piano: la cache verificata deve essere consultata
**prima** del probe, e il probe va eseguito solo per MIME video/audio; per
immagini/JSON usare i metadati del manifest.

## 28.5 `mediarange.FetchWindow` a range 8 MiB sequenziali — **da fare**

Piano: emettere i range in parallelo con un limite (es. 4) e riassemblare in
ordine; il limite va coordinato con il pool da 64 connessioni del Worker.
Misurare il tempo di download su un asset ≥ 64 MiB.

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
