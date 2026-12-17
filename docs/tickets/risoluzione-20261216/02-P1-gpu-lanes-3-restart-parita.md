# 02 — [P1] Corsie GPU ferme a 2: daemon C e YAML già a 3, mancano commit, restart e verifica parità

**Data:** 2026-12-16
**Stato:** QUASI CHIUSO (verificato 19:46Z) — infrastruttura a 3 corsie attiva: commit `0d265db21`, `renderinggen-worker` riavviato 19:37:15Z (`gpu_lanes=3`, `sockets=3`, `lanes_per_socket=1`), `pipelinegen` riavviato 19:39:29Z, `/ready` `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`. Restano solo verifica VRAM/OOM sotto carico reale e misura su job (ticket 10). **Aggiornato 20:00Z:** corretto anche l'override residuo in `/etc/pipelinegen/pipelinegen.env` (`RENDERINGGEN_GPU_LANES/SLOTS=1` via `EnvironmentFile` di `agent-auth.conf`); `/ready` conferma 3/3 `parity_ok=true`; VRAM a riposo 1161 MiB (Whisper 168, chronon 3×121+673, embedding 0, Ollama 0).
**Area:** `scripts/systemd/chronon3d-c.service`, `scripts/systemd/install.sh`, `scripts/systemd/pipelinegen.service.d/gpu-slots.conf`, `/etc/renderinggen/renderinggen.yaml`, `/etc/systemd/system/chronon3d-c.service.d/*`, pipelinegen e renderinggen-worker

## Stato verificato alle 19:35Z, aggiornato alle 19:46Z

| Voce | Stato 19:35Z | Stato 19:46Z |
|---|---|---|
| `chronon3d-c.service` | **active** dal 19:34:00Z, PID 705258, 4 drop-in (`10-protect-production`, `10-runtime`, `10-session-reuse`, `30-vram-budget`) | invariato, attivo |
| socket | 3 presenti | invariato |
| `/etc/renderinggen/renderinggen.yaml` | `gpu_lanes: 3`; 3 `socket_paths` | invariato |
| `gpu-slots.conf` + `chronon3d-c.service` + `install.sh` | live 3/3; working tree con file non committati | **committati in `0d265db21`** |
| `renderinggen-worker` | non riavviato (18:46Z, `gpu_lanes=2`) | **riavviato 19:37:15Z**: `gpu_lanes=3`, `sockets=3`, `lanes_per_socket=1` |
| `pipelinegen` | non riavviato (19:00Z), `/ready` dava `lanes:1, slots:1` | **riavviato 19:39:29Z**: `/ready` → `gpu_admission {lanes: 3, slots: 3, parity_ok: true}` |
| VRAM a riposo (19:35Z) | 3 chronon × 121 MiB + Whisper 168 MiB + Ollama 160 MiB | da verificare il picco sotto 3 render |
| Whisper idle-unload | attivo dal 19:12:04Z (`VELOX_WHISPER_IDLE_UNLOAD_SECONDS=120`) | invariato |

I passi 1–4 sotto sono già stati eseguiti in parallelo (commit `0d265db21` + restart). Restano Passo 5 (VRAM sotto carico) e la misura nel ticket 10.

## Perché conta

Pre-deploy ogni episodio da 83 clip ha speso **2221 s di render / 2 corsie + 276 s di canonico** su 2551 s di `VOICEOVER` (malanga 05). Con 3 corsie il render scende a ~1480 s; con configurazioni concorrenti (`overlay_render_concurrency: 3`, `localized_render_global_concurrency: 3`, `worker.pipeline_workers: 3`) già allineate.

## Soluzione passo-passo

### Passo 1 — Commit dei file tracciati
```bash
cd refactored
git add scripts/systemd/chronon3d-c.service scripts/systemd/install.sh \
        scripts/systemd/pipelinegen.service.d/gpu-slots.conf
git commit -m "perf(gpu): third Chronon daemon and 3-lane admission parity"
```
(Il commit lo fa chi ha diritti sul branch; questa sessione non committa.)

### Passo 2 — Verifica i daemon e i socket
```bash
systemctl is-active chronon3d chronon3d-b chronon3d-c
ls -l /run/chronon3d*/chronon.sock
journalctl -u chronon3d-c --since "2026-12-16 19:34" --no-pager | tail -5
nvidia-smi --query-compute-apps=pid,process_name,used_memory --format=csv
```

### Passo 3 — Riavvia `renderinggen-worker` (carica `gpu_lanes: 3`)
```bash
# coda RenderingGen vuota
sudo systemctl restart renderinggen-worker.service
journalctl -u renderinggen-worker --since "1 min ago" --no-pager \
  | grep -E "gpu_lanes=|sockets=|NVENC avcC|chronon report telemetry"
```
Atteso: `gpu_lanes=3`, `sockets=3 (/run/chronon3d/chronon.sock, /run/chronon3d-b/chronon.sock, /run/chronon3d-c/chronon.sock)`, `chronon=0.1.0`.

### Passo 4 — Riavvia `pipelinegen` (carica `LANES/SLOTS=3`)
```bash
scripts/systemd/pipelinegenctl restart-verify
curl -sS http://127.0.0.1:8000/ready | python3 -c "import sys,json; print(json.load(sys.stdin)['gpu_admission'])"
```
Atteso: `{'lanes': 3, 'slots': 3, 'parity_ok': True}`; nessun warning `RENDERINGGEN_GPU_SLOTS is unset`.
Se `lanes` resta 1: il drop-in non è stato riletto → `sudo systemctl daemon-reload && sudo systemctl restart pipelinegen.service`.

### Passo 5 — Verifica VRAM e tenuta sotto carico
```bash
# durante i primi render con 3 corsie
nvidia-smi --query-gpu=memory.used,memory.total --format=csv -l 5
journalctl -u renderinggen-worker -u chronon3d -u chronon3d-b -u chronon3d-c \
  --since "10 min ago" --no-pager | grep -Ei "OUT_OF_DEVICE_MEMORY|hard-budget|software_fallback"
```
Limiti: 16.384 MiB totali; ogni daemon ha `CHRONON_VRAM_HARD_LIMIT_MB=12288`. Con 3 render attivi il pregresso misurava ~1,8 GiB per 2 render; verifica il picco reale. Se compare `VK_ERROR_OUT_OF_DEVICE_MEMORY`, esegui il rollback al Passo 6 e resta a 2 corsie.

### Passo 6 — Rollback a 2 corsie
```bash
sudo systemctl disable --now chronon3d-c.service
# renderinggen.yaml: gpu_lanes: 2, togli /run/chronon3d-c/chronon.sock
sudo systemctl restart renderinggen-worker.service
# gpu-slots.conf live: LANES=2, SLOTS=2 (ripristina il drop-in tracciato)
sudo systemctl daemon-reload && sudo systemctl restart pipelinegen.service
```

## Criteri di chiusura

- [x] `renderinggen-worker` logga `gpu_lanes=3` e 3 socket (19:37:16Z); `/ready` `gpu_admission` = 3/3 `parity_ok=true` (19:46Z).
- [ ] Un episodio da 83 clip mostra il render distribuito su 3 daemon (log con 3 `chronon` PID distinti) e wall di render ≤ 2/3 del pre-deploy.
- [ ] Nessun OOM/hard-budget durante il job; picco VRAM misurato e registrato.
- [x] File tracciati committati in `0d265db21` (unit C, `install.sh`, `gpu-slots.conf`).
