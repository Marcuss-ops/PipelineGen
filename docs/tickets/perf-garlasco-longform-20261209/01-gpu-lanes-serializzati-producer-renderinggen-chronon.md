# 01 — La GPU esegue un render alla volta: `gpu_lanes` e job slot, non `render_concurrency`

**Data:** 2026-12-09
**Priorità:** P0 — è la quota più grande del wall di un longform
**Area:** `RenderingGen/renderinggen/config.yaml` (`worker.gpu_lanes`,
`chronon.socket_paths`); drop-in systemd Chronon (`CHRONON_RENDER_JOB_SLOTS`);
payload `output.render.render_concurrency` (knob diverso, vedi §Mito)
**Spreco:** Attese (GPU ferma mentre i job sono pronti)
**Stato:** PARZIALE — secondo daemon e `gpu_lanes=2` applicati; concorrenza ≥2 verificata, GPU 46% e lane_wait p50 non soddisfatti (vedi Esito)

## Sintomo

Ogni clip aspetta in coda quasi quanto dura il render, e la GPU resta quasi
vuota:

```text
job_state=rendering  elapsed_ms=48627.0 frames=1104 fps=0.00
job_state=waiting_gpu lane_wait_ms=48459.1
```

`nvidia-smi` nello stesso intervallo: **19% GPU-Util, 43 W / 140 W,
2,4 GB / 16 GB VRAM**. Un solo render alla volta sulle unità del fan-out (~46 s
ciascuna): il `scene_ready_wait` del job v2 è rimasto fermo ~16 minuti dopo che
il TTS aveva già finito (vedi `00-INDEX.md`).

## Evidenza verificata nel repository

| Fatto | Dove | Valore |
|---|---|---|
| RenderingGen dichiara 2 lane nel config spedito | `RenderingGen/renderinggen/config.yaml:18` | `gpu_lanes: 2` |
| Con un solo socket/daemon le lane dichiarate non aumentano il parallelismo | `RenderingGen/renderinggen/internal/chronon/socket_spread.go:6-25`, `internal/config/lane_parity.go` | il daemon serializza; `gpu_lanes > 1` su 1 socket è dichiarato come non-aiuto |
| Il produttore verifica la parità lane/ammissione | `refactored/internal/platform/overlays/gpu_gate.go:40-54` | `RENDERINGGEN_GPU_SLOTS` **deve** uguagliare `worker.gpu_lanes` |
| Il fan-out dei render narrati non ha un semaforo proprio | `internal/capabilities/scripts/scene_ready_coordinator.go:362-424` | `dispatchSceneLocalizedRender` lancia goroutine |
| Il limite lato produttore è il gate condiviso del servizio | `internal/capabilities/localization/service.go:139-190, 225-340` | gate macchina = `localized_render_global_concurrency` (default **6**) |
| Il payload pinna `render_concurrency` a 1 | payload `L1816` | ma vedi §Mito: non serializza tra scene |

## Evidenza live (trascrizione 2026-12-09, da ri-misurare)

| Layer | Valore live | Nota |
|---|---|---|
| `/etc/renderinggen/renderinggen.yaml` | `worker.gpu_lanes: 1` | diverso dal default del repo (2) |
| `chronon3d.service.d/10-runtime.conf` | `CHRONON_RENDER_JOB_SLOTS=1` | un solo job slot per daemon |
| Daemon/socket attivi | solo `chronon3d_cli daemon -s /run/chronon3d/chronon.sock` | il config spedito ne prevede 3 (`chronon.socket_paths`) |
| VRAM per clip | 1,9 GB | con budget hard 12.288 MB |
| Render concorrenti osservati | 1 | `execution_slots_busy=2` in Chronon è la coda interna, non due job utente |

Quindi il parallelismo effettivo è **1**: il worker dichiara una lane e il
daemon esegue un job.

## Mito da sfatare: `render_concurrency` non serializza le scene

L'analisi iniziale indicava `"render_concurrency": 1` (payload L1816) come primo
layer di serializzazione. **Nel codice non è così:**

- `localizedRenderRequest` costruisce `LocalizationRequest` con **una sola
  lingua** (`internal/app/wiring/localizedrender/localized_render_request.go:109`:
  `Languages: []localization.LanguageRequest{{Language: identity.targetLang, ...}}`);
- `Service.Localize` crea un gate per-chiamata largo `min(gate macchina,
  richiesta)` e lo usa per i **piani della singola chiamata**
  (`localization/service.go:237-247`);
- con un piano solo, qualunque larghezza >= 1 produce lo stesso risultato: un
  render alla volta **dentro quella chiamata**.

La concorrenza tra scene è governata dal gate condiviso (6) e poi da
`gpu_lanes`/daemon. Portare `render_concurrency` a 4 è innocuo e corretto come
igiene (se un giorno una chiamata porta più piani), ma **non è la leva** che
sblocca il fan-out. Questo va scritto perché la prima analisi lo indicava come
fix primario: applicarlo da solo non cambierebbe il wall.

## Causa radice

Il parallelismo GPU è governato da due fatti che devono essere coerenti:

1. `worker.gpu_lanes` (RenderingGen) → quante lane ammettono job;
2. numero di socket/daemon × `CHRONON_RENDER_JOB_SLOTS` → quanti render il
   motore esegue davvero.

`pipeline_workers: 3` non c'entra: dimensiona la preparazione CPU, non la GPU
(vedi `RenderingGen/docs/tickets/pipeline-latency-2026-12-05/RG-LAT-02`).

Nota sulla regola di `RG-LAT-02` ("se `p50(lane_wait) >= p50(render)` non alzare
le lane"): qui la lane **non è ferma per assenza di lavoro**, è ferma perché c'è
un solo job slot. La regola serve a non alzare le lane oltre il numero di daemon
capaci di eseguirle; con 3 daemon e `gpu_lanes=1` il seguito corretto è alzare le
lane **fino al numero di daemon**, non oltre (e non alzare `gpu_lanes` contro un
solo socket).

## Soluzione passo per passo

### Passo 0 — fotografia della topologia reale (obbligatoria)

Sul worker:

```bash
# 1) lane dichiarate dal worker
grep -n -A2 '^worker:' /etc/renderinggen/renderinggen.yaml
grep -n 'gpu_lanes\|socket_paths' /etc/renderinggen/renderinggen.yaml

# 2) daemon e slot reali
systemctl list-units 'chronon3d*' --all --no-pager
systemctl cat chronon3d chronon3d-b chronon3d-c 2>/dev/null \
 | grep -n 'ExecStart\|RENDER_JOB_SLOTS\|-s '
ls -l /var/run/chronon3d/
# systemctl accetta il glob su status:
systemctl status 'chronon3d*' --no-pager | grep -E 'Active|Main PID|ExecStart'

# 3) parità dichiarata dal produttore
systemctl show pipelinegen -p Environment | tr ' ' '\n' | grep -i 'RENDERINGGEN_GPU_SLOTS\|VELOX'
journalctl -u pipelinegen -n 300 --no-pager -o cat | grep -i 'lane/daemon parity\|GPU slot parity'

# 4) VRAM/budget
cat /etc/systemd/system/chronon3d.service.d/*.conf
nvidia-smi --query-gpu=name,memory.total,memory.used,utilization.gpu,power.draw,power.limit \
  --format=csv,noheader
```

Esiti possibili:

- **A. >= 2 socket/daemon attivi e 1 slot ciascuno** → `gpu_lanes: 2` basta; non
  serve toccare `CHRONON_RENDER_JOB_SLOTS`.
- **B. 1 solo socket** → alzare `gpu_lanes` non produce throughput (parity rule);
  avviare il secondo daemon (`scripts/systemd/chronon3d-b.service`) **oppure**
  portare `CHRONON_RENDER_JOB_SLOTS=2` sul daemon esistente, con l'A/B VRAM.
- **C. 3 socket ma 1 slot per daemon** → `gpu_lanes: 2` è già sufficiente; 3
  resta fuori perimetro finché l'A/B VRAM non lo certifica (vedi Rischi).

### Passo 1 — RenderingGen: allineare le lane al repo

In `/etc/renderinggen/renderinggen.yaml`:

```diff
 worker:
-  gpu_lanes: 1
+  gpu_lanes: 2
```

```bash
sudo systemctl restart renderinggen-worker
curl -sS http://127.0.0.1:8080/health | jq .
journalctl -u renderinggen-worker -n 100 --no-pager -o cat | grep -i 'gpu_lanes\|parity'
```

Se compare `lane/daemon parity: gpu_lanes=2 ... sockets=1`, fermarsi e applicare
il caso B del Passo 0 prima di continuare.

### Passo 2 — parità col produttore

`RENDERINGGEN_GPU_SLOTS` (drop-in `pipelinegen.service.d/gpu-slots.conf`) deve
essere uguale a `worker.gpu_lanes`:

```bash
grep -R 'RENDERINGGEN_GPU_SLOTS' /etc/systemd/system/pipelinegen.service.d/
sudo systemctl daemon-reload
sudo systemctl restart pipelinegen
```

Se i due valori divergono, `gpu_gate.go` fallisce la parità e l'ammissione non è
affidabile: è un errore di configurazione, non un warning cosmetico.

### Passo 3 — Chronon: solo se il Passo 0 ha dato caso B

```bash
# seconda istanza (unità già nel repo)
sudo systemctl enable --now chronon3d-b.service
# oppure, restando su un daemon:
sudo systemctl edit chronon3d.service   # drop-in: Environment=CHRONON_RENDER_JOB_SLOTS=2
sudo systemctl restart chronon3d
```

Non superare 2 slot per daemon con `CHRONON_VRAM_HARD_LIMIT_MB=12288`: 2 clip da
1,9 GB stanno comodamente, 3 lane sono state la causa di
`vmaCreateImage failed VkResult=-2` il 2026-11-22
(`RenderingGen/renderinggen/config.yaml:12-18`).

### Passo 4 — misura e decisione

Eseguire un batch di **5 clip** (non un longform intero) e confrontare col
baseline live:

```bash
journalctl -u renderinggen-worker --since '10 minutes ago' --no-pager -o cat \
 | grep -E 'lane_wait_ms|elapsed_ms|waiting_gpu|job_state=rendered' \
 | tail -40

journalctl -u pipelinegen --since '10 minutes ago' --no-pager -o cat \
 | grep 'clip.render.localization.completed' \
 | python3 -c 'import sys,json
for l in sys.stdin:
    i=l.find("{")
    try: o=json.loads(l[i:])
    except Exception: continue
    print(o.get("plan_revision"), o.get("render_ms"), o.get("total_ms"), o.get("size_bytes"))'
```

Criteri: `render_ms` p50 stabile (±20%), `lane_wait` p50 **< 30%** di
`render_ms`, GPU-Util > 50% durante la finestra, VRAM di picco < 12 GB, nessun
`VK_ERROR_OUT_OF_DEVICE_MEMORY`.

## Criteri di accettazione

- [ ] `worker.gpu_lanes` live = valore del repo (2) **e** parità
      `RENDERINGGEN_GPU_SLOTS` rispettata (log pulito).
- [ ] Con la topologia effettiva, il numero di render realmente concorrenti è
      >= 2 (due `job_state=rendering` sovrapposti, o `execution_slots_busy`
      coerente).
- [ ] Batch di 5 clip: `lane_wait` p50 < 30% di `render_ms`; GPU-Util > 50%;
      VRAM picco < 12 GB.
- [ ] Nessun OOM Vulkan/CUDA nel log del batch.
- [ ] Nel ticket è scritto che `render_concurrency` **non** è stato la leva, con
      il riferimento al codice che lo dimostra.

## Verifica

```bash
# concorrenza reale: due render sovrapposti nello stesso secondo
journalctl -u renderinggen-worker --since '15 minutes ago' --no-pager -o cat \
 | grep 'job_state=rendering' | awk '{print $1}' | cut -c1-19 | sort | uniq -c | sort -rn | head

# lane wait vs render per job
journalctl -u renderinggen-worker --since '15 minutes ago' --no-pager -o cat \
 | grep -o 'lane_wait_ms=[0-9.]*\|elapsed_ms=[0-9.]*' | tail -40
```

## Rischi e mitigazioni

- **OOM a 3 lane**: già osservato il 2026-11-22 con lo stack glow; con 2 lane e
  budget 12 GB il margine è ampio. Non superare 2 senza A/B VRAM esplicito.
- **Lane su un solo daemon**: alzare `gpu_lanes` senza un secondo job slot
  sposta solo l'attesa. Il Passo 0 esiste per questo.
- **Contesa CPU**: più render concorrenti significano più canonicalizzazioni
  x264 in parallelo (ticket 02) e più CPU sottratta a `embedding_server`
  (ticket 06). Se il batch mostra la CPU al 100%, il collo si è spostato:
  misurarlo prima di alzare ancora.

## Rollback

```bash
sudo sed -i 's/^  gpu_lanes: 2/  gpu_lanes: 1/' /etc/renderinggen/renderinggen.yaml
sudo systemctl restart renderinggen-worker
```

Nessun dato viene cancellato: il rollback è solo di configurazione.

## Esito 2026-12-09 (config applicata e misurata)

**Topologia reale (Passo 0): caso B** — 1 socket, `CHRONON_RENDER_JOB_SLOTS=1`,
`gpu_lanes: 1`. Alzare `CHRONON_RENDER_JOB_SLOTS=2` **non funziona**: Chronon
risponde `CHRONON_RENDER_JOB_SLOTS=2 exceeds the policy-approved render-job
capacity: advertising render_job_slots=1`, perché
`Chronon3d/apps/chronon3d_cli/daemon/daemon_render_concurrency.hpp` classifica
ogni render monolitico come `Serial` per costruzione. Il valore è stato quindi
riportato a 1.

**Soluzione applicata (secondo execution domain):**

- `chronon3d-b.service` installato da `refactored/scripts/systemd/chronon3d-b.service`
  (socket `/run/chronon3d-b/chronon.sock`, stesso device 0).
- `/etc/renderinggen/renderinggen.yaml`: `gpu_lanes: 2` e
  `socket_paths: [/run/chronon3d/chronon.sock, /run/chronon3d-b/chronon.sock]`
  (backup `renderinggen.yaml.bak-20261209-2daemons`).
- `pipelinegen.service.d/gpu-slots.conf`: `RENDERINGGEN_GPU_SLOTS=2` (parità).
- Log worker: `lane/daemon parity: gpu_lanes=2 transport=ipc sockets=2
  lanes_per_socket=1`.

**Misure (batch clip reali, 13:20Z):**

| Fatto | Misura |
|---|---|
| Render concorrenti | 2 (job A e C partiti nello stesso secondo; B iniziato mentre A rendeva) |
| `lane_wait_ms` dei due ammessi | 0,1 ms |
| `lane_wait_ms` del terzo (3 job / 2 lane) | 16.199,4 ms (attesa reale, non serializzazione) |
| GPU util | 14–46% (picco **46%**) |
| VRAM | 3,1 GB batch / 5,7 GB longform, < 12 GB |
| OOM Vulkan/CUDA | 0 |

**Criteri:** [x] lane=2 e parità; [x] >=2 render concorrenti; [ ] `lane_wait`
p50 < 30% — vale finché i job non superano le lane, con 3 job/2 lane il terzo
attende un render intero; [ ] GPU > 50% — picco 46%; [x] nessun OOM; [x] mito
`render_concurrency` documentato.

**Rollback:** `systemctl disable --now chronon3d-b`, ripristinare
`renderinggen.yaml.bak-20261209-2daemons` e rimuovere `gpu-slots.conf`.
