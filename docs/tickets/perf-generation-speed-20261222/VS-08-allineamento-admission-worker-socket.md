# VS-08 · Allineamento admission, worker e socket effettivi

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `RenderingGen/renderinggen/config.yaml`, `RenderingGen/infra/native/*.yaml`, `refactored/scripts/systemd/pipelinegen.service.d/gpu-slots.conf`, `refactored/internal/platform/overlays/gpu_gate.go`, `refactored/internal/app/modules/rendering/runtime.go`, `refactored/internal/platform/httpserver/routes_health.go`, `RenderingGen/renderinggen/internal/config/lane_parity.go`
**Evidenza:** `requested_lanes=1 healthy_sockets=6 effective_lanes=1`, `pipeline_workers=6 gpu_lanes=1 admission_lookahead=1`. Il repository dichiara commenti `gpu_lanes: 6` (config.yaml PipelineGen) e `gpu_lanes: 3` (RenderingGen) con tre socket; la macchina ha sei daemon.

[Indice della wave](00-INDEX.md) · Correlati: [VS-07](VS-07-benchmark-lane-gpu.md), [VS-12](VS-12-metriche-gpu-per-lane.md)

## Problema ed evidenza verificata

Ci sono tre fonti di verità che non concordano:

| Fonte | Valore | Significato |
|---|---|---|
| `/etc/systemd/.../renderinggen-worker` (effettivo) | `gpu_lanes=1`, `healthy_sockets=6` | ciò che il worker ammette davvero |
| `RenderingGen/renderinggen/config.yaml` | `gpu_lanes: 3`, 3 socket didefault | configurazione shipped |
| `refactored/config.yaml` commenti | `overlay_render_concurrency: 6`, `localized_render_global_concurrency: 6` con "six GPU lanes" | aspettativa del producer |
| `pipelinegen.service.d/gpu-slots.conf` | `RENDERINGGEN_GPU_SLOTS=3` | contratto di ammissione lato producer |

`gpu_gate.go:54` rifiuta già il disallineamento (`worker.gpu_lanes=%d but RENDERINGGEN_GPU_SLOTS=%d`), ma solo se la lettura del worker è disponibile; `routes_health.go:95` espone lo slot dichiarato. Il rischio non è solo velocità: con più job in volo (VS-23) un contratto errato porta a over-admission e contesa VRAM.

## Soluzione passo per passo

1. **Fare un inventario reale prima di qualsiasi modifica**. Registrare in questo ticket:
   - `systemctl cat renderinggen-worker.service` e i drop-in attivi;
   - `systemctl show pipelinegen -p Environment | grep RENDERINGGEN_GPU_SLOTS`;
   - il `gpu_lanes` letto da `/health` di RenderingGen e da `/metrics` (`gpu_lanes_effective`, `chronon_daemon_sockets`);
   - `ls -l` dei sei socket e `ss -xl | grep chronon`;
   - la configurazione effettiva passata a `bootstrap.go` (il log `worker ... pipeline_workers=%d gpu_lanes=%d admission_lookahead=%d`).
2. **Scegliere una fonte di verità per `gpu_lanes`**: il file di config del worker caricato dal servizio. Tutti gli altri valori (drop-in producer, commenti, benchmark) devono essere derivati o verificati contro essa.
3. **Allineare la coppia obbligatoria** in uno stesso commit:
   - `worker.gpu_lanes` == `RENDERINGGEN_GPU_SLOTS`;
   - `len(chronon.socket_paths)` ≥ `gpu_lanes`;
   - `LaneParityGuidance` non deve emettere `lanes_per_socket > 1` senza il benchmark VS-07.
   Aggiornare i commenti di `refactored/config.yaml` che parlano di "six GPU lanes" per riflettere il valore certificato, non il numero di processi installati.
4. **Istanziare i sei daemon in modo esplicito**: creare/verificare le unit `chronon3d-b..f` con socket distinti (`/run/chronon3d-b/chronon.sock`, ecc.) e tolerant file con permessi coerenti per l'utente del worker. Non è necessario usarli tutti: elencarli in `socket_paths` solo dopo VS-07.
5. **Rafforzare il fail-fast**:
   - `GPUGate` deve rifiutare l'avvio se `RENDERINGGEN_GPU_SLOTS` è minore di `gpu_lanes` **e** se il numero di socket sani è minore di `gpu_lanes`;
   - `/health` deve esporre `parity_ok=false` con i tre valori, non solo lo slot dichiarato;
   - test `routes_health_gpu_test.go` esistente: estenderlo al caso "3 slot dichiarati, 1 lane effettiva" che oggi passa inosservato.
6. **Rendere `admission_lookahead` coerente**: con `gpu_lanes=1` e `A=1` c'è al massimo una clip pronta in attesa; il valore è corretto per evitare tmpfs backlog. Non aumentarlo per "tenere occupata la GPU": la lane è già al 99,6%.
7. **Aggiungere un controllo operativo** in `tests/operational/measure_gpu_admission.sh preflight --gate` nel preflight dei job: se i tre valori divergono, il submit deve essere rifiutato con codice typed, non solo loggato.
8. **Rollback**: ripristinare i valori precedenti in un solo commit/operazione, `daemon-reload`, restart, controllo `/health` e un render canary da 10 secondi. Non farlo durante un job attivo.

## Test da aggiungere

- `lane_parity_test.go`: 1 socket + 3 lane → guidance che sconsiglia l'aumento; 3 socket + 3 lane → parity ok; 6 socket + 2 lane → 1 lanes_per_socket.
- `routes_health_gpu_test.go`: caso "slot 3, effective 1" → `parity_ok=false`.
- `gpu_gate_test.go`: avvio rifiutato su disallineamento.
- `admission_queue_test.go`: il numero di job preparati resta `gpu_lanes*(A+1)` anche con `pipeline_workers` maggiore.

```bash
cd refactored
go test ./internal/platform/overlays ./internal/app/modules/rendering ./internal/platform/httpserver -run 'GPU|Parity' -count=1
cd ../RenderingGen/renderinggen
go test ./internal/config ./internal/chronon ./cmd/renderinggen -run 'Lane|Socket' -count=1
bash ../refactored/tests/operational/measure_gpu_admission.sh preflight --gate
```

## Criteri di chiusura

- [ ] Inventario dei tre valori salvato con data e SHA della config effettiva.
- [ ] `gpu_lanes == RENDERINGGEN_GPU_SLOTS <= socket sani` in un job reale.
- [ ] `/health` mostra `parity_ok=true` con i tre valori coerenti.
- [ ] Commenti obsoleti su "six GPU lanes" corretti.
- [ ] Nessun restart o modifica durante job attivi; rollback documentato.

## Non fare

- Non cambiare solo `RENDERINGGEN_GPU_SLOTS`: `routes_health_gpu_test.go` dimostra che alzare il solo slot produce un falso `parity_ok`.
- Non nascondere il disallineamento con un warn: deve essere un rifiuto esplicito.
- Non usare i sei daemon per aumentare il parallelismo senza il benchmark di VS-07.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `ValidateGPUParityWithSockets` in `internal/platform/overlays/gpu_gate.go` e inventario in `docs/operations/gpu-topology-inventory-20261222.md`, con divergenza reale 6 slot vs 1 lane rilevata alle 15:00:15Z.

**Verifica eseguita:** `go test ./internal/platform/overlays -run "GPU|Parity" -count=1` → OK; `measure_gpu_admission.sh --dry preflight` → DIVERGED.

**Resta per la chiusura:** Un solo commit imposta `RENDERINGGEN_GPU_SLOTS` uguale a `worker.gpu_lanes` e allinea socket healthy; poi preflight `--gate` → PASS.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Un solo commit imposta `RENDERINGGEN_GPU_SLOTS` uguale a `worker.gpu_lanes` e allinea socket healthy; poi preflight `--gate` → PASS.

**Nota di verifica:** i comandi vanno eseguiti nei due checkout indicati nel blocco: `refactored` → `go test ./internal/platform/overlays ./internal/app/modules/rendering ./internal/platform/httpserver -run 'GPU|Parity' -count=1` → OK; `RenderingGen/renderinggen` → `go test ./internal/config ./internal/chronon ./cmd/renderinggen -run 'Lane|Socket' -count=1` → OK con `TMPDIR=/tmp` (i socket unix non reggono un TMPDIR lungo). Restano il commit unico di allineamento e il preflight live, che risulta DIVERGED.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.

## Aggiornamento controllo operativo — 22/12

Il commit `4349fbc32` aggiorna `tests/operational/measure_gpu_admission.sh`
per leggere i valori effettivi: slot dal drop-in systemd di PipelineGen e
`gpu_lanes` dal file passato al worker RenderingGen (`--config`). Il controllo
non assume più che i valori nei checkout descrivano i servizi attivi.

**Esito live osservato:** `PipelineGen=6` contro `RenderingGen=1` →
`DIVERGED` (exit 2). Con override di prova 3/3 il controllo passa. Questo
corregge il falso senso di sicurezza del preflight, ma non modifica i servizi
né allinea la configurazione; VS-08 resta aperto.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
