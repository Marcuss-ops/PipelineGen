# VS-07 · Benchmark certificato GPU lane 1/2/3

**Stato:** BLOCCATO — serve finestra hardware senza job attivi
**Priorità:** P0
**Area:** `RenderingGen/renderinggen/config.yaml`, `RenderingGen/renderinggen/internal/config/lane_parity.go`, `RenderingGen/tests/operational/measure_gpu_admission.sh`, `refactored/tests/operational/measure_gpu_admission.sh`, `refactored/make/live.mk`
**Evidenza:** sei daemon Chronon attivi e healthy, `gpu_lanes: 1` effettivo, `requested_lanes=1 healthy_sockets=6 effective_lanes=1`. GPU RTX A4000: SM 30–37%, encoder 3–6%, decoder 2–5%, ~48 W su 140 W, VRAM 5,6–5,8 GB su 16.376 MiB.

[Indice della wave](00-INDEX.md) · Correlati: [VS-08](VS-08-allineamento-admission-worker-socket.md), [VS-12](VS-12-metriche-gpu-per-lane.md), [VS-09](VS-09-profiling-chronon-vulkan.md)

## Problema ed evidenza verificata

La configurazione effettiva ammette un solo render mentre sei socket sono sani. Il campione GPU suggerisce capacità residua, ma è un campione breve: non basta a certificare il parallelismo. Esiste inoltre una storia di misure in cui due lane non avevano portato guadagni dopo ottimizzazioni, e un commento del 24/11 sulla sicurezza VRAM. impostare 6 lane sarebbe un errore.

Dato chiave: su Sauce 01 la lane è occupata al 99,6% della finestra (1.635 s di finestra, 1.629 s di render). Il producer alimenta già la lane: aumentare polling o producer con una lane sola non serve.

## Soluzione passo per passo

1. **Non modificare nulla mentre un job è attivo.** Regolare la finestra di benchmark fuori dal turno di produzione; annotare job ID, ora UTC e stato dei servizi.
2. **Misurare prima il contratto, non la velocità**:
   ```bash
   cd refactored
   bash tests/operational/measure_gpu_admission.sh preflight
   ```
   Lo script risolve `RENDERINGGEN_GPU_SLOTS` (drop-in), `gpu_lanes` del worker e `CHRONON_RENDER_JOB_SLOTS`; se i valori divergono, fermarsi e passare a VS-08. Non interpretare un preflight fallito come benchmark.
3. **Catturare la baseline (lane 1)** con lo stesso set di clip usato per i livelli successivi: almeno 30 clip reali tratte da Sauce Walka v4 (stessa risoluzione 1920×1080, 24 fps, burn-in), non un clip sintetico. Registrare:
   - frame/s complessivi;
   - clip completate/minuto;
   - p50/p95 del tempo di render per clip;
   - VRAM peak (`nvidia-smi --query-gpu=memory.used --format=csv -lms=200`);
   - errori Vulkan/CUDA nei log dei daemon;
   - stabilità di tutti i sei servizi;
   - avcC e SHA degli output (integrità).
4. **Eseguire Test A (2 lane) e Test B (3 lane)** con lo stesso carico e la stessa sequenza. Per ogni livello aggiornare **in coppia**:
   - `RenderingGen/renderinggen/config.yaml`: `worker.gpu_lanes`;
   - `refactored/scripts/systemd/pipelinegen.service.d/gpu-slots.conf`: `RENDERINGGEN_GPU_SLOTS`;
   - `chronon.socket_paths` deve contenere almeno tanti socket quante le lane.
   Usare `RENDERINGGEN_CONFIG` e `RENDERINGGEN_GPU_SLOTS` per fare prove senza editare i file, se lo script lo consente; altrimenti editare, `daemon-reload`, riavversare in finestra dedicata e ripristinare dopo.
5. **Non arrivare a 4 lane senza certificazione VRAM esplicita**: la A4000 ha 16 GB ma il limite NVENC multi-session storicamente è 2. `LaneParityGuidance` ricorda che `gpu_lanes` oltre la concorrenza reale dei daemon aumenta solo `lane_wait`. Test C resta bloccato finché non si misura la concorrenza NVENC con il binary dei test Chronon (`CHRONON_TEST_BIN`).
6. **Criterio di accettazione**: il parametro è **video finiti per ora**, non GPU al 100%. Una configurazione con SM più alto ma più clip duplicati o p95 peggiore è un peggioramento. Confrontare i risultati con la deduplicazione VS-02 attiva: misurare il lavoro residuo, non i 491 render ripetuti.
7. **Catturare l'effetto collaterale**: TTS, Whisper/embedding e altri servizi GPU condividono il device. Se il parallelismo dei render degrada TTS o aumenta i 429, ripristinare.
8. **Documentare la matrice** in `refactored/ops/benchmarks/gpu-lanes-20261222/REPORT.md` con una riga per configurazione e la decisione finale. Il commit che cambia la config deve referenziare il report.
9. **Rollback**: ripristinare `gpu_lanes=1` e `RENDERINGGEN_GPU_SLOTS=1`, `daemon-reload`, restart dei due servizi in finestra dedicata, verifica `/health` con `parity_ok=true`.

## Test da aggiungere

- `gpu_lane_benchmark_report_test.go`: la matrice 1/2/3 lane contiene frame/s, clip/min, p95, VRAM peak, errori daemon e SHA output per ogni livello.
- `gpu_lane_integrity_test.go`: gli output dei tre livelli hanno lo stesso SHA per la stessa clip e lo stesso avcC.
- `gpu_lane_decision_test.go`: la scelta finale usa video/ora; un p95 peggiore con SM più alto non può essere certificato come miglioramento.

## Comandi

```bash
cd refactored
bash tests/operational/measure_gpu_admission.sh --dry preflight
bash tests/operational/measure_gpu_admission.sh preflight --gate
bash tests/operational/measure_gpu_admission.sh d2 --out ops/benchmarks/gpu-lanes-20261222/baseline-lane1
# per ogni livello: RENDERINGGEN_CONFIG=... RENDERINGGEN_GPU_SLOTS=2 ...
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/health" | jq '.gpu'
systemctl status chronon3d{,-b,-c,-d,-e,-f}.service renderinggen-worker.service --no-pager
```

## Criteri di chiusura

- [ ] Matrice 1/2/3 lane con lo stesso carico e almeno 30 clip reali.
- [ ] Nessun errore Vulkan/CUDA, VRAM peak sotto soglia certificata, avcC invariato.
- [ ] Decisione finale su video/ora, non su utilizzazione GPU.
- [ ] Config, drop-in e socket allineati e riportati nel report.
- [ ] Rollback provato o almeno descritto con comandi eseguibili.

## Non fare

- Non impostare 6 lane "perché 6 daemon sono healthy": healthy socket ≠ concorrenza NVENC certificata.
- Non misurare con i render duplicati attivi: il throughput misurato sarebbe quello dello spreco.
- Non cambiare `encode_preset` (già P1) o il bitrate durante il benchmark: si perderebbe la comparabilità.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Preflight operativo disponibile (`tests/operational/measure_gpu_admission.sh`) e matrice 1/2/3 lane definita nel ticket; report in `ops/benchmarks/gpu-lanes-20261222/REPORT.md`.

**Verifica eseguita:** `bash tests/operational/measure_gpu_admission.sh --dry preflight` → DIVERGED (6 slot vs 1 lane), eseguito alle 15:00:15Z senza render..

**Resta per la chiusura:** Eseguire `preflight --gate` e poi `d2` con 30 clip reali, 1/2/3 lane e lo stesso carico; riportare frame/s, p95, VRAM peak e video/ora.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** BLOCCATO — serve finestra hardware senza job attivi — **non chiuso**.

**Manca per la chiusura:** Eseguire `preflight --gate` e poi `d2` con 30 clip reali, 1/2/3 lane e lo stesso carico; riportare frame/s, p95, VRAM peak e video/ora.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
