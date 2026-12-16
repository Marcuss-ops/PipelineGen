# 02 — Più corsie GPU: daemon Chronon e gate coerenti

**Data:** 2026-12-16
**Priorità:** P0 — la coda render è il secondo spreco ed è eliminabile senza
toccare il frame time
**Area:** RenderingGen (`worker.gpu_lanes`, `chronon.socket_paths`),
systemd (`chronon3d-c.service`, `RENDERINGGEN_GPU_SLOTS`),
`refactored/config.yaml` (`localized_render_global_concurrency`),
`refactored/internal/platform/overlays/gpu_gate.go`
**Spreco:** Attesa in coda / GPU non satura
**Stato:** APERTO — servono A/B VRAM con Ollama carico prima di alzare

## Sintomo misurato (2026-12-16)

| Voce | Valore |
|---|---:|
| Richieste render in coda oggi | 970 |
| Attesa in coda p50 / p90 / max | **496 s / 2.301 s / 3.423 s** |
| Daemon Chronon attivi | 2 (`chronon3d`, `chronon3d-b`) |
| `worker.gpu_lanes` | 2 |
| `RENDERINGGEN_GPU_SLOTS` | 2 |
| `localized_render_global_concurrency` | 2 (`config.yaml:399`) |
| GPU-Util media | ~40% |
| Host idle medio | 72% |
| VRAM occupata dai 2 daemon | 2,8 GB (senza Ollama) |
| VRAM libera senza Ollama | ~7 GB |

Il gate a 2 corsie smista solo 2 render per volta mentre la GPU è usata al
40% e l'host è 72% inattivo. La coda cresce a 38 minuti (p90) a fronte di
un render medio di 44 s.

## Evidenza nel codice

- `RenderingGen/renderinggen/config.yaml`: `worker.gpu_lanes`,
  `chronon.socket_paths`.
- `refactored/internal/platform/overlays/gpu_gate.go`:
  `DefaultGPUGateSlots = 2` e `ValidateGPUSlotParity`.
- `refactored/internal/app/modules/rendering/runtime.go`: parità
  `RENDERINGGEN_GPU_SLOTS` / `RENDERINGGEN_GPU_LANES`.
- `refactored/config.yaml:395-399`: commento che lega
  `localized_render_global_concurrency` alle corsie del worker.
- `refactored/scripts/systemd/chronon3d-b.service`: modello per una terza
  e quarta istanza (socket in una directory propria).

## Passo 0 — fotografia e A/B VRAM con Ollama (obbligatorio)

```bash
# topologia live
systemctl list-units 'chronon3d*' --all --no-pager
grep -n 'gpu_lanes\|socket_paths' /etc/renderinggen/renderinggen.yaml
systemctl show pipelinegen -p Environment | tr ' ' '\n' | grep RENDERINGGEN_GPU_SLOTS
grep -n 'localized_render_global_concurrency' /var/lib/pipelinegen/config.yaml 2>/dev/null || \
  grep -n 'localized_render_global_concurrency' config.yaml

# VRAM di picco: con Ollama carico e 2 render longform in corso
nvidia-smi --query-gpu=memory.total,memory.used,memory.free,utilization.gpu,power.draw \
  --format=csv,noheader -l 1
```

Calcolare il budget per slot: VRAM di picco con 2 render + Ollama, poi
`slot_max = floor((VRAM_totale * 0.90 - Ollama_peak) / picco_per_render)`.
Se `slot_max < 3`, fermarsi: la risposta è alzare il limite o tenere 2 e
lavorare sul ticket 01 (per-frame), non forzare.

Criteri di passaggio al Passo 1: `slot_max >= 3`, GPU-Util < 60% con 2
render, nessun OOM recente nel drop-in.

## Passo 1 — aggiungere una terza (e quarta) istanza Chronon

```bash
# copiare l'unità esemplare cambiando solo socket e nome
sudo cp refactored/scripts/systemd/chronon3d-b.service \
        /etc/systemd/system/chronon3d-c.service
# nel file: ExecStart usa -s /run/chronon3d-c/chronon.sock
# e RuntimeDirectory=chronon3d-c
sudo systemctl daemon-reload
sudo systemctl enable --now chronon3d-c
systemctl status chronon3d-c --no-pager | grep -E 'Active|Main PID'
ls -l /run/chronon3d-c/chronon.sock
```

Regola della directory: una `RuntimeDirectory` propria per unità. Due unità
sulla stessa directory farebbero cancellare il socket dell'altra allo stop
(vedi commento in `chronon3d-b.service`).

## Passo 2 — allineare worker, gate e produttore

In `/etc/renderinggen/renderinggen.yaml`:

```diff
 worker:
-  gpu_lanes: 2
+  gpu_lanes: 3          # oppure 4 se il Passo 0 lo certifica
 chronon:
   socket_paths:
     - /run/chronon3d/chronon.sock
     - /run/chronon3d-b/chronon.sock
+    - /run/chronon3d-c/chronon.sock
```

Nel drop-in di pipelinegen:

```bash
echo 'Environment=RENDERINGGEN_GPU_SLOTS=3' | \
  sudo tee /etc/systemd/system/pipelinegen.service.d/gpu-slots.conf
```

In `refactored/config.yaml`:

```diff
-  localized_render_global_concurrency: 2
+  localized_render_global_concurrency: 3
```

Anche `overlay_render_concurrency: 2` (`config.yaml:392`) va portato allo
stesso valore se si vogliono render overlay concorrenti. Riavviare e
verificare la parità:

```bash
sudo systemctl daemon-reload
sudo systemctl restart renderinggen-worker pipelinegen
journalctl -u renderinggen-worker -n 120 --no-pager -o cat | grep -i 'lane/daemon parity\|gpu_lanes'
journalctl -u pipelinegen -n 120 --no-pager -o cat | grep -i 'gpu slot parity\|RENDERINGGEN_GPU_SLOTS'
```

Atteso: `lane/daemon parity: gpu_lanes=3 ... sockets=3 lanes_per_socket=1`
e nessun errore `GPU slot parity`. Se compare un errore di parità, fermarsi:
è configurazione incoerente, non un warning.

## Passo 3 — misura

Batch di 5 clip reali + 1 episodio lungo (o una run `malanga` con 2-3
episodi in coda):

```bash
# concorrenza reale: render sovrapposti nello stesso secondo
journalctl -u renderinggen-worker --since '15 minutes ago' --no-pager -o cat \
 | grep 'job_state=rendering' | awk '{print $1}' | cut -c1-19 \
 | sort | uniq -c | sort -rn | head

# lane_wait e render per job
journalctl -u renderinggen-worker --since '15 minutes ago' --no-pager -o cat \
 | grep -o 'lane_wait_ms=[0-9.]*\|elapsed_ms=[0-9.]*' | tail -40
```

Criteri: render concorrenti ≥ 3; `lane_wait` p50 scende; GPU-Util media
> 50–60%; VRAM di picco < 12 GB (budget hard); zero
`VK_ERROR_OUT_OF_DEVICE_MEMORY`; `render_ms` p50 stabile (±20%).

## Passo 4 — pulizia dei default

Se 3 corsie diventano lo standard, aggiornare in un secondo commit:

- `RenderingGen/renderinggen/config.yaml` `worker.gpu_lanes`;
- `refactored/internal/platform/overlays/gpu_gate.go` `DefaultGPUGateSlots`
  e il commento di capacità (resta il limite di 3 sessioni + Ollama del
  2026-11-22 finché non si fanno misure diverse);
- il servizio `chronon3d-c` versionato in `refactored/scripts/systemd/` e
  l'install script che lo abilita.

## Criteri di accettazione

- [ ] Passo 0 con picco VRAM e Ollama carico scritto nel ticket.
- [ ] Terza istanza attiva con socket proprio; parità worker/gate senza
      errori nei log.
- [ ] `localized_render_global_concurrency` uguale alle corsie.
- [ ] Batch reale: ≥3 render concorrenti, GPU > 50%, VRAM < 12 GB, nessun OOM.
- [ ] `render_ms` p50 stabile (±20%) e nessun cambio di bitstream visibile.

## Rollback

```bash
sudo systemctl disable --now chronon3d-c
sudo sed -i 's/^  gpu_lanes: 3/  gpu_lanes: 2/' /etc/renderinggen/renderinggen.yaml
sudo systemctl revert pipelinegen.service   # rimuove il drop-in gpu-slots
sudo systemctl restart renderinggen-worker pipelinegen
```

Nessun dato viene cancellato; il rollback è solo di configurazione.
