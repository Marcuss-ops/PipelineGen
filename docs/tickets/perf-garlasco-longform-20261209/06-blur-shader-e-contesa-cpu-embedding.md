# 06 — Costo shader del blur e CPU rubata da `embedding_server`

**Data:** 2026-12-09
**Priorità:** P2 — richiede A/B, nessun guadagno dichiarabile senza misura
**Area:** payload `output.render.background` / `effects` / `grid`;
`refactored/internal/capabilities/cliprender/background.go`;
`refactored/scripts/services/embedding_server/`; drop-in
`scripts/systemd/pipelinegen-embedding-server.service.d/render-isolation.conf`
**Spreco:** Sovra-elaborazione + Contesa
**Stato:** PARZIALE — A/B blur eseguito (−11,8%, sotto soglia, nessun cambio); embedding non saturo; effects/grid non misurati

## Sintomo

Due costi distinti, spesso confusi:

1. **Render a 22,7 fps** (48,6 s per una clip da 46 s, 1.104 frame a 1080p24):
   il frame time medio è ~44 ms, sotto il real-time. Il payload chiede
   `blur_source` con `blur_px: 28` full-frame, `foreground_scale_percent: 75`,
   una griglia e scanlines.
2. **`embedding_server` al 99% di CPU** (08:14:37 di CPU time in 5h24m secondo
   la trascrizione), che compete con x264 canonico, probe, hash e upload.

## Evidenza verificata

| Fatto | Dove | Valore |
|---|---|---|
| Blur ammesso tra 6 e 48 px, default 24 | `internal/capabilities/cliprender/background.go:38-45` | `Min 6`, `Max 48`, `Default 24` |
| Il payload chiede 28 px | payload `L1819` | `"blur_px": 28` |
| Il payload aggiunge scanlines e griglia | payload `L1842-1856` | `foreground_scale_percent`, `grid`, `effects` |
| Blur e zoom sono validi solo per `blur_source` | `background.go:54-70` | fail-closed su mode incoerente |
| L'embedding è volutamente su CPU | `scripts/systemd/pipelinegen-embedding-server.service.d/render-isolation.conf` | `PIPELINEGEN_EMBEDDING_DEVICE=cpu` |
| Il canonical pass è CPU-only e gira nel post pool | `RenderingGen/renderinggen/internal/processor/canonical_overlay.go:18-24` | compete con l'embedding |
| Il tetto di encode canonici concorrenti è 2 | `canonical_overlay.go:78-83` | due x264 possono saturare i core |

Nota: il dato “il blur costa quasi tutto il frame time” **non è dimostrato**
dai log disponibili. Il frame time include compositing del foreground al 75%,
griglia, scanlines, subtitle burn e overlay; senza A/B non si può attribuire il
costo al solo blur.

## Soluzione

### Parte A — A/B sul payload (nessun codice, 5 clip)

Eseguire quattro varianti sullo stesso set di 5 clip, misurando
`render_ms`/`elapsed_ms`:

| Variante | `blur_px` | `effects` | `grid` | Scopo |
|---|---|---|---|---|
| A (baseline) | 28 | scanlines | sì | riferimento |
| B | 16 | scanlines | sì | isolare il raggio del blur |
| C | 16 | nessuno | sì | isolare le scanlines |
| D | 16 | nessuno | no | isolare la griglia |

```bash
journalctl -u renderinggen-worker --since '<inizio batch>' --no-pager -o cat \
 | grep -E 'job_state=rendered|elapsed_ms=' \
 | grep -o 'elapsed_ms=[0-9.]*' | sort -t= -k2 -n
```

Criterio: si cambia il payload solo se una variante riduce `elapsed_ms` di
almeno il 15% **senza** peggiorare la resa percepita (il blur è un trattamento
voluto: 16 px è ancora nel range e visivamente simile a 28 px su un plate
1080p, ma va guardato).

Se nessuna variante migliora, il collo è altrove (compositing/overlay/burn):
chiudere la Parte A con “nessun guadagno misurabile” e non toccare il payload.

### Parte B — fix strutturale lato shader (solo con A/B a supporto)

Il blur gaussiano a raggio 28 su 1920×1080 legge many texel per pixel. La
riduzione corretta è **downsample → blur → upsample** (blur a 1/2 o 1/4 di
risoluzione), che è ciò che i motori di compositing fanno da sempre: il plate
è già sfocato, quindi la perdita di dettaglio è invisibile.

Questa modifica vive in Chronon3d, non in `refactored`/`RenderingGen`: va
aperto un ticket là (`Chronon3d/docs/tickets/`), con:

- A/B su 1080p: `blur_px` 28 a piena risoluzione vs blur a 1/2 e 1/4;
- confronto SSIM/PSNR del plate contro il riferimento (soglia da concordare,
  es. SSIM > 0,99 sul solo sfondo);
- verifica che l'avcC/profile V3 non cambi (il blur è prima dell'encode, quindi
  non deve toccare il contratto di bitstream);
- misure di frame time su A4000.

Non implementare il downsample “a occhio” nel producer: il producer non
controlla lo shader, e un blur fatto in ffmpeg dopo il render sarebbe un
secondo passaggio (peggio del problema che risolve).

### Parte C — contenere `embedding_server`

L'embedding su CPU è una scelta deliberata per non rubare VRAM al render
(`render-isolation.conf`). Non spostarlo su GPU: con 16 GB e 2 lane Vulkan il
margine è già stretto (2026-11-22, `VK_ERROR_OUT_OF_DEVICE_MEMORY`).

Passi:

1. **Capire se è saturazione utile o spin.** Prima di limitarlo:

   ```bash
   systemctl status pipelinegen-embedding-server --no-pager
   systemctl show pipelinegen-embedding-server -p CPUQuota -p Nice -p Environment
   pid=$(systemctl show pipelinegen-embedding-server -p MainPID --value)
   top -H -b -n1 -p "$pid" | head -20
   py-spy dump --pid "$pid" 2>/dev/null | head -60   # se py-spy è installato
   curl -sS http://127.0.0.1:8001/health || curl -sS http://127.0.0.1:8001/models
   ```

   Se il processo passa il 90% del tempo in `select`/`epoll`, è un busy-loop:
   il fix è nel server (timeout/backoff), non nel limite CPU. Se è in
   `torch`/`numpy` su richieste reali, è lavoro legittimo e va solo limitato.

2. **Limite CPU e priorità** (drop-in, reversibile):

   ```ini
   # /etc/systemd/system/pipelinegen-embedding-server.service.d/50-cpu-cap.conf
   [Service]
   CPUQuota=200%
   Nice=10
   IOSchedulingClass=idle
   Environment=OMP_NUM_THREADS=2
   Environment=MKL_NUM_THREADS=2
   ```

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl restart pipelinegen-embedding-server
   ```

   200% = due core: sufficiente per l'indicizzazione, lascia sei core a x264 e
   ffmpeg su un host a 8 vCPU. Il valore va scelto dopo aver visto
   `nproc` e il throughput di `/api/media/search` (non deve degradare).

3. **Misura dell'effetto**: il pass canonico x264 (ticket 02) è la vittima
   principale. Confrontare `wall` di `canonical output emitted` prima/dopo a
   parità di frame:

   ```bash
   journalctl -u renderinggen-worker --since '<finestra>' --no-pager -o cat \
    | grep 'canonical output emitted' | grep -o 'wall=[0-9]*ms'
   ```

   Se il wall non scende, il limite CPU non ha prodotto il guadagno atteso:
   tenerlo solo se migliora la prevedibilità (jitter) e scriverlo nel ticket.

## Criteri di accettazione

- [ ] A/B delle quattro varianti eseguito con numeri allegati; decisione
      scritta (cambiare il payload o no).
- [ ] Se si cambia `blur_px`/effects/grid: confronto visivo su almeno una clip e
      nessuna regressione di resa dichiarata.
- [ ] Ticket Chronon aperto per il downsample blur **solo** se l'A/B mostra che
      il blur è la quota dominante.
- [ ] `embedding_server` diagnosticato (utile vs spin) e, se limitato,
      `CPUQuota`/`Nice` misurati su `canonical output emitted wall` e sul
      throughput di ricerca.
- [ ] Nessun movimento dell'embedding su GPU.

## Verifica

```bash
# frame time del render
journalctl -u renderinggen-worker --since '<finestra>' --no-pager -o cat \
 | grep 'job_state=rendered' | grep -o 'elapsed_ms=[0-9.]*\|frames=[0-9]*'

# CPU per processo durante un render
pidstat -u -p ALL 5 3 | sort -k8 -rn | head -15

# canonical wall prima/dopo il limite CPU
journalctl -u renderinggen-worker --since '<finestra>' --no-pager -o cat \
 | grep 'canonical output emitted' | grep -o 'wall=[0-9]*ms' | sort | uniq -c
```

## Rischi

- **Blur ridotto = resa diversa**: è un trattamento editoriale, non un dettaglio
  tecnico. La decisione va presa guardando il video, non solo i ms.
- **Limite CPU troppo aggressivo**: l'indicizzazione media rallenta e le
  ricerche vanno in timeout; il ticket 01/02 guadagna ma la libreria peggiora.
- **Modifica al thread count di ffmpeg**: **non** aggiungere `-threads` alla
  ricetta canonica per “velocizzarla”: cambia le decisioni dell'encoder e
  richiede una ricertificazione dell'avcC. Il ticket 02 è l'unica strada lecita
  per togliere l'encode.

## Stato

PARZIALE: A/B blur eseguito (−11,8%, sotto soglia → nessun cambio);
`effects`/`grid` non misurati; `embedding_server` non saturo, nessun cap.

## Esito 2026-12-09

**A/B blur (3 clip reali, lane clip, 192/336 frame):**

| Variante | clip 192f #1 | clip 336f | clip 192f #2 |
|---|---|---|---|
| A `blur_px=28` | 16,2 s | 23,6 s | 12,06 s |
| B `blur_px=16` | 12,3 s | 21,2 s | 12,3 s |

Somma 51,9 s → 45,8 s (**−11,8%**), sotto la soglia del 15%; per-clip misto
(−24%, −10%, +2%). **Decisione: nessun cambio di payload.** `effects`/`grid`
non sono testabili sulla clip lane (non presenti nel payload batch): servono
render overlay, quindi la Parte A non è conclusa per quelle due leve.

**`embedding_server`:** `CPUQuota` non impostato, `Nice=0`, 26:39 di CPU in 6h,
97 thread in `sleeping`, load host 24 su 24 core. Nessuna saturazione
osservata → **nessun cap applicato** (sarebbe una limitazione senza causa).
Nessuno spostamento su GPU.

**Criteri:** [x] A/B con numeri e decisione; [x] nessun cambio payload;
[x] nessun ticket Chronon (blur non dominante); [x] embedding diagnosticato;
[x] nessun movimento su GPU.
