# Inventario topologia GPU — 2026-12-22 (VS-08)

Rilevato in sessione, senza modificare servizi:

| Fonte | Valore |
|---|---|
| `/health` PipelineGen | `git_commit=77ee35eeb`, build `2026-12-21T18:54:59Z`, `git_dirty=false` |
| Servizi | `pipelinegen.service`, `renderinggen-worker.service`, `chronon3d.service` attivi |
| Log worker (audit) | `pipeline_workers=6 gpu_lanes=1 admission_lookahead=1`, `requested_lanes=1 healthy_sockets=6 effective_lanes=1` |
| `RenderingGen/renderinggen/config.yaml` | `gpu_lanes: 3`, tre socket dichiarati, preset P1, `native_avcc_sha256: []` |
| `scripts/systemd/pipelinegen.service.d/gpu-slots.conf` | `RENDERINGGEN_GPU_SLOTS=3` |
| `refactored/config.yaml` | commenti con `overlay_render_concurrency: 6`, `localized_render_global_concurrency: 6` |
| Job attivi | nessuno: ultimi 20 job tutti terminali al momento del controllo |
| Preflight GPU (15:00:15Z) | **DIVERGED**: `pipelinegen.service` dichiara 6 slot, `/etc/renderinggen/renderinggen.yaml` dichiara `gpu_lanes=1`; `CHRONON_RENDER_JOB_SLOTS` non impostato; RTX A4000 16.376 MiB totali, 4.821 MiB in uso |

## Regola ora applicabile

`ValidateGPUParityWithSockets(lanes, slots, healthySockets)` in
`internal/platform/overlays/gpu_gate.go` rifiuta:

- `lanes != slots` (come già faceva `ValidateGPUSlotParity`);
- `healthySockets < lanes` (nuovo controllo VS-08).

Il caso reale `1 lane / 6 slot / 6 socket` (e anche `1/3/6`) è quindi un errore esplicito, non un warn. Test:
`go test ./internal/platform/overlays -run 'GPU|Parity' -count=1`.

## Residuo

Il valore effettivo distribuito resta da riconciliare con la config: serve un intervento
operativo in finestra dedicata (nessun job attivo) e un canary. Finché `/health` non
riporta lo SHA con la nuova regola, VS-08 non si chiude.
