# 04 — [P1] Cache per-pass Chronon non implementate; build ora sbloccabile (vcpkg ripristinato)

**Data:** 2026-12-16
**Stato:** APERTO — blocco build rimosso alle 19:09Z (altra sessione ha ripristinato `Chronon3d/vcpkg_installed`, 2,6 GB, `linux-video-fast-dev`).
**Area:** `Chronon3d` (motore GPU), `Chronon3d/build/chronon/linux-video-release`, `/usr/local/bin/chronon3d_cli`, `/etc/renderinggen/renderinggen.yaml`
**Ticket collegato:** [perf-max-speed-audit-20261216/03](../perf-max-speed-audit-20261216/03-P0-chronon3d-cache-layer-statici-testo-ombre-maschere.md) — qui ci sono i passi di build/deploy/verifica; il dettaglio del codice sta là.

## Evidenza

- Pre-deploy ogni episodio spende **2221 s di render su 2 corsie + 276 s di x264** su 2551 s di `VOICEOVER` (malanga 05: 49.032 frame, 83 render, 90,6 ms/frame).
- `/etc/renderinggen/renderinggen.yaml` live ha già `report: false`, `native_avcc_sha256` e `gpu_lanes: 3`; il canale x264/remux è chiuso (ticket 02 dell'audit). Resta il costo per-frame del render GPU: **text prepare per frame**, stroke `Vector`, ombre 13 pass in `DropShadow`, layer statici ricalcolati ogni frame.
- Il profilo per-pass sul binario **Release** (Passo 0) non è mai stato fatto; il tentativo `gpu_text_prepared_cache` fu ritirato perché `vcpkg_installed` era stato cancellato. Ora:
  - `Chronon3d/vcpkg_installed/linux-video-fast-dev` esiste (2,6 GB, ripristinato 19:09Z);
  - `Chronon3d/build/chronon/linux-video-release` esiste, `CMAKE_BUILD_TYPE=Release`, `CHRONON3D_ENABLE_VIDEO=ON`, `CHRONON3D_BUILD_TESTS=OFF`, `CHRONON3D_ENABLE_IPC=OFF`;
  - binario attivo `/usr/local/bin/chronon3d_cli` (173.611.968 B), 3 daemon attivi.

## Soluzione passo-passo

### Passo 0 — Profilo per-pass (OBBLIGATORIO, prima di scrivere codice)
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing
# controlla path reale del binario Release
find Chronon3d/build/chronon/linux-video-release -name chronon3d_cli -type f
CHRONON3D_DIAG_IMPORT=1 \
  Chronon3d/build/chronon/linux-video-release/bin/chronon3d_cli render /tmp/bench-plan.json \
  -o /tmp/bench-release-profile.mp4 --benchmark-all --report
```
Leggi dal sidecar: `summary.mean_frame_ms`, `job.gpu.pass_breakdown_ms` per `GpuPassKind`, `text_prepare_per_frame_wall_us`, `surfaces_created`/frame.
**Regola di ingresso:** implementare solo i passi il cui tipo di nodo supera **>5% del frame time** su Release. Se nessuno supera il 5%, chiudi il Passo 0 in questo ticket e sposta l'attenzione su 11/12 (code finali reali).

### Passo 1 — Verifica toolchain e build
```bash
ls Chronon3d/vcpkg_installed/linux-video-fast-dev/share/clipper2 2>/dev/null || \
  find Chronon3d/vcpkg_installed/linux-video-fast-dev -name 'Clipper2Config.cmake'
# build incrementale sul build dir Release già configurato
cmake --build Chronon3d/build/chronon/linux-video-release --target chronon3d_cli -j 14
```
Se la riconfigurazione serve (cache persa), riusa i flag del preset `linux-video-release` in `Chronon3d/cmake/presets/linux-video-fast-dev.json` (righe 52/79) e la cache esistente in `Chronon3d/build/chronon/linux-video-release/CMakeCache.txt`. Controlla la mtime del binario prodotto prima di installarlo.

### Passo 2 — Implementazione (dopo il Passo 0, dettaglio nel ticket 03 dell'audit)
In ordine di rapporto beneficio/rischio:
1. `GpuStaticLayerCache` job-persistent bounded 128 MB LRU per sotto-alberi statici `[f0,f1]` (1 composite per frame invece di rasterizzare decine di volte).
2. Abilitare `gpu_text_prepared_cache` per `TextStrokeMode::Vector` con chiave di stile completa (font, size, stroke, fill, shadow).
3. Shader SDF per maschere.
4. `DropShadow` half-res (i 13 pass sono il collo di bottiglia di ogni testo).
5. Fusione pointwise (`ColorAdjust`/`Noise`/`Scanlines`/`Tint`) solo se il Passo 0 li dà >5%.
Per ogni passo: test C++ del modulo, build Release, confronto sidecar `mean_frame_ms` prima/dopo sullo stesso `plan.json`; regressione visiva su 3 frame campione (`ffmpeg psnr/ssim` ≥ soglia riproducibilità del ticket 03).

### Passo 3 — Deploy del nuovo binario
1. Backup: `cp -a /usr/local/bin/chronon3d_cli /usr/local/bin/chronon3d_cli.bak-$(date -u +%Y%m%dT%H%M)`.
2. Calcola SHA256, aggiorna il drop-in `native_avcc_sha256`/`CHRONON3D_BUILD_SHA256` se prescritto da `renderinggen.yaml`, installa il binario con `install -m 0755`.
3. Coda vuota → `sudo systemctl restart chronon3d chronon3d-b chronon3d-c renderinggen-worker` (oppure deploy drenato, vedi `docs/operations/canary-series-and-drain-deploy.md`).
4. `/ready` 200, 3 socket attivi, nessun software fallback.

### Passo 4 — Verifica
- Bench Release prima/dopo sullo stesso piano: `mean_frame_ms` e `pass_breakdown_ms`; usa il ticket 10 per la misura su job reale.
- Criterio di chiusura: riduzione ≥ 15% del `mean_frame_ms` sull'episodio campione **oppure** ogni passo implementato dimostra il guadagno atteso con numeri; nessuna regressione visiva oltre soglia; cache miss/hit contati.

## Rollback

Reinstalla `/usr/local/bin/chronon3d_cli.bak-*`, `systemctl restart chronon3d chronon3d-b chronon3d-c renderinggen-worker`; il binario precedente è già noto e stabile.

## Criteri di chiusura

- [ ] Passo 0 eseguito su Release e numeri per-pass allegati.
- [ ] Almeno un passo implementato se esiste un tipo >5%; altrimenti decisione motivata di non procedere.
- [ ] Build Release riproducibile con `vcpkg_installed` presente; test C++ verdi.
- [ ] `mean_frame_ms` e pass breakdown misurati prima/dopo su job reale.
